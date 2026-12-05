package main

// 作用域守卫 —— 服务端碰盘上文件时的统一路径闸门。
//
// 【职责边界】凡是路径来自外部（请求参数、库里的存档路径、配置）的读写，进来第一件事就是
// 过这里。能进哪些根、哪些东西不许动，全由这个文件里的判定决定，前端说什么都不算。
//
// 现在走这道闸的有：右栏资源管理器（资源浏览.go／资源写操作.go）、删会话存档文件
// （会话治理.go）、读 Pi 会话存档（作用域守卫只读 → 存档查看.go）。
// 默认放开这台机器的每一个盘（老板 2026-12-01 定，换机器不用改配置）；配置那行写了值＝收窄。
// 放开范围之外还有两条不随配置动的硬线：盘根不许删改名移动、密钥区与数据库目录连读都不给。
//
// 路径来源：运行根走 exe根()，会话/日志目录走 取会话锚点()，数据库目录从配置键「数据库」
// 反推，见 资源路径表()。
//
// 判定本体（真实路径 / 同或在下 / 受保护目标）里的每一条都是被真打过之后收敛下来的形状：
// `..`、大小写、`\/` 混写、软链绕行这类套路都得挡住，减条目之前先想清楚拿什么补。

import (
	"fmt"
	"path/filepath"
	"strings"
)

// 资源配置文件名 保护名单里要点名的那个配置文件。
const 资源配置文件名 = "聊天室配置.txt"

// 核心程序名 同上：删了/改名它就没有下次启动。
const 核心程序名 = "smart-chatroom.exe"

// 资源路径表 把闸门要用的四个目录凑齐。
//
// ★运行配置 在服务端启动完成前是 nil（起会话.go 也判它），这里不判就会在极早期请求上 panic，
//
//	而 panic 从 http handler 里冒出来等于把这条连接直接掐了，界面上只表现为"点了没反应"。
func 资源路径表() (根, 数据, 会话, 日志 string) {
	根 = exe根()
	数据 = 根
	if 运行配置 != nil {
		if 库 := strings.TrimSpace(运行配置.取("数据库")); 库 != "" {
			// 配置里是 `数据库=data\smart-chatroom.db` → 数据目录取它的目录部分（bin\data）。
			数据 = filepath.Join(根, filepath.Dir(库))
		}
	}
	会话, 日志 = filepath.Join(根, "sessions"), filepath.Join(根, "logs")
	if 锚, 错误 := 取会话锚点(); 错误 == nil {
		if strings.TrimSpace(锚.会话目录) != "" {
			会话 = 锚.会话目录
		}
		if strings.TrimSpace(锚.日志目录) != "" {
			日志 = 锚.日志目录
		}
	}
	return
}

// 真实路径 先取绝对路径，再解掉符号链接/junction。
// 解不开就退回原值：解析失败不该拦住正常路径，但下面的判定用的就是这个返回值，
// 所以"解析不出来的可疑东西"照样会被范围检查挡在外面。
func 真实路径(路径 string) string {
	绝对, 错误 := filepath.Abs(filepath.Clean(路径))
	if 错误 != nil {
		return filepath.Clean(路径)
	}
	if 解开的, 错误 := filepath.EvalSymlinks(绝对); 错误 == nil {
		return 解开的
	}
	return 绝对
}

// 同或在下 判定 路径 是否就是 根、或在 根 之下。两边都按真实路径比，
// 免得 `..`、大小写、`\/` 混写、软链绕行这类老套路糊过去。
func 同或在下(路径, 根 string) bool {
	路径, 根 = 真实路径(路径), 真实路径(根)
	相对, 错误 := filepath.Rel(根, 路径)
	if 错误 != nil {
		return false
	}
	相对 = filepath.ToSlash(相对)
	return 相对 == "." || (相对 != ".." && !strings.HasPrefix(相对, "../"))
}

// 放行的根 服务端认定可以碰的范围。
//
// ★留空（默认）＝放开这台机器上**每一个逻辑盘**（老板 2026-12-01 定）：右栏要的就是打开就看见
//   「此电脑 → 每个盘 → 里面的东西」，而且换一台机器自动跟着变——盘符本来就是现问系统要的，
//   不该每台机器都去手改一行配置，那叫埋坑不叫配置。
//   放开不等于没边：盘根本身、密钥区、数据库目录这三样另有一层（见 受保护目标 与 资源禁读），
//   换机器不用改的就是这三条硬线。
// ★写了值＝**完全替代**而不是追加：想收窄（比如只放开 D:\，或者只放开运行根）就写那几行，
//   这条口子留着——公网／别人机器上跑的时候，一句 资源根= 就能把范围收回去。
func 放行的根() []string {
	根, _, _, _ := 资源路径表()
	if 运行配置 != nil {
		串 := strings.TrimSpace(运行配置.取("资源根"))
		if 串 != "" {
			出 := []string{}
			for _, 项 := range strings.Split(串, ",") {
				if 项 = strings.TrimSpace(项); 项 != "" {
					出 = append(出, 项)
				}
			}
			if len(出) > 0 {
				return 出
			}
		}
	}
	if 盘 := 全部盘根(); len(盘) > 0 {
		return 盘
	}
	// 盘符一个都没枚举出来（极早期、或服务会话里拿不到逻辑驱动器）：退回只放开运行根，
	// 宁可界面少看见东西，也不把路径闸门整个放成“什么都行”。
	return []string{根}
}

// 缩略根清单 把放行根写进报错文案。默认放开全部盘时能有一串 C:\ D:\ E:\ …，
// 全塞进一句报错里人就看不见重点了——报前六个加个总数就够定位。
func 缩略根清单(根 []string) string {
	const 露 = 6
	if len(根) <= 露 {
		return strings.Join(根, "、")
	}
	return strings.Join(根[:露], "、") + fmt.Sprintf(" …（共 %d 个）", len(根))
}

// 作用域守卫 把外部给来的路径收进放行的根内，返回规范化后的绝对路径。
// 空路径直接拒——"没给路径"和"根目录"是两回事，不能当成一回事。
func 作用域守卫(路径 string) (string, error) {
	路径 = strings.TrimSpace(路径)
	if 路径 == "" {
		return "", fmt.Errorf("没给路径")
	}
	落 := 真实路径(路径)
	for _, 根 := range 放行的根() {
		if 同或在下(落, 根) {
			return 落, nil
		}
	}
	return "", fmt.Errorf("%s 不在放行的资源根里。能进的根：%s；配置里 资源根= 那行**写了值就是完全替代**，"+
		"想放开整台机器的盘就把它清空（在 %s 里），改完重启",
		落, 缩略根清单(放行的根()), 资源配置文件名)
}

// 在放行范围内 给只读接口用的轻量判定（不返回路径，只答在不在）。
func 在放行范围内(路径 string) bool {
	_, 错误 := 作用域守卫(路径)
	return 错误 == nil
}

// 密钥区目录 闸门要点名的第三个地方：库密钥与 HMAC 密钥躺在里面，读到它就等于拿到全站身份。
// 优先问已引导好的 当前密钥区（配置里 密钥区= 留空时它用的是内置缺省，光读配置猜不出来）。
func 密钥区目录() string {
	if 当前密钥区 != nil && strings.TrimSpace(当前密钥区.路径) != "" {
		return 当前密钥区.路径
	}
	if 运行配置 != nil {
		if 串 := strings.TrimSpace(运行配置.取("密钥区")); 串 != "" {
			if 绝对, 错误 := filepath.Abs(串); 错误 == nil {
				return 绝对
			}
		}
	}
	return filepath.Join(filepath.Dir(exe根()), 密钥区默认目录名)
}

// 是盘根 C:\ 这种一级的根：filepath.Dir 回到自己就是盘根（以及 \\ 这类奇异值）。
func 是盘根(路径 string) bool {
	净 := filepath.Clean(路径)
	return filepath.Dir(净) == 净
}

// 受保护目标 挡住"删掉、移走、改名就没下次"的东西。
// 逐条给人话理由：报错是要给人读的，不是给日志吞的。
func 受保护目标(路径 string) error {
	根, 数据, 会话, 日志 := 资源路径表()
	落 := strings.ToLower(真实路径(路径))
	低根 := strings.ToLower(真实路径(根))
	名 := filepath.Base(落)
	配 := strings.ToLower(filepath.Join(根, 资源配置文件名))
	程 := strings.ToLower(filepath.Join(根, 核心程序名))
	switch {
	case 是盘根(路径):
		// ★放开全部盘以后必须补的一条：RemoveAll("D:\") 会把一整块盘端掉。
		//   拦在 受保护目标 这一处，删除／改名／上传落点三条路同时受益，不用各拦一遍。
		return fmt.Errorf("%s 是整块盘的盘根，程序不删也不移（要清盘自己到系统里清）", strings.ToUpper(filepath.Clean(路径)))
	case 同或在下(落, 密钥区目录()):
		// 库密钥与 HMAC 密钥在这儿：删了没下次启动，读走等于把全站身份送出去。读写一起禁（见 资源禁读）。
		return fmt.Errorf("密钥区里的东西程序一概不碰（那里是库密钥与身份签名密钥）")
	case 落 == 低根:
		return fmt.Errorf("这是核心所在的运行根本身，不能删也不能移")
	case 落 == 程:
		return fmt.Errorf("那是核心自己，删了就没有下次启动了")
	case 落 == 配:
		return fmt.Errorf("%s 请手工改，程序不碰它", 资源配置文件名)
	case 落 == strings.ToLower(真实路径(数据)):
		return fmt.Errorf("%s 里是数据库本体（主题、发言、投递全在），程序不碰它；要清库请停服后手工处理", filepath.Base(落))
	case 落 == strings.ToLower(真实路径(会话)):
		return fmt.Errorf("这是会话根本身，程序不整目录删/移")
	case 落 == strings.ToLower(真实路径(日志)):
		return fmt.Errorf("日志目录正在被本进程写，程序不整目录删/移")
	case 落 == strings.ToLower(真实路径(filepath.Join(根, "attachments"))):
		return fmt.Errorf("这是附件仓库本身；要清附件请走显式清理，默认还是干跑")
	case strings.EqualFold(名, 核心程序名):
		return fmt.Errorf("那是核心程序自己，改名等于让它下次起不来")
	case 同或在下(落, 数据):
		// 数据目录里的东西一律不许动：WAL/SHM 与主库是配套的，单删一个就等于毁库；
		// 也不给".txt 之类好读"开口子——目录整体就是禁区，规则越短越好推演。
		return fmt.Errorf("%s 在数据库目录里，程序不碰它（要清库请停服后手工处理）", 名)
	case strings.EqualFold(名, 资源配置文件名):
		return fmt.Errorf("%s 请手工改，程序不碰它", 资源配置文件名)
	}
	return nil
}
