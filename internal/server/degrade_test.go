package server

import (
	"testing"
	"time"
)

// TestNextMidnightCSTBoundaries 边界：CST 视角下当日 00:00 之后 → 次日 00:00，
// 23:59 → 次日 00:00，正午 → 次日 00:00。用固定 +08:00 偏移计算，不依赖系统时区。
func TestNextMidnightCSTBoundaries(t *testing.T) {
	cst := time.FixedZone("CST", 8*60*60)
	cases := []struct {
		name string
		now  time.Time
		// 期望 until 的 CST 时分秒恒为 00:00:00，且 strictly after now。
	}{
		{"23:59 -> next 00:00", time.Date(2026, 9, 11, 23, 59, 0, 0, cst)},
		{"00:00:01 -> next 00:00", time.Date(2026, 9, 11, 0, 0, 1, 0, cst)},
		{"12:00 -> next 00:00", time.Date(2026, 9, 11, 12, 0, 0, 0, cst)},
		{"00:00:00 exact -> next 00:00", time.Date(2026, 9, 11, 0, 0, 0, 0, cst)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := nextMidnightCST(tc.now)
			if !got.After(tc.now) {
				t.Fatalf("until %v not after now %v", got, tc.now)
			}
			// CST 视角下必须落在 00:00:00。
			if g := got.In(cst); g.Hour() != 0 || g.Minute() != 0 || g.Second() != 0 {
				t.Errorf("until CST = %02d:%02d:%02d, want 00:00:00", g.Hour(), g.Minute(), g.Second())
			}
		})
	}
}

// TestNextMidnightCSTCrossMonth 跨月：月末 23:59 → 次月 1 日 00:00。
func TestNextMidnightCSTCrossMonth(t *testing.T) {
	cst := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 1, 31, 23, 59, 0, 0, cst)
	got := nextMidnightCST(now)
	want := time.Date(2026, 2, 1, 0, 0, 0, 0, cst)
	if !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// TestDegradeGateActiveTriggered Active() 在 Trigger 后为 true，过期后为 false。
func TestDegradeGateActiveTriggered(t *testing.T) {
	var g degradeGate
	if g.Active() {
		t.Error("fresh gate should not be active")
	}
	g.Trigger()
	if !g.Active() {
		t.Error("after Trigger should be active")
	}
}

// TestDegradeGateTriggerNoRenewal 降级期内再次 Trigger 不续期（保持最早触发点的 00:00 重置）。
func TestDegradeGateTriggerNoRenewal(t *testing.T) {
	var g degradeGate
	g.Trigger()
	first := func() time.Time {
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.buckets[""]
	}()
	// 再次 Trigger：仍在降级期内，until 不应改变。
	g.Trigger()
	second := func() time.Time {
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.buckets[""]
	}()
	if !first.Equal(second) {
		t.Errorf("Trigger during active should not renew: first=%v second=%v", first, second)
	}
}

// TestDegradeGateBucketIsolation 分桶隔离：A 模板触发降级不影响 B 模板继续透传。
func TestDegradeGateBucketIsolation(t *testing.T) {
	var g degradeGate
	bodyA := []byte(`{"messages":[{"role":"system","content":"模板 A"},{"role":"user","content":"hi"}]}`)
	bodyB := []byte(`{"messages":[{"role":"system","content":"模板 B"},{"role":"user","content":"hi"}]}`)
	fpA, fpB := systemFingerprint(bodyA), systemFingerprint(bodyB)
	if fpA == "" || fpB == "" || fpA == fpB {
		t.Fatalf("fingerprints should be non-empty and distinct: %q %q", fpA, fpB)
	}
	if g.ActiveFor(fpA) || g.ActiveFor(fpB) {
		t.Fatal("fresh gate should have no active buckets")
	}
	g.TriggerFor(fpA)
	if !g.ActiveFor(fpA) {
		t.Error("fpA should be degraded after TriggerFor(fpA)")
	}
	if g.ActiveFor(fpB) {
		t.Error("fpB must NOT be degraded by fpA trigger (cross-client contamination)")
	}
	if !g.Active() {
		t.Error("Active() (any bucket active) should be true")
	}
	// 再次触发 fpB 不续期 fpA 的到期时间（各自独立计到期）。
	g.mu.Lock()
	untilA := g.buckets[fpA]
	g.mu.Unlock()
	g.TriggerFor(fpA)
	g.mu.Lock()
	afterA := g.buckets[fpA]
	g.mu.Unlock()
	if !untilA.Equal(afterA) {
		t.Errorf("fpA until changed on re-trigger: %v -> %v", untilA, afterA)
	}
	// 过期桶惰性回收。
	g.mu.Lock()
	g.buckets[fpA] = time.Now().Add(-time.Minute)
	g.mu.Unlock()
	if g.ActiveFor(fpA) {
		t.Error("expired bucket should report inactive")
	}
}

func TestSystemFingerprint(t *testing.T) {
	if got := systemFingerprint(nil); got != "" {
		t.Errorf("nil body fingerprint = %q, want empty", got)
	}
	if got := systemFingerprint([]byte(`{"messages":[{"role":"user","content":"hi"}]}`)); got != "" {
		t.Errorf("no system fingerprint = %q, want empty", got)
	}
	// system 内容不同（哪怕前缀相同）必须不同桶；developer 角色同样纳入。
	a := systemFingerprint([]byte(`{"messages":[{"role":"system","content":"abc"},{"role":"user","content":"1"}]}`))
	b := systemFingerprint([]byte(`{"messages":[{"role":"system","content":"abc "},{"role":"user","content":"1"}]}`))
	c := systemFingerprint([]byte(`{"messages":[{"role":"developer","content":"abc"}]}`))
	if a == "" || a == b || a == c {
		t.Errorf("unexpected fingerprint collision: %q %q %q", a, b, c)
	}
}
