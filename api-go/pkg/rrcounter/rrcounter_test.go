package rrcounter

import (
	"sync"
	"testing"
)

// newBare 造一个不连 DB 的计数器,只测内存自增逻辑
func newBare() *Counter {
	return &Counter{
		state:  make(map[uint]*entry),
		stopCh: make(chan struct{}),
	}
}

func TestNextSeedsFromDBValueThenIncrements(t *testing.T) {
	c := newBare()

	// 首次调用用 DB 里的 rr_counter 播种,返回自增后的值
	if got := c.Next(1, 0); got != 1 {
		t.Fatalf("seed=0 第一次 Next 应为 1,实际 %d", got)
	}
	if got := c.Next(1, 0); got != 2 {
		t.Fatalf("第二次 Next 应为 2,实际 %d", got)
	}

	// 另一个 link 从 DB 值 10 接着数(模拟重启后恢复)
	if got := c.Next(2, 10); got != 11 {
		t.Fatalf("seed=10 第一次 Next 应为 11,实际 %d", got)
	}
	// 之后 seed 参数被忽略,一律以内存值为准
	if got := c.Next(2, 999); got != 12 {
		t.Fatalf("播种后 seed 应被忽略,期望 12,实际 %d", got)
	}
}

// TestRoundRobinDistributionIsExact 这是改造的核心收益:
// 改造前 UPDATE + SELECT 两条语句非原子,并发下会读到重复值导致轮询退化;
// 改成内存 atomic 之后,单实例内是严格轮询,分布必须完全均匀。
func TestRoundRobinDistributionIsExact(t *testing.T) {
	c := newBare()
	const targets = 3
	const rounds = 3000

	hits := make([]int, targets)
	for i := 0; i < rounds*targets; i++ {
		n := c.Next(1, 0)
		idx := int((n - 1) % int64(targets)) // 与 selectTarget 里的算法一致
		hits[idx]++
	}

	for i, h := range hits {
		if h != rounds {
			t.Errorf("目标 %d 命中 %d 次,期望严格均分 %d 次", i, h, rounds)
		}
	}
}

// TestConcurrentNextNoDuplicates 并发下每个序号只能被发出一次(不丢不重)
func TestConcurrentNextNoDuplicates(t *testing.T) {
	c := newBare()
	const goroutines = 50
	const perG = 200
	total := goroutines * perG

	results := make([]int64, total)
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perG; i++ {
				results[g*perG+i] = c.Next(1, 0)
			}
		}(g)
	}
	wg.Wait()

	seen := make(map[int64]bool, total)
	for _, n := range results {
		if seen[n] {
			t.Fatalf("序号 %d 被重复发出 —— 轮询会退化成多请求打同一目标", n)
		}
		seen[n] = true
	}
	// 应该恰好是 1..total 这个连续区间
	for i := int64(1); i <= int64(total); i++ {
		if !seen[i] {
			t.Fatalf("序号 %d 缺失,自增不连续", i)
		}
	}
}

func TestNextIgnoresZeroLinkAndNegativeSeed(t *testing.T) {
	c := newBare()
	if got := c.Next(0, 5); got != 0 {
		t.Errorf("linkID=0 应返回 0,实际 %d", got)
	}
	// 负数 seed(脏数据)被夹到 0,不能产生负下标
	if got := c.Next(3, -100); got != 1 {
		t.Errorf("负 seed 应被夹到 0,第一次 Next 期望 1,实际 %d", got)
	}
}

func TestDeleteRemovesState(t *testing.T) {
	c := newBare()
	c.Next(1, 10) // 11
	c.Next(2, 20) // 21

	c.Delete(1)
	c.Delete(0) // no-op

	// link 1 被移除后,再次遇到会按新 seed 重新播种;link 2 保持原状态继续递增
	if got := c.Next(1, 0); got != 1 {
		t.Fatalf("Delete(1) 后应移除旧状态,重新 Next(1,0) 期望 1,实际 %d", got)
	}
	if got := c.Next(2, 0); got != 22 {
		t.Fatalf("未删除的 link 2 应保持递增,期望 22,实际 %d", got)
	}
}
