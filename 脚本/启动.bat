@echo off
rem ============================================================================
rem  智能聊天室（新版）· 启动        端口 38411（正式 38410，方案 §0）
rem  后台起进程（最小化窗口），起来后用 GET /health 自检，日志在 bin\logs\
rem
rem  双开守卫：端口已有人监听就不再起第二个 —— 两个进程写同一个库 = 数据损坏（§4.2）。
rem  判据用端口不用进程名：新旧两个项目的 exe 同名 smart-chatroom.exe（§1.5.1b）。
rem
rem  ★要优雅收尾就别用本脚本：直接在 cmd 里
rem       cd /d “本目录..\bin“  然后  smart-chatroom.exe
rem    结束时按 Ctrl+C，HTTP.go 收到信号会等在飞请求跑完再关库。本脚本这种起法没有
rem    Ctrl+C，停止只能走 停止.bat 的双判据强杀（服务端还没有停止通道，§12 待办）。
rem  另外从桌面/命令行走本脚本起，服务端自己不在任何 Job 里，§4.2.2 的 Job Object
rem  才挂得上；换别的守护方式（服务、计划任务）拉起就没这红利。
rem
rem  本文件按 GBK（CP936）+CRLF 存盘，本文件就是唯一真源；改完用 tools\转换脚本编码\统一转换编码.ps1 启动.bat -Save 原地存盘，保持 GBK+CRLF 无 BOM。
rem ============================================================================
setlocal enabledelayedexpansion


rem ==== auto mode, added 2026-12-03 ====


rem   DEFAULT IS UNATTENDED: no keypress wait, safe for agent and scheduled task


rem   want the old wait?  pass  暂停  (needs GBK console)  or the ASCII alias -i

rem   only the keypress wait is affected; every check and exit code is unchanged


set "NOPAUSE=1"


if /i "%~1"=="暂停" set "NOPAUSE="

if /i "%~1"=="-i" set "NOPAUSE="


if defined NOPAUSE echo [auto] unattended, no keypress wait


if not defined NOPAUSE echo [manual] wait for keypress ON

set "PORT=38411"

for %%i in ("%~dp0..") do set "ROOT=%%~fi"

if not exist "%ROOT%\bin\smart-chatroom.exe" (
    echo [失败] 没找到 bin\smart-chatroom.exe，请先双击 构建.bat
    call :PAUSEWAIT
    exit /b 1
)
rem ★这两样不再当场拦（2026-11-22 改）：exe 自己带齐了。缺 聊天室配置.txt 就按内置缺省生成
rem   一份；缺驱动就从 exe 内嵌那份释放到 bin\data 下。以前两条都是硬失败，运行区一空就
rem   得人去 <旧工程目录>\Sqlite 那边搬 dll —— 拷一个 exe 进空目录跑不起来，等于没做到自包含。
if not exist "%ROOT%\bin\聊天室配置.txt" echo [提示] 运行区没有 聊天室配置.txt —— 服务端会按内置缺省生成一份，首个管理员的口令规则见文件内注释
if not exist "%ROOT%\bin\data\sqlite3secure.dll" echo [提示] 运行区没有 sqlite3secure.dll —— 服务端会从 exe 内嵌释放一份到 bin\data 下

netstat -ano | findstr /i "LISTENING" | findstr /c:":%PORT%" >nul
if not errorlevel 1 (
    echo [跳过] 端口 %PORT% 已在监听，服务应该已经在跑；要换新版请先双击 停止.bat 再 构建.bat
    netstat -ano | findstr /i "LISTENING" | findstr /c:":%PORT%"
    call :PAUSEWAIT
    exit /b 0
)

rem ★不能用 start 起（2026-12-06 实测修正）：start 起的新窗口会**继承本脚本的控制台句柄**。
rem   调用方只要用管道接走输出（agent 抓日志、计划任务重定向、`启动.bat | findstr`），那根管道
rem   就一直有人握着、永不 EOF，cmd 于是永不返回，看着像脚本挂死（实测：
rem   `cmd /c 启动.bat | tail` 卡满 150 秒被超时掉；同一脚本改成重定向调用 3 秒就回）。
rem   在 start 里再套一层 cmd /c 去重定向 exe 的输出也没用：被继承的是那层包装 cmd **自己**
rem   的句柄，它活着管道就不关，还多留一个要收尸的层。
rem ★换 powershell Start-Process：起进程不继承控制台句柄，窗口照旧最小化（panic 仍看得见）。
rem   用 -Command 一行，不落 .ps1、也不碰执行策略，与「脚本一律 bat、別拿 ps1 当入口」不冲突。
powershell -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath '%ROOT%\bin\smart-chatroom.exe' -WorkingDirectory '%ROOT%\bin' -WindowStyle Minimized"

rem 起来没有要问它自己：/health 是 ASCII 别名路由（中文路径会被 Windows 的 curl 按码页发坏，§1.5.1）
rem 起来没有要问它自己：/health 是 ASCII 别名路由（中文路径会被 Windows 的 curl 按码页发坏，§1.5.1）
rem 用 certutil 抓 —— 系统自带，不碰 PowerShell 执行策略（脚本一律 bat，老板 2026-11-20 定）。
rem URL 上挂一个随机查询串：certutil 有自己的下载缓存，不加就会把上一轮的旧响应当健康回给你。
rem ★用 curl.exe（Win10/11 自带），不用 certutil：certutil -urlcache 常不按你给的目标文件名落盘
rem   （它自己推成 health[1] 之类），于是“目标文件存在吗”永远是假 —— 服务明明答了 200，
rem   脚本却报“没答 /health”，把人说反了（实测过：curl 拿 200，脚本报失败）。
rem ★判据用 curl 退出码，不靠文件存在：0 = 真收到了响应。
rem ★临时文件与变量名一律 ASCII：控制流不能建在中文上（码页不合时会错位，停止.bat 同样踩过）。
rem ★★响应一律丢 nul，绝不落盘：11-22 实测，原先 -o 指到 bin\tmp\health-probe.txt，而
rem   bin\tmp 根本不存在（服务端只自动布置 data\、logs\、sessions\，不建 tmp）。结果 curl
rem   明明打到了服务、服务回了 200，curl 却因目标文件写不开退 23，20 轮全灭，脚本反报
rem   没答 /health。跟 certutil 那回同一个病根：判据被落盘这一步污染。既然只认退出码，
rem   就别落盘，也就别依赖任何目录存在。
rem ★加 -f：服务答 4xx/5xx 时 curl 退 22，判成不健康（不加 -f 时 500 也算答了，会漏判）。
set "TRY=0"
:healthwait
set /a TRY+=1
curl.exe -s -f -m 3 -o nul "http://127.0.0.1:%PORT%/health?n=!RANDOM!!RANDOM!" >nul 2>nul
if not errorlevel 1 goto healthok
if !TRY! geq 20 goto healthfail
ping -n 2 127.0.0.1 >nul
goto healthwait

:healthok
goto healthdone

:healthfail
echo [失败] 服务没答 /health，多半是启动自检就退了 —— 看这个最小化窗口里的报错，或 bin\logs\ 最新的 运行-*.log
call :PAUSEWAIT
exit /b 1

:healthdone

echo [完成] 智能聊天室（新版）已启动并通过 /health 自检
echo        网页   http://127.0.0.1:%PORT%   （实际绑定看 聊天室配置.txt 的 监听；局域网用本机 IP）
echo        日志   bin\logs\ 运行-日期.log
echo        停止   双击 停止.bat（端口加路径双判据）
call :PAUSEWAIT
exit /b 0



rem ==== PAUSEWAIT: the single exit for every wait, so one switch covers all ====



:PAUSEWAIT



if defined NOPAUSE exit /b 0



pause



exit /b 0



