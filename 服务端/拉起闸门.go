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

// 【保留·勿清】下面 抢锁特征／像抢锁失败 当前零调用，是「撞锁兜底」没写完的那一半，不是脱钩代码。
//
// 为什么不能删：这五条模式是从 11-20「窗口糊一整屏 Node 堆栈」那次现场扣出来的。删了下次撞锁，
// 得从堆栈里重新凑表达式，还要重新踩一遍下面两条坑。**代码可再生，现场知识不可再生。**
//
// ★坑一：想靠文本分「撞锁(偶发)」与「真没权限」是**分不开**的，两者同形——同 syscall(mkdir)、
//   同目标(trust.json.lock)、同 errno(-4048)；Node 在 Windows 把 access-denied／delete-pending
//   全映成 EPERM（本文件开头已记）。所以文本最多当粗筛，**定性只能拿「带间隔重试一次的结果」**：
//   过了就是撞锁，仍失败就是真故障、照原样报，不误吞。调用点候选：盯启动 的秒退判定处；
//   重试前必须重新过 排队拉起（真错峰，不是原地重跑），并且只重试 1 次。
// ★坑二：现在这五条是**单条件 OR**，还把 acquireLock|lockSync（只是 Node 内部函数名，任何锁
//   堆栈里都出现）算成命中——真权限故障也会被判成「偶发可重试」。谁接这条兜底，先收紧成三条 AND：
//   错误码域(EPERM/EACCES/-4048) ∧ 失败动作是 mkdir 或 open 且目标带 .lock ∧ 出问题路径以 .lock 结尾；
//   宁可漏判不可误判。
// ★硬边界（决定这条只能覆盖一半）：无头（--mode rpc）那条 stdio 归 Go，加个缓冲就能拿到失败文本，
//   能按上面判；TUI（visible）那条**三条流不能重定向**（11-20 实测：一重定向整个 TUI 就没了），
//   服务端结构性看不到它的输出——那条路上的撞锁堆栈只能落在它自己的控制台窗口里，服务端无从判
//   也无从重试。要治那条得从「根本不撞」下手，不是从判据下手。
var 抢锁特征 = regexp.MustCompile(`(?i)EPERM[^\n]*\.lock|mkdir[^\n]*\.lock|errno:\s*-4048|acquireLock|lockSync`)

// 像抢锁失败 就是 抢锁特征 的一层壳；上面那段把它为什么零调用、以及接的时候要改什么写清了。
func 像抢锁失败(文本 string) bool { return 抢锁特征.MatchString(文本) }
