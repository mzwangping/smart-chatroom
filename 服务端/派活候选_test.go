// 派活候选与指定档派活的测试（老板 2026-11-28 改的形态：右键「派活」弹一份可挑的列表）。
//
// 要钉住的事实：
//   ① 列出来的是 sessions 下**没被用着**的 .jsonl。占用只看库里那一列：
//      实时会话托管表.智能体状态=0 且 状态>0（＝有效行）就是能挑的（老板 2026-12-03 定的口径）。
//      上一版靠内存托管表＋分配表判：前者是内存表退役漏掉的一处读口，后者只写不删，
//      两道合起来把开发环境的切换列表整页挡成了 0 条；
//   ② 分页稳定：同一秒改过的文件按名排，翻页不会看到重复项或漏项；
//   ③ 点下去那一路重新过闸：目录外、非 .jsonl、不存在的、被人抢先占上的，全部挡住；
//   ④ 指定档派活 挂的是**已有那一行**（会话ID 不变），不是又新建一份。
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 起派活场景 库＋配置＋两张内存表清干净，返回会话目录（造档往这儿写）。
// ★装测试配置 顺手把运行根钉到本测试的临时目录，所以会话目录 必须在它之后才取得到。
func 起派活场景(t *testing.T) string {
	t.Helper()
	t.Cleanup(开测试库(t, false))
	装测试配置(t)
	托管测试重置()
	分配测试重置()
	目录, 错误 := 会话目录()
	if 错误 != nil {
		t.Fatalf("取会话目录失败：%v", 错误)
	}
	return 目录
}

// 造候选档 在会话目录里写一份 .jsonl。改于时间由调用方给——排序轴要能控住。
func 造候选档(t *testing.T, 目录, 名 string, 改于 time.Time) string {
	t.Helper()
	路径 := filepath.Join(目录, 名)
	if 错误 := os.WriteFile(路径, []byte(`{"type":"session","title":"`+名+`"}`+"\n"), 0o644); 错误 != nil {
		t.Fatalf("写候选档 %s 失败：%v", 路径, 错误)
	}
	if 错误 := os.Chtimes(路径, 改于, 改于); 错误 != nil {
		t.Fatalf("改 %s 时间失败：%v", 名, 错误)
	}
	return 路径
}

// 占住 把库里那一行的 智能体状态 拨成 2（忙）并挂上身份。★候选的占用判据就是库里这一列
// （12-03 老板定的口径），所以测试必须写库；而 绑身份 不碰 智能体状态（它不走 改状态 那个出口），
// 拿它造占用等于什么都没造。
func 占住(t *testing.T, 会话ID int, 身份 string) {
	t.Helper()
	写测试托管状态(t, 会话ID, 2, 身份)
}

// 散掉 把那一行拨回「不在线」（智能体状态=0），等价于心跳超时判死之后库里那一格。
func 散掉(t *testing.T, 会话ID int) {
	t.Helper()
	写测试托管状态(t, 会话ID, 0, "")
}

func 写测试托管状态(t *testing.T, 会话ID, 状态 int, 身份 string) {
	t.Helper()
	语句 := fmt.Sprintf("UPDATE %s SET 智能体状态=%d, 身份='%s' WHERE ID=%d;", 托管表名, 状态, 身份, 会话ID)
	错误 := 串行执行("写测试托管状态", func() error { return 数据库_执行(语句) })
	if 错误 != nil {
		t.Fatalf("写测试托管状态失败：%v（%s）", 错误, 语句)
	}
}

func Test派活候选只列没被用着的(t *testing.T) {
	目录 := 起派活场景(t)
	基 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	造候选档(t, 目录, "甲.jsonl", 基)
	乙 := 造候选档(t, 目录, "乙.jsonl", 基.Add(time.Minute))
	造候选档(t, 目录, "丙.txt", 基) // ★不是 .jsonl，永远不该出现

	条, 总数, 错误 := 派活候选(1, 10)
	if 错误 != nil {
		t.Fatalf("派活候选 失败：%v", 错误)
	}
	if 总数 != 2 || len(条) != 2 {
		t.Fatalf("该列 2 条（.txt 不算），实得 总数=%d 当页=%d", 总数, len(条))
	}
	if 条[0].文件 != "test会话/乙.jsonl" {
		t.Errorf("第一页第一条该是刚改过的 乙，实得 %s（排序轴＝修改时间倒序）", 条[0].文件)
	}
	if 条[0].会话ID != 0 || 条[0].名称 != "（未建档）" {
		t.Errorf("没建过档的文件该标 会话ID=0／（未建档），实得 %+v", 条[0])
	}

	// 丁：只给下面那段用——它是「半路那个进程」自己的档（★会话文件全名 有唯一约束，
	// 同一个档不能建两行，所以不能拿 乙 再建一个会话）。
	丁 := 造候选档(t, 目录, "丁.jsonl", 基.Add(-time.Minute))

	// 建个身份占住 乙 → 它得从候选里消失，甲 不受牵连
	ID := 建测试会话(t, 乙, 0)
	if 错误 := 托管预建(); 错误 != nil {
		t.Fatal(错误)
	}
	占住(t, ID, "pi-派活-占用")
	条, 总数, _ = 派活候选(1, 10)
	if 总数 != 2 || strings.Contains(候选名串(条), "乙") {
		t.Fatalf("被进程占着的档（乙）还在候选里：%+v（总数=%d）", 条, 总数)
	}

	// ★占用只看库里那一列：丁 那行状态拨成 2（忙）→ 它得从候选里消失。
	半路ID := 建测试会话(t, 丁, 0)
	占住(t, 半路ID, "pi-派活-半路")
	条, 总数, _ = 派活候选(1, 10)
	if 总数 != 1 || strings.Contains(候选名串(条), "丁") {
		t.Fatalf("状态非 0 的行还被当候选：%+v（总数=%d）", 条, 总数)
	}

	// ★★本轮修的根因之一：分配表 不再参与占用判定。它全项目只写不删（会话流程.go 那条注释
	//   自己写着「将来一并回收」），一份派过的档会被一个早散了的身份永远挡着。同一身份重复点
	//   由 无档派活 那道闸管，不该由候选列表管。
	分配锁.Lock()
	分配表["pi-派活-半路"] = "test会话/甲.jsonl"
	分配锁.Unlock()
	if 条, _, _ := 派活候选(1, 10); !strings.Contains(候选名串(条), "甲") {
		t.Errorf("分配表 不该再挡候选，甲 被它藏了：%+v", 条)
	}

	// 进程散掉（库里 智能体状态 回到 0）→ 它那份档立刻回到候选，不用等任何回收。
	//   这一条就是开发环境那次整页 0 条的反向验证：左栏那几行各自的进程都散了，它们就该全部能挑。
	散掉(t, 半路ID)
	条, 总数, _ = 派活候选(1, 10)
	if !strings.Contains(候选名串(条), "丁") || !strings.Contains(候选名串(条), "甲") {
		t.Fatalf("散掉之后 甲、丁 都该能挑，实得 %+v（总数=%d）", 条, 总数)
	}
}

// 候选名串 把当页文件名拼成一串，断言里一句 Contains 就够，不用处处写循环。
func 候选名串(条 []派活候选行) string {
	出 := ""
	for _, 行 := range 条 {
		出 += 行.文件 + " "
	}
	return 出
}

func Test派活候选分页稳得住(t *testing.T) {
	目录 := 起派活场景(t)
	基 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	for 序 := 0; 序 < 12; 序++ {
		// ★全用同一个 mtime：故意把排序逼到"同一秒按文件名"这一档，看翻页会不会漏项/重复。
		造候选档(t, 目录, "档"+string(rune('a'+序))+".jsonl", 基)
	}
	见 := map[string]bool{}
	for 页 := 1; 页 <= 3; 页++ {
		条, 总数, _ := 派活候选(页, 5)
		if 总数 != 12 {
			t.Fatalf("总数该是 12，实得 %d", 总数)
		}
		该 := 5
		if 页 == 3 {
			该 = 2
		}
		if len(条) != 该 {
			t.Fatalf("第 %d 页该 %d 条，实得 %d", 页, 该, len(条))
		}
		for _, 行 := range 条 {
			if 见[行.文件] {
				t.Fatalf("翻页翻出重复项：%s", 行.文件)
			}
			见[行.文件] = true
		}
	}
	if len(见) != 12 {
		t.Errorf("三页加起来该见全 12 条，实得 %d", len(见))
	}
	if 条, _, _ := 派活候选(9, 5); len(条) != 0 {
		t.Errorf("翻过头该回空列表（界面自己收页码），实得 %d 条", len(条))
	}
	if 条, _, _ := 派活候选(1, 9999); len(条) > 派活候选每页上限 {
		t.Errorf("每页 9999 没夹住，实得 %d 条（上限 %d）", len(条), 派活候选每页上限)
	}
}

func Test派活候选可选挡脏路径(t *testing.T) {
	目录 := 起派活场景(t)
	基 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	好 := 造候选档(t, 目录, "可用.jsonl", 基)

	局外 := filepath.Join(filepath.Dir(目录), "局外.jsonl")
	if 错误 := os.WriteFile(局外, []byte("{}\n"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}

	用例 := []struct{ 入, 该含, 说 string }{
		{"test会话/没有这个文件.jsonl", "不在或不是文件", "目录里根本没有的文件不能派"},
		{"test会话/不是档.txt", "只能派 .jsonl", "非 .jsonl 不能派"},
		{"logs/顺手.jsonl", "不在会话目录", "运行根内、但不在 sessions 里的也不行"},
	}
	for _, 用 := range 用例 {
		路径, 错误 := 派活候选可选(用.入)
		if 错误 == nil {
			t.Errorf("%s：竟然通过了，返回 %q", 用.说, 路径)
			continue
		}
		if !strings.Contains(错误.Error(), 用.该含) {
			t.Errorf("%s：报错没说到点上：%v", 用.说, 错误)
		}
	}
	绝对形态, 错误 := 派活候选可选(好) // 人从界面拿到的是相对串，但绝对串也得能过（历史形态）
	if 错误 != nil {
		t.Fatalf("会话目录里的真文件竟然过不了闸：%v", 错误)
	}
	if 绝对形态 != "test会话/可用.jsonl" {
		t.Errorf("该归一成相对运行根形态，实得 %q", 绝对形态)
	}
}

// Test指定档派活挂的是那一行 端到端：无档条目拿到一份现成档 → 会话ID 就是库里那一行，
// 不是又新建一份；派完它从候选里消失；同身份再派该被挡。
func Test指定档派活挂的是那一行(t *testing.T) {
	目录 := 起派活场景(t)
	基 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	档路径 := 造候选档(t, 目录, "现成档.jsonl", 基)
	已有ID := 建测试会话(t, 档路径, 0)
	改写会话内容(t, 已有ID, "test会话/现成档.jsonl") // 库里早登了这行（真机上启动扫描就是这种）

	身份 := "pi-派活-指定-1-1"
	录 := 新建无档托管(身份)
	if 录.会话ID != 0 {
		t.Fatalf("前提不成立：无档条目该有 会话ID=0，实得 %d", 录.会话ID)
	}

	档, 会话ID, 错误 := 无档派活指定(身份, "test会话/现成档.jsonl")
	if 错误 != nil {
		t.Fatalf("无档派活指定 失败：%v", 错误)
	}
	if 会话ID != 已有ID {
		t.Errorf("挂的应是库里那一行 #%d，实得 #%d（又多建一份？）", 已有ID, 会话ID)
	}
	if 档 != "test会话/现成档.jsonl" {
		t.Errorf("回传的档该是相对形态，实得 %q", 档)
	}
	托管锁.RLock()
	现, _ := 按会话ID取(已有ID)
	文件名 := ""
	带身份 := ""
	if 现 != nil {
		文件名, 带身份 = 现.会话文件全名, 现.身份
	}
	托管锁.RUnlock()
	if 文件名 != "test会话/现成档.jsonl" || 带身份 != 身份 {
		t.Errorf("托管表没挂对：文件=%q 身份=%q", 文件名, 带身份)
	}
	if _, 总数, _ := 派活候选(1, 10); 总数 != 0 {
		t.Errorf("派完的档该从候选里消失，总数仍 %d", 总数)
	}
	if _, _, 错误 := 无档派活指定(身份, "test会话/现成档.jsonl"); 错误 == nil ||
		!strings.Contains(错误.Error(), "不需要派活") {
		t.Errorf("同身份再派该被挡，实得：%v", 错误)
	}
}

// 带登录 给请求挂一个有效身份 Cookie（派活那两个端点都认登录态）。
// 密钥现填一份就行：验身份 只认同一个密钥签出来的串，不要求它是引导生成那份。
func 带登录(t *testing.T, 路径 string, 表单 url.Values) *http.Request {
	t.Helper()
	旧 := 当前密钥区
	当前密钥区 = &密钥区{hmac密钥: "测试密钥-派活"}
	t.Cleanup(func() { 当前密钥区 = 旧 })
	请求 := httptest.NewRequest("POST", 路径, strings.NewReader(表单.Encode()))
	请求.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	请求.AddCookie(&http.Cookie{Name: cookie名, Value: 签名身份(1)})
	return 请求
}

// Test派活候选HTTP回包键名 钉的是跨端那一刀：app.js 里读的是 条/总数/页码/每页 与条目里的
// 名称/文件/大小/改于，服务端写成别的名字 JS 只拿到 undefined，`|| ''` 一兜就当没这回事——
// 界面空白一片、日志一个字不报（待撑 那个坑一模一样，见 交流契约 §3）。
func Test派活候选HTTP回包键名(t *testing.T) {
	目录 := 起派活场景(t)
	造候选档(t, 目录, "甲.jsonl", time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local))

	响 := httptest.NewRecorder()
	处理派活候选(响, 带登录(t, "/派活候选", url.Values{"页码": {"1"}}))
	var 回 map[string]any
	if 错 := json.Unmarshal(响.Body.Bytes(), &回); 错 != nil {
		t.Fatalf("回包解不开：%v → %s", 错, 响.Body.String())
	}
	if 回["状态"] != "ok" {
		t.Fatalf("登录态正常却回了：%s", 响.Body.String())
	}
	for _, 键 := range []string{"状态", "条", "总数", "页码", "每页"} {
		if _, 在 := 回[键]; !在 {
			t.Errorf("回包缺顶层键 %q（app.js 就读这几个）：%s", 键, 响.Body.String())
		}
	}
	条们, _ := 回["条"].([]any)
	if len(条们) != 1 {
		t.Fatalf("该回 1 条，实得 %d", len(条们))
	}
	条 := 条们[0].(map[string]any)
	for _, 键 := range []string{"会话ID", "名称", "文件", "大小", "改于"} {
		if _, 在 := 条[键]; !在 {
			t.Errorf("候选条目缺键 %q：%+v", 键, 条)
		}
	}
	if 条["名称"] != "（未建档）" || 条["文件"] != "test会话/甲.jsonl" {
		t.Errorf("条目内容不对：%+v", 条)
	}

	// 没登录必须挡：这口子能把 sessions 里的档名一页页拖出去
	裸 := httptest.NewRequest("POST", "/派活候选", strings.NewReader("页码=1"))
	裸响 := httptest.NewRecorder()
	处理派活候选(裸响, 裸)
	if 裸响.Code != http.StatusUnauthorized {
		t.Errorf("未登录的 /派活候选 应 401，实得 %d", 裸响.Code)
	}
}

// Test派活HTTP按会话文件选路 钉 处理派活 那道分流：带了 会话文件 走指定、不带走新建，
// 两条路都得到 ok + 会话ID，而且不能是同一条会话（新建那条会多打一个号，本测试不追那个，
// 只钉住“挑的那份必须挂到挑中的那一行”）。
func Test派活HTTP按会话文件选路(t *testing.T) {
	目录 := 起派活场景(t)
	档 := 造候选档(t, 目录, "挑中.jsonl", time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local))
	库里ID := 建测试会话(t, 档, 0)
	改写会话内容(t, 库里ID, "test会话/挑中.jsonl")

	身份 := "pi-派活-http-1-1"
	新建无档托管(身份)

	响 := httptest.NewRecorder()
	处理派活(响, 带登录(t, "/派活", url.Values{"身份": {身份}, "会话文件": {"test会话/挑中.jsonl"}}))
	var 回 map[string]any
	if 错 := json.Unmarshal(响.Body.Bytes(), &回); 错 != nil {
		t.Fatalf("回包解不开：%v → %s", 错, 响.Body.String())
	}
	if 回["状态"] != "ok" {
		t.Fatalf("挑现成的这条竟然没成：%s", 响.Body.String())
	}
	if 会话ID, _ := 回["会话ID"].(float64); int(会话ID) != 库里ID {
		t.Errorf("回包的会话ID 该是挑中那一行 #%d，实得 %v", 库里ID, 回["会话ID"])
	}
	if 文件, _ := 回["会话文件"].(string); 文件 != "test会话/挑中.jsonl" {
		t.Errorf("回包的档不对：%v", 回["会话文件"])
	}

	// 同一条身份再来一次：不该再给档，也不该 500，回 JSON 说清楚
	响 = httptest.NewRecorder()
	处理派活(响, 带登录(t, "/派活", url.Values{"身份": {身份}}))
	if strings.Contains(响.Body.String(), "ok") {
		t.Errorf("已经挂上会话的身份再派活，竟然又 ok：%s", 响.Body.String())
	}
}
