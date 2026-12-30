package model

import "time"

// CloakRule 斗篷规则(必须属于一个分组)
type CloakRule struct {
	ID           uint             `gorm:"primaryKey;autoIncrement" json:"id"`
	GroupID      uint             `gorm:"not null;index;comment:所属分组ID" json:"group_id"`
	Name         string           `gorm:"type:varchar(100);not null;comment:规则名称" json:"name"`
	IsActive     bool             `gorm:"default:true;comment:是否启用" json:"is_active"`
	Priority     int              `gorm:"default:1;comment:规则在组内的优先级" json:"priority"`
	Action       string           `gorm:"type:varchar(20);default:'show_safe';comment:动作" json:"action"`
	SafePageUrl  string           `gorm:"type:varchar(2048);default:'';comment:安全页" json:"safe_page_url"`
	OfferPageUrl string           `gorm:"type:varchar(2048);default:'';comment:目标页" json:"offer_page_url"`
	Description  string           `gorm:"type:varchar(500);default:'';comment:描述" json:"description"`
	MatchCount   int64            `gorm:"default:0;comment:命中次数" json:"match_count"`
	Conditions   []CloakCondition `gorm:"foreignKey:RuleID" json:"conditions"`
	CreatedAt    time.Time        `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time        `gorm:"autoUpdateTime" json:"updated_at"`

	// 兼容字段(已废弃,仅保留旧数据):
	LinkID    *uint   `gorm:"index;comment:[废弃]" json:"link_id,omitempty"`
	ShortCode *string `gorm:"type:varchar(20);comment:[废弃]" json:"short_code,omitempty"`
}

func (CloakRule) TableName() string { return "cloak_rules" }

// CloakCondition 斗篷条件
type CloakCondition struct {
	ID       uint        `gorm:"primaryKey;autoIncrement" json:"id"`
	RuleID   uint        `gorm:"not null;index;comment:规则ID" json:"rule_id"`
	Type     string      `gorm:"type:varchar(30);not null;comment:条件类型" json:"type"`
	Operator string      `gorm:"type:varchar(16);default:'include';comment:操作符" json:"operator"`
	Values   StringArray `gorm:"type:json;comment:匹配值" json:"values"`
}

func (CloakCondition) TableName() string { return "cloak_conditions" }
