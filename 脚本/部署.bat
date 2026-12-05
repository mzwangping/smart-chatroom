@echo off
rem ============================================================================
rem  部署.bat —— 停正式服务端 → 放新版 → 起新版 → 自证真跑起来了
rem
rem  这条脚本干什么（老板 2026-11-23 定口径）：
rem     部署 = 把 <正式服部署目录> 这台**正式服务器**的服务端停下来，把工程
rem     D:\项目工程\智能聊天室 里构建好的新内容（服务端 + 客户端插件）放上去，然后运行新版。
rem     ★工程里跑着的进程（测试端 38411）不在本脚本的射程内，一个都不碰。
rem
rem  用法：
rem     部署.bat                目标 = 工程往上第三层的「智能聊天室」，全程要人按 Y 确认
rem     部署.bat D:\别的运行根   显式指定运行根
rem     部署.bat 确认            跳过 Y/N 确认（给批处理用，别的什么都不变）
rem     部署.bat 链路            旧行为兜底：pi 插件区不放实体文件，改建 junction 指运行根那份
rem
rem  ★为什么停服这么啰嗦 —— 两边 exe 同名，杀错就是事故
rem     工程与正式服务器跑的都是 smart-chatroom.exe。按映像名杀、或者少一条判据，
rem     就会把开发环境那台一起端掉；11-19 那次误杀就是这么来的。所以照 停止.bat 的四重判据，
rem     只改两处，判据本身一道不松：
rem       ① 正式运行根的 *.pid 里登记的 PID，进程表里必须真活着
rem       ② 该 PID 的映像名必须是 smart-chatroom.exe
rem       ③ ★该 PID 的可执行文件目录必须正好是**目标运行根** —— 这条就是护住工程侧那台的
rem       ④ 同名且路径在目标根下的进程必须**恰好一个**；多一个就中止，绝不挑一个杀
rem     而且先按 ①③④ 锁定 PID，再倒过来抓它实际监听的地址，端口不写死在脚本里
rem     （正式服绑 192.0.2.10:38410、测试服绑 127.0.0.1:38411，写死一个就照不住另一个）。
rem     ★taskkill 只给 /PID xxx /F，**绝不带 /T**：托管会话拉起的 pi 窗口全是它的子进程，
rem       带 /T 等于一锅端（11-21 干过，11-22 从 停止.bat 里砍掉，这里同样不给）。
rem
rem  停完不是就算成了 —— 两件事必须实证（照 停止.bat 的 A/B）：
rem     A 那个 PID 真从进程表里消失
rem     B 它原先 LISTENING 的那些地址真不再监听（最多等 10 秒）
rem     任一不成立就地中止，**不往下拷**，免得半停状态还盖了 exe。
rem
rem  起新版同样要实证：新 PID 出现且不等于旧 PID → 四重判据在它身上再跑一遍（证明起来的就是
rem  目标根那份，不是别处的同名货）→ 它有 LISTENING 地址 → 打 /health 要 200。
rem
rem  跑不起来怎么办（★这里刻意不自动回滚）：
rem     旧 exe 已备份在 运行根\tmp\部署备份\smart-chatroom.exe.bak-上次，但新版可能已经动过
rem     数据库与密钥区，盲目把旧 exe 放回去再起，可能把状态弄得更乱。所以只报证据、给路径，
rem     放回不放回由人判断。
rem
rem  运行根最终长这样（其余由服务端首启自建）：
rem     smart-chatroom.exe
rem     （★不部署 启动Pi.bat：老板直接双击 exe 起正式服，pi 由服务端起，
rem       CHATROOM_URL 是服务端从自己配置的「监听」拼好塑进子进程环境的
rem       （会话启动.go:257 + 起会话.go:112），跟 bat 无关。旧说法“缺 bat 会兜底 38411”已抛销）
rem     聊天室配置.txt（只在运行根没有时才放，已有的一律不覆盖）
rem     客户端\Pi\pi-ChatAgent\index.ts + package.json + pi_event.node
rem     不进运行根：pi_event.c、两份 .md 文档、bak-上次 备份、tmp\、构建缓存、服务端源码、node_modules
rem     ★pi 插件区 %USERPROFILE%\.pi\agent\extensions\pi-ChatAgent 装同一份实体三件，从运行根那份
rem       副本拷过去。不放 junction 那种指引：链接一断 pi 就没插件，而且说不清它吃的是哪份字节。
rem     客户端\Pi\pi-ChatAgent\服务地址.txt 与 pi 插件区同名那一份：本脚本**不拷不删**，它由服务端
rem       自己刷（启动一次、每次拉起 pi 一次，见 服务端\插件地址.go），内容就一条本次实际监听的 ip:端口。
rem       部署去盖它等于把「最后一次配置」抹成一个写死的旧值，比没有还坏。
rem
rem  写法硬规矩（踩过坑的）：本文件就是源码，按 GBK+CRLF 无 BOM 存盘；
rem     标签与变量名一律 ASCII；带路径的变量一律走 goto 不进圆括号块；rem 与 echo 里不放引号与半角括号；
rem     bat 里不写改代码页那几个字；档位名用 *.pid 通配定位，不写死中文档名（从 PowerShell 起 cmd 时
rem     子进程码页是 UTF-8，写死的中文档名会被解坏）；算哈希用 System32 的 certutil，只取输出第 2 行整行。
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

rem ── 零、码页自证 ──────────────────────────────────────────────────────────
rem     本文件通篇是中文字面量路径：客户端、聊天室配置.txt、启动Pi.bat、部署备份……
rem     GBK 存盘的文件只有在 936 活动码页下才被 cmd 解对。实测同一段写死的中文路径：936 命中，
rem     65001 直接 MISS。从 PowerShell 或 pi 里起 cmd 时子进程码页是 UTF-8，中文静默解坏，
rem     报出来的错与真因隔了好几层。拦在入口，别让它往下走。
set "CPV="
for /f "tokens=2 delims=:" %%a in ('chcp') do set "CPV=%%a"
if not "!CPV: =!"=="936" goto bad_cp
rem ── 零之二、权限自证 ──────────────────────────────────────────────────
rem     判据四靠【读每个同名进程的可执行路径】来分堆。线上那份服务端常常是提权窗口起的，
rem     非提权窗口读不到它的 Path → 目标根下数出 0 个 → 于是脚本不停服务，直接去覆盖正被占着的
rem     exe → 一路「拒绝访问」；同时 trace 也写不进运行根，屏幕上就只剩几句拒绍访问，真因看不见。
rem     11-28 实撞就是这么死的。提权才准往下走。
net session >nul 2>nul
if not errorlevel 1 goto admin_ok
goto bad_admin
:admin_ok
set "FAIL=0"
set "DST="
set "LINK=0"
set "YES=0"

:args
if "%~1"=="" goto argsdone
if /i "%~1"=="链路" set "LINK=1" & shift /1 & goto args
if /i "%~1"=="link" set "LINK=1" & shift /1 & goto args
if /i "%~1"=="确认" set "YES=1" & shift /1 & goto args
if /i "%~1"=="yes" set "YES=1" & shift /1 & goto args
if /i "%~1"=="/y" set "YES=1" & shift /1 & goto args
if defined DST goto argsdone
set "DST=%~1"
shift /1
goto args
:argsdone

rem ── 一、目标根 ───────────────────────────────────────────────────────────
set "SRC=%~dp0.."
for %%d in ("!SRC!") do set "SRC=%%~fd"
if defined DST goto dstdone
rem     ★目标根的缺省值不能写死中文目录名。改从 SRC 现取：工程根叫什么就问它自己，
rem       改名与码页都影响不到。!LEAF! 里的字节是运行时从路径上拿的，不经本文件的解码。
set "LEAF="
for %%i in ("!SRC!") do set "LEAF=%%~nxi"
for %%d in ("!SRC!\..\..\!LEAF!") do set "DST=%%~fd"
:dstdone
for %%d in ("!DST!") do set "DST=%%~fd"
if not exist "!DST!" mkdir "!DST!"
if not exist "!DST!\" goto bad_root
set "TRACE=%DST%\tmp\deploy-trace.txt"
if not exist "%DST%\tmp" mkdir "%DST%\tmp"
echo ==== 部署 %DATE% %TIME% ==== > "%TRACE%"
echo DST=!DST! >> "%TRACE%"
echo SRC=!SRC! >> "%TRACE%"
rem 防呆：目标不许是工程自己。把开发目录当正式服务器停，判据再严也拦不住这种填错的参数
if /i not "!DST!"=="!SRC!" goto not_proj
echo [中止] 目标根就是工程根 !DST! —— 这里是部署正式服务器，不是部署开发环境。
goto fail
:not_proj

rem ── 二、源件齐全 ─────────────────────────────────────────────────────────
set "PLG=!SRC!\客户端\Pi\pi-ChatAgent"
rem     ★这段以前用 goto s3 与 goto s4 串四个检查，而 :s4 在文件里出现了两次 —— cmd 的 goto
rem       只认文件里第一个同名标签，于是 index.ts 与 package.json 都在的时候，s3 与 s4 互相
rem       回跳，无限循环：窗口卡死、什么都不拷、trace 一行不写。改成纯线性，缺几件列几件。
set "NOSRC=0"
if exist "!SRC!\bin\smart-chatroom.exe" goto src_exe
echo   [缺源件] !SRC!\bin\smart-chatroom.exe —— 先在工程里跑 构建.bat
set "NOSRC=1"
:src_exe
call :chk_src "!PLG!\index.ts"
call :chk_src "!PLG!\package.json"
call :chk_src "!PLG!\pi_event.node"
if "!NOSRC!"=="0" goto go_stop
goto no_src
:go_stop

rem ── 三、目标得像运行根 ───────────────────────────────────────────────────
if exist "!DST!\smart-chatroom.exe" goto looks_root
if exist "!DST!\服务.pid" goto looks_root
if exist "!DST!\data\" goto looks_root
dir /a /b "!DST!" 2>nul | findstr /n "^" >nul || goto looks_root
echo [中止] 目标根不是空的，也不像运行根（没有 exe／*.pid／data\）：!DST!
goto fail
:looks_root

rem ── 四、判据④：把同名进程按路径分堆，只准目标根下恰好一个 ────────────────
set "TPID="
set "TN=0"
set "EN=0"
for /f "usebackq delims=" %%p in (`powershell -NoProfile -Command "(Get-Process smart-chatroom -ErrorAction SilentlyContinue).Id" 2^>nul`) do call :bucket %%p
echo 判据四 目标根下 %TN% 个，工程根下 %EN% 个（工程那些只是认出来，不碰）>> "%TRACE%"
echo 同名进程：目标根下 %TN% 个；工程根下 %EN% 个（工程侧不动）
if not "%TN%"=="0" goto has_tgt
echo 目标根下没有 smart-chatroom.exe 在跑，直接放新版。
goto not_running
:has_tgt
if "%TN%"=="1" goto uniq_tgt
echo [中止] 路径落在目标根下的同名进程有 %TN% 个，不止一个，不挑一个杀。
goto fail
:uniq_tgt
echo 判据四 锁定 PID !TPID! >> "%TRACE%"

rem ── 五、判据①②：pid 登记一致 + 映像名 ───────────────────────────────────
set "PIDFILE="
for %%f in ("!DST!\*.pid") do set "PIDFILE=%%~ff"
if defined PIDFILE goto have_pidfile
echo [中止] 目标根里没有 *.pid 登记档，但路径落在目标根下的同名进程在跑 —— 对不上，不敢停。
goto fail
:have_pidfile
set "REGPID="
for /f "usebackq tokens=1" %%x in ("!PIDFILE!") do if not defined REGPID set "REGPID=%%x"
echo 判据一 登记 PID=!REGPID! 实测 PID=!TPID! >> "%TRACE%"
if not defined REGPID goto pidfile_empty
if "P!REGPID!"=="P!TPID!" goto chk1_ok
echo [中止] 登记档写的是 !REGPID!，实测这个进程是 !TPID!，两者不一致。
echo        别按名字杀，人工核对清楚：!EXEPATH!
goto fail
:pidfile_empty
echo [中止] 登记档 !PIDFILE! 读出来是空的，不敢当匹配。
goto fail
:chk1_ok
set "IMGNAME="
for /f "usebackq tokens=1" %%n in (`tasklist /fi "PID eq !TPID!" /nh 2^>nul`) do if not defined IMGNAME set "IMGNAME=%%n"
if /i "IMG!IMGNAME!"=="IMGsmart-chatroom.exe" goto chk2_ok
echo [中止] PID !TPID! 的映像名是 !IMGNAME!，不是 smart-chatroom.exe。
goto fail
:chk2_ok

rem ── 六、抓它监听的地址（端口不写死；停完拿这个验释放）─────────────────────
set "ADDRS="
set "HADDR="
for /f "tokens=2,5" %%a in ('netstat -ano ^| findstr /i "LISTENING"') do if "P%%b"=="P!TPID!" call :rec_addr %%a
echo 判据 监听地址=!ADDRS! >> "%TRACE%"
echo 要停的就是 PID !TPID!，监听 !ADDRS!

rem ── 七、确认（默认要人点头）──────────────────────────────────────────────
if "%YES%"=="1" goto confirmed
echo.
echo 接下来会：停掉正式服务端 PID !TPID! → 放新版 → 起新版。中间会中断服务几十秒。
set "ANS="
set /p ANS=确认就输入 Y：
if /i not "!ANS!"=="Y" goto human_no
:confirmed
goto do_kill
:human_no
echo 那你没确认，什么都没动。
goto finish_ok

rem ── 八、停（只给 /PID /F，不带 /T）+ 实证 A B ─────────────────────────────
:do_kill
echo 实证 准备 taskkill /PID !TPID! /F（不带 /T，pi 窗口不归这里收）>> "%TRACE%"
taskkill /PID !TPID! /F >nul 2>nul
set "TRY=0"
:wait_dead
set /a TRY+=1
tasklist /fi "PID eq !TPID!" /nh 2>nul | findstr /c:"!TPID!" >nul
if not errorlevel 1 goto still_alive
echo 实证A 通过：PID !TPID! 已不在进程表 >> "%TRACE%"
echo 实证A 通过
goto check_port
:still_alive
if !TRY! lss 20 (
    ping -n 2 127.0.0.1 >nul
    goto wait_dead
)
echo [中止] 发了终止命令，10 秒后 PID !TPID! 还在进程表里 —— 不算停成功，不往下拷。
goto fail
:check_port
if not defined ADDRS goto no_addr
set "TRY=0"
:wait_port
set /a TRY+=1
set "STILL="
for %%x in (!ADDRS!) do (
    netstat -ano | findstr /i "LISTENING" | findstr /c:"%%x " >nul && set "STILL=%%x"
)
if not defined STILL goto port_free
if !TRY! lss 20 (
    ping -n 2 127.0.0.1 >nul
    goto wait_port
)
echo [中止] 进程没了，但地址 !STILL! 十秒后仍在 LISTENING —— 不知道被谁占着，不往下拷。
goto fail
:port_free
echo 实证B 通过：原先监听的地址已不再 LISTENING >> "%TRACE%"
echo 实证B 通过
:no_addr
rem 停干净了才清登记档：taskkill /F 不给服务端删自己 pid 档的机会，留着会让下面读旧值误判
if defined PIDFILE if exist "!PIDFILE!" del /q "!PIDFILE!" 2>nul

rem ── 九、旧 exe 先备份，再逐件拷新版 ──────────────────────────────────────
:not_running
if not exist "!DST!\smart-chatroom.exe" goto no_bak
if not exist "!DST!\tmp\部署备份" mkdir "!DST!\tmp\部署备份"
copy /y "!DST!\smart-chatroom.exe" "!DST!\tmp\部署备份\smart-chatroom.exe.bak-上次" >nul
if errorlevel 1 goto bak_fail
echo 旧版已备份 → !DST!\tmp\部署备份\smart-chatroom.exe.bak-上次
:no_bak
set "FAIL=0"
call :copy_file "!SRC!\bin\smart-chatroom.exe" "!DST!\smart-chatroom.exe"
call :copy_plug "!PLG!" "!DST!\客户端\Pi\pi-ChatAgent" index.ts
call :copy_plug "!PLG!" "!DST!\客户端\Pi\pi-ChatAgent" package.json
call :copy_plug "!PLG!" "!DST!\客户端\Pi\pi-ChatAgent" pi_event.node
if exist "!DST!\聊天室配置.txt" goto cfg_kept
call :copy_file "!SRC!\bin\聊天室配置.txt" "!DST!\聊天室配置.txt"
echo   （运行根原本没有配置，放了工程 bin 那份 —— 记得改监听与口令）
goto cfg_done
:cfg_kept
echo   [不动] 聊天室配置.txt —— 正式服在用的值，不覆盖
:cfg_done
if not "!FAIL!"=="0" goto bad_hash

rem ── 九点五、清掉运行根里的多余件（插件目录只准留白名单三件，bat 也不留）──────
if not exist "!DST!\启动Pi.bat" goto no_bat_clean
del /q "!DST!\启动Pi.bat" 2>nul
echo   [清理] 删掉运行根的 启动Pi.bat —— 正式服直接跑 exe，用不上它
:no_bat_clean
if exist "!DST!\客户端\Pi\pi-ChatAgent\" for %%f in ("!DST!\客户端\Pi\pi-ChatAgent\*.*") do call :plg_purge "%%~ff"

rem ── 十、起新版 ───────────────────────────────────────────────────────────
set "OLDPID=!TPID!"
start "chatroom" /D "!DST!" "!DST!\smart-chatroom.exe"
echo 已发出启动，等它自己登记 pid 并监听 ...
set "TRY=0"
:wait_pid
set /a TRY+=1
rem ★for /f 不展开通配符，写 ("!DST!\*.pid") 会被当字面档名，刷一屏"系统找不到文件"。
rem   照 停止.bat 的老办法：普通 for 先展开成具体档名，再拿具体档名喂 for /f。
set "NEWFILE="
if exist "!DST!\*.pid" for %%f in ("!DST!\*.pid") do set "NEWFILE=%%~ff"
set "NEWPID="
if defined NEWFILE for /f "usebackq tokens=1" %%x in ("!NEWFILE!") do if not defined NEWPID set "NEWPID=%%x"
if defined NEWPID if not "!NEWPID!"=="!OLDPID!" goto up
if !TRY! lss 15 (
    ping -n 2 127.0.0.1 >nul
    goto wait_pid
)
echo [失败] 等了 30 秒没等到新 PID 登记（旧 PID=!OLDPID! 现在读到的=!NEWPID!）
echo        服务端可能压根没起来，看 !DST!\logs\ 下最新的运行日志。
goto fail
:up
echo 新 PID=!NEWPID!（旧=!OLDPID!） >> "%TRACE%"
set "TPID=!NEWPID!"

rem ── 十一、起新的四重判据再来一遍 + /health ───────────────────────────────
set "EXEPATH="
for /f "usebackq delims=" %%p in (`powershell -NoProfile -Command "(Get-Process -Id !TPID! -ErrorAction SilentlyContinue).Path" 2^>nul`) do set "EXEPATH=%%p"
if defined EXEPATH goto have_path
echo [失败] 取不到新 PID !TPID! 的可执行路径，自证到此为止，人工看一眼。
goto fail
:have_path
set "EXEDIR="
for %%d in ("!EXEPATH!") do set "EXEDIR=%%~dpd"
if /i "!EXEDIR:~0,-1!"=="!DST!" goto path_ok
echo [失败] 起来的这个 exe 在 !EXEDIR! 不在目标根 !DST! —— 起的不是它，别当成功。
goto fail
:path_ok
set "HADDR="
for /f "tokens=2,5" %%a in ('netstat -ano ^| findstr /i "LISTENING"') do if "P%%b"=="P!TPID!" if not defined HADDR set "HADDR=%%a"
if defined HADDR goto have_addr
echo [失败] 新进程活着但十秒内没看到它在 LISTENING，看日志排查。
goto fail
:have_addr
echo 新版在听 !HADDR! >> "%TRACE%"
echo 新版在听 !HADDR!，打 /health ...
set "HTTP="
for /f "usebackq delims=" %%c in (`C:\Windows\System32\curl.exe -s -k -m 5 -o nul -w "%%{http_code}" "http://!HADDR!/health" 2^>nul`) do set "HTTP=%%c"
if "!HTTP!"=="200" goto health_ok
echo   明文没通（HTTP=!HTTP!），换 https 再试一次
for /f "usebackq delims=" %%c in (`C:\Windows\System32\curl.exe -s -k -m 5 -o nul -w "%%{http_code}" "https://!HADDR!/health" 2^>nul`) do set "HTTP=%%c"
if "!HTTP!"=="200" goto health_ok
echo [警告] /health 返回 !HTTP!，不是 200 —— 进程在、端口在，但接口没答。去看日志再定。
goto done
:health_ok
echo /health 200 [OK] >> "%TRACE%"
echo /health 200 —— 新版确认在服务
:done
echo.
echo 部署完成：正式服务端 PID !TPID! 在 !HADDR! 上服务，跑的是 !EXEPATH!
echo 托管会话拉起的 pi 窗口没被收掉（不带 /T），它们心跳几秒内会自己重连；没连上就重开那个窗口。
echo 旧版留在 !DST!\tmp\部署备份\smart-chatroom.exe.bak-上次

rem ── 十二、把插件装进 pi 插件区：默认装实体文件，不留指引 ──────────────────
rem     pi 只认 %USERPROFILE%\.pi\agent\extensions\pi-ChatAgent 这一条路，入口按 package.json 里
rem     pi.extensions 声明的那份。这一步从运行根那份副本实拷三件产物进去 —— 运行根那份是第九段
rem     刚拷完并逐件对过 SHA256 的，装进插件区的字节与正式服那份同源，出了事能一条链对上号。
rem     ★不放 junction、不放软链接那种「指引」，三条理由：
rem       ① 链接指向别处，源目录一挪、换盘换机器，插件区就只剩一个开不开的洞；
rem       ② 顺着链接 pi 能看见源目录，pi_event.c 与两份 .md 文档跟着混进插件区；
rem       ③ 装进去的东西绕过本脚本的哈希校验，插件区与运行根谁新谁旧从此查不出来。
rem     ★同名只准一条：装之前先把老版留下的 junction 摘掉，pi 同时看到两条同名会加载两份插件。
rem     链路/link 保留旧行为：插件区不装实体，改建 junction 指运行根那份。只在想让全机 pi 永远
rem     跟着运行根走、不愿每次部署都重装一遍时才用；两条路每次只走一条。
set "EXTDIR=%USERPROFILE%\.pi\agent\extensions"
set "EXT=%EXTDIR%\pi-ChatAgent"
set "PDST=!DST!\客户端\Pi\pi-ChatAgent"
if not exist "%EXTDIR%\" goto no_ext
if "%LINK%"=="1" goto link_junction
set "ISLINK=0"
dir /al "%EXTDIR%" 2>nul | findstr /i /c:"pi-ChatAgent" >nul && set "ISLINK=1"
if "!ISLINK!"=="1" goto unlink_old
:ext_plain
if exist "%EXT%\" goto ext_dir_ok
mkdir "%EXT%" 2>nul
if exist "%EXT%\" goto ext_dir_ok
echo [失败] pi 插件区里建不出 pi-ChatAgent 这一层，查权限与磁盘
set /a FAIL+=1
goto finish_ok
:ext_dir_ok
echo 装 pi 插件 %EXT% 实体三件 >> "%TRACE%"
echo 往 pi 插件区装实体三件：
call :copy_ext "%PDST%" "%EXT%" index.ts
call :copy_ext "%PDST%" "%EXT%" package.json
call :copy_ext "%PDST%" "%EXT%" pi_event.node
for %%f in ("%EXT%\*.*") do call :plg_purge "%%~ff"
rem     上面那条清理对白名单外一律删；服务地址.txt 已在白名单里放行 —— 它是服务端刷的上报地址，
rem     删了下一个手工起的 pi 就只能退到插件内置的 38412，那正是本次要填的坑，别埋回去。
call :fix_il "%EXT%"
if not "!FAIL!"=="0" goto ext_bad
echo pi 插件区已是运行根那份实体，没有指引。已开着的 pi 窗口吃的是旧版，重开窗口才换新。
goto finish_ok
:ext_bad
echo [警告] pi 插件区没装齐，上面几行写了是哪件 —— 服务端已经起新版，pi 那边照旧吃旧插件
goto finish_ok
:unlink_old
rem     老版在这条路上留过 junction。rmdir 只摘链接、不动链接背后的文件，摘不动就停下问人，
rem     绝不往链接里拷 —— 那等于替运行根那份偷偷改了名字，两边看着都是真目录。
rmdir "%EXT%" >nul 2>nul
if exist "%EXT%" goto unlink_fail
echo   [摘指引] 原有 pi-ChatAgent 是指向别处的链接，已摘掉
echo 摘掉旧 junction >> "%TRACE%"
goto ext_plain
:link_junction
rem     链路/link 的旧行为：插件区只放一条 junction 指运行根那份副本，实体仍留在运行根。
set "ISLINK=0"
dir /al "%EXTDIR%" 2>nul | findstr /i /c:"pi-ChatAgent" >nul && set "ISLINK=1"
if "!ISLINK!"=="1" goto unlink_old2
if exist "%EXT%\" goto unlink_fail
:unlink_old2
rmdir "%EXT%" >nul 2>nul
if exist "%EXT%" goto unlink_fail
mklink /J "%EXT%" "%PDST%" >nul
if errorlevel 1 goto link_fail
call :fix_il "%PDST%"
echo pi 插件区按 链路 改指运行根那份，这条是 junction 不是实体。重开 pi 窗口生效。
goto finish_ok
:no_ext
echo [警告] pi 的扩展目录不存在，这台机器没装 pi，插件安装跳过
goto finish_ok
:unlink_fail
echo [警告] 没能摘掉原有 pi-ChatAgent，为避免把文件拷进链接背后那份目录，这步跳过
set /a FAIL+=1
goto finish_ok
:link_fail
echo [警告] mklink /J 没成，文件到位但 pi 还是加载不到运行根这份
set /a FAIL+=1
goto finish_ok

rem ── 子程序 ───────────────────────────────────────────────────────────────
rem     源件逐个查。路径用参数递，不在行里拼中文常量，缺了就记一笔往下列齐。
:chk_src
if exist "%~1" goto :eof
echo   [缺源件] %~1
set "NOSRC=1"
goto :eof
rem     补完整性标签。★这条不是可省的美化，是 2026-11-23 实测出来的坑：pi 插件区常常是提权窗口
rem     拷进去的，对象默认带 Medium 完整性标签；而服务端常常是普通窗口起的（那台实测是 Low）——
rem     Low/普通权限进程写不进 Medium 标签目录，**哪怕 ACL 里当前用户是 F**，icacls 看三行还全对。
rem     症状：服务端日志一片 Access denied，插件区那份 服务地址.txt 永远盖不上，手工起的 pi 一直
rem     连上一次那台。标签降 Low 只放开完整性这一道门，ACL 一个字没动：能写的仍只有
rem     SYSTEM/管理员/当前用户。级别名是英文 Low，不受码页影响（中文「低」这台 icacls 不认）。
:fix_il
icacls "%~1" /setintegritylevel (OI)(CI)Low >> "%TRACE%" 2>&1
echo   [补标签] 已把插件区完整性标签压到 Low，普通权限起的服务端也刷得进 服务地址.txt
goto :eof
rem     白名单外的插件目录文件一律删掉：正式服只跑 index.ts + package.json + pi_event.node，
rem     源码、文档、备份留着只会让人误判“这里是不是还有一份没更新的”
rem     ★服务地址.txt（服务端刷进去的上报地址）靠末尾 .txt 这一条放行。★不写成中文常量比较：
rem       脚本本身是 GBK，一旦从 PowerShell 里起 cmd，子进程码页是 UTF-8，写死的中文档名会被
rem       解坏、比不中 —— 后果是服务端刚刷好的地址被本脚本当「多余件」删掉，静默断线。
:plg_purge
set "FN=%~nx1"
if exist "%~1\" goto purge_skip
if /i "!FN!"=="index.ts" goto :eof
if /i "!FN!"=="package.json" goto :eof
if /i "!FN!"=="pi_event.node" goto :eof
if /i "!FN:~-4!"==".txt" goto :eof
del /q "%~1" 2>nul
echo   [清理] 删掉多余件 !FN!
goto :eof
:purge_skip
echo   [跳过] 子目录 !FN! 不动
goto :eof

:bucket
set "PIDQ=%~1"
set "PQ="
for /f "usebackq delims=" %%p in (`powershell -NoProfile -Command "(Get-Process -Id %PIDQ% -ErrorAction SilentlyContinue).Path" 2^>nul`) do set "PQ=%%p"
if not defined PQ goto :eof
set "PD="
for %%d in ("!PQ!") do set "PD=%%~dpd"
if /i not "!PD:~0,-1!"=="!DST!" goto bucket_other
set /a TN+=1
set "TPID=%PIDQ%"
set "EXEPATH=!PQ!"
echo 判据四 目标根下第 !TN! 个 PID=%PIDQ% >> "%TRACE%"
goto :eof
:bucket_other
if /i "!PD:~0,-1!"=="!SRC!\bin" set /a EN+=1
goto :eof

:rec_addr
set "ADDRS=!ADDRS! %~1"
if not defined HADDR set "HADDR=%~1"
goto :eof

:copy_plug
if not exist "%~2\" mkdir "%~2"
call :copy_file "%~1\%~3" "%~2\%~3"
goto :eof

rem     装进 pi 插件区走 :copy_ext。★.node 最容易被占住：pi 窗口一开就把 pi_event.node 映射进
rem     地址空间，Windows 不许覆盖正在映射的 dll，copy 直接失败。所以拷不进 .node 时补一句指名
rem     道姓的提示 —— 上一版只甩一行 [拷失败]，让人去猜是磁盘、权限还是路径。
:copy_ext
set "BEF=!FAIL!"
call :copy_file "%~1\%~3" "%~2\%~3"
if "!FAIL!"=="!BEF!" goto :eof
if /i not "%~3"=="pi_event.node" goto :eof
echo        ↑ 多半是某个 pi 窗口正开着占用了它：关掉那些 pi 窗口再跑一次部署
goto :eof

:copy_file
set "S=%~1"
set "T=%~2"
copy /y "!S!" "!T!" >nul
if not errorlevel 1 goto cf_ok
echo   [拷失败] %~nx1
set /a FAIL+=1
goto :eof
:cf_ok
set "H1="
set "H2="
for /f "skip=1 delims=" %%h in ('C:\Windows\System32\certutil.exe -hashfile "!S!" SHA256 2^>nul') do if not defined H1 set "H1=%%h"
for /f "skip=1 delims=" %%h in ('C:\Windows\System32\certutil.exe -hashfile "!T!" SHA256 2^>nul') do if not defined H2 set "H2=%%h"
set "H1=!H1: =!"
set "H2=!H2: =!"
if "!H1!"=="!H2!" goto cf_same
echo   [不一致] %~nx1 —— 源与目标 SHA256 不一样
set /a FAIL+=1
goto :eof
:cf_same
echo   [OK] %~nx1
goto :eof

rem ── 出口 ─────────────────────────────────────────────────────────────────
:bad_cp
echo [中止] 活动码页不是 936，现在读到的是 CP=!CPV!
echo        本脚本通篇中文字面量路径，GBK 存盘，非 936 码页会被 cmd 解坏，
echo        目标根指错、trace 落不下去、缺件比不中 —— 报的错跟真因隔着好几层。
echo        直接双击 部署.bat；或在命令窗口先打一行 chcp 936 再起它。
set "FAIL=1"
goto finish_ok
:bad_admin
echo [中止] 这个窗口不是管理员权限，往下走只会撞一墙「拒绝访问」。
echo        判据四要读线上服务进程的可执行路径，普通权限读不到，就会把目标根数成 0 个，
echo        然后不停服务就去覆盖正被占用的 exe；trace 也写不进运行根，什么证据都落不下。
echo        请右键 部署.bat → 以管理员身份运行（或在管理员窗口里跑它）。
set "FAIL=1"
goto finish_ok
:no_src
echo 工程里缺源件 —— 先跑 构建.bat。
goto fail
:bad_root
echo 目标根建不出来或读不到：!DST!
goto fail
:bak_fail
echo 旧 exe 备份不下来，为保住回退路，不动现网 exe。
goto fail
:bad_hash
echo 有文件没对上校验和 —— 修好后重跑（脚本是幂等的，但注意现在服务可能已经停了）。
:fail
echo 详情见 !TRACE!
set "FAIL=1"
:finish_ok
echo.
call :PAUSEWAIT
rem ★退出码在 endlocal 之前判：FAIL 是 setlocal 里的变量，endlocal 一跑就没了。
rem   这里判的是**值**不是存在 —— 成功路径上 FAIL=0 也是"存在"。
if not "!FAIL!"=="0" goto exit_fail
endlocal
exit /b 0
:exit_fail
endlocal
exit /b 1


rem ==== PAUSEWAIT: the single exit for every wait, so one switch covers all ====
:PAUSEWAIT
if defined NOPAUSE exit /b 0
pause
exit /b 0
