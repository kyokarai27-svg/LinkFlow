package model

import "time"

// Admin 管理员
type Admin struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Username    string    `gorm:"type:varchar(50);uniqueIndex;not null;comment:用户名" json:"username"`
	Password    string    `gorm:"type:varchar(255);not null;comment:密码" json:"-"`
	Email       string    `gorm:"type:varchar(255);default:'';comment:邮箱" json:"email"`
	Status      int8      `gorm:"default:1;comment:状态 1启用 0禁用" json:"status"`
	LastLoginAt *time.Time `gorm:"comment:最后登录时间" json:"last_login_at"`
	LastLoginIP string    `gorm:"type:varchar(45);default:'';comment:最后登录IP" json:"last_login_ip"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func (Admin) TableName() string { return "admins" }

// AdminToken 管理员令牌
type AdminToken struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	AdminID   uint      `gorm:"not null;index;comment:管理员ID" json:"admin_id"`
	Token     string    `gorm:"type:varchar(500);uniqueIndex;not null" json:"token"`
	ExpiresAt time.Time `gorm:"not null;index;comment:过期时间" json:"expires_at"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
}

func (AdminToken) TableName() string { return "admin_tokens" }
