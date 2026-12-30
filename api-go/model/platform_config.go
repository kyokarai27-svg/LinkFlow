package model

import "time"

// PlatformConfig 通用模块配置(一个 category 一条 JSON blob)
//
// 当前已知 category:
//   - "geoip"  IP 分析平台配置(provider 列表 / 策略 / keys / 缓存 TTL 等)
//   - "ai"     AI 分析平台配置(OpenAI 兼容 base_url / api_key / model 等)
//
// 未来新增模块直接加 category,无需迁移表结构。
type PlatformConfig struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Category  string    `gorm:"size:50;not null;uniqueIndex;comment:模块类别" json:"category"`
	Data      string    `gorm:"type:text;comment:JSON 配置" json:"data"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (PlatformConfig) TableName() string { return "platform_configs" }
