package main

// 待办查看 —— 发言框「＋」里那个「待办事务」的数据口（POST /会话待办，前端 todos.js 使）。
//
// 读的是**本会话 Pi 进程自己维护的那张任务表**，界面上只是把它照 pi TUI 的
// 「Todos (0/2)」那块摆出来，一个字段都不自己造、也不给人在网页上改：
// 任务是 Pi 的东西，网页插手就等于两个人抢一张表。
//
// ★数据源是实测出来的（2026-12-06 解剖 bin\sessions 下四份真档所得）：
//   todo 工具每动一次，Pi 就往会话文件里追加一条
//     {"type":"custom","customType":"rpiv-todo-state","data":{"action":…,"tasks":[…],"nextId":…}}
//   tasks 是**当时的全量快照**，所以**最后一条**就是现在的状态——不用回放全部调用。
//   同一张表在 toolResult 那条的 details 里也有一份，但 存档查看.go 对 details 有个
//   20 KB 的上限（超了就不放），任务多了那条会空；custom 这条没有这个问题，所以认它。
//
// ★反向扫（尾→头，4 MB 一块，同 反向读档 的块尺）：任务表最新的一条在文件尾，
//   命中就收手，不为一张待办清单把 5 MB 的档从头吞一遍。
//
// 判定走 JSON 语义（type==custom 且 customType 对得上），不用「文本包含」——
// 正文里出现这串字符的机会是有的（比如谁把这段注释贴进会话）。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
)

const (
	待办任务上限 = 200  // 单次回的条数硬顶（实测最多十几条，给足余量防有人拿它当台账堆）
	待办说明上限 = 300  // 单条 description 的字符上限：界面只在悬停里显示，正文再长也不该占接口
	待办类型     = "rpiv-todo-state"
)

// 待办状态词 TUI 那三种图标背后的值。认不出的原样交回，界面按「未知」画——它家版本会变，
// 我们多认一个是一个，认不得的别装认得。
var 待办状态词 = map[string]string{"pending": "待办", "in_progress": "进行中", "completed": "已完成"}

// 取待办快照 反向扫这份档，取最后一条 rpiv-todo-state。
// 命中就把摊好的几项交回；整份档里没有过 todo，交回 命中=false（这不是错，别说成错）。
func 取待办快照(绝对 string) (map[string]any, bool, error) {
	句柄, 错误 := os.Open(绝对)
	if 错误 != nil {
		return nil, false, 错误
	}
	defer 句柄.Close()
	息, 错误 := 句柄.Stat()
	if 错误 != nil {
		return nil, false, 错误
	}

	位置 := 息.Size()
	残留 := []byte{} // 本块开头那段是半行（前半属于更前面一块），攒着下轮拼在尾部
	缓冲 := make([]byte, 存档块大小)
	扫过 := int64(0)

	试 := func(行 []byte) (map[string]any, bool) {
		if !bytes.Contains(行, []byte(待办类型)) {
			return nil, false // 先用包含挡一道省 JSON 开销，真判还以下面 JSON 语义为准
		}
		return 解待办行(行)
	}

	for 位置 > 0 && 扫过 < 存档扫上限 {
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
		扫过 += int64(读)

		段 := append(append([]byte{}, 缓冲[:读]...), 残留...)
		切 := bytes.Split(段, []byte("\n"))
		残留 = 切[0]
		for i := len(切) - 1; i >= 1; i-- { // 块内也从尾往前：先碰上最新那条
			条, 命中 := 试(bytes.TrimSpace(切[i]))
			if 命中 {
				条["扫过字节"] = 扫过
				return 条, true, nil
			}
		}
	}
	// 最后一轮的残留其实是文件最开头那一行（没有更前面的块来拼它了）
	if 位置 == 0 && len(残留) > 0 {
		if 条, 命中 := 试(bytes.TrimSpace(残留)); 命中 {
			条["扫过字节"] = 扫过
			return 条, true, nil
		}
	}
	return nil, false, nil
}

// 解待办行 把一行 jsonl 解成摊好的待办快照。认不得的行不猜，直接 命中=false。
func 解待办行(行 []byte) (map[string]any, bool) {
	var 象 map[string]any
	if json.Unmarshal(行, &象) != nil {
		return nil, false
	}
	if 取串(象["type"]) != "custom" || 取串(象["customType"]) != 待办类型 {
		return nil, false
	}
	数, 是对象 := 象["data"].(map[string]any)
	if !是对象 {
		return nil, false
	}
	原表, _ := 数["tasks"].([]any)

	任务 := []map[string]any{}
	完成, 进行中, 丢掉, 未列 := 0, 0, 0, 0
	for _, 原 := range 原表 {
		项, 状态, 能摆 := 解待办项(原)
		if !能摆 {
			continue // 不是对象、或 标题/进行 两条腿都空：摆上去就是一行空白
		}
		if 状态 == "deleted" { // ★tombstone 剔掉（测试 2026-12-06 拓到的：判定得排在 能摆 之后，
			丢掉++    //   否则它带着「deleted」这个英文词就混到界面上去了）。TUI 也不画它。
			continue
		}
		if 状态 == "completed" {
			完成++
		} else if 状态 == "in_progress" {
			进行中++
		}
		if len(任务) >= 待办任务上限 { // 计数照算，表只给前 待办任务上限 条
			未列++
			continue
		}
		任务 = append(任务, 项)
	}

	出 := map[string]any{
		"任务": 任务, "总数": len(任务), "完成数": 完成, "进行中数": 进行中,
		"最近动作": 取串(数["action"]),
	}
	if 丢掉 > 0 {
		出["已丢弃"] = 丢掉
	}
	if 未列 > 0 { // 表比上限长：只给前 待办任务上限 条，差多少句实话
		出["未列出"] = 未列
	}
	if 时刻 := 取串(象["timestamp"]); 时刻 != "" {
		出["快照于"] = 时刻
	}
	return 出, true
}

// 解待办项 把表里一条摊成界面要的那几列。状态一并交回，调用方拿它算计数与剔掉墓碑。
// 摆不了的（不是对象、或 标题/进行 两条腿都空）交回 能摆=false，不谎称它是任务。
// ★它**不剔 deleted**：墓碑要计入「已丢弃」，得让调用方着得见这个状态。
func 解待办项(原 any) (map[string]any, string, bool) {
	项, 是对象 := 原.(map[string]any)
	if !是对象 {
		return nil, "", false
	}
	状态 := 取串(项["status"])
	标题 := 取串(项["subject"])
	进行 := 取串(项["activeForm"])
	if 标题 == "" && 进行 == "" {
		return nil, 状态, false
	}
	词, 认得 := 待办状态词[状态]
	if !认得 {
		词 = 状态 // 它家版本加了新状态：原样交回，界面按「未知」画，不装认得
	}
	return map[string]any{
		"序号": 取整数(项["id"]), "标题": 标题, "状态": 词, "状态码": 状态,
		"进行": 进行, "说明": 截字符(取串(项["description"]), 待办说明上限),
	}, 状态, true
}

// 截字符 按 rune 截，不像 截() 那样按字节切坏中文。
func 截字符(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// 处理会话待办 认「会话ID」，回这个会话现在的任务表。「＋」菜单里那一项用。
func 处理会话待办(响应 http.ResponseWriter, 请求 *http.Request) {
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
	名, _, _ := 会话名称入库(会话ID)
	出 := map[string]any{"状态": "ok", "会话ID": 会话ID, "名称": 名, "任务": []map[string]any{}}

	// 该读哪份档：跟中间栏读存档同一套判据（同一处代码，见 会话档来历）。
	全名, 钉错, 来历 := 会话档来历(会话ID)
	for 键, 值 := range 来历 {
		出[键] = 值
	}
	if 全名 == "" {
		if 钉错 != nil {
			出["原因"] = "这条会话没有认定的存档文件：" + 钉错.Error()
		} else {
			出["原因"] = "这条会话还没有存档文件：它没聊过话，自然也没有待办"
		}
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

	快照, 命中, 错误 := 取待办快照(绝对)
	if 错误 != nil {
		出["状态"] = "错"
		出["原因"] = "读待办快照失败：" + 错误.Error()
		日志f("待办查看 会话#%d 读 %s 失败：%s", 会话ID, 绝对, 错误)
		回JSON(响应, http.StatusOK, 出)
		return
	}
	if !命中 {
		出["文案"] = "这个会话里 Pi 还没动过待办（档内没有 rpiv-todo-state 条目）"
		回JSON(响应, http.StatusOK, 出)
		return
	}
	for 键, 值 := range 快照 {
		出[键] = 值
	}

	// 面板开着每 3 秒拉一次，每次都记一行日志就是杂音（同 上次存档观指纹 那处）：
	// 只在「这张表真的变了」时记一条。它只决定日志打不打，不加密不锁。
	指纹 := 待办指纹(会话ID, 出)
	if 指纹 != 上次待办观指纹 {
		上次待办观指纹 = 指纹
		日志f("用户#%d 看会话#%d 待办（%v/%v，进行中 %v，最近动作 %v）",
			用户ID, 会话ID, 出["完成数"], 出["总数"], 出["进行中数"], 出["最近动作"])
	}
	回JSON(响应, http.StatusOK, 出)
}

// 上次待办观指纹 记住「上一次看这份待办时看到的 会话|总数|完成数|进行中数」，相同就不再写日志。
var 上次待办观指纹 string

func 待办指纹(会话ID int, 出 map[string]any) string {
	return fmt.Sprintf("%d|%v|%v|%v", 会话ID, 出["总数"], 出["完成数"], 出["进行中数"])
}
