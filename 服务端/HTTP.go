// HTTP 服务 —— 只干"能把网页打开、能登录、能退出"这三件事。
//
// 路由刻意少：业务接口一个都还没做。前端的"/我"是唯一的 JSON 接口，其余交互按方案 §0 走表单提交。
// 每加一个接口都要能答得出"它解决什么"，否则就继续用表单。
package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var 启动时刻 = time.Now()

// pid文件路径 是给 停止.bat 当身份判据用的。
//
// 为什么非要服务端自己登记：bat 里拿不到进程映像路径（这台机器 wmic 不可用），而
// 新旧两个项目的 exe 同名 smart-chatroom.exe —— 按映像名杀会把 38410 上的老项目生产服
// 一起带走（实施记录 2026-11-19 记的误杀事故）。所以改成三重交叉核对：netstat 查到的 PID ＋
// 这个文件登记的 PID ＋ tasklist 的映像名，三者一致才肯 taskkill /PID。
func pid文件路径() string {
	可执行, 错误 := os.Executable()
	if 错误 != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(可执行), "服务.pid")
}

// 清PID文件 只删自己写下的那一份。不校验 PID 就删，会把另一个实例的登记抹掉，
// 那个实例从此在 停止.bat 眼里变成「没登记的进程」，只能人工停。
func 清PID文件() {
	路径 := pid文件路径()
	if 路径 == "" {
		return
	}
	数据, 错误 := os.ReadFile(路径)
	if 错误 == nil && strings.TrimSpace(string(数据)) == strconv.Itoa(os.Getpid()) {
		os.Remove(路径)
	}
}

func 起HTTP(配置 *配置) {
	监听 := 配置.取("监听")

	分发 := http.NewServeMux()
	分发.HandleFunc("POST /我", 处理我)
	分发.HandleFunc("POST /登录", 处理登录)
	分发.HandleFunc("POST /退出", 处理退出)
	// 设置对话框里那张「用户」卡片：读档案／改昵称／改登录名／改密码（用户设置.go）。
	// ★只认 Cookie 里那个人，接口不收 用户ID；也不留 ASCII 别名——没有脚本要调它，
	//   多一个门就多一处忘了校验入口的地方（/健康 那种是给运维在 GBK 控制台上敲的）。
	分发.HandleFunc("POST /用户设置", 处理用户设置)
	// 设置面板里那张「模型」卡片：给 Pi 配自定义模型端点／设默认模型／测连通（模型设置.go）。
	// ★要登录才动得了，接口也只收 提供商ID／模型ID 这类标识，文件路径全由服务端自己算；
	//   不留 ASCII 别名，理由同 /用户设置（没有脚本要调它，多一个门就多一处漏校验的地方）。
	分发.HandleFunc("POST /模型设置", 处理模型设置)
	分发.HandleFunc("GET /健康", 处理健康)
	// ASCII 别名只给脚本/监控用：Windows 下 curl 按代码页(GBK)发中文路径会 404，
	// 运维不该被编码问题绊倒。浏览器表单不受影响（按页面 charset 编 UTF-8），所以中文路由照旧。
	分发.HandleFunc("GET /health", 处理健康)
	运行配置 = 配置                          // 起会话要用：exe 根、会话目录、插件目录、监听
	分发.HandleFunc("POST /启动智能体", 处理起会话) // 左栏那个「＋」：只把一个智能体进程起来
	分发.HandleFunc("POST /新建会话", 处理起会话)  // 旧名还在用：已打开的页面缓存仍发它，同一处理器，不另开一套流程
	分发.HandleFunc("POST /起会话", 处理起会话)  // 页面按钮 → 拉起一个 Pi 会话（M0 第 4 步）
	分发.HandleFunc("POST /start", 处理起会话)
	分发.HandleFunc("POST /托管会话", 处理托管会话)  // 把一条已有会话重新拉起（会话流程 (2)）
	分发.HandleFunc("POST /adopt", 处理托管会话) // ASCII 别名，同上
	// 「收摊」（一把 taskkill 掉服务端拉起的全部 Pi 进程树）按老板 2026-12-02 令**整条撤掉**，
	// 连 /stop 这个 ASCII 别名一起摘：留一个键就等于门还开着，误点/误调一次砍光所有在跑的活。
	// 处理收摊 函数体暂留（无入口＝调不到）；要单个收进程走右键「结束进程」→ /结束进程 控制令。
	分发.HandleFunc("POST /拉起中", 处理拉起中) // 前端轮询：表单提交，不带查询串
	// 发言收发（M0 主体）。★插件侧接口永不接受 主题／主题／对象 参数；这两个是网页侧的，
	// 主题ID 来自界面上的真实下拉值。别名走 ASCII 是给严格 HTTP 客户端用的。
	分发.HandleFunc("POST /发言", 处理发言)
	分发.HandleFunc("POST /send", 处理发言)
	// 附件（截图/贴图）：上传先落 tmp，收为总结才归档进 attachments。
	// ★/附件/<号> 是唯一走 GET 的一个：<img src> 发不出 POST——图要画进页面就得能被 img 直接拉。
	分发.HandleFunc("POST /上传附件", 处理上传附件)
	分发.HandleFunc("GET /附件/", 处理取附件)
	分发.HandleFunc("GET /盘图", 处理取盘图) // Pi 带出来的图不在附件表里，界面靠这条把路径变成真图
	分发.HandleFunc("GET /增量", 处理增量)
	分发.HandleFunc("POST /撤回发言", 处理撤回发言) // 只有状态 1/2 撤得回（3 已喂进模型，摸不回来）
	分发.HandleFunc("POST /收为总结", 处理收为总结) // 勾几条发言收成我的总结：总结=1；多带个 主题ID 就在同一条 UPDATE 里一起归到那档（不交＝各条原主题不动）
	分发.HandleFunc("POST /取消总结", 批量发言接口(取消总结, "已取消钦定：恢复正常清理"))
	分发.HandleFunc("POST /作废发言", 批量发言接口(作废发言, "已作废：等同于这条从没说过"))
	// 我的总结（2026-11-23 与发言合表：总结就是 发言记录 里的一行，按 用户ID 认归属）。
	// 上面三项管「原料」（这条值不值得永久保留），下面五项管「成品」（那份可编辑的文档）。
	分发.HandleFunc("POST /总结列表", 处理总结列表) // 只回摘要与字数，正文按号单拉
	分发.HandleFunc("POST /总结读取", 处理总结读取)
	分发.HandleFunc("POST /总结保存", 处理总结保存)
	分发.HandleFunc("POST /总结排序", 处理总结排序) // 界面摆好整列顺序交回来，服务端照位置写 排序 // 总结ID 缺省或 0＝在总结面板里新写一份
	分发.HandleFunc("POST /挂总结图", 处理挂总结图) // 往一份总结上贴图：上传走 /上传附件，这里只负认号然立即归档进附件仓库
	分发.HandleFunc("POST /摘总结图", 处理摘总结图) // 总结里右键删图：行作废；同一份文件没人用了才真删盘上那份
	// ★这里**没有** /总结删除，也没有 /总结转入（2026-11-23 老板定）：总结就是被我标记出来的
	// 发言，摘标记走 /取消总结、丢掉走 /作废发言（状态→0）。全库不发 DROP、不发 DELETE——
	// 除了 状态=0，没有任何一条路能把说过话的字从库里弄没。
	分发.HandleFunc("POST /会话改名", 处理会话改名)   // 左栏右键菜单：改 目录树.名称（SQL 硬带 父ID=1）＋通知 Pi 改当前会话名
	分发.HandleFunc("POST /会话归主题", 处理会话归主题) // 复用 托管改主题（先验主题再拿锁）
	分发.HandleFunc("POST /会话删除", 处理会话删除)   // ★库里 状态=0 ＋ 真删盘上那份会话文件
	// 左栏右键菜单第一项「停止处理」：只递一句「停下这一轮」（等同于在那台 Pi 上按 ESC）。
	// ★ASCII 别名只能用 /halt：/stop 早在 M0 就给了 收摊（上面那行），抢不得。
	// 左栏右键「结束进程」：只把库里那一格 智能体状态 立刻打成 0。
	// ★/q 那一句仍由前端走 /发言（命令就是发言，这条口径没改），本端点不参与下发。
	分发.HandleFunc("POST /结束进程", 处理结束进程)
	分发.HandleFunc("POST /quit", 处理结束进程) // ASCII 别名，理由同 /health
	分发.HandleFunc("POST /停止处理", 处理停止处理)
	分发.HandleFunc("POST /halt", 处理停止处理) // ASCII 别名，理由同 /health
	// 左栏「切换会话」弹窗里那颗「切到这一份」：给那一个活着的进程递一份现成会话档，让它接下来写这份。
	// ★表单收 身份＋会话文件（与 /派活 同一入口形状），账按 身份 记，详见 切会话.go 文件头。
	分发.HandleFunc("POST /切会话", 处理切会话)
	分发.HandleFunc("POST /switch-session", 处理切会话) // ASCII 别名，理由同 /health
	// 查看存档：2026-11-24 从「GET 回一页 HTML」改成「POST 回 JSON，中间栏画」（老板定）。
	// 旧的 GET /查看存档 直接抹掉不留兼容：界面只有一个入口，留两条路就是两份真相。
	分发.HandleFunc("POST /存档内容", 处理存档内容)    // 左键点左栏会话行后，archive.js 在中间栏画存档的数据源
	分发.HandleFunc("POST /archive", 处理存档内容) // ASCII 别名，与 /report /poll 同一惯例
	// 右栏资源管理器（2026-12-01 按新方案重写，参考 <旧参考工程> 的实现）。
	// ★只读侧也走 POST 表单：老板 11-23 定了「URL 上永远只有 http://IP:端口 一条」。
	// ★唯一 GET 例外是 /资源下载：`<a href>` 发不出 POST，与 /附件/<号> 同一个理由。
	// 单文件上限 5G（资源浏览.go 的 资源单文件上限），上传下载两头共用这一道闸。
	分发.HandleFunc("POST /资源盘符", 处理资源盘符)
	分发.HandleFunc("POST /资源列目录", 处理资源列目录)
	分发.HandleFunc("POST /资源新建", 处理资源新建)
	分发.HandleFunc("POST /资源改名", 处理资源改名)
	分发.HandleFunc("POST /资源删除", 处理资源删除)
	分发.HandleFunc("POST /资源上传", 处理资源上传)
	分发.HandleFunc("GET /资源下载/", 处理资源下载)
	// ASCII 别名只给脚本/严格 HTTP 客户端用（理由同 /health：中文路由在 GBK 控制台上直发必 404）。
	分发.HandleFunc("POST /fs-drives", 处理资源盘符)
	分发.HandleFunc("POST /fs-list", 处理资源列目录)
	分发.HandleFunc("POST /fs-mkdir", 处理资源新建)
	分发.HandleFunc("POST /fs-rename", 处理资源改名)
	分发.HandleFunc("POST /fs-delete", 处理资源删除)
	分发.HandleFunc("POST /fs-upload", 处理资源上传)
	分发.HandleFunc("GET /fs-dl/", 处理资源下载)
	分发.HandleFunc("GET /poll", 处理增量)
	分发.HandleFunc("POST /会话列表", 处理会话清单)  // 左栏列表：表单提交（老板规矩，不带查询串）
	分发.HandleFunc("POST /左栏", 处理左栏)          // 左栏 v2：分类各一条查询，显示同一套（跑通后删上面那条旧路由）
	分发.HandleFunc("POST /置选中", 处理置选中)    // 左栏点一行 → 会话托管表 那一行 选中=1（其余清零）
	分发.HandleFunc("POST /select", 处理置选中) // ASCII 别名，理由同 /health
	分发.HandleFunc("POST /我的发言", 处理我的发言) // 左栏那一行的菜单：这个会话里我说过的话（状态>0）
	分发.HandleFunc("POST /派活", 处理派活)      // 给排在表前的无会话文件进程配一份会话文件（带 会话文件＝挑现成的，不带＝新建）
	分发.HandleFunc("POST /派活候选", 处理派活候选) // 派活弹窗那一页：sessions 下没被用着的档，分页回
	分发.HandleFunc("POST /assign", 处理派活)  // ASCII 别名
	// 原先的 GET /sessions 已拆：除入口页外不留 GET 门，也不留英文别名（老板 11-20）
	分发.HandleFunc("POST /主题列表", 处理主题列表)
	分发.HandleFunc("POST /主题管理", 处理主题管理) // 主题归档对话框里那五件事：新建／更名／删除／上移／下移 // 我们没有"房间"，只有主题
	// 原先的 POST /started 已拆：前端只走中文主路由 /拉起中
	分发.HandleFunc("POST /上报", 处理上报) // 插件 → 内存托管表（§3.1 写入源②）
	分发.HandleFunc("POST /report", 处理上报)
	// 逐字推送：浏览器订 /事件流，插件往 /流增量 灌 message_update 的增量（都带 ASCII 别名，理由同 /health）。
	// ★为什么不能靠把轮询调快解决：pi 写会话文件是整行 append，一条消息写完才落盘，读文件永远
	//   只能看到已完成的条目——逐字在原理上出不来，只能让 pi 进程自己把半成品推出来。
	分发.HandleFunc("GET /事件流", 处理事件流)    // 浏览器 EventSource，按会话订
	分发.HandleFunc("GET /stream", 处理事件流) // ASCII 别名
	分发.HandleFunc("POST /流增量", 处理流增量)   // 插件 → 内存环形缓冲（不查 cookie，理由同 /上报）
	分发.HandleFunc("POST /stream-push", 处理流增量)
	分发.Handle("/", 新建前端路由())

	// 先把端口独占下来，再登记 PID。反过来写的后果：第二个实例抢在失败退出前把第一个实例的
	// 服务.pid 盖掉，正在跑的那个就再也停不干净了。
	监听器, 错误 := net.Listen("tcp", 监听)
	if 错误 != nil {
		致命("HTTP 启动失败（监听 %s）：%v", 监听, 错误)
	}
	if 路径 := pid文件路径(); 路径 != "" {
		if 错误 := os.WriteFile(路径, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); 错误 != nil {
			警告f("写 服务.pid 失败：%v —— 停止.bat 会拒收自动停服（它不动没登记过的进程），只能人工停", 错误)
		} else {
			日志f("  已登记 PID %d → %s（停止.bat 的身份判据）", os.Getpid(), 路径)
		}
	}
	// 插件区的 服务器参数.txt **不在这里刷**（老板 2026-11-27 定：只有一处写——点「+」起 Pi 前）。
	// 启动就写等于服务端一起来就去探插件目录、还顺手盖了别的实例刷的地址，两台同机时一定错一台。
	// 拉起的 pi 本来就有 CHATROOM_URL 环境变量，不靠这个文件（见 会话启动.go 里 刷新插件地址）。

	服务 := &http.Server{
		Addr:    监听,
		Handler: 日志中间件(分发),
		// 不设 ReadHeaderTimeout 等于把慢速连接的攻击面敞开：一条不紧不慢地发头字的连接就能占住一个 goroutine。
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Ctrl+C 也要走正常关闭：让在飞的请求跑完，再关库——直接 os.Exit 会把 WAL 留在半截状态。
	信号 := make(chan os.Signal, 1)
	signal.Notify(信号, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-信号
		日志f("收到退出信号，最多再等在途请求 5 秒…")
		上下文, 取消 := context.WithTimeout(context.Background(), 5*time.Second)
		defer 取消()
		if 错误 := 服务.Shutdown(上下文); 错误 != nil {
			警告f("优雅关闭超时，强制收： %v", 错误)
		}
	}()

	日志f("Web 已监听 http://%s —— 浏览器打开它；除打开网页外的交互一律表单提交（方案 §0）", 监听)
	日志f("  首页 /　登录 POST /登录　退出 POST /退出　身份 GET /我　健康 GET /健康　上报 POST /上报")
	错误 = 服务.Serve(监听器)
	if 错误 != nil && 错误 != http.ErrServerClosed {
		致命("HTTP 启动失败（监听 %s）：%v", 监听, 错误)
	}
	清PID文件()
	日志f("HTTP 已停止，关闭数据库")
	if 数据库_是否已开() {
		数据库_关闭()
	}
}

// 处理健康 给运维和将来做启动脚本用：一眼看出进程活着、库开着、结构版本对不对。
func 处理健康(响应 http.ResponseWriter, 请求 *http.Request) {
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	版本 := -1
	串行执行("健康", func() error {
		if 数据库_准备("PRAGMA user_version;") == nil {
			defer 数据库_释放()
			if 数据库_下一行() {
				版本 = 数据库_取列整数(0)
			}
		}
		return nil
	})
	模式 := 数据库_当前模式()
	响应.Write([]byte(`{"状态":"ok","结构版本":` + strconv.Itoa(版本) +
		`,"库已开":` + 布尔json(数据库_是否已开()) +
		`,"journal_mode":"` + 模式 +
		`","运行秒":` + strconv.FormatInt(int64(time.Since(启动时刻).Seconds()), 10) +
		// 只给计数，不给 身份 串：事件名虽然只含 md5 摘要，也不该从不鉴权的端点上漏出去，
		// 同机进程拿到名字就能抢先建同名事件、把自己伪装成在线。完整快照要挂到需登录的路由下。
		`,"会话托管":` + strconv.Itoa(托管条目数()) +
		`,"等你审核":` + strconv.Itoa(托管等用户审核数()) +
		// 排在表最前、还没会话文件的进程数：一直涨就是有事（没人派活／插件不报档）
		`,"等派活":` + strconv.Itoa(无档条目数()) +
		// 还压着几句没递到 pi 屏幕上（滚屏是内存货，重启即清）
		`,"滚屏待递":` + strconv.Itoa(滚屏总量()) +
		// 还压着几条没递到 Pi 的改名（改名.go：递出去但 Pi 还没认账的，重启即清）
		`,"改名待递":` + strconv.Itoa(改名待投()) +
		// 还压着几条没递到的「停止处理」（停止处理.go）。正常只会是 0：挂上后下一趟心跳（≈1 秒）就取走，
		// 没人取最多活 8 秒就作废。它一直不归零就是那一行根本没进程在上报。
		`,"停止待递":` + strconv.Itoa(停止待投()) + `}`))
}

// 日志中间件 静态资源只在出错时记，否则刷一次页就三条噪音把真信息埋了。
// 高频轮询接口且返回正常就不写访问日志：/上报 是插件心跳（5 秒一趟），/存档内容 与 /会话列表
// 是页面轮询（1.2 秒一趟），一轮长回复能刷上百行，把真正要看的东西全冲掉
// （2026-11-24 老板指出「窗口一直报的都是杂音」）。
// ★只免成功行：非 2xx 一律照记——真出故障时，恰恰是这些高频接口的错误行最要命。
var 轮询口 = map[string]bool{
	"/上报": true, "/report": true, "/存档内容": true, "/会话列表": true,
	"/事件流": true, "/stream": true, "/流增量": true, "/stream-push": true,
}

func 日志中间件(下游 http.Handler) http.Handler {
	return http.HandlerFunc(func(响应 http.ResponseWriter, 请求 *http.Request) {
		是资源 := strings.HasSuffix(请求.URL.Path, ".css") || strings.HasSuffix(请求.URL.Path, ".js") ||
			strings.HasSuffix(请求.URL.Path, ".ico") || strings.HasSuffix(请求.URL.Path, ".png")
		记录 := &状态记录器{ResponseWriter: 响应, 状态: 200}
		开始 := time.Now()
		下游.ServeHTTP(记录, 请求)
		耗时 := time.Since(开始)
		if 是资源 && 记录.状态 < 400 {
			return
		}
		if 记录.状态 < 400 && 轮询口[请求.URL.Path] {
			return // 高频成功行不进日志；流增量的内容另有 处理流增量 自己那行「流增量到达」
		}
		日志f("HTTP %s %s → %d（%s，%s）", 请求.Method, 请求.URL.Path, 记录.状态, 耗时.Round(time.Millisecond), 请求.RemoteAddr)
	})
}

type 状态记录器 struct {
	http.ResponseWriter
	状态 int
}

func (r *状态记录器) WriteHeader(状态 int) {
	r.状态 = 状态
	r.ResponseWriter.WriteHeader(状态)
}

// Flush 必须透传。★这里嵌的是 http.ResponseWriter 【接口】，接口里只有 Write/WriteHeader/Header，
// 所以嵌入并不会把底层的 Flush 带上来：不显式实现，SSE 里的 响应.(http.Flusher) 断言
// 必然失败——表现是 /事件流 直接 500，而访问日志只留一行「→ 500」，什为什么都看不出来
// （2026-11-24 实测就是这个现象）。
func (r *状态记录器) Flush() {
	if 推, 有 := r.ResponseWriter.(http.Flusher); 有 {
		推.Flush()
	}
}

// Unwrap 让标准库与将来的中间件都能穿透这一层拿到原始响应器，能力断言不再被包装挡掉。
func (r *状态记录器) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func 布尔json(真 bool) string {
	if 真 {
		return "true"
	}
	return "false"
}
