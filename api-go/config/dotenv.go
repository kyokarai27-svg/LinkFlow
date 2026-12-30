package config

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

// LoadDotEnv 读取同目录下的 .env / .env.local(如果存在),
// 把里边的 KEY=VALUE 灌到 os.Setenv。设计上保持最小、零依赖:
//   - 不覆盖已经设置的环境变量(shell 导出优先)
//   - 支持 # 注释行 + 空行
//   - 支持 "value" / 'value' 两种引号包裹(自动剥除)
//   - .env.local 在 .env 之后加载,所以 local 值会覆盖(前提是 .env 里没 export)
//
// 查找顺序:
//   1. 当前工作目录 ./.env → ./.env.local
//   2. 可执行文件所在目录 <exe>/.env → <exe>/.env.local
//
// 加载失败(文件不存在)不会报错,只记录 debug 日志。
func LoadDotEnv() {
	candidates := []string{".env", ".env.local"}

	// 来源 1:cwd
	for _, name := range candidates {
		loadFile(name)
	}

	// 来源 2:可执行文件所在目录(go run 时和 cwd 一致;二进制部署时不同)
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, name := range candidates {
			p := filepath.Join(dir, name)
			if p != name { // 避免和来源 1 重复
				loadFile(p)
			}
		}
	}
}

func loadFile(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return // optional
	}
	count := 0
	for lineNo, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// 允许 "export KEY=VAL" 形式
		line = strings.TrimPrefix(line, "export ")

		eq := strings.Index(line, "=")
		if eq < 0 {
			log.Printf("[dotenv] %s:%d ignored (no '=')", path, lineNo+1)
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])

		// 去除行尾注释(只在未被引号包裹时)
		if !strings.HasPrefix(val, `"`) && !strings.HasPrefix(val, `'`) {
			if hash := strings.Index(val, " #"); hash >= 0 {
				val = strings.TrimSpace(val[:hash])
			}
		}

		// 剥除两端引号
		if len(val) >= 2 {
			first, last := val[0], val[len(val)-1]
			if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
				val = val[1 : len(val)-1]
			}
		}

		// 不覆盖已存在的环境变量 —— shell 导出永远优先
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		_ = os.Setenv(key, val)
		count++
	}
	if count > 0 {
		log.Printf("[dotenv] loaded %d variables from %s", count, path)
	}
}
