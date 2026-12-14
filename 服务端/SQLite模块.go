// ============================================================
// SQLite 模块 · Go 版
//
// 来源：<旧工程目录>\Sqlite\GoSQLite模块\SQLite模块.go 原样搬入，
// 尾部新增第五节——方案 §2.1「换 dll 直调的三件必做」里的两件：
//
//	① 全局串行锁（串行执行）      ③ pragma + 开库自检（数据库_设默认pragma / 数据库_开库并自检）
//
// 第③件「备份前 wal_checkpoint」在 备份 相关代码里做，见 建库.go 注释。
//
// 下面是原模块自带的说明，保留以便追溯：
// 照 梦中缘编程\工程\Sqlite\SQLite模块.minc 的形状做
//
// 对应关系：
//
//	.minc「导入模块 sqlite3secure.dll 为 数据库驱动」 → 加载驱动()：LoadLibrary + 逐函数取地址
//	.minc「等同集 sq_打开库 等同 sqlite3_open」       → 下面 sq_* 那批 proc 变量
//	.minc「数据库_打开 / 数据库_执行 / 数据库_下一行」 → 本文件的 数据库_* 函数
//
// 三条设计约定（与 .minc 保持同样的手感）：
//  1. 应用层只调 数据库_* 开头的函数，不直接碰 sq_* / sqlite3_*；
//  2. 驱动 DLL 一律按**相对 exe 根**定位（他的原话：程序才有移植性），找不到就退出，不猜路径；
//  3. 全局单连接、单语句 —— 与 .minc「同一时刻只保留 1 个查询语句」一致。
//     Go 本来可以用 struct 开多连接、并发跑，这里为了对齐原模块刻意保持全局式。
//
// 【和 .minc 的两处必要差异，不是偷懒】
//
//	· 不做 GBK↔UTF-8 转换：Go 字符串本来就是 UTF-8，直接交给 sqlite3；.minc 那边是 ANSI 程序才需要转。
//	· 不用 calloc 固定缓冲池（16 参数 / 8191 字节上限那些）：Go 有 GC，指针活多久由生命周期定，
//	  写死上限反而制造新坑。
//
// 【保留·勿清】本模块有 9 个对外函数当前**全包零调用**（2026-12-06 用交叉引用逐个核过：
// 连测试都不碰）。它们**不是脱钩代码，是故意留着的手柄**，别当清理对象提，也别绕过去裸写：
//
//	数据库_修改密钥   — 「开发期明文 → 将来转加密」那个切换点就靠它换密钥，删了得重写
//	数据库_句柄值     — 要给驱动级自检、外部扩展注册递裸句柄时用
//	数据库_列数 / 数据库_取列名 / 数据库_取列类型
//	                  — 建库自检与 ALTER 补列要对表结构，走这三个，别绕过去裸写 pragma
//	数据库_扩展错误码 — 加密／锁失败要分清真因时看扩展码（主错误码只给个 SQLITE_ERROR 的那种）
//	数据库_事务开始 / 提交 / 回滚
//	                  — 现在**没有一处真开过事务**（全包 grep 只找得到这三行定义）；等你上批量写
//	                    （一次落多表，比如存档加索引）就从这里起，别另起一套
//
// 要新增调用直接调它们。谁核实某条确实永远用不上了，删函数时**连这段说明一起删**，别留下
// 指向不存在东西的注释。
//
// ============================================================
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// ---------------- 驱动加载（相对 exe 根） ----------------

// 数据库驱动 先拿一个占位名；加载驱动 会把 Name 换成按 exe 根算出的绝对路径。
// 为什么不能在加载时才建这个对象：下面 sq_* 那批包级变量在包初始化时就要 NewProc，
// 那时驱动还是 nil 会当场空指针 panic。LazyProc 真正解析发生在第一次 Call，
// 所以只要在第一次 Call 前把 Name 改对就行。
var 数据库驱动 = syscall.NewLazyDLL("sqlite3secure.dll")
var 驱动路径 string

// 候选位置，按优先级。全都没有就报错退出——绝不静默回退到系统目录，那正是"一挪盘就崩"的来源。
var 驱动候选 = []string{"sqlite3secure.dll", `data\sqlite3secure.dll`}

func 加载驱动(覆盖 string) error {
	可执行, 错误 := os.Executable()
	if 错误 != nil {
		return fmt.Errorf("取不到自身路径：%w", 错误)
	}
	exe根 := filepath.Dir(可执行)
	候选 := 驱动候选
	if 覆盖 != "" {
		候选 = []string{覆盖} // --驱动 只用于验证，正式调用别传
	}
	for _, 相对 := range 候选 {
		绝对 := 相对
		if !filepath.IsAbs(绝对) {
			绝对 = filepath.Join(exe根, 相对)
		}
		if _, 错误 := os.Stat(绝对); 错误 != nil {
			continue
		}
		数据库驱动.Name = 绝对 // ← 关键：换成绝对路径，LoadLibrary 就不再走搜索顺序
		if 错误 := 数据库驱动.Load(); 错误 != nil {
			return fmt.Errorf("LoadLibrary 失败 %s：%w", 绝对, 错误)
		}
		驱动路径 = 绝对
		return nil
	}
	return fmt.Errorf("按 exe 根 %s 没找到驱动，试过：%v", exe根, 候选)
}

// ---------------- 等同集：C 函数地址（对齐 .minc 的 27 条声明） ----------------

var (
	sq_打开库    = 必须取地址("sqlite3_open")
	sq_关闭库    = 必须取地址("sqlite3_close")
	sq_执行语句   = 必须取地址("sqlite3_exec")
	sq_预编译    = 必须取地址("sqlite3_prepare_v2")
	sq_下一行    = 必须取地址("sqlite3_step")
	sq_重置语句   = 必须取地址("sqlite3_reset")
	sq_释放语句   = 必须取地址("sqlite3_finalize")
	sq_绑定文本   = 必须取地址("sqlite3_bind_text")
	sq_绑定整数   = 必须取地址("sqlite3_bind_int")
	sq_绑定整数64 = 必须取地址("sqlite3_bind_int64")
	sq_绑定空值   = 必须取地址("sqlite3_bind_null")
	sq_绑定字节   = 必须取地址("sqlite3_bind_blob")
	sq_列字节长度  = 必须取地址("sqlite3_column_bytes")
	sq_列数     = 必须取地址("sqlite3_column_count")
	sq_取列文本   = 必须取地址("sqlite3_column_text")
	sq_取列整数   = 必须取地址("sqlite3_column_int")
	sq_取列整数64 = 必须取地址("sqlite3_column_int64")
	sq_取列类型   = 必须取地址("sqlite3_column_type")
	sq_取列名    = 必须取地址("sqlite3_column_name")
	sq_错误码    = 必须取地址("sqlite3_errcode")
	sq_扩展错误码  = 必须取地址("sqlite3_extended_errcode")
	sq_错误信息   = 必须取地址("sqlite3_errmsg")
	sq_库版本    = 必须取地址("sqlite3_libversion")
	sq_最后行号   = 必须取地址("sqlite3_last_insert_rowid")
	sq_变更行数   = 必须取地址("sqlite3_changes")
	sq_设置密码   = 必须取地址("sqlite3_key")
	sq_修改密码   = 必须取地址("sqlite3_rekey")
	sq_备份开始   = 必须取地址("sqlite3_backup_init")
	sq_备份一步   = 必须取地址("sqlite3_backup_step")
	sq_备份结束   = 必须取地址("sqlite3_backup_finish")
)

func 必须取地址(名 string) *syscall.LazyProc {
	return 数据库驱动.NewProc(名) // 只登记名字，真正解析在第一次 Call 时
}

// ---------------- 模块全局状态（对齐 .minc 的全局变量） ----------------

var (
	数据库_句柄   uintptr
	数据库_语句   uintptr
	数据库_已开   int
	数据库_上次结果 int
)

const (
	SQLITE_ROW  = 100
	SQLITE_DONE = 101
	SQLITE_OK   = 0
)

// SQLITE_TRANSIENT = (sqlite3_destructor_type)-1：让 SQLite 立刻复制文本，
// 这样我们传进去的 Go 字节切片在绑定之后就可以随便回收/复用，不用养着它。
var SQLITE_TRANSIENT = ^uintptr(0)

// ---------------- 内部：C 字符串 ↔ Go 字符串 ----------------

// 取C字符串 把 char* 读到 NUL。手写扫描，因为不用 cgo 就没有 C.GoString。
// 上限 8MB 是护栏：指针错了也不至于把整个进程扫崩。
// 取C字符串 把 char* 读到 NUL。手写扫描，因为不用 cgo 就没有 C.GoString。
// 上限 8MB 是护栏：指针错了也不至于把整个进程扫崩。
//
// 写法说明：直接写 (*byte)(unsafe.Pointer(地址)) 会被 go vet 判 possible misuse。
// 这里改成对**局部变量**取地址（它是个真指针，vet 认可），再按 **byte 读出来。
func 取C字符串(地址 uintptr) string {
	if 地址 == 0 {
		return ""
	}
	装载 := 地址
	首 := *(**byte)(unsafe.Pointer(&装载))
	for n := 0; n < 8*1024*1024; n++ {
		if *(*byte)(unsafe.Add(unsafe.Pointer(首), n)) == 0 {
			return string(unsafe.Slice(首, n))
		}
	}
	return ""
}

func 字节指针(文本 string) (*byte, error) { return syscall.BytePtrFromString(文本) }

// ---------------- 一、打开与关闭 ----------------
// ★本节的 数据库_修改密钥、数据库_句柄值 零调用，属保留手柄 → 见文件头【保留·勿清】。

// 数据库_版本 返回 sqlite 内核版本。能打印出来说明 DLL 真被调起来了。
func 数据库_版本() string { return 取C字符串(must1(sq_库版本.Call())) }

func must1(句柄 uintptr, _ uintptr, _ error) uintptr { return 句柄 }

// 数据库_打开 明文打开。
func 数据库_打开(路径 string) error {
	指针, 错误 := 字节指针(路径)
	if 错误 != nil {
		return 错误
	}
	结果, _, _ := sq_打开库.Call(uintptr(unsafe.Pointer(指针)), uintptr(unsafe.Pointer(&数据库_句柄)))
	数据库_已开 = 0
	if int(int32(结果)) != SQLITE_OK {
		return fmt.Errorf("打开失败：%s", 数据库_错误文本())
	}
	数据库_已开 = 1
	return nil
}

// 数据库_打开加密 打开后立刻上密钥——SEE 风格要求在任何语句之前调 sqlite3_key。
func 数据库_打开加密(路径, 密钥 string) error {
	if 错误 := 数据库_打开(路径); 错误 != nil {
		return 错误
	}
	if 错误 := 数据库_设置密钥(密钥); 错误 != nil {
		数据库_关闭()
		return 错误
	}
	return nil
}

func 数据库_设置密钥(密钥 string) error {
	指针, 错误 := 字节指针(密钥)
	if 错误 != nil {
		return 错误
	}
	结果, _, _ := sq_设置密码.Call(数据库_句柄, uintptr(unsafe.Pointer(指针)), uintptr(len(密钥)))
	数据库_上次结果 = int(int32(结果))
	if 数据库_上次结果 != SQLITE_OK {
		return fmt.Errorf("设置密钥失败（%d）：%s", 数据库_上次结果, 数据库_错误文本())
	}
	return nil
}

func 数据库_修改密钥(新密钥 string) error {
	指针, 错误 := 字节指针(新密钥)
	if 错误 != nil {
		return 错误
	}
	结果, _, _ := sq_修改密码.Call(数据库_句柄, uintptr(unsafe.Pointer(指针)), uintptr(len(新密钥)))
	数据库_上次结果 = int(int32(结果))
	if 数据库_上次结果 != SQLITE_OK {
		return fmt.Errorf("改密钥失败：%s", 数据库_错误文本())
	}
	return nil
}

func 数据库_关闭() {
	if 数据库_语句 != 0 {
		sq_释放语句.Call(数据库_语句)
		数据库_语句 = 0
	}
	if 数据库_句柄 != 0 {
		sq_关闭库.Call(数据库_句柄)
		数据库_句柄 = 0
	}
	数据库_已开 = 0
}

func 数据库_是否已开() bool   { return 数据库_已开 != 0 }
func 数据库_句柄值() uintptr { return 数据库_句柄 }

// ---------------- 二、执行与查询 ----------------

// 数据库_执行 跑不需要结果的语句（建表、增删改、PRAGMA）。
func 数据库_执行(语句文本 string) error {
	指针, 错误 := 字节指针(语句文本)
	if 错误 != nil {
		return 错误
	}
	结果, _, _ := sq_执行语句.Call(数据库_句柄, uintptr(unsafe.Pointer(指针)), 0, 0, 0)
	数据库_上次结果 = int(int32(结果))
	if 数据库_上次结果 != SQLITE_OK {
		return fmt.Errorf("执行失败：%s", 数据库_错误文本())
	}
	return nil
}

// 数据库_准备 预编译。注意：全局单语句，准备下一条会自动释放上一条。
func 数据库_准备(语句文本 string) error {
	if 数据库_语句 != 0 {
		sq_释放语句.Call(数据库_语句)
		数据库_语句 = 0
	}
	指针, 错误 := 字节指针(语句文本)
	if 错误 != nil {
		return 错误
	}
	结果, _, _ := sq_预编译.Call(数据库_句柄, uintptr(unsafe.Pointer(指针)), ^uintptr(0),
		uintptr(unsafe.Pointer(&数据库_语句)), 0)
	数据库_上次结果 = int(int32(结果))
	if 数据库_上次结果 != SQLITE_OK || 数据库_语句 == 0 {
		return fmt.Errorf("预编译失败：%s", 数据库_错误文本())
	}
	return nil
}

func 数据库_绑定文本(序号 int, 文本 string) error {
	指针, 错误 := 字节指针(文本)
	if 错误 != nil {
		return 错误
	}
	结果, _, _ := sq_绑定文本.Call(数据库_语句, uintptr(序号), uintptr(unsafe.Pointer(指针)),
		uintptr(len(文本)), uintptr(SQLITE_TRANSIENT))
	if int(int32(结果)) != SQLITE_OK {
		return fmt.Errorf("绑定文本 #%d 失败：%s", 序号, 数据库_错误文本())
	}
	return nil
}

func 数据库_绑定整数(序号, 值 int) error {
	结果, _, _ := sq_绑定整数.Call(数据库_语句, uintptr(序号), uintptr(值))
	if int(int32(结果)) != SQLITE_OK {
		return fmt.Errorf("绑定整数 #%d 失败：%s", 序号, 数据库_错误文本())
	}
	return nil
}

func 数据库_绑定整数64(序号 int, 值 int64) error {
	结果, _, _ := sq_绑定整数64.Call(数据库_语句, uintptr(序号), uintptr(值))
	if int(int32(结果)) != SQLITE_OK {
		return fmt.Errorf("绑定 int64 #%d 失败：%s", 序号, 数据库_错误文本())
	}
	return nil
}

func 数据库_绑定空(序号 int) error {
	结果, _, _ := sq_绑定空值.Call(数据库_语句, uintptr(序号))
	if int(int32(结果)) != SQLITE_OK {
		return fmt.Errorf("绑定空值 #%d 失败：%s", 序号, 数据库_错误文本())
	}
	return nil
}

// 数据库_绑定字节 存 BLOB（MD5 摘要、盐这类二进制必须走这里）。
//
// ★为什么不能图省事用 绑定文本：绑定文本 内部靠 syscall.BytePtrFromString 造 char*，
// 它**遇到 0x00 就直接报错**；而 MD5/盐这类 16 字节摘要几乎必然含零字节（16 字节里
// 一个 0 的概率约 72%）。错误一旦被吞掉，BLOB 列就静默落成 NULL，表现是「存进去了但
// 永远查不到」——登录时怎么都对不上口令，现场还查不出哪里错。二进制就走二进制接口。
func 数据库_绑定字节(序号 int, 数据 []byte) error {
	if len(数据) == 0 {
		return 数据库_绑定空(序号)
	}
	结果, _, _ := sq_绑定字节.Call(数据库_语句, uintptr(序号),
		uintptr(unsafe.Pointer(&数据[0])), uintptr(len(数据)), uintptr(SQLITE_TRANSIENT))
	if int(int32(结果)) != SQLITE_OK {
		return fmt.Errorf("绑定字节 #%d（%d 字节）失败：%s", 序号, len(数据), 数据库_错误文本())
	}
	return nil
}

// 数据库_下一行 返回 true 表示取到一行，false 表示结束或出错（错没错看 数据库_上次结果）。
func 数据库_下一行() bool {
	结果, _, _ := sq_下一行.Call(数据库_语句)
	数据库_上次结果 = int(int32(结果))
	return 数据库_上次结果 == SQLITE_ROW
}

func 数据库_重置() { sq_重置语句.Call(数据库_语句) }
func 数据库_释放() {
	if 数据库_语句 != 0 {
		sq_释放语句.Call(数据库_语句)
		数据库_语句 = 0
	}
}

// ---------------- 三、取列 ----------------
// ★本节的 列数／取列名／取列类型 零调用，属保留手柄 → 见文件头【保留·勿清】。

func 数据库_列数() int {
	结果, _, _ := sq_列数.Call(数据库_语句)
	return int(int32(结果))
}

// 数据库_取列文本 列号从 0 开始。指针只在下次 step/reset/finalize 前有效，所以这里立刻拷成 Go 字符串。
func 数据库_取列文本(列 int) string {
	结果, _, _ := sq_取列文本.Call(数据库_语句, uintptr(列))
	return 取C字符串(结果)
}

func 数据库_取列名(列 int) string {
	结果, _, _ := sq_取列名.Call(数据库_语句, uintptr(列))
	return 取C字符串(结果)
}

func 数据库_取列整数(列 int) int {
	结果, _, _ := sq_取列整数.Call(数据库_语句, uintptr(列))
	return int(int32(结果))
}

func 数据库_取列整数64(列 int) int64 {
	结果, _, _ := sq_取列整数64.Call(数据库_语句, uintptr(列))
	return int64(result转有符号(结果))
}

// 数据库_取列字节 按 sqlite3_column_bytes 的长度整段拷出来。
// ★BLOB 绝不能用 数据库_取列文本 读：那个函数靠 取C字符串 遇 0x00 就停，
// 摘要里第一个零字节之后的内容会全丢——同样静默、同样难查。立刻拷成 Go 切片，
// 不指望那个指针在下次 step 后还有效。
func 数据库_取列字节(列 int) []byte {
	结果, _, _ := sq_取列文本.Call(数据库_语句, uintptr(列))
	if 结果 == 0 {
		return nil
	}
	长, _, _ := sq_列字节长度.Call(数据库_语句, uintptr(列))
	if 长 == 0 {
		return nil
	}
	装载 := 结果
	首 := *(**byte)(unsafe.Pointer(&装载))
	返回 := make([]byte, 长)
	copy(返回, unsafe.Slice(首, 长))
	return 返回
}

// result转有符号 把返回值当 64 位有符号看待（x64 上指针/整数同宽，负数要补符号）。
func result转有符号(v uintptr) int64 { return int64(v) }

func 数据库_取列类型(列 int) int {
	结果, _, _ := sq_取列类型.Call(数据库_语句, uintptr(列))
	return int(int32(结果))
}

// ---------------- 四、杂项与事务 ----------------
// ★本节的 数据库_扩展错误码 与 事务三件套 零调用，属保留手柄 → 见文件头【保留·勿清】。

func 数据库_错误码() int {
	结果, _, _ := sq_错误码.Call(数据库_句柄)
	return int(int32(结果))
}
func 数据库_扩展错误码() int {
	结果, _, _ := sq_扩展错误码.Call(数据库_句柄)
	return int(int32(结果))
}
func 数据库_错误文本() string {
	结果, _, _ := sq_错误信息.Call(数据库_句柄)
	return 取C字符串(结果)
}
func 数据库_最后行号() int64 {
	结果, _, _ := sq_最后行号.Call(数据库_句柄)
	return int64(result转有符号(结果))
}
func 数据库_变更行数() int {
	结果, _, _ := sq_变更行数.Call(数据库_句柄)
	return int(int32(结果))
}
func 数据库_上次结果值() int  { return 数据库_上次结果 }
func 数据库_事务开始() error { return 数据库_执行("BEGIN") }
// 数据库_事务提交／数据库_事务回滚 —— 2026-12-12 老板定：**留着，不是死码**。
// 全项目当下确实没有调用者（死码扫描会把它俩列出来），但它们是我们这层 SQLite 通用绑定面的
// 对称件：有 BEGIN 就该有 COMMIT／ROLLBACK，缺一口以后想包事务时就得绕过这层去手拼 SQL。
// 所以别当垃圾删——要删先问老板。
func 数据库_事务提交() error { return 数据库_执行("COMMIT") }
func 数据库_事务回滚() error { return 数据库_执行("ROLLBACK") }

// 数据库_备份 —— 未实现。.minc 有备份三件套（backup_init/step/finish），声明表里地址也取了，
// 但正确的用法要用 URI 文件名开目标库、还要处理部分备份的循环，没实测过就不塞进来。
// 真需要备份时再说，别用未验证的代码。

// ============================================================
// 五、方案 §2.1 补的两件事：全局串行锁 + pragma/开库自检
// ============================================================

// 数据库锁 —— dll 直调是「一个连接、一个全局句柄 + 一个全局语句」，而 Go 的 HTTP 是多协程。
// 两个协程同时踩 数据库_句柄 / 数据库_语句，坏法是随机的：结果串台、语句被提前释放、
// 甚至崩进程，而且十有八九复现不了。所以数据库调用必须全局串行。
//
// ★为什么不直接在每个 数据库_* 函数里 Lock/Unlock：
//
//	查询是「准备 → 绑定 → 下一行×N → 释放」一整串调用，语句状态存在全局变量里、跨调用持有。
//	逐函数加锁会让别的协程在两次 step 之间插进来把全局语句换掉——加了锁反而更错。
//	正确做法是上层用 串行执行() 把「一整段」包起来，锁的粒度＝一次完整业务操作。
//
// 用法约定（写业务代码时照此，别绕过）：
//
//	错误 := 串行执行("取会话列表", func() error { ...数据库_准备/下一行/... return nil })
var 数据库锁 sync.Mutex

// 串行执行 把一整段数据库操作串起来跑。标签只用于日志定位，不参与逻辑。
func 串行执行(标签 string, 体 func() error) error {
	数据库锁.Lock()
	defer 数据库锁.Unlock()
	if 数据库_句柄 == 0 {
		return fmt.Errorf("[%s] 数据库未打开", 标签)
	}
	错误 := 体()
	if 错误 != nil {
		return fmt.Errorf("[%s] %w（sqlite 错误码 %d）", 标签, 错误, 数据库_错误码())
	}
	return nil
}

// 数据库_设默认pragma —— 纯 Go 驱动时代这些由 database/sql 的 DSN 代劳，换成 dll 直调就得自己补。
// 漏了 WAL 的后果：写操作直接怼主库文件、读写互斥，人一多整站卡死；
// 漏了 busy_timeout 的后果：偶发 SQLITE_BUSY 直接冒到用户面前。
// 调用时机：开库并自检之后、建表之前。
func 数据库_设默认pragma() error {
	for _, 语句 := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	} {
		if 错误 := 数据库_执行(语句); 错误 != nil {
			return fmt.Errorf("设 pragma 失败 %q：%w", 语句, 错误)
		}
	}
	return nil
}

// 数据库_开库并自检 —— 打开 → 上密钥 → 跑一句 SELECT count(*) FROM sqlite_master。
// 这一句是**唯一可靠的密钥判据**：加密库拿错密钥时，sqlite3_open 和 sqlite3_key
// 都可能返回成功，直到真去读表结构才炸。所以自检不能省。
// 自检失败绝不允许「那就建个新库」——那会把用户的库当空库覆盖掉。
// 库文件形态 只读文件头 16 字节判出这个 .db 到底是明文库还是加密库。
// 为什么要专门做：配置与实际文件不符时，sqlite 只会吐一句冷冰冰的
// 「file is not a database」，看不出是自己开关错了还是文件真坏了。现在不加密、
// 以后转加密，两边对不上的场景一定会发生，这里先把话说清楚。
func 库文件形态(路径 string) string {
	文件, 错误 := os.Open(路径)
	if 错误 != nil {
		return "新建"
	}
	defer 文件.Close()
	头 := make([]byte, 16)
	总 := 0
	for 总 < 16 {
		读, 错误 := 文件.Read(头[总:])
		总 += 读
		if 错误 != nil {
			break
		}
	}
	if 总 < 16 {
		return "新建" // 零字节或截断：等于还没建过
	}
	if string(头) == "SQLite format 3\x00" {
		return "明文"
	}
	return "加密"
}

// 数据库_开库并自检 打开并实读一次 sqlite_master。★它是唯一能真正判定密钥对错的入口：
// sqlite3_open 和 sqlite3_key 对错密钥都可能返回成功，必须真去读才炸。
//
// 加密=false 时走明文库：不调 sqlite3_key，自检仍然跑（确保文件可读、不是坨垃圾）。
func 数据库_开库并自检(路径, 密钥 string, 加密 bool) error {
	形态 := 库文件形态(路径)
	要 := "明文"
	if 加密 {
		要 = "加密"
	}
	if 形态 != "新建" && 形态 != 要 {
		if 要 == "明文" {
			return fmt.Errorf("%s 是**加密库**，但配置里 加密=false。要么把 加密 改回 true，要么先转成明文库再跑（%s）", 路径, 形态)
		}
		return fmt.Errorf("%s 是**明文库**，但配置里 加密=true。需要先做「明文→加密」迁移（对明文库 open 后调 sqlite3_rekey，本 dll 已导出该符号），不要直接改开关——改完只会报 file is not a database（%s）", 路径, 形态)
	}
	if 加密 {
		if 错误 := 数据库_打开加密(路径, 密钥); 错误 != nil {
			return 错误
		}
	} else if 错误 := 数据库_打开(路径); 错误 != nil {
		return 错误
	}
	if 错误 := 数据库_准备("SELECT count(*) FROM sqlite_master;"); 错误 != nil {
		数据库_关闭()
		if 加密 {
			return fmt.Errorf("密钥不匹配或库已损坏（%s）：%w", 路径, 错误)
		}
		return fmt.Errorf("库打不开或已损坏（%s，明文模式）：%w", 路径, 错误)
	}
	if !数据库_下一行() {
		数据库_释放()
		数据库_关闭()
		return fmt.Errorf("读不到 sqlite_master 计数，库状态异常：%s", 路径)
	}
	_ = 数据库_取列整数64(0)
	数据库_释放()
	return nil
}

// 数据库_当前模式 读回 journal_mode，用于启动时把真实生效值打进日志。
// 为什么值得专门读一次：journal_mode=WAL 是持久属性，但文件被拷走、磁盘不支持、
// 或被别的程序以只读方式打开过时，设置可能静默不生效。日志里留一行真相，省一次现场排查。
func 数据库_当前模式() string {
	if 错误 := 数据库_准备("PRAGMA journal_mode;"); 错误 != nil {
		return "读取失败"
	}
	defer 数据库_释放()
	if !数据库_下一行() {
		return "读取失败"
	}
	return 数据库_取列文本(0)
}
