package main

// ── 多工具：模型设置顶上那个组合框（Pi / OpenCode / DeepSeek）───────────────
//
// 三家格式各不相同：Pi 是 models.json + settings.json 两份 JSON；OpenCode 一份
// opencode.json；DeepSeek 一份 settings.yaml（YAML）。这里统一把它们读成界面那份
// 形状（提供商 + 模型 + 默认模型），前端一套代码渲染三家。
//
// ★写盘目前只放 Pi 过去，另外两家只读，理由摆在这：
//   OpenCode：官方 schema 把顶层 providers 标成废弃、provider 才是当前，可这台机器实测
//     v2.3.0 读的就是 providers（opencode models 能列出 local/qwen3.6），本机那份也是
//     providers。读的时候两种都认，写回用哪份得先验一轮，不能猜着往你配置里写。
//   DeepSeek：这台机器上只有 settings.yaml.imported，正式 settings.yaml 根本没生成。
//     凭空替它造一份配置不叫管理，叫瞎写；等它自己生成（或你点头让我建）再接写。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 工具别名 组合框传来的名字 → 内部代号。只认这几个，别的（含路径）一律进不来。
var 工具别名 = map[string]string{
	"": "pi", "pi": "pi", "pi 聊天室": "pi",
	"opencode": "oc", "open code": "oc", "oc": "oc",
	"deepseek": "dsh", "deepseek harness": "dsh", "dsh": "dsh", "harness": "dsh",
}

func 规范化工具(串 string) string {
	号, 在 := 工具别名[strings.ToLower(strings.TrimSpace(串))]
	if !在 {
		return "pi"
	}
	return 号
}

func 工具显示名(号 string) string {
	switch 号 {
	case "oc":
		return "OpenCode"
	case "dsh":
		return "DeepSeek"
	default:
		return "Pi"
	}
}

func 用户家() string {
	if 家, 错 := os.UserHomeDir(); 错 == nil && strings.TrimSpace(家) != "" {
		return 家
	}
	return os.Getenv("USERPROFILE")
}

// 找工具配置根 按工具摸配置根。Pi 那套藤（配置项 Pi配置根 → 插件区反推 → PI_CODING_AGENT_DIR
// → 各用户 .pi\agent）只对它有意义；另外两家路径是官方定死的，猜反而容易摸错。
func 找工具配置根(工具 string) string {
	switch 工具 {
	case "oc":
		if 定 := strings.TrimSpace(os.Getenv("OPENCODE_CONFIG_DIR")); 定 != "" {
			return 定
		}
		return filepath.Join(用户家(), ".config", "opencode")
	case "dsh":
		if 定 := strings.TrimSpace(os.Getenv("DSH_HOME")); 定 != "" {
			return 定
		}
		return filepath.Join(用户家(), ".dsh")
	default:
		候, _ := 找Pi配置根(false)
		if 候 == nil {
			return ""
		}
		return 候.目录
	}
}

// 读工具清单 界面唯一该调的入口：按工具把配置读成同一份形状。
func 读工具清单(工具 string) (*模型清单, error) {
	switch 工具 {
	case "oc":
		return 读OpenCode()
	case "dsh":
		return 读DeepSeek()
	default:
		return 读模型配置()
	}
}

// 能不能写 只有 Pi 放开。写不动的家在界面上就说清楚，别让人点了没反应。
func 工具可写(工具 string) bool { return 工具 == "pi" }

// OpenCode配置文件名 本机实读的就是这份（同目录那份 .jsonc 里的对象式 model 写法 v2.3.0 不认）。
const OpenCode配置文件名 = "opencode.json"

// 读OpenCode 读 opencode.json，归一成界面形状。
//
// 形状对照（本机 653 字那份实测）：
//
//	providers.{号}.name / package（协议在这）/ settings.baseURL / settings.apiKey
//	providers.{号}.models.{模型号}.modelID / name / capabilities.input / limit.context / limit.output
//	顶层 model = "local/qwen3.6" 就是默认模型
//
// 界面不摆的键（$schema、package、modelID、capabilities…）原样留在盘上——这里只读，不写。
func 读OpenCode() (*模型清单, error) {
	根 := 找工具配置根("oc")
	路 := filepath.Join(根, OpenCode配置文件名)
	出 := &模型清单{配置根: 根, 文件: 路}
	// 读JSON文档 把「文件不存在」当空文档返回（Pi 那边正好靠这个行为），所以这里得自己先扇一下，
	// 否则界面只能看到一句冷冰冰的「还没有提供商」，不知道是文件没还是真的没配。
	if !文件存在(路) {
		出.默认 = map[string]any{"文案": "读不到 " + OpenCode配置文件名 + "（" + 路 + "），这一家还没配过模型"}
		return 出, nil
	}
	档, 错 := 读JSON文档(路)
	if 错 != nil {
		出.默认 = map[string]any{"文案": 错.Error()}
		return 出, nil
	}
	出.存在 = 文件存在(路)
	默, _ := 档["model"].(string)
	集, _ := 档["providers"].(map[string]any) // 本机在用；下面兜一下 schema 说「当前」的那个
	if len(集) == 0 {
		集, _ = 档["provider"].(map[string]any)
	}
	出.提供商 = make([]map[string]any, 0, len(集))
	默号, 默模 := "", ""
	if 劈 := strings.SplitN(默, "/", 2); len(劈) == 2 {
		默号, 默模 = 劈[0], 劈[1]
	}
	for _, 号 := range 排序键(集) {
		条, 在 := 集[号].(map[string]any)
		if !在 {
			continue // 结构不合预期就少摆一条，别把整页顶开
		}
		设, _ := 条["settings"].(map[string]any)
		提 := map[string]any{
			"id":      号,
			"name":    文本字(条["name"], 号),
			"baseUrl": 文本字(设["baseURL"], ""),
			"api":     文本字(条["package"], ""),
		}
		if 钥, 在 := 设["apiKey"]; 在 {
			提["密钥状态"] = OpenCode密钥状态(钥)
		} else {
			提["密钥状态"] = "未配置"
		}
		清 := []any{}
		模集, _ := 条["models"].(map[string]any)
		for _, 模号 := range 排序键(模集) {
			模, 在 := 模集[模号].(map[string]any)
			if !在 {
				continue
			}
			限, _ := 模["limit"].(map[string]any)
			能, _ := 模["capabilities"].(map[string]any)
			清 = append(清, map[string]any{
				"id":            模号,
				"name":          文本字(模["name"], 文本字(模["modelID"], 模号)),
				"contextWindow": 数字字(限["context"]),
				"maxTokens":     数字字(限["output"]),
				"image":        含图片字(能["input"]),
			})
		}
		提["models"] = 清
		出.提供商 = append(出.提供商, 提)
	}
	出.默认 = map[string]any{"defaultProvider": 默号, "defaultModel": 默模}
	// 默认在用的排最前，其余按号：扫 map 顺序每轮都变，界面会跳。
	sort.SliceStable(出.提供商, func(i, j int) bool {
		甲, _ := 出.提供商[i]["id"].(string)
		乙, _ := 出.提供商[j]["id"].(string)
		if 甲 == 默号 || 乙 == 默号 {
			return 甲 == 默号
		}
		return 甲 < 乙
	})
	return 出, nil
}

// OpenCode密钥状态 apiKey 在本机那份里没出现，官方给的是「字面值」或 {"env":"NAME"}。
// 两种都给个说法，值本身绝不出这道门。
func OpenCode密钥状态(值 any) string {
	if 图, 在 := 值.(map[string]any); 在 {
		if 名, 在2 := 图["env"].(string); 在2 && strings.TrimSpace(名) != "" {
			return "环境变量 " + 名
		}
		return "已配置（对象形式，内容不回显）"
	}
	return 密钥状态(值)
}

// DeepSeek配置文件名 正式的这份；本机现在只有 .imported，所以下面会兜底读它并说明来历。
const DeepSeek配置文件名 = "settings.yaml"

// 读DeepSeek 读 settings.yaml（没有就读 .imported，并在界面上写明这是导入的那份、所以只读）。
func 读DeepSeek() (*模型清单, error) {
	根 := 找工具配置根("dsh")
	出 := &模型清单{配置根: 根, 文件: filepath.Join(根, DeepSeek配置文件名)}
	路 := 出.文件
	来历 := ""
	if !文件存在(路) {
		副 := 路 + ".imported"
		if !文件存在(副) {
			出.默认 = map[string]any{"文案": "还没有 " + DeepSeek配置文件名 + "（这台机器上只有导入记录），所以只能看"}
			return 出, nil
		}
		路 = 副
		来历 = "读的是 " + filepath.Base(副) + "：正式 " + DeepSeek配置文件名 + " 还没生成"
	}
	数, 错 := os.ReadFile(路)
	if 错 != nil {
		出.默认 = map[string]any{"文案": 错.Error()}
		return 出, nil
	}
	出.存在 = true
	档 := YAML子集(string(数))
	家, _ := 档["llm-pi-ai"].(map[string]any)
	集, _ := 家["providers"].(map[string]any)
	出.提供商 = make([]map[string]any, 0, len(集))
	默, _ := 档["agent-default-model"].(map[string]any)
	默号, _ := 默["provider"].(string)
	默模, _ := 默["model"].(string)
	for _, 号 := range 排序键(集) {
		条, 在 := 集[号].(map[string]any)
		if !在 {
			continue
		}
		清 := []any{}
		模s, _ := 条["models"].([]any)
		for _, 模 := range 模s {
			条2, 在 := 模.(map[string]any)
			if !在 {
				continue
			}
			清 = append(清, map[string]any{
				"id":            文本字(条2["id"], ""),
				"name":          文本字(条2["name"], 文本字(条2["id"], "")),
				"contextWindow": 数字字(条2["contextWindow"]),
				"maxTokens":     数字字(条2["maxTokens"]),
			})
		}
		提 := map[string]any{
			"id":      号,
			"name":    文本字(条["displayName"], 号),
			"baseUrl": 文本字(条["baseURL"], ""),
			"api":     文本字(条["api"], ""),
			"models":  清,
		}
		if 名 := 文本字(条["apiKeyEnv"], ""); 名 != "" {
			提["密钥状态"] = "环境变量 " + 名 + "（实体在 .credentials.yaml，界面不碰）"
		} else {
			提["密钥状态"] = "未配置"
		}
		出.提供商 = append(出.提供商, 提)
	}
	出.默认 = map[string]any{"defaultProvider": 默号, "defaultModel": 默模}
	if 来历 != "" {
		出.默认["文案"] = 来历
	}
	sort.SliceStable(出.提供商, func(i, j int) bool {
		甲, _ := 出.提供商[i]["id"].(string)
		乙, _ := 出.提供商[j]["id"].(string)
		if 甲 == 默号 || 乙 == 默号 {
			return 甲 == 默号
		}
		return 甲 < 乙
	})
	return 出, nil
}

// ── YAML 只读子集 ────────────────────────────────────────────────────────────

// 行 一行有效内容：缩进格数 + 去掉首尾空白的正文。
type yaml行 struct {
	缩进 int
	内  string
}

// YAML子集 只读解析 DeepSeek settings.yaml 用到的三种写法：「键:」「键: 值」和
// 缩进的「- 键: 值」列表项。锚点、多行标量、流式 [a, b]、值里带「: #」这些都不支持——
// 那份文件里没有，写复杂了只会更容易错。解析不动的行跳过（少一条比整页打不开好）。
func YAML子集(文 string) map[string]any {
	行s := YAML有效行(文)
	出 := map[string]any{}
	if len(行s) == 0 {
		return 出
	}
	值, _ := 解析块(行s, 0, 行s[0].缩进)
	if 图, 在 := 值.(map[string]any); 在 {
		出 = 图
	}
	return 出
}

func YAML有效行(文 string) []yaml行 {
	出 := []yaml行{}
	for _, 行 := range strings.Split(strings.ReplaceAll(文, "\r\n", "\n"), "\n") {
		裸 := strings.TrimSpace(行)
		if 裸 == "" || strings.HasPrefix(裸, "#") {
			continue
		}
		缩 := 0
		for 缩 < len(行) && 行[缩] == ' ' {
			缩++
		}
		出 = append(出, yaml行{缩进: 缩, 内: 裸})
	}
	return 出
}

// 解析块 从 起 开始吃掉同缩进（及其更深）的行，返回 map 或列表、以及下一个未吃行的下标。
// 实际缩进取首行的缩进，传进来的 缩进 只当下限——子块缩进比父行多几格是 YAML 常态，
// 拿「父缩进+1」去硬比会整个子块解析空掉（models: 底下空 map 就是这么来的）。
func 解析块(行s []yaml行, 起, 缩进 int) (any, int) {
	if 起 >= len(行s) || 行s[起].缩进 < 缩进 {
		return nil, 起
	}
	缩 := 行s[起].缩进
	是项 := func(i int) bool {
		return i < len(行s) && 行s[i].缩进 == 缩 && (strings.HasPrefix(行s[i].内, "- ") || 行s[i].内 == "-")
	}
	if 是项(起) {
		列 := []any{}
		i := 起
		for 是项(i) {
			后 := strings.TrimSpace(strings.TrimPrefix(行s[i].内, "-"))
			项 := map[string]any{}
			i++ // 先离开「- 」这一行，同一条目的其余字段从新 i 接着吃（之前在这少推了一格，第二条模型就被跳过）
			if 后 != "" {
				键, 值 := 劈冒号(后)
				if 值 == "" { // 「- 键:」这种：键下面挂子块
					子, 下 := 解析块(行s, i, 缩+1)
					项[键] = 子
					i = 下
					列 = append(列, 项)
					continue
				}
				项[键] = 值
			}
			// 本条目剩下的字段（name / contextWindow …）：缩进比「-」大，一直吃到下一个「-」或缩回去
			子, 下 := 解析块(行s, i, 缩+1)
			if 图, 在 := 子.(map[string]any); 在 {
				for k, v := range 图 {
					if _, 已有 := 项[k]; !已有 {
						项[k] = v
					}
				}
			}
			i = 下
			列 = append(列, 项)
		}
		return 列, i
	}
	出 := map[string]any{}
	i := 起
	for i < len(行s) && 行s[i].缩进 == 缩 {
		键, 值 := 劈冒号(行s[i].内)
		if 键 == "" || strings.HasPrefix(行s[i].内, "- ") {
			i++
			continue
		}
		if 值 == "" {
			子, 下 := 解析块(行s, i+1, 缩+1)
			if 子 == nil {
				子 = ""
			}
			出[键] = 子
			i = 下
			continue
		}
		出[键] = 值
		i++
	}
	return 出, i
}

func 劈冒号(内 string) (string, string) {
	i := strings.Index(内, ":")
	if i < 0 {
		return strings.TrimSpace(内), ""
	}
	return strings.TrimSpace(内[:i]), strings.Trim(strings.TrimSpace(内[i+1:]), `"'`)
}

// ── 小工具 ───────────────────────────────────────────────────────────────────

func 排序键(集 map[string]any) []string {
	号s := make([]string, 0, len(集))
	for 号 := range 集 {
		号s = append(号s, 号)
	}
	sort.Strings(号s)
	return 号s
}

func 文本字(值 any, 退路 string) string {
	串 := strings.TrimSpace(fmt.Sprint(值))
	if 串 == "" || 串 == "<nil>" {
		return 退路
	}
	return 串
}

// 数字字 JSON 里数字解析进 any 是 float64，界面要的是整数。
func 数字字(值 any) int64 {
	switch 数 := 值.(type) {
	case float64:
		return int64(数)
	case int64:
		return 数
	case int:
		return int64(数)
	}
	串 := strings.TrimSpace(fmt.Sprint(值))
	if 串 == "" || 串 == "<nil>" {
		return 0
	}
	出, 错 := 容量数字(串)
	if 错 != nil {
		return 0
	}
	return 出
}

// 含图片字 capabilities.input 那种 ["text","image"] 列表，折成界面那一个勾。
func 含图片字(值 any) bool {
	列, 在 := 值.([]any)
	if !在 {
		return false
	}
	串s := make([]any, 0, len(列))
	for _, 项 := range 列 {
		串s = append(串s, 项)
	}
	return 含图片(串s)
}
