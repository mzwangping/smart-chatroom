package main

// 资源写操作 —— 右栏菜单要动盘上的东西：新建、改名、删除、上传。
//
// 【防线在哪】每条进来第一件事过 作用域守卫，动手之前再过 受保护目标。列表上那把 🔒 只是提示，
// **不是防线**——前端说什么都不算，这两道闸在这儿真判。
//
// 【单文件上限 5G（老板 2026-12-01 定）】闸是 资源浏览.go 里的 资源单文件上限，上传侧的落法：
//   - 请求体**不进内存**：multipart 由 逐份读上传 手工流式读，一份文件直接从连接抄进目标文件。
//     标准库的 ParseMultipartForm 超过 maxMemory 会把超出部分写进系统 temp（%TEMP%）——
//     一是往运行根外撒文件（老板规矩），二是 5G 的临时文件没人收，所以干脆不用它。
//   - 每份单独卡：io.LimitReader(上限+1)，多出来的 1 字节读到了就说明超，立刻删半成品、
//     把这一份的原因报回去，**其余文件继续**——一批八个里有一个超限，不该让另外七个白传。
//
// 【删除逐条成败】参考实现那边整批报错；这里被拒的连同原因进「跳过」，
// 这样「选中 8 项删 7 项」时人能看到那 1 项为什么删不掉，而不是整批白跑一趟。

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 资源落点拒 落点本身就不让写（越出放行根、或落在数据库目录里）。
// 用它包一层是为了让 HTTP 层分得清 403 与 400：挑错了目录是「不让」，不是「读不懂」，
// 回错码会让人以为表单写坏了，往错的方向查（附件.go 的 盘图落地 同一套做法）。
var 资源落点拒 = errors.New("落点不让写")

// 校验写路径 写操作的统一入口：收进作用域 + 不在保护名单上。动作名只为了把报错说成人话。
func 校验写路径(路径, 动作 string) (string, error) {
	落, 错误 := 作用域守卫(路径)
	if 错误 != nil {
		return "", 错误
	}
	if 错误 := 受保护目标(落); 错误 != nil {
		return "", fmt.Errorf("这个不能%s：%v", 动作, 错误)
	}
	return 落, nil
}

// 让路名 目标已存在时不覆盖，往后排 -1、-2…（上传撞名用；改名不走这条，见 处理资源改名）。
// 让路规则只写服务端这一处，界面只转述——两边各算一套迟早算出两个名。
func 让路名(目录, 名 string) string {
	试 := filepath.Join(目录, 名)
	if _, 错误 := os.Stat(试); 错误 != nil {
		return 试
	}
	扩展 := filepath.Ext(名)
	主干 := strings.TrimSuffix(名, 扩展)
	for 序 := 1; 序 <= 999; 序++ {
		候选 := filepath.Join(目录, 主干+"-"+strconv.Itoa(序)+扩展)
		if _, 错误 := os.Stat(候选); 错误 != nil {
			return 候选
		}
	}
	return 试 // 让到 999 还在：交回原路径让调用方报错，绝不静默覆盖
}

// 处理资源新建 POST /资源新建  表单：路径（要新建的目录全路径）
func 处理资源新建(响应 http.ResponseWriter, 请求 *http.Request) {
	用户号, 有效 := 当前用户(请求)
	if !有效 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	落, 错误 := 校验写路径(请求.FormValue("路径"), "新建")
	if 错误 != nil {
		回JSON(响应, http.StatusForbidden, map[string]any{"状态": "错", "原因": 错误.Error()})
		return
	}
	if _, 存在 := os.Stat(落); 存在 == nil {
		回JSON(响应, http.StatusConflict, map[string]any{"状态": "错", "原因": "「" + filepath.Base(落) + "」已经在了，换一个名"})
		return
	}
	if 错误 := os.Mkdir(落, 0o755); 错误 != nil {
		回JSON(响应, http.StatusInternalServerError, map[string]any{"状态": "错", "原因": "建不了：" + 错误.Error()})
		return
	}
	日志f("用户#%d 新建目录 %s", 用户号, 落)
	回JSON(响应, http.StatusOK, map[string]any{"状态": "ok", "路径": 落})
}

// 处理资源改名 POST /资源改名  表单：从、到（同目录内就是改名，跨目录就是移动）
//
// 撞名**不自动让路**：这名字是人在输入框里亲手填的，悄悄给他改成 xxx-1 比报错更难捉。
func 处理资源改名(响应 http.ResponseWriter, 请求 *http.Request) {
	用户号, 有效 := 当前用户(请求)
	if !有效 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	从, 错误 := 校验写路径(请求.FormValue("从"), "改名")
	if 错误 != nil {
		回JSON(响应, http.StatusForbidden, map[string]any{"状态": "错", "原因": 错误.Error()})
		return
	}
	到, 错误 := 校验写路径(请求.FormValue("到"), "落成这个名字")
	if 错误 != nil {
		回JSON(响应, http.StatusForbidden, map[string]any{"状态": "错", "原因": 错误.Error()})
		return
	}
	if _, 错误 := os.Stat(到); 错误 == nil {
		回JSON(响应, http.StatusConflict, map[string]any{"状态": "错", "原因": "「" + filepath.Base(到) + "」已经在了，换一个名"})
		return
	}
	if 错误 := os.Rename(从, 到); 错误 != nil {
		回JSON(响应, http.StatusInternalServerError, map[string]any{"状态": "错", "原因": "改不了：" + 错误.Error()})
		return
	}
	日志f("用户#%d 改名/移动 %s → %s", 用户号, 从, 到)
	回JSON(响应, http.StatusOK, map[string]any{"状态": "ok", "从": 从, "到": 到})
}

// 处理资源删除 POST /资源删除  表单：路径（可多值：路径=a&路径=b）
// 目录连内容一起走——界面那边必须二次确认到位（resview.js 里危险项要点两下）。
func 处理资源删除(响应 http.ResponseWriter, 请求 *http.Request) {
	用户号, 有效 := 当前用户(请求)
	if !有效 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	清单 := 表单多值(请求, "路径")
	if len(清单) == 0 {
		回JSON(响应, http.StatusBadRequest, map[string]any{"状态": "错", "原因": "一个路径都没给，什么都没删"})
		return
	}
	删了, 跳过 := []string{}, []map[string]string{}
	for _, 原 := range 清单 {
		落, 错误 := 校验写路径(原, "删除")
		if 错误 != nil {
			跳过 = append(跳过, map[string]string{"路径": 原, "原因": 错误.Error()})
			continue
		}
		信息, 错误 := os.Stat(落)
		if 错误 != nil {
			跳过 = append(跳过, map[string]string{"路径": 原, "原因": "已经不在了（可能刚被删掉）"})
			continue
		}
		if 信息.IsDir() {
			错误 = os.RemoveAll(落)
		} else {
			错误 = os.Remove(落)
		}
		if 错误 != nil {
			跳过 = append(跳过, map[string]string{"路径": 原, "原因": "删不掉：" + 错误.Error()})
			continue
		}
		删了 = append(删了, 落)
	}
	日志f("用户#%d 删除：成功 %d 项，跳过 %d 项", 用户号, len(删了), len(跳过))
	回JSON(响应, http.StatusOK, map[string]any{"状态": "ok", "删了": 删了, "跳过": 跳过})
}

// 表单多值 取同名表单字段的每一份。★必须用 请求.Form["路径"]，不能用 FormValue——
// 后者只回第一份，八个路径传上来只删掉一个，还是那种"看着执行成功了"的错。
func 表单多值(请求 *http.Request, 名 string) []string {
	if 请求.Form == nil {
		if 错误 := 请求.ParseForm(); 错误 != nil {
			return nil
		}
	}
	出 := make([]string, 0, len(请求.Form[名]))
	for _, 值 := range 请求.Form[名] {
		if 值 = strings.TrimSpace(值); 值 != "" {
			出 = append(出, 值)
		}
	}
	return 出
}

// 逐份读上传 手工流式读 multipart，一份一份交给 收。
//
// 为什么不用 ParseMultipartForm：见本文件头上那条——超出 maxMemory 的部分会落进系统 temp，
// 而 5G 的东西既不该在内存里、也不该在运行根外。手工读还顺手换来两件事：
// 每份的字节数能当场数（超限判定要它），以及一份坏了能接着读下一份（标准库是一把梭）。
//
// 收 返回 error 只用于「这请求根本读不下去」这种整体失败；某一份文件自己的问题，
// 由 收 自己攒进跳过清单、返回 nil，好让下一份接着传。
func 逐份读上传(请求 *http.Request, 收 func(字段, 文件名 string, 体 io.Reader) error) error {
	_, 参数, 错误 := mime.ParseMediaType(请求.Header.Get("Content-Type"))
	if 错误 != nil {
		return fmt.Errorf("读不出表单类型（要 multipart/form-data）：%v", 错误)
	}
	边界 := 参数["boundary"]
	if 边界 == "" {
		return fmt.Errorf("表单没有 boundary")
	}
	读 := multipart.NewReader(请求.Body, 边界)
	for {
		分片, 错误 := 读.NextPart()
		if 错误 == io.EOF {
			return nil
		}
		if 错误 != nil {
			return fmt.Errorf("表单读到一半断了：%v", 错误)
		}
		_, 分片参数, 错误 := mime.ParseMediaType(分片.Header.Get("Content-Disposition"))
		if 错误 != nil {
			分片.Close()
			return fmt.Errorf("有一分表单分片读不出：%v", 错误)
		}
		错误 = 收(分片参数["name"], 分片参数["filename"], 分片)
		分片.Close()
		if 错误 != nil {
			return 错误
		}
	}
}

// 处理资源上传 POST /资源上传  multipart：字段「目录」＝落点，文件字段名「文件」（可多份）
//
// 每份独立成败；撞名自动让路，绝不覆盖；落点过 受保护目标。单份超过 5G 的直接拒并删半成品。
func 处理资源上传(响应 http.ResponseWriter, 请求 *http.Request) {
	用户号, 有效 := 当前用户(请求)
	if !有效 {
		回JSON(响应, http.StatusUnauthorized, map[string]any{"状态": "错", "原因": "未登录"})
		return
	}
	目录 := ""
	存了, 跳过 := []map[string]any{}, []map[string]string{}
	错误 := 逐份读上传(请求, func(字段, 文件名 string, 体 io.Reader) error {
		if 字段 == "目录" {
			串, 错误 := io.ReadAll(io.LimitReader(体, 8<<10))
			if 错误 != nil {
				return fmt.Errorf("落点读不出来：%v", 错误)
			}
			目录 = strings.TrimSpace(string(串))
			return nil
		}
		if 字段 != "文件" || 文件名 == "" {
			return nil // 别的字段（浏览器自己加的等）一律不理
		}
		名 := filepath.Base(strings.ReplaceAll(文件名, "\\", "/")) // 客户端带路径也只取最后一段
		if 名 == "." || 名 == "/" || 名 == "\\" || 名 == "" {
			跳过 = append(跳过, map[string]string{"名称": 文件名, "原因": "文件名不合法"})
			return nil
		}
		// 落点只过 作用域守卫（能不能进这片地盘），**不过 受保护目标**：保护名单管的是「这份东西
		// 本身不能删/不能改」，而目标目录只是容器——把那条判定套到容器上，会变成「核心目录里传不了文件」。
		// 真正要过保护判定的是下面算出来的 落（那个具体文件名）。
		落点, 错误 := 作用域守卫(目录)
		if 错误 != nil {
			return fmt.Errorf("%w：%v", 资源落点拒, 错误)
		}
		// 容器自己要挡的只有一类：数据库目录。里面是主库与 WAL/SHM 的配套件，往里新增文件
		// 等于往库里掺东西。判据只拿 受保护目标 里那一条「在数据目录里」，不拿整张名单——
		// 剩下几条（运行根／会话根／日志）当容器都能写，拿整张名单判就又是一句「核心目录里传不了文件」。
		if _, 数据, _, _ := 资源路径表(); 同或在下(落点, 数据) {
			return fmt.Errorf("%w：%s 在数据库目录里，程序不碰它", 资源落点拒, 落点)
		}
		信息, 错误 := os.Stat(落点)
		if 错误 != nil || !信息.IsDir() {
			return fmt.Errorf("落点不是一个能写的目录：%s", 落点)
		}
		落 := 让路名(落点, 名)
		if 错误 := 受保护目标(落); 错误 != nil {
			跳过 = append(跳过, map[string]string{"名称": 名, "原因": "这个位置不让写：" + 错误.Error()})
			return nil
		}
		目标, 错误 := os.OpenFile(落, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if 错误 != nil {
			跳过 = append(跳过, map[string]string{"名称": 名, "原因": "写不了：" + 错误.Error()})
			return nil
		}
		// ★多读 1 字节当探针：正好读到就说明这份超过 5G。抄完就关文件，超限时那份半成品立刻删——
		//   留一个 5G 的残废文件在盘上，比不传还难查。
		拷了, 错误 := io.Copy(目标, io.LimitReader(体, 资源单文件上限+1))
		关闭错误 := 目标.Close()
		if 错误 != nil {
			os.Remove(落)
			跳过 = append(跳过, map[string]string{"名称": 名, "原因": "写到一半断了：" + 错误.Error()})
			return nil
		}
		if 拷了 > 资源单文件上限 {
			os.Remove(落)
			跳过 = append(跳过, map[string]string{"名称": 名, "原因": 超限说明("这份文件", 拷了)})
			警告f("用户#%d 上传被拒：%s → %s", 用户号, 落, 超限说明(名, 拷了))
			return nil
		}
		if 关闭错误 != nil {
			os.Remove(落)
			跳过 = append(跳过, map[string]string{"名称": 名, "原因": "收尾失败：" + 关闭错误.Error()})
			return nil
		}
		存了 = append(存了, map[string]any{"路径": 落, "字节": 拷了})
		return nil
	})
	if 错误 != nil {
		码 := http.StatusBadRequest // 表单本身读不下去（没 boundary、读到一半断了）＝客户端的错
		if errors.Is(错误, 资源落点拒) {
			码 = http.StatusForbidden // 落点不让写＝越权，跟"表单写坏了"是两回事
		}
		回JSON(响应, 码, map[string]any{"状态": "错", "原因": 错误.Error()})
		return
	}
	日志f("用户#%d 上传 → %s：存了 %d 份，跳过 %d 份", 用户号, 目录, len(存了), len(跳过))
	回JSON(响应, http.StatusOK, map[string]any{
		"状态": "ok", "存了": 存了, "跳过": 跳过, "单文件上限": 资源单文件上限,
	})
}
