package model

import "time"

// PixelTask 像素任务
//
// 独立于短链接的转化追踪单元。参考 Meta Pixel / TikTok Pixel / Google GA4 的设计:
//   - Pixel = 被动标识符(token + 元数据),不预设任何事件或价值
//   - 事件类型与价值在 JS/S2S fire 的那一刻由客户端传入
//   - 统计按事件类型(event_type)分组显示,不搞单一"默认事件"或"默认价值"
//   - 支持标准事件(PageView/Lead/Purchase/AddToCart/...)和任意自定义事件
//
// Currency 字段保留作为默认币种,与具体某条转化记录上的 Currency 无关。
type PixelTask struct {
	ID               uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Token            string     `gorm:"type:varchar(48);uniqueIndex;not null;comment:采集 token" json:"token"`
	Name             string     `gorm:"type:varchar(120);not null;comment:任务名" json:"name"`
	ClientName       string     `gorm:"type:varchar(120);default:'';comment:客户名" json:"client_name"`
	ClientContact    string     `gorm:"type:varchar(120);default:'';comment:客户联系方式" json:"client_contact"`
	Description      string     `gorm:"type:varchar(500);default:'';comment:任务说明" json:"description"`
	Status           string     `gorm:"type:varchar(20);default:'active';index;comment:状态 active/paused/archived" json:"status"`
	Color            string     `gorm:"type:varchar(20);default:'#6366f1';comment:标识色" json:"color"`
	Currency         string     `gorm:"type:varchar(8);default:'USD';comment:聚合展示的默认币种" json:"currency"`
	PostbackURL      string     `gorm:"type:varchar(500);default:'';comment:反向通知 URL" json:"postback_url"`
	DedupEnabled     bool       `gorm:"default:true;comment:transaction_id 去重" json:"dedup_enabled"`
	TotalConversions int64      `gorm:"default:0;comment:累计事件数" json:"total_conversions"`
	LastConvertedAt  *time.Time `gorm:"comment:最近一次触发时间" json:"last_converted_at"`
	ArchivedAt       *time.Time `gorm:"comment:归档时间" json:"archived_at"`
	CreatedAt        time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

func (PixelTask) TableName() string { return "pixel_tasks" }
