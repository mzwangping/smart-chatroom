// 会话启动 的测试。
//
// 前四个是纯函数与落盘行为，随时可跑；最后一个是**手工真起**（会弹出一个 pi 窗口），
// 只有设了环境变量 CHATROOM_MANUAL=1 才跑（★名字必须 ASCII：bash 的变量名吃不下中文，
// 这是 §1.5.1 第 18 轮就定下的规矩，我这轮又违反了一次）：
//
//	set CHATROOM_MANUAL=1 && go test -run Test真起会话 -v -timeout 180s
//
// 产物一律落 ..\tmp\启动测试\，不碰 bin（§1.5.1c-1 三级落点）。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func 测试根(t *testing.T) string {
	t.Helper()
	根 := filepath.Join("..", "tmp", "启动测试")
	if 错误 := os.MkdirAll(根, 0o755); 错误 != nil {
		t.Fatalf("建测试根失败：%v", 错误)
	}
	日志初始化(filepath.Join(根, "logs"))
	return 根
}

// ── 测试专用沙盒：一律落在项目 tmp\启动测试\ 下 ──
//
// ★为什么不直接用 t.TempDir()：它落在 %GOTMPDIR%，裸跑 go test（不设那个环境变量）就会写到
//
//	C:\Users\…\AppData\Local\Temp 去。老板 2026-11-20 钉死：除 pi 外，本项目一切写文件不得超出
//	项目范围（编译环境说明也钉了同一条：编译中间产物一律进项目 tmp）。钉在项目 tmp 还有个红利：
//	跟运行根天然同根，路径闸门（路径.go）测到的就是真机上那条分支。
var (
	沙盒计数  = map[string]int{}
	沙盒计数锁 sync.Mutex
)

// 测试绝对根 把 测试根 的相对路径（..\tmp\启动测试）转成绝对。
// ★必须绝对：设测试运行根 拿它当 exe 根算 filepath.Rel，塞个相对串进去整条路径判定全歪。
// 测试进程的 cwd 钉在 服务端\ 不会变，所以这里用 filepath.Abs 是安全的；
// 生产代码依旧禁用 Abs（服务模式的 cwd 是 C:\Windows\System32，见 路径.go）。
func 测试绝对根(t *testing.T) string {
	t.Helper()
	绝对, 错误 := filepath.Abs(测试根(t))
	if 错误 != nil {
		t.Fatalf("测试根转绝对失败：%v", 错误)
	}
	return 绝对
}

// 测试沙盒 每调一次给一个项目内的唯一空目录，顶替 t.TempDir()。
func 测试沙盒(t *testing.T) string {
	t.Helper()
	沙盒计数锁.Lock()
	沙盒计数[t.Name()]++
	序号 := 沙盒计数[t.Name()]
	沙盒计数锁.Unlock()
	目录 := filepath.Join(测试绝对根(t), "沙盒", t.Name(), fmt.Sprintf("c%d", 序号))
	// ★每调一次先清空：沙盒落在项目 tmp 里是永久性的（不像 t.TempDir 会自清），而 沙盒计数
	//   是进程内的，每次 go test 都从 c1 重开 → 不清就会读到上一轮留下的状态。实发过：
	//   Test配置指定机器名生效并覆盖 读到上轮写好的 机器标识.txt，"随机原值"根本不是随机，
	//   看着像机器段逻辑坏了，其实是测试自己没复位。
	if 错误 := os.RemoveAll(目录); 错误 != nil {
		t.Fatalf("清测试沙盒失败：%v", 错误)
	}
	if 错误 := os.MkdirAll(目录, 0o755); 错误 != nil {
		t.Fatalf("建测试沙盒失败：%v", 错误)
	}
	return 目录
}

var (
	稳定根已清  = map[string]bool{}
	稳定根已清锁 sync.Mutex
)

// 测试稳定根 把运行根钉到本测试固定一个目录（同测试内多次取到同一个）并返回它。
// 测完不主动删：留在项目 tmp 里跟着项目一起清；误删会连带干掉上一个测试的档。
func 测试稳定根(t *testing.T) string {
	t.Helper()
	目录 := filepath.Join(测试绝对根(t), "沙盒", t.Name(), "稳")
	// 同一个测试内会反复取到同一个目录，所以只能首轮清一次，不然会把前面刚造好的档删掉。
	稳定根已清锁.Lock()
	首轮 := !稳定根已清[t.Name()]
	if 首轮 {
		稳定根已清[t.Name()] = true
	}
	稳定根已清锁.Unlock()
	if 首轮 {
		if 错误 := os.RemoveAll(目录); 错误 != nil {
			t.Fatalf("清测试稳定根失败：%v", 错误)
		}
	}
	if 错误 := os.MkdirAll(目录, 0o755); 错误 != nil {
		t.Fatalf("建测试稳定根失败：%v", 错误)
	}
	设测试运行根(目录)
	return 目录
}

// 表内档 把测试递出去的绝对存档路径换算成“内存表与 目录树.内容 里应有的形态”，用于断言。
// 新契约（路径.go 规则 A）：入库与内存表一律相对运行根，绝对形态只在起进程那一刻出现。
// 断言一律过这道换算，免得到处手写 TrimPrefix 把规则抄歪。
func 表内档(t *testing.T, 路径 string) string {
	t.Helper()
	相对, 错误 := 归一存档路径(路径)
	if 错误 != nil {
		t.Fatalf("换算表内形态失败：%v", 错误)
	}
	return 相对
}

// 测试档 造一条“落在运行根内”的存档路径给测试用。
// 原来这里写死 测试档(t, "a.jsonl") 一类假路径：不写文件、谈不上外泄，但会被闸门全判越界，
// 等于测试跑在一条真机上不会走的分支上。改成从运行根拼，闸门与接管规则才是被真验。
func 测试档(t *testing.T, 名 string) string {
	t.Helper()
	return filepath.Join(测试稳定根(t), 名)
}

func Test清洗标题(t *testing.T) {
	用例 := []struct{ 入, 出, 说 string }{
		{"会话甲", "会话甲 ", "不含空格必须补一个，否则 Go 不加引号、start 会把它当成要运行的程序"},
		{`探针 "a\b"`, "探针 ab", "引号和反斜杠会撕裂命令行，必须删"},
		{"a\tb", "a b", "制表符换成空格"},
		{"", "会话 ", "空标题兜底，绝不允许交出空标题"},
		{"会话 甲", "会话 甲", "本来就含空格就不动"},
	}
	for _, 用 := range 用例 {
		if 得 := 清洗标题(用.入); 得 != 用.出 {
			t.Errorf("%s：清洗标题(%q) = %q，期望 %q", 用.说, 用.入, 得, 用.出)
		}
	}
}

func Test拼命令行_可见开真控制台(t *testing.T) {
	_, 参数, 界面 := 拼命令行(起会话参数{
		会话目录: `C:\x\sessions`, 会话文件全名: `C:\x\sessions\a.jsonl`,
		插件入口: `C:\proj\index.js`, 服务地址: "http://127.0.0.1:38411",
		皮路径: `<npm 全局根>\pi.cmd`, 标题: "会话 甲", 默认可见: true,
	})
	// 本例没给 工程根 → 找不到 启动Pi.bat，走的正是退回直连那条；界面文案只认前缀，
	// 后半句（走 bat / 退回直连）归下面两个专项断，别在这里拿全等卡住降级路径。
	if !strings.HasPrefix(界面, "TUI 真控制台") {
		t.Fatalf("界面 = %q", 界面)
	}
	一行 := strings.Join(参数, " ")
	// 没有 启动Pi.bat 时走直连：目标交给 cmd /c，所以不走文件关联、不招 cmd /K 跟班黑窗。
	// 标题不再出现在命令行：start 只认引号串当标题，而引号会让 start 罢工（见 start裸写安全）。
	for _, 必含 := range []string{"/d", "/c", "start", "cmd /c ", `<npm 全局根>\pi.cmd`} {
		if !strings.Contains(一行, 必含) {
			t.Errorf("缺 %q\n实际：%s", 必含, 一行)
		}
	}
	// ★老板 2026-11-27 亲测定版：/wait **必须省去**，推翻 11-21「没 /wait 挂不住」那条旧结论。
	// 它一回来，外层 cmd 就一路挂到 pi 退出：壳比真身长寿 →「进程已死」永远判不出来（真身.go ②），
	// 而 start /wait cmd /c <bat> 实测每次都「三秒后查不到子进程 + 秒退 3.2 秒」（#88 #89 #92）。
	// 会话在不在由 pi_event.node 命名事件／文件锁判（判活.go），不由 cmd 壳等不等判。
	if strings.Contains(一行, "/wait") {
		t.Errorf("★命令行里不许出现 /wait：%s", 一行)
	}
	// ★老板 2026-11-21 定版：点「+」就是把 pi 起来，**pi 后面不带任何参数**。
	// 下面这几样全是原先塞给 pi 的，谁再回来谁就是动了 拼命令行／pi参数。
	for _, 必不含 := range []string{"-ne", "-e ", "--session", "--session-dir", "--model", "--mode"} {
		if strings.Contains(一行, 必不含) {
			t.Errorf("★pi 不该带 %q（点「+」只起进程）：%s", 必不含, 一行)
		}
	}
	if strings.Contains(一行, "room") || strings.Contains(一行, "PIWC") {
		t.Errorf("★出现主题参数，违反 §5.2.5 红线：%s", 一行)
	}
	if 参数[2] != "start" || 参数[3] != "cmd" || 参数[4] != "/c" {
		t.Errorf("形状要的是 start cmd /c <目标>（不带 /wait），实际 [%q %q %q]", 参数[2], 参数[3], 参数[4])
	}
	if 参数[len(参数)-1] != `<npm 全局根>\pi.cmd` {
		t.Errorf("pi 本体必须是最后一个——它后面不许再挂任何参数：%s", 一行)
	}
}

func Test拼命令行_不可见走RPC(t *testing.T) {
	_, 参数, 界面 := 拼命令行(起会话参数{
		会话目录: "C:\\x", 插件入口: "C:\\p\\index.js", 默认可见: false, 默认模型: "m1",
	})
	一行 := strings.Join(参数, " ")
	if 界面 != "RPC(流被接管)" {
		t.Fatalf("界面 = %q", 界面)
	}
	if !strings.Contains(一行, "--mode rpc") {
		t.Errorf("无头那条路必须带 --mode rpc（那是这条路成立的前提）：%s", 一行)
	}
	for _, 必不含 := range []string{"-ne", "--session", "--model"} {
		if strings.Contains(一行, 必不含) {
			t.Errorf("★pi 不该带 %q（点「+」只起进程）：%s", 必不含, 一行)
		}
	}
	if strings.Contains(一行, "start") {
		t.Errorf("非可见模式不该用 start：%s", 一行)
	}
}

func Test钉存档(t *testing.T) {
	根 := 测试根(t)
	档 := filepath.Join(根, "sessions", "钉一个.jsonl")
	os.Remove(档)
	if 错误 := 钉存档(档); 错误 != nil {
		t.Fatalf("首次钉档失败：%v", 错误)
	}
	信息, 错误 := os.Stat(档)
	if 错误 != nil || 信息.Size() != 0 {
		t.Fatalf("占位存档应为 0 字节，实际 err=%v size=%v", 错误, 信息)
	}
	if 错误 := 钉存档(档); 错误 != nil {
		t.Errorf("重复钉同一份应当算接管、不报错，实际：%v", 错误)
	}
	if 错误 := 钉存档(""); 错误 == nil {
		t.Error("空路径应当报错")
	}
	os.Remove(档)
}

// Test可见不摊真身 锁住 2026-11-21 那次回归。背景：上一轮上了「优先摊真身」，
// visible 也一律摊，结果每个会话都「秒退：只活了 3.3 秒」——Go 在 Stdin==nil 时把子进程
// stdin 接到 NUL，pi 退化成 print 模式，没有 prompt 就直接 quit。
// 当时 go test 全绿：真起进程的 Test真起会话 默认 skip（要 CHATROOM_MANUAL=1），
// 所以这里加一条不需要起进程的断言，把“visible 走 start 壳”钉住。
func Test可见不摊真身(t *testing.T) {
	if 该摊真身(true) {
		t.Error("visible（TUI）绝不能摊真身：stdin 会被接成 NUL，pi 退化成 print 模式然秒退")
	}
	if !该摊真身(false) {
		t.Error("无头（RPC）应当摊真身：拿得到 pi 自己的 pid，也要接管协议流")
	}
	程序, 参数, 界面 := 拼命令行(起会话参数{
		默认可见:   true,
		标题:     "会话 回归检查",
		插件入口:   `X:\插件\index.js`,
		会话目录:   "sessions",
		会话文件全名: "sessions\\a.jsonl",
	})
	合 := 程序 + " " + strings.Join(参数, " ")
	if !strings.Contains(合, "start") {
		t.Errorf("visible 必须走 cmd /c start 壳（控制台由 start 建），实际：%s", 合)
	}
	if !strings.Contains(界面, "控制台") {
		t.Errorf("界面说明应当写明真控制台，实际：%s", 界面)
	}
	if strings.Contains(合, "--mode rpc") {
		t.Errorf("visible 不该带 --mode rpc（那是无头那条路）：%s", 合)
	}
}

// Test真起会话 手工跑：真起一个 pi 窗口，验 cmd→cmd→node、验收摊后不剩孤儿。
func Test真起会话(t *testing.T) {
	if os.Getenv("CHATROOM_MANUAL") != "1" {
		t.Skip("手工测试：set CHATROOM_MANUAL=1 才跑（会弹 pi 窗口）")
	}
	根 := 测试根(t)
	工程根, _ := filepath.Abs(filepath.Join(根, "..", ".."))
	存档 := filepath.Join(根, "sessions", "手工起一个.jsonl")
	os.Remove(存档) // 从零开始，否则"接管旧档"会让断言失去意义
	起, 错误 := 起会话进程(起会话参数{
		会话目录:   filepath.Join(根, "sessions"),
		会话文件全名: 存档,
		插件入口:   filepath.Join(工程根, "客户端", "Pi", "pi-chatroom", "index.js"),
		服务地址:   "http://127.0.0.1:38412",
		标题:     "会话 手工测试",
		工程根:    工程根,
		默认可见:   true,
		日志目录:   filepath.Join(根, "logs"),
	})
	if 错误 != nil {
		t.Fatalf("起会话失败：%v", 错误)
	}
	t.Cleanup(func() {
		if 错误 := 收摊(起.壳Pid); 错误 != nil {
			t.Errorf("收摊失败：%v", 错误)
		}
		time.Sleep(2 * time.Second)
		if 剩 := 查子树(起.壳Pid); len(剩) > 0 {
			t.Errorf("收摊后仍有子孙残留：%v", 剩)
		}
	})

	time.Sleep(12 * time.Second) // 越过 8 秒秒退阈值
	树 := 查子树(起.壳Pid)
	t.Logf("壳 pid=%d 的子树：%v", 起.壳Pid, 树)
	if len(树) == 0 {
		日志, _ := os.ReadFile(起.日志文件)
		t.Fatalf("12 秒后查不到子进程，八成是秒退。壳日志：%s", 截(string(日志), 800))
	}
	合 := strings.Join(树, " ")
	if !strings.Contains(合, "cmd") {
		t.Errorf("第一层应当还是 cmd（start 的壳），实际：%s", 合)
	}

	// 老板 2026-11-21 定版：点「+」不给 pi 任何参数，**这里就不再要求它写我们钉的那份档**——
	// 命令行里没有 --session 了，存档落哪儿由 pi 自己定。原来那三条断的是「--session 生效没有」，
	// 参数拿掉还照断就是必然误报；硬证据只留上面那条：壳的子树里真的有 cmd、进程活着。
	壳日志, _ := os.ReadFile(起.日志文件)
	t.Logf("壳日志（%d 字节）：%s", len(壳日志), 截(string(壳日志), 300))
}

// Test拼命令行_可见优先走启动bat 钉住「外层只负责把 启动Pi.bat 跑起来」，不再众复套一层 start。
//
// 2026-11-27 老板定：`start /wait cmd /c 启动Pi.bat` 是重复——bat 第三行自己就 `start cmd /c pi.cmd`，
// 外层再 start 一次就是两层 start、两层 cmd；而且 /wait 等的那个壳，正是 bat 里 start 完就退的那一个，
// 等到的永远是「壳秒退」，判活就被牵着误报「秒退／启动失败」。开真控制台是 bat 里那句 start 的活。
// 新契约就三个参数：/d /c <启动Pi.bat>，start 与 /wait 一个字都不许出现。
//
// 旧注释里的坑仍然算数，只是换到 bat 内部去守：.cmd/.bat 的文件关联是 cmd.exe /K "%1"（/K＝跑完不关窗，
// 白送一层跟班黑窗），所以 bat 里开 pi 得给 `cmd /c pi.cmd`，不能光 `start pi.cmd`。
func Test拼命令行_可见优先走启动bat(t *testing.T) {
	// 临时目录要选**不带括号也不带空格**的：GOTMPDIR 在工程内，而工程目录现在叫
	// 智能聊天室(新版)，那种路径下 启动脚本 会正确地判“不能裸写”而退回，测不到走 bat 那一格。
	安全根 := filepath.Join(os.Getenv("LOCALAPPDATA"), "Temp")
	if !start裸写安全(安全根) {
		t.Skipf("本机 LOCALAPPDATA\\Temp 不可用或含括号/空格，测不了走 bat 那一格：%s", 安全根)
	}
	根, 建错误 := os.MkdirTemp(安全根, "pi启动")
	if 建错误 != nil {
		t.Fatal(建错误)
	}
	defer os.RemoveAll(根)
	// ★用 filepath.Join，不要 根 + 分隔符 手拼：t.TempDir() 在 Windows 下会返回混合分隔符
	// （TMPDIR 给的是 /，Go 追加的是 \），手拼保留了 / 而 启动脚本 走 Join 全成 \，比对必红。
	bat := filepath.Join(根, "启动Pi.bat")
	if 错误 := os.WriteFile(bat, []byte("@echo off\r\n"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	程序, 参数, 界面 := 拼命令行(起会话参数{皮路径: `<npm 全局根>\pi.cmd`, 标题: "会话 甲", 工程根: 根, 默认可见: true})
	合 := strings.Join(参数, " ")
	if 程序 != "cmd.exe" {
		t.Errorf("还是得用 cmd.exe 跑 bat，实际 %q", 程序)
	}
	if len(参数) != 3 || 参数[0] != "/d" || 参数[1] != "/c" || 参数[2] != bat {
		t.Fatalf("命令行必须就是 cmd /d /c <启动Pi.bat> 三段，实际 %q", 参数)
	}
	for _, 禁 := range []string{"start", "/wait"} {
		for _, 一 := range 参数 {
			if 一 == 禁 {
				t.Errorf("走 bat 时外层不许再出现 %q（开真控制台是 bat 里那句 start 的活）：%s", 禁, 合)
			}
		}
	}
	for _, 禁 := range []string{"/K ", "-ne", "-e ", "--session", "--model", "--mode"} {
		if strings.Contains(合, 禁) {
			t.Errorf("可见模式不得出现 %q：%s", 禁, 合)
		}
	}
	// ★命令行里绝不能出现引号，也不能出现标题：Go 的 exec 会按 Win32 argv 规则转义内嵌引号，
	// cmd 那边解析坏 → start 什面都开不出来（#88、#89 秒退 3.2 秒的真凶）。标题走 CHATROOM_TITLE。
	if strings.Contains(合, `"`) {
		t.Errorf("参数里不许出现引号（Go 会转义，cmd 解析坏）：%s", 合)
	}
	if strings.Contains(合, "会话") {
		t.Errorf("标题不该进命令行，要走 CHATROOM_TITLE：%s", 合)
	}
	if !strings.Contains(界面, "启动Pi.bat") {
		t.Errorf("界面说明要写明走了 bat，好让日志一眼分得清，实际：%s", 界面)
	}
}

// Test拼命令行_没bat退回直连 钉住降级：开发树没构建、部署漏拷 bat 时，“+”照样按得动，
// 只是多一层跟班黑窗——宁可降级也别让会话起不来。
func Test拼命令行_没bat退回直连(t *testing.T) {
	_, 参数, 界面 := 拼命令行(起会话参数{皮路径: `<npm 全局根>\pi.cmd`, 标题: "会话 甲", 工程根: t.TempDir(), 默认可见: true})
	合 := strings.Join(参数, " ")
	if 参数[len(参数)-1] != `<npm 全局根>\pi.cmd` {
		t.Errorf("没 bat 要退回直连 pi.cmd，实际末位 %q", 参数[len(参数)-1])
	}
	if strings.Contains(合, "/wait") {
		t.Errorf("退回形态也不能带 /wait（老板 11-27 定版必须省去，见 会话启动.go 文件头）：%s", 合)
	}
	if !strings.Contains(界面, "没有启动Pi.bat") {
		t.Errorf("为什么没走 bat 必须写在界面说明里，实际：%s", 界面)
	}
}

// Test拼命令行_括号路径照样走bat 2026-11-27 改了契约：括号不再是拦路虎。
// 以前 start 的目标是**裸写路径**，( ) 会让 cmd 罢工 → 这种运行根下只能退回直连 pi.cmd（2026-11-21 实测）。
// 现在外层不用 start 了，路径由 Go 的 exec 直接交给 CreateProcess（自己加引号），括号、空格都无害。
// ★start裸写安全 现在只管「没 bat 退回直连」那一格——那条还在用 start。
func Test拼命令行_括号路径照样走bat(t *testing.T) {
	安全根 := filepath.Join(os.Getenv("LOCALAPPDATA"), "Temp")
	if !start裸写安全(安全根) {
		t.Skipf("本机临时目录不可用：%s", 安全根)
	}
	底, 错误 := os.MkdirTemp(安全根, "pi括号")
	if 错误 != nil {
		t.Fatal(错误)
	}
	defer os.RemoveAll(底)
	根 := filepath.Join(底, "智能聊天室(新版)")
	if 错误 := os.MkdirAll(根, 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.WriteFile(filepath.Join(根, "启动Pi.bat"), []byte("@echo off\r\n"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	_, 参数, 界面 := 拼命令行(起会话参数{皮路径: `<npm 全局根>\pi.cmd`, 标题: "会话 甲", 工程根: 根, 默认可见: true})
	if 参数[len(参数)-1] != filepath.Join(根, "启动Pi.bat") {
		t.Errorf("带括号也要走 bat（路径由 Go 加引号，不再是 start 裸写），实际末位 %q", 参数[len(参数)-1])
	}
	if strings.Contains(界面, "退回") || strings.Contains(界面, "括号") {
		t.Errorf("不该再因括号退回直连，界面说明却这么写：%s", 界面)
	}
	if !strings.Contains(界面, "启动Pi.bat") {
		t.Errorf("界面说明要写明走了 bat，实际：%s", 界面)
	}
}
