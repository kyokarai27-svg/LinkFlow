package model

import (
	"database/sql/driver"
	"encoding/json"
	"time"
)

// StringArray JSON 数组字段
type StringArray []string

func (a StringArray) Value() (driver.Value, error) {
	if a == nil {
		return "[]", nil
	}
	b, err := json.Marshal(a)
	return string(b), err
}

func (a *StringArray) Scan(val interface{}) error {
	if val == nil {
		*a = StringArray{}
		return nil
	}
	var bytes []byte
	switch v := val.(type) {
	case string:
		bytes = []byte(v)
	case []byte:
		bytes = v
	default:
		*a = StringArray{}
		return nil
	}
	return json.Unmarshal(bytes, a)
}

// Link 短链接
//
// 分流逻辑:
//   - 所有目标统一存在 RoutingRule 表中(1 条也是 1 条 RoutingRule)
//   - OriginalUrl 作为兼容字段保留,展示时等于第一个 target
//   - SplitMode 决定多目标场景的选择策略: weighted / roundrobin / random
type Link struct {
	ID             uint        `gorm:"primaryKey;autoIncrement" json:"id"`
	ShortCode      string      `gorm:"type:varchar(20);uniqueIndex;not null;comment:短码" json:"short_code"`
	OriginalUrl    string      `gorm:"type:varchar(2048);not null;comment:原始链接(兼容字段,等于第一个目标)" json:"original_url"`
	Title          string      `gorm:"type:varchar(255);default:'';comment:标题" json:"title"`
	Notes          string      `gorm:"type:varchar(1000);default:'';comment:备注(自用,不展示给访客)" json:"notes"`
	Tags           StringArray `gorm:"type:json;comment:标签" json:"tags"`
	Status         string      `gorm:"type:varchar(20);default:'active';index;comment:状态 active/paused/expired" json:"status"`
	SplitMode      string      `gorm:"type:varchar(20);default:'weighted';comment:分流模式 weighted/roundrobin/random" json:"split_mode"`
	StickyEnabled  bool        `gorm:"default:false;comment:同IP粘性分流(Redis TTL 2天)" json:"sticky_enabled"`
	IPHighPrecision bool       `gorm:"default:true;comment:IP分析高精度(false 时按 /24 段匹配共享缓存)" json:"ip_high_precision"`
	RRCounter      int64       `gorm:"default:0;comment:轮询计数器(roundrobin 模式使用)" json:"rr_counter"`
	CloakGroupID   *uint       `gorm:"index;comment:绑定的斗篷分组ID" json:"cloak_group_id"`
	PixelTaskID    *uint       `gorm:"index;comment:绑定的像素任务ID(可选,绑定后计算转化率)" json:"pixel_task_id"`
	TotalClicks    int64       `gorm:"default:0;comment:总点击" json:"total_clicks"`
	UniqueVisitors int64       `gorm:"default:0;comment:独立访客" json:"unique_visitors"`
	Conversions    int64       `gorm:"default:0;comment:转化次数(来自绑定的像素任务)" json:"conversions"`
	ConversionRate float64     `gorm:"type:decimal(5,2);default:0;comment:转化率 (conversions/total_clicks)" json:"conversion_rate"`
	ExpiresAt      *time.Time  `gorm:"comment:过期时间" json:"expires_at"`
	CreatedAt      time.Time   `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time   `gorm:"autoUpdateTime" json:"updated_at"`
}

func (Link) TableName() string { return "links" }
