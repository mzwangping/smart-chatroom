package main

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"testing"
)

// 端到端_界面实交两端口 是把**界面真实交出去的那一发表单**原样喂给服务端（抓取脚本：tmp/抓提交.js，
// 走的是老板那条路：点行→改端口→获取可用模型→添加所选→保存）。
// 为什么要这么干：Go 侧已有 Test同分类多端口挂同一模型ID 手写表单交两行、绿；老板界面上点保存
// 却只剩 strata8080 一家——到底是前端交的形状不对，还是服务端拆错了，得拿界面原话喂进去才说得死。
// 2026-12-18 用它拍死了这个疑：服务端吃这一发**落了两家**，锅在前端（密钥那格拿上一家的状态摆 8 个星，
// 新端口那家其实没密钥 → 撞 缺密钥 那道闸整批不写，而拦截那句只摆在卡片最顶上、人滚在最底下看不见）。
// ★内嵌的是某一天的表单快照，前端改了字段名／加了字段这里就会红——那是故意的：形状变了就该重抓一次
//
//	（node tmp/抓提交.js，把新的那一发贴回这里），别让前后端字段悄悄对不上。
const 界面实交 = `%E5%B7%A5%E5%85%B7=Pi&%E5%8A%A8%E4%BD%9C=%E5%AD%98%E6%8F%90%E4%BE%9B%E5%95%86&%E6%8F%90%E4%BE%9B%E5%95%86ID=strata8080&%E5%8E%9F%E6%8F%90%E4%BE%9B%E5%95%86ID=strata8080&%E5%90%8D%E7%A7%B0=Strata&API%E5%9C%B0%E5%9D%80=http%3A%2F%2F127.0.0.1%3A8080%2Fv1&API%E5%8D%8F%E8%AE%AE=openai-completions&API%E5%AF%86%E9%92%A5=&%E6%A8%A1%E5%9E%8BJSON=%5B%7B%22id%22%3A%22qwen3.8-flash-next-unsloth-ud-iq4_xs-v31%22%2C%22name%22%3A%22qwen3.8-flash-next-unsloth-ud-iq4_xs-v31%22%2C%22contextWindow%22%3A%22268288%22%2C%22maxTokens%22%3A%22268280%22%2C%22reasoning%22%3A%221%22%2C%22input%22%3A%22image%22%2C%22providerName%22%3A%22Strata%22%2C%22address%22%3A%22http%3A%2F%2F127.0.0.1%3A8080%2Fv1%22%2C%22api%22%3A%22openai-completions%22%2C%22key%22%3A%22%22%7D%2C%7B%22id%22%3A%22qwen3.8-flash-next-unsloth-ud-iq4_xs-v31%22%2C%22name%22%3A%22%22%2C%22contextWindow%22%3A%22268288%22%2C%22maxTokens%22%3A%22268280%22%2C%22reasoning%22%3A%22%22%2C%22input%22%3A%22image%22%2C%22providerName%22%3A%22Strata%22%2C%22address%22%3A%22http%3A%2F%2F127.0.0.1%3A8082%2Fv1%22%2C%22api%22%3A%22openai-completions%22%2C%22key%22%3A%22%22%7D%5D&%E5%88%86%E7%B1%BB%E5%90%8D=Strata&%E5%AF%86%E9%92%A5%E6%94%BE%E8%A1%8C=`

func Test端到端界面实交那一发该落两家(t *testing.T) {
	根 := 隔离配置根(t)
	路 := filepath.Join(根, 模型配置文件名)

	值, 错误 := url.ParseQuery(界面实交)
	if 错误 != nil {
		t.Fatal(错误)
	}
	字 := map[string]string{}
	for 键, 列 := range 值 {
		字[键] = 列[0]
	}
	var 行们 []map[string]any
	if 错误 := json.Unmarshal([]byte(字["模型JSON"]), &行们); 错误 != nil {
		t.Fatal(错误)
	}
	if len(行们) != 2 {
		t.Fatalf("界面该交 2 行（8080＋8082），实际 %d 行", len(行们))
	}
	只留 := func(留 int) string {
		for _, 行 := range 行们 {
			行["apiKey"] = "k"
		}
		串, 错误 := json.Marshal(行们[:留])
		if 错误 != nil {
			t.Fatal(错误)
		}
		return string(串)
	}

	// 界面实交这一发顶层密钥交空（多端点一次交齐时密钥只带在"正在编辑那一端"的行上，
	// 见 前端 存一家 的 在手）。这里两行各补一份密钥，是为了让这一发干净地过 缺密钥 那道闸：
	// 本测只问一件事——服务端拿界面这一发到底落几家。
	字["API密钥"] = "k"
	带钥 := func() string {
		串, 错误 := json.Marshal(行们)
		if 错误 != nil {
			t.Fatal(错误)
		}
		return string(串)
	}
	_ = 带钥
	// ① 先照老板盘上现状：Strata 只有 8080 这一行
	字["模型JSON"] = 只留(1)
	if _, 错误 := 存提供商("Strata", 字); 错误 != nil {
		t.Fatal(错误)
	}
	// ② 再照他那一按：界面实交的这一发（同一个模型 ID、两个端口）原样交进去
	字["模型JSON"] = 只留(2)
	if 文案, 错误 := 存提供商("Strata", 字); 错误 != nil {
		t.Fatalf("界面实交这一发被服务端拒了：%v（文案：%s）", 错误, 文案)
	}

	盘 := 读档(t, 路)["providers"].(map[string]any)
	for _, 端口 := range []string{"8080", "8082"} {
		条, 在 := 盘["strata"+端口].(map[string]any)
		if !在 {
			t.Fatalf("界面实交这一发点完保存，盘上该有 strata%s，实际只有 %v", 端口, 盘)
		}
		if 列 := 模型列表(条); len(列) != 1 || 取串(列[0]["id"]) == "" {
			t.Fatalf("strata%s 该挂 1 个模型，实际 %v", 端口, 列)
		}
	}
}
