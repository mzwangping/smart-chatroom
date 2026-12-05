package main

// 附件 —— 截图（剪贴板）从浏览器到发言、再到 Pi 眼前的那条链。
//
// 2026-11-29 重建。旧版这条链长在已摘除的右栏脚本里（实施记录 2026-11-28「右栏整块摘除」），
// 摘完就只剩一张空表：附件表建好了、attachments 目录建好了，业务代码一个字没有。
//
// 一张图的完整旅程：
//  ① 浏览器粘贴截图／选文件 → POST /上传附件（multipart 表单）→ 落盘 **tmp\附件\<sha256>.<扩展名>**
//     （★中间不分任何子目录：多一层日期，同一张图跨天再贴就落成两份，除重立刻破功）
//     → 附件表插一行（发言ID=0 表示暂挂，还没跟任何发言绑上）→ 回 {ID, URL, 名称…} 给界面画缩略图；
//  ② 人点发送 → /发言 带 附件IDs → 把这些行挂到那条发言（发言ID 从 0 改成真号）；
//  ③ 时间线按发言拉缩略图（GET /附件/<号> 回原图字节，界面 CSS 缩）；
//  ④ 投给插件时把**图字节 base64 后**随回包一起下去（转插件条目 的 图片 键，形状就是 pi 的
//     ImageContent），插件投成真正的图片块 → 会话屏上摆得出一模一样的图；
//     单张超过 附件内联上限 才退一行磁盘绝对路径，让 Pi 用它自己的读文件工具去看。
//     服务端依旧不解图、不转码、不做任何视觉理解；
//  ⑤ ★只有这条发言被**收为总结**（总结=真）时，图才从 tmp 搬进 attachments 长留（归档附件）；
//  ⑥ ★去留只看引用，不看时间（老板 2026-11-29 定）：有没有发言还挂着它——有就留，
//     没有（贴了没发、或那句已作废）就归 清没人用的附件 清掉，入口是 `--清附件`（干跑）/ `--清附件-落笔`。
//
// ★为什么先落 tmp、收进总结才进 attachments（老板 2026-11-29 定）：截图是海量的一次性东西，
//   远程机器上一天几十张；attachments 是「永久保留」那一档（钦定豁免的原料库），
//   贴进来就出不去。所以默认躺在 tmp，只有被点名为总结原料的那几张才升上去。
// ★重复上传不去查「这是谁的、能不能拿别人的来」（老板 2026-11-29：是不是别人的不用管）：
//   谁要上传就说明他本就有，库里一次上传一条记录；盘上那份靠「文件名＝内容 sha256」天然共用，
//   存在就不重写。清不清得看引用，不是看谁传的。
//   在不在 attachments 里就是「归档了没有」的唯一真相：看 相对路径 的开头，不另立一列。
// ★为什么落在运行根下而不是配置里的「资源根」：这条链的终点是 Pi 读得到，而 作用域守卫
//   默认只放开运行根那一棵树，tmp 与 attachments 都在里面（自举.go 运行区目录清单）。
// ★为什么界面拿 URL、Pi 拿路径：界面在浏览器里，只能走 HTTP（还带登录 cookie）；
//   Pi 是本地进程，给它 URL 它还得再来问一次服务端，直接给路径一步到位。

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	附件单文件上限 = 20 << 20 // 20MB：截图和手机拍的图都够，再大大概率是误传了视频
	附件单发言上限 = 9        // 与发言框那一排待发图一致，再多就得横向滚着数了
	附件暂挂    = 0        // 附件ID 的 发言ID=0：传上来了但还没挂到任何发言

	附件临时相对 = "tmp" // 未归档的图就平铺在运行根 tmp\ 这一层：<运行根>\tmp\<sha256>.<扩展名>，一层子目录也不加
	// ★清理判据不是时间而是引用（见 清没人用的附件）：有没有发言还在用它。
)

// 图片扩展名表 浏览器画得出、我们也认的位图。★扩展名一律由 MIME 反推，不信客户端传来的文件名：
// 那里面塞一句 `..\..\x.exe` 就能把落盘路径写歪，文件名只配进库存着当展示名。
var 图片扩展名 = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
	"image/bmp":  ".bmp",
}

// 附件条目 库内一行。相对路径 是相对运行根的斜杠形态（跟 会话文件 那些路径一个口径）。
type 附件条目 struct {
	ID   int64
	发言ID int64
	会话ID int
	名称   string
	相对路径 string
	字节数  int64
	MIME string
	上传人  int64
	时间   int64
}

// 附件JSON 界面要的那么几样：画缩略图与报文件名够用，磁盘路径一个字都不给界面——
// 界面上任何一处都不该出现部署机器的目录结构。
func 附件JSON(条 附件条目) map[string]any {
	return map[string]any{
		"ID": 条.ID, "名称": 条名称(条), "MIME": 条.MIME, "字节数": 条.字节数,
		"URL": "/附件/" + strconv.FormatInt(条.ID, 10),
		// 归档 只答一件事：这图躺在 attachments（收进过总结）还是 tmp（还没）。
		// 界面拿它在缩略图角上提示「收进总结才升上去」，别等人半个月后回来找图。
		"归档": 附件已归档(条.相对路径),
	}
}

// 转附件们JSON 一批附件 → 界面那几样（总结列表与总结读取两处共用，不各写一份）。
func 转附件们JSON(们 []附件条目) []map[string]any {
	出 := make([]map[string]any, 0, len(们))
	for _, 条 := range 们 {
		出 = append(出, 附件JSON(条))
	}
	return 出
}

// 同图还有谁在用 除 排除 外，还有没有活着的附件行引用同一条盘上路径。
//
// ★为什么逢“动文件”必问这一声：文件名就是内容的 sha256，重复上传天然共用同一份文件。
// 把它搬进仓库或直接删掉，那几行的图会跟着一起变“图不在了”——问错方向的代价比多留一份文件大得多，
// 所以查库失败时也按「还有人用」回（宁可盘上多一份，不让人丢图）。
func 同图还有谁在用(相对 string, 排除 int64) bool {
	有人 := 0
	错误 := 串行执行("查同图还有谁在用", func() error {
		if 错误 := 数据库_准备(`SELECT COUNT(*) FROM 附件 WHERE 相对路径=? AND 状态=1 AND ID<>?;`); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		数据库_绑定文本(1, 相对)
		数据库_绑定整数64(2, 排除)
		if 数据库_下一行() {
			有人 = 数据库_取列整数(0)
		}
		return nil
	})
	if 错误 != nil {
		警告f("查同图引用失败：%v（保守起见按「还有人用」处理）", 错误)
		return true
	}
	return 有人 > 0
}

// 复制文件 同目录内先写 .进仓库 再改名上位：单文件上限 20MB，但也不愿在目标位留半截。
func 复制文件(源, 目标 string) error {
	源句, 错误 := os.Open(源)
	if 错误 != nil {
		return 错误
	}
	defer 源句.Close()
	临 := 目标 + ".进仓库"
	目标句, 错误 := os.Create(临)
	if 错误 != nil {
		return 错误
	}
	_, 写错 := io.Copy(目标句, 源句)
	关错 := 目标句.Close()
	if 写错 != nil || 关错 != nil {
		os.Remove(临)
		if 写错 != nil {
			return 写错
		}
		return 关错
	}
	return os.Rename(临, 目标)
}

// 附件已归档 相对路径 以 attachments/ 开头就是长留档；其余（tmp/…，旧行里的 tmp/附件/… 也算）都算临时。
func 附件已归档(相对路径 string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.ToSlash(相对路径)), strings.ToLower(附件目录名)+"/")
}

// 条名称 空文件名给个兜底显示名，别让界面上出现一片空白标签。
func 条名称(条 附件条目) string {
	if 名 := strings.TrimSpace(条.名称); 名 != "" {
		return 名
	}
	return "图片"
}

// 附件目录 运行根下的 attachments\（归档区＝永久保留，只有 归档附件 会往里写）。
// 自举.go 已保证启动时存在，这里仍自己兜一次 mkdir。
func 附件目录() (string, error) {
	return 建运行根目录(附件目录名)
}

// 附件临时目录 运行根下的 tmp\（未归档的图平铺在这一层，一层子目录都不加）。
//
// ★口径统一（老板 2026-12-02）：<exe>\tmp\<sha256>.<ext>。这层盘放分过两回档——先按天、后停在
// tmp\附件\；只要盘上多一层，同一张图换一天、换一处贴就落成两份，sha256 除重立刻破功。
// 清理不扫这一层（tmp 里还摆着测试沙盒与探针），只按库里的 相对路径 逐条删，见 清没人用的附件。
func 附件临时目录() (string, error) {
	return 建运行根目录(附件临时相对) // 就 tmp 这一层，里面不分子目录
}

// 建运行根目录 相对运行根建目录，回来的是绝对路径。
func 建运行根目录(相对 string) (string, error) {
	目录, 错误 := 展开运行根路径(相对)
	if 错误 != nil {
		return "", 错误
	}
	if 错误 := os.MkdirAll(目录, 0o755); 错误 != nil {
		return "", fmt.Errorf("建目录 %s 失败：%v", 相对, 错误)
	}
	return 目录, nil
}

// 附件绝对路径 相对路径 → 磁盘绝对路径。给 Pi 的那一行文本用，也是 处理取附件 读盘用的。
// 走 展开运行根路径 而不是直接 Join：库里的值可能被手工改过，闸门该过的照过。
func 附件绝对路径(相对 string) (string, error) {
	绝对, 错误 := 展开运行根路径(相对)
	if 错误 != nil {
		return "", 错误
	}
	return 绝对, nil
}

// 附件入库 插一行（暂挂或已挂都行，发言号 0 就是暂挂）。返回主键。
func 附件入库(发言号, 会话号 int64, 名称, 相对路径 string, 字节数 int64, 摘要, MIME string, 上传人 int64) (int64, error) {
	号 := int64(0)
	错误 := 串行执行("附件入库", func() error {
		if 错误 := 数据库_准备(`INSERT INTO 附件 (发言ID, 会话ID, 原始文件名, 相对路径, 字节数, SHA256, MIME, 上传人, 时间, 状态)
			VALUES (?,?,?,?,?,?,?,?,?,1);`); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		数据库_绑定整数64(1, 发言号)
		数据库_绑定整数64(2, 会话号)
		数据库_绑定文本(3, 名称)
		数据库_绑定文本(4, 相对路径)
		数据库_绑定整数64(5, 字节数)
		数据库_绑定文本(6, 摘要)
		数据库_绑定文本(7, MIME)
		数据库_绑定整数64(8, 上传人)
		数据库_绑定整数64(9, 现在毫秒())
		数据库_下一行()
		if 码 := 数据库_错误码(); 码 != 0 && 码 != 100 && 码 != 101 {
			return fmt.Errorf("附件入库失败（码 %d）：%s", 码, 数据库_错误文本())
		}
		号 = 数据库_最后行号()
		return nil
	})
	return 号, 错误
}

// 收附件 收一张图：MIME 认表 → 按 sha256 落盘（同内容天然同一份文件）→ 入库。
//
// ★上限在这里判死，不在界面判：界面那条「选文件时拦一下」是给好人省流量的，
//   真防线必须是服务端这一道（curl 直接怼接口时它得答得出为什么拒）。
func 收附件(用户号 int64, 会话号 int, 原始名, MIME string, 数据 []byte) (附件条目, error) {
	出 := 附件条目{}
	MIME = strings.ToLower(strings.TrimSpace(strings.Split(MIME, ";")[0]))
	扩展名, 认得 := 图片扩展名[MIME]
	if !认得 {
		return 出, fmt.Errorf("这类型我们不收：%s（只收 png/jpeg/gif/webp/bmp）", MIME)
	}
	if len(数据) == 0 {
		return 出, errors.New("文件是空的")
	}
	if len(数据) > 附件单文件上限 {
		return 出, fmt.Errorf("太大：%s（单文件上限 %d MB）", 报字节(int64(len(数据))), 附件单文件上限>>20)
	}
	摘要数组 := sha256.Sum256(数据)
	摘要串 := hex.EncodeToString(摘要数组[:])
	if len(摘要串) != 64 { // 防的是我自己写错：sha256 十六进制恒 64 位，短了就是哈希没算对
		return 出, fmt.Errorf("哈希长度不对：%d 位", len(摘要串))
	}
	// ★重复上传不管是谁传的、也不去复用别人的记录：库里各留各的行（谁的哪一次上传各一条），
	//   盘上则天然只有一份——文件名就是内容的 sha256，上面 Stat 撞上就不重写。
	//   谁该留谁该清不在这判，统一交给 清没人用的附件：只看有没有发言还在用它。
	临时根, 错误 := 附件临时目录()
	if 错误 != nil {
		return 出, 错误
	}
	// ★一层子目录都不加（老板定：tmp\附件\ 这一层也不要，才能真正做到除重——时间／原始名／大小这些
	//   参数库里全有，盘上不必再分一档）。分过档的两种都错过：按天摆一层，同一张图今天贴一次、明天再贴
	//   一次就落成两份；不分成天却停在 tmp\附件\，也跟 <exe>	mp\<sha256>.<ext> 这个统一口径不一致。
	//   现在 tmp 下一个哈希名对应一种内容，全局唯一。
	文件名 := 摘要串 + 扩展名
	目标 := filepath.Join(临时根, 文件名)
	// 已存在就不重写：文件名就是内容的哈希，存在即同内容，重写只是白动一次盘。
	if _, 错误 := os.Stat(目标); 错误 != nil {
		if 错误 := os.WriteFile(目标, 数据, 0o644); 错误 != nil {
			return 出, fmt.Errorf("写附件文件失败：%v", 错误)
		}
	}
	相对 := 附件临时相对 + "/" + 文件名
	原始名 = strings.TrimSpace(filepath.Base(filepath.FromSlash(strings.ReplaceAll(原始名, "\\", "/"))))
	if len([]rune(原始名)) > 120 { // 只截展示名，不参与落盘名，所以截它不伤路径安全
		原始名 = string([]rune(原始名)[:120])
	}
	号, 错误 := 附件入库(附件暂挂, int64(会话号), 原始名, 相对, int64(len(数据)), 摘要串, MIME, 用户号)
	if 错误 != nil {
		return 出, 错误
	}
	return 附件条目{ID: 号, 发言ID: 附件暂挂, 会话ID: 会话号, 名称: 原始名,
		相对路径: 相对, 字节数: int64(len(数据)), MIME: MIME, 上传人: 用户号}, nil
}

// 读附件 按号取一行（只认 状态=1）。取图与拼给 Pi 的路径都从这里过。
func 读附件(号 int64) (附件条目, bool, error) {
	出 := 附件条目{}
	找到 := false
	错误 := 串行执行("读附件", func() error {
		if 错误 := 数据库_准备(`SELECT ID, 发言ID, 会话ID, 原始文件名, 相对路径, 字节数, MIME, 上传人, 时间
			FROM 附件 WHERE ID=? AND 状态=1;`); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		数据库_绑定整数64(1, 号)
		if !数据库_下一行() {
			return nil
		}
		出 = 读附件行()
		找到 = true
		return nil
	})
	return 出, 找到, 错误
}

// 挂附件到发言 把「暂挂」的附件认到这条发言上。两个条件缺一不可：
//
//	★只认「这张还暂着」：发言ID 必须还是 0（不许把已挂的图改挂别处）。
//	★不认上传人（老板 11-29 定：是不是别人的不用管）——同一台机器上都是登录进来的自己人，
//	  拦这个只会让「换了个浏览器登录、图挂不上」这类事冒出来，防不住任何真威胁。
//	★一条 SQL 一个号，不拼 IN：号们 是外部传来的串，拼进 SQL 就是自己给自己挖注入坑。
//
// 回来两个数：真挂上的、以及因「这句上已经有同一张图」被剔掉的。
// ★剔重是必需的（老板 11-29：按 sha256 天然除重）：重说同一句时 同内容顶回 会复用原发言行，
//   而重贴的那张图哈希一模一样——不挡就会在同一句发言上摆出两张一模一样的缩略图。
//   剔掉只置 状态=0：不删库行、不删文件（那文件本就是和原来那张共用的）。
func 挂附件到发言(发言号 int64, 号们 []int64) (int, int, error) {
	挂上 := 0
	剔重 := 0
	for _, 号 := range 号们 {
		if 号 <= 0 {
			continue
		}
		重复 := false
		错误 := 串行执行("看这句上是否已有这张图", func() error {
			if 错误 := 数据库_准备(`SELECT COUNT(*) FROM 附件
				WHERE 发言ID=? AND 状态=1 AND SHA256=(SELECT SHA256 FROM 附件 WHERE ID=?);`); 错误 != nil {
				return 错误
			}
			defer 数据库_释放()
			数据库_绑定整数64(1, 发言号)
			数据库_绑定整数64(2, 号)
			if 数据库_下一行() {
				重复 = 数据库_取列整数(0) > 0
			}
			return nil
		})
		if 错误 != nil {
			return 挂上, 剔重, 错误
		}
		if 重复 {
			错误 := 串行执行("剔重复图", func() error {
				if 错误 := 数据库_准备("UPDATE 附件 SET 状态=0 WHERE ID=? AND 发言ID=0;"); 错误 != nil {
					return 错误
				}
				defer 数据库_释放()
				数据库_绑定整数64(1, 号)
				数据库_下一行()
				剔重 += 数据库_变更行数()
				return nil
			})
			if 错误 != nil {
				return 挂上, 剔重, 错误
			}
			continue
		}
		错误 = 串行执行("挂附件到发言", func() error {
			if 错误 := 数据库_准备(`UPDATE 附件 SET 发言ID=? WHERE ID=? AND 发言ID=0 AND 状态=1;`); 错误 != nil {
				return 错误
			}
			defer 数据库_释放()
			数据库_绑定整数64(1, 发言号)
			数据库_绑定整数64(2, 号)
			数据库_下一行()
			if 码 := 数据库_错误码(); 码 != 0 && 码 != 100 && 码 != 101 {
				return fmt.Errorf("挂附件失败（码 %d）：%s", 码, 数据库_错误文本())
			}
			挂上 += 数据库_变更行数()
			return nil
		})
		if 错误 != nil {
			return 挂上, 剔重, 错误
		}
	}
	return 挂上, 剔重, nil
}

// 删附件 把一张图从它挂着的那条发言／总结上摘掉，并在「发言记录里再没有任何一行用到它」时
// 把盘上那份真删掉（老板 12-03 点名这条判据）。
//
// 三步一把尺，与 清没人用的附件 完全同源：
//  ① 先问身份：这张确实挂在 发言号 上吗？挂错了就一字节都不动（两个号一起进 WHERE，传错号搜不动）。
//  ② 行标 0、发言ID 回 0：从这一拍起它不再算引用。
//  ③ 再问 同图还有谁在用（同 相对路径、状态=1、除自己）：还有一行在用就**绝不能碰文件**——
//     文件名＝内容 sha256，重复上传共用同一份，删了那边就变「图怎么没了」；查库失败也按「有人在用」回。
// 只有 ③ 说没人用，才真删那份文件。
//
// 回来：摘掉几行、盘上那份删了没。
func 删附件(发言号, 附件号 int64) (int, bool, error) {
	if 发言号 <= 0 || 附件号 <= 0 {
		return 0, false, fmt.Errorf("发言号与附件号都得是真号")
	}
	相对 := ""
	错误 := 串行执行("删附件-问身份", func() error {
		if 错误 := 数据库_准备("SELECT 相对路径 FROM 附件 WHERE ID=? AND 发言ID=? AND 状态=1;"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		数据库_绑定整数64(1, 附件号)
		数据库_绑定整数64(2, 发言号)
		if 数据库_下一行() {
			相对 = 数据库_取列文本(0)
		}
		return nil
	})
	if 错误 != nil {
		return 0, false, 错误
	}
	if 相对 == "" {
		return 0, false, nil // 这张不挂在 发言号 上：什么都不动，上层照实报
	}
	摘掉 := 0
	错误 = 串行执行("删附件-作废行", func() error {
		if 错误 := 数据库_准备("UPDATE 附件 SET 状态=0, 发言ID=0 WHERE ID=? AND 状态=1;"); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		数据库_绑定整数64(1, 附件号)
		数据库_下一行()
		if 码 := 数据库_错误码(); 码 != 0 && 码 != 100 && 码 != 101 {
			return fmt.Errorf("作废附件行失败（码 %d）：%s", 码, 数据库_错误文本())
		}
		摘掉 = 数据库_变更行数()
		return nil
	})
	if 错误 != nil || 摘掉 == 0 {
		return 摘掉, false, 错误
	}
	if 同图还有谁在用(相对, 附件号) {
		return 摘掉, false, nil // 同一份文件还有人在用：只摘自己这一行，盘上那份留着
	}
	绝对, 错误 := 附件绝对路径(相对)
	if 错误 != nil {
		警告f("附件#%d 已作废，但相对路径不合法（%s），盘上那份没去碰：%v", 附件号, 相对, 错误)
		return 摘掉, false, nil
	}
	if 删错 := os.Remove(绝对); 删错 != nil && !os.IsNotExist(删错) {
		警告f("附件#%d 已作废，但盘上那份没删掉（%s）：%v（下一轮 清没人用的附件 会再收）", 附件号, 相对, 删错)
		return 摘掉, false, nil
	}
	return 摘掉, true, nil
}

// 列发言附件 一次拿一批发言的附件，按发言号分组（时间升序＝贴图的先后）。
// 时间线一趟回几百条发言，逐条查就是几百枪；这里一趟 IN 拿全（号是 int64，拼串不引入注入面）。
func 列发言附件(发言号们 []int64) (map[int64][]附件条目, error) {
	出 := map[int64][]附件条目{}
	净 := make([]int64, 0, len(发言号们))
	for _, 号 := range 发言号们 {
		if 号 > 0 {
			净 = append(净, 号)
		}
	}
	if len(净) == 0 {
		return 出, nil
	}
	串 := make([]string, 0, len(净))
	for _, 号 := range 净 {
		串 = append(串, strconv.FormatInt(号, 10))
	}
	错误 := 串行执行("列发言附件", func() error {
		if 错误 := 数据库_准备(`SELECT ID, 发言ID, 会话ID, 原始文件名, 相对路径, 字节数, MIME, 上传人, 时间
			FROM 附件 WHERE 发言ID IN (` + strings.Join(串, ",") + `) AND 状态=1 ORDER BY 时间 ASC, ID ASC;`); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		for 数据库_下一行() {
			条 := 读附件行()
			出[条.发言ID] = append(出[条.发言ID], 条)
		}
		return nil
	})
	return 出, 错误
}

// 读附件行 把当前语句行的 9 个列摊成 附件条目（列序与上面两处 SELECT 一致）。
func 读附件行() 附件条目 {
	return 附件条目{
		ID:   数据库_取列整数64(0),
		发言ID: 数据库_取列整数64(1),
		会话ID: 数据库_取列整数(2),
		名称:   数据库_取列文本(3),
		相对路径: 数据库_取列文本(4),
		字节数:  数据库_取列整数64(5),
		MIME: 数据库_取列文本(6),
		上传人:  数据库_取列整数64(7),
		时间:   数据库_取列整数64(8),
	}
}

// 报字节 人话字节数，报错文案用。
func 报字节(数 int64) string {
	switch {
	case 数 >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(数)/float64(1<<20))
	case 数 >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(数)/float64(1<<10))
	default:
		return fmt.Sprintf("%d 字节", 数)
	}
}

// 归档附件 把一条发言留在 tmp 里的图搬进 attachments（发言被收为总结时调）。
//
// 搬一个改一个，不批量：文件名就是哈希，归档区按 哈希前两位 分目录——
// 同一张图无论谁贴几次，归档后就是同一个目标名，搬第二次会因源文件已不在而自然跳过。
//
// ★取消钦定（取消总结）不往回搬：搬回去只是多一次动盘的机会，换不来任何东西——这条发言的
//   字还在台账上，图就该跟着在；真要清它，走的是引用判据（那句作废了才轮到它），跟在哪儿无关。
// ★文件搬成功才改库里的 相对路径：反过来写一旦 rename 失败，库里指向的就是一个不存在的位置。
func 归档附件(发言号 int64) (int, error) {
	表, 错误 := 列发言附件([]int64{发言号})
	if 错误 != nil {
		return 0, 错误
	}
	搬成 := 0
	for _, 条 := range 表[发言号] {
		if 附件已归档(条.相对路径) {
			continue // 已经长留了，重复收为总结不该报失败
		}
		源, 错误 := 附件绝对路径(条.相对路径)
		if 错误 != nil {
			警告f("附件#%d 临时路径不合法（%s）：%v", 条.ID, 条.相对路径, 错误)
			continue
		}
		哈希 := strings.TrimSuffix(filepath.Base(源), filepath.Ext(源))
		目标根, 错误 := 附件目录()
		if 错误 != nil {
			return 搬成, 错误
		}
		分目录 := filepath.Join(目标根, 哈希[:min(2, len(哈希))])
		if 错误 := os.MkdirAll(分目录, 0o755); 错误 != nil {
			警告f("建归档分目录失败：%v", 错误)
			continue
		}
		目标 := filepath.Join(分目录, filepath.Base(源))
		if _, 错误 := os.Stat(目标); 错误 != nil {
			// ★进仓库分三种走法，目标都是「重复降到最少」（老板 2026-12-02）：
			//   ① 同内容还被别的活行引用着（文件名＝内容 sha256，重复上传共用一份）→ 只能复制，
			//     搬走会让那几行变「图不在了」；tmp 那份归它们继续用，以后的清交给引用判据。
			//   ② 一个活行都不剩 → 直接改名搬走，tmp 里一字节不留。
			//   ③ 搬不动（Windows 上文件正被占用，改名会直接失败）→ 同样退化成复制：宁可 tmp 多留一份
			//     等下次清理，也不能让仓库里缺这一张——归档失败才是真丢图。
			搬成 := false
			if !同图还有谁在用(条.相对路径, 条.ID) {
				if 错误 := os.Rename(源, 目标); 错误 == nil {
					搬成 = true
				} else {
					日志f("归档附件#%d 搬不动（%v），改复制一份进仓库：%s", 条.ID, 错误, 目标)
				}
			}
			if !搬成 {
				if 错误 := 复制文件(源, 目标); 错误 != nil {
					警告f("归档附件#%d（%s → %s）搬也搬不动、复制也不成：%v", 条.ID, 源, 目标, 错误)
					continue
				}
			}
		}
		相对 := 附件目录名 + "/" + 哈希[:min(2, len(哈希))] + "/" + filepath.Base(源)
		错误 = 串行执行("改附件归档路径", func() error {
			if 错误 := 数据库_准备("UPDATE 附件 SET 相对路径=? WHERE ID=?;"); 错误 != nil {
				return 错误
			}
			defer 数据库_释放()
			数据库_绑定文本(1, 相对)
			数据库_绑定整数64(2, 条.ID)
			数据库_下一行()
			return nil
		})
		if 错误 != nil {
			警告f("归档附件#%d 改库失败：%v（文件已在 %s）", 条.ID, 错误, 目标)
			continue
		}
		搬成++
	}
	if 搬成 > 0 {
		日志f("发言#%d 收为总结：%d 张图已从 tmp 归档到 %s", 发言号, 搬成, 附件目录名)
	}
	return 搬成, nil
}

// 附件清理报告 清没人用的附件 的回话。默认干跑：先把「会清哪些」摊给人看一遍。
type 附件清理报告 struct {
	干跑  bool
	行数  int // 扫到的附件行（含已经标过 0 的）
	在用  int // 有活发言挂着的 → 保留
	松手  int // 没人用了、这次要标 0 的行
	文件数 int // 一行都不再引用、该删的盘上文件
	省字节 int64
	明细  []string // 给人看的前若干条，别把屏刷满
}

// 清没人用的附件 ★附件去留的唯一判据（老板 2026-11-29 定）：有没有地方在用它。
//
//	在用＝它挂着的那条发言还活着（发言记录.状态>0）→ 保留，无论躺在 tmp 还是 attachments。
//	没地方用＝还没挂到任何发言（贴了没发／传完就关页面），或者挂着它的那句已经作废（状态=0）
//	         → 行标 0，盘上那份文件在「没有任何一行再引用它」时删掉。
//
// 三条不能含糊的地方：
//  ① 判据是引用，不是时间。以前那套「tmp 按天过期」会误删还没发出去的图，也会漏掉
//     躺在 attachments 里再没人看的死图——两头都不准，已整个废掉。
//  ② 文件是与重复上传共享的（文件名＝内容 sha256），所以删文件前必须再查一次还有没有
//     活行引用这个路径；有一行在用就不许碰。
//  ③ 默认干跑，要真删必须显式落笔（跟 --迁路径／--迁路径-落笔 同一惯例）。
func 清没人用的附件(落笔 bool) (附件清理报告, error) {
	报 := 附件清理报告{干跑: !落笔}
	松手们 := []int64{}
	候选 := map[string]int64{} // 相对路径 → 字节数（只为算「省多少地方」）
	错误 := 串行执行("盘附件引用", func() error {
		if 错误 := 数据库_准备(`SELECT a.ID, a.相对路径, a.字节数, a.状态,
				CASE WHEN a.发言ID = 0 THEN 0
				     ELSE (SELECT COUNT(*) FROM 发言记录 f WHERE f.ID = a.发言ID AND f.状态 > 0) END
			FROM 附件 a ORDER BY a.ID;`); 错误 != nil {
			return 错误
		}
		defer 数据库_释放()
		for 数据库_下一行() {
			号 := 数据库_取列整数64(0)
			相对 := 数据库_取列文本(1)
			状态 := 数据库_取列整数(3)
			在用 := 数据库_取列整数(4)
			报.行数++
			候选[相对] = 数据库_取列整数64(2)
			if 在用 > 0 {
				报.在用++
				continue
			}
			if 状态 != 1 {
				continue // 早就标过 0，不用再松一次手（但那份文件仍要查有没有人用）
			}
			松手们 = append(松手们, 号)
			报.松手++
			if len(报.明细) < 20 {
				报.明细 = append(报.明细, fmt.Sprintf("附件#%d（%s）", 号, 相对))
			}
		}
		return nil
	})
	if 错误 != nil {
		return 报, 错误
	}
	if 落笔 {
		for _, 号 := range 松手们 {
			错误 := 串行执行("附件标没人用", func() error {
				if 错误 := 数据库_准备("UPDATE 附件 SET 状态=0 WHERE ID=?;"); 错误 != nil {
					return 错误
				}
				defer 数据库_释放()
				数据库_绑定整数64(1, 号)
				数据库_下一行()
				return nil
			})
			if 错误 != nil {
				return 报, 错误
			}
		}
	}
	排除 := "0"
	for _, 号 := range 松手们 {
		排除 += "," + strconv.FormatInt(号, 10)
	}
	路径们 := make([]string, 0, len(候选))
	for 相对 := range 候选 {
		路径们 = append(路径们, 相对)
	}
	for _, 相对 := range 路径们 {
		还有人 := 0
		错误 := 串行执行("查文件还有谁在用", func() error {
			if 错误 := 数据库_准备(`SELECT COUNT(*) FROM 附件 WHERE 相对路径=? AND 状态=1 AND ID NOT IN (` + 排除 + `);`); 错误 != nil {
				return 错误
			}
			defer 数据库_释放()
			数据库_绑定文本(1, 相对)
			if 数据库_下一行() {
				还有人 = 数据库_取列整数(0)
			}
			return nil
		})
		if 错误 != nil {
			return 报, 错误
		}
		if 还有人 > 0 {
			continue // 重复上传共享的这份还有人用，碰不得
		}
		绝对, 错误 := 附件绝对路径(相对)
		if 错误 != nil {
			continue // 路径本来就不合法（库里被手工改过）：当它不存在
		}
		信息, 错误 := os.Stat(绝对)
		if 错误 != nil {
			continue // 盘上已经没有这份了，没什么可清
		}
		报.文件数++
		报.省字节 += 信息.Size()
		if 落笔 {
			if 错误 := os.Remove(绝对); 错误 != nil {
				警告f("删没人用的附件文件 %s 失败：%v", 绝对, 错误)
				continue
			}
		}
	}
	return 报, nil
}

// 附件内联上限 单张图超过这个字节数就不塞进 待发 回包，退一行磁盘路径让 Pi 自己去读。
// 为什么卡这一道：回包挂在心跳上，一张 20MB 的图 base64 完 27MB，会把整趟交流顶爆；
// 而真到那么大的文件，Pi 用它自己的读文件工具去看反而合适。
const 附件内联上限 = 4 << 20

// 附件图 把一条发言的图摊成两份东西：给正文补的那几行字，和能直接投进 Pi 的图片块。
//
// ★老板 2026-11-29 定「会话屏上要看得见对应的图」。原先只把绝对路径当字递下去，Pi 的会话里
// 就是一行文件名——屏幕上摆不出图，模型还得再花一次工具调用才看得见内容。现在字节跟着回包走，
// 插件投成真正的 ImageContent（pi.sendUserMessage 收 `string | (TextContent|ImageContent)[]`），
// 屏幕上就是图本身。
//
//	内联得了：正文补「【图片】原名 〔附件号〕」，字节进 图片块
//	太大　的：正文补「【图片】原名 〔附件号〕 <磁盘绝对路径>」，不进 图片块（Pi 自己去读那份）
//
// ★〔附件号〕是给中间栏画图用的，不是给人看的装饰：图走 base64 图块后，正文里只剩一个名字，
//
//	界面拿不到任何可寻址的东西（base64 又不能内联进 DOM），结果是**上传链全绿、屏幕上就是没图**
//	（2026-11-29 老板两张截图钉的就是这个）。有这个号，界面直接 `/附件/<号>` 取字节，不碰路径。
// 附件引用 是给界面画图用的一小段标记：〔附件12〕。挑中文括号是因为它既不像 markdown 标签、
// 也不像路径，Pi 整段读过去也不会把它当成什么指令。
func 附件引用(号 int64) string { return "〔附件" + fmt.Sprintf("%d", 号) + "〕" }

func 附件图(发言号 int64) (string, []map[string]any) {
	表, 错误 := 列发言附件([]int64{发言号})
	if 错误 != nil {
		警告f("查发言#%d 的附件失败：%v（这条照发，只是 Pi 看不到图）", 发言号, 错误)
		return "", nil
	}
	行 := []string{}
	块 := []map[string]any{}
	for _, 条 := range 表[发言号] {
		绝对, 错误 := 附件绝对路径(条.相对路径)
		if 错误 != nil {
			警告f("附件#%d 路径不合法（%s）：%v", 条.ID, 条.相对路径, 错误)
			continue
		}
		数据, 错误 := os.ReadFile(绝对)
		if 错误 != nil {
			警告f("附件#%d 读不出来（%s）：%v", 条.ID, 绝对, 错误)
			continue
		}
		if len(数据) > 附件内联上限 {
			行 = append(行, "【图片】"+条名称(条)+附件引用(条.ID)+" "+绝对)
			continue
		}
		行 = append(行, "【图片】"+条名称(条)+附件引用(条.ID))
		块 = append(块, map[string]any{
			"ID": 条.ID, "名称": 条名称(条),
			"type": "image", "mimeType": 条.MIME,
			"data": base64.StdEncoding.EncodeToString(数据),
		})
	}
	尾 := ""
	if len(行) > 0 {
		尾 = "\n" + strings.Join(行, "\n")
	}
	return 尾, 块
}

// 补附件 给要下发给插件的那批发言补上图（正文那几行字 + 图片块）。内容 只在**下发**这一份里改，
// 库里那条一个字不动 —— 人在时间线上看到的是自己打的字，不该被这几行糊上。
func 补附件(条目s []发言条目) {
	for i := range 条目s {
		尾, 块 := 附件图(条目s[i].ID)
		条目s[i].内容 += 尾
		条目s[i].图片 = 块
	}
}

// ── HTTP ────────────────────────────────────────────────────────────────────

// 处理上传附件 POST /上传附件  multipart/form-data：file（单文件）+ 会话ID（可空，只为登记归属）
//
// 一趟一图，不回整批：界面贴几张就发几趟，各自拿到自己的号，谁传失败谁自己变红重试，
// 不像整批那样一张拖垮其余。
func 处理上传附件(响应 http.ResponseWriter, 请求 *http.Request) {
	用户号, 有效登录 := 当前用户(请求)
	if !有效登录 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	// 总请求体先卡住，防一张 2GB 的东西把内存吃掉（多张图各是各的请求，互不叠加）。
	请求.Body = http.MaxBytesReader(响应, 请求.Body, 附件单文件上限+1<<20)
	// maxMemory 给到单文件上限：文件留在内存里读，一个临时文件都不落（老板规矩：不往系统 temp 撒东西）。
	if 错误 := 请求.ParseMultipartForm(附件单文件上限); 错误 != nil {
		回JSON(响应, http.StatusBadRequest, map[string]any{"状态": "错", "原因": "表单读不出来：" + 错误.Error()})
		return
	}
	文件, 头, 错误 := 请求.FormFile("file")
	if 错误 != nil {
		回JSON(响应, http.StatusBadRequest, map[string]any{"状态": "错", "原因": "没带上 file 这个文件"})
		return
	}
	defer 文件.Close()
	数据, 错误 := io.ReadAll(io.LimitReader(文件, 附件单文件上限+1))
	if 错误 != nil {
		回JSON(响应, http.StatusBadRequest, map[string]any{"状态": "错", "原因": "读文件失败：" + 错误.Error()})
		return
	}
	会话号, _ := strconv.Atoi(请求.FormValue("会话ID"))
	会话号 = 内部号(会话号) // ★对外号→内部号，详见 内部号
	MIME := 头.Header.Get("Content-Type")
	if MIME == "" {
		MIME = 嗅MIME(数据)
	}
	条, 错误 := 收附件(用户号, 会话号, 头.Filename, MIME, 数据)
	if 错误 != nil {
		回JSON(响应, http.StatusBadRequest, map[string]any{"状态": "错", "原因": 错误.Error()})
		return
	}
	日志f("用户#%d 上传附件#%d（%s，%s，会话 %d，tmp 暂存）", 用户号, 条.ID, 条.MIME, 报字节(条.字节数), 会话号)
	回JSON(响应, http.StatusOK, map[string]any{"状态": "ok", "附件": 附件JSON(条)})
}

// 处理取附件 GET /附件/<号>  回原图字节。
//
// 只有这一处走 GET 带路径段：`<img src>` 发不出 POST，也带不上自造的请求头。
// 号 是内部主键，不透明也不可猜出内容，长缓存安全（同一条的内容永不改）。
func 处理取附件(响应 http.ResponseWriter, 请求 *http.Request) {
	用户号, 有效登录 := 当前用户(请求)
	if !有效登录 {
		http.Error(响应, "未登录", http.StatusUnauthorized)
		return
	}
	号, 错误 := strconv.ParseInt(strings.TrimPrefix(请求.URL.Path, "/附件/"), 10, 64)
	if 错误 != nil || 号 <= 0 {
		http.Error(响应, "附件号不对", http.StatusBadRequest)
		return
	}
	条, 找到, 错误 := 读附件(号)
	if 错误 != nil {
		http.Error(响应, "查不到", http.StatusInternalServerError)
		return
	}
	if !找到 {
		http.Error(响应, "没有这个附件", http.StatusNotFound)
		return
	}
	绝对, 错误 := 附件绝对路径(条.相对路径)
	if 错误 != nil {
		http.Error(响应, "路径不合法", http.StatusForbidden)
		return
	}
	数据, 错误 := os.ReadFile(绝对)
	if 错误 != nil {
		// 最常见的原因是那份被 清附件 收走了（贴了没发、或挂着它的那句已作废）—— 文案照实说。
		警告f("读附件#%d（%s）失败：%v", 号, 绝对, 错误)
		http.Error(响应, "文件读不出来（那份已被清附件收走：贴了没发、或挂着它的那句已作废）", http.StatusNotFound)
		return
	}
	响应.Header().Set("Content-Type", 条.MIME)
	响应.Header().Set("Cache-Control", "private, max-age=86400")
	响应.Header().Set("Content-Length", strconv.Itoa(len(数据)))
	响应.Write(数据)
	_ = 用户号
}

// 图片MIME按扩展名 是 图片扩展名 的反查，给 /盘图 用：那边手里只有一条路径、没有 MIME，
// 得从扩展名反推 Content-Type——反推不出来就当它不是图。
func 图片MIME按扩展名(路径 string) (string, bool) {
	扩展 := strings.ToLower(filepath.Ext(路径))
	for MIME, 名 := range 图片扩展名 {
		if 名 == 扩展 {
			return MIME, true
		}
	}
	return "", false
}

// 盘图落地 的四道边界，各配一个哨兵错误：HTTP 层照它决定回 403/404/413/415，日志也分得清是谁挡的。
var (
	盘图没有 = errors.New("文件不存在")
	盘图越界 = errors.New("路径越出运行根")
	盘图太大 = errors.New("图太大，界面不摆")
	盘图非图 = errors.New("不是能显示的图片类型")
)

// 盘图临时根 系统临时文件夹（求过软链的真身）。
//
// ★为什么放开这一棵（老板 2026-12-02：截图的临时文件在网页端放在系统的临时文件夹下）：
// 截图落在 %TEMP%，正文里带回来的就是那条绝对路径；原先 盘图落地 只认运行根，界面拿到就是一行死路径。
// 只放开这一棵树，不放整盘：扩展名白名单仍在最前面挡着，配置、库、密钥一个字节都读不出来。
func 盘图临时根() string {
	系统 := os.TempDir()
	真身, 错误 := filepath.EvalSymlinks(系统)
	if 错误 != nil {
		return filepath.Clean(系统)
	}
	return filepath.Clean(真身) // Windows 的 %TEMP% 常是 ADMINI~1 这种 8.3 短名，不展成实身跟人家对不上号
}

// 在盘图放行根内 判一条路径（最好是已 EvalSymlinks 的真身）在不在那两棵放行根里：运行根、系统临时文件夹。
func 在盘图放行根内(路径 string) bool {
	if _, 错误 := 展开运行根路径(路径); 错误 == nil {
		return true
	}
	相, 错误 := filepath.Rel(盘图临时根(), filepath.Clean(filepath.FromSlash(路径)))
	return 错误 == nil && 相 != ".." && !strings.HasPrefix(filepath.ToSlash(相), "../")
}

// 盘图定位 把界面递来的三种写法（运行根相对、运行根内绝对、系统 temp 绝对）落成一条本地路径。
// 先按运行根试，试不通再当它是系统 temp 下的绝对路径：反过来会把运行根里的相对写法想当然。
func 盘图定位(串 string) (string, error) {
	绝对, 错误 := 展开运行根路径(串)
	if 错误 == nil {
		return 绝对, nil
	}
	试 := filepath.Clean(filepath.FromSlash(strings.TrimSpace(串)))
	if 实, 错 := filepath.EvalSymlinks(试); 错 == nil {
		试 = 实
	}
	if 在盘图放行根内(试) {
		return 试, nil
	}
	return "", 错误 // 报回运行根那道的原错，日志里看得出是哪一步没接上
}

// 盘图落地 把正文里出现的一条路径过一遍边界，回真身绝对路径与 MIME。抽成纯函数是为了好测：
// 这四道杠是安全边界，必须能脱离 HTTP、脱离登录态直接钉住（Test盘图只放放行根内的图）。
//
//	① 扩展名必须在图片白名单里——这不是个通用文件查看器，读不出 配置、库、密钥；
//	② 路径必须落在放行根内（运行根 或 系统临时文件夹；展开运行根路径 把 .. 折完之后还要复查，防 sessions\..\..\Windows 蒙混）；
//	③ 符号链接要看真身：EvalSymlinks 之后再复查一遍放行根，防一条链子把根外的东西牵进来；
//	④ 大小卡 附件单文件上限，别拿一张 20MB 的图把界面拖死。
func 盘图落地(串 string) (string, string, error) {
	串 = strings.TrimSpace(串)
	if 串 == "" {
		return "", "", fmt.Errorf("没带上路径")
	}
	MIME, 是图 := 图片MIME按扩展名(串)
	if !是图 {
		return "", "", fmt.Errorf("%w（只放 png/jpg/gif/webp/bmp）：%s", 盘图非图, 串)
	}
	绝对, 错误 := 盘图定位(串)
	if 错误 != nil {
		return "", "", fmt.Errorf("%w：%v", 盘图越界, 错误)
	}
	真身, 错误 := filepath.EvalSymlinks(绝对)
	if 错误 != nil {
		return "", "", fmt.Errorf("%w：%v", 盘图没有, 错误)
	}
	if !在盘图放行根内(真身) {
		return "", "", fmt.Errorf("%w：软链真身不在放行根内 %s", 盘图越界, 真身)
	}
	信息, 错误 := os.Stat(真身)
	if 错误 != nil {
		return "", "", fmt.Errorf("%w：%v", 盘图没有, 错误)
	}
	if 信息.IsDir() {
		return "", "", fmt.Errorf("%w：那是个目录", 盘图没有)
	}
	if 信息.Size() > 附件单文件上限 {
		return "", "", fmt.Errorf("%w：%s（上限 %s）", 盘图太大, 报字节(信息.Size()), 报字节(附件单文件上限))
	}
	return 真身, MIME, nil
}

// 处理取盘图 GET /盘图?径=<绝对或相对路径>
//
// ★为什么要开这个口（老板 2026-11-29：把中间显示图片的功能做全）：附件那条链只认附件表里的号，
// 可 Pi 那侧带出来的图（它读过的截图、它自己生成的图）压根不在附件表里，中间拿到就是一行死路径。
// 这个口负责把「正文里出现的一张磁盘图片」变成 <img> 真能指的字节；边界全在 盘图落地 里，一道不松。
// ★必须登录：跟 /附件/ 同口径，不给匿名开一个读盘口子。
func 处理取盘图(响应 http.ResponseWriter, 请求 *http.Request) {
	if _, 有效登录 := 当前用户(请求); !有效登录 {
		http.Error(响应, "未登录", http.StatusUnauthorized)
		return
	}
	串 := 请求.URL.Query().Get("径")
	真身, MIME, 错误 := 盘图落地(串)
	if 错误 != nil {
		码 := http.StatusForbidden
		switch {
		case errors.Is(错误, 盘图非图):
			码 = http.StatusUnsupportedMediaType
		case errors.Is(错误, 盘图没有):
			码 = http.StatusNotFound
		case errors.Is(错误, 盘图太大):
			码 = http.StatusRequestEntityTooLarge
		}
		http.Error(响应, 错误.Error(), 码)
		return
	}
	数据, 错误 := os.ReadFile(真身)
	if 错误 != nil {
		http.Error(响应, "文件读不出来", http.StatusNotFound)
		return
	}
	响应.Header().Set("Content-Type", MIME)
	响应.Header().Set("Cache-Control", "private, max-age=300")
	响应.Write(数据)
}

// 嗅MIME 客户端没报类型时按文件头嗅一下。截图工具与浏览器一般会带，这里只兜底。
func 嗅MIME(数据 []byte) string {
	switch {
	case len(数据) > 8 && string(数据[1:4]) == "PNG":
		return "image/png"
	case len(数据) > 3 && 数据[0] == 0xFF && 数据[1] == 0xD8:
		return "image/jpeg"
	case len(数据) > 6 && string(数据[:3]) == "GIF":
		return "image/gif"
	case len(数据) > 12 && string(数据[:4]) == "RIFF" && string(数据[8:12]) == "WEBP":
		return "image/webp"
	case len(数据) > 2 && string(数据[:2]) == "BM":
		return "image/bmp"
	default:
		return ""
	}
}
