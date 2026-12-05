@echo off
rem ============================================================================
rem  智能聊天室（新版）· 停止        端口从 bin\聊天室配置.txt 的 监听 那行读，不写死
rem
rem  ★为什么必须从配置读（老板 2026-11-27 定）：服务端就是按配置里那个端口起监听的，停止就
rem    得拿同一个端口去找人。以前写死 38411，配置一换端口就是最坏那种错：脚本查到端口没人监听，
rem    于是报「无需停止」退出码 0，真在跑的进程一个字节都没动 —— 报的是成功。现在端口读不出来
rem    一侚中止，★织不回落某个默认端口再猜一次。
rem
rem  四重判据，任一不符就地中止，绝不按名字杀进程
rem    ① 配置那个端口上有 LISTENING 的 PID，来自 netstat，且只能有一个 PID
rem    ② 这个 PID 等于 bin 服务.pid 里服务端自己登记的 PID
rem    ③ 这个 PID 的映像名是 smart-chatroom.exe
rem    ④ 这个 PID 的可执行文件目录必须正好是 本项目 bin —— 映像名同名也挡不住
rem  为什么这么严：新旧两个项目的 exe 都叫 smart-chatroom.exe，老项目还占着 38410 生产，
rem  按名字杀或者少一条判据都可能把它一起干掉。只按 PID 动手，且 PID 四条全对上才动。
rem  ★端口判据匹配的是 端口号 加一个空格，不是裸端口号。少了那个空格，384110 到 384119
rem    这类端口也会被捞进来，PID 就成了别人。实证B 复核端口时同样带空格。
rem  ★taskkill 绝不带 /T（老板 11-21 定的红线，当天干错过一次）：服务端是父进程，
rem    会话托管拉起来的 pi 窗口全是它的子进程，带 /T 等于把整棵树一锅端。
rem    这里只发 /PID xxx /F，pi 窗口留给服务端自己收尾或人工关。
rem
rem  停止不是发个 taskkill 就算完（老板 2026-11-20 定）：必须实证两件事
rem    A 那个 PID 在 tasklist 里查不到了，进程真结束
rem    B 配置那个端口上没有 LISTENING 了，端口真释放
rem  两条都成立才报已停止并清登记档；任一没成立就报错、留证据、保留登记档、非零退出。
rem
rem  ★自检与轨迹（今天用血换的教训）：每个关键变量用之前先断言非空，并把当前值写进
rem    bin\tmp\stop-trace.txt。因为今天出现过两次"变量为空却继续往下走"，报的错误信息
rem    把方向指歪，白查了好几轮。变量没设上就报"变量没设上"，绝不带空值往下猜。
rem    失败退出码分开：21 登记档不存在  22 两个 PID 不一致  23 映像名不符  9 自检不过
rem      24 可执行路径不在本项目 bin 下  25 端口上查到多个不同 PID，判据不唯一
rem      26 配置里读不出端口：没得配、多个文件都像配置、或者 监听 那行不符合 ip冒号端口 的形状
rem      27 配置端口上没人监听，但登记档里那个 PID 还活着 —— 配置与运行对不上，交人工
rem
rem  ★写法硬规矩
rem    1. 标签名与变量名一律 ASCII。中文标签与中文变量让控制流依赖码页，码页不合时
rem       字节错位会吃掉下一行的 echo，把 echo 判据一 变成执行 判据一
rem    2. rem 与 echo 文本里不放引号、不放半角括号。cmd 对 rem 行的引号照样计数，
rem       一对错配就能把后面的 set 整行吞掉，变量变空
rem    3. 要展开带括号路径的变量一律走 goto，别写进 if 括号块，块内的右括号会被
rem       cmd 当块结束，后面整段结构错位
rem    4. ROOT 由 %~dp0 一行归一，不用 pushd popd 绕
rem    5. bat 里不写 chcp
rem
rem  本文件按 GBK（CP936）+CRLF 存盘，本文件就是唯一真源；改完用 tools\转换脚本编码\统一转换编码.ps1 停止.bat -Save 原地存盘，保持 GBK+CRLF 无 BOM。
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


for %%i in ("%~dp0..") do set "ROOT=%%~fi"
rem ★档位名用通配符定位，不写死中文档名：从 PowerShell/python 起 cmd 时子进程码页是 UTF-8，
rem   而本文件按规范是 GBK，写死的中文档名会被解坏，if exist 必假（实测退出码 21）。
rem   用 *.pid 匹配就彻底与码页无关，也不用改服务端那边的档名。
set "PIDFILE="
for %%f in ("%ROOT%\bin\*.pid") do set "PIDFILE=%%~ff"
set "TRACE=%ROOT%\bin\tmp\stop-trace.txt"

rem ── 自检：ROOT 与 TRACE 没设上就停。PIDFILE 允许为空（端口没人时本来就无档），
rem     它有档读不到是判据② 的事，报 21，不在这里当自检失败。
if defined ROOT if defined TRACE goto 自检过
echo [自检不过] ROOT 或 PIDFILE 或 TRACE 没设上，不猜路径，直接退出
echo [自检不过] ROOT 或 PIDFILE 或 TRACE 没设上，不猜路径，直接退出 >> "%TEMP%\stop-selfcheck.txt"
exit /b 9
:自检过

if not exist "%ROOT%\bin\tmp" mkdir "%ROOT%\bin\tmp"

echo ==== 停止 %TIME% ==== > "%TRACE%"
echo ROOT=!ROOT! >> "%TRACE%"
echo PIDFILE=!PIDFILE! >> "%TRACE%"

rem ── 端口从运行根的 聊天室配置.txt 里 监听= 那一行读，不写死 ──────────────────────
rem    运行根就是 exe 所在目录，也是本脚本上推一级的 bin —— 与服务端 取会话锚点 里
rem    「运行根 = 配置路径的目录」同一个口径：服务端拿哪一行监听起监听，这里就从同一行取端口。
rem    ★本文件自己读不了这个配置：配置是 UTF-8 无 BOM，本文件按规范是 GBK，拿 findstr 去配
rem    UTF-8 字节永远对不上，读出来只会是空。所以这一步交给 powershell 去做。
rem    ★文件名与键名都在 PS 里用字符码点现拼：聊天室配置 是 804A 5929 5BA4 914D 7F6E，
rem    监听 是 76D1 542C。命令行里因此一个中文字节都没有，从 GBK 终端还是 UTF-8 终端起本脚本
rem    都一样读得出来，不会再踩「写死中文档名被码页解坏」那个坑。实拿到的文件名与命中行都会
rem    落进轨迹，读错了眼睛一扫就对上，不用猜。运行根由 cmd 自己展开进命令串（PS 5.1 的 -Command
rem    拿不到尾随参数，实测 $args[0] 是空，靠传参递路径会一路空到底）。
rem    解析口径与服务端 配置.go 对齐：整行 trim、# 与 ; 开头算注释、键与值各自 trim、
rem    同名键重复写以最后一条为准。读不到就中止，★绝不回落某个默认端口去再猜一次。
set "PORT="
set "CFGLINE="
set "CFGFNAME="
set "CFGFLAG="
for /f "usebackq tokens=1,* delims==" %%k in (`powershell -NoProfile -Command "$n=-join([char]0x804A,[char]0x5929,[char]0x5BA4,[char]0x914D,[char]0x7F6E,'.txt'); $kk=-join([char]0x76D1,[char]0x542C); $p=Join-Path '!ROOT!\bin' $n; if(-not (Test-Path -LiteralPath $p)){ Write-Output ('NOFILE=' + $n); exit }; $PORT=''; $LINE=''; foreach($l in (Get-Content -LiteralPath $p -Encoding UTF8)){ $t=$l.Trim(); if($t.StartsWith('#') -or $t.StartsWith(';')){ continue }; $kv=$t -split '=',2; if($kv.Count -lt 2){ continue }; if($kv[0].Trim() -ne $kk){ continue }; $v=$kv[1].Trim(); $LINE=$t; if($v -match ':(\d{2,5})$'){ $PORT=$Matches[1] } else { $PORT='' } }; if($PORT -ne ''){ Write-Output ('PORT=' + $PORT); Write-Output ('CFGF=' + $n); Write-Output ('LINE=' + $LINE) } elseif($LINE -ne ''){ Write-Output ('NOVAL=' + $LINE) }" 2^>nul`) do (
    if "%%k"=="PORT" if not defined PORT set "PORT=%%l"
    if "%%k"=="CFGF" if not defined CFGFNAME set "CFGFNAME=%%l"
    if "%%k"=="LINE" if not defined CFGLINE set "CFGLINE=%%l"
    if "%%k"=="NOFILE" set "CFGFLAG=NOFILE"
    if "%%k"=="NOVAL" set "CFGFLAG=NOVAL"
    if "%%k"=="NOVAL" if not defined CFGLINE set "CFGLINE=%%l"
)
echo 端口来源 PORT=!PORT! 文件=!CFGFNAME! 命中行=!CFGLINE! 标记=!CFGFLAG! >> "%TRACE%"
if defined PORT goto port_got
if "!CFGFLAG!"=="NOFILE" goto cfg_nofile
echo [中止] 配置的 监听= 行读不出端口，不知道该去找哪个端口，直接退出 >> "%TRACE%"
echo [中止] 运行根配置里那条 监听= 读不出端口，不猜，直接退出。
echo        要找的位置  !ROOT!\bin\!CFGFNAME!
echo        现在读到的是  !CFGLINE!
echo        要求：非注释行、以 监听= 开头、等号右边以 冒号加端口 结尾，例如 监听=127.0.0.1:38411
echo        ★这里不会回落到任何默认端口去猜：猜错了就是杀错进程
call :PAUSEWAIT
exit /b 26
:cfg_nofile
echo [中止] 运行根下没有 聊天室配置.txt，不知道该去找哪个端口，直接退出 >> "%TRACE%"
echo [中止] 运行根下没有配置文件，不猜，直接退出。
echo        要找的位置  !ROOT!\bin\聊天室配置.txt
echo        配置文件是服务端首次启动自动生成的；它不在说明这个运行区没跑过服务端。
echo        ★这里不会回落到任何默认端口去猜：猜错了就是杀错进程
call :PAUSEWAIT
exit /b 26
:port_got
echo 端口来自配置：%PORT%  文件 !CFGFNAME!  命中行 !CFGLINE!

rem ── 判据① 端口上有没有人，有人是谁。匹配多行且 PID 不同就中止，绝不挑一个杀 ──
set "PORTPID="
set "PORTDIFF="
set "PORTROWS=0"
for /f "tokens=5" %%p in ('netstat -ano ^| findstr /i "LISTENING" ^| findstr /c:":%PORT% "') do (
    set /a PORTROWS+=1
    if not defined PORTPID set "PORTPID=%%p"
    if defined PORTPID if not "%%p"=="!PORTPID!" set "PORTDIFF=%%p"
)
echo 判据一 PORTPID=!PORTPID! ROWS=!PORTROWS! DIFF=!PORTDIFF! >> "%TRACE%"

if not defined PORTPID goto no_port
if defined PORTDIFF goto port_multi
goto have_port
:no_port
echo 判据一 配置端口 %PORT% 上没有监听
rem   端口空着、登记档还在，先分清两种情况，别一律顺手把档抹了：
rem     登记那个 PID 已经不在进程表里 → 上一轮没清干净的死档，抹掉，报完成
rem     它还在进程表里 → 配置说的端口与它真正监听的端口对不上，停下来交人工，★不动它也不删档
set "ALIVEPID="
if defined PIDFILE for /f "usebackq tokens=1" %%x in ("%PIDFILE%") do if not defined ALIVEPID set "ALIVEPID=%%x"
if defined ALIVEPID tasklist /fi "PID eq %ALIVEPID%" /nh 2>nul | findstr /c:"%ALIVEPID%" >nul
if not defined ALIVEPID goto no_port_clean
if errorlevel 1 goto no_port_clean
echo [中止] 配置端口 %PORT% 上没人监听，但登记 PID %ALIVEPID% 还活着 —— 它监听的不是配置这个端口 >> "%TRACE%"
echo [中止] 配置端口 %PORT% 上没人监听，但登记 PID %ALIVEPID% 还活着，它听的是另一个端口。
echo        下面两段给你核对：先是这个进程，再是它真正在听的端口
tasklist /fi "PID eq %ALIVEPID%" /nh
netstat -ano | findstr /i "LISTENING" | findstr /c:" %ALIVEPID%"
echo        配置读到的端口 %PORT% 文件 !CFGFNAME! 命中行 !CFGLINE! >> "%TRACE%"
echo        处置二选一：把配置里的 监听 改回它真正听的那个端口，或者人工核对后再停它。
echo        登记档保留未清，便于核对
call :PAUSEWAIT
exit /b 27
:no_port_clean
echo [完成] 端口 %PORT% 没有监听，无需停止
rem 端口空着、登记档里的 PID 也不在了，说明上一轮没清干净，顺手抹掉，免得下次误挡
if defined PIDFILE if exist "%PIDFILE%" del /q "%PIDFILE%" 2>nul
call :PAUSEWAIT
exit /b 0
:have_port
echo 判据一 端口 %PORT% 在 LISTENING，PID 为 %PORTPID%，LISTENING 行数 %PORTROWS%

rem ── 判据② 它是不是本项目服务端自己登记的 ──
if exist "%PIDFILE%" goto have_pidfile
echo [中止] 找不到服务登记档，端口 %PORT% 上这个进程不是新版服务端登记的
echo        可能是老项目、别的服务，或者服务端写登记档失败。
echo        不要按名字杀：新旧两个项目的 exe 同名。交人工核对路径。
echo 判据二 登记档判为不存在 >> "%TRACE%"
call :PAUSEWAIT
exit /b 21
:have_pidfile
echo 判据二 登记档存在 >> "%TRACE%"

set "REGPID="
for /f "usebackq tokens=1" %%x in ("%PIDFILE%") do if not defined REGPID set "REGPID=%%x"
echo 判据二 REGPID=!REGPID! >> "%TRACE%"
if not defined REGPID goto reg_empty
if "REG!REGPID!"=="REG%PORTPID%" goto reg_match
echo [中止] 登记 PID 为 !REGPID!，端口 PID 为 %PORTPID%，两者不一致
echo        要么端口被别的进程占了，要么登记档是上一轮留下的死档。
call :PAUSEWAIT
exit /b 22
:reg_empty
echo [中止] 登记档读出来是空的 —— 档在但内容为空，不敢当作匹配，交人工看一眼
call :PAUSEWAIT
exit /b 22
:reg_match
echo 判据二 与登记 PID 一致，值为 !REGPID!

rem ── 判据③ 映像名，挡掉 PID 串到别的进程上那种情况 ──
set "IMGNAME="
for /f "usebackq tokens=1" %%n in (`tasklist /fi "PID eq %PORTPID%" /nh 2^>nul`) do if not defined IMGNAME set "IMGNAME=%%n"
echo 判据三 IMGNAME=!IMGNAME! >> "%TRACE%"
if /i "IMG!IMGNAME!"=="IMGsmart-chatroom.exe" goto img_ok
echo [中止] PID %PORTPID% 的映像名为 !IMGNAME!，不是 smart-chatroom.exe，拒绝停止
call :PAUSEWAIT
exit /b 23
:img_ok
echo 判据三 映像名核对通过

rem ── 判据④ 映像名同名不够，可执行文件必须就躺在本项目 bin 里 ──
rem      wmic 在 Win11 26200 已经被移掉了，取路径走 powershell 内联，不落脚本文件
rem      免得又撞执行策略。取不到路径同样当失败处理，缺一道保险就不杀。
set "EXEPATH="
for /f "usebackq delims=" %%p in (`powershell -NoProfile -Command "(Get-CimInstance Win32_Process -Filter 'ProcessId=%PORTPID%').ExecutablePath" 2^>nul`) do set "EXEPATH=%%p"
echo 判据四 EXEPATH=!EXEPATH! >> "%TRACE%"
if not defined EXEPATH goto no_exepath
set "EXEDIR="
for %%d in ("!EXEPATH!") do set "EXEDIR=%%~dpd"
echo 判据四 EXEDIR=!EXEDIR! >> "%TRACE%"
if /i "!EXEDIR:~0,-1!"=="!ROOT!\bin" goto path_ok
goto path_bad
:path_ok
echo 判据四 路径核对通过  !EXEPATH!

rem ── 四条全对，动手。只按 PID，绝不用 im 按名字杀，也绝不用 /T 端整棵树 ──
echo 目标 PID %PORTPID%  映像 %IMGNAME%  路径 !EXEPATH!
echo 正在停止 PID %PORTPID% ... 不带 /T，子进程里的 pi 窗口不归这里收
taskkill /PID %PORTPID% /F >nul 2>nul

rem ── 实证A：PID 真消失，最多等 10 秒 ──
set "TRY=0"
:check_dead
set /a TRY+=1
tasklist /fi "PID eq %PORTPID%" /nh 2>nul | findstr /c:"%PORTPID%" >nul
if errorlevel 1 goto pid_gone
if !TRY! geq 20 goto fail_still_alive
ping -n 2 127.0.0.1 >nul
goto check_dead
:pid_gone
echo 实证A 通过，PID %PORTPID% 已不在进程表里 >> "%TRACE%"
echo 实证A 通过，PID 已不在进程表里

rem ── 实证B：端口真释放，最多等 10 秒 ──
set "TRY=0"
:check_port
set /a TRY+=1
netstat -ano | findstr /i "LISTENING" | findstr /c:":%PORT% " >nul
if errorlevel 1 goto port_free
if !TRY! geq 20 goto fail_port_busy
ping -n 2 127.0.0.1 >nul
goto check_port
:port_free
echo 实证B 通过，端口已无 LISTENING >> "%TRACE%"
echo 实证B 通过，端口已无 LISTENING

rem ── 双实证都过了，才报成功并清登记档 ──
echo 全流程通过 >> "%TRACE%"
del /q "%PIDFILE%" 2>nul
echo [完成] 已停止：PID 真结束、端口真释放、登记档已清
echo        会话托管拉起的 pi 窗口不会被这里收掉，看到残留窗口人工关掉即可
call :PAUSEWAIT
exit /b 0

rem ── 失败分支：留证据、保留登记档不清，清了就等于销毁线索 ──
:port_multi
echo [中止] 端口 %PORT% 上查到不止一个 PID，LISTENING 行数 !PORTROWS!，不同的那个是 !PORTDIFF! >> "%TRACE%"
echo [中止] 端口 %PORT% 上查到不止一个 PID，不敢挑一个杀。
echo        把下面几行看清楚，确认哪个才是本项目这个端口的服务端。
netstat -ano | findstr /i "LISTENING" | findstr /c:":%PORT% "
call :PAUSEWAIT
exit /b 25

:no_exepath
echo [中止] 取不到 PID %PORTPID% 的可执行路径，powershell 不可用或权限不够 >> "%TRACE%"
echo [中止] 取不到 PID %PORTPID% 的可执行路径 —— 少了路径这道判据就不杀。
echo        确认 powershell 能跑，或者人工核对清楚再动手。
call :PAUSEWAIT
exit /b 24

:path_bad
echo [中止] PID %PORTPID% 的可执行目录不是本项目 bin，拒绝停止 >> "%TRACE%"
echo        实际目录  !EXEDIR! >> "%TRACE%"
echo [中止] PID %PORTPID% 的映像名虽然也叫 smart-chatroom.exe，但目录不对，坚决不动它。
echo        实际目录  !EXEDIR!
echo        期望目录  !ROOT!\bin
echo        老项目的 exe 就在新项目的 bin 外面，这一条就是专门挡它的。
call :PAUSEWAIT
exit /b 24

:fail_still_alive
echo [失败] 发了终止命令，但 PID %PORTPID% 十秒后还在进程表里，不能算停止成功 >> "%TRACE%"
echo [失败] 发了终止命令，但 PID %PORTPID% 十秒后还在进程表里 —— 不能算停止成功。
echo        现在看得到的是：
tasklist /fi "PID eq %PORTPID%" /nh
echo        登记档保留未清，便于核对
call :PAUSEWAIT
exit /b 3

:fail_port_busy
echo [失败] 进程没了，但端口十秒后仍在监听 >> "%TRACE%"
echo [失败] 进程没了，但端口 %PORT% 十秒后仍在监听 —— 有别的进程占着，或系统还没回收。
netstat -ano | findstr /i "LISTENING" | findstr /c:":%PORT% "
echo        先核对上面这个 PID 是谁，路径要落在本项目下，别按名字杀。
echo        登记档保留未清，便于核对
call :PAUSEWAIT
exit /b 3


rem ==== PAUSEWAIT: the single exit for every wait, so one switch covers all ====
:PAUSEWAIT
if defined NOPAUSE exit /b 0
pause
exit /b 0
