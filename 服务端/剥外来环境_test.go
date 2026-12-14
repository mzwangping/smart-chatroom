package main

// 「＋ 启动智能体」这条不注入任何通道变量，插件对服务端的唯一认知来源是 服务器参数.txt。
// 但只要服务端进程自己是从某个 pi 会话派生出来的（开发时极常见：在 Pi 会话里跑脚本起开发服），
// 它身上就带着上一家的 CHATROOM_URL 等值，全量继承下去就把那本文件盖掉了。
// 实测 2026-12-13 13:33：文件写 127.0.0.1:38411，「＋」起的 pi 注册到 127.0.0.1:38410（生产），
// 开发服 30 秒超时关窗，人只看到「进程起了但永远不在线」。这条测试就是钉住那个回归。

import (
	"strings"
	"testing"
)

func Test剥外来环境只剥自家通道其余原样(t *testing.T) {
	脏 := []string{
		"PATH=C:\\Windows",
		"CHATROOM_URL=http://127.0.0.1:38410",
		"CHATROOM_URL_LOCK=http://127.0.0.1:38410",
		"CHATROOM_URL_LOCK_PID=17160",
		"CHATROOM_SESSION_FILE=<正式服部署目录>\\sessions\\a.jsonl",
		"CHATROOM_ONLINE_DIR=<正式服部署目录>\\tmp\\在线锁",
		"CHATROOM_TITLE=会话 智能聊天室修改功能",
		"CHATROOM_PI_ID_SEED=62f6e42cbe6ef342",
		"PI_CODING_AGENT_SESSION_DIR=<正式服部署目录>\\sessions",
		"PI_CODING_AGENT_DIR=C:\\Users\\x\\.pi\\agent",
		"COMPUTERNAME=PC",
		"=只有等号没名字",
		"没有等号的一行",
	}
	净 := 剥外来环境(脏)

	留 := map[string]bool{}
	for _, 条 := range 净 {
		if 号 := strings.Index(条, "="); 号 > 0 {
			留[条[:号]] = true
		} else {
			留[条] = true // 畸形行照原样带着，别在这儿自作主张丢东西
		}
	}
	for _, 名 := range []string{"CHATROOM_URL", "CHATROOM_URL_LOCK", "CHATROOM_URL_LOCK_PID",
		"CHATROOM_SESSION_FILE", "CHATROOM_ONLINE_DIR", "CHATROOM_TITLE", "CHATROOM_PI_ID_SEED",
		"PI_CODING_AGENT_SESSION_DIR"} {
		if 留[名] {
			t.Errorf("%s 没剥掉：「＋」起的 pi 会把它当成服务端地址/会话档，直接盖过 服务器参数.txt", 名)
		}
	}
	for _, 名 := range []string{"PATH", "PI_CODING_AGENT_DIR", "COMPUTERNAME"} {
		if !留[名] {
			t.Errorf("%s 被误剥：pi 找不到自己的配置根，插件看着像没装", 名)
		}
	}
	if !留["=只有等号没名字"] || !留["没有等号的一行"] {
		t.Errorf("畸形行被吞了：剥环境不该顺手改别的内容")
	}
	// 顺序也要在：Windows 上同名后写的赢，打乱顺序等于改变覆盖关系。
	序 := []string{}
	for _, 条 := range 净 {
		序 = append(序, 条)
	}
	期望 := []string{"PATH=C:\\Windows", "PI_CODING_AGENT_DIR=C:\\Users\\x\\.pi\\agent",
		"COMPUTERNAME=PC", "=只有等号没名字", "没有等号的一行"}
	if strings.Join(序, "\x00") != strings.Join(期望, "\x00") {
		t.Errorf("顺序或内容变了：\n得到 %v\n期望 %v", 序, 期望)
	}
}

func Test托管会话那条仍显式注入(t *testing.T) {
	// 反向钉住：托管会话 该注入的照样得在，别把这条也一起剥没了。
	得 := 起会话环境变量(起会话参数{
		服务地址: "http://127.0.0.1:38411", 会话文件全名: `<旧工程目录>\sessions\a.jsonl`,
		会话目录: `<旧工程目录>\sessions`, 标题: "智能体", 工程根: `<旧工程目录>`,
	})
	有 := strings.Join(得, "\n")
	for _, 名 := range []string{"CHATROOM_URL=http://127.0.0.1:38411", "CHATROOM_SESSION_FILE=",
		"PI_CODING_AGENT_SESSION_DIR=", "CHATROOM_ONLINE_DIR="} {
		if !strings.Contains(有, 名) {
			t.Errorf("托管会话少了 %s：会话档会落错运行根，界面在线但存档打不开", 名)
		}
	}
}
