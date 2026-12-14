// markdown.js —— 把 Pi 正文里的 markdown 画成真的结构，别让 ** 和 | 在网页上裸奔。
//
// 为什么要这个文件：Pi 在 pi TUI 里说的话是 markdown，标题、粗体、表格、代码块在 TUI 里
// 都成形状。网页原先一处都没渲染 —— chatbox.js 的 画() 与 archive.js 的 画一条() 一律
// textContent，于是同一段话在两边长两个样：表格散成一堆竖线、粗体露出光秃秃的 **、
// 代码块顶到左边跟人话混成一坨。这个文件就是把网页那侧的形状补回来。
//
// ★安全底线一个字不松（沿用 chatbox.js:167 那条决策）：全程 createElement + textContent，
//   绝不 innerHTML / insertAdjacentHTML / outerHTML。库里的发言、Pi 的正文、工具输出里
//   冒出的 <script>、<img onerror=...> 在这里只会被塞成文本节点，画不出可执行的东西。
//   链接走协议白名单：只认 http / https / mailto，javascript: 与 data: 一律不做成 <a>，
//   原样当文本回显 —— 宁可少一个链接，不能多一个可点就跳转的口子。
//
// ★只渲染 assistant（Pi 说的话）。人在网页上打的字原样回显：pi TUI 就是这个分工，
//   用户输入不回显成格式，人随手打的一句「| a | b |」不该被猜成表格。
//   工具结果（toolResult 片段）同样保持等宽纯文本 —— TUI 里它也是原样摆的。
//
// ★文件名必须 ASCII：中文名进 URL 要百分号编码，embed 里匹配不上（实测 404，
//   同一句话在 chatbox.js 的 script 标签旁也写着）。
(() => {
  const 样式标识 = "md-样式";

  // 配色跟 pi 的导出样式对齐（PI 源码 packages/coding-agent/src/core/export-html/template.css
  // 的 .markdown-content 那一组）：标题不放大只换色（pi 里 h1~h6 全是一个字号）、行内码灰底紫字、
  // 代码块透底带边、引用斜体、表边跟 --mdCodeBlockBorder。字号全部改用 app.css 里的 --行高，
  // 所以正文与代码块之间的空白跟 pi 的 18px 拍子一致。
  const 样 = `
.md-h{color:var(--mdHeading);margin:var(--行高) 0 0;line-height:1.4;font-weight:700;font-size:1em}
.md-h6{color:var(--muted)}
.md-p{margin:0}
.md-p+.md-p{margin-top:var(--行高)}
.md-码{font-family:inherit;background:transparent;border:1px solid var(--mdCodeBlockBorder);
  border-radius:4px;padding:calc(var(--行高) / 2) 10px;margin:var(--行高) 0;color:var(--text);
  line-height:var(--行高);white-space:pre-wrap;word-break:break-word;overflow-x:auto}
.md-码.未闭合{border-left:3px solid var(--warning)}
.md-内{font-family:inherit;background:rgba(128,128,128,.2);color:var(--mdCode);
  border-radius:3px;padding:0 4px}
.md-表{border-collapse:collapse;margin:calc(var(--行高) / 2) 0;font-size:1em;max-width:100%}
.md-表 th,.md-表 td{border:1px solid var(--mdCodeBlockBorder);padding:6px 10px;text-align:left;
  white-space:normal;word-break:break-word;vertical-align:top}
.md-表 th{background:rgba(128,128,128,.1);font-weight:700}
.md-引{margin:var(--行高) 0;padding:1px 0 1px var(--行高);border-left:3px solid var(--mdQuoteBorder);
  color:var(--mdQuote);font-style:italic}
.md-列{margin:var(--行高) 0;padding-left:calc(var(--行高) * 2)}
.md-列>li{margin:0}
.md-列>li::marker{color:var(--mdListBullet)}
.md-尺{border:0;border-top:1px solid var(--mdHr);margin:var(--行高) 0}
.md-链{color:var(--mdLink);text-decoration:underline}
.md-总结链{color:var(--mdLink);border-bottom:1px dashed var(--mdLink);cursor:pointer}
.md-总结链:hover{border-bottom-style:solid}
@media (pointer:coarse),(hover:none){.md-总结链{padding:2px 5px}}
.md-删{opacity:.72;text-decoration:line-through}
.md-址{color:var(--mdLinkUrl);font-size:11px;word-break:break-all}
.md-图{display:block;max-width:min(100%,520px);max-height:340px;margin:calc(var(--行高) / 2) 0;
  border:1px solid var(--mdCodeBlockBorder);border-radius:4px;cursor:zoom-in;background:var(--页面底);
  object-fit:cover}
.md-图.坯{border-style:dashed;border-color:var(--warning);min-width:180px;min-height:26px}
.md-说{color:var(--dim);font-size:11px;margin:0 0 4px}`;

  function 装样式() {
    if (document.getElementById(样式标识)) return;
    const s = document.createElement("style");
    s.id = 样式标识;
    s.textContent = 样;
    document.head.appendChild(s);
  }

  const 建 = (名, 类, 文) => {
    const 片 = document.createElement(名);
    if (类) 片.className = 类;
    if (文 !== undefined) 片.textContent = 文; // ★只走 textContent，这是全文件的唯一注入口
    return 片;
  };

  // ── 行内 ────────────────────────────────────────────────────────────────
  // 捕获组顺序＝下面 添行内 里认的顺序，改正则必须同步改那里：
  // 1 行内码｜2 ***三标记｜3 **粗｜4 __粗｜5 *斜｜6 ~~删｜7 链接文字｜8 链接地址
  const 行内式 =
    /`([^`\n]+)`|\*\*\*([^*\n]+)\*\*\*|\*\*([^*\n]+)\*\*|__([^_\n]+)__|\*([^*\n]+)\*|~~([^~\n]+)~~|\[([^\]\n]+)\]\(([^)\s]+)\)/g;

  const 安全协议 = (址) => /^(https?:|mailto:)/i.test(String(址 || "").trim());

  // ── 图 ────────────────────────────────────────────────────────────────
  // ★为什么这里要专门认图（老板 2026-11-29：把中间显示图片的功能做全）：附件那条链早就通了，
  // 可 Pi 那侧带出来的图（它读过的截图、它生成的图）到中间就是一行死路径，永远画不出来。
  // 两种写法都认：① 标准 `![alt](址)`；② 裸路径（绝对路径，或 tmp\、attachments\ 开头的相对路径——
  // 未归档的图统一平铺在 <exe>\tmp\<sha256>.<ext>，旧行里残留的 tmp/附件/… 顺带仍认）。
  // 代码块与行内码走不到这里，所以贴源码里的路径不会被误当成图。
  const 图样 = /!\[([^\]\n]*)\]\(([^)\s]+)\)|((?:[A-Za-z]:[\\/]|(?:tmp|attachments)[\\/])[^\s"'`<>|，。；：、！？（）\[\]]*?\.(?:png|jpe?g|gif|webp|bmp))|〔附件(\d{1,6})〕/gi;

  // 图址安全 只放三种源：我们自己的读盘口、库存缩略图、http(s) 外链。
  // data: 也拒—一内联就是几百 KB 进 DOM，而且别人可以拿它伪装成任何图；相对路径一律不让拼。
  const 图址安全 = (址) => {
    const 串 = String(址 || "").trim();
    return /^\/盘图\?径=/i.test(串) || /^\/附件\/\d+$/i.test(串) || /^https?:\/\//i.test(串);
  };

  function 添图(父, 说明, 地址) {
    const 址 = String(地址 || "").trim();
    if (!图址安全(址)) {
      // 白名单外：原样回显，不做 <img>、也不悄悄吞掉（吞了人就看不出这里本来有个地址）。
      父.appendChild(document.createTextNode(`![${说明}](${址})`));
      return;
    }
    const 图 = document.createElement("img");
    图.className = "md-图";
    图.src = 址;
    图.alt = 说明 || "图片";
    图.title = (说明 ? 说明 + "\n" : "") + "双击放大";
    图.loading = "lazy";
    // 预览尺寸跟时间线上的附件图同一套规则（长边 240、比例夹 [0.25,4]、长图取顶部），
    // 尺寸算法只在 attach.js 一份；取不到就当没这功能，原样按 CSS 摆。
    if (typeof window.图片套预览尺寸 === "function") window.图片套预览尺寸(图);
    图.addEventListener("dblclick", () => {
      // 灯箱的唯一出口在 attach.js，不在这里另摆一套放大
      if (typeof window.开图片灯箱 === "function") window.开图片灯箱(址, 说明 || "图片");
    });
    图.addEventListener("error", () => {
      图.className = "md-图 坯";
      图.title = "图读不出来（不在运行根内、不是图片、或那份已被 --清附件 收走）：" + 址;
    });
    父.appendChild(图);
    if (说明) 父.appendChild(建("div", "md-说", 说明));
  }

  // 图化裸路径 → 统一换成 /盘图?径=…（服务端还要再过一遗边界）。
  // encodeURIComponent 会把空格、括号、中文全编掉，所以拼出来的址不会带空白，图样 下一轮能干净地认它。
  const 盘图址 = (径) => "/盘图?径=" + encodeURIComponent(String(径).trim());
  const 图名 = (径) => String(径).split(/[\\/]/).pop();

  // 总结链式 认「[显示文字](总结:123)」——总结之间互指的那颗文字按钮（老板 2026-12-07 定）。
  // ★绑的是 发言记录.ID（老板：ID 不变，链接就不会失效），不是标题——标题会改，改了就断。
  // ★为什么不在 行内式 里加一个分支：那个正则的捕获组编号跟 添行内文 里的 匹[N] 一对一写死（见上面那条注释），
  //   加一支要把后面全重排；而地址长什么样是 添链接 自己就能判的事，正则一个字都不用动。
  const 总结链式 = /^总结:(\d{1,9})$/;

  function 添链接(父, 文字, 地址) {
    const 总 = 总结链式.exec(String(地址 || "").trim());
    if (总) {
      // 不建 <a>：一是 安全协议 那道白名单只放 https|mailto，站内的东西不该去挤它（实测会被挡成一片字面文本）；
      // 二是下面那句 链.target="_blank" 会把「点开另一份总结」甩到新标签页，阅读整份就散了。
      // 它本质是个动作而不是一个地址 → 只摆个带号的数据口子，点开交给 summary.js（它认 data-总结，全程 POST，地址栏不动）。
      const 钮 = 建("span", "md-总结链", 文字 || ("总结 #" + 总[1]));
      钮.setAttribute("data-总结", 总[1]);
      钮.title = "点开这份总结（发言记录 #" + 总[1] + "）";
      父.appendChild(钮);
      return;
    }
    if (!安全协议(地址)) {
      // 白名单外：整段原样回显。不做 <a>，也不悄悄丢掉——丢了人就看不出这里本来有个地址。
      父.appendChild(document.createTextNode(`[${文字}](${地址})`));
      return;
    }
    const 链 = 建("a", "md-链", 文字);
    链.href = String(地址).trim();
    链.target = "_blank";
    链.rel = "noopener noreferrer"; // 别让开出去的页面拿到 window.opener
    链.title = 链.href;
    父.appendChild(链);
    父.appendChild(建("span", "md-址", " " + 链.href)); // TUI 里链接也是文字后面带地址
  }

  // 附件行式 认服务端给 Pi 正文补的那一句：「【图片】原名 〔附件号〕 [磁盘绝对路径]」（附件图 补的）。
  // ★老板 2026-12-02：显示区显示附件的预览图，不是用文件表达。中间栏那条 user 气泡的正文是从会话档
  // 回放出来的，档里带的正是这句——照原样画就是「【图片】截图-101512.png  D:\…\ab12….png」一行文件字。
  // 所以整段吞掉、只画一张预览图：原名与路径是给 Pi 看的，人要细看内容点图开灯箱。
  const 附件行式 = /【图片】[^\n]*?〔附件(\d{1,6})〕(?:[ \t]+\S+)?/g;

  // 添行内 先剥附件行（画成预览图），剩下的交给 添图段。
  function 添行内(父, 文) {
    const 串 = String(文 === null || 文 === undefined ? "" : 文);
    let 从 = 0;
    let 匹;
    附件行式.lastIndex = 0;
    while ((匹 = 附件行式.exec(串)) !== null) {
      if (匹[0].length === 0) { 附件行式.lastIndex += 1; continue; }
      // 反引号里那句是源码（人就是在给你看这行字），不吞：反引号奇偶判法与 添图段 同一套。
      if (((串.slice(0, 匹.index).match(/`/g) || []).length % 2) === 1) continue;
      if (匹.index > 从) 添图段(父, 串.slice(从, 匹.index));
      添图(父, "附件" + 匹[1], "/附件/" + 匹[1]); // 走库存口取字节，不碰盘上路径
      从 = 匹.index + 匹[0].length;
    }
    if (从 < 串.length) 添图段(父, 串.slice(从));
  }

  // 添图段 把图切出来自己画，剩下的丢回 添行内文。
  // ★为什么不直接往 行内式 里加一个分支：那个正则的捕获组编号跟 添行内文 里的 匹[N] 是一对一写死的
  //   （文件里就有一条注释警告过这件事），加两组要把后面八个分支的编号全改一遗——在这里切，一个都不动。
  function 添图段(父, 文) {
    const 串 = String(文 === null || 文 === undefined ? "" : 文);
    let 从 = 0;
    let 匹;
    图样.lastIndex = 0;
    while ((匹 = 图样.exec(串)) !== null) {
      if (匹[0].length === 0) { 图样.lastIndex += 1; continue; }
      if (匹.index > 从) 添行内文(父, 串.slice(从, 匹.index));
      // 行内码里那条路径是**源码**（人就是在给你看路径），不是图：拿左侧反引号的奇偶判一下，奇数就是正泡在码里。
      // 代码块 更简单：画代码块 根本不走进来，所以那里天然不会被图化。
      if (((串.slice(0, 匹.index).match(/`/g) || []).length % 2) === 1) continue;
      if (匹[2] !== undefined) 添图(父, 匹[1], 匹[2]);
      else if (匹[4] !== undefined) 添图(父, "附件" + 匹[4], "/附件/" + 匹[4]); // 服务端给的引用：走库存口，不碰路径
      else 添图(父, 图名(匹[3]), 盘图址(匹[3])); // 裸路径：alt 用文件名，地址自己拼
      从 = 匹.index + 匹[0].length;
    }
    if (从 < 串.length) 添行内文(父, 串.slice(从));
  }

  function 添行内文(父, 文) {
    const 串 = String(文 === null || 文 === undefined ? "" : 文);
    let 从 = 0;
    let 匹;
    行内式.lastIndex = 0;
    while ((匹 = 行内式.exec(串)) !== null) {
      if (匹[0].length === 0) {
        行内式.lastIndex += 1; // 防空转（当前正则不会空匹配，留着防改正则时把自己绕死）
        continue;
      }
      if (匹.index > 从) 父.appendChild(document.createTextNode(串.slice(从, 匹.index)));
      if (匹[1] !== undefined) {
        父.appendChild(建("code", "md-内", 匹[1]));
      } else if (匹[2] !== undefined) {
        const 强 = 建("strong", "md-粗");
        强.appendChild(建("em", "", 匹[2]));
        父.appendChild(强);
      } else if (匹[3] !== undefined) {
        父.appendChild(建("strong", "md-粗", 匹[3]));
      } else if (匹[4] !== undefined) {
        父.appendChild(建("strong", "md-粗", 匹[4]));
      } else if (匹[5] !== undefined) {
        父.appendChild(建("em", "", 匹[5]));
      } else if (匹[6] !== undefined) {
        父.appendChild(建("del", "md-删", 匹[6]));
      } else if (匹[7] !== undefined) {
        添链接(父, 匹[7], 匹[8] === undefined ? "" : 匹[8]);
      }
      从 = 匹.index + 匹[0].length;
    }
    if (从 < 串.length) 父.appendChild(document.createTextNode(串.slice(从)));
  }

  // ── 块级 ────────────────────────────────────────────────────────────────
  const 围栏式 = /^\s*(```+|~~~+)\s*(\S*)\s*$/;
  const 标题式 = /^\s*(#{1,6})\s+(.+?)\s*$/;
  const 尺式 = /^\s*(?:-{3,}|\*{3,}|_{3,})\s*$/;
  const 项目式 = /^\s*[-*+]\s+(.*)$/;
  const 有序式 = /^\s*(\d{1,3})[.)]\s+(.*)$/;
  const 引用式 = /^\s*>\s?(.*)$/;

  // 表格切格：竖线切分，先削掉首尾那根。不支持转义竖线 \| —— 日志里的竖线本来也不是表格。
  const 切格 = (行) => {
    let 串 = 行.trim();
    if (串.startsWith("|")) 串 = 串.slice(1);
    if (串.endsWith("|")) 串 = 串.slice(0, -1);
    return 串.split("|").map((格) => 格.trim());
  };

  const 是分隔行 = (行) => {
    const 串 = 行.trim();
    if (!串.includes("|") || !串.includes("-")) return null;
    const 格列 = 切格(串);
    if (!格列.length) return null;
    const 对齐 = [];
    for (const 格 of 格列) {
      const 匹 = /^:?-+:?$/.exec(格);
      if (!匹) return null;
      对齐.push(格.startsWith(":") && 格.endsWith(":") ? "center" : 格.endsWith(":") ? "right" : "left");
    }
    return 对齐;
  };

  // 只有「本行含竖线 + 下一行是 |---|---| 分隔行 + 列数对得上」才当表格。
  // 这条严判是为了不咬日志：grep 出来的 `| 30| .pi/settings.json | ...` 有竖线但没有分隔行。
  function 表格行数(行列, 起) {
    const 头 = 行列[起];
    if (!头 || !头.includes("|")) return null;
    const 对 = 行列[起 + 1] === undefined ? null : 是分隔行(行列[起 + 1]);
    if (!对) return null;
    const 列数 = 切格(头).length;
    if (列数 < 2 || 对.length !== 列数) return null;
    let i = 起 + 2;
    while (i < 行列.length && 行列[i].trim() !== "" && 行列[i].includes("|")) i += 1;
    return { 对齐: 对, 列数, 尾: i };
  }

  function 画表格(父, 行列, 起, 信) {
    const 表 = 建("table", "md-表");
    const 头行 = 建("tr");
    切格(行列[起]).forEach((格, 序) => {
      const 格元 = 建("th");
      格元.style.textAlign = 信.对齐[序] || "left";
      添行内(格元, 格);
      头行.appendChild(格元);
    });
    const 头 = 建("thead");
    头.appendChild(头行);
    表.appendChild(头);

    const 身 = 建("tbody");
    for (let i = 起 + 2; i < 信.尾; i += 1) {
      const 格列 = 切格(行列[i]);
      const 行元 = 建("tr");
      for (let 序 = 0; 序 < 信.列数; 序 += 1) {
        const 格元 = 建("td");
        格元.style.textAlign = 信.对齐[序] || "left";
        添行内(格元, 格列[序] === undefined ? "" : 格列[序]);
        行元.appendChild(格元);
      }
      身.appendChild(行元);
    }
    表.appendChild(身);
    父.appendChild(表);
  }

  function 画列表(父, 行列, 起, 有序) {
    const 式 = 有序 ? 有序式 : 项目式;
    const 列元 = 建(有序 ? "ol" : "ul", "md-列");
    let i = 起;
    let 序 = 0;
    while (i < 行列.length) {
      const 匹 = 式.exec(行列[i]);
      if (!匹) break;
      序 += 1;
      // ★只有首项那一行的号才能当起始号。原先每行都往 start 上写，「1. 2.」两行下来 start 最停在 2，
      //   浏览器就从 2 开始排，人看到的是「2. 3.」（老板 2026-11-29 截图里就在）。
      if (有序 && 序 === 1) 列元.start = Number(匹[1]); // 中间跳号的续号交给浏览器
      const 项元 = 建("li");
      添行内(项元, 有序 ? 匹[2] : 匹[1]);
      列元.appendChild(项元);
      i += 1;
    }
    父.appendChild(列元);
    return i;
  }

  function 画引用(父, 行列, 起) {
    const 段 = [];
    let i = 起;
    while (i < 行列.length) {
      const 匹 = 引用式.exec(行列[i]);
      if (!匹) break;
      段.push(匹[1]);
      i += 1;
    }
    const 引 = 建("blockquote", "md-引");
    const 文元 = 建("div", "md-p");
    文元.style.whiteSpace = "pre-wrap";
    添行内(文元, 段.join("\n"));
    引.appendChild(文元);
    父.appendChild(引);
    return i;
  }

  function 画代码块(父, 行列, 起, 标记, 语言) {
    const 内 = [];
    let i = 起 + 1;
    let 闭合 = false;
    const 收束 = new RegExp("^\\s*" + 标记 + "+\\s*$");
    while (i < 行列.length) {
      if (收束.test(行列[i])) {
        闭合 = true;
        i += 1;
        break;
      }
      内.push(行列[i]);
      i += 1;
    }
    const 码 = 建("pre", "md-码" + (闭合 ? "" : " 未闭合")); // 没闭合就标个黄边：那是话没截全，别当代码看
    if (语言) 码.title = "语言标记：" + 语言;
    码.appendChild(document.createTextNode(内.join("\n")));
    父.appendChild(码);
    return i;
  }

  // 段落：一路吃到空行或下一个块级开头。段内保留换行（.md-p 用 pre-wrap 的话由 CSS 管，
  // 这里干脆把整段当一个 textContent 塞进去，换行不丢）。
  function 画段落(父, 行列, 起) {
    const 段 = [];
    let i = 起;
    while (i < 行列.length) {
      const 行 = 行列[i];
      if (行.trim() === "") break;
      if (围栏式.test(行) || 标题式.test(行) || 尺式.test(行) || 项目式.test(行) ||
          有序式.test(行) || 引用式.test(行)) break;
      段.push(行);
      i += 1;
    }
    const 文元 = 建("div", "md-p");
    文元.style.whiteSpace = "pre-wrap";
    添行内(文元, 段.join("\n"));
    父.appendChild(文元);
    return i > 起 ? i : 起 + 1; // 兜底推进，绝不让外层 while 原地打转
  }

  // 渲染 的契约是「把整段文本画进这个容器」，不是「往容器后面追加一段」。
  // ★必须开头清场：archive.js 的生长气泡复用同一个容器，每一帧递来的都是「到目前为止的全量文本」。
  //   原先这里只 append 不清场，等于每帧把已经画过一遍的全量又抄一遍，中间栏就长出「逐步变长的
  //   前缀快照」一层压一层，同一句话重复十几遍（2026-11-30 老板两张截图：#72、#73 实时内容重复显示）。
  //   清场后整段重写才真正成立：中间栏每帧只有一份当前进度，永不累积。
  function 渲染(容器, 文本) {
    装样式();
    容器.replaceChildren(); // 整段重写：先拆掉上一帧，再画这一帧
    const 行列 = String(文本 === null || 文本 === undefined ? "" : 文本)
      .replace(/\r\n?/g, "\n")
      .split("\n");
    let i = 0;
    while (i < 行列.length) {
      const 行 = 行列[i];
      if (行.trim() === "") {
        i += 1;
        continue;
      }
      const 围 = 围栏式.exec(行);
      if (围) {
        i = 画代码块(容器, 行列, i, 围[1].slice(0, 3), 围[2]);
        continue;
      }
      const 标 = 标题式.exec(行);
      if (标) {
        const 题 = 建("div", "md-h md-h" + 标[1].length);
        添行内(题, 标[2]);
        容器.appendChild(题);
        i += 1;
        continue;
      }
      if (尺式.test(行)) {
        容器.appendChild(建("hr", "md-尺"));
        i += 1;
        continue;
      }
      if (引用式.test(行)) {
        i = 画引用(容器, 行列, i);
        continue;
      }
      const 信 = 表格行数(行列, i);
      if (信) {
        画表格(容器, 行列, i, 信);
        i = 信.尾;
        continue;
      }
      if (项目式.test(行)) {
        i = 画列表(容器, 行列, i, false);
        continue;
      }
      if (有序式.test(行)) {
        i = 画列表(容器, 行列, i, true);
        continue;
      }
      i = 画段落(容器, 行列, i);
    }
  }

  // 挂 window：与 聊天室模式／回聊天 同一惯例，别处按名取，不另记一份真相。
  window.渲染Markdown = 渲染;
  window.渲染Markdown行内 = (容器, 文本) => {
    装样式();
    添行内(容器, 文本);
  };
})();
