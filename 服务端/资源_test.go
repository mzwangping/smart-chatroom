package main

// 资源管理器的哨兵测试。三条重点，各配一组：
//   ① 单文件上限 5G 是真闸：列目录把它标出来、上传超限删半成品、下载超限 413；
//   ② 路径闸门真判：越界 403、受保护目标删不掉、未登录一律 401；
//   ③ 那条唯一 GET 的 URL 形状：路径段里不许出现 / 或 \，且能原样解回。
// 5G 没法真造，测试里临时把 资源单文件上限 调小几十字节——链路走的是同一段代码。

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 资源装登录 只装服务端那一半：把签名密钥换成测试专用的（不碰真密钥区）。
// ★它不给请求挂 cookie——挂 cookie 是 资源带登录 的活。分开是为了 Test资源路由未登录一律拒
// 能拿到「密钥已就绪但请求确实没带 cookie」这个组合：换成密钥没就绪的话，那条测试测的是个寂寞。
func 资源装登录(t *testing.T) {
	t.Helper()
	旧 := 当前密钥区
	当前密钥区 = &密钥区{hmac密钥: "测试密钥-资源"}
	t.Cleanup(func() { 当前密钥区 = 旧 })
}

// 资源带登录 给请求挂一枚真签名 cookie。
func 资源带登录(请求 *http.Request) *http.Request {
	请求.AddCookie(&http.Cookie{Name: cookie名, Value: 签名身份(1)})
	return 请求
}

// 资源表单请求 造一条表单 POST。★必须带 Content-Type，否则 请求.FormValue 一个字也读不到，
// 表现是"服务端明明接了请求却报没给路径"。
func 资源表单请求(t *testing.T, 路径串 string, 表单 url.Values) *http.Request {
	t.Helper()
	请求 := httptest.NewRequest("POST", 路径串, strings.NewReader(表单.Encode()))
	请求.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return 请求
}

// 资源登录请求 登录态的表单 POST——除「未登录一律拒」那条以外都用它。
func 资源登录请求(t *testing.T, 路径串 string, 表单 url.Values) *http.Request {
	t.Helper()
	return 资源带登录(资源表单请求(t, 路径串, 表单))
}

func 资源解(t *testing.T, 响应 *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	回 := map[string]any{}
	if 错误 := json.Unmarshal(响应.Body.Bytes(), &回); 错误 != nil {
		t.Fatalf("回的不是 JSON：%v（正文：%s）", 错误, 响应.Body.String())
	}
	return 回
}

// 资源调上限 临时把单文件上限调小，测完还原。上限是包级变量，别在并行测试里用。
func 资源调上限(t *testing.T, 字节 int64) {
	t.Helper()
	旧 := 资源单文件上限
	资源单文件上限 = 字节
	t.Cleanup(func() { 资源单文件上限 = 旧 })
}

// Test单文件上限是5G 哨兵：这个数是老板钉的，手滑写成 5<<20（5MB）编译照过、界面照跑，
// 只有这条会红。
func Test单文件上限是5G(t *testing.T) {
	if 资源单文件上限 != 5<<30 {
		t.Fatalf("单文件上限应为 5GiB（%d），现在是 %d", int64(5)<<30, 资源单文件上限)
	}
	if 资源上限话 != "5G" {
		t.Errorf("上限话术应是 5G，现在是 %q", 资源上限话)
	}
	说明 := 超限说明("录屏.mp4", 6<<30)
	if !strings.Contains(说明, "超过单文件上限") || !strings.Contains(说明, "5G") {
		t.Errorf("超限说明得同时有「超过」和上限值，实际：%s", 说明)
	}
}

// Test下载段原样往返 钉住那条唯一 GET 的形状：base64url、无填充，段里不许再有 / 或 \。
// 前端 resview.js 的 编下载段 算的是同一套规则，形状在这儿钉死，两边就不会各算一套。
func Test下载段原样往返(t *testing.T) {
	for _, 路径 := range []string{
		`C:\Windows\notepad.exe`,
		`<运行根>\聊天室配置.txt`,
		`D:\带空格 目录\文件名 (1).zip`,
		`D:\`,
	} {
		整条 := 下载URL(路径)
		段 := strings.TrimPrefix(整条, "/资源下载/")
		if 段 == 整条 {
			t.Fatalf("下载 URL 前缀不对：%s", 整条)
		}
		if strings.ContainsAny(段, `/\`) || strings.Contains(段, "=") {
			t.Errorf("路径段里不该有 / \\ 或填充符 =（会跟路径匹配打架）：%q", 段)
		}
		还原, 错误 := 解下载段(段)
		if 错误 != nil {
			t.Errorf("解不开 %q：%v", 段, 错误)
			continue
		}
		if 还原 != 路径 {
			t.Errorf("往返变形：进去 %q 出来 %q", 路径, 还原)
		}
	}
}

// Test资源路由未登录一律拒 六条 POST 一条 GET，少挂一条鉴权就是给局域网敞开一个文件接口。
func Test资源路由未登录一律拒(t *testing.T) {
	装测试配置(t)
	口 := map[string]func(http.ResponseWriter, *http.Request){
		"/资源盘符": 处理资源盘符, "/资源列目录": 处理资源列目录, "/资源新建": 处理资源新建,
		"/资源改名": 处理资源改名, "/资源删除": 处理资源删除, "/资源上传": 处理资源上传,
	}
	for 路径, 处理 := range 口 {
		响应 := httptest.NewRecorder()
		处理(响应, 资源表单请求(t, 路径, url.Values{"路径": {t.TempDir()}}))
		if 响应.Code != http.StatusUnauthorized {
			t.Errorf("%s 未登录应回 401，实际 %d（正文 %s）", 路径, 响应.Code, 响应.Body.String())
		}
	}
	响应 := httptest.NewRecorder()
	处理资源下载(响应, httptest.NewRequest("GET", 下载URL(`C:\Windows\notepad.exe`), nil))
	if 响应.Code != http.StatusUnauthorized {
		t.Errorf("下载未登录应回 401，实际 %d", 响应.Code)
	}
}

// Test默认放开这台机器的全部盘 老板 2026-12-01 的口径：打开右栏就该看见「此电脑 → 每个盘」，
// 换一台机器自动跟着变，不靠每台机器手改一行配置。所以 资源根 留空时，本机枚举到的每一个盘根
// 都必须在放行范围内（拿 全部盘根() 现问系统，而不是在测试里写死 C:、D:）。
func Test默认放开这台机器的全部盘(t *testing.T) {
	装测试配置(t)
	盘 := 全部盘根()
	if len(盘) == 0 {
		t.Skip("这台机器枚举不到逻辑盘，跳过（不放行任何东西也不该 panic）")
	}
	for _, 根 := range 盘 {
		if !在放行范围内(根) {
			t.Errorf("%s 该在放行范围内：默认要放开每一个盘", 根)
		}
		if !在放行范围内(filepath.Join(根, "Windows", "notepad.exe")) {
			t.Errorf("%s 里的文件也该在放行范围内", 根)
		}
	}
}

// Test盘根不许删改名 整盘放开后最要命的一条：RemoveAll("C:\") 会把整块盘端掉。
// 拦在 受保护目标 一处，删除／改名／上传落点三条路同时受益。
func Test盘根不许删改名(t *testing.T) {
	装测试配置(t)
	资源装登录(t)
	盘 := 全部盘根()
	if len(盘) == 0 {
		t.Skip("这台机器枚举不到逻辑盘，跳过")
	}
	响应 := httptest.NewRecorder()
	处理资源删除(响应, 资源登录请求(t, "/资源删除", url.Values{"路径": 盘}))
	回 := 资源解(t, 响应)
	删了, _ := json.Marshal(回["删了"])
	if strings.Contains(string(删了), `:\`) || string(删了) != "[]" {
		t.Fatalf("盘根一个都不许删，实际删了：%s", 删了)
	}
	跳过, _ := 回["跳过"].([]any)
	if len(跳过) != len(盘) {
		t.Fatalf("每块盘都该被拒并进跳过：%v", 回["跳过"])
	}
	if 原因 := 跳过[0].(map[string]any)["原因"].(string); !strings.Contains(原因, "盘根") {
		t.Errorf("跳过原因要写清是盘根这条硬线：%s", 原因)
	}
}

// Test密钥区连读都不给 整盘放开后，能浏览与能拿走只隔一个下载钮：密钥区里是库密钥与
// HMAC 签名密钥，读走就能离线碰库、伪造登录 cookie。列目录与下载两头都得 403。
func Test密钥区连读都不给(t *testing.T) {
	区 := t.TempDir()
	档 := filepath.Join(区, "cookie", "hmac.key")
	if 错误 := os.MkdirAll(filepath.Dir(档), 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.WriteFile(档, []byte("超级机密"), 0o600); 错误 != nil {
		t.Fatal(错误)
	}
	旧区 := 当前密钥区
	当前密钥区 = &密钥区{hmac密钥: "测试密钥-资源", 路径: 区}
	t.Cleanup(func() { 当前密钥区 = 旧区 })
	资源装登录(t)
	// 资源装登录 会把 当前密钥区 换成没路径的那份——这里要的是「带路径的密钥区」，重挂一次。
	当前密钥区 = &密钥区{hmac密钥: "测试密钥-资源", 路径: 区}

	响应 := httptest.NewRecorder()
	处理资源列目录(响应, 资源登录请求(t, "/资源列目录", url.Values{"路径": {区}}))
	if 响应.Code != http.StatusForbidden {
		t.Errorf("列密钥区该 403，实际 %d（%s）", 响应.Code, 响应.Body.String())
	}
	响应 = httptest.NewRecorder()
	处理资源下载(响应, 资源带登录(httptest.NewRequest("GET", 下载URL(档), nil)))
	if 响应.Code != http.StatusForbidden {
		t.Errorf("下载 hmac.key 该 403，实际 %d", 响应.Code)
	}
	if strings.Contains(响应.Body.String(), "机密") {
		t.Errorf("密钥内容漏到响应里了")
	}
	// 写侧同一条硬线：删密钥区里的文件也得拒（受保护目标 里那条 同或在下）。
	响应 = httptest.NewRecorder()
	处理资源删除(响应, 资源登录请求(t, "/资源删除", url.Values{"路径": {档}}))
	跳过, _ := 资源解(t, 响应)["跳过"].([]any)
	if len(跳过) != 1 {
		t.Errorf("删密钥区里的东西该被拒：%v", 资源解(t, 响应))
	}
	if _, 错误 := os.Stat(档); 错误 != nil {
		t.Errorf("密钥被删了！%v", 错误)
	}
}

// Test数据库文件下不走 发言正文全在库里：整盘放开后它连读都不许（要看内容走左栏时间线）。
func Test数据库文件下不走(t *testing.T) {
	根 := 装测试配置取根(t)
	资源装登录(t)
	库 := filepath.Join(根, "data", "smart-chatroom.db")
	if 错误 := os.WriteFile(库, []byte("SQLite 格式头"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	响应 := httptest.NewRecorder()
	处理资源下载(响应, 资源带登录(httptest.NewRequest("GET", 下载URL(库), nil)))
	if 响应.Code != http.StatusForbidden {
		t.Errorf("下载主库该 403，实际 %d（%s）", 响应.Code, 响应.Body.String())
	}
	响应 = httptest.NewRecorder()
	处理资源列目录(响应, 资源登录请求(t, "/资源列目录", url.Values{"路径": {filepath.Join(根, "data")}}))
	if 响应.Code != http.StatusForbidden {
		t.Errorf("列数据库目录该 403，实际 %d（%s）", 响应.Code, 响应.Body.String())
	}
	// 运行根里那些正常要读的（日志、附件、临时区）不能被这条闸一起挡掉。
	日志目录 := filepath.Join(根, "logs")
	if 错误 := os.MkdirAll(日志目录, 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	响应 = httptest.NewRecorder()
	处理资源列目录(响应, 资源登录请求(t, "/资源列目录", url.Values{"路径": {日志目录}}))
	if 响应.Code != http.StatusOK {
		t.Errorf("日志目录该照常能列（下载日志是日常需求），实际 %d（%s）", 响应.Code, 响应.Body.String())
	}
}

// Test列目录越出放行根被拒 收窄场景下的报错必须是「人话 + 怎么放开」：只回个 OUT_OF_SCOPE
// 人没法自助。放开状态下 C:\Windows 是允许浏览的（老板要的就是整盘能看），所以这条先收窄再试。
func Test列目录越出放行根被拒(t *testing.T) {
	根 := 装测试配置取根(t)
	旧值 := 运行配置.取("资源根")
	运行配置.值["资源根"] = 根
	t.Cleanup(func() { 运行配置.值["资源根"] = 旧值 })
	资源装登录(t)
	响应 := httptest.NewRecorder()
	处理资源列目录(响应, 资源登录请求(t, "/资源列目录", url.Values{"路径": {`Q:\没这个盘`}}))
	if 响应.Code != http.StatusForbidden {
		t.Fatalf("越界应回 403，实际 %d（正文 %s）", 响应.Code, 响应.Body.String())
	}
	原因, _ := 资源解(t, 响应)["原因"].(string)
	if !strings.Contains(原因, "资源根") || !strings.Contains(原因, "清空") {
		t.Errorf("越界原因要写清该改配置哪一行、怎么放开，实际：%s", 原因)
	}
}

// Test列目录把超限文件标出来 界面据此把下载钮画灰。★只标不拦：拦在 处理资源下载 里。
func Test列目录把超限文件标出来(t *testing.T) {
	根 := 装测试配置取根(t)
	资源装登录(t)
	资源调上限(t, 10)
	if 错误 := os.WriteFile(filepath.Join(根, "录屏.bin"), bytes.Repeat([]byte("x"), 30), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	if 错误 := os.WriteFile(filepath.Join(根, "小纸条.txt"), []byte("hi"), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	响应 := httptest.NewRecorder()
	处理资源列目录(响应, 资源登录请求(t, "/资源列目录", url.Values{"路径": {根}}))
	if 响应.Code != http.StatusOK {
		t.Fatalf("列运行根应 200，实际 %d（%s）", 响应.Code, 响应.Body.String())
	}
	回 := 资源解(t, 响应)
	见到 := map[string]bool{}
	超限见 := map[string]bool{}
	for _, 份 := range 回["文件"].([]any) {
		条 := 份.(map[string]any)
		见到[条["名"].(string)] = true
		超限见[条["名"].(string)] = 条["超限"].(bool)
	}
	if !见到["录屏.bin"] || !见到["小纸条.txt"] {
		t.Fatalf("两份文件都该列出来，实际 %v", 见到)
	}
	if !超限见["录屏.bin"] {
		t.Errorf("30 字节对 10 字节上限，录屏.bin 该标 超限")
	}
	if 超限见["小纸条.txt"] {
		t.Errorf("2 字节不该被标超限")
	}
}

// Test下载超限拒发 413 且一字节都不吐：一旦开了头就只能断流，前端只能看到一场莫名失败。
func Test下载超限拒发413(t *testing.T) {
	根 := 装测试配置取根(t)
	资源装登录(t)
	资源调上限(t, 10)
	大 := filepath.Join(根, "大文件.bin")
	if 错误 := os.WriteFile(大, bytes.Repeat([]byte("y"), 30), 0o644); 错误 != nil {
		t.Fatal(错误)
	}
	响应 := httptest.NewRecorder()
	处理资源下载(响应, 资源带登录(httptest.NewRequest("GET", 下载URL(大), nil)))
	if 响应.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("超限下载应回 413，实际 %d", 响应.Code)
	}
	if strings.Contains(响应.Body.String(), "yyyy") {
		t.Errorf("413 之前不许吐文件正文")
	}

	资源调上限(t, 1<<30) // 放回宽处，同一份就该正常发
	响应 = httptest.NewRecorder()
	处理资源下载(响应, 资源带登录(httptest.NewRequest("GET", 下载URL(大), nil)))
	if 响应.Code != http.StatusOK || !strings.Contains(响应.Body.String(), "yyy") {
		t.Errorf("没超限时同一份应正常发（码 %d，正文 %q）", 响应.Code, 响应.Body.String())
	}
	if 头 := 响应.Header().Get("Content-Disposition"); !strings.Contains(头, "filename*=UTF-8''") {
		t.Errorf("下载头缺 RFC 5987 的 filename*，中文名会下成乱码：%s", 头)
	}
}

// Test上传超限删半成品 关键不在"拒"，在**拒完盘上不留残废**：
// 一个 5G 的半成品杵在那儿，比压根没传还难查。
func Test上传超限删半成品(t *testing.T) {
	根 := 装测试配置取根(t)
	资源装登录(t)
	资源调上限(t, 10)

	请求, _ := 资源造上传(t, 根, [][2]string{{"超限.bin", string(bytes.Repeat([]byte("z"), 30))}})
	响应 := httptest.NewRecorder()
	处理资源上传(响应, 资源带登录(请求))
	回 := 资源解(t, 响应)
	if 回["状态"] != "ok" {
		t.Fatalf("整体该回 ok 并逐份报原因，实际 %v", 回)
	}
	跳过, _ := 回["跳过"].([]any)
	if 跳过 == nil {
		t.Fatalf("没拿到「跳过」清单：%v", 回)
	}
	if len(跳过) != 1 {
		t.Fatalf("该有 1 份被跳过，实际 %v", 回["跳过"])
	}
	原因 := 跳过[0].(map[string]any)["原因"].(string)
	if !strings.Contains(原因, "超过单文件上限") {
		t.Errorf("跳过原因要写清是超限：%s", 原因)
	}
	残留, _ := filepath.Glob(filepath.Join(根, "超限*.bin"))
	if len(残留) != 0 {
		t.Errorf("超限的半成品必须删干净，盘上还剩：%v", 残留)
	}
}

// Test上传落盘且撞名让路 第二份不许覆盖第一份，自动排 -1；中文名原样保住。
func Test上传落盘且撞名让路(t *testing.T) {
	根 := 装测试配置取根(t)
	资源装登录(t)
	for 轮, 期望 := range []string{`截图 一号.png`, `截图 一号-1.png`} {
		请求, _ := 资源造上传(t, 根, [][2]string{{`截图 一号.png`, "内容"}})
		响应 := httptest.NewRecorder()
		处理资源上传(响应, 资源带登录(请求))
		回 := 资源解(t, 响应)
		名单, _ := 回["存了"].([]any)
		if 名单 == nil {
			t.Fatalf("第 %d 轮没拿到「存了」清单：%v", 轮+1, 回)
		}
		存了 := 名单
		if len(存了) != 1 {
			t.Fatalf("第 %d 轮该存下 1 份，实际 %v", 轮+1, 回)
		}
		落在 := 存了[0].(map[string]any)["路径"].(string)
		if filepath.Base(落在) != 期望 {
			t.Errorf("第 %d 轮落点名应为 %s，实际 %s", 轮+1, 期望, 落在)
		}
		if _, 错误 := os.Stat(落在); 错误 != nil {
			t.Errorf("报了路径盘上却没有：%v", 错误)
		}
	}
}

// Test上传落点进禁区被拒 落点（容器）只过作用域守卫，但算出来的那份文件名要过保护判定：
// 数据库目录里的东西碰不得，往 data\ 里传一份就该整条拒掉（不是静默换个地方落）。
func Test上传落点进禁区被拒(t *testing.T) {
	根 := 装测试配置取根(t)
	资源装登录(t)
	请求, _ := 资源造上传(t, filepath.Join(根, "data"), [][2]string{{"伪装.txt", "x"}})
	响应 := httptest.NewRecorder()
	处理资源上传(响应, 资源带登录(请求))
	if 响应.Code != http.StatusForbidden {
		t.Fatalf("往数据库目录里传该整条拒（403），实际 %d（%s）", 响应.Code, 响应.Body.String())
	}
	残留, _ := filepath.Glob(filepath.Join(根, "data", "伪装*"))
	if len(残留) != 0 {
		t.Errorf("禁区里不该落下东西：%v", 残留)
	}
}

// Test删除逐条成败 选中一批里有一个碰不得的，不能整批白跑：被拒的要连着原因一条条回。
func Test删除逐条成败(t *testing.T) {
	根 := 装测试配置取根(t)
	资源装登录(t)
	随便删 := filepath.Join(根, "随手建.txt")
	碰不得 := filepath.Join(根, "data", "smart-chatroom.db") // 数据目录里的东西一律禁区
	if 错误 := os.MkdirAll(filepath.Dir(碰不得), 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	for _, 名 := range []string{随便删, 碰不得} {
		if 错误 := os.WriteFile(名, []byte("x"), 0o644); 错误 != nil {
			t.Fatal(错误)
		}
	}
	请求 := 资源登录请求(t, "/资源删除", url.Values{"路径": {随便删, 碰不得, filepath.Join(根, "本来就没有.txt")}})
	响应 := httptest.NewRecorder()
	处理资源删除(响应, 请求)
	回 := 资源解(t, 响应)
	删了, _ := json.Marshal(回["删了"])
	跳过, _ := 回["跳过"].([]any)
	if 跳过 == nil {
		t.Fatalf("没拿到「跳过」清单：%v", 回)
	}
	if !strings.Contains(string(删了), "随手建.txt") {
		t.Errorf("能删的那份该删掉：%s", 删了)
	}
	if len(跳过) != 2 {
		t.Fatalf("碰不得的与本来没有的都该进跳过，实际 %v", 回["跳过"])
	}
	if _, 错误 := os.Stat(碰不得); 错误 != nil {
		t.Errorf("数据库目录里的文件被删了！防线破了：%v", 错误)
	}
}

// Test改名撞名不静默让路 名字是人亲手填的，悄悄改成 xxx-1 比报错更难捉。
func Test改名撞名不静默让路(t *testing.T) {
	根 := 装测试配置取根(t)
	资源装登录(t)
	for _, 名 := range []string{"甲.txt", "乙.txt"} {
		if 错误 := os.WriteFile(filepath.Join(根, 名), []byte("x"), 0o644); 错误 != nil {
			t.Fatal(错误)
		}
	}
	请求 := 资源登录请求(t, "/资源改名", url.Values{"从": {filepath.Join(根, "甲.txt")}, "到": {filepath.Join(根, "乙.txt")}})
	响应 := httptest.NewRecorder()
	处理资源改名(响应, 请求)
	if 响应.Code != http.StatusConflict {
		t.Fatalf("撞名该回 409 让人换个名，实际 %d（%s）", 响应.Code, 响应.Body.String())
	}
	if _, 错误 := os.Stat(filepath.Join(根, "甲.txt")); 错误 != nil {
		t.Errorf("被拒的改名不该把原文件弄没：%v", 错误)
	}
}

// 装测试配置取根 复用 会话流程_test.go 的 装测试配置（它已经把运行根钉进项目 tmp），
// 顺手把那个根取回来——资源这一路的测试全在运行根里造文件，正好落在放行范围内。
func 装测试配置取根(t *testing.T) string {
	t.Helper()
	装测试配置(t)
	根 := 测试稳定根(t)
	数据目录 := filepath.Join(根, "data")
	if 错误 := os.MkdirAll(数据目录, 0o755); 错误 != nil {
		t.Fatal(错误)
	}
	return 根
}

// 资源造上传 手工拼一份 multipart：字段「目录」必须排在文件前面——
// 处理资源上传 是边读边落，落点还没读到就先落文件，等于往一个空目录里写。
func 资源造上传(t *testing.T, 目录 string, 文件 [][2]string) (*http.Request, *bytes.Buffer) {
	t.Helper()
	正文 := &bytes.Buffer{}
	写 := multipart.NewWriter(正文)
	_ = 写.WriteField("目录", 目录)
	for _, 份 := range 文件 {
		头 := make(map[string][]string)
		头["Content-Disposition"] = []string{`form-data; name="文件"; filename="` + 份[0] + `"`}
		分片, 错误 := 写.CreatePart(头)
		if 错误 != nil {
			t.Fatal(错误)
		}
		if _, 错误 := io.WriteString(分片, 份[1]); 错误 != nil {
			t.Fatal(错误)
		}
	}
	if 错误 := 写.Close(); 错误 != nil {
		t.Fatal(错误)
	}
	请求 := httptest.NewRequest("POST", "/资源上传", 正文)
	请求.Header.Set("Content-Type", 写.FormDataContentType())
	return 请求, 正文
}
