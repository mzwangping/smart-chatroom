package main

// 三家清单归一的测试：OpenCode 与 DeepSeek 都靠环境变量把配置根钉到临时目录，
// 绝不去读老板机器上那份真配置。

import (
	"os"
	"path/filepath"
	"testing"
)

const 测试OpenCode配置 = `{
  "$schema": "https://opencode.ai/config.json",
  "model": "local/qwen3.6",
  "providers": {
    "local": {
      "name": "Local server",
      "package": "@opencode/ai/providers/openai-compatible",
      "settings": { "baseURL": "http://127.0.0.1:8079/v1", "apiKey": {"env": "MY_KEY"} },
      "models": {
        "qwen3.6": {
          "modelID": "qwen3.6-35b-a3b",
          "name": "Qwen3.6-35B-A3B",
          "capabilities": { "tools": true, "input": ["text", "image"], "output": ["text"] },
          "limit": { "context": 131072, "output": 131072 }
        }
      }
    }
  }
}`

func TestOpenCode清单归一(t *testing.T) {
	目录 := t.TempDir()
	t.Setenv("OPENCODE_CONFIG_DIR", 目录)
	路 := filepath.Join(目录, OpenCode配置文件名)
	if 错 := os.WriteFile(路, []byte(测试OpenCode配置), 0o600); 错 != nil {
		t.Fatal(错)
	}
	单, 错 := 读OpenCode()
	if 错 != nil {
		t.Fatal(错)
	}
	if 单.配置根 != 目录 || !单.存在 {
		t.Fatalf("配置根/存在不对：%q 存在=%v", 单.配置根, 单.存在)
	}
	if len(单.提供商) != 1 {
		t.Fatalf("提供商应 1 家，实得 %d", len(单.提供商))
	}
	提 := 单.提供商[0]
	if 提["id"] != "local" || 提["name"] != "Local server" || 提["baseUrl"] != "http://127.0.0.1:8079/v1" {
		t.Fatalf("提供商字段不对：%v", 提)
	}
	if 状, _ := 提["密钥状态"].(string); 状 != "环境变量 MY_KEY" {
		t.Fatalf("对象式 apiKey 没折成环境变量说法：%q", 状)
	}
	模s, _ := 提["models"].([]any)
	if len(模s) != 1 {
		t.Fatalf("模型应 1 条，实得 %d", len(模s))
	}
	模 := 模s[0].(map[string]any)
	if 模["id"] != "qwen3.6" || 模["name"] != "Qwen3.6-35B-A3B" {
		t.Fatalf("模型号/名不对：%v", 模)
	}
	if 模["contextWindow"] != int64(131072) || 模["maxTokens"] != int64(131072) {
		t.Fatalf("limit 没搬到界面字段：%v", 模)
	}
	if 模["image"] != true {
		t.Fatalf("capabilities.input 里的 image 没折成勾：%v", 模)
	}
	if 单.默认["defaultProvider"] != "local" || 单.默认["defaultModel"] != "qwen3.6" {
		t.Fatalf("默认模型没从顶层 model 拆开：%v", 单.默认)
	}
}

func TestOpenCode文件缺失只报不炸(t *testing.T) {
	目录 := t.TempDir()
	t.Setenv("OPENCODE_CONFIG_DIR", 目录)
	单, 错 := 读OpenCode()
	if 错 != nil {
		t.Fatalf("文件没有不该当错返回（界面要能显示这句话）：%v", 错)
	}
	文, _ := 单.默认["文案"].(string)
	if 文 == "" {
		t.Fatal("没把「读不到」这句话带给界面")
	}
}

const 测试DeepSeek配置 = `llm-pi-ai:
  providers:
    freellmapi:
      displayName: FreeLLMAPI
      apiKeyEnv: FREELLMAPI_API_KEY
      api: openai-completions
      baseURL: http://localhost:3001/v1
      models:
        - id: auto
          name: Auto (router picks the best available model)
          contextWindow: 128000
          maxTokens: 8192
        - id: fusion
          name: Fusion (panel of models answer in parallel, a judge synthesizes one answer)
          contextWindow: 128000
          maxTokens: 8192
agent-default-model:
  provider: freellmapi
  model: auto
`

func TestDeepSeek读imported兜底(t *testing.T) {
	目录 := t.TempDir()
	t.Setenv("DSH_HOME", 目录)
	路 := filepath.Join(目录, DeepSeek配置文件名+".imported")
	if 错 := os.WriteFile(路, []byte(测试DeepSeek配置), 0o600); 错 != nil {
		t.Fatal(错)
	}
	单, 错 := 读DeepSeek()
	if 错 != nil {
		t.Fatal(错)
	}
	文, _ := 单.默认["文案"].(string)
	if 文 == "" {
		t.Fatal("读的是 .imported 却不说明来历，界面会让人以为是正式配置")
	}
	if len(单.提供商) != 1 {
		t.Fatalf("提供商应 1 家，实得 %d", len(单.提供商))
	}
	提 := 单.提供商[0]
	if 提["id"] != "freellmapi" || 提["name"] != "FreeLLMAPI" || 提["baseUrl"] != "http://localhost:3001/v1" {
		t.Fatalf("提供商字段不对：%v", 提)
	}
	if 状, _ := 提["密钥状态"].(string); 状 != "环境变量 FREELLMAPI_API_KEY（实体在 .credentials.yaml，界面不碰）" {
		t.Fatalf("apiKeyEnv 没折成环境变量说法：%q", 状)
	}
	模s, _ := 提["models"].([]any)
	if len(模s) != 2 {
		t.Fatalf("YAML 列表应解析出 2 条模型，实得 %d：%v", len(模s), 模s)
	}
	第2 := 模s[1].(map[string]any)
	if 第2["id"] != "fusion" {
		t.Fatalf("第二条模型号不对：%v", 第2)
	}
	if 第2["name"] != "Fusion (panel of models answer in parallel, a judge synthesizes one answer)" {
		t.Fatalf("列表项后几行的字段被吞了：%v", 第2)
	}
	if 第2["contextWindow"] != int64(128000) || 第2["maxTokens"] != int64(8192) {
		t.Fatalf("数字没搬对：%v", 第2)
	}
	if 单.默认["defaultProvider"] != "freellmapi" || 单.默认["defaultModel"] != "auto" {
		t.Fatalf("默认模型没从 agent-default-model 取：%v", 单.默认)
	}
}

func TestDeepSeek两份都没有(t *testing.T) {
	目录 := t.TempDir()
	t.Setenv("DSH_HOME", 目录)
	单, 错 := 读DeepSeek()
	if 错 != nil {
		t.Fatalf("没配置不该当错：%v", 错)
	}
	if len(单.提供商) != 0 {
		t.Fatal("不该凭空冒出提供商")
	}
	if 文, _ := 单.默认["文案"].(string); 文 == "" {
		t.Fatal("没告诉界面「还没有这份配置」")
	}
}

func Test工具代号与写闸(t *testing.T) {
	for 串, 期望 := range map[string]string{
		"": "pi", "Pi": "pi", "pi": "pi", "OpenCode": "oc", " OpenCode ": "oc",
		"DeepSeek": "dsh", "DeepSeek Harness": "dsh", "随便什么": "pi", "C:\\Windows": "pi",
	} {
		if 得 := 规范化工具(串); 得 != 期望 {
			t.Errorf("规范化工具(%q) = %q，要 %q", 串, 得, 期望)
		}
	}
	if 工具可写("oc") || 工具可写("dsh") {
		t.Fatal("这两家的写入还没做，可写 必须是 false")
	}
	if !工具可写("pi") {
		t.Fatal("Pi 的写入被误关了")
	}
	if 错 := 写闸("oc"); 错 == nil {
		t.Fatal("写闸 没挡住 OpenCode")
	} else if 得 := 错.Error(); 得 == "" {
		t.Fatal("挡下了却不给一句能读懂的原因")
	}
	if 错 := 写闸("pi"); 错 != nil {
		t.Fatalf("Pi 不该被挡：%v", 错)
	}
}
