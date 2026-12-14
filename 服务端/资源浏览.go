package main

// 资源浏览 —— 右栏「资源管理器」的只读侧：此电脑 → 盘符 → 目录树，外加把一份文件下载回本机。
//
// 【职责边界】列目录、盘符、下载全部由本进程（smart-chatroom.exe）自己完成，**与 Pi 智能体无关**：
// 不走投递、不进注入正文、不依赖插件挂线。左栏那盏「托管中」是灰的，右栏照样能用。
//
// 【与参考实现（<新版工程目录>）的三处故意不同】
//  1. 路由：参考那边是 `GET /api/v1/fs?path=…`；本项目老板 2026-11-23 定了「URL 上永远只有
//     http://IP:端口 一条，其余交互一律 POST 表单」，所以只读侧也改成 POST + 表单字段。
//     ★唯一的 GET 例外是下载，与 /附件/<号> 同一理由：`<a href>` 发不出 POST。
//  2. 大小闸：参考那边只管上传 32MB。这里按老板 2026-12-01 令立一条**全站统一的单文件上限 5G**，
//     上传、下载两头都过同一道闸，列目录再把超限的行标出来——一处定义，界面上不再自相矛盾。
//  3. 闸门调用：本项目的 作用域守卫 / 受保护目标 是包级函数（参考那边挂在 *服务 上），
//     路径表统一走 资源路径表()，不在这里另凑一份目录。
//
// 【JSON 键为什么是中文】本项目的对外 JSON 一律中文键（回JSON 那批）。参考那边用英文键是因为
// 它的前端 app.js 早就钉死了英文；这里两边一起新写，没有历史包袱。
// ★顺带记一次坑：Go 的 encoding/json 反射不到中文命名的**结构体字段**（中文不是大写字母，
// 一律当未导出），表现是接口回 200、体里一串空对象。所以下面全用 map[string]any，根本不给
// 这个坑留位置。

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

const (
	// 资源单次最多条目 一个目录列到 4000 条就停：不是为了好看，是为了不把一次点击变成
	// 几十秒的 JSON 和满屏滚不动的滚动条。
	资源单次最多条目 = 4000

	// 资源上限话 给人看的写法。报错与界面提示都读它，别各处各写各的数。
	资源上限话 = "5G"
)

// 资源单文件上限 本功能碰的单份文件最大 5G（老板 2026-12-01 定）。
// ★上传、下载两头共用这一个数，列目录再按它把超限行标出来：闸门只此一处，
//   改这一行全站跟着变，不会出现「能传上来却下不去」这种自相矛盾。
// ★写成 var 而不是 const 只为一件事：5G 没法在测试里真造一份，测试临时把它调小几十字节，
//   就能真验到「超限→删半成品→把原因报回去」这条链路。生产里没有任何一处改它。
var 资源单文件上限 int64 = 5 << 30

// 超限说明 超限类报错的统一文案。上传/下载两处共用，免得一头说 5G 另一头说 5120MB。
func 超限说明(名 string, 字节 int64) string {
	return fmt.Sprintf("%s（%s）超过单文件上限 %s", 名, 报字节(字节), 资源上限话)
}

// 资源锁定判定 给列表用的轻量版：只决定界面上那把 🔒 与灰不灰，**不决定能不能删**。
// 真动手前必须再过一遍 受保护目标（资源写操作.go 的 校验写路径 就在那儿）。
// 为什么不用 受保护目标 逐条判：那是每条目一次 EvalSymlinks，4000 条就是 4000 次系统调用，
// 打开一个目录白等十几秒。这里只跟已经规范化过的路径比字符串。
func 资源锁定判定(父目录, 名 string) bool {
	子 := strings.ToLower(filepath.Join(父目录, 名))
	根, 数据, 会话, 日志 := 资源路径表()
	switch {
	case 子 == strings.ToLower(真实路径(根)),
		子 == strings.ToLower(filepath.Join(根, 资源配置文件名)),
		子 == strings.ToLower(filepath.Join(根, 核心程序名)),
		子 == strings.ToLower(真实路径(数据)),
		子 == strings.ToLower(真实路径(会话)),
		子 == strings.ToLower(真实路径(日志)),
		子 == strings.ToLower(真实路径(filepath.Join(根, 附件目录名))):
		return true
	case 同或在下(子, 数据):
		return true
	case strings.EqualFold(名, 资源配置文件名), strings.EqualFold(名, 核心程序名):
		return true
	}
	return false
}

// 全部盘根 这台机器现在的每一个逻辑盘（`C:\`、`D:\`、U 盘…）。
//
// 为什么每问都现枚举而不缓存：老板要的正是“换一台机器也能把每个盘列出来”，插个 U 盘、
// 挂个新盘都得算数；GetLogicalDrives 就一次系统调用、几微秒，不值得为它养一份会过期的缓存。
// 枚举不出来（非 Windows、老服务会话里拿不到）就回空，由 放行的根() 退回只放开运行根。
func 全部盘根() []string {
	掩码, _, _ := 资源取逻辑驱动器.Call()
	盘 := make([]string, 0, 26)
	for 序 := 0; 序 < 26; 序++ {
		if 掩码&(1<<uint(序)) != 0 {
			盘 = append(盘, string(rune('A'+序))+`:\`)
		}
	}
	return 盘
}

// 资源禁读 连读都不让读的两块：密钥区与数据库目录。
//
// ★为什么默认放开全部盘要同时补这一道：范围一开，「能浏览」与「能拿走」只隔一个下载钮。
//   密钥区里是库密钥与 HMAC 密钥（拿到就能离线碰库、伪造登录 cookie），数据库里是所有发言正文——
//   这两样在「默认只放开运行根」的年代其实也下得走（data 就在运行根里），只是没人拿它当回事；
//   现在整盘都能浏览，不把这两块钉死就是明摆着摆到局域网里。其余（sessions、logs、tmp、attachments）
//   照常可读：存档查看、下载日志本来就是正常需求。
func 资源禁读(路径 string) error {
	_, 数据, _, _ := 资源路径表()
	switch {
	case 同或在下(路径, 密钥区目录()):
		return fmt.Errorf("密钥区里的东西不摊到界面上（那里是库密钥与身份签名密钥）：%s", 路径)
	case 同或在下(路径, 数据):
		return fmt.Errorf("%s 在数据库目录里，不摊到界面上（发言正文全在库里；要看内容走左栏的会话存档与时间线）", 路径)
	}
	return nil
}

// 资源条目JSON 一行的全部事实。名/目录/字节/改动/锁定/联接/超限 七个键，前端只认这七个。
// 超限 只是**提示**（下载钮置灰并说明为什么），真拦在 处理资源下载 与 处理资源上传 里。
func 资源条目JSON(名 string, 是目录 bool, 字节, 改动毫秒 int64, 锁定, 联接 bool) map[string]any {
	条 := map[string]any{"名": 名, "目录": 是目录, "改动": 改动毫秒, "锁定": 锁定, "联接": 联接}
	if !是目录 {
		条["字节"] = 字节
		条["超限"] = 字节 > 资源单文件上限
	}
	return 条
}

// 处理资源列目录 POST /资源列目录  表单：路径（可空＝落回运行根）
//
// 排序：目录在前、文件在后，各自按名字忽略大小写；到盘根就不再往上。
// 越界一律 403 带人话原因——只回一个 OUT_OF_SCOPE 人不知道该改哪，
// "C:\Windows 不在放行的资源根里，能进的根是…，改配置一行就行"才叫回答。
func 处理资源列目录(响应 http.ResponseWriter, 请求 *http.Request) {
	if _, 有效 := 当前用户(请求); !有效 { // 只认人、不记日志：列目录是树上一路点出来的，记了全是噪音
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	路径 := strings.TrimSpace(请求.FormValue("路径"))
	if 路径 == "" {
		// 默认落在运行根，不是 C:\：右栏第一次打开就该看见自己的家。
		路径 = exe根()
	}
	落, 错误 := 作用域守卫(路径)
	if 错误 != nil {
		回JSON(响应, http.StatusForbidden, map[string]any{"状态": "错", "原因": 错误.Error()})
		return
	}
	if 错误 := 资源禁读(落); 错误 != nil {
		回JSON(响应, http.StatusForbidden, map[string]any{"状态": "错", "原因": 错误.Error()})
		return
	}
	条目们, 错误 := os.ReadDir(落)
	if 错误 != nil {
		回JSON(响应, http.StatusForbidden, map[string]any{"状态": "错", "原因": "读不了这个目录：" + 错误.Error()})
		return
	}
	目录列表, 文件列表 := []map[string]any{}, []map[string]any{}
	截断 := false
	for _, 项 := range 条目们 {
		if len(目录列表)+len(文件列表) >= 资源单次最多条目 {
			截断 = true
			break
		}
		名 := 项.Name()
		是目录, 联接 := 项.IsDir(), 项.Type()&os.ModeSymlink != 0
		var 字节, 改动 int64
		// DirEntry.IsDir() 走 lstat：Windows 上的 junction/软链会被当成文件（bin\pi-chatroom
		// 实测就是条 junction）。所以再 Stat 一次跟着联接看真身：指向目录就归目录，界面上才展得开。
		// 能不能真进去仍由 作用域守卫 定，链到根外会 403，而 403 里已经把原因说清了。
		if 真身, 真身错误 := os.Stat(filepath.Join(落, 名)); 真身错误 == nil {
			是目录 = 真身.IsDir()
			改动 = 真身.ModTime().UnixMilli()
			字节 = 真身.Size()
		} else if 信息, 信息错误 := 项.Info(); 信息错误 == nil {
			改动 = 信息.ModTime().UnixMilli()
			字节 = 信息.Size()
		}
		行 := 资源条目JSON(名, 是目录, 字节, 改动, 资源锁定判定(落, 名), 联接)
		if 是目录 {
			目录列表 = append(目录列表, 行)
		} else {
			文件列表 = append(文件列表, 行)
		}
	}
	按名 := func(表 []map[string]any) {
		sort.Slice(表, func(i, j int) bool {
			return strings.ToLower(表[i]["名"].(string)) < strings.ToLower(表[j]["名"].(string))
		})
	}
	按名(目录列表)
	按名(文件列表)
	上级 := filepath.Dir(落)
	if 上级 == 落 {
		上级 = "" // 到盘根就不再往上
	}
	回JSON(响应, http.StatusOK, map[string]any{
		"状态": "ok", "路径": 落, "上级": 上级,
		"目录": 目录列表, "文件": 文件列表,
		"截断": 截断, "条目上限": 资源单次最多条目, "单文件上限": 资源单文件上限,
	})
}

// —— 下面这段只能问 Windows：盘符列表、类型、卷标、剩余空间。走 kernel32 直调，不引第三方包。

var (
	资源模块kernel32 = syscall.NewLazyDLL("kernel32.dll")
	资源取逻辑驱动器    = 资源模块kernel32.NewProc("GetLogicalDrives")
	资源取驱动器类型    = 资源模块kernel32.NewProc("GetDriveTypeW")
	资源取磁盘剩余空间   = 资源模块kernel32.NewProc("GetDiskFreeSpaceExW")
	资源取卷信息       = 资源模块kernel32.NewProc("GetVolumeInformationW")
)

// 驱动器类型中文 把 GetDriveType 的数字说成人话，界面上不摆数字。
func 驱动器类型中文(类型 uint32) string {
	switch 类型 {
	case 1:
		return "无法识别"
	case 2:
		return "可移动磁盘"
	case 3:
		return "本地磁盘"
	case 4:
		return "网络位置"
	case 5:
		return "光盘"
	case 6:
		return "内存卷"
	default:
		return "未知"
	}
}

// 资源卷标 取资源管理器里「OS (C:)」那个 OS。
// 只对本地/可移动/光盘/内存卷问：网络位置的 GetVolumeInformation **可能一直挂着**，
// 一棵右栏树不值得为它把整条请求钉死。
func 资源卷标(根路径 string) string {
	指针, 错误 := syscall.UTF16PtrFromString(根路径)
	if 错误 != nil {
		return ""
	}
	名 := make([]uint16, 128)
	文件系统 := make([]uint16, 64)
	var 序列号, 最长组件, 标志 uint32
	成, _, _ := 资源取卷信息.Call(
		uintptr(unsafe.Pointer(指针)),
		uintptr(unsafe.Pointer(&名[0])), uintptr(len(名)),
		uintptr(unsafe.Pointer(&序列号)),
		uintptr(unsafe.Pointer(&最长组件)),
		uintptr(unsafe.Pointer(&标志)),
		uintptr(unsafe.Pointer(&文件系统[0])), uintptr(len(文件系统)),
	)
	if 成 == 0 {
		return ""
	}
	return syscall.UTF16ToString(名)
}

// 处理资源盘符 POST /资源盘符 —— 「此电脑」那一层的子项，外加服务端才知道的钉住节点。
//
// 这块盘让不让进由 作用域守卫 真判（不在这里另定一套）：默认放开这台机器的每一个盘，
// 所以正常机器上每一行都是 放开=true、都点得开——这正是老板要的「换台机器也能把每个盘列出来」。
// 只有当 聊天室配置.txt 里 资源根= 写了值（自己收窄过）才会有 放开=false，前端据此画灰。
// ★插盘/拔盘要看见：盘符每次由服务端现问系统，前端按 ⟳ 重问一次就跟上，不必重启。
func 处理资源盘符(响应 http.ResponseWriter, 请求 *http.Request) {
	if _, 有效 := 当前用户(请求); !有效 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	掩码, _, _ := 资源取逻辑驱动器.Call()
	盘们 := make([]map[string]any, 0, 26)
	for 序 := 0; 序 < 26; 序++ {
		if 掩码&(1<<uint(序)) == 0 {
			continue
		}
		根 := string(rune('A'+序)) + `:\`
		var 类型 uint32
		指针, 错误 := syscall.UTF16PtrFromString(根)
		if 错误 == nil {
			值, _, _ := 资源取驱动器类型.Call(uintptr(unsafe.Pointer(指针)))
			类型 = uint32(值)
		}
		盘 := map[string]any{"根": 根, "种类": 驱动器类型中文(类型), "放开": 在放行范围内(根)}
		// 网络位置（4）连容量都不问：共享一断，GetDiskFreeSpaceEx 可能一直挂着。
		if 类型 != 4 {
			if 标 := 资源卷标(根); 标 != "" {
				盘["卷标"] = 标
			}
			if 错误 == nil {
				var 可用, 总量, 空闲 uint64
				成, _, _ := 资源取磁盘剩余空间.Call(
					uintptr(unsafe.Pointer(指针)),
					uintptr(unsafe.Pointer(&可用)),
					uintptr(unsafe.Pointer(&总量)),
					uintptr(unsafe.Pointer(&空闲)),
				)
				if 成 != 0 {
					盘["可用"] = int64(可用)
					盘["总量"] = int64(总量)
				}
			}
		}
		盘们 = append(盘们, 盘)
	}
	// 钉住的快捷节点由服务端给：路径只有这儿知道，让前端猜迟早猜错（拼错一个斜杠就是 403）。
	// 不存在的目录不钉——宁可少一颗，也不在树上挂一个点了就报错的死节点。
	根, _, 会话, 日志 := 资源路径表()
	附件仓库 := filepath.Join(根, 附件目录名)
	钉 := make([]map[string]string, 0, 6)
	for _, 候 := range []struct{ 路径, 名称 string }{
		{会话, "会话根"},
		{根, "运行根"},
		{filepath.Join(根, "tmp"), "临时区"},
		{日志, "日志"},
		{附件仓库, "附件仓库"},
		// ★不铉数据库目录：它现在连读都禁（资源禁读），铉上去就是一颗点了必报错的死节点——
		//   与“不存在的目录不铉”同一个道理。
	} {
		if 信息, 错误 := os.Stat(候.路径); 错误 == nil && 信息.IsDir() {
			钉 = append(钉, map[string]string{"路径": 候.路径, "名称": 候.名称})
		}
	}
	回JSON(响应, http.StatusOK, map[string]any{
		"状态": "ok", "盘符": 盘们, "放行根": 放行的根(), "钉": 钉,
		"单文件上限": 资源单文件上限,
	})
}

// —— 下载：本功能唯一的 GET。★<a href> 发不出 POST，也带不上自造请求头，理由同 /附件/<号>。

// 编下载段 / 解下载段 把一条 Windows 路径变成能安全放进 URL 最后一段的串。
//
// 为什么不用百分号编码：路径里全是 `:` 和 `\`，编码后带 %2F；而 ServeMux 匹配用的是**已解码**的
// r.URL.Path，一条带 %2F 的路径会在路径段上跟人打架。base64url 字母表里没有 / 也没有 \，
// 整条路径无论多长都只占一段，解码一次就还原，不给路径匹配留任何歧义。
func 解下载段(段 string) (string, error) {
	// 容忍前端漏掉的填充，也容忍它用的是标准字母表（-_/+ 互换一次就行）。
	段 = strings.NewReplacer("-", "+", "_", "/").Replace(段)
	数据, 错误 := base64.StdEncoding.DecodeString(段)
	if 错误 != nil {
		数据, 错误 = base64.RawStdEncoding.DecodeString(段)
		if 错误 != nil {
			return "", fmt.Errorf("路径段解不开：%v", 错误)
		}
	}
	return string(数据), nil
}

// 下载尾段 从请求里取出 base64 段。中文主路由与 ASCII 别名各挂一条前缀，这里两头都认。
func 下载尾段(请求 *http.Request) string {
	for _, 前 := range []string{"/资源下载/", "/fs-dl/"} {
		if 尾 := strings.TrimPrefix(请求.URL.Path, 前); 尾 != 请求.URL.Path {
			return 尾
		}
	}
	return ""
}

// 拼下载头 中文文件名必须走 RFC 5987 的 filename*，只给 filename="中文" 在部分浏览器上会
// 下载成一个乱码名；同时留一份 ASCII 回退名给老浏览器。
func 拼下载头(名 string) string {
	回退 := strings.Map(func(r rune) rune {
		if r < 128 && r != '"' && r != '\\' && r != ';' && r >= 32 {
			return r
		}
		return '_'
	}, 名)
	if strings.TrimSpace(回退) == "" {
		回退 = "下载文件"
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, 回退, url.QueryEscape(名))
}

// 处理资源下载 GET /资源下载/<base64url(路径)>   ASCII 别名 GET /fs-dl/<同一段>
//
// 认人只认 cookie（同源 <a> 自动带），不把令牌塞进 URL——那玩意会落进浏览器历史与访问日志。
// 下载走 http.ServeFile：它是流式的，还自带 Range（断了能续），5G 也不会把内存吃穿。
func 处理资源下载(响应 http.ResponseWriter, 请求 *http.Request) {
	用户号, 有效 := 当前用户(请求)
	if !有效 {
		http.Error(响应, "未登录", http.StatusUnauthorized)
		return
	}
	路径串, 错误 := 解下载段(下载尾段(请求))
	if 错误 != nil {
		http.Error(响应, 错误.Error(), http.StatusBadRequest)
		return
	}
	落, 错误 := 作用域守卫(路径串)
	if 错误 != nil {
		http.Error(响应, 错误.Error(), http.StatusForbidden)
		return
	}
	// ★下载侧多过一道闸：禁读（密钥区与数据库）。默认放开全部盘之后，「能浏览」与「能拿走」
	//   只隔一个下载钮，这一句就是那道隔栅。
	// ★这里**不过** 受保护目标：那张名单管的是「删了、改名了就没下次」，而下载不在盘上动任何东西；
	//   拿它拦下载，会把「把 smart-chatroom.exe 拉一份去另一台机器装」这种止常事一并拒掉。
	if 错误 := 资源禁读(落); 错误 != nil {
		http.Error(响应, 错误.Error(), http.StatusForbidden)
		return
	}
	信息, 错误 := os.Stat(落)
	if 错误 != nil {
		http.Error(响应, "文件不在了："+错误.Error(), http.StatusNotFound)
		return
	}
	if 信息.IsDir() {
		http.Error(响应, "这是个目录，打包下载还没做（先进去逐份下载）", http.StatusBadRequest)
		return
	}
	// ★5G 闸：超限的不给走这条通道。放在 Stat 之后、写头之前——此时还没吐一个字节，
	//   能老老实实回一个 413；一旦开了头就只能断流，前端看到的是一场莫名其妙的失败下载。
	if 信息.Size() > 资源单文件上限 {
		警告f("拒发超限下载：%s（%s）", 落, 报字节(信息.Size()))
		响应.Header().Set("Retry-After", "0")
		http.Error(响应, 超限说明(filepath.Base(落), 信息.Size()), http.StatusRequestEntityTooLarge)
		return
	}
	响应.Header().Set("Content-Disposition", 拼下载头(filepath.Base(落)))
	日志f("用户#%d 下载 %s（%s）", 用户号, 落, 报字节(信息.Size()))
	http.ServeFile(响应, 请求, 落)
}

// 下载URL 把一条路径拼成界面可以直接点的那条 GET。它是这条 URL 形状的唯一权威：
// 前端照同样的规则算一份（resview.js 的 编下载段），两边由 资源_test.go 钉住一致。
func 下载URL(路径 string) string {
	return "/资源下载/" + base64.RawURLEncoding.EncodeToString([]byte(路径))
}
