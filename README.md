# 智能聊天室 / smart-chatroom

给 [Pi](https://github.com/earendil-works/pi)（`@earendil-works/pi-coding-agent`）编码代理配的网页聊天室：服务端把 pi 会话的发言、思考、工具调用实时同步到浏览器，浏览器里的发言也能倒着送进 pi 的对话流。Go 服务端 ＋ 原生 JS 前端，无框架、无构建步骤。

```
服务端\            Go 服务端（net/http；SQLite 驱动直调 DLL；web\ 前端用 go:embed 打进 exe）
  web\             前端：滚屏、存档、附件、模型设置、资源管理（原生 JS，改完必须重建 exe）
  embed\           内嵌的 sqlite3secure.dll（首次启动自动释放到 data\）
客户端\Pi\pi-ChatAgent\   pi 扩展插件（index.ts，pi 用自带 jiti 就地转译，不产 dist）
  pi_event.c       原生事件模块源码（可选，缺了插件自动退化为文件锁轮询）
脚本\              构建 / 部署 / 停止 / 备份
聊天室配置.txt      运行参数（首启自动生成，之后程序只读不写）
数据库结构.md       表结构
```

## 构建与运行

需要 Go 1.26+、Windows。pi 扩展侧需要 pi 本身（前端语法自检用 `node --experimental-strip-types --check`，别用 `node --check`，它不认 TS）。

```bat
脚本\构建.bat          rem 产物直接落 bin\smart-chatroom.exe；加参数 测试 会先跑 go test
脚本\部署.bat          rem 停旧服 → 换新 exe 与插件 → 起新服 → /health 探活
脚本\停止.bat          rem 四重判据只杀本项目那一个 pid
```

或者直接 `cd 服务端 && go build -o ..\bin\smart-chatroom.exe .`。

缺省监听 `127.0.0.1:38411`，`GET /health` 探活。

## 第一次登录

**出厂账号 `admin` / `admin`** —— 库里没有任何账号时，程序按配置里的 `首个用户名` 建首个管理员，口令留空就拿用户名本身当口令。**登进去第一件事是去 ⚙设置 → 用户 把密码改掉。**

## 配置

只改 `聊天室配置.txt`，改完重启生效。几处要紧的：

| 项 | 缺省 | 说明 |
|---|---|---|
| `密钥区` | 空＝运行根的上一层 `..\聊天室密钥区` | 放库密钥与 Cookie 签名密钥。**必须落在运行区之外**，写进 `bin\` 程序会当场拦住（防"只拷 bin\"部署时把钥匙一起发走） |
| `加密` | `false` | 开发期明文库，方便直接拿 DB 工具看。**公网部署务必转 true**，否则拿到 `.db` 就能离线碰口令 |
| `资源根` | 空＝放开这台机器的每一个盘 | 右栏资源管理器能碰的范围。公网／别人机器上跑请收窄，如 `资源根=<bin 那一层>` |
| `监听` | `127.0.0.1:38411` | 走回环不经防火墙；对外请自行配 https |

密钥区丢了 ＝ 库永远解不开，所有备份一起变砖。备份请连该目录一起备。

## 许可

GPL-3.0-only，详见 [LICENSE](LICENSE)。

Copyright © 2026 智能聊天室 作者（190092181@qq.com）
