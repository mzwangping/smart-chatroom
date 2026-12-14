// 附件（截图/贴图）—— 剪贴板里的图进发言框、双击看大图。
//
// 为什么单独一个文件：发言框（chatbox.js）管的是「发得出去」，附件这条链管的是
// 「图从哪来、怎么传、怎么摆、怎么放大」。两边的状态机不一样，混进去以后两边都不敢动。
// 依赖 app.js 的全局助手 取()/提示() —— 所以 <script> 必须排在它后面。
//
// 一张图在这儿的四拍：
//   ① 粘贴（Ctrl+V）/ 点「+」选文件 / 拖进发言框 → 先拿本地 blob 立刻摆进 #待发图（不等网络）；
//   ② 同时后台 POST /上传附件 → 拿回 {ID, URL}；传失败这块缩略图变红，点它可以重传；
//   ③ 发送时把 ID 串交给 /发言（chatbox.js 那边调 window.待发附件()），发完清空；
//   ④ 时间线上按发言画 .气泡图排，**双击**任一张开灯箱看原图（单击不开：单击还要留给选中文字）。
//
// 服务端口径（服务端/附件.go）：图先平铺落 <exe>\tmp\<sha256>.<ext>（一层子目录都不加，同一内容盘上天然只有一份），
// 只有这条发言被收为总结才搬进 <exe>\attachments；时间／原名／字节这些参数全在 附件 表里，盘上不必再分档。
// 去留只看有没有发言还挂着它，不看时间：`--清附件` 干跑看清单、`--清附件-落笔` 才真删。
// 所以时间线上的图分两种样子：虚线黄框＝还没收进总结（躺在 tmp）。
(() => {
  const 上限 = 20 * 1024 * 1024; // 与服务端 附件单文件上限 对齐
  const 最多 = 9;                // 与服务端 附件单发言上限 对齐
  // 一张待发图的全部状态。URL 先放本地 blob，上传成功后换成服务端的 /附件/<号>。
  const 待发 = []; // [{键, 文件, 名, 字节, URL, 号, 状态: '传中'|'就绪'|'失败', 说明}]
  let 序号 = 0;

  // 图上的状态颜跟 pi：失败 --error、没归档 --warning；那几块黑半透衬底换成 pi 的页面底，
  // 免得压在 pi 配色的屏上时黑得发蓝。
  const 样 = `
.图传中{opacity:.45}
.图失败{outline:2px solid var(--error);outline-offset:-2px;cursor:retry}
.图未归档{outline:1px dashed var(--warning);outline-offset:-1px}
.图角{position:absolute;left:0;bottom:0;padding:0 4px;font-size:10px;line-height:14px;
  color:var(--warning);background:rgba(33,37,44,.78);border-top-right-radius:5px;pointer-events:none}
.图名{position:absolute;right:0;bottom:0;max-width:70px;padding:0 4px;font-size:10px;line-height:14px;
  color:var(--muted);background:rgba(33,37,44,.78);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;pointer-events:none}
.灯箱题{position:fixed;top:18px;left:20px;max-width:60vw;color:var(--text);font-size:var(--字号);
  background:rgba(33,37,44,.7);padding:4px 10px;border-radius:4px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
/* 底部说明条：报原图尺寸与当前是适应屏幕还是原尺寸。fixed + pointer-events:none：
   图切原尺寸后遮罩在滚屏，这行得钉在屏底别跟着跑，也不能盖住图挡住点击。 */
.灯箱说明{position:fixed;left:0;right:0;bottom:8px;margin:0;text-align:center;pointer-events:none;
  color:var(--次要);font-size:var(--字号);background:rgba(33,37,44,.7);padding:3px 0}
.图没{display:inline-flex;align-items:center;gap:6px;padding:4px 8px;border:1px dashed var(--error);
  border-radius:4px;color:var(--error);font-size:var(--字号);cursor:zoom-in;background:var(--toolErrorBg)}
`;

  function 装样式() {
    if (document.getElementById("fj-样式")) return;
    const s = document.createElement("style");
    s.id = "fj-样式";
    s.textContent = 样;
    document.head.appendChild(s);
  }

  const 报字节 = (数) => 数 >= 1 << 20 ? (数 / (1 << 20)).toFixed(1) + " MB"
    : 数 >= 1 << 10 ? Math.round(数 / 1024) + " KB" : 数 + " 字节";

  // ── 预览框尺寸（照搬 <旧工程目录>\智能 的 singleFit()）─────────────────────
  // 长边 240、宽高比夹到 [0.25,4]、不放大超过原图；极长的竖图取顶部、极宽的横图取左侧——
  // 截图的信息通常就从那一头开始。一张 1080×8000 的长截图，按 CSS 的 max-height 压成一根线
  // 等于没预览，夹住比例再配上裁剪位，至少能看清开头那几行。
  function 预览尺寸(宽, 高) {
    const 原比 = 宽 / 高;
    const 比 = Math.min(4, Math.max(0.25, 原比));
    const 框 = 比 >= 1 ? { 宽: 240, 高: 240 / 比 } : { 宽: 240 * 比, 高: 240 };
    const 缩 = Math.min(1, 宽 / 框.宽, 高 / 框.高);
    return {
      宽: Math.max(1, Math.round(框.宽 * 缩)),
      高: Math.max(1, Math.round(框.高 * 缩)),
      位: 原比 < 0.25 ? "center top" : 原比 > 4 ? "left center" : "center",
    };
  }

  // 尺寸只能在 load 之后补：服务端不存宽高，为了摆一块缩略图去后端塞一次解码不值得，
  // 浏览器反正要解码。设的是内联 style，CSS 那边只留边框与圆角。
  function 套预览尺寸(图) {
    图.addEventListener("load", () => {
      const 原 = 图.naturalWidth, 始 = 图.naturalHeight;
      if (!原 || !始) return;
      const 尺 = 预览尺寸(原, 始);
      图.style.width = 尺.宽 + "px";
      图.style.height = 尺.高 + "px";
      图.style.objectPosition = 尺.位;
    });
  }

  // ── 灯箱：双击缩略图开，Esc / 点图外 / × 都关 ────────────────────────────
  // 挂到 body 上：发言框与气泡都在带 overflow 的滚动容器里，固定层做成它们的子节点
  // 会被祖先的 overflow/transform 圈住（盖不满屏、还被裁），这是老坑。
  let 灯箱层 = null;
  function 关灯箱() {
    if (!灯箱层) return;
    document.removeEventListener("keydown", 灯箱按键, true);
    灯箱层.remove();
    灯箱层 = null;
  }
  function 灯箱按键(事) {
    if (事.key !== "Escape") return;
    事.stopPropagation(); // 别让底下的「+」菜单／设置层也跟着关一层：灯箱在最上面，它先关
    关灯箱();
  }
  function 开灯箱(URL, 名称) {
    关灯箱();
    const 层 = document.createElement("div");
    层.className = "灯箱";
    层.addEventListener("mousedown", (事) => { if (事.target === 层) 关灯箱(); }); // 只认打在遮罩上的那一下
    const 题 = document.createElement("div");
    题.className = "灯箱题";
    题.textContent = 名称 || "图片";
    const 图 = document.createElement("img");
    图.src = URL;
    图.alt = 名称 || "图片";
    图.title = "点图切原尺寸看细节";
    // 说明条：原图尺寸要等图加载完才报得出来，所以先摆着，load 与每次切原尺寸各刷一遍。
    const 说条 = document.createElement("div");
    说条.className = "灯箱说明";
    const 报说明 = () => {
      const 寸 = 图.naturalWidth && 图.naturalHeight ? 图.naturalWidth + "×" + 图.naturalHeight + "  " : "";
      const 态 = 图.classList.contains("灯箱原") ? "原尺寸，超出一屏可滚动" : "适应屏幕";
      说条.textContent = 寸 + 态 + " · 点图切原尺寸 · 点空白或 Esc 关闭";
    };
    图.addEventListener("load", 报说明);
    // 点图＝适应屏幕↔原尺寸，滚屏看截图里的字全靠这一步。关只认遮罩上那一下（mousedown 按 target 判过），不架。
    图.addEventListener("click", () => { 图.classList.toggle("灯箱原"); 报说明(); });
    报说明();
    const 关 = document.createElement("button");
    关.className = "灯箱关";
    关.type = "button";
    关.title = "关闭（Esc 也行）";
    关.textContent = "×";
    关.addEventListener("click", 关灯箱);
    层.append(题, 图, 说条, 关);
    document.body.appendChild(层);
    灯箱层 = 层;
    关.focus();
    document.addEventListener("keydown", 灯箱按键, true);
  }

  // ── 上传 ────────────────────────────────────────────────────────────────
  async function 上传(条) {
    const 体 = new FormData();
    体.append("file", 条.文件, 条.名 || "截图.png");
    // 会话ID 只是登记归属（发言入库 时才会真挂上），取不到就空着，服务端当 0 处理。
    const 会话号 = typeof window.当前会话号 === "function" ? window.当前会话号() : 0;
    if (会话号) 体.append("会话ID", String(会话号));
    条.状态 = "传中";
    画();
    try {
      const 响 = await fetch("/上传附件", { method: "POST", credentials: "same-origin", body: 体 });
      const 结 = await 响.json();
      if (!结 || 结.状态 !== "ok") throw new Error((结 && 结.原因) || ("HTTP " + 响.status));
      条.号 = 结.附件.ID;
      条.服务URL = 结.附件.URL; // 上传成功后仍显示本地 blob：同一张图，省一次往返
      条.状态 = "就绪";
      条.说明 = "";
    } catch (错) {
      条.状态 = "失败";
      条.说明 = String(错 && 错.message || 错);
      提示("图没传上去：" + 条.说明 + "（点那块红图重传）");
    }
    画();
    更新发送可用性();
  }

  function 收文件(文件们) {
    let 收进 = 0;
    Array.from(文件们 || []).forEach((件) => {
      if (!件 || !件.type) return;
      if (!/^image\//i.test(件.type)) { 提示("不是图片，没收：" + (件.name || 件.type)); return; }
      if (待发.length >= 最多) { 提示("一条发言最多 " + 最多 + " 张图"); return; }
      if (件.size > 上限) { 提示("这张 " + 报字节(件.size) + " 超了上限（20 MB），没收"); return; }
      const 条 = {
        键: ++序号, 文件: 件,
        名: 件.name && 件.name !== "image.png" ? 件.name : ("截图-" + new Date().toTimeString().slice(0, 8).replace(/:/g, "") + ".png"),
        字节: 件.size, URL: URL.createObjectURL(件), 号: 0, 状态: "传中", 说明: "", 服务URL: "",
      };
      待发.push(条);
      收进 += 1;
      void 上传(条); // 不等它：图先摆出来，传完自己变就绪
    });
    if (收进) { 画(); 更新发送可用性(); }
  }

  // ── 发言框里那一排待发图 ──────────────────────────────────────────────────
  function 画() {
    const 排 = 取("待发图");
    if (!排) return;
    排.replaceChildren();
    排.hidden = 待发.length === 0;
    待发.forEach((条) => {
      const 块 = document.createElement("div");
      块.className = "图片";
      const 图 = document.createElement("img");
      图.className = "图片缩" + (条.状态 === "传中" ? " 图传中" : "") + (条.状态 === "失败" ? " 图失败" : "");
      图.src = 条.URL;
      图.alt = 条.名;
      图.title = 条.名 + " · " + 报字节(条.字节) + " · "
        + (条.状态 === "失败" ? "传失败了，点它重传" : "双击看大图");
      图.addEventListener("dblclick", () => 开灯箱(条.URL, 条.名 + "（双击看的就是这张原图）"));
      if (条.状态 === "失败") 图.addEventListener("click", () => void 上传(条));
      块.appendChild(图);

      const 名 = document.createElement("span");
      名.className = "图名";
      名.textContent = 条.名;
      块.appendChild(名);

      if (条.状态 !== "就绪") {
        const 角 = document.createElement("span");
        角.className = "图角";
        角.textContent = 条.状态 === "失败" ? "重试" : "传中…";
        if (条.说明) 角.title = 条.说明;
        块.appendChild(角);
      }

      const 删 = document.createElement("button");
      删.className = "图片删";
      删.type = "button";
      删.title = "不要这张了";
      删.textContent = "×";
      删.addEventListener("click", () => {
        const 位 = 待发.indexOf(条);
        if (位 >= 0) 待发.splice(位, 1);
        URL.revokeObjectURL(条.URL); // 不回收的话这张 blob 会一直挂在页面内存里
        画();
        更新发送可用性();
      });
      块.appendChild(删);
      排.appendChild(块);
    });
  }

  // 发送钮的可用性：发言框那边（chatbox.js）本来只按「选没选会话」定 disabled，
  // 这里只做一件事——图还在传的时候把 title 改明白，别让人点了才知道在等。
  function 更新发送可用性() {
    const 钮 = 取("发送");
    if (!钮 || 钮.disabled) return;
    const 在传 = 待发.some((条) => 条.状态 === "传中");
    钮.title = 在传 ? "图还在传，传完再发" : "发送";
  }

  // ── 递给 chatbox.js 的三个口 ────────────────────────────────────────────
  // 为什么挂 window 而不是让 chatbox.js 引这个文件：这几个脚本都是一律 <script> 平铺、
  // 各自一个 IIFE，跨文件只认「按名取，取不到就退回没这功能」那一套（scroll.js 同例）。
  window.待发附件 = () => ({
    IDs: 待发.filter((条) => 条.号 > 0).map((条) => 条.号).join(","),
    数: 待发.length,
    在传: 待发.some((条) => 条.状态 === "传中"),
    没传成: 待发.some((条) => 条.状态 === "失败"),
  });
  window.待发附件清空 = () => {
    待发.forEach((条) => URL.revokeObjectURL(条.URL));
    待发.length = 0;
    画();
  };

  // ── 时间线上给一条发言摆图（chatbox.js 的 画() 调）────────────────────────
  function 画附件(容器, 附件s) {
    if (!容器 || !Array.isArray(附件s) || 附件s.length === 0) return;
    const 排 = document.createElement("div");
    排.className = "气泡图排";
    附件s.forEach((件) => {
      // 同一张图可能已经被正文画过一遍（会话档那句「【图片】…〔附件N〕」→ markdown.js 的预览图）。
      // 拆正文那张、留这块：这块带原名、字节数、归档状态，双击还能开灯箱，信息更全，摆两遍反而脏。
      const 址 = String(件.URL || "");
      容器.querySelectorAll("img.md-图").forEach((它) => {
        if ((它.getAttribute("src") || "") !== 址) return;
        const 说下 = 它.nextElementSibling;
        它.remove();
        if (说下 && 说下.classList.contains("md-说")) 说下.remove();
      });
      const 说 = (件.名称 || "图片") + " · " + 报字节(件.字节数 || 0)
        + (件.归档 ? " · 已收进总结（attachments）" : " · 未收进总结，躺在 tmp")
        + " · 双击看大图";
      const 图 = document.createElement("img");
      图.className = "气泡图" + (件.归档 ? "" : " 图未归档");
      图.src = 件.URL;
      图.alt = 件.名称 || "图片";
      图.title = 说;
      套预览尺寸(图);
      图.addEventListener("dblclick", () => 开灯箱(件.URL, 说));
      图.addEventListener("error", () => {
        // 盘上那份被清走了（贴了没发、或挂着它的那句作废后被 --清附件 收掉），或被人手工挪走：
        // 说清为什么看不见，别留一块破图标。
        const 牌 = document.createElement("span");
        牌.className = "图没";
        牌.textContent = "图不在了（盘上那份被清了：贴了没发、或挂着它的那句已作废）";
        牌.title = 说;
        牌.addEventListener("dblclick", () => 开灯箱(件.URL, 说));
        图.replaceWith(牌);
      });
      排.appendChild(图);
    });
    容器.appendChild(排);
  }
  window.画附件 = 画附件;

  // 画附件号 只有号、没有整条附件时走这里（会话档正文里扫出来的〔附件N〕）。
  // URL 按 /附件/<号> 拼（与附件JSON 一个口径），名称拿「截图 N」占位；字节数与归档态这里不知道，
  // 就不摆到 title 里乱报——图照画、灯箱照开，信息与画附件 那条同一条出口，不另写一套。
  window.画附件号 = function (容器, 号们) {
    if (!容器 || !Array.isArray(号们) || 号们.length === 0) return;
    const 排 = document.createElement("div");
    排.className = "气泡图排";
    号们.forEach((号) => {
      const 址 = "/附件/" + 号;
      const 说 = "附件" + 号 + " · 双击看大图";
      const 图 = document.createElement("img");
      图.className = "气泡图";
      图.src = 址;
      图.alt = "附件" + 号;
      图.title = 说;
      套预览尺寸(图);
      图.addEventListener("dblclick", () => 开灯箱(址, 说));
      图.addEventListener("error", () => {
        const 牌 = document.createElement("span");
        牌.className = "图没";
        牌.textContent = "图不在了（附件#" + 号 + " 盘上那份已被清或从未落盘）";
        牌.title = 说;
        图.replaceWith(牌);
      });
      排.appendChild(图);
    });
    容器.appendChild(排);
  };
  window.开图片灯箱 = 开灯箱;
  // markdown.js 里的内联图（Pi 自己读过的截图、生成的图）共用这一套尺寸规则，不在那儿另写一份
  window.图片预览尺寸 = 预览尺寸;
  window.图片套预览尺寸 = 套预览尺寸;

  // ── 三个进图口：粘贴 / 选文件 / 拖进来 ────────────────────────────────────
  // 图归谁，按这个口自己的语义分：
  //   粘贴 → 插入点在哪归谁（光标在总结正文里就交总结，其余照旧进发言框）；
  //   拖拽 → 落点归谁（本文件只征 发言框 那块，总结编辑器自己挂自己的）；
  //   选文件 → 谁开的口归谁（加钮菜单开这个，总结编辑器自己再开一个，不跨文件传状态）。
  function 交图(件们) {
    const 收 = window.总结收图;
    if (typeof 收 !== "function") return false;
    const 焦 = document.activeElement;
    // 认 贴图目标 这个挂标而不是认样式类名：类名早晚会改，挂标是两边说好的接口。
    // 用 closest 而不是直接读焦上的标：阅读态下粘贴可能落在文章里某个子节点上（图、段落），那也算“在文章里”。
    if (!焦 || !焦.closest || !焦.closest("[data-贴图目标='总结']")) return false;
    return !!收(件们);
  }

  function 装粘贴() {
    // 挂 document 而不是只挂 textarea：人常常先点了别处再 Ctrl+V，只挂输入框那种就接不到。
    // 输入框里有选中文字时不抢：那一下是复制图片/文本的意图，收图会把人搞糊涂。
    document.addEventListener("paste", (事) => {
      // 主视图没露出来（＝还停在登录页）一律不掺和：人截图后打开页面，第一下 Ctrl+V 常常落在密码框里，
      // 那时收图只会换来一句莫名其妙的「没传上去：未登录」。
      const 主 = 取("主视图");
      if (!主 || 主.hidden) return;
      const 框 = 取("输入");
      if (!框) return;
      const 数据 = 事.clipboardData;
      if (!数据) return;
      const 图们 = Array.from(数据.files || []).filter((件) => 件 && /^image\//i.test(件.type));
      if (图们.length === 0) {
        // 截图工具在有些浏览器里只进 items 不进 files，两条路都摸一遍才不漏。
        const 片 = Array.from(数据.items || [])
          .filter((它) => 它.kind === "file" && /^image\//i.test(它.type))
          .map((它) => 它.getAsFile()).filter(Boolean);
        if (片.length === 0) return;
        if (交图(片)) { 事.preventDefault(); return; }
        事.preventDefault();
        收文件(片);
        return;
      }
      if (交图(图们)) { 事.preventDefault(); return; }
      事.preventDefault();
      收文件(图们);
    });
  }

  function 装选文件() {
    const 选 = document.createElement("input");
    选.type = "file";
    选.accept = "image/*";
    选.multiple = true;
    选.style.display = "none";
    document.body.appendChild(选);
    选.addEventListener("change", () => {
      收文件(选.files);
      选.value = ""; // 不掏空的话，连着选同一个文件第二次不会触发 change
    });
    window.选附件 = () => 选.click();
  }

  function 装拖拽() {
    const 区 = document.querySelector(".发言框");
    if (!区) return;
    let 深 = 0; // enter/leave 会因子节点来回跳，计深度才对得上「拖没拖出这个框」
    区.addEventListener("dragenter", (事) => {
      if (!拖的有图(事)) return;
      事.preventDefault();
      深 += 1;
      区.style.borderColor = "var(--success)";
    });
    区.addEventListener("dragover", (事) => { if (拖的有图(事)) 事.preventDefault(); });
    区.addEventListener("dragleave", () => {
      深 = Math.max(0, 深 - 1);
      if (深 === 0) 区.style.borderColor = "";
    });
    区.addEventListener("drop", (事) => {
      深 = 0;
      区.style.borderColor = "";
      if (!拖的有图(事)) return;
      事.preventDefault();
      收文件(事.dataTransfer.files);
    });
  }
  const 拖的有图 = (事) => {
    const 类 = 事.dataTransfer && 事.dataTransfer.types;
    return !!类 && Array.from(类).indexOf("Files") >= 0;
  };

  // ── 接线 ───────────────────────────────────────────────────────────────
  function 装() {
    if (!取("待发图") || !取("输入")) return;
    装样式();
    装粘贴();
    装选文件();
    装拖拽();
    // Esc 兜底：灯箱开着时别的东西（设置层等）也听 Esc，灯箱自己那份已经在捕获阶段拦掉了。
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => setTimeout(装, 320));
  } else {
    setTimeout(装, 320);
  }
})();
