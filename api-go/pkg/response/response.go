package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// 响应约定:
//   - HTTP 状态码反映真实结果(200 成功 / 4xx 客户端 / 5xx 服务端)
//   - body 始终是 {code, message, data?} 三段式;code 与 HTTP status 对齐
//   - 这样 API 网关 / Sentry / 监控能正确分类,前端拦截器也能根据 status 区分

func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": data})
}

func SuccessMsg(c *gin.Context, msg string) {
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": msg})
}

// Fail 通用失败 —— code 既是 HTTP status 也是 body code
// code 必须是合法 HTTP 状态码(400/401/403/404/500 等)
func Fail(c *gin.Context, code int, msg string) {
	if code < 400 || code > 599 {
		code = http.StatusInternalServerError
	}
	c.JSON(code, gin.H{"code": code, "message": msg})
}

// BadRequest 400
func BadRequest(c *gin.Context, msg string) {
	c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "message": msg})
}

// Unauthorized 401
func Unauthorized(c *gin.Context, msg string) {
	c.JSON(http.StatusUnauthorized, gin.H{"code": http.StatusUnauthorized, "message": msg})
}

// Forbidden 403(可携带额外 data)
func Forbidden(c *gin.Context, msg string, data interface{}) {
	c.JSON(http.StatusForbidden, gin.H{"code": http.StatusForbidden, "message": msg, "data": data})
}
