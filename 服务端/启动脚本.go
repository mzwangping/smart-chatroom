// 启动脚本 —— 运行根下的 <exe>\启动Pi.bat 由服务端自己生成，不再靠人手摆一份。
//
// 为什么改成生成（老板 2026-11-25 定）：以前 启动脚本() 只认「运行根下已经有这个 bat」，
// 没有就退回直连 pi.cmd —— 部署时漏拷，界面只是少一个自定义标题，谁也不会想到它跟「会话起不来」
// 有什么关系。现在点「+」这条路自己把它写出来，缺件这件事就地消失。
//
// 内容照老板钦定的三行，一个字不动：
//
//	@echo off
//	set "PI_CODING_AGENT_SESSION_DIR=%~dp0sessions"
//	start cmd /c pi.cmd
//
// 三行各管一件事：
//   ① 关回显，别把每条命令再打一遍；
//   ② 把 pi 的会话目录钉在 <exe>\sessions —— 与配置项 会话目录=sessions 同一个位置，
//      这样我们钉的占位存档与 pi 自己找档的目录必然重合（PI_CODING_AGENT_SESSION_DIR
//      是 pi 官方环境变量，见 pi 的 docs/environment-variables.md，优先级低于 --session-dir）；
//   ③ 起 pi。pi 后面零参数（老板 2026-11-21 定版），插件由 pi 自己的扩展目录加载。
//
// ★地址为什么不写在这个 bat 里：以前它要现算 CHATROOM_URL 再 set，绕开 bat 手工敲 pi 就没了这一级。
//   现在地址交给插件区那份 服务器参数.txt（见 插件地址.go），bat 退成纯粹的「起 pi」三行，
//   服务端起的 pi 另有环境变量 CHATROOM_URL 压在上面，两边都不必再改这个文件。
//
// 编码按《编译环境说明》：.bat 一律 GBK+CRLF 无 BOM，且不写 chcp 936。这份内容全 ASCII，
// GBK 与 UTF-8 字节相同，所以只钉死两件事——CRLF 换行、开头不放 BOM。
package main

import (
	"os"
	"path/filepath"
	"strings"
)

// 启动脚本文件名 与 会话启动.go 里 启动脚本() 拼的那个名字同源，改名等于两头断线。
const 启动脚本文件名 = "启动Pi.bat"

// 启动脚本内容 是老板 2026-11-28 定版的三行，就是这个，不要多了。
// 逐字节定稿：CRLF、无 BOM、行尾无空格、末尾留一个换行。
//
// ★别再往里加东西：11-27 为查「窗口落回 conhost 后 pi 秒退」往里塞过 wt.exe 分支，凑成九行
// （where wt.exe → start wt.exe cmd /c pi.cmd → :plain 退路 + :done 标签），实测没解决问题，
// 老板 11-28 定版撤掉，回到这三行。要改起会话的逻辑改代码，别拿这个文件当配置改。
// bat 写法按《编译环境说明》与项目硬规矩：全 ASCII、不开 if 括号块（带括号路径会炸）、不写 chcp。
const 启动脚本内容 = "@echo off\r\n" +
	"set \"PI_CODING_AGENT_SESSION_DIR=%~dp0sessions\"\r\n" +
	"start cmd /c pi.cmd\r\n"

// 生成启动脚本 把那份三行落到运行根，返回落盘路径。只在内容不一致时才写：
// 起一次会话写一次会白白把文件时间戳抖一遍，而且 cmd 正在读它的时候改名纯属自找麻烦。
// 已存在但内容不同（被人手改过、或上一版生成的）一律以服务端这份为准盖掉——文件由服务端独占，
// 与 服务器参数.txt 同一个规矩：手改的东西下次就没了，要改逻辑改代码。
func 生成启动脚本(运行根 string) (string, error) {
	if strings.TrimSpace(运行根) == "" {
		return "", os.ErrInvalid
	}
	路径 := filepath.Join(运行根, 启动脚本文件名)
	旧, 错误 := os.ReadFile(路径)
	if 错误 == nil && string(旧) == 启动脚本内容 {
		return 路径, nil // 已经对了：不动它，日志也不刷
	}
	存在 := 错误 == nil
	if 错误 := 原子写文件(路径, []byte(启动脚本内容), 0o755); 错误 != nil {
		return 路径, 错误
	}
	if 存在 {
		日志f("  %s 与内置版不一致，已按内置三行重写：%s", 启动脚本文件名, 路径)
	} else {
		日志f("  已生成 %s：%s（会话目录 %s）", 启动脚本文件名, 路径, filepath.Join(运行根, "sessions"))
	}
	return 路径, nil
}
