package controller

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

	"demosite-api/model"
	"demosite-api/pkg/clickbuffer"
	"demosite-api/pkg/deltacounter"
	"demosite-api/pkg/linkcache"
	"demosite-api/pkg/linkcounter"
	"demosite-api/pkg/rrcounter"
	"demosite-api/pkg/uvtracker"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// === 仅用于单测的轻量 sql.Driver,记录真实 SQL/事务边界并返回预设结果 ===

type sqlEvent struct {
	query string
	args  []driver.Value
	inTx  bool
	txID  int
}

type fakeDBState struct {
	mu             sync.Mutex
	events         []sqlEvent
	nextTxID       int
	commits        int
	rollbacks      int
	linkFound      bool
	firstErr       error
	failConvDelete error
	ruleIDs        []int64
	pixelTaskIDs   []int64
	remainCount    map[int64]int64
	remainLastAt   map[int64]time.Time
	pixelUpdates   map[int64]map[string]interface{}
}

type fakeConnector struct {
	state *fakeDBState
}

func (c *fakeConnector) Connect(context.Context) (driver.Conn, error) {
	return &fakeConn{state: c.state}, nil
}

func (c *fakeConnector) Driver() driver.Driver { return fakeDriver{} }

type fakeDriver struct{}

func (fakeDriver) Open(string) (driver.Conn, error) { return nil, errors.New("use OpenDB") }

type fakeConn struct {
	state *fakeDBState
	inTx  bool
	txID  int
}

func (c *fakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *fakeConn) Close() error                        { return nil }
func (c *fakeConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *fakeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.state.mu.Lock()
	c.state.nextTxID++
	c.txID = c.state.nextTxID
	c.state.mu.Unlock()
	c.inTx = true
	return &fakeTx{conn: c}, nil
}

type fakeTx struct{ conn *fakeConn }

func (t *fakeTx) Commit() error {
	t.conn.inTx = false
	t.conn.txID = 0
	t.conn.state.mu.Lock()
	t.conn.state.commits++
	t.conn.state.mu.Unlock()
	return nil
}

func (t *fakeTx) Rollback() error {
	t.conn.inTx = false
	t.conn.txID = 0
	t.conn.state.mu.Lock()
	t.conn.state.rollbacks++
	t.conn.state.mu.Unlock()
	return nil
}

func namedToValues(named []driver.NamedValue) []driver.Value {
	out := make([]driver.Value, len(named))
	for i, nv := range named {
		out[i] = nv.Value
	}
	return out
}

func (c *fakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	vals := namedToValues(args)
	s := c.state
	s.mu.Lock()
	s.events = append(s.events, sqlEvent{query: query, args: vals, inTx: c.inTx, txID: c.txID})
	failConv := s.failConvDelete
	s.mu.Unlock()

	low := strings.ToLower(query)
	if strings.Contains(low, "delete from `conversions`") && failConv != nil {
		return nil, failConv
	}
	if strings.Contains(low, "update `pixel_tasks`") {
		// GORM Updates map 按键名字母序生成 SET:
		// last_converted_at=?, total_conversions=?, updated_at=? WHERE id = ?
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
	}
	return driver.RowsAffected(1), nil
}

func (c *fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := namedToValues(args)
	s := c.state
	s.mu.Lock()
	s.events = append(s.events, sqlEvent{query: query, args: vals, inTx: c.inTx, txID: c.txID})
	linkFound := s.linkFound
	firstErr := s.firstErr
	ruleIDs := append([]int64(nil), s.ruleIDs...)
	pixelTaskIDs := append([]int64(nil), s.pixelTaskIDs...)
	remainCount := s.remainCount
	remainLastAt := s.remainLastAt
	s.mu.Unlock()

	low := strings.ToLower(query)
	switch {
	case strings.Contains(low, "from `links`"):
		if firstErr != nil {
			return nil, firstErr
		}
		if !linkFound {
			return &fakeRows{cols: []string{"id", "short_code"}}, nil
		}
		return &fakeRows{
			cols: []string{"id", "short_code", "original_url"},
			data: [][]driver.Value{{int64(5), "abc123", "https://example.com"}},
		}, nil

	case strings.Contains(low, "from `routing_rules`"):
		rows := make([][]driver.Value, 0, len(ruleIDs))
		for _, id := range ruleIDs {
			rows = append(rows, []driver.Value{id})
		}
		return &fakeRows{cols: []string{"id"}, data: rows}, nil

	case strings.Contains(low, "distinct `pixel_task_id`") && strings.Contains(low, "from `conversions`"):
		rows := make([][]driver.Value, 0, len(pixelTaskIDs))
		for _, id := range pixelTaskIDs {
			rows = append(rows, []driver.Value{id})
		}
		return &fakeRows{cols: []string{"pixel_task_id"}, data: rows}, nil

	case strings.Contains(low, "count(*)") && strings.Contains(low, "from `conversions`"):
		var cnt int64
		if len(vals) > 0 {
			if taskID, ok := vals[0].(int64); ok {
				cnt = remainCount[taskID]
			}
		}
		return &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{cnt}}}, nil

	case strings.Contains(low, "select `created_at` from `conversions`"):
		if len(vals) > 0 {
			if taskID, ok := vals[0].(int64); ok {
				if ts, exists := remainLastAt[taskID]; exists {
					return &fakeRows{cols: []string{"created_at"}, data: [][]driver.Value{{ts}}}, nil
				}
			}
		}
		return &fakeRows{cols: []string{"created_at"}}, nil
	}

	return &fakeRows{cols: []string{"id"}}, nil
}

type fakeRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func newFakeGormDB(t *testing.T, state *fakeDBState) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(&fakeConnector{state: state})
	t.Cleanup(func() { _ = sqlDB.Close() })

	gdb, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		Logger: logger.Discard,
	})
	if err != nil {
		t.Fatalf("gorm.Open failed: %v", err)
	}
	return gdb
}

func runDeleteRequest(db *gorm.DB, idParam string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	ctl := &LinkController{DB: db}
	r.DELETE("/api/admin/links/:id", ctl.Delete)

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/links/"+idParam, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func installRuntimeSingletons(t *testing.T, db *gorm.DB) (
	*linkcache.Cache,
	*clickbuffer.Buffer,
	*linkcounter.Counter,
	*rrcounter.Counter,
	*deltacounter.Counter,
	*uvtracker.Tracker,
) {
	t.Helper()
	origCache := linkcache.Default()
	origBuf := clickbuffer.Default()
	origLinkCnt := linkcounter.Default()
	origRR := rrcounter.Default()
	origRuleCnt := ruleClickCounter()
	origUV := uvtracker.Default()

	lc := linkcache.New(db, nil, time.Hour)
	cb := clickbuffer.New(db, clickbuffer.Options{Capacity: 16, BatchSize: 8, FlushInterval: time.Hour})
	lcnt := linkcounter.New(db, time.Hour)
	rrc := rrcounter.New(db, time.Hour)
	rcnt := deltacounter.New(db, "routing_rules", "clicks", time.Hour)
	uvt := uvtracker.New(db, nil)

	linkcache.SetDefault(lc)
	clickbuffer.SetDefault(cb)
	linkcounter.SetDefault(lcnt)
	rrcounter.SetDefault(rrc)
	SetRuleClickCounter(rcnt)
	uvtracker.SetDefault(uvt)

	t.Cleanup(func() {
		lc.Stop()
		linkcache.SetDefault(origCache)
		clickbuffer.SetDefault(origBuf)
		linkcounter.SetDefault(origLinkCnt)
		rrcounter.SetDefault(origRR)
		SetRuleClickCounter(origRuleCnt)
		uvtracker.SetDefault(origUV)
	})
	return lc, cb, lcnt, rrc, rcnt, uvt
}

func TestLinkDeleteCleansAllRelatedDataAndCaches(t *testing.T) {
	expectedLastAt := time.Date(2026, 12, 20, 8, 30, 0, 0, time.UTC)
	state := &fakeDBState{
		linkFound:    true,
		ruleIDs:      []int64{101, 102},
		pixelTaskIDs: []int64{10, 20},
		remainCount:  map[int64]int64{10: 0, 20: 3},
		remainLastAt: map[int64]time.Time{20: expectedLastAt},
	}
	db := newFakeGormDB(t, state)
	lc, cb, lcnt, rrc, rcnt, uvt := installRuntimeSingletons(t, db)

	// 预热各类缓存/计数器
	if got := lc.GetByCode(context.Background(), "abc123"); got == nil {
		t.Fatal("测试前置: linkcache 应缓存 abc123")
	}
	lcnt.Incr(5)
	lcnt.Incr(6)
	rrc.Next(5, 10)
	rrc.Next(6, 20)
	rcnt.Add(101, 4)
	rcnt.Add(102, 5)
	rcnt.Add(201, 9) // 其他链接的规则

	w := runDeleteRequest(db, "5")
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200,实际 %d, body=%s", w.Code, w.Body.String())
	}

	// 1. 事务提交与 SQL 完整性验证:
	//    txID=1 为显式级联删除事务;txID=2 为 DiscardLink 屏障后的补扫 DELETE(GORM 默认单语句事务)。
	if state.commits != 2 || state.rollbacks != 0 {
		t.Fatalf("期望提交 2 次(主事务 + 补扫)、回滚 0 次,实际 commit=%d rollback=%d", state.commits, state.rollbacks)
	}

	var (
		deletedRulesInTx       bool
		deletedClicksInTx      bool
		deletedClicksPostSweep bool
		deletedConversionsInTx bool
		deletedLinkInTx        bool
	)
	for _, ev := range state.events {
		low := strings.ToLower(ev.query)
		switch {
		case strings.Contains(low, "delete from `routing_rules`") && ev.txID == 1:
			deletedRulesInTx = true
		case strings.Contains(low, "delete from `click_logs`") && strings.Contains(low, "short_code"):
			if ev.txID == 1 {
				deletedClicksInTx = true
			} else if ev.txID > 1 || !ev.inTx {
				deletedClicksPostSweep = true
			}
		case strings.Contains(low, "delete from `conversions`") && strings.Contains(low, "short_code") && ev.txID == 1:
			deletedConversionsInTx = true
		case strings.Contains(low, "delete from `links`") && ev.txID == 1:
			deletedLinkInTx = true
		}
	}
	if !deletedRulesInTx || !deletedClicksInTx || !deletedConversionsInTx || !deletedLinkInTx {
		t.Fatalf("事务内级联删除不完整: rules=%v clicks=%v conversions=%v link=%v",
			deletedRulesInTx, deletedClicksInTx, deletedConversionsInTx, deletedLinkInTx)
	}
	if !deletedClicksPostSweep {
		t.Fatal("缺少 clickbuffer.DiscardLink 屏障后的 click_logs 补扫 DELETE")
	}

	// 2. 受影响像素任务的统计必须准确重算
	u10 := state.pixelUpdates[10]
	if u10 == nil || u10["total_conversions"] != int64(0) || u10["last_converted_at"] != nil {
		t.Fatalf("像素任务 10 剩余 0 条转化时应清零统计,实际: %+v", u10)
	}
	u20 := state.pixelUpdates[20]
	if u20 == nil || u20["total_conversions"] != int64(3) {
		t.Fatalf("像素任务 20 剩余 3 条转化时应重算为 3,实际: %+v", u20)
	}
	if gotTs, ok := u20["last_converted_at"].(time.Time); !ok || !gotTs.Equal(expectedLastAt) {
		t.Fatalf("像素任务 20 最近转化时间应为 %v,实际 %+v", expectedLastAt, u20["last_converted_at"])
	}

	// 3. linkcache 必须已被失效(现在 DB 标记 linkFound=false,再读应返回 nil)
	state.mu.Lock()
	state.linkFound = false
	state.mu.Unlock()
	if got := lc.GetByCode(context.Background(), "abc123"); got != nil {
		t.Fatal("删除后 linkcache 仍命中旧缓存")
	}

	// 4. clickbuffer 已对短链 5 生效墓碑(再 Push 直接被丢弃,队列长度不变)
	cb.Push(model.ClickLog{LinkID: 5, ShortCode: "abc123"})
	if _, _, qlen := cb.Stats(); qlen != 0 {
		t.Fatalf("已删短链 5 的后续 Push 应被 clickbuffer 丢弃,实际队列长度=%d", qlen)
	}
	cb.Push(model.ClickLog{LinkID: 6, ShortCode: "keep6"})
	if _, _, qlen := cb.Stats(); qlen != 1 {
		t.Fatalf("未删短链 6 的 Push 不应受影响,期望队列长度 1,实际=%d", qlen)
	}

	// 5. rrcounter: link 5 被清理(重新播种从 1 开始), link 6 保持递增(22)
	if got := rrc.Next(5, 0); got != 1 {
		t.Fatalf("rrcounter 中短链 5 应已清理,期望重新从 1 开始,实际=%d", got)
	}
	if got := rrc.Next(6, 0); got != 22 {
		t.Fatalf("rrcounter 中未删短链 6 不应受影响,期望 22,实际=%d", got)
	}

	// 6. uvtracker: link 5 被墓碑拦截, link 6 正常
	if uvt.Track(context.Background(), 5, "1.1.1.1") {
		t.Fatal("uvtracker 应已屏蔽已删短链 5")
	}
	if !uvt.Track(context.Background(), 6, "1.1.1.1") {
		t.Fatal("uvtracker 不应屏蔽未删短链 6")
	}

	// 7. linkcounter / ruleClickCounter: 触发落库,断言已删除的 link 5 与 rule 101/102 不再产生 UPDATE,
	//    仅未删除的 link 6 与 rule 201 会落库。
	beforeFlushIdx := len(state.events)
	lcnt.Start()
	lcnt.Stop()
	rcnt.Start()
	rcnt.Stop()

	var flushedLinkIDs []int64
	var flushedRuleIDs []int64
	for _, ev := range state.events[beforeFlushIdx:] {
		low := strings.ToLower(ev.query)
		if strings.Contains(low, "update `links`") && len(ev.args) >= 2 {
			if id, ok := ev.args[len(ev.args)-1].(int64); ok {
				flushedLinkIDs = append(flushedLinkIDs, id)
			}
		}
		if strings.Contains(low, "update `routing_rules`") && len(ev.args) >= 2 {
			if id, ok := ev.args[len(ev.args)-1].(int64); ok {
				flushedRuleIDs = append(flushedRuleIDs, id)
			}
		}
	}
	if len(flushedLinkIDs) != 1 || flushedLinkIDs[0] != 6 {
		t.Fatalf("linkcounter flush 期望仅更新未删短链 [6],实际更新 %v", flushedLinkIDs)
	}
	if len(flushedRuleIDs) != 1 || flushedRuleIDs[0] != 201 {
		t.Fatalf("ruleClickCounter flush 期望仅更新未删规则 [201],实际更新 %v", flushedRuleIDs)
	}
}

func TestLinkDeleteRollsBackWithoutClearingCachesOnDBError(t *testing.T) {
	state := &fakeDBState{
		linkFound:      true,
		ruleIDs:        []int64{101},
		pixelTaskIDs:   []int64{10},
		failConvDelete: errors.New("simulated conversion delete error"),
	}
	db := newFakeGormDB(t, state)
	_, cb, _, rrc, _, uvt := installRuntimeSingletons(t, db)

	rrc.Next(5, 10) // 11

	w := runDeleteRequest(db, "5")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("删除转化失败时应返回 500,实际 %d, body=%s", w.Code, w.Body.String())
	}
	if state.commits != 0 || state.rollbacks != 1 {
		t.Fatalf("失败时应回滚事务且不提交,实际 commit=%d rollback=%d", state.commits, state.rollbacks)
	}

	// 事务回滚后,内存态不应被污染
	if got := rrc.Next(5, 0); got != 12 {
		t.Fatalf("事务回滚后 rrcounter 不应被清除,期望 12,实际 %d", got)
	}
	if !uvt.Track(context.Background(), 5, "1.1.1.1") {
		t.Fatal("事务回滚后 uvtracker 不应被标记墓碑")
	}
	cb.Push(model.ClickLog{LinkID: 5, ShortCode: "abc123"})
	if _, _, qlen := cb.Stats(); qlen != 1 {
		t.Fatalf("事务回滚后 clickbuffer 不应丢弃短链 5,期望队列长度 1,实际 %d", qlen)
	}
}

func TestLinkDeleteDistinguishesNotFoundFromDBError(t *testing.T) {
	t.Run("not found returns 404", func(t *testing.T) {
		state := &fakeDBState{linkFound: false}
		db := newFakeGormDB(t, state)
		w := runDeleteRequest(db, "999")
		if w.Code != http.StatusNotFound {
			t.Fatalf("不存在的短链应返回 404,实际 %d, body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("db error returns 500", func(t *testing.T) {
		state := &fakeDBState{firstErr: errors.New("connection refused")}
		db := newFakeGormDB(t, state)
		w := runDeleteRequest(db, "5")
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("查询短链发生 DB 故障应返回 500 而非 404,实际 %d, body=%s", w.Code, w.Body.String())
		}
	})
}
