package uvtracker

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// miniRedis 是仅用于单测的极简 RESP 服务,支持 SADD/EXPIRE/SCAN/DEL/MULTI/EXEC/CLIENT/HELLO
type miniRedis struct {
	ln   net.Listener
	mu   sync.Mutex
	sets map[string]map[string]struct{}
}

func startMiniRedis(t *testing.T) (*miniRedis, *redis.Client) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	m := &miniRedis{
		ln:   ln,
		sets: make(map[string]map[string]struct{}),
	}
	go m.serve()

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

func (m *miniRedis) serve() {
	for {
		conn, err := m.ln.Accept()
		if err != nil {
			return
		}
		go m.handle(conn)
	}
}

func (m *miniRedis) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)

	inTx := false
	var queued [][]string

	for {
		args, err := readRESP(r)
		if err != nil || len(args) == 0 {
			return
		}
		cmd := strings.ToUpper(args[0])
		if cmd == "MULTI" {
			inTx = true
			queued = nil
			_, _ = w.WriteString("+OK\r\n")
			_ = w.Flush()
			continue
		}
		if cmd == "EXEC" {
			inTx = false
			_, _ = fmt.Fprintf(w, "*%d\r\n", len(queued))
			for _, q := range queued {
				_, _ = w.WriteString(m.execCmd(q))
			}
			queued = nil
			_ = w.Flush()
			continue
		}
		if inTx {
			queued = append(queued, args)
			_, _ = w.WriteString("+QUEUED\r\n")
			_ = w.Flush()
			continue
		}
		_, _ = w.WriteString(m.execCmd(args))
		_ = w.Flush()
	}
}

func (m *miniRedis) execCmd(args []string) string {
	cmd := strings.ToUpper(args[0])
	switch cmd {
	case "HELLO":
		return "-ERR unknown command 'HELLO'\r\n"
	case "PING":
		return "+PONG\r\n"
	case "CLIENT":
		return "+OK\r\n"
	case "SADD":
		if len(args) < 3 {
			return ":0\r\n"
		}
		m.mu.Lock()
		s, ok := m.sets[args[1]]
		if !ok {
			s = make(map[string]struct{})
			m.sets[args[1]] = s
		}
		added := 0
		for _, member := range args[2:] {
			if _, exists := s[member]; !exists {
				s[member] = struct{}{}
				added++
			}
		}
		m.mu.Unlock()
		return fmt.Sprintf(":%d\r\n", added)
	case "EXPIRE":
		return ":1\r\n"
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
		for k := range m.sets {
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
			if _, ok := m.sets[k]; ok {
				delete(m.sets, k)
				deleted++
			}
		}
		m.mu.Unlock()
		return fmt.Sprintf(":%d\r\n", deleted)
	default:
		return "+OK\r\n"
	}
}

func readRESP(r *bufio.Reader) ([]string, error) {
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
		hdr = strings.TrimRight(hdr, "\r\n")
		sz, err := strconv.Atoi(strings.TrimPrefix(hdr, "$"))
		if err != nil {
			return nil, err
		}
		buf := make([]byte, sz+2)
		if _, err := r.Read(buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:sz]))
	}
	return args, nil
}

func TestDiscardLinkDeletesRedisKeysAndBlocksFutureTracks(t *testing.T) {
	srv, rdb := startMiniRedis(t)
	tr := New(nil, rdb)

	ctx := context.Background()
	// 预先写入短链 5 的两天 UV key 和短链 6 的 UV key
	todayKey5 := dayKey(5, time.Now())
	yesterdayKey5 := dayKey(5, time.Now().Add(-24*time.Hour))
	todayKey6 := dayKey(6, time.Now())

	if !tr.Track(ctx, 5, "1.1.1.1") {
		t.Fatal("首次 Track(5) 应返回 true")
	}
	srv.mu.Lock()
	srv.sets[yesterdayKey5] = map[string]struct{}{"1.1.1.2": {}}
	srv.mu.Unlock()
	if !tr.Track(ctx, 6, "2.2.2.2") {
		t.Fatal("首次 Track(6) 应返回 true")
	}

	// 删除短链 5
	tr.DiscardLink(ctx, 5)

	srv.mu.Lock()
	_, hasToday5 := srv.sets[todayKey5]
	_, hasYesterday5 := srv.sets[yesterdayKey5]
	_, hasToday6 := srv.sets[todayKey6]
	srv.mu.Unlock()

	if hasToday5 || hasYesterday5 {
		t.Fatalf("短链 5 的所有 UV Redis key 应已清理: today=%v yesterday=%v", hasToday5, hasYesterday5)
	}
	if !hasToday6 {
		t.Fatal("未删除短链 6 的 UV Redis key 不应被误删")
	}

	// 删除后同一短链的延迟 Track 必须被墓碑丢弃,不能重新建 key
	if tr.Track(ctx, 5, "1.1.1.9") {
		t.Fatal("已删除短链 5 的后续 Track 应返回 false")
	}
	srv.mu.Lock()
	_, recreated5 := srv.sets[todayKey5]
	srv.mu.Unlock()
	if recreated5 {
		t.Fatal("已删除短链 5 的 UV key 被后续 Track 错误重建")
	}

	// 其他短链不受影响
	if !tr.Track(ctx, 6, "2.2.2.9") {
		t.Fatal("未删除短链 6 的后续 Track 应正常工作")
	}
}

func TestDiscardLinkNilRedisStillDiscardsInMemory(t *testing.T) {
	tr := New(nil, nil)
	tr.DiscardLink(context.Background(), 42)
	if tr.Track(context.Background(), 42, "10.0.0.1") {
		t.Fatal("无 Redis 时已删除短链也应被墓碑拦截")
	}
	if !tr.Track(context.Background(), 43, "10.0.0.1") {
		t.Fatal("无 Redis 时未删除短链应保持返回 true")
	}
}

func TestFlushLinkDeletesRedisKeysWithoutTombstoningFutureTracks(t *testing.T) {
	srv, rdb := startMiniRedis(t)
	tr := New(nil, rdb)
	ctx := context.Background()

	todayKey5 := dayKey(5, time.Now())
	todayKey6 := dayKey(6, time.Now())
	if !tr.Track(ctx, 5, "1.1.1.1") || !tr.Track(ctx, 6, "2.2.2.2") {
		t.Fatal("初始化 Track 失败")
	}

	tr.FlushLink(ctx, 5)

	srv.mu.Lock()
	_, has5 := srv.sets[todayKey5]
	_, has6 := srv.sets[todayKey6]
	srv.mu.Unlock()
	if has5 {
		t.Fatal("FlushLink(5) 应清理 uv:5:*")
	}
	if !has6 {
		t.Fatal("FlushLink(5) 不应影响 uv:6:*")
	}

	// 活跃短链清理后,新访问必须继续正常追踪(不能被墓碑拦截)
	if !tr.Track(ctx, 5, "9.9.9.9") {
		t.Fatal("FlushLink 后活跃短链 5 的新访问应返回 true")
	}
	srv.mu.Lock()
	_, recreated5 := srv.sets[todayKey5]
	srv.mu.Unlock()
	if !recreated5 {
		t.Fatal("FlushLink 后活跃短链 5 的新访问应正常写入 Redis")
	}
}
