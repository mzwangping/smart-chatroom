// 核对报告 —— 把库的**真实**结构与数据打出来，供老板核对。
//
// 为什么不直接抄建表语句给他看：抄的是代码里的字符串，不是库里的现实。迁移跑没跑成、
// 索引在不在、列名改没改，只有问 sqlite_master 才算数。核对的意义就在这儿。
//
// 用法：smart-chatroom.exe --核对
// 除 wal_checkpoint 外全程只读；checkpoint 是幂等的运维动作，目的是让 .db 单文件自洽，
// 你用任何 DB 工具直接打开都能看到全部数据，而不依赖旁边的 -wal 文件。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func 核对报告(库路径 string, 区 *密钥区, 库加密 bool) {
	日志f("=== 核对报告 ===")

	// ① 库级状态
	模式 := 数据库_当前模式()
	版本, _ := 读结构版本()
	形态 := 库文件形态(库路径)
	日志f("库文件：%s", 库路径)
	日志f("  结构版本(user_version)=%d  journal_mode=%s  文件形态=%s  配置加密=%v", 版本, 模式, 形态, 库加密)

	// ② 真实结构：表和索引全部从 sqlite_master 取
	var 结构 []string
	串行执行("导结构", func() error {
		if 错误 := 数据库_准备(`SELECT type, name, tbl_name, sql FROM sqlite_master
			WHERE name NOT LIKE 'sqlite_%' ORDER BY
			  CASE type WHEN 'table' THEN 0 ELSE 1 END, tbl_name, name;`); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		for 数据库_下一行() {
			类型 := 数据库_取列文本(0)
			名 := 数据库_取列文本(1)
			属于 := 数据库_取列文本(2)
			语句 := 压缩空白(数据库_取列文本(3))
			if 类型 == "table" {
				结构 = append(结构, "── 表 "+名+"\n"+语句+";")
			} else {
				结构 = append(结构, fmt.Sprintf("   索引 %s （属于 %s）%s", 名, 属于, 语句))
			}
		}
		return nil
	})
	for _, 行 := range 结构 {
		日志f("%s", 行)
	}

	// ③ 列清单：逐表逐列，带类型与默认值。核对改列最容易漏的就是这个
	串行执行("导列", func() error {
		for _, 表 := range 表清单 {
			if 错误 := 数据库_准备("PRAGMA table_info(" + 表 + ");"); 错误 != nil {
				continue
			}
			var 列 []string
			for 数据库_下一行() {
				列 = append(列, fmt.Sprintf("%s:%s", 数据库_取列文本(1), 数据库_取列文本(2)))
			}
			数据库_释放()
			行数 := 计数(表, "1=1")
			日志f("  %s（%d 列 / %d 行）：%s", 表, len(列), 行数, strings.Join(列, ", "))
		}
		return nil
	})

	// ④ 数据内容：目录树逐行、用户概要、口令三值
	串行执行("导数据", func() error {
		日志f("--- 目录树内容 ---")
		if 数据库_准备("SELECT ID, 父ID, 名称, 内容, 归档, 排序, 状态 FROM 目录树 ORDER BY ID;") == nil {
			for 数据库_下一行() {
				日志f("  ID=%d 父ID=%d 「%s」 内容=%q 归档=%d 排序=%d 状态=%d",
					数据库_取列整数64(0), 数据库_取列整数64(1), 数据库_取列文本(2),
					数据库_取列文本(3), 数据库_取列整数64(4), 数据库_取列整数64(5), 数据库_取列整数64(6))
			}
			数据库_释放()
		}
		日志f("--- 用户概要 ---")
		if 数据库_准备("SELECT ID, 用户名, 昵称, 权限, 注册时间, 盐, 密码MD5 FROM 用户 ORDER BY ID;") == nil {
			for 数据库_下一行() {
				日志f("  ID=%d 用户名=%s 昵称=%s 权限=%d 注册时间=%d",
					数据库_取列整数64(0), 数据库_取列文本(1), 数据库_取列文本(2),
					数据库_取列整数64(3), 数据库_取列整数64(4))
				盐 := 数据库_取列字节(5)
				摘要 := 数据库_取列字节(6)
				日志f("      盐(%d)=%s", len(盐), 大写hex(盐))
				日志f("      密码MD5(%d)=%s", len(摘要), 大写hex(摘要))
				日志f("      用户名MD5=%s（＝md5(小写用户名)，唯一索引键）", 大写hex(用户名键(数据库_取列文本(1))))
			}
			数据库_释放()
		}
		return nil
	})

	// ⑤ 把 WAL 并回主文件，让 .db 单文件自洽（§2.1 备份同一道理）
	日志f("--- 收尾 ---")
	串行执行("checkpoint", func() error {
		if 错误 := 数据库_准备("PRAGMA wal_checkpoint(TRUNCATE);"); 错误 != nil {
			警告f("wal_checkpoint 准备失败：%s", 数据库_错误文本())
			return nil
		}
		忙碌 := -1
		日志计数 := -1
		已写 := -1
		if 数据库_下一行() {
			忙碌, 日志计数, 已写 = 数据库_取列整数(0), 数据库_取列整数(1), 数据库_取列整数(2)
		}
		数据库_释放()
		if 忙碌 != 0 {
			警告f("wal_checkpoint 被占用（busy=%d），数据仍在 -wal 里；核对前请关掉占用该库的 DB 工具", 忙碌)
		} else {
			日志f("wal_checkpoint(TRUNCATE) 完成：WAL 页 %d → 已并回 %d", 日志计数, 已写)
		}
		return nil
	})

	// ⑥ 快照落一份文本，方便离线对照
	快照 := strings.Builder{}
	快照.WriteString("# 数据库结构快照（由 --核对 从库内 sqlite_master 直接导出，不是代码里的 DDL）\n\n")
	快照.WriteString("库文件：" + 库路径 + "\n\n")
	快照.WriteString(fmt.Sprintf("结构版本=%d  journal_mode=%s  文件形态=%s  配置加密=%v\n\n", 版本, 模式, 形态, 库加密))
	快照.WriteString("```\n" + strings.Join(结构, "\n") + "\n```\n")
	快照.WriteString("\n## 口令校验值（入库的是 盐＋迭代 MD5，不是裸 MD5）\n\n复算方法：\n\n```python\nimport hashlib\n")
	快照.WriteString("盐 = bytes.fromhex(\"<上面打印的 盐>\")\n摘要 = hashlib.md5(盐 + \"<你的口令>\".encode(\"utf-8\")).digest()  # 第 1 轮\n")
	快照.WriteString("for _ in range(9999):\n    摘要 = hashlib.md5(盐 + 摘要).digest()                      # 共 10000 轮\n")
	快照.WriteString("print(摘要.hex().upper())   # 应等于「密码MD5」\n```\n")
	快照路径 := filepath.Join(filepath.Dir(库路径), "..", "..", "数据库结构.md")
	快照路径 = filepath.Clean(快照路径)
	if 错误 := os.WriteFile(快照路径, []byte(快照.String()), 0o644); 错误 != nil {
		警告f("写快照失败：%v", 错误)
	} else {
		日志f("结构快照已写：%s", 快照路径)
	}
}

func 大写hex(数据 []byte) string {
	常量 := "0123456789ABCDEF"
	出 := make([]byte, 0, len(数据)*2)
	for _, c := range 数据 {
		出 = append(出, 常量[c>>4], 常量[c&0x0F])
	}
	return string(出)
}
