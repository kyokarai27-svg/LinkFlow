//go:build !release

package buildmode

// DevMode 开发模式:go run . 默认激活。
//
// 这个开关原本长在 pkg/license 里,授权模块移除后单独拎出来:
// CI 仍然用 `go build -tags release` 出包,版本号显示等逻辑要靠它区分
// 「本地开发」和「正式产物」。
const DevMode = true
