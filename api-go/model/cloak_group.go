package model

import "time"

// CloakGroup 斗篷分组
//
// 新架构:
//   - 分组是规则的容器,分组下面挂多条规则,每条规则下面挂多个条件
//   - 链接通过 Link.CloakGroupID 绑定分组(一对一)
//   - 也可以把分组标记为 IsGlobal=true 让它对所有链接生效
//   - 组内评估:按规则 priority 顺序,首条命中(所有 condition 都 match)即触发
type CloakGroup struct {
	ID          uint        `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string      `gorm:"type:varchar(100);not null;uniqueIndex;comment:分组名" json:"name"`
	Description string      `gorm:"type:varchar(500);default:'';comment:描述" json:"description"`
	Color       string      `gorm:"type:varchar(20);default:'';comment:颜色" json:"color"`
	IsActive    bool        `gorm:"default:true;comment:是否启用" json:"is_active"`
	IsGlobal    bool        `gorm:"default:false;index;comment:是否全局(对所有链接生效)" json:"is_global"`
	Priority    int         `gorm:"default:100;comment:分组优先级(数字越小越先评估)" json:"priority"`
	Rules       []CloakRule `gorm:"foreignKey:GroupID" json:"rules,omitempty"`
	CreatedAt   time.Time   `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time   `gorm:"autoUpdateTime" json:"updated_at"`

	// 仅响应字段
	RuleCount int64 `gorm:"-" json:"rule_count"`
	LinkCount int64 `gorm:"-" json:"link_count"`
}

func (CloakGroup) TableName() string { return "cloak_groups" }
