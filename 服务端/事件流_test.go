// 事件流_test.go —— 盯住一件事：订阅者到底该收到哪些帧。
//
// ★为什么专门测这个：生长气泡的文本是「到目前为止的全量」，服务端按续传序号决定补不补历史。
//   原先 处理事件流 只认 query 里的 after，而前端 new EventSource 从不带它、浏览器自动重连只带
//   Last-Event-ID 头，于是每次（重）连都把环形缓冲里最多 512 帧旧快照整段灌下来——中间栏上
//   已经归档的内容又重复冒一遍（2026-11-30 老板两张截图）。这三条就是那次改动的三条边界。
package main

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 造流 往某条会话推 n 条 growth，序号自然从 1 编到 n。各用例占各自的会话号，互不串账。
func 造流(t *testing.T, 会话号 int, 条数 int) *会话流 {
	t.Helper()
	流 := 取会话流(会话号)
	for i := 1; i <= 条数; i++ {
		流.推(流事件{Kind: "growth", Text: "帧" + strconv.Itoa(i)})
	}
	return 流
}

// 裸订阅（刚打开页面）不该拿到任何旧帧。
func Test订阅者没带序号时不回放旧帧(t *testing.T) {
	流 := 造流(t, 9101, 5)
	请求 := httptest.NewRequest("GET", "/事件流?会话ID=9101", nil)
	从序号, 有 := 续传序号(请求)
	if 有 {
		t.Fatalf("裸请求不该认成续传，却拿到序号 %d", 从序号)
	}
	// 服务端据此把 从序号 置成当前尾部：旧帧一条都不该补。
	补的, 断档 := 流.补(流.尾序号)
	if len(补的) != 0 || 断档 != 0 {
		t.Fatalf("尾部订阅者补到 %d 条、断档 %d，应为 0 条 0 断档", len(补的), 断档)
	}
}

// 手动重建（前端带 after）只补断口之后的那几条。
func Test带after只补断口之后(t *testing.T) {
	流 := 造流(t, 9102, 5)
	请求 := httptest.NewRequest("GET", "/事件流?会话ID=9102&after=3", nil)
	从序号, 有 := 续传序号(请求)
	if !有 || 从序号 != 3 {
		t.Fatalf("after=3 应认成序号 3，实际 有=%v 序号=%d", 有, 从序号)
	}
	补的, 断档 := 流.补(从序号)
	if len(补的) != 2 || 断档 != 0 {
		t.Fatalf("after=3 应补 2 条、无断档，实际补 %d 条、断档 %d", len(补的), 断档)
	}
	if 补的[0].Seq != 4 || 补的[1].Seq != 5 {
		t.Fatalf("补的序号应为 4、5，实际 %d、%d", 补的[0].Seq, 补的[1].Seq)
	}
}

// 浏览器自动重连只带 Last-Event-ID 头，这条来路必须认。
func Test浏览器自动重连认LastEventID头(t *testing.T) {
	请求 := httptest.NewRequest("GET", "/事件流?会话ID=9103", nil)
	请求.Header.Set("Last-Event-ID", "4")
	从序号, 有 := 续传序号(请求)
	if !有 || 从序号 != 4 {
		t.Fatalf("Last-Event-ID: 4 应认成序号 4，实际 有=%v 序号=%d", 有, 从序号)
	}
}

// Test工具帧原样透传 中间栏那一行工具调用靠 kind=tool 的帧当场冒出来（TUI 就是当场挂行，
// 等落盘就得等 1.2 秒轮询）。服务端**不拆** tool 那段 JSON，只原样带到前端——拆了就多一套
// 会过期的口径。这条钉住：Tool 字段进环形、出环形、进 SSE 的 JSON 键名是 tool。
func Test工具帧原样透传(t *testing.T) {
	流 := 取会话流(9109)
	录 := `{"state":"end","toolCallId":"call_1","toolName":"bash","output":"total 12","isError":false,"durationMs":133}`
	序号, _ := 流.推(流事件{Kind: "tool", Tool: 录})
	补的, _ := 流.补(序号 - 1)
	if len(补的) != 1 {
		t.Fatalf("工具帧没进环形缓冲：%+v", 补的)
	}
	if 补的[0].Kind != "tool" || 补的[0].Tool != 录 {
		t.Errorf("tool 字段没原样带回来：%+v", 补的[0])
	}
	数据, 错误 := json.Marshal(补的[0])
	if 错误 != nil {
		t.Fatal(错误)
	}
	if !strings.Contains(string(数据), `"tool"`) {
		t.Errorf("SSE 出去的 JSON 里没有 tool 键，前端 parse 不到：%s", 数据)
	}
	if !strings.Contains(string(数据), "call_1") {
		t.Errorf("工具帧内容被吞了：%s", 数据)
	}
}

// Test短窗去重 钉住 2026-12-03 那次：日志实测同一秒内同 identity+kind+文本长的 growth 帧连着 4 次，
// 即扩展入口被多次调用、每实例各注册一份 handler，同一条 message_update 推了 4 遍。
// 全量语义下这种重复帧没有新信息，入口丢掉即可；但**窗口到点必须放行**，不然内容暂时不变的长任务会被永久吞。
func Test短窗去重(t *testing.T) {
	去重锁.Lock()
	去重表 = map[string]去重记录{}
	去重锁.Unlock()

	if 短窗重复("pi-甲", "growth", "thinking", "同一段思考") {
		t.Fatal("第一帧不该被判重复")
	}
	if !短窗重复("pi-甲", "growth", "thinking", "同一段思考") {
		t.Fatal("短窗内一字不差的第二帧该判重复")
	}
	if 短窗重复("pi-甲", "growth", "thinking", "同一段思考，又长了几个字") {
		t.Fatal("内容变了就是新的一帧，不该丢")
	}
	if 短窗重复("pi-甲", "growth", "assistant", "同一段思考") {
		t.Fatal("角色不同：思考与正文各自一路，不该互相顶掉")
	}
	if 短窗重复("pi-乙", "growth", "thinking", "同一段思考") {
		t.Fatal("身份不同：另一路 Pi 的帧不该被顶掉")
	}
	if 短窗重复("pi-甲", "final", "thinking", "同一段思考") {
		t.Fatal("kind 不同：final 与 growth 不是一回事")
	}

	// 窗口过点要放行：把起刻往前推，等价于等了 1.5 秒以上（测试里不干等）
	去重锁.Lock()
	键 := "pi-甲|growth|thinking"
	记 := 去重表[键]
	记.起刻 = time.Now().Add(-2 * time.Minute)
	去重表[键] = 记
	去重锁.Unlock()
	if 短窗重复("pi-甲", "growth", "thinking", 记.内容) {
		t.Fatal("窗口过后同一内容该放行，否则长任务会被永久吞")
	}
}
