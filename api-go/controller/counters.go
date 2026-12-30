package controller

import (
	"sync/atomic"

	"demosite-api/pkg/deltacounter"
)

// 热路径上的两个「合并回写」计数器,在 main 启动时注入。
//
// 改造前这两处都是在 redirect 里直接起裸 goroutine 打 DB:
//   - routing_rules.clicks：每次命中分流规则一个 goroutine + 一条 UPDATE
//   - cloak_rules.match_count：每次命中斗篷规则一条同步 UPDATE
//
// QPS 上来之后这些 goroutine 无上限增长、连接池被打满,同一行还会变成锁热点。
// 现在统一走 deltacounter 在内存里合并,每 5 秒一条 UPDATE。
var (
	ruleClickCounterPtr  atomic.Pointer[deltacounter.Counter]
	cloakMatchCounterPtr atomic.Pointer[deltacounter.Counter]
)

// SetRuleClickCounter 注入 routing_rules.clicks 计数器
func SetRuleClickCounter(c *deltacounter.Counter) { ruleClickCounterPtr.Store(c) }

// SetCloakMatchCounter 注入 cloak_rules.match_count 计数器
func SetCloakMatchCounter(c *deltacounter.Counter) { cloakMatchCounterPtr.Store(c) }

func ruleClickCounter() *deltacounter.Counter  { return ruleClickCounterPtr.Load() }
func cloakMatchCounter() *deltacounter.Counter { return cloakMatchCounterPtr.Load() }
