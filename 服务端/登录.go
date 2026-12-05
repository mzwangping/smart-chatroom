// 登录与身份 —— 方案 §5.1 的无状态 Cookie。
//
// 用 HMAC 签名的 Cookie，而不是在服务端存一张 session 表：
//   - 重启不掉登录（会话状态在浏览器里，不在内存里）；
//   - 不用为"谁在线"再加一张要清理的表（在线状态另说，那是 §2.8 的内存表，别混）。
//
// 签名密钥是密钥区的 cookie\hmac.key，**与库密钥各一份不复用**——换 Cookie 密钥只该把人登出，
// 不该牵连数据库；反过来库密钥轮换也不该把所有人踢下线。
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	cookie名    = "sid"
	cookie有效期  = 30 * 24 * time.Hour
	cookie版本前缀 = "v1"
	错误_口令不对    = "1"
	错误_已过期     = "2"
)

// 查询错误键 HTTP 查询串里表示「失败原因」的键名。
// 键与值都必须 ASCII：往 HTTP 头里塞原始 UTF-8 不合规，客户端按 latin-1 解会成乱码（实测踩过）。
// Cookie 名同理（下面 cookie名 用 "sid" 而不是中文，RFC 6265 要求名字是 ASCII token，
// 中文名会被浏览器按规范丢掉，表现是「日志明明登录成功、刷新又回登录页」）。
const 查询错误键 = "e"

// 当前密钥区 由主程序在引导成功后赋值。
var 当前密钥区 *密钥区

// 签名身份 生成 "base64url(载荷).base64url(HMAC)"。载荷里带过期毫秒，所以服务端重启也能判断有效期。
func 签名身份(用户ID int64) string {
	载荷 := cookie版本前缀 + "." + strconv.FormatInt(用户ID, 10) + "." +
		strconv.FormatInt(time.Now().Add(cookie有效期).UnixMilli(), 10)
	return base64.RawURLEncoding.EncodeToString([]byte(载荷)) + "." + 签(HMAC密钥字节(), []byte(载荷))
}

func 签(密钥, 载荷 []byte) string {
	宏 := hmac.New(sha256.New, 密钥)
	宏.Write(载荷)
	return base64.RawURLEncoding.EncodeToString(宏.Sum(nil))
}

func HMAC密钥字节() []byte {
	if 当前密钥区 == nil || 当前密钥区.hmac密钥 == "" {
		// 没密钥就签发不了。真走到这里说明引导顺序错了（先起 HTTP 后引导），宁可崩也别签发一个用空密钥签的 Cookie
		致命("HTTP 已启动但 HMAC 密钥未就绪（引导顺序错了），拒绝签发身份 Cookie")
	}
	return []byte(当前密钥区.hmac密钥)
}

// 验身份 常数时间比签名，再查过期。返回 用户ID 与是否有效。
func 验身份(值 string) (int64, bool) {
	段 := strings.Split(值, ".")
	if len(段) != 2 {
		return 0, false
	}
	载荷字节, 错误 := base64.RawURLEncoding.DecodeString(段[0])
	if 错误 != nil {
		return 0, false
	}
	载荷 := string(载荷字节)
	// ★直接比 base64 文本，不要先把签名单边解码。
	// 原来这里写的是 hmac.Equal(解过码的签名, []byte(期望文本))：一个是 32 字节原始 HMAC，
	// 一个是 44 字符的 base64 文本，**永远不相等**——表现是「Cookie 正常发出、浏览器也收到了，
	// 但刷新就掉登录」，而且错口令那条测试会跟着“通过”，把假信号当验证过。
	// 两边都取 base64 文本再比，仍然是常数时间，也不会再出现类型不对等。
	期望 := 签(HMAC密钥字节(), 载荷字节)
	if !hmac.Equal([]byte(段[1]), []byte(期望)) {
		return 0, false // 签名不对：被改过、或密钥换过（换了密钥等于全员登出，这是预期行为）
	}
	拆 := strings.Split(载荷, ".")
	if len(拆) != 3 || 拆[0] != cookie版本前缀 {
		return 0, false
	}
	用户ID, 错误 := strconv.ParseInt(拆[1], 10, 64)
	if 错误 != nil || 用户ID <= 0 {
		return 0, false
	}
	过期, 错误 := strconv.ParseInt(拆[2], 10, 64)
	if 错误 != nil || time.Now().UnixMilli() > 过期 {
		return 0, false
	}
	return 用户ID, true
}

func 当前用户(请求 *http.Request) (int64, bool) {
	ck, 错误 := 请求.Cookie(cookie名)
	if 错误 != nil {
		return 0, false
	}
	return 验身份(ck.Value)
}

// 取用户资料 读昵称与用户名，给「我是谁」和顶栏用。
func 取用户资料(用户ID int64) (用户名, 昵称 string, 找到 bool) {
	错误 := 串行执行("取用户资料", func() error {
		if 错误 := 数据库_准备("SELECT 用户名, 昵称 FROM 用户 WHERE ID=? AND 状态=1;"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		if 错误 := 数据库_绑定整数64(1, 用户ID); 错误 != nil {
			return 错误
		}
		if !数据库_下一行() {
			return nil
		}
		用户名, 昵称 = 数据库_取列文本(0), 数据库_取列文本(1)
		找到 = true
		return nil
	})
	if 错误 != nil {
		警告f("取用户资料失败（ID=%d）：%v", 用户ID, 错误)
	}
	return
}

// ---- 路由处理 ----

// 处理我 前端启动时问一次：我是谁。不区分「未登录」与「Cookie 无效」，都答未登录。
func 处理我(响应 http.ResponseWriter, 请求 *http.Request) {
	响应.Header().Set("Content-Type", "application/json; charset=utf-8")
	响应.Header().Set("Cache-Control", "no-store")
	用户ID, 有效 := 当前用户(请求)
	if !有效 {
		响应.Write([]byte(`{"已登录":false}`))
		return
	}
	用户名, 昵称, 找到 := 取用户资料(用户ID)
	if !找到 { // Cookie 没过期但人已被软删：当作未登录，让他重新登
		响应.Write([]byte(`{"已登录":false}`))
		return
	}
	出, _ := json.Marshal(map[string]any{"已登录": true, "用户ID": 用户ID, "用户名": 用户名, "昵称": 昵称})
	响应.Write(出)
}

// 处理登录 只认表单提交（方案 §0）。口令校验走 校验口令 这一个入口，别处不许自己算 MD5。
func 处理登录(响应 http.ResponseWriter, 请求 *http.Request) {
	if 错误 := 请求.ParseForm(); 错误 != nil {
		跳回首页(响应, 请求, 错误_口令不对)
		return
	}
	用户名 := 请求.FormValue("用户名")
	口令 := 请求.FormValue("密码")
	用户ID, 通过 := 校验口令(用户名, 口令)
	if !通过 {
		日志f("登录失败：用户名=%q IP=%s（不区分是用户不存在还是口令错，避免把有效用户名名单送出去）",
			用户名, 请求.RemoteAddr)
		跳回首页(响应, 请求, 错误_口令不对)
		return
	}
	日志f("登录成功：用户ID=%d IP=%s", 用户ID, 请求.RemoteAddr)
	刷最后在线(用户ID) // 设置面板那张「用户」卡片要显示它，这一列得真有人写（见 用户设置.go）
	http.SetCookie(响应, &http.Cookie{
		Name:     cookie名,
		Value:    签名身份(用户ID),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Expires:  time.Now().Add(cookie有效期),
		MaxAge:   int(cookie有效期.Seconds()),
		Secure:   请求.TLS != nil, // 明文期不带 Secure；正式上 https 后自动加上
	})
	跳回首页(响应, 请求, "")
}

func 处理退出(响应 http.ResponseWriter, 请求 *http.Request) {
	if 用户ID, 有效 := 当前用户(请求); 有效 {
		日志f("退出：用户ID=%d IP=%s", 用户ID, 请求.RemoteAddr)
	}
	http.SetCookie(响应, &http.Cookie{Name: cookie名, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: 请求.TLS != nil})
	跳回首页(响应, 请求, "")
}

// 跳回首页 把失败原因放在查询串里带回去，由前端填提示。
// 为什么不用 flash session：那又要在服务端存一份状态，与"身份全在 Cookie 里"这条自相矛盾。
// 键与值都走 ASCII：往 HTTP 头里塞原始 UTF-8 不合规，客户端按 latin-1 解就成乱码（实测踩过）。
// Cookie 名同理必须是 ASCII token（RFC 6265）——中文名会被浏览器按规范丢掉，表现为「日志里明明登录成功、刷新又回登录页」。
func 跳回首页(响应 http.ResponseWriter, 请求 *http.Request, 错 string) {
	if 错 == "" {
		响应.Header().Set("Location", "/")
	} else {
		响应.Header().Set("Location", "/?"+查询错误键+"="+错)
	}
	响应.WriteHeader(http.StatusSeeOther)
}
