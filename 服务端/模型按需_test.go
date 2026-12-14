// 模型按需 的测试（老板 2026-12-13 定：不随时报、不入库，只有服务端需要时它才报）。
//
// 钉三件事：① 问一次真能挂出一条 /当前模型 控制令，插件那一拍带回来的值递给等它的人；
// ② 没人等的时候 模型回报收货 不报错、也不在内存里留坑（不留就是「不记录」的落点）；
// ③ 托管表里**根本没有 模型 这一列**——谁哪天手滑加了列，这条立刻叫，免得悄悄变成第二份真相。
package main

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func 会话号of(t *testing.T, 身份 string) int {
	t.Helper()
	行s, 错误 := 左栏查询("测试", "全部", 0, -1)
	if 错误 != nil {
		t.Fatalf("左栏查询失败：%v", 错误)
	}
	for _, 录 := range 行s {
		if 快 := 快照行(录); 快["身份"] == 身份 {
			号, _ := 快["会话ID"].(int)
			return 号
		}
	}
	t.Fatalf("左栏里没有身份=%s 这一行", 身份)
	return 0
}

func 有查模型令(会话ID int) bool {
	在 := false
	_ = 串行执行("测试查控制令", func() error {
		if 错误 := 数据库_准备("SELECT COUNT(*) FROM 发言记录 WHERE 会话ID=? AND 内容=? AND 状态=" + itoa_控制令(发言有效) + ";"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		_ = 数据库_绑定整数64(1, int64(会话ID))
		_ = 数据库_绑定文本(2, 令查模型)
		if 数据库_下一行() {
			在 = 数据库_取列整数64(0) > 0
		}
		return nil
	})
	return 在
}

func Test问当前模型挂令并收到现值(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	装测试配置(t)
	托管测试重置()

	身份 := "pi-问模型-甲"
	发上报(url.Values{"identity": {身份}, "session": {"甲.jsonl"}, "status": {"1"}, "seq": {"1"}})
	号 := 会话号of(t, 身份)
	if 号 <= 0 {
		t.Fatalf("拿不到会话号")
	}

	完 := make(chan struct{})
	var 得 string
	var 错 error
	go func() { 得, 错 = 问当前模型(号, 1); close(完) }()

	// 等那条控制令落库（挂令就在 问当前模型 开头，2 秒内不到就是没挂上）
	截至 := time.Now().Add(2 * time.Second)
	for time.Now().Before(截至) && !有查模型令(号) {
		time.Sleep(20 * time.Millisecond)
	}
	if !有查模型令(号) {
		t.Fatalf("没挂出 %s 这条控制令：问一句却不下令，插件永远不会被问到", 令查模型)
	}

	// 扮演插件：被问到了才带这一格上来（平时压根不带）
	发上报(url.Values{"identity": {身份}, "status": {"1"}, "seq": {"2"}, "model": {"strata8082/qwen3-max"}})

	select {
	case <-完:
	case <-time.After(3 * time.Second):
		t.Fatalf("货都到了还没把等它的人叫醒")
	}
	if 错 != nil {
		t.Fatalf("问一句不该失败：%v", 错)
	}
	if 得 != "strata8082/qwen3-max" {
		t.Errorf("递给调用方的不是插件刚报的那一份：实得 %q", 得)
	}

	// 交完即散：坑不能留着，否则下一问会收到上一问的旧答案
	模型等待锁.Lock()
	留 := len(模型等待)
	模型等待锁.Unlock()
	if 留 != 0 {
		t.Errorf("问完了内存里还留着 %d 个坑（旧答案会变成第二份真相）", 留)
	}
}

func Test没人等时收货不记账(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	装测试配置(t)
	托管测试重置()

	身份 := "pi-问模型-乙"
	发上报(url.Values{"identity": {身份}, "status": {"1"}, "seq": {"1"}})
	模型回报收货(身份, "strata8080/没人要", 0) // 不该 panic、不该留下任何痕迹

	模型等待锁.Lock()
	留 := len(模型等待)
	模型等待锁.Unlock()
	if 留 != 0 {
		t.Errorf("没人等却占着坑：%d", 留)
	}
}

func Test托管表没有模型这一列(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	装测试配置(t)
	错误 := 串行执行("测试查列", func() error {
		if 错误 := 数据库_准备("SELECT COUNT(*) FROM pragma_table_info('" + 托管表名 + "') WHERE name='模型';"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		if 数据库_下一行() && 数据库_取列整数64(0) > 0 {
			t.Errorf("托管表里冒出了 模型 这一列：模型是拉来就用的现值，落库就是第二份真相")
		}
		return nil
	})
	if 错误 != nil {
		t.Fatalf("查列失败：%v", 错误)
	}
}

// Test空值不许喂等待者 那一拍没带 model 键也会走到收货（值是空串）：空串不许把坑喂饱，
// 真值随后到要能递进去。这正是 2026-12-13「那一格是空的」的真相——看着像读不到，
// 其实是空值抢先把等待者打发了，真值到达时已经没人等。
// Test解模型全景 钉住一条令带回来的载荷（老板 2026-12-14 令：一次收集完整，别让人等两控令）。
// 重点三件：# 开头的控制信息不能混进清单；带空格／反斜杠的 GGUF 模型 ID 一个字不能被拆；
// 旧版插件不带 #当前 时 前 必须是空串（宁可界面上说「没问到」，也不能拿清单第一项扮当前）。
func Test解模型全景(t *testing.T) {
	单, 记, 前 := 解模型全景("#全表 #刷新失败:没有 refresh\n#当前=strata8080/qwen3.8\nstrata8080/qwen3.8\nllamacpp8079/<模型目录>\\a b.gguf\n\n")
	if len(单) != 2 || 单[0] != "strata8080/qwen3.8" {
		t.Fatalf("清单不对：%#v", 单)
	}
	if 单[1] != `llamacpp8079/<模型目录>\a b.gguf` {
		t.Fatalf("带空格与反斜杠的模型 ID 被拆坏了：%q", 单[1])
	}
	if 前 != "strata8080/qwen3.8" {
		t.Fatalf("当前模型没拆出来：%q", 前)
	}
	if !strings.Contains(记, "全表") || !strings.Contains(记, "刷新失败") {
		t.Fatalf("标记丢了：%q", 记)
	}

	// 旧版插件：只有清单，没标记也没当前
	单2, 记2, 前2 := 解模型全景("strata8080/a\nstrata8082/b\n")
	if 前2 != "" || 记2 != "" || len(单2) != 2 {
		t.Fatalf("旧版插件的回报该拆成：清单 2 项、无标记、无当前，实际 %#v / %q / %q", 单2, 记2, 前2)
	}

	// 全是控制行（那一台只回了标记）→ 清单为空，调用方据此报「交回来是空的」
	单3, _, _ := 解模型全景("#刷新失败:这一版没有 refresh\n")
	if len(单3) != 0 {
		t.Fatalf("控制行不该进清单：%#v", 单3)
	}
}

// Test整目标 钉住：下「换成哪一个」这条令之前，提供商那一头的空白可以理掉，
// 模型 ID 里的空格却一个字不能动（那往往就是 GGUF 文件名的一部分）。
func Test整目标(t *testing.T) {
	if got := 整目标(" strata8080 /<模型目录>\\a b.gguf "); got != `strata8080/<模型目录>\a b.gguf` {
		t.Fatalf("左边该理干净、右边的空格该留住，实际 %q", got)
	}
	if 整目标("strata8080/qwen3.8") != "strata8080/qwen3.8" {
		t.Fatal("本来干净的不该被动")
	}
	if 整目标("") != "" {
		t.Fatal("空串还是空串（该由调用方报「没说要换成哪一个」）")
	}
}

func Test空值不许喂等待者(t *testing.T) {
	身份 := "test-模型-空值"
	应 := make(chan string, 4)
	模型等待锁.Lock()
	模型等待[身份] = []模型坑{{令号: 0, 应: 应}} // 令号 0 ＝不认令号的老键路子：只有一个等待者时就该交
	模型等待锁.Unlock()
	defer func() {
		模型等待锁.Lock()
		delete(模型等待, 身份)
		模型等待锁.Unlock()
	}()

	模型回报收货(身份, "", 0)
	select {
	case 得 := <-应:
		t.Fatalf("空串不该交付给等待者，实得 %q", 得)
	default: // 坑还空着：对了
	}

	模型回报收货(身份, "strata8082/真值", 0)
	select {
	case 得 := <-应:
		if 得 != "strata8082/真值" {
			t.Errorf("递进坑里的值不对：%q", 得)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("真值该递进坑里，结果没递到")
	}
}
