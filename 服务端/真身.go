package main

// 真身.go —— 「exec 必须亲手创建 pi 真身」这一条的落点（张三 2026-11-18 定，新项目 11-20 补做）。
//
// 为什么要摊开 npm 的 .cmd 垫片：exec.Command 只能拿到**它亲手创建的那个进程**的 PID。
// npm 装的 pi 其实是 pi.cmd，它最后一行才是真身（node.exe + cli.js）。套着 cmd 壳我们拿到的是
// cmd.exe 的号，于是三件事全部对不上：
//   ① 会话托管表.Pid 记的是壳的号 —— 老板定的「有一个进程起来就有一个 Pid 进表」直接落空；
//   ② 壳比真身长寿（cmd /c … /wait 一路挂到 pi 退出），「进程已死」永远判不出来；
//   ③ 判活、清理、taskkill 全在对一个错的进程看。
// 摊不开（垫片换了模板、入口找不到）就退回 cmd 壳，但必须记一行「进程号是壳的，不可信」——
// 宁可退回旧行为，也不能因为模板变了就起不了会话。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
)

// 引号串 抓垫片里的引号内容，用来从 .cmd 里认出真正的入口脚本。
var 引号串 = regexp.MustCompile(`"([^"]*)"`)

// 入口后缀 npm 模板里入口脚本永远在参数尾部；按后缀筛就自然把 "%_prog%" 这类变量名排除掉。
var 入口后缀 = []string{".js", ".mjs", ".cjs"}

// 解析真身 把 npm 的 .cmd 垫片摊成「node.exe + [入口.js]」。
// 返回值：可执行程序、前置参数（入口脚本，之后再接我们给 pi 的参数）、错误。
func 解析真身(名字 string) (string, []string, error) {
	路径, 错误 := exec.LookPath(名字)
	if 错误 != nil {
		return "", nil, fmt.Errorf("找 %s：%w", 名字, 错误)
	}
	扩展 := strings.ToLower(filepath.Ext(路径))
	if runtime.GOOS != "windows" || (扩展 != ".cmd" && 扩展 != ".bat") {
		return 路径, nil, nil // 本来就是真身（.exe），不用摊
	}
	文本, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		return "", nil, fmt.Errorf("读垫片 %s：%w", 路径, 错误)
	}
	// 垫片里的 %~dp0 就是它自己所在目录（带尾斜杠），不展开没法拿去 os.Stat。
	目录 := filepath.Dir(路径) + string(filepath.Separator)
	展开 := strings.NewReplacer(`%~dp0%`, 目录, `%~dp0`, 目录, `%DP0%`, 目录, `%dp0%`, 目录)
	入口 := ""
	for _, 匹 := range 引号串.FindAllStringSubmatch(string(文本), -1) {
		候选 := strings.TrimSpace(展开.Replace(匹[1]))
		if 候选 == "" {
			continue
		}
		小写 := strings.ToLower(候选)
		for _, 后 := range 入口后缀 {
			if strings.HasSuffix(小写, 后) {
				入口 = 候选 // 取最后一个命中的：npm 模板里入口在参数尾部
				break
			}
		}
	}
	if 入口 == "" {
		return "", nil, fmt.Errorf("垫片 %s 里没找到 .js/.mjs/.cjs 入口（npm 换了模板？）", 路径)
	}
	if 信息, 错误 := os.Stat(入口); 错误 != nil || 信息.IsDir() {
		return "", nil, fmt.Errorf("垫片指向的入口 %q 不存在或是目录", 入口)
	}
	// 垫片自己那句 IF EXIST "%dp0%\node.exe" 本机通常不命中（npm 目录里没有 node.exe），
	// 它用的是 PATH 上的 node —— 我们也照这个来，找不到就报错让调用方退壳。
	node, 错误 := exec.LookPath("node")
	if 错误 != nil {
		return "", nil, fmt.Errorf("真身要靠 PATH 上的 node，但没找到：%w", 错误)
	}
	return node, []string{入口}, nil
}

// 窗口创建参数 visible 给真身开一个真控制台（人可接管的 TUI）；否则完全藏起来。
//
// ★visible 这一支藏的是**外层 cmd 壳自己那扇新控制台**（老板 2026-11-21：点「+」之后屏幕上只该
// 留下 pi 那一扇窗，跟班的 cmd 黑窗要没有）。为什么藏壳不会把 pi 一起藏没：pi 是壳里的 start
// 另开一扇新控制台跑起来的，start 调 CreateProcess 用他自己的 STARTUPINFO，不吃壳这份
// wShowWindow。→ 壳隐形，pi 露面；壳的 pid 还在，判活与收摊照旧认它。
// ★原来那句"绝不叠加 HideWindow"的警告对**摊真身**那条路仍然成立：那条路上被直接创建的就是
// pi 本身，再叠 HideWindow 等于把 pi 的窗口也藏回去，界面上看着像没起。两条路的差别就在
// "被创建的是谁"——而 visible 一律不摊真身（见 该摊真身），所以这里藏的一定是壳。
// 与创建方式无关的另一条铁律在 会话启动.go：三条标准流一概不接，接了 pi 就退化成 print 模式、没有 TUI。
const (
	创建新控制台标志 = 0x00000010 // CREATE_NEW_CONSOLE
	不建窗口标志   = 0x08000000 // CREATE_NO_WINDOW
)

func 窗口创建参数(可见 bool) *syscall.SysProcAttr {
	if 可见 && runtime.GOOS == "windows" {
		// ★visible 必须给壳**新建控制台**（CREATE_NEW_CONSOLE）。11-21 那版在这里填的是
		//   CREATE_NO_WINDOW（图的是屏幕上只剩 pi 那一扇窗），依据是旧命令行形状
		//   `cmd /d /c start /wait cmd /c <bat>` 下的两条实测（#88 #89 #92 对 #90）。
		//   11-27 把外层的 start 与 /wait 砍掉、改成 `cmd /d /c <bat>` 之后，那条依据就不成立了：
		//   壳压根没有控制台，bat 里那句 start cmd /c pi.cmd 生不出 node。2026-11-27 23:21 实测
		//   钉死——新代码打的「建窗口标志：新控制台=false 无窗口=true」＋「追踪：至今没出现过 node
		//   真身」，而同一个 bat 从可见 cmd 里跑（23:05 复现）node 当场就起来了。差的只有父进程
		//   有没有控制台这一件事。
		//   代价照记：屏幕上会多一扇跟班的 cmd 黑窗，它跑完 bat 就以退出码 0 自己关（实测 4.8 秒），
		//   不是常驻；要去掉它得从 bat 那三行想办法（改 bat 就等于推翻钦定版，另行定）。
		return &syscall.SysProcAttr{CreationFlags: 创建新控制台标志}
	}
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: 不建窗口标志}
}
