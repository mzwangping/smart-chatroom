package main

import (
	"testing"
	"time"
)

// Test值得报不刷屏 钉住 2026-12-07 那条日志清理：探针只在**状态变化**时开口，没变最多 30 秒说一句。
// 起因是满屏的「流增量到达」把一个长回复的每一拍都记一行，真异常反倒被埋掉了。
// ★这里的 状态 故意不含文本长度：日志里那个「文本长=364」每拍都在变，要是把它当状态传进来，闸门等于没装。
func Test值得报不刷屏(t *testing.T) {
	现在 := time.Now()
	键 := "流增量/测试身份"

	if !值得报(键, "growth", 现在) {
		t.Fatal("头一回就该开口：不然「插件到底有没有发过来」彻底看不见")
	}
	if 值得报(键, "growth", 现在.Add(time.Second)) {
		t.Error("状态没变、30 秒之内不该再报")
	}
	if 值得报(键, "growth", 现在.Add(29*time.Second)) {
		t.Error("差一秒到 30 秒，也还不该报")
	}
	if !值得报(键, "growth", 现在.Add(31*time.Second)) {
		t.Error("超过 30 秒了，该再说一句「还在活着」")
	}

	// 状态一变要立刻说，不能等满 30 秒——kind 从 growth 变成别的，正是要看的那一刻
	if !值得报(键, "tool", 现在.Add(32*time.Second)) {
		t.Error("状态变了必须立刻开口")
	}
	if 值得报(键, "tool", 现在.Add(33*time.Second)) {
		t.Error("新状态同样要进 30 秒静默")
	}

	// 另一路（另一个身份）不该被这一路的账挡住
	另一 := "流增量/另一个身份"
	if !值得报(另一, "growth", 现在.Add(33*time.Second)) {
		t.Error("换个身份就当新账，不该被前一个身份的静默期挡住")
	}
}
