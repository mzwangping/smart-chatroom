// 运行区自举测试 —— 盯的是「拷一个 exe 进空目录能不能自己长出要用的东西」，
// 以及更要命的一条：**已经存在的东西绝对不许被动**。
// 覆盖配置生成、目录补齐、驱动释放、原子写四件事。
//
// ★内嵌驱动摘要 那个常量是刻意的：它把「带进 exe 的到底是哪一份 dll」钉死在测试里。
// 哪天 服务端\embed\sqlite3secure.dll 被换掉，这条会红 —— 要么同步更新常量并核对来源，
// 要么就是搬错了文件。别删这条断言来让它变绿。
package main

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 钉死 dll 来源：与构建脚本登记的 md5 一致（源 <旧工程目录>\Sqlite\GoSQLite模块\data\）。
const 期望驱动md5 = "25bda322b633ec01b0807a85ab1fbf9b"

func Test内嵌驱动带进来了(t *testing.T) {
	if len(内嵌驱动) == 0 {
		t.Fatal("内嵌驱动 0 字节 —— //go:embed 没生效，或者 服务端\\embed\\sqlite3secure.dll 不在")
	}
	得 := 内嵌驱动摘要()
	if 得 != 期望驱动md5 {
		t.Fatalf("内嵌驱动摘要不符：期望 %s，实际 %s（%d 字节）—— 确认 embed\\sqlite3secure.dll 是哪份",
			期望驱动md5, 得, len(内嵌驱动))
	}
	if 得 == "" || len(内嵌驱动) < 1<<20 {
		t.Fatalf("内嵌驱动小得可疑：%d 字节", len(内嵌驱动))
	}
}

func Test确保配置_缺失则生成且可读(t *testing.T) {
	根 := t.TempDir()

	写了, 错误 := 确保配置(根)
	if 错误 != nil {
		t.Fatalf("生成配置失败：%v", 错误)
	}
	if !写了 {
		t.Fatal("空目录里第一趟就该生成配置文件")
	}
	if !文件存在(filepath.Join(根, 配置文件名)) {
		t.Fatalf("说生成了，但 %s 不在", 配置文件名)
	}

	// 生成的这份必须能被自己的 读配置 读回来，而且是可用值，不是注释堆
	配置, 警告 := 读配置(根)
	if len(警告) != 0 {
		t.Fatalf("刚生成的配置读出自家警告：%v", 警告)
	}
	if 配置.取("监听") != "127.0.0.1:38411" {
		t.Fatalf("监听 没读对：%q", 配置.取("监听"))
	}
	if 配置.取("数据库") != `data\smart-chatroom.db` {
		t.Fatalf("数据库 没读对：%q", 配置.取("数据库"))
	}
	if 配置.取布尔("加密", true) {
		t.Fatal("加密 应为 false（开发期明文），生成出来却是 true")
	}
	if 配置.取("首个用户名") == "" {
		t.Fatal("首个用户名 为空 —— 空库自举会撞『没配账号等于自锁』")
	}
	if 配置.取("密钥区") != "" {
		t.Fatalf("生成的配置不该写死密钥区绝对路径（换机即死），实际读到 %q", 配置.取("密钥区"))
	}
}

func Test确保配置_绝不写明文口令(t *testing.T) {
	根 := t.TempDir()
	if _, 错误 := 确保配置(根); 错误 != nil {
		t.Fatalf("生成配置失败：%v", 错误)
	}
	字节, 错误 := os.ReadFile(filepath.Join(根, 配置文件名))
	if 错误 != nil {
		t.Fatalf("读不回配置：%v", 错误)
	}
	for _, 行 := range strings.Split(string(字节), "\n") {
		行 = strings.TrimSpace(行)
		if !strings.HasPrefix(行, "首个密码") {
			continue
		}
		t.Fatalf("配置里出现了未注释的口令行：%q —— 程序自己往盘上撒密码", 行)
	}
	if strings.Contains(string(字节), "Passw0rd1") {
		t.Fatal("配置模板里混进了真实口令")
	}
}

func Test确保配置_已有文件一个字不碰(t *testing.T) {
	根 := t.TempDir()
	路径 := filepath.Join(根, 配置文件名)
	手改 := "监听=127.0.0.1:39999\r\n# 老板手写的注释，不能被覆盖\r\n"
	if 错误 := os.WriteFile(路径, []byte(手改), 0o644); 错误 != nil {
		t.Fatalf("铺现场文件失败：%v", 错误)
	}

	写了, 错误 := 确保配置(根)
	if 错误 != nil {
		t.Fatalf("不该报错：%v", 错误)
	}
	if 写了 {
		t.Fatal("现场已有配置文件，却说『我生成了』")
	}
	回读, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		t.Fatalf("读不回：%v", 错误)
	}
	if string(回读) != 手改 {
		t.Fatalf("手改的配置被改了！原 %q 现 %q", 手改, 回读)
	}
}

func Test布置运行区_建齐且幂等(t *testing.T) {
	根 := t.TempDir()
	设测试运行根(根) // 不钉这一步，展开运行根路径 会拿 go-build 缓存目录当运行根，满屏假失败

	配置, _ := 读配置(根) // 空目录 → 全走内置缺省
	新建, 错误 := 布置运行区(根, 配置)
	if 错误 != nil {
		t.Fatalf("布置运行区失败：%v", 错误)
	}
	for _, 目 := range []string{"logs", "data", "sessions", "attachments", "tmp"} {
		信息, 错误 := os.Stat(filepath.Join(根, 目))
		if 错误 != nil {
			t.Fatalf("目录 %s 没建出来：%v", 目, 错误)
		}
		if !信息.IsDir() {
			t.Fatalf("%s 建出来不是目录", 目)
		}
	}
	if len(新建) != 5 {
		t.Fatalf("空目录里该报 5 个新建，实际 %v", 新建)
	}

	// 第二趟必须安静：每次启动都刷一遍「补齐目录」，日志就废了
	再跑, 错误 := 布置运行区(根, 配置)
	if 错误 != nil {
		t.Fatalf("第二趟失败：%v", 错误)
	}
	if len(再跑) != 0 {
		t.Fatalf("第二趟不该再建任何东西，实际报 %v", 再跑)
	}
}

func Test布置运行区_越出运行根要拦(t *testing.T) {
	根 := t.TempDir()
	设测试运行根(根)

	配置, _ := 读配置(根)
	配置.值["会话目录"] = `..\..\sessions-外`
	if _, 错误 := 布置运行区(根, 配置); 错误 == nil {
		t.Fatal("会话目录 写到运行根外面，布置运行区 竟然放过了（正式版只拷 bin\\，这就是死路径）")
	}
}

func Test布置运行区_同名文件要拦(t *testing.T) {
	根 := t.TempDir()
	设测试运行根(根)
	配置, _ := 读配置(根)

	if 错误 := os.WriteFile(filepath.Join(根, "logs"), []byte("我不是目录"), 0o644); 错误 != nil {
		t.Fatalf("铺同名文件失败：%v", 错误)
	}
	if _, 错误 := 布置运行区(根, 配置); 错误 == nil {
		t.Fatal("logs 位置上杵着一个文件，布置运行区 却当没事发生")
	}
}

func Test确保驱动_空目录里释放并可加载形态(t *testing.T) {
	根 := t.TempDir()

	目标, 错误 := 确保驱动(根)
	if 错误 != nil {
		t.Fatalf("释放驱动失败：%v", 错误)
	}
	if 目标 == "" {
		t.Fatal("空目录里第一趟就该释放内嵌那份")
	}
	期望 := filepath.Join(根, "data", "sqlite3secure.dll")
	if 目标 != 期望 {
		t.Fatalf("释放位置不对：期望 %s，实际 %s", 期望, 目标)
	}

	字节, 错误 := os.ReadFile(目标)
	if 错误 != nil {
		t.Fatalf("释放后读不回：%v", 错误)
	}
	和 := md5.Sum(字节)
	if hex.EncodeToString(和[:]) != 期望驱动md5 {
		t.Fatalf("释放出来的字节与内嵌那份不符：%d 字节", len(字节))
	}
	if !strings.HasPrefix(filepath.Base(目标), "sqlite3secure") {
		t.Fatalf("释放出的文件名不对：%s", 目标)
	}

	// 第二趟必须安静，而且不能长出第二份
	再跑, 错误 := 确保驱动(根)
	if 错误 != nil {
		t.Fatalf("第二趟失败：%v", 错误)
	}
	if 再跑 != "" {
		t.Fatalf("第二趟不该再释放，实际释放到 %s", 再跑)
	}
}

func Test确保驱动_现场摆着的绝不覆盖(t *testing.T) {
	现场 := []byte("现场这份是更新过的驱动，程序无权拿内嵌旧版顶掉它")

	for _, 相 := range 驱动候选 {
		目录 := t.TempDir()
		落 := filepath.Join(目录, filepath.FromSlash(相))
		if 错误 := os.MkdirAll(filepath.Dir(落), 0o755); 错误 != nil {
			t.Fatalf("建目录失败：%v", 错误)
		}
		if 错误 := os.WriteFile(落, 现场, 0o755); 错误 != nil {
			t.Fatalf("铺现场驱动失败：%v", 错误)
		}

		释放到, 错误 := 确保驱动(目录)
		if 错误 != nil {
			t.Fatalf("候选 %s 已在位，不该报错：%v", 相, 错误)
		}
		if 释放到 != "" {
			t.Fatalf("候选 %s 已在位，却还是释放了一份到 %s", 相, 释放到)
		}
		回读, 错误 := os.ReadFile(落)
		if 错误 != nil {
			t.Fatalf("读不回：%v", 错误)
		}
		if string(回读) != string(现场) {
			t.Fatalf("现场驱动被覆盖了！候选 %s", 相)
		}
		// 覆盖式释放还得多防一层：不能悄悄在 data\ 里养出一份没人认领的 dll
		额外 := filepath.Join(目录, "data", "sqlite3secure.dll")
		if 相 != `data\sqlite3secure.dll` && 文件存在(额外) {
			t.Fatalf("候选 %s 命中后还在 data\\ 多放了一份：%s", 相, 额外)
		}
	}
}

func Test原子写文件_不留残骸(t *testing.T) {
	根 := t.TempDir()
	路径 := filepath.Join(根, "子目录", "东西.txt")
	内容 := []byte("第一行\n第二行\n")

	if 错误 := 原子写文件(路径, 内容, 0o644); 错误 != nil {
		t.Fatalf("原子写失败：%v", 错误)
	}
	回读, 错误 := os.ReadFile(路径)
	if 错误 != nil || string(回读) != string(内容) {
		t.Fatalf("回读不符：%q %v", 回读, 错误)
	}

	条目, 错误 := os.ReadDir(filepath.Dir(路径))
	if 错误 != nil {
		t.Fatalf("列目录失败：%v", 错误)
	}
	if len(条目) != 1 {
		t.Fatalf("目录里该只有目标文件，实际 %d 项：%v", len(条目), 条目)
	}
	for _, 项 := range 条目 {
		if strings.Contains(项.Name(), ".tmp-") {
			t.Fatalf("原子写留下了残骸：%s", 项.Name())
		}
	}
}

func Test原子写文件_覆盖已有内容(t *testing.T) {
	根 := t.TempDir()
	路径 := filepath.Join(根, "覆盖.txt")
	if 错误 := os.WriteFile(路径, []byte("旧内容-很长很长很长"), 0o644); 错误 != nil {
		t.Fatalf("铺旧内容失败：%v", 错误)
	}
	if 错误 := 原子写文件(路径, []byte("新"), 0o644); 错误 != nil {
		t.Fatalf("覆盖失败：%v", 错误)
	}
	回读, 错误 := os.ReadFile(路径)
	if 错误 != nil {
		t.Fatalf("读不回：%v", 错误)
	}
	if string(回读) != "新" {
		t.Fatalf("没覆盖干净，读到 %q（Windows 上 rename 不替换旧文件就是这个表现）", 回读)
	}
}
