// Package livecfg 运行期可变配置的并发安全持有者。
//
// 背景：进程启动时读入的配置是普通字段（读多写零），但管理面板允许在线改配置，
// 于是少量"可热生效"的字段需要有并发安全的读写点。此处用不可变快照 + atomic 指针：
// 读方 Load 拿到一致视图，写方 Store 整体替换，无锁无数据竞争。
//
// 只承载**读路径深、热改需求强**的少数字段；池参数/排程参数等各有既有 setter
// （pool.SetBreaker、scheduler.Reconfigure 等），不重复收编到这里。
package livecfg

import (
	"strings"
	"sync/atomic"
	"time"
)

const DefaultMaxPayloadBytes = 64 << 20

// ChatLimit 按网关实例共享，独立于账号池的在途租约。
type ChatLimit struct {
	PerMin        int `json:"per_min"`
	Burst         int `json:"burst"`
	MaxConcurrent int `json:"max_concurrent"`
}

// Snapshot 一次读取的不可变配置视图。
type Snapshot struct {
	InboundChatLimit     ChatLimit
	MaxPayloadBytes      int64
	APIKey               string              // 网关/面板共同鉴权密钥；空 = 不鉴权
	SoftCooldown         time.Duration       // 429 软冷却基数（<=0 时调用方回退内置默认）
	SanitizeFingerprints bool                // 出站请求体指纹脱敏
	RecordClientInfo     bool                // 请求日志是否记录调用来源（客户端 IP / UA）
	HiddenModels         map[string]struct{} // 精确隐藏的模型 id（已归一化为 "cn:x"/"global:x" 全量形式）；nil = 不隐藏
	ModelAliases         map[string]string   // 只读；精确匹配优先，其次匹配最长前缀
	// GlobalEnabled global realm 路由开关（config global.enabled）。指针而非裸 bool：
	// 区分「本快照未设置（nil → 回退静态装配值）」与「显式关闭（false）」。
	GlobalEnabled *bool
	// PromptMode "passthrough" / "custom" / "append"。空串 = 本快照未设置（回退静态装配值）。
	PromptMode string
	// PromptText custom/append 模式注入的提示词文本；PromptMode 非空时即本快照的权威值。
	PromptText string
}

// ResolveAlias 只做一次替换，避免循环映射。显式地区前缀始终由调用方决定。
func (s Snapshot) ResolveAlias(name string) string {
	if strings.HasPrefix(name, "cn:") || strings.HasPrefix(name, "global:") || name == "" {
		return name
	}
	if target := s.ModelAliases[name]; target != "" {
		return target
	}
	longest, result := -1, name
	for pattern, target := range s.ModelAliases {
		if prefix, ok := strings.CutSuffix(pattern, "*"); ok && len(prefix) > longest && strings.HasPrefix(name, prefix) {
			longest, result = len(prefix), target
		}
	}
	return result
}

// Holder 原子持有当前快照。
type Holder struct {
	p atomic.Pointer[Snapshot]
}

// New 以初始快照构建。
func New(s Snapshot) *Holder {
	h := &Holder{}
	h.Store(s)
	return h
}

// Load 返回当前快照（Holder 为 nil 或从未 Store 时返回零值快照，调用方无需判空）。
func (h *Holder) Load() Snapshot {
	if h == nil {
		return Snapshot{}
	}
	if s := h.p.Load(); s != nil {
		return *s
	}
	return Snapshot{}
}

// Store 整体替换快照。
func (h *Holder) Store(s Snapshot) { h.p.Store(&s) }

// NormalizeHiddenModels 把用户配置的 hidden 条目归一化为精确 id 集合。
//
// 条目带合法 "cn:"/"global:" 前缀 → 只隐藏该域；裸名 → 两域都隐藏。
// 大小写敏感（与 internal/server.resolveModel 的前缀规则对称：取第一个 ":",
// 前段恰为 "cn"/"global" 才剥离）。返回的 map 只读共享，调用方不得修改。
func NormalizeHiddenModels(hidden []string) map[string]struct{} {
	if len(hidden) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(hidden)*2)
	for _, m := range hidden {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if prefix, bare, ok := strings.Cut(m, ":"); ok && (prefix == "cn" || prefix == "global") {
			out[prefix+":"+bare] = struct{}{}
		} else {
			out["cn:"+m] = struct{}{}
			out["global:"+m] = struct{}{}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
