@echo off



rem ============================================================================



rem  智能聊天室（新版）· 构建（自包含，不依赖 ps1）        产出 bin\smart-chatroom.exe



rem  端口 38411（正式 38410，方案 §0）



rem



rem  顺序写死在这里，别再重排：



rem    编译环境钉进项目 tmp  →  找 go.exe  →  前端三件套预检  →  服务在跑就中止



rem    →  运行区 bin\ 不存在就 mkdir  →  旧版备份进 tmp  →  go build -o 直接生成



rem      bin\smart-chatroom.exe  →  时间与字节数自证



rem  ★产物直接生成进运行区 bin\（老板 2026-11-22 定）：不再“先编到 tmp 再 copy 进 bin“。



rem    少一次 copy 就少一个失败面，tmp 里也不留一个跟新版同名的中间 exe 混淆视听。



rem  ★代价是覆盖发生在编译那一刻，所以两道保险缺一不可：



rem      ① 第四步端口判据先拦掉跑着的服务（Windows 锁住运行中的映像，硬编只会失败）；



rem      ② 编译前旧版已经进 tmp\构建备份\smart-chatroom.exe.bak-上次，新版出事立刻能退。



rem    真被别的进程占用时 go 直接报错退出，bin 里旧版原样留着，不会出现“写一半“。



rem  ★第八步比对修改时间与字节数，任一变了才认“换上新版“，堵死“报成功但没换上“。



rem  ★这里用端口判据拦运行中的服务，不用 tasklist 按名字：新旧两个项目的 exe 同名



rem    smart-chatroom.exe（§1.5.1b），按名字查会把旧项目 38410 也算进来。



rem



rem  用法：双击 构建.bat            正常构建



rem        命令行 构建.bat 测试     先跑 go test 再构建（动过 会话托管/接管判定/游标 时用）



rem  构建完起服务：双击 启动.bat



rem  只想试一把的临时构建别用本脚本，按 §1.5.1c-1：go build -o ..\tmp\实验\实验版.exe .



rem



rem  本文件按 GBK（CP936）+CRLF 存盘，本文件就是唯一真源；改完用 tools\转换脚本编码\统一转换编码.ps1 构建.bat -Save 原地存盘，保持 GBK+CRLF 无 BOM。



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



set "RUNTEST=0"







rem ── ★工程根必须在解析参数之前定死：cmd 的 shift 会把 %0 一起左移，之后再取 %~dp0



rem    拿到的是调用者目录，ROOT 就飘了。实测：带 测试 参数时它报“缺前端文件



rem    服务端\web\index.html”，而文件明明在（go:embed 编得过就是证据）；不带参数时循环



rem    直接跳出不执行 shift，所以看着是好的 —— 典型定时炸弹。



for %%i in ("%~dp0..") do set "ROOT=%%~fi"







:args



if /i "%~1"=="" goto argsdone



if /i "%~1"=="测试" set "RUNTEST=1"



if /i "%~1"=="test" set "RUNTEST=1"



shift



goto args



:argsdone







rem ── 一、编译环境：缓存放项目根的 构建缓存\，只有真临时的 gotmp 留在 tmp ──



rem      ★为什么 GOCACHE 不放 tmp：那是 91 MB 的增量编译缓存，住进 tmp 就等于「清一次 tmp，



rem      下次全量冷编译」。老板 11-22 要的就是这个 —— 删了 tmp 也照样直接出最终结果文件，



rem      不要每次都先重建一套缓存。缓存不是临时文件，别跟垃圾混居。



rem      GOTMPDIR 才是真临时（go build 的中间文件），留在 tmp，删了不心疼、也不影响速度。



rem      两个目录都仍在项目内，一样不往 C 盘堆（编译环境说明【测试临时文件放哪里】的本意）。



if not exist "%ROOT%\tmp\gotmp" mkdir "%ROOT%\tmp\gotmp"



if not exist "%ROOT%\构建缓存\gocache" mkdir "%ROOT%\构建缓存\gocache"



if not exist "%ROOT%\构建缓存\gomodcache" mkdir "%ROOT%\构建缓存\gomodcache"



set "GOTMPDIR=%ROOT%\tmp\gotmp"



set "GOCACHE=%ROOT%\构建缓存\gocache"



set "GOMODCACHE=%ROOT%\构建缓存\gomodcache"



set "GOPROXY=https://goproxy.cn,direct"



rem      顺手把缓存冷热报出来：这次为什么慢、为什么快，一眼看得见，不用猜。



rem      （原先这里配一个 CACHEN 计数器，已废：见下面那五行）



rem      ★别再在这里数文件（2026-12-06 实撞）：原来那句是
rem          for /f %%n in ('dir /s /b "%ROOT%\构建缓存\gocache" 2^>nul ^| find /c /v ""')
rem        无人值守下跑 200 秒还没完（单独手跑同一句也要 65 秒），整条构建看着像卡死。
rem        不是目录真有多大：同一个 gocache 用 Get-ChildItem -Name 数出 258 项只要 48 ms，
rem        慢的是 cmd 的 dir 一枚举就被杀软盯上。为打一行「N 个缓存文件」赔两分钟，不值。
rem        冷热只看 gocache 顶层的 trim.txt（go 自己写的缓存标志），一次 stat，实测 25 ms。



set "CACHEHIT=冷缓存，第一次会慢，之后走增量"



if exist "%ROOT%\构建缓存\gocache\trim.txt" set "CACHEHIT=热缓存（gocache\trim.txt 在，走增量）"



echo 构建缓存  !CACHEHIT!







rem ── 二、找 go.exe：PATH → GOROOT → 常见安装位置（写死一个路径换台机器就抓瞎）──



set "GO="



where go.exe >nul 2>nul && set "GO=go.exe"



if not defined GO if exist "%GOROOT%\bin\go.exe" set "GO=%GOROOT%\bin\go.exe"



if not defined GO if exist "D:\go\bin\go.exe" set "GO=D:\go\bin\go.exe"



if not defined GO if exist "C:\go\bin\go.exe" set "GO=C:\go\bin\go.exe"



if not defined GO (



    echo [失败] 找不到 go.exe。装 Go 之后加进 PATH，或者设一个 GOROOT 环境变量



    echo        已经找过：PATH、GOROOT、D:\go\bin、C:\go\bin



    call :PAUSEWAIT



    exit /b 1



)



for /f "delims=" %%v in ('"%GO%" version 2^>nul') do set "GOVER=%%v"



echo 编译器  !GO!   !GOVER!







rem ── 三、go:embed 的前端三件套必须齐（少一个不是少个页面，是编译期直接报错）──



for %%f in (index.html app.js app.css) do (



    if not exist "%ROOT%\服务端\web\%%f" (



        echo [失败] 缺前端文件 服务端\web\%%f（前端.go 用 go:embed all:web，编译期就要它）



        call :PAUSEWAIT



        exit /b 1



    )



)







rem ── 四、服务在跑就别动 exe（端口判据，不按进程名）──



netstat -ano | findstr /i "LISTENING" | findstr /c:":%PORT%" >nul



if not errorlevel 1 (



    echo [中止] 端口 %PORT% 在监听，服务还跑着，exe 被系统锁着，换了也白换。



    echo        正确顺序：双击 停止.bat  →  双击 构建.bat  →  双击 启动.bat



    call :PAUSEWAIT



    exit /b 1



)







rem ── 五、运行区 bin\ 不存在就建，产物直接生成到这个目录 ──



rem      ★块内 echo 一律用 !ROOT! 不用 %ROOT%：ROOT 的值带“(新版)“，解析期展开时那个



rem        “)“ 会把当前 if 块提前闭合，cmd 报“此时不应有 \bin。“，整个脚本 255 退出。



rem      11-22：bin 整个消失过一回（运行区被清 / 换机只解压了源码），旧脚本憋到 copy 才炸，



rem      还把“系统找不到指定的路径“误报成“被占用“。这一步先把目录兜住，后面不误诊。



if not exist "%ROOT%\bin" (



    mkdir "%ROOT%\bin" 2>nul



    if not exist "!ROOT!\bin" (



        echo [失败] 运行区 bin\ 不存在，mkdir 也没建出来 —— 查盘是否只读/满，ROOT 是否指对



        echo        期望位置：!ROOT!\bin



        call :PAUSEWAIT



        exit /b 1



    )



    echo 运行区不存在，已新建  !ROOT!\bin



    echo        启动另需两样，构建不管，见 备份说明.txt 第三、四步：



    echo          bin\data\sqlite3secure.dll   与   bin\聊天室配置.txt



)







rem ── 六、编译之前先备份旧版，出事能一句话退回上一个能跑的版本 ──



set "OLD_MT="



set "OLD_SZ=0"



if exist "%ROOT%\bin\smart-chatroom.exe" (



    if not exist "%ROOT%\tmp\构建备份" mkdir "%ROOT%\tmp\构建备份"



    for %%f in ("%ROOT%\bin\smart-chatroom.exe") do (



        set "OLD_MT=%%~tf"



        set "OLD_SZ=%%~zf"



    )



    copy /y "%ROOT%\bin\smart-chatroom.exe" "%ROOT%\tmp\构建备份\smart-chatroom.exe.bak-上次" >nul



    if errorlevel 1 (



        echo [失败] 旧版备份没写成，先别覆盖



        call :PAUSEWAIT



        exit /b 1



    )



    echo 旧版已备份  tmp\构建备份\smart-chatroom.exe.bak-上次   !OLD_SZ! 字节   改于 !OLD_MT!



    echo        （备份放 tmp 不放 bin：bin 会被一路带进生产机，白占 10 MB）



)







rem ── 七、编译：go build 直接生成 bin\smart-chatroom.exe，中间不落第二份 ──



rem      禁止 go build ./服务端（中文进 import path 必失败），-o 给绝对路径。



if "%RUNTEST%"=="1" (



    echo 测试中...



    pushd "%ROOT%\服务端"



    "%GO%" test ./...



    set "RC=!ERRORLEVEL!"



    popd



    if not "!RC!"=="0" (



        echo [中止] 测试没过，不构建 —— bin\ 里的 exe 一个字节没动



        call :PAUSEWAIT



        exit /b 4



    )



)



echo 编译中...  产物直接生成到  bin\smart-chatroom.exe



pushd "%ROOT%\服务端"



"%GO%" build -o "%ROOT%\bin\smart-chatroom.exe" .



set "RC=!ERRORLEVEL!"



popd



if not "!RC!"=="0" (



    echo [失败] 编译未通过（退出码 !RC!）—— bin\ 里的 exe 未改动



    if exist "%ROOT%\bin\smart-chatroom.exe" (



        echo        报 access denied 就是 !ROOT!\bin\smart-chatroom.exe 被占用：先双击 停止.bat



    )



    call :PAUSEWAIT



    exit /b 1



)







rem ── 八、自证：文件在、非 0 字节、时间或大小变了，齐了才算真换上新版 ──



set "NEW_MT="



set "NEW_SZ=0"



for %%f in ("%ROOT%\bin\smart-chatroom.exe") do (



    set "NEW_MT=%%~tf"



    set "NEW_SZ=%%~zf"



)



if not exist "%ROOT%\bin\smart-chatroom.exe" (



    echo [失败] go 说编译成功，但 bin\smart-chatroom.exe 不在 —— 别信这个结果



    call :PAUSEWAIT



    exit /b 1



)



if "!NEW_SZ!"=="0" (



    echo [失败] bin\smart-chatroom.exe 是 0 字节，写出被截断，别去启动



    call :PAUSEWAIT



    exit /b 1



)



if not "!NEW_MT!"=="!OLD_MT!" goto 换上新版



if not "!NEW_SZ!"=="!OLD_SZ!" goto 换上新版



rem      时间与字节数都没变 ≠ 失败：源码没改动时 go 认定产物已最新，压根不重写文件



rem      （重写会白白顶掉 mtime，害得下次构建、杀软、备份都以为变了）。真正的“没落进 bin“



rem      是文件缺失或 0 字节，上面两条已经硬拦住了，这里只提示不拦路。



echo [提示] bin\smart-chatroom.exe 与上次完全一致（!NEW_SZ! 字节 改于 !NEW_MT!）



echo        源码没改动，go 没重写文件 —— 产物仍是最新，不算失败



:换上新版







rem ── 九、插件就位检查（老板 2026-11-21 改定：插件**不再打包进 bin**）



rem     点「+」就是把 pi 进程起来，pi 后面不带任何参数——连 -ne 都不能带，带了就把装好的插件一起关了。



rem     插件 pi-ChatAgent 装在 pi 自己的扩展目录 %USERPROFILE%\.pi\agent\extensions\ 里，



rem     pi 一启动就加载它并上报。构建只检查、不搬文件：搬进 bin 等于养出第二份源码，改一处漏一处。



if not exist "%ROOT%\客户端\Pi\pi-ChatAgent\\index.ts" (



    echo [失败] 找不到插件真身 客户端\Pi\pi-ChatAgent\\index.ts —— 上报这条路就没有实现



    call :PAUSEWAIT



    exit /b 1



)






rem ==== 十、插件同步：源只有一份＝客户端\Pi\pi-ChatAgent\，pi 扩展区只是它的落地 ====
rem     老板 2026-11-21 改过：不再往 bin 里塞插件，插件装在 pi 自己的扩展目录
rem     %USERPROFILE%\.pi\agent\extensions\ 下，pi 一启动就加载它。
rem     ★2026-12-12 这一步从「只检查」改成「真同步」。原来只看一眼扩展区有没有 index.ts 就报
rem       「插件已就位」——那是假的安心：源码改了、扩展区不动，pi 加载的还是旧的一份。实撞就在
rem       今天：源码里补的地址锁修复从没进过扩展区，人以为重载一下就生效了，其实没有。
rem     ★现在：逐文件比内容（fc /b），不一样才拷；拷之前把旧的挪进 tmp\构建备份\；换不上去
rem       （pi 正加载着）就明说，不报平安。注意：**正在跑的 pi 不会自动吃新代码**，要 /reload 或重开。
rem     ★2026-12-13 转正：正式插件 pi-ChatAgent 恢复可改，同步上线段协议（一拍多段）。同期造的实验副本 pi-ChatLab 功能已并进正式版，源码目录与 pi 扩展目录两份都已删除，别再往回找它。
set "PLUG_SRC=%ROOT%\客户端\Pi\pi-ChatAgent"
set "PLUG_DST=%USERPROFILE%\.pi\agent\extensions\pi-ChatAgent"
set "PLUG_BAK=%ROOT%\tmp\构建备份"
if not exist "%PLUG_DST%" mkdir "%PLUG_DST%" 2>nul
if not exist "%PLUG_BAK%" mkdir "%PLUG_BAK%" 2>nul
set "PLUGN=0"
set "PLUGLOCK="
for %%f in (index.ts pi_event.node 交流契约.md) do call :SYNC_PLUG "%%f"
if "%PLUGN%"=="0" echo 插件同步  扩展区与源码逐字一致，一个文件都没动
if defined PLUGLOCK echo [注意] 上面标「没换成」的文件正被占用，本次没换上去 —— 重载或重开 pi 之后再构建一次
echo        提醒：正在跑的 pi 用的是它启动时加载的那份，要它认新代码得 /reload 或重开那个 pi
rem ── 十、编插件的原生事件模块（判活：插件建 CreateEvent(身份)，服务端 OpenEvent 探活）



rem     为什么要原生模块：pi 的扩展入口只认 .ts/.js，而 CreateEventW 在 node 里够不着



rem     （node 不能按导出名调任意 kernel32 函数）。句柄住在 pi 进程里，pi 一死事件名立刻消失。



rem     ★编译器必须用 llvm-mingw 的 64 位那个：D:\mingw-w64\bin\x86_64-w64-mingw32-gcc.exe



rem       D:\MinGW 那套是 mingw32（32 位，GCC 6.3.0），链不上 x64 的 node.lib。



rem     缺编译器 / 缺 N-API 头都只警告不拦路：插件加载 .node 失败会自动退回文件锁判活。



set "GCC=D:\mingw-w64\bin\x86_64-w64-mingw32-gcc.exe"



set "NAPI_INC="



set "NAPI_LIB="



for /d %%v in ("%LOCALAPPDATA%\node-gyp\Cache\*") do (



    set "NAPI_INC=%%v\include\node"



    set "NAPI_LIB=%%v\x64"



)



if not exist "%GCC%" (



    echo [警告] 没找到 llvm-mingw： %GCC%



    echo        跳过 pi_event.node —— 插件自动退回文件锁判活，服务端照样能判离线



    goto 事件模块后



)



if not exist "%NAPI_INC%\node_api.h" (



    echo [警告] 没有 node 的 N-API 头： %NAPI_INC%\node_api.h



    echo        跳过 pi_event.node，原因同上



    goto 事件模块后



)



rem      ★绕开「自己锁自己」：pi 正在加载的 pi_event.node 写不进也删不掉，lld 就死在这。



rem      但 Windows 允许给加载中的镜像改名 —— 改名只动目录项，不动那个已打开的文件对象。



rem      11-22 实测同一个文件：写 PermissionError、删 PermissionError、改名成功。



rem      ★腾路径只能用【同目录 ren】。跨目录 move 看着也行，但实测 cmd 的 move /y 会当场



rem        「拒绝访问。」（同一条命令在 python 里 os.rename 却成功）—— 别拿它当关键步骤。



rem        所以顺序钉死：同目录 ren 让位 → copy 新版进空出来的路径 → 备份挪进 tmp 只是收尾，



rem        挪不动也无所谓，旧版就留在插件目录叫 pi_event.node.bak-上次，不影响加载。



set "ND_TGT=%ROOT%\客户端\Pi\pi-ChatAgent\pi_event.node"



set "ND_NEW=%ROOT%\tmp\pi_event.new.node"



set "ND_OLD=%ROOT%\客户端\Pi\pi-ChatAgent\pi_event.node.bak-上次"



set "ND_SRC=%ROOT%\客户端\Pi\pi-ChatAgent\pi_event.c"



set "CTMP=%ROOT%\tmp\clangtmp"



set "CLOG=%ROOT%\tmp\事件模块编译.log"



rem      ★编译器的临时目录自己钉到项目 tmp 下，别交给系统 TEMP。



rem        11-28 实撞：gcc 报 clang-22 error: unable to make temporary file: Permission denied，



rem        同一份源码同一条命令行换个环境 0.3 秒就编出来了 —— 挡在系统 TEMP 里的杀软实时扫描



rem        与并发占用上，属于抖一下就能过的错，但撞上就白丢一次构建。项目 tmp 自建自清，



rem        没人和它抢；临时产物落 tmp 本来就是本工程的规矩。目录没建成就照旧用系统 TEMP，不挡路。



if not exist "%CTMP%" mkdir "%CTMP%" 2>nul



if not exist "%CTMP%" goto ctmp_skip



set "TMP=%CTMP%"



set "TEMP=%CTMP%"



:ctmp_skip



rem      ★编之前先删掉上一次的残留。不删会出事：这次 gcc 万一失败，tmp 里还躺着上次编好的



rem        那份，下面 if exist 一判就"通过"，于是把旧产物当新版落进插件目录 —— 正是本项目



rem        最忌的"报成功但没换上"。



del /q "%ND_NEW%" 2>nul



rem      环境先进日志。上次只留了一行 clang 的错，看不出它在哪个目录建临时文件，只能猜。



echo GCC=%GCC%> "%CLOG%"



echo TMP=%TMP%>> "%CLOG%"



echo SRC=%ND_SRC%>> "%CLOG%"



"%GCC%" -O2 -shared -static -o "%ND_NEW%" "%ND_SRC%" -I"%NAPI_INC%" -L"%NAPI_LIB%" -l:node.lib -lkernel32 2>> "%CLOG%"



if exist "%ND_NEW%" goto gcc_done



rem      头一次没出产物：抖动居多，原地再编一次。日志是追加的，两次的错都留着。



del /q "%ND_NEW%" 2>nul



echo ---- 第二次 ---->> "%CLOG%"



"%GCC%" -O2 -shared -static -o "%ND_NEW%" "%ND_SRC%" -I"%NAPI_INC%" -L"%NAPI_LIB%" -l:node.lib -lkernel32 2>> "%CLOG%"



:gcc_done



if errorlevel 1 goto 事件模块编译失败



if not exist "%ND_NEW%" goto 事件模块编译失败



if not exist "%ND_TGT%" goto 事件模块落盘



del /q "%ND_OLD%" 2>nul



ren "%ND_TGT%" "pi_event.node.bak-上次"



if errorlevel 1 goto 事件模块锁住



:事件模块落盘



copy /y "%ND_NEW%" "%ND_TGT%" >nul



if errorlevel 1 goto 事件模块还原



del /q "%ND_NEW%" 2>nul



for %%f in ("%ND_TGT%") do echo 原生事件模块已编  pi_event.node  %%~zf 字节   上一版留在 pi_event.node.bak-上次



goto 事件模块后







:事件模块编译失败



del /q "%ND_NEW%" 2>nul



echo [警告] pi_event.node 没编出来 —— 插件自动退回文件锁判活，服务端照样能判离线



echo        现网那份原样未动；细节存 tmp\事件模块编译.log



goto 事件模块后







:事件模块锁住



echo [警告] pi_event.node 连同目录改名都拒绝 —— 插件退回文件锁判活



echo        现网那份原位未动，新版留在 tmp\pi_event.new.node，没丢



goto 事件模块后







:事件模块还原



copy /y "%ND_OLD%" "%ND_TGT%" >nul 2>nul



echo [警告] 新版没能放进去 —— 已把旧版复制回原位，不留空位



goto 事件模块后



:事件模块后







rem ── 十一、收尾提示 ──



set "OLDDESC=无旧版，本次是全新构建"



if not "!OLD_SZ!"=="0" set "OLDDESC=旧版 !OLD_SZ! 字节 改于 !OLD_MT!"



echo [完成] bin\smart-chatroom.exe   !NEW_SZ! 字节   改于 !NEW_MT!   （!OLDDESC!）



set "BAK=0"



for %%f in ("%ROOT%\bin\*.exe~") do (



    set "BAK=1"



    echo [警告] 残留 %%~nxf —— 那是有人没停服务就覆盖运行体留下的证据，确认无害后手动删



)



echo        下一步：双击 启动.bat



call :PAUSEWAIT



exit /b 0















rem ==== PAUSEWAIT: the single exit for every wait, so one switch covers all ====



rem ==== SYNC_PLUG 插件同步：源码有、内容不同才拷；拷前把旧的挪进 tmp\构建备份 ====
rem      比内容不比时间：拷一次就动 mtime，拿时间判会把"已经一样"的文件也重拷一遍。
rem      拷不动＝目标被 pi 加载着（Windows 不许换正在映射的文件），那只报「没换成」，绝不假装成功。
:SYNC_PLUG
if not exist "%PLUG_SRC%\%~1" exit /b 0
if not exist "%PLUG_DST%\%~1" goto SYNC_PLUG_COPY
fc /b "%PLUG_SRC%\%~1" "%PLUG_DST%\%~1" >nul 2>nul && exit /b 0
copy /y "%PLUG_DST%\%~1" "%PLUG_BAK%\%~1.bak-上次" >nul 2>nul
:SYNC_PLUG_COPY
copy /y "%PLUG_SRC%\%~1" "%PLUG_DST%\%~1" >nul 2>nul
if errorlevel 1 (
    set "PLUGLOCK=1"
    echo [没换成] %~1 —— 目标正被占用（多半 pi 加载着它）
    exit /b 0
)
set /a PLUGN+=1
echo 插件已同步  %~1
exit /b 0




:PAUSEWAIT



if defined NOPAUSE exit /b 0



pause



exit /b 0



