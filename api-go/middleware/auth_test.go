package middleware

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type authStubState struct {
	mu              sync.Mutex
	platformData    map[string]string
	tokenCount      int64
	failTokenQry    error
	failPlatformQry error
	failPlatformIns error
	insertCount     int
}

type authStubDriver struct{}

func (authStubDriver) Open(string) (driver.Conn, error) { return nil, errors.New("unused") }

type authStubConnector struct{ st *authStubState }

func (c *authStubConnector) Connect(context.Context) (driver.Conn, error) {
	return &authStubConn{st: c.st}, nil
}
func (c *authStubConnector) Driver() driver.Driver { return authStubDriver{} }

type authStubConn struct{ st *authStubState }

func (c *authStubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *authStubConn) Close() error                        { return nil }
func (c *authStubConn) Begin() (driver.Tx, error)           { return &authStubTx{}, nil }
func (c *authStubConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &authStubTx{}, nil
}

type authStubTx struct{}

func (authStubTx) Commit() error   { return nil }
func (authStubTx) Rollback() error { return nil }

func (c *authStubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	q := strings.ToLower(query)
	c.st.mu.Lock()
	defer c.st.mu.Unlock()

	switch {
	case strings.Contains(q, "from `platform_configs`") || strings.Contains(q, "from platform_configs"):
		if c.st.failPlatformQry != nil {
			return nil, c.st.failPlatformQry
		}
		cat := "auth_jwt"
		if len(args) > 0 {
			if s, ok := args[0].Value.(string); ok {
				cat = s
			}
		}
		if val, ok := c.st.platformData[cat]; ok {
			return &authRows{
				cols: []string{"id", "category", "data", "updated_at"},
				rows: [][]driver.Value{{int64(1), cat, val, time.Now()}},
			}, nil
		}
		return &authRows{cols: []string{"id", "category", "data", "updated_at"}}, nil

	case strings.Contains(q, "from `admin_tokens`") || strings.Contains(q, "from admin_tokens"):
		if c.st.failTokenQry != nil {
			return nil, c.st.failTokenQry
		}
		return &authRows{
			cols: []string{"cnt"},
			rows: [][]driver.Value{{c.st.tokenCount}},
		}, nil

	default:
		return &authRows{cols: []string{"cnt"}, rows: [][]driver.Value{{int64(0)}}}, nil
	}
}

func (c *authStubConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	q := strings.ToLower(query)
	c.st.mu.Lock()
	defer c.st.mu.Unlock()

	if strings.Contains(q, "insert") && strings.Contains(q, "platform_configs") {
		c.st.insertCount++
		if c.st.failPlatformIns != nil {
			return nil, c.st.failPlatformIns
		}
		if len(args) >= 2 {
			cat, _ := args[0].Value.(string)
			data, _ := args[1].Value.(string)
			if _, exists := c.st.platformData[cat]; !exists {
				c.st.platformData[cat] = data
			}
		}
		return authRes{lastID: 1, affected: 1}, nil
	}
	return authRes{affected: 1}, nil
}

type authRes struct{ lastID, affected int64 }

func (r authRes) LastInsertId() (int64, error) { return r.lastID, nil }
func (r authRes) RowsAffected() (int64, error) { return r.affected, nil }

type authRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *authRows) Columns() []string { return r.cols }
func (r *authRows) Close() error      { return nil }
func (r *authRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func openAuthStubDB(t *testing.T, st *authStubState) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(&authStubConnector{st: st})
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		t.Fatalf("open stub db: %v", err)
	}
	return db
}

func TestPersistentJWTSecretSurvivesRestartAndDBErrorReturns503(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := &authStubState{
		platformData: map[string]string{},
		tokenCount:   1,
	}
	db := openAuthStubDB(t, st)

	// Boot 1: generates and persists secret to DB
	SetJWTSecret("", false)
	InitPersistentJWTSecret(db, "", false)
	firstSecret := effectiveSecret()
	if len(firstSecret) != 64 {
		t.Fatalf("expected 64-char hex secret, got len=%d", len(firstSecret))
	}

	tok, exp, err := GenerateAdminTokenWithTTL(1, "admin", 30*24*time.Hour)
	if err != nil || tok == "" {
		t.Fatalf("GenerateAdminTokenWithTTL failed: %v", err)
	}
	if time.Until(exp) < 29*24*time.Hour {
		t.Fatalf("expected ~30d TTL, got %v", time.Until(exp))
	}

	// Simulate Backend Restart (Boot 2): wipe in-memory secret, re-run InitPersistentJWTSecret
	SetJWTSecret("ephemeral-before-db", false)
	InitPersistentJWTSecret(db, "", false)
	secondSecret := effectiveSecret()
	if secondSecret != firstSecret {
		t.Fatalf("secret changed across restart! boot1=%s boot2=%s", firstSecret, secondSecret)
	}

	// Pre-restart token MUST validate after restart
	r := gin.New()
	r.GET("/protected", AdminAuth(db), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected pre-restart token to stay valid (200), got %d body=%s", w.Code, w.Body.String())
	}

	// Transient DB failure MUST return 503 (NOT 401!) so client does not wipe localStorage token
	st.failTokenQry = errors.New("mysql restarting")
	w503 := httptest.NewRecorder()
	r.ServeHTTP(w503, req)
	if w503.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on transient DB error, got %d body=%s", w503.Code, w503.Body.String())
	}

	// Explicit token missing/expired returns 401
	st.failTokenQry = nil
	st.tokenCount = 0
	w401 := httptest.NewRecorder()
	r.ServeHTTP(w401, req)
	if w401.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when token absent in DB, got %d body=%s", w401.Code, w401.Body.String())
	}
}

func TestInitPersistentJWTSecretDistinguishesDBReadErrorFromNotFound(t *testing.T) {
	// 1. DB read error MUST NOT attempt an INSERT into platform_configs
	stReadErr := &authStubState{
		platformData:    map[string]string{},
		failPlatformQry: errors.New("connection refused"),
	}
	dbReadErr := openAuthStubDB(t, stReadErr)
	InitPersistentJWTSecret(dbReadErr, "", false)
	if stReadErr.insertCount != 0 {
		t.Fatalf("DB read error must not collapse into ErrRecordNotFound and attempt INSERT, got insertCount=%d", stReadErr.insertCount)
	}
	if len(effectiveSecret()) != 64 {
		t.Fatalf("expected ephemeral fallback secret on DB read error, got len=%d", len(effectiveSecret()))
	}

	// 2. DB write error still installs usable ephemeral secret without crashing
	stWriteErr := &authStubState{
		platformData:    map[string]string{},
		failPlatformIns: errors.New("disk full"),
	}
	dbWriteErr := openAuthStubDB(t, stWriteErr)
	InitPersistentJWTSecret(dbWriteErr, "", false)
	if stWriteErr.insertCount != 1 {
		t.Fatalf("expected 1 insert attempt on empty table, got %d", stWriteErr.insertCount)
	}
	if len(effectiveSecret()) != 64 {
		t.Fatalf("expected fallback secret on DB write error, got len=%d", len(effectiveSecret()))
	}
}
