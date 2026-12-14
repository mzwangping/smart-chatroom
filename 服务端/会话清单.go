package main

// 会话清单 —— 左栏那一列的**动作**入口：置选中／候选档（挑一份递给那个进程走 切会话.go），加上归属账的读口。
//
// ★左栏的**列表**不在这里了：旧那套「遍历内存表 → Go 里筛主题 → 再排一次序」连同路由 `/会话列表`
//   已于 2026-12-06 拆掉（前端早就只调 `/左栏`），列表现在就是 左栏.go 那一条 SQL。

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 会话归属表 一次把所有会话行的归属读出来（会话ID → 目录树.用户ID；0＝还没人认过领）。
//
// ★为什么不并进 托管快照（内存表）里带一栏：那张表没有归属这一栏，要加就得动 预建／新建托管／
//   无档转正／回填 那许多处，漏一处就是“屏幕上看着有、其实是个旧值”——本项目最难查的那类错。
//   ★母版是会话托管表（内存表），归属也只有它一处（会话不再在 目录树 上占行）。
//   会话行就几百条，5 秒一拍一条 SELECT 不算什么。
func 会话归属表() (map[int]int, error) {
	出 := map[int]int{}
	错误 := 串行执行("会话归属表", func() error {
		// ★读源是 实时会话托管表.用户ID（会话不再在 目录树 上占行）。
		// ★2026-12-01：会话ID 列已删，会话号只剩一把（＝行ID）——中间那一格拿 ID 顶位，
		//   是为了下面按列序取值的代码一个字符都不用改。
		if 错误 := 数据库_准备("SELECT ID, ID, 用户ID FROM " + 托管表名 +
			" WHERE " + 有效行 + " AND 用户ID > 0;"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		for 数据库_下一行() {
			主 := 数据库_取列整数(2)
			出[数据库_取列整数(0)] = 主
			出[数据库_取列整数(1)] = 主
		}
		return nil
	})
	if 错误 != nil {
		警告f("读会话归属失败（界面会退回全部，不启用“只看我的”）：%v", 错误)
		return 出, 错误
	}
	return 出, nil
}

// 处理置选中 POST /置选中 表单：会话ID、身份。左栏点一行就来一次。
//
// 为什么放在本文件：这一格与左栏那个高亮是同一件事的两半——高亮是前端的即时反馈，
// 表里这列是服务端的唯一真相（会话托管.go 的 托管置选中）。两者都围着左栏那一行，不拆两处。
//
// ★要登录：这一格将来就是"发言发给了谁"的根据，不能让未登录的同机进程
//
//	随手把用户的目标挪走（鉴权、错误形状都抄同文件的 /会话列表 与 会话治理.go 那套）。
func 处理置选中(响应 http.ResponseWriter, 请求 *http.Request) {
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	if _, 有效 := 当前用户(请求); !有效 {
		响应.WriteHeader(http.StatusUnauthorized)
		响应.Write([]byte(`{"状态":"错","原因":"未登录"}`))
		return
	}
	请求.ParseForm()
	会话ID, _ := strconv.Atoi(请求.FormValue("会话ID"))
	对外号 := 会话ID // 回包回它：界面下一轮就拿这个号回来，别把内部旧号又发回去
	身份 := strings.TrimSpace(请求.FormValue("身份"))
	if 会话ID <= 0 && 身份 == "" {
		响应.Write([]byte(`{"状态":"错","原因":"会话ID 与 身份 至少给一个"}`))
		return
	}
	// ★2026-12-01：会话号只剩一把（＝实时会话托管表.ID），不再做 对外号→内部号 翻译。
	if !托管置选中(会话ID, 身份) {
		// 会话被删了／身份被摘了，而浏览器手里还是旧一行——说清楚，前端好把高亮撤掉
		响应.Write([]byte(`{"状态":"错","原因":"托管表里没有这一行（会话#` + strconv.Itoa(会话ID) + `）"}`))
		return
	}
	响应.Write([]byte(`{"状态":"ok","会话ID":` + strconv.Itoa(对外号) + `}`))
}

// 处理候选档 POST /候选档 表单：【页码】默认 1、【每页】默认 10（上限 50）。
// 回 sessions 下现在没被任何进程用着的会话文件，当页那几条＋过滤后的总数（界面拿它算页数）。
// 时间在这里就格式化成给人读的一串：列表只负责画，不再把毫秒拖到前端去算日历。
func 处理候选档(响应 http.ResponseWriter, 请求 *http.Request) {
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	if _, 有效 := 当前用户(请求); !有效 {
		响应.WriteHeader(http.StatusUnauthorized)
		响应.Write([]byte(`{"状态":"错","原因":"未登录"}`))
		return
	}
	请求.ParseForm()
	页码, 每页 := 表单整数(请求, "页码"), 表单整数(请求, "每页")
	条, 总数, 错误 := 候选档(页码, 每页)
	if 错误 != nil {
		出, _ := json.Marshal(map[string]any{"状态": "错", "原因": 错误.Error()})
		响应.Write(出)
		return
	}
	出 := make([]map[string]any, 0, len(条))
	for _, 行 := range 条 {
		出 = append(出, map[string]any{
			"会话ID":   行.会话ID,
			"名称":     行.名称,
			"文件":     行.文件,
			"大小":     行.大小,
			"改于": time.UnixMilli(行.改于).Format("2006-01-02 15:04"),
		})
	}
	if 页码 < 1 {
		页码 = 1
	}
	if 每页 < 1 {
		每页 = 候选档每页默认
	}
	// 诊断随着本拍走：界面在列表空的时候拿它说一句实话（都挡在谁手上），不用再猜。
	诊断, _ := 候选诊断.Load().(候选诊断体)
	体, _ := json.Marshal(map[string]any{
		"状态": "ok", "条": 出, "总数": 总数, "页码": 页码, "每页": 每页,
		"扫到": 诊断.扫到, "挡住": 诊断.挡住,
	})
	响应.Write(体)
}
