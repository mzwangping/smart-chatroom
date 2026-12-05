// 模型设置 —— 设置面板（⚙）里那张「模型」卡片的后端（老板 2026-12-05 令：参考
// <参考工程>\DeepSeek Harness 的自定义模型界面，做一个给 Pi 配模型的功能，比如这台机器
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

// 提供商号正则 照 pi 文档 customRouteHint：以小写字母开头，后面小写字母、数字、点、下划线、短横线。
// ★数字开头不行：`8080` 这种号会被后面的鉴权逻辑当成环境变量名一类东西，而且与 pi 自己的约定不一致。
var 提供商号正则 = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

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

// 存提供商 把一个提供商写进 models.json。表单只交它看得见的那几项，其余字段以磁盘上那一条
// 为底保留；models[] 按 id 对齐合并，同理。返回一句给人看的文案。
func 存提供商(号 string, 表 map[string]string) (string, error) {
	号 = strings.TrimSpace(号)
	if !提供商号正则.MatchString(号) {
		return "", fmt.Errorf("Provider ID 要用小写字母开头的标识（小写字母、数字、. _ - 都行），现在这个「%s」不行", 号)
	}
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
	旧, 新号 := 原始[号].(map[string]any)
	if !新号 {
		旧 = nil
	}
	if len(原始) >= 模型最大提供商数 && 旧 == nil {
		return "", fmt.Errorf("providers 已有 %d 条，够用了，先删掉不用的", len(原始))
	}
	抄 := map[string]any{}
	for k, v := range 旧 {
		抄[k] = v
	}

	// API 地址：自定义提供商必须有；改内置提供商时留空＝保持原值（内置的 baseUrl 由 Pi 给）。
	地址 := strings.TrimRight(strings.TrimSpace(表["API地址"]), "/")
	if 地址 != "" {
		if 错误 := 看URL像话(地址); 错误 != nil {
			return "", 错误
		}
		抄["baseUrl"] = 地址
	} else if 旧 == nil {
		return "", fmt.Errorf("自定义模型 API 得填 API 地址，例如 http://127.0.0.1:8080/v1")
	}
	if 协议 := strings.TrimSpace(表["API协议"]); 协议 != "" {
		if _, 在 := 协议白名单[协议]; !在 {
			return "", fmt.Errorf("不认识 API 协议 %s（能选：%s）", 协议, 协议清单())
		}
		抄["api"] = 协议
	}
	if 名 := strings.TrimSpace(表["名称"]); 名 != "" {
		抄["name"] = 名
	} else {
		delete(抄, "name")
	}
	// 分类名（老板 2026-12-04 令：表单里加一格，填 Strata／Agnes／DeepSeek 这类，界面上按它分组）。
	// 跟「名称」不同：**没交这一格＝原值不动**，交空串才清除——以后别的调用方（其它程序的适配器）
	// 不关心分组，不该连带把人的分类抹掉。
	if 交了, 在 := 表["分类名"]; 在 {
		类 := strings.TrimSpace(交了)
		if len([]rune(类)) > 分类最长 {
			return "", fmt.Errorf("分类名 太长了（%d 字，最多 %d 字）：它是分组标题，不是模型名", len([]rune(类)), 分类最长)
		}
		if 类 == "" {
			delete(抄, 分类字段名)
		} else {
			抄[分类字段名] = 类
		}
	}
	switch strings.TrimSpace(表["API密钥"]) {
	case "": // 留空＝不动它：编辑已存在的提供商时界面上不回显旧密钥，这是唯一合理的解释
	case "-": // 哨兵：界面上那颗「清掉密钥」
		delete(抄, "apiKey")
	default:
		密 := strings.TrimSpace(表["API密钥"])
		// 密钥最终要进 HTTP 头（Authorization: Bearer …），Node 的头只认 Latin1。
		// 填了中文密钥：保存能成、界面看不出问题，Pi 要到发请求那一刻才炸（实测报
		// Cannot convert argument to a ByteString）。所以在写盘前就拒掉，别让人把雷埋进配置。
		if 位, 字, 有 := 首个非ASCII(密); 有 {
			return "", fmt.Errorf("API密钥 第 %d 个字符是 %q，不是可见 ASCII：Pi 会把它塞进 Authorization 头，"+
				"Node 只接受 Latin1，要到发请求时才报错。本地端点随手填个 ASCII 占位值就行（比如 placeholder）", 位, 字)
		}
		抄["apiKey"] = 密
	}
	// 内置提供商（Pi 自带的 anthropic/openai…）没填地址也没填协议时不写 api——写了等于
	// 强行改它的线格式；自定义的上面已经拦掉了，走到这里 抄 里必然已有 api 或旧值。

	模型s, 错误 := 合并模型(抄["models"], 表["模型JSON"])
	if 错误 != nil {
		return "", 错误
	}
	// 交了模型列表就照它写（空数组也算：人在界面上把模型全删了，就该真没）；没交就不动那一份。
	// ★不强制“新建必须带模型”：pi 文档推荐「把内置提供商拄到代理后面」就是只写一个 baseUrl，
	//   硬拦一条只会迫使用户去手写文件；下面的 api 检查会把真正不能用的形状（挂模型却没协议）拦下。
	if strings.TrimSpace(表["模型JSON"]) != "" {
		抄["models"] = 模型s
	}
	// api 的三条来路：表单选了、磁盘上原本就有、或者这一条根本不挂模型 ——
	// 最后那条就是 pi 文档推荐的「把内置提供商拄到代理后面」（只写一个 baseUrl）：
	// 协议与模型目录都是 pi 自带的，这里硬写一个 api 反而会把它的线格式改坏。
	if _, 在 := 抄["api"]; !在 {
		for _, 任 := range 模型s {
			if 条, _ := 任.(map[string]any); 条["api"] == nil {
				return "", fmt.Errorf("得选一个 API 协议（本地 llama.cpp／vLLM／Ollama 这类选 OpenAI Chat Completions）")
			}
		}
	}
	原始[号] = 抄
	档["providers"] = 原始
	if 错误 := 写JSON文档(路, 档); 错误 != nil {
		return "", 错误
	}
	动 := "已新增"
	if 新号 {
		动 = "已保存"
	}
	日志f("  模型设置：%s 提供商 %s（%s，%d 个模型）→ %s", 动, 号, 地址, len(模型s), 路)
	return 保存文案(动, 号, len(模型s), 抄), nil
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
func 合并模型(磁盘 any, 表单JSON string) ([]any, error) {
	旧 := map[string]map[string]any{}
	顺 := []string{}
	if 列, 在 := 磁盘.([]any); 在 {
		for _, 条 := range 列 {
			if 项, 在 := 条.(map[string]any); 在 {
				if 号, _ := 项["id"].(string); 号 != "" {
					旧[号] = 项
					顺 = append(顺, 号)
				}
			}
		}
	}
	if strings.TrimSpace(表单JSON) == "" {
		出 := make([]any, 0, len(顺))
		for _, 号 := range 顺 {
			出 = append(出, 旧[号])
		}
		return 出, nil
	}
	交 := []map[string]any{}
	if 错误 := json.Unmarshal([]byte(表单JSON), &交); 错误 != nil {
		return nil, fmt.Errorf("模型列表没解析动：%w", 错误)
	}
	if len(交) > 模型最大条目数 {
		return nil, fmt.Errorf("一个提供商挂 %d 个模型，太多了（上限 %d）", len(交), 模型最大条目数)
	}
	出 := make([]any, 0, len(交))
	见过 := map[string]bool{}
	for i, 条 := range 交 {
		号 := strings.TrimSpace(表单字(条, "id"))
		if 号 == "" {
			return nil, fmt.Errorf("第 %d 行模型没填模型 ID", i+1)
		}
		if 见过[号] {
			return nil, fmt.Errorf("模型 ID「%s」重复了，每个只能出现一次", 号)
		}
		见过[号] = true
		底 := map[string]any{}
		for k, v := range 旧[号] {
			底[k] = v
		}
		底["id"] = 号
		if 名 := strings.TrimSpace(表单字(条, "name")); 名 != "" {
			底["name"] = 名
		} else {
			delete(底, "name")
		}
		上下, 错误 := 容量数字(表单字(条, "contextWindow"))
		if 错误 != nil {
			return nil, fmt.Errorf("第 %d 行「上下文窗口」：%w", i+1, 错误)
		}
		输出, 错误 := 容量数字(表单字(条, "maxTokens"))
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
		if 表单字(条, "reasoning") == "1" {
			底["reasoning"] = true
		} else if _, 在 := 底["reasoning"]; 在 {
			底["reasoning"] = false
		}
		// input 只在界面上真勾了图片时才写：只支持文本是 Pi 的缺省，不必占一行配置。
		if strings.Contains(表单字(条, "input"), "image") {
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
func 测试端点(baseUrl, 协议, 密钥, 模型 string) (string, error) {
	if 错误 := 看URL像话(baseUrl); 错误 != nil {
		return "", 错误
	}
	if strings.TrimSpace(模型) == "" {
		return "", fmt.Errorf("没给模型 ID，测哪个？")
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
	}
	文, _ := 序列化JSON(体)
	客 := &http.Client{Timeout: 模型测试超时}
	最后错 := ""
	起 := time.Now()
	for _, 地 := range 端点候选(baseUrl, 路s) {
		求, 错误 := http.NewRequest("POST", 地, bytes.NewReader(文))
		if 错误 != nil {
			return "", 错误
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
			continue
		}
		正文 := 摘正文(回)
		if 正文 == "" {
			// 能连上、能答，但回包里摸不出正文：推理模型把 token 全花在思考上就是这个样子。
			// 把原始 JSON 贴上来只会让人以为测挂了，不如实话告诉他通路是通的。
			正文 = "端点答了，但回包里没正文（推理模型常把这点 token 先花在思考上）——通路是通的"
		}
		return fmt.Sprintf("通了（%s，用时 %s）：%s", 地, 耗时, 截(正文, 模型回包截取)), nil
	}
	return "", fmt.Errorf("没跑通：%s", 最后错)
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

// 动作测试 界面上那颗「测试连通」。表单只给 提供商ID 时，地址/协议/测哪个模型都回
// models.json 里取；编辑器里现填的地址则照它测 —— 否则人刚改完地址点一下，
// 测的却是盘上旧那一份，那是骗人。
func 动作测试(表 map[string]string) (string, error) {
	密 := strings.TrimSpace(表["API密钥"])
	地 := strings.TrimSpace(表["API地址"])
	协 := strings.TrimSpace(表["API协议"])
	号 := strings.TrimSpace(表["提供商ID"])
	模 := strings.TrimSpace(表["模型ID"])
	if 号 != "" && (地 == "" || 协 == "" || 模 == "") {
		单, 错 := 读模型配置()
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
	return 测试端点(地, 协, 密, 模)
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
	界面哈希   = "算不出"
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
