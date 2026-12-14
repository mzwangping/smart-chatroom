// ============================================================
// 建库 —— 方案 §2.3~§2.9 的表结构、索引、种子数据
//
// 只建 5 张表：目录树、用户、发言记录、附件、实时会话托管表。「我的总结」已抖掉（零行、零业务引用）：
// 总结就是 发言记录 里 总结=真 的那些行，字段全共用，不必再单开一张表对一份口径。
// ★旧文件头那句「不建在线表——内存表落库会被全局 DB 锁拖死且重启即废」已于 2026-11-29 被老板推翻：
// 他的口径是「把内存表改为数据库实体化」，那张表反映的是**身份与会话之间的联系**，要能在库里直接查。
// 那两条顾虑当年是真事，现在靠写法已经拆掉（口径见 会话托管.go 文件头，那里是唯一定版）：
// 只写「联系发生变化」那几个口子＋每 3 秒一轮兜底刷（不是每拍写），而且 ★写库失败只警告、
// 绝不停心跳；重启遗言由 启动洗状态 第一拍刷回 0（服务重启＝没人能证明哪个进程还活着），
// 在线与否由插件重新上报认定。★别再照旧话写「不落库」——那张表已经落了，而且判据止在问它。
//
// 三条贯穿全文件的硬规定（来自方案 §1.2 / §1.3）：
//
//	· 所有状态列 0 = 软删/不可见，1 = 正常；列表查询一律带 状态=1
//	· 目录树 ID 永不复用：软删只置 0，不回收主键
//	· 时间一律 Unix 毫秒（INTEGER）
//
// ============================================================
package main

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
)

// ---- 状态枚举（方案 §1.2 / §1.3），代码里不许再出现裸的 0/1/2/3 ----

const (
	状态删除 = 0 // 软删：所有列表查询一律排除（插件也不取；要通知插件「这条没了」用 发言已撤回）
	状态正常 = 1

	// ---- 发言记录.状态：一条发言的生命周期（老板 2026-11-21 定案）----
	//
	//	-1 发言已撤回   撤回通知行：内容=原话。★它自带新主键 ID，所以天然落进「ID > 游标」——插件必然收到这个撤回；
	//	              人不显示。用 0 传不了撤回：0 对所有查询一律排除，而旧行的状态变化
	//	              用 ID 游标根本捐不到（ID 已经在游标后面了）。
	//	 0 发言作废     原行置 0，谁都不显示。★只有自己主动置 0 才回收；总结=真 的行一律拒（豁免只有一个出口：作废发言）。
	//	 1 发言有效     刚落库、还没投给插件；插件取发言只认这一档，取走即置 2。
	//	 2 发言已投递   插件已收到，进了「放 Pi 的发言列表」，等 Pi 用——不再进增量，天然免重投。
	//	 3 发言已使用   插件回报「这条已经喂进 Pi 了」。★之后只能算“对人已撤回”，摸不回模型上下文。
	// ★「已入总结」不再占状态：它是独立一列 总结（老板 2026-11-21 定案）。
	//   收进总结的行照样可以再发送（状态置 1），两件事塞进一列就打架——
	//   用 状态=4 表达「已入总结」时，一重说就得拉回 1，钦定归属直接漂。
	//
	// ★旧枚举 发言状态撤回=2 / 总结状态归档=3 仍全库无引用（grep 只命中定义那两行）。
	//   这根轴一列只存一个事实：一条发言走到哪一步。
	发言已撤回 = -1
	发言作废  = 状态删除 // 0
	发言有效  = 状态正常 // 1
	发言已投递 = 2
	发言已使用 = 3

	// 总结 是独立一列（不是状态）：0 未被钦定 / 1 已被我收为总结——永久保留，
	// 将来清理发言一律过滤在外。★豁免只能有一个出口：所有置 0 都得走 作废发言。
	总结假 = 0
	总结真 = 1

	目录顶级  = 0 // 顶级记录 父ID=0
	节点会话  = 1 // 顶级记录「会话」的 ID
	节点主题  = 2 // 顶级记录「主题」的 ID
	节点权限  = 3 // 顶级记录「权限」的 ID
	主题未归档 = 0 // 方案 §8.1：归档为空的会话落「未归档」房
)

// ---- 建表 ----

var 建表语句 = []string{
	// 目录树：会话、主题、权限都长在这一棵树上（方案 §2.3）
	// 末列 用户ID：这一行归谁（会话归属到人），0＝不知道。
	// ★形状照运行库里已有的那份原样：`Integer Default 0`（可空）。2026-11-27 --核对 发现老板库里
	//   这一列已经手工加好了，写法就是这句；不能自作聪明改成 NOT NULL，否则新库拒 NULL、老库收 NULL，
	//   同一条 SQL 两种结果。★下面 补列定义 里同一串字面量要跟着一起改，两处漂开就是隐形坑。
	// ★反引号里每一个字都会发给 SQLite，**SQL 字符串里绝不能写 Go 注释**（// 会被当语法错）。
	`CREATE TABLE IF NOT EXISTS 目录树 (
		ID          INTEGER PRIMARY KEY,
		父ID        INTEGER NOT NULL DEFAULT 0,
		名称        TEXT    NOT NULL DEFAULT '',
		内容        TEXT    NOT NULL DEFAULT '',
		归档        INTEGER NOT NULL DEFAULT 0,
		备注        TEXT    NOT NULL DEFAULT '',
		权限        INTEGER NOT NULL DEFAULT 0,
		排序        INTEGER NOT NULL DEFAULT 0,
		最后编辑时间 INTEGER   NOT NULL DEFAULT 0,
		状态        INTEGER NOT NULL DEFAULT 1,
		用户ID       Integer Default 0
	);`,
	`CREATE INDEX IF NOT EXISTS 目录树_父级 ON 目录树(父ID, 状态);`,
	// ★目录树_会话文件唯一 已摘除（2026-12-06 老板令：会话列表退役已经决定了它的活路）。
	//   原用途：会话节点（父ID=1）的「内容」＝会话文件全名，必须唯一，是接管匹配的钥匙；且只约束
	//   未软删行，主题/权限那些顶级记录的 内容 不受影响（方案 §2.3）。
	//   摘的理由：2026-12-01 会话列表从 目录树 退役后，运行时**没有一条路径**再往 目录树 写会话节点
	//   （全仓逐条验过），这条索引在新库里约束不到任何东西；留着只会让人以为 目录树 还管会话档案
	//   的唯一性——那份职责现在只归 实时托管_档唯一（实时会话托管表）管，一处一个真相。
	//   ★只摘 DDL：本仓不发 DROP，老库里那条索引原样躺着，行为零变化（迁路径.go 搬老库不受影响）。

	// 用户（方案 §2.4）：原稿 9 列 + 本版补 盐、用户名 明文。★没有任何「在线」字段。
	`CREATE TABLE IF NOT EXISTS 用户 (
		ID          INTEGER PRIMARY KEY,
		用户名MD5   BLOB,
		用户名       TEXT    NOT NULL DEFAULT '',
		昵称        TEXT    NOT NULL DEFAULT '',
		密码MD5     BLOB,
		盐          BLOB,
		QQ          TEXT    NOT NULL DEFAULT '',
		权限        INTEGER NOT NULL DEFAULT 0,
		注册时间     INTEGER NOT NULL DEFAULT 0,
		最后在线时间  INTEGER NOT NULL DEFAULT 0,
		状态        INTEGER NOT NULL DEFAULT 1
	);`,
	`CREATE UNIQUE INDEX IF NOT EXISTS 用户_用户名唯一 ON 用户(用户名MD5);`,

	// 发言记录（方案 §2.5）。★就记五件事：谁（用户ID）、哪个会话、哪个主题、什么时候、说了什么
	// （加主键与两根流程轴 状态/总结）。发言人类型／类型／扩展／流水号／会话序号 已于 11-23 删除。
	`CREATE TABLE IF NOT EXISTS 发言记录 (
		ID        INTEGER PRIMARY KEY,
		会话ID    INTEGER NOT NULL,
		主题ID    INTEGER NOT NULL DEFAULT 0,
		内容      TEXT    NOT NULL DEFAULT '',
		标题      TEXT    NOT NULL DEFAULT '',
		排序      INTEGER NOT NULL DEFAULT 0,
		时间      INTEGER NOT NULL DEFAULT 0,
		状态      INTEGER NOT NULL DEFAULT 1,
		用户ID     INTEGER NOT NULL DEFAULT 0,
		总结      INTEGER NOT NULL DEFAULT 0
	);`,
	`CREATE INDEX IF NOT EXISTS 发言_会话时间线 ON 发言记录(会话ID, 状态);`,
	`CREATE INDEX IF NOT EXISTS 发言_ID ON 发言记录(ID);`,
	`CREATE INDEX IF NOT EXISTS 发言_主题 ON 发言记录(主题ID, 状态);`,

	// 总结不再单开表（2026-11-21 删 我的总结）：总结就是 发言记录 里 总结=真 的那些行，
	// 内容／时间／状态 全共用一套口径——少一张表就少一处对不齐。

	// 附件（方案 §2.7）
	`CREATE TABLE IF NOT EXISTS 附件 (
		ID       INTEGER PRIMARY KEY,
		发言ID   INTEGER NOT NULL DEFAULT 0,
		会话ID    INTEGER NOT NULL DEFAULT 0,
		原始文件名 TEXT    NOT NULL DEFAULT '',
		相对路径   TEXT    NOT NULL DEFAULT '',
		字节数    INTEGER NOT NULL DEFAULT 0,
		SHA256   TEXT    NOT NULL DEFAULT '',
		MIME     TEXT    NOT NULL DEFAULT '',
		上传人    INTEGER NOT NULL DEFAULT 0,
		时间      INTEGER NOT NULL DEFAULT 0,
		状态      INTEGER NOT NULL DEFAULT 1
	);`,
	`CREATE INDEX IF NOT EXISTS 附件_发言 ON 附件(发言ID, 状态);`,
	`CREATE INDEX IF NOT EXISTS 附件_哈希 ON 附件(SHA256);`,
}

// ── 实时会话托管表（老板 2026-11-29：「把内存表改为数据库实体化」，又令「功能全转过来」）──
//
// ★列只在这一处定一份。这张表要同时出现在四个地方：建表 DDL、启动自检、老库补列、
// 读写那套 SQL——手写四份迟早对不齐（同内容顶回 那次占位符错位就是同一类错），
// 所以 DDL／补列／自检／绑定 全部从下面这张 托管表列 长出来。
//
// 前 13 列是老板 2026-11-25 给的清单（会话名称＝目录树.名称、主题ID＝目录树.归档、
// 会话文件全名＝目录树.内容、智能体类型＝目录树.备注），第 14 列 状态 是他 11-29 追加的。
// ★★就这 13 列：「不过度发挥，数据库里不多建表，不多写字段」（老板 2026-11-29）。
//
// ★会话ID 已从建表里摘除（老板 2026-12-01 定）：会话号就是本表主键 ID，不再养第二把号。
//   老库里那一列存量不动（本切片只负责“缺了就 ALTER 上来”，不负责删），新库里不会再长出来。
type 托管列定义 struct {
	名  string
	定义 string // SQL 类型与默认值，★逐字进入 DDL 与 ALTER TABLE ADD COLUMN
	可写 bool   // false＝**整行 UPSERT 不许带这一列**（不是「谁也不许改它」）。
	// ★只有 状态 一列是 false，而那句「程序只读、归老板维护」的旧写法把两个人带沟里去了（2026-12-03）：
	//   老板手工维状态的是 **发言记录.状态**（-1 撤回／0 作废／1 有效／2 已投递），不是这张表的 状态。
	//   这一列是「有效行」闸口（0=作废、>0=有效），它**就是程序在维**：启动清理、接管作废、
	//   重新认领复位在册、空槽回收，全是它的定点 UPDATE。false 只拦一件事：整行写会拿内存零值
	//   把 状态>0 抹回 0（内存里 Go 零值就是 0），所以它不进 托管SET子句／写托管行 那堆可写列。
}

var 托管表列 = []托管列定义{
	{"选中", "INTEGER NOT NULL DEFAULT 0", true},
	{"用户ID", "INTEGER NOT NULL DEFAULT 0", true},
	{"Pid", "INTEGER NOT NULL DEFAULT 0", true},
	{"身份", "TEXT NOT NULL DEFAULT ''", true},
	{"会话名称", "TEXT NOT NULL DEFAULT ''", true},
	{"主题ID", "INTEGER NOT NULL DEFAULT 0", true},
	{"主题名称", "TEXT NOT NULL DEFAULT ''", true},
	{"会话文件全名", "TEXT NOT NULL DEFAULT ''", true},
	{"智能体类型", "TEXT NOT NULL DEFAULT ''", true},
	{"智能体状态", "INTEGER NOT NULL DEFAULT 0", true}, // 0 掉线 / 1 空闲 / 2 忙 / 3 等待审核
	{"接收时间", "INTEGER NOT NULL DEFAULT 0", true}, // ★只用于"它多久没说话了"（老板 2026-12-02 定）
	// 上下文使用：插件每拍带回的上下文占用，形如「70.3%/268k」（百分比/已用 token）。
	// ★老板 2026-12-06 点名要这一列，并要它显示在左栏第二行；数据源是 pi 的 ctx.getContextUsage()。
	//   它是"最新值"不是事件流：与 接收时间 同性质，每拍盖一次，重启后拿库里那份接着显示。
	// ★★不进「整行写」那堆列（与 状态 同手法）：这一列只在库里有，内存记录里没人维护——
	//   进可写列就是每轮整行写拿内存零值把它抹空（实测被跳过的测试拓住了这一刀）。
	//   写它只有一条路：上下文使用落库 那条定点 UPDATE（按 身份、空串不写）。
	{"上下文使用", "TEXT NOT NULL DEFAULT ''", false},
	// 等候时间：这一行那个智能体「正在等结果、已经等了多久」（毫秒），插件每拍带回。
	// ★老板 2026-12-06 点名要这一列：pi 界面上一行末尾那个 `Elapsed 4m 55s` 就是它——工具／子任务
	//   在跑、结果还没回来。这段时间**没有上限**（等一条 4 分钟的编译、等一个没人点的权限门，
	//   都可能「就是永远」），而 智能体状态=2 忙 只说得出“在忙”、说不出“卡了多久”，所以拿它入档。
	// ★与 上下文使用 同性质：是「最新值」不是事件流，每拍盖一次；0 是真值（当下没在等），必须写得回去。
	// ★同样不进可写列（与 状态／上下文使用 一个手法）：内存载体里这一格没人每拍维，进整行写就是
	//   每轮拿零值把它抹掉。写它只有一条路：等候时间落库 那条定点 UPDATE。
	{"等候时间", "INTEGER NOT NULL DEFAULT 0", false},
	// 首连时间：这一行**第一次进表**的时刻，建行写一次、之后谁都不许再改（老板 2026-11-29 定）。
	// ★左栏“谁先进来谁在前”就排它。不要拿 接收时间 排：那列每拍上报都刷（探测一条 里的
	//   通道赦免 拿它判活），拿它排序等于把整列每 5 秒重排一回，界面上一行的位置不停换就是这个。
	// ★为什么不让 接收时间 改成一次写定：它正被拿去赦免误判（内核探不到但通道还在跳时先别判死），
	//   改成首次值会恒判“通道已停”，“pi 活着却不在线”那个老症状就回来了。
	// ★建表、启动自检、老库 ALTER 三处都由本切片自动生成（托管表DDL / init 里 表必要列 / 托管表补列），
	//   所以加列只改这一行，老库编译重启一次就长出来，不要求人重建库。
	{"首连时间", "INTEGER NOT NULL DEFAULT 0", true},
	// 状态：0=作废、>0=有效、默认 0。★不进「整行写」那堆列：一轮整行写就会拿内存零值把 状态>0 抹回 0。
	// ★但它由**程序的定点 UPDATE 维护**（不是人工维护）：启动洗状态顺带清钉在作废行上的 选中、
	//   接管把无档原行置 0、同一身份重新认领时 上报落库 刷回 1、找空槽／写进空槽 拿它回收。
	//   新行必须显式给 1（写托管行 的 INSERT 写死 状态=1）：默认值是 0，不给就是建一行作废行。
	// 与 智能体状态 是两回事，别看到两个「状态」就当同一个。
	{"状态", "INTEGER NOT NULL DEFAULT 0", false},
	// ★就这 16 列，不多写。老板 2026-11-29 先说死了：不过度发挥、库里不多建表不多写字段；
	//   同一天又为 首连时间 亲手破了这一条（原话：「如果要留判活的功能，就再加一个字段:首连时间」）。
	//   ★除这一列之外，再加字段得先有同样的明确授权。
	// 只在内存里的那几个计数器（建立时间）★不进表：它们是进程内的
	// 防抖量，重启归零才对；而且查过读侧，界面一个都没在读，日志里有。
}

// 托管表名 表名只在这一处写死。
const 托管表名 = "实时会话托管表"

// 托管列名们 取列名：只可写=true 是程序写库那批（不含 状态），false 是全部列（读用）。
func 托管列名们(只可写 bool) []string {
	名 := []string{}
	for _, 项 := range 托管表列 {
		if !只可写 || 项.可写 {
			名 = append(名, 项.名)
		}
	}
	return 名
}

// 托管表DDL 建表加索引（全是 IF NOT EXISTS，对老库幂等，还能把这张新表补上）。
// 它不写进 建表语句 那个切片，而是在 建库表／补索引 里接在后面跑——列名由 托管表列 生成，
// 不能拿反引号写死。
func 托管表DDL() []string {
	列 := []string{"ID INTEGER PRIMARY KEY"}
	for _, 项 := range 托管表列 {
		列 = append(列, 项.名+" "+项.定义)
	}
	return []string{
		"CREATE TABLE IF NOT EXISTS " + 托管表名 + " (\n\t" + strings.Join(列, ",\n\t") + "\n);",
		// 一份**具体档**只占一行：唯一性只钉真正的 .jsonl 档名。
		// ★不能写 WHERE 会话文件全名 <> ''：新进程注册时那一列填的是会话目录（还没具体文件），
		//   好几个进程会同一个值，钉上就把第二个进程直接挡在库外（老板 2026-12-01 第一步）。
		//   没定具体档的那批靠 身份 认（下面那条 身份唯一）。
		"CREATE UNIQUE INDEX IF NOT EXISTS 实时托管_档唯一 ON " + 托管表名 + "(会话文件全名) WHERE 会话文件全名 LIKE '%.jsonl';",
		// 一个身份也只占一行：同身份挂两条会话就是两个智能体，那正是 清同身份异会话 要堵的事
		"CREATE UNIQUE INDEX IF NOT EXISTS 实时托管_身份唯一 ON " + 托管表名 + "(身份) WHERE 身份 <> '';",
		"CREATE INDEX IF NOT EXISTS 实时托管_状态 ON " + 托管表名 + "(智能体状态, ID);",
		// 选中 是全表至多一行的那一格，滚屏闸门与无档发言的收件判定都要问它，不能全扫
		"CREATE INDEX IF NOT EXISTS 实时托管_选中 ON " + 托管表名 + "(选中);",
	}
}

// 托管表补列 把这张表每一列都登记成"缺了就 ALTER 上来"。
// ★为什么全列都登记、不只登记新增的：建表是 IF NOT EXISTS，库里已经有一张半旧的表时它什么都不做；
// 只登新列就会变成"旧列缺了直接拒启"，那就不叫编译重启一次就一致。已有行取默认值。
func 托管表补列() []补列项 {
	补 := []补列项{}
	for _, 项 := range 托管表列 {
		补 = append(补, 补列项{表: 托管表名, 列: 项.名, 定义: 项.定义})
	}
	return 补
}

// 表清单 供启动自检用。
var 表清单 = []string{"目录树", "用户", "发言记录", "附件", "实时会话托管表"}

// 表必要列 供启动自检用：缺列就直接报错，别等跑到一半崩。
var 表必要列 = map[string][]string{
	"目录树":  {"ID", "父ID", "名称", "内容", "归档", "备注", "权限", "排序", "最后编辑时间", "状态", "用户ID"},
	"用户":   {"ID", "用户名MD5", "用户名", "昵称", "密码MD5", "盐", "权限", "注册时间", "最后在线时间", "状态"},
	"发言记录": {"ID", "会话ID", "主题ID", "内容", "标题", "时间", "状态", "用户ID", "总结"},
	"附件":   {"ID", "发言ID", "会话ID", "相对路径", "SHA256", "时间", "状态"},
	// 实时会话托管表 的必备列由 托管表列 生成（init 里填）——就是它那 22 列，不拄第二份。
}

// 补列定义 老库升级要加的列：缺哪列补哪列。★类型写死在表里、不去猜：猜错会把已有数据
// 补列项 一条"缺了就 ALTER 上来"的登记。★命名结构而不匿名：托管表补列() 要返回同一种东西。
type 补列项 struct{ 表, 列, 定义 string }

var 补列定义 = append([]补列项{
	{"发言记录", "总结", "INTEGER NOT NULL DEFAULT 0"},
	// 目录树.用户ID：会话归属到人。没这一列的库会被 检查表齐全 拦住「目录树 缺列 用户ID」而拒启。
	// ★形状与上面建表语句逐字相同（Integer Default 0，可空），不许只改一处。
	{"目录树", "用户ID", "Integer Default 0"},
	// 标题 只给「我标记出来的总结」用（老板 2026-11-23 定：总结要有标题，保存时与主题一起写）。
	// 普通发言永远留空——不拿它塞别的意思，所以给空串默认值就是安全的。
	{"发言记录", "标题", "TEXT NOT NULL DEFAULT ''"},
}, 托管表补列()...)

// init 把 实时会话托管表 的必备列填进自检表——同样从 托管表列 生成，不拄第二份列名。
func init() { 表必要列[托管表名] = 托管列名们(false) }

// 全部DDL 写死的那几张老表 ＋ 由 托管表列 生成的 实时会话托管表（建表＋索引）。
// 建库表 与 补索引 都跑这一份，两边不会一个跑得到、一个跑不到。
func 全部DDL() []string { return append(append([]string{}, 建表语句...), 托管表DDL()...) }

// 补列 把 补列定义 里缺的列 ALTER 上来。2026-11-21 之前建的老库没有 总结 列，
// 没这一步就会被 检查表齐全 拦住「发言记录 缺列 总结」而拒启。已存在就什么都不做，
// 所以每次启动跑一遍是安全的（也不能删：删了下次换老库又拦）。
func 补列() error {
	return 串行执行("补列", func() error {
		for _, 项 := range 补列定义 {
			if !表在不在(项.表) {
				continue // 表都还没建（新库）：建表语句里已经带着这一列了
			}
			if _, 在 := 列集合(项.表)[项.列]; 在 {
				continue
			}
			语句 := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s;", 项.表, 项.列, 项.定义)
			if 错误 := 数据库_执行(语句); 错误 != nil {
				return fmt.Errorf("补列 %s.%s 失败：%v", 项.表, 项.列, 错误)
			}
			日志f("已给 %s 补上缺失的列：%s %s（老库升级）", 项.表, 项.列, 项.定义)
		}
		return nil
	})
}

// 补索引 把 建表语句 里那几条 CREATE INDEX 再跑一遍（全是 IF NOT EXISTS，幂等）。
//
// ★为什么跑完 建库表 还要再跑一次：顺序是 建库表 → 补列，而索引可以引用刚补上来的列——
// 库里躺着半旧的表时，那句 CREATE INDEX 会因为列还不存在当场失败，把整个启动顶死；
// 补完列再跑一遍就追平了。★不另写一份索引定义：跑的还是 建表语句 那同一份，两处写法迟早漂开。
func 补索引() error {
	return 串行执行("补索引", func() error {
		for _, 语句 := range 全部DDL() {
			头 := 压缩空白(语句)
			if !strings.HasPrefix(头, "CREATE") || !strings.Contains(头, " INDEX ") {
				continue // 建表语句本身不重跑（IF NOT EXISTS 空跑也无意义）：这里只补索引
			}
			if 错误 := 数据库_执行(语句); 错误 != nil {
				return fmt.Errorf("补索引失败：%v\n语句：%s", 错误, 压缩空白(语句))
			}
		}
		return nil
	})
}

// 建库表 逐条跑 DDL。DDL 无参数，用 数据库_执行 最直白。
func 建库表() error {
	return 串行执行("建库表", func() error {
		for _, 语句 := range 全部DDL() { // ★含由 托管表列 生成的 实时会话托管表，不只是写死的那几张
			if 错误 := 数据库_执行(语句); 错误 != nil {
				return fmt.Errorf("建表失败：%v\n语句：%s", 错误, 压缩空白(语句))
			}
		}
		// ★换库就把在途账清掉（发言状态.go 的 在途投递）：这本账按 发言记录.ID 记，而 ID 是
		//   「当前这个库」里的编号。换库、恢复备份、开测试库 都会让 ID 从头重发，不清就会拿旧库的
		//   ID 挡住新库里同号码的发言，表现是「投给插件 一条也不投」（2026-12-01 全量测试当场抓到）。
		在途投递 = map[string]在途一条{}
		return nil
	})
}

// 检查表齐全 逐表核对必要列是否存在，返回缺漏描述（空切片＝通过）。
func 检查表齐全() []string {
	var 问题 []string
	错误 := 串行执行("检查表", func() error {
		for _, 表 := range 表清单 {
			存在 := 表在不在(表)
			if !存在 {
				问题 = append(问题, 表+" 表不存在")
				continue
			}
			有的 := 列集合(表)
			for _, 列 := range 表必要列[表] {
				if _, 在 := 有的[列]; !在 {
					问题 = append(问题, fmt.Sprintf("%s 缺列 %s", 表, 列))
				}
			}
		}
		return nil
	})
	if 错误 != nil {
		问题 = append(问题, 错误.Error())
	}
	return 问题
}

func 表在不在(表 string) bool {
	if 数据库_准备("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?;") != nil {
		return false
	}
	defer 数据库_释放()
	数据库_绑定文本(1, 表)
	if !数据库_下一行() {
		return false
	}
	return 数据库_取列整数(0) > 0
}

func 列集合(表 string) map[string]bool {
	有的 := map[string]bool{}
	if 数据库_准备(fmt.Sprintf("PRAGMA table_info(%s);", 表)) != nil {
		return 有的
	}
	defer 数据库_释放()
	for 数据库_下一行() {
		有的[数据库_取列文本(1)] = true
	}
	return 有的
}

// ---- 种子数据（幂等：已存在就跳过，反复启动不加重复记录）----

// 种初始数据 建三条顶级记录、两个主题、首个管理员。
// 首个管理员必须能自举出来：库里没账号又没人能登录，等于把自己锁在门外。
func 种初始数据(首个用户名, 首个密码, 首个昵称 string) error {
	现在 := 现在毫秒()
	return 串行执行("种初始数据", func() error {
		for _, 项 := range []struct {
			ID int
			名称 string
		}{
			{节点会话, "会话"},
			{节点主题, "主题"},
			{节点权限, "权限"},
		} {
			if 计数("目录树", "ID="+数字(项.ID)) == 0 {
				if 错误 := 插目录(项.ID, 目录顶级, 项.名称, "", "", 0, int64(项.ID), 现在); 错误 != nil {
					return 错误
				}
			}
		}
		for _, 名称 := range []string{"智能聊天", "梦中缘编程"} {
			if 计数("目录树", fmt.Sprintf("父ID=%d AND 名称='%s' AND 状态=%d", 节点主题, 名称, 状态正常)) == 0 {
				if 错误 := 插目录(0, 节点主题, 名称, "", "", 0, 0, 现在); 错误 != nil {
					return 错误
				}
			}
		}
		if 计数("用户", "状态="+数字(状态正常)) == 0 {
			账号 := strings.TrimSpace(首个用户名)
			口令 := strings.TrimSpace(首个密码)
			if 账号 == "" {
				return fmt.Errorf("库里没有任何账号，又没配 首个用户名，等于自锁。请在 聊天室配置.txt 里配 首个用户名/首个密码")
			}
			if 口令 == "" {
				口令 = 账号 // 首次启动偷懒没配密码时，至少别建出一个空密码账号
			}
			昵称 := strings.TrimSpace(首个昵称)
			if 昵称 == "" {
				昵称 = 账号
			}
			号, 错误 := 建用户(账号, 昵称, 口令, 全部权限位, 现在)
			if 错误 != nil {
				return 错误
			}
			日志f("已自举首个管理员：ID=%d 用户名=%s（请尽快改密码）", 号, 账号)
		}
		return nil
	})
}

// 插目录 插一条目录树记录。ID 传 0 表示自增。
func 插目录(ID, 父ID int, 名称, 内容, 备注 string, 归档, 排序 int64, 现在 int64) error {
	if ID > 0 {
		return 执行插入(`INSERT INTO 目录树 (ID,父ID,名称,内容,归档,备注,权限,排序,最后编辑时间,状态)
			VALUES (?,?,?,?,?,?,0,?,?,1);`,
			ID, 父ID, 名称, 内容, 归档, 备注, 排序, 现在)
	}
	return 执行插入(`INSERT INTO 目录树 (父ID,名称,内容,归档,备注,权限,排序,最后编辑时间,状态)
		VALUES (?,?,?,?,?,0,?,?,1);`,
		父ID, 名称, 内容, 归档, 备注, 排序, 现在)
}

// 执行插入 绑定参数并跑完 INSERT/UPDATE/DELETE。
// 为什么要这个助手：列数不同的两条语句手写绑定序号极易错位（少一列就整体往后串，
// 写进去的是脏数据而不是报错，最难查）。把绑定表交给助手按位对位，错不了。
func 执行插入(语句 string, 绑定 ...any) error {
	if 错误 := 数据库_准备(语句); 错误 != nil {
		return 错误
	}
	defer 数据库_释放()
	for 位, 值 := range 绑定 {
		序号 := 位 + 1
		var 错误 error
		switch 具体 := 值.(type) {
		case int:
			错误 = 数据库_绑定整数64(序号, int64(具体))
		case int64:
			错误 = 数据库_绑定整数64(序号, 具体)
		case uint64:
			错误 = 数据库_绑定整数64(序号, int64(具体))
		case string:
			错误 = 数据库_绑定文本(序号, 具体)
		case []byte:
			错误 = 数据库_绑定字节(序号, 具体)
		default:
			return fmt.Errorf("绑定参数 #%d 类型不支持：%T", 序号, 值)
		}
		if 错误 != nil { // 绑定失败必须往上抛：吞掉就会静默插 NULL，表现是「存进去了但永远查不到」
			return 错误
		}
	}
	if 数据库_下一行() {
		return fmt.Errorf("这条语句不该返回行：%s", 压缩空白(语句))
	}
	if 结果 := 数据库_上次结果值(); 结果 != 101 /*SQLITE_DONE*/ {
		return fmt.Errorf("执行失败（结果码 %d）：%s", 结果, 数据库_错误文本())
	}
	return nil
}

// 计数 统计某表某条件下的行数。条件必须由代码拼（不接受外部输入）。
func 计数(表, 条件 string) int {
	if 数据库_准备(fmt.Sprintf("SELECT count(*) FROM %s WHERE %s;", 表, 条件)) != nil {
		return -1
	}
	defer 数据库_释放()
	if !数据库_下一行() {
		return -1
	}
	return 数据库_取列整数(0)
}

// ---- 口令 ----

const 口令迭代次数 = 10000 // MD5 强度弱是既定规格，加盐 + 多轮是最低成本的补救

// 全部权限位 首个管理员用（方案 §1.4 位表）。
const 全部权限位 = uint64(1 | 2 | 4 | 8 | 16 | 32)

// 口令摘要 盐 + 口令 迭代 MD5 16 字节。密码区分大小写，只有用户名做大小写归一。
//
// 诚实说明：MD5 强度弱是既定规格，加盐 + 迭代只是抬高离线碰撞/爆库的成本，
// 不改变它弱的事实。风险已记在方案 §5.7／风险清单里。
func 口令摘要(口令 string, 盐 []byte) []byte {
	和 := md5.Sum(append([]byte{}, append(盐, []byte(口令)...)...))
	for i := 1; i < 口令迭代次数; i++ {
		和 = md5.Sum(append(append([]byte{}, 盐...), 和[:]...))
	}
	return 和[:]
}

func 用户名键(用户名 string) []byte {
	和 := md5.Sum([]byte(strings.ToLower(strings.TrimSpace(用户名))))
	return 和[:]
}

// 取用户口令记录 按用户名读出 盐 与 存库摘要，供登录校验与人工核对。
func 取用户口令记录(用户名 string) (用户ID int64, 盐 []byte, 存库摘要 []byte, 找到 bool) {
	if 数据库_准备("SELECT ID, 盐, 密码MD5 FROM 用户 WHERE 用户名MD5=? AND 状态=1;") != nil {
		return 0, nil, nil, false
	}
	defer 数据库_释放()
	if 错误 := 数据库_绑定字节(1, 用户名键(用户名)); 错误 != nil {
		return 0, nil, nil, false
	}
	if !数据库_下一行() {
		return 0, nil, nil, false
	}
	用户ID = 数据库_取列整数64(0)
	盐 = 数据库_取列字节(1)
	存库摘要 = 数据库_取列字节(2)
	return 用户ID, 盐, 存库摘要, true
}

// 校验口令 登录用的唯一入口。故意不区分「没这个用户名」与「口令不对」——
// 区分了等于把有效用户名名单白送出去。
func 校验口令(用户名, 口令 string) (int64, bool) {
	用户ID, 盐, 存库, 找到 := 取用户口令记录(用户名)
	if !找到 || len(盐) == 0 || len(存库) == 0 {
		return 0, false
	}
	return 用户ID, 恒时比较(存库, 口令摘要(口令, 盐))
}

// 改口令 设新口令并**同时换新盐**。
// 为什么连盐一起换：旧盐已经在磁盘上曝过（尤其现在是明文库），换人不换盐等于只换了密码没换锁芯。
func 改口令(用户名, 新口令 string) error {
	新口令 = strings.TrimSpace(新口令)
	if 新口令 == "" {
		return fmt.Errorf("新口令为空，不写——写进去就是个空密码账号")
	}
	用户ID, _, _, 找到 := 取用户口令记录(用户名)
	if !找到 {
		return fmt.Errorf("库里找不到用户：%s", 用户名)
	}
	随机, 错误 := 随机密钥hex(16)
	if 错误 != nil {
		return 错误
	}
	盐, 错误 := hex.DecodeString(随机)
	if 错误 != nil {
		return 错误
	}
	摘要 := 口令摘要(新口令, 盐)
	if 错误 := 串行执行("改口令", func() error {
		return 执行插入(`UPDATE 用户 SET 盐=?, 密码MD5=? WHERE ID=?;`, 盐, 摘要, 用户ID)
	}); 错误 != nil {
		return 错误
	}
	日志f("口令已重置：用户 %s（ID=%d）", 用户名, 用户ID)
	日志f("  新盐       = %s", strings.ToUpper(随机))
	日志f("  新密码MD5  = %s", strings.ToUpper(hex.EncodeToString(摘要)))
	if 回读ID, 通过 := 校验口令(用户名, 新口令); !通过 { // 写完立即拿新口令验一遗：错一个字母当场知道，不用等登录失败才发现
		return fmt.Errorf("改完用新口令回读竟然验不过（ID=%d）——这个口令现在登录不了，别关窗口", 回读ID)
	}
	日志f("  回读校验：通过，新口令能登录")
	return nil
}

// 恒时比较 逐字节比完不提前返回，避免用时旁侧信道推摘要。
func 恒时比较(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	差 := 0
	for i := range a {
		差 |= int(a[i]) ^ int(b[i])
	}
	return 差 == 0
}

// 建用户 用户名唯一；权限位图见方案 §1.4。
func 建用户(用户名, 昵称, 口令 string, 权限位图 uint64, 现在 int64) (int64, error) {
	盐 := make([]byte, 16)
	随机, 错误 := 随机密钥hex(16)
	if 错误 != nil {
		return 0, 错误
	}
	if b, 错误 := hex.DecodeString(随机); 错误 == nil {
		copy(盐, b)
	}
	用户名 = strings.ToLower(strings.TrimSpace(用户名))
	if 用户名 == "" {
		return 0, fmt.Errorf("用户名不能为空")
	}
	if 计数("用户", "用户名MD5="+blob字面(用户名键(用户名))) > 0 {
		return 0, fmt.Errorf("用户名已存在：%s", 用户名)
	}
	if 错误 := 执行插入(`INSERT INTO 用户 (用户名MD5, 用户名, 昵称, 密码MD5, 盐, QQ, 权限, 注册时间, 最后在线时间, 状态)
		VALUES (?,?,?,?,?,'',?,?,?,1);`,
		用户名键(用户名), 用户名, 昵称, 口令摘要(口令, 盐), 盐, int64(权限位图), 现在, 现在); 错误 != nil {
		return 0, fmt.Errorf("建用户失败：%w", 错误)
	}
	return 数据库_最后行号(), nil
}

// blob字面 把字节拼成 SQL 字面量，仅用于内部拼查询条件（不接外部输入）。
func blob字面(数据 []byte) string {
	var b strings.Builder
	b.WriteString("X'")
	for _, c := range 数据 {
		fmt.Fprintf(&b, "%02X", c)
	}
	b.WriteString("'")
	return b.String()
}

func 数字(v any) string { return fmt.Sprint(v) }

func 压缩空白(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
