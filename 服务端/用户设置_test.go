// 用户卡片那三件事的回归（老板 2026-12-03 令：设置对话框里加「用户」卡片，能更名、能换密码）。
//
// ★钉住四条最容易悄悄坏掉的：
//   ① 改登录名必须连 用户名MD5 一起改——只改明文那列的话，界面看着改好了，人从此登不进来；
//   ② 撞名（含已作废的行）必须当场拒——唯一索引不分状态，放过去就是甩一句 SQLite 约束错；
//   ③ 改密码必须先过旧密码，而且改完旧密码要真的失效、新密码要真的能登录；
//   ④ 未登录调这个接口必须 401——它管的是别人的账号，登录态是唯一的闸。
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func Test用户卡片三件事(t *testing.T) {
	两种形态(t, func(t *testing.T) {
		现在 := 现在毫秒()
		甲, 错误 := 建用户("usera", "张三", "Passw0rd1", 全部权限位, 现在)
		if 错误 != nil {
			t.Fatalf("建甲失败：%v", 错误)
		}
		乙, 错误 := 建用户("xiaoli", "小李", "li123456", 4, 现在)
		if 错误 != nil {
			t.Fatalf("建乙失败：%v", 错误)
		}

		档, 在 := 取用户档案(甲)
		if !在 || 档.用户名 != "usera" || 档.昵称 != "张三" || 档.权限 != 全部权限位 || 档.注册时间 != 现在 {
			t.Fatalf("取用户档案 对不上：%+v 在=%v", 档, 在)
		}
		if 文 := 权限文字(4); 文 != "4 = 发言" {
			t.Errorf("权限文字 翻错了：%q", 文)
		}
		if 文 := 权限文字(全部权限位 | 64); !strings.Contains(文, "未知权限位 64") {
			t.Errorf("没定义的高位该照实报出来，别当成已开：%q", 文)
		}

		// ── 一、改昵称（显示名）：控制字符要剔掉，超上限要截断，登录名与口令一律不许被牵连 ──
		if _, 错误 := 改昵称(甲, "  \n\t "); 错误 == nil {
			t.Error("昵称空着（只有换行空白）该被拒")
		}
		if _, 错误 := 改昵称(甲, "新昵称\r\n<脚本>"); 错误 != nil {
			t.Fatalf("改昵称失败：%v", 错误)
		}
		新档, _ := 取用户档案(甲)
		if strings.ContainsAny(新档.昵称, "\r\n") {
			t.Errorf("昵称里还留着换行，卡片那一行会被撑破：%q", 新档.昵称)
		}
		if _, 错误 := 改昵称(甲, strings.Repeat("长", 昵称上限+20)); 错误 != nil {
			t.Errorf("超长昵称该截断而不是报错：%v", 错误)
		}
		新档, _ = 取用户档案(甲)
		if len([]rune(新档.昵称)) > 昵称上限 {
			t.Errorf("昵称没截到上限：%d 字（上限 %d）", len([]rune(新档.昵称)), 昵称上限)
		}
		if 号, 通过 := 校验口令("usera", "Passw0rd1"); !通过 || 号 != 甲 {
			t.Errorf("只是改个昵称，登录竟然坏了（号=%d 通过=%v）", 号, 通过)
		}

		// ── 二、改登录名（身份本身）──
		if _, 错误 := 改登录名(甲, "xiaoli"); 错误 == nil || !strings.Contains(错误.Error(), "已经被占用") {
			t.Errorf("撞别人的名该被拒，实得：%v", 错误)
		}
		if _, 错误 := 改登录名(甲, "lao wang"); 错误 == nil {
			t.Error("登录名带空格该被拒（登录时怎么敲都是问题）")
		}
		if 案, 错误 := 改登录名(甲, " Usera2 "); 错误 != nil || !strings.Contains(案, "usera2") {
			t.Fatalf("改登录名失败或没归一小写：%v / %s", 错误, 案)
		}
		// ★★最关键的一条：旧名查不到、新名查得到，而且 ID 没变。
		//   旧名还能登录 ⟺ 用户名MD5 没跟着改（只改了明文列）——那正是把人锁在门外的写法。
		if _, 通过 := 校验口令("usera", "Passw0rd1"); 通过 {
			t.Error("改了登录名后旧名字还能登录 —— 用户名MD5 没跟着改，库里现在是脏行")
		}
		if 号, 通过 := 校验口令("usera2", "Passw0rd1"); !通过 || 号 != 甲 {
			t.Errorf("改完该用新名登录（ID=%d），实得 号=%d 通过=%v", 甲, 号, 通过)
		}
		if 新档, _ = 取用户档案(甲); 新档.用户名 != "usera2" || 新档.昵称 != strings.Repeat("长", 昵称上限) {
			t.Errorf("改完的档案不对：%+v", 新档)
		}
		// 同一个名字再交一次：说实话「没动」，不能报成改好了
		if 案, 错误 := 改登录名(甲, "USERA2"); 错误 != nil || !strings.Contains(案, "没动") {
			t.Errorf("改回同名该给一句没动，实得：%v / %s", 错误, 案)
		}
		// 已作废的账号也占着唯一索引（用户_用户名唯一 不分状态），所以它的名也要不回来
		if _, 错误 := 执行托管("测试停用乙", "UPDATE 用户 SET 状态 = 0 WHERE ID = ?;", 乙); 错误 != nil {
			t.Fatal(错误)
		}
		if _, 错误 := 改登录名(甲, "xiaoli"); 错误 == nil {
			t.Error("已停用账号占着唯一索引，改它的名必须被拒（放过去 SQLite 会当场顶回来）")
		}

		// ── 三、改密码：旧密码是第一道闸 ──
		if _, 错误 := 改本人密码(甲, "蒙一个", "xin123456"); 错误 == nil || !strings.Contains(错误.Error(), "旧密码") {
			t.Errorf("旧密码不对必须被拒，实得：%v", 错误)
		}
		if _, 通过 := 校验口令("usera2", "Passw0rd1"); !通过 {
			t.Error("改密码被拒之后原密码却失效了 —— 那是把人和门一起砸了")
		}
		if _, 错误 := 改本人密码(甲, "Passw0rd1", "Passw0rd1"); 错误 == nil {
			t.Error("新密码跟旧密码一样，该说「等于没改」")
		}
		if _, 错误 := 改本人密码(甲, "Passw0rd1", strings.Repeat("x", 口令上限+1)); 错误 == nil {
			t.Error("超过登录框格子数的密码该被拒（不然下一回自己登不进来）")
		}
		if _, 错误 := 改本人密码(甲, " Passw0rd1 ", "xin123456"); 错误 != nil {
			t.Fatalf("旧密码首尾空白是粘贴带进来的，该容忍：%v", 错误)
		}
		if _, 通过 := 校验口令("usera2", "Passw0rd1"); 通过 {
			t.Error("换了密码旧密码还能登录 —— 盐或摘要没写进去")
		}
		if 号, 通过 := 校验口令("usera2", "xin123456"); !通过 || 号 != 甲 {
			t.Errorf("新密码登不进去（号=%d 通过=%v）", 号, 通过)
		}
	})
}

// Test用户设置HTTP回包 钉跨端那一刀：JS 读的是 状态/文案/用户.昵称/用户.用户名/动了身份，
// 服务端写成别的键，前端 回.用户.昵称 拿到 undefined，`|| ''` 一兜就当没这回事——界面空白、日志不响。
func Test用户设置HTTP回包(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	现在 := 现在毫秒()
	号, 错误 := 建用户("usera", "张三", "Passw0rd1", 全部权限位, 现在)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 号 != 1 {
		t.Fatalf("带登录 那个助手给 ID=1 签 Cookie，这里首个用户却是 %d", 号)
	}

	交 := func(t *testing.T, 表单 url.Values) (int, map[string]any) {
		t.Helper()
		响 := httptest.NewRecorder()
		处理用户设置(响, 带登录(t, "/用户设置", 表单))
		回 := map[string]any{}
		if 错 := json.Unmarshal(响.Body.Bytes(), &回); 错 != nil {
			t.Fatalf("回包解不开：%v → %s", 错, 响.Body.String())
		}
		if 回["用户"] == nil {
			t.Fatalf("回包里没有「用户」档案：%s", 响.Body.String())
		}
		return 响.Code, 回
	}

	// ★未登录：一条都不能改。这是这个接口唯一的闸（界面没有权限校验，见 用户设置.go 文件头）。
	响 := httptest.NewRecorder()
	未登 := httptest.NewRequest("POST", "/用户设置", strings.NewReader(url.Values{"动作": {"改昵称"}, "昵称": {"篡掉的"}}.Encode()))
	未登.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	处理用户设置(响, 未登)
	if 响.Code != http.StatusUnauthorized {
		t.Errorf("未登录调 /用户设置 必须 401，实得 %d —— 这是唯一的闸", 响.Code)
	}

	_, 回 := 交(t, url.Values{"动作": {"读取"}})
	用, _ := 回["用户"].(map[string]any)
	if 回["状态"] != "ok" || 用["用户名"] != "usera" || 用["昵称"] != "张三" {
		t.Fatalf("读取的回包键名/值不对：%v", 回)
	}
	if _, 有 := 用["权限文字"].(string); !有 {
		t.Error("卡片上那行权限要服务端翻好人话（界面不该自己懂权限位）")
	}

	_, 回 = 交(t, url.Values{"动作": {"改昵称"}, "昵称": {"新昵称"}})
	用, _ = 回["用户"].(map[string]any)
	if 回["状态"] != "ok" || 用["昵称"] != "新昵称" || 回["动了身份"] != true {
		t.Errorf("改昵称后回包不对：%v（应 ok + 新昵称 + 动了身份=true，前端据此刷顶栏）", 回)
	}

	_, 回 = 交(t, url.Values{"动作": {"改登录名"}, "登录名": {"Bob"}})
	用, _ = 回["用户"].(map[string]any)
	if 用["用户名"] != "bob" {
		t.Errorf("改登录名后回包里的 用户名 不对：%v", 用["用户名"])
	}
	if 号, 通过 := 校验口令("bob", "Passw0rd1"); !通过 || 号 != 1 {
		t.Error("HTTP 那条路改完登录名，按新名登录竟然不通")
	}

	码, 回 := 交(t, url.Values{"动作": {"改密码"}, "旧密码": {"不对的"}, "新密码": {"xin123456"}})
	if 码 != http.StatusBadRequest || 回["状态"] != "错" || !strings.Contains(回["文案"].(string), "旧密码") {
		t.Errorf("旧密码错该 400 + 说清原因，实得 %d / %v", 码, 回)
	}
	码, 回 = 交(t, url.Values{"动作": {"改密码"}, "旧密码": {"Passw0rd1"}, "新密码": {"xin123456"}})
	if 码 != http.StatusOK || 回["状态"] != "ok" {
		t.Errorf("旧密码对就该改成交，实得 %d / %v", 码, 回)
	}
	if _, 通过 := 校验口令("bob", "xin123456"); !通过 {
		t.Error("HTTP 改的密码没生效")
	}

	码, _ = 交(t, url.Values{"动作": {"干别的"}})
	if 码 != http.StatusBadRequest {
		t.Errorf("不认识的动作必须 400，实得 %d —— 别让它静默当成「读取」成功", 码)
	}
}
