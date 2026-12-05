package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 写一份档 在沙盒里造一份 jsonl。行内容照 2026-11-24 解剖真档所得的形状，
// ★刻意带空格（`"type": "message"`）——pi 实测就是美化过的，紧凑串反而不像它。
func 写一份档(t *testing.T, 名 string, 行们 []string) string {
	t.Helper()
	目录 := 测试沙盒(t)
	路径 := filepath.Join(目录, 名)
	if 错误 := os.WriteFile(路径, []byte(strings.Join(行们, "\n")+"\n"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	return 路径
}

// Test解条目认得与认不得 认得的角色摆成对话；认不得的 type 与坏行**原样贴出来**，
// 绝不能编出一个角色或一段正文——那是它家的格式，猜错就是对着人说谎。
func Test解条目认得与认不得(t *testing.T) {
	对 := 解条目(`{"type": "message", "id": "m1", "timestamp": "2026-11-22T16:01:45.190Z",
		"message": {"role": "user", "content": [{"type": "text", "text": "帮我看下这个文件"}]}}`)
	if 对["类型"] != "对话" || 对["角色"] != "user" || 对["正文"] != "帮我看下这个文件" {
		t.Fatalf("content 是片段数组时没解对：%+v", 对)
	}
	if 对["时刻"] == "" || 对["时间"] == int64(0) {
		t.Errorf("ISO 时间戳该解成毫秒 + 本地时刻，实得 %+v / %q", 对["时间"], 对["时刻"])
	}

	带工具 := 解条目(`{"type": "message", "message": {"role": "assistant", "content": [
		{"type": "text", "text": "我读一下"},
		{"type": "thinking", "thinking": "先看头两行"},
		{"type": "toolCall", "id": "c1", "name": "read", "arguments": {"path": "a.txt"}},
		{"type": "外星片段", "whatever": 1}]}}`)
	if 带工具["正文"] != "我读一下" {
		t.Errorf("多个 text 片段该拼成正文，实得 %q", 带工具["正文"])
	}
	类们 := []string{}
	for _, 片 := range 带工具["片段"].([]map[string]any) {
		类们 = append(类们, 片["类"].(string))
	}
	拼 := strings.Join(类们, ",")
	for _, 该有 := range []string{"思考", "工具调用", "未识别 外星片段"} {
		if !strings.Contains(拼, 该有) {
			t.Errorf("片段少了 %q，实得 %v", 该有, 类们)
		}
	}

	事件 := 解条目(`{"type": "model_change", "id": "m2", "provider": "local8080", "modelId": "qwen-x"}`)
	if 事件["类型"] != "事件" || 事件["名称"] != "model_change" || !strings.Contains(事件["正文"].(string), "qwen-x") {
		t.Errorf("model_change 该摆成一行事件：%+v", 事件)
	}

	未认 := 解条目(`{"type": "外星来的", "啥": 1}`)
	if 未认["类型"] != "未识别" {
		t.Errorf("认不出的 type 必须标未识别，实得 %+v", 解条目(`{"type": "外星来的"}`))
	}

	坏 := 解条目(`{"type": "message", "message": {截在中间的半条`)
	if 坏["类型"] != "原文" || !strings.Contains(坏["正文"].(string), "截在中间") {
		t.Errorf("解不出 JSON 的行该原样标原文：%+v", 坏)
	}
	if 解条目("   ") != nil {
		t.Error("空行该返回 nil，别往界面塞一条空条目")
	}
}

// Test片段解包照真档键名 键名是 2026-11-25 解剖当前会话真档钉下来的：toolCall 的入参叫
// arguments（那一份档里 30 条 toolCall 键清一色 [type,id,name,arguments]），image 是
// {type,data,mimeType} 而且**没有 path**（实测 data 26.8 万字符、path 根本不存在）。
// 这两处原先都取错了键（args / path），后果不是报错而是**静默空白**：网页上每个工具调用
// 摊开个空块、图片那条什么都没有——「滚屏里明明在动，网页上看不见」就是这么来的。
// 所以断言必须钉**取到了值**，只断言片段类名在不在是挡不住这种错的。
func Test片段解包照真档键名(t *testing.T) {
	按类 := func(条 map[string]any, 类 string) map[string]any {
		for _, 片 := range 条["片段"].([]map[string]any) {
			if 片["类"].(string) == 类 {
				return 片
			}
		}
		t.Fatalf("片段里没有 %q：%+v", 类, 条["片段"])
		return nil
	}

	真档形态 := 解条目(`{"type": "message", "message": {"role": "assistant", "content": [
		{"type": "toolCall", "id": "call_91fb5cf4", "name": "bash", "arguments": {"command": "ls -la tmp/", "timeout": 15}},
		{"type": "image", "mimeType": "image/png", "data": "iVBORw0KGgoAAA"}]}}`)

	调用 := 按类(真档形态, "工具调用")
	if 调用["名称"] != "bash" {
		t.Errorf("工具名该是 bash，实得 %q", 调用["名称"])
	}
	if 文 := 调用["文本"].(string); !strings.Contains(文, "ls -la tmp/") {
		t.Errorf("arguments 里的命令该出现在入参文本里，实得 %q", 文)
	}
	if 号 := 调用["调用号"].(string); 号 != "call_91fb5cf4" {
		t.Errorf("调用号该带出来给前端配对 toolResult，实得 %q", 号)
	}

	图片 := 按类(真档形态, "图片")
	文本 := 图片["文本"].(string)
	if 文本 == "" {
		t.Fatal("没有 path 的图片不能画成空白（原先取 片[path] 就是这个下场）")
	}
	if !strings.Contains(文本, "image/png") || !strings.Contains(文本, "14 字节") {
		t.Errorf("图片该报出类型与内嵌数据字节数，实得 %q", 文本)
	}
	if strings.Contains(文本, "iVBORw") {
		t.Errorf("base64 绝不能塞进界面，一条就能把整段对话顶出视野：%q", 文本)
	}

	// 老键名仍要回落：不能因为换了实测键名就把历史档/别家版本的 args 判成没入参。
	老键 := 解条目(`{"type": "message", "message": {"role": "assistant", "content": [
		{"type": "toolCall", "name": "read", "args": {"path": "b.txt"}}]}}`)
	if 文 := 按类(老键, "工具调用")["文本"].(string); !strings.Contains(文, "b.txt") {
		t.Errorf("老键 args 该回落取到，实得 %q", 文)
	}

	// 扩展自己塞的条目（实测 customType=rpiv-todo-state）：摆成一行事件，别整坨 JSON 贴屏。
	扩展 := 解条目(`{"type": "custom", "id": "x1", "customType": "rpiv-todo-state", "data": {"tasks": [{"subject": "定位断点"}]}}`)
	if 扩展["类型"] != "事件" || !strings.Contains(扩展["正文"].(string), "rpiv-todo-state") {
		t.Errorf("custom 条目该摆成一行事件，实得 %+v", 扩展)
	}
	if 正文 := 扩展["正文"].(string); strings.Contains(正文, "定位断点") {
		t.Errorf("扩展的 data 正文不该整坨摊开（滚屏里也只看一眼的事）：%q", 正文)
	}
}

// Test工具结果带齐配对键 TUI 里 toolResult 不是一条独立消息，它并进发起它的那行工具调用；
// 中间栏要照这个画法，就得从条目里拿到：配对的 调用号、那行标题上的 工具名、
// 底色依据的 是否出错、以及行末「Took 4.2s」的 时长毫秒。少一个就只能退回「孤立气泡」那种不像 TUI 的画法。
func Test工具结果带齐配对键(t *testing.T) {
	条 := 解条目(`{"type": "message", "id": "t1", "message": {"role": "toolResult",
		"toolCallId": "call_0510", "toolName": "bash",
		"content": [{"type": "text", "text": "total 12\ndrwxr-xr-x tmp"}],
		"details": {"truncation": {"truncated": true, "totalLines": 900}},
		"isError": false, "durationMs": 133}}`)

	if 条["角色"] != "toolResult" {
		t.Fatalf("角色该原样带出来，实得 %v", 条["角色"])
	}
	if 条["工具名"] != "bash" {
		t.Errorf("工具名 没带出来： %+v", 条)
	}
	if 条["调用号"] != "call_0510" {
		t.Errorf("调用号 是配对唯一凭据，没带出来： %+v", 条)
	}
	if 出错, 在 := 条["是否出错"]; !在 || 出错 != false {
		t.Errorf("是否出错 必须原样是 bool（缺它就没法判底色），实得 %v 在=%v", 出错, 在)
	}
	if 时, _ := 条["时长毫秒"].(int); 时 != 133 {
		t.Errorf("时长毫秒 该是 int 133，实得 %T %v", 条["时长毫秒"], 条["时长毫秒"])
	}
	if 文 := 条["正文"].(string); !strings.Contains(文, "drwxr-xr-x tmp") {
		t.Errorf("content 里那几个 text 块该拼成正文（前端拿它当工具输出），实得 %q", 文)
	}
	详, 在 := 条["详情"].(map[string]any)
	if !在 || 详["truncation"] == nil {
		t.Errorf("details 该透传（TUI 那行 [Truncated: …] 警告拿的就是它），实得 %v 在=%v", 条["详情"], 在)
	}

	// assistant 那两个：aborted/error 那两种收尾，TUI 会在气泡底下补一行红字，得拿得到依据。
	中止 := 解条目(`{"type": "message", "message": {"role": "assistant", "content": [],
		"stopReason": "aborted", "errorMessage": "Operation aborted"}}`)
	if 中止["停止原因"] != "aborted" || 中止["错误信息"] != "Operation aborted" {
		t.Errorf("assistant 的 停止原因/错误信息 没带出来：%+v", 中止)
	}
	干净 := 解条目(`{"type": "message", "message": {"role": "assistant", "content": [{"type": "text", "text": "好了"}], "stopReason": "stop"}}`)
	if 干净["错误信息"] != nil {
		t.Errorf("没有 errorMessage 就别凭空造一个键：%+v", 干净)
	}
}

// Test摘要条目带出正文 TUI 会画 compaction / branch_summary 两条摘要，中间栏不能只报一个类型名。
func Test摘要条目带出正文(t *testing.T) {
	条 := 解条目(`{"type": "compaction", "id": "c1", "summary": "前面查了链路", "tokensBefore": 91000}`)
	if 条["类型"] != "摘要" || 条["正文"] != "前面查了链路" {
		t.Errorf("摘要该把摘要本身当正文：%+v", 条)
	}
	if 数, _ := 条["压缩前"].(int); 数 != 91000 {
		t.Errorf("tokensBefore 该带成 压缩前，实得 %v", 条["压缩前"])
	}
}

// Test超长正文截断 system 那一条实测 5.3 万字符，整塞进界面就没法滚了；
// 但截断必须**明说**：条目上带 截断=true 且正文里写着原文有多少字符。
func Test超长正文截断(t *testing.T) {
	长 := strings.Repeat("哈", 存档正文上限+37)
	条 := 解条目(`{"type": "message", "message": {"role": "assistant", "content": "` + strings.Repeat("x", 存档正文上限+37) + `"}}`)
	正文 := 条["正文"].(string)
	if 条["截断"] != true {
		t.Fatalf("超长却没标截断：字节 %d 正文 %d", len(正文), len([]rune(长)))
	}
	if !strings.Contains(正文, fmt.Sprintf("%d", len([]rune(长)))) {
		t.Errorf("截断文案要写清原文多少字符，实得末尾：%s", 正文[len(正文)-60:])
	}
}

// Test反向读档顺序与截尾 15 MB 的真档不能整吞，只能反向分块扫；
// 于是两件事必须钉住：① 交出来的条目是时间升序（块与块之间前插，不是倒着拼）；
// ② 条数超了就截最前面的，留下的永远是**最靠近文件尾**那一批。
func Test反向读档顺序与截尾(t *testing.T) {
	行们 := []string{`{"type": "session", "version": 3, "id": "会话号甲", "cwd": "D:\\某工程"}`}
	for i := 1; i <= 120; i++ {
		行们 = append(行们, fmt.Sprintf(
			`{"type": "message", "id": "m%d", "timestamp": "2026-11-22T16:01:%02d.000Z", "message": {"role": "%s", "content": "第%d句"}}`,
			i, i%60, []string{"user", "assistant"}[i%2], i))
	}
	路径 := 写一份档(t, "反向扫.jsonl", 行们)

	条目s, 头, 扫过, 错误 := 反向读档(路径, 2000)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 扫过 != len(行们) {
		t.Errorf("该把 %d 行都扫到，实得 %d", len(行们), 扫过)
	}
	if 头.会话号 != "会话号甲" || 头.工作目录 == "" {
		t.Errorf("会话头（号 + cwd）没带回来：%+v", 头)
	}
	对话们 := []string{}
	for _, 条 := range 条目s {
		if 条["类型"] == "对话" {
			对话们 = append(对话们, 条["正文"].(string))
		}
	}
	if len(对话们) != 120 {
		t.Fatalf("120 条对话该都到，实得 %d", len(对话们))
	}
	if 对话们[0] != "第1句" || 对话们[119] != "第120句" {
		t.Fatalf("顺序必须是时间升序（首尾不对）：%q → %q", 对话们[0], 对话们[119])
	}

	只尾, _, _, 错误 := 反向读档(路径, 10)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if len(只尾) != 10 || 只尾[len(只尾)-1]["正文"] != "第120句" || 只尾[0]["正文"] != "第111句" {
		得 := []string{}
		for _, 条 := range 只尾 {
			得 = append(得, 条["正文"].(string))
		}
		t.Fatalf("要最近 10 条就该是最靠尾的那批，实得 %v", 得)
	}
}

// Test坏行不吞好行 真档里会有被切在中间的半条（尾部读时开头那行必然如此），
// 一行坏不能连累同批别行，更不能让整个口 500。
func Test坏行不吞好行(t *testing.T) {
	路径 := 写一份档(t, "带坏行.jsonl", []string{
		`{"type": "session", "version": 3, "id": "会话号乙", "cwd": "D:\\某工程"}`,
		`{"type": "message", "message": {"role": "user", "content": "坏行之前的那句"}`, // 少个右括号
		`{"type": "message", "message": {"role": "assistant", "content": "坏行之后的那句"}}`,
	})
	条目s, _, _, 错误 := 反向读档(路径, 100)
	if 错误 != nil {
		t.Fatal(错误)
	}
	原文数, 对话数 := 0, 0
	见 := map[string]bool{}
	坏行在原文里 := false
	for _, 条 := range 条目s {
		见[条["正文"].(string)] = true
		switch 条["类型"] {
		case "原文":
			原文数++
			if strings.Contains(条["正文"].(string), "坏行之前的那句") {
				坏行在原文里 = true
			}
		case "对话":
			对话数++
		}
	}
	// 那条少个右括号的行本身就是「原文」（它没解开，当然也不会同时对上一条对话）；
	// 要紧的是：同批另一条对话照旧解出来，整口不报 500。
	if 原文数 != 1 || 对话数 != 1 {
		t.Errorf("坏行该标 1 条原文、剩下那条对话照旧，实得 原文=%d 对话=%d", 原文数, 对话数)
	}
	if !坏行在原文里 {
		t.Errorf("坏行该原样贴出来（不丢字节）：%v", 见)
	}
	if !见["坏行之后的那句"] {
		t.Errorf("一行坏不能连累下一行：%v", 见)
	}
}
