package main

// 主题管理 —— 左栏「主题归档」那个对话框背后要做的五件事（老板 2026-12-01 令：
// 一个框里既能挑主题归档，又能 新建／上移／下移／删除／更名）。
//
// ★主题不是新表：就是 目录树 里「主题」那根下面、状态=1 的那些行，与 起会话.go 主题清单
//   同一口径（那句 SQL 里硬编码的 父ID=2 就是下面这个 主题根ID）：
//
//	新建＝插一行（排序 排到末尾）　　更名＝改 名称
//	删除＝状态 置 0（软删：历史发言还要认得它曾属于谁）
//	上移／下移＝与相邻行换 排序（列表口径就是 ORDER BY 排序, ID）
//
// ★★删除主题绝不动它名下的会话，只把那些会话的 主题ID／主题名称 退回 0／空——
//   分类是给人整理看的，会话是内容，不能因为整理分类把内容弄丢。
// ★排序列现场有脏值（几行同为 0），所以上下移前先把当前顺序规范成 1..N 再换，
//   别在脏值上加减（一加减就把整列顺序搅乱）。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// 主题根ID 目录树 里"主题"那根节点（与 主题清单 的 父ID=2 同一个数）。
const 主题根ID = 2

type 主题一行 struct {
	ID   int64
	名称 string
	排序 int
}

// 主题行们 按列表口径（ORDER BY 排序, ID）读主题。含删=true 连软删的一起读（管理判重用）。
func 主题行们(含删 bool) ([]主题一行, error) {
	条件 := fmt.Sprintf("父ID = %d", 主题根ID)
	if !含删 {
		条件 += " AND 状态 = 1"
	}
	出 := []主题一行{}
	错误 := 串行执行("主题行们", func() error {
		if 错误 := 数据库_准备("SELECT ID, 名称, 排序 FROM 目录树 WHERE "+条件+" ORDER BY 排序, ID;"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		for 数据库_下一行() {
			出 = append(出, 主题一行{ID: 数据库_取列整数64(0), 名称: 数据库_取列文本(1), 排序: 数据库_取列整数(2)})
		}
		return nil
	})
	return 出, 错误
}

// 主题空槽 最小的作废主题 ID（没有作废槽返回 0）。★老板 2026-12-01 令：这一支跟 实时会话托管表
// 同一套规矩——ID 绝不删除，只把 状态 置 0 作废；新建优先占最小的作废槽，占不到才往后长。
func 主题空槽() (int64, error) {
	号 := int64(0)
	错误 := 串行执行("主题空槽", func() error {
		if 错误 := 数据库_准备(fmt.Sprintf("SELECT ID FROM 目录树 WHERE 父ID = %d AND 状态 = 0 ORDER BY ID LIMIT 1;", 主题根ID)); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		if 数据库_下一行() {
			号 = 数据库_取列整数64(0)
		}
		return nil
	})
	return 号, 错误
}

// 主题新建 建到列表末尾；★有作废槽就先回收利用那个 ID。同名只跟**还没作废**的比——
// 手抖点两下 新建 不该出来两个「智能聊天」；而已经作废那一档的名字不算数（它可能正等着被
// 回收改姓），否则删掉的主题会把后来的名字一直霸占着。
func 主题新建(名称 string, 用户号 int64) (int64, string, error) {
	名称 = strings.TrimSpace(名称)
	if 名称 == "" {
		return 0, "", fmt.Errorf("主题名不能为空")
	}
	若, 错误 := 主题行们(false) // ★判重只看还没作废的
	if 错误 != nil {
		return 0, "", 错误
	}
	末尾 := 0
	for _, 行 := range 若 {
		if 行.名称 == 名称 {
			return 行.ID, fmt.Sprintf("已经有同名主题「%s」，就用它", 名称), nil
		}
		if 行.排序 > 末尾 {
			末尾 = 行.排序
		}
	}
	排序 := 末尾 + 1 // 回收来的行也排到末尾（它旧 排序 是上一个主人留下的，不能继承）
	if 槽, 错误 := 主题空槽(); 错误 != nil {
		return 0, "", 错误
	} else if 槽 > 0 {
		// ★回收作废槽：除了名称与归属，其余内容一律抹回初始值——那是上一个主人留下的档，
		//   留着就成了"新主题里藏着旧主题的内容"。
		if _, 错误 := 执行托管("主题新建回收",
			"UPDATE 目录树 SET 名称 = ?, 内容 = '', 归档 = 0, 备注 = '', 权限 = 0, 排序 = ?, 最后编辑时间 = ?, 状态 = 1, 用户ID = ? "+
				"WHERE ID = ? AND 父ID = ? AND 状态 = 0;",
			名称, 排序, 现在毫秒(), 用户号, 槽, 主题根ID); 错误 != nil {
			return 0, "", 错误
		}
		return 槽, fmt.Sprintf("已新建主题「%s」（回收利用作废 ID=%d）", 名称, 槽), nil
	}
	if _, 错误 := 执行托管("主题新建",
		"INSERT INTO 目录树(父ID, 名称, 归档, 排序, 最后编辑时间, 状态, 用户ID) VALUES (?, ?, 0, ?, ?, 1, ?);",
		主题根ID, 名称, 排序, 现在毫秒(), 用户号); 错误 != nil {
		return 0, "", 错误
	}
	return 数据库_最后行号(), fmt.Sprintf("已新建主题「%s」（排到第 %d 位）", 名称, 排序), nil
}

// 主题更名 改名同时把该主题下所有会话的 主题名称 一起刷掉——托管表那两列是冗余副本，
// 只改 目录树 的话左栏还顶着旧名字，下次归档就被旧名覆盖回来。
func 主题更名(号 int64, 名称 string) (string, error) {
	名称 = strings.TrimSpace(名称)
	if 名称 == "" {
		return "", fmt.Errorf("主题名不能为空")
	}
	if _, 错误 := 执行托管("主题更名", "UPDATE 目录树 SET 名称 = ?, 最后编辑时间 = ? WHERE ID = ? AND 父ID = ? AND 状态 = 1;",
		名称, 现在毫秒(), 号, 主题根ID); 错误 != nil {
		return "", 错误
	}
	条数, 错误 := 执行托管("主题更名刷会话副本", "UPDATE 实时会话托管表 SET 主题名称 = ? WHERE 主题ID = ?;", 名称, 号)
	if 错误 != nil {
		return "", 错误
	}
	return fmt.Sprintf("已改名为「%s」（名下 %d 条会话的名字跟着刷了）", 名称, 条数), nil
}

// 主题删除 软删（状态=0），并把名下会话退回「无主题」。★绝不删会话，也绝不删这一行——
// 历史发言里还指着它，硬删就成了悬空引用。
func 主题删除(号 int64) (string, error) {
	名 := ""
	错误 := 串行执行("主题删除查名", func() error {
		if 错误 := 数据库_准备(fmt.Sprintf("SELECT 名称 FROM 目录树 WHERE ID = ? AND 父ID = %d AND 状态 = 1 LIMIT 1;", 主题根ID)); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		if 错误 := 数据库_绑定整数64(1, 号); 错误 != nil {
			return 错误
		}
		if 数据库_下一行() {
			名 = 数据库_取列文本(0)
		} else {
			return fmt.Errorf("没有这个主题（或已经删过）")
		}
		return nil
	})
	if 错误 != nil {
		return "", 错误
	}
	if _, 错误 := 执行托管("主题删除", "UPDATE 目录树 SET 状态 = 0, 最后编辑时间 = ? WHERE ID = ?;", 现在毫秒(), 号); 错误 != nil {
		return "", 错误
	}
	条数, 错误 := 执行托管("主题删除退会话", "UPDATE 实时会话托管表 SET 主题ID = 0, 主题名称 = '' WHERE 主题ID = ?;", 号)
	if 错误 != nil {
		return "", 错误
	}
	return fmt.Sprintf("已删除主题「%s」，名下 %d 条会话退回「无主题」（会话一条没删）", 名, 条数), nil
}

// 主题挪 与相邻行换位置（向下=true 下移）。做法：先照当前顺序把整列规范成 1..N（现场排序列
// 有脏值，几行同为 0，直接在脏值上加减会把整列搅乱），再把相邻两行的序号对调。
func 主题挪(号 int64, 向下 bool) (string, error) {
	行s, 错误 := 主题行们(false)
	if 错误 != nil {
		return "", 错误
	}
	位 := -1
	for i, 行 := range 行s {
		if 行.ID == 号 {
			位 = i
			break
		}
	}
	if 位 < 0 {
		return "", fmt.Errorf("没有这个主题（或已删除）")
	}
	对 := 位 + 1
	if !向下 {
		对 = 位 - 1
	}
	if 对 < 0 || 对 >= len(行s) {
		if 向下 {
			return "已经是最后一个，不用下移", nil
		}
		return "已经是第一个，不用上移", nil
	}
	换 := map[int64]int{行s[位].ID: 对 + 1, 行s[对].ID: 位 + 1}
	名 := 行s[位].名称
	for i, 行 := range 行s { // 先把整列规范成 1..N（不在脏值上动）
		if _, 记 := 换[行.ID]; 记 {
			continue
		}
		if _, 错误 := 执行托管("主题挪规范", "UPDATE 目录树 SET 排序 = ? WHERE ID = ?;", i+1, 行.ID); 错误 != nil {
			return "", 错误
		}
	}
	for 目标号, 序号 := range 换 {
		if _, 错误 := 执行托管("主题挪对调", "UPDATE 目录树 SET 排序 = ? WHERE ID = ?;", 序号, 目标号); 错误 != nil {
			return "", 错误
		}
	}
	方向 := "上移"
	if 向下 {
		方向 = "下移"
	}
	return fmt.Sprintf("已把「%s」%s到第 %d 位", 名, 方向, 对+1), nil
}

// 处理主题管理 POST /主题管理   表单：动作＝新建／更名／删除／上移／下移；主题ID；名称。
// 每次动完都把最新主题列表一起回去，前端对话框直接重填组合框，不用自己算顺序。
func 处理主题管理(响应 http.ResponseWriter, 请求 *http.Request) {
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	用户ID, 有效 := 当前用户(请求)
	if !有效 {
		响应.WriteHeader(http.StatusUnauthorized)
		响应.Write([]byte(`{"状态":"错","文案":"未登录"}`))
		return
	}
	请求.ParseForm()
	动作 := strings.TrimSpace(请求.FormValue("动作"))
	号, _ := strconv.ParseInt(strings.TrimSpace(请求.FormValue("主题ID")), 10, 64)
	名称 := 请求.FormValue("名称")
	文案 := ""
	错误 := error(nil)
	新号 := int64(0)
	switch 动作 {
	case "新建":
		新号, 文案, 错误 = 主题新建(名称, int64(用户ID))
	case "更名":
		if 号 <= 0 {
			错误 = fmt.Errorf("先在列表里选一个主题")
			break
		}
		文案, 错误 = 主题更名(号, 名称)
	case "删除":
		if 号 <= 0 {
			错误 = fmt.Errorf("先在列表里选一个主题")
			break
		}
		文案, 错误 = 主题删除(号)
	case "上移":
		if 号 <= 0 {
			错误 = fmt.Errorf("先在列表里选一个主题")
			break
		}
		文案, 错误 = 主题挪(号, false)
	case "下移":
		if 号 <= 0 {
			错误 = fmt.Errorf("先在列表里选一个主题")
			break
		}
		文案, 错误 = 主题挪(号, true)
	default:
		错误 = fmt.Errorf("不认识的动作：%s", 动作)
	}
	回 := map[string]any{"状态": "ok", "文案": 文案, "主题": 主题清单()}
	if 新号 > 0 {
		回["主题ID"] = int(新号)
	}
	if 错误 != nil {
		回["状态"] = "错"
		回["文案"] = 错误.Error()
		响应.WriteHeader(http.StatusBadRequest)
	}
	出, _ := json.Marshal(回)
	响应.Write(出)
}
