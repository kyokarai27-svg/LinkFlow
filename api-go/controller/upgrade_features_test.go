package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"demosite-api/middleware"
	"demosite-api/model"
	"demosite-api/pkg/clickbuffer"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cloakcache"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/platformcfg"
	"demosite-api/pkg/s3client"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSanitizeClickLogNormalizesASNAndRunes(t *testing.T) {
	entry := model.ClickLog{
		ASN:     "AS55836 Reliance Jio Infocomm Limited",
		City:    strings.Repeat("上海", 60), // 120 runes > 80
		Country: "US",
	}
	clickbuffer.SanitizeClickLog(&entry)
	if entry.ASN != "AS55836" {
		t.Fatalf("expected ASN=AS55836, got %q", entry.ASN)
	}
	if len([]rune(entry.City)) != 80 {
		t.Fatalf("expected City truncated to 80 runes, got %d", len([]rune(entry.City)))
	}
	if geoip.NormalizeASN("15169") != "AS15169" {
		t.Fatalf("expected pure digits normalized to AS15169, got %q", geoip.NormalizeASN("15169"))
	}
	if got := geoip.TruncateRunes("你好世界abc", 3); got != "你好世" {
		t.Fatalf("expected rune-safe truncation '你好世', got %q", got)
	}
}

type stubFailGeoProvider struct {
	name string
	err  error
}

func (s *stubFailGeoProvider) Name() string { return s.name }
func (s *stubFailGeoProvider) Lookup(_ context.Context, _ string) (*geoip.IPInfo, error) {
	return nil, s.err
}

func TestGeoIPDisabledAndCircuitReset(t *testing.T) {
	disabledMgr := geoip.NewManager(geoip.Options{Disabled: true})
	defer disabledMgr.Stop()
	if got := disabledMgr.Providers(); len(got) != 0 {
		t.Fatalf("disabled manager should have 0 providers, got %v", got)
	}
	if _, err := disabledMgr.Lookup("8.8.8.8"); err != geoip.ErrDisabled {
		t.Fatalf("expected ErrDisabled, got %v", err)
	}

	mgr := geoip.NewManager(geoip.Options{
		Providers: []geoip.Provider{&stubFailGeoProvider{name: "p1", err: fmt.Errorf("http 429 too many requests")}},
	})
	defer mgr.Stop()
	_, _ = mgr.Lookup("1.1.1.1")
	st := mgr.CircuitStatus()["p1"]
	if !st.Open {
		t.Fatalf("expected p1 circuit open after 429, got %+v", st)
	}
	if n := mgr.ResetCircuit("p1"); n != 1 {
		t.Fatalf("expected reset count 1, got %d", n)
	}
	if st2 := mgr.CircuitStatus()["p1"]; st2.Open {
		t.Fatalf("expected p1 circuit closed after reset, got %+v", st2)
	}
}

func TestCSVSafeCellAndRangeParsing(t *testing.T) {
	cases := map[string]string{
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+1+1":              "'+1+1",
		"-cmd":              "'-cmd",
		"@SUM(A1)":          "'@SUM(A1)",
		"normal ISP":        "normal ISP",
		"":                  "",
	}
	for in, want := range cases {
		if got := csvSafeCell(in); got != want {
			t.Fatalf("csvSafeCell(%q)=%q, want %q", in, got, want)
		}
	}
	if parseRangeDays("7d", 30) != 7 || parseRangeDays("90d", 7) != 90 || parseRangeDays("invalid", 30) != 30 {
		t.Fatalf("parseRangeDays unexpected result")
	}
	if _, ok := parseOptionalRangeSince("all"); ok {
		t.Fatalf("expected all to return ok=false")
	}
	if _, ok := parseOptionalRangeSince("24h"); !ok {
		t.Fatalf("expected 24h to return ok=true")
	}
}

func TestPackageSecurityHelpers(t *testing.T) {
	ctl := &PackageDistController{StorageDir: t.TempDir()}

	if _, err := ctl.resolveSafeStoragePath("../etc/passwd"); err == nil {
		t.Fatalf("expected path traversal rejected")
	}
	if _, err := ctl.resolveSafeStoragePath("/etc/passwd"); err == nil {
		t.Fatalf("expected absolute path rejected")
	}
	safe, err := ctl.resolveSafeStoragePath("1/demo.apk")
	if err != nil || !strings.HasSuffix(safe, filepath.Join("1", "demo.apk")) {
		t.Fatalf("expected safe relative path accepted, got %q err=%v", safe, err)
	}

	if !verifyAccessCode("", "") || !verifyAccessCode("abc", "abc") || verifyAccessCode("abc", "wrong") {
		t.Fatalf("verifyAccessCode mismatch")
	}
	if detectVisitorPlatform("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)") != "ios" {
		t.Fatalf("expected ios detection")
	}
	if detectVisitorPlatform("Mozilla/5.0 (Linux; Android 14; Pixel 8)") != "android" {
		t.Fatalf("expected android detection")
	}
	if !isInAppBrowser("Mozilla/5.0 MicroMessenger/8.0.40") || isInAppBrowser("Mozilla/5.0 Chrome/120.0") {
		t.Fatalf("in-app browser detection mismatch")
	}
	if !validateExternalPackageURL("itms-services://?action=download-manifest&url=https://a.com/m.plist") {
		t.Fatalf("expected itms-services allowed")
	}
	if validateExternalPackageURL("javascript:alert(1)") {
		t.Fatalf("expected javascript: rejected")
	}
}

// === 轻量内存 SQL 驱动桩:验证 PackageDistController 上传 / 提取码 / Range 断点续传 / 限次 / 删除清理 ===

type pkgStubState struct {
	mu                   sync.Mutex
	app                  model.AppDistribution
	assets               []model.AppPackageAsset
	nextAssetID          uint
	deletedApp           bool
	maxLimitHit          bool
	failAssetQry         error
	failAssetDelete      error
	failInstallerAppsQry error
	installLogInserts    []map[string]any
	queries              []string
	execs                []string
	updateRowsAffected   *int64
	updateErr            error
	cloakGroups          []model.CloakGroup
	cloakRules           []model.CloakRule
	cloakConds           []model.CloakCondition
}

type pkgStubConnector struct{ state *pkgStubState }

func (c *pkgStubConnector) Connect(context.Context) (driver.Conn, error) {
	return &pkgStubConn{state: c.state}, nil
}
func (c *pkgStubConnector) Driver() driver.Driver { return fakeDriver{} }

type pkgStubConn struct{ state *pkgStubState }

func (c *pkgStubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *pkgStubConn) Close() error                        { return nil }
func (c *pkgStubConn) Begin() (driver.Tx, error)           { return &pkgStubTx{}, nil }
func (c *pkgStubConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &pkgStubTx{}, nil
}

type pkgStubTx struct{}

func (t *pkgStubTx) Commit() error   { return nil }
func (t *pkgStubTx) Rollback() error { return nil }

func (c *pkgStubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	q := strings.ToLower(query)
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.queries = append(c.state.queries, q)

	switch {
	case strings.Contains(q, "from `app_distributions`") || strings.Contains(q, "from app_distributions"):
		if strings.Contains(q, "installer_storage_path") && c.state.failInstallerAppsQry != nil {
			return nil, c.state.failInstallerAppsQry
		}
		if strings.Contains(q, "count(") || strings.Contains(q, "sum(") {
			return &pkgRows{cols: []string{"cnt"}, rows: [][]driver.Value{{int64(1)}}}, nil
		}
		a := c.state.app
		if a.ID == 0 || c.state.deletedApp {
			return &pkgRows{cols: []string{"id"}}, nil
		}
		return &pkgRows{
			cols: []string{
				"id", "name", "slug", "bundle_id", "download_mode", "status", "access_code",
				"max_downloads", "total_views", "total_downloads",
				"installer_enabled", "installer_file_name", "installer_storage_path", "installer_file_size", "installer_sha256",
				"installer_downloads", "installer_telemetry_enabled", "installer_collect_fingerprint",
				"installer_collect_location", "installer_collect_phone",
				"installer_dialog_title", "installer_dialog_desc",
				"installer_dialog_title_i18n", "installer_dialog_desc_i18n",
			},
			rows: [][]driver.Value{{
				int64(a.ID), a.Name, a.Slug, a.BundleID, a.DownloadMode, a.Status, a.AccessCode,
				a.MaxDownloads, a.TotalViews, a.TotalDownloads,
				a.InstallerEnabled, a.InstallerFileName, a.InstallerStoragePath, a.InstallerFileSize, a.InstallerSHA256,
				a.InstallerDownloads, a.InstallerTelemetryEnabled, a.InstallerCollectFingerprint,
				a.InstallerCollectLocation, a.InstallerCollectPhone,
				a.InstallerDialogTitle, a.InstallerDialogDesc,
				a.InstallerDialogTitleI18n, a.InstallerDialogDescI18n,
			}},
		}, nil

	case strings.Contains(q, "from `app_package_assets`") || strings.Contains(q, "from app_package_assets"):
		if c.state.failAssetQry != nil {
			return nil, c.state.failAssetQry
		}
		rows := make([][]driver.Value, 0, len(c.state.assets))
		for _, as := range c.state.assets {
			w := as.RolloutWeight
			if w <= 0 {
				w = 100
			}
			rows = append(rows, []driver.Value{
				int64(as.ID), int64(as.AppID), as.Platform, as.Arch, as.Channel, as.Version, int64(as.VersionCode),
				as.Changelog, as.ChangelogI18n,
				as.StorageType, as.FileName, as.StoragePath, as.ExternalURL, as.FileSize, as.SHA256, as.MimeType, int64(w), as.IsActive, as.Downloads,
			})
		}
		return &pkgRows{
			cols: []string{
				"id", "app_id", "platform", "arch", "channel", "version", "version_code",
				"changelog", "changelog_i18n",
				"storage_type", "file_name", "storage_path", "external_url", "file_size", "sha256", "mime_type", "rollout_weight", "is_active", "downloads",
			},
			rows: rows,
		}, nil
	case strings.Contains(q, "from `cloak_groups`") || strings.Contains(q, "from cloak_groups"):
		rows := make([][]driver.Value, 0, len(c.state.cloakGroups))
		for _, g := range c.state.cloakGroups {
			rows = append(rows, []driver.Value{int64(g.ID), g.Name, g.IsActive, g.IsGlobal, int64(g.Priority)})
		}
		return &pkgRows{cols: []string{"id", "name", "is_active", "is_global", "priority"}, rows: rows}, nil

	case strings.Contains(q, "from `cloak_rules`") || strings.Contains(q, "from cloak_rules"):
		actionFilter := ""
		if strings.Contains(q, "action =") && len(args) > 0 {
			if s, ok := args[0].Value.(string); ok {
				actionFilter = s
			}
		}
		rows := make([][]driver.Value, 0, len(c.state.cloakRules))
		for _, r := range c.state.cloakRules {
			if actionFilter != "" && r.Action != actionFilter {
				continue
			}
			rows = append(rows, []driver.Value{
				int64(r.ID), int64(r.GroupID), r.Name, r.IsActive, int64(r.Priority), r.Action, r.SafePageUrl, r.OfferPageUrl,
			})
		}
		return &pkgRows{cols: []string{"id", "group_id", "name", "is_active", "priority", "action", "safe_page_url", "offer_page_url"}, rows: rows}, nil

	case strings.Contains(q, "from `cloak_conditions`") || strings.Contains(q, "from cloak_conditions"):
		rows := make([][]driver.Value, 0, len(c.state.cloakConds))
		for _, cond := range c.state.cloakConds {
			raw, _ := json.Marshal(cond.Values)
			rows = append(rows, []driver.Value{int64(cond.ID), int64(cond.RuleID), cond.Type, cond.Operator, raw})
		}
		return &pkgRows{cols: []string{"id", "rule_id", "type", "operator", "values"}, rows: rows}, nil

	case strings.Contains(q, "from `device_fingerprints`") || strings.Contains(q, "from device_fingerprints"):
		if strings.Contains(q, "count(") || strings.Contains(q, "sum(") {
			return &pkgRows{cols: []string{"cnt"}, rows: [][]driver.Value{{int64(1)}}}, nil
		}
		return &pkgRows{
			cols: []string{"id", "fingerprint", "user_agent", "category", "brand", "model", "device_name"},
			rows: [][]driver.Value{{int64(1), "Linux; Android 15; V2437", "Mozilla/5.0", "phone", "vivo", "V2437", "vivo T4x 5G"}},
		}, nil

	case (strings.Contains(q, "from `click_logs`") || strings.Contains(q, "from click_logs")) && !strings.Contains(q, "count(") && !strings.Contains(q, "avg(") && !strings.Contains(q, "sum(") && !strings.Contains(q, "group by"):
		t0 := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
		return &pkgRows{
			cols: []string{"id", "link_id", "short_code", "ip", "country", "asn", "ip_type", "device", "device_brand", "device_model", "device_price_tier", "device_release_year", "cloak_rule_id", "click_id", "created_at"},
			rows: [][]driver.Value{{int64(1), int64(1), "promo1", "8.8.8.8", "US", "AS15169", "hosting", "mobile", "Samsung", "Samsung Galaxy S23 Ultra", "ultra", int64(2023), int64(11), "promo1_deadbeef", t0}},
		}, nil

	case (strings.Contains(q, "from `package_install_logs`") || strings.Contains(q, "from package_install_logs")) && !strings.Contains(q, "count(") && !strings.Contains(q, "avg(") && !strings.Contains(q, "sum(") && !strings.Contains(q, "group by"):
		t1 := time.Date(2026, 12, 25, 10, 1, 0, 0, time.UTC)
		return &pkgRows{
			cols: []string{"id", "app_id", "mode", "event_type", "ip", "country", "device_model", "device_price_tier", "click_id", "version", "install_duration_ms", "created_at"},
			rows: [][]driver.Value{{int64(2), int64(1), "installer", "InstallerInstallSuccess", "8.8.8.8", "US", "Samsung Galaxy S23 Ultra", "ultra", "promo1_deadbeef", "2.0.0", int64(3200), t1}},
		}, nil

	case (strings.Contains(q, "from `conversions`") || strings.Contains(q, "from conversions")) && !strings.Contains(q, "count(") && !strings.Contains(q, "avg(") && !strings.Contains(q, "sum(") && !strings.Contains(q, "group by"):
		t2 := time.Date(2026, 12, 25, 10, 2, 0, 0, time.UTC)
		return &pkgRows{
			cols: []string{"id", "pixel_task_id", "event_type", "short_code", "click_id", "ip", "country", "device_model", "device_price_tier", "source", "created_at"},
			rows: [][]driver.Value{{int64(3), int64(1), "Purchase", "promo1", "promo1_deadbeef", "8.8.8.8", "US", "Samsung Galaxy S23 Ultra", "ultra", "s2s", t2}},
		}, nil

	case strings.Contains(q, "from `pixel_tasks`") || strings.Contains(q, "from pixel_tasks"):
		return &pkgRows{
			cols: []string{"id", "name", "token"},
			rows: [][]driver.Value{{int64(1), "MainPixel", "px_demo"}},
		}, nil

	case strings.Contains(q, "from `links`") || strings.Contains(q, "from links"):
		if strings.Contains(q, "total_links") {
			return &pkgRows{cols: []string{"total_links", "active_links", "total_clicks"}, rows: [][]driver.Value{{int64(12), int64(10), int64(999)}}}, nil
		}
		if strings.Contains(q, "count(") || strings.Contains(q, "sum(") {
			return &pkgRows{cols: []string{"cnt"}, rows: [][]driver.Value{{int64(0)}}}, nil
		}
		return &pkgRows{cols: []string{"id", "short_code", "title", "total_clicks", "conversions", "conversion_rate", "status"}}, nil

	case strings.Contains(q, "group by"):
		return &pkgRows{cols: []string{"name", "count"}}, nil

	case strings.Contains(q, "order by id desc"):
		return &pkgRows{cols: []string{"id"}}, nil

	default:
		return &pkgRows{cols: []string{"cnt"}, rows: [][]driver.Value{{int64(0)}}}, nil
	}
}

func (c *pkgStubConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	q := strings.ToLower(query)
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.execs = append(c.state.execs, q)

	switch {
	case strings.Contains(q, "insert into `app_package_assets`"):
		c.state.nextAssetID++
		colVal := make(map[string]any, len(args))
		if lp := strings.IndexByte(q, '('); lp >= 0 {
			if rp := strings.IndexByte(q[lp+1:], ')'); rp > 0 {
				cols := strings.Split(q[lp+1:lp+1+rp], ",")
				for i, rawCol := range cols {
					if i >= len(args) {
						break
					}
					col := strings.Trim(strings.TrimSpace(rawCol), "`")
					colVal[col] = args[i].Value
				}
			}
		}
		strOf := func(col string) string {
			if v, ok := colVal[col]; ok && v != nil {
				return fmt.Sprint(v)
			}
			return ""
		}
		as := model.AppPackageAsset{
			ID:          c.state.nextAssetID,
			AppID:       c.state.app.ID,
			Platform:    strOf("platform"),
			Arch:        strOf("arch"),
			Version:     strOf("version"),
			StorageType: strOf("storage_type"),
			FileName:    strOf("file_name"),
			StoragePath: strOf("storage_path"),
			SHA256:      strOf("sha256"),
			MimeType:    strOf("mime_type"),
			IsActive:    true,
		}
		if sz, ok := colVal["file_size"].(int64); ok {
			as.FileSize = sz
		}
		c.state.assets = append(c.state.assets, as)
		return pkgResult{lastID: int64(as.ID), affected: 1}, nil

	case strings.Contains(q, "insert") && strings.Contains(q, "package_install_logs"):
		colVal := make(map[string]any, len(args))
		if lp := strings.IndexByte(q, '('); lp >= 0 {
			if rp := strings.IndexByte(q[lp+1:], ')'); rp > 0 {
				cols := strings.Split(q[lp+1:lp+1+rp], ",")
				for i, rawCol := range cols {
					if i >= len(args) {
						break
					}
					col := strings.Trim(strings.TrimSpace(rawCol), "`")
					colVal[col] = args[i].Value
				}
			}
		}
		c.state.installLogInserts = append(c.state.installLogInserts, colVal)
		return pkgResult{lastID: int64(len(c.state.installLogInserts)), affected: 1}, nil

	case strings.Contains(q, "update `app_distributions`") && strings.Contains(q, "total_downloads"):
		if c.state.app.MaxDownloads > 0 && c.state.app.TotalDownloads >= c.state.app.MaxDownloads {
			c.state.maxLimitHit = true
			return pkgResult{affected: 0}, nil
		}
		c.state.app.TotalDownloads++
		if strings.Contains(q, "installer_downloads") {
			c.state.app.InstallerDownloads++
		}
		return pkgResult{affected: 1}, nil

	case strings.Contains(q, "update `package_install_logs`"):
		if c.state.updateErr != nil {
			return nil, c.state.updateErr
		}
		if c.state.updateRowsAffected != nil {
			return pkgResult{affected: *c.state.updateRowsAffected}, nil
		}
		return pkgResult{affected: 1}, nil

	case strings.Contains(q, "delete from `app_package_assets`"):
		if c.state.failAssetDelete != nil {
			return nil, c.state.failAssetDelete
		}
		return pkgResult{affected: 1}, nil

	case strings.Contains(q, "delete from `app_distributions`"):
		c.state.deletedApp = true
		return pkgResult{affected: 1}, nil
	}
	return pkgResult{affected: 1}, nil
}

type pkgResult struct{ lastID, affected int64 }

func (r pkgResult) LastInsertId() (int64, error) { return r.lastID, nil }
func (r pkgResult) RowsAffected() (int64, error) { return r.affected, nil }

type pkgRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *pkgRows) Columns() []string { return r.cols }
func (r *pkgRows) Close() error      { return nil }
func (r *pkgRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func openPkgStubDB(t *testing.T, st *pkgStubState) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(&pkgStubConnector{state: st})
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open stub gorm failed: %v", err)
	}
	return db
}

func isolateGeoIPInTest(t *testing.T) {
	t.Helper()
	orig := geoip.Default()
	mgr := geoip.NewManager(geoip.Options{Disabled: true})
	geoip.SetDefault(mgr)
	t.Cleanup(func() {
		geoip.SetDefault(orig)
		mgr.Stop()
	})
}

func TestPackageDistributionUploadRangeLimitAndCleanup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)
	st := &pkgStubState{
		app: model.AppDistribution{
			ID:           1,
			Name:         "DemoSite App",
			Slug:         "lf-app",
			BundleID:     "com.example.demoapp",
			DownloadMode: "page",
			Status:       "active",
			AccessCode:   "secret42",
			MaxDownloads: 1,
		},
	}
	db := openPkgStubDB(t, st)
	tmpDir := t.TempDir()

	r := gin.New()
	ctl := &PackageDistController{DB: db, StorageDir: tmpDir}
	r.POST("/admin/packages/:id/assets", ctl.CreateAsset)
	r.DELETE("/admin/packages/:id", ctl.Delete)
	r.GET("/d/:slug/download", ctl.PublicDownload)
	r.GET("/d/:slug/manifest.plist", ctl.PublicIOSManifest)

	// 1. Multipart upload .apk
	payload := []byte("PK\x03\x04fake-apk-binary-payload-0123456789")
	expectedHash := sha256.Sum256(payload)
	var mbuf bytes.Buffer
	mw := multipart.NewWriter(&mbuf)
	_ = mw.WriteField("version", "2.1.0")
	_ = mw.WriteField("platform", "android")
	fw, _ := mw.CreateFormFile("file", "demosite-v2.1.0.apk")
	_, _ = fw.Write(payload)
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/admin/packages/1/assets", &mbuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	wUp := httptest.NewRecorder()
	r.ServeHTTP(wUp, upReq)
	if wUp.Code != http.StatusOK {
		t.Fatalf("upload failed: %d %s", wUp.Code, wUp.Body.String())
	}
	var upResp struct {
		Data model.AppPackageAsset `json:"data"`
	}
	_ = json.Unmarshal(wUp.Body.Bytes(), &upResp)
	if upResp.Data.SHA256 != hex.EncodeToString(expectedHash[:]) {
		t.Fatalf("sha256 mismatch: got %s", upResp.Data.SHA256)
	}

	// 2. Reject missing access code (403)
	wNoCode := httptest.NewRecorder()
	r.ServeHTTP(wNoCode, httptest.NewRequest(http.MethodGet, "/d/lf-app/download", nil))
	if wNoCode.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without code, got %d", wNoCode.Code)
	}

	// 3. Valid code + Range bytes=0-3 from IP 203.0.113.10 -> 206 Partial Content (charges 1 quota & grants resume lease)
	now := time.Now()
	ctl.nowFn = func() time.Time { return now }

	dlReq := httptest.NewRequest(http.MethodGet, "/d/lf-app/download?code=secret42", nil)
	dlReq.RemoteAddr = "203.0.113.10:12345"
	dlReq.Header.Set("Range", "bytes=0-3")
	wDl := httptest.NewRecorder()
	r.ServeHTTP(wDl, dlReq)
	if wDl.Code != http.StatusPartialContent || wDl.Body.String() != "PK\x03\x04" {
		t.Fatalf("expected 206 'PK\\x03\\x04', got %d %q", wDl.Code, wDl.Body.String())
	}
	if st.app.TotalDownloads != 1 {
		t.Fatalf("expected TotalDownloads=1 after first chunk, got %d", st.app.TotalDownloads)
	}

	// 3b. Continuation Range bytes=4-7 from SAME IP within lease must succeed (206) and NOT double-charge quota!
	dlChunk2 := httptest.NewRequest(http.MethodGet, "/d/lf-app/download?code=secret42", nil)
	dlChunk2.RemoteAddr = "203.0.113.10:12346"
	dlChunk2.Header.Set("Range", "bytes=4-7")
	wDl2 := httptest.NewRecorder()
	r.ServeHTTP(wDl2, dlChunk2)
	if wDl2.Code != http.StatusPartialContent || wDl2.Body.String() != "fake" {
		t.Fatalf("expected continuation 206 'fake', got %d %q", wDl2.Code, wDl2.Body.String())
	}
	if st.app.TotalDownloads != 1 {
		t.Fatalf("continuation Range must NOT double-count TotalDownloads, got %d", st.app.TotalDownloads)
	}

	// 3c. SECURITY: Different IP attempting Range: bytes=1- MUST NOT bypass max_downloads=1!
	evilRange := httptest.NewRequest(http.MethodGet, "/d/lf-app/download?code=secret42", nil)
	evilRange.RemoteAddr = "198.51.100.99:55555"
	evilRange.Header.Set("Range", "bytes=1-")
	wEvil := httptest.NewRecorder()
	r.ServeHTTP(wEvil, evilRange)
	if wEvil.Code != http.StatusTooManyRequests {
		t.Fatalf("different IP with Range: bytes=1- MUST be rejected with 429, got %d", wEvil.Code)
	}

	// 3d. SECURITY: Same IP AFTER lease expires (+20m) attempting Range: bytes=1- MUST get 429!
	now = now.Add(20 * time.Minute)
	expiredRange := httptest.NewRequest(http.MethodGet, "/d/lf-app/download?code=secret42", nil)
	expiredRange.RemoteAddr = "203.0.113.10:12347"
	expiredRange.Header.Set("Range", "bytes=1-")
	wExpired := httptest.NewRecorder()
	r.ServeHTTP(wExpired, expiredRange)
	if wExpired.Code != http.StatusTooManyRequests {
		t.Fatalf("expired resume lease with Range: bytes=1- MUST be rejected with 429, got %d", wExpired.Code)
	}

	// 4. Second fresh download hits max_downloads=1 -> 429
	freshReq := httptest.NewRequest(http.MethodGet, "/d/lf-app/download?code=secret42", nil)
	freshReq.RemoteAddr = "203.0.113.10:12348"
	wLimit := httptest.NewRecorder()
	r.ServeHTTP(wLimit, freshReq)
	if wLimit.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after limit, got %d", wLimit.Code)
	}

	// 5. Verify disk file exists; test in-flight .tmp protection vs stale .tmp cleanup
	diskPath := filepath.Join(tmpDir, filepath.FromSlash(st.assets[0].StoragePath))
	if _, err := os.Stat(diskPath); err != nil {
		t.Fatalf("expected uploaded file on disk: %v", err)
	}

	// 5a. Fresh .tmp (in-flight upload) must NOT be flagged or deleted!
	activeTmp := filepath.Join(tmpDir, "1", "inflight_upload.apk.tmp")
	if err := os.WriteFile(activeTmp, []byte("uploading-now"), 0644); err != nil {
		t.Fatal(err)
	}
	// 5b. Stale .tmp (3h old crashed upload) + regular orphan file MUST be detected & cleaned
	staleTmp := filepath.Join(tmpDir, "1", "crashed_upload.apk.tmp")
	if err := os.WriteFile(staleTmp, []byte("stale-tmp"), 0644); err != nil {
		t.Fatal(err)
	}
	threeHoursAgo := time.Now().Add(-3 * time.Hour)
	_ = os.Chtimes(staleTmp, threeHoursAgo, threeHoursAgo)

	orphanPath := filepath.Join(tmpDir, "1", "orphan_leftover.apk")
	if err := os.WriteFile(orphanPath, []byte("orphan-bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	r.GET("/admin/cleanup/packages/stats", ctl.GetPackageCleanupStats)
	r.POST("/admin/cleanup/packages", ctl.CleanPackageStorage)

	wStats := httptest.NewRecorder()
	r.ServeHTTP(wStats, httptest.NewRequest(http.MethodGet, "/admin/cleanup/packages/stats", nil))
	if wStats.Code != http.StatusOK || !strings.Contains(wStats.Body.String(), `"orphan_files":2`) {
		t.Fatalf("expected 2 orphan files (regular orphan + stale tmp, excluding active tmp), got %d %s", wStats.Code, wStats.Body.String())
	}
	wClean := httptest.NewRecorder()
	cleanReq := httptest.NewRequest(http.MethodPost, "/admin/cleanup/packages", strings.NewReader(`{"mode":"orphans"}`))
	cleanReq.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(wClean, cleanReq)
	if wClean.Code != http.StatusOK || !strings.Contains(wClean.Body.String(), `"deleted_orphans":2`) {
		t.Fatalf("expected deleted_orphans=2, got %d %s", wClean.Code, wClean.Body.String())
	}
	if _, err := os.Stat(orphanPath); !os.IsNotExist(err) {
		t.Fatalf("expected orphan file removed from disk")
	}
	if _, err := os.Stat(staleTmp); !os.IsNotExist(err) {
		t.Fatalf("expected stale .tmp file removed from disk")
	}
	if _, err := os.Stat(activeTmp); err != nil {
		t.Fatalf("in-flight active .tmp file MUST NOT be deleted: %v", err)
	}
	// Referenced file MUST remain intact!
	if _, err := os.Stat(diskPath); err != nil {
		t.Fatalf("referenced file should NOT be deleted by orphan cleanup: %v", err)
	}

	// 5c. Verify /d/:slug/latest.json update check
	r.GET("/d/:slug/latest.json", ctl.PublicLatestJSON)
	st.assets[0].VersionCode = 200
	wLatest := httptest.NewRecorder()
	r.ServeHTTP(wLatest, httptest.NewRequest(http.MethodGet, "/d/lf-app/latest.json?code=secret42&platform=android&current_code=100", nil))
	if wLatest.Code != http.StatusOK || !strings.Contains(wLatest.Body.String(), `"has_update":true`) {
		t.Fatalf("expected has_update=true, got %d %s", wLatest.Code, wLatest.Body.String())
	}
	wLatestSame := httptest.NewRecorder()
	r.ServeHTTP(wLatestSame, httptest.NewRequest(http.MethodGet, "/d/lf-app/latest.json?code=secret42&platform=android&current_code=200", nil))
	if wLatestSame.Code != http.StatusOK || !strings.Contains(wLatestSame.Body.String(), `"has_update":false`) {
		t.Fatalf("expected has_update=false when up to date, got %d %s", wLatestSame.Code, wLatestSame.Body.String())
	}

	wDel := httptest.NewRecorder()
	r.ServeHTTP(wDel, httptest.NewRequest(http.MethodDelete, "/admin/packages/1", nil))
	if wDel.Code != http.StatusOK {
		t.Fatalf("delete app failed: %d %s", wDel.Code, wDel.Body.String())
	}
	if _, err := os.Stat(diskPath); !os.IsNotExist(err) {
		t.Fatalf("expected local file deleted with app, stat err=%v", err)
	}
}

func TestPackageRolloutWeightStickiness(t *testing.T) {
	assets := []model.AppPackageAsset{
		{ID: 1, Platform: "android", Version: "2.1.0", RolloutWeight: 10},
		{ID: 2, Platform: "android", Version: "2.0.0", RolloutWeight: 90},
	}
	// Same IP must deterministically hit the exact same cohort every time
	first := pickAssetForVisitor(assets, "android", "universal", "my-app", "203.0.113.42")
	for i := 0; i < 20; i++ {
		again := pickAssetForVisitor(assets, "android", "universal", "my-app", "203.0.113.42")
		if again.ID != first.ID {
			t.Fatalf("expected sticky cohort for same IP, got %d vs %d", again.ID, first.ID)
		}
	}
	// Across 1000 distinct IPs, 10/90 rollout should hit both buckets reasonably
	hits1 := 0
	for i := 0; i < 1000; i++ {
		ip := fmt.Sprintf("198.51.%d.%d", i/256, i%256)
		if pickAssetForVisitor(assets, "android", "universal", "my-app", ip).ID == 1 {
			hits1++
		}
	}
	if hits1 < 40 || hits1 > 180 {
		t.Fatalf("expected ~10%% rollout hits in [40,180], got %d/1000", hits1)
	}
}

func TestDownloadDoesNotBurnQuotaWhenFileMissingOrS3Unready(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)

	// Case 1: Local file missing -> 404, quota must remain 0
	stLocal := &pkgStubState{
		app: model.AppDistribution{
			ID: 1, Name: "Missing", Slug: "missing", Status: "active", MaxDownloads: 1,
		},
		assets: []model.AppPackageAsset{
			{ID: 1, AppID: 1, Platform: "android", Version: "1.0", StorageType: "local", StoragePath: "1/nonexistent.apk", IsActive: true},
		},
	}
	rLocal := gin.New()
	ctlLocal := &PackageDistController{DB: openPkgStubDB(t, stLocal), StorageDir: t.TempDir()}
	rLocal.GET("/d/:slug/download", ctlLocal.PublicDownload)

	w404 := httptest.NewRecorder()
	rLocal.ServeHTTP(w404, httptest.NewRequest(http.MethodGet, "/d/missing/download", nil))
	if w404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing file, got %d", w404.Code)
	}
	if stLocal.app.TotalDownloads != 0 {
		t.Fatalf("missing local file MUST NOT burn download quota, got TotalDownloads=%d", stLocal.app.TotalDownloads)
	}

	// Case 2: S3 asset when S3 client is nil -> 503, quota must remain 0
	s3client.SetDefault(nil)
	stS3 := &pkgStubState{
		app: model.AppDistribution{
			ID: 2, Name: "S3App", Slug: "s3app", Status: "active", MaxDownloads: 1,
		},
		assets: []model.AppPackageAsset{
			{ID: 2, AppID: 2, Platform: "android", Version: "1.0", StorageType: "s3", StoragePath: "packages/2/app.apk", IsActive: true},
		},
	}
	rS3 := gin.New()
	ctlS3 := &PackageDistController{DB: openPkgStubDB(t, stS3), StorageDir: t.TempDir()}
	rS3.GET("/d/:slug/download", ctlS3.PublicDownload)

	w503 := httptest.NewRecorder()
	rS3.ServeHTTP(w503, httptest.NewRequest(http.MethodGet, "/d/s3app/download", nil))
	if w503.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when S3 not ready, got %d", w503.Code)
	}
	if stS3.app.TotalDownloads != 0 {
		t.Fatalf("unready S3 MUST NOT burn download quota, got TotalDownloads=%d", stS3.app.TotalDownloads)
	}

	// Case 3: External/S3 redirect with Range: bytes=1- MUST NOT bypass max_downloads!
	stExt := &pkgStubState{
		app: model.AppDistribution{
			ID: 3, Name: "ExtApp", Slug: "extapp", Status: "active", MaxDownloads: 1, TotalDownloads: 1,
		},
		assets: []model.AppPackageAsset{
			{ID: 3, AppID: 3, Platform: "android", Version: "1.0", StorageType: "external", ExternalURL: "https://cdn.example/app.apk", IsActive: true},
		},
	}
	rExt := gin.New()
	ctlExt := &PackageDistController{DB: openPkgStubDB(t, stExt), StorageDir: t.TempDir()}
	rExt.GET("/d/:slug/download", ctlExt.PublicDownload)

	extReq := httptest.NewRequest(http.MethodGet, "/d/extapp/download", nil)
	extReq.RemoteAddr = "203.0.113.55:1111"
	extReq.Header.Set("Range", "bytes=1-")
	wExt := httptest.NewRecorder()
	rExt.ServeHTTP(wExt, extReq)
	if wExt.Code != http.StatusTooManyRequests {
		t.Fatalf("external 302 redirect with Range: bytes=1- MUST be rejected with 429, got %d", wExt.Code)
	}
}

func TestResolveStorageSecretPreventsEndpointSwapReuse(t *testing.T) {
	old := platformcfg.StorageConfig{
		Endpoint:  "https://r2.example.com/",
		AccessKey: "AKIAOLD",
		SecretKey: "SUPER_REAL_SECRET",
	}

	// Same endpoint & AK with masked secret -> allowed
	sameReq := platformcfg.StorageConfig{
		Endpoint:  "https://r2.example.com",
		AccessKey: "AKIAOLD",
		SecretKey: "SUPE****CRET",
	}
	if sec, ok := resolveStorageSecret(sameReq, old); !ok || sec != "SUPER_REAL_SECRET" {
		t.Fatalf("expected masked secret reused when endpoint & AK unchanged, got ok=%v sec=%q", ok, sec)
	}

	// Changed endpoint with masked secret -> MUST fail closed!
	evilEndpointReq := platformcfg.StorageConfig{
		Endpoint:  "https://attacker.invalid",
		AccessKey: "AKIAOLD",
		SecretKey: "SUPE****CRET",
	}
	if _, ok := resolveStorageSecret(evilEndpointReq, old); ok {
		t.Fatalf("expected masked secret rejected when endpoint changed")
	}

	// Changed AccessKey with masked secret -> MUST fail closed!
	evilAKReq := platformcfg.StorageConfig{
		Endpoint:  "https://r2.example.com",
		AccessKey: "AKIANEW",
		SecretKey: "SUPE****CRET",
	}
	if _, ok := resolveStorageSecret(evilAKReq, old); ok {
		t.Fatalf("expected masked secret rejected when AccessKey changed")
	}
}

func TestEnforcePackageGuardsEmptyURLFailClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)

	gID := uint(10)
	origCloak := cloakcache.Default()
	ccDB := openPkgStubDB(t, &pkgStubState{
		cloakGroups: []model.CloakGroup{{ID: gID, Name: "G", IsActive: true, IsGlobal: true, Priority: 1}},
		cloakRules: []model.CloakRule{{
			ID:          11,
			GroupID:     gID,
			Name:        "EmptySafeURL",
			IsActive:    true,
			Priority:    1,
			Action:      "show_safe",
			SafePageUrl: "", // 故意留空验证 Fail-Closed
		}},
		cloakConds: []model.CloakCondition{{
			ID:       12,
			RuleID:   11,
			Type:     "device",
			Operator: "include",
			Values:   model.StringArray{"desktop"},
		}},
	})
	cc, err := cloakcache.New(ccDB, time.Hour)
	if err != nil {
		t.Fatalf("cloakcache.New failed: %v", err)
	}
	cloakcache.SetDefault(cc)
	t.Cleanup(func() {
		cc.Stop()
		cloakcache.SetDefault(origCloak)
	})

	st := &pkgStubState{
		app: model.AppDistribution{ID: 1, Name: "Cloaked", Slug: "cloaked", Status: "active"},
	}
	r := gin.New()
	ctl := &PackageDistController{DB: openPkgStubDB(t, st), StorageDir: t.TempDir()}
	r.GET("/d/:slug/download", ctl.PublicDownload)

	req := httptest.NewRequest(http.MethodGet, "/d/cloaked/download", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/120.0.0.0")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("empty safe_page_url cloak match MUST fail closed with 403, got %d", w.Code)
	}
}

func TestCleanPackageStorageActualFreedBytesAndDBError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	// 1. 磁盘上真实存在一个 100 字节的已停用文件,但 DB 记录中 FileSize 虚标为 99999;另一条已停用记录磁盘文件早已不存在
	sub := filepath.Join(dir, "app_1")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	realPayload := bytes.Repeat([]byte("A"), 100)
	if err := os.WriteFile(filepath.Join(sub, "old.apk"), realPayload, 0o644); err != nil {
		t.Fatal(err)
	}

	st := &pkgStubState{
		assets: []model.AppPackageAsset{
			{ID: 1, AppID: 1, StorageType: "local", StoragePath: "app_1/old.apk", FileSize: 99999, IsActive: false},
			{ID: 2, AppID: 1, StorageType: "local", StoragePath: "app_1/missing.apk", FileSize: 55555, IsActive: false},
		},
	}
	ctl := &PackageDistController{DB: openPkgStubDB(t, st), StorageDir: dir}
	r := gin.New()
	r.POST("/admin/packages/storage/clean", ctl.CleanPackageStorage)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/packages/storage/clean", strings.NewReader(`{"mode":"inactive"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			DeletedInactive int   `json:"deleted_inactive"`
			FailedFiles     int   `json:"failed_files"`
			FreedBytes      int64 `json:"freed_bytes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data.DeletedInactive != 2 || resp.Data.FailedFiles != 0 || resp.Data.FreedBytes != 100 {
		t.Fatalf("expected deleted_inactive=2 failed_files=0 freed_bytes=100 (actual disk size), got %+v", resp.Data)
	}

	// 2. DB 删除失败不得吞错(必须返回错误而非 200)
	stFail := &pkgStubState{
		assets:          []model.AppPackageAsset{{ID: 3, AppID: 1, StorageType: "local", StoragePath: "app_1/other.apk", FileSize: 100, IsActive: false}},
		failAssetDelete: errors.New("deadlock"),
	}
	ctlFail := &PackageDistController{DB: openPkgStubDB(t, stFail), StorageDir: dir}
	rFail := gin.New()
	rFail.POST("/admin/packages/storage/clean", ctlFail.CleanPackageStorage)
	wFail := httptest.NewRecorder()
	reqFail := httptest.NewRequest(http.MethodPost, "/admin/packages/storage/clean", strings.NewReader(`{"mode":"inactive"}`))
	reqFail.Header.Set("Content-Type", "application/json")
	rFail.ServeHTTP(wFail, reqFail)
	if wFail.Code == http.StatusOK && !strings.Contains(wFail.Body.String(), `"code":500`) {
		t.Fatalf("DB delete error must not be swallowed, got status=%d body=%s", wFail.Code, wFail.Body.String())
	}
}

func TestPackageDownloadDBErrorReturns500Not404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)

	st := &pkgStubState{
		app:          model.AppDistribution{ID: 1, Name: "DBErr", Slug: "dberr", Status: "active"},
		failAssetQry: errors.New("connection reset by peer"),
	}
	r := gin.New()
	ctl := &PackageDistController{DB: openPkgStubDB(t, st), StorageDir: t.TempDir()}
	r.GET("/d/:slug/download", ctl.PublicDownload)
	r.GET("/d/:slug/latest.json", ctl.PublicLatestJSON)

	wDl := httptest.NewRecorder()
	r.ServeHTTP(wDl, httptest.NewRequest(http.MethodGet, "/d/dberr/download", nil))
	if wDl.Code != http.StatusInternalServerError {
		t.Fatalf("DB error on download MUST return 500 not 404, got %d", wDl.Code)
	}

	wLatest := httptest.NewRecorder()
	r.ServeHTTP(wLatest, httptest.NewRequest(http.MethodGet, "/d/dberr/latest.json", nil))
	if wLatest.Code != http.StatusInternalServerError {
		t.Fatalf("DB error on latest.json MUST return 500 not 404, got %d", wLatest.Code)
	}
}

func TestCompareSemverAndUpdateEvaluation(t *testing.T) {
	if compareSemver("2.10.0", "2.4.0") <= 0 {
		t.Fatalf("expected 2.10.0 > 2.4.0")
	}
	if compareSemver("2.5.0", "2.5.0-beta.1") <= 0 {
		t.Fatalf("expected formal release 2.5.0 > prerelease 2.5.0-beta.1")
	}
	if compareSemver("v2.4.0", "2.4.0") != 0 {
		t.Fatalf("expected v2.4.0 == 2.4.0")
	}
	if compareSemver("2.4.0", "2.5.0") >= 0 {
		t.Fatalf("expected 2.4.0 < 2.5.0")
	}

	// 场景 1: 跨版本强制更新升级 (v1.0 -> 跳过了历史强制版 v1.1 -> 目标 v1.2 非强制)
	history := []model.AppPackageAsset{
		{ID: 3, Platform: "android", Channel: "stable", Version: "1.2.0", VersionCode: 120, IsActive: true, IsForced: false},
		{ID: 2, Platform: "android", Channel: "stable", Version: "1.1.0", VersionCode: 110, IsActive: false, IsForced: true},
		{ID: 1, Platform: "android", Channel: "stable", Version: "1.0.0", VersionCode: 100, IsActive: false, IsForced: false},
	}
	hasUp, forced, _ := evaluateUpdateState(history, &history[0], 100, "1.0.0")
	if !hasUp || !forced {
		t.Fatalf("client jumping over forced v1.1 must get hasUpdate=true & isForced=true, got has=%v forced=%v", hasUp, forced)
	}

	// 客户端已在 v1.1 -> 升级 v1.2 不再强更
	hasUp, forced, _ = evaluateUpdateState(history, &history[0], 110, "1.1.0")
	if !hasUp || forced {
		t.Fatalf("client at v1.1 updating to non-forced v1.2 should get has=true forced=false, got has=%v forced=%v", hasUp, forced)
	}

	// 客户端已在最新或更新版本 -> hasUpdate=false, isForced=false
	hasUp, forced, _ = evaluateUpdateState(history, &history[0], 120, "1.2.0")
	if hasUp || forced {
		t.Fatalf("client already on latest must get has=false forced=false, got has=%v forced=%v", hasUp, forced)
	}
	hasUp, forced, _ = evaluateUpdateState(history, &history[0], 0, "1.3.0")
	if hasUp || forced {
		t.Fatalf("client newer than target must get has=false forced=false, got has=%v forced=%v", hasUp, forced)
	}

	// 场景 2: 最低支持版本码 (min_supported_code=115) 触发强制更新
	minHistory := []model.AppPackageAsset{
		{ID: 5, Platform: "android", Channel: "stable", Version: "1.2.0", VersionCode: 120, MinSupportedCode: 115, IsActive: true, IsForced: false},
	}
	hasUp, forced, effMin := evaluateUpdateState(minHistory, &minHistory[0], 100, "")
	if !hasUp || !forced || effMin != 115 {
		t.Fatalf("below min_supported_code must force update, got has=%v forced=%v min=%d", hasUp, forced, effMin)
	}
	hasUp, forced, _ = evaluateUpdateState(minHistory, &minHistory[0], 115, "")
	if !hasUp || forced {
		t.Fatalf("at min_supported_code should be optional update, got has=%v forced=%v", hasUp, forced)
	}
}

func TestChannelFilteringAndFailClosed(t *testing.T) {
	assets := []model.AppPackageAsset{
		{ID: 1, Platform: "android", Channel: "stable", Version: "2.4.0", VersionCode: 240, IsActive: true},
		{ID: 2, Platform: "android", Channel: "beta", Version: "2.5.0-beta.1", VersionCode: 250, IsActive: true},
	}

	// 未传 channel 默认优先 stable
	def := filterByChannel(assets, "")
	if len(def) != 1 || def[0].ID != 1 {
		t.Fatalf("default channel should prefer stable, got %+v", def)
	}
	// 显式 beta 精确匹配
	beta := filterByChannel(assets, "beta")
	if len(beta) != 1 || beta[0].ID != 2 {
		t.Fatalf("explicit beta should return beta asset, got %+v", beta)
	}
	// 显式 canary 无匹配必须 Fail-Closed 返回空,绝不回落到 stable
	canary := filterByChannel(assets, "canary")
	if len(canary) != 0 {
		t.Fatalf("explicit canary with no asset must return empty (Fail-Closed), got %+v", canary)
	}
	// 非法通道参数返回 ok=false
	if _, ok := parseOptionalChannelQuery("invalid"); ok {
		t.Fatalf("invalid channel query must be rejected")
	}
}

func TestLandingPageSanitizedAndPixelEmbedded(t *testing.T) {
	app := model.AppDistribution{
		ID:             1,
		Name:           "DemoClient",
		Slug:           "demo-client",
		Summary:        "Clean installer",
		TotalDownloads: 42,
	}
	primary := model.AppPackageAsset{
		ID:        9,
		Platform:  "android",
		Arch:      "arm64",
		Channel:   "beta",
		Version:   "2.5.0-beta.1",
		FileSize:  2048,
		SHA256:    "abcdef1234567890",
		UpdatedAt: time.Now(),
	}

	doc := renderPackageLandingHTML(app, []model.AppPackageAsset{primary}, &primary, false, true, false, "", "https://dl.example.com", "px_test_token_123", "zh-TW", "", false, "minimal")
	low := strings.ToLower(doc)
	for _, forbidden := range []string{"powered by", "github.com/", "mailto:", "developer.example", "publisher.example"} {
		if strings.Contains(low, forbidden) {
			t.Fatalf("landing page must NOT expose developer/brand tag %q", forbidden)
		}
	}
	for _, required := range []string{`src="/pixel.js"`, `"px_test_token_123"`, `'PageView'`, `'Download'`, `data-dl-track="1"`, `class="lang-select"`} {
		if !strings.Contains(doc, required) {
			t.Fatalf("landing page with bound pixel must include %s", required)
		}
	}
}

func TestLandingPageMultiLanguageAndSanitized(t *testing.T) {
	// 1. Verify Accept-Language q-weight resolution and ?lang= override
	// zh-CN (Mainland China) is explicitly excluded -> falls back to English
	if got := resolveLandingLang("zh-CN", "zh-CN,zh;q=0.9"); got != "en" {
		t.Fatalf("zh-CN must NOT be supported and must fall back to en, got %q", got)
	}
	if got := resolveLandingLang("ja", "zh-CN,zh;q=0.9"); got != "ja" {
		t.Fatalf("explicit ?lang=ja should override Accept-Language, got %q", got)
	}
	if got := resolveLandingLang("", "is-IS,en;q=0.7,zh-TW;q=0.9"); got != "zh-TW" {
		t.Fatalf("expected highest q-weight zh-TW, got %q", got)
	}
	if got := resolveLandingLang("", "ko-KR,ko;q=0.9,en-US;q=0.8"); got != "ko" {
		t.Fatalf("expected ko, got %q", got)
	}
	if got := resolveLandingLang("", "de-DE,fr;q=0.8"); got != "de" {
		t.Fatalf("expected de-DE -> de, got %q", got)
	}
	if got := resolveLandingLang("", "fil-PH,en;q=0.5"); got != "tl" {
		t.Fatalf("expected fil-PH -> tl, got %q", got)
	}
	if got := resolveLandingLang("", "in-ID"); got != "id" {
		t.Fatalf("expected legacy in-ID -> id, got %q", got)
	}
	if got := resolveLandingLang("", "iw-IL"); got != "he" {
		t.Fatalf("expected legacy iw-IL -> he, got %q", got)
	}
	if got := resolveLandingLang("", "nb-NO"); got != "no" {
		t.Fatalf("expected nb-NO -> no, got %q", got)
	}
	if got := resolveLandingLang("", "is-IS,mt;q=0.8"); got != "en" {
		t.Fatalf("unsupported Accept-Language should fall back to en, got %q", got)
	}

	app := model.AppDistribution{
		ID:             1,
		Name:           "CloudClient",
		Slug:           "cloud-client",
		Summary:        "Fast sync",
		Description:    "Install guide",
		TotalDownloads: 100,
	}
	primary := model.AppPackageAsset{
		ID:        5,
		Platform:  "android",
		Arch:      "arm64",
		Channel:   "stable",
		Version:   "3.0.0",
		FileSize:  4096,
		SHA256:    "1234567890abcdef",
		Changelog: "Bug fixes",
		UpdatedAt: time.Now(),
	}

	expectedSnippets := map[string]string{
		"zh-TW": "下載 Android 版本 (v3.0.0)",
		"en":    "Download for Android (v3.0.0)",
		"ja":    "Android 版をダウンロード (v3.0.0)",
		"ko":    "Android 버전 다운로드 (v3.0.0)",
		"es":    "Descargar para Android (v3.0.0)",
		"pt":    "Baixar para Android (v3.0.0)",
		"fr":    "Télécharger pour Android (v3.0.0)",
		"de":    "Für Android herunterladen (v3.0.0)",
		"it":    "Scarica per Android (v3.0.0)",
		"ru":    "Скачать для Android (v3.0.0)",
		"uk":    "Завантажити для Android (v3.0.0)",
		"pl":    "Pobierz dla Android (v3.0.0)",
		"nl":    "Downloaden voor Android (v3.0.0)",
		"tr":    "Android için İndir (v3.0.0)",
		"ar":    "تنزيل لنظام Android (v3.0.0)",
		"th":    "ดาวน์โหลดสำหรับ Android (v3.0.0)",
		"vi":    "Tải bản Android (v3.0.0)",
		"id":    "Unduh untuk Android (v3.0.0)",
		"ms":    "Muat turun untuk Android (v3.0.0)",
		"tl":    "I-download para sa Android (v3.0.0)",
		"hi":    "Android के लिए डाउनलोड करें (v3.0.0)",
		"bn":    "Android এর জন্য ডাউনলোড (v3.0.0)",
		"fa":    "دانلود نسخه Android (v3.0.0)",
		"my":    "Android အတွက် ဒေါင်းလုဒ် (v3.0.0)",
		"km":    "ទាញយកសម្រាប់ Android (v3.0.0)",
		"lo":    "ດາວໂຫຼດສຳລັບ Android (v3.0.0)",
		"ur":    "Android کے لیے ڈاؤن لوڈ (v3.0.0)",
		"ta":    "Android க்கு பதிவிறக்குக (v3.0.0)",
		"sv":    "Ladda ner för Android (v3.0.0)",
		"no":    "Last ned for Android (v3.0.0)",
		"da":    "Download til Android (v3.0.0)",
		"fi":    "Lataa (Android, v3.0.0)",
		"cs":    "Stáhnout pro Android (v3.0.0)",
		"ro":    "Descarcă pentru Android (v3.0.0)",
		"hu":    "Letöltés (Android, v3.0.0)",
		"el":    "Λήψη για Android (v3.0.0)",
		"he":    "הורדה עבור Android (v3.0.0)",
		"kk":    "Android үшін жүктеу (v3.0.0)",
		"sw":    "Pakua kwa Android (v3.0.0)",
	}
	if len(supportedLandingLocales) != 39 {
		t.Fatalf("expected 39 supported landing locales (excluding Mainland China), got %d", len(supportedLandingLocales))
	}
	rtlSet := map[string]bool{"ar": true, "fa": true, "ur": true, "he": true}
	for _, opt := range supportedLandingLocales {
		doc := renderPackageLandingHTML(app, []model.AppPackageAsset{primary}, &primary, false, true, false, "", "https://dl.example.com", "", opt.Code, "", false, "minimal")
		want := expectedSnippets[opt.Code]
		if !strings.Contains(doc, want) {
			t.Fatalf("lang=%s missing localized CTA %q", opt.Code, want)
		}
		htmlLang := getLandingStrings(opt.Code).HTMLLang
		if rtlSet[opt.Code] {
			wantRoot := `<html lang="` + htmlLang + `" dir="rtl">`
			if !strings.Contains(doc, wantRoot) {
				t.Fatalf("lang=%s must render root tag %s", opt.Code, wantRoot)
			}
		} else {
			wantRoot := `<html lang="` + htmlLang + `">`
			if !strings.Contains(doc, wantRoot) {
				t.Fatalf("LTR lang=%s must render root tag %s without dir=rtl", opt.Code, wantRoot)
			}
		}
		low := strings.ToLower(doc)
		for _, forbidden := range []string{"powered by", "github.com/", "mailto:", "developer.example", "publisher.example"} {
			if strings.Contains(low, forbidden) {
				t.Fatalf("lang=%s leaked forbidden tag %q", opt.Code, forbidden)
			}
		}
	}
}

func TestPixelCollectMetaDeviceFields(t *testing.T) {
	conv := model.Conversion{}
	applyMetaDeviceFields(&conv, map[string]interface{}{
		"brand":         "Xiaomi",
		"model":         "23116PN5BC",
		"os_version":    "14",
		"installer_pkg": "com.example.app.installer",
	})
	if conv.DeviceBrand != "Xiaomi" || conv.DeviceModel != "23116PN5BC" || conv.OSVersion != "14" || conv.OS != "Android" || conv.Device != "Mobile" {
		t.Fatalf("unexpected device fields from meta: %+v", conv)
	}
	// Do not overwrite already classified fields
	conv2 := model.Conversion{DeviceBrand: "Google", DeviceModel: "Pixel 8", OSVersion: "15"}
	applyMetaDeviceFields(&conv2, map[string]interface{}{
		"brand":      "Other",
		"model":      "OtherModel",
		"os_version": "10",
	})
	if conv2.DeviceBrand != "Google" || conv2.DeviceModel != "Pixel 8" || conv2.OSVersion != "15" {
		t.Fatalf("existing classified fields must not be overwritten: %+v", conv2)
	}
}

func TestInstallerPolicyHelpersAndLatestJSON(t *testing.T) {
	// 1. Fail-Closed explicit false must never flip back to true
	if parseFormBoolOrDefault("false", true) != false {
		t.Fatalf("explicit false must return false")
	}
	if parseFormBoolOrDefault("0", true) != false {
		t.Fatalf("explicit 0 must return false")
	}
	if parseFormBoolOrDefault("", true) != true {
		t.Fatalf("empty string should keep default true")
	}
	if normalizeInstallerDefaultLang("zh_TW") != "zh-TW" || normalizeInstallerDefaultLang("invalid") != "auto" {
		t.Fatalf("normalizeInstallerDefaultLang unexpected result")
	}

	// 2. PublicLatestJSON exposes installer_policy for real-time remote control
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)
	st := &pkgStubState{
		app: model.AppDistribution{
			ID:     1,
			Name:   "PolicyApp",
			Slug:   "policy-app",
			Status: "active",
		},
		assets: []model.AppPackageAsset{
			{ID: 1, AppID: 1, Platform: "android", Arch: "universal", Channel: "stable", Version: "2.0.0", VersionCode: 200, FileName: "app.apk", FileSize: 1024, IsActive: true},
		},
	}
	ctl := &PackageDistController{DB: openPkgStubDB(t, st), StorageDir: t.TempDir()}
	r := gin.New()
	r.GET("/d/:slug/latest.json", ctl.PublicLatestJSON)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/d/policy-app/latest.json?platform=android", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("latest.json failed: %d %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, key := range []string{`"installer_policy"`, `"auto_popup"`, `"force_update"`, `"auto_launch"`, `"allow_lang_switch"`, `"verify_sha256"`, `"telemetry_enabled"`} {
		if !strings.Contains(body, key) {
			t.Fatalf("latest.json missing installer_policy field %s in %s", key, body)
		}
	}
}

func TestMainlandChinaRootMiddlewareAndScreenAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.BlockMainlandChina())
	r.GET("/abc", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.GET("/d/demo", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.GET("/pixel.js", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.GET("/api/screen/scr_demo/data", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"code": 0}) })
	r.POST("/api/admin/auth/login", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"code": 0}) })
	r.GET("/", func(c *gin.Context) { c.String(http.StatusOK, "html") })
	r.GET("/assets/app.js", func(c *gin.Context) { c.String(http.StatusOK, "js") })

	// 1. Mainland China IP (223.5.5.5) blocked on ALL public entrypoints (short-link, package dist, pixel, public screen)
	for _, path := range []string{"/abc", "/d/demo", "/pixel.js", "/api/screen/scr_demo/data"} {
		reqCN := httptest.NewRequest(http.MethodGet, path, nil)
		reqCN.RemoteAddr = "223.5.5.5:12345"
		wCN := httptest.NewRecorder()
		r.ServeHTTP(wCN, reqCN)
		if wCN.Code != http.StatusForbidden {
			t.Fatalf("expected Mainland China IP blocked with 403 on %s, got %d", path, wCN.Code)
		}
	}

	// 1b. Admin console API & SPA shell MUST remain accessible from Mainland China for ops
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/admin/auth/login"},
		{http.MethodGet, "/"},
		{http.MethodGet, "/assets/app.js"},
	} {
		reqAdm := httptest.NewRequest(tc.method, tc.path, nil)
		reqAdm.RemoteAddr = "223.5.5.5:12345"
		wAdm := httptest.NewRecorder()
		r.ServeHTTP(wAdm, reqAdm)
		if wAdm.Code != http.StatusOK {
			t.Fatalf("expected admin/console route %s %s exempted (200), got %d", tc.method, tc.path, wAdm.Code)
		}
	}

	// Spoofed CF-IPCountry: CN MUST be ignored when clientip mode is NOT ModeCloudflare
	origMode := clientip.Default().Mode()
	t.Cleanup(func() { clientip.Default().SetMode(origMode) })
	clientip.Default().SetMode(clientip.ModeDirect)
	reqSpoof := httptest.NewRequest(http.MethodGet, "/api/screen/scr_demo/data", nil)
	reqSpoof.RemoteAddr = "8.8.8.8:12345"
	reqSpoof.Header.Set("CF-IPCountry", "CN")
	wSpoof := httptest.NewRecorder()
	r.ServeHTTP(wSpoof, reqSpoof)
	if wSpoof.Code != http.StatusOK {
		t.Fatalf("spoofed CF-IPCountry: CN in non-Cloudflare mode MUST NOT 403, got %d", wSpoof.Code)
	}

	// In ModeCloudflare, CF-IPCountry: CN IS trusted and blocks with 403
	clientip.Default().SetMode(clientip.ModeCloudflare)
	reqAPI := httptest.NewRequest(http.MethodGet, "/api/screen/scr_demo/data", nil)
	reqAPI.RemoteAddr = "8.8.8.8:12345"
	reqAPI.Header.Set("CF-IPCountry", "CN")
	wAPI := httptest.NewRecorder()
	r.ServeHTTP(wAPI, reqAPI)
	if wAPI.Code != http.StatusForbidden {
		t.Fatalf("expected CF-IPCountry: CN blocked with 403 in ModeCloudflare, got %d", wAPI.Code)
	}
	clientip.Default().SetMode(origMode)

	// 2. Overseas IP (8.8.8.8, TW 168.95.1.1) and local loopback allowed
	for _, addr := range []string{"8.8.8.8:1234", "168.95.1.1:1234", "127.0.0.1:1234"} {
		reqOK := httptest.NewRequest(http.MethodGet, "/abc", nil)
		reqOK.RemoteAddr = addr
		wOK := httptest.NewRecorder()
		r.ServeHTTP(wOK, reqOK)
		if wOK.Code != http.StatusOK {
			t.Fatalf("expected non-CN IP %s allowed, got %d", addr, wOK.Code)
		}
	}

	// 3. Screen password Fail-Closed & IP masking
	if !verifyScreenPassword("", "") || !verifyScreenPassword("s3cr3t", "s3cr3t") || verifyScreenPassword("s3cr3t", "wrong") || verifyScreenPassword("s3cr3t", "") {
		t.Fatalf("verifyScreenPassword Fail-Closed invariant failed")
	}
	if got := maskPublicIP("203.198.23.1"); got != "203.198.*.*" {
		t.Fatalf("expected masked IP 203.198.*.*, got %q", got)
	}
}

func TestPublicReleasesAndTauriEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)

	now := time.Now()
	st := &pkgStubState{
		app: model.AppDistribution{
			ID:         1,
			Name:       "DemoDesktop",
			Slug:       "demo-desk",
			BundleID:   "com.example.demodesk",
			Status:     "active",
			AccessCode: "9988",
		},
		assets: []model.AppPackageAsset{
			{ID: 11, AppID: 1, Platform: "macos", Arch: "arm64", Channel: "stable", Version: "2.4.0", VersionCode: 20400, FileName: "demo-arm64.dmg", SHA256: "aaa111", IsActive: true, UpdatedAt: now},
			{ID: 12, AppID: 1, Platform: "windows", Arch: "x64", Channel: "stable", Version: "2.4.0", VersionCode: 20400, FileName: "demo-x64.exe", SHA256: "bbb222", IsActive: true, UpdatedAt: now},
		},
	}
	ctl := &PackageDistController{DB: openPkgStubDB(t, st), StorageDir: t.TempDir()}
	r := gin.New()
	r.GET("/d/:slug/releases.json", ctl.PublicReleasesJSON)
	r.GET("/d/:slug/tauri.json", ctl.PublicTauriJSON)
	r.OPTIONS("/d/:slug/latest.json", ctl.PublicCORSOptions)

	// 1. OPTIONS preflight returns 204 + wildcard CORS
	wOpt := httptest.NewRecorder()
	r.ServeHTTP(wOpt, httptest.NewRequest(http.MethodOptions, "/d/demo-desk/latest.json", nil))
	if wOpt.Code != http.StatusNoContent || wOpt.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected 204 + CORS *, got %d hdr=%q", wOpt.Code, wOpt.Header().Get("Access-Control-Allow-Origin"))
	}

	// 2. Missing access code rejected with 403 (Fail-Closed)
	wDeny := httptest.NewRecorder()
	r.ServeHTTP(wDeny, httptest.NewRequest(http.MethodGet, "/d/demo-desk/releases.json", nil))
	if wDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without code, got %d", wDeny.Code)
	}

	// 3. Invalid channel rejected with 400
	wBadCh := httptest.NewRecorder()
	r.ServeHTTP(wBadCh, httptest.NewRequest(http.MethodGet, "/d/demo-desk/releases.json?code=9988&channel=invalid", nil))
	if wBadCh.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid channel, got %d", wBadCh.Code)
	}

	// 4. Valid releases.json returns 200 + CORS + releases array
	wRel := httptest.NewRecorder()
	r.ServeHTTP(wRel, httptest.NewRequest(http.MethodGet, "/d/demo-desk/releases.json?code=9988", nil))
	if wRel.Code != http.StatusOK || wRel.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("releases.json failed: %d body=%s", wRel.Code, wRel.Body.String())
	}
	if !strings.Contains(wRel.Body.String(), `"total":2`) || !strings.Contains(wRel.Body.String(), `demo-arm64.dmg`) {
		t.Fatalf("unexpected releases.json payload: %s", wRel.Body.String())
	}

	// 5. Valid tauri.json maps darwin-aarch64 & windows-x86_64
	wTauri := httptest.NewRecorder()
	r.ServeHTTP(wTauri, httptest.NewRequest(http.MethodGet, "/d/demo-desk/tauri.json?code=9988", nil))
	if wTauri.Code != http.StatusOK || wTauri.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("tauri.json failed: %d body=%s", wTauri.Code, wTauri.Body.String())
	}
	body := wTauri.Body.String()
	for _, want := range []string{`"version":"2.4.0"`, `"darwin-aarch64"`, `"windows-x86_64"`, `code=9988`} {
		if !strings.Contains(body, want) {
			t.Fatalf("tauri.json missing %s in %s", want, body)
		}
	}
}

func TestDirectModeLandingPreviewRendersHTMLNotDownload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)

	dir := t.TempDir()
	pkgRel := "1/agent.deb"
	if err := os.MkdirAll(filepath.Join(dir, "1"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, pkgRel), []byte("fake-deb-binary"), 0644); err != nil {
		t.Fatal(err)
	}

	st := &pkgStubState{
		app: model.AppDistribution{
			ID:           1,
			Name:         "EdgeDaemon",
			Slug:         "edge-daemon",
			DownloadMode: "direct",
			Status:       "active",
		},
		assets: []model.AppPackageAsset{
			{ID: 8, AppID: 1, Platform: "linux", Arch: "x64", Channel: "stable", Version: "3.1.0", VersionCode: 30100, StorageType: "local", FileName: "edge.deb", StoragePath: pkgRel, FileSize: 15, IsActive: true},
		},
	}
	ctl := &PackageDistController{DB: openPkgStubDB(t, st), StorageDir: dir}
	r := gin.New()
	r.GET("/d/:slug", ctl.PublicLanding)

	// 1. preview=1 MUST render HTML landing page (no attachment download)
	wPrev := httptest.NewRecorder()
	r.ServeHTTP(wPrev, httptest.NewRequest(http.MethodGet, "/d/edge-daemon?preview=1", nil))
	if wPrev.Code != http.StatusOK || !strings.Contains(wPrev.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("preview=1 must return HTML, got %d ct=%q", wPrev.Code, wPrev.Header().Get("Content-Type"))
	}
	if !strings.Contains(wPrev.Body.String(), "EdgeDaemon") {
		t.Fatalf("preview HTML missing app name")
	}

	// 2. Normal visit without preview=1 triggers direct download (Content-Disposition: attachment)
	wDir := httptest.NewRecorder()
	r.ServeHTTP(wDir, httptest.NewRequest(http.MethodGet, "/d/edge-daemon", nil))
	if wDir.Code != http.StatusOK || !strings.Contains(wDir.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("direct mode normal visit should trigger download, got %d cd=%q", wDir.Code, wDir.Header().Get("Content-Disposition"))
	}
}

func TestInstallLogsHelpersAndPublicTelemetry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)

	// 1. CSV formula-injection neutralization
	if got := csvSafeCell("=CMD|'/C calc'!A0"); !strings.HasPrefix(got, "'=") {
		t.Fatalf("expected leading quote for formula cell, got %q", got)
	}
	if got := csvSafeCell("+123456"); !strings.HasPrefix(got, "'+") {
		t.Fatalf("expected leading quote for + cell, got %q", got)
	}
	if got := csvSafeCell("1.2.3.4"); got != "1.2.3.4" {
		t.Fatalf("plain cell should stay untouched, got %q", got)
	}

	// 2. Public Big Screen fingerprint masking
	if got := maskPublicFingerprint("wv_0123456789abcdef0123456789abcdef"); got != "wv_0123...cdef" {
		t.Fatalf("unexpected masked fingerprint: %q", got)
	}
	if got := maskPublicFingerprint(""); got != "" {
		t.Fatalf("empty fingerprint should stay empty, got %q", got)
	}

	// 3. Built-in PublicTelemetry endpoint (CORS + CN block + normal telemetry + policy enforcement)
	st := &pkgStubState{
		app: model.AppDistribution{
			ID:                          1,
			Name:                        "DemoApp",
			Slug:                        "demo-app",
			Status:                      "active",
			InstallerTelemetryEnabled:   true,
			InstallerCollectFingerprint: true,
			InstallerCollectLocation:    false,
			InstallerCollectPhone:       false,
		},
	}
	ctl := &PackageDistController{DB: openPkgStubDB(t, st), StorageDir: t.TempDir()}
	r := gin.New()
	r.POST("/d/:slug/telemetry", ctl.PublicTelemetry)
	r.OPTIONS("/d/:slug/telemetry", ctl.PublicTelemetry)

	wOpt := httptest.NewRecorder()
	r.ServeHTTP(wOpt, httptest.NewRequest(http.MethodOptions, "/d/demo-app/telemetry", nil))
	if wOpt.Code != http.StatusNoContent || wOpt.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("telemetry OPTIONS expected 204 + CORS, got %d", wOpt.Code)
	}

	// CN IP must be rejected with 403 (real CN IP, plus CF-IPCountry only in ModeCloudflare)
	reqCN := httptest.NewRequest(http.MethodPost, "/d/demo-app/telemetry", strings.NewReader(`{"event":"InstallerOpen"}`))
	reqCN.RemoteAddr = "223.5.5.5:44321"
	wCN := httptest.NewRecorder()
	r.ServeHTTP(wCN, reqCN)
	if wCN.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for CN telemetry request, got %d body=%s", wCN.Code, wCN.Body.String())
	}

	// Invalid JSON must be rejected with 400
	reqBad := httptest.NewRequest(http.MethodPost, "/d/demo-app/telemetry", strings.NewReader(`{not-json`))
	reqBad.RemoteAddr = "8.8.8.8:44321"
	wBad := httptest.NewRecorder()
	r.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON telemetry, got %d body=%s", wBad.Code, wBad.Body.String())
	}

	// Overseas rich installer telemetry accepted with 200 + ok:true, while disabled location/phone are stripped server-side!
	payload := `{
		"event": "InstallerInstallSuccess",
		"transaction_id": "install:wv_abcdef123456:20400",
		"screen_width": 1080,
		"screen_height": 2400,
		"language": "en",
		"timezone": "Asia/Singapore",
		"meta": {
			"device_fingerprint": "wv_abcdef1234567890abcdef1234567890",
			"fingerprint_source": "widevine",
			"latitude": 1.3521,
			"longitude": 103.8198,
			"phone_number": "+6591234567",
			"brand": "Samsung",
			"model": "SM-S928B",
			"os_version": "14",
			"sdk_int": 34,
			"total_ram_mb": 12288,
			"free_storage_mb": 64000,
			"battery_pct": 82,
			"network_type": "WiFi",
			"install_duration_ms": 6400,
			"total_funnel_ms": 18500
		}
	}`
	reqOK := httptest.NewRequest(http.MethodPost, "/d/demo-app/telemetry", strings.NewReader(payload))
	reqOK.Header.Set("Content-Type", "application/json")
	reqOK.RemoteAddr = "8.8.8.8:44321"
	wOK := httptest.NewRecorder()
	r.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusOK || !strings.Contains(wOK.Body.String(), `"ok":true`) {
		t.Fatalf("expected 200 ok:true for overseas telemetry, got %d body=%s", wOK.Code, wOK.Body.String())
	}
	if len(st.installLogInserts) != 1 {
		t.Fatalf("expected 1 telemetry insert, got %d", len(st.installLogInserts))
	}
	ins := st.installLogInserts[0]
	if ins["phone_number"] != "" && ins["phone_number"] != nil {
		t.Fatalf("disabled phone collection MUST strip phone_number, got %v", ins["phone_number"])
	}
	if ins["latitude"] != nil || ins["longitude"] != nil {
		t.Fatalf("disabled location collection MUST strip lat/lng, got lat=%v lng=%v", ins["latitude"], ins["longitude"])
	}
	if metaStr, _ := ins["meta"].(string); strings.Contains(metaStr, "phone_number") || strings.Contains(metaStr, "latitude") {
		t.Fatalf("disabled privacy fields MUST be stripped from raw meta JSON too: %s", metaStr)
	}

	// Telemetry disabled server-side -> ignored without DB write
	st.app.InstallerTelemetryEnabled = false
	reqOff := httptest.NewRequest(http.MethodPost, "/d/demo-app/telemetry", strings.NewReader(`{"event":"InstallerOpen"}`))
	reqOff.RemoteAddr = "8.8.8.8:44322"
	wOff := httptest.NewRecorder()
	r.ServeHTTP(wOff, reqOff)
	if wOff.Code != http.StatusOK || !strings.Contains(wOff.Body.String(), `"ignored":true`) {
		t.Fatalf("expected ignored:true when InstallerTelemetryEnabled=false, got %d %s", wOff.Code, wOff.Body.String())
	}
	if len(st.installLogInserts) != 1 {
		t.Fatalf("disabled telemetry MUST NOT persist to DB, got inserts=%d", len(st.installLogInserts))
	}
}

func TestLandingTemplatesAndI18nOverrides(t *testing.T) {
	app := model.AppDistribution{
		ID:              1,
		Name:            "PulseApp",
		Slug:            "pulse",
		Status:          "active",
		Summary:         "Default summary",
		SummaryI18n:     `{"ja":"日本語の要約","en":"English summary"}`,
		Description:     "Default guide",
		DescriptionI18n: `{"ja":"日本語インストール手順"}`,
		LandingTemplate: "obsidian",
	}
	asset := model.AppPackageAsset{
		ID:            10,
		AppID:         1,
		Platform:      "android",
		Arch:          "arm64",
		Version:       "2.0.0",
		VersionCode:   200,
		FileSize:      2048000,
		SHA256:        "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Changelog:     "Default notes",
		ChangelogI18n: `{"ja":"日本語リリースノート","ar":"ملاحظات الإصدار"}`,
		IsActive:      true,
		UpdatedAt:     time.Now(),
	}

	for _, tpl := range []string{"minimal", "obsidian", "editorial", "store"} {
		doc := renderPackageLandingHTML(app, []model.AppPackageAsset{asset}, &asset, false, true, false, "", "https://dl.example.com", "", "ja", "", true, tpl)
		if !strings.Contains(doc, `class="tpl-`+tpl+`"`) {
			t.Fatalf("expected template class tpl-%s", tpl)
		}
		if strings.Contains(doc, "#4f46e5") || strings.Contains(doc, "hero-orb") {
			t.Fatalf("template %s must not contain legacy purple gradient or hero-orb", tpl)
		}
		if !strings.Contains(doc, "日本語の要約") || !strings.Contains(doc, "日本語リリースノート") || !strings.Contains(doc, "日本語インストール手順") {
			t.Fatalf("template %s failed to render localized ja overrides", tpl)
		}
	}

	// Invalid template must fall back cleanly to minimal
	fallbackDoc := renderPackageLandingHTML(app, []model.AppPackageAsset{asset}, &asset, false, true, false, "", "https://dl.example.com", "", "fr", "", true, "nonexistent")
	if !strings.Contains(fallbackDoc, `class="tpl-minimal"`) {
		t.Fatalf("unknown template must normalize to tpl-minimal")
	}
	if !strings.Contains(fallbackDoc, "Default summary") || !strings.Contains(fallbackDoc, "Default notes") {
		t.Fatalf("unconfigured locale fr must fall back to default copy")
	}

	// RTL Arabic changelog override & copyPageLink tpl stripping + data-orig safety
	arDoc := renderPackageLandingHTML(app, []model.AppPackageAsset{asset}, &asset, false, true, false, "", "https://dl.example.com", "", "ar", "", true, "minimal")
	if !strings.Contains(arDoc, `<html lang="ar" dir="rtl">`) || !strings.Contains(arDoc, "ملاحظات الإصدار") {
		t.Fatalf("expected exact root RTL tag and localized Arabic changelog")
	}
	if !strings.Contains(arDoc, `u.searchParams.delete('tpl')`) || !strings.Contains(arDoc, `b.dataset.orig`) {
		t.Fatalf("landing copy script must strip tpl param and guard rapid double clicks with dataset.orig")
	}
}

func TestReviewRegressionFixes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)

	// 1. CleanPackageStorage fails closed when installer_storage_path query fails (must NOT delete live installer APK!)
	dir := t.TempDir()
	instRel := "1/live-installer.apk"
	if err := os.MkdirAll(filepath.Join(dir, "1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, instRel), []byte("live-installer-apk-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	stClean := &pkgStubState{
		app:                  model.AppDistribution{ID: 1, Name: "InstApp", Slug: "inst-app", Status: "active", InstallerEnabled: true, InstallerStoragePath: instRel},
		failInstallerAppsQry: errors.New("db timeout"),
	}
	ctlClean := &PackageDistController{DB: openPkgStubDB(t, stClean), StorageDir: dir}
	rClean := gin.New()
	rClean.POST("/admin/packages/storage/clean", ctlClean.CleanPackageStorage)
	wClean := httptest.NewRecorder()
	reqClean := httptest.NewRequest(http.MethodPost, "/admin/packages/storage/clean", strings.NewReader(`{"mode":"orphans"}`))
	reqClean.Header.Set("Content-Type", "application/json")
	rClean.ServeHTTP(wClean, reqClean)
	if wClean.Code == http.StatusOK && !strings.Contains(wClean.Body.String(), `"code":500`) {
		t.Fatalf("CleanPackageStorage must fail closed on installer query error, got %d %s", wClean.Code, wClean.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, instRel)); err != nil {
		t.Fatalf("live installer APK MUST NOT be deleted when DB query fails: %v", err)
	}

	// 2. PublicDownloadInstaller enforces max_downloads + IP Range continuation lease
	stInst := &pkgStubState{
		app: model.AppDistribution{
			ID:                   1,
			Name:                 "InstQuota",
			Slug:                 "inst-quota",
			Status:               "active",
			MaxDownloads:         1,
			InstallerEnabled:     true,
			InstallerFileName:    "inst.apk",
			InstallerStoragePath: instRel,
			InstallerFileSize:    24,
		},
	}
	ctlInst := &PackageDistController{DB: openPkgStubDB(t, stInst), StorageDir: dir}
	rInst := gin.New()
	rInst.GET("/d/:slug/installer.apk", ctlInst.PublicDownloadInstaller)

	// Unleased Range: bytes=1- counts against quota (first call uses the 1 quota and grants lease)
	req1 := httptest.NewRequest(http.MethodGet, "/d/inst-quota/installer.apk", nil)
	req1.RemoteAddr = "203.0.113.10:1111"
	req1.Header.Set("Range", "bytes=0-3")
	w1 := httptest.NewRecorder()
	rInst.ServeHTTP(w1, req1)
	if w1.Code != http.StatusPartialContent || stInst.app.TotalDownloads != 1 || stInst.app.InstallerDownloads != 1 {
		t.Fatalf("first installer chunk failed: code=%d total=%d inst=%d", w1.Code, stInst.app.TotalDownloads, stInst.app.InstallerDownloads)
	}
	// Same IP continuation Range succeeds without double-charging
	req2 := httptest.NewRequest(http.MethodGet, "/d/inst-quota/installer.apk", nil)
	req2.RemoteAddr = "203.0.113.10:1112"
	req2.Header.Set("Range", "bytes=4-7")
	w2 := httptest.NewRecorder()
	rInst.ServeHTTP(w2, req2)
	if w2.Code != http.StatusPartialContent || stInst.app.TotalDownloads != 1 {
		t.Fatalf("continuation installer chunk must succeed without double charge: code=%d total=%d", w2.Code, stInst.app.TotalDownloads)
	}
	// Different IP with Range: bytes=1- MUST get 429!
	reqEvil := httptest.NewRequest(http.MethodGet, "/d/inst-quota/installer.apk", nil)
	reqEvil.RemoteAddr = "198.51.100.88:2222"
	reqEvil.Header.Set("Range", "bytes=1-")
	wEvil := httptest.NewRecorder()
	rInst.ServeHTTP(wEvil, reqEvil)
	if wEvil.Code != http.StatusTooManyRequests {
		t.Fatalf("different IP Range: bytes=1- on installer.apk MUST get 429, got %d", wEvil.Code)
	}

	// 3. PublicLatestJSON keeps raw dialog_title/desc in installer_policy + PublicReleasesJSON & PublicTauriJSON localize changelog
	stI18n := &pkgStubState{
		app: model.AppDistribution{
			ID:                       1,
			Name:                     "MultiApp",
			Slug:                     "multi-app",
			Status:                   "active",
			InstallerDialogTitle:     "Default Title",
			InstallerDialogDesc:      "Default Desc",
			InstallerDialogTitleI18n: `{"ja":"日本語タイトル"}`,
			InstallerDialogDescI18n:  `{"ja":"日本語説明"}`,
		},
		assets: []model.AppPackageAsset{
			{
				ID: 1, AppID: 1, Platform: "macos", Arch: "arm64", Channel: "stable",
				Version: "2.0.0", VersionCode: 200, FileName: "app.dmg",
				Changelog: "Default Notes", ChangelogI18n: `{"ja":"日本語ノート"}`, IsActive: true, UpdatedAt: time.Now(),
			},
		},
	}
	ctlI18n := &PackageDistController{DB: openPkgStubDB(t, stI18n), StorageDir: dir}
	rI18n := gin.New()
	rI18n.GET("/d/:slug/latest.json", ctlI18n.PublicLatestJSON)
	rI18n.GET("/d/:slug/releases.json", ctlI18n.PublicReleasesJSON)
	rI18n.GET("/d/:slug/tauri.json", ctlI18n.PublicTauriJSON)

	wLat := httptest.NewRecorder()
	rI18n.ServeHTTP(wLat, httptest.NewRequest(http.MethodGet, "/d/multi-app/latest.json?platform=macos&lang=ja", nil))
	if wLat.Code != http.StatusOK || !strings.Contains(wLat.Body.String(), `"dialog_title":"Default Title"`) || !strings.Contains(wLat.Body.String(), `"default_changelog":"Default Notes"`) || !strings.Contains(wLat.Body.String(), `"changelog":"日本語ノート"`) {
		t.Fatalf("latest.json must keep raw installer_policy.dialog_title & default_changelog while localizing changelog: %s", wLat.Body.String())
	}
	wRel := httptest.NewRecorder()
	rI18n.ServeHTTP(wRel, httptest.NewRequest(http.MethodGet, "/d/multi-app/releases.json?lang=ja", nil))
	if wRel.Code != http.StatusOK || !strings.Contains(wRel.Body.String(), `"changelog":"日本語ノート"`) || !strings.Contains(wRel.Body.String(), `"changelog_i18n"`) {
		t.Fatalf("releases.json must localize changelog and expose changelog_i18n: %s", wRel.Body.String())
	}
	wTauri := httptest.NewRecorder()
	rI18n.ServeHTTP(wTauri, httptest.NewRequest(http.MethodGet, "/d/multi-app/tauri.json?lang=ja", nil))
	if wTauri.Code != http.StatusOK || !strings.Contains(wTauri.Body.String(), `"notes":"日本語ノート"`) {
		t.Fatalf("tauri.json must localize notes: %s", wTauri.Body.String())
	}

	// 4. ScreenController app analytics: uses original_url (never nonexistent links.target_url) & hides package metrics when showPackages=false
	stScr := &pkgStubState{
		app: model.AppDistribution{
			ID: 1, Name: "ScrApp", Slug: "app", Status: "active",
			TotalViews: 500, TotalDownloads: 200, InstallerDownloads: 80,
		},
		assets: []model.AppPackageAsset{
			{ID: 1, AppID: 1, Platform: "android", Version: "1.0.0", Downloads: 200, IsActive: true},
		},
	}
	scrCtl := &ScreenController{DB: openPkgStubDB(t, stScr)}
	payload, err := scrCtl.buildAppAnalyticsPayload(stScr.app, "7d", true, false, false, true)
	if err != nil {
		t.Fatalf("buildAppAnalyticsPayload failed: %v", err)
	}
	kpis := payload["kpis"].(gin.H)
	if kpis["total_app_downloads"].(int64) != 0 || kpis["total_app_views"].(int64) != 0 || len(payload["app_versions"].([]gin.H)) != 0 || len(payload["installer_funnel"].([]gin.H)) != 0 {
		t.Fatalf("showPackages=false MUST NOT leak app views/downloads/versions/funnel: %+v", payload)
	}
	foundOriginalURL := false
	for _, q := range stScr.queries {
		if strings.Contains(q, "clicked_at") {
			t.Fatalf("screen queries must NOT reference nonexistent column click_logs.clicked_at: %s", q)
		}
		if strings.Contains(q, "from `links`") || strings.Contains(q, "from links") {
			if strings.Contains(q, "original_url like") {
				foundOriginalURL = true
			}
			if strings.Contains(q, "where target_url like") {
				t.Fatalf("links query must NOT reference nonexistent column links.target_url: %s", q)
			}
		}
	}
	if !foundOriginalURL {
		t.Fatalf("expected links query to match original_url with exact slug boundary")
	}
	// Also verify global buildAnalyticsPayload never references clicked_at
	stScr.queries = nil
	if _, err := scrCtl.buildAnalyticsPayload("7d", true, true, true, true); err != nil {
		t.Fatalf("buildAnalyticsPayload failed: %v", err)
	}
	for _, q := range stScr.queries {
		if strings.Contains(q, "clicked_at") {
			t.Fatalf("global screen queries must NOT reference nonexistent column click_logs.clicked_at: %s", q)
		}
	}
}

func TestClientHintsLandingEnrichAndPixelSDK(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// 1. pixel.js 包含 Client Hints 高熵设备采集与 dpr
	if !strings.Contains(pixelSDKSource, "getHighEntropyValues") || !strings.Contains(pixelSDKSource, "devicePixelRatio") {
		t.Fatalf("pixelSDKSource must collect userAgentData.getHighEntropyValues and devicePixelRatio")
	}

	// 2. injectLandingDeviceEnrichScript 在 </body> 前注入非阻塞回填脚本
	doc := injectLandingDeviceEnrichScript("<html><body><h1>App</h1></body></html>", "demo-app", "lv_0123456789abcdef")
	if !strings.Contains(doc, "LandingDeviceEnrich") || !strings.Contains(doc, "getHighEntropyValues") || !strings.Contains(doc, "lv_0123456789abcdef") {
		t.Fatalf("injectLandingDeviceEnrichScript missing expected beacon content: %s", doc)
	}

	// 3. PublicTelemetry LandingDeviceEnrich 原地更新 LandingView，不产生重复行（验证发出的 UPDATE 语句与防非法 tid 校验）
	st := &pkgStubState{
		app: model.AppDistribution{ID: 1, Name: "Demo", Slug: "demo-ch", Status: "active", InstallerTelemetryEnabled: true},
	}
	ctl := &PackageDistController{DB: openPkgStubDB(t, st)}
	r := gin.New()
	r.POST("/d/:slug/telemetry", ctl.PublicTelemetry)

	body := `{"event":"LandingDeviceEnrich","transaction_id":"lv_0123456789abcdef","screen_width":393,"screen_height":873,"timezone":"Asia/Kolkata","meta":{"model":"V2437","platform":"Android","os_version":"16.0.0","dpr":3}}`
	req := httptest.NewRequest(http.MethodPost, "/d/demo-ch/telemetry", strings.NewReader(body))
	req.RemoteAddr = "203.0.113.5:4321"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Mobile Safari/537.36")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"enriched":true`) {
		t.Fatalf("LandingDeviceEnrich failed: code=%d body=%s", w.Code, w.Body.String())
	}

	// 确认只执行了 UPDATE package_install_logs，未执行 INSERT
	if len(st.installLogInserts) != 0 {
		t.Fatalf("LandingDeviceEnrich MUST NOT insert duplicate rows: %+v", st.installLogInserts)
	}
	sawUpdate := false
	for _, q := range st.execs {
		if strings.HasPrefix(q, "insert into `package_install_logs`") {
			t.Fatalf("LandingDeviceEnrich MUST NOT insert duplicate rows: %s", q)
		}
		if strings.HasPrefix(q, "update `package_install_logs`") && strings.Contains(q, "device_brand") && strings.Contains(q, "device_model") {
			sawUpdate = true
		}
	}
	if !sawUpdate {
		t.Fatalf("expected in-place UPDATE on package_install_logs with device_brand/device_model, execs=%v", st.execs)
	}

	// 非法 transaction_id 前缀必须安全忽略（不写库）
	st.execs = nil
	reqBad := httptest.NewRequest(http.MethodPost, "/d/demo-ch/telemetry", strings.NewReader(`{"event":"LandingDeviceEnrich","transaction_id":"evil_tid","meta":{"model":"V2437"}}`))
	reqBad.RemoteAddr = "203.0.113.5:4321"
	reqBad.Header.Set("Content-Type", "application/json")
	wBad := httptest.NewRecorder()
	r.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusOK || !strings.Contains(wBad.Body.String(), `"enriched":false`) {
		t.Fatalf("invalid tid must be ignored cleanly: code=%d body=%s", wBad.Code, wBad.Body.String())
	}
	if len(st.execs) != 0 {
		t.Fatalf("invalid tid must NOT write DB, got execs=%v", st.execs)
	}

	// 4. RowsAffected == 0（伪造未落库 lv_*）必须返回 enriched:false 且不虚报 true
	zero := int64(0)
	st.updateRowsAffected = &zero
	reqMiss := httptest.NewRequest(http.MethodPost, "/d/demo-ch/telemetry", strings.NewReader(body))
	reqMiss.RemoteAddr = "203.0.113.5:4321"
	reqMiss.Header.Set("Content-Type", "application/json")
	wMiss := httptest.NewRecorder()
	r.ServeHTTP(wMiss, reqMiss)
	if wMiss.Code != http.StatusOK || !strings.Contains(wMiss.Body.String(), `"enriched":false`) {
		t.Fatalf("RowsAffected=0 MUST return enriched:false, got code=%d body=%s", wMiss.Code, wMiss.Body.String())
	}

	// 5. DB 更新报错必须返回 500 禁止吞错
	st.updateRowsAffected = nil
	st.updateErr = errors.New("db update failed")
	reqErr := httptest.NewRequest(http.MethodPost, "/d/demo-ch/telemetry", strings.NewReader(body))
	reqErr.RemoteAddr = "203.0.113.5:4321"
	reqErr.Header.Set("Content-Type", "application/json")
	wErr := httptest.NewRecorder()
	r.ServeHTTP(wErr, reqErr)
	if wErr.Code != http.StatusInternalServerError {
		t.Fatalf("DB error in LandingDeviceEnrich MUST return 500, got %d body=%s", wErr.Code, wErr.Body.String())
	}
	st.updateErr = nil
}

func TestReviewFixesTelemetryBypassCFCountryAndReservedCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	isolateGeoIPInTest(t)

	// 1. PublicTelemetry 拒绝伪造内部直连事件(LandingView / DirectDownload / IOSManifest)，防止绕过遥测总开关与隐私剥离
	st := &pkgStubState{
		app: model.AppDistribution{
			ID:                        1,
			Name:                      "StrictApp",
			Slug:                      "strict-app",
			Status:                    "active",
			InstallerTelemetryEnabled: false,
		},
	}
	ctl := &PackageDistController{DB: openPkgStubDB(t, st)}
	r := gin.New()
	r.POST("/d/:slug/telemetry", ctl.PublicTelemetry)

	for _, forgedEv := range []string{"LandingView", "DirectDownload", "IOSManifest"} {
		st.execs = nil
		payload := fmt.Sprintf(`{"event":%q,"meta":{"phone_number":"+12025550123","device_fingerprint":"fp123"}}`, forgedEv)
		req := httptest.NewRequest(http.MethodPost, "/d/strict-app/telemetry", strings.NewReader(payload))
		req.RemoteAddr = "203.0.113.9:1234"
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("forged direct event %q MUST be rejected with 403, got %d body=%s", forgedEv, w.Code, w.Body.String())
		}
		if len(st.execs) != 0 {
			t.Fatalf("forged direct event %q MUST NOT write DB, got execs=%v", forgedEv, st.execs)
		}
	}

	// 2. LinkController.Create 与 CreateAppShortLink 均拒绝系统保留路径短码
	linkCtl := &LinkController{DB: openPkgStubDB(t, st)}
	r2 := gin.New()
	r2.POST("/admin/links", linkCtl.Create)
	r2.POST("/admin/packages/:id/short-link", ctl.CreateAppShortLink)

	for _, reserved := range []string{"login", "dashboard", "home", "api", "assets"} {
		reqL := httptest.NewRequest(http.MethodPost, "/admin/links", strings.NewReader(fmt.Sprintf(`{"original_url":"https://example.com","custom_code":%q}`, reserved)))
		reqL.Header.Set("Content-Type", "application/json")
		wL := httptest.NewRecorder()
		r2.ServeHTTP(wL, reqL)
		if wL.Code != http.StatusBadRequest {
			t.Fatalf("LinkController.Create MUST reject reserved short_code %q with 400, got %d body=%s", reserved, wL.Code, wL.Body.String())
		}

		reqP := httptest.NewRequest(http.MethodPost, "/admin/packages/1/short-link", strings.NewReader(fmt.Sprintf(`{"custom_code":%q}`, reserved)))
		reqP.Header.Set("Content-Type", "application/json")
		wP := httptest.NewRecorder()
		r2.ServeHTTP(wP, reqP)
		if wP.Code != http.StatusBadRequest {
			t.Fatalf("CreateAppShortLink MUST reject reserved short_code %q with 400, got %d body=%s", reserved, wP.Code, wP.Body.String())
		}
	}

	// 3. RedirectController.Handle 在非 Cloudflare 模式下忽略伪造 CF-IPCountry: CN（绝不 403）
	origMode := clientip.Default().Mode()
	t.Cleanup(func() { clientip.Default().SetMode(origMode) })
	clientip.Default().SetMode(clientip.ModeDirect)

	redirCtl := &RedirectController{DB: openPkgStubDB(t, st)}
	rRedir := gin.New()
	rRedir.GET("/:code", redirCtl.Handle)

	reqSpoof := httptest.NewRequest(http.MethodGet, "/nonexistent999", nil)
	reqSpoof.RemoteAddr = "8.8.8.8:12345"
	reqSpoof.Header.Set("CF-IPCountry", "CN")
	wSpoof := httptest.NewRecorder()
	rRedir.ServeHTTP(wSpoof, reqSpoof)
	if wSpoof.Code == http.StatusForbidden {
		t.Fatalf("RedirectController.Handle MUST ignore spoofed CF-IPCountry: CN in ModeDirect, got 403")
	}

	// 4. PixelCollectController S2S 传 ip_override 时忽略商户调用服务器的 CF-IPCountry: CN
	clientip.Default().SetMode(clientip.ModeCloudflare)
	pxCtl := &PixelCollectController{DB: openPkgStubDB(t, st)}
	rPx := gin.New()
	rPx.POST("/api/c/:token", pxCtl.Collect)
	reqS2S := httptest.NewRequest(http.MethodPost, "/api/c/px_missing", strings.NewReader(`{"event":"Purchase","ip_override":"8.8.8.8"}`))
	reqS2S.RemoteAddr = "203.0.113.10:5555"
	reqS2S.Header.Set("Content-Type", "application/json")
	reqS2S.Header.Set("CF-IPCountry", "CN")
	wS2S := httptest.NewRecorder()
	rPx.ServeHTTP(wS2S, reqS2S)
	if wS2S.Code == http.StatusForbidden {
		t.Fatalf("S2S ip_override with overseas IP MUST NOT be 403 due to caller CF-IPCountry: CN")
	}
	clientip.Default().SetMode(origMode)

	// 5. matchConditionValuesWithSynonyms 覆盖 phone<->mobile 与 hosting<->datacenter 双向等价
	if !matchConditionValuesWithSynonyms("device", []string{"mobile"}, "phone") ||
		!matchConditionValuesWithSynonyms("device", []string{"phone"}, "mobile") ||
		!matchConditionValuesWithSynonyms("ip_type", []string{"datacenter"}, "hosting") ||
		!matchConditionValuesWithSynonyms("ip_type", []string{"hosting"}, "datacenter") {
		t.Fatalf("matchConditionValuesWithSynonyms failed bidirectional synonym check")
	}

	// 6. buildAppAnalyticsPayload 关联短链 KPI 走不带 LIMIT 的全量 SQL 聚合
	stScr := &pkgStubState{
		app: model.AppDistribution{ID: 1, Name: "BigApp", Slug: "big-app", Status: "active"},
	}
	scrCtl := &ScreenController{DB: openPkgStubDB(t, stScr)}
	payload, err := scrCtl.buildAppAnalyticsPayload(stScr.app, "7d", true, true, true, true)
	if err != nil {
		t.Fatalf("buildAppAnalyticsPayload failed: %v", err)
	}
	kpis, _ := payload["kpis"].(gin.H)
	if kpis["total_links"] != int64(12) || kpis["active_links"] != int64(10) || kpis["total_clicks"] != int64(999) {
		t.Fatalf("expected un-limited link KPIs (12/10/999), got %+v", kpis)
	}
	sawUnlimitedAgg := false
	for _, q := range stScr.queries {
		if strings.Contains(q, "total_links") && !strings.Contains(q, "limit 8") {
			sawUnlimitedAgg = true
		}
	}
	if !sawUnlimitedAgg {
		t.Fatalf("expected un-limited SQL aggregate query for app links KPIs, queries=%v", stScr.queries)
	}
}

func TestDeviceFingerprintUpdateManualOverrideAndReclassifyReset(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := &pkgStubState{}
	db := openPkgStubDB(t, st)
	ctl := &DeviceFingerprintController{DB: db}

	r := gin.New()
	r.PUT("/admin/devices/fingerprints/:id", ctl.Update)
	r.POST("/admin/devices/fingerprints/:id/reclassify", ctl.Reclassify)

	// 1. Update 仅改 brand/launch_price（不传 category）也必须默认置 manual_override=true
	st.execs = nil
	reqU := httptest.NewRequest(http.MethodPut, "/admin/devices/fingerprints/1", strings.NewReader(`{"brand":"vivo","launch_price":"$199–$249"}`))
	reqU.Header.Set("Content-Type", "application/json")
	wU := httptest.NewRecorder()
	r.ServeHTTP(wU, reqU)
	if wU.Code != http.StatusOK {
		t.Fatalf("DeviceFingerprint Update failed: code=%d body=%s", wU.Code, wU.Body.String())
	}
	sawManualTrue := false
	for _, q := range st.execs {
		if strings.HasPrefix(q, "update `device_fingerprints`") && strings.Contains(q, "manual_override") && strings.Contains(q, "classified_at") {
			sawManualTrue = true
		}
	}
	if !sawManualTrue {
		t.Fatalf("Update touching brand/launch_price MUST set manual_override & classified_at, execs=%v", st.execs)
	}

	// 2. Reclassify 必须清空全部衍生分类字段（含 ai_model/ai_reasoning/confidence/launch_price/price_tier）
	st.execs = nil
	reqR := httptest.NewRequest(http.MethodPost, "/admin/devices/fingerprints/1/reclassify", nil)
	wR := httptest.NewRecorder()
	r.ServeHTTP(wR, reqR)
	if wR.Code != http.StatusOK {
		t.Fatalf("DeviceFingerprint Reclassify failed: code=%d body=%s", wR.Code, wR.Body.String())
	}
	sawCleanReset := false
	for _, q := range st.execs {
		if strings.HasPrefix(q, "update `device_fingerprints`") &&
			strings.Contains(q, "ai_model") &&
			strings.Contains(q, "ai_reasoning") &&
			strings.Contains(q, "confidence") &&
			strings.Contains(q, "launch_price") &&
			strings.Contains(q, "price_tier") {
			sawCleanReset = true
		}
	}
	if !sawCleanReset {
		t.Fatalf("Reclassify MUST clear ai_model/ai_reasoning/confidence/launch_price/price_tier, execs=%v", st.execs)
	}
}

func TestCloak20SimulateAnalyticsVisitorJourneyAndValueFunnel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := &pkgStubState{
		cloakGroups: []model.CloakGroup{
			{ID: 1, Name: "GlobalShield", IsActive: true, IsGlobal: true, Priority: 1},
		},
		cloakRules: []model.CloakRule{
			{ID: 11, GroupID: 1, Name: "UltraTierRedirect", IsActive: true, Priority: 1, Action: "redirect", OfferPageUrl: "https://vip.example.com"},
		},
		cloakConds: []model.CloakCondition{
			{ID: 101, RuleID: 11, Type: "device_price_tier", Operator: "exact", Values: model.StringArray{"ultra"}},
		},
	}
	db := openPkgStubDB(t, st)
	cloakCtl := &CloakController{DB: db}
	visCtl := &VisitorsController{DB: db}
	dashCtl := &DashboardController{DB: db}

	r := gin.New()
	r.POST("/admin/cloak/groups/:groupId/rules", cloakCtl.Create)
	r.POST("/admin/cloak/simulate", cloakCtl.Simulate)
	r.GET("/admin/cloak/analytics", cloakCtl.GetAnalytics)
	r.GET("/admin/analytics/visitors/journey", visCtl.GetVisitorJourney)
	r.GET("/admin/dashboard/value-funnel", dashCtl.GetValueFunnel)

	// 1. CloakController.Create 拒绝非法正则（HTTP 400）
	reqBadRegex := httptest.NewRequest(http.MethodPost, "/admin/cloak/groups/1/rules", strings.NewReader(`{"name":"Bad","action":"block","conditions":[{"type":"user_agent","operator":"regex","values":["[bad"]}]}`))
	reqBadRegex.Header.Set("Content-Type", "application/json")
	wBadRegex := httptest.NewRecorder()
	r.ServeHTTP(wBadRegex, reqBadRegex)
	if wBadRegex.Code != http.StatusBadRequest {
		t.Fatalf("invalid regex MUST return 400, got %d body=%s", wBadRegex.Code, wBadRegex.Body.String())
	}

	// 2. CloakController.Simulate 0 副作用推演：传 SM-S918B UA 自动识别 ultra 档位并命中 UltraTierRedirect
	st.execs = nil
	simPayload := `{"ip":"8.8.8.8","user_agent":"Mozilla/5.0 (Linux; Android 13; SM-S918B) AppleWebKit/537.36 Mobile Safari/537.36"}`
	reqSim := httptest.NewRequest(http.MethodPost, "/admin/cloak/simulate", strings.NewReader(simPayload))
	reqSim.Header.Set("Content-Type", "application/json")
	wSim := httptest.NewRecorder()
	r.ServeHTTP(wSim, reqSim)
	if wSim.Code != http.StatusOK || !strings.Contains(wSim.Body.String(), `"device_price_tier":"ultra"`) || !strings.Contains(wSim.Body.String(), `"matched":true`) {
		t.Fatalf("Cloak Simulate failed: code=%d body=%s", wSim.Code, wSim.Body.String())
	}
	if len(st.execs) != 0 {
		t.Fatalf("Cloak Simulate MUST be 100%% read-only (0 writes), got execs=%v", st.execs)
	}

	// 3. CloakController.GetAnalytics 正常返回结构化指标
	wAna := httptest.NewRecorder()
	r.ServeHTTP(wAna, httptest.NewRequest(http.MethodGet, "/admin/cloak/analytics?range=7d", nil))
	if wAna.Code != http.StatusOK || !strings.Contains(wAna.Body.String(), `"intercept_rate"`) || !strings.Contains(wAna.Body.String(), `"by_action"`) {
		t.Fatalf("Cloak GetAnalytics failed: code=%d body=%s", wAna.Code, wAna.Body.String())
	}

	// 4. GetVisitorJourney 缺参必须返回 400，带 ip 返回完整结构
	wJBad := httptest.NewRecorder()
	r.ServeHTTP(wJBad, httptest.NewRequest(http.MethodGet, "/admin/analytics/visitors/journey", nil))
	if wJBad.Code != http.StatusBadRequest {
		t.Fatalf("GetVisitorJourney without ip/click_id MUST return 400, got %d", wJBad.Code)
	}
	wJOK := httptest.NewRecorder()
	r.ServeHTTP(wJOK, httptest.NewRequest(http.MethodGet, "/admin/analytics/visitors/journey?ip=8.8.8.8", nil))
	jBody := wJOK.Body.String()
	if wJOK.Code != http.StatusOK || !strings.Contains(jBody, `"stage":"cloak"`) || !strings.Contains(jBody, `"stage":"install"`) || !strings.Contains(jBody, `"stage":"conversion"`) || !strings.Contains(jBody, `"total_events":3`) || !strings.Contains(jBody, `"truncated":false`) {
		t.Fatalf("GetVisitorJourney failed to merge 3-stage timeline: code=%d body=%s", wJOK.Code, jBody)
	}

	// 5. DashboardController.GetValueFunnel 返回 5 档消费分层（拆分 downloads 与 install_success）+ 端到端漏斗
	wVF := httptest.NewRecorder()
	r.ServeHTTP(wVF, httptest.NewRequest(http.MethodGet, "/admin/dashboard/value-funnel?range=30d", nil))
	vfBody := wVF.Body.String()
	if wVF.Code != http.StatusOK || !strings.Contains(vfBody, `"by_price_tier"`) || !strings.Contains(vfBody, `"ultra"`) || !strings.Contains(vfBody, `"downloads"`) || !strings.Contains(vfBody, `"install_success"`) {
		t.Fatalf("GetValueFunnel failed: code=%d body=%s", wVF.Code, vfBody)
	}

	// 6. isInternalPackageDistURL 严格区分本站 /d/<slug> 与第三方含 /d/ 的外部链接
	if isInternalPackageDistURL("https://docs.google.com/document/d/1AbC/edit", "link.example.com") {
		t.Fatalf("third-party URL containing /d/ MUST NOT be treated as internal package dist")
	}
	if isInternalPackageDistURL("https://evil.example/d/app1", "link.example.com") {
		t.Fatalf("external host /d/ URL MUST NOT be treated as internal package dist")
	}
	if !isInternalPackageDistURL("/d/my-app", "link.example.com") || !isInternalPackageDistURL("https://link.example.com/d/my-app?lang=en", "link.example.com") {
		t.Fatalf("internal /d/<slug> URL MUST be recognized as internal package dist")
	}
}
