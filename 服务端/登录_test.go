// 身份 Cookie 的签名往返测试。
//
// 起因：验签曾把「base64 文本」与「解码后的原始字节」放在一起比，永远不相等，表现为
// 「登录成功、Cookie 也发出去了，刷新就掉登录」。当时端到端脚本里"篡改 Cookie 应被拒"
// 那条照样显示通过——因为签名恒不匹配，改不改都拒。**没有对签名本身的直接测试，
// 端到端就会把这种假信号当成验证过。**
package main

import (
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"
)

func 装测试密钥(t *testing.T, 密钥 string) {
	t.Helper()
	旧 := 当前密钥区
	当前密钥区 = &密钥区{hmac密钥: 密钥}
	t.Cleanup(func() { 当前密钥区 = 旧 })
}

func Test身份Cookie往返(t *testing.T) {
	装测试密钥(t, "abcdef0123456789abcdef0123456789")

	值 := 签名身份(7)
	用户ID, 有效 := 验身份(值)
	if !有效 || 用户ID != 7 {
		t.Fatalf("自己签的 Cookie 验不过：有效=%v ID=%d", 有效, 用户ID)
	}
	if strings.Count(值, ".") != 1 {
		t.Fatalf("Cookie 值应当只有一段分隔符（载荷.签名），实得 %d 段：%s", strings.Count(值, ".")+1, 值)
	}
	if strings.Contains(值, "会话身份") {
		t.Fatal("载荷里不该出现别的东西")
	}
}

func Test身份Cookie篡改必须失败(t *testing.T) {
	装测试密钥(t, "abcdef0123456789abcdef0123456789")
	值 := 签名身份(7)

	改签名 := 值[:len(值)-6] + "AAAAAA"
	if _, 有效 := 验身份(改签名); 有效 {
		t.Fatal("改了签名还验得过——签名形同虚设")
	}
	载荷, 签名, _ := strings.Cut(值, ".")
	越权 := base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(must解(t, 载荷)), ".7.", ".1.", 1))) + "." + 签名
	if _, 有效 := 验身份(越权); 有效 {
		t.Fatal("把用户 ID 从 7 改成 1 竟然验得过——越权")
	}
	for _, 坏 := range []string{"", ".", "a.b", "不是base64!!!.###", 载荷} {
		if _, 有效 := 验身份(坏); 有效 {
			t.Fatalf("畸形值 %q 竟然验得过", 坏)
		}
	}
}

func Test身份Cookie过期必须失败(t *testing.T) {
	密钥 := "abcdef0123456789abcdef0123456789"
	装测试密钥(t, 密钥)
	// 手工签一个"三秒前就过期"的载荷：签名合法，只有时间不该过
	载荷 := cookie版本前缀 + ".9." + strconv.FormatInt(time.Now().Add(-3*time.Second).UnixMilli(), 10)
	值 := base64.RawURLEncoding.EncodeToString([]byte(载荷)) + "." + 签([]byte(密钥), []byte(载荷))
	if _, 有效 := 验身份(值); 有效 {
		t.Fatal("过期 Cookie 竟然验得过")
	}
}

func Test换Cookie密钥等于全员登出(t *testing.T) {
	装测试密钥(t, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	值 := 签名身份(3)
	装测试密钥(t, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	if _, 有效 := 验身份(值); 有效 {
		t.Fatal("换了 HMAC 密钥后旧 Cookie 还有效——换密钥应该把所有人登出")
	}
}

func TestCookie名必须ASCII(t *testing.T) {
	// RFC 6265：cookie 名必须是 ASCII token。中文名服务端会发头、浏览器按规范丢弃，
	// 表现是"日志明明登录成功、刷新又回登录页"，极难查。
	for _, c := range cookie名 {
		if c > 127 {
			t.Fatalf("cookie名 %q 含非 ASCII 字符 %q，浏览器会丢掉这个 Cookie", cookie名, c)
		}
	}
	for _, c := range 查询错误键 {
		if c > 127 {
			t.Fatalf("查询错误键 %q 含非 ASCII，进 HTTP Location 头会变乱码", 查询错误键)
		}
	}
}

func must解(t *testing.T, s string) []byte {
	t.Helper()
	b, 错误 := base64.RawURLEncoding.DecodeString(s)
	if 错误 != nil {
		t.Fatal(错误)
	}
	return b
}
