package main

// 交流契约的护栏测试（2026-11-24）
//
// 只测不碰数据库的那一层：上行解析、应答形状。
// 为什么盯这两样：老板把插件收敛成「一个通道、一个函数」，服务端对等口叫 交流。
// 通道只有一个，就意味着**解析错一次、少一个键，全线一起坏**——所以把"键必须恒在"
// 和"老插件的两副面孔还得能吃"钉成测试，而不是写在注释里等人自觉。

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// 打表单 造一个 x-www-form-urlencoded 的 POST，跟插件 fetch 出来的形状一致。
func 打表单(键值 map[string]string) *http.Request {
	值 := url.Values{}
	for 键, v := range 键值 {
		值.Set(键, v)
	}
	请求, _ := http.NewRequest("POST", "/上报", strings.NewReader(值.Encode()))
	请求.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	return 请求
}

// Test应答恒含全部键 —— 交流 的应答是固定形状：没值也要给空值。
// 少一个键，插件那边就得写 if (回.待发) 这种判断，而 待发 是「取走不是看一眼」，
// 判断一漏就把发言永久卡在「已投递」。所以键齐不齐必须钉住，不能靠人记。
func Test应答恒含全部键(t *testing.T) {
	必须 := []string{"状态", "原因", "会话ID", "会话文件", "pid", "发言ID", "待发", "待撤", "md5", "滚屏", "选中", "改名", "停止", "退出", "切档"}
	回 := 空应答()
	for _, 键 := range 必须 {
		值, 在 := 回[键]
		if !在 {
			t.Errorf("应答缺键 %q —— 插件那边判空就会漏东西", 键)
			continue
		}
		if 值 == nil {
			t.Errorf("应答键 %q 是 nil，应当给空值（空串/0/空数组）", 键)
		}
	}
	// 待发／待撤 必须是切片：给 null 会让插件的 for...of 直接抛。
	for _, 键 := range []string{"待发", "待撤"} {
		列, 是列 := 回[键].([]any)
		if !是列 {
			t.Errorf("应答键 %q 应当是切片，实得 %T", 键, 回[键])
			continue
		}
		if len(列) != 0 {
			t.Errorf("应答键 %q 空应答里应当是空数组，实得 %d 项", 键, len(列))
		}
	}
	体 := string(应答JSON(回))
	for _, 键 := range 必须 {
		if !strings.Contains(体, `"`+键+`"`) {
			t.Errorf("序列化后丢了键 %q：%s", 键, 体)
		}
	}
}

// Test上行三副面孔都解得开 —— 扩展目录里那份插件是 一键安装.bat 装的，
// 没装上的机器还在发老格式；服务端一旦因为「固定模式」把老格式 400 掉，
// 复现的就是「pi 活着但网页永远不在线」那个老坑。所以老形状必须继续吃下。
func Test上行三副面孔都解得开(t *testing.T) {
	用例 := []struct {
		名   string
		表单  map[string]string
		要有收 bool
	}{
		{
			名:   "最老：只有身份与状态（无 seq、无回执）",
			表单:  map[string]string{"identity": "probe-老格式", "status": "1"},
		},
		{
			名: "老插件那副：带 seq 与三串回执",
			表单: map[string]string{"identity": "probe-老", "status": "2", "seq": "7",
				"used": "11,12", "retracted": "13", "retract_fail": "14"},
		},
		{
			名: "新通道这副：全键必带，含 received 与实际档",
			表单: map[string]string{"identity": "probe-新", "status": "2", "seq": "9",
				"used": "1,2", "received": "3,4", "sessionFileReal": `C:\x\y.jsonl`,
				"session": "sessions/z.jsonl"},
			要有收: true,
		},
	}
	for _, 用 := range 用例 {
		// 协议层两段都要过：先把表单解成中文键内容表（流入数据），再收成强类型。
		流入, 错 := 解流入数据(打表单(用.表单))
		if 错 != nil {
			t.Errorf("%s：被拒了 →%v（老副本会集体掉线）", 用.名, 错)
			continue
		}
		if _, 没身份 := 流入["身份"].(string); !没身份 {
			t.Errorf("%s：流入数据 里的 \"身份\" 解不出来，协议层就不能按键解析了", 用.名)
		}
		来, 错 := 转上报请求(流入)
		if 错 != nil {
			t.Errorf("%s：收成强类型失败 →%v", 用.名, 错)
			continue
		}
		if 用.要有收 && len(来.已收) != 2 {
			t.Errorf("%s：received 没读进来，已收=%v —— 这个键插件一直在发，服务端别再接不到", 用.名, 来.已收)
		}
		if 用.名 == "最老：只有身份与状态（无 seq、无回执）" && 来.状态 != 1 {
			t.Errorf("%s：状态=%d 期望 1", 用.名, 来.状态)
		}
	}
}

// Test缺身份仍然拒 —— 唯一通道意味着身份是全线唯一的认领依据，缺了必须当场挡下，
// 不能放过去建出一份对不上号的托管记录。
func Test缺身份仍然拒(t *testing.T) {
	if _, 错 := 解流入数据(打表单(map[string]string{"status": "1"})); 错 == nil {
		t.Error("缺 identity 竟然解通过了")
	}
	// 表单能过（比如测试台手接内容表）也不能过：转上报请求 是第二道闸
	if _, 错 := 转上报请求(流入数据{"智能体状态": 1}); 错 == nil {
		t.Error("内容表里没 身份 竟然收通过了")
	}
	if _, 错 := 解流入数据(打表单(map[string]string{"identity": "probe-x", "status": "非数字"})); 错 == nil {
		t.Error("status 不是整数竟然解通过了")
	}
}
