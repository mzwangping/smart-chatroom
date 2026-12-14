// 配置 —— bin\聊天室配置.txt，key=value 每行一条，UTF-8 无 BOM。
// 本文件只放"怎么跑"的参数；密钥一律在密钥区（方案 §2.2），这里不许出现密钥。
package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 配置文件名 固定待在运行根（＝exe 所在的 bin\），与 exe 同生共死：正式版只拷 bin\，
// 配置跟着走才不会出现「exe 到了、配置没到」。首次启动没有它时程序自己生成一份（见 自举.go）。
const 配置文件名 = "聊天室配置.txt"

type 配置 struct {
	值  map[string]string
	路径 string
}

// 缺省值 与方案 §0／§12 对齐；配置文件里写了就以文件为准。
var 配置缺省 = map[string]string{
	"监听":    "127.0.0.1:38411", // 开发／测试 38411，正式 38410（老板 2026-11-28 定：测试端口回到 38411）
	"密钥区":   "", // 留空＝运行时推导：<运行根>\..\聊天室密钥区（见 推导密钥区默认）
	"数据库":   `data\smart-chatroom.db`, // 相对 exe 根
	"加密":    "false",                  // ★开发期先不加密，方便直接拿 DB 工具看库；转加密走 sqlite3_rekey（本 dll 已导出该符号）
	"首个用户名": "admin",
	"首个昵称":  "admin",
	"窗口模式":  "visible",
	"会话目录":  "sessions",     // 相对运行根（＝exe 所在的 bin\）；服务端在这里钉会话存档
	"插件目录":  "pi-ChatAgent", // ★必须在运行根内（写 ..\ 会被 取会话锚点 拒掉）。
	//   ★2026-11-21 定版后这一项**不参与拉起**：pi-ChatAgent 装在 pi 自己的扩展目录
	//   （%USERPROFILE%\.pi\agent\extensions\pi-ChatAgent），pi 一起来就加载它并上报；
	//   部署.bat 也只往「运行根\客户端\Pi\pi-ChatAgent」放实体。此处只用来填
	//   会话锚点.插件入口 这个历史字段和日志文案，算不出来也不拦起会话（见 起会话.go）。
	"Pi程序":  "", // 空＝从 PATH 找 pi.cmd；否则写绝对路径
	"Pi插件区": "", // 空＝自动摸 pi 的插件目录（PI_CODING_AGENT_DIR → USERPROFILE\.pi\agent → 扫 系统盘\Users\*）。
	//   ★pi 不由本程序安装，默认装与指定装都可能；配置根搬盘、或者机器上有好几份 .pi 时，在这里钉死。
	//   见 插件地址.go 的 候选插件区：钉的值排第一根藤。
	"默认模型": "", // 空＝不带 --model
	"允许明文": "true",
	"机器名":  "", // 空＝随机生成一个；机房里建议写（如 machine01），日志一眼认出哪台。清洗规则见 机器标识.go

	// 待办督工：智能体空闲满这么多秒、而它的待办事务还没清，就自动催它一句。0＝关掉（逻辑见 待办督工.go）。
	// ★空行隔开：gofmt 把相邻的 map 项当同一对齐块，挤进去会把上面那一堆的列全重排。
	"待办督工空闲秒": "180",
	"死等停止毫秒":  "180",
}

// 读配置 只认 key=value，# 或 ; 开头是注释。读不到文件不报错——首次启动本来就没有配置文件，
// 但会返回一条警告，免得"配置明明改了却不生效"这种事查半天。
func 读配置(exe根 string) (*配置, []string) {
	路径 := filepath.Join(exe根, 配置文件名)
	项 := map[string]string{}
	for 键, 值 := range 配置缺省 {
		项[键] = 值
	}
	警告 := []string{}
	文件, 错误 := os.Open(路径)
	if 错误 != nil {
		警告 = append(警告, "没读到配置文件（用内置缺省值）："+路径+"——正常启动会自动生成一份；--自检／--核对 是只读模式，按契约不落盘")
		return &配置{值: 项, 路径: 路径}, 警告
	}
	defer 文件.Close()
	扫描 := bufio.NewScanner(文件)
	扫描.Buffer(make([]byte, 64*1024), 1024*1024)
	for 扫描.Scan() {
		行 := strings.TrimSpace(扫描.Text())
		if 行 == "" || strings.HasPrefix(行, "#") || strings.HasPrefix(行, ";") {
			continue
		}
		对 := strings.SplitN(行, "=", 2)
		if len(对) != 2 {
			continue
		}
		项[strings.TrimSpace(对[0])] = strings.TrimSpace(对[1])
	}
	return &配置{值: 项, 路径: 路径}, 警告
}

func (c *配置) 取(键 string) string { return c.值[键] }

func (c *配置) 取布尔(键 string, 缺省 bool) bool {
	v := strings.ToLower(c.值[键])
	if v == "" {
		return 缺省
	}
	return v == "true" || v == "1" || v == "yes" || v == "是"
}

func (c *配置) 取整数(键 string, 缺省 int64) int64 {
	if n, 错误 := strconv.ParseInt(strings.TrimSpace(c.值[键]), 10, 64); 错误 == nil {
		return n
	}
	return 缺省
}
