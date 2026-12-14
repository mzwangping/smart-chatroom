package main

import (
	"os"
	"path/filepath"
	"testing"
)

// 手工探针：拿运行区里那几份真档跑一遍 取待办快照。
// 正式跑不会带上它（没设 PROBE_SESS 就地 skip，不占时间）；要查「pi 又改了存档格式」时：
//   cd 服务端 && PROBE_SESS=..\bin\sessions go test -run 真档 -v -count=1 .
// ★-run 给「真档」就给「真档」：测试名是 Test真档里读出待办，写「真档待办」子串匹不上，
//   只会得到一句「no tests to run」骗你「过了」。（踩过，所以把这句写在这儿。）
func Test真档里读出待办(t *testing.T) {
	目录 := os.Getenv("PROBE_SESS")
	if 目录 == "" {
		t.Skip("没设 PROBE_SESS，跳过真档探针")
	}
	文件集, 错误 := filepath.Glob(filepath.Join(目录, "*.jsonl"))
	if 错误 != nil || len(文件集) == 0 {
		t.Fatalf("没找到真档：%s", 目录)
	}
	for _, 全名 := range 文件集 {
		出, 命中, 错误 := 取待办快照(全名)
		if 错误 != nil {
			t.Errorf("%s 读失败：%v", filepath.Base(全名), 错误)
			continue
		}
		信息 := filepath.Base(全名)
		if !命中 {
			t.Logf("%s → 这份档里没有待办", 信息)
			continue
		}
		任务, _ := 出["任务"].([]map[string]any)
		t.Logf("%s → %v/%v（进行中 %v，最近动作 %v，快照于 %v，扫过 %v 字节）",
			信息, 出["完成数"], 出["总数"], 出["进行中数"], 出["最近动作"], 出["快照于"], 出["扫过字节"])
		for _, 项 := range 任务 {
			t.Logf("    #%v [%v] %v / 进行=%v 说明长=%v", 项["序号"], 项["状态"], 项["标题"], 项["进行"], len([]rune(取串(项["说明"]))))
		}
	}
}
