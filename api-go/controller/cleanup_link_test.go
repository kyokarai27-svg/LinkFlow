package controller

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/clickbuffer"
	"demosite-api/pkg/deltacounter"
	"demosite-api/pkg/linkcache"
	"demosite-api/pkg/linkcounter"
	"demosite-api/pkg/uvtracker"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type linkCleanDBState struct {
	mu              sync.Mutex
	events          []sqlEvent
	nextTxID        int
	commits         int
	rollbacks       int
	linkFound       bool
	firstErr        error
	failConvDelete  error
	pixelTaskID     int64
	linkTotalClicks int64
	clickBuckets    [7]int64 // total, d1, d3, d7, d15, d30, d90
	convBuckets     [7]int64
	oldestAt        time.Time
	newestAt        time.Time
	deletedClicks   int64
	deletedConvs    int64
	affectedTasks   []int64
	remainTaskConvs map[int64]int64
	remainLinkTotal int64
	remainLinkUV    int64
	remainLinkConvs int64
	ruleIDs         []int64
	remainRuleCnt   map[int64]int64
	linkUpdates     map[string]interface{}
}

type linkCleanConnector struct{ state *linkCleanDBState }

func (c *linkCleanConnector) Connect(context.Context) (driver.Conn, error) {
	return &linkCleanConn{state: c.state}, nil
}
func (c *linkCleanConnector) Driver() driver.Driver { return fakeDriver{} }

type linkCleanConn struct {
	state *linkCleanDBState
	inTx  bool
	txID  int
}

func (c *linkCleanConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *linkCleanConn) Close() error                        { return nil }
func (c *linkCleanConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *linkCleanConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.state.mu.Lock()
	c.state.nextTxID++
	c.txID = c.state.nextTxID
	c.state.mu.Unlock()
	c.inTx = true
	return &linkCleanTx{conn: c}, nil
}

type linkCleanTx struct{ conn *linkCleanConn }

func (t *linkCleanTx) Commit() error {
	t.conn.inTx = false
	t.conn.txID = 0
	t.conn.state.mu.Lock()
	t.conn.state.commits++
	t.conn.state.mu.Unlock()
	return nil
}

func (t *linkCleanTx) Rollback() error {
	t.conn.inTx = false
	t.conn.txID = 0
	t.conn.state.mu.Lock()
	t.conn.state.rollbacks++
	t.conn.state.mu.Unlock()
	return nil
}

func (c *linkCleanConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	vals := namedToValues(args)
	s := c.state
	s.mu.Lock()
	s.events = append(s.events, sqlEvent{query: query, args: vals, inTx: c.inTx, txID: c.txID})
	failConv := s.failConvDelete
	s.mu.Unlock()

	low := strings.ToLower(query)
	switch {
	case strings.Contains(low, "delete from `click_logs`"):
		if c.txID == 1 {
			return driver.RowsAffected(s.deletedClicks), nil
		}
		return driver.RowsAffected(0), nil
	case strings.Contains(low, "delete from `conversions`"):
		if failConv != nil {
			return nil, failConv
		}
		return driver.RowsAffected(s.deletedConvs), nil
	case strings.Contains(low, "update `links`"):
		s.mu.Lock()
		s.linkUpdates = map[string]interface{}{"query": query, "args": vals}
		s.mu.Unlock()
		return driver.RowsAffected(1), nil
	}
	return driver.RowsAffected(1), nil
}

func (c *linkCleanConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := namedToValues(args)
	s := c.state
	s.mu.Lock()
	s.events = append(s.events, sqlEvent{query: query, args: vals, inTx: c.inTx, txID: c.txID})
	s.mu.Unlock()

	low := strings.ToLower(query)
	switch {
	case strings.Contains(low, "from `links`"):
		if s.firstErr != nil {
			return nil, s.firstErr
		}
		if !s.linkFound {
			return &fakeRows{cols: []string{"id"}}, nil
		}
		var pid driver.Value
		if s.pixelTaskID > 0 {
			pid = s.pixelTaskID
		}
		return &fakeRows{
			cols: []string{"id", "short_code", "title", "status", "total_clicks", "unique_visitors", "conversions", "pixel_task_id"},
			data: [][]driver.Value{{int64(5), "abc123", "Test Link", "active", s.linkTotalClicks, int64(50), int64(4), pid}},
		}, nil

	case strings.Contains(low, "as d1") && strings.Contains(low, "from `click_logs`"):
		b := s.clickBuckets
		return &fakeRows{
			cols: []string{"total", "d1", "d3", "d7", "d15", "d30", "d90"},
			data: [][]driver.Value{{b[0], b[1], b[2], b[3], b[4], b[5], b[6]}},
		}, nil

	case strings.Contains(low, "as d1") && strings.Contains(low, "from `conversions`"):
		b := s.convBuckets
		return &fakeRows{
			cols: []string{"total", "d1", "d3", "d7", "d15", "d30", "d90"},
			data: [][]driver.Value{{b[0], b[1], b[2], b[3], b[4], b[5], b[6]}},
		}, nil

	case strings.Contains(low, "select `created_at` from `click_logs`") && strings.Contains(low, "asc"):
		return &fakeRows{cols: []string{"created_at"}, data: [][]driver.Value{{s.oldestAt}}}, nil

	case strings.Contains(low, "select `created_at` from `click_logs`") && strings.Contains(low, "desc"):
		return &fakeRows{cols: []string{"created_at"}, data: [][]driver.Value{{s.newestAt}}}, nil

	case strings.Contains(low, "distinct `pixel_task_id`") && strings.Contains(low, "from `conversions`"):
		rows := make([][]driver.Value, 0, len(s.affectedTasks))
		for _, id := range s.affectedTasks {
			rows = append(rows, []driver.Value{id})
		}
		return &fakeRows{cols: []string{"pixel_task_id"}, data: rows}, nil

	case strings.Contains(low, "from `routing_rules`"):
		rows := make([][]driver.Value, 0, len(s.ruleIDs))
		for _, id := range s.ruleIDs {
			rows = append(rows, []driver.Value{id})
		}
		return &fakeRows{cols: []string{"id"}, data: rows}, nil

	case strings.Contains(low, "count(distinct ip) as uv"):
		return &fakeRows{
			cols: []string{"total", "uv"},
			data: [][]driver.Value{{s.remainLinkTotal, s.remainLinkUV}},
		}, nil

	case strings.Contains(low, "group by `rule_id`"):
		rows := make([][]driver.Value, 0, len(s.remainRuleCnt))
		for rid, cnt := range s.remainRuleCnt {
			rows = append(rows, []driver.Value{rid, cnt})
		}
		return &fakeRows{cols: []string{"rule_id", "cnt"}, data: rows}, nil

	case strings.Contains(low, "count(*)") && strings.Contains(low, "from `conversions`"):
		if strings.Contains(low, "link_id = ?") {
			return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{s.remainLinkConvs}}}, nil
		}
		var cnt int64
		if len(vals) > 0 {
			if tid, ok := vals[0].(int64); ok {
				cnt = s.remainTaskConvs[tid]
			}
		}
		return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{cnt}}}, nil
	}
	return &fakeRows{cols: []string{"id"}}, nil
}

func newLinkCleanGormDB(t *testing.T, state *linkCleanDBState) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(&linkCleanConnector{state: state})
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

func TestParseLinkCleanupRetention(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for _, valid := range []string{"1d", "3d", "7d", "15d", "30d", "90d", "all"} {
		cutoff, delAll, ok := parseLinkCleanupRetention(valid, now)
		if !ok || cutoff.IsZero() {
			t.Fatalf("retention=%q 应有效,实际 ok=%v cutoff=%v", valid, ok, cutoff)
		}
		if (valid == "all") != delAll {
			t.Fatalf("retention=%q deleteAll=%v 不符预期", valid, delAll)
		}
	}
	for _, invalid := range []string{"", "2d", "365d", "none"} {
		if _, _, ok := parseLinkCleanupRetention(invalid, now); ok {
			t.Fatalf("非法 retention=%q 应被拒绝", invalid)
		}
	}
}

func TestGetLinkCleanupPreview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldest := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	newest := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	state := &linkCleanDBState{
		linkFound:       true,
		linkTotalClicks: 1000,
		clickBuckets:    [7]int64{500, 420, 350, 260, 180, 90, 10},
		convBuckets:     [7]int64{20, 18, 15, 10, 6, 3, 1},
		oldestAt:        oldest,
		newestAt:        newest,
	}
	ctl := &CleanupController{DB: newLinkCleanGormDB(t, state)}
	r := gin.New()
	r.GET("/api/admin/links/:id/cleanup/preview", ctl.GetLinkCleanupPreview)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/admin/links/5/cleanup/preview", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200,实际 %d body=%s", w.Code, w.Body.String())
	}

	var resp struct {
		Data struct {
			Link struct {
				ID          uint   `json:"id"`
				ShortCode   string `json:"short_code"`
				TotalClicks int64  `json:"total_clicks"`
			} `json:"link"`
			Buckets map[string]struct {
				ClickLogs   int64 `json:"click_logs"`
				Conversions int64 `json:"conversions"`
			} `json:"buckets"`
			ClickLogsTotal   int64 `json:"click_logs_total"`
			ConversionsTotal int64 `json:"conversions_total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if resp.Data.Link.ShortCode != "abc123" || resp.Data.ClickLogsTotal != 500 || resp.Data.ConversionsTotal != 20 {
		t.Fatalf("基础汇总不符预期: %+v", resp.Data)
	}
	if resp.Data.Buckets["1d"].ClickLogs != 420 || resp.Data.Buckets["3d"].ClickLogs != 350 || resp.Data.Buckets["all"].ClickLogs != 500 {
		t.Fatalf("分档点击日志数量不符预期: %+v", resp.Data.Buckets)
	}
	if resp.Data.Buckets["3d"].Conversions != 15 || resp.Data.Buckets["all"].Conversions != 20 {
		t.Fatalf("分档转化数量不符预期: %+v", resp.Data.Buckets)
	}

	// 不存在的短链返回 404
	state.linkFound = false
	w404 := httptest.NewRecorder()
	r.ServeHTTP(w404, httptest.NewRequest(http.MethodGet, "/api/admin/links/999/cleanup/preview", nil))
	if w404.Code != http.StatusNotFound {
		t.Fatalf("不存在短链应返回 404,实际 %d", w404.Code)
	}
}

func TestCleanLinkDataPartialAndCaches(t *testing.T) {
	gin.SetMode(gin.TestMode)
	srv, rdb := startTestRedis(t, "sticky:5:1.1.1.1", "sticky:6:2.2.2.2", "uv:5:20261224", "uv:6:20261224")

	state := &linkCleanDBState{
		linkFound:       true,
		pixelTaskID:     10,
		linkTotalClicks: 500,
		deletedClicks:   350,
		deletedConvs:    3,
		affectedTasks:   []int64{10},
		remainTaskConvs: map[int64]int64{10: 0},
		remainLinkTotal: 150,
		remainLinkUV:    60,
		remainLinkConvs: 1,
		ruleIDs:         []int64{101, 102},
		remainRuleCnt:   map[int64]int64{101: 100, 102: 50},
	}
	db := newLinkCleanGormDB(t, state)

	origCache := linkcache.Default()
	origBuf := clickbuffer.Default()
	origLC := linkcounter.Default()
	origRC := ruleClickCounter()
	origUV := uvtracker.Default()

	lc := linkcache.New(db, nil, time.Hour)
	cb := clickbuffer.New(db, clickbuffer.Options{Capacity: 16, BatchSize: 8, FlushInterval: time.Hour})
	lcnt := linkcounter.New(db, time.Hour)
	rcnt := deltacounter.New(db, "routing_rules", "clicks", time.Hour)
	uvt := uvtracker.New(db, rdb)

	linkcache.SetDefault(lc)
	clickbuffer.SetDefault(cb)
	linkcounter.SetDefault(lcnt)
	SetRuleClickCounter(rcnt)
	uvtracker.SetDefault(uvt)
	t.Cleanup(func() {
		lc.Stop()
		linkcache.SetDefault(origCache)
		clickbuffer.SetDefault(origBuf)
		linkcounter.SetDefault(origLC)
		SetRuleClickCounter(origRC)
		uvtracker.SetDefault(origUV)
	})

	ctl := &CleanupController{DB: db, Redis: rdb}
	r := gin.New()
	r.POST("/api/admin/links/:id/cleanup", ctl.CleanLinkData)

	body := `{"retention":"3d","include_conversions":true,"sync_stats":true,"clear_caches":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/admin/links/5/cleanup", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200,实际 %d body=%s", w.Code, w.Body.String())
	}

	if state.commits < 1 || state.rollbacks != 0 {
		t.Fatalf("事务状态异常: commits=%d rollbacks=%d", state.commits, state.rollbacks)
	}
	if state.linkUpdates == nil {
		t.Fatal("开启 sync_stats + include_conversions 时应更新 links 汇总字段")
	}

	// 验证 clickbuffer 只丢弃 3 天前的短链 5 旧日志,保留短链 5 的新日志和短链 6 的旧日志
	cb.Push(model.ClickLog{LinkID: 5, ShortCode: "abc123", CreatedAt: time.Now().AddDate(0, 0, -5)})
	if _, _, qlen := cb.Stats(); qlen != 0 {
		t.Fatalf("短链 5 的 5 天前日志应被截断水位丢弃,实际队列=%d", qlen)
	}
	cb.Push(model.ClickLog{LinkID: 5, ShortCode: "abc123", CreatedAt: time.Now()})
	cb.Push(model.ClickLog{LinkID: 6, ShortCode: "other", CreatedAt: time.Now().AddDate(0, 0, -5)})
	if _, _, qlen := cb.Stats(); qlen != 2 {
		t.Fatalf("短链 5 新日志与短链 6 日志不应被丢弃,期望队列=2,实际=%d", qlen)
	}

	// 验证 Redis 仅清理短链 5 的 sticky/uv 键,保留短链 6
	srv.mu.Lock()
	_, hasS5 := srv.keys["sticky:5:1.1.1.1"]
	_, hasU5 := srv.keys["uv:5:20261224"]
	_, hasS6 := srv.keys["sticky:6:2.2.2.2"]
	_, hasU6 := srv.keys["uv:6:20261224"]
	srv.mu.Unlock()
	if hasS5 || hasU5 {
		t.Fatalf("短链 5 的 Redis 缓存应已清理: sticky5=%v uv5=%v", hasS5, hasU5)
	}
	if !hasS6 || !hasU6 {
		t.Fatalf("其他短链 6 的 Redis 缓存不应被误删: sticky6=%v uv6=%v", hasS6, hasU6)
	}
}

func TestCleanLinkDataValidationAndRollback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	srv, rdb := startTestRedis(t, "sticky:5:1.1.1.1")

	state := &linkCleanDBState{
		linkFound:      true,
		failConvDelete: errors.New("conv delete failed"),
	}
	ctl := &CleanupController{DB: newLinkCleanGormDB(t, state), Redis: rdb}
	r := gin.New()
	r.POST("/api/admin/links/:id/cleanup", ctl.CleanLinkData)

	// 1. 非法 retention 返回 400
	w400 := httptest.NewRecorder()
	req400 := httptest.NewRequest(http.MethodPost, "/api/admin/links/5/cleanup", bytes.NewBufferString(`{"retention":""}`))
	req400.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w400, req400)
	if w400.Code != http.StatusBadRequest {
		t.Fatalf("空 retention 应返回 400,实际 %d", w400.Code)
	}

	// 2. 事务中途失败必须回滚且不能清 Redis
	w500 := httptest.NewRecorder()
	req500 := httptest.NewRequest(http.MethodPost, "/api/admin/links/5/cleanup",
		bytes.NewBufferString(`{"retention":"all","include_conversions":true,"clear_caches":true}`))
	req500.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w500, req500)
	if w500.Code != http.StatusInternalServerError {
		t.Fatalf("事务失败应返回 500,实际 %d", w500.Code)
	}
	if state.commits != 0 || state.rollbacks != 1 {
		t.Fatalf("应回滚事务: commits=%d rollbacks=%d", state.commits, state.rollbacks)
	}
	srv.mu.Lock()
	_, stillThere := srv.keys["sticky:5:1.1.1.1"]
	srv.mu.Unlock()
	if !stillThere {
		t.Fatal("事务回滚后不应清理 Redis")
	}
}

func TestCleanLinkDataClampsConversionRateAt99999(t *testing.T) {
	gin.SetMode(gin.TestMode)
	state := &linkCleanDBState{
		linkFound:       true,
		linkTotalClicks: 100,
		pixelTaskID:     10,
		remainLinkTotal: 1,
		remainLinkUV:    1,
		remainLinkConvs: 50, // 50/1 * 100 = 5000% > decimal(5,2) max 999.99
		deletedClicks:   99,
	}
	ctl := &CleanupController{DB: newLinkCleanGormDB(t, state)}
	r := gin.New()
	r.POST("/api/admin/links/:id/cleanup", ctl.CleanLinkData)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/admin/links/5/cleanup",
		bytes.NewBufferString(`{"retention":"7d","include_conversions":true,"sync_stats":true}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200,实际 %d body=%s", w.Code, w.Body.String())
	}

	foundClamped := false
	for _, ev := range state.events {
		if strings.Contains(strings.ToLower(ev.query), "update `links`") {
			for _, a := range ev.args {
				if f, ok := a.(float64); ok && f == 999.99 {
					foundClamped = true
				}
				if f, ok := a.(float64); ok && f > 999.99 {
					t.Fatalf("conversion_rate 未钳制在 999.99: got %.2f", f)
				}
			}
		}
	}
	if !foundClamped {
		t.Fatalf("期望 UPDATE links 写入钳制后的 conversion_rate=999.99, events=%+v", state.events)
	}
}
