// ============================================================
// 密钥区 —— 方案 §2.2 的四条守卫在此实现
//
// 目录形态：
//
//	<运行根>\..\聊天室密钥区\（默认；配置里写了 密钥区= 就以它为准）
//	├─ 清单.md                每项用途/生成日期/丢了会怎样（本文件自动生成，可手工补充）
//	├─ .首次引导完成           引导标记：区分「首次启动」与「密钥丢失」
//	├─ db\smart-chatroom.key  库密钥 + 校验值
//	├─ cookie\hmac.key        Cookie 签名密钥（独立一份，绝不与库密钥复用）
//	└─ tls\{ca,server}\       HTTPS 用，本次只建空目录，签发在 M0 之后
//
// 四条守卫：
//
//	① 路径守卫：密钥区落在 bin\ 内部 → 拒绝启动
//	② 引导标记：标记在但 keyfile 不在 → 明确报「密钥丢失」，绝不静默建空库
//	③ NTFS 收紧：由 脚本\加固密钥区.bat 一次性执行；本文件只检查并提示，不自动改 ACL
//	④ 同步盘警告：路径落在 OneDrive/坚果云等下 → 警告 + 落日志，不阻断
//
// ============================================================
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	库密钥文件相对    = `db\smart-chatroom.key`
	hmac密钥文件相对 = `cookie\hmac.key`
	引导标记名      = `.首次引导完成`
	keyfile版本前缀 = "v1"
	密钥区目录名     = `聊天室密钥区`
)

// 推导密钥区默认 在没配 密钥区= 时现推一个：<运行根>\..\聊天室密钥区（就是 bin\ 的同级）。
// 为什么不写死某个盘符的绝对路径：那等于把整套东西锁在一块盘上，换机器、换盘都得先改代码；
// 而且进程的工作目录不一定是 exe 那一层，拿相对路径去推会飘到 System32 那种鬼地方去。
func 推导密钥区默认(exe根 string) string {
	根 := strings.TrimSpace(exe根)
	if 根 == "" {
		if 可执行, 错误 := os.Executable(); 错误 == nil {
			根 = filepath.Dir(可执行)
		}
	}
	if 根 == "" {
		return ""
	}
	return filepath.Clean(filepath.Join(filepath.Dir(根), 密钥区目录名))
}

// 密钥区 保存引导结果。
type 密钥区 struct {
	路径     string
	库密钥    string // 64 位 hex，直接交给 sqlite3_key
	hmac密钥 string
	首次引导   bool
	警告     []string
}

// 同步盘关键字：命中就警告。只做包含匹配，宁可误报不可漏报——密钥上云比多打一行日志严重得多。
var 同步盘关键字 = []string{"onedrive", "one drive", "dropbox", "坚果云", "jianguoyun", "baiduyun", "百度网盘", "icloud", "googledrive", "google drive", "腾讯微云", "weiyun", "syncthing"}

// 解析密钥区路径：读配置值，空则用默认；同时跑守卫①和④。
// exe根 传进来只为了守卫①——密钥区是运行区的一部分就等于没加密，这是要拦死的改法。
func 解析密钥区路径(配置值 string, exe根 string) (*密钥区, error) {
	路径 := strings.TrimSpace(配置值)
	if 路径 == "" {
		路径 = 推导密钥区默认(exe根)
		if 路径 == "" {
			return nil, fmt.Errorf("配置里没写 密钥区=，程序也没推出可用位置（拿不到 exe 所在目录）——请在配置文件里明写 密钥区=<一个绝对路径>")
		}
	}
	绝对, 错误 := filepath.Abs(路径)
	if 错误 != nil {
		return nil, fmt.Errorf("密钥区路径解析失败：%w", 错误)
	}
	绝对 = filepath.Clean(绝对)

	区 := &密钥区{路径: 绝对}

	// 守卫①：路径守卫
	exe干净 := filepath.Clean(exe根)
	带分隔 := exe干净 + string(os.PathSeparator)
	小写路径 := strings.ToLower(绝对)
	小写前缀 := strings.ToLower(带分隔)
	if strings.HasPrefix(小写路径, 小写前缀) || 小写路径 == strings.ToLower(exe干净) {
		return nil, fmt.Errorf("密钥区不能放在运行区内部（%s 在 %s 里）。"+
			"密钥与库同区存放等于没加密——整目录被拷走就连钥匙一起带走了。请把 密钥区= 改到 bin\\ 之外", 绝对, exe干净)
	}

	// 守卫④：同步盘警告
	for _, 关键字 := range 同步盘关键字 {
		if strings.Contains(小写路径, strings.ToLower(关键字)) {
			区.警告 = append(区.警告, fmt.Sprintf("密钥区路径疑似落在同步盘下（命中关键字 %q）：%s —— 密钥上云等于泄露，建议换到非同步目录", 关键字, 绝对))
			break
		}
	}
	return 区, nil
}

// 引导密钥区：建目录、读或生成 keyfile、校验、写引导标记。
//
// 判定顺序（守卫②的核心）：
//
//	keyfile 在  → 读它、验校验值；顺便补写缺失的引导标记
//	keyfile 不在 + 标记在 → 判定为「密钥丢失」，硬失败。（绝不建空库：那等于把用户的数据判死还伪装成正常）
//	keyfile 不在 + 标记也不在 → 首次引导，生成全部密钥
func (区 *密钥区) 引导() error {
	if 错误 := os.MkdirAll(filepath.Dir(区.路径+string(os.PathSeparator)+库密钥文件相对), 0o700); 错误 != nil {
		return fmt.Errorf("建 密钥区\\db 失败：%w", 错误)
	}
	if 错误 := os.MkdirAll(filepath.Dir(区.路径+string(os.PathSeparator)+hmac密钥文件相对), 0o700); 错误 != nil {
		return fmt.Errorf("建 密钥区\\cookie 失败：%w", 错误)
	}
	for _, 子 := range []string{`tls\ca`, `tls\server`} {
		if 错误 := os.MkdirAll(filepath.Join(区.路径, filepath.FromSlash(子)), 0o700); 错误 != nil {
			return fmt.Errorf("建 密钥区\\%s 失败：%w", 子, 错误)
		}
	}

	keyfile := filepath.Join(区.路径, filepath.FromSlash(库密钥文件相对))
	标记 := filepath.Join(区.路径, 引导标记名)

	if 内容, 错误 := os.ReadFile(keyfile); 错误 == nil {
		密钥, 错误 := 读keyfile(内容)
		if 错误 != nil {
			return 错误 // 校验值不对：多半是拿错了 keyfile（多个备份时最容易犯）
		}
		区.库密钥 = 密钥
		if h, 错误 := 区.读或建hmac密钥(); 错误 != nil {
			return 错误
		} else {
			区.hmac密钥 = h
		}
		if _, 错误 := os.Stat(标记); 错误 != nil {
			区.写引导标记(标记) // 老密钥区补标记，不影响使用
		}
		return nil
	}

	if _, 错误 := os.Stat(标记); 错误 == nil {
		return fmt.Errorf("密钥丢失：%s 存在（说明本密钥区曾完成过引导），但 %s 不见了。"+
			"请从备份取回 keyfile 再启动。本程序不会改建一个空库——那会让旧库永远解不开，还把事故伪装成正常运行",
			标记, keyfile)
	}

	// 首次引导
	区.首次引导 = true
	密钥, 错误 := 随机密钥hex(32)
	if 错误 != nil {
		return fmt.Errorf("生成库密钥失败：%w", 错误)
	}
	if 错误 := 写keyfile(keyfile, 密钥); 错误 != nil {
		return 错误
	}
	区.库密钥 = 密钥
	if h, 错误 := 区.读或建hmac密钥(); 错误 != nil {
		return 错误
	} else {
		区.hmac密钥 = h
	}
	if 错误 := 区.写引导标记(标记); 错误 != nil {
		return 错误
	}
	区.写清单()
	return nil
}

func (区 *密钥区) 读或建hmac密钥() (string, error) {
	路径 := filepath.Join(区.路径, filepath.FromSlash(hmac密钥文件相对))
	if 内容, 错误 := os.ReadFile(路径); 错误 == nil {
		行 := strings.TrimSpace(string(内容))
		if 长度 := len(行); 长度 >= 32 && 是全hex(行) {
			return 行, nil
		}
		return "", fmt.Errorf("HMAC 密钥文件格式不对：%s（应为 32 位以上 hex）", 路径)
	}
	密钥, 错误 := 随机密钥hex(32)
	if 错误 != nil {
		return "", 错误
	}
	if 错误 := os.WriteFile(路径, []byte(密钥+"\n"), 0o600); 错误 != nil {
		return "", fmt.Errorf("写 HMAC 密钥失败：%w", 错误)
	}
	return 密钥, nil
}

func (区 *密钥区) 写引导标记(标记 string) error {
	内容 := fmt.Sprintf("首次引导完成时间=%s\n密钥区=%s\n", time.Now().Format("2006-01-02 15:04:05"), 区.路径)
	return os.WriteFile(标记, []byte(内容), 0o600)
}

// 写清单 生成一份人类可读的清单.md，把「丢了会怎样」写在现场。
// 为什么值得单独生成：出事时通常是在深夜、在另一台机器上，现场翻文档不如抬眼看到这个文件。
func (区 *密钥区) 写清单() {
	内容 := `# 密钥区清单

` + "生成时间：" + time.Now().Format("2006-01-02 15:04:05") + `
路径：` + 区.路径 + `

| 文件 | 用途 | 丢了会怎样 |
|---|---|---|
| db\smart-chatroom.key | 数据库加密密钥（sqlite3_key） | **库永久打不开**，所有备份一起变砖 |
| cookie\hmac.key | 登录 Cookie 的 HMAC 签名 | 所有人被登出一次，重新签发即可，数据无损 |
| 机器标识.txt | 日志里代表「哪台机」的短名（配置项 机器名，服务端自己起的名字）。★它**不进身份串**：身份格式定版是 pi-<md5(<MachineGuid>-<随机16位hex>)>-<pid>，由插件自己算 | 重启后另生一个，只影响旧日志能不能认出哪台机；进程认领与防碰撞不受影响 |
| tls\ca\ | 自签根证书与私钥（M0 之后启用） | 缺 ca.key 只影响再签发；已装根证书的客户端不受影响 |
| tls\server\ | 服务器证书（1 年，SAN 含 IP） | 重签一次即可，客户端无感 |
| .首次引导完成 | 区分「首次启动」与「密钥丢失」 | 服务端会当首次引导重新生成密钥，导致旧库解不开 |

## 必做三件事

1. **备份要连这个目录一起备**：缺 keyfile 的库备份是废的（方案 §2.2 逃生包）。
2. **icacls 收紧**：跑 脚本\加固密钥区.bat（断开继承、挤掉 Everyone）。
3. **别放同步盘**：OneDrive / 坚果云这类目录里放密钥等于泄露。
4. **tls\ca\ca.key 平时离线**：只在签发服务器证书时取用。
`
	路径 := filepath.Join(区.路径, "清单.md")
	if 错误 := os.WriteFile(路径, []byte(内容), 0o644); 错误 != nil {
		区.警告 = append(区.警告, "写 清单.md 失败："+错误.Error())
	}
}

// ---- keyfile 读写 ----
//
// 格式（文本，便于手工核对与比对）：
//
//	v1
//	库密钥=<64 位 hex>
//	校验=<sha256(库密钥 hex)[0:16] 的 hex>
//
// 关于「校验」这行的诚实说明：它只能验证 keyfile **自身完整**、以及在手上有多个备份时
// 快速认出哪一个属于本库。**它不能证明密钥对该库正确**——加密库拿错密钥时，sqlite3_open
// 和 sqlite3_key 都可能返回成功，必须真去读 sqlite_master 才炸。真正的密钥判据在
// SQLite模块.go 的 数据库_开库并自检() 里。

func 校验值(密钥hex string) string {
	和 := sha256.Sum256([]byte(密钥hex))
	return hex.EncodeToString(和[:16])
}

func 写keyfile(路径, 密钥hex string) error {
	内容 := keyfile版本前缀 + "\n库密钥=" + 密钥hex + "\n校验=" + 校验值(密钥hex) + "\n"
	return os.WriteFile(路径, []byte(内容), 0o600)
}

func 读keyfile(内容 []byte) (string, error) {
	键 := map[string]string{}
	for i, 行 := range strings.Split(string(内容), "\n") {
		行 = strings.TrimSpace(strings.TrimSuffix(行, "\r"))
		if 行 == "" {
			continue
		}
		if i == 0 {
			if 行 != keyfile版本前缀 {
				return "", fmt.Errorf("keyfile 版本不认识：%q（期望 %s）", 行, keyfile版本前缀)
			}
			continue
		}
		对 := strings.SplitN(行, "=", 2)
		if len(对) == 2 {
			键[strings.TrimSpace(对[0])] = strings.TrimSpace(对[1])
		}
	}
	密钥 := 键["库密钥"]
	if len(密钥) < 32 || !是全hex(密钥) {
		return "", fmt.Errorf("keyfile 里库密钥缺失或格式不对（长度 %d）", len(密钥))
	}
	存 := 键["校验"]
	实 := 校验值(密钥)
	if 存 != "" && !strings.EqualFold(存, 实) {
		return "", fmt.Errorf("keyfile 校验值不符（文件里 %s，算出 %s）——keyfile 被改过，或手上拿的是另一套备份里的 keyfile", 存, 实)
	}
	if 存 == "" {
		return "", fmt.Errorf("keyfile 缺 校验 行，无法自校验：%s", 密钥[:8]+"…")
	}
	return 密钥, nil
}

// ---- 小工具 ----

func 随机密钥hex(字节数 int) (string, error) {
	缓冲 := make([]byte, 字节数)
	if _, 错误 := rand.Read(缓冲); 错误 != nil {
		return "", 错误
	}
	return hex.EncodeToString(缓冲), nil
}

func 是全hex(s string) bool {
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// 列密钥区 把当前密钥区里的文件列出来（启动时打进日志，出事时第一手线索）。
func (区 *密钥区) 列文件() string {
	var 名字 []string
	错误 := filepath.Walk(区.路径, func(路径 string, 信息 os.FileInfo, 错误 error) error {
		if 错误 != nil || 信息 == nil || 信息.IsDir() {
			return nil
		}
		相对, _ := filepath.Rel(区.路径, 路径)
		名字 = append(名字, fmt.Sprintf("%s(%d)", 相对, 信息.Size()))
		return nil
	})
	if 错误 != nil {
		return "列不出来：" + 错误.Error()
	}
	sort.Strings(名字)
	if len(名字) == 0 {
		return "（空）"
	}
	return strings.Join(名字, " ")
}
