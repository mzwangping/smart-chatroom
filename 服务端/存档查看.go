package main

// 存档查看 —— 中间栏读存档的数据口（POST /存档内容，前端 archive.js 使）。
//   入口已收到一处（老板 2026-11-30 令）：左键点左栏会话行就看这份档，右键菜单里那个「查看存档」已删。
//
// 为什么从「回一页 HTML」改成「回 JSON 给中间栏画」（老板 2026-11-24 定）：
//   原先 处理查看存档 拿 <a target=_blank> 开一张新标签页，与聊天室两套背景字号，
//   还只肯给「最后 12 行原文」——那是排障形态，不是给人读会话的形态。中间栏本来就是
//   干这个的：旧项目 服务端\web\app.js 的 开查看器 + 看存档 就是「在中间栏读这份存档的
//   最近对话」，老板现在要的是把那份交互搬回来。老 HTML 口一并撤掉，不留第二份渲染。
//
// ★对 Pi 存档格式只认**实测见过的**那一层（2026-11-24 解剖真档所得）：
//   每行一条 JSON，顶层 type 至少有 session / model_change / thinking_level_change / message；
//   type=message 那行里 message.role ∈ {system,user,assistant}，content 是字符串或片段数组。
//   认得就摆成人话，认不得的一律原样贴出并标「未识别」——绝不猜：这是它家的格式，版本会变，
//   猜错就是把「Pi 没说过这句话」演给人看。
//
// ★从旧项目（<旧工程目录>（旧））借来的三条实测经验：
//   ① 反向分块扫（4 MB 一块，从文件尾往前），15 MB 的真档也不整吞（旧 反向扫会话）；
//   ② 判定走 JSON 语义（type==message 且 role 认得），不用「文本包含」——旧项目注：文本包含
//      会被工具调用参数污染，取证时差点被假阳性骗过去；
//   ③ content 两种形态都要吃：字符串 与 [{type:"text",text:…}] 数组（旧 抽取文本）。
//   另外记一条坑：旧项目拿紧凑串 `"type":"message"` 做字节预筛，而 pi 实测写的是**带空格**的
//   `"type": "message"`（2026-11-24 解剖所见），照抄那个预筛会一条都不命中——这里不预筛。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	存档块大小  = 4 << 20  // 反向扫的块：跟旧项目同一档
	存档扫上限  = 24 << 20 // 一次最多扫 24 MB，防「为找最后 200 条把 2 GB 档吞一遍」
	存档条数上限 = 2000     // 单次回的条目硬顶（界面自己挑 50 / 200 / 800）
	存档正文上限 = 20000    // 单条正文超长就截：实测 system 那一条 5.3 万字符，全塞界面就没法滚了
)

// 存档头 会话头那行（type=session）记的三件事，界面拿 cwd 回答「这份档是在哪台工作目录跑出来的」。
type 存档头 struct {
	会话号  string
	工作目录 string
	版本   int
}

// 扫档态 反向扫期间的累计量：会话头（只认第一次见到的）与扫过行数。
type 扫档态 struct {
	头  存档头
	扫过 int
	已得 int
}

// 吃一行 解一行并把它归进累计量。返回 nil 表示这行什么都不是（空行）。
func (态 *扫档态) 吃一行(原始 []byte) map[string]any {
	行 := strings.TrimSpace(string(原始))
	if 行 == "" {
		return nil
	}
	态.扫过++
	条 := 解条目(行)
	if 条 == nil {
		return nil
	}
	if 类, _ := 条["类型"].(string); 类 == "会话头" {
		if 态.头.会话号 == "" {
			态.头.会话号, _ = 条["标识"].(string)
		}
		if 态.头.工作目录 == "" {
			态.头.工作目录 = 取串(条["目录"])
		}
	}
	态.已得++
	return 条
}

// 吃一块 把「本块字节 + 上一轮残留」切成整行逐条吃掉；块开头那段被切在行中间的，
// 原样交回当新残留（它的前半截在更前面的块里）。返回本块解出来的条目。
func (态 *扫档态) 吃一块(块 []byte, 旧残留 []byte) (新残留 []byte, 批 []map[string]any) {
	段 := append(append([]byte{}, 块...), 旧残留...) // 残留是更靠后的半截，拼在后面
	切 := strings.Split(string(段), "\n")
	新残留 = []byte(切[0])
	for _, 一 := range 切[1:] {
		if 条 := 态.吃一行([]byte(一)); 条 != nil {
			批 = append(批, 条)
		}
	}
	return 新残留, 批
}

// 反向读档 从文件尾往前按块扫，凑够 要条数 条（或扫到 存档扫上限）就收手。
//
// 返回的条目是**时间升序**：块内前向读，块与块之间前插。（旧项目那边块间是倒着 append 的，
// 单块时看不出来，多块就顺序错——这里不照拄。）同时带回会话头与「一共扫过多少行」。
func 反向读档(全名 string, 要条数 int) ([]map[string]any, 存档头, int, error) {
	句柄, 错误 := os.Open(全名)
	if 错误 != nil {
		return nil, 存档头{}, 0, 错误
	}
	defer 句柄.Close()
	息, 错误 := 句柄.Stat()
	if 错误 != nil {
		return nil, 存档头{}, 0, 错误
	}

	态 := &扫档态{}
	位置 := 息.Size()
	残留 := []byte{} // 本块开头那段没换行结尾，属于更前面一块，攒着下轮拼
	收集 := [][]map[string]any{}
	扫到 := int64(0)
	缓冲 := make([]byte, 存档块大小)

	for 位置 > 0 && 态.已得 < 要条数 && 扫到 < 存档扫上限 {
		长 := int64(len(缓冲))
		if 长 > 位置 {
			长 = 位置
		}
		起 := 位置 - 长
		读, 读错 := 句柄.ReadAt(缓冲[:长], 起)
		if 读 <= 0 {
			if 读错 != nil {
				break
			}
			continue
		}
		位置 = 起
		扫到 += int64(读)

		新残留, 批 := 态.吃一块(缓冲[:读], 残留)
		残留 = 新残留
		if len(批) > 0 {
			收集 = append([][]map[string]any{批}, 收集...) // 块间前插：保证时间升序
		}
	}
	// 最后一轮的残留其实是文件最开头那一段（没有更前面的块来拼它了）
	if 位置 == 0 && len(残留) > 0 {
		if 条 := 态.吃一行(残留); 条 != nil {
			收集 = append([][]map[string]any{{条}}, 收集...)
		}
	}

	全部 := []map[string]any{}
	for _, 批 := range 收集 {
		全部 = append(全部, 批...)
	}
	if len(全部) > 要条数 {
		全部 = 全部[len(全部)-要条数:]
	}
	return 全部, 态.头, 态.扫过, nil
}

// 解条目 把一行 jsonl 变成「给人看的一条」。解不出 JSON 的行不谎称是消息，原样贴出来标「原文」。
// 一律用 map 出 JSON：Go 里中文标识符算未导出，结构体字段会被 encoding/json 静默忽略（编译环境说明）。
func 解条目(行 string) map[string]any {
	行 = strings.TrimSpace(行)
	if 行 == "" {
		return nil
	}
	var 原 map[string]any
	if 错误 := json.Unmarshal([]byte(行), &原); 错误 != nil {
		文, 截 := 截文本(行)
		条 := map[string]any{"类型": "原文", "正文": 文, "字节": len(行)}
		标截(条, 截)
		return 条
	}
	类, _ := 原["type"].(string)
	刻, 刻原 := 解时刻(原["timestamp"])
	标识 := 取串(原["id"])

	switch 类 {
	case "message":
		消息, _ := 原["message"].(map[string]any)
		角色, _ := 消息["role"].(string)
		正文, 片段, 截 := 解内容(消息["content"])
		条 := map[string]any{
			"类型": "对话", "角色": 角色, "时间": 刻, "时刻": 刻原, "标识": 标识,
			"正文": 正文, "片段": 片段, "字节": len(行),
		}
		// ★以下这些键只为一个目的存在：让中间栏能照 pi TUI 那样画，而不是画成「一条消息」。
		//   TUI 里 toolResult 不是一条独立消息，它并进发起它的那行工具调用里（interactive-mode.js:
		//   case "toolResult" 只把结果 updateResult 到配对组件上）；配对唯一的凭据就是 toolCallId，
		//   少它网页就只能把 47 条工具返回甩成 47 个孤立气泡。耗时/是否出错同理：TUI 那行末尾的
		//   「Took 4.2s」和成功/失败底色拿的就是这两个（render-utils.js toolTimerText）。
		switch 角色 {
		case "assistant":
			if 止, 有 := 消息["stopReason"]; 有 && 取串(止) != "" {
				条["停止原因"] = 取串(止)
			}
			if 错 := 取串(消息["errorMessage"]); 错 != "" {
				条["错误信息"] = 错
			}
		case "toolResult":
			条["工具名"] = 取串(消息["toolName"])
			if 号 := 取串(消息["toolCallId"]); 号 != "" {
				条["调用号"] = 号
			}
			if 出错, 有 := 消息["isError"]; 有 {
				条["是否出错"] = 出错
			}
			if 时, 有 := 消息["durationMs"]; 有 {
				// ★按键在不在，不按值大小：瞬时工具（todo 改一下状态）实测 durationMs=0，而 TUI 那句
				// 「Took 0.0s」照样写（toolTimerText 只看 durationMs !== undefined）。当 0 就没有，
				// 就是网页比 TUI 少一行。
				条["时长毫秒"] = 取整数(时)
			}
			// details 是各工具自己的展示数据（bash 的 truncation/fullOutputPath、edit 的 diff…），
			// TUI 的结果渲染器直接读它。原样透传，但 marshal 后超长就不放——todo 那种把整张任务表
			// 塞进 details 的工具，200 条一起传会把接口撑爆；界面拿不到 details 只是少一行截断警告。
			if 详, 有 := 消息["details"]; 有 {
				if 串, 错 := json.Marshal(详); 错 == nil && len(串) <= 存档正文上限 {
					条["详情"] = 详
				}
			}
		}
		标截(条, 截)
		return 条
	case "session":
		头 := map[string]any{
			"类型": "会话头", "名称": "会话头", "时间": 刻, "时刻": 刻原, "标识": 标识,
			"目录": 取串(原["cwd"]), "字节": len(行),
		}
		if 版, 有 := 原["version"]; 有 {
			头["正文"] = fmt.Sprintf("存档格式 version=%v · cwd=%s", 版, 取串(原["cwd"]))
		} else {
			头["正文"] = "cwd=" + 取串(原["cwd"])
		}
		return 头
	case "":
		文, 截 := 截文本(行)
		条 := map[string]any{"类型": "原文", "正文": 文, "字节": len(行)}
		标截(条, 截)
		return 条
	case "compaction", "branch_summary":
		// TUI 会画这两条（CompactionSummaryMessageComponent / BranchSummaryMessageComponent），
		// 所以中间栏也得有：正文＝摘要本身，另带「压缩前多少 token」这类它抬头上写的数。
		条 := map[string]any{"类型": "摘要", "名称": 类, "时间": 刻, "时刻": 刻原, "标识": 标识, "字节": len(行)}
		文, 截 := 截文本(取串(原["summary"]))
		条["正文"] = 文
		if 数 := 取整数(原["tokensBefore"]); 数 > 0 {
			条["压缩前"] = 数
		}
		标截(条, 截)
		return 条
	default:
		// 认得的事件（model_change / thinking_level_change…）把关键字段拼成一行；
		// 其余 type 整行贴出来当「未识别」，让人一眼看出是格式变了，而不是我们漏了。
		// customType 也在列内：扩展塞的条目（实测 customType=rpiv-todo-state）原先三个键都匹配不上，
		// 整行 JSON 被当「未识别」原样贴出来——一条 todo 状态就是几百字符的中文 JSON，摊在滚屏里全是噪音。
		要 := []string{}
		for _, 键 := range []string{"modelId", "provider", "thinkingLevel", "name", "customType"} {
			if 值, 有 := 原[键]; 有 && 取串(值) != "" {
				要 = append(要, 键+"="+取串(值))
			}
		}
		条 := map[string]any{"类型": "事件", "名称": 类, "时间": 刻, "时刻": 刻原, "标识": 标识, "字节": len(行)}
		if len(要) > 0 {
			条["正文"] = strings.Join(要, " · ")
			return 条
		}
		文, 截 := 截文本(行)
		条["类型"] = "未识别"
		条["正文"] = 文
		标截(条, 截)
		return 条
	}
}

// 解内容 content 实测两种形态都出现过：字符串（system 那行）与片段数组（带工具调用/思考）。
func 解内容(值 any) (string, []map[string]any, bool) {
	switch 具 := 值.(type) {
	case string:
		文, 截 := 截文本(具)
		return 文, nil, 截
	case []any:
		正文 := []string{}
		片段 := []map[string]any{}
		截断 := false
		for _, 项 := range 具 {
			片, 是对象 := 项.(map[string]any)
			if !是对象 { // 数组里冒出不认识的标量：原样贴，不猜
				文, 截 := 截文本(取串(项))
				片段 = append(片段, map[string]any{"类": "未识别", "文本": 文})
				截断 = 截断 || 截
				continue
			}
			类, _ := 片["type"].(string)
			switch 类 {
			case "text":
				文, 截 := 截文本(取串(片["text"]))
				正文 = append(正文, 文)
				// 同时进片段：TUI 是**按 content 顺序**把 thinking 与 text 交替画的（assistant-message.js
				// 的 for 循环），只拼成正文就丢了顺序——一条先想后说、中途又补一句的回复，拼平后看上去
				// 像两段话。正文 那一份继续留着，发言徽标对账与旧前端都靠它。
				片段 = append(片段, map[string]any{"类": "正文", "文本": 文})
				截断 = 截断 || 截
			case "thinking":
				文, 截 := 截文本(取串(片["thinking"]))
				片段 = append(片段, map[string]any{"类": "思考", "文本": 文})
				截断 = 截断 || 截
			case "toolCall", "toolUse":
				// ★入参的键名实测是 arguments（2026-11-25 解剖当前会话真档：30 条 toolCall 的键
				//   清一色 [type,id,name,arguments]）。原先只取 args，**一条都没取到**，于是网页上
				//   每个工具调用都摊开个空白块——滚屏里那句「bash ls -la …」在网页上等于没显示。
				//   args 留着当老形态回落，两边都认，别赌某一个版本。
				文, 截 := 截文本(压成一行(取片字段(片, "arguments", "args", "input")))
				调用 := map[string]any{"类": "工具调用", "名称": 取串(片["name"]), "文本": 文}
				if 认 := 取串(片["id"]); 认 != "" {
					调用["调用号"] = 认 // 前端拿它对到对应的 toolResult，滚屏里那行就是靠它配对的
				}
				片段 = append(片段, 调用)
				截断 = 截断 || 截
			case "toolResult", "toolUseResult":
				文, 截 := 截文本(压成一行(取片字段(片, "content", "result", "output")))
				片对象 := map[string]any{"类": "工具结果", "文本": 文}
				if 认 := 取串(取片字段(片, "toolUseId", "toolCallId", "id")); 认 != "" {
					片对象["调用号"] = 认
				}
				片段 = append(片段, 片对象)
				截断 = 截断 || 截
			case "image":
				// ★实测 image 片段是 {type,data:<base64>,mimeType}，**根本没有 path**（2026-11-25 解剖所见：
				//   mimeType=image/png、data 26.8 万字符）。原先取 片["path"] 恒为空串，界面就是一片空白。
				//   这里只报「是什么、多大」，绝不把 base64 塞进界面——那玩意一条就能把整段对话顶出视野。
				址 := 取串(取片字段(片, "path", "url"))
				if 址 == "" {
					型 := 取串(片["mimeType"])
					if 型 == "" {
						型 = "图片"
					}
					址 = fmt.Sprintf("%s · 内嵌数据 %d 字节（界面不展开 base64）", 型, len(取串(片["data"])))
				}
				片段 = append(片段, map[string]any{"类": "图片", "文本": 址})
			default:
				文, 截 := 截文本(压成一行(片))
				片段 = append(片段, map[string]any{"类": "未识别 " + 类, "文本": 文})
				截断 = 截断 || 截
			}
		}
		return strings.Join(正文, "\n"), 片段, 截断
	default:
		if 值 == nil {
			return "", nil, false
		}
		文, 截 := 截文本(压成一行(值))
		return 文, nil, 截
	}
}

// 取片字段 按给定顺序取片段里第一个「有值」的键。同一个含义在 pi 不同版本里换过键名
// （toolCall 的入参实测叫 arguments，而当初写测试时猜的是 args），逐个试比赌一个稳。
func 取片字段(片 map[string]any, 键 ...string) any {
	for _, 名 := range 键 {
		if 值, 有 := 片[名]; 有 && 取串(值) != "" {
			return 值
		}
	}
	return nil
}

// 解时刻 Pi 的 timestamp 是 ISO 8601（实测 "2026-11-22T15:48:40.760Z"）。
// 解不出来就把原串带回去显示——宁可界面出现一串 ISO，也不谎报成 1970。
func 解时刻(值 any) (int64, string) {
	串 := 取串(值)
	if 串 == "" {
		return 0, ""
	}
	if 刻, 错误 := time.Parse(time.RFC3339Nano, 串); 错误 == nil {
		return 刻.UnixMilli(), 刻.Local().Format("2006-01-02 15:04:05")
	}
	return 0, 串
}

func 取串(值 any) string {
	switch 具 := 值.(type) {
	case string:
		return 具
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", 具)
	}
}

// 取整数 把 json 解出来的数字（Go 这边一律 float64）取成 int；不是数字就当 0（调用方按「没有」处理）。
func 取整数(值 any) int {
	switch 具 := 值.(type) {
	case float64:
		return int(具)
	case int:
		return 具
	case int64:
		return int(具)
	case json.Number:
		数, 错 := 具.Int64()
		if 错 != nil {
			return 0
		}
		return int(数)
	default:
		return 0
	}
}

// 压成一行 把工具参数那种嵌套值压成一行 JSON（超长交给 截文本 管）。压不出来就退化成 Go 默认格式。
func 压成一行(值 any) string {
	if 值 == nil {
		return ""
	}
	数据, 错误 := json.Marshal(值)
	if 错误 != nil {
		return fmt.Sprintf("%v", 值)
	}
	return string(数据)
}

func 截文本(文 string) (string, bool) {
	文 = strings.ReplaceAll(文, "\r\n", "\n")
	文 = strings.TrimRight(文, "\n")
	if 文 == "" {
		return "", false
	}
	字 := []rune(文)
	if len(字) <= 存档正文上限 {
		return 文, false
	}
	return string(字[:存档正文上限]) + fmt.Sprintf("\n…（本条超长已截，原文 %d 字符在存档文件里）", len(字)), true
}

func 标截(条 map[string]any, 截 bool) {
	if 截 {
		条["截断"] = true
	}
}

// 存档绝对路径 把库/表里的**相对形态**展开成绝对再过 作用域守卫。返（绝对，原因，提示）；
// 原因非空就读不了。
//
// ★先展开后过闸，顺序不能反：取会话文件 交出来的是相对 exe 根的串（路径铁律 A 条），
//
//	而 作用域守卫 对相对串走 filepath.Abs——那按的是**服务进程的 cwd**：服务模式是 System32，
//	脚本拉起时是工程根，2026-11-24 实测就被它拼成「工程根\sessions\…」（文件其实躺在
//	bin\sessions\），一路报越界。路径.go 的 C 条写的就是这一条，我当时在这重犯了一次。
func 存档绝对路径(相对串 string) (string, string, string) {
	绝对, 错误 := 展开存档路径(相对串)
	if 错误 != nil {
		return "", "这个存档路径展不开：" + 错误.Error(), ""
	}
	绝对, 错误 = 作用域守卫只读(绝对) // 真档在运行根外，只给「读」这条路多认 pi 的会话目录
	if 错误 != nil {
		return "", "存档在放行范围外，服务端不读：" + 错误.Error(),
			"要读它，看 聊天室配置.txt 的 资源根=：那行**写了值就是完全替代**（要读得多就干脆清空它，"+
				"默认放开整台机器的盘），改完重启服务端。"
	}
	return 绝对, "", ""
}

// 处理存档内容 POST /存档内容  表单：会话ID（必填）、条数（可空，默认 200，上限 2000）
//
// ★读档前必须过 作用域守卫：档路径来自库里而不是请求参数，但库里躺着过运行根外的历史档
//
//	（11-20 那阵 sessions 在 bin 外），不开这道闸门就等于给「知道会话号的人」开了一条读任意文件的口子。
//	越界不报 500，而是照实回人话＋怎么放开（聊天室配置.txt 的 资源根=，注意那行是**完全替代**不是追加）。
// 会话档来历 回答一件事：「这个会话现在该读哪份 .jsonl」。
//
// 优先读「智能体进程自己报上来的那份」。库里钉的那份在零参数起 pi 的形态下永远是 0 字节
//（实测同秒两份：库里 0 字节、pi 那份 404 KB），报不上来才回落到钉的档并说清为什么空。
//
// ★这段从 处理存档内容 里抽出来（2026-12-06 加「待办事务」时抽的）：读存档、读待办快照
//   得认同一份文件，两处各写一遍判据，早晚一个读到实时档、另一个读到空的钉的档。
//   来历那些键（钉的档／来源／实际档…）原样交回，调用方直接摊进自己的响应里。
func 会话档来历(会话ID int) (string, error, map[string]any) {
	出 := map[string]any{}
	情报, 有情报 := 取实时档情报(会话ID)
	钉的, 钉错 := 取会话文件(会话ID)
	// ★防串档（老板 2026-11-30：刚进来的进程没会话文件就没聊过的内容，屏幕应该是干净的）：
	//   情报是按会话号记的，进程换会话、服务端重启、同机两个实例（开发实例的档在另一个运行根）
	//   都会让“上一任进程报的路径”挂在别人身上，界面就成了“实时档打不开”。
	//   只认一个事实：这一行现在的 身份 与情报的 身份 是同一个进程，才许拿它当“正在写的那份”。
	if 有情报 {
		当前 := ""
		if 行, 在 := 按会话文件取(钉的); 在 && 行 != nil {
			当前 = 行.身份
		}
		if 当前 == "" || (情报.身份 != "" && 情报.身份 != 当前) {
			日志f("会话档来历 会话#%d 丢串来的实时档情报：情报身份=%s 这一行现在的身份=%s（宁缺不串）", 会话ID, 截(情报.身份, 24), 截(当前, 24))
			有情报 = false
		}
	}
	全名 := 钉的
	出["钉的档"] = 钉的
	出["来源"] = "钉的档（服务端预建；还没收到智能体报的实际档）"
	if 有情报 {
		出["实际档"] = 情报.档
		出["实际目录"] = 情报.目录
		出["上报会话号"] = 情报.号
		出["上报会话名"] = 情报.名
		出["收到于"] = 情报.收到于
		if 情报.档 != "" {
			全名 = 情报.档
			出["来源"] = "实时档（智能体进程报的它正在写的那份）"
		} else {
			// ★这不是故障：getSessionFile() 本身就是 string | undefined，源码写明
			//   「会话里出现 user/assistant 消息后才真正建档」。把这句摆出来，比回一句空白的强。
			出["实时状态"] = "实际档还没落盘：pi 要等会话里出现第一条 user 或 assistant 消息才建档"
			出["实时提示"] = "跟它说一句话就行，插件下次心跳（默认 2 秒一跳）会把档名带上来。"
		}
	}
	return 全名, 钉错, 出
}

func 处理存档内容(响应 http.ResponseWriter, 请求 *http.Request) {
	用户ID, 有效登录 := 当前用户(请求)
	if !有效登录 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	_ = 请求.ParseForm()
	会话ID := 表单整数(请求, "会话ID")
	if 会话ID <= 0 {
		回JSON(响应, http.StatusBadRequest, map[string]any{"状态": "错", "原因": "会话ID 不对"})
		return
	}
	条数 := 表单整数(请求, "条数")
	if 条数 <= 0 {
		条数 = 200
	}
	if 条数 > 存档条数上限 {
		条数 = 存档条数上限
	}

	名, _, _ := 会话名称入库(会话ID)
	出 := map[string]any{"状态": "ok", "会话ID": 会话ID, "名称": 名, "条数": 条数, "条目": []map[string]any{}}

	全名, 钉错, 来历 := 会话档来历(会话ID)
	for 键, 值 := range 来历 {
		出[键] = 值
	}
	if 全名 == "" {
		if 钉错 != nil {
			出["状态"] = "错"
			出["原因"] = "这条会话没有认定的存档文件：" + 钉错.Error()
		}
		// ★老板 2026-11-30：选中了对象，没有内容就没有内容，**不提示**。这些句子只留日志，不上屏。
		回JSON(响应, http.StatusOK, 出)
		return
	}

	绝对, 原因, 提示 := 存档绝对路径(全名)
	if 原因 != "" {
		出["文件"] = 全名
		出["文案"] = 原因
		if 提示 != "" {
			出["提示"] = 提示
		}
		回JSON(响应, http.StatusOK, 出)
		return
	}
	出["文件"] = 绝对

	息, 错误 := os.Stat(绝对)
	if 错误 != nil {
		出["文案"] = "存档文件打不开：" + 错误.Error()
		// ★屏幕上只留一句，不许拿“多半是被移走或删了”这种猜话骗人（老板 2026-11-30 点过），
		//   也不拿三段来历糊屏——完整的话写日志，排查的人去看日志（下面那行）。
		日志f("存档查看 会话#%d 的档打不开：%s；登记路径=%s —— 来历：这路径是服务端「钉存档」那一步要交给智能体去写的（会话启动.go 起会话进程 → 钉存档，O_CREATE|O_EXCL），这一步现在还在做；但 2026-11-21 定版后 pi 是零参数起来的（没带 --session／--session-dir），路径没递到它手上，所以它不会写这份。至于为什么连文件都不在（建过被清了、还是那次根本没走到钉档），这一拍看不出来，不下结论。", 会话ID, 错误, 绝对)
		回JSON(响应, http.StatusOK, 出)
		return
	}
	出["大小"] = 息.Size()
	出["改动时间"] = 息.ModTime().Format("2006-01-02 15:04:05")
	if 息.Size() == 0 {
		// ★老板 2026-11-30：选中了对象，没有内容就没有内容，**不提示**。这些句子只留日志，不上屏。
		// ★同上：屏幕一句，来历进日志。日志里照实写清“钉存档这一步还在做”，不隐也不猜。
		日志f("存档查看 会话#%d 的存档 0 字节：%s —— 来历：服务端起会话前有一步「钉存档」，就是服务端自己建出这份会话文件、再把路径交给智能体去写（会话启动.go 起会话进程 → 钉存档，O_CREATE|O_EXCL），这一步现在还在做，而 0 字节就是它做了、对方却没认领的证据：点「+」起会话时 pi 是零参数起来的（2026-11-21 定版），它不知道这份档，对话落在它自己的会话根里（启动Pi.bat 里那句 PI_CODING_AGENT_SESSION_DIR 生效时就在运行根的 sessions 里）。要么把会话根与档名递给它（旧项目 驱动_Pi.go 那条 --session-dir 加 --session 已验证可行），要么反过来拿它自报的实际档落户（服务端 落户档 已就位）——两条路走哪条等老板定，这一步本身没停。", 会话ID, 绝对)
		回JSON(响应, http.StatusOK, 出)
		return
	}

	条目s, 头, 扫过, 错误 := 反向读档(绝对, 条数)
	if 错误 != nil {
		出["状态"] = "错"
		出["原因"] = "读不出来：" + 错误.Error()
		回JSON(响应, http.StatusOK, 出)
		return
	}
	出["条目"] = 条目s
	出["显示数"] = len(条目s)
	出["扫过行数"] = 扫过
	出["可能截断"] = 息.Size() > int64(扫过) // 只是粗判：没扫到文件头就说明更早的没读
	if 头.会话号 != "" {
		出["档内会话号"] = 头.会话号
	}
	if 头.工作目录 != "" {
		出["档内工作目录"] = 头.工作目录 // 旧项目也回这一项：一眼看出这份档是在哪个 cwd 跑出来的
	}
	对话 := 0
	for _, 条 := range 条目s {
		if 类, _ := 条["类型"].(string); 类 == "对话" {
			对话++
		}
	}
	出["对话数"] = 对话
	出["文案"] = fmt.Sprintf("尾部读到 %d 条（其中对话 %d 条），更早的没读", len(条目s), 对话)
	// 页面每 1.2 秒就拉一次，这行原样打等于每秒一条杂音（2026-11-24 老板指出）。改成只在
	// 「这份档真的变了」时记——变的那一刻恰好是「Pi 又写了新东西」，那才是有用信号。
	// 不加锁是有意的：它只决定一行日志打不打，为它上锁不值，最坏是多打或漏打一行。
	指纹 := fmt.Sprintf("%d|%d|%d", 会话ID, 息.Size(), len(条目s))
	if 指纹 != 上次存档观指纹 {
		上次存档观指纹 = 指纹
		日志f("用户#%d 查看会话#%d 存档（%d 字节 / 画 %d 条，其中对话 %d）", 用户ID, 会话ID, 息.Size(), len(条目s), 对话)
	}
	回JSON(响应, http.StatusOK, 出)
}

// 上次存档观指纹 记住「上一次拉这份档时看到的 会话|字节数|条数」，相同就不再写日志。
// 只影响日志密度，不参与任何业务判断，所以不加密也不按会话分份。
var 上次存档观指纹 string

// 压平 把正文压成一行方便命令行看（换行换成 ⏎，超 100 字符截掉）。
func 压平(文 string) string {
	文 = strings.ReplaceAll(文, "\r\n", "\n")
	文 = strings.ReplaceAll(文, "\n", "⏎")
	字 := []rune(文)
	if len(字) > 100 {
		return string(字[:100]) + "…"
	}
	return 文
}

// 看档自检 --看档 <jsonl路径>：把这份存档解出来打到标准输出，然后退出（不开库、不碰运行区）。
//
// 为什么要它（2026-11-24）：界面上冒出「这条会话怎么是空的／角色怎么不对」时，命令行跑一句
// 就能分清三件事——① 档本来就没内容 ② 读到了但解不出 ③ 解出来了是前端画错。
// 形态照 --自检／--迁路径：人手跑、只读、一个字都不写。
// ★中文在 936 码页控制台里会花（编译环境说明的老坑）：要看得 `> tmp\看档.txt` 落盘再看。
func 看档自检(路径 string) int {
	息, 错误 := os.Stat(路径)
	if 错误 != nil {
		fmt.Fprintf(os.Stderr, "打不开：%v\n", 错误)
		return 2
	}
	fmt.Printf("文件：%s\n大小：%d 字节 · 改动于 %s\n", 路径, 息.Size(), 息.ModTime().Format("2006-01-02 15:04:05"))
	if 息.Size() == 0 {
		fmt.Println("→ 0 字节：这份档一个字都没写。服务端钉的占位档就是这个形态（pi 零参数起来时不碰它）。")
		return 0
	}
	条目s, 头, 扫过, 错误 := 反向读档(路径, 存档条数上限)
	if 错误 != nil {
		fmt.Fprintf(os.Stderr, "读不出来：%v\n", 错误)
		return 2
	}
	计 := map[string]int{}
	for _, 条 := range 条目s {
		类, _ := 条["类型"].(string)
		计[类]++
		名 := 取串(条["角色"])
		if 名 == "" {
			名 = 取串(条["名称"])
		}
		fmt.Printf("%-6s %-12s %-19s %7d字节  %s\n", 类, 名, 取串(条["时刻"]), 条["字节"], 压平(取串(条["正文"])))
	}
	fmt.Printf("\n共解出 %d 条（扫过 %d 行）：", len(条目s), 扫过)
	首 := true
	for 类, 数 := range 计 {
		if !首 {
			fmt.Print("，")
		}
		fmt.Printf("%s %d", 类, 数)
		首 = false
	}
	fmt.Printf("\n会话头：号=%s cwd=%s\n", 头.会话号, 头.工作目录)
	return 0
}
