package model

import "time"

// ScreenShare 数据大屏公开/密码分享链接
type ScreenShare struct {
	ID              uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	AppID           *uint      `gorm:"index;comment:关联应用 ID(空=全站数据大屏,非空=单应用专属大屏)" json:"app_id"`
	Name            string     `gorm:"type:varchar(120);not null;comment:大屏名称" json:"name"`
	Token           string     `gorm:"type:varchar(64);uniqueIndex;not null;comment:公开访问令牌" json:"token"`
	AccessCode      string     `gorm:"type:varchar(64);default:'';comment:访问密码(留空=公开链接)" json:"access_code"`
	IsActive        bool       `gorm:"default:true;index;comment:是否启用" json:"is_active"`
	ExpiresAt       *time.Time `gorm:"comment:过期时间(空=永不过期)" json:"expires_at"`
	RefreshInterval int        `gorm:"default:30;comment:自动刷新间隔(秒)" json:"refresh_interval"`
	ShowLinks       bool       `gorm:"default:true;comment:展示短链与流量分析" json:"show_links"`
	ShowPackages    bool       `gorm:"default:true;comment:展示安装包与安装器分析" json:"show_packages"`
	ShowPixels      bool       `gorm:"default:true;comment:展示像素与转化漏斗" json:"show_pixels"`
	Views           int64      `gorm:"default:0;comment:累计查看次数" json:"views"`
	CreatedAt       time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

func (ScreenShare) TableName() string { return "screen_shares" }
