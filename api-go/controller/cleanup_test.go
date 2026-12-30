package controller

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/clickbuffer"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// === 测试用极简 RESP Redis 服务 ===

type testMiniRedis struct {
	ln   net.Listener
	mu   sync.Mutex
	keys map[string]struct{}
}

func startTestRedis(t *testing.T, initialKeys ...string) (*testMiniRedis, *redis.Client) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	m := &testMiniRedis{
		ln:   ln,
		keys: make(map[string]struct{}, len(initialKeys)),
	}
	for _, k := range initialKeys {
		m.keys[k] = struct{}{}
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go m.handle(conn)
		}
	}()

	rdb := redis.NewClient(&redis.Options{
		Addr:     ln.Addr().String(),
		Protocol: 2,
	})
	t.Cleanup(func() {
		_ = rdb.Close()
		_ = ln.Close()
	})
	return m, rdb
}

func (m *testMiniRedis) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	for {
		args, err := readTestRESP(r)
		if err != nil || len(args) == 0 {
			return
		}
		_, _ = w.WriteString(m.exec(args))
		_ = w.Flush()
	}
}

func (m *testMiniRedis) exec(args []string) string {
	switch strings.ToUpper(args[0]) {
	case "HELLO":
		return "-ERR unknown command 'HELLO'\r\n"
	case "PING":
		return "+PONG\r\n"
	case "CLIENT":
		return "+OK\r\n"
	case "SCAN":
		pattern := "*"
		for i := 2; i+1 < len(args); i++ {
			if strings.ToUpper(args[i]) == "MATCH" {
				pattern = args[i+1]
				break
			}
		}
		prefix := strings.TrimSuffix(pattern, "*")
		m.mu.Lock()
		var matched []string
		for k := range m.keys {
			if strings.HasPrefix(k, prefix) {
				matched = append(matched, k)
			}
		}
		m.mu.Unlock()
		var b strings.Builder
		b.WriteString("*2\r\n$1\r\n0\r\n")
		fmt.Fprintf(&b, "*%d\r\n", len(matched))
		for _, k := range matched {
			fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(k), k)
		}
		return b.String()
	case "DEL":
		deleted := 0
		m.mu.Lock()
		for _, k := range args[1:] {
			if _, ok := m.keys[k]; ok {
				delete(m.keys, k)
				deleted++
			}
		}
		m.mu.Unlock()
		return fmt.Sprintf(":%d\r\n", deleted)
	default:
		return "+OK\r\n"
	}
}

func readTestRESP(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return strings.Fields(line), nil
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		sz, err := strconv.Atoi(strings.TrimPrefix(strings.TrimRight(hdr, "\r\n"), "$"))
		if err != nil {
			return nil, err
		}
		buf := make([]byte, sz+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:sz]))
	}
	return args, nil
}

// === 测试用 Cleanup SQL 驱动桩 ===

type cleanupDBState struct {
	mu                    sync.Mutex
	events                []sqlEvent
	nextTxID              int
	commits               int
	rollbacks             int
	validLinkIDs          []int64
	validLinkIDsOnRecheck []int64
	loadLinksCalls        int
	failLoadLinks         error
	failStats             error
	failOrphanDelete      error
	orphanClicks          int64
	orphanRules           int64
	orphanConvs           int64
	totalClicks           int64
	older7d               int64
	older30d              int64
	older90d              int64
	oldestAt              time.Time
	affectedTaskIDs       []int64
	remainCount           map[int64]int64
	remainLastAt          map[int64]time.Time
	pixelUpdates          map[int64]map[string]interface{}
	logDeleteRows         int64
	countQueryIdx         int
}

type cleanupConnector struct{ state *cleanupDBState }

func (c *cleanupConnector) Connect(context.Context) (driver.Conn, error) {
	return &cleanupConn{state: c.state}, nil
}
func (c *cleanupConnector) Driver() driver.Driver { return fakeDriver{} }

type cleanupConn struct {
	state *cleanupDBState
	inTx  bool
	txID  int
}

func (c *cleanupConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *cleanupConn) Close() error                        { return nil }
func (c *cleanupConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *cleanupConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.state.mu.Lock()
	c.state.nextTxID++
	c.txID = c.state.nextTxID
	c.state.mu.Unlock()
	c.inTx = true
	return &cleanupTx{conn: c}, nil
}

type cleanupTx struct{ conn *cleanupConn }

func (t *cleanupTx) Commit() error {
	t.conn.inTx = false
	t.conn.txID = 0
	t.conn.state.mu.Lock()
	t.conn.state.commits++
	t.conn.state.mu.Unlock()
	return nil
}

func (t *cleanupTx) Rollback() error {
	t.conn.inTx = false
	t.conn.txID = 0
	t.conn.state.mu.Lock()
	t.conn.state.rollbacks++
	t.conn.state.mu.Unlock()
	return nil
}

func (c *cleanupConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	vals := namedToValues(args)
	s := c.state
	s.mu.Lock()
	s.events = append(s.events, sqlEvent{query: query, args: vals, inTx: c.inTx, txID: c.txID})
	failOrphan := s.failOrphanDelete
	s.mu.Unlock()

	low := strings.ToLower(query)
	if strings.Contains(low, "delete from `conversions`") {
		if failOrphan != nil {
			return nil, failOrphan
		}
		return driver.RowsAffected(s.orphanConvs), nil
	}
	if strings.Contains(low, "delete from `routing_rules`") {
		return driver.RowsAffected(s.orphanRules), nil
	}
	if strings.Contains(low, "delete from `click_logs`") {
		if strings.Contains(low, "not exists") {
			return driver.RowsAffected(s.orphanClicks), nil
		}
		return driver.RowsAffected(s.logDeleteRows), nil
	}
	if strings.Contains(low, "update `pixel_tasks`") {
		s.mu.Lock()
		if s.pixelUpdates == nil {
			s.pixelUpdates = make(map[int64]map[string]interface{})
		}
		if len(vals) >= 4 {
			if taskID, ok := vals[len(vals)-1].(int64); ok {
				s.pixelUpdates[taskID] = map[string]interface{}{
					"last_converted_at": vals[0],
					"total_conversions": vals[1],
				}
			}
		}
		s.mu.Unlock()
		return driver.RowsAffected(1), nil
	}
	return driver.RowsAffected(0), nil
}

func (c *cleanupConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := namedToValues(args)
	s := c.state
	s.mu.Lock()
	s.events = append(s.events, sqlEvent{query: query, args: vals, inTx: c.inTx, txID: c.txID})
	failStats := s.failStats
	failLinks := s.failLoadLinks
	s.mu.Unlock()

	low := strings.ToLower(query)
	switch {
	case strings.Contains(low, "select `id` from `links`"):
		if failLinks != nil {
			return nil, failLinks
		}
		s.mu.Lock()
		s.loadLinksCalls++
		callNum := s.loadLinksCalls
		ids := s.validLinkIDs
		if callNum >= 2 && len(s.validLinkIDsOnRecheck) > 0 {
			ids = s.validLinkIDsOnRecheck
		}
		s.mu.Unlock()
		rows := make([][]driver.Value, 0, len(ids))
		for _, id := range ids {
			rows = append(rows, []driver.Value{id})
		}
		return &fakeRows{cols: []string{"id"}, data: rows}, nil

	case strings.Contains(low, "distinct `pixel_task_id`") && strings.Contains(low, "from `conversions`"):
		rows := make([][]driver.Value, 0, len(s.affectedTaskIDs))
		for _, id := range s.affectedTaskIDs {
			rows = append(rows, []driver.Value{id})
		}
		return &fakeRows{cols: []string{"pixel_task_id"}, data: rows}, nil

	case strings.Contains(low, "select `created_at` from `click_logs`"):
		if !s.oldestAt.IsZero() {
			return &fakeRows{cols: []string{"created_at"}, data: [][]driver.Value{{s.oldestAt}}}, nil
		}
		return &fakeRows{cols: []string{"created_at"}}, nil

	case strings.Contains(low, "select `created_at` from `conversions`"):
		if len(vals) > 0 {
			if taskID, ok := vals[0].(int64); ok {
				if ts, exists := s.remainLastAt[taskID]; exists {
					return &fakeRows{cols: []string{"created_at"}, data: [][]driver.Value{{ts}}}, nil
				}
			}
		}
		return &fakeRows{cols: []string{"created_at"}}, nil

	case strings.Contains(low, "count(*)") && strings.Contains(low, "from `conversions`") && !strings.Contains(low, "not exists"):
		var cnt int64
		if len(vals) > 0 {
			if taskID, ok := vals[0].(int64); ok {
				cnt = s.remainCount[taskID]
			}
		}
		return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{cnt}}}, nil

	case strings.Contains(low, "count(*)"):
		if failStats != nil {
			return nil, failStats
		}
		switch {
		case strings.Contains(low, "from `click_logs`") && strings.Contains(low, "not exists"):
			return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{s.orphanClicks}}}, nil
		case strings.Contains(low, "from `routing_rules`") && strings.Contains(low, "not exists"):
			return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{s.orphanRules}}}, nil
		case strings.Contains(low, "from `conversions`") && strings.Contains(low, "not exists"):
			return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{s.orphanConvs}}}, nil
		case strings.Contains(low, "from `click_logs`") && !strings.Contains(low, "created_at <"):
			return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{s.totalClicks}}}, nil
		case strings.Contains(low, "from `click_logs`") && strings.Contains(low, "created_at <"):
			s.mu.Lock()
			idx := s.countQueryIdx
			s.countQueryIdx++
			s.mu.Unlock()
			var cnt int64
			switch idx % 3 {
			case 0:
				cnt = s.older7d
			case 1:
				cnt = s.older30d
			default:
				cnt = s.older90d
			}
			return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{cnt}}}, nil
		}
	}
	return &fakeRows{cols: []string{"id"}}, nil
}

func newCleanupGormDB(t *testing.T, state *cleanupDBState) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(&cleanupConnector{state: state})
	t.Cleanup(func() { _ = sqlDB.Close() })
	gdb, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("gorm.Open failed: %v", err)
	}
	return gdb
}

func TestParseRedisLinkID(t *testing.T) {
	cases := []struct {
		key, prefix string
		wantID      uint
		wantOK      bool
	}{
		{"sticky:12:1.2.3.4", "sticky:", 12, true},
		{"uv:99:20261224", "uv:", 99, true},
		{"sticky:0:1.2.3.4", "sticky:", 0, false},
		{"sticky:abc:1.2.3.4", "sticky:", 0, false},
		{"sticky:12", "sticky:", 0, false},
		{"other:12:1.2.3.4", "sticky:", 0, false},
	}
	for _, tc := range cases {
		id, ok := parseRedisLinkID(tc.key, tc.prefix)
		if id != tc.wantID || ok != tc.wantOK {
			t.Errorf("parseRedisLinkID(%q,%q) = (%d,%v), want (%d,%v)",
				tc.key, tc.prefix, id, ok, tc.wantID, tc.wantOK)
		}
	}
}

func TestCleanupGetStatsAndCleanOrphans(t *testing.T) {
	gin.SetMode(gin.TestMode)
	srv, rdb := startTestRedis(t,
		"sticky:5:1.1.1.1",
		"sticky:99:2.2.2.2",
		"uv:5:20261224",
		"uv:88:20261224",
		"link:by_code:abc",
	)

	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "demosite.log")
	if err := os.WriteFile(logFile, []byte("hello log line\n"), 0644); err != nil {
		t.Fatal(err)
	}

	oldest := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	lastRemain := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	state := &cleanupDBState{
		validLinkIDs:    []int64{5},
		orphanClicks:    15,
		orphanRules:     3,
		orphanConvs:     2,
		totalClicks:     100,
		older7d:         70,
		older30d:        40,
		older90d:        10,
		oldestAt:        oldest,
		affectedTaskIDs: []int64{10, 20},
		remainCount:     map[int64]int64{10: 0, 20: 4},
		remainLastAt:    map[int64]time.Time{20: lastRemain},
	}
	db := newCleanupGormDB(t, state)
	ctl := &CleanupController{
		DB:            db,
		Redis:         rdb,
		ServerLogPath: func() string { return logFile },
	}

	r := gin.New()
	r.GET("/stats", ctl.GetStats)
	r.POST("/orphans", ctl.CleanOrphans)

	// 1. 验证统计预览
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/stats", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /stats 期望 200,实际 %d body=%s", w.Code, w.Body.String())
	}
	var statsResp struct {
		Data struct {
			Orphans struct {
				ClickLogs    int64 `json:"click_logs"`
				RoutingRules int64 `json:"routing_rules"`
				Conversions  int64 `json:"conversions"`
				RedisKeys    int64 `json:"redis_keys"`
				Total        int64 `json:"total"`
			} `json:"orphans"`
			ClickLogs struct {
				Total       int64 `json:"total"`
				OlderThan7d int64 `json:"older_than_7d"`
			} `json:"click_logs"`
			ServerLog struct {
				Exists    bool  `json:"exists"`
				SizeBytes int64 `json:"size_bytes"`
			} `json:"server_log"`
			RedisEnabled bool   `json:"redis_enabled"`
			RedisError   string `json:"redis_error"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &statsResp); err != nil {
		t.Fatalf("解析 /stats 响应失败: %v", err)
	}
	if statsResp.Data.Orphans.ClickLogs != 15 ||
		statsResp.Data.Orphans.RoutingRules != 3 ||
		statsResp.Data.Orphans.Conversions != 2 ||
		statsResp.Data.Orphans.RedisKeys != 2 ||
		statsResp.Data.Orphans.Total != 22 {
		t.Fatalf("孤儿统计不符合预期: %+v", statsResp.Data.Orphans)
	}
	if !statsResp.Data.ServerLog.Exists || statsResp.Data.ServerLog.SizeBytes != 15 {
		t.Fatalf("运行日志状态不符合预期: %+v", statsResp.Data.ServerLog)
	}
	if !statsResp.Data.RedisEnabled || statsResp.Data.RedisError != "" {
		t.Fatalf("Redis 状态不符合预期: enabled=%v err=%q", statsResp.Data.RedisEnabled, statsResp.Data.RedisError)
	}

	// 2. 执行孤儿清理
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodPost, "/orphans", nil))
	if w2.Code != http.StatusOK {
		t.Fatalf("POST /orphans 期望 200,实际 %d body=%s", w2.Code, w2.Body.String())
	}
	if state.commits != 1 || state.rollbacks != 0 {
		t.Fatalf("期望主事务提交 1 次回滚 0 次,实际 commit=%d rollback=%d", state.commits, state.rollbacks)
	}

	// 像素任务重算必须正确
	if state.pixelUpdates[10]["total_conversions"] != int64(0) || state.pixelUpdates[10]["last_converted_at"] != nil {
		t.Fatalf("任务 10 剩余 0 条时应清零: %+v", state.pixelUpdates[10])
	}
	if state.pixelUpdates[20]["total_conversions"] != int64(4) {
		t.Fatalf("任务 20 剩余 4 条时应重算为 4: %+v", state.pixelUpdates[20])
	}

	// Redis 只应删除不存在短链 88 / 99 的键,必须保留有效短链 5 和其他前缀键
	srv.mu.Lock()
	_, keepSticky5 := srv.keys["sticky:5:1.1.1.1"]
	_, keepUV5 := srv.keys["uv:5:20261224"]
	_, keepOther := srv.keys["link:by_code:abc"]
	_, hasOrphan99 := srv.keys["sticky:99:2.2.2.2"]
	_, hasOrphan88 := srv.keys["uv:88:20261224"]
	srv.mu.Unlock()
	if !keepSticky5 || !keepUV5 || !keepOther {
		t.Fatalf("有效短链或无关 Redis 键被误删: sticky5=%v uv5=%v other=%v", keepSticky5, keepUV5, keepOther)
	}
	if hasOrphan99 || hasOrphan88 {
		t.Fatalf("孤儿 Redis 键未清理: sticky99=%v uv88=%v", hasOrphan99, hasOrphan88)
	}
}

func TestCleanupOrphansFailClosedOnErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("db delete failure rolls back and leaves redis untouched", func(t *testing.T) {
		srv, rdb := startTestRedis(t, "sticky:99:2.2.2.2")
		state := &cleanupDBState{
			validLinkIDs:     []int64{5},
			failOrphanDelete: errors.New("lock timeout"),
		}
		ctl := &CleanupController{DB: newCleanupGormDB(t, state), Redis: rdb}
		r := gin.New()
		r.POST("/orphans", ctl.CleanOrphans)

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orphans", nil))
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("DB 删除失败应返回 500,实际 %d", w.Code)
		}
		if state.commits != 0 || state.rollbacks != 1 {
			t.Fatalf("应回滚事务: commit=%d rollback=%d", state.commits, state.rollbacks)
		}
		srv.mu.Lock()
		_, stillThere := srv.keys["sticky:99:2.2.2.2"]
		srv.mu.Unlock()
		if !stillThere {
			t.Fatal("DB 事务回滚后不应清理 Redis")
		}
	})

	t.Run("load valid link ids error must not wipe active redis keys", func(t *testing.T) {
		srv, rdb := startTestRedis(t, "sticky:5:1.1.1.1")
		state := &cleanupDBState{
			failLoadLinks: errors.New("db hiccup"),
		}
		ctl := &CleanupController{DB: newCleanupGormDB(t, state), Redis: rdb}
		r := gin.New()
		r.POST("/orphans", ctl.CleanOrphans)

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orphans", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("DB 清理成功但 Redis 跳过应返回 200 并附带 redis_error,实际 %d", w.Code)
		}
		srv.mu.Lock()
		_, activeKept := srv.keys["sticky:5:1.1.1.1"]
		srv.mu.Unlock()
		if !activeKept {
			t.Fatal("读取有效短链列表失败时绝不能清空活跃短链的 Redis 缓存")
		}
		if !strings.Contains(w.Body.String(), "已跳过 Redis 清理") {
			t.Fatalf("应明确回报 redis_error,实际 body=%s", w.Body.String())
		}
	})

	t.Run("redis post-scan recheck protects newly created link", func(t *testing.T) {
		srv, rdb := startTestRedis(t, "sticky:5:1.1.1.1", "sticky:99:2.2.2.2", "uv:88:20261224")
		// 初次快照只有短链 5; 扫描期间新建了短链 99, 二次复核返回 [5, 99]
		state := &cleanupDBState{
			validLinkIDs:          []int64{5},
			validLinkIDsOnRecheck: []int64{5, 99},
		}
		ctl := &CleanupController{DB: newCleanupGormDB(t, state), Redis: rdb}
		r := gin.New()
		r.POST("/orphans", ctl.CleanOrphans)

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orphans", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("期望 200,实际 %d body=%s", w.Code, w.Body.String())
		}
		srv.mu.Lock()
		_, keep5 := srv.keys["sticky:5:1.1.1.1"]
		_, keepNew99 := srv.keys["sticky:99:2.2.2.2"]
		_, hasOrphan88 := srv.keys["uv:88:20261224"]
		srv.mu.Unlock()
		if !keep5 || !keepNew99 {
			t.Fatalf("二次复核必须保护扫描期间新建短链 99 的键: keep5=%v keepNew99=%v", keep5, keepNew99)
		}
		if hasOrphan88 {
			t.Fatal("真正孤儿短链 88 的键应被清理")
		}
	})
}

func TestCleanupLogsValidationAndBufferCutoff(t *testing.T) {
	gin.SetMode(gin.TestMode)
	state := &cleanupDBState{logDeleteRows: 42}
	db := newCleanupGormDB(t, state)
	ctl := &CleanupController{DB: db}

	origBuf := clickbuffer.Default()
	cb := clickbuffer.New(db, clickbuffer.Options{Capacity: 16, BatchSize: 8, FlushInterval: time.Hour})
	clickbuffer.SetDefault(cb)
	t.Cleanup(func() { clickbuffer.SetDefault(origBuf) })

	r := gin.New()
	r.POST("/logs", ctl.CleanLogs)

	// 1. 非法或空 retention 必须被 400 拒绝(严禁默认成 all)
	for _, body := range []string{`{}`, `{"retention":""}`, `{"retention":"1d"}`} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/logs", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("body=%s 期望 400,实际 %d", body, w.Code)
		}
	}

	// 2. 合法 retention=all 推进 clickbuffer 水位并删除日志
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/logs", bytes.NewBufferString(`{"retention":"all"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("retention=all 期望 200,实际 %d body=%s", w.Code, w.Body.String())
	}

	// 清理时间点之前的延迟 Push 应被 clickbuffer 丢弃
	cb.Push(model.ClickLog{LinkID: 1, ShortCode: "x", CreatedAt: time.Now().Add(-time.Second)})
	if _, _, qlen := cb.Stats(); qlen != 0 {
		t.Fatalf("清理全部日志前的旧时间点 Push 应被丢弃,实际队列=%d", qlen)
	}
	// 清理之后的新点击正常入队
	cb.Push(model.ClickLog{LinkID: 1, ShortCode: "x", CreatedAt: time.Now().Add(time.Minute)})
	if _, _, qlen := cb.Stats(); qlen != 1 {
		t.Fatalf("清理之后的新点击应正常入队,期望队列=1,实际=%d", qlen)
	}
}

func TestCleanupServerLogTruncatesInPlaceAndRejectsSymlink(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("regular file is truncated in place", func(t *testing.T) {
		tmpDir := t.TempDir()
		logFile := filepath.Join(tmpDir, "demosite.log")
		content := strings.Repeat("log line\n", 10)
		if err := os.WriteFile(logFile, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}

		ctl := &CleanupController{ServerLogPath: func() string { return logFile }}
		r := gin.New()
		r.POST("/server-log", ctl.CleanServerLog)

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/server-log", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("期望 200,实际 %d body=%s", w.Code, w.Body.String())
		}

		info, err := os.Stat(logFile)
		if err != nil {
			t.Fatalf("原地截断后文件仍应存在: %v", err)
		}
		if info.Size() != 0 {
			t.Fatalf("截断后文件大小应为 0,实际 %d", info.Size())
		}
		if !strings.Contains(w.Body.String(), fmt.Sprintf(`"freed_bytes":%d`, len(content))) {
			t.Fatalf("应返回释放字节数 %d,实际 body=%s", len(content), w.Body.String())
		}
	})

	t.Run("symlink is rejected and target untouched", func(t *testing.T) {
		tmpDir := t.TempDir()
		secret := filepath.Join(tmpDir, "target.txt")
		if err := os.WriteFile(secret, []byte("do-not-truncate"), 0644); err != nil {
			t.Fatal(err)
		}
		linkPath := filepath.Join(tmpDir, "demosite.log")
		if err := os.Symlink(secret, linkPath); err != nil {
			t.Fatal(err)
		}

		ctl := &CleanupController{ServerLogPath: func() string { return linkPath }}
		r := gin.New()
		r.POST("/server-log", ctl.CleanServerLog)

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/server-log", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("期望 200 (exists=false),实际 %d", w.Code)
		}
		raw, err := os.ReadFile(secret)
		if err != nil || string(raw) != "do-not-truncate" {
			t.Fatalf("符号链接指向的目标文件绝不能被截断! got=%q err=%v", string(raw), err)
		}
	})
}
