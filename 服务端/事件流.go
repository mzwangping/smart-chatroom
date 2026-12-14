// 事件流 —— 把 pi 进程里**正在生成**的内容实时推给浏览器（SSE），替掉 1.2 秒轮询。
//
// 路由：
//
//	GET  /事件流   别名 /stream        浏览器 EventSource 订阅（查登录 cookie，浏览器有会话）
//	POST /流增量   别名 /stream-push   插件 → 服务端（不查 cookie，理由与 /上报 同：调用方是插件进程）
//
// ★为什么非得加这一条，而不是把轮询调快：pi 写会话文件是**整行 append**（2026-11-24 实测该会话
// 141 行、半行数 0、重复 id 数 0），一条 assistant 消息写完才落盘。所以「读 jsonl」这条路
// 永远只看得见已完成的条目——轮询调到 200ms 也变不出逐字。唯一的逐字来源是 pi 进程内的
// message_update 事件（docs/extensions.md:757「message_update fires for assistant streaming updates」）。
// 本文件就是那条事件通往浏览器的管道，做法照 pi-mirror（SSE + after=<seq> 续传 + 环形缓冲）。
//
// ★缓冲只在内存，绝不进 sqlite：流式增量是半成品，一条消息要推十几次，落库既没意义又把
// 发言表 撑成垃圾堆（那表的一条＝一句人话或 Pi 的定稿，不是字节流）。定稿仍走既有那条路：
// pi 写完整行 → 前端按条目 id 就地替换成真条目。
//
// ★断线要说实话（抄 pi-mirror）：环形缓冲写满挤掉的部分，重连时用 lost 事件明确报数，
// 绝不静默跳过——静默丢会让浏览器以为它看到的是完整对话，那种错比空白更难查。
//
// ★表单键一律 ASCII（identity/session/entry/kind/role/text/seq）：跨 node 与 Go 两端，中文键要过
// percent-encoding，对不上时最难排。理由同 上报.go 与 cookie 名 sid。
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	流环形上限 = 512              // 每会话留最近 512 条：一条消息推十几次，够一次断线重连补回
	流心跳间隔 = 15 * time.Second // SSE 注释行心跳：中间代理爱掐静默连接
	流文本上限 = 24000            // 单条增量文本硬顶，防插件抽风灌爆内存
	流工具上限 = 20000            // 工具那一条（入参＋输出）的硬顶，理由同上行
	流订阅缓冲 = 64               // 每个订阅者的通道深度：慢客户端攒 64 条还不要就丢它自己那份
)

// 流事件 一次推送。json 字段 ASCII：这是 node↔Go 的线上契约。
type 流事件 struct {
	Seq   int64  `json:"seq"`
	Kind  string `json:"kind"`  // growth 生成中 / final 这条写完了 / lost 断档补不回 / tool 一次工具调用
	Entry string `json:"entry"` // pi 的条目 id：前端靠它把生长中的气泡就地替换
	Role  string `json:"role"`  // 目前只有 assistant；user 走既有发言表那条路
	Text  string `json:"text"`  // growth＝目前为止的全量文本（不是 diff，见 处理流增量 的理由）
	// Tool 只在 Kind=tool 时有值：一段 JSON，装 {state,toolCallId,toolName,args,输出,isError,时长毫秒}。
	// ★整段透传、服务端不拆：工具的形状是 pi 自己的（bash 的 details、edit 的 diff…），服务端拆一遍
	//   就是多一套会过期的口径；前端拿它直接贴进工具行。超 流工具上限 就整段丢（不送半截 JSON）。
	Tool string `json:"tool"`
	At   int64  `json:"at"`
}

// 会话流 一条会话的推送现场：环形缓冲 + 在线订阅者。
type 会话流 struct {
	锁   sync.Mutex
	环形  []流事件
	挤掉  int64 // 被环形挤掉的条数（相对最早那条，用来给重连方报断档）
	尾序号 int64
	订阅者 map[int64]chan 流事件
	订阅号 int64
}

var (
	流表锁 sync.Mutex
	流表  = map[int]*会话流{}
)

func 取会话流(会话号 int) *会话流 {
	流表锁.Lock()
	defer 流表锁.Unlock()
	流, 有 := 流表[会话号]
	if !有 {
		流 = &会话流{订阅者: map[int64]chan 流事件{}}
		流表[会话号] = 流
	}
	return 流
}

// 推 追加进环形并广播。返回 (本次序号, 在线订阅者数)。
// ★广播绝不阻塞：订阅者通道满了就丢那一个慢客户端，绝不能把插件的上报请求卡住——
//
//	插件是节流上报，一旦被堵住，pi 那边的 message_update 就会积压。
func (流 *会话流) 推(事 流事件) (int64, int) {
	流.锁.Lock()
	流.尾序号++
	事.Seq = 流.尾序号
	if 事.At == 0 {
		事.At = time.Now().UnixMilli()
	}
	流.环形 = append(流.环形, 事)
	if 多 := len(流.环形) - 流环形上限; 多 > 0 {
		流.环形 = 流.环形[多:]
		流.挤掉 += int64(多)
	}
	数 := len(流.订阅者)
	for _, 管 := range 流.订阅者 {
		select {
		case 管 <- 事:
		default: // 这个客户端太慢：丢掉它这一条，不让它拖累别人
		}
	}
	流.锁.Unlock()
	return 事.Seq, 数
}

// 补 取 从序号（不含）之后的事件，并报告断档条数。
func (流 *会话流) 补(从序号 int64) ([]流事件, int64) {
	流.锁.Lock()
	defer 流.锁.Unlock()
	if len(流.环形) == 0 {
		return nil, 0
	}
	最早 := 流.环形[0].Seq
	断档 := int64(0)
	if 从序号 < 最早-1 {
		断档 = 最早 - 1 - 从序号
	}
	出 := make([]流事件, 0, len(流.环形))
	for _, 事 := range 流.环形 {
		if 事.Seq > 从序号 {
			出 = append(出, 事)
		}
	}
	return 出, 断档
}

// 处理流增量 POST /流增量（别名 /stream-push）。插件把 message_update 的当前全量文本喂进来。
//
// ★上报的是「到目前为止的全量文本」而不是 diff：diff 要两端各记一份偏移，插件重启、请求乱序、
//
//	服务端重启任一种都会错位，而错位的表现是气泡里长出半截重复的字，最难查。全量文本让前端
//	每帧整段重写，天然幂等；代价是一次长回复多传几倍字节，本机回环上不值一提。
//
// ★会话号只认服务端认过的：身份 不认→401；认了但表单另填别人的会话号→**按身份的来**并记日志。
//
//	否则任何一个拿到了别人身份串的进程都能往别人的会话里灌假流。
// 短窗去重。同一 身份+种类+角色 在很短窗口内推回**一字不差**的内容（全量语义下那就是重复帧），
// 丢了不丢信息。★时间戳拿“首次出现”那一拍算、不用重复帧刷新：否则真在长跑、内容暂时不变
// 那一路会被永久吞掉（窗口到了就该放行一帧）。
type 去重记录 struct {
	内容   string
	起刻   time.Time
	丢计数 int
}

var (
	去重锁 sync.Mutex
	去重表 = map[string]去重记录{}
)

const 去重窗 = 1500 * time.Millisecond

func 短窗重复(身份, 种类, 角色, 内容 string) bool {
	键 := 身份 + "|" + 种类 + "|" + 角色
	去重锁.Lock()
	defer 去重锁.Unlock()
	现 := time.Now()
	旧, 有 := 去重表[键]
	if 有 && 旧.内容 == 内容 && 现.Sub(旧.起刻) < 去重窗 {
		去重表[键] = 去重记录{内容: 内容, 起刻: 旧.起刻, 丢计数: 旧.丢计数 + 1}
		if 去重表[键].丢计数 == 20 {
			日志f("短窗去重：identity=%q kind=%q 这 1.5 秒里同一内容重复来了 20 遍（插件很可能注册了多份 handler），继续丢弃", 身份, 种类)
		}
		return true
	}
	去重表[键] = 去重记录{内容: 内容, 起刻: 现}
	if len(去重表) > 4096 { // 身份随会话增多，清一下别长到天边
		for 清键, 记 := range 去重表 {
			if 现.Sub(记.起刻) > time.Minute {
				delete(去重表, 清键)
			}
		}
	}
	return false
}

// ── 重复话 账：同一件事不重复刷屏 ────────────────────────────────────
//
// ★老板 2026-12-07 清了满屏的「流增量到达」：一个长回复一秒十几条、心跳 2.5 秒一条，
//   真正的异常反倒被这些「我还活着」的行埋掉了。探针不能删（删了「插件到底有没有发过来」就看不见），
//   所以只改它开口的规矩：**状态变了立刻说，没变最多 30 秒说一句**。
const 重复话间隔 = 30 * time.Second

type 重复话一条 struct {
	状态 string
	刻   time.Time
}

var 重复话 = map[string]重复话一条{}
var 重复话锁 sync.Mutex

// 值得报 问这一路现在该不该开口，顺手记账。键＝哪一路（带上身份），状态＝这一路现在是什么样
// （★别把会一直变的 文本长/时刻 塞进去，那样每拍都算「变了」，闸门白装）。
// 键的基数就是已登记身份的个数，不涨不删，不必怕它长。
func 值得报(键, 状态 string, 现在 time.Time) bool {
	重复话锁.Lock()
	defer 重复话锁.Unlock()
	旧, 有 := 重复话[键]
	if 有 && 旧.状态 == 状态 && 现在.Sub(旧.刻) < 重复话间隔 {
		return false
	}
	重复话[键] = 重复话一条{状态: 状态, 刻: 现在}
	return true
}

func 处理流增量(响应 http.ResponseWriter, 请求 *http.Request) {
	_ = 请求.ParseForm() // 没这一行 PostForm 的字段读不到（FormValue 只含 query）
	// ★先往 std 落一行，让服务端窗口当场显示「插件到底把内容发过来了没有、发的是什么」：
	//   插件那边的警告只在 pi 界面上飘一下，而没发过来的请求在日志里根本不留痕迹，
	//   靠「有没有反应」倒推太费时间。只截前 40 个字，不把整段正文灌进日志。
	//   定位完可以改回只在 会话号 变化时记，否则长回复会掎上百条。
	收到 := 请求.FormValue("text")
	前缀 := []rune(收到)
	if len(前缀) > 40 {
		前缀 = 前缀[:40]
	}
	身份 := 请求.FormValue("identity")
	if 值得报("流增量/"+身份, 请求.FormValue("kind"), time.Now()) {
		日志f("流增量到达：identity=%q kind=%q 文本长=%d 开头=%q",
			身份, 请求.FormValue("kind"), len(收到), string(前缀))
	}
	if 身份 == "" {
		回JSON(响应, http.StatusBadRequest, map[string]any{"状态": "错", "原因": "identity 不能为空"})
		return
	}
	会话号, _, 认得 := 按身份取(身份)
	if !认得 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "这个身份没登记过（先让心跳跑起来）"})
		return
	}
	表单号 := 表单整数(请求, "session")
	if 表单号 > 0 && 表单号 != 会话号 {
		警告f("流增量上报的 session=%d 与身份认领的 %d 不一致，按身份的来（防冒充）", 表单号, 会话号)
	}
	种类 := 请求.FormValue("kind")
	if 种类 != "growth" && 种类 != "final" && 种类 != "tool" {
		种类 = "growth"
	}
	文本 := 请求.FormValue("text")
	if len(文本) > 流文本上限 {
		文本 = 文本[:流文本上限]
	}
	工具 := 请求.FormValue("tool")
	if len(工具) > 流工具上限 || (工具 != "" && !json.Valid([]byte(工具))) {
		工具 = "" // 超长或不是合法 JSON：宁可少一行实时输出，也不给前端半截 parse 不了的东西
	}
	事 := 流事件{
		Kind:  种类,
		Entry: 请求.FormValue("entry"),
		Role:  请求.FormValue("role"),
		Text:  文本,
		Tool:  工具,
	}
	// ★短窗去重（2026-12-03 老板问“难道是插件报重了”——是）：日志实测同一秒内
	//   identity+kind+文本长 完全相同的 growth 帧连着出现 4 次，即同一条 message_update 被推了 4 遍
	//   （扩展入口 export default function(pi) 被多次调用，每实例各注册一份 handler）。
	//   插件推的是**全量**，重复帧本来就没有新信息，在入口这一层堵掉最便宜，也不靠 pi 的内部语义。
	//   工具帧不拆 JSON，就拿整段 tool 文本当内容比（合法 JSON 才进得来，上面已经卡过）。
	内容 := 文本
	if 种类 == "tool" {
		内容 = 工具
	}
	if 短窗重复(身份, 种类, 事.Role, 内容) {
		回JSON(响应, http.StatusOK, map[string]any{"状态": "重复丢弃"})
		return
	}
	序号, 订阅数 := 取会话流(会话号).推(事)
	// ★把「落在哪个会话、当下几个人在订」记下来：growth 的会话号来自 identity→内存表，
	//   而浏览器订的是页面里的 会话ID——这两个号对不上时，服务端一路 200、页面却什个都看不到，
	//   没这行日志就只能靠猜（2026-11-24 就是这么绕了一圈）。每 20 帧记一条，不把日志刷爆。
	if 订阅数 > 0 && 序号%20 == 0 {
		日志f("流增量 会话#%d seq=%d 订阅者=%d（每 20 帧记一条）", 会话号, 序号, 订阅数)
	}
	回JSON(响应, http.StatusOK, map[string]any{"状态": "ok", "seq": 序号, "订阅者": 订阅数})
}

// 续传序号 取「这个订阅者已经看到的最远序号」，两级来路：query 的 after（前端手动重建与脚本带的）
// → Last-Event-ID 头（EventSource 断线自动重连时浏览器自带，原先只认 query 等于把它丢了）。
// ok=false 表示请求里压根没带序号（刚打开页面、第一次订），调用方据此从当前尾部开始，
// **不回放环形缓冲里的旧帧**：旧行为是把上一轮最多 512 帧全量快照整段灌下来，已经归档的内容
// 又在生长气泡里冒一遍（2026-11-30 老板两张截图：中间栏实时内容重复显示）。
// 已完成的条目本来就有前端 1.2 秒轮询兼着补，补历史对生长气泡只有坏处。
func 续传序号(请求 *http.Request) (int64, bool) {
	串 := 请求.URL.Query().Get("after")
	if 串 == "" {
		串 = 请求.Header.Get("Last-Event-ID")
	}
	if 串 == "" {
		return 0, false
	}
	序, 错 := strconv.ParseInt(串, 10, 64)
	if 错 != nil {
		return 0, false
	}
	return 序, true
}

// 处理事件流 GET /事件流（别名 /stream）。浏览器 EventSource。
//
// 查询串走 URL 是**有意的偏离**：EventSource 只支持 GET，带不了 POST 表单（老板"不带查询串"的
// 规矩在这里物理上做不到）。登录态仍然查 cookie（same-origin 自动带）。
func 处理事件流(响应 http.ResponseWriter, 请求 *http.Request) {
	_, 有效登录 := 当前用户(请求)
	if !有效登录 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	会话号 := 表单整数(请求, "会话ID")
	if 会话号 <= 0 {
		会话号 = 表单整数(请求, "session")
	}
	if 会话号 <= 0 {
		回JSON(响应, http.StatusBadRequest, map[string]any{"状态": "错", "原因": "会话ID 不对"})
		return
	}
	推送者, 有 := 响应.(http.Flusher)
	if !有 {
		回JSON(响应, http.StatusInternalServerError, map[string]any{"状态": "错", "原因": "当前响应器不支持流式输出"})
		return
	}
	头 := 响应.Header()
	头.Set("Content-Type", "text/event-stream; charset=utf-8")
	头.Set("Cache-Control", "no-cache")
	头.Set("Connection", "keep-alive")
	头.Set("X-Accel-Buffering", "no") // 万一将来挂在 nginx 后面，这一行挡住它把响应攒成一块
	响应.WriteHeader(http.StatusOK)

	流 := 取会话流(会话号)
	// ★续传序号的三级来路：query 的 after（前端手动重建与脚本带的）→ Last-Event-ID 头（EventSource
	//   断线自动重连时浏览器自带，原先只认 query 等于把它丢了）→ 两个都没有就是「刚订阅」，
	//   从当前尾部开始，**不回放环形缓冲里的旧帧**。旧行为是把上一轮最多 512 帧全量快照整段灌下来，
	//   已经归档的内容又在生长气泡里冒一遍（2026-11-30 老板两张截图：中间栏实时内容重复显示）。
	//   已完成的条目本来就有 1.2 秒轮询兼着补，补历史对生长气泡只有坏处。
	从序号, 有续传 := 续传序号(请求)
	if !有续传 {
		流.锁.Lock()
		从序号 = 流.尾序号
		流.锁.Unlock()
	}

	// 先登记订阅者再补历史：反过来的话，补完历史到登记之间新增的那条会两头落空
	// （不在补的范围内，也没进订阅者队列）——那种"少一条"最难复现。
	管 := make(chan 流事件, 流订阅缓冲)
	流.锁.Lock()
	流.订阅号++
	我的号 := 流.订阅号
	流.订阅者[我的号] = 管
	流.锁.Unlock()
	// 退出必须摘干净订阅者：否则浏览器断一次网就在表上挂一个永久通道，越挂越多。
	// ★这里用 defer，不能写成 `后来 := func(){...}()`——那是立即执行，等于刚登记就注销，
	//   SSE 一条也推不出去（2026-11-24 自己写错过一次，当场抖出来）。
	defer func() {
		流.锁.Lock()
		delete(流.订阅者, 我的号)
		流.锁.Unlock()
		close(管)
	}()

	写 := func(事 流事件) bool {
		串, 错 := json.Marshal(事)
		if 错 != nil {
			return true // 单条序列化不了就跳过这条，别把整条连接拆了
		}
		if _, 错 := fmt.Fprintf(响应, "id: %d\nevent: %s\ndata: %s\n\n", 事.Seq, 事.Kind, 串); 错 != nil {
			return false
		}
		推送者.Flush()
		return true
	}

	// 补历史 + 断档实话
	补的, 断档 := 流.补(从序号)
	if 断档 > 0 {
		if !写(流事件{Kind: "lost", Text: fmt.Sprintf("断档：%d 条补不回来（环形缓冲 %d 条已滚掉）。请整屏重拉一次。", 断档, 流环形上限), At: time.Now().UnixMilli()}) {
			return
		}
	}
	for _, 事 := range 补的 {
		if !写(事) {
			return
		}
	}

	心跳 := time.NewTicker(流心跳间隔)
	defer 心跳.Stop()
	上下文 := 请求.Context()
	for {
		select {
		case <-上下文.Done():
			return // 浏览器关了页/断网：ctx 取消，这里必须干净退出，否则订阅者会挂在表上
		case 事 := <-管:
			if !写(事) {
				return
			}
		case <-心跳.C:
			if _, 错 := fmt.Fprintf(响应, ": ping\n\n"); 错 != nil {
				return
			}
			推送者.Flush()
		}
	}
}
