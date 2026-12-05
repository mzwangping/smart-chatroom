// 插件地址的测试。
//
// 盯五件事：
//
//	① 可连地址 —— 「所有网卡」那种写法（0.0.0.0 / [::] / :38410）绝不能原样递给 pi，
//	   那是谁都连不上的地址；写死了具体 IP 的又绝不能被改成回环（多网卡机器上就进不来了）。
//	② 落盘的文件必须就一条地址、一个字都不多，而且形状与插件那边挑地址的算法对得上 ——
//	   插件取「第一条非注释非空行」，这里照抄一遍当对岸（跟 上报_test.go 里那条跨端键名契约
//	   同一手法）：跨语言的两端，一个改了措辞、一个改了取法，编译期谁都不知道，只在运行时静默连错。
//	③ 摸瓜的顺序：显式钉的 > PI_CODING_AGENT_DIR > 当前用户 > 扫用户目录；而且
//	   **光有目录不算，得有 package.json/index.js** —— 空壳目录骗不过去。
//	④ 目录不存在只报错、绝不无中生有建 .pi 那棵树；写完不留 .tmp。
//	⑤ 测试绝不往真机的 pi 插件目录写东西：所有用例都把 USERPROFILE / PI_CODING_AGENT_DIR /
//	   SystemRoot 关进 t.TempDir()，扫盘那根藤也就扫不到真机。真写了就等于测试把真机的
//	   上报地址改成了测试端口，最难查。
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 隔离环境 把一个临时目录伪装成"这台机器"：当前用户、配置根、系统盘全在里面，
// 摸瓜摸不到真机。返回临时根，用例自己往里搭目录。
func 隔离环境(t *testing.T) string {
	t.Helper()
	根 := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("USERPROFILE", filepath.Join(根, "当前用户"))
	t.Setenv("HOMEDRIVE", "")
	t.Setenv("HOMEPATH", "")
	t.Setenv("SystemRoot", filepath.Join(根, "Windows")) // 候选会拿 Dir(SystemRoot)\Users 扫盘，指到这里就扫了个空
	os.MkdirAll(filepath.Join(根, "Windows"), 0o755)
	插件区缓存 = nil
	旧 := 运行配置
	运行配置 = nil
	t.Cleanup(func() {
		运行配置 = 旧
		插件区缓存 = nil
	})
	return 根
}

// 钉插件区 假装配置文件里写了 Pi插件区=……
func 钉插件区(t *testing.T, 值 string) {
	t.Helper()
	根 := filepath.Dir(t.TempDir())
	运行配置 = &配置{值: map[string]string{"Pi插件区": 值}, 路径: filepath.Join(根, 配置文件名)}
}

// 插件挑地址 是 客户端\Pi\pi-ChatAgent\index.js 里 读地址文件 的照抄：
// 跳过 BOM、空行、# 与 ; 开头的注释，取第一条剩下的行，没协议前缀就补 http://。
// ★改了这里必须同步改插件那边，两边一起改才有意义。
func 插件挑地址(t *testing.T, 路径 string) string {
	t.Helper()
	字节, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		t.Fatalf("读不到 %s：%v", 路径, 错误)
	}
	文 := strings.ReplaceAll(string(字节), "\ufeff", "")
	for _, 行 := range strings.Split(文, "\n") {
		条 := strings.TrimSpace(strings.ReplaceAll(行, "\r", ""))
		if 条 == "" || strings.HasPrefix(条, "#") || strings.HasPrefix(条, ";") {
			continue
		}
		if !strings.Contains(条, "://") {
			条 = "http://" + 条
		}
		return 条
	}
	return ""
}

func Test可连地址(t *testing.T) {
	用例 := []struct {
		输入 string
		期望 string
	}{
		{"127.0.0.1:38411", "127.0.0.1:38411"},           // 本机自测（测试端口），原样
		{"192.0.2.10:38410", "192.0.2.10:38410"}, // ★写死的网卡地址不许被改成回环
		{"0.0.0.0:38410", "127.0.0.1:38410"},             // 所有网卡 → 回环
		{":38410", "127.0.0.1:38410"},                    // 同上，连主机名都省了
		{"[::]:38410", "127.0.0.1:38410"},                // IPv6 通配 → 回环（正式服实测就是这个形状）
		{"*:38410", "127.0.0.1:38410"},                   // 有的写法用星号
		{"  0.0.0.0:38411  ", "127.0.0.1:38411"},         // 配置文件里带空格是常事
		{"[::1]:38410", "[::1]:38410"},                   // 明确的 IPv6 回环，方括号得留着
		{"http://0.0.0.0:38410", "http://0.0.0.0:38410"}, // 带前缀的原样退回：先过 去前缀 再进这里
		{"127.0.0.1", "127.0.0.1"},                       // 没写端口：原样交出去，绝不替人编端口
		{"", ""},                                         // 空 → 空
	}
	for _, 用 := range 用例 {
		if 得 := 可连地址(用.输入); 得 != 用.期望 {
			t.Errorf("可连地址(%q) = %q，期望 %q", 用.输入, 得, 用.期望)
		}
	}
}

func Test去前缀(t *testing.T) {
	用例 := []struct {
		输入 string
		期望 string
	}{
		{"http://127.0.0.1:38411", "127.0.0.1:38411"},
		{"https://10.0.0.5:38410", "10.0.0.5:38410"},
		{"192.0.2.10:38410", "192.0.2.10:38410"}, // 没前缀的原样
		{"  http://a:1  ", "a:1"},
		{"\ufeffhttp://127.0.0.1:1", "127.0.0.1:1"}, // 记事本另存过带 BOM，不剔会把首字母喷掉
		{"", ""},
	}
	for _, 用 := range 用例 {
		if 得 := 去前缀(用.输入); 得 != 用.期望 {
			t.Errorf("去前缀(%q) = %q，期望 %q", 用.输入, 得, 用.期望)
		}
	}
}

// Test落盘就一条地址且对得上插件 是这条链的命门：服务端写下去的字节，插件按自己的算法读，
// 读出来的必须是本次地址（补上 http:// 后与 CHATROOM_URL 的形状一致）。
func Test落盘就一条地址且对得上插件(t *testing.T) {
	目录 := t.TempDir()
	路径, 错误 := 写插件地址到目录(目录, "http://0.0.0.0:38410")
	if 错误 != nil {
		t.Fatalf("写失败：%v", 错误)
	}
	if filepath.Base(路径) != 插件地址文件名 {
		t.Fatalf("落盘文件名不对：%s", 路径)
	}

	字节, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		t.Fatalf("读回失败：%v", 错误)
	}
	文 := string(字节)
	if strings.TrimSpace(文) != "127.0.0.1:38410" {
		t.Errorf("文件里出现了多余内容，期望一条地址 127.0.0.1:38410，实际：%q", 文)
	}
	if strings.Count(strings.TrimRight(文, "\n"), "\n") != 0 {
		t.Errorf("文件不止一行（插件只认第一条非注释行，多一行就多一个错读机会）：%q", 文)
	}
	if strings.HasPrefix(文, "\ufeff") {
		t.Error("带上了 BOM —— 配置文件约定 UTF-8 无 BOM")
	}
	if 得 := 插件挑地址(t, 路径); 得 != "http://127.0.0.1:38410" {
		t.Fatalf("插件读出来是 %q，期望 http://127.0.0.1:38410（0.0.0.0 必须折成回环）", 得)
	}
	if 残留, _ := filepath.Glob(filepath.Join(目录, "*.tmp-*")); len(残留) != 0 {
		t.Errorf("目录里留下临时文件：%v", 残留)
	}

	// 再刷一次（模拟测试版 38411 后起）：整份换掉，新旧地址不许并存
	if _, 错误 := 写插件地址到目录(目录, "http://127.0.0.1:38411"); 错误 != nil {
		t.Fatalf("覆盖写失败：%v", 错误)
	}
	再文, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		t.Fatalf("读回失败：%v", 错误)
	}
	if strings.TrimSpace(string(再文)) != "127.0.0.1:38411" {
		t.Errorf("覆盖后还剩旧内容：%q", 再文)
	}
	if 得 := 插件挑地址(t, 路径); 得 != "http://127.0.0.1:38411" {
		t.Fatalf("覆盖后插件读到 %q，期望 http://127.0.0.1:38411", 得)
	}
}

func Test插件目录不存在只报错不建树(t *testing.T) {
	根 := t.TempDir()
	缺 := filepath.Join(根, "没装pi", "pi-ChatAgent")
	路径, 错误 := 写插件地址到目录(缺, "127.0.0.1:38412")
	if 错误 == nil {
		t.Fatalf("目录不存在本应报错，却写到 %s", 路径)
	}
	if !strings.Contains(错误.Error(), "插件目录不存在") {
		t.Errorf("报错措辞不对，看不出是缺目录：%v", 错误)
	}
	if 文件存在(缺) {
		t.Error("报错归报错，绝不能顺手把 .pi 那棵树建出来")
	}
}

func Test监听地址读不懂时不写(t *testing.T) {
	目录 := t.TempDir()
	if _, 错误 := 写插件地址到目录(目录, ""); 错误 == nil {
		t.Fatal("空地址本应报错")
	}
	if 文件存在(filepath.Join(目录, 插件地址文件名)) {
		t.Error("地址都没算出来，不该留一个空壳文件让插件读到内置兜底以外的东西")
	}
}

// Test摸瓜顺序 pi 不由我们装，藤得按可靠性排：显式钉的排第一，环境变量第二，当前用户第三。
// 顺序错了就会摸到一份「存在但不是 pi 在用」的目录，那比写失败更坏。
func Test摸瓜顺序(t *testing.T) {
	根 := 隔离环境(t)
	钉 := filepath.Join(根, "钉的", "extensions", "pi-ChatAgent")
	环境 := filepath.Join(根, "环境变量", "extensions", "pi-ChatAgent")
	用户 := filepath.Join(根, "当前用户", ".pi", "agent", "extensions", "pi-ChatAgent")
	for _, 条 := range []string{钉, 环境, 用户} {
		os.MkdirAll(条, 0o755)
		os.WriteFile(filepath.Join(条, "package.json"), []byte(`{"name":"x"}`), 0o644)
	}
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(根, "环境变量"))

	// 什么都没钉：环境变量这根藤先命中（当前用户那份只能排它后面）
	候, _ := 找插件区(true)
	if 候 == nil || !strings.HasPrefix(候.目录, 环境) {
		t.Fatalf("该按 PI_CODING_AGENT_DIR 摸到 %s，实际 %+v", 环境, 候)
	}
	if !strings.Contains(候.藤, "PI_CODING_AGENT_DIR") {
		t.Errorf("日志里要说清是哪根藤，实际藤=%q", 候.藤)
	}

	// 钉了配置：显式值压过环境变量 —— 运维钉死的东西必须最大
	钉插件区(t, 钉)
	候, _ = 找插件区(true)
	if 候 == nil || 候.目录 != filepath.Clean(钉) {
		t.Fatalf("钉了 Pi插件区 就必须用它，实际 %+v", 候)
	}
	if !strings.Contains(候.藤, "配置") {
		t.Errorf("藤名要写明来自配置，实际=%q", 候.藤)
	}
}

// Test空壳目录不算命中 是摸瓜最容易被骗的地方：有人手工建了同名空目录（或者装到一半），
// 光看"目录存在"就会把地址写进一个 pi 根本不会加载的地方，日志还一片成功。
func Test空壳目录不算命中(t *testing.T) {
	根 := 隔离环境(t)
	空壳 := filepath.Join(根, "空壳", "extensions", "pi-ChatAgent")
	if 错误 := os.MkdirAll(空壳, 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	钉插件区(t, 空壳)
	候, 探过 := 找插件区(true)
	if 候 != nil {
		t.Fatalf("空壳目录不该算命中，实际 %+v", 候)
	}
	if len(探过) == 0 {
		t.Error("没命中时必须能报出探过哪些地方，不然运维无从下手")
	}

	// 放个 index.js 进去（没有 package.json 也算）：就该认了
	if 错误 := os.WriteFile(filepath.Join(空壳, "index.js"), []byte("export default function(){}"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	候, _ = 找插件区(true)
	if 候 == nil || 候.目录 != filepath.Clean(空壳) {
		t.Fatalf("有 index.js 就该认，实际 %+v", 候)
	}
}

// Test刷新插件地址不炸 —— 起会话 那条路上它是顺带刷的：地址为空、没摸到目录，都必须安静
// 吞成日志，绝不能把一条本来起得来的会话带回不去。
func Test刷新插件地址不炸(t *testing.T) {
	刷新插件地址("") // 测试里造的假锚点：没地址，直接返回，不该刷一屏警告
	根 := 隔离环境(t)
	钉插件区(t, filepath.Join(根, "根本没这个目录"))
	刷新插件地址("http://127.0.0.1:38412") // 摸不到目录 → 只该落警告，不许 panic、不许建目录
	if 文件存在(filepath.Join(根, "根本没这个目录")) {
		t.Error("摸不到就是摸不到，不能顺手把人家的路径建出来")
	}
}

// Test取服务端参数 启动智能体 起批处理之前的那一步（老板 2026-11-29 点名要的过程）：
// 返回值与落盘的那一条，都必须是「本实例此刻真在听、而且对端真连得上」的地址。
func Test取服务端参数(t *testing.T) {
	根 := 隔离环境(t)
	区 := filepath.Join(根, "钉死的插件区")
	if 错误 := os.MkdirAll(区, 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	// 光有目录不算命中：得有插件本体，否则 找插件区 会当空壳跳过去（见 Test空壳目录不算命中）
	if 错误 := os.WriteFile(filepath.Join(区, "package.json"), []byte("{}"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	钉插件区(t, 区)

	运行配置.值["监听"] = "0.0.0.0:38411"
	if 裸 := 取服务端参数("测试"); 裸 != "127.0.0.1:38411" {
		t.Errorf("返回的应是可连的裸 ip:端口，实得 %q", 裸)
	}
	路径 := filepath.Join(区, 插件地址文件名)
	if 挑 := 插件挑地址(t, 路径); 挑 != "http://127.0.0.1:38411" {
		t.Errorf("插件按它自己的取法应挑到 http://127.0.0.1:38411，实得 %q", 挑)
	}

	// 没配监听：返回空串、一个字都不写。宁可不写，也绝不把插件内置的兜底端口当成"我们的地址"塞进去
	运行配置.值["监听"] = ""
	if 错误 := os.Remove(路径); 错误 != nil {
		t.Fatal(错误)
	}
	if 得 := 取服务端参数("测试"); 得 != "" {
		t.Errorf("没配监听应返回空串（调用方据此打警告），实得 %q", 得)
	}
	if _, 错误 := os.Stat(路径); 错误 == nil {
		t.Error("没配监听却把文件写出来了——插件会拿着一个没人听的端口装在线")
	}
}
