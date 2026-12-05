// 启动脚本_test —— 钉死两件最容易出事的东西：bat 的**字节形状**与「先生成、后拼命令行」的顺序。
//
// 为什么值得单列一个文件测字节：bat 坏了不会报语法错，只会表现成「双击没反应／会话起不来」，
// 而坏了的原因通常就藏在换行与 BOM 里（《编译环境说明》对 .bat 的钉法：GBK+CRLF 无 BOM）。
// 所以这里不比对字符串相等（Go 会把 \r\n 一样比出来，但读日志的人看不见形状），逐字节看。
package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test生成启动脚本_字节形状 逐字节验那份三行：无 BOM、CRLF、末尾一个换行、内容就是钦定三行。
func Test生成启动脚本_字节形状(t *testing.T) {
	根 := t.TempDir()
	路径, 错误 := 生成启动脚本(根)
	if 错误 != nil {
		t.Fatalf("生成失败：%v", 错误)
	}
	if filepath.Base(路径) != 启动脚本文件名 {
		t.Errorf("文件名应为 %s，实际 %q", 启动脚本文件名, filepath.Base(路径))
	}
	字节, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		t.Fatalf("读不回来：%v", 错误)
	}
	if bytes.HasPrefix(字节, []byte{0xEF, 0xBB, 0xBF}) {
		t.Error("开头带 UTF-8 BOM：cmd 会把第一行认成乱码，bat 直接不跑")
	}
	if !bytes.Equal(字节, []byte(启动脚本内容)) {
		t.Errorf("内容不是钦定三行，实际字节=%q", 字节)
	}
	// 每一行都得是 CRLF，且不许出现裸 LF（LF 混进 bat 是最难肉眼看出来的坏法）
	去CRLF := bytes.ReplaceAll(字节, []byte("\r\n"), nil)
	if bytes.ContainsRune(去CRLF, '\n') {
		t.Error("存在裸 LF（没配 \r）：cmd 对换行的容忍度不值得赌")
	}
	行 := strings.Split(strings.TrimSuffix(启动脚本内容, "\r\n"), "\r\n")
	if len(行) != 3 {
		t.Fatalf("钦定内容必须是三行，实际 %d 行：%q", len(行), 启动脚本内容)
	}
	// 老板 2026-11-28 定版：就这三行，一行不多（11-27 为查 conhost 加过的 wt.exe 分支已撤，回来就报错）。
	钦定 := []string{"@echo off", `set "PI_CODING_AGENT_SESSION_DIR=%~dp0sessions"`, "start cmd /c pi.cmd"}
	for i, 要 := range 钦定 {
		if 行[i] != 要 {
			t.Errorf("第 %d 行应为 %q，实际 %q", i+1, 要, 行[i])
		}
	}
	if strings.Contains(启动脚本内容, "wt.exe") {
		t.Error("wt.exe 分支已推翻撤掉，别再加回 bat 里")
	}
	// 标签必须 ASCII、不许开 if 括号块（带括号路径的 bat 写法是老板踩过的坑）。
	for _, l := range 行 {
		if strings.HasPrefix(l, ":") && !isASCII(l) {
			t.Errorf("标签非 ASCII，cmd 可能认不了：%q", l)
		}
		if strings.HasPrefix(l, "if ") && strings.Contains(l, "(") {
			t.Errorf("if 里写了括号块，带括号路径会炸：%q", l)
		}
	}
	if !strings.Contains(行[1], "%~dp0sessions") {
		t.Errorf("第二行必须把会话目录钉到 %%~dp0sessions（＝<exe>\\sessions），实际 %q", 行[1])
	}
	if 模式 := 启动脚本模式(t, 路径); 模式&0o111 == 0 {
		t.Logf("提示：文件模式 %o，cmd 跑 bat 不看执行位，这里只作记录", 模式)
	}
}

// isASCII 逐字节看是否全在 0x00-0x7F（bat 里的标签必须满足这个）。
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] > 0x7F {
			return false
		}
	}
	return true
}

// Test起会话前生成bat_后拼命令行 钉死顺序：生成之后 启动脚本() 必须命中 bat，
// 拼出来的命令行最后一位就是这个 bat —— 这正是点「+」那条路的形状。
func Test起会话前生成bat_后拼命令行(t *testing.T) {
	根 := t.TempDir()
	if _, 错误 := 生成启动脚本(根); 错误 != nil {
		t.Fatalf("生成失败：%v", 错误)
	}
	p := 起会话参数{工程根: 根, 默认可见: true, 标题: "会话 甲"}
	脚本, 缘由 := 启动脚本(p)
	if 脚本 == "" {
		t.Fatalf("生成了 bat 却没命中，缘由=%q", 缘由)
	}
	if filepath.Base(脚本) != 启动脚本文件名 {
		t.Errorf("命中的不是 %s：%q", 启动脚本文件名, 脚本)
	}
	程序, 参数, 界面 := 拼命令行(p)
	if 程序 != "cmd.exe" {
		t.Errorf("程序应为 cmd.exe，实际 %q", 程序)
	}
	if !strings.Contains(界面, "走启动Pi.bat") {
		t.Errorf("界面文案应说明走了 bat，实际 %q", 界面)
	}
	if 参数[len(参数)-1] != 脚本 {
		t.Errorf("命令行最后一位应是 bat，实际 %q", 参数[len(参数)-1])
	}
}

// Test生成启动脚本_内容对就不动它 防「每起一次会话就重写一遍 bat」：时间戳必须原封不动。
func Test生成启动脚本_内容对就不动它(t *testing.T) {
	根 := t.TempDir()
	路径, 错误 := 生成启动脚本(根)
	if 错误 != nil {
		t.Fatalf("首次生成失败：%v", 错误)
	}
	先, 错误 := os.Stat(路径)
	if 错误 != nil {
		t.Fatalf("Stat 失败：%v", 错误)
	}
	if _, 错误 := 生成启动脚本(根); 错误 != nil {
		t.Fatalf("第二次生成失败：%v", 错误)
	}
	后, 错误 := os.Stat(路径)
	if 错误 != nil {
		t.Fatalf("第二次 Stat 失败：%v", 错误)
	}
	if !先.ModTime().Equal(后.ModTime()) {
		t.Error("内容没变却还是重写了：会把文件时间戳白抖一遍，cmd 正在读时改名更是自找麻烦")
	}
}

// Test生成启动脚本_手改过就按内置盖回 钉死「文件由服务端独占」这条规矩：
// 有人拿记事本改了 bat（哪怕只加一行 rem），下次起会话一律以内置三行为准。
func Test生成启动脚本_手改过就按内置盖回(t *testing.T) {
	根 := t.TempDir()
	路径 := filepath.Join(根, 启动脚本文件名)
	if 错误 := os.WriteFile(路径, []byte("@echo off\r\nrem 我手加的\r\npi.cmd\r\n"), 0o644); 错误 != nil {
		t.Fatalf(" precondition 写手改版失败：%v", 错误)
	}
	if _, 错误 := 生成启动脚本(根); 错误 != nil {
		t.Fatalf("生成失败：%v", 错误)
	}
	字节, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		t.Fatalf("读不回来：%v", 错误)
	}
	if !bytes.Equal(字节, []byte(启动脚本内容)) {
		t.Errorf("手改内容没被内置版盖回，实际=%q", 字节)
	}
}

// Test生成启动脚本_没给运行根 不许凭空往当前目录写东西（服务的工作目录是 System32）。
func Test生成启动脚本_没给运行根(t *testing.T) {
	路径, 错误 := 生成启动脚本("   ")
	if 错误 == nil {
		t.Fatalf("空运行根本该报错，却写成了：%q", 路径)
	}
	if 路径 != "" {
		t.Errorf("报错时不该返回路径，实际 %q", 路径)
	}
}

// 启动脚本模式 取文件权限位，只为把「执行位」这件事记进日志，不参与断言。
func 启动脚本模式(t *testing.T, 路径 string) os.FileMode {
	t.Helper()
	信, 错误 := os.Stat(路径)
	if 错误 != nil {
		t.Fatalf("Stat %s 失败：%v", 路径, 错误)
	}
	return 信.Mode().Perm()
}
