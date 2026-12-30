package controller

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

func queryInt(c *gin.Context, key string, def int) int {
	val := c.Query(key)
	if val == "" {
		return def
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		return def
	}
	return n
}

// maxPageSize 单页返回上限。防止 ?page_size=999999 拖垮数据库,
// 也防止 ?page_size=-1 —— GORM 遇到负数 Limit 会直接不拼 LIMIT 子句,
// 等于把整张表一次性 dump 出来。
// 定成 500 是因为前端下拉选项(全部启用的像素任务 / 运营商 / 设备指纹)
// 就是靠 page_size=500 一次性拉全的,调低会静默截断这些列表。
const maxPageSize = 500

// pageParams 统一解析并钳制分页参数,返回 page / pageSize / offset。
// 所有列表接口都必须走这里,避免各自手写 (page-1)*pageSize 时漏掉边界:
// page=0 或负数会算出负 offset,GORM 同样会静默丢弃 OFFSET 子句,
// 结果是"第 0 页"和"第 1 页"返回同样的数据。
func pageParams(c *gin.Context, defSize int) (page, pageSize, offset int) {
	page = queryInt(c, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize = queryInt(c, "page_size", defSize)
	if pageSize < 1 {
		pageSize = defSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize, (page - 1) * pageSize
}

func roundTo(val float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(val*p) / p
}

func parseTime(s string) (time.Time, error) {
	formats := []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, f := range formats {
		t, err := time.Parse(f, s)
		if err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析时间: %s", s)
}
