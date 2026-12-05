package main

import (
	"strings"
	"testing"
)

// Test起会话环境变量 钉的是服务端与插件之间**唯一**的配置通道：pi 命令行是零参数定版（§4.1），
// 起会话全靠这几枚变量，少任何一个名字都只会以「某个功能静默失灵」的形式暴露。
//
// PI_CODING_AGENT_SESSION_DIR 是 2026-11-28 补上的那条：漏它最阴——会话照样起得来、界面照样
// 显示在线，只是档悄悄落回 ~/.pi/agent/sessions/--<cwd>--/ 那个桶里，我们钉在运行根下的那份
// 永远 0 字节，于是「存档打不开」「派活挑不到真档」全都冒出来，而现场看着一切正常。
func Test起会话环境变量(t *testing.T) {
	出 := 起会话环境变量(起会话参数{
		服务地址:   "http://127.0.0.1:38411",
		会话文件全名: `D:\运行根\sessions\甲.jsonl`,
		会话目录:   `D:\运行根\sessions`,
		标题:      "会话甲",
		工程根:     `D:\运行根`,
	})
	拼 := strings.Join(出, "\n")

	for _, 名 := range []string{
		"CHATROOM_URL=", "CHATROOM_SESSION_FILE=", "CHATROOM_TITLE=",
		"CHATROOM_ONLINE_DIR=", "PI_CODING_AGENT_SESSION_DIR=",
	} {
		if !strings.Contains(拼, 名) {
			t.Errorf("少交了一枚 %s：\n%s", 名, 拼)
		}
	}
	// ★会话根必须原样是锚点给的那条绝对路径。给相对路径等于白给：pi 会按**它自己的** cwd
	//   去解释它（而它的 cwd 是 命令.Dir，与配置里那个相对值的基准不是同一回事）。
	if !strings.Contains(拼, `PI_CODING_AGENT_SESSION_DIR=D:\运行根\sessions`) {
		t.Errorf("会话根没按锚点原样交出（必须是绝对路径）：\n%s", 拼)
	}
	// 零参数定版：环境这一串里不该长出命令行参数的影子（那两个字段名带 -- 是注释不是值）
	for _, 条 := range 出 {
		if strings.HasPrefix(条, "--") || strings.Contains(条, "=--") {
			t.Errorf("环境变量里混进了命令行参数：%s", 条)
		}
	}
}
