package router

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"demosite-api/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type noopDriver struct{}

func (noopDriver) Open(string) (driver.Conn, error) { return &noopConn{}, nil }

type noopConnector struct{}

func (noopConnector) Connect(context.Context) (driver.Conn, error) { return &noopConn{}, nil }
func (noopConnector) Driver() driver.Driver                        { return noopDriver{} }

type noopConn struct{}

func (*noopConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (*noopConn) Close() error                        { return nil }
func (*noopConn) Begin() (driver.Tx, error)           { return &noopTx{}, nil }
func (*noopConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &emptyRows{}, nil
}
func (*noopConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(0), nil
}

type noopTx struct{}

func (*noopTx) Commit() error   { return nil }
func (*noopTx) Rollback() error { return nil }

type emptyRows struct{}

func (*emptyRows) Columns() []string         { return []string{"id"} }
func (*emptyRows) Close() error              { return nil }
func (*emptyRows) Next([]driver.Value) error { return io.EOF }

func openRouterStubDB(t *testing.T) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(noopConnector{})
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("openRouterStubDB failed: %v", err)
	}
	return db
}

// TestRealRouterMainlandChinaExemptionAndReservedConsolePaths 挂载真实 router.Setup + BlockMainlandChina，
// 杜绝手拼假路由掩盖 /:code 与单段控制台路径冲突或 /api/health 漏注册问题。
func TestRealRouterMainlandChinaExemptionAndReservedConsolePaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := openRouterStubDB(t)

	r := gin.New()
	r.Use(middleware.BlockMainlandChina())
	Setup(r, db)
	// 模拟生产静态资源挂载(NoRoute 返回 SPA index.html，与 main.go mountStatic 保持一致)
	r.GET("/logo-icon.png", func(c *gin.Context) { c.Data(http.StatusOK, "image/png", []byte("png")) })
	r.NoRoute(func(c *gin.Context) { c.Data(http.StatusOK, "text/html; charset=utf-8", []byte("<html>spa</html>")) })

	// 1. 大陆 IP 访问 /api/health 返回 200 JSON，访问 / 与 /logo-icon.png 放行
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/health", http.StatusOK},
		{"/", http.StatusOK},
		{"/logo-icon.png", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.RemoteAddr = "223.5.5.5:12345"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("CN IP GET %s: got %d, want %d (body=%s)", tc.path, w.Code, tc.want, w.Body.String())
		}
	}

	// 2. 大陆 IP 访问单段控制台路径(/login, /dashboard, /home, /install)不得落入 /:code 403/404，应 302 跳转至 /#<path>
	for _, seg := range []string{"/login", "/dashboard", "/home", "/install"} {
		req := httptest.NewRequest(http.MethodGet, seg, nil)
		req.RemoteAddr = "223.5.5.5:12345"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/#"+seg {
			t.Fatalf("CN IP GET %s: got %d Location=%q, want 302 Location=%q", seg, w.Code, w.Header().Get("Location"), "/#"+seg)
		}
	}

	// 3. 大陆 IP POST /api/admin/auth/login 不得被 CN 拦截返 403（应穿透到 AuthController.Login）
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/admin/auth/login", nil)
	reqLogin.RemoteAddr = "223.5.5.5:12345"
	wLogin := httptest.NewRecorder()
	r.ServeHTTP(wLogin, reqLogin)
	if wLogin.Code == http.StatusForbidden {
		t.Fatalf("CN IP POST /api/admin/auth/login MUST NOT be blocked with 403")
	}

	// 4. 大陆 IP 访问公开分发/追踪/大屏/短链入口必须全部返回 403
	for _, path := range []string{"/abc123", "/d/demo", "/pixel.js", "/api/screen/scr_demo/data"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "223.5.5.5:12345"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("CN IP GET %s MUST return 403, got %d (body=%s)", path, w.Code, w.Body.String())
		}
	}

	// 5. 海外 IP 访问 /login 同样走 302 /#/login，不落入短链 404
	reqUS := httptest.NewRequest(http.MethodGet, "/login", nil)
	reqUS.RemoteAddr = "8.8.8.8:12345"
	wUS := httptest.NewRecorder()
	r.ServeHTTP(wUS, reqUS)
	if wUS.Code != http.StatusFound || wUS.Header().Get("Location") != "/#/login" {
		t.Fatalf("US IP GET /login: got %d Location=%q, want 302 /#/login", wUS.Code, wUS.Header().Get("Location"))
	}
}
