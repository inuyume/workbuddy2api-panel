package reqlog

import (
	"net"
	"regexp"
	"strings"
)

// The reason is selected locally. Never derive display text by trimming an
// upstream error: even a short error can contain a prompt or a bearer token.
var failureReasons = map[string]string{
	"invalid_api_key":       "网关密钥缺失或错误",
	"invalid_request_error": "请求格式或参数错误",
	"inbound_limit":         "网关速率或在途对话已达上限",
	"request_too_large":     "请求体超过网关上限",
	"upstream_auth":         "上游拒绝鉴权，未确认凭证过期",
	"access_expired":        "上游访问凭证已过期",
	"session_revoked":       "授权已撤销，请重新登录",
	"session_dead":          "上游会话已失效，请重新登录",
	"refresh_failed":        "刷新失败，请检查凭证与写入权限",
	"account_restricted":    "上游明确限制账号（11140）",
	"account_fault":         "上游账号未激活或不可用",
	"soft_rate":             "上游限流，请稍后重试",
	"hard_credit":           "上游积分不足",
	"upstream_busy":         "上游队列已满",
	"upstream_timeout":      "上游响应超时",
	"transport":             "连接上游失败",
	"upstream_parse":        "无法解析上游响应",
	"upstream_stream":       "上游流为空、异常或未完成",
	"interrupted":           "请求已中断",
	"model_blocked":         "账号无此模型权限或模型不可用",
	"model_unavailable":     "模型不可用",
	"no_healthy_account":    "当前没有可用账号",
	"owner_unavailable":     "原视频账号不可用",
	"prompt_too_long":       "输入超过模型窗口",
	"image_invalid":         "上游拒绝图片输入",
	"bad_params":            "上游拒绝请求参数",
	"content_blocked":       "上游内容检查未通过",
	"channel_refused":       "上游拒绝请求渠道",
	"waf_block":             "上游防火墙拒绝请求",
	"not_found":             "上游资源不存在",
	"server":                "上游服务异常",
	"client":                "上游拒绝请求",
	"gateway_error":         "网关处理失败",
	"tool_limit":            "托管工具调用已达上限",
	"tool_arguments":        "托管工具参数错误",
	"task_not_found":        "视频任务不存在",
	"video_tracking_failed": "保存视频回执失败，请勿重复提交",
	"invalid_image_result":  "上游图片结果不完整",
	"image_download_failed": "下载生成图片失败",
	"storage_unavailable":   "任务存储不可用",
	"storage_error":         "读取任务记录失败",
	"catalog_unavailable":   "上游模型目录不可用",
	"search_failed":         "上游搜索失败",
	"tool_unavailable":      "上游工具不可用",
	"generation_failed":     "视频生成失败",
}

func FailureReason(kind string) string { return failureReasons[kind] }

var secret = regexp.MustCompile(`(?i)bearer\s|authorization|cookie|api[_-]?key|access[_-]?token|refresh[_-]?token|\bsk-[a-z0-9_-]{6,}|://|[?&=\r\n]|eyJ[A-Za-z0-9_-]+\.`)
var identifier = regexp.MustCompile(`^[\pL\pN._:/@+-]+$`)

// Apply the same boundary to client-controlled labels and legacy rows.
func SafeLabel(s string) string {
	if len(s) > 256 || secret.MatchString(s) {
		return ""
	}
	return s
}

func SafeID(s string) string {
	if len(s) > 256 || !identifier.MatchString(s) {
		return ""
	}
	return SafeLabel(s)
}

func (e Event) Sanitized() Event {
	e.FailureReason = FailureReason(e.FailureKind)
	if e.OK || e.FailureReason == "" {
		e.FailureKind, e.FailureReason = "", ""
	}
	e.Model = SafeID(e.Model)
	e.Account = SafeLabel(e.Account)
	e.RequestID = SafeID(e.RequestID)
	e.UserAgent = SafeLabel(e.UserAgent)
	if net.ParseIP(e.ClientIP) == nil {
		e.ClientIP = ""
	}
	if strings.HasPrefix(e.Path, "/v1/videos/") && e.Path != "/v1/videos/tasks" && e.Path != "/v1/videos/generations" {
		e.Path = "/v1/videos/{id}"
	}
	if e.Path != "/v1/videos/{id}" {
		e.Path = SafeID(e.Path)
	}
	switch e.Outcome {
	case OutcomeSuccess, OutcomeHTTPError, OutcomeStreamError, OutcomeInterrupted, "":
	default:
		e.Outcome = ""
	}
	return e
}
