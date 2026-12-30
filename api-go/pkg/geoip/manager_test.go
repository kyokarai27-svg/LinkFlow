package geoip

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type stubProvider struct {
	name  string
	calls atomic.Int64
	fn    func(ctx context.Context, ip string) (*IPInfo, error)
}

func (s *stubProvider) Name() string { return s.name }
func (s *stubProvider) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	s.calls.Add(1)
	return s.fn(ctx, ip)
}

func TestCircuitBreakerTripsImmediatelyOn429AndQuota(t *testing.T) {
	p429 := &stubProvider{
		name: "p429",
		fn: func(ctx context.Context, ip string) (*IPInfo, error) {
			return nil, errors.New("http 429: Rate limit exceeded")
		},
	}
	pQuota := &stubProvider{
		name: "pquota",
		fn: func(ctx context.Context, ip string) (*IPInfo, error) {
			return nil, errors.New("http 429: Daily quota exceeded")
		},
	}
	pOK := &stubProvider{
		name: "pok",
		fn: func(ctx context.Context, ip string) (*IPInfo, error) {
			return &IPInfo{IP: ip, Country: "US", ISP: "Cloudflare"}, nil
		},
	}

	mgr := NewManager(Options{
		Providers: []Provider{p429, pQuota, pOK},
		Strategy:  StrategyPriority,
		Timeout:   time.Second,
	})
	defer mgr.Stop()

	// 第一次查询:p429 和 pQuota 各自撞一次并立即熔断,落到 pOK 成功
	info, err := mgr.LookupWithPrecision("8.8.8.8", true)
	if err != nil || info == nil || info.Country != "US" || info.Provider != "pok" {
		t.Fatalf("首次查询应回落到 pok,实际 info=%+v err=%v", info, err)
	}
	if p429.calls.Load() != 1 || pQuota.calls.Load() != 1 || pOK.calls.Load() != 1 {
		t.Fatalf("首次调用次数异常: p429=%d pQuota=%d pOK=%d", p429.calls.Load(), pQuota.calls.Load(), pOK.calls.Load())
	}

	status := mgr.CircuitStatus()
	if !status["p429"].Open || status["p429"].Reason != "rate_limited" {
		t.Fatalf("p429 应立即进入 rate_limited 熔断: %+v", status["p429"])
	}
	if !status["pquota"].Open || status["pquota"].Reason != "quota_or_auth" {
		t.Fatalf("pquota 应立即进入 quota_or_auth 熔断: %+v", status["pquota"])
	}
	if status["pok"].Open {
		t.Fatalf("健康源 pok 不应熔断: %+v", status["pok"])
	}

	// 第二次查全新 IP:已熔断的 p429 与 pQuota 必须被直接跳过(调用次数不增加)
	info2, err := mgr.LookupWithPrecision("1.1.1.1", true)
	if err != nil || info2 == nil || info2.Provider != "pok" {
		t.Fatalf("第二次查询应直走 pok,实际 info=%+v err=%v", info2, err)
	}
	if p429.calls.Load() != 1 || pQuota.calls.Load() != 1 || pOK.calls.Load() != 2 {
		t.Fatalf("熔断源不应被重复调用: p429=%d pQuota=%d pOK=%d", p429.calls.Load(), pQuota.calls.Load(), pOK.calls.Load())
	}
}

func TestCircuitBreakerTripsAfter3TransientErrorsAndRecoversAfterCooldown(t *testing.T) {
	var failFirst atomic.Bool
	failFirst.Store(true)

	pFlaky := &stubProvider{
		name: "flaky",
		fn: func(ctx context.Context, ip string) (*IPInfo, error) {
			if failFirst.Load() {
				return nil, errors.New("context deadline exceeded")
			}
			return &IPInfo{IP: ip, Country: "JP"}, nil
		},
	}
	pBackup := &stubProvider{
		name: "backup",
		fn: func(ctx context.Context, ip string) (*IPInfo, error) {
			return &IPInfo{IP: ip, Country: "US"}, nil
		},
	}

	var mu sync.Mutex
	fakeNow := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

	mgr := NewManager(Options{
		Providers: []Provider{pFlaky, pBackup},
		Strategy:  StrategyPriority,
		Timeout:   time.Second,
	})
	defer mgr.Stop()
	mgr.nowFn = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return fakeNow
	}

	// 前 2 次瞬时失败不触发熔断
	_, _ = mgr.LookupWithPrecision("1.0.0.1", true)
	_, _ = mgr.LookupWithPrecision("1.0.0.2", true)
	if mgr.CircuitStatus()["flaky"].Open {
		t.Fatal("瞬时错误未达 3 次不应触发熔断")
	}

	// 第 3 次瞬时失败触发 2 分钟熔断
	_, _ = mgr.LookupWithPrecision("1.0.0.3", true)
	st := mgr.CircuitStatus()["flaky"]
	if !st.Open || st.Reason != "consecutive_errors" {
		t.Fatalf("连续 3 次瞬时失败后应触发熔断: %+v", st)
	}

	// 冷却期内直接跳过 flaky
	_, _ = mgr.LookupWithPrecision("1.0.0.4", true)
	if pFlaky.calls.Load() != 3 {
		t.Fatalf("冷却期内不应调用 flaky,实际调用 %d 次", pFlaky.calls.Load())
	}

	// 推进时钟越过 2 分钟冷却期,并让 flaky 恢复正常 → 半开探测成功并关闭熔断
	failFirst.Store(false)
	mu.Lock()
	fakeNow = fakeNow.Add(3 * time.Minute)
	mu.Unlock()

	info, err := mgr.LookupWithPrecision("1.0.0.5", true)
	if err != nil || info == nil || info.Provider != "flaky" || info.Country != "JP" {
		t.Fatalf("冷却期满后半开探测应命中已恢复的 flaky,实际 info=%+v err=%v", info, err)
	}
	stAfter := mgr.CircuitStatus()["flaky"]
	if stAfter.Open || stAfter.ConsecutiveFails != 0 {
		t.Fatalf("探测成功后应关闭熔断并清零连续失败数: %+v", stAfter)
	}
}

func TestSingleflightDeduplicatesConcurrentLookups(t *testing.T) {
	pSlow := &stubProvider{
		name: "slow",
		fn: func(ctx context.Context, ip string) (*IPInfo, error) {
			time.Sleep(40 * time.Millisecond)
			return &IPInfo{IP: ip, Country: "DE"}, nil
		},
	}

	mgr := NewManager(Options{
		Providers: []Provider{pSlow},
		Strategy:  StrategyPriority,
		Timeout:   time.Second,
	})
	defer mgr.Stop()

	const workers = 20
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			info, err := mgr.LookupWithPrecision("9.9.9.9", true)
			if err != nil {
				errs <- err
				return
			}
			if info.Country != "DE" {
				errs <- errors.New("unexpected country: " + info.Country)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发查询失败: %v", err)
	}
	if calls := pSlow.calls.Load(); calls != 1 {
		t.Fatalf("同 IP 并发 20 次未命中应通过 singleflight 合并为 1 次外部请求,实际 %d 次", calls)
	}
}

func TestLookupCacheOnlyNeverCallsExternalProvider(t *testing.T) {
	p := &stubProvider{
		name: "ext",
		fn: func(ctx context.Context, ip string) (*IPInfo, error) {
			return &IPInfo{IP: ip, Country: "SG"}, nil
		},
	}
	mgr := NewManager(Options{
		Providers: []Provider{p},
		Timeout:   time.Second,
	})
	defer mgr.Stop()

	if info, ok := mgr.LookupCacheOnlyWithPrecision("8.8.4.4", true); ok || info != nil {
		t.Fatalf("未缓存 IP 不应命中: ok=%v info=%+v", ok, info)
	}
	if p.calls.Load() != 0 {
		t.Fatalf("LookupCacheOnly 绝不能调用外部 provider,实际调用 %d 次", p.calls.Load())
	}

	// 先查一次写入 L1 + /24 代表值
	if _, err := mgr.LookupWithPrecision("8.8.4.4", true); err != nil {
		t.Fatalf("预热失败: %v", err)
	}
	// 同 /24 段的另一个 IP 用低精度只查缓存应直接命中且不增加外部调用
	info, ok := mgr.LookupCacheOnlyWithPrecision("8.8.4.99", false)
	if !ok || info == nil || info.Country != "SG" || info.IP != "8.8.4.99" {
		t.Fatalf("低精度应命中同 /24 代表值缓存并保留真实 IP,实际 ok=%v info=%+v", ok, info)
	}
	if p.calls.Load() != 1 {
		t.Fatalf("缓存命中不应触发额外外部调用,实际 %d 次", p.calls.Load())
	}
}
