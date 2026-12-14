// M0 第 4 步：服务端起 Pi 会话进程。
//
// 形态借鉴 <旧工程目录>\tmp\拉起探针（老板已实测跑通的那套），落实方案 §4.2.1 七条 +
// §4.2.2（Job Object 只当加分项，收摊主手段是 taskkill /T /F）+ §5.2.6（会话文件由服务端钉，
// 路径经环境变量交给插件）+ §5.2.5（★绝不传任何主题参数）。
//
// 一条命令行同时拿到两件事：真控制台（§4.2 stdio 绝不能接匿名管道）、可命名窗口。
//
// 形态就这一条（启动Pi.bat 由服务端自己生成，见 启动脚本.go）：
//
//	cmd.exe /d /c "<运行根>\启动Pi.bat"      ← 外层不套 start、不带 /wait，交棒给 bat
//
// ★`/wait` **必须省去**（老板 2026-11-27 亲测定版，推翻 11-21「没 /wait 挂不住」那条旧结论）。
//	加它只有坏处：外层 cmd 会一路挂到 pi 退出，壳比真身长寿 →「进程已死」永远判不出来（见 真身.go ②），
//	而 `start /wait cmd /c <bat>` 实测每次都「三秒后查不到子进程 + 秒退 3.2 秒」（#88 #89 #92）。
//	会话在不在由 pi_event.node 的命名事件／文件锁判（判活.go），**不由 cmd 壳等不等判**，所以不需要 /wait。
//	`start` 在 bat 里仍不能省：标准流一旦由 Go 接手（Stdin=nil 戒 NUL），pi 就退化成 print 模式，
//	session_start 一完就 quit——只有 start 能把真控制台交给 pi。
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	创建无窗口  = 0x08000000      // CREATE_NO_WINDOW：只给"不该有窗口"的场合用，TUI 那条路禁止
	创建新控制台 = 0x00000010      // CREATE_NEW_CONSOLE：visible/TUI 专用。老板 2026-11-18 在旧项目定下的最终形态
	秒退窗口   = 8 * time.Second // 活不过这个时长＝配置类失败，自动重启也不会自愈（§4.2.1 第 5 条）
	子树自证延时 = 3 * time.Second // 起完这么久查一次进程树，确认真开成了 cmd→cmd→node
)

// 起会话参数 全部由服务端算好，插件侧只需两个环境变量（§5.2.5：没有任何主题参数）。
type 起会话参数 struct {
	会话目录   string // 只经 PI_CODING_AGENT_SESSION_DIR 交给 pi（命令行不带参数，见下面那条定版）
	会话文件全名 string // 给「托管会话」用：经 CHATROOM_SESSION_FILE 告诉插件这是为哪份档起的，
		//   并在起成功后 挂待装 —— 进程第一次上报时转成切档令，让它真把那份装进 TUI（见 切会话.go）
	插件入口   string // 配置「插件目录」算出来的那条路径，只当历史字段与日志文案用，**现在不再当 -e 传给 pi**
	服务地址   string // CHATROOM_URL
	皮路径    string // 空＝从 PATH 找 pi.cmd
	标题     string // 窗口标题，纯给人看的标识（§4.1 已定服务端不解析它）
	工程根    string // 壳的 cwd；占位存档没头，pi 认的 cwd 只能退到这里（照老探针）
	默认可见   bool   // 窗口模式=visible → 不加 --mode，开真 TUI
	默认模型   string // 空＝不带 --model
	日志目录   string // 壳的输出落这里；★绝不接匿名管道
}

// 起的进程 返回给调用方攥着，收摊与状态回填都要它。
type 起的进程 struct {
	壳Pid   int    // 优先是 **pi 真身**（node）的 pid；只有垫片摊不开时才是 cmd 壳的号
	真身     bool   // true＝壳Pid 是 exec 亲手创建的 pi 真身，判活与托管表记它可信
	交棒     bool   // true＝命令行走到 启动Pi.bat 就交棒了：bat 里 start 起 pi 后立刻返回，壳必然几秒内以退出码 0 结束 —— 那是交棒，不是失败
	真身Pid   int    // 顺着 壳Pid 往下回溯到的 node 号（0＝没回溯到）。这是【拉起侧】的 pid，专门用来对插件上报的 pid，认“是谁启动的”
	命令行    string // 完整一行，出问题时贴日志用（§4.2.1）
	会话文件全名 string // 我们钉给它的那份存档：界面列表与排查都要
	命令     *exec.Cmd
	日志文件   string
}

// 清洗标题 照老探针：删掉会破坏命令行结构的字符；清洗后不含空格就补一个。
//
// ★为什么"不含空格要补一个空格"是硬知识而不是洁癖：Go 的 exec 只给**含空格**的参数加引号。
// 标题没有引号，start 就会把第一个参数当成「要运行的程序」，而不是窗口标题——整条命令直接跑偏。
// （实测印证：残留进程的命令行里是 start "探针 probe-231950"，确实带引号。）
func 清洗标题(s string) string {
	出 := strings.NewReplacer(`"`, "", `\`, "", "\r", " ", "\n", " ", "\t", " ").Replace(s)
	出 = strings.TrimSpace(出)
	if 出 == "" {
		出 = "会话"
	}
	if !strings.ContainsAny(出, " ") {
		出 += " " // 见上：含空格才会被加引号，才会被 start 认成标题
	}
	return 出
}

// 拼命令行 把参数拆成 (程序, 参数, 界面说明)。visible 走 start 开真控制台；
// 非 visible（RPC 附录那条路，§5.2.4）交给 cmd /c 直跑，由我们接管流。
// pi参数 我们真正要交给 pi 的那一串（不含 cmd／start 那层壳）。
// 抽出来只为单一来源：拼命令行 用它拼壳内形状，起会话进程 直起真身也用它，两边漂不开。
func pi参数(p 起会话参数) []string {
	// 老板 2026-11-21 定版：**点「+」就是把 pi 这个进程起来，pi 后面不带任何参数。**
	// 标题是给 start 的、不算给 pi：start 只认第一个参数当标题，不给标题它会把程序名当标题吞掉，
	// 所以 拼命令行 那层的 清洗标题 保留。
	// 插件不靠 -e 注入：pi-ChatAgent 装在 pi 自己的扩展目录里，pi 一启动就加载它并上报。
	// ★所以这里绝不能出现 -ne：--no-extensions 会把装好的插件一起关掉，那是自断手臂。
	// 原先的 -e <插件入口>、--session-dir、--session、--model 全拿掉：存档落哪、用哪个模型，
	// 交回 pi 自己与用户配置定，服务端不再代它做主（要钉档那条路以后按方案另说）。
	if p.默认可见 {
		return nil // 成型后就是：cmd /d /c "<运行根>\启动Pi.bat"（不带 start、不带 /wait；bat 里跑零参数的 pi）
	}
	// 无头那条路（配置 窗口模式 不是 visible 才走）：--mode rpc 是这条路成立的前提，不是多余参数。
	return []string{"--mode", "rpc"}
}

// 该摊真身 只有无头（RPC）场合才摊，visible（TUI）一律不摊。
//
// ★为什么（2026-11-21 实测定死）：Go 的 os/exec 在 Cmd.Stdin==nil 时把子进程的 stdin **接到 NUL 设备**
//
//	（不是「没给」，是给了个黑洞），pi 一见标准流被重定向就退化成 print 模式：没有 prompt、
//	没有 TUI，session_start 一完就 quit。CREATE_NEW_CONSOLE 只负责开窗，窗口里是空的——
//	日志现场：`界面=TUI 真控制台·真身 真身=true` → `秒退：只活了 3.3 秒（阈值 8s）`。
//	而 TUI 那条路本来就必须让 start 去建控制台、标准流留给控制台（下面 拼命令行 那个形态），
//	代价是 壳Pid 只是 cmd 的号——不要紧：会话托管表的 pid 由插件上报的身份尾段回填真身，
//	所以 visible 不摊真身既不丢 pid，也不丢窗口。
func 该摊真身(默认可见 bool) bool { return !默认可见 }

// start裸写安全 判断这个路径能不能**不带引号**裸写进 start 的命令行。
//
// 三格实测（2026-11-21 20:51~20:55，CREATE_NO_WINDOW，同一条命令只换目标）：
//
//	C:\...\Temp\piq.bat         不引号 → ✔ 2 秒上报 #94
//	<诊断脚本目录>\启动Pi.bat  不引号 → ✔ 2 秒上报 #95（★中文无罪）
//	D:\...\智能聊天室(新版)\bin\…  不引号 → ✘（( ) 被 start 当命令块语法咬断）
//	同上但标题写成 "会话 甲"      → ✘（Go 按 Win32 argv 规则转义内嵌引号，cmd 解析坏）
//
// 括号与引号都会让 start 罢工；中文、反斜杠不会。工程目录改名去掉「(新版)」后 bat 自动通。
func start裸写安全(路径 string) bool {
	return !strings.ContainsAny(路径, "()\" \t")
}

// 启动脚本 返回 visible 那条路交给 start 的 bat：<运行根>\启动Pi.bat。
// 第二个返回值是“为什么用不上”（空串＝用得上），只给界面文案用。
func 启动脚本(p 起会话参数) (string, string) {
	if p.工程根 == "" {
		return "", "没给运行根"
	}
	路 := filepath.Join(p.工程根, 启动脚本文件名)
	if 信, 错误 := os.Stat(路); 错误 != nil || 信.IsDir() {
		return "", "运行根下没有启动Pi.bat"
	}
	// ★不再查 start裸写安全：走 bat 这条路现在是 cmd /d /c <bat> 直跑，路径由 exec 加引号，
	//   空格与括号都咬不断（那个检查是给直连 pi.cmd 的 start 写法留的）。
	return 路, ""
}

func 拼命令行(p 起会话参数) (string, []string, string) {
	皮 := p.皮路径
	if 皮 == "" {
		皮 = "pi.cmd"
	}
	会话参数 := pi参数(p)
	if p.默认可见 {
		// ★另写的一条路（老板 2026-11-27 令）：设 CHATROOM_DIRECT=1 再起服务，点「+」就**不生成、不经过**
		//   启动Pi.bat，直接下：cmd.exe /d /c start cmd /c pi.cmd
		//   把那三行脚本整个拄掉，专治「起不来」到底出在 bat 里面、还是服务端这一枪本身。
		//   代价：%~dp0sessions 那句也没了，pi 的会话目录退回它自己的默认位置（%USERPROFILE%\.pi\agent\sessions），
		//   服务端钉的那份占位档就更用不上——只为排查，别拿这条的结果去论「钉档」那件事。
		if os.Getenv("CHATROOM_DIRECT") == "1" {
			日志f("  CHATROOM_DIRECT=1：这一枪不走 %s，直连 %s", 启动脚本文件名, 皮)
			return "cmd.exe",
				append([]string{"/d", "/c", "start", "cmd", "/c", 皮}, 会话参数...),
				"TUI 真控制台·直连pi.cmd（CHATROOM_DIRECT）"
		}
		脚本, 缘由 := 启动脚本(p)
		if 脚本 != "" {
			// ★只把 bat 跑起来，**不再套一层 start／再套一层 cmd**（老板 2026-11-27 问出来的）：
			//   旧写法是 cmd → start /wait → cmd /c bat → bat 里再 start cmd /c pi.cmd，两层 start、
			//   两层 cmd，而且 /wait 等的是那个必然会秒退的壳（bat 里的 start 不带 /wait）。
			//   开真控制台这件事 bat 里的 start 已经干了，外面只需要“把这个脚本跑起来”。
			//   附带好处：不再靠 start，路径里的空格与括号交给 exec 加引号，start 咬括号那套限制用不上了。
			return "cmd.exe",
				append([]string{"/d", "/c", 脚本}, 会话参数...),
				"TUI 真控制台·走启动Pi.bat"
		}
		if start裸写安全(皮) {
			// 直连 pi.cmd，一样零引号 + 套 cmd /c：不走文件关联就不招 cmd /K 跟班黑窗，
			// pi 一退出 /c 自己关窗。代价：窗口标题不能自定义（start 只认引号串当标题，
			// 而引号会让它罢工，见 start裸写安全 那三格实测）。
			return "cmd.exe",
				append([]string{"/d", "/c", "start", "cmd", "/c", 皮}, 会话参数...), // ★不带 /wait
				"TUI 真控制台·直连pi.cmd（" + 缘由 + "）"
		}
		// 连 pi.cmd 的路径都带空格或括号（比如装在 Program Files 下）：只能退回带引号标题的老写法，
		// 能不能起来看 cmd 的脾气，至少不比改动前差。
		return "cmd.exe",
			append([]string{"/d", "/c", "start", 清洗标题(p.标题), 皮}, 会话参数...), // ★不带 /wait
			"TUI 真控制台·带引号保底（pi.cmd 路径也不安全）"
	}
	return "cmd.exe", append([]string{"/d", "/c", 皮}, 会话参数...), "RPC(流被接管)"
}

// 存档说 只给日志看：点「+」那条路不钉档，空串直接打出来像报了错，明写一句「未建档」。
func 存档说(全名 string) string {
	if strings.TrimSpace(全名) == "" {
		return "（未建档）"
	}
	return 全名
}

// 钉存档 复刻老项目"新建会话先钉一个 0 字节占位存档"。0 字节能让 pi 认下的行为已在 §5.2.6
// 实测：文件存在且为空 → 开新会话并把会话头立刻写进**这个文件**；文件不存在 → pi 自己建。
func 钉存档(全名 string) error {
	if 全名 == "" {
		return fmt.Errorf("没给会话文件全名")
	}
	if 错误 := os.MkdirAll(filepath.Dir(全名), 0o755); 错误 != nil {
		return 错误
	}
	句柄, 错误 := os.OpenFile(全名, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if 错误 != nil {
		if os.IsExist(错误) {
			return nil // 已存在＝接管这份存档，正是我们要的
		}
		return 错误
	}
	return 句柄.Close()
}

// 起会话进程 起壳并立即返回；存活判定交给 盯启动 的后台协程。
func 起会话进程(p 起会话参数) (*起的进程, error) {
	// ★先过机器级闸门：pi 的 trust.json 锁是全局的，两个 pi 前后脚启动就会撞出
	//   一屏 EPERM mkdir trust.json.lock 堆栈（见 拉起闸门.go）。串行由这里保证。
	排队拉起()
	// ★一律绝对路径，但**必须用运行根拼，不能用 filepath.Abs**：Abs 拿的是服务端进程自己的
	// cwd，服务模式下那是 C:\Windows\System32，会把 sessions\… 拼到一个根本不存在的目录去。
	// 内存表与库里存的是相对形态（路径.go 规则 A），到这一步才展开成绝对——全项目就这一个出口。
	//
	// 为什么要绝对：实测教训——传相对路径时 pi 按**自己进程的 cwd** 解析 --session，而这个
	// cwd 又是下面 命令.Dir 设出来的，两段一叠加就谁都对不上——结果 pi 不用我们钉的档，
	// 跑到 ~/.pi/agent/sessions 里另建了一份，服务端钉的存档留到结束还是 0 字节。
	会话目录, 错误 := 展开存档路径(p.会话目录)
	if 错误 != nil {
		return nil, fmt.Errorf("会话目录转绝对路径失败：%w", 错误)
	}
	// ★会话文件 为空就什么都不建（点「+」那条路）：不展路径、不钉存档，
	//   下面交给插件的 CHATROOM_SESSION_FILE 也是空——插件上报拿不到钉的档，服务端就按接入记。
	存档 := ""
	if strings.TrimSpace(p.会话文件全名) != "" {
		存档, 错误 = 展开存档路径(p.会话文件全名)
		if 错误 != nil {
			return nil, fmt.Errorf("会话文件全名转绝对路径失败：%w", 错误)
		}
		if 错误 := 钉存档(存档); 错误 != nil {
			return nil, fmt.Errorf("钉存档失败：%w", 错误)
		}
	}
	p.会话目录, p.会话文件全名 = 会话目录, 存档
	// ★点「+」的第二步：先把 <运行根>\启动Pi.bat 落盘，再去拼命令行，顺序不能反：
	//   下面 启动脚本() 只认「文件已经在那儿」，先拼后写就永远退回直连 pi.cmd。
	//   只在 visible（TUI）这条路生成：无头那条走 --mode rpc 直连 pi.cmd，用不上这个 bat。
	//   写失败只警告不拦会话：直连 pi.cmd 照样起得来，比整条会话起不来强。
	if p.默认可见 && os.Getenv("CHATROOM_DIRECT") != "1" {
		if _, 错误 := 生成启动脚本(p.工程根); 错误 != nil {
			警告f("起会话 没能生成 %s（退回直连 pi.cmd）：%v", 启动脚本文件名, 错误)
		}
	}
	程序, 参数, 界面 := 拼命令行(p)
	真身 := false
	皮 := p.皮路径
	if 皮 == "" {
		皮 = "pi.cmd" // 与 拼命令行 同一个默认
	}
	// ★优先摊真身：exec 亲手创建 node + 入口js，拿到的 pid 才是 pi 自己——会话托管表记它、
	//   判活看它、插件自报的也是它，三者对得上（老板：一个进程起来就有一个 Pid 进表）。
	//   摊不开（npm 换了模板等）才退回 cmd／start 壳，并明写一句不可信：宁可退回旧行为，
	//   也不能因为模板变了就起不了会话。
	// ★visible 一条路绝不能摊真身（见 该摊真身）：11-20 那晚 visible 起会话是活的（子树 conhost＋cmd），
	//   11-21 上了「优先摊真身」之后每一次都「秒退：只活了 3.3 秒」，插件日志停在 session_start 就 quit。
	if 真程序, 前置, 摊开错误 := 解析真身(皮); 摊开错误 == nil && 该摊真身(p.默认可见) {
		程序, 参数 = 真程序, append(append([]string{}, 前置...), pi参数(p)...)
		真身 = true
		界面 += "·真身"
	} else if 摊开错误 != nil {
		// ★只在真摊不开时才警告。visible 是**按设计**不摊真身（摊了 stdio 被 Go 接管，pi 退化成
		// print 模式、没 TUI），以前这里无条件打「摄不开真身…：<nil>」，日志里看着像故障。
		警告f("起会话 摄不开 %s 的真身，退回 cmd 壳（进程号是壳的，不可信）：%v", 皮, 摊开错误)
	}

	// 起会话-*.log 这种"壳日志"文件已**废除**：TUI 模式三条流不能重定向，文件永远只有 0 字节
	// （11-20 实测：一直以为是"日志重定向没生效"，其实是被它杀掉了整个 TUI）。
	// 要查 pi 说了什么，看插件日志（CHATROOM_OUT）与 sessions 里的存档。路径只留着填结构体字段。
	日志名 := filepath.Join(p.日志目录, fmt.Sprintf("起会话-%d.log", time.Now().UnixNano()))
	_ = 日志名

	命令 := exec.Command(程序, 参数...)
	// cwd = 工程根，**不是** sessions 目录。占位存档没有头、读不出 cwd，pi 只能用进程的 cwd；
	// 上一轮这里写成 sessions 目录，配相对 --session 直接把会话甩到了默认目录。
	命令.Dir = p.工程根
	if 命令.Dir == "" && 存档 != "" {
		命令.Dir = filepath.Dir(filepath.Dir(存档)) // 兜底：sessions 的上一级
	}
	// ★★TUI 能不能用，就看下面这两件事，都是旧项目踩出来的（11-18 定稿，11-20 我们重踩一遍）：
	//
	// ① 创建新控制台，**绝不叠加** CREATE_NO_WINDOW／HideWindow —— 那等于把刚开出来的窗口再藏回去。
	// ② 三条标准流**一概不接**（stdin/stdout/stderr 全留 nil）。pi 的 cli.md 写明：stdin/stdout 只要
	//    被重定向，即使不带 --mode 也会退化成 print 模式 —— 窗口里只剩滚动文本、没有可操作 TUI，
	//    跑完直接 exit status 1。我们 11-20 那个"起会话 存活 9.1 秒（exit status 1）"就是这么来的：
	//    当时这里接了 日志句柄，看着像"日志没写进去"，其实是整个 TUI 没了。
	//    注意 nil 与匿名管道是两回事：管道还会被 ANSI 洪水写死（§4.2），文件重定向会杀 TUI，
	//    所以 visible 这条路唯一正确的做法就是什么都不接，日志交给插件自己落（CHATROOM_OUT）。
	命令.SysProcAttr = 窗口创建参数(p.默认可见) // visible→新控制台；否则→完全藏起来（两者绝不叠加）
	// ★拉起前把本次地址刷进插件区（服务器参数.txt），让插件区永远等于「最后一次起 Pi 的那个服务端」：
	//   下面那个 CHATROOM_URL 只管这一个子进程，文件管下一个**手工起的** pi。正式版与测试版同机
	//   共用插件目录，谁后起 Pi 就是谁的端口，两边拉起的 pi 各自带各自的环境变量，不串台。
	//   细节与为什么不重新读一遍配置，见 插件地址.go；刷失败在里面自己吞成一条警告。
	刷新插件地址(p.服务地址)
	命令.Env = append(os.Environ(), 起会话环境变量(p)...)

	// ★一行报清这一枪怎么开的（老板 2026-11-27 令：真因就在这段）。只留能定位问题的三件事：
	// 建窗口标志（11-27 那次就是靠它钓出 CREATE_NO_WINDOW 生不出 node）、标准流有没有被接、壳的 cwd。
	打启动现场(命令, p)

	起时 := time.Now()
	if 错误 := 命令.Start(); 错误 != nil {
		return nil, fmt.Errorf("Start 失败：%w", 错误)
	}
	// ★单独落一个文件（老板 2026-11-27 令）：这一枪的真实命令行写进 <运行根>\tmp\启动命令.txt，
	//   追加、不抖日志。出问题直接开这个文件看，不用在刷屏的运行日志里捣。
	记启动命令(命令, p, 界面, 命令.Process.Pid)

	if p.默认可见 {
		日志f("起会话 visible：不摊真身（摊了就没 TUI），壳pid=%d 只是 cmd 壳的号；托管表的 pid 等插件上报身份时回填真身", 命令.Process.Pid)
	}

	出 := &起的进程{
		壳Pid:   命令.Process.Pid,
		真身:     真身,
		// ★走 bat 就是交棒：老板钦定的 启动Pi.bat 里是 `start cmd /c pi.cmd`，不带 /wait，
		//   bat 一定在几秒内跑完，外面这层 cmd 跟着以退出码 0 结束。以前 盯启动 只看存活够不够 8 秒，
		//   于是每条都报「秒退：只活了 3.3 秒」并把托管置启动失败 —— pi 其实好端端开着（2026-11-27 实测：
		//   插件已加载、node 已起来，界面却说启动失败）。判活这件事交给插件上报与在线锁，不拿壳的命当凭据。
		交棒: strings.Contains(界面, "走启动Pi.bat") || strings.Contains(界面, "直连pi.cmd"),
		命令行:    程序 + " " + strings.Join(参数, " "),
		命令:     命令,
		会话文件全名: p.会话文件全名,
		日志文件:   日志名,
	}
	日志f("起会话 界面=%s 壳pid=%d 真身=%v 存档=%s 日志=%s", 界面, 出.壳Pid, 出.真身, 存档说(p.会话文件全名), 日志名)
	日志f("  命令行：%s", 出.命令行)
	_ = 起时
	return 出, nil
}

// 启动脚本命令行 启动智能体 那一枪的全部命令行：cmd.exe /d /c "<运行根>\启动Pi.bat"，一个参数都不多。
// ★老板 2026-11-29 定版：这个按钮只有一个功能，等价于人工双击那个 bat——
//   不套 start、不带 /wait、不带任何 pi 参数（bat 里那三行自己会把 pi 零参数起起来）。
//   抽成纯函数就是为了能被测试钉住：这一串一旦多长出什么，就是有人往「只有一个功能」里塞东西了。
func 启动脚本命令行(脚本 string) (string, []string) {
	return "cmd.exe", []string{"/d", "/c", 脚本}
}

// 起启动脚本进程 启动智能体 唯一的动作：把 <运行根>\启动Pi.bat 跑起来，Start 成功就返回。
//
// 与 起会话进程 的区别就是"其余操作一概不做"：不钉会话文件、不注入任何环境变量
// （会话目录 bat 自己 set 成 %~dp0sessions，服务地址由调用方 启动智能体 提前刷进 服务器参数.txt）、
// 不摊真身、不接标准流、不进进程表、不盯启动、不追命。★它那个 pid 是 cmd 壳的号，交棒后几秒就没了，
// 所以不拿它做任何"这就是那个智能体"的记账。数据入库全在插件那条上报链上（托管上报 → 会话文件入库），
// 服务端这一路一个字都不写。
func 起启动脚本进程() (*起的进程, error) {
	排队拉起() // 机器级串行：两个 pi 前后脚启动会撞 trust.json 那把全局锁（见 拉起闸门.go）
	锚, 错误 := 取会话锚点()
	if 错误 != nil {
		return nil, fmt.Errorf("取会话锚点：%w", 错误)
	}
	if 错误 := os.MkdirAll(锚.会话目录, 0o755); 错误 != nil {
		return nil, fmt.Errorf("建会话目录 %s：%w", 锚.会话目录, 错误)
	}
	// 三行脚本按内置版对齐（一致就空跑，不动文件），运行根没有就直接生成——
	// 这一枪只认这个文件，没有它就没有"跟人工双击一模一样"这件事。
	路径, 错误 := 生成启动脚本(锚.工程根)
	if 错误 != nil {
		return nil, fmt.Errorf("生成 %s：%w", 启动脚本文件名, 错误)
	}
	// ★插件地址不在这里刷：调用方 启动智能体 已在本函数**之前**把 ip:端口 落进 服务器参数.txt，
	// 那儿才能把刷失败的警告归到同一个来源上。一个动作在两处各写一遍，迟早漂开。

	程序, 参数 := 启动脚本命令行(路径)
	命令 := exec.Command(程序, 参数...)
	命令.Dir = 锚.工程根
	// ★这条路什么都不注入（见 插件地址.go：它对服务端唯一的认知通道就是 服务器参数.txt），
	//   所以更不能让父进程的环境原样漏下去。服务端只要是从某个 pi 会话里派生出来的——开发时
	//   太常见：在 Pi 会话里跑脚本起开发服——它身上就带着 CHATROOM_URL、CHATROOM_SESSION_FILE、
	//   CHATROOM_ONLINE_DIR 这些**别人家的**值；插件那侧环境变量优先级最高，一把盖掉
	//   服务器参数.txt。实测 2026-12-13 13:33：文件明明写 127.0.0.1:38411，「＋」起的 pi 却注册到
	//   127.0.0.1:38410（生产），开发服等 30 秒超时关窗，人只看到「进程起了但永远不在线」。
	命令.Env = 剥外来环境(os.Environ())
	命令.SysProcAttr = 窗口创建参数(true) // 新控制台，与 visible 那条同一套；绝不叠 CREATE_NO_WINDOW
	// 三条标准流一概不接（接了 pi 就退化成 print 模式，见 该摊真身 那一大段）。
	打启动现场(命令, 起会话参数{工程根: 锚.工程根, 标题: "智能体", 默认可见: true})
	if 错误 := 命令.Start(); 错误 != nil {
		return nil, fmt.Errorf("Start 失败：%w", 错误)
	}
	记启动命令(命令, 起会话参数{工程根: 锚.工程根, 标题: "智能体"}, "走启动Pi.bat（启动智能体，其余操作一概不做）", 命令.Process.Pid)
	// ★只管回收壳的句柄：不等它、不判它活没活、不写任何表。壳几秒内以 0 退出是交棒，不是失败。
	go func() { _ = 命令.Wait() }()
	起 := &起的进程{
		壳Pid: 命令.Process.Pid,
		交棒:  true,
		命令行: 程序 + " " + strings.Join(参数, " "),
	}
	日志f("启动智能体 只把脚本跑起来 壳pid=%d：%s（这个壳几秒后就没了，不代表智能体在不在）", 起.壳Pid, 路径)
	日志f("  命令行：%s", 起.命令行)
	return 起, nil
}

// 盯启动 后台跑：3 秒打子树自证，Wait 到结束后按 8 秒阈值判秒退，原因落到日志（字段已删，界面不读它）。
// 调用方 `go 盯启动(录.会话ID, 起)` 即可，不阻塞 HTTP。
func 盯启动(会话ID int, 起 *起的进程) {
	go func() {
		起时 := time.Now()
		time.Sleep(子树自证延时)
		if 树 := 查进程树(起.壳Pid); len(树) == 0 {
			if 起.交棒 {
				日志f("起会话 壳pid=%d 交棒路：三秒后查不到子进程属正常（pi 由 bat 的 start 直接挂控制台，不是壳的孩子），不按故障报", 起.壳Pid)
			} else {
				警告f("起会话 壳pid=%d 三秒后查不到子进程——没真开成真终端或已退；查插件日志（CHATROOM_OUT 没设时就在插件目录）与存档 %s", 起.壳Pid, 存档说(起.会话文件全名))
			}
		} else {
			日志f("起会话 壳pid=%d 子树（%d 项，格式 pid←父 名 命令行）：%s", 起.壳Pid, len(树), strings.Join(树, " | "))
		}

		// ★回溯拉起的 pi 真身 pid。为什么能拿到：bat 里 start 起的进程，Win32_Process 记的
		// ParentProcessId 就是我们那个壳，而且实测（2026-11-27）**壳死了之后这个号照样查得到后代**，
		// 所以不用改 bat（那三行老板钦定的保持原样）、不用 Job Object、不用接 stdio。
		// 为什么要拿：用户多了各起各的会话，启动侧先把 pid 记进托管表，插件上报时一比就知道
		// 认领它的到底是不是我们拉起的那一个，而不是“报对档名就算我的”。
		for 试 := 1; 试 <= 2 && 起.真身Pid == 0; 试++ {
			起.真身Pid = 找真身(起.壳Pid)
			if 起.真身Pid == 0 && 试 < 2 {
				time.Sleep(1 * time.Second) // 第一次没查到：pi 还在起，隔一秒再看一跟
			}
		}
		if 起.真身Pid > 0 {
			// ★会话ID<=0 是点「+」只起进程那一路：服务端没建档，不能拿 0 去 按会话ID取——
			//   那会碰上无档区里某条同样 会话ID=0 的行，把别人的 pid 按上去，杀进程就杀错了。
			if 会话ID > 0 && 设托管进程ID(会话ID, 起.真身Pid) {
				日志f("起会话 会话#%d 拉起侧记下真身 pid=%d（壳pid=%d）—— 插件上报身份时拿它对归属", 会话ID, 起.真身Pid, 起.壳Pid)
			} else if 会话ID > 0 {
				日志f("起会话 壳pid=%d 回溯到真身 pid=%d，但托管表里还没这条会话（插件上报比自证还快？），先记在进程表上", 起.壳Pid, 起.真身Pid)
			} else {
				日志f("起会话 壳pid=%d 拉起侧记下真身 pid=%d（未建档，不回填托管表，等它自己上报）", 起.壳Pid, 起.真身Pid)
			}
		} else if 起.交棒 {
			警告f("起会话 壳pid=%d 回溯不到 node 真身 pid —— 归属只能退回拿钉的那份会话档当凭据", 起.壳Pid)
		}

		错误 := 起.命令.Wait()
		存活 := time.Since(起时)
		// ★先认交棒：壳以退出码 0 结束就是 bat 把 pi 交出去了，不能拿它的存活时长当会话死活。
		//   真失败（路径错、pi 找不到、被拒启动）走的是非零退出，仍然落到下面的秒退判定。
		if 起.交棒 && 错误 == nil {
			日志f("起会话 壳pid=%d 已交棒：%s 里 start 起的 pi 归控制台管，壳活 %.1f 秒、退出码 0 属正常；判活看插件上报与在线锁", 起.壳Pid, 启动脚本文件名, 存活.Seconds())
			// ★交棒之后不能就此撒手（老板 2026-11-27 令）：以前这里直接 return，pi 是死是活、
			//   什么时候没的，日志里一个字都没有，只能靠托管表的判活反推。现在接着盯 node 的命。
			追真身(会话ID, 起.壳Pid, 起.真身Pid)
			return
		}
		if 错误 != nil && 存活 >= 秒退窗口 {
			日志f("起会话 壳pid=%d 正常结束，存活 %.1f 秒（%v）", 起.壳Pid, 存活.Seconds(), 错误)
			return
		}
		if 存活 < 秒退窗口 {
			原因 := fmt.Sprintf("秒退：只活了 %.1f 秒（阈值 %v），查存档路径/插件入口/模型端点", 存活.Seconds(), 秒退窗口)
			警告f("起会话 壳pid=%d %s", 起.壳Pid, 原因)
			托管置启动失败(会话ID, 原因) // f 字段，界面能显示"起进程失败：xxx"
			return
		}
		日志f("起会话 壳pid=%d 结束，存活 %.1f 秒", 起.壳Pid, 存活.Seconds())
	}()
}

// 收摊 用 taskkill /T /F 连壳带子孙一锅端（§4.2.2：这是主手段，不是备胎）。
// ★绝不用 Get-Process/taskkill 按**进程名**杀——两个项目的 exe 同名，会连你的生产服务一起杀（§1.5.1b）。
func 收摊(壳Pid int) error {
	if 壳Pid <= 0 {
		return fmt.Errorf("非法壳 pid %d", 壳Pid)
	}
	出, 错误 := exec.Command("taskkill", "/PID", fmt.Sprint(壳Pid), "/T", "/F").CombinedOutput()
	if 错误 != nil {
		return fmt.Errorf("taskkill /PID %d /T /F 失败：%w（%s）", 壳Pid, 错误, strings.TrimSpace(string(出)))
	}
	日志f("收摊 壳pid=%d 已收（%s）", 壳Pid, strings.TrimSpace(string(出)))
	return nil
}

// 找真身 顺着 壳Pid 往下最多两层，摸出我们亲手拉起的那个 node.exe 的 pid（摸不到返回 0）。
//
// 走 启动Pi.bat 这条路拿不到真身号是结构性的：pi 由 bat 里的 start 另开控制台，不是我们的子进程，
// exec 手里只有壳的号。但 Win32_Process 的 ParentProcessId 是“创建者”的号，父进程死了这个字段还在，
// 所以一层壳→一层 cmd→node 足够回溯到。实测记录：壳 pid=11976 已 Wait 结束之后，
// ParentProcessId=11976 仍查得到 cmd(19284)，它的孩子里就是 node(18596)。
// 只找 node.exe：conhost 是控制台宿主，不是我们要认的那个进程。
// ★PowerShell 的 -Command 拿不到尾随参数（实测 $args[0] 为空），所以 壳Pid 直接嵌进命令串——
//   它是整数，没得注。带上 4 秒超时：powershell 卡住不能把整条 盯启动 协程拖死。
func 找真身(壳Pid int) int {
	if 壳Pid <= 0 {
		return 0
	}
	上下文, 取消 := context.WithTimeout(context.Background(), 4*time.Second)
	defer 取消()
	查 := "$c=@(Get-CimInstance Win32_Process -Filter 'ParentProcessId=" + strconv.Itoa(壳Pid) + "'); " +
		"$g=@($c | ForEach-Object { @(Get-CimInstance Win32_Process -Filter ('ParentProcessId='+$_.ProcessId)) }); " +
		"(@($c+$g) | Where-Object { $_.Name -eq 'node.exe' } | Select-Object -First 1).ProcessId"
	出, 错误 := exec.CommandContext(上下文, "powershell", "-NoProfile", "-Command", 查).CombinedOutput()
	if 错误 != nil {
		警告f("找真身 壳pid=%d powershell 查询失败：%v（%s）", 壳Pid, 错误, 截(strings.TrimSpace(string(出)), 120))
		return 0
	}
	真身, 错误 := strconv.Atoi(strings.TrimSpace(string(出)))
	if 错误 != nil || 真身 <= 0 {
		return 0 // 查不到是正常分支（输出就是空），不当错误报
	}
	return 真身
}

// 记启动命令 把这一次起 Pi 的真实命令行单独追写进 <运行根>\tmp\启动命令.txt。
// 写的是 exec 真正交给 CreateProcess 的那一串（含引号规则），不是示意图：里面还有 cwd、
// 建窗标志（11-27 那次 Pi 起不来就坏在这里）、三条标准流、bat 的原文与四个注入变量。
func 记启动命令(命令 *exec.Cmd, p 起会话参数, 界面 string, 壳Pid int) {
	路 := filepath.Join(p.工程根, "tmp", "启动命令.txt")
	文件, 错误 := os.OpenFile(路, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if 错误 != nil {
		警告f("记启动命令 写 %s 失败：%v", 路, 错误)
		return
	}
	defer 文件.Close()

	var 旗 uint32
	if 命令.SysProcAttr != nil {
		旗 = 命令.SysProcAttr.CreationFlags
	}
	名 := fmt.Sprintf("0x%08X", 旗)
	switch {
	case 旗&创建新控制台 != 0:
		名 += " CREATE_NEW_CONSOLE"
	case 旗&创建无窗口 != 0:
		名 += " CREATE_NO_WINDOW（TUI 壳拿到它，bat 里的 start 生不出 node）"
	}

	脚本 := filepath.Join(p.工程根, 启动脚本文件名)
	原, _ := os.ReadFile(脚本)

	一 := strings.Builder{}
	一.WriteString("===== " + time.Now().Format("2006-01-02 15:04:05") + " 会话档=" + p.会话文件全名 + " 界面=" + 界面 + "\n")
	一.WriteString("命令行    ：" + Windows命令行(命令.Args) + "\n")
	一.WriteString("argv 逐格  ：" + strings.Join(命令.Args, " ⎵ ") + "\n")
	一.WriteString("cwd       ：" + 命令.Dir + "\n")
	一.WriteString("建窗标志  ：" + 名 + "\n")
	一.WriteString(fmt.Sprintf("标准流    ：stdin=%v stdout=%v stderr=%v\n",
		命令.Stdin != nil, 命令.Stdout != nil, 命令.Stderr != nil))
	一.WriteString(fmt.Sprintf("壳 pid    ：%d\n", 壳Pid))
	一.WriteString("脚本      ：" + 脚本 + fmt.Sprintf(" （%d 字节）\n", len(原)))
	if len(原) > 0 {
		一.WriteString("脚本内容  ：\n" + strings.TrimRight(string(原), "\r\n") + "\n")
	}
	一.WriteString("注入变量  ：\n")
	for _, 条 := range 取注入变量(命令.Env) {
		一.WriteString("  " + 条 + "\n")
	}
	// ★取证三件（2026-11-27 查「Pi 起不来」加）：人手点同一个 bat 能起、服务端起不来，
	//   argv／cwd／建窗标志都比对过了，剩下唯一没排掉的就是这一枪继承下去的那份 env。
	//   PATH 逐段列出来是为了能一眼看出缺不缺 nodejs／npm；两个 LookPath 直接存下命中了哪个文件，
	//   因为 解析真身 早就 LookPath 过一轮、却没留下命中的是哪个——“没报错”不等于“命中了对的那个”。
	一.WriteString("env 条数  ：" + strconv.Itoa(len(命令.Env)) + "\n")
	一.WriteString("PATH 逐段 ：\n")
	for _, 段 := range filepath.SplitList(从env取(命令.Env, "PATH")) {
		一.WriteString("  " + 段 + "\n")
	}
	for _, 名 := range []string{"pi.cmd", "node", "cmd.exe"} {
		中, 错误 := exec.LookPath(名)
		if 错误 != nil {
			一.WriteString("LookPath " + 名 + "：没找到（" + 错误.Error() + "）\n")
			continue
		}
		一.WriteString("LookPath " + 名 + "：" + 中 + "\n")
	}
	一.WriteString("PATHEXT   ：" + 从env取(命令.Env, "PATHEXT") + "  COMSPEC：" + 从env取(命令.Env, "COMSPEC") + "\n")
	一.WriteString("USERPROFILE：" + 从env取(命令.Env, "USERPROFILE") + "  SystemRoot：" + 从env取(命令.Env, "SYSTEMROOT") + "\n")
	一.WriteString("\n")
	文件.WriteString(一.String())
}

// 从env取 按不区分大小写取一个变量值（Windows 的 env 键本来就是 Path 这种驼峰写法）。
func 从env取(env []string, 键 string) string {
	标 := strings.ToUpper(键)
	for _, 条 := range env {
		if 号 := strings.Index(条, "="); 号 > 0 && strings.ToUpper(条[:号]) == 标 {
			return 条[号+1:]
		}
	}
	return "（没有）"
}

// 起会话环境变量 交出这一枪要往 pi 身上按的那几枚变量（调用方接在 os.Environ() 后面）。
//
// ★单独成函数就为了能被测住：pi 命令行是零参数定版（§4.1），这些名字就是服务端与插件之间
//   唯一的配置通道，少一枚的报错长得像「插件没装」，最难查。漏 PI_CODING_AGENT_SESSION_DIR
//   更阴——会话照样起得来、界面照样在线，只是档悄悄落回 ~/.pi/agent/sessions 那个 cwd 桶，
//   我们钉在运行根下的那份永远 0 字节（存档打不开、切会话时挑不到真档）。
func 起会话环境变量(p 起会话参数) []string {
	return []string{
		"CHATROOM_URL="+p.服务地址,
		"CHATROOM_SESSION_FILE="+p.会话文件全名,
		// ★会话根显式钉进运行根：不给它，pi 就走 getDefaultSessionDirPath(cwd) 把档落到
		//   ~/.pi/agent/sessions/--<cwd 转义>--/ 里（实测 2026-11-28：托管起来的会话全在 C 盘）。
		//   已装 1.7.0 确实读它——dist/config.js 定义 ENV_SESSION_DIR，main 里
		//   `sessionDir = --session-dir ?? 本变量 ?? settings.sessionDir` → SessionManager.create(cwd, sessionDir)，
		//   一路到底。所以不必给命令行加参数。与 <exe>\启动Pi.bat 第二行同源：手工起走 bat，
		//   托管起走这一行，两边落点必然重合（会话目录 配置项就是 bat 里那个 sessions）。
		"PI_CODING_AGENT_SESSION_DIR="+p.会话目录,
		// 窗口标题走环境不走命令行：命令行里一旦出现引号就被 Go 按 argv 规则转义，cmd 那边会解析坏。
		"CHATROOM_TITLE="+p.标题,
		// 在线锁目录：插件 openSync 后不关，进程一死 Windows 自动释放 → 服务端据此判活。
		// ★与 取会话锚点 里 设在线锁目录 同一个算法，两边漂不开就判不了活。
		"CHATROOM_ONLINE_DIR="+filepath.Join(p.工程根, "tmp", "在线锁"),
	}
}

// 剥外来环境 把「我们这套通道」的环境变量整个摘掉，其余原样保留（顺序不动）。
// 只用于 启动智能体 那条不注入的路：不给它值，也别让别人家的值冒充成给它值。
// 名单与 起会话环境变量／插件 那两侧同源：CHATROOM_* 是服务端↔插件的通道，
// PI_CODING_AGENT_SESSION_DIR 是 pi 认会话根的通道（带着它，会话档会悄悄落到别的运行根下）。
func 剥外来环境(env []string) []string {
	要剥 := map[string]bool{
		"CHATROOM_URL": true, "CHATROOM_URL_LOCK": true, "CHATROOM_URL_LOCK_PID": true,
		"CHATROOM_SESSION_FILE": true, "CHATROOM_ONLINE_DIR": true, "CHATROOM_TITLE": true,
		"CHATROOM_PI_ID_SEED": true, "PI_CODING_AGENT_SESSION_DIR": true,
	}
	出 := make([]string, 0, len(env))
	for _, 条 := range env {
		号 := strings.Index(条, "=")
		if 号 > 0 && 要剥[条[:号]] {
			continue
		}
		出 = append(出, 条)
	}
	return 出
}

// 取注入变量 只挑我们自己加的那几个（其余是 os.Environ() 继承来的几百字节，摊出来没意义）。
func 取注入变量(env []string) []string {
	要 := map[string]bool{"CHATROOM_URL": true, "CHATROOM_SESSION_FILE": true,
		"CHATROOM_TITLE": true, "CHATROOM_ONLINE_DIR": true, "PI_CODING_AGENT_SESSION_DIR": true}
	出 := []string{}
	for _, 条 := range env {
		if 号 := strings.Index(条, "="); 号 > 0 && 要[条[:号]] {
			出 = append(出, 条)
		}
	}
	return 出
}

// Windows命令行 把 argv 拼成 CreateProcess 实际收到的那一串：Go 的 exec 在 Windows 上只给
// 含空格／引号／制表的格加引号，这里同一套规则拼给人看。
func Windows命令行(格 []string) string {	出 := make([]string, 0, len(格))
	for _, 个 := range 格 {
		if 个 == "" || strings.ContainsAny(个, " \t\"") {
			出 = append(出, "\""+strings.ReplaceAll(个, "\"", "\\\"")+"\"")
		} else {
			出 = append(出, 个)
		}
	}
	return strings.Join(出, " ")
}

// 打启动现场 一行报清这一枪怎么开的：建窗口标志、三条标准流、壳的 cwd。出问题只需要看这一行。
func 打启动现场(命令 *exec.Cmd, p 起会话参数) {
	建窗 := "无"
	if 命令.SysProcAttr != nil {
		switch {
		case 命令.SysProcAttr.CreationFlags&创建新控制台 != 0:
			建窗 = "新控制台"
		case 命令.SysProcAttr.CreationFlags&创建无窗口 != 0:
			建窗 = "**无窗口**"
		}
	}
	接流 := "无"
	if 命令.Stdin != nil || 命令.Stdout != nil || 命令.Stderr != nil {
		接流 = "**已接**（TUI 会退化成 print 模式）"
	}
	日志f("起会话 现场 ▸ 建窗=%s 接管标准流=%s cwd=%s 脚本=%v", 建窗, 接流, 命令.Dir,
		存不存在(filepath.Join(p.工程根, 启动脚本文件名)))
}

// 存不存在 只回一个布尔，给上面那行用：bat 在不在运行根。
func 存不存在(路 string) bool {
	_, 错误 := os.Stat(路)
	return 错误 == nil
}

// 查进程树 两层带真实命令行（壳的子进程 + 孙子），格式「pid←父 名 命令行」。
// 比 查子树 多两样：多摸一层（start 起的 cmd 是孙辈）、把每条命令行摊出来——
// pi 到底带了什么参数、还是零参数，看这行就够了，不用再去猜。
func 查进程树(壳Pid int) []string {
	上下文, 取消 := context.WithTimeout(context.Background(), 6*time.Second)
	defer 取消()
	查 := "$c=@(Get-CimInstance Win32_Process -Filter 'ParentProcessId=" + strconv.Itoa(壳Pid) + "'); " +
		"$g=@($c | ForEach-Object { @(Get-CimInstance Win32_Process -Filter ('ParentProcessId='+$_.ProcessId)) }); " +
		"@($c+$g) | ForEach-Object { $_.ProcessId.ToString()+'<-'+$_.ParentProcessId.ToString()+' '+$_.Name+' '+$_.CommandLine }"
	出, 错误 := exec.CommandContext(上下文, "powershell", "-NoProfile", "-Command", 查).CombinedOutput()
	if 错误 != nil {
		警告f("查进程树 壳pid=%d 查询失败：%v（%s）", 壳Pid, 错误, 截(strings.TrimSpace(string(出)), 120))
		return nil
	}
	结果 := []string{}
	for _, 行 := range strings.Split(strings.TrimSpace(string(出)), "\n") {
		if 行 = strings.TrimSpace(行); 行 != "" {
			结果 = append(结果, 行)
		}
	}
	return 结果
}

// 追真身 交棒之后继续盯 node 的命（老板 2026-11-27 令：Pi 起来又没了，日志里得看得出它什么时候没的）。
// 每 5 秒查一次这个壳的两层后代里有没有 node.exe，只在**状态变化**时打一行，最多盯 60 秒。
// 只读进程表，不碰任何进程。
func 追真身(会话ID, 壳Pid, 已知 int) {
	最后 := 已知
	for 次 := 1; 次 <= 12; 次++ {
		time.Sleep(5 * time.Second)
		现 := 找真身(壳Pid)
		if 现 > 0 {
			最后 = 现
			if 现 != 已知 || 次 == 1 {
				日志f("起会话 追踪 会话#%d +%ds node 真身 pid=%d 在", 会话ID, 次*5, 现)
			}
			continue
		}
		if 最后 > 0 {
			警告f("起会话 追踪 会话#%d +%ds node 真身 pid=%d **已经不在了**（最后一次在 +%ds）—— 这就是 Pi 起不来的现场，去比对插件日志与 %s",
				会话ID, 次*5, 最后, (次-1)*5, 启动脚本文件名)
		} else {
			日志f("起会话 追踪 会话#%d +%ds 至今没出现过 node 真身（壳pid=%d）—— bat 那一层就没把 pi 交出去", 会话ID, 次*5, 壳Pid)
		}
		return
	}
	if 最后 > 0 {
		日志f("起会话 追踪 会话#%d 盯满 60 秒，node 真身 pid=%d 仍在", 会话ID, 最后)
	}
}

// 查子树 自证 start 真套出了 cmd→cmd→node，而不是凭空多出个 node（那就是没开成真终端）。
func 查子树(壳Pid int) []string {
	出, 错误 := exec.Command("powershell", "-NoProfile", "-Command",
		fmt.Sprintf("Get-CimInstance Win32_Process -Filter 'ParentProcessId=%d' | ForEach-Object { $_.ProcessId.ToString() + ' ' + $_.Name }", 壳Pid)).
		CombinedOutput()
	if 错误 != nil {
		return nil
	}
	结果 := []string{}
	for _, 行 := range strings.Split(strings.TrimSpace(string(出)), "\n") {
		if 行 = strings.TrimSpace(行); 行 != "" {
			结果 = append(结果, 行)
		}
	}
	return 结果
}
