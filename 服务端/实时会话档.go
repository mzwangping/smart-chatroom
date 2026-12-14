// 实时会话档 —— 记住「这个会话对象的智能体此刻实际在写哪份档」，并为读它单开一道只读闸门。
//
// 为什么非要有这一层（2026-11-24 实测钉死的事实，详（原开发记录，未随仓库发布）：
//
//	服务端与 pi 各记一本账。会话 #56 起进程那一秒留下两份档：
//	  库里登记（→ 会话托管表.会话文件全名）…T02-08-43-000Z_9d20a5.jsonl   0 字节
//	  pi 实际在写（~\.pi\agent\sessions\<cwd>\）…T02-08-43-335Z_01a20b50-…  404524 字节
//	偏差 0 秒。根因：pi参数() 按 2026-11-21 定版返回 nil，没带 --session／--session-dir，
//	pi 便按自己的默认会话根另开一份；插件原先上报的「会话文件」又是我们塞给它的
//	CHATROOM_SESSION_FILE，从没问过 pi 真相——于是「查看存档」永远读到 0 字节。
//
// 现在插件每次都问 pi 本尊（ctx.sessionManager 的 getSessionFile／getSessionDir／
// getSessionId／getSessionName，源码 packages/coding-agent/src/core/session-manager.ts:245-261
// 那个 Pick 清单里都有），报上来的值记在本文件里。
//
// ★两个不能忘的语义：
// 　① 只进内存，不落库。库里的 目录树.内容 必须是相对 exe 根的形态（路径铁律 A 条，
//
//	「只拷 bin\ 就能部署」靠它），而真档路径是**这台机器此刻的事实**——换机器、换账户、
//	pi 换根它就作废。落库等于埋一颗跨机器死链，正是 11-20 定路径铁律要拆的雷。
//
// 　② 空是常态不是错。getSessionFile(): string | undefined（session-manager.ts:1156），且其注释写明
//
//	「会话里出现 user 或 assistant 消息后才真正建档，model／thinking level／system prompt 这些
//	setup 条目只留在内存」——没说过话的新会话根本没有档，等下次心跳再取就是。
package main

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 实际档情报 插件替 pi 报上来的一整套会话身份，不只是路径。
// 号与名是用来**验归属**的：光看档名对不回会话号（pi 的档名里没有 ChatAgent_<房间号>），
// 上一轮按时间猜的对照表 10 条只撞中 2 条，所以宁可多要两个字段也不猜。
type 实际档情报 struct {
	档   string // getSessionFile()，可能为空（还没落盘）
	目录  string // getSessionDir()，只读放行的依据
	号   string // getSessionId()
	名   string // getSessionName()，正常应等于服务端钉的 ChatAgent_<房间号>
	身份  string // 谁报的（排障）
	收到于 string // 我们收到这个值的时间
}

var (
	实时档锁  sync.RWMutex
	实时档表  = map[int]实际档情报{}
	上报目录集 = map[string]bool{} // pi 报过的会话目录，只读放行用
)

// 规整情报 把报来的值洗一遍：去首尾空白、路径拿真实形态、不像 jsonl 的档丢掉并警告。
// 单独拆出来是为了让 记下实时档 只剩「加锁→比旧→入账」一段，读的时候不用一边想并发一边想校验。
func 规整情报(会话号 int, 情报 实际档情报) 实际档情报 {
	情报.档 = strings.TrimSpace(情报.档)
	情报.目录 = strings.TrimSpace(情报.目录)
	if 情报.档 != "" && !strings.EqualFold(filepath.Ext(情报.档), ".jsonl") {
		警告f("会话#%d 报来的实际档不像 jsonl（%s）→ 不记，免得把「读不到」变成「读到别的东西」",
			会话号, 截(情报.档, 60))
		情报.档 = ""
	}
	if 情报.档 != "" {
		情报.档 = 真实路径(情报.档)
	}
	if 情报.目录 != "" {
		情报.目录 = 真实路径(情报.目录)
	}
	return 情报
}

// 记下实时档 收下报来的情报。没档又没目录的直接丢——记一条空记录只会让界面说「档为空」，
// 而真相是「这个进程还没到能建档的时候」，两者得能分开说。
func 记下实时档(会话号 int, 情报 实际档情报) bool {
	情报 = 规整情报(会话号, 情报)
	if 会话号 <= 0 || (情报.档 == "" && 情报.目录 == "") {
		return false
	}
	情报.收到于 = time.Now().Format("2006-01-02 15:04:05")

	实时档锁.Lock()
	defer 实时档锁.Unlock()
	旧, 有旧 := 实时档表[会话号]
	if 有旧 && 旧.档 == 情报.档 && 旧.目录 == 情报.目录 && 旧.号 == 情报.号 {
		实时档表[会话号] = 情报 // 值没变也要刷新「收到于」：它就是这条心跳的时间戳
		return false
	}
	实时档表[会话号] = 情报
	旧名 := "（没记过）"
	if 有旧 {
		旧名 = 截(filepath.Base(旧.档), 44)
		if 旧.档 == "" {
			旧名 = "（只有目录）"
		}
	}
	// 日志要能倒推：空档打 filepath.Base 会成一个孤零的「.」，目录只留末段（TempDir 就是 001 这种）
	// 等于什么都没写——这两个值正是排障时唯一能看的，一律给全路径。
	档文 := 截(情报.档, 84)
	if 情报.档 == "" {
		档文 = "（还没落盘）"
	}
	日志f("会话#%d 实际档=%s 目录=%s 号=%s 名=%s（原来 %s，报方 %s）",
		会话号, 档文, 截(情报.目录, 60), 截(情报.号, 20), 截(情报.名, 24), 旧名, 截(情报.身份, 20))
	if 情报.目录 != "" {
		上报目录集[情报.目录] = true
	}
	return true
}

// 取实时档情报 交回这个会话对象的实际档；没报过交 false。
func 取实时档情报(会话号 int) (实际档情报, bool) {
	实时档锁.RLock()
	defer 实时档锁.RUnlock()
	情报, 有 := 实时档表[会话号]
	return 情报, 有
}

// 实时档清单 给日志与 --看档 之类的排障口用，按会话号升序。
func 实时档清单() []string {
	实时档锁.RLock()
	defer 实时档锁.RUnlock()
	号s := make([]int, 0, len(实时档表))
	for 号 := range 实时档表 {
		号s = append(号s, 号)
	}
	sort.Ints(号s)
	出 := make([]string, 0, len(号s))
	for _, 号 := range 号s {
		情报 := 实时档表[号]
		档 := 情报.档
		if 档 == "" {
			档 = "（还没落盘：pi 要等第一条 user/assistant 消息才建档）"
		}
		出 = append(出, "会话#"+strconv.Itoa(号)+" "+档+" 号="+情报.号+" 名="+情报.名+
			"（收到于 "+情报.收到于+"，报方 "+截(情报.身份, 20)+"）")
	}
	return 出
}

// pi会话根 只读放行的会话目录：① pi 自己报上来的（准，最小）；② 摸出来的候选藤（兜底，
// 供上报字段还没通到的老插件版本用）。摸的藤与 插件地址.go 的 候选插件区 同一套：
// PI_CODING_AGENT_DIR → 当前用户 .pi\agent → 扫 系统盘\Users\*。
func pi会话根() []string {
	见 := map[string]bool{}
	出 := []string{}
	加 := func(目录 string) {
		目录 = strings.TrimSpace(目录)
		if 目录 == "" {
			return
		}
		落 := 真实路径(目录)
		if 息, 错 := os.Stat(落); 错 != nil || !息.IsDir() {
			return // 不存在的藤不往放行表里塞，免得日志里全是假根
		}
		if !见[落] {
			见[落] = true
			出 = append(出, 落)
		}
	}
	实时档锁.RLock()
	for 目录 := range 上报目录集 {
		加(目录)
	}
	实时档锁.RUnlock()

	猜 := func(根 string) {
		加(filepath.Join(filepath.Clean(根), "sessions"))
	}
	if 根 := os.Getenv("PI_CODING_AGENT_DIR"); 根 != "" {
		猜(根)
	}
	猜(filepath.Join(os.Getenv("USERPROFILE"), ".pi", "agent"))
	if 盘 := filepath.VolumeName(os.Getenv("SystemDrive") + string(filepath.Separator)); 盘 != "" {
		if 用s, 错 := filepath.Glob(filepath.Join(盘, "Users", "*", ".pi", "agent")); 错 == nil {
			for _, 用 := range 用s {
				猜(用)
			}
		}
	}
	return 出
}

// 作用域守卫只读 只在「读」这条路上比 放行的根() 再多认 pi 的会话目录。
// ★别把它接到任何写盘的路上：写路径跟着 放行的根() 走，
//
//	放开 pi 的配置目录等于允许别人往 pi 的插件与设置里写东西。
func 作用域守卫只读(路径 string) (string, error) {
	落, 错 := 作用域守卫(路径)
	if 错 == nil {
		return 落, nil
	}
	串 := strings.TrimSpace(路径)
	if 串 == "" {
		return "", 错
	}
	绝对 := 真实路径(串)
	for _, 根 := range pi会话根() {
		if 同或在下(绝对, 根) {
			return 绝对, nil
		}
	}
	return "", 错
}
