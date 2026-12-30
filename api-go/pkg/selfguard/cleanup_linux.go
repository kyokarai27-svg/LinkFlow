//go:build linux

package selfguard

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// KillStaleSiblings 启动时 SIGKILL 所有与自己同名且同路径的旧进程。
// 防御场景：systemd/宝塔/supervisor 多重守护、进程被 ptrace 冻在 t 状态端口
// 残留、在线更新时旧进程没被 stop 干净。以 /proc/<pid>/exe 指向是否一致为准，
// 避免误杀同名不同路径的第三方进程。
func KillStaleSiblings() {
	myPid := os.Getpid()
	myExe, err := os.Readlink("/proc/self/exe")
	if err != nil {
		return
	}
	myName := filepath.Base(myExe)

	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}

	var killed []int
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == myPid {
			continue
		}
		// comm 长度受 kernel TASK_COMM_LEN=16 限制，字段名截断到 15 字节
		commBytes, err := os.ReadFile("/proc/" + e.Name() + "/comm")
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(commBytes))
		if name != myName && (len(myName) <= 15 || name != myName[:15]) {
			continue
		}
		// exe readlink 用来锁定同一个文件（走 kill 前的最后校验）
		exe, err := os.Readlink("/proc/" + e.Name() + "/exe")
		if err != nil || exe != myExe {
			continue
		}

		if err := syscall.Kill(pid, syscall.SIGKILL); err == nil {
			killed = append(killed, pid)
		}
	}

	if len(killed) > 0 {
		// 给 kernel 时间回收 fd/socket，避免紧跟着 bind 9110 被 EADDRINUSE
		time.Sleep(500 * time.Millisecond)
		log.Printf("[selfguard] killed %d stale sibling(s): %v", len(killed), killed)
	}
}
