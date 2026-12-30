package geoip

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisCache L2 缓存（Redis，默认 7 天）
//
// 存两张"表"(两套前缀):
//   - prefix   "geoip:ip:{ip}"      — 完整 IP 粒度,高精度读(匹配前三段+第四段)
//   - repPrefix "geoip:rep:{/24}"    — /24 代表值,低精度读(只匹配前三段)
//
// 写完整 IP 时会同时更新 rep,这样高精度链接的查询结果能被低精度链接复用,
// 最大化共享缓存命中率。
type RedisCache struct {
	client    *redis.Client
	ttl       time.Duration
	prefix    string
	repPrefix string
}

func NewRedisCache(client *redis.Client, ttl time.Duration) *RedisCache {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return &RedisCache{
		client:    client,
		ttl:       ttl,
		prefix:    "geoip:ip:",
		repPrefix: "geoip:rep:",
	}
}

func (c *RedisCache) Get(ctx context.Context, ip string) *IPInfo {
	if c == nil || c.client == nil {
		return nil
	}
	val, err := c.client.Get(ctx, c.prefix+ip).Bytes()
	if err != nil {
		if err != redis.Nil {
			log.Printf("[geoip] redis get err=%v", err)
		}
		return nil
	}
	var info IPInfo
	if err := json.Unmarshal(val, &info); err != nil {
		return nil
	}
	return &info
}

func (c *RedisCache) Set(ctx context.Context, ip string, info *IPInfo) {
	if c == nil || c.client == nil || info == nil {
		return
	}
	b, err := json.Marshal(info)
	if err != nil {
		return
	}
	if err := c.client.Set(ctx, c.prefix+ip, b, c.ttl).Err(); err != nil {
		log.Printf("[geoip] redis set err=%v", err)
	}
}

// GetRep 读取 /24 (或 IPv6 /48) 段的代表值,用于低精度查询。
// prefix 形如 "1.2.3" 或 "2001:db8:cafe"。
func (c *RedisCache) GetRep(ctx context.Context, prefix string) *IPInfo {
	if c == nil || c.client == nil || prefix == "" {
		return nil
	}
	val, err := c.client.Get(ctx, c.repPrefix+prefix).Bytes()
	if err != nil {
		if err != redis.Nil {
			log.Printf("[geoip] redis rep get err=%v", err)
		}
		return nil
	}
	var info IPInfo
	if err := json.Unmarshal(val, &info); err != nil {
		return nil
	}
	return &info
}

// SetRep 写入 /24 段的代表值。
func (c *RedisCache) SetRep(ctx context.Context, prefix string, info *IPInfo) {
	if c == nil || c.client == nil || info == nil || prefix == "" {
		return
	}
	b, err := json.Marshal(info)
	if err != nil {
		return
	}
	if err := c.client.Set(ctx, c.repPrefix+prefix, b, c.ttl).Err(); err != nil {
		log.Printf("[geoip] redis rep set err=%v", err)
	}
}
