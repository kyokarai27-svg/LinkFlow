package clickbuffer

import (
	"sync"
	"testing"
	"time"

	"demosite-api/model"
)

func TestDiscardLinkDropsBufferedAndPostDiscardPushes(t *testing.T) {
	var (
		mu      sync.Mutex
		written []model.ClickLog
	)

	buf := New(nil, Options{
		Capacity:      100,
		BatchSize:     50,
		FlushInterval: 40 * time.Millisecond,
	})
	buf.writeBatch = func(batch []model.ClickLog) error {
		mu.Lock()
		written = append(written, batch...)
		mu.Unlock()
		return nil
	}
	buf.Start()

	// 在尚未触发定时 flush 前压入已删链接(1)与保留链接(2)的点击日志
	buf.Push(model.ClickLog{LinkID: 1, ShortCode: "del1", IP: "1.1.1.1"})
	buf.Push(model.ClickLog{LinkID: 2, ShortCode: "keep2", IP: "2.2.2.2"})

	// 立即标记短链 1 已删除
	buf.DiscardLink(1)

	// 模拟在途 redirect 晚于删除才完成 GeoIP 并调用 Push
	buf.Push(model.ClickLog{LinkID: 1, ShortCode: "del1", IP: "1.1.1.2"})
	buf.Push(model.ClickLog{LinkID: 2, ShortCode: "keep2", IP: "2.2.2.3"})

	buf.Stop()

	mu.Lock()
	defer mu.Unlock()
	if len(written) != 2 {
		t.Fatalf("期望只落库保留链接的 2 条日志,实际落库 %d 条: %+v", len(written), written)
	}
	for _, row := range written {
		if row.LinkID != 2 {
			t.Fatalf("已删除短链 1 的点击日志被错误写回: %+v", row)
		}
	}
}

func TestDiscardLinkWaitsForInFlightFlush(t *testing.T) {
	flushStarted := make(chan struct{})
	releaseFlush := make(chan struct{})
	var hookRan sync.Once
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseFlush) }) }

	buf := New(nil, Options{
		Capacity:      10,
		BatchSize:     1,
		FlushInterval: time.Hour,
	})
	buf.writeBatch = func(batch []model.ClickLog) error {
		hookRan.Do(func() { close(flushStarted) })
		<-releaseFlush
		return nil
	}
	buf.Start()
	defer buf.Stop()
	defer release()

	// 达到 batchSize=1,立即触发 flush 并阻塞在 writeBatch 中
	buf.Push(model.ClickLog{LinkID: 7, ShortCode: "race7", IP: "9.9.9.9"})

	select {
	case <-flushStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("测试钩子 writeBatch 未触发")
	}

	discardDone := make(chan struct{})
	go func() {
		buf.DiscardLink(7)
		close(discardDone)
	}()

	// flush 未结束前,DiscardLink 必须被 flushMu 屏障拦住
	select {
	case <-discardDone:
		t.Fatal("正在执行的 flush 尚未结束,DiscardLink 不应提前返回")
	case <-time.After(40 * time.Millisecond):
	}

	// 放行 flush 后,DiscardLink 必须立即返回
	release()
	select {
	case <-discardDone:
	case <-time.After(2 * time.Second):
		t.Fatal("flush 结束后 DiscardLink 未及时返回")
	}

	if !buf.isDiscarded(7) {
		t.Fatal("DiscardLink 返回后墓碑应生效")
	}
}

func TestDiscardBeforeDropsOlderBufferedClicksAndKeepsNewer(t *testing.T) {
	var (
		mu      sync.Mutex
		written []model.ClickLog
	)

	buf := New(nil, Options{
		Capacity:      100,
		BatchSize:     50,
		FlushInterval: 40 * time.Millisecond,
	})
	buf.writeBatch = func(batch []model.ClickLog) error {
		mu.Lock()
		written = append(written, batch...)
		mu.Unlock()
		return nil
	}
	buf.Start()

	cutoff := time.Now()
	buf.Push(model.ClickLog{LinkID: 1, ShortCode: "old", IP: "1.1.1.1", CreatedAt: cutoff.Add(-time.Hour)})
	buf.Push(model.ClickLog{LinkID: 2, ShortCode: "new", IP: "2.2.2.2", CreatedAt: cutoff.Add(time.Minute)})

	buf.DiscardBefore(cutoff)

	// 截断后仍迟到的旧日志也应被丢弃
	buf.Push(model.ClickLog{LinkID: 3, ShortCode: "late-old", IP: "3.3.3.3", CreatedAt: cutoff.Add(-time.Second)})

	buf.Stop()

	mu.Lock()
	defer mu.Unlock()
	if len(written) != 1 || written[0].LinkID != 2 {
		t.Fatalf("期望仅保留截断时间之后的 1 条日志(link=2),实际落库 %+v", written)
	}
}

func TestDiscardLinkBeforeOnlyDropsOlderClicksOfTargetLink(t *testing.T) {
	var (
		mu      sync.Mutex
		written []model.ClickLog
	)

	buf := New(nil, Options{
		Capacity:      100,
		BatchSize:     50,
		FlushInterval: 40 * time.Millisecond,
	})
	buf.writeBatch = func(batch []model.ClickLog) error {
		mu.Lock()
		written = append(written, batch...)
		mu.Unlock()
		return nil
	}
	buf.Start()

	cutoff := time.Now()
	buf.Push(model.ClickLog{LinkID: 1, ShortCode: "a", IP: "1.1.1.1", CreatedAt: cutoff.Add(-time.Hour)})
	buf.Push(model.ClickLog{LinkID: 1, ShortCode: "a", IP: "1.1.1.2", CreatedAt: cutoff.Add(time.Minute)})
	buf.Push(model.ClickLog{LinkID: 2, ShortCode: "b", IP: "2.2.2.1", CreatedAt: cutoff.Add(-time.Hour)})

	buf.DiscardLinkBefore(1, cutoff)

	// 短链 1 迟到的旧日志被丢弃,但短链 1 新点击和短链 2 均不受影响
	buf.Push(model.ClickLog{LinkID: 1, ShortCode: "a", IP: "1.1.1.3", CreatedAt: cutoff.Add(-time.Second)})
	buf.Push(model.ClickLog{LinkID: 1, ShortCode: "a", IP: "1.1.1.4", CreatedAt: cutoff.Add(2 * time.Minute)})

	buf.Stop()

	mu.Lock()
	defer mu.Unlock()
	if len(written) != 3 {
		t.Fatalf("期望保留 3 条日志(link1 新 2 条 + link2 旧 1 条),实际落库 %d 条: %+v", len(written), written)
	}
	for _, row := range written {
		if row.LinkID == 1 && !row.CreatedAt.After(cutoff) {
			t.Fatalf("短链 1 早于 cutoff 的日志不应落库: %+v", row)
		}
	}
}
