package main

// 模型设置的回归（老板 2026-12-05 令：设置里做一张给 Pi 配模型的卡片，参考 DeepSeek Harness）。
// ★钉住五条最容易出事、出了事最难看的：
//   ① 界面上没摆的字段（compat/cost/…）不能因为保存一次就被人悄悄擦掉；
//   ② apiKey 永不出服务端（界面上那一格永远是空的，留空保存＝不动）；
//   ③ 写盘只认 models.json / settings.json 两个名字，且落在摸到的配置根里；
//   ④ 写之前必须有备份，备份失败就不写；
//   ⑤ 探测/测试按端点自己报的容量与模态回给界面（8080 那台 llama.cpp router 报得很全）。
// ★所有用例都把 PI_CODING_AGENT_DIR / USERPROFILE / Pi插件区 指到 t.TempDir()，
//   绝不往真机的 pi 配置根写一个字节——写坏了老板的 Pi 就起不来了。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 隔离配置根 造一个像样的 pi 配置根并让 找Pi配置根 只摸到它。返回该目录。
func 隔离配置根(t *testing.T) string {
	t.Helper()
	根 := t.TempDir()
	if 错误 := os.WriteFile(filepath.Join(根, 用户配置文件名), []byte(`{}`), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	t.Setenv("PI_CODING_AGENT_DIR", 根)
	t.Setenv("USERPROFILE", filepath.Join(根, "没装pi的用户"))
	if 运行配置 != nil {
		运行配置.值["Pi配置根"] = ""
		运行配置.值["Pi插件区"] = ""
	}
	Pi配置根缓存 = nil
	插件区缓存 = nil
	t.Cleanup(func() { Pi配置根缓存 = nil })
	return 根
}

func Test容量数字认K与M(t *testing.T) {
	对 := func(文, 期望 string) {
		t.Helper()
		得, 错误 := 容量数字(文)
		if 错误 != nil || fmt.Sprint(得) != 期望 {
			t.Fatalf("「%s」应得 %s，实际 %d / %v", 文, 期望, 得, 错误)
		}
	}
	对("268288", "268288")
	对("256K", "262144")
	对("1m", "1048576")
	对(" 128 k ", "131072")
	对("268280 tokens", "268280")
	对("", "0") // 留空＝不写这一项，交给端点或 pi 的缺省
	错 := func(文 string) {
		t.Helper()
		if _, 错误 := 容量数字(文); 错误 == nil {
			t.Fatalf("「%s」该报错，却放过去了", 文)
		}
	}
	错("零")
	错("0")
	错("-5")
	错("K")
}

func TestURL与协议与号像话(t *testing.T) {
	if 错误 := 看URL像话("http://127.0.0.1:8080/v1"); 错误 != nil {
		t.Fatalf("本地端点该通过：%v", 错误)
	}
	for _, 坏 := range []string{"", "127.0.0.1:8080", "file:///C:/x", "http://", "http://a b/v1"} {
		if 错误 := 看URL像话(坏); 错误 == nil {
			t.Fatalf("「%s」该被挡在外面", 坏)
		}
	}
	for _, 好 := range []string{"local8080", "a", "a.b_c-d1"} {
		if !提供商号正则.MatchString(好) {
			t.Fatalf("%s 该算合法标识", 好)
		}
	}
	for _, 坏 := range []string{"Local", "8080x", "有中文", "a b", "", "-x"} {
		if 提供商号正则.MatchString(坏) {
			t.Fatalf("「%s」不该算合法 Provider ID", 坏)
		}
	}
}

func Test端点候选补v1(t *testing.T) {
	列 := 端点候选("http://127.0.0.1:8080/v1", "/models")
	if 列[0] != "http://127.0.0.1:8080/v1/models" {
		t.Fatalf("baseUrl 已带 /v1，第一个候选不该再插一层：%v", 列)
	}
	列 = 端点候选("https://gw.example.com", "/chat/completions")
	有 := strings.Join(列, "|")
	for _, 该有 := range []string{"https://gw.example.com/chat/completions", "https://gw.example.com/v1/chat/completions"} {
		if !strings.Contains(有, 该有) {
			t.Fatalf("%v 里该有 %s", 列, 该有)
		}
	}
	if len(列) != 2 {
		t.Fatalf("去重后该只剩两个：%v", 列)
	}
}

// ① 界面只摆六个字段，磁盘上那一条却可能带着 compat/cost/samplingParams。
// 保存一次就擦掉别人的调好的兼容开关与计价，是最不可接受的一种 bug。
func Test合并模型保住界面上没摆的字段(t *testing.T) {
	磁盘 := []any{
		map[string]any{"id": "留着的", "contextWindow": float64(128000),
			"compat": map[string]any{"thinkingFormat": "qwen"},
			"cost":   map[string]any{"input": float64(0.1)}},
		map[string]any{"id": "要删的"},
	}
	交 := `[{"id":"留着的","name":"显示名","contextWindow":"256K","maxTokens":"8192","reasoning":"1","input":"image"},
	        {"id":"新增的","name":"","contextWindow":"","maxTokens":"","reasoning":"","input":""}]`
	出, 错误 := 合并模型(磁盘, 交)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if len(出) != 2 {
		t.Fatalf("该剩 2 条（要删的那条真没了），实际 %d：%v", len(出), 出)
	}
	头 := 出[0].(map[string]any)
	if 头["name"] != "显示名" || 头["contextWindow"] != int64(262144) || 头["maxTokens"] != int64(8192) {
		t.Fatalf("界面上摆的字段没写进去：%v", 头)
	}
	if 头["reasoning"] != true {
		t.Fatalf("推理该打开：%v", 头)
	}
	if fmt.Sprint(头["input"]) != "[text image]" {
		t.Fatalf("图片输入没写对：%v", 头["input"])
	}
	if 兼容, 在 := 头["compat"].(map[string]any); !在 || 兼容["thinkingFormat"] != "qwen" {
		t.Fatalf("compat 被擦掉了：%v", 头)
	}
	if 价, 在 := 头["cost"].(map[string]any); !在 || 价["input"] != float64(0.1) {
		t.Fatalf("cost 被擦掉了：%v", 头)
	}
	尾 := 出[1].(map[string]any)
	if 尾["id"] != "新增的" {
		t.Fatalf("新增条目位置不对：%v", 尾)
	}
	if _, 在 := 尾["contextWindow"]; 在 {
		t.Fatalf("没填的字段不该写个 0 进去：%v", 尾)
	}
}

func Test合并模型的拒绝(t *testing.T) {
	if _, 错误 := 合并模型(nil, `[{"id":""}]`); 错误 == nil || !strings.Contains(错误.Error(), "没填模型 ID") {
		t.Fatalf("空模型 ID 该点名第几行：%v", 错误)
	}
	if _, 错误 := 合并模型(nil, `[{"id":"a"},{"id":"a"}]`); 错误 == nil || !strings.Contains(错误.Error(), "重复") {
		t.Fatalf("重复 ID 该报错：%v", 错误)
	}
	if _, 错误 := 合并模型(nil, `[{"id":"a","contextWindow":"很多"}]`); 错误 == nil ||
		!strings.Contains(错误.Error(), "第 1 行") {
		t.Fatalf("坏容量该点名是哪一行：%v", 错误)
	}
	// 没交模型列表＝保持磁盘那一份不动（脚本只改地址时走这条）
	留, 错误 := 合并模型([]any{map[string]any{"id": "老"}}, "")
	if 错误 != nil || len(留) != 1 {
		t.Fatalf("没交列表该原样保留：%v / %v", 留, 错误)
	}
}

// ② apiKey 与 headers 不出服务端：界面只拿到一句状态说明。
func Test密钥从不出服务端(t *testing.T) {
	条 := map[string]any{"id": "x", "apiKey": "sk-abcdef123456", "headers": map[string]any{"X-A": "b"}}
	剔敏感(条)
	if _, 在 := 条["apiKey"]; 在 {
		t.Fatal("apiKey 还留着")
	}
	if _, 在 := 条["headers"]; 在 {
		t.Fatal("headers 还留着")
	}
	if 条["有自定义请求头"] != true {
		t.Fatalf("该给个「有自定义请求头」的提示：%v", 条)
	}
	串 := fmt.Sprint(条["密钥状态"])
	// 老板 2026-12-04 令：那一格里有密钥就摆 8 个星——所以状态文案连尾巴和长度都不许露，
	// 界面只需要知道“有”还是“没有”，内容由下面的 有密钥 布尔来说。
	if strings.Contains(串, "abcdef") || strings.Contains(串, "3456") || strings.Contains(串, "15 字") {
		t.Fatalf("密钥状态一个字的内容都不该带：%s", 串)
	}
	if 串 != "已配置（明文）" {
		t.Fatalf("明文密钥的状态该是「已配置（明文）」，实际 %s", 串)
	}
	if 条["有密钥"] != true {
		t.Fatalf("该交回「有密钥」布尔给界面摆星号：%v", 条["有密钥"])
	}
	四种 := []struct{ 值, 该有 string }{
		{"", "未配置"},
		{"$MY_KEY", "环境变量"},
		{"!Get-Key", "命令现取输出"},
		{"短", "已配置（明文）"},
	}
	for _, 项 := range 四种 {
		串 := 密钥状态(项.值)
		if !strings.Contains(串, 项.该有) {
			t.Fatalf("密钥 %q 的状态该含「%s」，实际 %s", 项.值, 项.该有, 串)
		}
		// !命令 里面往往就写着真密钥，命令内容也不能上界面。
		if strings.Contains(串, "Get-Key") || (项.值 == "短" && strings.Contains(串, "短")) {
			t.Fatalf("命令内容与密钥值本身都不该出现在状态里：%s", 串)
		}
	}
}

// ③ 只认两个文件名，且必须落在摸到的配置根里。
func Test只让写那两个文件(t *testing.T) {
	根 := 隔离配置根(t)
	落, 错误 := pi配置文件闸(模型配置文件名)
	if 错误 != nil || 落 != 真实路径(filepath.Join(根, 模型配置文件名)) {
		t.Fatalf("models.json 该落在 %s：%s / %v", 根, 落, 错误)
	}
	for _, 坏 := range []string{"auth.json", "extensions/x.ts", "SYSTEM.md", "index.ts", "", "models.json.bak"} {
		if 落, 错误 := pi配置文件闸(坏); 错误 == nil {
			t.Fatalf("「%s」不该能写，却给了 %s", 坏, 落)
		}
	}
	// 拖 `..` 进来不是绕到外面去，而是被 filepath.Base 折回白名单里那个名字 ——
	// 落点永远在配置根内，这正是闸门要的（比放一个“路径看起来合法”的怪东西好推演）。
	逃, 错误 := pi配置文件闸("../../settings.json")
	if 错误 != nil || 逃 != 真实路径(filepath.Join(根, 用户配置文件名)) {
		t.Fatalf("`..` 该被折回配置根内的 settings.json：%s / %v", 逃, 错误)
	}
	// 配置根空目录（没有 settings/models/auth.json，也没有 extensions）＝不算配置根
	空 := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", 空)
	Pi配置根缓存 = nil
	if 配置根有货(空) {
		t.Fatal("空目录不该被当成 pi 配置根")
	}
}

// ④ 存一家本地端点：字段写对、密钥留空不动、勾清除才删、写前必留备份。
func Test存提供商写盘与备份(t *testing.T) {
	根 := 隔离配置根(t)
	路 := filepath.Join(根, 模型配置文件名)
	先 := `{"$schema":"https://pi.dev/schemas/models.schema.json","providers":{"旧家":{
	  "baseUrl":"http://x/v1","api":"openai-completions","apiKey":"keepme","models":[{"id":"m1","compat":{"thinkingFormat":"qwen"}}]}}}`
	if 错误 := os.WriteFile(路, []byte(先), 0o644); 错误 != nil {
		t.Fatal(错误)
	}

	文, 错误 := 存提供商("local8080", map[string]string{
		"名称": "本机 8080", "API地址": "http://127.0.0.1:8080/v1/", "API协议": "openai-completions",
		"API密钥": "local", "模型JSON": `[{"id":"qwen3","contextWindow":"268288","maxTokens":"268280","input":"image","reasoning":"1"}]`,
	})
	if 错误 != nil {
		t.Fatal(错误)
	}
	if !strings.Contains(文, "已新增") || !strings.Contains(文, "1 个模型") {
		t.Fatalf("文案没交代清楚：%s", 文)
	}
	档 := 读档(t, 路)
	家 := 档["providers"].(map[string]any)["local8080"].(map[string]any)
	if 家["baseUrl"] != "http://127.0.0.1:8080/v1" {
		t.Fatalf("地址尾巴该去掉一个斜杠：%v", 家["baseUrl"])
	}
	if 家["apiKey"] != "local" || 家["name"] != "本机 8080" {
		t.Fatalf("名称或密钥没写进去：%v", 家)
	}
	任 := 家["models"].([]any)[0].(map[string]any)
	// JSON 里的数字读回来就是 float64，这里要验的是“落盘的是纯数字、不是 256K 这种字符串”
	if 任["contextWindow"] != float64(268288) || 任["maxTokens"] != float64(268280) {
		t.Fatalf("容量没落成数字：%#v", 任)
	}
	// $schema 与别人那一家都得还在
	if 档["$schema"] == nil {
		t.Fatal("$schema 丢了")
	}
	旧家 := 档["providers"].(map[string]any)["旧家"].(map[string]any)
	if 旧家["apiKey"] != "keepme" {
		t.Fatalf("动了别人的提供商：%v", 旧家)
	}
	旧任 := 旧家["models"].([]any)[0].(map[string]any)
	if 旧任["compat"] == nil {
		t.Fatalf("没被编辑那一条的 compat 该原样留着：%v", 旧任)
	}
	// 备份：写了 models.json 就该有一份 .备份-模型设置\models.json.<时间戳>
	备 := 备份清单(t, 根, 模型配置文件名)
	if len(备) != 1 || !strings.Contains(string(读备份(t, filepath.Join(根, 模型备份目录名, 备[0]))), "keepme") {
		t.Fatalf("备份该有一份且带原内容：%v", 备)
	}

	// 密钥留空＝不动；勾「-」＝删
	if _, 错误 := 存提供商("local8080", map[string]string{
		"API地址": "http://127.0.0.1:8080/v1", "API协议": "openai-completions", "API密钥": "",
	}); 错误 != nil {
		t.Fatal(错误)
	}
	家 = 读档(t, 路)["providers"].(map[string]any)["local8080"].(map[string]any)
	if 家["apiKey"] != "local" {
		t.Fatalf("留空保存把已存密钥弄没了：%v", 家)
	}
	if _, 错误 := 存提供商("local8080", map[string]string{
		"API地址": "http://127.0.0.1:8080/v1", "API协议": "openai-completions", "API密钥": "-",
	}); 错误 != nil {
		t.Fatal(错误)
	}
	家 = 读档(t, 路)["providers"].(map[string]any)["local8080"].(map[string]any)
	if _, 在 := 家["apiKey"]; 在 {
		t.Fatalf("勾了清除还留着密钥：%v", 家)
	}

	// 备份目录被一个同名普通文件占住 → 备份写不进去 → 必须拒写，不能裸奔
	原样, 错误 := os.ReadFile(路)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.MkdirAll(filepath.Join(根, 模型备份目录名), 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.RemoveAll(filepath.Join(根, 模型备份目录名)); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.WriteFile(filepath.Join(根, 模型备份目录名), []byte("挡路的文件"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if _, 错误 := 存提供商("写不进去", map[string]string{
		"API地址": "http://x/v1", "API协议": "openai-completions", "API密钥": "k",
		"模型JSON": `[{"id":"m"}]`,
	}); 错误 == nil {
		t.Fatal("备份写不进去时应该拒写")
	}
	if 现, 错误 := os.ReadFile(路); 错误 != nil || string(现) != string(原样) {
		t.Fatal("拒写就不能碰 models.json 一个字节")
	}
}

func Test坏JSON绝不当空档写回(t *testing.T) {
	根 := 隔离配置根(t)
	路 := filepath.Join(根, 模型配置文件名)
	if 错误 := os.WriteFile(路, []byte(`{"providers": `), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if _, 错误 := 存提供商("x", map[string]string{"API地址": "http://x/v1", "API协议": "openai-completions",
		"API密钥": "k", "模型JSON": `[{"id":"m"}]`}); 错误 == nil {
		t.Fatal("models.json 是坏 JSON 时绝不能当空档覆盖掉")
	}
	留, 错误 := os.ReadFile(路)
	if 错误 != nil || string(留) != `{"providers": ` {
		t.Fatalf("坏文件被改了：%q", 留)
	}
	// BOM 与空文件都得认（记事本存出来的常见形状）
	os.WriteFile(路, append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"providers":{"a":{"baseUrl":"http://a/v1"}}}`)...), 0o644)
	if _, 错误 := 存提供商("b", map[string]string{"API地址": "http://b/v1", "API协议": "openai-completions",
		"API密钥": "k", "模型JSON": `[{"id":"m"}]`}); 错误 != nil {
		t.Fatal(错误)
	}
	if len(读档(t, 路)["providers"].(map[string]any)) != 2 {
		t.Fatal("带 BOM 的原内容该被读进来并保住")
	}
}

// ⑤ 设默认 / 删提供商 的连带账：默认指向被删的提供商时必须一起清掉。
func Test删提供商连带默认(t *testing.T) {
	根 := 隔离配置根(t)
	设路 := filepath.Join(根, 用户配置文件名)
	if 错误 := os.WriteFile(设路, []byte(`{"defaultProvider":"local8080","defaultModel":"qwen3","theme":"dark"}`), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if _, 错误 := 存提供商("local8080", map[string]string{"API地址": "http://127.0.0.1:8080/v1",
		"API协议": "openai-completions", "API密钥": "local", "模型JSON": `[{"id":"qwen3"},{"id":"别的"}]`}); 错误 != nil {
		t.Fatal(错误)
	}
	文, 错误 := 设默认("local8080", "qwen3")
	if 错误 != nil || !strings.Contains(文, "已把") {
		t.Fatalf("设默认没成：%s / %v", 文, 错误)
	}
	设 := 读档(t, 设路)
	if 设["defaultProvider"] != "local8080" || 设["defaultModel"] != "qwen3" || 设["theme"] != "dark" {
		t.Fatalf("settings.json 没写对或擦了别的设置：%v", 设)
	}
	if _, 错误 := 设默认("local8080", "没这个"); 错误 == nil {
		t.Fatal("设一个不存在的模型该拦住")
	}
	文, 错误 = 删提供商("local8080")
	if 错误 != nil {
		t.Fatal(错误)
	}
	if !strings.Contains(文, "默认模型") {
		t.Fatalf("默认原本指着它，文案该说清一起清了：%s", 文)
	}
	设 = 读档(t, 设路)
	if 设["defaultProvider"] != nil || 设["defaultModel"] != nil || 设["theme"] != "dark" {
		t.Fatalf("默认没清干净或误伤了别的设置：%v", 设)
	}
	// 只是改过地址的内置提供商（没有 models）：删＝还原，不是把内置提供商整条抹掉
	if _, 错误 := 存提供商("anthropic", map[string]string{"API地址": "https://proxy.example/v1"}); 错误 != nil {
		t.Fatalf("内置提供商该能只改地址：%v", 错误)
	}
	文, 错误 = 删提供商("anthropic")
	if 错误 != nil || !strings.Contains(文, "已还原") {
		t.Fatalf("删内置提供商的覆盖项要说清是还原：%s / %v", 文, 错误)
	}
}

func Test读模型配置剔敏感并排默认在前(t *testing.T) {
	根 := 隔离配置根(t)
	if 错误 := os.WriteFile(filepath.Join(根, 模型配置文件名), []byte(`{"providers":{
	  "zzz":{"name":"Z家","baseUrl":"http://z/v1","api":"openai-completions","apiKey":"secret-z",
	          "models":[{"id":"z1","apiKey":"secret-m","headers":{"A":"b"}}]},
	  "aaa":{"baseUrl":"http://a/v1","api":"anthropic-messages","models":[{"id":"a1"}]}}}`), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.WriteFile(filepath.Join(根, 用户配置文件名),
		[]byte(`{"defaultProvider":"zzz","defaultModel":"z1"}`), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	单, 错误 := 读模型配置()
	if 错误 != nil {
		t.Fatal(错误)
	}
	串, _ := 序列化JSON(单.提供商)
	for _, 敏 := range []string{"secret-z", "secret-m", `"headers"`} {
		if strings.Contains(string(串), 敏) {
			t.Fatalf("清单里漏了敏感信息 %s：%s", 敏, 串)
		}
	}
	if 单.提供商[0]["id"] != "zzz" {
		t.Fatalf("默认在用的那条该排最前：%v", 单.提供商)
	}
	if 单.默认["defaultModel"] != "z1" {
		t.Fatalf("默认模型没带回来：%v", 单.默认)
	}
	模s := 模型列表(单.提供商[0])
	if 模s[0]["密钥状态"] == nil || 模s[0]["有自定义请求头"] != true {
		t.Fatalf("模型级覆盖的密钥与请求头该换成状态说明：%v", 模s[0])
	}
	// 存的密钥 只给服务端自己用（测试连通那一趟要拿它去问端点）
	if 得 := 存的密钥("zzz", "z1"); 得 != "secret-m" {
		t.Fatalf("模型级 apiKey 该优先：%q", 得)
	}
	if 得 := 存的密钥("zzz", ""); 得 != "secret-z" {
		t.Fatalf("提供商级 apiKey 该取到：%q", 得)
	}
	if 得 := 存的密钥("没这家", ""); 得 != "" {
		t.Fatalf("没有的提供商不该给密钥：%q", 得)
	}
}

func Test探测与解析端点列表(t *testing.T) {
	假 := httptest.NewServer(http.HandlerFunc(func(响 http.ResponseWriter, 求 *http.Request) {
		switch 求.URL.Path {
		case "/v1/models":
			if 求.Header.Get("Authorization") != "Bearer 令牌" {
				响.WriteHeader(http.StatusUnauthorized)
				响.Write([]byte(`{"error":{"message":"no key"}}`))
				return
			}
			响.Write([]byte(`{"object":"list","data":[
			  {"id":"qwen3","owned_by":"strata","status":{"value":"loaded"},"max_model_len":268288,
			   "limit":{"context":268288,"output":268280},
			   "architecture":{"input_modalities":["text","image"]}},
			  {"id":"小的","context_length":32768}]}`))
		default:
			响.WriteHeader(http.StatusNotFound)
			响.Write([]byte(`{"error":"404"}`))
		}
	}))
	defer 假.Close()

	模s, 中, 错误 := 探测端点(假.URL+"/v1", "openai-completions", "令牌")
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 中 != 假.URL+"/v1/models" {
		t.Fatalf("该命中带 /v1 的那条，实际 %s", 中)
	}
	if len(模s) != 2 || 模s[0].ID != "qwen3" || 模s[0].ContextWindow != 268288 ||
		模s[0].MaxTokens != 268280 || !模s[0].Image {
		t.Fatalf("8080 那种形状没解析对： %+v", 模s)
	}
	if 模s[1].ContextWindow != 32768 || 模s[1].Image {
		t.Fatalf("第二个模型没解析对： %+v", 模s[1])
	}
	// 出网形状得能被 json 带出去（中文字段名会被 encoding/json 直接吞掉）
	串, _ := json.Marshal(模s)
	for _, 键 := range []string{`"contextWindow"`, `"maxTokens"`, `"image"`, `"id"`} {
		if !strings.Contains(string(串), 键) {
			t.Fatalf("回包缺字段 %s：%s", 键, 串)
		}
	}
	// 密钥不对 → 报错里要带上是哪一个地址、HTTP 几号、端点原话
	_, _, 错误 = 探测端点(假.URL+"/v1", "openai-completions", "错的")
	if 错误 == nil || !strings.Contains(错误.Error(), "401") {
		t.Fatalf("401 该如实报出来：%v", 错误)
	}
}

func Test测试端点真发一条对话(t *testing.T) {
	假 := httptest.NewServer(http.HandlerFunc(func(响 http.ResponseWriter, 求 *http.Request) {
		if 求.URL.Path != "/v1/chat/completions" {
			响.WriteHeader(http.StatusNotFound)
			return
		}
		体 := map[string]any{}
		json.NewDecoder(求.Body).Decode(&体)
		if 体["model"] != "qwen3" {
			响.WriteHeader(http.StatusBadRequest)
			响.Write([]byte(`{"error":"model 不对"}`))
			return
		}
		响.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"好"}}]}`))
	}))
	defer 假.Close()

	文, 错误 := 测试端点(假.URL+"/v1", "openai-completions", "k", "qwen3")
	if 错误 != nil {
		t.Fatal(错误)
	}
	if !strings.Contains(文, "通了") || !strings.Contains(文, "好") {
		t.Fatalf("回包正文该带出来：%s", 文)
	}
	if _, 错误 := 测试端点(假.URL+"/v1", "openai-completions", "k", "不存在的模型"); 错误 == nil ||
		!strings.Contains(错误.Error(), "model 不对") {
		t.Fatalf("端点的拒绝原话该原样报：%v", 错误)
	}
	if _, 错误 := 测试端点(假.URL+"/v1", "openai-completions", "k", ""); 错误 == nil {
		t.Fatal("没给模型 ID 不该发请求")
	}
	// anthropic 形状：正文在 content[] 里
	另 := httptest.NewServer(http.HandlerFunc(func(响 http.ResponseWriter, 求 *http.Request) {
		if 求.Header.Get("x-api-key") != "秘" || 求.Header.Get("anthropic-version") == "" {
			响.WriteHeader(http.StatusUnauthorized)
			return
		}
		响.Write([]byte(`{"content":[{"type":"text","text":"行"}]}`))
	}))
	defer 另.Close()
	文, 错误 = 测试端点(另.URL, "anthropic-messages", "秘", "claude")
	if 错误 != nil || !strings.Contains(文, "行") {
		t.Fatalf("anthropic 那条没跑通：%s / %v", 文, 错误)
	}
}

func Test摘正文三种形状(t *testing.T) {
	对 := func(体, 该有 string) {
		t.Helper()
		if 得 := 摘正文([]byte(体)); 得 != 该有 {
			t.Fatalf("%s 该摘出「%s」，实际「%s」", 体, 该有, 得)
		}
	}
	对(`{"choices":[{"message":{"content":"甲"}}]}`, "甲")
	对(`{"content":[{"type":"text","text":"乙"}]}`, "乙")
	对(`{"output":[{"output_text":"丙"}]}`, "丙")
	对(`不是 JSON`, 截("不是 JSON", 模型回包截取))
	// 本机 8080 那个推理模型的真实形状：max_tokens 花完了 content 还是空，思考在 reasoning_content 里
	对(`{"choices":[{"message":{"content":"","reasoning_content":"我想想"}}]}`, "我想想")
	对(`{"choices":[{"message":{"content":""}}],"usage":{}}`, "")
}

func Test捣测试模型挑对在服务的(t *testing.T) {
	根 := 隔离配置根(t)
	// 8080 那台的真实形状：配置里列两个模型，端点只服务第二个
	if 错误 := os.WriteFile(filepath.Join(根, 模型配置文件名), []byte(`{"providers":{"local8080":{
	  "baseUrl":"http://127.0.0.1:8080/v1","api":"openai-completions","apiKey":"local",
	  "models":[{"id":"没加载的"},{"id":"在服务的"}]}}}`), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	单, 错误 := 读模型配置()
	if 错误 != nil {
		t.Fatal(错误)
	}
	提 := 单.提供商[0]

	// ① settings 里的默认模型优先（人正在用的那个最该能通）
	if 错误 := os.WriteFile(filepath.Join(根, 用户配置文件名),
		[]byte(`{"defaultProvider":"local8080","defaultModel":"在服务的"}`), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	单, 错误 = 读模型配置()
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 得 := 挑测试模型(单, 单.提供商[0], "local8080"); 得 != "在服务的" {
		t.Fatalf("该优先用默认模型，实际 %q", 得)
	}

	// ② 没默认（或默认指向别家）时问端点：本机撞不上 8080，拿一台假的扮它
	if 错误 := os.WriteFile(filepath.Join(根, 用户配置文件名), []byte(`{}`), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	假 := httptest.NewServer(http.HandlerFunc(func(响 http.ResponseWriter, 求 *http.Request) {
		if 求.URL.Path == "/v1/models" {
			响.Write([]byte(`{"data":[{"id":"在服务的"}]}`))
			return
		}
		响.WriteHeader(http.StatusNotFound)
	}))
	defer 假.Close()
	单, 错误 = 读模型配置() // 重读一次：默认已被上面清成 {}，不走①那条路才能验到②
	if 错误 != nil {
		t.Fatal(错误)
	}
	提 = 单.提供商[0]
	提["baseUrl"] = 假.URL + "/v1"
	if 得 := 挑测试模型(单, 提, "local8080"); 得 != "在服务的" {
		t.Fatalf("该拿端点真在服务的那个，实际 %q", 得)
	}
	// ③ 端点探不通才退回配置里第一条
	提["baseUrl"] = "http://127.0.0.1:1/v1"
	if 得 := 挑测试模型(单, 提, "local8080"); 得 != "没加载的" {
		t.Fatalf("探不通时该退回配置第一条，实际 %q", 得)
	}
}

// 编辑器里改了地址就照新地址测：不能因为 提供商ID 还带着，就回盘上旧那一份去测。
func Test动作测试照表单里现填的地址测(t *testing.T) {
	根 := 隔离配置根(t)
	if 错误 := os.WriteFile(filepath.Join(根, 模型配置文件名), []byte(`{"providers":{"local8080":{
	  "baseUrl":"http://127.0.0.1:9/v1","api":"openai-completions","apiKey":"local",
	  "models":[{"id":"旧的"}]}}}`), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	碰过 := ""
	假 := httptest.NewServer(http.HandlerFunc(func(响 http.ResponseWriter, 求 *http.Request) {
		碰过 = 求.URL.Path
		响.Write([]byte(`{"choices":[{"message":{"content":"通"}}]}`))
	}))
	defer 假.Close()
	文, 错误 := 动作测试(map[string]string{
		"提供商ID": "local8080", "API地址": 假.URL + "/v1", "API协议": "openai-completions", "模型ID": "新填的",
	})
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 碰过 != "/v1/chat/completions" {
		t.Fatalf("没打到表单里现填的那个地址：%q", 碰过)
	}
	if !strings.Contains(文, "通") {
		t.Fatalf("回包正文没带出来：%s", 文)
	}
}

func Test测试端点正文为空要说人话(t *testing.T) {
	假 := httptest.NewServer(http.HandlerFunc(func(响 http.ResponseWriter, 求 *http.Request) {
		响.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"","reasoning_content":""}}],"usage":{"completion_tokens":16}}`))
	}))
	defer 假.Close()
	文, 错误 := 测试端点(假.URL+"/v1", "openai-completions", "k", "推理的")
	if 错误 != nil {
		t.Fatalf("能连上就不该报错：%v", 错误)
	}
	if !strings.Contains(文, "通路是通的") || strings.Contains(文, `"completion_tokens"`) {
		t.Fatalf("没正文时该说实话而不是贴原始 JSON：%s", 文)
	}
}

func 读档(t *testing.T, 路 string) map[string]any {
	t.Helper()
	数据, 错误 := os.ReadFile(路)
	if 错误 != nil {
		t.Fatal(错误)
	}
	档 := map[string]any{}
	if 错误 := json.Unmarshal(数据, &档); 错误 != nil {
		t.Fatalf("%s 不是合法 JSON：%v\n%s", 路, 错误, 数据)
	}
	return 档
}

func 读备份(t *testing.T, 路 string) []byte {
	t.Helper()
	数据, 错误 := os.ReadFile(路)
	if 错误 != nil {
		t.Fatal(错误)
	}
	return 数据
}

func 备份清单(t *testing.T, 根, 前缀 string) []string {
	t.Helper()
	项, 错误 := os.ReadDir(filepath.Join(根, 模型备份目录名))
	if 错误 != nil {
		return nil
	}
	出 := []string{}
	for _, 条 := range 项 {
		if strings.HasPrefix(条.Name(), 前缀+".") {
			出 = append(出, 条.Name())
		}
	}
	return 出
}

// Test分类名落盘与清除 界面上那格「分类名」的三条路都要有交代：没交＝不动（以后别的程序的
// 适配器不关心分组，不该顺手把人的分组抹掉）、交新值＝换组、交空串＝清掉。超长直接拒。
func Test分类名落盘与清除(t *testing.T) {
	根 := 隔离配置根(t)
	路 := filepath.Join(根, 模型配置文件名)
	先 := `{"providers":{"jia":{"baseUrl":"http://x/v1","api":"openai-completions","chatroomCategory":"Strata"}}}`
	if 错误 := os.WriteFile(路, []byte(先), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	取分类 := func() (any, bool) {
		家 := 读档(t, 路)["providers"].(map[string]any)["jia"].(map[string]any)
		值, 在 := 家[分类字段名]
		return 值, 在
	}
	交 := func(表 map[string]string) error {
		_, 错误 := 存提供商("jia", 表)
		return 错误
	}

	if 错误 := 交(map[string]string{"API密钥": ""}); 错误 != nil {
		t.Fatal(错误)
	}
	if 值, 在 := 取分类(); !在 || 值 != "Strata" {
		t.Fatalf("没交这一格，原分类该原样留着，实际 %v 在=%v", 值, 在)
	}

	if 错误 := 交(map[string]string{"分类名": "  Agnes  "}); 错误 != nil {
		t.Fatal(错误)
	}
	if 值, _ := 取分类(); 值 != "Agnes" {
		t.Fatalf("交了新分类没换组：%v", 值)
	}

	if 错误 := 交(map[string]string{"分类名": "   "}); 错误 != nil {
		t.Fatal(错误)
	}
	if _, 在 := 取分类(); 在 {
		t.Fatal("交空串就该把这个键删掉")
	}

	if 错误 := 交(map[string]string{"分类名": strings.Repeat("长", 分类最长+1)}); 错误 == nil {
		t.Fatal("超长分类名该拒")
	} else if !strings.Contains(错误.Error(), "分类名") {
		t.Fatalf("报错要认得出是分类名：%v", 错误)
	}
}

// Test密钥ASCII 钉住 2026-12-04 真写实测踩到的坑：中文密钥能存进去，Pi 要到发请求那一刻才炸
// （Node 的 Authorization 头只认 Latin1，实测报 Cannot convert argument to a ByteString，
// 退出码 1，界面上半点看不出来）。写盘前就得拒。
func Test密钥必须ASCII(t *testing.T) {
	隔离配置根(t)
	基础 := map[string]string{
		"API地址": "http://127.0.0.1:8080/v1",
		"API协议": "openai-completions", "模型JSON": `[{"id":"m"}]`,
	}
	换 := func(键, 值 string) map[string]string {
		表 := map[string]string{}
		for 键名, 值名 := range 基础 {
			表[键名] = 值名
		}
		表[键] = 值
		return 表
	}

	if _, 错误 := 存提供商("cn-key", 换("API密钥", "占位密钥-真写实测")); 错误 == nil {
		t.Fatal("中文密钥该在写盘前就被拒")
	} else if !strings.Contains(错误.Error(), "ASCII") {
		t.Fatalf("报错文案要提到 ASCII：%v", 错误)
	} else if !strings.Contains(错误.Error(), "第 1 个") {
		t.Fatalf("报错要指出第几个字符（按字符数不是字节数）：%v", 错误)
	}

	if _, 错误 := 存提供商("weird-key", 换("API密钥", "ok\t尾巴带制表符")); 错误 == nil {
		t.Fatal("控制字符同样进不了头，该拒")
	}

	if _, 错误 := 存提供商("ascii-key", 换("API密钥", "placeholder")); 错误 != nil {
		t.Fatalf("ASCII 密钥不该被拦：%v", 错误)
	}
	if _, 错误 := 存提供商("keep-key", 换("API密钥", "")); 错误 != nil {
		t.Fatalf("留空＝不动原密钥，不该被拦：%v", 错误)
	}
	if _, 错误 := 存提供商("clear-key", 换("API密钥", "-")); 错误 != nil {
		t.Fatalf("哨兵 - 是清密钥，不该被拦：%v", 错误)
	}
}
