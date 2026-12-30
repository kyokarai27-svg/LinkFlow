package deltacounter

import (
	"sync"
	"sync/atomic"
	"testing"
)

// newBare 造一个不连 DB 的计数器,只测内存累加逻辑
func newBare() *Counter {
	return &Counter{
		table:   "routing_rules",
		column:  "clicks",
		pending: make(map[uint]*atomic.Int64),
		stopCh:  make(chan struct{}),
	}
}

// pendingTotal 读出当前累积的总量(测试辅助)
func (c *Counter) pendingTotal() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var sum int64
	for _, v := range c.pending {
		sum += v.Load()
	}
	return sum
}

func TestAddAccumulates(t *testing.T) {
	c := newBare()
	c.Incr(1)
	c.Incr(1)
	c.Add(1, 8)
	c.Incr(2)

	if got := c.pendingTotal(); got != 11 {
		t.Fatalf("累积总量应为 11,实际 %d", got)
	}
}

func TestAddIgnoresNoops(t *testing.T) {
	c := newBare()
	c.Add(0, 5) // id=0 忽略
	c.Add(1, 0) // delta=0 忽略
	if got := c.pendingTotal(); got != 0 {
		t.Fatalf("无效调用不应累积,实际 %d", got)
	}
}

// TestConcurrentAddNoLostUpdates 这是替换裸 goroutine 的关键前提:
// 高并发累加一次都不能丢,否则点击数会少算。
func TestConcurrentAddNoLostUpdates(t *testing.T) {
	c := newBare()
	const goroutines = 64
	const perG = 1000
	const distinctIDs = 8

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perG; i++ {
				c.Incr(uint(i%distinctIDs) + 1)
			}
		}(g)
	}
	wg.Wait()

	want := int64(goroutines * perG)
	if got := c.pendingTotal(); got != want {
		t.Fatalf("并发累加丢数:期望 %d,实际 %d", want, got)
	}
}

func TestDeleteRemovesKeys(t *testing.T) {
	c := newBare()
	c.Add(1, 5)
	c.Add(2, 7)
	c.Add(3, 9)

	c.Delete(1, 3, 0)

	if got := c.pendingTotal(); got != 7 {
		t.Fatalf("删除 1 和 3 后仅应保留 2 的计数 7,实际 %d", got)
	}
}
