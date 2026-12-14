// 口令与表结构往返测试。
// 两条被测主线：
//  1. BLOB 含 0x00 时不能静默丢数据（历史上走过文本绑定，BytePtrFromString 遇 NUL 报错被吞，
//     三列全落成 NULL，表现为「存进去了但永远查不到」）。
//  2. 明文/加密两种库形态都要跑得通，且配置与文件形态不符时必须被拦住——现在开发期明文、
//     以后转加密，这个切换点一定会被踩到。
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 开测试库 在 项目 tmp 下开独立库；不碰真库。
func 开测试库(t *testing.T, 加密 bool) func() {
	t.Helper()
	根 := filepath.Join("..", "tmp")
	if 错误 := os.MkdirAll(根, 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	后缀 := "明文"
	if 加密 {
		后缀 = "加密"
	}
	// ★库文件名带上用例名。以前全测试共用 tmp\test-kouling-明文.db **一个文件**，只靠 os.Remove 清：
	//   Windows 上只要上一支的 -wal/-shm 句柄没散干净，Remove 就静默失败，下一支拿到的就是上一支
	//   那个带数据的库——判据全错，而且是从某一支开始往后成片红（2026-12-06 实测：8 支→ 32 支）。
	用例 := strings.NewReplacer("/", "_", "\\", "_", " ", "_", ":", "_").Replace(t.Name())
	if len(用例) > 60 {
		用例 = 用例[len(用例)-60:] // 中文名一个 3 字节；截尾巴（子测试的名在尾部），不撞车
	}
	路径 := filepath.Join(根, "test-"+用例+"-"+后缀+".db")
	for _, 尾巴 := range []string{"", "-wal", "-shm"} {
		os.Remove(路径 + 尾巴)
	}
	// go test 的 exe 落在临时目录，所以必须给绝对路径（加载驱动 已支持 IsAbs 直用）
	工作目录, 错误 := os.Getwd()
	if 错误 != nil {
		t.Fatal(错误)
	}
	// ★把运行根钉进项目 tmp 下本用例自己的沙盒：go test 的 exe 落在 Go 构建缓存里，
	//   不钉的话 运行根()＝那个缓存目录，测试造的会话档/会话目录全被判「越出运行根」拒掉，
	//   于是成片报「该有一条…实得 0 条」。路径.go 的 设测试运行根 就是为这件事写的
	//   （它把 sync.Once 消耗掉，别让下一次取运行根又把缓存目录盖回来）。
	沙盒, 错误 := filepath.Abs(filepath.Join(工作目录, "..", "tmp", "库测试沙盒", t.Name()))
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.MkdirAll(沙盒, 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	设测试运行根(沙盒)
	// 顺带把 运行配置 也立起来：生产代码到处读 运行配置（会话目录、插件入口、监听…），
	// 没人设过就是 nil，一取就 panic——这也是那批 FAIL 里「回执不完整／会话ID=0」的另一半原因。
	// ★每支都重建，不再「== nil 才建」：那样只有第一支拿到自己的沙盒，后面每支都在继承第一支那份
	//   （会话目录、插件入口全指向别人的目录），于是「造的档被判越界」「领到别人的会话」一起冒出来。
	值 := map[string]string{}
	for 键, 文 := range 配置缺省 {
		值[键] = 文
	}
	运行配置 = &配置{值: 值, 路径: filepath.Join(沙盒, "聊天室配置.txt")}
	驱动, 错误 := filepath.Abs(filepath.Join(工作目录, "..", "bin", "data", "sqlite3secure.dll"))
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := 加载驱动(驱动); 错误 != nil {
		t.Fatal(错误)
	}
	密钥, 错误 := 随机密钥hex(32)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := 数据库_开库并自检(路径, 密钥, 加密); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := 串行执行("pragma", 数据库_设默认pragma); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := 建库表(); 错误 != nil {
		t.Fatal(错误)
	}
	return func() {
		数据库_关闭()
		托管测试重置() // ★内存那张表是包级全局，不清就会把本支插的行带给下一支（库换了，内存没换）
		for _, 尾巴 := range []string{"", "-wal", "-shm"} {
			os.Remove(路径 + 尾巴)
		}
	}
}

// 两种形态 让每个用例都在明文库与加密库上各跑一遍——将来切换加密时，这里就是回归哨兵。
func 两种形态(t *testing.T, 体 func(t *testing.T)) {
	t.Helper()
	for _, 加密 := range []bool{false, true} {
		名 := "明文模式"
		if 加密 {
			名 = "加密模式"
		}
		t.Run(名, func(t *testing.T) {
			关 := 开测试库(t, 加密)
			defer 关()
			体(t)
		})
	}
}

func Test口令往返(t *testing.T) {
	两种形态(t, func(t *testing.T) {
		现在 := 现在毫秒()
		用例 := []struct{ 用户名, 口令, 昵称 string }{
			{"张三", "Passw0rd1", "张三"},
			{"auser", "passw0rd", "A"},
			{"buser", strings.Repeat("x", 200), "B"},
			{"cuser", "含中文的口令!", "C"},
		}
		for _, 用 := range 用例 {
			号, 错误 := 建用户(用.用户名, 用.昵称, 用.口令, 全部权限位, 现在)
			if 错误 != nil {
				t.Fatalf("建用户 %s 失败：%v", 用.用户名, 错误)
			}
			if 号 <= 0 {
				t.Fatalf("建用户 %s 拿不到自增 ID", 用.用户名)
			}
			_, 盐, 存库, 找到 := 取用户口令记录(用.用户名)
			if !找到 {
				t.Fatalf("%s：按 用户名MD5 查不到（BLOB 没存进去）", 用.用户名)
			}
			if len(盐) != 16 || len(存库) != 16 {
				t.Fatalf("%s：BLOB 字节数不对 盐=%d 摘要=%d", 用.用户名, len(盐), len(存库))
			}
		}
		for _, 用 := range 用例 {
			号, 通过 := 校验口令(用.用户名, 用.口令)
			if !通过 || 号 <= 0 {
				t.Fatalf("%s 正确口令却验不过（通过=%v ID=%d）", 用.用户名, 通过, 号)
			}
		}
		if _, 通过 := 校验口令("张三", "Passw0rd2"); 通过 {
			t.Fatal("错口令竟然验过了")
		}
		if _, 通过 := 校验口令("张三", "PaSsw0rd1"); 通过 {
			t.Fatal("口令大小写没区分（M/m 不同应验不过）")
		}
		if _, 通过 := 校验口令("没这个用户", "Passw0rd1"); 通过 {
			t.Fatal("不存在的用户竟然验过了")
		}
		if _, 通过 := 校验口令(" 张三 ", "Passw0rd1"); !通过 {
			t.Fatal("用户名首尾空格应被归一，却验不过")
		}
	})
}

func Test同名用户被拒(t *testing.T) {
	两种形态(t, func(t *testing.T) {
		现在 := 现在毫秒()
		if _, 错误 := 建用户("dup", "D", "p1", 全部权限位, 现在); 错误 != nil {
			t.Fatal(错误)
		}
		if _, 错误 := 建用户("DUP", "D2", "p2", 全部权限位, 现在); 错误 == nil {
			t.Fatal("同名（仅大小写不同）竟然建成了第二条——唯一索引或 用户名MD5 没生效")
		}
	})
}

func Test建表与结构自检(t *testing.T) {
	两种形态(t, func(t *testing.T) {
		if 问题 := 检查表齐全(); len(问题) > 0 {
			t.Fatalf("刚建完表就缺东西：%v", 问题)
		}
		if 表在不在("在线") {
			t.Fatal("库里出现了「在线」表——用户在线必须是内存表，落库会被全局 DB 锁拖死")
		}
		现在 := 现在毫秒()
		// 会话存档路径必须唯一，否则接管匹配撞车。★这份职责 2026-12-01 起只在 实时托管_档唯一 上：
		// 会话列表已从 目录树 退役，那条 目录树_会话文件唯一 2026-12-06 一并摘除（原先这两行插的是
		// 目录树 的会话节点，载体没了，所以把检查挪到现役表上——意图一个字没改）。
		插档行 := func(档 string) error {
			return 执行插入("INSERT INTO "+托管表名+" (会话文件全名) VALUES (?);", 档)
		}
		if 错误 := 插档行("会话/同一个会话文件.jsonl"); 错误 != nil {
			t.Fatal(错误)
		}
		if 错误 := 插档行("会话/同一个会话文件.jsonl"); 错误 == nil {
			t.Fatal("同一会话文件插了两次——接管匹配会撞车，实时托管_档唯一 没生效")
		}
		// 该唯一只管真档（WHERE 会话文件全名 LIKE '%.jsonl'）：没档的行本来就该允许一大把。
		for 次 := 0; 次 < 2; 次++ {
			if 错误 := 插档行(""); 错误 != nil {
				t.Fatalf("第 %d 条 没档 的行被档唯一挡住了（它不该约束空档）：%v", 次+1, 错误)
			}
		}
		// 主题节点的 内容 从来不受会话档唯一性影响（现在 目录树 上更没有任何会话唯一索引了）。
		if 错误 := 插目录(0, 节点主题, "t1", "重复内容", "", 0, 0, 现在); 错误 != nil {
			t.Fatalf("主题节点的 内容 被误纳入唯一索引：%v", 错误)
		}
		if 错误 := 插目录(0, 节点主题, "t2", "重复内容", "", 0, 0, 现在); 错误 != nil {
			t.Fatalf("主题节点的 内容 被误纳入唯一索引：%v", 错误)
		}
	})
}

// Test库形态与开关不符必须拦住 盯的是最容易发生的一次事故：改了 加密= 开关却没做数据迁移，
// 结果 sqlite 只吐一句 file is not a database，看不出是开关错还是文件坏。
func Test库形态与开关不符必须拦住(t *testing.T) {
	路径 := filepath.Join("..", "tmp", "test-xingtai.db")
	密钥, 错误 := 随机密钥hex(32)
	if 错误 != nil {
		t.Fatal(错误)
	}
	for _, 尾巴 := range []string{"", "-wal", "-shm"} {
		os.Remove(路径 + 尾巴)
	}

	// 先建一个加密库
	if 错误 := 数据库_开库并自检(路径, 密钥, true); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := 建库表(); 错误 != nil {
		t.Fatal(错误)
	}
	数据库_关闭()
	if 得 := 库文件形态(路径); 得 != "加密" {
		t.Fatalf("刚建的加密库被判成 %q", 得)
	}
	if 错误 := 数据库_开库并自检(路径, 密钥, false); 错误 == nil || !strings.Contains(错误.Error(), "是**加密库**") {
		t.Fatalf("加密库配 加密=false 竟然没拦住：%v", 错误)
	}
	if 错误 := 数据库_开库并自检(路径, 密钥, true); 错误 != nil { // 开关对上就该正常
		t.Fatalf("加密库配 加密=true 却失败：%v", 错误)
	}
	数据库_关闭()

	// 再建一个明文库
	for _, 尾巴 := range []string{"", "-wal", "-shm"} {
		os.Remove(路径 + 尾巴)
	}
	if 错误 := 数据库_开库并自检(路径, 密钥, false); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := 建库表(); 错误 != nil {
		t.Fatal(错误)
	}
	数据库_关闭()
	if 得 := 库文件形态(路径); 得 != "明文" {
		t.Fatalf("刚建的明文库被判成 %q", 得)
	}
	if 错误 := 数据库_开库并自检(路径, 密钥, true); 错误 == nil || !strings.Contains(错误.Error(), "sqlite3_rekey") {
		t.Fatalf("明文库配 加密=true 没拦住、或没给出迁移指引：%v", 错误)
	}
	for _, 尾巴 := range []string{"", "-wal", "-shm"} {
		os.Remove(路径 + 尾巴)
	}
}
