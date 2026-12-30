package model

import "time"

// Tag 标签(用户自维护,用于链接分组和筛选)
//
// Link.Tags 存储的是标签名字符串数组,这张表只是维护可用标签清单 + 元数据(颜色、描述)。
// 重命名标签时需要级联更新 Link.Tags 中的字符串;删除时需要级联移除。
type Tag struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string    `gorm:"type:varchar(64);not null;uniqueIndex;comment:标签名" json:"name"`
	Color       string    `gorm:"type:varchar(20);default:'';comment:颜色" json:"color"`
	Description string    `gorm:"type:varchar(255);default:'';comment:描述" json:"description"`
	LinkCount   int64     `gorm:"-" json:"link_count"` // 仅响应字段,不落库
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func (Tag) TableName() string { return "tags" }
