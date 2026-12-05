package main

// 转储条目 —— 把真会话档经 解条目 导成 tmp\探针-条目.json，给前端渲染探针 tmp\探针-中间栏TUI.mjs 喂真数据。
//
// ★只在设了环境变量 CHATROOM_DUMP=1 时才跑，平时回归一律 skip：它读的是本机 bin\sessions 下
//   真实在写的档，不该混进「一条命令跑全绿」那批里（那批已经有一堆抢同一份 sqlite 的坑）。
// 跑法：set CHATROOM_DUMP=1 && go test -count=1 -run 转储真实条目 -v .

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func Test转储真实条目(t *testing.T) {
	if os.Getenv("CHATROOM_DUMP") != "1" {
		t.Skip("只在 CHATROOM_DUMP=1 时导条目给前端探针")
	}
	档们, 错误 := filepath.Glob(filepath.Join("..", "bin", "sessions", "*.jsonl"))
	if 错误 != nil || len(档们) == 0 {
		t.Skip("没有真会话档，跳过")
	}
	sort.Strings(档们)
	最新 := 档们[len(档们)-1]
	字节, 错误 := os.ReadFile(最新)
	if 错误 != nil {
		t.Skip("读不了：", 错误)
	}
	出 := []map[string]any{}
	for _, 行 := range strings.Split(string(字节), "\n") {
		条 := 解条目(行)
		if 条 != nil {
			出 = append(出, 条)
		}
	}
	数据, _ := json.Marshal(出)
	目标 := filepath.Join("..", "tmp", "探针-条目.json")
	if 错误 := os.WriteFile(目标, 数据, 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	t.Logf("导了 %d 条（档=%s）→ %s", len(出), filepath.Base(最新), 目标)
}
