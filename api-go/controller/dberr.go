package controller

import (
	"log"

	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
)

// 统一的 DB 错误处理。
//
// 背景:改造前全仓库有 130 多处 GORM 调用不接 `.Error`,失败时的后果是
// "静默给出错误答案"而不是报错 —— 列表接口返回空数组(看起来像没数据)、
// 统计接口返回 0(看起来像没流量)、写接口返回成功(其实什么都没写入)。
// 最严重的一处在短链跳转的斗篷评估上:连接池打满时查询失败被吞掉,
// 斗篷直接按"不命中"放行,过滤功能在高负载下静默失效。
//
// 约定:
//   - 详细错误只进服务端日志,不回传给客户端(避免泄露表名/SQL 结构)
//   - 客户端统一收到 500 + 中文提示

// failDB 处理单个查询错误。返回 true 表示已经写过响应,调用方必须立即 return。
//
//	if failDB(c, "查询链接列表", ctl.DB.Find(&links).Error) {
//	    return
//	}
func failDB(c *gin.Context, op string, err error) bool {
	if err == nil {
		return false
	}
	log.Printf("[db] %s 失败: %v", op, err)
	response.Fail(c, 500, "数据库操作失败,请稍后重试")
	return true
}

// dbErrs 用于一个接口里连续跑多条查询的场景(如 dashboard 概览)。
// 逐条 add,最后统一 fail 一次,省掉十几个早退分支。
//
//	var e dbErrs
//	e.add("总点击", q1.Scan(&a).Error)
//	e.add("独立访客", q2.Scan(&b).Error)
//	if e.fail(c) {
//	    return
//	}
type dbErrs struct {
	first error
	op    string
	count int
}

func (d *dbErrs) add(op string, err error) {
	if err == nil {
		return
	}
	d.count++
	log.Printf("[db] %s 失败: %v", op, err)
	if d.first == nil {
		d.first, d.op = err, op
	}
}

// fail 有任一条出错就写 500 响应并返回 true
func (d *dbErrs) fail(c *gin.Context) bool {
	if d.first == nil {
		return false
	}
	log.Printf("[db] 本次请求共 %d 条查询失败,首个: %s", d.count, d.op)
	response.Fail(c, 500, "数据库操作失败,请稍后重试")
	return true
}

// logDB 用于"失败了也要继续走"的非关键路径(后台任务、尽力而为的统计更新)。
// 不写响应,只保证错误不会无声无息地消失。
func logDB(op string, err error) {
	if err != nil {
		log.Printf("[db] %s 失败: %v", op, err)
	}
}
