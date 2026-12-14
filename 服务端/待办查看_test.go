package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 待办快照的测试。行形状照 2026-12-06 解剖 bin\sessions 下真档所得，
// ★刻意带空格（`"type": "custom"`）——pi 落盘是美化过的，紧凑串反而不像它。

const 待办行1 = `{"type": "custom", "customType": "rpiv-todo-state", "data": {"action": "create", "tasks": [` +
	`{"id": 1, "subject": "定位崩溃指令", "status": "pending", "description": "长说明", "activeForm": "定位中"}, ` +
	`{"id": 2, "subject": "修复 obj 导入符号错配", "status": "in_progress", "activeForm": "修复 obj 导入符号错配"}` +
	`], "nextId": 3}, "id": "28a8e5c5", "timestamp": "2026-12-03T00:44:26.166Z"}`

func 写待办档(t *testing.T, 行集 []string) string {
	t.Helper()
	全名 := filepath.Join(测试沙盒(t), "会话.jsonl")
	内容 := strings.Join(行集, "\n") + "\n"
	if 错误 := os.WriteFile(全名, []byte(内容), 0o644); 错误 != nil {
		t.Fatalf("写测试档失败：%v", 错误)
	}
	return 全名
}

func Test解待办行认得真条目并算好计数(t *testing.T) {
	出, 命中 := 解待办行([]byte(待办行1))
	if !命中 {
		t.Fatalf("真条目被判成不认得：%s", 待办行1)
	}
	任务, _ := 出["任务"].([]map[string]any)
	if len(任务) != 2 || 出["总数"] != 2 || 出["完成数"] != 0 || 出["进行中数"] != 1 {
		t.Fatalf("计数不对：%v", 出)
	}
	if 任务[1]["状态"] != "进行中" || 任务[0]["状态"] != "待办" {
		t.Fatalf("状态词没翻成人话：%v", 任务)
	}
	if 任务[1]["进行"] != "修复 obj 导入符号错配" || 任务[1]["序号"] != 2 {
		t.Fatalf("activeForm/序号 没带上来：%v", 任务[1])
	}
	if 出["最近动作"] != "create" || 出["快照于"] != "2026-12-03T00:44:26.166Z" {
		t.Fatalf("最近动作/快照于 缺：%v", 出)
	}
	if _, 有 := 出["已丢弃"]; 有 {
		t.Fatalf("没有 deleted 却报了已丢弃：%v", 出)
	}
}

func Test解待办行剔掉tombstone并截长说明(t *testing.T) {
	长 := strings.Repeat("说", 待办说明上限+50)
	行 := `{"type": "custom", "customType": "rpiv-todo-state", "data": {"tasks": [` +
		`{"id": 1, "subject": "已完成的一条", "status": "completed"}, ` +
		`{"id": 2, "subject": "墓碑", "status": "deleted"}, ` +
		`{"id": 3, "subject": "长说明", "status": "pending", "description": "` + 长 + `"}, ` +
		`{"id": 4, "status": "pending"}` + // 标题与 activeForm 都空：摆上去是一行空白，剔掉
		`]}}`
	出, 命中 := 解待办行([]byte(行))
	if !命中 {
		t.Fatal("这条该认得")
	}
	任务, _ := 出["任务"].([]map[string]any)
	if len(任务) != 2 || 出["总数"] != 2 {
		t.Fatalf("该只剩 2 条（墓碑与空条剔掉）：%v", 出)
	}
	if 出["完成数"] != 1 || 出["已丢弃"] != 1 {
		t.Fatalf("完成/丢弃 计数不对：%v", 出)
	}
	说明, _ := 任务[1]["说明"].(string)
	if len([]rune(说明)) != 待办说明上限+1 || !strings.HasSuffix(说明, "…") {
		t.Fatalf("长说明没按 rune 截到 %d 并带省略号：%d", 待办说明上限, len([]rune(说明)))
	}
}

func Test解待办行不认得的别装认得(t *testing.T) {
	假 := []string{
		`{"type": "message", "message": {"role": "user"}}`,
		`{"type": "custom", "customType": "别的扩展", "data": {"tasks": []}}`,
		`{"type": "custom", "customType": "rpiv-todo-state", "data": "不是对象"}`,
		`{"type": "custom", "customType": "rpiv-todo-state"}`, // 没有 data
		`这行根本不是 JSON`,
	}
	for _, 行 := range 假 {
		if _, 命中 := 解待办行([]byte(行)); 命中 {
			t.Fatalf("不该认得却认得了：%s", 行)
		}
	}
	// ★关键一条：正文字面上出现这串字符（比如谁把注释贴进会话），不能当快照
	噪音 := `{"type": "message", "message": {"role": "assistant", "content": "自定义条目 rpiv-todo-state 是这么写的"}}`
	if _, 命中 := 解待办行([]byte(噪音)); 命中 {
		t.Fatal("正文里带这串字符的普通消息被误判成待办快照")
	}
}

func Test取待办快照取最后一条(t *testing.T) {
	早 := `{"type": "custom", "customType": "rpiv-todo-state", "data": {"action": "create", "tasks": [{"id": 1, "subject": "旧的一条", "status": "pending"}]}}`
	晚 := `{"type": "custom", "customType": "rpiv-todo-state", "data": {"action": "update", "tasks": [` +
		`{"id": 1, "subject": "旧的一条", "status": "completed"}, {"id": 2, "subject": "新的一条", "status": "in_progress"}]}}`
	全名 := 写待办档(t, []string{
		`{"type": "session", "version": 3, "cwd": "D:\\x"}`,
		早,
		`{"type": "message", "message": {"role": "assistant", "content": [{"type": "text", "text": "中间干了点活"}]}}`,
		晚,
	})
	出, 命中, 错误 := 取待办快照(全名)
	if 错误 != nil || !命中 {
		t.Fatalf("没读到快照：命中=%v 错误=%v", 命中, 错误)
	}
	if 出["最近动作"] != "update" || 出["完成数"] != 1 || 出["进行中数"] != 1 {
		t.Fatalf("读到的不是最后那条：%v", 出)
	}
	任务, _ := 出["任务"].([]map[string]any)
	if len(任务) != 2 || 任务[1]["标题"] != "新的一条" {
		t.Fatalf("任务表不对：%v", 任务)
	}
	if 出["扫过字节"].(int64) <= 0 {
		t.Fatalf("没报扫过多少字节：%v", 出["扫过字节"])
	}
}

func Test取待办快照跨块边界与无待办(t *testing.T) {
	// ① 一份从没动过 todo 的档：不是错，命中=false
	全名 := 写待办档(t, []string{
		`{"type": "session", "version": 3, "cwd": "D:\\x"}`,
		`{"type": "message", "message": {"role": "user", "content": "随便聊聊"}}`,
	})
	if _, 命中, 错误 := 取待办快照(全名); 命中 || 错误 != nil {
		t.Fatalf("没有待办就该 命中=false：命中=%v 错误=%v", 命中, 错误)
	}

	// ② 快照那条正压在块边界上（超长行把 4 MB 块尺的边界顶到它肚子里）：反向拼接别丢行。
	//    造法：最后一行长度刻意超过 存档块大小 的一半以上，前面塞一条更旧的快照，读到的必须是新的那条。
	胖 := strings.Repeat("胖", 2_000_000) // 一行约 6 MB（rune 3 字节），比一块还大
	旧 := `{"type": "custom", "customType": "rpiv-todo-state", "data": {"action": "create", "tasks": [{"id": 1, "subject": "旧的", "status": "pending"}]}}`
	新 := fmt.Sprintf(`{"type": "custom", "customType": "rpiv-todo-state", "data": {"action": "update", "备注": "%s", "tasks": [{"id": 1, "subject": "新的", "status": "completed"}]}}`, 胖)
	全名 = 写待办档(t, []string{旧, 新})
	出, 命中, 错误 := 取待办快照(全名)
	if 错误 != nil || !命中 {
		t.Fatalf("跨块没读到快照：命中=%v 错误=%v", 命中, 错误)
	}
	if 出["最近动作"] != "update" || 出["完成数"] != 1 {
		t.Fatalf("读到的是旧快照（残留拼接漏了）：%v", 出)
	}
}
