package main

// 拉起闸门.go —— 机器级串行拉起：同一台机器上，同一瞬间只许有一个 Pi 在启动。
//
// 为什么必须有它（新项目 11-20 实测）：pi 启动要创建/写 ~/.pi/agent/trust.json，那把文件锁是
// **全局**的。两个 pi 前后脚启动就撞，现场是窗口里糊一整屏 Node 堆栈（老板：界面有多余的就不合格）：
//
//	Error: EPERM: operation not permitted, mkdir 'C:\Users\<用户名>\.pi\agent\trust.json.lock'
//	errno: -4048, code: 'EPERM', syscall: 'mkdir'
//
// Node 在 Windows 上把 access-denied / delete-pending 全映成 EPERM，所以这类偶发只能靠**文本**认，
// 不能靠错误码——-4048 一个码区分不了"真没权限"和"撞了别人的锁"。
// 改由 exec 直起真身之后，外层 cmd 壳没了，那层天然的错峰也一起没了，闸门必须自己做。

import (
	"regexp"
	"sync"
	"time"
)

// 拉起间隔 两次拉起之间的最小间隔。持锁睡是故意的：这样才真能错开，而不是各自算各自的时间。
const 拉起间隔 = 2500 * time.Millisecond

var 拉起闸门 = struct {
	锁  sync.Mutex
	上次 time.Time
}{}

// 排队拉起 占住闸门、补足与上一次的间隔再放行。起会话进程 一进来就先过这道。
func 排队拉起() {
	拉起闸门.锁.Lock()
	if 差 := time.Since(拉起闸门.上次); 差 < 拉起间隔 {
		日志f("拉起闸门 排队 %v（避开上一个 pi 的全局锁）", 拉起间隔-差)
		time.Sleep(拉起间隔 - 差)
	}
	拉起闸门.上次 = time.Now()
	拉起闸门.锁.Unlock()
}

// 抢锁特征 认「这类失败是不是偶发」，不参与任何协议解析。
var 抢锁特征 = regexp.MustCompile(`(?i)EPERM[^\n]*\.lock|mkdir[^\n]*\.lock|errno:\s*-4048|acquireLock|lockSync`)

func 像抢锁失败(文本 string) bool { return 抢锁特征.MatchString(文本) }
