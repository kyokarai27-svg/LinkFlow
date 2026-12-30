package model

import "time"

// RoutingRule 分流规则
type RoutingRule struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	LinkID    uint      `gorm:"not null;index;comment:关联链接ID" json:"link_id"`
	TargetUrl string    `gorm:"type:varchar(2048);not null;comment:目标链接" json:"target_url"`
	Weight    int       `gorm:"default:50;comment:权重百分比" json:"weight"`
	Label     string    `gorm:"type:varchar(100);default:'';comment:标签" json:"label"`
	Clicks    int64     `gorm:"default:0;comment:点击数" json:"clicks"`
	IsActive  bool      `gorm:"default:true;comment:是否启用" json:"is_active"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
}

func (RoutingRule) TableName() string { return "routing_rules" }
