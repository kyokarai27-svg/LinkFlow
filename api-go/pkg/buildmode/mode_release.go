//go:build release

package buildmode

// DevMode 生产模式:CI 用 `go build -tags release` 激活。
const DevMode = false
