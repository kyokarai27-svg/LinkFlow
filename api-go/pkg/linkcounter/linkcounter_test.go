package linkcounter

import (
	"testing"
	"time"
)

func TestDeleteRemovesPendingWithoutAffectingOthers(t *testing.T) {
	c := New(nil, time.Hour)
	c.Incr(1)
	c.Incr(1)
	c.Incr(2)
	c.Incr(2)
	c.Incr(2)

	c.Delete(1)
	c.Delete(0) // no-op

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.pending[1]; exists {
		t.Fatalf("已删除短链 1 的计数条目应被移除")
	}
	v, ok := c.pending[2]
	if !ok || v.Load() != 3 {
		t.Fatalf("未删除短链 2 的计数应保持为 3,实际 ok=%v val=%v", ok, v)
	}
}
