package main

// 提供商键（providers 下那个键名）的规矩，老板 2026-12-12 定：
//   键＝id＋名称 直连（Strata＋8080＝Strata8080）；两处一样只取一份（别拼成 StrataStrata）。
// 这条属于「Pi 这一家的格式」，所以只写在 写Pi配置文件 那一支里——服务端上游交出去的
// 永远是同一份 模型组，各家 harness 自己组合成自己的配置文件。

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// 只填必填项组一家，返回 组自表单 收好的结构。
// 测试端口 名称里第一段数字当端口用；没数字就从号哈希一个，保证用例之间地址不打架。
func 测试端口(号, 名 string) string {
	段 := ""
	for _, 字 := range 名 {
		if 字 >= '0' && 字 <= '9' {
			段 += string(字)
		} else if 段 != "" {
			break
		}
	}
	if len(段) >= 2 {
		if len(段) > 4 {
			段 = 段[:4]
		}
		return 段
	}
	种 := 0
	for _, 字 := range 号 {
		种 = (种*131 + int(字)) % 900
	}
	return fmt.Sprintf("8%d", 种+100)
}

func 键测试组(t *testing.T, 号, 名, 原键 string) *模型组 {
	t.Helper()
	表 := map[string]string{
		// 端口从名称里那串数字来（老板就这么用：名称填 8082）；名称没数字就从号哈希一个，
		// 免得几个用例同地址同模型 ID 被查重拦下——那测的就不是本函数要测的东西了。
		"API地址": "http://127.0.0.1:" + 测试端口(号, 名) + "/v1", "API协议": "openai-completions",
		"名称": 名, "分类名": 号, "API密钥": "k",
		"模型JSON": `[{"id":"m1-` + 号 + `","contextWindow":"256K","maxTokens":"8192"}]`,
	}
	if 原键 != "" {
		表["原提供商ID"] = 原键
	}
	组, 错误 := 组自表单(号, 表)
	if 错误 != nil {
		t.Fatalf("组自表单 该收得下：%v", 错误)
	}
	return 组
}

// 有前缀 盘里是否存在以某串开头的键（map 遍历无序，判「存在」才是对的问法）。
func 有前缀(键们 []string, 前 string) bool {
	for _, 号 := range 键们 {
		if strings.HasPrefix(号, 前) {
			return true
		}
	}
	return false
}

func Test提供商id由分类加端口拼成(t *testing.T) {
	根 := 隔离配置根(t)
	盘键 := func() []string {
		档 := 读档(t, filepath.Join(根, 模型配置文件名))
		提, _ := 档["providers"].(map[string]any)
		出 := []string{}
		for 号 := range 提 {
			出 = append(出, 号)
		}
		return 出
	}

	// ① 两处不一样 → 直连
	if _, 错误 := 写Pi配置文件(键测试组(t, "Strata", "8080", "")); 错误 != nil {
		t.Fatal(错误)
	}
	得 := 盘键()
	if len(得) != 1 || 得[0] != "strata8080" {
		t.Fatalf("id=Strata 名称=8080 该落成 Strata8080，实际 %v", 得)
	}

	// ② 两处一样 → 只取一份
	if _, 错误 := 写Pi配置文件(键测试组(t, "Agnes", "Agnes", "")); 错误 != nil {
		t.Fatal(错误)
	}
	// id ＝分类名＋端口，一律小写，而且**不掺名称**：所以绝不可能出现 agnesagnes 这种拼重复的键
	// ★为什么不是 Join 后判前缀：盘键() 出自 map 遍历，顺序不定——多个键时 agnes 不排第一个就假失败（跑三次挂一次就是它）。
	if 得 = 盘键(); !有前缀(得, "agnes") {
		t.Fatalf("id 该是「分类名（小写）＋端口」：%v", 得)
	}
	for _, 号 := range 得 {
		if strings.Contains(strings.ToLower(号), "agnesagnes") {
			t.Fatalf("名称被掺进 id 了：%v", 得)
		}
	}

	// ③ 名称留空 → 只取 id
	if _, 错误 := 写Pi配置文件(键测试组(t, "只剩号", "", "")); 错误 != nil {
		t.Fatal(错误)
	}
	找到 := false
	for _, 号 := range 盘键() {
		if strings.HasPrefix(号, "只剩号") {
			找到 = true
		}
	}
	if !找到 {
		t.Fatalf("名称留空该拿端口拼成「只剩号＋端口」：%v", 盘键())
	}

	// ④ 名称里带空格（显示名本来就能有空格）→ 拼键时剔掉，而不是把这一家拒了
	if _, 错误 := 写Pi配置文件(键测试组(t, "号合法", "带 空格", "")); 错误 != nil {
		t.Fatalf("名称里的空格该拼键时剔掉，不是一句不合规则拒掉整家：%v", 错误)
	}
	找到 = false
	for _, 号 := range 盘键() {
		if strings.HasPrefix(号, "号合法") {
			找到 = true
		}
	}
	if !找到 {
		t.Fatalf("id 该是「分类名＋端口」：%v", 盘键())
	}
	// 名称不参与 id，只当显示名（Pi 的 name 本来就能带空格），而且原样留着
	提 := 读档(t, filepath.Join(根, 模型配置文件名))["providers"].(map[string]any)
	条, _ := 提["号合法"+测试端口("号合法", "带 空格")].(map[string]any)
	if 条 == nil || 条["name"] != "带 空格" {
		t.Fatalf("名称该原样落进 name：%v", 提)
	}
}

func Test提供商改名后旧键与默认模型都跟着走(t *testing.T) {
	根 := 隔离配置根(t)
	if _, 错误 := 写Pi配置文件(键测试组(t, "Strata", "8080", "")); 错误 != nil {
		t.Fatal(错误)
	}
	文, 错误 := 设默认("strata8080", "m1-Strata")
	if 错误 != nil {
		t.Fatalf("设默认 该成：%v（%s）", 错误, 文)
	}

	// 界面上把 名称 从 8080 改成 8081：交回的原键是 Strata8080
	if _, 错误 := 写Pi配置文件(键测试组(t, "Strata", "8081", "strata8080")); 错误 != nil {
		t.Fatal(错误)
	}
	档 := 读档(t, filepath.Join(根, 模型配置文件名))
	提 := 档["providers"].(map[string]any)
	if _, 在 := 提["strata8080"]; 在 {
		t.Fatal("旧键 Strata8080 还留着：同一家在配置里出现了两遍")
	}
	新, 在 := 提["strata8081"]
	if !在 {
		t.Fatalf("新键 Strata8081 没写出来：%v", 提)
	}
	条 := 新.(map[string]any)
	if 条["chatroomCategory"] != "Strata" {
		t.Fatalf("改名不该把分类弄丢：%v", 条["chatroomCategory"])
	}

	设 := 读档(t, filepath.Join(根, 用户配置文件名))
	if 串, _ := 设["defaultProvider"].(string); 串 != "strata8081" {
		t.Fatalf("settings.json 的 defaultProvider 该跟着换到新键，实际 %v", 设["defaultProvider"])
	}

	// 改名撞车：先真造出一个 甲8081 与 乙 两家，再把 乙 改名成 甲＋8081 → 那个键已有人占 → 拒
	if _, 错误 := 写Pi配置文件(键测试组(t, "甲", "8081", "")); 错误 != nil {
		t.Fatal(错误)
	}
	if _, 错误 := 写Pi配置文件(键测试组(t, "乙", "", "")); 错误 != nil {
		t.Fatal(错误)
	}
	if _, 错误 := 写Pi配置文件(键测试组(t, "甲", "8081", "乙"+测试端口("乙", ""))); 错误 == nil ||
		!strings.Contains(错误.Error(), "已经被另一家占着") {
		t.Fatalf("改名撞上别家的键该拒：%v", 错误)
	}
	if _, 在 := 读档(t, filepath.Join(根, 模型配置文件名))["providers"].(map[string]any)["甲8081"]; !在 {
		t.Fatal("被拒之后 甲8081 那一家不该被动掉")
	}
}

// 模型的身份证是「API 地址＋模型 ID」（老板 2026-12-12）：两个端口挂同一个模型文件是
// 两个模型，该并存；同一个地址同一个 ID 才是重复。
// Test模型重复看十一项全同 钉老板 2026-12-18 定的除重口径：
//
//	**只有界面上那 11 格全一样才算重复**（模型分组／提供商名称／API 地址／API 协议／API 密钥／
//	模型 ID／显示名／上下文窗口／最大输出／推理／图片），「同一个模型 ID」本身不再是判重依据。
//	他的场景：同一个 GGUF 让新旧两版推理框架各跑一个端口，两边报回来的模型 ID 一模一样。
func Test模型重复看十一项全同(t *testing.T) {
	根 := 隔离配置根(t)
	挂 := func(号, 地址, 模型JSON string) error {
		_, 错误 := 存提供商(号, map[string]string{
			"API地址": 地址, "API协议": "openai-completions", "API密钥": "k", "分类名": 号,
			"模型JSON": 模型JSON,
		})
		return 错误
	}
	裸 := `[{"id":"m1","address":"http://127.0.0.1:8079/v1"}]`

	if 错误 := 挂("甲家", "http://127.0.0.1:8079/v1", 裸); 错误 != nil {
		t.Fatal(错误)
	}
	// ① 另一个端口挂着同一个文件：两个进进程、两个上下文，是两个模型，不该拦
	if 错误 := 挂("乙家", "http://127.0.0.1:8082/v1",
		`[{"id":"m1","address":"http://127.0.0.1:8082/v1"}]`); 错误 != nil {
		t.Fatalf("不同端口挂同一个模型文件是两个模型，不该拦：%v", 错误)
	}
	// ② 同地址、同 ID，但**分组不同**：分组是 11 项之一 → 有一项不同 → 放行（旧口径在这儿会拦，
	//    正是老板要清掉的那一条）
	if 错误 := 挂("丙家", "http://127.0.0.1:8079/v1", 裸); 错误 != nil {
		t.Fatalf("同地址但分组不同＝十一项有一项不同，不该拦：%v", 错误)
	}
	// ③ 同一家内两条十一项全同：同一个模型写两遍，拦
	错误 := 挂("甲家", "http://127.0.0.1:8079/v1",
		`[{"id":"m1","address":"http://127.0.0.1:8079/v1"},{"id":"m1","address":"http://127.0.0.1:8079/v1"}]`)
	if 错误 == nil || !strings.Contains(错误.Error(), "十一项完全一样") {
		t.Fatalf("同一家里两条十一项全一样该拦下来：%v", 错误)
	}
	if !strings.Contains(错误.Error(), "m1") {
		t.Fatalf("报错要带上撞的是哪个 ID：%v", 错误)
	}
	// ④ 同一家内同 ID、上下文窗口不同：两个模型，放行（这条以前必被「同一家不能重名」挡死）
	if 错误 := 挂("丁家", "http://127.0.0.1:8079/v1",
		`[{"id":"m1","address":"http://127.0.0.1:8079/v1","contextWindow":"268288"},{"id":"m1","address":"http://127.0.0.1:8079/v1","contextWindow":"200000"}]`); 错误 != nil {
		t.Fatalf("同 ID 但上下文窗口不同＝两个模型，不该拦：%v", 错误)
	}
	// 拦不下不能写坏别人：甲家还是那一条 m1
	提 := 读档(t, filepath.Join(根, 模型配置文件名))["providers"].(map[string]any)
	家, _ := 提["甲家8079"].(map[string]any)
	列, _ := 家["models"].([]any)
	if len(列) != 1 {
		t.Fatalf("甲家该只有一条 m1，实际 %v", 家)
	}
}

// Test同分类各端口互不影响 钉老板 2026-12-12 那个真实场景：同一分类（Strata）下面挂着
// 8079／8080／8082 三个端口，改其中一个 URL 只能动那一组，不能把这一家全带着走——
// 界面上那 11 格各自记录，就是为了这一条。
func Test同分类各端口互不影响(t *testing.T) {
	根 := 隔离配置根(t)
	路 := filepath.Join(根, 模型配置文件名)
	摆 := func(地址们 ...string) error {
		串 := ""
		for i, 地 := range 地址们 {
			if i > 0 {
				串 += ","
			}
			串 += `{"id":"m` + 地[strings.LastIndex(地, ":")+1:] + `","address":"` + 地 + `"}`
		}
		_, 错误 := 存提供商("Strata", map[string]string{
			"API地址": "http://127.0.0.1:8080/v1", "API协议": "openai-completions", "API密钥": "k",
			"分类名": "Strata", "模型JSON": "[" + 串 + "]",
		})
		return 错误
	}
	看 := func() map[string]string {
		出 := map[string]string{}
		for 键, 值 := range 读档(t, 路)["providers"].(map[string]any) {
			条, _ := 值.(map[string]any)
			出[键] = 取串(条["baseUrl"])
		}
		return 出
	}

	if 错误 := 摆("http://127.0.0.1:8079/v1", "http://127.0.0.1:8080/v1", "http://127.0.0.1:8082/v1"); 错误 != nil {
		t.Fatal(错误)
	}
	// 一个分类三个端口 → 配置文件里三条条目（名称留空时拿端口顶，键才不撞）
	盘 := 看()
	for _, 端口 := range []string{"8079", "8080", "8082"} {
		if !strings.Contains(盘["strata"+端口], 端口) {
			t.Fatalf("该有一条 strata%s 指着 %s，实际整盘 %v", 端口, 端口, 盘)
		}
	}
	// 模型级不再各带一份地址：一组一个地址，归提供商条目
	for 键, 值 := range 读档(t, 路)["providers"].(map[string]any) {
		条, _ := 值.(map[string]any)
		for _, 任 := range 模型列表(条) {
			if 取串(任["baseUrl"]) != "" {
				t.Fatalf("%s 的模型级还写了一份地址：%v", 键, 任)
			}
		}
	}

	// 把 8080 那一组换成 9090：另外两组一个字都不该动
	if 错误 := 摆("http://127.0.0.1:8079/v1", "http://127.0.0.1:9090/v1", "http://127.0.0.1:8082/v1"); 错误 != nil {
		t.Fatal(错误)
	}
	盘 = 看()
	if _, 在 := 盘["strata8080"]; 在 {
		t.Fatalf("8080 那一组换了端口，旧条目该摘掉，实际 %v", 盘)
	}
	for _, 端口 := range []string{"8079", "8082"} {
		if !strings.Contains(盘["strata"+端口], 端口) {
			t.Fatalf("改 8080 却动了 %s 这一组：%v", 端口, 盘)
		}
	}
	if !strings.Contains(盘["strata9090"], "9090") {
		t.Fatalf("新端口没落下来：%v", 盘)
	}
}
