package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

// degradeGate 降级状态机：passthrough/append 模式下某个 system 模板被上游内容策略
// 拦截时，把**该 system 模板对应的指纹**降级到 Degraded 中性提示词直到次日 00:00 CST。
//
// 为什么要按 system 指纹分桶而不是全局一把锁：
// 旧实现用单个全局 until——任何一个客户端（例如工具 A）注入的特殊模板句触发一次误报，
// 就会把网关下所有客户端（工具 B/C/D）的 system 在接下来最长 24 小时内全部替换成
// Degraded，导致不相关用户的角色设定与工具指令静默失效。按 system 指纹分桶后，
// 只有真的命中审核的那段 system 被降级，其他 system 指纹的请求照常透传。
//
// 状态机：进程内存、重启清零；过期桶在访问时惰性清理，map 规模以「近期触发过误报的
// 不同 system 模板数」为上界（实际场景极小，另设 maxDegradeBuckets 防异常流量撑大内存）。
type degradeGate struct {
	mu      sync.Mutex
	buckets map[string]time.Time // system 指纹 → 降级截止时刻
}

const maxDegradeBuckets = 1024

// systemFingerprint 从请求体提取客户端原始 system/developer 内容的指纹。
// 对 prompt 改写前的 body 调用；无 system 消息时返回空串（对应桶为 ""）。
func systemFingerprint(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var obj struct {
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &obj); err != nil {
		return ""
	}
	var parts []string
	for _, m := range obj.Messages {
		r := strings.ToLower(strings.TrimSpace(m.Role))
		if r != "system" && r != "developer" {
			continue
		}
		parts = append(parts, r+":"+string(m.Content))
	}
	if len(parts) == 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:16])
}

// Active 报告当前是否存在任意一个处于降级期内的桶（兼容无参观测与测试断言）。
// 请求路由请使用 ActiveFor(sysFp) 按当前请求的 system 指纹裁决。
func (g *degradeGate) Active() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for k, until := range g.buckets {
		if now.Before(until) {
			return true
		}
		delete(g.buckets, k)
	}
	return false
}

// ActiveFor 报告指定 system 指纹当前是否处于降级期。
func (g *degradeGate) ActiveFor(sysFp string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	until, ok := g.buckets[sysFp]
	if !ok {
		return false
	}
	if time.Now().Before(until) {
		return true
	}
	delete(g.buckets, sysFp)
	return false
}

// Trigger 触发降级直到次日 00:00 CST（记入空指纹桶，供单元测试直接驱动状态机）。
func (g *degradeGate) Trigger() {
	g.TriggerFor("")
}

// TriggerFor 触发指定 system 指纹降级直到次日 00:00 CST；已在降级期内不续期。
func (g *degradeGate) TriggerFor(sysFp string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.buckets == nil {
		g.buckets = make(map[string]time.Time)
	}
	now := time.Now()
	// 顺带清理已过期桶；极端情况下桶数达上限时直接清空最旧的过期项即可，无需复杂堆排序。
	if len(g.buckets) >= maxDegradeBuckets {
		for k, until := range g.buckets {
			if !now.Before(until) {
				delete(g.buckets, k)
			}
		}
	}
	if until, ok := g.buckets[sysFp]; ok && now.Before(until) {
		return
	}
	g.buckets[sysFp] = nextMidnightCST(now)
}

// nextMidnightCST 返回 now 之后最近的 Asia/Shanghai 00:00 时刻（纯函数，方便单测）。
//
// 边界语义：
//   - 23:59 → 次日 00:00（几秒后）
//   - 00:00 → 次日 00:00（刚过 00:00，下个零点是次日）
//
// 用固定 +08:00 偏移计算，避免依赖系统时区配置（容器/宿主机时区不确定）。
func nextMidnightCST(now time.Time) time.Time {
	cst := time.FixedZone("CST", 8*60*60)
	y, m, d := now.In(cst).Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, cst)
	for !midnight.After(now) {
		midnight = midnight.Add(24 * time.Hour)
	}
	return midnight
}
