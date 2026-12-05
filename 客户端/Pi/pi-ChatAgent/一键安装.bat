@echo off
setlocal EnableExtensions EnableDelayedExpansion
rem ============================================================================
rem  一键安装.bat —— 只做一件事：把【本目录这一个插件】编译并安装进 pi 的扩展目录。
rem  不碰服务端、不碰 bin\、不动别的插件、不装任何依赖。
rem
rem  装到哪：%USERPROFILE%\.pi\agent\extensions\pi-ChatAgent
rem     pi 一启动就自己扫这个目录并按 package.json 的 pi.extensions 加载 index.ts，
rem     所以点「+」起来的 pi 会不会上报、报的是不是最新逻辑，全看这里那份新不新。
rem     （2026-11-24 就栽过：这里躺着一份 11-23 的旧副本，工程里改了根本不通。）
rem
rem  ★只做【安装】这一件事（老板 2026-11-24 定）：这个目录被正在跑的 pi 占着，
rem     改名、备份、清理、整目录换名这些动作全部会被 Windows 拒
rem     （实测：「另一个程序正在使用此文件，进程无法访问。」）。
rem     所以本脚本对它只有三种动作：读（fc /b 比对新旧）、写（copy /y 那几个文件）、看（列出来）。
rem     不建子目录、不改名、不删任何东西——要不要清理由人自己定。
rem     退路留在【源目录】里，不往目标目录塞备份文件。
rem     目标目录里的 服务地址.txt 是服务端 刷新插件地址() 刷进来的（手工起的 pi 靠它找地址），
rem     它不是残留，别当垃圾清。
rem
rem  原生模块 pi_event.node 只是【判活增强】：加载不上插件会自动退回文件锁判活，
rem     服务端照样能判离线，上报这条路不受影响。所以它被锁住也只警告，不抢。
rem
rem  三条铁律（照《编译环境说明》）：本文件 GBK(CP936)+CRLF 无 BOM，**不写 chcp**；
rem     标签与变量名都是中文——前提是【先验码页】：非 936 一律在上面直接退出，绝不动手；
rem     路径全从 %~dp0 与 %USERPROFILE% 推。
rem ============================================================================

rem ── 一、先验码页：本文件是 GBK，控制台不是 936 时中文会被解码成垃圾，
rem        连 echo 行都可能被 cmd 掰断当成命令跑（实测会报
rem        「'pi_event.node' is not recognized as an internal or external command」）。
rem        所以宁可不跑，也不能在错码页下动手 —— 前面就因此在目标目录误删过文件。
rem        ★这里只【查询】当前码页，绝不切码页（《编译环境说明》铁律：脚本里不写 chcp 切换）。
set "CP="
for /f "tokens=2 delims=:" %%c in ('chcp') do set "CP=%%c"
set "CP=%CP: =%"
if "%CP%"=="936" goto 码页好
echo [失败] 当前控制台码页是 %CP%，不是 936 —— 本脚本是 GBK，错码页下中文会被掰坏、
echo        行都可能被当成命令执行，所以不跑了。
echo        双击本文件跑就行（双击进的是系统默认 936 码页）；
echo        实在要在别的终端里跑，先在那个终端里把码页切到 936 再来。
pause
exit /b 1
:码页好

rem ── 二、定位 ──
set "SRC=%~dp0"
if "%SRC:~-1%"=="\" set "SRC=%SRC:~0,-1%"
set "TMPDIR=%SRC%\..\..\..\tmp"
if not exist "%TMPDIR%" mkdir "%TMPDIR%" 2>nul
set "TGTDIR=%USERPROFILE%\.pi\agent\extensions\pi-ChatAgent"
set "TGTPARENT=%USERPROFILE%\.pi\agent\extensions"

rem      目标目录可能压根没有（新机器 / 被清过）。没有就先建出来：不建的话下面
rem        copy 一律报「系统找不到指定的路径」，fc 一律报「无法打开」，看着像被占用，其实是没目录。
rem        只建这一层，不碰扩展目录里的别的东西。
if not exist "%TGTDIR%" mkdir "%TGTDIR%" 2>nul
if not exist "%TGTDIR%" (
    echo [失败] 扩展目录建不出来： %TGTDIR%
    echo        多半是没权限或磁盘问题，手工建一下再跑
    pause
    exit /b 1
)

echo ── 一键安装 pi-ChatAgent 插件 ───────────────────────────────────────────
echo    只装这一个插件；对扩展目录只写文件，不改名、不备份、不删东西。
echo 源（插件真身）  %SRC%
echo 目标（pi 扩展）  %TGTDIR%

if not exist "%SRC%\\index.ts" (
    echo [失败] 源里没有 index.ts —— 插件本体，缺它装上去等于没装
    pause
    exit /b 1
)
if not exist "%SRC%\package.json" (
    echo [失败] 源里没有 package.json —— pi 靠它里的 pi.extensions 找入口，缺它不加载
    pause
    exit /b 1
)
for %%f in ("%SRC%\\index.ts") do set "SRC_JS_SZ=%%~zf"
echo 源 index.ts      %SRC_JS_SZ% 字节

rem ── 二、目标是联接吗？联接指向的往往就是本目录，再往里拷就是自己盖自己 ──
set "ISLINK=0"
if exist "%TGTPARENT%" (
    for /f "delims=" %%L in ('dir /AL "%TGTPARENT%" 2^>nul ^| findstr /I /C:"pi-ChatAgent"') do (
        echo %%L | findstr /I /C:"<JUNCTION>" /C:"<SYMLINKD>" >nul && set "ISLINK=1"
    )
)
if "%ISLINK%"=="1" (
    echo 目标是联接（junction/symlink）：它指向谁就用谁，本脚本不往里拷文件，
    echo        只把源目录里的原生模块编出来。改完源码即刻生效，不需要安装。
    goto 编原生模块
)

rem ── 三、安装 JS：逐文件比对，一样就不写（少一次写盘少一次撞锁） ──
set "错=0"
call :装一个 index.ts
call :装一个 package.json

rem      只报不删。判断一律用 ASCII 名与扩展名，**不拿中文文件名去比**：
rem      码页不合时中文比较会失效（实测把 服务地址.txt 误判成残留，真删过一次）。
rem      这个目录里合法的 .txt 就是 服务地址.txt（服务端刷进来的上报地址），所以 .txt 一律不提。
for %%f in ("%TGTDIR%\*") do (
    if /I not "%%~nxf"=="index.ts" if /I not "%%~nxf"=="index.js" if /I not "%%~nxf"=="package.json" if /I not "%%~nxf"=="pi_event.node" (
        if /I not "%%~xf"==".txt" (
            echo [提醒] 扩展目录里有个不认识的文件：%%~nxf   （未动它）
        )
    )
)

rem ── 四、编原生事件模块（判活增强；编不动只降级） ──
:编原生模块
set "GCC=D:\mingw-w64\bin\x86_64-w64-mingw32-gcc.exe"
set "NAPI_INC="
set "NAPI_LIB="
for /d %%v in ("%LOCALAPPDATA%\node-gyp\Cache\*") do (
    set "NAPI_INC=%%v\include\node"
    set "NAPI_LIB=%%v\x64"
)
set "ND_SRC=%SRC%\pi_event.c"
set "ND_NEW=%TMPDIR%\pi_event.new.node"
set "ND_TGT=%SRC%\pi_event.node"
if not exist "%ND_SRC%" goto 换原生模块
if not exist "%GCC%" goto 缺编译器
if not exist "%NAPI_INC%\node_api.h" goto 缺头文件

rem      ★先删上一次残留再编：不删的话这次编失败、tmp 里还躺着上次那份，
rem        下面 if exist 一判就"通过"，等于把旧产物当新版装进去。
del /q "%ND_NEW%" 2>nul
echo 编译 pi_event.c （llvm-mingw x64 + node-gyp 缓存里的 N-API 头）
"%GCC%" -O2 -shared -static -o "%ND_NEW%" "%ND_SRC%" -I"%NAPI_INC%" -L"%NAPI_LIB%" -l:node.lib -lkernel32 2> "%TMPDIR%\事件模块编译.log"
if errorlevel 1 goto 编译失败
if not exist "%ND_NEW%" goto 编译失败
for %%f in ("%ND_NEW%") do echo 编译成功  pi_event.node  %%~zf 字节

rem      ★新产物得放回源目录：不放回去，下面比对的就是源目录里那份旧的，等于白编一趟。
rem        源目录这份被跑着的 pi 占着时拷不动，只警告，不抢。
copy /y "%ND_NEW%" "%ND_TGT%" >nul 2>nul
if errorlevel 1 goto 回填被锁
echo 新产物            已放回源目录
goto 换原生模块

:回填被锁
echo [警告] 源目录的 pi_event.node 正被占用，新产物没放进去（留在 %ND_NEW%）
echo        关掉用着它的 pi 再跑一次本脚本；下面先按源目录现有那份继续
goto 换原生模块

:缺编译器
echo [警告] 没找到 llvm-mingw： %GCC%
goto 降级
:缺头文件
echo [警告] 没有 node 的 N-API 头： %NAPI_INC%\node_api.h
echo        一般用 node 编过一次东西就有了（node-gyp 缓存）
goto 降级
:编译失败
echo [警告] pi_event.node 没编出来 —— 插件加载不到 .node 会自动退回文件锁判活，服务端照样判离线
echo        现网那份原样未动；细节：%TMPDIR%\事件模块编译.log
goto 降级

rem ── 五、把原生模块放进源目录，再同步进扩展目录（被锁就只警告，不抢） ──
:降级
set "ND_NEW="
:换原生模块
if not exist "%ND_TGT%" goto 收尾
if "%ISLINK%"=="1" goto 收尾
fc /b "%ND_TGT%" "%TGTDIR%\pi_event.node" >nul 2>nul
if not errorlevel 1 (
    echo pi_event.node    已是最新，不写
    goto 收尾
)
copy /y "%ND_TGT%" "%TGTDIR%\pi_event.node" >nul
if errorlevel 1 goto 原生被锁
echo pi_event.node      已装
goto 收尾

:原生被锁
echo [警告] pi_event.node 没能放进去 —— 有 pi 正用它（JS 已装上，不影响上报）
echo        不抢：目标目录里那份原样不动。要换原生模块，关掉那些 pi 窗口再跑本脚本
goto 收尾

rem ── 六、核验：目标里的必须与源逐字节一致，再顺手验一下 JS 能不能加载 ──
rem      这里不许再清零 错：上面 :装一个 置的失败标记得带到结果里。
:收尾
fc /b "%SRC%\\index.ts" "%TGTDIR%\index.ts" >nul 2>nul
if errorlevel 1 (
    echo [失败] 目标 index.ts 与源不一致 —— 没装上
    set "错=1"
)
fc /b "%SRC%\package.json" "%TGTDIR%\package.json" >nul 2>nul
if errorlevel 1 (
    echo [失败] 目标 package.json 与源不一致
    set "错=1"
)
if "%错%"=="1" goto 结果
if "%ISLINK%"=="1" goto 结果

echo.
echo ── 核验 ────────────────────────────────────────────────────────────────
where node >nul 2>nul
if errorlevel 1 goto 无node
pushd "%TGTDIR%"
if not exist "index.ts" goto 缺入口
for %%f in ("index.ts") do if not "%%~zf"=="0" goto 入口在
:缺入口
echo [失败] 目标里没有 index.ts 或者它是空的 —— 插件本体没装到位
popd
set "错=1"
goto 结果
:入口在
echo 插件入口     在，非空。★语法不在这里验：入口是 TS，node 只认 JS，真把关的是 pi 的 jiti
rem      ★这里 node 只能吐 ASCII：node 的 stdout 恒为 UTF-8，控制台/管道是 936，
rem        中文经 node 打印必碎（实测输出成「鍘熺敓妯″潡」）。node 侧也没有 GBK 编码器
rem        （Intl.StringEncoder 在 v24 无），所以中文说明由上面 echo 出，状态词用 ASCII：
rem        OK 开头＝原生模块已加载；FALLBACK＝退回文件锁判活，不影响上报。
echo 原生模块      自证结果见下行：OK 开头＝已加载；FALLBACK＝退回文件锁判活（不影响上报）
node -p "(()=>{try{const m=require('./pi_event.node');const k='chatroom-selftest-'+process.pid;const a=m.createEvent(k);const b=m.probeEvent?m.probeEvent(k):'no-probeEvent';if(m.closeEvent)m.closeEvent(k);return 'OK create='+a+' probe='+b}catch(e){return 'FALLBACK file-lock'}})()" 2>nul
popd
goto 结果

:无node
echo [提示] 没找到 node，跳过语法与原生模块自证

:结果
if "%错%"=="1" (
    echo.
    echo [结果] 没装好 —— 上面带 [失败] 的那几行就是原因
    pause
    exit /b 1
)
echo.
echo [完成] 扩展目录已是最新： %TGTDIR%
echo        生效办法：关掉现在开着的 pi 窗口，重新起一个（正在跑的 pi 用的是它启动时那份）
if "%ISLINK%"=="1" echo        （目标本是联接，改源码即生效，无需再跑本脚本）
pause
exit /b 0

rem ── 装一个：源里有、目标里一样就跳过，不一样才 copy /y ──
:装一个
if not exist "%SRC%\%~1" exit /b 0
fc /b "%SRC%\%~1" "%TGTDIR%\%~1" >nul 2>nul
if not errorlevel 1 (
    echo %~1              已是最新，不写
    exit /b 0
)
copy /y "%SRC%\%~1" "%TGTDIR%\%~1" >nul 2>nul
if errorlevel 1 (
    echo [失败] %~1 没能写进扩展目录 —— 目标可能被占用或权限不够
    set "错=1"
    exit /b 1
)
echo %~1              已装
exit /b 0
