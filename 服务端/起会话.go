// 起会话 —— M0 第 4 步的 HTTP 入口：页面上点一下就在本机拉起一个 Pi 会话。
//
// 三条路由（都挂登录态，§0 除打开网页外一律表单提交）：
//
//	POST /起会话    字段 会话名称、主题ID → 钉存档 + 入库 + 起进程，302 回首页带提示
//	POST /收摊      字段 会话ID          → taskkill /T /F 收掉那棵进程树（§4.2.1 第 4 条）
//	GET  /主题列表  JSON                 → 给前端下拉框填主题（父ID=2 的主题节点）
//
// ★这里**不传任何主题参数给插件**（§5.2.5 红线）。主题ID 只用来写 目录树.归档，
//
//	也就是"服务端记这个会话属于哪个主题"；插件那边只有 CHATROOM_URL 与 CHATROOM_SESSION_FILE。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 运行配置 由 起HTTP 在启动时塞进来；起会话要拿 exe 根、会话目录、插件目录、监听地址。
var 运行配置 *配置

// 进程表 记着"哪个会话的进程是我这轮拉起来的"，收摊要它。
// 只记服务端自己起的——插件认领的会话不在这儿，那些要靠 身份 里的 pid 手工下刀（§1.6）。
var (
	进程表  = map[int]*起的进程{}
	进程表锁 sync.Mutex
)

func 记进程(会话ID int, 起 *起的进程) {
	进程表锁.Lock()
	进程表[会话ID] = 起
	进程表锁.Unlock()
}

func 取进程(会话ID int) (*起的进程, bool) {
	进程表锁.Lock()
	出, 有 := 进程表[会话ID]
	进程表锁.Unlock()
	return 出, 有
}

func 摘进程(会话ID int) {
	进程表锁.Lock()
	delete(进程表, 会话ID)
	进程表锁.Unlock()
}

// 新存档名 服务端定死文件名，pi 只负责往里写（§5.2.6：路径经环境变量交给插件钉档）。
// 形状沿用服务端已有的观察：<UTC 时间戳>_<随机 6 位>.jsonl
func 新存档名(会话目录 string) string {
	字节 := make([]byte, 3)
	if _, 错误 := rand.Read(字节); 错误 != nil { // crypto/rand 几乎不会失败，真失败也要有名字
		return filepath.Join(会话目录, fmt.Sprintf("%d.jsonl", time.Now().UnixNano()))
	}
	名 := time.Now().UTC().Format("2006-01-02T15-04-05") + "-000Z_" + hex.EncodeToString(字节) + ".jsonl"
	return filepath.Join(会话目录, 名)
}

// 会话锚点 把 配置 里三个相对路径算成绝对，并拼好插件入口。
type 会话锚点 struct {
	会话目录 string
	插件入口 string
	服务地址 string
	工程根  string
	Pi路径 string
	日志目录 string
}

func 取会话锚点() (会话锚点, error) {
	出 := 会话锚点{}
	if 运行配置 == nil {
		return 出, fmt.Errorf("服务端还没完成启动（运行配置未就绪）")
	}
	运行根 := filepath.Dir(运行配置.路径) // 配置路径 = <运行根>\聊天室配置.txt；正式版运行根就是 bin\
	// ★全部相对运行根展开，并且当场拦住越界。老板 2026-11-20 钉了两句话：
	//   「以 <exe> 为运行根」＋「部署正式版只拷 bin 的内容」—— 合起来就是：任何落在 bin\ 外面的
	//   路径，换到部署机上必定不存在。配置里写 ..\ 现在不拦，将来就是每条会话起不来，
	//   而且报错长得像“插件没装”，最难查。
	目录, 错误 := 展开运行根路径(运行配置.取("会话目录"))
	if 错误 != nil {
		return 出, fmt.Errorf("会话目录：%w", 错误)
	}
	出.会话目录 = 目录
	出.日志目录 = filepath.Join(运行根, "logs")
	// 在线锁目录（§3.3 判活的锁判据）：落运行根下的 tmp，跟 health-probe 同一区。
	// 这里定一次，起会话时同一个值交给插件（CHATROOM_ONLINE_DIR），两边绝不各自算一份。
	锁目录 := filepath.Join(运行根, "tmp", "在线锁")
	if 错误 := os.MkdirAll(锁目录, 0o755); 错误 == nil {
		设在线锁目录(锁目录)
	}
	// 工程根 这个字段名是历史遗留：它就是给 pi 当 cwd 的那个根。现在钉死＝运行根（bin\），
	// ★不再用 filepath.Dir(运行根) 往上跳一层：只拷 bin\ 时上一级在部署机上根本不存在。
	出.工程根 = 运行根
	// 插件入口 现在只是"配置里写的那条路径"，**不再参与拉起**：老板 2026-11-21 定版——点「+」
	// 就是起 pi 进程，pi 后面不带任何参数；插件（pi-ChatAgent）装在 pi 自己的扩展目录里，pi 一启动
	// 就加载它并上报。★所以这里不再拦"插件入口不存在"：为一条用不上的路径让整条会话起不来，
	// 是最难查的那种冤枉。配置越界或没配就留空，起会话照走。
	入口, 错误 := 展开运行根路径(filepath.Join(运行配置.取("插件目录"), "index.js"))
	if 错误 == nil {
		出.插件入口 = 入口
	}
	// 服务地址 就是递给这一个 pi 进程的 CHATROOM_URL，也是刷进插件区的那一个值（见 插件地址.go）。
	// 值怎么来的只有一处：服务地址从配置（测试也钉那一处）。
	出.服务地址 = 服务地址从配置()
	出.Pi路径 = 运行配置.取("Pi程序")
	if 出.Pi路径 == "" {
		找到, 错误 := exec.LookPath("pi.cmd") // 照老探针：从 PATH 找，别硬编码用户目录
		if 错误 != nil {
			找到, 错误 = exec.LookPath("pi")
			if 错误 != nil {
				return 出, fmt.Errorf("PATH 里找不到 pi.cmd / pi，起不了会话（可在配置里写 Pi程序=绝对路径）")
			}
		}
		出.Pi路径 = 找到
	}
	return 出, nil
}

// 主题ID有效 校验用户选的主题真的存在（父ID=2 的主题节点），别让 归档 落一个不存在的 ID。
func 主题ID有效(主题ID int) bool {
	if 主题ID == 0 {
		return true // 0 = 未归档，合法
	}
	有效 := false
	串行执行("主题校验", func() error {
		if 错误 := 数据库_准备("SELECT 1 FROM 目录树 WHERE ID=? AND 父ID=2 AND 状态=1 LIMIT 1;"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		if 错误 := 数据库_绑定整数(1, 主题ID); 错误 != nil {
			return 错误
		}
		有效 = 数据库_下一行()
		return nil
	})
	return 有效
}

// 会话建档 先收录（进 实时会话托管表），再把名称与主题、归属一次写齐。
// ★不再碰 目录树（老板 2026-12-01）：会话不在那棵树上占行，这三样本来就是 托管表 自己的列。
// ★会话文件入库 不发号，号由 会话文件查号 按档取（＝实时会话托管表.ID）。
func 会话建档(存档, 名称 string, 主题ID, 用户ID int) (int, error) {
	if 错误 := 建行起会话(存档, 名称, 主题ID, 用户ID); 错误 != nil {
		return 0, 错误
	}
	会话ID, _ := 会话文件查号(存档)
	相对, 错误 := 归一存档路径(存档)
	if 错误 != nil {
		return 会话ID, 错误
	}
	主题名 := ""
	if 名, 有 := 查主题名称(主题ID); 有 {
		主题名 = 名
	}
	// 用户ID ＝这一行归谁（谁点的「＋」）。0 是合法值，意思是“没人在网页上起它”：
	// 插件自己接入领档、无档派活 造的档就是 0，将来由人在界面上认领。
	错误 = 串行执行("会话建档", func() error {
		return 执行插入("UPDATE "+托管表名+" SET 会话名称=?, 主题ID=?, 主题名称=?, 用户ID=? WHERE "+有效行+" AND 会话文件全名=?;",
			名称, 主题ID, 主题名, 用户ID, 相对)
	})
	return 会话ID, 错误
}

// 补认领会话归属 只填空格子：实时会话托管表.用户ID 还是 0（历史上没认过领、或者插件接入领档造的档）时，
// 把当前点按钮的人写进去。已有归属一律不动——归属是【创建者】，别人接管跑进程不改变它（谁跑的
// 进程另有账：拉起侧真身 pid 已经记进托管表）。
func 补认领会话归属(会话ID, 用户ID int) {
	if 会话ID <= 0 || 用户ID <= 0 {
		return
	}
	错误 := 串行执行("补认领会话归属", func() error {
		return 执行插入("UPDATE "+托管表名+" SET 用户ID=? WHERE "+有效行+" AND 用户ID=0 AND (ID=? OR ID=?);",
			用户ID, 会话ID, 会话ID)
	})
	if 错误 != nil {
		警告f("会话#%d 补归属到 用户#%d 失败：%v（不影响本次拉起，只影响“这条归谁”查不到）", 会话ID, 用户ID, 错误)
		return
	}
	日志f("会话#%d 原本没归属，已按本次托管补上：用户#%d", 会话ID, 用户ID)
}

// 处理起会话 点左栏「＋」的网页入口 → 交给 启动智能体()。
// ★老板 2026-11-29 定死：按了启动按钮之后进程起来就行，其余操作一概不做——
// 不建会话文件、不建 目录树 行、不钉档、不拿某一份档交给它去托管；
// 它的各项数据由插件上报那条链（托管上报 → 会话文件入库）自己进库。
// 所以表单里传上来的 会话名称／主题ID 这里一概不读：库里没有那一行，它们没有落点。
func 处理起会话(响应 http.ResponseWriter, 请求 *http.Request) {
	用户ID, 有效 := 当前用户(请求)
	if !有效 {
		跳回提示(响应, 请求, "请先登录")
		return
	}
	起, 错误 := 启动智能体(fmt.Sprintf("用户#%d 启动智能体", 用户ID), int(用户ID))
	if 错误 != nil { // 错误文本自带步骤名，界面与日志同一句话
		跳回提示(响应, 请求, 截(错误.Error(), 300))
		return
	}
	跳回提示(响应, 请求, fmt.Sprintf(
		"已启动智能体（壳 pid %d）：没建会话文件，也没交给它托管，等它上报后自己进左栏；"+
			"服务端已在看它到底起了哪个进程，认上了这条就归到你名下", 起.壳Pid))
}

// 处理托管会话 (2) 的网页入口：表单 会话ID → 取回会话文件 → 重新拉起。
func 处理托管会话(响应 http.ResponseWriter, 请求 *http.Request) {
	用户ID, 有效 := 当前用户(请求)
	if !有效 {
		跳回提示(响应, 请求, "请先登录")
		return
	}
	请求.ParseForm()
	会话ID := 0
	fmt.Sscanf(strings.TrimSpace(请求.FormValue("会话ID")), "%d", &会话ID)
	会话ID = 内部号(会话ID) // ★对外号→内部号，详见 内部号
	起, 错误 := 托管会话(fmt.Sprintf("用户#%d 托管会话", 用户ID), 会话ID)
	if 错误 == nil {
		补认领会话归属(会话ID, int(用户ID)) // 只在原本没归属时填，已有归属不动
	}
	if 错误 != nil {
		跳回提示(响应, 请求, 截(错误.Error(), 300))
		return
	}
	跳回提示(响应, 请求, fmt.Sprintf("已托管会话 #%d（壳 pid %d），等插件上报状态", 起.会话ID, 起.壳Pid))
}

// 处理收摊 表单：会话ID。
func 处理收摊(响应 http.ResponseWriter, 请求 *http.Request) {
	用户ID, 有效 := 当前用户(请求)
	if !有效 {
		跳回提示(响应, 请求, "请先登录")
		return
	}
	请求.ParseForm()
	会话ID := 0
	fmt.Sscanf(strings.TrimSpace(请求.FormValue("会话ID")), "%d", &会话ID)
	会话ID = 内部号(会话ID) // ★对外号→内部号，详见 内部号
	起, 有 := 取进程(会话ID)
	// ★光看内存进程表不够：那张表只在「本服务亲手拉起来的」时候才有记录，服务一重启就空。
	//   而 Pi 进程不会跟着服务重启死掉——于是 收摊（/收摊，菜单入口已按老板 2026-11-30 令删掉）回一句“不是我这边拉起的”就走，
	//   窗口还开在桌面上（老板 11-22 实测：命令发出、进程还在）。托管表里的 录.Pid 是从
	//   身份尾段解出的**真身号**，重启后仍拿得到（只要它上报过一次身份），拿它兜底。
	// ★判据问库（内存表退役）：真身 pid 从库里读（由 绑身份／设托管进程ID 那阵子写进去的，
	// 3 秒一轮的 刷托管表 保底）。查不到（含已作废的行）→ 0，跟以前 录==nil 同义。
	// 上面的 内部号() 如今是恒等函数（会话托管.go:1665），所以这个号就是库里的 ID，
	// 不会拿另一条会话的 pid 去杀进程。
	行, _ := 托管行按行查(会话ID)
	真身 := 行.Pid
	if !有 && 真身 <= 0 {
		// ★不拿 会话ID 当 pid 去杀，也不拿别的号碰运气：杀错进程比杀不到难查得多。
		跳回提示(响应, 请求, fmt.Sprintf("会话 #%d 手上既没有壳 pid 也没有真身 pid（服务重启过、而且它没上报过身份），没敢乱杀；左栏显示了 pid 的话手动收一下", 会话ID))
		return
	}
	动过 := []string{}
	if 有 && 进程在不在(起.壳Pid) {
		if 错误 := 收摊(起.壳Pid); 错误 != nil {
			跳回提示(响应, 请求, fmt.Sprintf("收摊失败：%v", 错误))
			return
		}
		动过 = append(动过, fmt.Sprintf("壳 pid %d（含整棵子树）", 起.壳Pid))
	}
	if 真身 > 0 && 真身 != 起.壳Pid && 进程在不在(真身) {
		// 壳与真身不是同一个号时才补这一刀：/T 本该把子树一起带走，带不走（比如中间换了
		// 会话、或者真身不是壳的孩子）就不能假装收干净了。
		if 错误 := 收摊(真身); 错误 != nil {
			警告f("收摊会话#%d：壳已收，但真身 pid %d 没收掉：%v", 会话ID, 真身, 错误)
		} else {
			动过 = append(动过, fmt.Sprintf("真身 pid %d", 真身))
		}
	}
	if len(动过) == 0 {
		摘进程(会话ID)
		跳回提示(响应, 请求, fmt.Sprintf("会话 #%d 的进程已经不在了，只清了记录", 会话ID))
		return
	}
	摘进程(会话ID)
	日志f("用户#%d 收摊会话#%d：%s", 用户ID, 会话ID, strings.Join(动过, " + "))
	跳回提示(响应, 请求, fmt.Sprintf("会话 #%d 已收摊：%s；左栏状态几秒内转「不在线」",
		会话ID, strings.Join(动过, " + ")))
}

// 处理拉起中 JSON：页面上那块"已拉起"列表的数据源，也是"服务端起了几个"的实况。
func 处理拉起中(响应 http.ResponseWriter, 请求 *http.Request) {
	if _, 有效 := 当前用户(请求); !有效 {
		响应.WriteHeader(http.StatusUnauthorized)
		响应.Write([]byte(`{"错误":"未登录"}`))
		return
	}
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	进程表锁.Lock()
	项 := []map[string]any{}
	for 会话ID, 起 := range 进程表 {
		项 = append(项, map[string]any{
			"会话ID": 会话ID,
			"壳pid": 起.壳Pid,
			"存档":   起.会话文件全名,
			"在不在":  进程在不在(起.壳Pid),
		})
	}
	进程表锁.Unlock()
	出, _ := json.Marshal(map[string]any{"拉起中": 项})
	响应.Write(出)
}

// 主题清单 父ID=2 是主题根（§8 主题=主题）。抽成函数而不是只给 /主题列表 用：
// 「我的总结」编辑器要把归属下拉填上，顺带同一趟带回，不该再拄一份一模一样的 SQL
// （两份早晚会漂，同 可撤回 那个道理）。
func 主题清单() []map[string]any {
	主题 := []map[string]any{}
	串行执行("主题列表", func() error {
		if 错误 := 数据库_准备("SELECT ID, 名称 FROM 目录树 WHERE 父ID=2 AND 状态=1 ORDER BY 排序, ID;"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		for 数据库_下一行() {
			主题 = append(主题, map[string]any{"ID": 数据库_取列整数(0), "名称": 数据库_取列文本(1)})
		}
		return nil
	})
	return 主题
}

// 处理主题列表 给前端下拉框。
func 处理主题列表(响应 http.ResponseWriter, 请求 *http.Request) {
	if _, 有效 := 当前用户(请求); !有效 {
		响应.WriteHeader(http.StatusUnauthorized)
		响应.Write([]byte(`{"错误":"未登录"}`))
		return
	}
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	出, _ := json.Marshal(map[string]any{"主题": 主题清单()})
	响应.Write(出)
}

// 跳回提示 动作结果回包：200 + JSON {"msg":…}，**不再 302 到 /?msg=**。
// ★登录那条 ?e=1/2 本批没动（登录框仍是原生 form 整页跳转）：它的值是枚举，与这里塞自由文本不是一回事。
func 跳回提示(响应 http.ResponseWriter, 请求 *http.Request, 话 string) {
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	出, _ := json.Marshal(map[string]any{"msg": 话})
	响应.WriteHeader(http.StatusOK)
	响应.Write(出)
}

// 进程在不在 收摊前先问一句，省得对已死的 pid 下 taskkill 再猜它为什么报错。
func 进程在不在(pid int) bool {
	if pid <= 0 {
		return false
	}
	出, 错误 := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH").Output()
	if 错误 != nil {
		return false
	}
	return strings.Contains(string(出), fmt.Sprint(pid))
}
