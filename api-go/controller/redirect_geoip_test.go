package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cloakcache"
	"demosite-api/pkg/geoip"

	"github.com/gin-gonic/gin"
)

type slowStubProvider struct {
	calls atomic.Int64
	delay time.Duration
}

func (p *slowStubProvider) Name() string { return "slow-stub" }
func (p *slowStubProvider) Lookup(ctx context.Context, ip string) (*geoip.IPInfo, error) {
	p.calls.Add(1)
	select {
	case <-time.After(p.delay):
		return &geoip.IPInfo{IP: ip, Country: "US", City: "LA", ISP: "TestISP", IPType: "residential"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestExtractCFCountry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origDet := clientip.Default()
	t.Cleanup(func() { clientip.SetDefault(origDet) })

	cases := []struct {
		name string
		mode clientip.Mode
		cfIP string
		cfCC string
		want string
	}{
		{"cloudflare mode valid US", clientip.ModeCloudflare, "1.2.3.4", "us", "US"},
		{"cloudflare mode valid JP", clientip.ModeCloudflare, "1.2.3.4", "JP", "JP"},
		{"direct mode rejects forged CF header", clientip.ModeDirect, "1.2.3.4", "US", ""},
		{"nginx mode rejects forged CF header", clientip.ModeNginx, "1.2.3.4", "US", ""},
		{"auto mode rejects forged CF header", clientip.ModeAuto, "1.2.3.4", "US", ""},
		{"cloudflare mode no CF-Connecting-IP ignored", clientip.ModeCloudflare, "", "US", ""},
		{"cloudflare mode unknown XX ignored", clientip.ModeCloudflare, "1.2.3.4", "XX", ""},
		{"cloudflare mode tor T1 ignored", clientip.ModeCloudflare, "1.2.3.4", "T1", ""},
		{"cloudflare mode invalid length ignored", clientip.ModeCloudflare, "1.2.3.4", "USA", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clientip.SetDefault(clientip.New(tc.mode))
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req := httptest.NewRequest(http.MethodGet, "/abc", nil)
			if tc.cfIP != "" {
				req.Header.Set("CF-Connecting-IP", tc.cfIP)
			}
			if tc.cfCC != "" {
				req.Header.Set("CF-IPCountry", tc.cfCC)
			}
			c.Request = req
			if got := extractCFCountry(c); got != tc.want {
				t.Fatalf("extractCFCountry(mode=%s) = %q, want %q", tc.mode, got, tc.want)
			}
		})
	}
}

func TestCollectVisitorInfoSkipsSyncGeoIPWhenCloakDoesNotNeedGeoIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origDet := clientip.Default()
	clientip.SetDefault(clientip.New(clientip.ModeCloudflare))
	t.Cleanup(func() { clientip.SetDefault(origDet) })

	// 1. 注入一个慢速(2 秒)外部 GeoIP provider
	origGeo := geoip.Default()
	slowProv := &slowStubProvider{delay: 2 * time.Second}
	mgr := geoip.NewManager(geoip.Options{
		Providers: []geoip.Provider{slowProv},
		Timeout:   3 * time.Second,
	})
	geoip.SetDefault(mgr)
	t.Cleanup(func() { geoip.SetDefault(origGeo) })

	// 2. 注入一个空斗篷快照(GeoIPNone)
	origCloak := cloakcache.Default()
	emptyDB := newFakeGormDB(t, &fakeDBState{})
	cc, err := cloakcache.New(emptyDB, time.Hour)
	if err != nil {
		t.Fatalf("cloakcache.New failed: %v", err)
	}
	cloakcache.SetDefault(cc)
	t.Cleanup(func() {
		cc.Stop()
		cloakcache.SetDefault(origCloak)
	})

	ctl := &RedirectController{DB: emptyDB}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/abc", nil)
	req.RemoteAddr = "8.8.8.8:12345"
	req.Header.Set("CF-Connecting-IP", "8.8.8.8")
	req.Header.Set("CF-IPCountry", "US")
	c.Request = req

	link := &model.Link{ID: 1, ShortCode: "abc", IPHighPrecision: true}

	start := time.Now()
	visitor, needsAsync := ctl.collectVisitorInfo(c, link)
	elapsed := time.Since(start)

	if elapsed > 100*time.Millisecond {
		t.Fatalf("无需 GeoIP 斗篷的短链不应同步等待慢速 GeoIP,实际耗时 %v", elapsed)
	}
	if !needsAsync {
		t.Fatal("缓存未命中且跳过同步查询时,needsAsyncGeoIP 应为 true")
	}
	if slowProv.calls.Load() != 0 {
		t.Fatalf("热路径不应同步调用外部 GeoIP,实际调用 %d 次", slowProv.calls.Load())
	}
	if visitor.Country != "US" {
		t.Fatalf("应顺手复用 CF-IPCountry=US,实际 %q", visitor.Country)
	}
}
