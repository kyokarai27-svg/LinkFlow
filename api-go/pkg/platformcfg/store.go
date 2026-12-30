package platformcfg

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"demosite-api/model"

	"gorm.io/gorm"
)

// Store 读写 platform_configs 的简单包装
type Store struct {
	db *gorm.DB
	mu sync.Mutex
}

func New(db *gorm.DB) *Store { return &Store{db: db} }

// GetJSON 读取指定 category 的 JSON 配置并解码到 out
// 若数据库无记录返回 gorm.ErrRecordNotFound,调用方应用默认值
func (s *Store) GetJSON(category string, out any) error {
	var row model.PlatformConfig
	if err := s.db.Where("category = ?", category).First(&row).Error; err != nil {
		return err
	}
	if row.Data == "" {
		return errors.New("platformcfg: empty data")
	}
	return json.Unmarshal([]byte(row.Data), out)
}

// SetJSON 写入/覆盖 JSON 配置(Upsert)
func (s *Store) SetJSON(category string, in any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := json.Marshal(in)
	if err != nil {
		return err
	}

	var row model.PlatformConfig
	err = s.db.Where("category = ?", category).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return s.db.Create(&model.PlatformConfig{
			Category:  category,
			Data:      string(b),
			UpdatedAt: time.Now(),
		}).Error
	}
	if err != nil {
		return err
	}
	row.Data = string(b)
	row.UpdatedAt = time.Now()
	return s.db.Save(&row).Error
}
