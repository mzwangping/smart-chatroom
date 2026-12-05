// 上报入口回归测试：只测 HTTP 这层的解析与拒绝，接管判定本身在 会话托管_test.go 里。
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func 发上报(表单 url.Values) *httptest.ResponseRecorder {
	请求 := httptest.NewRequest("POST", "/上报", strings.NewReader(表单.Encode()))
	请求.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	响应 := httptest.NewRecorder()
	处理上报(响应, 请求)
	return 响应
}

func Test上报入口(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	托管测试重置()
	ID := 建测试会话(t, 测试档(t, "上报.jsonl"), 4)
	if 错误 := 托管预建(); 错误 != nil {
		t.Fatal(错误)
	}
	身份 := "pi-http-1-1"

	响应 := 发上报(url.Values{"identity": {身份}, "session": {测试档(t, "上报.jsonl")}, "status": {"2"}, "seq": {"1"}})
	if 响应.Code != 200 || !strings.Contains(响应.Body.String(), "ok") {
		t.Fatalf("正常上报应 200 ok，实得 %d %s", 响应.Code, 响应.Body.String())
	}
	if 录 := 取托管(t, ID); 录.智能体状态 != 托管忙 || 录.身份 != 身份 {
		t.Fatalf("HTTP 层收了但没落表：%+v", 录)
	}

	// ★插件报 0 必须拒（0 只能由服务端探测通道写），而且不能把表里的状态改掉
	响应 = 发上报(url.Values{"identity": {身份}, "session": {测试档(t, "上报.jsonl")}, "status": {"0"}, "seq": {"2"}})
	if 响应.Code != http.StatusUnauthorized {
		t.Fatalf("插件上报 0 应被拒（401），实得 %d", 响应.Code)
	}
	if 取托管(t, ID).智能体状态 != 托管忙 {
		t.Fatal("被拒的上报改掉了表里的状态")
	}

	// 中文键也要收：插件那边照方案 §5.2 写中文键是很自然的，不该逼着两边同时改
	响应 = 发上报(url.Values{"身份": {"pi-中文键-2-2"}, "会话文件": {测试档(t, "上报.jsonl")}, "状态": {"1"}, "序号": {"3"}})
	if 响应.Code != 200 {
		t.Fatalf("中文键上报应 200，实得 %d %s", 响应.Code, 响应.Body.String())
	}

	for 形, 表单 := range map[string]url.Values{
		"缺 identity": {"session": {"x"}, "status": {"1"}},
		"status 非整数": {"identity": {"pi-x-3-3"}, "status": {"忙"}},
		"status 越界":  {"identity": {"pi-x-4-4"}, "status": {"9"}},
	} {
		响应 := 发上报(表单)
		if 响应.Code != http.StatusBadRequest && 响应.Code != http.StatusUnauthorized {
			t.Fatalf("%s：应 400/401，实得 %d %s", 形, 响应.Code, 响应.Body.String())
		}
	}

	// seq 缺失/非法 → 按 0 处理（放弃乱序保护但照样收），不能让插件因为少带一个字段就喂不进状态
	响应 = 发上报(url.Values{"identity": {身份}, "session": {测试档(t, "上报.jsonl")}, "status": {"3"}})
	if 响应.Code != 200 {
		t.Fatalf("缺 seq 应仍接受，实得 %d %s", 响应.Code, 响应.Body.String())
	}
	if 取托管(t, ID).智能体状态 != 托管待用户审 {
		t.Fatal("缺 seq 的上报没落表")
	}
}

// Test上报带正文即发言 唯一通道：同一条上报既刷状态又落一条发言；重发同一句不多行。
func Test上报带正文即发言(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	装测试配置(t)
	托管测试重置()

	档, 会话ID, 错误 := 新建会话文件("带正文的会话", 4, 0)
	if 错误 != nil {
		t.Fatal(错误)
	}
	发 := func(正文 string) int {
		t.Helper()
		表单 := url.Values{"identity": {"pi-正文-777-777"}, "session": {档}, "status": {"2"}, "seq": {"1"}}
		表单.Set("body", 正文)
		请求 := httptest.NewRequest("POST", "/上报", strings.NewReader(表单.Encode()))
		请求.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		响应 := httptest.NewRecorder()
		处理上报(响应, 请求)
		if 响应.Code != 200 {
			t.Fatalf("上报应 200，实得 %d：%s", 响应.Code, 响应.Body.String())
		}
		回 := map[string]any{}
		if 错误 := json.Unmarshal(响应.Body.Bytes(), &回); 错误 != nil {
			t.Fatal(错误)
		}
		号, _ := 回["发言ID"].(float64)
		if 号 == 0 {
			t.Fatalf("响应里没带 发言ID：%s", 响应.Body.String())
		}
		_ = 会话ID
		return int(号)
	}
	甲 := 发("Pi 说的第一句")
	乙 := 发("Pi 说的第二句")
	if 乙 <= 甲 {
		t.Fatalf("第二条的发言号应比第一条大：%d %d", 甲, 乙)
	}
	丙 := 发("Pi 说的第一句") // 断线重发：同内容被 同内容顶回 顶回原行，不该多一行
	if 丙 != 甲 {
		t.Errorf("重发应该拿回原发言号 %d，实得 %d → 多插了一行", 甲, 丙)
	}
	条目s, _, 错误 := 拉增量(4, 0, 0)
	if 错误 != nil {
		t.Fatal(错误)
	}
	// ★这里**不钉顺序**：同内容顶回 会把重发那句的 时间 顶到当前（发言.go 开头就写着：ID 只代表
	//   「第一次说」，时间才代表「最后一次说」），于是 拉增量（时间 ASC, ID ASC）在跨毫秒时会把
	//   「第一句」排到最后。原先那句「条目s[0] 必须是第一句」只在三次插入落在同一毫秒时才成立，
	//   跨毫秒就随机挂（2026-11-28 实测：五轮里挂一轮）。改按内容取行来断言，钉该钉的东西。
	按内容 := map[string]发言条目{}
	for _, 条 := range 条目s {
		按内容[条.内容] = 条
	}
	if len(条目s) != 2 || len(按内容) != 2 {
		t.Fatalf("主题里该有两条不同的发言（重发不许多插行）：%+v", 条目s)
	}
	重发那条, 有 := 按内容["Pi 说的第一句"]
	if !有 || 重发那条.ID != int64(甲) {
		t.Fatalf("重发该复用原行：要找 #%d「Pi 说的第一句」，实得 %+v", 甲, 条目s)
	}
	if 另一条 := 按内容["Pi 说的第二句"]; 另一条.ID != int64(乙) {
		t.Errorf("第二条应是 #%d，实得 %+v", 乙, 另一条)
	}
	if 重发那条.用户ID != 0 || 重发那条.会话ID != 会话ID {
		t.Errorf("插件上报的发言 用户ID 该是 0（没有人说过这句）并带上会话ID：%+v", 重发那条)
	}
	if 重发那条.主题ID != 4 {
		t.Errorf("主题是从托管记录反查的，应为 4，实得 %d", 重发那条.主题ID)
	}
}

// Test上报下行键名契约 钉死服务端发给插件的两个下行键名，顺带钉住「撤回通知真的会下来」。
//
// ★为什么值得单独立一条：跨语言的 JSON 键名不受任何一侧编译器/类型检查保护。插件那边
//
//	曾把 待撤 写成 待撑（撤→撑 掉包污染，见 交接.md §4-5），JS 读不存在的键只得到
//	undefined，`|| []` 一兜就当没这回事——撤回静默空转，日志一个字都没有，网页上每条
//	撤回都卡在 -1。服务端这边同样可能被人改名，所以两边各一条测试钉着：
//	这条钉服务端必须发 待发/待撤；客户端那条（tmp/测注入.mjs）钉插件必须读这两个。
func Test上报下行键名契约(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	托管测试重置()
	档 := 测试档(t, "下行契约.jsonl")
	ID := 建测试会话(t, 档, 4)
	if 错误 := 托管预建(); 错误 != nil {
		t.Fatal(错误)
	}
	身份 := "pi-xieyue-1-1"
	报 := func(序 string) *httptest.ResponseRecorder {
		return 发上报(url.Values{"identity": {身份}, "session": {档}, "status": {"1"}, "seq": {序}})
	}

	// 先把身份挂上这条会话：没有托管记录时 处理上报 整段下发都不走（if 有），
	// 拿到的回包压根没有 待发/待撤，键名断言会假绿。
	if 响应 := 报("1"); 响应.Code != 200 {
		t.Fatalf("首次上报应 200，实得 %d %s", 响应.Code, 响应.Body.String())
	}

	// 甲：网页刚发的一句（状态 1）→ 该出现在 待发；乙：已挂起撤回（状态 -1）→ 该出现在 待撤
	甲, 错误 := 发言入库(ID, 1, "网页发的话")
	if 错误 != nil {
		t.Fatal(错误)
	}
	乙, 错误 := 发言入库(ID, 1, "这句要撤回")
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 结局, 错误 := 请求撤回(乙); 错误 != nil || 结局 != 撤回已挂起 {
		t.Fatalf("乙 应挂起撤回，实得 %d / %v", 结局, 错误)
	}

	响应 := 报("2")
	正文 := 响应.Body.String()
	if 响应.Code != 200 {
		t.Fatalf("第二次上报应 200，实得 %d %s", 响应.Code, 正文)
	}
	// ★整串里不许出现掉包键名：冒出来就说明有人把某一侧写歪了
	if strings.Contains(正文, "待撑") {
		t.Fatalf("回包里出现掉包键名 待撑（服务端自己发错了）：%s", 正文)
	}
	var 回 map[string]any
	if 错误 := json.Unmarshal([]byte(正文), &回); 错误 != nil {
		t.Fatalf("回包不是合法 JSON：%v %s", 错误, 正文)
	}
	抠ID := func(键 string) map[int64]bool {
		组, 有 := 回[键].([]any)
		if !有 {
			t.Fatalf("回包缺键 %q（插件读不存在的键只得到 undefined，静默不报）：%s", 键, 正文)
		}
		出 := map[int64]bool{}
		for _, 项 := range 组 {
			if 条, 是对象 := 项.(map[string]any); 是对象 {
				if 号, 是数 := 条["ID"].(float64); 是数 {
					出[int64(号)] = true
				}
			}
		}
		return 出
	}
	待发, 待撤 := 抠ID("待发"), 抠ID("待撤")
	if !待发[甲] {
		t.Errorf("网页发的发言#%d 没进 待发（模型永远收不到这句）：%v", 甲, 待发)
	}
	if !待撤[乙] {
		t.Errorf("挂起撤回的发言#%d 没进 待撤（撤回永远停在 -1）：%v", 乙, 待撤)
	}

	// 再报一次：甲 已被原子置 2，不该重投；待撤 不看游标，掉线重来还拿得到
	if 第二次 := 抠ID2(t, 报("3").Body.String()); 第二次[甲] {
		t.Errorf("发言#%d 已投递（2）还留在 待发 里，插件会重复喂给模型", 甲)
	}
	if 待撤二次 := 抠ID2(t, 报("4").Body.String()); !待撤二次[乙] {
		t.Errorf("待撤 该不看游标、下次心跳还能拿到：%v", 待撤二次)
	}
}

// 抠ID2 只从 待撤 里抠 ID，供上面重复心跳那段用。
func 抠ID2(t *testing.T, 正文 string) map[int64]bool {
	t.Helper()
	var 回 map[string]any
	if 错误 := json.Unmarshal([]byte(正文), &回); 错误 != nil {
		t.Fatalf("回包不是合法 JSON：%v %s", 错误, 正文)
	}
	出 := map[int64]bool{}
	for _, 项 := range 回["待撤"].([]any) {
		if 条, 是对象 := 项.(map[string]any); 是对象 {
			if 号, 是数 := 条["ID"].(float64); 是数 {
				出[int64(号)] = true
			}
		}
	}
	return 出
}
