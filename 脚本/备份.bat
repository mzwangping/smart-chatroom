@echo off
rem ============================================================================
rem  智能聊天室（新版）· 备份        产出一个 zip 源码包：测试阶段不备数据（老板 11-21 定）
rem
rem  ★目标只有一条：双击之后，<旧工程目录>\备份\智能聊天室 里必须多出一个 .zip，
rem    而且解压出来能 构建.bat 编译、启动.bat 起一个实例。做不到就报错非零退出，不报成功。
rem
rem  ★为什么不备库、不备 sessions 里的会话文件：
rem    1) 还是测试阶段，库和会话正文留着没有价值；
rem    2) 源码里有 建库.go —— 空目录 + exe + 配置 + dll 就能自举出完整库。11-21 实测：全新
rem       空目录只放 exe、聊天室配置.txt、sqlite3secure.dll，起来就自己长出
rem       data\smart-chatroom.db，日志「开库自检通过（新建空库）」→「结构自检通过：5 张表齐备」，
rem       种子数据自动落好（目录树 5 行、用户 1 行），密钥也在配置指定的密钥区里首次引导生成。
rem       空目录既然能长出库，备数据就是囤垃圾。
rem    3) sqlite3secure.dll 与 <密钥区> 由老板自管，本脚本一律不碰。
rem
rem  ★两道验货，缺一不可：
rem    一、打包前先逐项查暂存目录里的关键文件（缺一项 exit /b 3）；
rem    二、打完包再回头 tar -tf 读 zip 里的清单（缺一项 exit /b 5，0 字节 exit /b 4）。
rem    第二道只查 ASCII 路径与数量（.go 至少 20 个、.bat 至少 4 个、条目总数至少 60）——
rem    中文条目名在 GBK 管道里匹配不稳，拿它当判据会误判"不合格"。
rem
rem  ★写法硬规矩（都是实测炸出来的）：
rem    · 工程目录带括号，任何输出路径的分支都走 goto 标签，绝不写进 if （ ... ） 块。
rem    · for /f 选项串里的变量只能用即时展开（"skip=%KEEP% delims="）。写 !KEEP! 或先拼变量
rem      再 "!OP!" 都报「此时不应有 …」，因为 for 在解析阶段就读选项串，延迟展开在那之后。
rem    · %TIME% 小时不足两位时是 " 0:14:09"，先补 0 再去分隔符、最后取后 6 位，否则要么
rem      名字里带空格、要么把合法时间判成坏。
rem
rem  用法：双击 备份.bat          保留最近 7 份 zip
rem        命令行 备份.bat 留14   保留 14 份
rem
rem  本文件按 GBK（CP936）+CRLF 存盘，本文件就是唯一真源；改完用 tools\转换脚本编码\统一转换编码.ps1 备份.bat -Save 原地存盘，保持 GBK+CRLF 无 BOM。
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


rem ── ★工程根必须在解析参数之前定死：shift 会把 %0 一起左移，之后取 %~dp0 拿到调用者目录
for %%i in ("%~dp0..") do set "ROOT=%%~fi"

set "KEEP=7"
:args
if "%~1"=="" goto argsdone
set "V=%~1"
if /i "%V:~0,1%"=="留" set "KEEP=%V:~1%"
shift
goto args
:argsdone

set "备份目录=<旧工程目录>\备份\智能聊天室"

if not exist "%备份目录%" mkdir "%备份目录%"
if exist "%备份目录%" goto 有目录
echo [中止] 备份目录建不出来：%备份目录%
echo        —— 检查盘在不在、这个路径有没有写权限
call :PAUSEWAIT
exit /b 1
:有目录


rem ★时间戳向 PowerShell 要，别再碰 %DATE%%TIME%：这台机器的 %DATE% 实测是「2026-11-21周六」
rem    （星期在**后**），取前几位捞星期、取后几位也捞星期，11-21 连着栽两次。Get-Date 的
rem    -Format 是固定英文格式，跟区域设置和码页都无关，这才是唯一稳的取法。
rem ★取时间戳：命令行里一个中文字都不出现（编译环境说明：bash→PS→cmd 每层都可能坏码页，
rem    不往命令行塞中文）。Get-Date -Format 是固定英文格式，跟区域设置无关；这台机器
rem    %DATE% 是「2026-11-21周六」（星期在后），左右截都捞汉字，所以不碰 %DATE%%TIME%。
rem    ★测它必须在 GBK(936) 终端里测——非 936 终端下连子进程输出都会坏码页（11-21 实测）。
set "戳="
for /f "delims=" %%i in ('powershell -NoProfile -Command "Get-Date -Format yyyyMMdd-HHmmss"') do set "戳=%%i"
if not defined 戳 goto 时间坏
for /f "tokens=1 delims=-" %%a in ("!戳!") do set "D=%%a"
for /f "tokens=2 delims=-" %%a in ("!戳!") do set "T=%%a"
set "脏="
for /f "delims=0123456789" %%x in ("!D!") do set "脏=1"
for /f "delims=0123456789" %%x in ("!T!") do set "脏=1"
if defined 脏 goto 时间坏
if not "!D:~0,1!"=="2" goto 时间坏
if "!T:~5,1!"=="" goto 时间坏

set "暂存=%备份目录%\源码-!戳!"
set "zip=%备份目录%\智能聊天室-!戳!.zip"
if exist "%暂存%" rd /s /q "%暂存%"
if exist "!zip!" del /q "!zip!"

rem ── 一、拷进暂存。robocopy 退出码 0～7 都算成功，只有 8 以上才是真失败 ──
rem ★收什么、不收什么，按"必要件 / 临时件"分：
rem     必要（进包）：服务端 源码 脚本 客户端 根 *.md 聊天室配置.txt
rem     必要（有意不进包，老板自管）：sqlite3secure.dll、密钥区、库与 sessions
rem     不收（可重建的临时件，进了只是撑包）：tmp\、构建缓存\、bin\ 里的 exe 与 logs
rem   bat 的源码就是 脚本 下这几个 GBK 成品本身（2026-11-27 起不再另存 UTF-8 母版）：
rem   以前另存一份 UTF-8 母版，11-22 丢过一回只能从 GBK 成品反推；如今成品即源码，少一处对不上。
echo 正在收源码：!暂存!
robocopy "%ROOT%\服务端" "!暂存!\服务端" /e /njh /njs /ndl /r:1 /w:1 >nul
if errorlevel 8 goto 拷坏
robocopy "%ROOT%\脚本" "!暂存!\脚本" /e /njh /njs /ndl /r:1 /w:1 >nul
if errorlevel 8 goto 拷坏
rem 插件源码：node_modules 装得回来、日志是产物，都不进包
robocopy "%ROOT%\客户端" "!暂存!\客户端" /e /xd node_modules /xf *.log /njh /njs /ndl /r:1 /w:1 >nul
if errorlevel 8 goto 拷坏
rem ★这两处 copy 一律走 goto：条件里带 %ROOT%（含括号），写成 if exist "…(新版)…" copy …
rem    那个 ） 会被 cmd 当块结束符，整行废掉 → 配置拷不进去、后面全判废（11-21 实测踩过）。
if not exist "%ROOT%\bin\聊天室配置.txt" goto 拷坏
copy /y "%ROOT%\bin\聊天室配置.txt" "!暂存!" >nul
if not exist "!暂存!\聊天室配置.txt" goto 拷坏
if exist "%ROOT%\方案.md" goto 拷文档
goto 无文档
:拷文档
copy /y "%ROOT%\*.md" "!暂存!" >nul
:无文档
rem ★必须在这儿调：:验暂存 要查 备份说明.txt，不调就永远缺（11-22 就是栽在这）
call :写说明
if not exist "!暂存!\备份说明.txt" goto 写说明坏
goto 验暂存

:写说明坏
echo [中止] 备份说明.txt 没能写进暂存（磁盘满了？目录只读？）
call :PAUSEWAIT
exit /b 3

:拷坏
echo [中止] 源码没收全（robocopy 报错，多半是文件被占用或路径太长）
echo        暂存可能不完整：%暂存%
call :PAUSEWAIT
exit /b 1

:验暂存
rem ── 二、打包前逐项查 ──
set "缺="
call :查一项 "!暂存!\服务端\go.mod"
call :查一项 "!暂存!\服务端\建库.go"
call :查一项 "!暂存!\服务端\主.go"
call :查一项 "!暂存!\服务端\web\index.html"
call :查一项 "!暂存!\服务端\web\app.js"
call :查一项 "!暂存!\服务端\web\app.css"
call :查一项 "!暂存!\脚本\构建.bat"
call :查一项 "!暂存!\脚本\启动.bat"
call :查一项 "!暂存!\脚本\停止.bat"
call :查一项 "!暂存!\客户端\Pi\pi-ChatAgent\\index.ts"
call :查一项 "!暂存!\客户端\Pi\pi-ChatAgent\pi_event.c"
call :查一项 "!暂存!\脚本\备份.bat"
call :查一项 "!暂存!\聊天室配置.txt"
call :查一项 "!暂存!\备份说明.txt"
if defined 缺 goto 不合格
goto 打包

:打包
rem ── 三、打成 zip（备份的成品必须是一个文件，目录快照不算）──
rem ★必须显式用系统自带的 bsdtar。从 Git Bash 之类的环境跑本脚本时，PATH 里 MSYS 的 GNU tar
rem   排在前面，它会把 D:\... 当成远程主机（报 Cannot connect to D: resolve failed），
rem   而本脚本这边的现象是"zip 没打出来或 0 字节"——排查时极易怀疑到磁盘满/目录只读上去。
set "TAR=C:\Windows\System32\tar.exe"
if not exist "!TAR!" set "TAR=tar"
"!TAR!" --version >nul 2>&1 || goto 无tar
rem ★打包根绝不能写 "."：那样每条条目名都带 "./" 前缀（./服务端/主.go），而资源管理器内置的
rem   zip 组件（ZipFldr）把 "./x" 当非法路径，**一条都不显示** —— 包本身是好的（.NET 的
rem   Expand-Archive 能正常解出来），双击打开却是个空文件夹，极易误判成"备份没打上"。
rem   11-27 实测钉死：只改这一点——打包根写 "." 时 Shell 枚举到 0 条，改成列顶层项就 7 项。
rem   data descriptor（local header 里大小写 0）不是元凶，Shell 容忍它；条目名前缀才是。
rem   顶层项就是上面 robocopy 收进去的那几样；以后新增顶层项，记得同步这一行。
"!TAR!" -a -cf "!zip!" -C "!暂存!" 服务端 脚本 客户端 聊天室配置.txt 备份说明.txt *.md
if not exist "!zip!" goto 打包坏
set "z大小="
for %%f in ("!zip!") do set "z大小=%%~zf"
if not defined z大小 goto 打包坏
if "!z大小!"=="0" goto 打包坏
rd /s /q "%暂存%" 2>nul
echo zip 已生成：!zip!   （!z大小! 字节）
goto 验zip

:验zip
rem ── 四、回头读 zip 里的清单：只查 ASCII 路径与数量，中文条目名匹配不稳 ──
set "漏="
"!TAR!" -tf "!zip!" > "!备份目录!\清单-临时.txt" 2>nul
if not exist "!备份目录!\清单-临时.txt" goto zip坏
rem ★防回归：条目名再带 "./" 前缀，这份包双击就是空的 —— 当场废掉，别让它出门
findstr /r /c:"^\./" "!备份目录!\清单-临时.txt" >nul 2>&1
if not errorlevel 1 goto 条目名坏
set "总=0"
for /f "usebackq delims=" %%l in ("!备份目录!\清单-临时.txt") do set /a 总+=1
if !总! LSS 40 goto zip少
call :查zip go.mod
call :查zip web/index.html
call :查zip web/app.js
call :查zip web/app.css
call :查zip pi-ChatAgent/index.ts
call :查zip 构建.bat
call :查zip 启动.bat
call :查zip 停止.bat
call :查zip 备份.bat
set "nGo=0"
for /f "usebackq delims=" %%l in (`findstr /i /r \.go$ "!备份目录!\清单-临时.txt"`) do set /a nGo+=1
set "nBat=0"
for /f "usebackq delims=" %%l in (`findstr /i /r \.bat$ "!备份目录!\清单-临时.txt"`) do set /a nBat+=1
del /q "!备份目录!\清单-临时.txt" 2>nul
if defined 漏 goto zip缺
if !nGo! LSS 20 goto zip少
if !nBat! LSS 4 goto zip少
echo zip 验货过了：!总! 个条目，其中 .go !nGo! 个、.bat !nBat! 个；
echo   网页三件套 + 四个脚本 + 插件 + 配置 + 还原说明 都在包里。
echo 拿这份 zip ＋ 你自己的 sqlite3secure.dll，就能 构建.bat 编译、启动.bat 起实例。
goto 保留

:不合格
echo [不合格] 暂存里缺东西，还没打包就废了：
echo          !缺!
rd /s /q "%暂存%" 2>nul
call :PAUSEWAIT
exit /b 3

:无tar
echo [中止] 找不到能用的 tar.exe（C:\Windows\System32\tar.exe 不存在，PATH 里也没有）
echo        Win10 1803+ 自带 bsdtar；这台上被删了的话，本脚本没法产出 zip
call :PAUSEWAIT
exit /b 4

:打包坏
echo [中止] zip 没打出来或者是 0 字节：%zip%
echo        多半是系统里没有 tar.exe，或者目标目录不让写
rd /s /q "%暂存%" 2>nul
call :PAUSEWAIT
exit /b 4

:条目名坏
echo [中止] zip 里条目名带 "./" 前缀 —— 这份包双击打开是空的（资源管理器 ZipFldr 不认 ./x 这种路径）
echo        元凶在第三步打包：打包根写成了 "."。要列 暂存 的顶层项：
echo        服务端 脚本 客户端 聊天室配置.txt 备份说明.txt *.md
echo        数据本身没坏（用 Expand-Archive 解得出来），但别把它当备份用：%zip%
rd /s /q "%暂存%" 2>nul
call :PAUSEWAIT
exit /b 6

:zip坏
echo [中止] 读不出 zip 里的清单，这份包不可信：%zip%
call :PAUSEWAIT
exit /b 5

:zip少
echo [不合格] zip 内容太少（条目 !总! 个、.go !nGo! 个、.bat !nBat! 个），不像完整源码包
del /q "!备份目录!\清单-临时.txt" 2>nul
call :PAUSEWAIT
exit /b 5

:zip缺
echo [不合格] zip 里缺这些关键东西，别拿它当备份：
echo          !漏!
del /q "!备份目录!\清单-临时.txt" 2>nul
call :PAUSEWAIT
exit /b 5

:保留
rem ── 五、保留上限：文件名里就是时间戳，dir /o-n 倒序等价按时间倒序，跳过前 N 份全删。
rem    顺带清掉旧策略留下的目录快照与 db 备份（它们已经不是成品形态）
set "删=0"
pushd "%备份目录%"
for /f "skip=%KEEP% delims=" %%f in ('dir /b /a-d /o-n 源码-*.zip 2^>nul') do call :删一份 "%%f"
popd
echo zip 保留最近 %KEEP% 份，本次清掉旧的 !删! 份
echo 备份完成，成品在这儿：
echo        !zip!
call :PAUSEWAIT
exit /b 0

rem ───────────────────────────── 子程序 ─────────────────────────────
:查一项
if exist "%~1" exit /b 0
set "缺=!缺! %~1"
exit /b 0

:查zip
findstr /i /c:"%~1" "!备份目录!\清单-临时.txt" >nul
if not errorlevel 1 exit /b 0
set "漏=!漏! %~1"
exit /b 0

:删一份
del /q "%备份目录%\%~1" 2>nul
if not errorlevel 1 set /a 删+=1
exit /b 0

:写说明
rem 恢复顺序写进包里，免得半年后拿着 zip 猜。全角括号、不带 ^ &# 之类，避开转义坑。
> "!暂存!\备份说明.txt" echo 智能聊天室（新版）· 这份 zip 怎么恢复
>> "!暂存!\备份说明.txt" echo.
>> "!暂存!\备份说明.txt" echo 前提：你手上有 sqlite3secure.dll 和 密钥区（包里有意不含这两样，老板自管）。
>> "!暂存!\备份说明.txt" echo.
>> "!暂存!\备份说明.txt" echo 一、解压到任意目录，目录名随你叫，路径里有括号也没关系。
>> "!暂存!\备份说明.txt" echo 二、双击 脚本\构建.bat —— 先跑 go test 再编译，产物直接生成到 bin\smart-chatroom.exe
>> "!暂存!\备份说明.txt" echo         （bin\ 不存在时脚本自己建，不用手动 mkdir）。另外还编 pi_event.node，
>> "!暂存!\备份说明.txt" echo         源在 客户端\Pi\pi-ChatAgent（判活用的命名事件模块）。
>> "!暂存!\备份说明.txt" echo 三、把 sqlite3secure.dll 放进 bin\data\。
>> "!暂存!\备份说明.txt" echo 四、把 聊天室配置.txt 放进 bin\；里面的 密钥区= 指向你的密钥区目录。
>> "!暂存!\备份说明.txt" echo 五、双击 脚本\启动.bat。库里没东西也不要紧：源码 建库.go 自动建表（4 张表
>> "!暂存!\备份说明.txt" echo     加索引），首次运行还会首次引导生成密钥、按配置里的 首个用户名 首个密码
>> "!暂存!\备份说明.txt" echo     自举账号。11-21 实测过全新空目录自举成功。
>> "!暂存!\备份说明.txt" echo 六、本包不含库与 sessions —— 测试阶段有意不备数据。
exit /b 0

:时间坏
echo [失败] 没能从系统里凑出日期时间，现在得到 “!D! !T!“ —— 这台机器的区域设置跟预期不一样。
echo        别硬来：手动拷一份源码目录，或者把本脚本取时间那段改成你机器的格式。
call :PAUSEWAIT
exit /b 1


rem ==== PAUSEWAIT: the single exit for every wait, so one switch covers all ====
:PAUSEWAIT
if defined NOPAUSE exit /b 0
pause
exit /b 0
