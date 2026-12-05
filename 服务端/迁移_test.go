package main

// 迁移 回归。这批测试存在的理由只有一条：迁移 只在**老库**上跑，新库建完表就直奔最新版本，
// 所以没人写测试的话，一条写歪的迁移要等到老板真拿老库升级那天才炸——那时已经删不掉数据了。
//
// 2026-11-23 加的迁移 4（发言记录 去掉 发言人类型／类型／扩展／流水号／会话序号）尤其要钉：
// 旧库的 发言_会话时间线 把 会话序号 编进了索引、发言_流水号唯一 整个建在 流水号 上，
// 带着索引 DROP COLUMN 会被 SQLite 直接拒。顺序错了就是启动失败。

import (
	"strings"
	"testing"
)

// 铺老结构 把新库改回"迁移 4 之前"的样子：五个字段加回来、两条老索引建回来、版本退回 3。
// 为什么不用一份老 db 文件：文件进不了仓库，而且哪天 DDL 变了没人记得更新它。
func 铺老结构(t *testing.T) {
	t.Helper()
	语句们 := []string{
		`ALTER TABLE 发言记录 ADD COLUMN 发言人类型 INTEGER NOT NULL DEFAULT 0;`,
		`ALTER TABLE 发言记录 ADD COLUMN 类型 INTEGER NOT NULL DEFAULT 1;`,
		`ALTER TABLE 发言记录 ADD COLUMN 扩展 TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE 发言记录 ADD COLUMN 流水号 TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE 发言记录 ADD COLUMN 会话序号 INTEGER NOT NULL DEFAULT 0;`,
		`DROP INDEX IF EXISTS 发言_会话时间线;`,
		`CREATE INDEX 发言_会话时间线 ON 发言记录(会话ID, 状态, 会话序号);`,
		`CREATE UNIQUE INDEX 发言_流水号唯一 ON 发言记录(流水号) WHERE 流水号 <> '';`,
	}
	错误 := 串行执行("铺老结构", func() error {
		for _, 句 := range 语句们 {
			if 错误 := 数据库_执行(句); 错误 != nil {
				return 错误
			}
		}
		return 写结构版本(3)
	})
	if 错误 != nil {
		t.Fatalf("铺老结构失败：%v", 错误)
	}
	有的 := 列集合("发言记录")
	for _, 列 := range []string{"发言人类型", "类型", "扩展", "流水号", "会话序号"} {
		if !有的[列] {
			t.Fatalf("前提不成立：老结构里该有的 %s 没铺上", 列)
		}
	}
}

func Test迁移_发言记录去五列(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	铺老结构(t)

	总结号 := int64(0)
	// 老库里留两条真数据：一条普通发言（带流水号/会话序号），一条总结面板里的（总结=真）。
	// 删列不许动数据——记录不能因为改结构就少一行，这是"台账是总结的原料库"那条规矩。
	错误 := 串行执行("塞数据", func() error {
		if 错误 := 数据库_执行(`INSERT INTO 发言记录 (会话ID,主题ID,内容,时间,状态,用户ID,发言人类型,类型,扩展,流水号,会话序号)
			VALUES (7,4,"旧的一句",1000,1,1,1,1,'','pi-老-1',9);`); 错误 != nil {
			return 错误
		}
		if 错误 := 数据库_执行(`INSERT INTO 发言记录 (会话ID,主题ID,内容,时间,状态,用户ID,总结)
			VALUES (0,4,"旧的一份总结",1001,3,1,1);`); 错误 != nil {
			return 错误
		}
		总结号 = 数据库_最后行号()
		return nil
	})
	if 错误 != nil {
		t.Fatalf("塞数据失败：%v", 错误)
	}

	if 错误 := 执行迁移(); 错误 != nil {
		t.Fatalf("迁移 4 失败（索引没先拆就是这副样子）：%v", 错误)
	}

	有的 := 列集合("发言记录")
	for _, 列 := range []string{"发言人类型", "类型", "扩展", "流水号", "会话序号"} {
		if 有的[列] {
			t.Errorf("%s 该被删掉，还在", 列)
		}
	}
	if 问题 := 检查表齐全(); len(问题) != 0 {
		t.Errorf("迁移完 检查表齐全 该过：%v", 问题)
	}
	索引 := map[string]bool{}
	错误 = 串行执行("看索引", func() error {
		if 错误 := 数据库_准备("SELECT name FROM sqlite_master WHERE type='index' AND tbl_name='发言记录';"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		for 数据库_下一行() {
			索引[数据库_取列文本(0)] = true
		}
		return nil
	})
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 索引["发言_流水号唯一"] {
		t.Error("发言_流水号唯一 该跟着 流水号 一起拆掉")
	}
	if !索引["发言_会话时间线"] {
		t.Error("发言_会话时间线 拆完必须按新定义建回来——建表语句 这轮已经跑过（IF NOT EXISTS 见旧索引就跳），不补就永远少一个索引")
	}
	// 时间线索引的新定义：只挂 会话ID, 状态，再不含 会话序号
	定义 := ""
	错误 = 串行执行("读索引定义", func() error {
		if 错误 := 数据库_准备("SELECT sql FROM sqlite_master WHERE type='index' AND name='发言_会话时间线';"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		if 数据库_下一行() {
			定义 = 数据库_取列文本(0)
		}
		return nil
	})
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 定义 == "" || !strings.Contains(定义, "会话ID, 状态)") || strings.Contains(定义, "会话序号") {
		t.Errorf("发言_会话时间线 定义不对：%s", 定义)
	}

	// 数据一行不少、总结标记没漂
	数 := 0
	错 := 串行执行("数行数", func() error {
		if 错误 := 数据库_准备("SELECT COUNT(*) FROM 发言记录;"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		if 数据库_下一行() {
			数 = 数据库_取列整数(0)
		}
		return nil
	})
	if 错 != nil || 数 != 2 {
		t.Errorf("迁移不该丢数据，期望 2 行，实得 %d（%v）", 数, 错)
	}
	真, 错误 := 取总结(总结号)
	if 错误 != nil || !真 {
		t.Errorf("老库里那份总结的 总结=真 该原样留着，实得 %v / %v", 真, 错误)
	}

	// 幂等：版本号写好后不该再动（新库也走这一条——主.go 给新库标的是 1，迁移 2/3/4 会一路跑上来）
	if 错误 := 执行迁移(); 错误 != nil {
		t.Errorf("再跑一遍 执行迁移 应静默无事，实得：%v", 错误)
	}
	现在, 错误 := 读结构版本()
	if 错误 != nil || 现在 != 建表结构版本 {
		t.Errorf("结构版本应追到 %d，实得 %d / %v", 建表结构版本, 现在, 错误)
	}
}
