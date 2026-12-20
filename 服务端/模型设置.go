// 模型设置 —— 设置面板（⚙）里那张「模型」卡片的后端（老板 2026-12-05 令：参考
// <DeepSeek目录> Harness 的自定义模型界面，做一个给 Pi 配模型的功能，比如这台机器
// 上 8080 那个本地模型）。
//
// 【改的是谁的文件】Pi 的用户配置根（<agent-dir>，见 pi 文档 configuration.md）下两个文件：
//
//	models.json   —— 自定义提供商与模型（baseUrl / api / apiKey / models[]）
//	settings.json —— 默认模型（defaultProvider + defaultModel，管新会话的起手模型）
//
// 界面不碰别的，也不新建第三个地方：Pi 打开 /model 时会重读 models.json，所以保存后
// 不用重启服务、也不用重开会话，那边按一次 /model 就看得见（已在跑的会话里 Pi 也认）。
//
// 【为什么配置根要摸，不能照公式拼】与 插件地址.go 同一套理由：pi 装在哪、配置根设在哪
// 由不得我们；这台机就撞过「服务端跑在账户甲下、Pi 配置根却在账户乙目录」。
// 摸错地方的后果比写失败更坏——写了一份没人读的文件，界面还一片「已保存」。
// 所以藤按可靠性排，而且**摸到的目录里得真有 Pi 的痕迹**（settings/models/auth.json 或
// extensions 目录）才算数。
//
// 【三条硬规矩】
//  1. 只认 models.json / settings.json 这两个具体文件名，别的一概不写（见 pi配置文件闸）。
//     ★这里**不走 作用域守卫**：那道闸默认放开这台机每一个盘（右栏资源管理器要的就是它），
//     拿它管 Pi 的配置文件等于没管。写 Pi 配置是一条独立的、窄到只两个文件的口子。
//  2. 每次写盘前先备份到 <配置根>\备份-模型设置\（留最近 20 份）。models.json 是 Pi 能不能
//     起来的前提，写坏了人要能自己捡回去。
//  3. 字段级合并，不整段替换（见 合并提供商）：界面上只摆了六个常用字段，但磁盘上那一条
//     可能还有 compat / cost / samplingParams / modelOverrides 这些我们不认的东西。
//     照界面重建一遍就把它们擦了——用户的钱和调好的兼容开关，赔不起。
//
// 【密钥】apiKey 从不出服务端：读取时只回「已配置（尾 4 位）／环境变量／命令／未配置」。
// 表单里密钥留空＝保持原值不动；显式勾「清除」才删。理由与 用户设置.go 不回收 用户ID 一样：
// 少一处把敏感值送到浏览器上的机会。
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	模型配置文件名  = "models.json"
	用户配置文件名  = "settings.json"
	模型备份目录名  = "备份-模型设置"
	模型备份保留数  = 20
	模型探测超时   = 20 * time.Second // 本地 GGUF 可能正在换入模型，20 秒比 5 秒实话实说
	模型测试超时   = 60 * time.Second // 第一次真跑一次对话：慢是慢，但它要的是「能不能用」
	模型回包截取   = 240              // 界面只显示开头这么多字
	模型最大提供商数 = 64
	模型最大条目数  = 256
	// 分类字段名 界面上那格「分类名」落在提供商条目自己的键上（填 Strata／Agnes／DeepSeek 这种）。
	// ★这是 pi 自己文档里没有的键，但实测认：给副本配置根里的 local8080 加上这个键后
	//   `pi --agent-dir <副本> --list-models` 照常列出两家模型、不报错不丢条目。
	//   写在这里而不是另开一份 sidecar：分类跟着提供商走，删提供商自然带走，换机器也在。
	分类字段名 = "chatroomCategory"
	分类最长  = 24 // 分组标题用，不是模型名，留不着长；超长直接拒，免得把列表撑坏
)

// ── 摸 Pi 配置根 ──────────────────────────────────────────────────────────────

// Pi配置根候选 一条藤：目录 + 是哪根藤摸到的（报错与日志都要它，摸错地方一眼能看出来）。
type Pi配置根候选 struct {
	目录 string
	藤  string
}

var Pi配置根缓存 *Pi配置根候选

// 候选Pi配置根 按可靠性列出所有可能的位置，不去重也不验存在（调用方验）。
//
// ① 从已装好的插件区反推 —— 这条最硬：插件既然已经装进去并且上报过，说明那一条路径
//
//	就是 Pi 真正在用的配置根下面的（extensions\pi-ChatAgent 的上两级）。
//
// ② 配置项 Pi插件区 / Pi配置根 —— 运维显式钉死；Pi配置根 写配置根本身，优先于 ①。
// ③ 环境变量 PI_CODING_AGENT_DIR —— Pi 自己认的那个开关，指定安装走的就是它。
// ④ 当前用户 .pi\agent → ⑤ HOMEDRIVE+HOMEPATH → ⑥ 扫系统盘\Users\*。
func 候选Pi配置根() []Pi配置根候选 {
	出 := []Pi配置根候选{}
	加 := func(根, 藤 string) {
		根 = strings.TrimSpace(根)
		if 根 == "" {
			return
		}
		出 = append(出, Pi配置根候选{目录: filepath.Clean(根), 藤: 藤})
	}
	剥插件尾巴 := func(目录 string) string {
		净 := filepath.Clean(目录)
		低 := strings.ToLower(净)
		for _, 尾 := range []string{`\extensions\pi-chatagent`, `\extensions`} {
			if strings.HasSuffix(低, 尾) {
				return filepath.Dir(strings.TrimSuffix(净, filepath.Base(净))) // 一层层往上剥
			}
		}
		return 净
	}
	if 运行配置 != nil {
		if 钉 := 运行配置.取("Pi配置根"); 钉 != "" {
			加(钉, "配置 Pi配置根")
		}
		if 钉 := 运行配置.取("Pi插件区"); 钉 != "" {
			加(剥插件尾巴(钉), "配置 Pi插件区 反推")
		}
	}
	if 插件, _ := 找插件区(false); 插件 != nil {
		加(剥插件尾巴(插件.目录), "已装插件区 反推")
	}
	if 根 := os.Getenv("PI_CODING_AGENT_DIR"); 根 != "" {
		加(根, "环境变量 PI_CODING_AGENT_DIR")
	}
	if 家, 错误 := os.UserHomeDir(); 错误 == nil && 家 != "" {
		加(filepath.Join(家, ".pi", "agent"), "当前用户 USERPROFILE")
	}
	if 老 := strings.TrimSpace(os.Getenv("HOMEDRIVE") + strings.TrimSpace(os.Getenv("HOMEPATH"))); 老 != "" {
		加(filepath.Join(老, ".pi", "agent"), "HOMEDRIVE+HOMEPATH")
	}
	系统盘 := filepath.Clean(filepath.Dir(strings.TrimSpace(os.Getenv("SystemRoot")))) // C:\Windows → C:
	用户根 := filepath.Join(系统盘, "Users")
	if 项, 错误 := os.ReadDir(用户根); 错误 == nil {
		用户s := make([]string, 0, len(项))
		for _, 条 := range 项 {
			if 条.IsDir() {
				用户s = append(用户s, 条.Name())
			}
		}
		sort.Strings(用户s) // 扫盘结果按名字定序：同一台机器两次摸，顺序不该变
		for _, 名 := range 用户s {
			加(filepath.Join(用户根, 名, ".pi", "agent"), "扫 "+用户根)
		}
	}
	return 出
}

// 配置根有货 判断这个目录像不像 Pi 真在用的配置根：settings/models/auth.json 或 extensions
// 目录，任一存在即算。全都没有的空目录不算——那多半是别人手工建的，或者扫盘扫到的残留。
func 配置根有货(目录 string) bool {
	if !文件存在(目录) {
		return false
	}
	for _, 名 := range []string{用户配置文件名, 模型配置文件名, "auth.json"} {
		if 文件存在(filepath.Join(目录, 名)) {
			return true
		}
	}
	return 文件存在(filepath.Join(目录, "extensions"))
}

// 找Pi配置根 摸瓜。命中返回候选（带是哪根藤），一个没中返回 nil 与探过的藤清单。
// 缓存一份：扫盘不该每次开设置面板都来一遍；写失败或界面点「重摸」时丢掉缓存。
func 找Pi配置根(重摸 bool) (*Pi配置根候选, []string) {
	if !重摸 && Pi配置根缓存 != nil && 配置根有货(Pi配置根缓存.目录) {
		return Pi配置根缓存, nil
	}
	探过 := []string{}
	for _, 候 := range 候选Pi配置根() {
		探过 = append(探过, 候.藤+" → "+候.目录)
		if 配置根有货(候.目录) {
			存 := 候
			Pi配置根缓存 = &存
			// 记一笔「最采纳的是哪根藤」：配置项 Pi配置根 钉了却不生效这种事，不记日志只能靠猜。
			日志f("  Pi 配置根 命中：%s → %s（候选 %d 个）", 候.藤, 候.目录, len(探过))
			return &存, nil
		}
	}
	日志f("  Pi 配置根 一个没中，探过：%s", strings.Join(探过, "｜"))
	Pi配置根缓存 = nil
	return nil, 探过
}

// pi配置文件闸 把「要写的文件」收进配置根下的两个白名单文件名。
// 返回规范化绝对路径；名字不在白名单、或拼出来跑到配置根外面，一律拒。
func pi配置文件闸(名 string) (string, error) {
	根, 探过 := 找Pi配置根(false)
	if 根 == nil {
		return "", fmt.Errorf("摸不到 Pi 的配置根（这台机大概没装 Pi，或者配置根搬到了没扫到的地方）。"+
			"在 %s 里写一行 Pi配置根=<绝对路径> 钉死它，改完重启。探过：%s", 资源配置文件名, strings.Join(探过, "；"))
	}
	白名单 := map[string]bool{模型配置文件名: true, 用户配置文件名: true}
	净 := filepath.Base(strings.TrimSpace(名)) // Base 一刀，`..\..\x` 这类先断掉
	if !白名单[净] {
		return "", fmt.Errorf("只让写 %s 与 %s，你要写的是 %s", 模型配置文件名, 用户配置文件名, 名)
	}
	落 := 真实路径(filepath.Join(根.目录, 净))
	根址 := 真实路径(根.目录)
	if filepath.Dir(落) != 根址 {
		return "", fmt.Errorf("%s 没有落在 Pi 配置根 %s 里面，不写", 落, 根址)
	}
	return 落, nil
}

// 备份Pi配置 写盘前把原文件拷进 <配置根>\备份-模型设置\<名>.<时间戳>，并修剪到最近 N 份。
// 备份失败就直接拒绝写入：宁可不保存，也不能出现「写坏了又没备份」。
func 备份Pi配置(路径 string) (string, error) {
	目录 := filepath.Join(filepath.Dir(路径), 模型备份目录名)
	数据, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		if os.IsNotExist(错误) { // 文件本来就没有（第一次配）：没什么可备份的
			return "", nil
		}
		return "", fmt.Errorf("备份前读 %s 失败：%w", filepath.Base(路径), 错误)
	}
	if 错误 := os.MkdirAll(目录, 0o755); 错误 != nil {
		return "", fmt.Errorf("建备份目录 %s 失败：%w", 目录, 错误)
	}
	名 := fmt.Sprintf("%s.%s", filepath.Base(路径), time.Now().Format("20060102-150405.000"))
	落 := filepath.Join(目录, 名)
	if 错误 := os.WriteFile(落, 数据, 0o644); 错误 != nil {
		return "", fmt.Errorf("写备份 %s 失败：%w", 落, 错误)
	}
	修剪备份(目录, filepath.Base(路径))
	return 落, nil
}

// 修剪备份 同名前缀只留最近 模型备份保留数 份。时间戳在名字里，按名字倒排就是按时间倒排。
//
// ★时间戳带到毫秒就是这里的前提：只到秒的话，界面上连点两下（新增紧接着改名）会撞在
//
//	同一秒里，后一份直接覆盖前一份 —— 实测丢过最早那一份原始内容，再也捡不回来。
func 修剪备份(目录, 前缀 string) {
	项, 错误 := os.ReadDir(目录)
	if 错误 != nil {
		return
	}
	名s := []string{}
	for _, 条 := range 项 {
		if !条.IsDir() && strings.HasPrefix(条.Name(), 前缀+".") {
			名s = append(名s, 条.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(名s)))
	for i := 模型备份保留数; i < len(名s); i++ {
		os.Remove(filepath.Join(目录, 名s[i])) // 删不掉也只是多占一份，不值得报错
	}
}

// 读JSON文档 读一个 JSON 对象文件。文件不存在给空文档（首次配置就是这个形状），
// 解析不动则报错——这时候绝不能当空文档写回去，那等于把用户的配置清了。
func 读JSON文档(路径 string) (map[string]any, error) {
	数据, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		if os.IsNotExist(错误) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("读 %s 失败：%w", filepath.Base(路径), 错误)
	}
	净 := bytes.TrimSpace(数据)
	净 = bytes.TrimPrefix(净, []byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM：记事本存出来的常见形状
	if len(净) == 0 {
		return map[string]any{}, nil
	}
	档 := map[string]any{}
	if 错误 := json.Unmarshal(净, &档); 错误 != nil {
		return nil, fmt.Errorf("%s 不是合法的 JSON（先照 备份-模型设置 里的旧份捡回去）：%w",
			filepath.Base(路径), 错误)
	}
	return 档, nil
}

// 写JSON文档 缩进两格、不转义非 ASCII（配置里会出现中文显示名），走 原子写文件。
func 写JSON文档(路径 string, 档 map[string]any) error {
	出, 错误 := 序列化JSON(档)
	if 错误 != nil {
		return 错误
	}
	if 备份, 错误 := 备份Pi配置(路径); 错误 != nil {
		return 错误
	} else if 备份 != "" {
		日志f("  模型设置：已备份原文件 → %s", 备份)
	}
	return 原子写文件(路径, append(出, '\n'), 0o644)
}

func 序列化JSON(档 any) ([]byte, error) {
	冲 := &bytes.Buffer{}
	编 := json.NewEncoder(冲)
	编.SetEscapeHTML(false)
	编.SetIndent("", "  ")
	if 错误 := 编.Encode(档); 错误 != nil {
		return nil, fmt.Errorf("序列化失败：%w", 错误)
	}
	return bytes.TrimRight(冲.Bytes(), "\n"), nil
}

// ── 读：把 models.json 摊成界面要的清单 ──────────────────────────────────────

// 剔敏感 从一条提供商/模型的对象里摘掉 apiKey 与 headers，换成一句状态说明。
// 界面上「密钥」那一栏只需要知道有没有、是什么形式，永远不需要值本身。
func 剔敏感(条 map[string]any) {
	if 值, 在 := 条["apiKey"]; 在 {
		条["密钥状态"] = 密钥状态(值)
		// 密钥内容本身永不出服务端，但“设过没有”得交出去：界面要在那一格里摆 8 个星，
		// 而且没设密钥的提供商 Pi 根本不列进 /model（实测 A/B 对照），不标出来人就只好看不到。
		串, _ := 值.(string)
		条["有密钥"] = strings.TrimSpace(串) != ""
		delete(条, "apiKey")
	} else {
		条["密钥状态"] = "未配置"
		条["有密钥"] = false
	}
	if _, 在 := 条["headers"]; 在 {
		条["有自定义请求头"] = true
		delete(条, "headers")
	}
}

// 密钥状态 apiKey 的四种形状（pi 文档 models.md）：字面值、$NAME 环境变量插值、
// !command 取输出、空。界面按这四种给不同文案，绝不回显内容。
func 密钥状态(值 any) string {
	串 := strings.TrimSpace(fmt.Sprint(值))
	if 串 == "" || 串 == "<nil>" {
		return "未配置"
	}
	switch {
	case strings.HasPrefix(串, "$"):
		return "已配置（环境变量 " + 串 + "，没导出就拿不到）"
	case strings.HasPrefix(串, "!"):
		return "已配置（命令现取输出）" // 不把命令内容上界面：那串里往往就写着真密钥
	}
	// 不报长度也不报尾字：那是把密钥喂给人看，界面上只需要知道“有”还是“没有”。
	return "已配置（明文）"
}

// 模型清单 一条提供商的界面形状。提供商 直接给 map（已经剔过敏感），字段名沿用 Pi 的英文名，
// 这样 models[] 里那些我们不在界面上摆的字段（compat/cost/…）能原样回到前端再原样回来。
type 模型清单 struct {
	配置根 string
	文件  string
	存在  bool
	默认  map[string]any
	提供商 []map[string]any
}

// 读模型配置 读 models.json + settings.json，拼成界面一份数据。
// models.json 不存在不算错（还没配过），报告里带着「文件不存在」这件事。
func 读模型配置() (*模型清单, error) {
	路, 错误 := pi配置文件闸(模型配置文件名)
	if 错误 != nil {
		return nil, 错误
	}
	档, 错误 := 读JSON文档(路)
	if 错误 != nil {
		return nil, 错误
	}
	出 := &模型清单{配置根: filepath.Dir(路), 文件: 路, 存在: 文件存在(路)}

	设, 错误 := 读JSON文档(filepath.Join(filepath.Dir(路), 用户配置文件名))
	if 错误 != nil {
		设 = map[string]any{} // settings.json 读不动不该连累模型列表：默认模型那行老实写「读不到」
		出.默认 = map[string]any{"文案": 错误.Error()}
	} else {
		出.默认 = map[string]any{"defaultProvider": 设["defaultProvider"], "defaultModel": 设["defaultModel"]}
	}
	原始, _ := 档["providers"].(map[string]any)
	出.提供商 = make([]map[string]any, 0, len(原始))
	for 号, 值 := range 原始 {
		条, 在 := 值.(map[string]any)
		if !在 {
			continue // 结构不合预期的条目跳过而不是报错：界面上少一条，比整页打不开好
		}
		抄 := map[string]any{}
		for k, v := range 条 {
			抄[k] = v
		}
		抄["id"] = 号
		剔敏感(抄)
		if 模型s, 在 := 抄["models"].([]any); 在 {
			清 := make([]any, 0, len(模型s))
			for _, 模 := range 模型s {
				条2, 在 := 模.(map[string]any)
				if !在 {
					continue
				}
				抄2 := map[string]any{}
				for k, v := range 条2 {
					抄2[k] = v
				}
				剔敏感(抄2) // 模型级也能覆盖 baseUrl/apiKey（pi 支持），一起剔
				清 = append(清, 抄2)
			}
			抄["models"] = 清
		}
		出.提供商 = append(出.提供商, 抄)
	}
	// 稳定的顺序：默认在用的那个排最前，其余按 id。扫 map 每次顺序都变，界面会跳。
	默, _ := 出.默认["defaultProvider"].(string)
	sort.SliceStable(出.提供商, func(i, j int) bool {
		甲, _ := 出.提供商[i]["id"].(string)
		乙, _ := 出.提供商[j]["id"].(string)
		if 甲 == 默 || 乙 == 默 {
			return 甲 == 默
		}
		return 甲 < 乙
	})
	return 出, nil
}

// ── 写：字段级合并，保住界面上没摆的字段 ─────────────────────────────────────

// 提供商号正则 原本照 pi 文档 customRouteHint：只收小写字母开头。老板 2026-12-11 把口径改了：
// 提供商 ID 就直接用分类名（「分类＝提供商」），而分类名里有大写（Strata、Deepseek）也有中文，
// 所以这里放开到「字母（含中文）或下划线开头」，后面字母、数字、. _ - 都行。
// ★仍然禁止数字开头：`8080` 这种号会被后面的鉴权逻辑当成环境变量名一类东西。
// ★仍然禁止空格：这个号要拼进 pi 的 /model 提供商号／模型号 里，带空格就没法打。
var 提供商号正则 = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}._-]{0,63}$`)

// 容量数字 认 268288 / 256K / 1M / 128k 这几种写法。界面允许人写 K/M，存盘一律纯数字——
// Pi 的 contextWindow 要的是整数，别把「256K」原样写进去赌它认。
func 容量数字(文 string) (int64, error) {
	串 := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(文), ",", ""))
	串 = strings.TrimSuffix(串, "TOKENS")
	串 = strings.TrimSpace(串)
	if 串 == "" {
		return 0, nil
	}
	倍 := int64(1)
	switch {
	case strings.HasSuffix(串, "K"):
		倍, 串 = 1024, strings.TrimSpace(串[:len(串)-1])
	case strings.HasSuffix(串, "M"):
		倍, 串 = 1024*1024, strings.TrimSpace(串[:len(串)-1])
	}
	数, 错误 := strconv.ParseFloat(串, 64)
	if 错误 != nil || 数 <= 0 {
		return 0, fmt.Errorf("「%s」不是容量：写 268288、256K 或 1M 这样", 文)
	}
	return int64(数 * float64(倍)), nil
}

var 协议白名单 = map[string]string{
	"openai-completions":    "OpenAI Chat Completions",
	"openai-responses":      "OpenAI Responses",
	"anthropic-messages":    "Anthropic Messages",
	"google-generative-ai":  "Google Generative AI",
	"mistral-conversations": "Mistral Conversations",
}

// ── 模型组：三家 harness 共用的「一家提供商」表达 ────────────────────────
//
// 界面表单 → 组自表单（只管校验与组装，不碰盘）→ 一个 模型组 → 这一家的落盘函数。
// Pi 的落盘函数就是下面这支 写Pi配置文件；以后接 OpenCode／DeepSeek 就再加
// 写OpenCode配置文件／写DeepSeek配置文件（放 模型设置多工具.go），**收的都是同一个 模型组**，
// 只有「拆成各家文件格式」那一步分头写（老板 2026-12-12 令：上游只有一份表达，
// 别每接一家就把校验与字段对照重写一遍）。
//
// ★通用字段只放三家都有的概念。某一家特有的键（Pi 的 compat／cost／thinkingLevelMap、
//
//	OpenCode 的 package、DeepSeek 的 YAML 结构）不进通用字段：落盘函数以磁盘上那一条为底，
//	界面上没摆的键原样留住。
type 模型组 struct {
	ID   string // 这一家自己的号（界面上「提供商 id」那一格，聊天室里它＝分类名）
	原键   string // 盘上现在叫哪个键；改了 id 或 名称 就跟这个不同，空＝新建
	名称   string // 显示名；空＝这一格不写
	地址   string // 已去尾斜杠、已过 URL 形状检查；空＝不动
	协议   string // 线格式；空＝不动（内置提供商就靠这个「不动」）
	密钥   string // 空＝不动；"-"＝清掉；其余＝新值（已过 ASCII 检查）
	分类   string // 聊天室的分组名（Pi 不认这个键，见 分类字段名）
	模型列表 []模型条目 // 界面上那张表；交了模型 为 false 时不看它
	新建   bool   // 盘上原本没这一家；由落盘函数读盘后回填

	// 下面三个开关只管一件事：这一格「没交」与「交了空值」不是一回事。
	// 没交＝原值不动（脚本只改地址时走这一路）；交了空值＝人真清掉了（分类、名称都是）。
	交了分类 bool // 区分「没交这一格＝原值不动」与「交了空串＝清除」
	交了名称 bool // 同一条规矩：没交就别拿空名重算提供商键，否则等于替人改了名
	交了模型 bool // 界面交了模型列表（空数组也算：那是「模型全删了」）

	放行无密钥 bool // 界面上被 缺密钥的 拦过一次、人明确点了「没有密钥，照样保存」才带这个（见 写Pi配置文件）
}

// 模型条目 一条模型记录要记全的那 11 项（老板 2026-12-12 数界面上那两块定的）。
// ★关键：所属提供商那 5 项**每条模型自己带着**，不靠去父级查——「是不是同一个模型」得
//
//	拿一条记录自己就能分辨（同一个模型 ID 挂在另一家、另一地址下面就是另一个模型），
//	而且 OpenCode 是 providers→models 两层、DeepSeek 那份是平铺的，把 11 项摊平在条目上，
//	各家拼自己的格式时才不用回头找爹。
//
// 以后 Pi 多出个新参数（界面上多摆一格），这里加一项、各家落盘函数各写一行就通了。
type 模型条目 struct {
	// —— 提供商那 5 项（同一家每条重复，故意的）——
	提供商号 string // id
	提供商名 string // name（显示名）
	地址   string // baseUrl
	协议   string // api
	密钥   string // apiKey；空＝不动，"-"＝清掉
	// —— 模型这 6 项 ——
	ID   string
	显示名  string
	上下文  string // 原样写法：268288／256K／1M；折成整数是各家落盘函数自己算（Pi 用 容量数字）
	最大输出 string
	推理   bool
	图片   bool
}

// 摊平 把提供商那 5 项盖到每一条模型上（同一个组里提供商字段永远同一个值）。
// 组自表单 末尾已经调过一次；读盘那一路（读成 模型组）也走它，两边交出去的记录一样齐。
func (组 *模型组) 摊平() []模型条目 {
	出 := make([]模型条目, 0, len(组.模型列表))
	for _, 条 := range 组.模型列表 {
		条.提供商号 = 组.ID // 号只有一个（分类名）；名称每行可以不一样，别拿组级的去盖
		// ★条目自己填了地址就用自己的：同一分类下摆 8079／8080／8082 三个端口，
		//   改其中一格不能把另外两条一起改掉（只有「获取可用模型」那一手才把一批填成同一个地址）。
		if 条.提供商名 == "" {
			条.提供商名 = 组.名称
		}
		if 条.地址 == "" {
			条.地址 = 组.地址 // 新建一行还没填：拿提供商地址当个开头
		}
		if 条.协议 == "" {
			条.协议 = 组.协议
		}
		if 条.密钥 == "" {
			条.密钥 = 组.密钥
		}
		出 = append(出, 条)
	}
	return 出
}

// 组自表单 把界面那套表单字段收成一个 模型组。校验全在这儿：ID 形状、URL 形状、协议白名单、
// 分类长度、密钥 ASCII、模型行的必填与重名与容量写法——原先散在 存提供商 与 合并模型 两处，
// 收拢到这一支，三家才共用同一道门。
// ★只管校验与组装，不读盘：「这家在盘上有没有」得读了盘才知道，留给各家的落盘函数。
func 组自表单(号 string, 表 map[string]string) (*模型组, error) {
	号 = strings.TrimSpace(号)
	if !提供商号正则.MatchString(号) {
		return nil, fmt.Errorf("Provider ID 要用字母（中文也行）或下划线开头，后面接字母、数字、. _ - 都可以，现在这个「%s」不行", 号)
	}
	组 := &模型组{ID: 号, 原键: strings.TrimSpace(表["原提供商ID"])}
	// 界面上被拦过一次、人点了「没有密钥，照样保存」才会带这一格；不带就一律拦（见 缺密钥的）。
	组.放行无密钥 = strings.TrimSpace(表["密钥放行"]) == "1"
	地址 := strings.TrimRight(strings.TrimSpace(表["API地址"]), "/")
	if 地址 != "" {
		if 错误 := 看URL像话(地址); 错误 != nil {
			return nil, 错误
		}
		组.地址 = 地址
	}
	if 协议 := strings.TrimSpace(表["API协议"]); 协议 != "" {
		if _, 在 := 协议白名单[协议]; !在 {
			return nil, fmt.Errorf("不认识 API 协议 %s（能选：%s）", 协议, 协议清单())
		}
		组.协议 = 协议
	}
	if 交了, 在 := 表["名称"]; 在 {
		组.交了名称 = true
		组.名称 = strings.TrimSpace(交了)
	}
	组.密钥 = strings.TrimSpace(表["API密钥"])
	// 密钥最终要进 HTTP 头（Authorization: Bearer …），Node 的头只认 Latin1。
	// 填了中文密钥：保存能成、界面看不出问题，Pi 要到发请求那一刻才炸（实测报
	// Cannot convert argument to a ByteString）。所以在写盘前就拒掉，别让人把雷埋进配置。
	if 组.密钥 != "" && 组.密钥 != "-" {
		if 位, 字, 有 := 首个非ASCII(组.密钥); 有 {
			return nil, fmt.Errorf("API密钥 第 %d 个字符是 %q，不是可见 ASCII：Pi 会把它塞进 Authorization 头，"+
				"Node 只接受 Latin1，要到发请求时才报错。本地端点随手填个 ASCII 占位值就行（比如 placeholder）", 位, 字)
		}
	}
	// 分类跟「名称」不同：**没交这一格＝原值不动**，交空串才清除——以后别的调用方
	// （其它程序的适配器）不关心分组，不该连带把人的分类抹掉。
	if 交了, 在 := 表["分类名"]; 在 {
		组.交了分类 = true
		类 := strings.TrimSpace(交了)
		if len([]rune(类)) > 分类最长 {
			return nil, fmt.Errorf("分类名 太长了（%d 字，最多 %d 字）：它是分组标题，不是模型名", len([]rune(类)), 分类最长)
		}
		组.分类 = 类
	}
	列, 错误 := 解析表单模型(表["模型JSON"])
	if 错误 != nil {
		return nil, 错误
	}
	组.模型列表 = 列
	组.交了模型 = strings.TrimSpace(表["模型JSON"]) != ""
	组.模型列表 = 组.摊平() // 交出去的每一条都自带那 11 项（提供商那 5 项跟着走）
	return 组, nil
}

// 存提供商 界面上点「保存」那条路的入口：收表单 → 交给 Pi 的落盘函数。
// 真正写盘的都在 写Pi配置文件 —— 那是「一家 harness 一支」的那一支；以后
// OpenCode／DeepSeek 各配一支自己的，上游这两行走同样的路。
func 存提供商(号 string, 表 map[string]string) (string, error) {
	组, 错误 := 组自表单(号, 表)
	if 错误 != nil {
		return "", 错误
	}
	return 写Pi配置文件(组)
}

// Pi提供商键 Pi 配置文件里 providers 下那个键名（老板 2026-12-12 定）：**id＋名称 直连**，
// id=Strata、名称=8080 → 键＝Strata8080。★两处一样时只取一份：各家 harness 里 id 与显示名
// 常常同值，照拼就成了 StrataStrata；名称留空同理只取 id。
// 这条规则属于「Pi 这一家」，所以写在这支落盘函数旁边，不进 模型组 那套通用表达。
func Pi提供商键(组 *模型组) string {
	号, 名 := 去空白(组.ID), 去空白(组.名称)
	if 名 == "" || strings.EqualFold(名, 号) {
		return 号
	}
	return 号 + 名
}

// Pi内置提供商 Pi 自己认得的提供商 id。写进 models.json 时它们只是「覆盖项」（比如把内置提供商
// 拄到代理后面），id 一个字都不能动——Pi 按这个键找回自带的模型目录与鉴权。所以这一类不参与
// 「id＝分类名＋端口」的自动命名，也不卡「新建必须带分类」。来源：pi 1.9.0 docs/models.md 与各提供商目录。
var Pi内置提供商 = map[string]bool{
	"anthropic": true, "openai": true, "openai-codex": true, "azure-openai-responses": true,
	"google-generative-ai": true, "google-vertex": true, "xai": true, "groq": true, "mistral": true,
	"deepseek": true, "moonshot": true, "kimi": true, "minimax": true, "zai": true, "cerebras": true,
	"together": true, "cohere": true, "perplexity": true, "typesafe": true, "openrouter": true,
	"cloudflare-workers-ai": true, "vercel-ai-gateway": true, "opencode": true, "opencode-go": true,
	"baseten": true, "github-copilot": true,
}

func 是内置提供商(号 string) bool {
	return Pi内置提供商[strings.ToLower(strings.TrimSpace(号))]
}

// 归一 只用来比分类：小写、去掉空格与 - _。界面上 Strata／strata／STRATA_ 都该算同一类。
func 归一(串 string) string {
	种 := strings.ToLower(strings.TrimSpace(串))
	return strings.NewReplacer(" ", "", "\t", "", "-", "", "_", "").Replace(种)
}

// 去空白 名称是给人看的，本来就能带空格（「本机 8080」），而 providers 的键不能有空格：拼之前剔掉。
func 去空白(串 string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(串)), "")
}

// 定位提供商 找盘上哪一条就是「这一家」。顺序：界面交回的原键 → 按 id 反查 → 就当新键。
// 为什么光比键不够：键＝id＋名称，改了任一个键就变，不反查的话改个显示名会在配置里
// 多出第二条（旧的那条还赖着）。反查靠「键 截掉名称 就是 id」；只有唯一一条截得上才算，
// 撞了两条宁可当新建，也不能猜错去改别人那一家的配置。
func 定位提供商(原始 map[string]any, 号, 原键 string) string {
	if 原键 != "" {
		if _, 在 := 原始[原键]; 在 {
			return 原键
		}
	}
	if 号 != "" {
		撞 := []string{}
		for 盘键, 值 := range 原始 {
			条, _ := 值.(map[string]any)
			名, _ := 条["name"].(string)
			if strings.TrimSuffix(盘键, 去空白(名)) == 号 {
				撞 = append(撞, 盘键)
			}
		}
		if len(撞) == 1 {
			return 撞[0]
		}
	}
	return 号
}

// 换默认提供商指向 提供商在盘上改了名（providers 的键变了），settings.json 里的 defaultProvider
// 却还指着旧键，Pi 下次启动就会去找一个不存在的提供商。跟着换过去。
// settings.json 摸不到／读不动都不该把「改名」这件事整体弄失败，所以只记日志不报错。
func 换默认提供商指向(旧, 新 string) {
	路, 错误 := pi配置文件闸(用户配置文件名)
	if 错误 != nil {
		日志f("  模型设置：默认模型指过去没改成（摸不到 settings.json）：%v", 错误)
		return
	}
	设, 错误 := 读JSON文档(路)
	if 错误 != nil {
		日志f("  模型设置：默认模型指过去没改成（settings.json 读不动）：%v", 错误)
		return
	}
	if 串, _ := 设["defaultProvider"].(string); 串 != 旧 {
		return
	}
	设["defaultProvider"] = 新
	if 错误 := 写JSON文档(路, 设); 错误 != nil {
		日志f("  模型设置：默认模型指向 %s→%s 没写进去：%v", 旧, 新, 错误)
		return
	}
	日志f("  模型设置：默认模型指向跟着改名：%s → %s", 旧, 新)
}

// ── 十一项：除重口径（老板 2026-12-18 定）───────────────────────────────────
// 除重只看**界面上那 11 格是否全一样**：模型分组／提供商名称／API 地址／API 协议／API 密钥／
// 模型 ID／显示名／上下文窗口／最大输出／推理／图片。**「模型 ID 相同就算重复」这条已清除**——
// 他的实际场景是同一个 GGUF 让新旧两版推理框架各跑一个端口（8080／8082），两边报回来的模型 ID
// 一模一样，而那是两个模型。核过 Pi 源码：getModel 是按 provider 分开找的
// （packages/ai/src/models.ts:498-500 `getModels(provider).find((m) => m.id === id)`），
// 所以不同提供商条目挂同一个 ID 确实能各用各的；只有同一条目内两条同 ID 才只会认一条。
// 归一只做该归一的：容量折成整数（256K＝262144）、两颗勾归 1／空、分类跟 去空白 同一把尺；
// 地址不转小写也不剪尾巴——端口差一个字符就是另一台机器。
func 十一项(分类, 名, 址, 议, 钥, 号, 显, 上, 出, 理, 图 string) string {
	return strings.Join([]string{去空白(分类), strings.TrimSpace(名), strings.TrimSpace(址),
		strings.TrimSpace(议), strings.TrimSpace(钥), strings.TrimSpace(号), strings.TrimSpace(显),
		上, 出, 理, 图}, "\x01")
}

// 容量键 把 268288／"256K"／JSON 数字折成同一个整数写法，与前端 容量值 同一把尺。
// 解析不动的原样返回：宁可让它跟别人判成两个，也不能把两个不同的值折成一个。
func 容量键(值 any) string {
	switch 具 := 值.(type) {
	case nil:
		return "0"
	case string:
		串 := strings.TrimSpace(具)
		if 串 == "" {
			return "0"
		}
		if 数, 错误 := 容量数字(串); 错误 == nil {
			return strconv.FormatInt(数, 10)
		}
		return 串
	case float64:
		return strconv.FormatInt(int64(具), 10)
	case int64:
		return strconv.FormatInt(具, 10)
	case int:
		return strconv.Itoa(具)
	}
	return ""
}

// 勾键 归一真假：表单交的是 "1"，盘上存的是真 bool。
func 勾键(值 any) string {
	switch 具 := 值.(type) {
	case bool:
		if 具 {
			return "1"
		}
	case string:
		switch strings.ToLower(strings.TrimSpace(具)) {
		case "1", "true", "on", "yes":
			return "1"
		}
	}
	return ""
}

// 图键 归一「图片」：盘上是 input: ["text","image"]，表单交的是含 image 的串。
func 图键(值 any) string {
	switch 具 := 值.(type) {
	case []any:
		for _, 项 := range 具 {
			if strings.EqualFold(取串(项), "image") {
				return "1"
			}
		}
	case string:
		if strings.Contains(strings.ToLower(具), "image") {
			return "1"
		}
	}
	return ""
}

// 表单行指纹 这一次保存里某一行的 11 格。分类不进键：解析表单模型 一次只处理一个分类，
// 判重也只在这批里比，两边分类天然相同，写进去不改变任何结论。
func 表单行指纹(条 map[string]any) string {
	return 十一项("", 表单字(条, "providerName"), 表单字(条, "address"), 表单字(条, "api"), 表单字(条, "key"),
		表单字(条, "id"), 表单字(条, "name"), 容量键(条["contextWindow"]), 容量键(条["maxTokens"]),
		勾键(条["reasoning"]), 图键(条["input"]))
}

// 盘上模型指纹 配置文件里某条提供商下某个模型的 11 格（与 表单行指纹 同一顺序、同一把尺）。
func 盘上模型指纹(条, 任 map[string]any) string {
	return 十一项(取串(条["chatroomCategory"]), 取串(条["name"]), 取串(条["baseUrl"]), 取串(条["api"]),
		取串(条["apiKey"]), 取串(任["id"]), 取串(任["name"]),
		容量键(任["contextWindow"]), 容量键(任["maxTokens"]), 勾键(任["reasoning"]), 图键(任["input"]))
}

func 查模型重复(原始 map[string]any) error {
	见过 := map[string]string{} // 十一项指纹 → 先占住它的那一家
	键们 := make([]string, 0, len(原始))
	for 号 := range 原始 {
		键们 = append(键们, 号)
	}
	sort.Strings(键们) // 固定顺序：同一家反复保存，报错文案不该每次换一个名字
	for _, 号 := range 键们 {
		条, _ := 原始[号].(map[string]any)
		地址 := 去空白(取串(条["baseUrl"]))
		if 地址 == "" {
			continue // 内置提供商没写 baseUrl：地址由 pi 自己给，没得比
		}
		for _, 任 := range 模型列表(条) {
			模 := 取串(任["id"])
			if 模 == "" {
				continue
			}
			身份 := 盘上模型指纹(条, 任)
			if 先, 在 := 见过[身份]; 在 {
				return fmt.Errorf("「%s」和「%s」里有一条模型十一项完全一样（地址／协议／密钥／模型 ID「%s」／显示名／"+
					"上下文窗口／最大输出／推理／图片全同）——同一个模型写了两遍。只要有一项不同就算两个模型，"+
					"同一个模型文件换个端口再跑一遍照样可以并存", 先, 号, 模)
			}
			见过[身份] = 号
		}
	}
	return nil
}

// 子组 「同一组」＝同一分类＋同一个 API 地址（老板 2026-12-12 定的分组法）。
// 配置文件里的**一个提供商条目就是一组**：同一分类（Strata）下摆 8079／8080／8082 三个端口，
// 就落成三条条目；改其中一组的地址只动那一组——这正是「11 项各自记录」要换来的效果。
type 子组 struct {
	键    string // providers 的键：id＋名称（名称留空就拿端口当区分量）
	名称   string
	地址   string
	协议   string
	密钥   string
	模型列表 []模型条目
	原键   string // 这一组在盘上原本叫什么（改了端口要靠它摘旧键）
}

// 分组 把一个 模型组（同一分类下的一批模型记录）按 API 地址切开。
// 顺序按地址第一次出现的次序，稳定：同一份表反复保存，条目次序不该抖。
func 分组(组 *模型组) []子组 {
	序 := []string{}
	堆 := map[string]*子组{}
	for i := range 组.模型列表 {
		条 := 组.模型列表[i]
		子, 在 := 堆[条.地址]
		if !在 {
			子 = &子组{名称: 条.提供商名, 地址: 条.地址, 协议: 条.协议, 密钥: 条.密钥}
			堆[条.地址] = 子
			序 = append(序, 条.地址)
		}
		子.模型列表 = append(子.模型列表, 条)
	}
	if len(序) == 0 { // 没交模型列表（脚本只改地址、只改密钥走这条）：按组级那一份算一组
		子 := &子组{名称: 组.名称, 地址: 组.地址, 协议: 组.协议, 密钥: 组.密钥}
		堆[子.地址] = 子
		序 = append(序, 子.地址)
	}
	出 := make([]子组, 0, len(序))
	for _, 地 := range 序 {
		子 := 堆[地]
		// 提供商 id ＝分类名＋端口（端口从这一组的 URL 里解析，老板 2026-12-12）：
		// 同一分类摆 8079／8080／8082 就自然是 Strata8079／Strata8080／Strata8082 三条条目，
		// 界面上那格 ID 根本不用手填。地址里没写端口（api.deepseek.com 这类）就只留分类名。
		// 人真在「名称」格里写了东西就听他的，不拿端口去顶。
		if 去空白(子.名称) == "" {
			// 名称留空默认＝分类名（老板 2026-12-12 截图：右边那格默认要跟分类名一样）；
			// 它只是给 Pi 的 name 当显示名，不参与 id，端口不参与。
			子.名称 = 组.分类
			if 子.名称 == "" {
				子.名称 = 组.ID
			}
		}
		// id 的“号”取**分类名**（老板 2026-12-12：id 不由用户填，＝分类名＋端口，改分类或换端口就自动换 id）。
		// 没交分类的老用法（脚本只改地址）才退回界面那个号，免得把已有条目的键抖了。
		if 是内置提供商(组.ID) { // 内置提供商的键是 Pi 定的，动一下就等于换了另一家
			子.键 = strings.TrimSpace(组.ID)
			出 = append(出, *子)
			continue
		}
		号 := 组.分类
		if 号 == "" {
			号 = 组.ID
		}
		// ★键里**不掺名称**（老板 2026-12-12：id 自动生成＝分类名＋端口，免得跟 Pi 内置提供商、
		//   扩展定义的那些 ID／名称撞车）：名称只当显示名落进 name，人爱怎么写怎么写。
		// 只有界面那条路（交了分类）才拼端口：脚本只改个地址、只换个密钥的老调用没分类，
		// 拼端口会把它们的键抖一遍，等于替人改了提供商名。
		端口 := ""
		if 组.交了分类 {
			端口 = 端口名(子.地址)
		}
		子.键 = 号
		if 端口 != "" && !strings.HasSuffix(号, 端口) {
			子.键 = 号 + 端口
		}
		// ★一律小写（老板 2026-12-12）：分类写成 Strata／strata／STRATA 都是同一个值，
		//   省得大小写不同就在配置里堆出几条其实是同一家。
		子.键 = strings.ToLower(子.键)
		出 = append(出, *子)
	}
	return 出
}

// 端口名 从地址里解析端口，用作提供商 id 的尾巴（分类 Strata ＋ 8082 → Strata8082）。
// 地址里没写端口就交空串——远程 API（api.deepseek.com 这种）一家一个地址，键就只留分类名。
func 端口名(地址 string) string {
	主 := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(地址), "https://"), "http://")
	主 = strings.Split(strings.TrimRight(主, "/"), "/")[0]
	if i := strings.LastIndex(主, ":"); i >= 0 && 主[i+1:] != "" {
		return 主[i+1:]
	}
	return ""
}

// 盘上组键 这一组在盘上现在叫哪个键：地址对上、且是同一分类才算。
// 认错了会把别家的条目当自己抄，比找不到更糟——找不到顶多多建一条，认错了是覆盖别人。
func 盘上组键(原始 map[string]any, 组 *模型组, 子 子组) string {
	地址 := 去空白(子.地址)
	if 地址 == "" { // 连地址都没交（脚本只改密钥、只清分类那类）：按原键→按 id 反查，别当新建
		猜 := 定位提供商(原始, 组.ID, 组.原键)
		if _, 在 := 原始[猜]; 在 {
			return 猜
		}
		if len(原始) == 1 { // 整份配置就这一条：不交地址的调用只可能冲着它来（换过分类后 id 已不是它）
			for 盘键 := range 原始 {
				return 盘键
			}
		}
		return 子.键
	}
	撞 := []string{}
	同址 := []string{}
	for 盘键, 值 := range 原始 {
		条, _ := 值.(map[string]any)
		if 去空白(取串(条["baseUrl"])) != 地址 {
			continue
		}
		if 组.分类 != "" && 归一(取串(条[分类字段名])) == 归一(组.分类) {
			return 盘键 // 分类对上（大小写不算数）：最硬的一条证据
		}
		同址 = append(同址, 盘键)
		名, _ := 条["name"].(string)
		if strings.TrimSuffix(盘键, 去空白(名)) == 组.ID {
			撞 = append(撞, 盘键) // 没写分类的老配置：靠「键 截掉名称 就是 id」认
		}
	}
	if len(撞) == 1 {
		return 撞[0]
	}
	// 没交分类的老调用（脚本只改地址）：这一地址在盘上只有一个条目就当是它，
	// 否则会另起一条、把原来那条当新建去拦（或直接留两条同址的）。多于一个就宁可当新建，不猜。
	if len(同址) == 1 && 组.分类 == "" {
		// 只给「没交分类」的老调用兜底（脚本只改地址、只换密钥）。
		// 交了分类就不兜：另一个分类下同地址是**另一家**，硬并过来会把别人的条目吃掉，
		// 而「同地址同模型 ID」该由 查模型重复 明确拦下、说清是哪两家。
		return 同址[0]
	}
	return 子.键
}

// 写Pi配置文件 把一个 模型组 落进 models.json。
// ★分组写：按「分类＋地址」切组，一组一条提供商条目（见 子组）。界面一次保存同一分类的
//
//	八个模型（分属三个端口），这里就落成三条条目，各自带自己的 baseUrl／api／apiKey。
//
// 其余规矩不变：以磁盘那一条为底只覆盖界面上摆的格子（compat／cost／thinkingLevelMap 活得下来）、
// models[] 按 id 对齐合并、备份失败就拒写（由 写JSON文档 兜）。
// 有密钥值 apiKey 可以是字面值、$NAME 环境变量插值、!command 现取输出：只要不是空就算有
// （判空口径与 密钥状态 一致，别两处各写一套）。
func 有密钥值(值 any) bool {
	串 := strings.TrimSpace(fmt.Sprint(值))
	return 串 != "" && 串 != "<nil>"
}

// 缺密钥的 算出「这次落盘之后，哪几家会没有 apiKey」。**必须在落盘之前问一遍**：
// 写完一家再报，拦下第三家时前两家已经改了，配置文件就只剩半套。
//
// 为什么这道闸值得拦（老板 2026-12-14 令：「这个 API key 在保存这一步时，重点把关」）：
// 没写 apiKey 的提供商，Pi 是**整家不列**，不是「能用、只是没密码」。PI 源码两处钉着：
// 可用表按 configuredProviders 过滤（core/model-runtime.ts:338-343
// `available: all.filter((model) => this.snapshot.configuredProviders.has(model.provider))`），
// hasConfiguredAuth 用的就是同一个集合（:556-557），setModel 碰到它直接 return false。
// 2026-12-14 现场实测：配置里三个模型，Pi 只认两个，缺的就是 strata8080 那家——它连 apiKey 字段都没有。
//
// 最容易踩的是**新建一条而那一格没填**：留空＝「不动」，可新建的条目盘上根本没东西可不动，
// 于是静默写出一条 Pi 不认的条目。（2026-12-14 核过一条常被误会的：只改端口**不会**丢密钥——
// 写一组 拿 子.原键 那一条拷底、写到新键、再摘旧键，apiKey 跟着走；盘上那家真丢密钥是因为
// 整条被摘掉之后重新添加时那一格没填。这里曾经照着「换端口会丢密钥」写文案，已按源码改掉。）
func 缺密钥的(原始 map[string]any, 子们 []子组) []string {
	缺 := []string{}
	for 序 := range 子们 {
		子 := &子们[序]
		if 是内置提供商(子.键) {
			continue // 内置提供商自带鉴权（写进 models.json 只是把它拄到代理后面），拦它就是添乱
		}
		盘上, 在 := 原始[子.原键].(map[string]any)
		盘上有 := 在 && 有密钥值(盘上["apiKey"])
		switch 子.密钥 {
		case "-": // 这次明摆着要清掉：盘上原本有密钥才算丢了一家
			if 盘上有 {
				缺 = append(缺, fmt.Sprintf("　· %s（%s）：这次勾了「清掉已存的密钥」，清完 Pi 就不列这一家了", 子.键, 子.地址))
			}
		case "": // 留空＝不动：那就得看盘上这一条到底有没有
			if 盘上有 {
				continue // 沿用盘上那份，没事
			}
			话 := fmt.Sprintf("　· %s（%s）：这一格留空", 子.键, 子.地址)
			if 在 {
				话 += "，而盘上对应的那条（" + 子.原键 + "）也没存过密钥"
			} else {
				话 += "，而这是新建的一条，盘上没任何地方存着它的密钥"
			}
			缺 = append(缺, 话)
		}
		// 其余就是这次填了新值：不拦（ASCII 形状在 解析表单 那一步已经查过）
	}
	return 缺
}

func 写Pi配置文件(组 *模型组) (string, error) {
	路, 错误 := pi配置文件闸(模型配置文件名)
	if 错误 != nil {
		return "", 错误
	}
	档, 错误 := 读JSON文档(路)
	if 错误 != nil {
		return "", 错误
	}
	原始 := map[string]any{}
	if 已, 在 := 档["providers"].(map[string]any); 在 {
		原始 = 已
	}
	// 名称那一格没交（脚本只改地址时就这样）就沿用盘上那份：否则名称变空、自动补成端口名，
	// 键跟着换，等于替人把提供商改了名。
	if !组.交了名称 {
		// 没交名称这一格＝名称不动：拿盘上那一份回填，否则名称变空、键跟着抖，等于替人改了名。
		// 靠 定位提供商 找（按原键→按 id 反查），比拿分类猜稳：脚本只改地址时常常连分类也不交。
		if 条, 在 := 原始[定位提供商(原始, 组.ID, 组.原键)].(map[string]any); 在 {
			if 名, _ := 条["name"].(string); 名 != "" {
				组.名称 = 名
			}
		}
	}
	组.模型列表 = 组.摊平()

	子们 := 分组(组)
	留下 := map[string]bool{} // 这一分类下这次还该存在的键，其余摘掉
	for 序 := range 子们 {
		子 := &子们[序]
		子.原键 = 盘上组键(原始, 组, *子)
		// 脚本只改地址／只换密钥（既没交分类也没交名称）：身份一个字都不动，键照盘上那个用。
		// 不然它会拿 号＋端口 重算一个新键，把盘上那一条摘掉、另起一条——替人改了提供商名。
		if 子.键 != 子.原键 && len(子们) == 1 && !组.交了分类 && !组.交了名称 {
			if _, 在 := 原始[子.原键]; 在 {
				子.键 = 子.原键
			}
		}
		// 只有一组、而且界面交回了原键：就按原键走——它比「拿地址猜」准。
		// 不顶这一下，把「乙」这行改名成「甲＋8081」时会被地址反猜成甲那一组，
		// 该拒的撞车就不报了（Test提供商改名后旧键与默认模型都跟着走 钉着）。
		if len(子们) == 1 && 组.原键 != "" {
			if _, 在 := 原始[组.原键]; 在 {
				子.原键 = 组.原键
			}
		}
		留下[子.原键] = true
		留下[子.键] = true
	}
	// ★三方计数的第一方（老板 2026-12-13 令）：把「本次交来几行 → 拆成几组 → 留下哪些键」全部打出来。
	//   同分类多端点时，前端若一个端点发一次 HTTP，后一发就会拿「这次没交到的」把前一发刚写的摘掉——
	//   日志里一眼可见：两次请求各自只交一组，第二次就把第一家摘了。
	子串 := make([]string, 0, len(子们))
	for 序 := range 子们 {
		子串 = append(子串, fmt.Sprintf("%s[%s]", 子们[序].键, 子们[序].地址))
	}
	日志f("  模型设置：分类「%s」本次交来 %d 行 → 拆成 %d 组：%s", 组.分类, len(组.模型列表), len(子们), strings.Join(子串, "、"))
	// ★密钥这一关（老板 2026-12-14 令）：要么这次交来的各家都有密钥，要么一家都不写。
	// 拦在前面是因为「保存成功但 Pi 里没有」最难查：界面上全绿，只有 Pi 那边少一家。
	// 【缺密钥】是留给界面的固定标记：前端认出它就弹一次二次确认，确认后才带 密钥放行=1 重来。
	if !组.放行无密钥 {
		if 缺 := 缺密钥的(原始, 子们); len(缺) > 0 {
			日志f("  模型设置：拦下保存——落盘后有 %d 家没有 API 密钥（放行格没勾）", len(缺))
			return "", fmt.Errorf("【缺密钥】先别保存：这次落盘后有 %d 家会没有 API 密钥，而 Pi 对这种提供商是整家不列（不进 /model，也不进「使用模型」清单）：\n%s\n本地 llama.cpp／Ollama 这类不收密钥的端点也得填个占位（比如 local）。填好再保存；确实要留空就点「没有密钥，照样保存」。",
				len(缺), strings.Join(缺, "\n"))
		}
	} else if 缺 := 缺密钥的(原始, 子们); len(缺) > 0 {
		日志f("  模型设置：界面带了「密钥放行」，这次允许 %d 家没密钥落盘（Pi 不会列这些家）", len(缺))
	}
	文案 := []string{}
	for 序 := range 子们 {
		动, 文, 错误 := 写一组(原始, 组, 子们[序], 序 == 0)
		if 错误 != nil {
			return "", 错误
		}
		文案 = append(文案, 文)
		_ = 动
	}
	// 这一分类下这次没写到的条目（端口删了、地址改了、名称改了）摘掉：
	// 留着就是 Pi 还在列、聊天室却再也管不着的僵尸条目。
	for 盘键, 值 := range 原始 {
		条, _ := 值.(map[string]any)
		if 组.分类 != "" && 取串(条[分类字段名]) == 组.分类 && !留下[盘键] {
			delete(原始, 盘键)
			换默认提供商指向(盘键, 子们[0].键)
			日志f("  模型设置：摘掉分类「%s」下这次没有的那组（%s）", 组.分类, 盘键)
		}
	}
	// 模型的身份证是「API 地址＋模型 ID」：整份扫一遍，绕过界面直接调接口也拦得住。
	if 错误 := 查模型重复(原始); 错误 != nil {
		return "", 错误
	}
	档["providers"] = 原始
	if 错误 := 写JSON文档(路, 档); 错误 != nil {
		return "", 错误
	}
	return strings.Join(文案, "\n"), nil
}

// 写一组 落一条提供商条目（＝分类下的一个地址），改的是传进来的 原始（写完由主函数一次性落盘）。
func 写一组(原始 map[string]any, 组 *模型组, 子 子组, 头一组 bool) (bool, string, error) {
	键, 找 := 子.键, 子.原键
	if !提供商号正则.MatchString(键) {
		return false, "", fmt.Errorf("id＋名称 拼出来的提供商 ID「%s」不合规则：只能用字母（中文也行）、数字、. _ -（空格会自己剔掉）", 键)
	}
	if 找 != 键 {
		if _, 撞 := 原始[键]; 撞 {
			return false, "", fmt.Errorf("拼出来的提供商 ID「%s」已经被另一家占着（分类 %s ／地址 %s）：给这一家的 名称 换个写法", 键, 组.分类, 子.地址)
		}
	}
	旧, 已存在 := 原始[找].(map[string]any)
	if !已存在 {
		旧 = nil
	}
	新建 := 旧 == nil
	组.新建 = 新建
	if len(原始) >= 模型最大提供商数 && 新建 {
		return false, "", fmt.Errorf("providers 已有 %d 条，够用了，先删掉不用的", len(原始))
	}
	if 新建 && 子.地址 == "" {
		return false, "", fmt.Errorf("自定义模型 API 得填 API 地址，例如 http://127.0.0.1:8080/v1")
	}
	// 新建一条必须带分类（老板 2026-12-11：聊天室里一切「添加」都建立在已选定分类之上）。
	// ★只卡新建：盘上已有的条目允许暂时没分类（只想改个密钥不该被卡住），
	//   也不破「交空串＝清除」那条既有语义（Test分类名落盘与清除 钉着）。
	if 新建 && 组.分类 == "" && !是内置提供商(组.ID) {
		return false, "", fmt.Errorf("新建提供商得带上分类：在「提供商分类」里挑一个或手输一个（聊天室的添加都挂在分类下面）")
	}
	抄 := map[string]any{}
	for k, v := range 旧 {
		抄[k] = v
	}
	if 子.地址 != "" {
		抄["baseUrl"] = 子.地址 // 自定义提供商必须有；改内置提供商时留空＝保持原值（内置的 baseUrl 由 Pi 给）
	}
	if 子.协议 != "" {
		抄["api"] = 子.协议
	}
	if 组.交了名称 || 子.名称 != "" {
		if 子.名称 != "" {
			抄["name"] = 子.名称
		} else {
			delete(抄, "name")
		}
	}
	if 组.交了分类 {
		if 组.分类 == "" {
			delete(抄, 分类字段名)
		} else {
			抄[分类字段名] = 组.分类
		}
	}
	switch 子.密钥 {
	case "": // 留空＝不动它：编辑时界面上不回显旧密钥，这是唯一合理的解释
	case "-": // 哨兵：界面上那颗「清掉密钥」
		delete(抄, "apiKey")
	default:
		抄["apiKey"] = 子.密钥
	}
	模型s, 错误 := 合并Pi模型(抄["models"], 子.模型列表)
	if 错误 != nil {
		return false, "", 错误
	}
	// 交了模型列表就照它写（空数组也算：人在界面上把模型全删了，就该真没）；没交就不动那一份。
	if 组.交了模型 {
		抄["models"] = 模型s
	} else {
		模型s = 盘上模型(抄["models"])
	}
	// api 的三条来路：表单选了、磁盘上原本就有、或者这一条根本不挂模型——
	// 最后那条就是 pi 文档推荐的「把内置提供商拄到代理后面」（只写一个 baseUrl）：
	// 协议与模型目录都是 pi 自带的，这里硬写一个 api 反而会把它的线格式改坏。
	if _, 在 := 抄["api"]; !在 {
		for _, 任 := range 模型s {
			if 条, _ := 任.(map[string]any); 条["api"] == nil {
				return false, "", fmt.Errorf("得选一个 API 协议（本地 llama.cpp／vLLM／Ollama 这类选 OpenAI Chat Completions）")
			}
		}
	}
	原始[键] = 抄
	if 找 != 键 {
		delete(原始, 找) // 改了名或换了端口就把旧键摘掉：留着等于同一家在配置里出现两遍
		换默认提供商指向(找, 键)
	}
	动 := "已新增"
	if 已存在 {
		动 = "已保存"
	}
	日志f("  模型设置：%s 提供商 %s（%s，%d 个模型）", 动, 键, 子.地址, len(模型s))
	return 已存在, 保存文案(动, 键, len(模型s), 抄), nil
}

// 保存文案 拼保存成功的提示。没设密钥时多嗂一句：同一家只差没写 apiKey，
// pi --list-models 就不列它、TUI 的 /model 也只当它不存在（2026-12-04 副本目录里 A/B 对照实测）。
// 不提醒的话，人只会看到“保存成功了但 Pi 里没有”，然后就没有然后了。
func 保存文案(动, 号 string, 数 int, 提 map[string]any) string {
	文 := fmt.Sprintf("%s %s，共 %d 个模型。Pi 里按 /model 就能看到（不用重启）", 动, 号, 数)
	if 串, _ := 提["apiKey"].(string); strings.TrimSpace(串) == "" {
		文 += "\n★这家没设 API 密钥：Pi 不会把它列进 /model（对照实验：补个任意 ASCII 占位值就列了）。" +
			"llama.cpp／Ollama 这类本地端点不收密钥也得填个占位（如 local），填完再点一次保存。"
	}
	return 文
}

// 合并模型 磁盘上那一份 与 界面交回来那一份 对齐成一份：
//
//	同 id  → 以磁盘条目为底，只覆盖界面上摆的这几个字段（compat/cost/samplingParams… 留住）
//	新 id  → 照界面新建一条
//	没了   → 磁盘上那条删掉（界面上点了「删模型」就该真没了）
//
// 界面上没摆的字段不参与合并的只有 inputLimits / compat / cost / thinkingLevelMap 等：
// 它们既不在表单里，也就不在交回来的 JSON 里，靠「以磁盘为底」活下来。
// 合并模型 Pi 那条路的老入口（测试与脚本都直接拿 磁盘＋表单JSON 调它）：
// 解析表单 → 合并Pi模型。新代码请用 组自表单 ＋ 写Pi配置文件。
func 合并模型(磁盘 any, 表单JSON string) ([]any, error) {
	if strings.TrimSpace(表单JSON) == "" {
		return 盘上模型(磁盘), nil // 没交列表＝保持磁盘那一份不动（脚本只改地址时走这条）
	}
	列, 错误 := 解析表单模型(表单JSON)
	if 错误 != nil {
		return nil, 错误
	}
	return 合并Pi模型(磁盘, 列)
}

// 盘上模型 把磁盘那份 models[] 原样端出来（只认带 id 的 map 条目，顺序不变）。
func 盘上模型(磁盘 any) []any {
	列, _ := 磁盘.([]any)
	出 := make([]any, 0, len(列))
	for _, 条 := range 列 {
		if 项, 在 := 条.(map[string]any); 在 {
			if 号, _ := 项["id"].(string); 号 != "" {
				出 = append(出, 项)
			}
		}
	}
	return 出
}

// 解析表单模型 把界面交回来的模型列表 JSON 收成 []模型条目，顺手做掉与格式有关的拒绝：
// 条数上限、空 ID、同一家内重名、容量写法不像话。报错都点名第几行——一次交十几个模型，
// 不说哪一行人就只能一行一行猜。
func 解析表单模型(表单JSON string) ([]模型条目, error) {
	if strings.TrimSpace(表单JSON) == "" {
		return nil, nil
	}
	交 := []map[string]any{}
	if 错误 := json.Unmarshal([]byte(表单JSON), &交); 错误 != nil {
		return nil, fmt.Errorf("模型列表没解析动：%w", 错误)
	}
	if len(交) > 模型最大条目数 {
		return nil, fmt.Errorf("一个提供商挂 %d 个模型，太多了（上限 %d）", len(交), 模型最大条目数)
	}
	出 := make([]模型条目, 0, len(交))
	见过 := map[string]bool{}
	for i, 条 := range 交 {
		号 := strings.TrimSpace(表单字(条, "id"))
		if 号 == "" {
			return nil, fmt.Errorf("第 %d 行模型没填模型 ID", i+1)
		}
		// ★除重口径（老板 2026-12-18 定）：**十一项全一样才算重复**，「模型 ID 相同」「同地址同 ID」
		//   都不再是理由。他要把同一个 GGUF 在 8080 与 8082 两版框架上各挂一份，两边模型 ID 必然相同；
		//   同一条目内两份同 ID 而参数不同，也让他落得下去（界面另有提醒：Pi 在同一条目里按 ID 只认一条）。
		键 := 表单行指纹(条)
		if 见过[键] {
			return nil, fmt.Errorf("第 %d 行与前面某一条十一项完全一样（提供商名称／API 地址／协议／密钥／模型 ID「%s」／"+
				"显示名／上下文窗口／最大输出／推理／图片全同）——同一个模型写两遍没意义。"+
				"只要有一项不同就算两个模型，可以并存", i+1, 号)
		}
		见过[键] = true
		上 := strings.TrimSpace(表单字(条, "contextWindow"))
		出量 := strings.TrimSpace(表单字(条, "maxTokens"))
		if _, 错误 := 容量数字(上); 错误 != nil {
			return nil, fmt.Errorf("第 %d 行「上下文窗口」：%w", i+1, 错误)
		}
		if _, 错误 := 容量数字(出量); 错误 != nil {
			return nil, fmt.Errorf("第 %d 行「最大输出」：%w", i+1, 错误)
		}
		出 = append(出, 模型条目{ID: 号, 显示名: strings.TrimSpace(表单字(条, "name")),
			上下文: 上, 最大输出: 出量,
			推理: 表单字(条, "reasoning") == "1", 图片: strings.Contains(表单字(条, "input"), "image"),
			// 每条模型自己那三格：同一分类下 8079／8080／8082 各挂各的，不能共一份地址
			地址: strings.TrimSpace(表单字(条, "address")),
			协议: strings.TrimSpace(表单字(条, "api")), 密钥: strings.TrimSpace(表单字(条, "key")),
			提供商名: strings.TrimSpace(表单字(条, "providerName"))})
	}
	return 出, nil
}

// 合并Pi模型 磁盘上那一份 与 模型条目 对齐成一份 Pi 的 models[]：
// 同 id → 以磁盘条目为底，只覆盖界面上摆的这几个字段（compat/cost/samplingParams… 留住）
// 新 id → 照条目新建一条；盘上有、列表里没了 → 那条删掉。
// ★界面上没摆的字段不参与合并：它们既不在表单里，也就不在交回来的 JSON 里，靠「以磁盘为底」活下来。
func 合并Pi模型(磁盘 any, 条目 []模型条目) ([]any, error) {
	旧 := map[string]map[string]any{}
	if 列, _ := 磁盘.([]any); len(列) > 0 {
		for _, 条 := range 列 {
			if 项, 在 := 条.(map[string]any); 在 {
				if 号, _ := 项["id"].(string); 号 != "" {
					旧[号] = 项
				}
			}
		}
	}
	出 := make([]any, 0, len(条目))
	for i, 条 := range 条目 {
		底 := map[string]any{}
		for k, v := range 旧[条.ID] {
			底[k] = v
		}
		底["id"] = 条.ID
		if 条.显示名 != "" {
			底["name"] = 条.显示名
		} else {
			delete(底, "name")
		}
		上下, 错误 := 容量数字(条.上下文)
		if 错误 != nil {
			return nil, fmt.Errorf("第 %d 行「上下文窗口」：%w", i+1, 错误)
		}
		输出, 错误 := 容量数字(条.最大输出)
		if 错误 != nil {
			return nil, fmt.Errorf("第 %d 行「最大输出」：%w", i+1, 错误)
		}
		落整 := func(键 string, 值 int64) {
			if 值 > 0 {
				底[键] = 值
			} else {
				delete(底, 键) // 界面清空＝回到「用端点/内置默认」，不是「写个 0 进去」
			}
		}
		落整("contextWindow", 上下)
		落整("maxTokens", 输出)
		// 地址／协议／密钥 不往模型级写：写配置文件前已按「分类＋地址」分过组，
		// 同一组里的模型地址本来就同一个，都归提供商条目那一份（见 子组）。
		if 条.推理 {
			底["reasoning"] = true
		} else if _, 在 := 底["reasoning"]; 在 {
			底["reasoning"] = false
		}
		// input 只在界面上真勾了图片时才写：只支持文本是 Pi 的缺省，不必占一行配置。
		if 条.图片 {
			底["input"] = []any{"text", "image"}
		} else if 现有, 在 := 底["input"].([]any); 在 && !含图片(现有) {
			delete(底, "input")
		} else if _, 在 := 底["input"]; 在 {
			底["input"] = []any{"text"}
		}
		出 = append(出, 底)
	}
	return 出, nil
}

func 含图片(列 []any) bool {
	for _, 项 := range 列 {
		if 串, _ := 项.(string); 串 == "image" {
			return true
		}
	}
	return false
}

// 表单字 从解出来的模型行里取一个字符串字段，顺手认一下数字（前端也可能直接交数字）。
func 表单字(条 map[string]any, 键 string) string {
	switch 值 := 条[键].(type) {
	case nil:
		return ""
	case string:
		return 值
	case float64:
		return strconv.FormatInt(int64(值), 10)
	case bool:
		if 值 {
			return "1"
		}
		return ""
	}
	return fmt.Sprint(条[键])
}

// 删提供商 从 models.json 里摘掉一条。被删的是默认模型那条时，顺手把 settings.json 里的
// defaultProvider/defaultModel 也清掉——留着指向一个不存在的提供商，Pi 下次启动会愣住。
func 删提供商(号 string) (string, error) {
	号 = strings.TrimSpace(号)
	路, 错误 := pi配置文件闸(模型配置文件名)
	if 错误 != nil {
		return "", 错误
	}
	档, 错误 := 读JSON文档(路)
	if 错误 != nil {
		return "", 错误
	}
	原始, _ := 档["providers"].(map[string]any)
	旧, 在 := 原始[号]
	if !在 {
		return "", fmt.Errorf("没有名为 %s 的提供商（可能被别人改过了，关掉面板重开一次看看）", 号)
	}
	// ★先探这一条是不是「改内置提供商的 baseUrl」：那种情况下 providers[id] 里根本没有
	//   models，删掉它等于把 Pi 内置的整个提供商从配置里删了（界面上看着只是改了个地址）。
	//   这种条目删的动作＝把 baseUrl/api 那几项还原，而不是删整条。
	自建 := false
	if 模型s, 在 := 旧.(map[string]any)["models"].([]any); 在 && len(模型s) > 0 {
		自建 = true
	}
	delete(原始, 号)
	档["providers"] = 原始
	if 错误 := 写JSON文档(路, 档); 错误 != nil {
		return "", 错误
	}
	文案 := "已删除 " + 号
	if !自建 {
		文案 = "已还原 " + 号 + "（它只是改过地址的内置提供商，Pi 自带的模型目录跟着回来了）"
	}
	设路, _ := pi配置文件闸(用户配置文件名)
	if 设, 错误 := 读JSON文档(设路); 错误 == nil {
		if 指, _ := 设["defaultProvider"].(string); 指 == 号 {
			delete(设, "defaultProvider")
			delete(设, "defaultModel")
			if 错误 := 写JSON文档(设路, 设); 错误 == nil {
				文案 += "；默认模型原本指着它，已一并清空，下次进 Pi 由它自己挑"
			}
		}
	}
	日志f("  模型设置：删除提供商 %s（自建=%v）", 号, 自建)
	return 文案, nil
}

// 清空模型 把 models.json 的 providers 整个清空——老板 2026-12-11 要的一键：想推倒重来时
// 不用一家一家删，也不会被「一家至少留一个模型」卡住（那条规则本身没错，它防的是把一家写空，
// 只是不适合「整体清空」这个用法）。$schema 等其余键原样留着；
// settings.json 里的 defaultProvider/defaultModel 一并清掉——留着指向不存在的提供商，Pi 下次启动会愧住。
// ★写盘走 写JSON文档，它对所有写盘动作统一先备份、备份失败就不写（:275，测试④钉着）——
//
//	这里不另做备份，也不给它开特例；在唯一的兑底安全网上为单个动作开洞不值。
func 清空模型() (string, error) {
	路, 错误 := pi配置文件闸(模型配置文件名)
	if 错误 != nil {
		return "", 错误
	}
	档, 错误 := 读JSON文档(路)
	if 错误 != nil {
		return "", 错误
	}
	原始, _ := 档["providers"].(map[string]any)
	家数, 模型数 := 0, 0
	for _, 条 := range 原始 {
		家数++
		if 列, _ := 条.(map[string]any)["models"].([]any); 列 != nil {
			模型数 += len(列)
		}
	}
	if 家数 == 0 {
		return "配置文件里本来就没有提供商，没动", nil
	}
	档["providers"] = map[string]any{}
	if 错误 := 写JSON文档(路, 档); 错误 != nil {
		return "", 错误
	}
	默认话 := ""
	设路, _ := pi配置文件闸(用户配置文件名)
	if 设, 错误 := 读JSON文档(设路); 错误 == nil {
		删了 := 0
		for _, 键 := range []string{"defaultProvider", "defaultModel"} {
			if _, 在 := 设[键]; 在 {
				delete(设, 键)
				删了++
			}
		}
		if 删了 > 0 {
			if 错误 := 写JSON文档(设路, 设); 错误 == nil {
				默认话 = "；默认模型原本指着它们，已一并清空，下次进 Pi 由它自己挑"
			} else {
				// 提供商已经清掉了，这里失败不能只当没事：默认模型正指向不存在的家，Pi 会愧住。
				默认话 = "；★但默认模型没能清掉（" + 错误.Error() + "），它现在指向已经不存在的提供商，去 settings.json 手动删掉 defaultProvider/defaultModel"
			}
		}
	}
	日志f("  模型设置：清空 providers（原有 %d 家 %d 个模型）", 家数, 模型数)
	return fmt.Sprintf("已清空 %d 家提供商、%d 个模型%s，重新添加一遍就是干净的配置", 家数, 模型数, 默认话), nil
}

// 设默认 写 settings.json 的 defaultProvider/defaultModel —— 管的是「新会话起手用哪个模型」。
// 已在跑的会话不受影响：Pi 在会话里换过模型，那份会话记录着自己的选择（pi 文档 models.md）。
func 设默认(号, 模型 string) (string, error) {
	路, 错误 := pi配置文件闸(用户配置文件名)
	if 错误 != nil {
		return "", 错误
	}
	设, 错误 := 读JSON文档(路)
	if 错误 != nil {
		return "", 错误
	}
	模 := 读模型配置容错()
	名 := 号
	找到 := false
	for range 模 {
		找到 = true
		break
	}
	if !找到 {
		return "", fmt.Errorf("配置文件里还没有这家提供商（%s）：先在界面上点「保存」把它写进去，再设默认", 号)
	}
	for _, 提 := range 模 {
		if 串, _ := 提["id"].(string); 串 != 号 {
			continue
		}
		if 显示, _ := 提["name"].(string); 显示 != "" {
			名 = 显示
		}
		找 := false
		for _, 任 := range 模型列表(提) {
			if 任["id"] == 模型 {
				找 = true
			}
		}
		if !找 {
			return "", fmt.Errorf("提供商 %s 里没有 %s 这个模型", 号, 模型)
		}
	}
	设["defaultProvider"] = 号
	设["defaultModel"] = 模型
	if 错误 := 写JSON文档(路, 设); 错误 != nil {
		return "", 错误
	}
	日志f("  模型设置：默认模型 → %s / %s", 号, 模型)
	return fmt.Sprintf("已把 %s / %s 设为默认：以后新开的会话起手就是它（已在跑的会话不换）", 名, 模型), nil
}

// 读模型配置容错 给 设默认 用的一份提供商清单；摸不到配置根时给空表，
// 让上层报出「提供商不存在」而不是在中间炸一个解析错。
func 读模型配置容错() []map[string]any {
	单, 错误 := 读模型配置()
	if 错误 != nil {
		return nil
	}
	return 单.提供商
}

// 模型列表 取一条提供商的 models[]（只认 map 条目）。
func 模型列表(提 map[string]any) []map[string]any {
	列, _ := 提["models"].([]any)
	出 := make([]map[string]any, 0, len(列))
	for _, 条 := range 列 {
		if 项, 在 := 条.(map[string]any); 在 {
			出 = append(出, 项)
		}
	}
	return 出
}

// ── 探端点与测连通：只发一次真请求，把端点自己的话回给人看 ────────────────────

// 看URL像话 只认 http/https 的绝对地址。别嫌这检查水：地址直接喂给 http.NewRequest，
// 放一个 file:// 或空串进去，报错会变成一个跟配置无关的怪话，排查的人跟着拐跑。
func 看URL像话(串 string) error {
	串 = strings.TrimSpace(串)
	if !(strings.HasPrefix(串, "http://") || strings.HasPrefix(串, "https://")) {
		return fmt.Errorf("API 地址要以 http:// 或 https:// 开头，例如 http://127.0.0.1:8080/v1")
	}
	if strings.ContainsAny(串, " \t\r\n") {
		return fmt.Errorf("API 地址里有空白字符（多半是粘贴带进来的），请检查：%q", 串)
	}
	if 地 := strings.Index(串, "://"); 地 < 0 || strings.TrimSpace(串[地+3:]) == "" {
		return fmt.Errorf("API 地址只有协议、没有主机名，例如 http://127.0.0.1:8080/v1")
	}
	return nil
}

// 端点候选 由 baseUrl 推出「列模型」与「发对话」的实际 URL。
//
// baseUrl 该带不带 /v1 各家习惯不一样（llama.cpp/vLLM 常带，Anthropic 常不带），
// 所以每个动作都给两个候选，谁先应下来用谁——这比教用户「你得在末尾加上 /v1」便宜得多。
func 端点候选(baseUrl, 路径 string) []string {
	底 := strings.TrimRight(strings.TrimSpace(baseUrl), "/")
	出 := []string{底 + 路径}
	if !strings.HasSuffix(strings.ToLower(底), "/v1") {
		出 = append(出, 底+"/v1"+路径)
	}
	if 地 := strings.Index(底, "://"); 地 > 0 {
		后 := 底[地+3:]
		if 斜 := strings.Index(后, "/"); 斜 > 0 { // 主机名打头的那一份，兜一层网关改写了路径的情况
			出 = append(出, 底[:地+3]+后[:斜]+"/v1"+路径)
		}
	}
	去重 := make([]string, 0, len(出))
	见 := map[string]bool{}
	for _, 串 := range 出 {
		if !见[串] {
			见[串] = true
			去重 = append(去重, 串)
		}
	}
	return 去重
}

// 加认证 按协议把密钥挂到请求上。openai 系认 Authorization: Bearer；
// anthropic 认 x-api-key + anthropic-version。models.json 里 authHeader 那个开关是给
// 内置提供商用的，自定义端点按这两条通行做法来，界面上不再摆一个开关。
func 加认证(求 *http.Request, 协议, 密钥 string) {
	密钥 = strings.TrimSpace(密钥)
	switch 协议 {
	case "anthropic-messages":
		求.Header.Set("anthropic-version", "2023-06-01")
		if 密钥 != "" {
			求.Header.Set("x-api-key", 密钥)
		}
	default:
		if 密钥 != "" {
			求.Header.Set("Authorization", "Bearer "+密钥)
		}
	}
}

// 存的密钥 从 models.json 里取某个提供商（或某个模型条目）上已经存着的 apiKey 明文。
// 界面上不回显密钥，所以「测试连通」这一趟必须服务端自己回去拿。
func 存的密钥(号, 模型 string) string {
	for _, 提 := range 读模型配置容错() {
		if 串, _ := 提["id"].(string); 串 != 号 {
			continue
		}
		// models.json 里读出来时 apiKey 已被 剔敏感 摘掉，所以这里另读一次原始文件。
		路, 错误 := pi配置文件闸(模型配置文件名)
		if 错误 != nil {
			return ""
		}
		档, 错误 := 读JSON文档(路)
		if 错误 != nil {
			return ""
		}
		原, _ := 档["providers"].(map[string]any)
		条, _ := 原[号].(map[string]any)
		串, _ := 条["apiKey"].(string)
		if 模型 != "" {
			for _, 任 := range 模型列表(条) {
				if 任["id"] == 模型 {
					if 自, 在 := 任["apiKey"].(string); 在 && 自 != "" {
						return 自
					}
				}
			}
		}
		return 串
	}
	return ""
}

// 端点模型 列表回包里的一个模型，顺手把 llama.cpp router / vLLM 报的容量与模态带回来，
// 界面上「获取可用模型」就能直接勾，不用人再去查这个模型多大上下文。
//
// ★字段名必须是 ASCII 且首字母大写：Go 认「首字符是大写拉丁字母」才叫导出，
//
//	「上下文」这种中文字段名 encoding/json 直接看不见（go vet：has json tag but is not exported），
//	写上去只会得到一串空的 {"id":"…"}。这是 json 的硬约束，不是风格选择；
//	界面上要的字段名靠 json tag 给。
type 端点模型 struct {
	ID            string `json:"id"`
	ContextWindow int64  `json:"contextWindow,omitempty"`
	MaxTokens     int64  `json:"maxTokens,omitempty"`
	Image         bool   `json:"image,omitempty"`
}

// 探测端点 问一次「你那儿有哪些模型」。返回命中的 URL 与模型清单。
func 探测端点(baseUrl, 协议, 密钥 string) ([]端点模型, string, error) {
	if 错误 := 看URL像话(baseUrl); 错误 != nil {
		return nil, "", 错误
	}
	客 := &http.Client{Timeout: 模型探测超时}
	最后错 := "没试出任何可用的列表地址"
	for _, 地 := range 端点候选(baseUrl, "/models") {
		求, 错误 := http.NewRequest("GET", 地, nil)
		if 错误 != nil {
			return nil, "", 错误
		}
		加认证(求, 协议, 密钥)
		响, 错误 := 客.Do(求)
		if 错误 != nil {
			最后错 = 地 + "：" + 错误.Error()
			continue
		}
		体, _ := io.ReadAll(io.LimitReader(响.Body, 4<<20))
		响.Body.Close()
		if 响.StatusCode < 200 || 响.StatusCode >= 300 {
			最后错 = fmt.Sprintf("%s → HTTP %d：%s", 地, 响.StatusCode, 截(string(体), 160))
			continue
		}
		模, 错误 := 解析模型列表(体)
		if 错误 != nil {
			最后错 = 地 + "：" + 错误.Error()
			continue
		}
		return 模, 地, nil
	}
	return nil, "", fmt.Errorf("端点没答上话：%s", 最后错)
}

// 解析模型列表 认两种常见形状：OpenAI 的 {"data":[{"id":…}]} 与 Anthropic 的
// {"data":[{"model":…}]}；顺手从 max_model_len / context_length / limit.context /
// limit.output / architecture.input_modalities 里捡容量与模态（llama.cpp router 报得最全）。
func 解析模型列表(体 []byte) ([]端点模型, error) {
	档 := map[string]any{}
	if 错误 := json.Unmarshal(体, &档); 错误 != nil {
		return nil, fmt.Errorf("回包不是 JSON：%s", 截(string(体), 120))
	}
	列, _ := 档["data"].([]any)
	出 := make([]端点模型, 0, len(列))
	for _, 条 := range 列 {
		项, 在 := 条.(map[string]any)
		if !在 {
			continue
		}
		号, _ := 项["id"].(string)
		if 号 == "" {
			号, _ = 项["model"].(string)
		}
		if 号 == "" {
			continue
		}
		条2 := 端点模型{ID: 号}
		捡 := func(键 string) int64 {
			数, _ := 项[键].(float64)
			return int64(数)
		}
		条2.ContextWindow = 捡("context_length")
		if 条2.ContextWindow == 0 {
			条2.ContextWindow = 捡("max_model_len")
		}
		if 限, 在 := 项["limit"].(map[string]any); 在 {
			if 条2.ContextWindow == 0 {
				数, _ := 限["context"].(float64)
				条2.ContextWindow = int64(数)
			}
			数, _ := 限["output"].(float64)
			条2.MaxTokens = int64(数)
		}
		if 条2.ContextWindow == 0 {
			// llama.cpp 那一类（本机 8079）只把窗口写在 meta.n_ctx 里，顶层 context_length／max_model_len／limit 全没有；
			// 那也是端点自己报的，照用它报的，别让人回去手填（老板 2026-12-11：它自己报的就用它报的）。
			if 壳, 在 := 项["meta"].(map[string]any); 在 {
				数, _ := 壳["n_ctx"].(float64)
				条2.ContextWindow = int64(数)
			}
		}
		if 架, 在 := 项["architecture"].(map[string]any); 在 {
			if 模s, 在 := 架["input_modalities"].([]any); 在 {
				条2.Image = 含图片(模s)
			}
		}
		出 = append(出, 条2)
	}
	if len(出) == 0 {
		return nil, fmt.Errorf("端点回包里没有模型：%s", 截(string(体), 120))
	}
	return 出, nil
}

// 测试端点 真发一条最短对话。这是「能不能用」的唯一硬证据——列模型能通不代表能聊。
func 测试端点(baseUrl, 协议, 密钥, 模型, effort string) (string, []string, error) {
	if 错误 := 看URL像话(baseUrl); 错误 != nil {
		return "", nil, 错误
	}
	if strings.TrimSpace(模型) == "" {
		return "", nil, fmt.Errorf("没给模型 ID，测哪个？")
	}
	路s := map[string]string{
		"openai-responses":   "/responses",
		"anthropic-messages": "/messages",
	}[协议]
	if 路s == "" {
		路s = "/chat/completions"
	}
	体 := map[string]any{}
	switch 协议 {
	case "anthropic-messages":
		体 = map[string]any{"model": 模型, "max_tokens": 64,
			"messages": []any{map[string]any{"role": "user", "content": "只回一个字：好"}}}
	case "openai-responses":
		体 = map[string]any{"model": 模型, "input": "只回一个字：好", "max_output_tokens": 64}
	default:
		体 = map[string]any{"model": 模型, "max_tokens": 64, "stream": false,
			"messages": []any{map[string]any{"role": "user", "content": "只回一个字：好"}}}
		if effort != "" {
			体["reasoning_effort"] = effort // 跟真会话同参数去测：对方不认就会像真会话一样当场拒，正好捡它报的档位
		}
	}
	文, _ := 序列化JSON(体)
	客 := &http.Client{Timeout: 模型测试超时}
	最后错 := ""
	起 := time.Now()
	for _, 地 := range 端点候选(baseUrl, 路s) {
		求, 错误 := http.NewRequest("POST", 地, bytes.NewReader(文))
		if 错误 != nil {
			return "", nil, 错误
		}
		求.Header.Set("Content-Type", "application/json")
		加认证(求, 协议, 密钥)
		响, 错误 := 客.Do(求)
		if 错误 != nil {
			最后错 = 地 + "：" + 错误.Error()
			continue
		}
		回, _ := io.ReadAll(io.LimitReader(响.Body, 1<<20))
		响.Body.Close()
		耗时 := time.Since(起).Round(100 * time.Microsecond)
		if 响.StatusCode < 200 || 响.StatusCode >= 300 {
			最后错 = fmt.Sprintf("%s → HTTP %d：%s", 地, 响.StatusCode, 截(string(回), 模型回包截取))
			if 列 := 捡支持档位(string(回)); len(列) > 0 {
				// 对方当场报了支持档位：交回调用方，顺手写进配置，别让人回去手抄。
				return "", 列, fmt.Errorf("没跑通：%s", 最后错)
			}
			continue
		}
		正文 := 摘正文(回)
		if 正文 == "" {
			// 能连上、能答，但回包里摸不出正文：推理模型把 token 全花在思考上就是这个样子。
			// 把原始 JSON 贴上来只会让人以为测挂了，不如实话告诉他通路是通的。
			正文 = "端点答了，但回包里没正文（推理模型常把这点 token 先花在思考上）——通路是通的"
		}
		return fmt.Sprintf("通了（%s，用时 %s）：%s", 地, 耗时, 截(正文, 模型回包截取)), nil, nil
	}
	return "", nil, fmt.Errorf("没跑通：%s", 最后错)
}

// 摘正文 从三种回包里把模型说的话抠出来。摸不出正文（结构认识但内容为空）就回空串，
// 让调用方去说那句人话；连 JSON 都不是才把原文带回去，那种时候原文反而是线索。
func 摘正文(体 []byte) string {
	档 := map[string]any{}
	if 错误 := json.Unmarshal(体, &档); 错误 != nil {
		return 截(string(体), 模型回包截取)
	}
	取块 := func(值 any) string {
		switch 形 := 值.(type) {
		case string:
			return 形
		case []any: // anthropic 的 content 是块数组：[{"type":"text","text":"…"}]
			for _, 块 := range 形 {
				if 首, 在 := 块.(map[string]any); 在 {
					if 文, _ := 首["text"].(string); 文 != "" {
						return 文
					}
				}
			}
		}
		return ""
	}
	var 摸 func(map[string]any) string
	摸 = func(条 map[string]any) string {
		if 条 == nil {
			return ""
		}
		if 文 := 取块(条["content"]); 文 != "" {
			return 文
		}
		if 下, 在 := 条["message"].(map[string]any); 在 { // openai-completions 套了一层 message
			if 文 := 摸(下); 文 != "" {
				return 文
			}
		}
		for _, 键 := range []string{"output_text", "reasoning_content", "thinking"} {
			if 文, _ := 条[键].(string); 文 != "" {
				return 文
			}
		}
		return ""
	}
	头一条 := func(键 string) map[string]any {
		列, _ := 档[键].([]any)
		if len(列) == 0 {
			return nil
		}
		项, _ := 列[0].(map[string]any)
		return 项
	}
	for _, 键 := range []string{"choices", "output"} {
		if 文 := 摸(头一条(键)); 文 != "" {
			return 文
		}
	}
	if 文 := 取块(档["content"]); 文 != "" { // anthropic 顶层就挂 content[]
		return 文
	}
	if _, 在 := 档["choices"]; 在 {
		return "" // 看得懂回包，只是这一轮没正文
	}
	return 截(string(体), 模型回包截取)
}

// 首个非ASCII 找出第一个不在「可见 ASCII」范围（32～126）里的字符，交回它的位置（从 1 数）和它本身。
// 位置算的是字符数不是字节数，人看到的才是同一个数。
func 首个非ASCII(文 string) (int, rune, bool) {
	for 序, 字 := range []rune(文) {
		if 字 < 32 || 字 > 126 {
			return 序 + 1, 字, true
		}
	}
	return 0, 0, false
}

// 动作探测 界面上那颗「获取可用模型」。返回（文案、命中的地址、模型清单、错）。
func 动作探测(表 map[string]string) (string, string, []端点模型, error) {
	密 := strings.TrimSpace(表["API密钥"])
	号 := strings.TrimSpace(表["提供商ID"])
	if 密 == "" && 号 != "" {
		密 = 存的密钥(号, "") // 界面上密钥那一格永远是空的：用已存的那份去问
	}
	协 := strings.TrimSpace(表["API协议"])
	if 协 == "" {
		协 = "openai-completions"
	}
	模s, 中, 错 := 探测端点(表["API地址"], 协, 密)
	if 错 != nil {
		return "", "", nil, 错
	}
	return fmt.Sprintf("%s 报了 %d 个模型", 中, len(模s)), 中, 模s, nil
}

// ── 推理档位：测试请求带真会话同款参数，对方当场报档位就照它写进配置 ────────────
//
// 背景（2026-12-11 老板撞的）：pi 的会话缺省思考级别是 medium，自定义模型勾了「推理」
// 就把 medium 原样发出去；llama.cpp 的聊天模板不都认 medium（Qwen4 那台只认
// low/high/xhigh），第一条消息就 400。pi 源码里治它的官方字段是模型级 thinkingLevelMap：
// null＝这档不可用（models.ts：mapped===null 不摆也不发）；不写＝pi 当可用、照发。
// 这组函数就是让「测试连通」替人把这套对齐：带参数去问 → 对方报档位 → 照报的写表 → 复测。

// 已知档 pi 思考级别全量，顺序同源码 EXTENDED_THINKING_LEVELS。
var 已知档 = []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}

// 捡支持档位 从回包里捡对方当场报的档位清单。llama.cpp 的 400 原话写着
// "supported levels: low, high, xhigh"——那是端点自己的回答，比任何猜测都权威。
// 没报就回 nil，别瞎猜。
func 捡支持档位(体 string) []string {
	const 标记 = "supported levels:"
	位 := strings.Index(体, 标记)
	if 位 < 0 {
		return nil
	}
	余 := 体[位+len(标记):]
	if i := strings.IndexAny(余, "\"\\"); i >= 0 { // 到 JSON 字符串收尾为止
		余 = 余[:i]
	}
	认 := map[string]bool{}
	for _, 档 := range 已知档 {
		认[档] = true
	}
	var 出 []string
	for _, 段 := range strings.Split(余, ",") {
		段 = strings.TrimSpace(段)
		if 认[段] {
			出 = append(出, 段)
		}
	}
	return 出
}

// 拼档表 按对方报的档位清单生成 thinkingLevelMap：报了的留本名，没报的写 null。
// ★null 是 pi 的官方「不可用」记法；不写那一档 pi 会当可用照发，等于没治。
func 拼档表(支持 []string) map[string]any {
	在 := map[string]bool{}
	for _, s := range 支持 {
		在[s] = true
	}
	出 := map[string]any{}
	for _, 档 := range 已知档 {
		if 在[档] {
			出[档] = 档
		} else {
			出[档] = nil
		}
	}
	return 出
}

// 可用档 按 pi 口径（models.ts getSupportedThinkingLevels）算这模型支持哪几档：
// null 不可用；xhigh/max 只有显式映射了才算。非推理模型回 nil。
func 可用档(条 map[string]any) []string {
	if 条 == nil {
		return nil
	}
	if 推, _ := 条["reasoning"].(bool); !推 {
		return nil
	}
	表, _ := 条["thinkingLevelMap"].(map[string]any)
	var 出 []string
	for _, 档 := range 已知档 {
		值, 在 := 表[档]
		if 在 && 值 == nil {
			continue
		}
		if (档 == "xhigh" || 档 == "max") && !在 {
			continue
		}
		出 = append(出, 档)
	}
	return 出
}

// 算测试档 算测试请求该带的 reasoning_effort：有表照表（medium 按 pi 的夹规
// clampThinkingLevel 抬到可用档）；没表就照发 medium——pi 会话缺省就是 medium，
// 对方不认就会像真会话一样当场拒，正好捡它报的档位。非推理模型回空（pi 本就不发）。
func 算测试档(条 map[string]any) string {
	可用 := 可用档(条)
	if len(可用) == 0 {
		return ""
	}
	有 := func(档 string) bool {
		for _, a := range 可用 {
			if a == 档 {
				return true
			}
		}
		return false
	}
	要 := "medium"
	if !有(要) { // 夹：先往高找，没有再往低找
		找到的 := ""
		for i, 档 := range 已知档 {
			if 档 != 要 {
				continue
			}
			for j := i + 1; j < len(已知档); j++ {
				if 有(已知档[j]) {
					找到的 = 已知档[j]
					break
				}
			}
			if 找到的 == "" {
				for j := i - 1; j >= 0; j-- {
					if 有(已知档[j]) {
						找到的 = 已知档[j]
						break
					}
				}
			}
			break
		}
		要 = 找到的
	}
	if 要 == "" {
		return 可用[0]
	}
	表, _ := 条["thinkingLevelMap"].(map[string]any)
	if 值, 在 := 表[要]; 在 && 值 != nil {
		if s, _ := 值.(string); s != "" {
			return s
		}
	}
	return 要
}

// 写档表 把端点报的档位清单写进某提供商某模型的 thinkingLevelMap。
// 写盘走 写JSON文档：统一先备份、备份失败就拒写，跟存提供商同一道安全网。
func 写档表(号, 模 string, 支持 []string) error {
	路, 错误 := pi配置文件闸(模型配置文件名)
	if 错误 != nil {
		return 错误
	}
	档, 错误 := 读JSON文档(路)
	if 错误 != nil {
		return 错误
	}
	家s, _ := 档["providers"].(map[string]any)
	提, _ := 家s[号].(map[string]any)
	列s, _ := 提["models"].([]any)
	动过 := false
	for _, 条 := range 列s {
		任, _ := 条.(map[string]any)
		if 串, _ := 任["id"].(string); 串 == 模 {
			任["thinkingLevelMap"] = 拼档表(支持)
			动过 = true
		}
	}
	if !动过 {
		return fmt.Errorf("models.json 里没找到提供商 %s 的模型 %s", 号, 模)
	}
	return 写JSON文档(路, 档)
}

// 动作测试 界面上那颗「测试连通」。表单只给 提供商ID 时，地址/协议/测哪个模型都回
// models.json 里取；编辑器里现填的地址则照它测 —— 否则人刚改完地址点一下，
// 测的却是盘上旧那一份，那是骗人。
func 动作测试(表 map[string]string) (string, error) {
	密 := strings.TrimSpace(表["API密钥"])
	地 := strings.TrimSpace(表["API地址"])
	协 := strings.TrimSpace(表["API协议"])
	号 := strings.TrimSpace(表["提供商ID"])
	模 := strings.TrimSpace(表["模型ID"])
	var 单 *模型清单
	if 号 != "" && (地 == "" || 协 == "" || 模 == "") {
		var 错 error
		单, 错 = 读模型配置()
		if 错 != nil {
			return "", 错
		}
		for _, 提 := range 单.提供商 {
			if 串, _ := 提["id"].(string); 串 != 号 {
				continue
			}
			if 地 == "" {
				地, _ = 提["baseUrl"].(string)
			}
			if 协 == "" {
				协, _ = 提["api"].(string)
			}
			if 模 == "" {
				模 = 挑测试模型(单, 提, 号)
			}
			break
		}
	}
	if 密 == "" && 号 != "" {
		密 = 存的密钥(号, 模)
	}
	// 编辑器里点「测试连通」时前端不担模型（表里第一条未必是端点此刻在服的那个），
	// 上面已经从盘上那条捣好了；新建的一条盘上没有，那就直接问端点；
	// 端点也探不通才用前端给的那个兜底号。
	if 模 == "" {
		if 模s, _, 错 := 探测端点(地, 协, 密); 错 == nil && len(模s) > 0 {
			模 = 模s[0].ID
		}
	}
	if 模 == "" {
		模 = strings.TrimSpace(表["兜底模型ID"])
	}
	// 盘上找这条模型行：测试要带真会话同款参数（有档表照表夹，没表照发 medium）。
	var 条 map[string]any
	if 单 != nil {
		for _, 提 := range 单.提供商 {
			if 串, _ := 提["id"].(string); 串 != 号 {
				continue
			}
			for _, 任 := range 模型列表(提) {
				if 串, _ := 任["id"].(string); 串 == 模 {
					条 = 任
				}
			}
		}
	}
	文, 列, 错 := 测试端点(地, 协, 密, 模, 算测试档(条))
	if 错 == nil {
		return 文, nil
	}
	if len(列) == 0 || 条 == nil {
		return "", 错
	}
	// 对方当场报了支持档位：照它写进这条模型的 thinkingLevelMap，再拿新档复测一次。
	if 错2 := 写档表(号, 模, 列); 错2 != nil {
		return "", fmt.Errorf("%s；端点报了档位 %s，想顺手写进配置也没写进：%v", 错, strings.Join(列, "/"), 错2)
	}
	条["thinkingLevelMap"] = 拼档表(列)
	文2, _, 错2 := 测试端点(地, 协, 密, 模, 算测试档(条))
	if 错2 != nil {
		return "", fmt.Errorf("thinkingLevelMap 已按端点报的档位 %s 写进配置（原文件已备份），但复测还没通：%v",
			strings.Join(列, "/"), 错2)
	}
	return fmt.Sprintf("%s\n端点不认原档位、当场报了支持档位 %s → 已把 thinkingLevelMap 写进 models.json（原文件已备份），新档复测通过。",
		文2, strings.Join(列, "/")), nil
}

// 挑测试模型 「测试连通」没点名模型时测哪一个：
//
//	① settings 里那个默认模型 —— 人正在用的那个，最该能通；
//	② 端点此刻真在服务的第一个 —— llama.cpp router 同时只挂一份 GGUF（本机实测：配置里列两个，
//	   /v1/models 只报一个），拿配置里的头一条去撞会撞上没加载的，报一个 404 只会让人以为配错了；
//	③ 探不到端点才退回配置里的第一条。
func 挑测试模型(单 *模型清单, 提 map[string]any, 号 string) string {
	在表里 := func(名 string) string {
		for _, 任 := range 模型列表(提) {
			if 串, _ := 任["id"].(string); 串 == 名 {
				return 名
			}
		}
		return ""
	}
	if 单 != nil && 单.默认 != nil {
		if 默认家, _ := 单.默认["defaultProvider"].(string); 默认家 == 号 {
			if 默认模, _ := 单.默认["defaultModel"].(string); 默认模 != "" {
				if 得 := 在表里(默认模); 得 != "" {
					return 得
				}
			}
		}
	}
	地, _ := 提["baseUrl"].(string)
	协, _ := 提["api"].(string)
	if 模s, _, 错 := 探测端点(地, 协, 存的密钥(号, "")); 错 == nil && len(模s) > 0 {
		if 得 := 在表里(模s[0].ID); 得 != "" {
			return 得
		}
		return 模s[0].ID // 端点在服务一个配置里没列的：照它报的测，通了就说明通路没问题
	}
	模s := 模型列表(提)
	if len(模s) > 0 {
		if 串, _ := 模s[0]["id"].(string); 串 != "" {
			return 串
		}
	}
	return ""
}

// ── HTTP 入口 ────────────────────────────────────────────────────────────────

// 处理模型设置 设置面板里那张「模型」卡片的唯一入口（动作 分发，形状照 处理用户设置）。
//
// ★要登录才动得了：这份配置写的是「这个人（这台机）上所有 Pi 会话用什么模型」，
//
//	未登录就能改，等于任何人都能让你的会话跑到一个他搭的端点上去——那叫钓鱼。
//
// 接口只认 提供商ID／模型ID 这类标识，路径永远由服务端自己算（pi配置文件闸）。
// 界面指纹 是给排查用的：界面上摆出「你现在跑的 modelset.js 是哪一份」（sha 前 8 位）与
// 「服务端 exe 是哪一次编译的」。老板说「改了看不到」的时候，这两个短串一眼就能对齐，
// 不用互相猜谁的浏览器有缓存、谁连错了实例、谁的构建没生效。
var (
	指纹一次  sync.Once
	界面哈希  = "算不出"
	服务端改于 = "算不出"
)

func 算界面指纹() {
	指纹一次.Do(func() {
		if 数, 错误 := 前端资源.ReadFile("web/modelset.js"); 错误 == nil {
			界面哈希 = fmt.Sprintf("%x", sha256.Sum256(数))[:8]
		}
		if 可执行, 错误 := os.Executable(); 错误 == nil {
			if 息, 错误2 := os.Stat(可执行); 错误2 == nil {
				服务端改于 = 息.ModTime().Format("01-02 15:04:05")
			}
		}
	})
}

// 写闸 只对 Pi 放开。另外两家的写入还没做（理由写在 模型设置多工具.go 顶上那段注释里），
// 但必须说清为什么不能写：界面上按钮按得动、盘上没动，是最坑人的那种情。界面上也会提前把按钮置灰。
func 写闸(工具 string) error {
	if 工具可写(工具) {
		return nil
	}
	return fmt.Errorf("%s 的读写只做到「能看、能测连通」，改配置还没接；要改就切回 Pi", 工具显示名(工具))
}

// 处理模型设置 界面上「模型」那一夹的后端入口，三工具共用（选哪家就摸哪家的配置根）。
func 处理模型设置(响应 http.ResponseWriter, 请求 *http.Request) {
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	用户ID, 有效 := 当前用户(请求)
	if !有效 {
		响应.WriteHeader(http.StatusUnauthorized)
		响应.Write([]byte(`{"状态":"错","文案":"未登录"}`))
		return
	}
	请求.ParseForm() //nolint:errcheck // 解析不动就按空表单走，下面每个动作自己会报「没给」
	表 := map[string]string{}
	for 键, 值 := range 请求.Form {
		if len(值) > 0 {
			表[键] = 值[0]
		}
	}
	动作 := strings.TrimSpace(表["动作"])
	工具 := 规范化工具(表["工具"]) // 组合框选的哪家；认不出一律按 Pi，不拿它去拼路径
	文案 := ""
	错误 := error(nil)
	额外 := map[string]any{}
	额外["工具"] = 工具
	额外["可写"] = 工具可写(工具)
	额外["工具显示"] = 工具显示名(工具)

	回清单 := func() {
		算界面指纹()
		额外["界面"] = 界面哈希
		额外["服务端"] = 服务端改于
		单, 错 := 读工具清单(工具)
		if 错 != nil {
			额外["文案2"] = 错.Error()
			return
		}
		额外["配置根"] = 单.配置根
		额外["文件"] = 单.文件
		额外["存在"] = 单.存在
		额外["默认"] = 单.默认
		额外["提供商"] = 单.提供商
	}

	switch 动作 {
	case "读取":
		回清单()
	case "重摸":
		Pi配置根缓存 = nil
		回清单()
		文案 = "重摸了一遍 " + 工具显示名(工具) + " 配置根"
	case "存提供商":
		if 错误 = 写闸(工具); 错误 == nil {
			文案, 错误 = 存提供商(表["提供商ID"], 表)
		}
		回清单()
	case "清空模型":
		if 错误 = 写闸(工具); 错误 == nil {
			文案, 错误 = 清空模型()
		}
		回清单()
	case "删提供商":
		if 错误 = 写闸(工具); 错误 == nil {
			文案, 错误 = 删提供商(表["提供商ID"])
		}
		回清单()
	case "设默认":
		if 错误 = 写闸(工具); 错误 == nil {
			文案, 错误 = 设默认(表["提供商ID"], strings.TrimSpace(表["模型ID"]))
		}
		回清单()
	case "设现用":
		// 「设为当前使用」（老板 2026-12-13 定）：把界面上这一格设成**某一条会话的 Pi 此刻在用**的模型。
		// ★走 控制令 那条现成的路（跟 令查模型 同一个口子），只改那一行 Pi 的当前会话；
		//   配置文件一个字都不动——那是上面「设默认」管的另一本账。
		会话号, 换错 := strconv.Atoi(strings.TrimSpace(表["会话ID"]))
		if 换错 != nil || 会话号 <= 0 {
			文案 = "没带会话号：先挑一个在线智能体再定。"
		} else if 错误 = 写闸(工具); 错误 != nil {
			// ★这道闸不是多余：OpenCode／DeepSeek 那两头没装这套插件，令挂下去没人取，
			//   界面要干等满一个超时才算失败。前端也挡，但服务端不能只靠前端。
			文案 = ""
		} else {
			得, 错 := 设当前模型(会话号, int(用户ID), strings.TrimSpace(表["提供商ID"])+"/"+strings.TrimSpace(表["模型ID"]))
			// ★错 必须落进 错误，不能只写进 文案：响应里的「状态」只看 错误（见下方回包那段），
			//   只填 文案 就会让「那一行根本没换、或插件根本不认这条令」在界面上被说成成功
			//   （2026-12-14 日志实测：动作=设现用 错=<nil>，而同一刻那条令正被喂给模型）。
			错误 = 错
			if 错 == nil {
				文案 = "会话#" + strconv.Itoa(会话号) + " 现在用 " + 得
			}
		}
		回清单()
	case "可用模型":
		// 左栏「使用模型」那张卡的清单来源（老板 2026-12-14 定）：**问那一台 Pi 要它自己读到的模型表**，
		// 不是服务端读盘拼的那一份——Pi 才是模型配置文件的消费者。回包：可用模型＝provider/id 一行一个。
		会话号, 换错 := strconv.Atoi(strings.TrimSpace(表["会话ID"]))
		if 换错 != nil || 会话号 <= 0 {
			文案 = "没带会话号：问不到哪一台 Pi 的模型表。"
		} else if 错误 = 写闸(工具); 错误 != nil {
			文案 = ""
		} else {
			得, 记, 前, 错 := 问可用模型(会话号, int(用户ID))
			错误 = 错
			if 错 == nil {
				// 一次问齐（老板 2026-12-14 令：一次收集到位，别让人等两控令）：清单＋它此刻在用哪个是同一条令换来的；
				// 全局默认由服务端读盘补——插件那份上下文读不到 settings.json（core/extensions/types.ts:352 上只有
				// modelRegistry／model／scopedModels），硬要它报就只能让它去踩文件，那不是扩展该干的事。
				额外["可用模型"] = strings.Join(得, "\n")
				额外["模型表标记"] = 记 // 空＝已重读且只给了可用表；刷新失败／全表 都要让界面说出口
				额外["当前模型"] = 前  // 旧版插件不带这一行 → 空串，界面得说「没问到」而不是拿盘上那份扮
				默, 默错 := 现默认模型(工具)
				if 默 != "" {
					额外["全局默认"] = 默
				} else if 默错 != nil {
					额外["全局默认话"] = 默错.Error()
				}
				文案 = fmt.Sprintf("一次问齐：%d 个可换模型；当前 %s", len(得), 截(前, 40))
			}
		}
		回清单()
	case "编辑区判定":
		// 编辑区刚摆出某一行时一次问齐两颗钩的现值（老板 2026-12-13：是就打钩、不是就摘钩）：
		//   全局默认＝服务端自己读盘，与那条会话在不在线无关；
		//   此刻在用＝向那条会话的 Pi 现问（问不到就只把这一颗空着，不拖累上一颗）。
		// ★两者都不落库、不缓存：拉一次用一次。
		默, 默错 := 现默认模型(工具) // ★按当前选的那一家读（Pi／OpenCode／DeepSeek），不是只认 Pi
		if 默 != "" {
			额外["全局默认"] = 默
		}
		会话号, 号错 := strconv.Atoi(strings.TrimSpace(表["会话ID"]))
		if 号错 != nil || 会话号 <= 0 {
			额外["当前模型话"] = "没带会话号：比不出哪一条在用哪个模型（点「设为当前使用」可以挑一台在线智能体去设，不用先在左栏点行）"
		} else {
			得, 问错 := 问当前模型(会话号, int(用户ID))
			if 问错 != nil {
				额外["当前模型话"] = 问错.Error()
			} else {
				额外["当前模型"] = 得
			}
		}
		if 默 == "" && 默错 != nil { // 连配置文件都摸不到才算这一次真的没成
			错误 = 默错
		}
	case "探测":
		文案, 额外["端点"], 额外["端点模型"], 错误 = 动作探测(表)
	case "测试":
		文案, 错误 = 动作测试(表)
	default:
		错误 = fmt.Errorf("不认识的动作：%s", 动作)
	}
	日志f("  模型设置 用户#%d 动作=%s 错=%v", 用户ID, 动作, 错误)

	回 := map[string]any{"状态": "ok", "文案": 文案}
	for k, v := range 额外 {
		回[k] = v
	}
	if 错误 != nil {
		回["状态"] = "错"
		回["文案"] = 错误.Error()
		响应.WriteHeader(http.StatusBadRequest)
	}
	出, _ := json.Marshal(回)
	响应.Write(出)
}

// 协议清单 报错文案用：把白名单按固定顺序连成一句。
func 协议清单() string {
	键s := make([]string, 0, len(协议白名单))
	for 键 := range 协议白名单 {
		键s = append(键s, 键)
	}
	sort.Strings(键s)
	return strings.Join(键s, "、")
}
