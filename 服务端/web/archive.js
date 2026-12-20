// 实时会话 —— 左栏选中哪条会话，中间滚动区就画**那条会话对象的实时会话内容**。
//
// ★老板 2026-11-24 定版：「选择左边栏的会话对象时，切换到这个对象的实时会话内容」。
//   所以这里没有浮层、没有搜索框、没有下拉、没有任何看起来像编辑器的东西：条目一条条画在
//   聊天区里，跟平时发言同一个容器同一套样式，往下滚就是这段对话；每 刷新毫秒（现在 1.2 秒）把新增的补上。
//
// 数据来自 POST /存档内容：服务端优先用「智能体进程自己报上来的那份档」（getSessionFile()），
// 报不上来才回落到服务端预建的占位档 —— 那份在零参数起 pi 的形态下永远是 0 字节，
// 所以抬头必须把「读的是哪一份」写出来，不然空屏会被当成界面坏了。
//
// 中间这一条流只有一个真相：按 会话ID 拉的会话档条目（本文件）。
// ★2026-11-29 老板令合并：「实时视图」与「聊天视图」本来就是同一个东西（同一个会话ID、同一个容器），
//   所以这里不再有「模式」牌、没有「回聊天」、没有「切进实时」：尾部跟手＝实时，往上翻＝历史＝
//   会话文件本身（就是查看存档），一路不断线。网页发言不再单独画一遍——它就是档里那条 user 条目
//   （插件就是把它 sendUserMessage 喂进去的），身上的那几根轴（谁说的／状态／能否撤回）由
//   chatbox.js 做成徽标递过来，贴在那条气泡头上（见下面「发言徽标」）。
// ★逐字推流一寸没动：接流／生长气泡／growth／final／lost／退避重连 全在原位，跟条目、徽标共存。
//
// 依赖 app.js 的全局助手 取()，所以 <script> 排在它后面；跟 chatbox.js 共用 .fw-气 那套样式。
(() => {
  // 只补气泡里没有的两样：一行次要色的系统条、可折叠的长正文。
  // 配色跟 pi：思考那条紫左边条跟 pi 主题里的 --thinkingHigh 同色，字用 --thinkingText；
  // 生长气泡跟落盘后的 档-思 同一个调，眼睛不会以为换了一件事；系统条走 --warning + --信息底。
  // ★thinking 不用斜体：pi 在终端里 italic 只是标记，终端汉字并不会真斜；网页上 font-style:italic
  //   会把汉字拉成伪斜体，很丑，所以只给颜色不给斜。
  const 样 = `
/* ★选择器全部带点号：这些是 class（代码里 className="档-思"），写成不带点的「档-思{}」是元素选择器，
   一条都匹不上——上一版就是这么写的，所以思考块的紫边、状态条的黄框全都没生效过。
   另一个坑在 档-说：它的声明块漏了收尾那个花括号，于是把紧跟后面的「.tui-具{...}」整个吞进去——
   工具行那三档底色、左边框、内边距全丢，屏幕上 bash／read／write 就成一堆平铺的散字，
   看着就「没放进 div 里」（老板 2026-12-03 连追三轮的那个现象）。 */
.档-徽{margin-left:6px}
.档-条{font-size:var(--字号);color:var(--dim);padding:2px 10px;margin:2px 0;white-space:pre-wrap;word-break:break-word}
.档-长{border:1px dashed var(--borderMuted);background:var(--页面底);border-radius:4px;
  padding:calc(var(--行高) / 2) 10px;margin:calc(var(--行高) / 2) 0}
.档-长标{font-size:11px;color:var(--accent);margin-bottom:4px}
.档-折{margin:4px 0 0;border-left:2px solid var(--borderMuted);padding-left:8px}
.档-折>summary{cursor:pointer;font-size:11px;color:var(--muted)}
.档-折>.fw-体{font-size:var(--字号);color:var(--toolOutput)}
/* 思考过程：滚屏的主体就长这样——默认摄开（见 画一条 里的注释：折起来就等于网页上永远看不见 Pi 在想什么）*/
.档-思{border-left:2px solid var(--thinkingHigh);background:rgba(151,118,229,.07);
  padding-left:10px;margin:calc(var(--行高) / 2) 0}
.档-思>summary{color:var(--thinkingHigh);font-size:11px}
.档-思>.fw-体{font-size:var(--字号);color:var(--thinkingText)}
/* 生长中的思考气泡：跟落盘后的 .档-思 同一个色调 */
.档-思>.档-长标{color:var(--thinkingHigh)}
.档-调用{font-family:inherit;font-size:var(--字号);color:var(--toolOutput);margin:4px 0;word-break:break-all}
.档-说{border:1px solid var(--warning);background:var(--信息底);border-radius:4px;padding:8px 10px;
  font-size:var(--字号);color:var(--warning);line-height:var(--行高);white-space:pre-wrap;word-break:break-word;max-width:100%}
/* 工具行：一条＝标题（工具名＋入参）＋结果＋警告＋耗时，整行挂 pi 那三档底色。
   底色就是 TUI 里「这行在跑／成了／挂了」唯一的信号（tool-execution.js 的 bgFn），
   没它的话网页上看工具调用就跟看普通文本一样，分不出正在干什么。 */
.tui-具{margin:3px 0;padding:2px 8px;border-left:2px solid var(--dim);
  border-radius:3px;background:var(--toolPendingBg);cursor:pointer}
.tui-具.tui-成{background:var(--toolSuccessBg)}
.tui-具.tui-错{background:var(--toolErrorBg);border-left-color:var(--error)}
.tui-题{font-size:var(--字号);color:var(--toolTitle);font-weight:600;word-break:break-all;white-space:pre-wrap}
.tui-题::before{content:"● ";color:var(--dim);font-weight:400}
.tui-具.tui-成 .tui-题::before{content:"✔ ";color:var(--success)}
.tui-具.tui-错 .tui-题::before{content:"✖ ";color:var(--error)}
.tui-参{margin:2px 0 0;font-size:12px;color:var(--muted);white-space:pre-wrap;word-break:break-word}
.tui-出{margin:2px 0 0;font-family:var(--等宽,monospace);font-size:12px;line-height:1.45;
  color:var(--toolOutput);white-space:pre-wrap;word-break:break-word;max-height:none}
.tui-一行{white-space:pre-wrap;word-break:break-word}
.tui-一行:empty::before{content:"\a0"} /* 空行也占一行高，不会坨成一堆 */
.tui-尾{font-size:11px}
.tui-示{color:var(--muted);font-size:11px}
.tui-警{color:var(--warning);font-size:11px;margin-top:2px}
.tui-加{color:var(--success)}
.tui-减,.tui-删{color:var(--error)} /* 做差异行 生成的是 tui-删，以前只定义了 tui-减 → diff 的减行一直没色 */
.tui-错文{color:var(--error);font-size:var(--字号);margin:4px 0}`;

  const 首次条数 = 200; // 进来看多少条
  const 刷新条数 = 60; // 每轮只跟尾部比，没必要再搬 200 条
  // 轮询间隔。原先 4000（比 pi 心跳 2 秒慢一倍，躲开撞车），但老板 2026-11-24 要的是
// 「Pi 在 TUI 里一边干活、这边跟着一起出」，4 秒太钝，看着就像卡住了。
// ★降频的前提实测过（tmp/探针_落盘.js，结论写在这里免得下次再量）：会话 jsonl 是整行
//   append、无半行、同一条 id 不重复 —— 所以 反向读档 不会碰到解不了的行，前端按 id
//   去重也不会把内容冻住；间隔就是这个视图里唯一的额外延迟，不是拿不准的噱头。
// 1200 与心跳 2000 的最小公倍数是 6000，六秒才可能对齐一次；真撞上也只是服务端读一次
// 本地文件尾部（反向读档 从尾往前扫，凑够条数就收手），不是网络往。
const 刷新毫秒 = 1200; // 比 pi 心跳（默认 2 秒一跳）慢一倍，别对齐撞在一起

  function 装样式() {
    if (document.getElementById("档-样式")) return;
    const 式 = document.createElement("style");
    式.id = "档-样式";
    式.textContent = 样;
    document.head.appendChild(式);
  }

  // 模式就挂在 window 上：chatbox.js 与这里都读它，别处不另记一份真相。
  // 这块屏现在看的是哪条会话（0＝没选）。合并后只有一条流，不再有「聊天／实时」两种模式，
  // 所以这里只留一个 会话；app.js 与排障脚本按名取，不另记一份真相。
  const 模式 = (window.聊天室模式 = window.聊天室模式 || { 会话: 0 });

  // 「这是什么角色」那排字（旧版 user/assistant/system 那套词）已于 2026-12-03 整块摘掉：
  // TUI 的气泡上根本没有抬头，抬头一摆就比 TUI 多一行，而且每条都重复一遍很抢戏。

  function 加(父, 元素, 文, 类) {
    const 片 = document.createElement(元素);
    片.textContent = 文;
    if (类) 片.className = 类;
    父.appendChild(片);
    return 片;
  }

  // 正文交给 markdown.js 画成结构（标题/粗体/表格/代码块），跟 pi TUI 里看到的样子对齐。
  // 只有 Pi 说的话渲染；人从网页打的字原样回显，TUI 就是这个分工。
  // ★markdown.js 万一没加载（老缓存、embed 漏打包）退回纯文本：渲染器缺席绝不能把正文整条吞掉。
  function 摆正文(父, 文, 渲染) {
    const 体 = document.createElement("div");
    体.className = "fw-体" + (渲染 ? " md" : "");
    if (渲染 && typeof window.渲染Markdown === "function") window.渲染Markdown(体, 文);
    else 体.textContent = 文;
    父.appendChild(体);
    return 体;
  }

  // ── 工具行：照 pi TUI 的 ToolExecutionComponent 那一行画 ────────────────────
  // TUI 里一次工具调用是**一行**：标题（工具名＋入参）在上，它的结果挂在同一行下面，折叠时按
  // 工具各自规定预览几行，末尾挂一句耗时。会话档里那几十条 role=toolResult 在 TUI 里**不是一条
  // 独立消息**（interactive-mode.js 的 case "toolResult" 只做 updateResult 到配对组件），所以这里
  // 也按 调用号 并进那一行，不再甩成孤立气泡——这是中间栏与 TUI 差得最多的一块。
  // 预览行数与标题格式逐工具照 pi 的 renderers/*.js 搬：
  //   bash/powershell 尾部留 5 行（VisualLinePreview keep:"end"）、grep 15、find/ls 20、通用 10；
  //   read 折叠时**不显示结果**（formatReadResult 在 !expanded && !isError 时直接返回空），
  //   write 的结果只在出错时显示，正文预览属于标题那一块。
  const 工具预览行 = { bash: 5, powershell: 5, grep: 15, find: 20, ls: 20, read: 0, edit: 0, write: 0 };
  const 通用预览行 = 10; // 没专门渲染器的工具（todo／web_search／我们自己的扩展…）走 TUI 的通用形状
  const 折叠入参上限 = 100; // render-utils.js COLLAPSED_ARGS_CHARS
  // 剥附件展示 这个开关留着：2026-12-02 老板要过「【图片】那行不必显示」，而 TUI 里这行**是显示**的。
  // 按「除图片预览外完全复现 TUI」的最新口径默认关掉；要回到旧画法就把它置 true。
  // 剥附件展示 开关默认**抹掉**（老板 2026-12-03：“【图片】…〔附件N〕、「图片（不做预览）」这些是错误提示，
  // 也是不应该有的提示，纯属浪费空间”）。那几行本来就是服务端写给**模型**看的，不是给人看的。
  // 要回到“照 TUI 原样显示那一行”那一档，才把这里改回 false。
  const 剥附件展示开 = true;

  const 取字段 = (象, ...键) => {
    if (!象) return "";
    for (const 键名 of 键) {
      const 值 = 象[键名];
      if (typeof 值 === "string" && 值.trim()) return 值.trim();
      if (typeof 值 === "number" || typeof 值 === "boolean") return String(值);
    }
    return "";
  };

  const 解参数 = (文) => {
    try {
      const 象 = JSON.parse(String(文 || ""));
      return 象 && typeof 象 === "object" ? 象 : null;
    } catch (错) {
      return null;
    }
  };

  // 行时长 照 render-utils.js formatToolDuration：不足一分钟 4.2s，再往上 1m 30s / 2h 3m 4s。
  function 行时长(毫秒) {
    const 毫 = Number(毫秒);
    if (!(毫 >= 0)) return ""; // 没这个字段（工具压根没执行，比如入参校验就被拦）才算「不知道」
    const 秒 = 毫 / 1000;
    if (秒 < 60) return 秒.toFixed(1) + "s";
    const 整秒 = Math.floor(秒);
    const 分 = Math.floor(整秒 / 60);
    const 零 = 整秒 % 60;
    if (分 < 60) return `${分}m ${零}s`;
    return `${Math.floor(分 / 60)}h ${分 % 60}m ${零}s`;
  }

  // 工具标题 逐工具照 pi 的 renderCall；返回 [标题, 参数摘要]。
  // 参数摘要：内置工具 pi 是把它直接拼进标题那一行的，通用工具才走 key=value（折叠 100 字符）。
  function 工具标题(名, 象) {
    const 短 = (文, 限) => (文.length > 限 ? 文.slice(0, 限 - 1) + "…" : 文);
    switch (名) {
      case "bash":
      case "powershell": {
        const 令 = 取字段(象, "command", "cmd");
        const 时 = 象 && 象.timeout ? ` (timeout ${象.timeout}s)` : "";
        return [`${名} ${令 || "…"}`, 时.trim()];
      }
      case "read": {
        const 路 = 取字段(象, "file_path", "path");
        let 段 = "";
        const 起 = 象 && 象.offset != null ? Number(象.offset) : null;
        const 限 = 象 && 象.limit != null ? Number(象.limit) : null;
        if (起 != null && 限 != null) 段 = `:${起}-${起 + 限 - 1}`;
        else if (起 != null) 段 = `:${起}`;
        return [`read ${路 || "…"}`, 段];
      }
      case "edit":
        return [`edit ${取字段(象, "file_path", "path") || "…"}`, ""];
      case "write":
        return [`write ${取字段(象, "file_path", "path") || "…"}`, ""];
      case "grep": {
        const 尾 = [
          `in ${取字段(象, "path") || "."}`,
          取字段(象, "glob") ? `(${取字段(象, "glob")})` : "",
          象 && 象.limit != null ? `limit ${象.limit}` : "",
        ].filter(Boolean);
        return [`grep /${取字段(象, "pattern") || ""}/`, 尾.join(" ")];
      }
      case "find": {
        const 尾 = [`in ${取字段(象, "path") || "."}`, 象 && 象.limit != null ? `(limit ${象.limit})` : ""].filter(Boolean);
        return [`find ${取字段(象, "pattern") || ""}`, 尾.join(" ")];
      }
      case "ls": {
        const 尾 = 象 && 象.limit != null ? `(limit ${象.limit})` : "";
        return [`ls ${取字段(象, "path") || "."}`, 尾];
      }
      default:
        break;
    }
    // 通用形状（formatToolCallWithArgs）：标题 ＋ key=value 串，折叠切到 100 字符。
    if (!象) return [名 || "工具", ""];
    const 对 = Object.keys(象).map((键) => `${键}=${JSON.stringify(象[键]) ?? String(象[键])}`);
    return [名 || "工具", 短(对.join(" "), 折叠入参上限)];
  }

  // 参数全量 展开时按 TUI 那套每键一行、续行缩进四格。
  function 参数全量(象) {
    if (!象) return "";
    return Object.keys(象)
      .map((键) => {
        const 值 = 象[键];
        const 文 = typeof 值 === "string" ? 值 : JSON.stringify(值, null, 2) ?? String(值);
        return `  ${键}: ${String(文).replace(/\t/g, "   ").split("\n").join("\n    ")}`;
      })
      .join("\n");
  }

  // 画工具行 建那一行。行上的现场（入参、输出、折叠态）挂在 DOM 上，配对到的结果直接往上贴。
  function 画工具行(名, 调用号, 参文) {
    const 行 = document.createElement("div");
    行.className = "tui-具 tui-行";
    行.dataset.call = String(调用号 || "");
    const 象 = 解参数(参文);
    行.dataset.具 = String(名 || "");
    行._象 = 象;
    行._参文 = String(参文 || "");
    行._详情 = null;
    行._毫秒 = undefined; // ★不能给 0：0 是「跑了 0 毫秒」，TUI 那种情形照样写 Took 0.0s；没结果才是「不知道」
    行._折 = true;

    const 题 = document.createElement("div");
    题.className = "tui-题";
    行.appendChild(题);
    const 参 = document.createElement("pre"); // 展开时的每键一行（通用工具）
    参.className = "tui-参";
    参.hidden = true;
    行.appendChild(参);
    const 出 = document.createElement("pre");
    出.className = "tui-出";
    行.appendChild(出);
    // 警告与耗时是**建行时就留好的两个槽**：这一行会被重画很多次（实时 start／每个 update／
    // end／落盘收口），谁在这里 appendChild 谁就多长一行——上一版就是靠 appendChild 画耗时，
    // 于是屏幕上同一行底下挂着两三条「耗时 0.2s」（老板 2026-12-03 截图）。
    const 警 = document.createElement("div");
    警.className = "tui-警";
    警.hidden = true;
    行.appendChild(警);
    const 时 = document.createElement("div");
    时.className = "tui-示 tui-时";
    时.hidden = true;
    行.appendChild(时);
    const 尾 = document.createElement("div"); // 折叠尾部提示的固定槽：在输出块**外面**，不跟着重铺、也不会被一起复制走
    尾.className = "tui-示 tui-尾";
    尾.hidden = true;
    行.appendChild(尾);
    行._尾 = 尾;
    行._题 = 题;
    行._参 = 参;
    行._出 = 出;
    行._警 = 警;
    行._时 = 时;
    行._起 = 0; // 这一行什么时候开始跑的（实时 start 帧到达那一刻记）
    行.已跑 = () => (行._起 ? 行时长(Date.now() - 行._起) : "");

    行.addEventListener("click", () => {
      行._折 = !行._折;
      画工具行内容(行);
    });
    画工具行内容(行);
    return 行;
  }

  // 铺行 ★行级增量（2026-12-03 老板定：bash、edit 也按同一方法 div 化）：
  // 输出不再是一整块文本，而是一行一个 div：
  //   · 新行到了 → 只 append 新增那几行，已有行一个节点不碰（展开态逐行长）；
  //   · 折叠态是尾部窗口，窗口往前滑 → 只从头上删旧行、往尾上加新行（同样不重建）；
  //   · 与前缀对不上（真重写，比如 edit 反复改同一段）→ 才整块重建。
  // 做行 负资把一行文本变成一个 div（普通输出行 / diff 行）。
  function 铺行(容器, 行们, 做行) {
    const 旧 = 容器._行 || [];
    const 拼 = (数) => 数.join("\u0001"); // 用不可能出现在输出里的分隔符做比对
    const 节点 = 容器.children;
    if (行们.length >= 旧.length && 拼(旧) === 拼(行们.slice(0, 旧.length))) {
      // 展开态逐行长：旧的每一行都还在原位，只追新的尾巴
      for (let i = 旧.length; i < 行们.length; i++) 容器.appendChild(做行(行们[i], i));
    } else {
      // 找最大重叠：旧的尾巴 == 新的头——折叠窗口往前滑就是这一档（旧 [31..35] → 新 [32..36]，重叠 4）。
      // 只看尾回看 64 行：再长就不增量了，直接重建（展开态几百行不满足前缀时不至于 O(n²)）。
      let 叠 = 0;
      const 上 = Math.min(旧.length, 行们.length, 64);
      for (let n = 上; n > 0; n--) {
        if (拼(旧.slice(旧.length - n)) === 拼(行们.slice(0, n))) {
          叠 = n;
          break;
        }
      }
      if (叠 > 0) {
        for (let i = 0; i < 旧.length - 叠; i++) 容器.removeChild(节点[0]);
        for (let i = 叠; i < 行们.length; i++) 容器.appendChild(做行(行们[i], i));
      } else {
        容器.replaceChildren();
        行们.forEach((文, i) => 容器.appendChild(做行(文, i)));
      }
    }
    容器._行 = 行们;
  }

  function 做输出行(文) {
    const 条 = document.createElement("div");
    条.className = "tui-一行";
    条.textContent = 文;
    return 条;
  }

  function 做差异行(文) {
    const 条 = document.createElement("div");
    条.className = "tui-一行 " + (文.startsWith("+") ? "tui-加" : 文.startsWith("-") ? "tui-删" : "tui-上");
    条.textContent = 文;
    return 条;
  }

  function 画工具行内容(行) {
    const 名 = String(行.dataset.具 || "");
    const 折 = 行._折 !== false;
    const [头, 参摘要] = 工具标题(名, 行._象);
    行._题.textContent = 参摘要 ? `${头} ${参摘要}` : 头;
    行._参.hidden = 折 || !行._象;
    if (!行._参.hidden) 行._参.textContent = 参数全量(行._象);

    const 出 = 行._出;
    const 正文 = String(行._出文 || "");
    const 出错 = 行._错 === true;

    // write 的正文预览属于标题那一块（TUI 就在 renderCall 里画前 10 行），成功的结果本身没内容。
    let 要显 = 正文;
    const 定 = 工具预览行[名];
    let 限 = 定 != null ? 定 : 通用预览行;
    let 不折 = false;
    if (名 === "write" && !出错) {
      要显 = 取字段(行._象, "content");
      限 = 10;
    } else if (名 === "edit" && !出错) {
      要显 = 编辑差异(行._象, 行._详情);
      不折 = true; // edit 那一行摆 diff，有多少摆多少（TUI 的 renderEditEffect 不看 expanded）
    } else if (限 === 0 && !出错) {
      要显 = ""; // read：折叠时一个字的结果都不摆（formatReadResult 在 !expanded && !isError 直接返回空）
    } else if (限 === 0) {
      限 = 通用预览行; // read 出错：TUI 会把错误摆出来，按通用那 10 行预览
    }

    if (要显) {
      // ★行级 div 增量（2026-12-03 老板定：bash、edit 也按同一方法 div 化）：输出一行一个 div，
      //   新行只 append、折叠窗口前滑只删头加尾，已有行一个节点不碰。以前每次 update 都整块
      //   重铺：一行跑 200 行输出就重画 200 次，中间栏发闪、滚动位置也跟着飘。
      const 全行 = 要显.split("\n");
      const 截 = 折 && !不折 && 全行.length > 限;
      const 显行 = 截
        ? (名 === "bash" || 名 === "powershell" ? 全行.slice(全行.length - 限) : 全行.slice(0, 限))
        : 全行;
      铺行(出, 显行, 名 === "edit" ? 做差异行 : 做输出行);
      if (行._尾) {
        if (截) {
          行._尾.textContent = `…（还有 ${全行.length - 显行.length} 行，点开看全部）`;
          行._尾.hidden = false;
        } else 行._尾.hidden = true;
      }
    } else if ((出._行 || []).length) {
      铺行(出, [], 做输出行); // 输出空了（read 折叠那一档、或同一条被重置）→ 行清空，不挂旧 div
    }

    const 警文 = 截断警告(行._详情);
    行._警.textContent = 警文;
    行._警.hidden = !警文;
    // ★收口前那一档也要写一行：TUI 跑命令时行末是「Elapsed 4.2s」每秒跳，收口才变「Took 4.2s」。
    //   以前实时行从 start 到 end 一直空着，一行正在跑的 bash 看着像死的。
    const 时文 = 行._收口 ? 行时长(行._毫秒) : 行.已跑();
    行._时.textContent = 时文 ? (行._收口 ? `耗时 ${时文}` : `已跑 ${时文}`) : "";
    行._时.hidden = !时文;
    行.classList.toggle("tui-错", 出错);
    // 收口后把 pending 那档抹掉：靠 CSS 后来者覆盖能看对，但两个状态类同时挂着，
    // 谁调一下规则顺序就错（进行中/成功/出错 必须是互斥的三档）。
    行.classList.toggle("tui-成", !出错 && 行._收口 === true);
    if (行._收口 === true) 行.classList.remove("tui-行");
  }

  // 截断警告 照 bash 那几条：全量输出落到了哪个文件、以及被按行/按字节截到多少。
  function 截断警告(详情) {
    if (!详情 || typeof 详情 !== "object") return "";
    const 警 = [];
    if (详情.fullOutputPath) 警.push(`全量输出：${详情.fullOutputPath}`);
    else if (详情.fullOutputError) 警.push(`全量输出没能存下：${详情.fullOutputError}`);
    const 截 = 详情.truncation;
    if (截 && 截.truncated) {
      if (截.truncatedBy === "lines") 警.push(`已截断：显示 ${截.outputLines} / ${截.totalLines} 行`);
      else 警.push(`已截断：显示 ${截.outputLines} 行`);
    }
    return 警.length ? `[${警.join(" · ")}]` : "";
  }

  // 编辑差异 TUI 在调用那一行里就画 diff（edit 的 renderCall 现算 computeEditsDiff）。
  // 这里拿不到它的 diff 引擎，退一步用入参里的 oldText/newText 摆 +/- 两块：内容一个不少，
  // 只是没有 context 行。结果 details.diff 有就优先用它（那是 pi 自己算的）。
  function 编辑差异(象, 详情) {
    if (详情 && typeof 详情.diff === "string" && 详情.diff) return 详情.diff;
    const 改 = [];
    const 收 = (旧文, 新文) => {
      if (typeof 旧文 !== "string" && typeof 新文 !== "string") return;
      String(旧文 || "").split("\n").forEach((行) => 改.push("-" + 行));
      String(新文 || "").split("\n").forEach((行) => 改.push("+" + 行));
    };
    if (象 && Array.isArray(象.edits)) 象.edits.forEach((条) => 收(条 && 条.oldText, 条 && 条.newText));
    else 收(象 && 象.oldText, 象 && 象.newText);
    return 改.join("\n");
  }

  // 并工具结果 把一条 role=toolResult 贴到它那一行上；找不到行（调用方条目不在本次窗口里）
  // 就自己起一行，宁可多一行也别把结果丢了。
  function 并工具结果(条) {
    const 号 = String(条.调用号 || "");
    const 行 = (号 && 现场 && 现场.工具 && 现场.工具.get(号)) || 画工具行(String(条.工具名 || "工具"), 号, "");
    if (!号 || !行.dataset.具) 行.dataset.具 = String(条.工具名 || 行.dataset.具 || "工具");
    行._出文 = String(条.正文 || "");
    行._错 = 条.是否出错 === true;
    // 没带 时长毫秒 的条目（工具压根没执行，比如入参校验就被拦）当「不知道」：
    // TUI 那种情形 toolTimerText 也返回 undefined，不写那一句。
    行._毫秒 = 条.时长毫秒 != null ? Number(条.时长毫秒) : undefined;
    行._详情 = 条.详情 || null;
    行._收口 = true;
    画工具行内容(行);
    if (号 && 现场 && 现场.工具) 现场.工具.set(号, 行);
    摘实时工具行(号); // 同上：结果落盘了，那条实时行就该退役
    // ★行是发起它的那条 assistant 画的、已经在屏上 → 绝不 return 给 摆 去插入。
    //   DOM 里 insertBefore 一个已有节点＝把它从原位置搬走，于是工具行会跳到屏幕末尾、
    //   原来那条气泡底下空掉（2026-12-03 自查盘出来的：一条结果条目搬一行）。
    return 行.parentNode ? null : 行;
  }

  // ── 附件正文的三个处理（都走同一个 附件行 正则）──
  // ★这三个必须在 画一条 之前声明：function 会提升，const 不会——上一版把它们摆在
  // 260 行以后，user 气泡一画就报「ReferenceError: 附件号们 is not defined」，整栏刷新挂掉（老板 2026-12-02 截图）。
  // 比对与展示都先剥掉服务端给 Pi 补的那几行附件（【图片】原名 〔附件N〕 [路径]，附件图 补进去的）：
  // 会话档里带着它们，发言记录里不带，拿整串比就永远对不上——徽标贴不上，那排附件预览图也贴不上。
  const 附件行 = /^[ \t]*【图片】[^\n]*?〔附件\d{1,6}〕[^\n]*$/gm;
  const 徽标键 = (文) => String(文 || "").replace(附件行, "").trim().replace(/\s+/g, " ").slice(0, 400);

  const 剥附件展示 = (文) => {
    if (!剥附件展示开) return String(文 || ""); // 照 TUI：这行在屏幕上本来就看得见，抹掉就是少内容
    const 剩 = String(文 || "").replace(附件行, "").trim();
    return 剩 === "【图片】" ? "" : 剩;
  };

  // 附件号们 从会话档正文里扫出服务端给的〔附件N〕：这条发言有哪几张图，号就写在这句里。
  // 拿它画图不等发言徽标对账——对账靠正文规范串，Pi 改过字（重说、补进上下文）就对不上，
  // 一整排图就跟着没（老板 2026-12-02：我的发言里也要对应的图片）。
  const 附件号们 = (文) => {
    const 号们 = [];
    const 扫 = /〔附件(\d{1,6})〕/g;
    let 匹;
    while ((匹 = 扫.exec(String(文 || "")))) if (号们.indexOf(匹[1]) < 0) 号们.push(匹[1]);
    return 号们;
  };

  // ── 条目 → 屏上块：逐条照 TUI 的条目→组件映射（interactive-mode.js renderSessionItems）──
  //   system      → 不画（TUI 那边 case "system" 直接 break，压根不进聊天区）
  //   user        → 用户气泡（TUI 对 user 也走 Markdown，所以这里同样渲，不再原样回显）
  //   assistant   → 一个气泡（thinking/text 按 content 顺序）＋ 每个 toolCall 一行工具行
  //   toolResult  → 并进那一行，不单独成块
  //   事件/会话头/custom → 不画（sessionEntryToContextMessages 对这些返回空，TUI 屏上没有它们）
  //   原文        → 留一行次要字：TUI 里根本没有这种行（解析不出来就没有条目），
  //                留着只为「档被改坏了」这件事在网页上当场可见，而不是整栏静默变空。
  function 画一条(条) {
    const 类 = String(条.类型 || "");
    if (类 === "摘要") return 画摘要(条);
    if (类 !== "对话") {
      if (类 !== "原文") return null;
      const 行 = document.createElement("div");
      行.className = "档-条";
      行.textContent = [类, 条.时刻 || "", 条.正文 || ""].filter(Boolean).join(" · ");
      return 行;
    }
    const 角色 = String(条.角色 || "");
    if (角色 === "system") return null;
    if (角色 === "toolResult") return 并工具结果(条);
    if (角色 === "user") return 画用户(条);
    if (角色 === "assistant") return 画助手(条);
    // 认不得的角色（别家版本塞进来的）：照旧摆一条，别静默吞掉。
    const 块 = document.createElement("div");
    块.className = "档-条";
    块.textContent = `${角色 || "?"} · ${条.时刻 || ""} · ${String(条.正文 || "").slice(0, 400)}`;
    return 块;
  }

  function 画用户(条) {
    const 块 = document.createElement("div");
    块.className = "fw-气 我";
    块.dataset.badge = 徽标键(条.正文); // 发言徽标对账用（chatbox.js 拿正文规范串对回来）
    const 头 = document.createElement("div"); // 空占位：徽标贴这儿，没徽标时不占字
    头.className = "fw-头";
    块.appendChild(头);
    const 全文 = 剥附件展示(条.正文);
    // ★附件行（【图片】xxx.png〔附件N〕 [路径]）与 image 片段**一律不摆**（老板 2026-12-03）：
    //   上一版把它们拆成块、再加一句“图片（不做预览）”，在屏幕上就是两行没人要的占位，
    //   还把真正文顶开。图本身不预览，就连占位也不摆。
    const 剩文 = 全文.replace(附件行, "");
    if (剩文.trim()) 摆正文(块, 剩文.trim(), true); // TUI 对 user 走 Markdown，这里同源
    const 图号们 = 附件号们(条.正文);
    if (图号们.length && typeof window.画附件号 === "function") window.画附件号(块, 图号们);
    return 块;
  }

  // 画助手 一个气泡 ＋ 该消息里每个 toolCall 一行工具行（顺序与 TUI 一致：先整块气泡，再工具行）。
  function 画助手(条) {
    const 片 = document.createDocumentFragment();
    const 块 = document.createElement("div");
    块.className = "fw-气 Pi";
    let 有内容 = false;
    const 片段们 = 条.片段 || [];
    // 有序片段（思考/正文交替）在就直接照顺序画；老档没这两个类才退回拼平的 正文。
    const 有序 = 片段们.some((片) => 片.类 === "正文" || 片.类 === "思考");
    if (有序) {
      片段们.forEach((片) => {
        const 类 = String(片.类 || "");
        const 文 = String(片.文本 || "");
        if (类 === "正文") {
          if (文.trim()) {
            摆正文(块, 文.trim(), true);
            有内容 = true;
          }
          return;
        }
        if (类 === "思考") {
          if (文.trim()) {
            块.appendChild(画思考(文));
            有内容 = true;
          }
          return;
        }
        if (类 === "图片") return; // 不摆（老板 2026-12-03）：不做预览，也不报一句占位
        if (类 === "工具调用") return; // 工具行走下面那一块
        if (文) {
          const 折 = document.createElement("details");
          折.className = "档-折";
          加(折, "summary", `${类 || "未识别"} ${文.length} 字符`);
          加(折, "div", 文, "fw-体");
          块.appendChild(折);
          有内容 = true;
        }
      });
    } else {
      const 文 = String(条.正文 || "");
      if (文.trim()) {
        摆正文(块, 文.trim(), true);
        有内容 = true;
      }
    }
    // 一轮里全是工具调用、一个字没说，是 TUI 最常见的形态：气泡没内容就别占一块。
    // ★也不摆“（这条没有正文）”这种占位：没内容就是不摆（老板 2026-11-30 与 12-03 同口径）。
    const 工具们 = 片段们.filter((片) => String(片.类 || "") === "工具调用");
    if (有内容) 片.appendChild(块);

    const 止 = String(条.停止原因 || "");
    const 错文 = String(条.错误信息 || "");
    if (止 === "length" || 止 === "aborted" || 止 === "error") {
      const 行 = document.createElement("div");
      行.className = "tui-错文";
      行.textContent =
        止 === "length" ? "回复在写完之前被截断了。" : 止 === "aborted" ? 错文 || "操作已中止" : "错误：" + (错文 || "未知错误");
      片.appendChild(行);
    }

    工具们.forEach((片调用) => {
      const 号 = String(片调用.调用号 || "");
      const 行 = 画工具行(String(片调用.名称 || "工具"), 号, 片调用.文本);
      if (号 && 现场 && 现场.工具) 现场.工具.set(号, 行);
      摘实时工具行(号); // 真行开了，同调用号那条实时行就该没了（不等下一拍，免得闪一下两条）
      片.appendChild(行);
    });
    return 片.children.length ? 片 : null; // DocumentFragment 也用 children：与微型 DOM 探针同一套读法
  }

  function 画思考(文) {
    const 折 = document.createElement("details");
    折.className = "档-思";
    折.open = true; // TUI 默认把思考流出来（hideThinkingBlock 默认关），点开折叠对应 TUI 鼠标点击
    加(折, "summary", `思考过程 ${文.length} 字符`);
    摆正文(折, 文, true);
    return 折;
  }

  function 画摘要(条) {
    const 块 = document.createElement("details");
    块.className = "档-思";
    加(块, "summary", `${条.名称 === "branch_summary" ? "分支摘要" : "上下文压缩摘要"} ${String(条.正文 || "").length} 字符`);
    摆正文(块, String(条.正文 || ""), true);
    return 块;
  }

  // 一次打开的全部现场。左键换会话时整份丢掉重开，不留旧会话的已见集。
  let 现场 = null;
  let 在拉 = false; // 上一轮没回来就不发下一轮：慢盘时别让请求堆起来

  function 停刷新() {
    if (现场 && 现场.刷新器) clearInterval(现场.刷新器);
    // 流式连接与生长气泡跟着视图一起收：只关定时器会留下一个还在回调的 EventSource，
    // 它下一帧 growth 会把上一个会话的字画进新会话的屏幕。
    if (现场 && 现场.流) {
      try {
        现场.流.close();
      } catch (错) {}
      现场.流 = null;
    }
    if (现场 && 现场.重连刻) {
      clearTimeout(现场.重连刻);
      现场.重连刻 = null;
    }
    if (现场 && 现场.走动器) {
      clearInterval(现场.走动器); // 走动计时是这块屏的私有资源：换会话不关就会把上一场的气画到新一场上
      现场.走动器 = null;
    }
    撤生长();
    if (现场) 现场.作废 = true; // 让在途的那次回包自己丢掉，别画到新屏上
    if (现场) 现场.刷新器 = null;
    if (现场 && 现场.滚动) 现场.滚动.销毁(); // 监听器与提示条跟着会话一起收，不留挂账
    if (现场) 现场.滚动 = null;
  }

  // ── 发言徽标（2026-11-29 合并）─────────────────────────────
  // 「回聊天」连同 window.聊天室模式.模式 一起删除：只有一个视图，不存在「回」去哪儿。
  // 网页发言身上的那几根轴（谁说的／状态／能否撤回）不再自己占一条气泡，而是由 chatbox.js
  // 做成徽标节点递进来，贴在这条流里那条 user 气泡的头上。
  // ★对账键用正文规范串，不用条目 id：pi 写盘时才给消息生成 id，流式那一刻根本没有 id（见上面
  //   生长气泡 那段），发言记录那边也没有 pi 的 id —— 两边唯一都有的就是那句正文。
  function 补徽标(节点, 徽) {
    const 旧 = 节点.querySelector(".档-徽");
    const 新 = 徽.画(); // 每轮新建：DOM 节点不能同时挂在两处，状态也一直在变
    新.classList.add("档-徽");
    if (旧) 旧.replaceWith(新); // 状态变了就整块顶替，绝不在同一气泡上攒出两枚
    else (节点.querySelector(".fw-头") || 节点).appendChild(新);
    // ★附件也到这条气泡身上：合并后发言不再占一条自己的气泡，图必须跟着递到档条目这儿来，
    //   不然就是「话看得见、图没了」。直接交给 attach.js 画（.气泡图排 与灯箱那套不重写）。
    //   每轮先拆后画：传图是异步的，补传成功时张数会变，只画一次就会永远停在「少一张」。
    const 有图 = Array.isArray(徽.附件) && 徽.附件.length > 0;
    节点.querySelectorAll(".气泡图排").forEach((排) => 排.remove());
    if (有图 && typeof window.画附件 === "function") window.画附件(节点, 徽.附件);
  }

  // 挂徽标 chatbox.js 每一轮把「这条会话的发言」递进来（只给键与画法，对不上就不建节点）。
  // 返回值是贴上几枚：对不上不该瞒着，调用方拿它决定要不要在界面上说一句。
  function 挂徽标(会话ID, 单) {
    if (!现场 || 现场.作废 || 现场.会话ID !== Number(会话ID)) return 0;
    现场.徽标 = new Map((单 || []).map((徽) => [徽.键, 徽]));
    let 中 = 0;
    现场.台.querySelectorAll("[data-badge]").forEach((节点) => {
      const 徽 = 现场.徽标.get(节点.dataset.badge);
      if (!徽) return;
      补徽标(节点, 徽);
      中++;
    });
    return 中;
  }

  // 屏上留话 没选中任何会话时中间栏摆的那一句：合并后这块屏只画会话内容，没会话就没东西可画。
  // 实话实说并告诉人下一步干什么，不拿一张空脸当界面坏了。
  function 屏上留话(话) {
    const 台 = 取("时间线");
    if (!台) return;
    停刷新();
    现场 = null;
    模式.会话 = 0;
    台.replaceChildren();
    const 行 = document.createElement("div");
    行.className = "档-条";
    行.textContent = 话;
    台.appendChild(行);
  }

  // 这块屏对外唯一的口子：chatbox.js 拿它判要不要换会话，并把徽标递进来。
  // ★徽标键 一并递出去，不留第二份算法：两边各写一份“正文规范串”迟早漂开，一漂就是徽标永远贴不上。
  window.会话屏 = {
    当前会话: () => (现场 && !现场.作废 ? 现场.会话ID : 0),
    徽标键,
    挂徽标,
    留话: 屏上留话,
    // 补一贴 给“内容又长高了”的场面兜底（贴底发生在徽标与跳转轨之前，它们把内容往下顶）。
    // ★不补就是老板 2026-12-14 拍的那一屏：徽标把每条 user 气泡顶下去几像素，视口停在离底十几 px，
    //   而容差只 8px → 历史永远看不到最底那几条，非得等一条动态内容进来才被拽回去；没人说话就一直卡在那。
    // 追新(0) 就是“高度变了但没有新话”：跟手才贴底，人上翻着的时候一个像素都不动。
    补一贴: () => { if (现场 && !现场.作废 && 现场.滚动) 现场.滚动.追新(0); },
  };

  async function 拉一回(会话ID, 条数) {
    const 响 = await fetch("/存档内容", {
      method: "POST",
      credentials: "same-origin",
      // ★no-store：拿默认值时浏览器会把旧应答（含 304 再验证）喂给 fetch，服务端停了
      //   也能“成功”，时间线就冻在最后一帧且毫无痕迹（老板 2026-12-02 截图那一屏）。
      cache: "no-store",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams({ 会话ID, 条数 }).toString(),
    });
    if (!响.ok) throw new Error("HTTP " + 响.status);
    return await 响.json();
  }

  // 滚动跟随已整体交给 scroll.js（语义照 pi 的 ScrollView）：原先这里自己写了一份 60px 容差的
  // 「到底」判定，而 chatbox.js 里还有一份 80px 的——同一件事两处实现、两个数，谁也不敢改。
  // 现在只有一个真相：scroll.js 的 贴底容差=8px + 一个 followingEnd 布尔。

  // 摆一条并记账。标识（pi 的条目 id）是去重唯一依据；拿不到标识的（原文/坏行）退到
  // 「类型+时刻+字节」，同一秒同字节的两条坏行会少画一条——那种行本来就没有可看内容，不追。
  function 摆(条) {
    const 键 = String(条.标识 || "") || [条.类型, 条.名称, 条.时刻, 条.字节].join("|");
    if (现场.见过.has(键)) return false;
    现场.见过.add(键);
    const 节点 = 画一条(条);
    if (!节点) return false; // TUI 不画的条目（system／model_change／custom…）：不算新增，否则回底浮标会报一个没人看得见的数字
    // 一条 assistant 能产出「气泡 ＋ 若干工具行」多块，插一次得把整片塞进去。
    // ★插到实时泡**前面**：刚落盘的条目排在还在线上长的实时块之上，不会把实时块顶到中间。
    const 插前 = 现场.泡 || 现场.底; // 实时泡 只可能「建好并在屏上」或「已被撤掉且置 null」两种状态
    const 首批 = [];
    if (节点.nodeType === 11) {
      首批.push(...节点.children);
      现场.台.insertBefore(节点, 插前);
    } else {
      首批.push(节点);
      现场.台.insertBefore(节点, 插前);
    }
    // ★刚画出来的 user 条目当场贴徽标，不等下一轮：人刚发出去那句不该空着几秒。
    首批.forEach((点) => {
      if (点.dataset && 点.dataset.badge && 现场.徽标) {
        const 徽 = 现场.徽标.get(点.dataset.badge);
        if (徽) 补徽标(点, 徽);
      }
    });
    return true;
  }

  // 说 摆一条状态提示（抬头、「共 N 条」、刷新失败）。★带 键 的同类只留一块并就地更新：
  // 原先每轮 刷一次 失败就 append 一条，服务端重启一次页面就堆几十条一模一样的红字，
  // 把真内容顶出视野——TUI 的可没这种东西。
  function 说(文, 重要, 键) {
    if (键 && 现场.状态块.has(键)) {
      const 旧 = 现场.状态块.get(键);
      旧.textContent = 文;
      旧.className = 重要 ? "档-说" : "档-条";
      return 旧;
    }
    const 块 = document.createElement("div");
    块.className = 重要 ? "档-说" : "档-条";
    块.textContent = 文;
    现场.台.insertBefore(块, 现场.底);
    if (键) 现场.状态块.set(键, 块);
    return 块;
  }

  // ── 实时分段（逐字增量）──────────────────────────────────────────────
  // ★老板 2026-12-03 定：**思考过程一开始就给一个 div，往后就在这个 div 里做增量显示**。
  //   旧做法不是这样：thinking／正文各挂一个临时生长气泡（.档-长），落盘后再被条目里那个
  //   档-思 div 顶掉——同一件事在屏上换了一次脸，中间还空一拍；一轮里「先想→工具→再想→说」
  //   的顺序也被两个气泡压平了。
  //   现在实时那块屏直接就是最终形态：一个 .fw-气.Pi 气泡，里面**按到达顺序一段一个 div**
  //   （思考＝档-思 折叠块，正文＝fw-体 md），每段只往自己身上追加新增的那几个字；
  //   final 只把**那一段**做一次 Markdown 排版并封段（下一段无论同类还是异类都另起 div）；
  //   真条目落盘到位，整个实时气泡才一次性撤掉。逐字阶段纯文本追加的理由没变：
  //   每帧重渲整段 Markdown 就是「左右不闪、就中间闪」的真凶（2026-12-02 定版）。
  const 段类 = (角) => (角 === "thinking" ? "thinking" : "text");

  function 实时泡() {
    if (!现场 || 现场.作废) return null;
    if (现场.泡) return 现场.泡; // 建一次用到换会话：撤生长/封一块 会把 现场.泡 置 null
    const 泡 = document.createElement("div");
    泡.className = "fw-气 Pi 实时";
    泡._段 = null; // 当前正在长的那一段。★final **不**清它（清了就重复画），只在换类或真换段时换
    插实时(泡);
    现场.泡 = 泡;
    return 泡;
  }

  // 插实时 把一块实时块（气泡、工具行）接到屏尾登记在册：落盘的真条目一到，
  // 要么整拍撑掉（撤生长），要么按调用号单摘（摘实时工具行）——不能让它与真条目长期并存两行。
  function 插实时(节) {
    现场.台.insertBefore(节, 现场.底);
    现场.实时们.push(节);
    return 节;
  }

  function 摘实时(节) {
    if (!节) return;
    if (节.parentNode) 节.parentNode.removeChild(节);
    if (现场 && 现场.实时们) 现场.实时们 = 现场.实时们.filter((一) => 一 !== 节);
  }

  // 取段 拿到「现在该往里写字的那个 div」。类型换了、或者上一段已经封口 → 新建一个。
  function 取段(类) {
    const 泡 = 实时泡();
    if (!泡) return null;
    const 当 = 泡._段;
    if (当 && 当.类 === 类) {
      // ★final 之后又来同类的字：pi 一轮里会收尾多次（插件在 message 收尾处推 final），同一段思考
      //   的全量还在长。这块回到「正在想…」，字继续长在**同一个 div** 里——以前这里被 final 拆掉
      //   重建，而重建后第一帧是**全量**，于是同一段思考被重铺三遗（老板 2026-12-03 截图）。
      当.定型 = false;
      return 当;
    }
    if (当) 收口段(当); // 换类（思考↔正文）：旧段就地排版收口，不再动它
    const 是思考 = 类 === "thinking";
    const 节 = document.createElement(是思考 ? "details" : "div");
    节.className = 是思考 ? "档-思" : "fw-体 md";
    let 标 = null;
    let 体 = 节;
    if (是思考) {
      节.open = true; // 与落盘后的思考块同默认（TUI 默认把思考流出来）
      标 = document.createElement("summary");
      标.textContent = "思考过程…";
      体 = document.createElement("div");
      体.className = "fw-体";
      节.appendChild(标);
      节.appendChild(体);
    }
    泡.appendChild(节);
    泡._段 = { 类: 类, 节: 节, 体: 体, 标: 标, 文: "", 定型: false };
    return 泡._段;
  }

  function 画生长(文, 角) {
    if (!现场 || 现场.作废) return;
    const 类 = 段类(角);
    // ★内容层去重，记忆挂在 现场 而不是“段”上（老板 2026-12-03 第二轮截图：同一段思考重复了七八遗）。
    //   光在段里判 startsWith 不够：插件推的是**全量**，而气泡会被工具帧（上工具帧 会把 现场.泡
    //   置 null）、落盘抽掉等多次封掉。一封口，新气泡的第一帧仍是全量，于是同一段思考与正文被
    //   整块重画一遍——一轮里工具越多、重复越多，就是“不是 3 块，有很多块”。记住“这个类型已经
    //   画到哪”是内容层的事，跟气泡开几个无关。
    const 已画 = (现场.已画 = 现场.已画 || { thinking: "", text: "" });
    const 旧 = 已画[类] || "";
    if (文 === 旧) return; // 原样重推（final 多来一拍）：一个子也不动
    if (旧 && 旧.startsWith(文)) return; // 比已画还短＝乱序到的旧帧，丢掉；落盘的真条目会兜底
    const 延长 = !!旧 && 文.startsWith(旧);
    const 增量 = 延长 ? 文.slice(旧.length) : 文;
    // ★判据要走在 取段 前面：取段 自己会新建一段，先叫它就把“当前段”换掉了，
    //   再判换段就只会再多建一个空段（实得 4 段而不是 3 段）。
    const 当 = 现场.泡 && 现场.泡._段 && 现场.泡._段.类 === 类 ? 现场.泡._段 : null;
    if (当 && 旧 && !延长) {
      // 不是已画内容的延长＝真换了一段（重新开始想／新一轮）：旧段就地收口，这批字另起一段。
      收口段(当);
      现场.泡._段 = null;
    }
    const 段 = 取段(类);
    if (!段) return;
    // ★只追加新增那几个字，已有节点一个不碰（同 TUI 逐字）。
    if (!段.文) 段.体.textContent = 增量;
    else 段.体.appendChild(document.createTextNode(增量));
    段.文 += 增量;
    段.定型 = false;
    已画[类] = 文;
    if (段.标) 段.标.textContent = 段.类 === "thinking" ? `思考过程 ${文.length} 字符（正在想…）` : "";
    // 用 追新 而不是直接 scrollTop 到底：人不跟手的时候不该被半句话拽走。
    if (现场.滚动) 现场.滚动.追新(1);
    else 现场.台.scrollTop = 现场.台.scrollHeight;
    // 生长期间不排跳转轨：气泡在长、档高一直在变，此刻算出的点位置下一帧就作废，
    // 而 画跳转轨 要读整屏几何 → 逼浏览器同步重排整个时间线，越生长越闪。
  }

  // 收口段 给这一段做一次完整 Markdown 排版（幂等：已收口的不重排）。
  function 收口段(段) {
    if (!段 || 段.定型) return;
    const 文 = 段.文 || 段.体.textContent || "";
    if (typeof window.渲染Markdown === "function") {
      try {
        window.渲染Markdown(段.体, 文);
      } catch (错) {
        段.体.textContent = 文; // 兜底：宁可难看，不能把这一段弄没
      }
    } else 段.体.textContent = 文;
    段.定型 = true;
    if (段.标) 段.标.textContent = `思考过程 ${文.length} 字符`;
  }

  // 定型生长 final 到了：只把**这一段**排版收口，**不拆当前段**。
  // ★为什么不拆：pi 一轮里会收尾多次，而插件推的是全量——上一版在这里把 泡._段 置 null，
  //   于是收尾后再来一拍全量就另起一块、把同一段思考整块重铺，屏幕上同一块思考连着三遗。
  //   换块只有两个理由：换类（思考↔正文，在 取段 里处理）或全量不再是延长（在 画生长 里处理）。
  function 定型生长(角) {
    if (!现场 || 现场.作废 || !现场.泡) return;
    const 段 = 现场.泡._段;
    if (!段 || 段.类 !== 段类(角)) return;
    收口段(段);
    排跳转轨(); // 排版变了整份档的高度也会变，轨上的点要重分
  }

  // 走动计时：TUI 那行跑命令时行末「Elapsed」每秒跳一次，这里同一拍。
  // 定时器整块屏只一个，且只碰未收口的实时行（落盘的真行没有 _起，不参与）。
  function 排走动计时() {
    if (!现场 || 现场.走动器) return;
    现场.走动器 = setInterval(() => {
      if (!现场 || 现场.作废) return;
      let 有活 = 0;
      现场.具.forEach((行) => {
        if (行._收口 || !行._起) return;
        有活 += 1;
        画工具行内容(行);
      });
      if (!有活) {
        clearInterval(现场.走动器);
        现场.走动器 = null;
      }
    }, 1000);
  }

  function 撤生长() {
    if (!现场) return;
    (现场.实时们 || []).forEach(摘实时);
    现场.实时们 = [];
    现场.泡 = null;
    // 真条目落盘、实时块撤掉 → 内容层的记忆一起清：下一轮从零算，不拿着上一轮的全量去比。
    现场.已画 = { thinking: "", text: "" };
    (现场.具 ? [...现场.具.keys()] : []).forEach((号) => 现场.具.delete(号));
  }

  // ── 实时工具行（事件流 kind=tool）─────────────────────────
  // 形状与落盘后那一行共用同一个 画工具行，区别只在“谁贴上去的”。
  // 帧：{state:start|update|end, toolCallId, toolName, args, output, isError, durationMs, elapsedMs}
  function 上工具帧(事) {
    if (!现场 || 现场.作废) return;
    let 录;
    try {
      录 = JSON.parse(事.tool);
    } catch (错) {
      return; // 半截 JSON：这一帧丢了就了，下一帧照样来
    }
    if (!录 || !录.toolCallId) return;
    const 号 = String(录.toolCallId);
    // 工具行一律开在气泡之后：TUI 就是「那块思考/说话的气泡 → 紧接一行工具」。
    // 所以工具一到位就把当前气泡封掉，下一批字会另起一块，不会回灌到工具行上面。
    现场.泡 = null;
    let 行 = 现场.具.get(号);
    if (!行) {
      行 = 画工具行(String(录.toolName || "工具"), 号, typeof 录.args === "string" ? 录.args : "");
      现场.具.set(号, 行);
      插实时(行);
    }
    // 走动计时的起点。★插件把“那条工具到它自己发这帧时已经跑了多久”（elapsedMs，跟 pi 界面那行
    // Elapsed 同一个口径：都从 tool_execution_start 起表）随每帧带上来，这里用它反推起点：
    //   一是页面刷新后旧帧不回放，拿自己的 Date.now() 起表会把已经跑了 4 分钟的命令从 0 数起；
    //   二是传输与 120 毫秒节流那点偏差每帧都被抹平一次，不会累积。
    // 只有插件没给数（老插件、或 update 比 start 先到）才退回“收到第一帧那刻”自己起表。
    if (typeof 录.elapsedMs === "number" && isFinite(录.elapsedMs)) 行._起 = Date.now() - 录.elapsedMs;
    else if (!行._起) 行._起 = Date.now();
    if (typeof 录.args === "string" && 录.args) {
      const 象 = 解参数(录.args);
      if (象) 行._象 = 象;
    }
    if (录.toolName) 行.dataset.具 = String(录.toolName);
    if (录.output != null) 行._出文 = String(录.output);
    if (录.state === "end") {
      行._错 = 录.isError === true;
      // 收口的终值：pi 量的 durationMs 优先（它随会话档落盘、重载后还在）；那一档 pi 是“没真 execute”
      // 就不给数（参数没校验过／被拒／消息截断），拿插件自算的 elapsedMs 兜底，不让这一行没时间。
      行._毫秒 =
        录.durationMs != null ? Number(录.durationMs) : 录.elapsedMs != null ? Number(录.elapsedMs) : undefined;
      行._收口 = true;
    }
    画工具行内容(行);
    if (录.state !== "end") 排走动计时();
    if (现场.滚动) 现场.滚动.追新(1);
    else 现场.台.scrollTop = 现场.台.scrollHeight;
  }

  // 摘实时工具行 落盘的真行到位后把同调用号那条实时行摘掉：一件事屏幕上只能有一行。
  function 摘实时工具行(号) {
    if (!号 || !现场 || !现场.具) return;
    const 行 = 现场.具.get(号);
    if (!行尚存(行)) return;
    现场.具.delete(号);
    摘实时(行);
  }

  function 行尚存(行) {
    return !!行 && !!行.parentNode;
  }

  // ── 跳转轨（右边那条 18px 窄条：一句我说的话＝一个点）───────────────────
  // #跳转轨 与 .跳点／跳闪 都是本项目现成的东西（app.css 里写着「滚屏右边单独一列，每句我说过的
  // 话一个点」），但合并会话屏与存档屏之后没人往它里塞点了，那条轨一直空着。
  // 老板 2026-12-01 要的正是它：「在中间栏的右边小窄条中显示我发言的点，方便我选择我发言的位置」。
  // ★不自己盖在浏览器滚动条上：app.css 那儿已写明实测——浮层压在原生滚动条上时点击到不了 DOM，
  //   点上写什么都不管用，所以当年才改成老实占位 18px。别再退回浮层。
  // ★点的纵坐标按「这句在整份档里的比例」算，跟当前滚到哪无关，所以滚动本身不用重画；
  //   只有条目增减、折叠展开、栏宽变了（换行高度跟着变）才重排一次，而且做节流。
  let 轨定时器 = null;

  function 画跳转轨() {
    if (!现场 || 现场.作废) return;
    const 台 = 现场.台;
    const 轨 = document.getElementById("跳转轨");
    if (!轨) return;
    轨.replaceChildren();
    const 总高 = 台.scrollHeight;
    // 没起滚动条时全文都看得见，轨上没必要点
    if (总高 <= 台.clientHeight + 8) return;
    const 轨高 = 轨.clientHeight || 台.clientHeight;
    const 台顶 = 台.getBoundingClientRect().top;
    台.querySelectorAll(".fw-气.我").forEach((节点) => {
      const 体 = 节点.querySelector(".fw-体");
      const 话 = 体 ? String(体.textContent || "").trim() : "";
      const 距 = 节点.getBoundingClientRect().top - 台顶 + 台.scrollTop; // 这句在整份档里的绝对位置
      const 点 = document.createElement("div");
      点.className = "跳点";
      // 夹在轨内：档再长也不许把点画到轨外面去
      点.style.top = Math.max(0, Math.min(轨高 - 7, Math.round((距 / 总高) * 轨高))) + "px";
      点.title = (话 ? 话 : "我说的话").slice(0, 46); // 悬停先看清是哪句，不用点下去猜
      点.addEventListener("click", () => {
        // ★先把跟手写成 0，再滚。scrollTo({behavior:"smooth"}) 是异步的：动画途中跟手还是 1，
        //   下一拍 刷一次/追新 一看还在跟手就把人拽回底部——老板 2026-12-03 说的“点发言点看历史
        //   总被拉回来”正是这一条。等 scroll 事件反推也来不及：rAF 合并的 贴到底 会同帧抢跑。
        if (现场.滚动) 现场.滚动.停跟随();
        台.scrollTo({ top: Math.max(0, 距 - 12), behavior: "smooth" });
        // 目标闪一下（app.css 的 .跳到 + 跳闪）：长会话里不闪一下，人不知道到底跳到哪儿了。
        // 先摘后挂并强制一次重排，连点同一个点才会重播动画。
        节点.classList.remove("跳到");
        void 节点.offsetWidth;
        节点.classList.add("跳到");
        setTimeout(() => 节点.classList.remove("跳到"), 1400);
      });
      轨.appendChild(点);
    });
  }

  // 排跳转轨 节流重排：折叠、生长气泡长个、拖分隔条会连着碰很多次，240ms 合一次够了
  function 排跳转轨() {
    if (轨定时器) return;
    轨定时器 = setTimeout(() => {
      轨定时器 = null;
      画跳转轨();
    }, 240);
  }

  // 栏宽拖一分、窗口大一分，每行高度就变、点的位置也得跟着重算。
  // 拖分隔条不会发 resize，所以用 ResizeObserver 盯 时间线 自己。
  let 轨观察器 = null;
  if (typeof ResizeObserver === "function") {
    轨观察器 = new ResizeObserver(() => 排跳转轨());
  }
  // 折叠/展开（details）改了高度：捕获阶段抓 时间线 里任何一下点击
  document.addEventListener(
    "click",
    (事) => {
      const 目 = 事 && 事.target;
      if (目 && 目.closest && 目.closest("#时间线")) 排跳转轨();
    },
    true
  );
  window.addEventListener("resize", 排跳转轨);

  // 接流 订这条会话的逐字推送。断了不喊：1.2 秒的轮询是兵家必争的兜底，最坏只是退回
  // 「一条一条出现」，不会丢内容；喊多了反而让人以为坏了。
  function 接流(号) {
    if (!现场 || typeof window.EventSource !== "function") return;
    // 重建前先拆旧的：否则一条会话上会挂两三个 EventSource，同一帧画好几遍。
    if (现场.流) {
      try {
        现场.流.close();
      } catch (错) {}
      现场.流 = null;
    }
    if (现场.重连刻) {
      clearTimeout(现场.重连刻);
      现场.重连刻 = null;
    }
    // ★续传序号：手动重建（下面那 4 秒退避重连）必须带上「我最后看到的 seq」，否则服务端把环形
    //   缓冲里最多 512 条旧帧整段回放，上一轮早就归档的字又从生长气泡里冒出来一遍。
    //   浏览器自己自动重连走 Last-Event-ID 头（服务端 处理事件流 也认它），这条 URL 只管手动那一路。
    const 流 = new EventSource(`/事件流?会话ID=${号}&after=${现场.最后序号 || 0}`);
    现场.流 = 流;
    // 记序 记下已看到的最远序号，供重建时续传（服务端按它只补断口之后的，不重放旧帧）。
    const 记序 = (事) => {
      if (!现场) return; // 切会话后 现场 可能已经收掉，回调迟一拍不该抛错
      const 序 = Number(事 && 事.seq) || 0;
      if (序 > 现场.最后序号) 现场.最后序号 = 序;
    };
    流.addEventListener("growth", (帧) => {
      let 事;
      try {
        事 = JSON.parse(帧.data);
      } catch (错) {
        return;
      }
      记序(事);
      if (事 && 事.text) 画生长(事.text, 事.role);
    });
    // final 不立刻撤气泡：pi 是写完才落盘，这条 final 到浏览器时文件里可能还没有那条，
    // 撤早了中间会空一拍。改成把气泡定住，等 刷一次 把真条目搬进来再撑掉。
    流.addEventListener("final", (帧) => {
      let 事 = null;
      try {
        事 = JSON.parse(帧.data);
      } catch (错) {}
      记序(事);
      if (事 && 事.text) 画生长(事.text, 事.role);
      定型生长(事 && 事.role); // 那一段写完：只给那一段排一次版，然候封段（下一段另起 div）
      if (现场) 现场.等归档 = true; // 交给 刷一次：真条目到位那一刻才撑掉实时块
      刷一次();
    });
    // 服务端明说中间掉了一段：不解释也不猜，直接拉一回把已完成的补上。
    流.addEventListener("lost", () => 刷一次());
    // 工具调用那一行：start 就开一行（底色挂着"在跑"），update 刷输出，end 收口。
    // 落盘的真条目一到，同调用号那条实时行当场摘掉（画助手／并工具结果 里叫 摘实时工具行）。
    流.addEventListener("tool", (帧) => {
      let 事;
      try {
        事 = JSON.parse(帧.data);
      } catch (错) {
        return;
      }
      记序(事);
      if (事 && 事.tool) 上工具帧(事);
    });
    流.onerror = () => {
      /* 连接还在重试就交给浏览器（readyState 0/1），下面只管它彻底死掉的情形 */
      if (流.readyState !== 2) return;
      // ★服务端返回非 200（比如 500）时，浏览器把 EventSource 直接置 CLOSED，**永不重连**：
      //   表现就是服务端重启过一次，页面从此再也不出逐字，非得手动刷新不可
      //   （2026-11-24 实测：23:01:29 一次 500 之后，23:05 换了新 exe 也没一条 /事件流 上来）。
      //   所以这里自己重建，退避 4 秒；切会话或作废了就不重建（停刷新 会再把定时器扫干净）。
      try {
        流.close();
      } catch (错) {}
      if (现场 && 现场.会话ID === 号 && !现场.作废) {
        现场.重连刻 = setTimeout(() => {
          if (!现场 || 现场.作废) return;
          现场.重连刻 = null;
          if (现场.会话ID === 号) 接流(号); // 这块屏还在看这条会话就续上逐字流（合并后没有「模式」可判）
        }, 4000);
      }
    };
  }

  // 重开实时会话 给顶栏那颗「连接」钮用（老板 2026-12-02）：把当前这条会话整屏重开一遍，
  // 清掉旧缓存重拉，服务端刚起来时这块屏跟着活过来，不必等下一拍。
  function 重开实时会话() {
    if (!现场) return;
    const 号 = 模式.会话;
    if (号 <= 0) return;
    const 名 = (现场 && 现场.会话名) || "";
    停刷新();
    void 开实时会话(号, 名); // 内部先 停刷新 再重建：见过集清空、轮询与推流重新挂上
  }

  // 刷一次 只补新增的条目：整屏重画会把人的滚动位置踢回底部，正看着的话会被打断。
  // document.hidden 那一跳直接跳：标签挂在后台没必要每 1.2 秒扫一次盘，切回前台最多等一跳就补上。
  async function 刷一次() {
    if (!现场 || 现场.作废 || 在拉 || document.hidden) return;
    在拉 = true;
    try {
      const 结 = await 拉一回(现场.会话ID, 刷新条数);
      if (!现场 || 现场.作废) return;
      const 台 = 现场.台; // 兵家必争：下面的兑底分支要用它，删不得
      let 新增 = 0;
      let 归档了Pi的话 = false;
      (结.条目 || []).forEach((条) => {
        if (!摆(条)) return;
        新增 += 1;
        if (条.角色 !== "user") 归档了Pi的话 = true;
      });
      // ★生成中途不能一看到 Pi 的新条目就撑气泡：一轮回复会落好几条 assistant 条目
      //   （thinking、toolCall、text 各一条），中途撑掉会让正在长的那句反复消失。
      //   只有 final 之后（等归档=true）真等到 Pi 条目落盘，才撑。
      if (归档了Pi的话 && 现场.等归档) {
        现场.等归档 = false;
        撤生长();
      }
      // 跟手就贴底；不跟手就只把提示条数字加上去，位置纹丝不动（对齐 pi updateLayout 的语义）。
      if (现场.滚动) 现场.滚动.追新(新增);
      else if (新增) 台.scrollTop = 台.scrollHeight; // scroll.js 没加载时的兵家必争：至少别把内容丢了
      if (新增) 排跳转轨(); // 新话进来了，轨上就多一个点
    } catch (错) {
      if (现场 && !现场.作废) 说(`刷新失败（保留上次内容，最后一次 ${new Date().toLocaleTimeString("zh-CN", { hour12: false })}）：${错}`, true, "刷新失败");
    } finally {
      在拉 = false;
    }
  }

  // 开实时会话 把这条会话对象的实时内容画进中间滚动区。
  // 同一个会话重复点不重开：左键还兼着「选为发送目标」，人会反复点同一行，
  // 每次整屏重画会把滚动位置与已见集抹掉，看起来像闪一下。
  async function 开实时会话(会话ID, 会话名) {
    const 台 = 取("时间线");
    if (!台) return;
    const 号 = Number(会话ID) || 0;
    if (号 <= 0) return;
    if (现场 && !现场.作废 && 现场.会话ID === 号 && 台.isSameNode(现场.台)) {
      刷一次(); // 已经在看这条：只补新增，不闪屏
      return;
    }
    装样式();
    停刷新();
    模式.会话 = 号; // 这块屏现在画的是这条会话（合并后只剩这一个变量，没有「模式」牌了）

    台.replaceChildren();
    台.dataset.见过 = ""; // 实时条目与发言是两套号，别拿发言的已见集去挡
    const 底 = document.createElement("div");
    台.appendChild(底);
    // 滚动跟随必须在 台 定下来之后、画条目之前挂上：提示条是往宿主里插的，晚挂会闪一下。
    // 只这一份 滚动跟随（语义全在 scroll.js）：chatbox.js 那份已随「聊天视图」一起合进来，不再存在。
    const 滚动 = typeof window.滚动跟随 === "function" ? window.滚动跟随(台) : null;
    现场 = { 会话ID: 号, 会话名: 会话名 || "", 台: 台, 底: 底, 见过: new Set(), 徽标: new Map(), 工具: new Map(), 具: new Map(), 状态块: new Map(), 实时们: [], 走动器: null, 已画: { thinking: "", text: "" }, 刷新器: null, 作废: false, 滚动: 滚动, 流: null, 泡: null, 重连刻: null, 等归档: false, 最后序号: 0 };

    说(`正在读会话#${号} ${现场.会话名} 的实时会话内容…`, false, "抬头");
    let 结;
    try {
      结 = await 拉一回(号, 首次条数);
    } catch (错) {
      if (现场 && 现场.会话ID === 号 && !现场.作废) 说("问服务端要实时内容失败：" + 错, true);
      return;
    }
    if (!现场 || 现场.会话ID !== 号 || 现场.作废) return; // 读这期间人已经切走了

    // 抬头把「读的是哪一份、多大、读到哪为止」写清：读的是 pi 报的真档，还是那份 0 字节的占位档，
    // 是这件功能最容易让人误判的地方，不能藏。
    台.replaceChildren();
    台.appendChild(底);
    现场.见过.clear();
    // ★抬头里那堆“读的是哪一份、多大、cwd”只在**真读到内容**时才摆（老板 2026-11-30：
    //   刚进来的进程没有会话文件（无名称）就没聊过的内容，屏幕应该是干净的）。
    //   没内容时空报来源/档路径/大小只会糊一屏技术细节，只留一句短句。
    //   完整来历（钉存档那一步还在做、为什么是 0 字节）在运行日志里，不占屏幕。
    const 目s0 = 结.条目 || [];
    const 有内容 = 目s0.length > 0;
    const 抬头 = [
      `只读 · 会话#${号} ${现场.会话名} · 实时会话内容`,
      有内容 ? (结.来源 || "") : "",
      有内容 ? (结.文件 || "") : "",
      有内容 && 结.大小 != null ? `${结.大小} 字节 · 改动于 ${结.改动时间 || "?"}` : "",
      有内容 && 结.档内工作目录 ? `档内记的 cwd：${结.档内工作目录}` : "",
      有内容 ? (结.上报会话名 ? `pi 报的会话名：${结.上报会话名}` : "") : (结.原因 || ""),
    ]
      .filter(Boolean)
      .join("\n");
    说(抬头);
    // 同样的口径：没读到内容就别把“实际档还没落盘”“报的哪个目录”这些过场话顶在屏幕上。
    if (有内容 && 结.实时状态) 说(结.实时状态 + (结.实时提示 ? "\n" + 结.实时提示 : ""), true);
    if (有内容 && 结.提示) 说(结.提示, true);

    const 目s = 结.条目 || [];
    // ★没内容就什么都不摆（老板 2026-11-30：没有内容就没有内容，不提示）。
    //   真出错（未登录、会话号不对）另有 结.原因 顶着，不会让人以为坏了没反应。
    if (目s.length > 0) {
      说(`——— 会话#${号} 共 ${目s.length} 条（对话 ${结.对话数 || 0} 条），每 ${刷新毫秒 / 1000} 秒自动补新增；往上翻就是这份会话文件本身，新内容一直在底下涨 ———`, false, "统计");
      目s.forEach(摆);
    }
    // 开屏默认在实时尾部：跟手写 1（开关的含义见 scroll.js：0＝在读历史，1＝跟实时）。
    // 走 起跟随 而不是裸写 scrollTop，才能把提示条与提示计数一并归零。
    if (滚动) 滚动.起跟随();
    else 台.scrollTop = 台.scrollHeight;
    画跳转轨(); // 整屏画完再钉点：位置按最终高度算，早算会偏
    // 钉点与徽标都可能把内容再顶下去一点 → 跟手的话补一次底。★这一步必须在 接流 之前：
    // 老板 2026-12-14 定的两个过程就是「先把历史装完拉到最底，再开始摆动态内容」，顺序倒了就成了
    // “等动态内容来才把历史拽到底”——没人说话时那一屏就永远停在中间。
    if (滚动) 滚动.追新(0);
    if (轨观察器 && !现场.已观察) {
      轨观察器.observe(台);
      现场.已观察 = true;
    }
    现场.刷新器 = setInterval(刷一次, 刷新毫秒);
    接流(号); // 逐字推流；接不上也不碍事，上面那个轮询照样兜底
  }

  // 注册两个名字：左键选中会话行走 开实时会话（老板定版）；window.开存档查看 是旧名字兼容（
  // 右键菜单那项已于 2026-11-30 按老板令删掉，现在只剩左键一个入口）。
  // 同一个视图：存档就是这份会话档，实时与快照没必要做成两套渲染。
  window.开实时会话 = 开实时会话;
  window.开存档查看 = 开实时会话;
  window.重开实时会话 = 重开实时会话; // 顶栏那颗「连接」钮靠这个名字叫它（app.js 刷新全部）
})();
