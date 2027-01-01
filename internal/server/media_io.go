package server

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const maxImageSize = 12 << 20

// Never send gateway cookies, API keys, proxy credentials or account headers
// when reading a public image. Dial the verified address, not the hostname a
// second time, and repeat validation after redirects.
func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, cidr := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "::/96", "64:ff9b::/96", "2001:db8::/32", "2002::/16"} {
		if netip.MustParsePrefix(cidr).Contains(ip) {
			return false
		}
	}
	return true
}

func publicURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Opaque != "" {
		return false
	}
	if !(u.Scheme == "https" && (u.Port() == "" || u.Port() == "443") || u.Scheme == "http" && (u.Port() == "" || u.Port() == "80")) {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		return publicAddress(ip)
	}
	if strings.Trim(host, "0123456789.") == "" || strings.ContainsAny(host, "%:\\") {
		return false
	}
	return strings.Contains(host, ".") && !strings.HasSuffix(host, ".localhost") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".internal")
}

var imageReader = &http.Client{
	Timeout: 25 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || !publicURL(req.URL.String()) {
			return errors.New("image redirect rejected")
		}
		return nil
	},
	Transport: &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil || len(ips) == 0 {
			return nil, errors.New("cannot resolve image host")
		}
		for _, ip := range ips {
			if !publicAddress(ip) {
				return nil, errors.New("private image address")
			}
		}
		dialer := net.Dialer{Timeout: 6 * time.Second}
		for _, ip := range ips {
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, errors.New("cannot connect to image host")
	}},
}

func imageData(raw []byte) (string, error) {
	if len(raw) > maxImageSize {
		return "", errors.New("image exceeds 12 MiB")
	}
	typ := http.DetectContentType(raw)
	switch typ {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
	}
	return "", errors.New("expected a JPEG, PNG, WebP or GIF image")
}

func loadImage(ctx context.Context, src string) (string, error) {
	if strings.HasPrefix(src, "data:image/") {
		prefix, encoded, ok := strings.Cut(src, ",")
		if !ok || !strings.HasSuffix(prefix, ";base64") || len(encoded) > base64.StdEncoding.EncodedLen(maxImageSize) {
			return "", errors.New("invalid or oversized image data URL")
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return "", errors.New("invalid image base64")
		}
		return imageData(raw)
	}
	if !publicURL(src) {
		return "", errors.New("expected a public image URL or data URL")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", src, nil)
	if err != nil {
		return "", errors.New("invalid image URL")
	}
	res, err := imageReader.Do(req)
	if err != nil {
		return "", errors.New("image download failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", errors.New("image URL did not return HTTP 200")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxImageSize+1))
	if err != nil {
		return "", errors.New("image download interrupted")
	}
	return imageData(raw)
}

func readToolInput(w http.ResponseWriter, r *http.Request) (object, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if typ != "multipart/form-data" {
		return readObject(r.Body)
	}
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	args := object{}
	var images []any
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		key := part.FormName()
		raw, err := io.ReadAll(io.LimitReader(part, maxImageSize+1))
		part.Close()
		if err != nil || len(raw) > maxImageSize {
			return nil, errors.New("invalid or oversized form field")
		}
		if key == "image" || key == "image[]" {
			if len(images) >= 8 {
				return nil, errors.New("supply at most 8 images")
			}
			val := string(raw)
			if part.FileName() != "" {
				val, err = imageData(raw)
				if err != nil {
					return nil, err
				}
			}
			images = append(images, val)
		} else if part.FileName() != "" {
			return nil, errors.New("unsupported file field")
		} else {
			args[key] = string(raw)
		}
	}
	if len(images) > 0 {
		if len(images) == 1 {
			args["image"] = images[0]
		} else {
			args["image"] = images
		}
	}
	return args, nil
}
