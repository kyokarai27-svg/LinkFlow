// Package stickiness 提供基于 Redis 的"同 IP 粘性分流"缓存。
//
// 用途：某个短链开启 sticky_enabled 后，同一 IP 首次访问按权重选中某个 rule
// 之后会被写入 Redis，TTL 内后续访问会跳过选择逻辑直接命中同一 rule。
//
// 设计要点：
//   - 以 (link_id, ip) 为键 → ruleID；跨短链互不干扰
//   - Redis 未配置时所有函数都安全降级为 no-op
//   - 调用方仍需校验返回的 ruleID 是否仍存在于当前 rules 列表里
//     (用户可能删除了那条 rule)
package stickiness

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// TTL 粘性缓存的过期时间 — 2 天
const TTL = 48 * time.Hour

const keyPrefix = "sticky:"

func key(linkID uint, ip string) string {
	return keyPrefix + strconv.FormatUint(uint64(linkID), 10) + ":" + ip
}

// Get 读取粘性命中的 ruleID，未命中或 Redis 不可用时返回 0。
func Get(ctx context.Context, rdb *redis.Client, linkID uint, ip string) uint {
	if rdb == nil || ip == "" {
		return 0
	}
	val, err := rdb.Get(ctx, key(linkID, ip)).Result()
	if err != nil {
		return 0
	}
	id, err := strconv.ParseUint(val, 10, 64)
	if err != nil {
		return 0
	}
	return uint(id)
}

// Set 写入粘性缓存，fire-and-forget（错误仅忽略）。
func Set(ctx context.Context, rdb *redis.Client, linkID uint, ip string, ruleID uint) {
	if rdb == nil || ip == "" || ruleID == 0 {
		return
	}
	_ = rdb.Set(ctx, key(linkID, ip), strconv.FormatUint(uint64(ruleID), 10), TTL).Err()
}

// FlushLink 删除某个链接下所有粘性缓存条目。
// 用途：编辑链接删除/禁用了某个 target 或整条链接被删除时调用，避免
// 已缓存的访客 IP 仍被粘到一个不可用的规则上。
func FlushLink(ctx context.Context, rdb *redis.Client, linkID uint) {
	if rdb == nil {
		return
	}
	pattern := keyPrefix + strconv.FormatUint(uint64(linkID), 10) + ":*"
	var cursor uint64
	for {
		keys, next, err := rdb.Scan(ctx, cursor, pattern, 500).Result()
		if err != nil {
			return
		}
		if len(keys) > 0 {
			_ = rdb.Del(ctx, keys...).Err()
		}
		if next == 0 {
			return
		}
		cursor = next
	}
}
