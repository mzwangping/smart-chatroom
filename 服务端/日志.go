// 日志与通用小工具（方案 §11：日志必须能回答"什么时候、哪个通道、改成什么"）。
// 本文件先给最小可用版：控制台 + 追加写文件，轮转与保留上限在运维阶段补。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var 日志文件 *os.File

// 日志初始化 打开 logs\启动日期.log。打不开不阻断启动——日志丢了要骂，但不该因此开不了站。
func 日志初始化(日志目录 string) {
	if 错误 := os.MkdirAll(日志目录, 0o755); 错误 != nil {
		fmt.Fprintln(os.Stderr, "[警告] 建日志目录失败："+错误.Error())
		return
	}
	路径 := filepath.Join(日志目录, "运行-"+time.Now().Format("20060102")+".log")
	文件, 错误 := os.OpenFile(路径, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if 错误 != nil {
		fmt.Fprintln(os.Stderr, "[警告] 打开日志文件失败："+错误.Error())
		return
	}
	日志文件 = 文件
}

func 日志f(格式 string, 值 ...any) {
	行 := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(格式, 值...))
	fmt.Print(行)
	if 日志文件 != nil {
		日志文件.WriteString(行)
	}
}

func 警告f(格式 string, 值 ...any) { 日志f("[警告] "+格式, 值...) }

// 现在毫秒 全项目时间一律 Unix 毫秒（方案 §1.5）。存 UTC，界面按本地时区显示。
func 现在毫秒() int64 { return time.Now().UnixMilli() }
