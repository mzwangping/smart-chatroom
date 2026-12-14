// 附件（截图/贴图）这条链的回归（2026-11-29）。
//
// 钉的是老板 2026-11-29 定的那句口径，一条测试对一句：
//
//	① 上传的图先落 <exe>\tmp\附件\<日期>\，不是直接进 attachments；
//	② 只有这条发言被收为总结，图才搬进 <exe>\attachments 长留（归档附件）；
//	③ 重复贴同一张图：库里各留一条记录，盘上只有一份（文件名＝图片内容的 sha256）；
//	④ 图挂不挂得上发言看两件事：上传人对不对、这图是不是还挂着别的发言；
//	⑤ 给 Pi 的是磁盘绝对路径（它自己拿读文件工具去看），界面拿的是 /附件/<号>。
//
// ★这里验的是「文件真的挪了地方」，不是 SQL 改没改：库里的 相对路径 写对了但文件没动，
//
//	那份文件一旦没发言引用了，--清附件 就会把它收走——那正是这条链最容易坏的地方。
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 假PNG 只要文件头对得上就行：服务端不解像素，验的是落盘与搬移。
var 假PNG = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 'g', 'o', '2', '9'}

// 附件测试运行根 把运行根钉到项目 tmp 下，测试造的图才不会散到真运行区去。
func 附件测试运行根(t *testing.T) string {
	t.Helper()
	绝对, 错误 := filepath.Abs(filepath.Join("..", "tmp", "附件测试"))
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.RemoveAll(绝对); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.MkdirAll(绝对, 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	设测试运行根(绝对)
	return 绝对
}

func 在盘上(路径 string) bool {
	_, 错误 := os.Stat(路径)
	return 错误 == nil
}

func Test附件先落临时再归档(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	根 := 附件测试运行根(t)

	// 原始名里塞穿越：只配当展示名，绝不能参与落盘路径。
	条, 错误 := 收附件(9, 7, `..\..\..\Windows\x.png`, "image/png", 假PNG)
	if 错误 != nil {
		t.Fatalf("收附件失败：%v", 错误)
	}
	if !strings.HasPrefix(filepath.ToSlash(条.相对路径), 附件临时相对+"/") {
		t.Fatalf("没先落临时区：%s（应以 %s/ 开头）", 条.相对路径, 附件临时相对)
	}
	if 附件已归档(条.相对路径) {
		t.Fatalf("刚上传就该是未归档：%s", 条.相对路径)
	}
	if strings.Contains(条.名称, "..") || strings.ContainsAny(条.名称, `/\`) {
		t.Errorf("原始名没削成光文件名，直接进了库：%q", 条.名称)
	}
	// ★中间不许有任何分目录（口径：<exe>\tmp\<sha256>.<ext>）：多一层日期，同一张图跨天再贴就落成两份，除重立刻破；
	// 多一层 tmp/附件/，同一张图也会跟新行各摆一份——盘上只认一个哈希名对应一种内容。
	钻进去 := strings.TrimPrefix(filepath.ToSlash(条.相对路径), "tmp/")
	if 钻进去 == filepath.ToSlash(条.相对路径) || strings.Contains(钻进去, "/") {
		t.Errorf("临时区里凭空多了一层目录（参数都在库里，盘上不必分档）：%s", 条.相对路径)
	}
	磁盘 := filepath.Join(根, filepath.FromSlash(条.相对路径))
	if !在盘上(磁盘) {
		t.Fatalf("文件没落在这：%s", 磁盘)
	}

	// ② 挂到发言 → 列出来 → 给 Pi 的那行指向磁盘绝对路径
	发言号, 错误 := 发言入库(7, 9, "看这张图")
	if 错误 != nil {
		t.Fatal(错误)
	}
	挂上, 剔重, 错误 := 挂附件到发言(发言号, []int64{条.ID})
	if 错误 != nil || 挂上 != 1 || 剔重 != 0 {
		t.Fatalf("挂附件 挂上 %d 剔重 %d 期望 1/0，错误 %v", 挂上, 剔重, 错误)
	}
	再读, 找到, 错误 := 读附件(条.ID)
	if 错误 != nil || !找到 || 再读.发言ID != 发言号 {
		t.Fatalf("库里 发言ID 没挂上：%+v 找到=%v 错误=%v", 再读, 找到, 错误)
	}
	表, 错误 := 列发言附件([]int64{发言号})
	if 错误 != nil || len(表[发言号]) != 1 {
		t.Fatalf("列发言附件 回 %d 张：%v", len(表[发言号]), 错误)
	}
	给Pi, 块们 := 附件图(发言号)
	if !strings.Contains(给Pi, "【图片】") || !strings.Contains(给Pi, 条.名称) {
		t.Errorf("给 Pi 的那行没有【图片】+原名：\n%s", 给Pi)
	}
	// ★图走 base64 图块后正文里只剩一个名字，界面拿不到任何可寻址的东西——〔附件号〕就是给界面画图用的。
	//   丢了它，上传链一路全绿、屏幕上就是没图（2026-11-29 两张截图钉的就是这个）。
	if !strings.Contains(给Pi, "〔附件"+strconv.FormatInt(条.ID, 10)+"〕") {
		t.Errorf("给 Pi 的那行没带 〔附件号〕，中间栏画不出图：\n%s", 给Pi)
	}
	// ★不该再把磁盘路径糊在正文里（老板 2026-11-29 看到会话屏上那一长串就是它）：
	// 图本身跟着回包走（下面 块们），路径只在图太大内联不了时才出现。
	绝对磁盘, _ := filepath.Abs(磁盘)
	if strings.Contains(给Pi, 绝对磁盘) {
		t.Errorf("图能内联，正文里却还挂着磁盘路径：\n%s", 给Pi)
	}
	if len(块们) != 1 {
		t.Fatalf("内联出 %d 个图片块（应为 1 个）", len(块们))
	}
	原样, 错误 := base64.StdEncoding.DecodeString(块们[0]["data"].(string))
	if 错误 != nil || !bytes.Equal(原样, 假PNG) {
		t.Errorf("图片块里的字节跟原图对不上：%v", 错误)
	}
	if 块们[0]["mimeType"] != "image/png" || 块们[0]["type"] != "image" {
		t.Errorf("图片块形状不是 pi 认的 ImageContent：%+v", 块们[0])
	}

	// ③ 归档：文件真搬进 attachments，库里的路径跟着改，tmp 那份不留
	搬, 错误 := 归档附件(发言号)
	if 错误 != nil || 搬 != 1 {
		t.Fatalf("归档附件 搬 %d 期望 1，错误 %v", 搬, 错误)
	}
	归档后, 找到, 错误 := 读附件(条.ID)
	if 错误 != nil || !找到 {
		t.Fatalf("归档后读不到附件：%v", 错误)
	}
	if !附件已归档(归档后.相对路径) {
		t.Fatalf("库里路径没进 %s：%s", 附件目录名, 归档后.相对路径)
	}
	归档磁盘 := filepath.Join(根, filepath.FromSlash(归档后.相对路径))
	if !在盘上(归档磁盘) {
		t.Fatalf("文件没搬到 %s", 归档磁盘)
	}
	if 在盘上(磁盘) {
		t.Errorf("tmp 里那份没搬走，等于同一张图存了两份：%s", 磁盘)
	}
	if 附件JSON(归档后)["归档"] != true {
		t.Errorf("附件JSON 的 归档 标记没翻成 true：%v", 附件JSON(归档后))
	}
	// 幂等：重复收为总结不该报错，也不该再搬一次
	再搬, 错误 := 归档附件(发言号)
	if 错误 != nil || 再搬 != 0 {
		t.Errorf("重复归档 搬 %d 期望 0，错误 %v", 再搬, 错误)
	}
	if !在盘上(归档磁盘) {
		t.Error("重复归档把归档那份弄没了")
	}
}

// Test附件挂接只看暂没暂着 钉老板 2026-11-29 那句「是不是别人的不用管」：
// 挂接只问一件事——这张还暂着（发言ID=0）不暂着。不查上传人，也不许把已挂的图改挂别处。
func Test附件挂接只看暂没暂着(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	附件测试运行根(t)

	甲, 错误 := 收附件(9, 7, "甲传的.png", "image/png", 假PNG)
	if 错误 != nil {
		t.Fatal(错误)
	}
	乙, 错误 := 收附件(10, 7, "乙传的.png", "image/png", append(假PNG, 1))
	if 错误 != nil {
		t.Fatal(错误)
	}
	发言号, 错误 := 发言入库(7, 9, "两张图")
	if 错误 != nil {
		t.Fatal(错误)
	}
	// 混一个不存在的号：只该少挂一条，不该顶回整条发言
	挂上, 剔重, 错误 := 挂附件到发言(发言号, []int64{甲.ID, 乙.ID, 999999})
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 挂上 != 2 || 剔重 != 0 {
		t.Errorf("挂上 %d 剔重 %d，期望 2/0（别人传的照样挂得走，不存在的号不算剔重）", 挂上, 剔重)
	}
	第二句, 错误 := 发言入库(7, 9, "第二句")
	if 错误 != nil {
		t.Fatal(错误)
	}
	挂上, _, 错误 = 挂附件到发言(第二句, []int64{甲.ID})
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 挂上 != 0 {
		t.Errorf("已挂在原来那句上的图被改挂到别处（挂上 %d）：那等于从原来那句上消失", 挂上)
	}
}

// Test重复上传各留记录共用文件 钉老板 2026-11-29 那句：
// 「只要有用户要上传的就说明他本就有，文件重复就把文件的全名拿来用就是」——
// 库里一次上传一条记录（谁的哪一次都算），盘上靠「文件名＝内容 sha256」天然只有一份。
// 谁该留谁该清不在上传时判，统一交给引用判据（Test清没人用的附件）。
func Test重复上传各留记录共用文件(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	根 := 附件测试运行根(t)

	同一张 := append(假PNG, 0x77)
	第一次, 错误 := 收附件(9, 0, "第一次.png", "image/png", 同一张)
	if 错误 != nil {
		t.Fatal(错误)
	}
	第二次, 错误 := 收附件(9, 0, "换了名字又贴一遍.png", "image/png", 同一张)
	if 错误 != nil {
		t.Fatal(错误)
	}
	别人传的, 错误 := 收附件(10, 0, "别人传的.png", "image/png", 同一张)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if !(第一次.ID != 第二次.ID && 第二次.ID != 别人传的.ID) {
		t.Errorf("三次上传该各留一条记录：%d %d %d", 第一次.ID, 第二次.ID, 别人传的.ID)
	}
	if !(第一次.相对路径 == 第二次.相对路径 && 第二次.相对路径 == 别人传的.相对路径) {
		t.Errorf("重复的图没共用同一份文件：%s / %s / %s", 第一次.相对路径, 第二次.相对路径, 别人传的.相对路径)
	}
	摘要 := sha256.Sum256(同一张)
	该叫 := hex.EncodeToString(摘要[:]) + ".png"
	if filepath.Base(filepath.FromSlash(第一次.相对路径)) != 该叫 {
		t.Errorf("落盘名不是内容的 sha256：%s（应为 %s）", 第一次.相对路径, 该叫)
	}
	// ★数的是 运行根\tmp 顶层，不带子目录：老板 2026-12-02 把口径定成「<运行根>\tmp\<sha256>.<扩展名>」
	// 平铺一层（附件.go 的 附件临时相对="tmp"），旧的 tmp\附件\ 那一层早停了——代码不再建它，
	// 测试还去那儿数就只会报「目录不存在」，把“同一张图只落一份”这件真事挡在外面。
	项, 错误 := os.ReadDir(filepath.Join(根, "tmp"))
	if 错误 != nil {
		t.Fatal(错误)
	}
	张数 := 0
	for _, 件 := range 项 {
		if strings.HasSuffix(件.Name(), ".png") {
			张数++
		}
	}
	if 张数 != 1 {
		t.Errorf("同一张图在盘上出现了 %d 份", 张数)
	}
}

// Test太大的图退成路径 钉 附件内联上限 那条退路：心跳回包里塞一张几十 MB 的图会把整趟交流顶爆，
// 所以超线的内联不了，但**不能就这么丢了**——正文得留一行磁盘绝对路径，让 Pi 自己去读那份。
func Test太大的图退成路径(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	附件测试运行根(t)

	超大 := make([]byte, 附件内联上限+1<<10)
	for i := range 超大 {
		超大[i] = byte(i % 251)
	}
	条, 错误 := 收附件(9, 7, "大截图.png", "image/png", 超大)
	if 错误 != nil {
		t.Fatal(错误)
	}
	发言号, 错误 := 发言入库(7, 9, "看这张大的")
	if 错误 != nil {
		t.Fatal(错误)
	}
	if _, _, 错误 := 挂附件到发言(发言号, []int64{条.ID}); 错误 != nil {
		t.Fatal(错误)
	}
	给Pi, 块们 := 附件图(发言号)
	if len(块们) != 0 {
		t.Errorf("超上限的图还是被内联了（%d 块），心跳回包会被顶爆", len(块们))
	}
	绝对, 错误 := 附件绝对路径(条.相对路径)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if !strings.Contains(给Pi, 绝对) {
		t.Errorf("内联不了却没留路径，Pi 再也找不到这张图：\n%s", 给Pi)
	}
}

// Test待发带得上图 钉的是插件那头能不能拿到图：投给插件 → 转插件条目 这条路上，
// 每条发言必须带一个 图片 键（形状就是 pi 的 ImageContent），base64 解回来要跟原图一字不差。
// ★少一个键或错一个名，插件只会静默投出一行文字——正是老板 2026-11-29 看到的那副样子。
func Test待发带得上图(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	附件测试运行根(t)

	条, 错误 := 收附件(9, 115, "截图-221612.png", "image/png", 假PNG)
	if 错误 != nil {
		t.Fatal(错误)
	}
	发言号, 错误 := 发言入库(115, 9, "看这张图")
	if 错误 != nil {
		t.Fatal(错误)
	}
	if _, _, 错误 := 挂附件到发言(发言号, []int64{条.ID}); 错误 != nil {
		t.Fatal(错误)
	}
	出的, 错误 := 投给插件(115, 20)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if len(出的) != 1 {
		t.Fatalf("投给插件 回 %d 条", len(出的))
	}
	包 := 转插件条目(出的)[0]
	图们, 有 := 包["图片"].([]map[string]any)
	if !有 || len(图们) != 1 {
		t.Fatalf("待发 里没带图（键在不在：%v，几条：%d）——插件只能投出一行文字", 有, len(图们))
	}
	块 := 图们[0]
	if 块["type"] != "image" || 块["mimeType"] != "image/png" {
		t.Errorf("图片块不是 pi 认的 ImageContent 形状：%+v", 块)
	}
	原样, 错误 := base64.StdEncoding.DecodeString(块["data"].(string))
	if 错误 != nil || !bytes.Equal(原样, 假PNG) {
		t.Errorf("base64 解回来跟原图不一致：%v", 错误)
	}
	正文, _ := 包["内容"].(string)
	if !strings.Contains(正文, "【图片】截图-221612.png") {
		t.Errorf("正文里没有【图片】+原名：%q", 正文)
	}
	if strings.Contains(正文, ".png D:") || strings.Contains(正文, "tmp/") {
		t.Errorf("会话屏上要糊一长串磁盘路径：%q", 正文)
	}
	// 界面那份（时间线）不许带 base64：那是白扔给浏览器的几百 KB
	给人 := 转JSON条目(出的)[0]
	if _, 有图 := 给人["图片"]; 有图 {
		t.Error("转JSON条目 里也塞了图——时间线不该收到 base64")
	}
}

// Test盘图只放放行根内的图 钉 /盘图 那四道边界（GET 口能读盘，边界不硬就等于开了个后门）。
// 四道都要有名字（哨兵错误），不然日志里只看到「报错」，分不清是路径歪了还是文件没了。
// ★放行根从「只有运行根」扩到「运行根 + 系统临时文件夹」（老板 2026-12-02），③之二 钉的就是新的那一棵。
func Test盘图只放放行根内的图(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	根 := 附件测试运行根(t)

	条, 错误 := 收附件(9, 7, "盘里的图.png", "image/png", 假PNG)
	if 错误 != nil {
		t.Fatal(错误)
	}
	相对 := filepath.ToSlash(条.相对路径) // tmp/<sha256>.png，一层子目录都没有
	绝对 := filepath.Join(根, filepath.FromSlash(相对))

	// ① 相对与绝对两种写法都要认（界面拼相对、Pi 正文里往往是绝对）
	for 写法, 名 := range map[string]string{相对: "相对", filepath.ToSlash(绝对): "绝对"} {
		真身, MIME, 错误 := 盘图落地(写法)
		if 错误 != nil {
			t.Errorf("%s写法没过：%v", 名, 错误)
			continue
		}
		if MIME != "image/png" {
			t.Errorf("%s写法 MIME 反推错：%s", 名, MIME)
		}
		if 数据, 错误 := os.ReadFile(真身); 错误 != nil || len(数据) != len(假PNG) {
			t.Errorf("%s写法读出来的不是那张图：%v", 名, 错误)
		}
	}

	// ② 扩展名大小写不认，界面就别想画出 A.PNG
	if _, MIME, 错误 := 盘图落地(相对); 错误 != nil || MIME != "image/png" {
		t.Errorf("小写 png 都不认：%v", 错误)
	}

	// ③ 越界：三种写法都得挡
	// ★这几条必须用图片扩展名：非图片扩展名会被 ④ 那道先按 盘图非图 挡掉，根本走不到越界判定，
	//   拿 .ini 测越界是测了个假越界（上一版就是这么错的）。
	for _, 歪 := range []string{
		"../../Windows/win.png",
		"sessions/../../Windows/win.png",
		"C:/Windows/win.png",
		"tmp/../../别处的图.png",     // tmp/.. 折回运行根，再往上穿一层才真越出去
		`..\..\Windows\win.png`,    // 反斜杠形态（Go 原始串）：展开运行根路径 会先 ToSlash
	} {
		if _, _, 错误 := 盘图落地(歪); 错误 == nil {
			t.Errorf("这个越界没挡住：%s", 歪)
		} else if !errors.Is(错误, 盘图越界) {
			t.Errorf("%s 被挡了，但报的不是越界（哨兵错就白设了）：%v", 歪, 错误)
		}
	}

	// ③之二 系统临时文件夹里那张要放行（老板 2026-12-02：截图的临时文件在网页端就放在 %TEMP% 下）。
	// ★靶子显式取 %TEMP%／%TMP%，不用 t.TempDir()：构建.bat 把 GOTMPDIR 钉进项目 tmp（那是给 go build 的
	//   中间文件用的，本意没错），而 t.TempDir() 也吃 GOTMPDIR —— 靶子会被挪进运行根内，这条本该验
	//   「运行根之外的系统 temp 要放行」的测试就悄悄变成验「越界该挡」，2026-12-13 构建时就报了假失败。
	//   测试的语义依赖系统 temp，那就自己把它取准，别跟着别人的临时目录跑。
	临根 := strings.TrimSpace(os.Getenv("TEMP"))
	if 临根 == "" {
		临根 = strings.TrimSpace(os.Getenv("TMP"))
	}
	if 临根 == "" {
		t.Skip("环境里没有 TEMP／TMP，这条验不了系统 temp 放行，跳过")
	}
	临目, 临错 := os.MkdirTemp(临根, "盘图放行-")
	if 临错 != nil {
		t.Fatalf("在系统 temp（%s）下开靶子目录失败：%v", 临根, 临错)
	}
	t.Cleanup(func() { _ = os.RemoveAll(临目) })
	临图 := filepath.Join(临目, "截图.png")
	if 错误 := os.WriteFile(临图, 假PNG, 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if 真身, MIME, 错误 := 盘图落地(临图); 错误 != nil {
		t.Errorf("系统临时文件夹里的截图没放行：%s → %v", 临图, 错误)
	} else if MIME != "image/png" || filepath.Base(真身) != "截图.png" {
		t.Errorf("放行是放行了，给的却不是那张：%s %s", 真身, MIME)
	}

	// ④ 非图片扩展名：.exe / .go / .txt / 没扩展名，一律 415 那一档
	for _, 非图 := range []string{"tmp/x.exe", "主.go", "聊天室配置.txt", "tmp/没扩展名"} {
		if _, _, 错误 := 盘图落地(非图); 错误 == nil || !errors.Is(错误, 盘图非图) {
			t.Errorf("这个不是图却没按 盘图非图 挡：%s → %v", 非图, 错误)
		}
	}

	// ④之二 系统 temp 也不是文件查看器：把扩展名换成 .txt / .key 照样得挡在 盘图非图 那道
	for _, 非图 := range []string{filepath.Join(filepath.Dir(临图), "别的东西.txt"), filepath.Join(filepath.Dir(临图), "密钥.key")} {
		if 错误 := os.WriteFile(非图, []byte("不该被读"), 0o644); 错误 != nil {
			t.Fatal(错误)
		}
		if _, _, 错误 := 盘图落地(非图); 错误 == nil || !errors.Is(错误, 盘图非图) {
			t.Errorf("系统 temp 里这个不是图却没按 盘图非图 挡：%s → %v", 非图, 错误)
		}
	}

	// ⑤ 没有的东西 与 空串
	for _, 空 := range []string{"", "   ", "tmp/不存在的.png"} {
		if _, _, 错误 := 盘图落地(空); 错误 == nil {
			t.Errorf("这个也放行了：%q", 空)
		}
	}
	if _, _, 错误 := 盘图落地("tmp/不存在的.png"); !errors.Is(错误, 盘图没有) {
		t.Errorf("不存在的文件该报 盘图没有：%v", 错误)
	}

	// ⑥ 目录冒充文件也要挡
	if 错误 := os.MkdirAll(filepath.Join(根, "tmp", "一个目录.png"), 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	if _, _, 错误 := 盘图落地("tmp/一个目录.png"); 错误 == nil || !errors.Is(错误, 盘图没有) {
		t.Errorf("拿目录冒充文件没挡住：%v", 错误)
	}

	// ⑦ 太大：卡 附件单文件上限，别拿一张巨图把界面拖死
	大 := filepath.Join(根, "tmp", "大.png")
	if 错误 := os.WriteFile(大, make([]byte, 附件单文件上限+1), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if _, _, 错误 := 盘图落地("tmp/大.png"); 错误 == nil || !errors.Is(错误, 盘图太大) {
		t.Errorf("超限的图没按 盘图太大 挡：%v", 错误)
	}
	os.Remove(大)

	// ⑧ 软链真身在根外也要挡（Windows 上造链子要权限，造不出来就如实跳过，不算过）
	链 := filepath.Join(根, "tmp", "链到根外.png")
	目标 := filepath.Join(filepath.Dir(根), "根外的图.png")
	if 错误 := os.WriteFile(目标, 假PNG, 0o644); 错误 == nil {
		if 错误 := os.Symlink(目标, 链); 错误 != nil {
			t.Logf("这台机器造不出符号链接（%v），软链那道边界没法实机验，跳过", 错误)
		} else if _, _, 错误 := 盘图落地("tmp/链到根外.png"); 错误 == nil || !errors.Is(错误, 盘图越界) {
			t.Errorf("软链指向根外却没挡住：%v", 错误)
		}
		os.Remove(链)
		os.Remove(目标)
	}
}

func Test附件只收图片(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	附件测试运行根(t)

	if _, 错误 := 收附件(9, 0, "a.exe", "application/x-msdownload", []byte("MZ...")); 错误 == nil {
		t.Error("非图片类型该拒，结果收了")
	}
	if _, 错误 := 收附件(9, 0, "a.png", "image/png", nil); 错误 == nil {
		t.Error("空文件该拒，结果收了")
	}
	// MIME 带参数（text 里常见的 "image/png; charset=x" 形状）也得认
	条, 错误 := 收附件(9, 0, "a.PNG", " IMAGE/PNG ", 假PNG)
	if 错误 != nil {
		t.Errorf("MIME 带空格/大小写/参数就没认出来：%v", 错误)
	} else if !strings.HasSuffix(条.相对路径, ".png") {
		t.Errorf("扩展名没按 MIME 反推：%s", 条.相对路径)
	}
}

// Test清没人用的附件 钉老板 2026-11-29 定的唯一判据：「以后附件管理也只看有没有地方在用它，
// 有就保留，没有在清理时就清理掉」。四件事一起钉：
//
//	① 活发言挂着的图，无论躺在 tmp 还是 attachments，一律不许动；
//	② 还没挂到任何发言的（贴了没发）、挂着它的那句作废了的 → 松手；
//	③ 重复上传共用一份文件：只要还有一行在用，那个文件就碰不得；
//	④ 默认干跑只报不删，显式落笔才真动盘（跟 --迁路径 同一惯例）。
func Test清没人用的附件(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	根 := 附件测试运行根(t)

	留的一张, 错误 := 收附件(9, 7, "有人用.png", "image/png", 假PNG)
	if 错误 != nil {
		t.Fatal(错误)
	}
	没人用的, 错误 := 收附件(9, 7, "传了没发.png", "image/png", append(假PNG, 2))
	if 错误 != nil {
		t.Fatal(错误)
	}
	共享甲, 错误 := 收附件(9, 7, "共享·甲.png", "image/png", append(假PNG, 3))
	if 错误 != nil {
		t.Fatal(错误)
	}
	共享乙, 错误 := 收附件(10, 7, "共享·乙.png", "image/png", append(假PNG, 3))
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 共享乙.相对路径 != 共享甲.相对路径 {
		t.Fatalf("这一组测的就是共享文件，先确认两条记录指向同一份：%s / %s", 共享甲.相对路径, 共享乙.相对路径)
	}
	跟着废句的, 错误 := 收附件(9, 7, "跟着废句一起.png", "image/png", append(假PNG, 4))
	if 错误 != nil {
		t.Fatal(错误)
	}

	长命句, 错误 := 发言入库(7, 9, "这张图我一直在用")
	if 错误 != nil {
		t.Fatal(错误)
	}
	甲句, 错误 := 发言入库(7, 9, "甲那句")
	if 错误 != nil {
		t.Fatal(错误)
	}
	乙句, 错误 := 发言入库(7, 9, "乙那句")
	if 错误 != nil {
		t.Fatal(错误)
	}
	死句, 错误 := 发言入库(7, 9, "这句作废了")
	if 错误 != nil {
		t.Fatal(错误)
	}
	// ★共享那两张故意挂到**不同**发言上：挂同一句会被剔重并成一条，就测不到共享判据了。
	for 句, 号们 := range map[int64][]int64{
		长命句: {留的一张.ID}, 甲句: {共享甲.ID}, 乙句: {共享乙.ID}, 死句: {跟着废句的.ID},
	} {
		if _, _, 错误 := 挂附件到发言(句, 号们); 错误 != nil {
			t.Fatal(错误)
		}
	}
	if _, 错误 := 作废发言([]int64{死句}); 错误 != nil {
		t.Fatal(错误)
	}

	// ① 干跑：只报不删
	预览, 错误 := 清没人用的附件(false)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if !预览.干跑 || 预览.松手 != 2 || 预览.在用 != 3 {
		t.Errorf("干跑 松手 %d 在用 %d 干跑=%v，期望 2/3/true（松手＝传了没发 + 跟着废句那张）",
			预览.松手, 预览.在用, 预览.干跑)
	}
	if 在盘上(filepath.Join(根, "不该动的")) || !在盘上(filepath.Join(根, filepath.FromSlash(没人用的.相对路径))) {
		t.Fatal("干跑动盘了")
	}

	// ② 落笔：松手两张、删两份文件；在用的三行与它们共用的那份一个字节都不许少
	第一轮, 错误 := 清没人用的附件(true)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 第一轮.松手 != 2 || 第一轮.文件数 != 2 {
		t.Errorf("第一轮 松手 %d 文件 %d，期望 2/2", 第一轮.松手, 第一轮.文件数)
	}
	for _, 条 := range []附件条目{没人用的, 跟着废句的} {
		if 在盘上(filepath.Join(根, filepath.FromSlash(条.相对路径))) {
			t.Errorf("没人用的还留在盘上：%s", 条.相对路径)
		}
		if _, 找到, _ := 读附件(条.ID); 找到 {
			t.Errorf("附件#%d 没被标成没人用", 条.ID)
		}
	}
	if !在盘上(filepath.Join(根, filepath.FromSlash(留的一张.相对路径))) {
		t.Error("活发言在用的图被清了")
	}
	if !在盘上(filepath.Join(根, filepath.FromSlash(共享甲.相对路径))) {
		t.Error("共享文件还有两行在用却被删了")
	}

	// ③ 只剩一行在用：那份共享文件仍碰不得（这一条钉的是「删文件前先确认没人引用」）
	if _, 错误 := 作废发言([]int64{甲句}); 错误 != nil {
		t.Fatal(错误)
	}
	第二轮, 错误 := 清没人用的附件(true)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 第二轮.松手 != 1 || 第二轮.文件数 != 0 {
		t.Errorf("第二轮 松手 %d 文件 %d，期望 1/0（甲句那条松手了，但乙句还在用同一份文件）",
			第二轮.松手, 第二轮.文件数)
	}
	if !在盘上(filepath.Join(根, filepath.FromSlash(共享甲.相对路径))) {
		t.Error("还有一行在用，共享文件就被删了")
	}

	// ④ 最后一行也不用了 → 共享文件这时才真该删；清完再问一遍必须说「没东西可清」
	if _, 错误 := 作废发言([]int64{乙句}); 错误 != nil {
		t.Fatal(错误)
	}
	第三轮, 错误 := 清没人用的附件(true)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 第三轮.松手 != 1 || 第三轮.文件数 != 1 {
		t.Errorf("第三轮 松手 %d 文件 %d，期望 1/1", 第三轮.松手, 第三轮.文件数)
	}
	if 在盘上(filepath.Join(根, filepath.FromSlash(共享甲.相对路径))) {
		t.Error("两行都不用了，共享的文件还留着")
	}
	收干净, 错误 := 清没人用的附件(false)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 收干净.松手 != 0 || 收干净.文件数 != 0 || 收干净.在用 != 1 {
		t.Errorf("清完再问 松手 %d 文件 %d 在用 %d（应 0/0/1：只剩长命句那张）",
			收干净.松手, 收干净.文件数, 收干净.在用)
	}
	if !在盘上(filepath.Join(根, filepath.FromSlash(留的一张.相对路径))) {
		t.Error("清到最后把长命那句的图也弄没了")
	}
}

// Test删总结图只在没人用时删文件 钉老板 12-03 那句：总结里删一张图，要它在发言记录里
//
//	完全没有使用记录，才能真正删掉盘上那份文件；只要还有一行在用（同一份 sha256），就只能摘自己这一行。
func Test删总结图只在没人用时删文件(t *testing.T) {
	关 := 开测试库(t, false)
	defer 关()
	根 := 附件测试运行根(t)

	// 两张内容一模一样的图：sha256 同名 → 盘上只有一份，库里两行。判据错一下就会把另一处正在用的图弄没。
	甲, 错误 := 收附件(9, 0, "甲.png", "image/png", 假PNG)
	if 错误 != nil {
		t.Fatal(错误)
	}
	乙, 错误 := 收附件(9, 0, "乙.png", "image/png", 假PNG)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if _, _, 错误 := 挂附件到发言(10, []int64{甲.ID}); 错误 != nil { // 甲挂总结#10
		t.Fatal(错误)
	}
	if _, _, 错误 := 挂附件到发言(20, []int64{乙.ID}); 错误 != nil { // 乙挂另一条发言#20，还在用
		t.Fatal(错误)
	}
	文件 := filepath.Join(根, filepath.FromSlash(甲.相对路径))
	if !在盘上(文件) {
		t.Fatal("前置就不成立：那份文件本来该在盘上")
	}

	// ① 同一份文件另有在用 → 只摘自己这一行，文件必须留
	摘掉, 删文件, 错误 := 删附件(10, 甲.ID)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 摘掉 != 1 || 删文件 {
		t.Errorf("摘 %d 删文件 %v（应 摘 1、不删文件）", 摘掉, 删文件)
	}
	if !在盘上(文件) {
		t.Error("乙 还挂在发言#20 上就用同一份文件，删甲 却把文件删了")
	}

	// ② 号对不上（图不挂在这个发言上）→ 一字节都不动
	摘掉, 删文件, 错误 = 删附件(77, 乙.ID)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 摘掉 != 0 || 删文件 {
		t.Errorf("摘 %d 删文件 %v（号对不上应 0／false）", 摘掉, 删文件)
	}

	// ③ 最后一处也摘了 → 发言记录里再没一行用它，这才真删文件
	摘掉, 删文件, 错误 = 删附件(20, 乙.ID)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 摘掉 != 1 || !删文件 {
		t.Errorf("摘 %d 删文件 %v（应 摘 1、真删文件）", 摘掉, 删文件)
	}
	if 在盘上(文件) {
		t.Error("发言记录里已经没一行用它，文件却没删")
	}

	// ④ 重复删（同一个图再点一次／另一个窗口先删了）：一个字节不动，也不报错
	摘掉, 删文件, 错误 = 删附件(10, 甲.ID)
	if 错误 != nil {
		t.Fatal(错误)
	}
	if 摘掉 != 0 || 删文件 {
		t.Errorf("重复删 摘 %d 删文件 %v（应 0／false）", 摘掉, 删文件)
	}
}
