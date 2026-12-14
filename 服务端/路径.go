// 路径边界 —— 全项目"会话存档路径"的唯一进出闸门。
//
// 为什么非有这一层不可（2026-11-20 定）：
//
//	① 工程要从 <新版工程目录> 更名为 <旧工程目录>，代码必须扛得住改名。
//	② 部署正式版**只拷 bin\ 的内容**，运行根就是 exe 所在目录（os.Executable() 的 Dir）。
//	   凡库里存了越出 bin\ 的路径，换一台机器就是一条死会话。
//	③ 真库实测（改名之前查的）：目录树.内容 28 行里 23 行存的是绝对路径，形如
//	   <新版工程目录>\bin\sessions\2026-…jsonl —— 目录一改名，左栏、接管、
//	   唯一索引三样一起废。这就是"改名就死"的真凶。
//
// 所以定死三条：
//
//	A. **入库与内存表只存相对 exe 根的路径**，一律反斜杠，例如 sessions\2026-…jsonl。
//	   这是唯一的真相源：接管规则(1)(2)(3)(5)、目录树_会话文件唯一 索引，全都比这个串。
//	B. **只在起进程那一刻展开成绝对**（pi 的 --session 必须绝对，见 会话启动.go 的实测教训），
//	   而且展开必须用 exe 根拼，★绝不用 filepath.Abs(相对)：Abs 拿的是服务端进程的 cwd，
//	   服务模式下 cwd 是 C:\Windows\System32，会拼出一个根本不存在的 C:\Windows\System32\sessions\…
//	C. **越出 exe 根的一律拒绝**（Rel 结果以 ".." 开头）。宁可当场报错，也不能让一条
//	   ..\客户端\… 或 C:\Users\… 进库 —— 那等于给"只拷 bin\"的部署埋一颗定时炸弹。
//
// 密钥区是**故意**留在 bin\ 之外的（方案 §2.2 守卫①：防只拷 bin\ 时把密钥一起发出去），
// 它走 密钥区.go 自己的解析与守卫，不归本文件管，也不许被本文件的规则误伤。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	exe根缓存  string
	exe根缓存锁 sync.Once
)

// exe根 就是部署形态里的运行根：<exe 所在目录>，正式版即 bin\。
// 一切路径从这里推导，禁止相对路径（服务的工作目录是 C:\Windows\System32，编译环境说明铁律）。
func exe根() string {
	exe根缓存锁.Do(func() {
		可执行, 错误 := os.Executable()
		if 错误 != nil {
			致命("取不到自身路径，无法确定运行根：%v", 错误)
		}
		exe根缓存 = filepath.Dir(可执行)
	})
	return exe根缓存
}

// 归一存档路径 把任何形态的存档路径（库里的历史绝对串、插件上报的绝对串、相对串）
// 统一成"相对 exe 根、反斜杠"的内部形态。越出 exe 根直接报错，不静默放过。
//
// 空串原样返回空串：还没定档的会话（接管规则 2 要回填的那种）本来就该是空。
func 归一存档路径(原始 string) (string, error) {
	串 := strings.TrimSpace(原始)
	if 串 == "" {
		return "", nil
	}
	绝对, 错误 := 展开存档路径(串) // 已经是绝对的它会原样回来
	if 错误 != nil {
		return "", 错误
	}
	相对, 错误 := filepath.Rel(exe根(), 绝对)
	if 错误 != nil {
		return "", fmt.Errorf("算不出相对运行根的路径（%s）：%w", 串, 错误)
	}
	相对 = filepath.ToSlash(相对)
	if 相对 == ".." || strings.HasPrefix(相对, "../") {
		return "", fmt.Errorf("会话存档越出运行根 %s，拒绝入库：%s", exe根(), 串)
	}
	return filepath.ToSlash(相对), nil
}

// 归服务端管吗 这个路径（会话档、插件报的 session-dir、或它的当前工作目录）在不在
// 运行根管得到的范围内。判据就一句：归一得过来就算归我们管，归不过来就算不归。
//
// ★它是「真外部接入」的唯一判据（老板 2026-11-30 定）：上报来的 session-dir 不是服务端这一扢，
//
//	那种进程才是外人。以前「外部接入」只是“没认上归属”的兑底标签，谁点「＋」起的一旦
//	没对上账就被胡乱挂上，看着像外人、其实是自己人。
func 归服务端管吗(原始 string) bool {
	相对, 错误 := 归一存档路径(原始)
	return 错误 == nil && 相对 != ""
}

// 展开存档路径 相对 → 绝对（相对 exe 根）。已经是绝对路径的原样规范化返回，
// 为的是让老库里的历史绝对串在迁移跑之前也能正常起进程，不至于半死半活。
//
// ★绝不用 filepath.Abs：它按当前进程 cwd 解析，服务模式下的 cwd 是 C:\Windows\System32。
func 展开存档路径(相对 string) (string, error) {
	串 := strings.TrimSpace(filepath.ToSlash(相对))
	if 串 == "" {
		return "", fmt.Errorf("会话存档路径为空")
	}
	if filepath.IsAbs(filepath.FromSlash(串)) || len(串) >= 2 && 串[1] == ':' {
		return filepath.Clean(filepath.FromSlash(串)), nil
	}
	合并 := filepath.Join(exe根(), filepath.FromSlash(串))
	// Join 已经把 .. 折叠掉了，这里再确认折叠完还在运行根内：防止 sessions\..\..\Windows 这种写法蒙混过关
	相对复查, 错误 := filepath.Rel(exe根(), 合并)
	if 错误 != nil || 相对复查 == ".." || strings.HasPrefix(filepath.ToSlash(相对复查), "../") {
		return "", fmt.Errorf("会话存档越出运行根 %s：%s", exe根(), 相对)
	}
	return 合并, nil
}

// 设测试运行根 只给测试用（生产代码一律不许调）。
//
// 为什么非开这个口子：go test 跑起来时 os.Executable() 落在 go-build 缓存目录里，而测试造的
// 存档在 t.TempDir()（GOTMPDIR 下），两者不同根 → 归一闸门会把每一条会话都判成“越出运行根”，
// 满屏假失败。真机上不存在这个形状：存档就在 exe 旁边的 sessions\。把运行根钉到测试自己的
// 临时目录，闸门才能按它在真机上的行为被验到。
func 设测试运行根(路径 string) {
	exe根缓存 = 路径
	// ★把 Once 消耗掉，不是重置成新的。先前写成 exe根缓存锁 = sync.Once{}，结果是下一次
	//   取运行根 又会执行那个函数体，把刚钉好的值盖回 os.Executable() 的 go-build 目录：
	//   路径明明已经落在项目 tmp 里，闸门却报“越出运行根 …go-buildXXX”，排查时看着像闸门坏了。
	exe根缓存锁.Do(func() {})
}

// 越出运行根一律拒：正式版只拷 bin\，越出去的东西不在拷范里，现在不拦就是部署时炸。
// 展开运行根路径 是通用的“相对运行根 → 绝对”闸门，会话目录、插件入口这些也算它管。
func 展开运行根路径(相对 string) (string, error) {
	串 := strings.TrimSpace(filepath.ToSlash(相对))
	if 串 == "" {
		return "", fmt.Errorf("路径为空")
	}
	var 合并 string
	if filepath.IsAbs(filepath.FromSlash(串)) || len(串) >= 2 && 串[1] == ':' {
		合并 = filepath.Clean(filepath.FromSlash(串))
	} else {
		合并 = filepath.Join(exe根(), filepath.FromSlash(串))
	}
	// Join 已经把 .. 折叠掉了，这里再确认折叠完还在运行根内：防 sessions\..\..\Windows 这种写法蒙混过关
	相对复查, 错误 := filepath.Rel(exe根(), 合并)
	if 错误 != nil || 相对复查 == ".." || strings.HasPrefix(filepath.ToSlash(相对复查), "../") {
		return "", fmt.Errorf("越出运行根 %s：%s（正式版只拷 bin\\，这条路部署时必定不存在）", exe根(), 相对)
	}
	return 合并, nil
}

// 存档展示名 给界面用：只显示相对运行根的形态，不给绝对路径。
// 一是运维在本机一眼看得懂，二是不把部署机器的目录结构从网页上漏出去。
func 存档展示名(相对 string) string {
	串 := strings.TrimSpace(filepath.ToSlash(相对))
	if 串 == "" {
		return ""
	}
	return 串
}
