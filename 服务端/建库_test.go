package main

import (
	"strings"
	"testing"
)

// Test目录树用户ID列两处形状一致 目录树.用户ID 的形状在【建表语句】和【补列定义】里各写了一遍。
// 漂开就是隐形坑：新库按建表建成一种、老库按补列补成另一种，同一条 SQL 两边结果不同（NULL 收不收）。
// 2026-11-27 实测：运行库里是老板手工加的 `用户ID Integer Default 0`（可空），源码照它对齐。
func Test目录树用户ID列两处形状一致(t *testing.T) {
	期望 := "用户ID Integer Default 0"
	建表 := ""
	for _, 句 := range 建表语句 {
		if strings.Contains(句, "CREATE TABLE IF NOT EXISTS 目录树") {
			建表 = 句
		}
	}
	if 建表 == "" {
		t.Fatal("建表语句里找不到 目录树，测试得跟着改")
	}
	归一 := strings.Join(strings.Fields(建表), " ") // 压掉缩进换行，只比字面
	if !strings.Contains(归一, 期望) {
		t.Fatalf("建表语句里的 用户ID 不是期望形状。\n期望含：%s\n实际：%s", 期望, 归一)
	}
	补的 := ""
	for _, 项 := range 补列定义 {
		if 项.表 == "目录树" && 项.列 == "用户ID" {
			补的 = 项.定义
		}
	}
	if 补的 == "" {
		t.Fatal("补列定义 里没有 目录树.用户ID —— 老库会被 检查表齐全 拦住拒启")
	}
	if 补的 != "Integer Default 0" {
		t.Fatalf("补列 的形状与建表漂开了：建表是「%s」，补列是「%s」", 期望, 补的)
	}
	在列里 := false
	for _, 列 := range 表必要列["目录树"] {
		if 列 == "用户ID" {
			在列里 = true
		}
	}
	if !在列里 {
		t.Fatal("表必要列 目录树 里没有 用户ID，缺列的库自检拦不住")
	}
}
