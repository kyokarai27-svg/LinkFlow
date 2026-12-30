//go:build !linux

package selfguard

// KillStaleSiblings 非 Linux 平台（darwin/windows）无 /proc，跳过
func KillStaleSiblings() {}
