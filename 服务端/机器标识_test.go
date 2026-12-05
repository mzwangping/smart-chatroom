// 机器段的清洗与固化测试。
// 重点盯两件事：① 反斜杠绝不能留在机器段里（它是命名对象的路径分隔符，混进去会把事件
// 建到意料之外的命名空间，甚至建不出来）；② 同机重启必须拿到同一个值，改配置要有警告。
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test清洗机器段(t *testing.T) {
	用例 := []struct {
		输入 string
		期望 string // 空串＝期望报错
	}{
		{"machine01", "machine01"},
		{"STUDENT-4A8", "student-4a8"},
		{"  student 4a8  ", "student-4a8"},
		{"student_4a8", "student-4a8"},
		{"..\\Global\\evil", "global-evil"}, // ★反斜杠与点号全部折掉
		{"PC#1@#$", "pc-1"},
		{"张三PC", "pc"},                       // 中文折成连字符后只剩 pc
		{"--a--", "a"},                       // 首尾连字符去掉
		{"abcdefghijklmnop", "abcdefghijkl"}, // 截到 12
		{"", ""},                             // 空 → 报错
		{"！！！中文全称", ""},                      // 没有一个字母数字 → 报错
		{"---", ""},
	}
	for _, 用 := range 用例 {
		得, 错误 := 清洗机器段(用.输入)
		if 用.期望 == "" {
			if 错误 == nil {
				t.Fatalf("输入 %q 本应报错，却得出 %q", 用.输入, 得)
			}
			continue
		}
		if 错误 != nil {
			t.Fatalf("输入 %q 意外报错：%v", 用.输入, 错误)
		}
		if 得 != 用.期望 {
			t.Fatalf("输入 %q → %q，期望 %q", 用.输入, 得, 用.期望)
		}
		if !机器段格式.MatchString(得) {
			t.Fatalf("清洗结果 %q（来自 %q）不合法", 得, 用.输入)
		}
		for _, 禁 := range []string{"\\", "/", " ", ".", "\n", "\t"} {
			if strings.Contains(得, 禁) {
				t.Fatalf("清洗结果 %q（来自 %q）里残留了危险字符 %q", 得, 用.输入, 禁)
			}
		}
	}
}

func 临时密钥区(t *testing.T) *密钥区 {
	t.Helper()
	目录 := filepath.Join(测试沙盒(t), "keyzone")
	if 错误 := os.MkdirAll(目录, 0o700); 错误 != nil {
		t.Fatal(错误)
	}
	return &密钥区{路径: 目录}
}

func Test机器段首次生成后必须稳定(t *testing.T) {
	区 := 临时密钥区(t)
	配置 := &配置{值: map[string]string{"机器名": ""}}

	第一次, 错误 := 取机器段(配置, 区)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if !机器段格式.MatchString(第一次) {
		t.Fatalf("随机机器段不合法：%q", 第一次)
	}
	第二次, 错误 := 取机器段(配置, 区)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 第一次 != 第二次 {
		t.Fatalf("同一个密钥区两次取到不同机器段：%q vs %q（重启后日志就串了）", 第一次, 第二次)
	}
	if _, 错误 := os.Stat(filepath.Join(区.路径, filepath.FromSlash(机器段文件相对))); 错误 != nil {
		t.Fatal("没落盘，重启后会换一个")
	}
}

func Test配置指定机器名生效并覆盖(t *testing.T) {
	区 := 临时密钥区(t)
	区无配置 := &配置{值: map[string]string{"机器名": ""}}
	先, 错误 := 取机器段(区无配置, 区)
	if 错误 != nil {
		t.Fatal(错误)
	}

	区有配置 := &配置{值: map[string]string{"机器名": "student-4a8"}}
	后, 错误 := 取机器段(区有配置, 区)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 后 != "student-4a8" {
		t.Fatalf("配置指定却没生效：%q", 后)
	}
	if 后 == 先 {
		t.Fatal("配置指定应当改掉原值（这里原值是随机的，几乎不可能相同）")
	}
	// 改写要持久：再来一次仍是新值
	再, 错误 := 取机器段(区有配置, 区)
	if 错误 != nil || 再 != "student-4a8" {
		t.Fatalf("改写后没持久：%q %v", 再, 错误)
	}
	// 非法的机器名必须拒绝，不能悄悄退化成随机
	坏配置 := &配置{值: map[string]string{"机器名": "！！！"}}
	if _, 错误 := 取机器段(坏配置, 区); 错误 == nil {
		t.Fatal("非法 机器名 竟然被接受")
	}
}

func Test文件被改坏要报错不要乱用(t *testing.T) {
	区 := 临时密钥区(t)
	路径 := filepath.Join(区.路径, filepath.FromSlash(机器段文件相对))
	if 错误 := os.WriteFile(路径, []byte("v1\n机器段=..\\evil\n"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if 得, 错误 := 取机器段(&配置{值: map[string]string{}}, 区); 错误 == nil {
		t.Fatalf("文件里是不合法机器段，竟然返回了：%q", 得)
	}
	if 错误 := os.WriteFile(路径, []byte("v1\n来源=不知道\n"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if _, 错误 := 取机器段(&配置{值: map[string]string{}}, 区); 错误 == nil {
		t.Fatal("文件里根本没有 机器段= 行，竟然没报错")
	}
}

func Test随机机器段各不相同(t *testing.T) {
	见过 := map[string]bool{}
	for i := 0; i < 200; i++ {
		值, 错误 := 随机机器段()
		if 错误 != nil {
			t.Fatal(错误)
		}
		if len(值) != 8 || !机器段格式.MatchString(值) {
			t.Fatalf("随机机器段形制不对：%q", 值)
		}
		见过[值] = true
	}
	if len(见过) < 199 {
		t.Fatalf("200 次随机只得到 %d 个不同值，随机性可疑", len(见过))
	}
}
