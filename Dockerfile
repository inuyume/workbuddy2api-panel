# syntax=m.daocloud.io/docker.io/docker/dockerfile:1

# ===== 前端构建阶段 =====
FROM m.daocloud.io/docker.io/library/node:22-alpine AS web-build
WORKDIR /web
COPY internal/panel/web/package.json internal/panel/web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY internal/panel/web/ ./
RUN npm run build

# ===== Go 构建阶段 =====
FROM m.daocloud.io/docker.io/library/golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./

ENV GOPROXY=https://goproxy.cn,direct \
    GOSUMDB=sum.golang.google.cn

RUN go env -w GOPROXY="$GOPROXY" GOSUMDB="$GOSUMDB" \
 && go env GOPROXY GOSUMDB \
 && go mod download

COPY . .
COPY --from=web-build /web/dist/ internal/panel/web/dist/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/wb2api ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/signin_bin ./cmd/signin \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/login ./cmd/login \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/credit ./cmd/credit

# ===== 运行阶段 =====
FROM m.daocloud.io/docker.io/library/alpine:3.20

# 国内 apk 源 + 强制升级 openssh 到 3.20 分支修复版（>=9.7_p1-r6），规避 CVE-2026-123158
RUN sed -i \
      -e 's#http://dl-cdn.alpinelinux.org/alpine#https://mirrors.tuna.tsinghua.edu.cn/alpine#g' \
      -e 's#https://dl-cdn.alpinelinux.org/alpine#https://mirrors.tuna.tsinghua.edu.cn/alpine#g' \
      /etc/apk/repositories \
 && apk add --no-cache --upgrade \
      wget ca-certificates tzdata python3 bash \
 && apk upgrade --no-cache \
 && apk add --no-cache --upgrade openssh>=9.7_p1-r6 \
 && apk del openssh \
 && adduser -D -u 10001 app \
 && mkdir -p /app/auths /app/data \
 && chown -R app:app /app

WORKDIR /app

COPY --from=build /out/wb2api /app/wb2api
COPY --from=build /out/signin_bin /app/signin_bin
COPY --from=build /out/login /app/login
COPY --from=build /out/credit /app/credit
COPY login.sh signin.sh credit.sh /app/
COPY scripts/probe_active.py /app/scripts/probe_active.py

RUN sed -i 's/\r$//' /app/login.sh /app/signin.sh /app/credit.sh \
 && chmod 755 /app/login.sh /app/signin.sh /app/credit.sh

COPY config.example.json /app/config.json
USER app
EXPOSE 7863

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s \
  CMD wget -qO- http://127.0.0.1:7863/healthz || exit 1

ENTRYPOINT ["/app/wb2api", "-config", "/app/config.json"]
