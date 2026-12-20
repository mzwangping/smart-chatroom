// 发言功能菜单（发言框那个「+」）+ 我的发言（标记／取消标记／作废／撤回）+ 我的总结（读与改）。
//
// ★文件名必须 ASCII：中文名进 URL 要百分号编码，而且 go:embed 里路径匹配不上（实测 404，
//   同 chatbox.js 那个坑）。
// 排在 app.js 之后：用它的 取()/提示()。app.js 给 加钮 挂的是「未接线」占位，这里覆盖掉。
//
// ── 这一版把 2026-11-23 合表后的两套东西接上了界面 ──────────────────────────
// 2026-11-23 口径收口（老板定）：**总结就是被我标记出来的那些发言**，不做原文搬运，所以
// 只有两个动作——打上标记 / 摘掉标记，外加把标记过的挑出来读和改：
//   /收为总结（打标记） /取消总结（摘标记） /作废发言（丢掉，状态→0）
// ★界面上这颗钮叫「删除」，走的就是 /作废发言（老板 2026-12-15 定：界面上的删除，后台就是作废）。
//   接口名、函数名、库里那个 状态=0 一律保持「作废」不动——只有用户看得见的字改口径。
//   办成了也不再报"删了哪几条"（同一天令）：重拉一次，哪些没了人自己看得见。
//   /总结列表 /总结读取 /总结保存（读全文、改正文；总结ID=0 是「在总结面板里新写一份」）
// ★界面上**没有**「删除总结」：摘掉标记它就回发言台账，要真丢掉去「我的发言」里作废。
//   全库不发 DROP、不发 DELETE——除了 状态=0，没有任何一条路能把说过话的字弄没。
// 界面只报服务端给的事实：能不能撤看 可撤回、钦没钦定看 总结，一律不拿界面猜（猜一次就多
// 一个口径，两边迟早漂开，同 可撤回 那个道理）。
//
// ★一律 textContent 建节点，绝不拼 innerHTML：发言正文里有尖括号也不能变成标签。
// ★除打开网页外一律 POST 表单（方案 §0），URL 上不挂查询串——只有 /增量 例外，
//   它是 GET 轮询口，沿用 chatbox.js 已经在用的那条。
(() => {
  const 取 = (id) => document.getElementById(id);
  const 状态 = { 装好: false, 层开着: false };

  // ── 主题意图：只有这一个值，编辑器与列表筛共用 ─────────────────────────────
  // 老板 2026-11-23 定死：「选过一次主题以后，这个选项就不变，来回都是它，除非我重新选择」，
  // 并且点名批评了上一版——编辑器里选好了，回列表时那个框又掉回未归档。根因就是两处各读各的
  // （列表去跟顶栏，顶栏当时是未归档）。现在两处读同一个值，谁改都写它：
  //   编辑器换档 → 下次打开列表就筛在那一档；列表里选到某档 → 编辑器也跟上。
  // 没选过（第一次）时拿顶栏正在看的那一档当种子并立刻记下：做事围绕主题，进出自始至终同一档。
  // 库里每份自己的归属不被动——与选中的不一致时，编辑器计数上挂「归属待保存」，点保存才真挪档。
  // 存 localStorage 而不是 sessionStorage：关掉浏览器再开也还在。存不进去（隐私模式、配额满）
  // 就退回"每次问顶栏"，不弹错、不挡操作。
  const 归属键 = "总结归属主题";
  function 读归属() {
    try {
      const 值 = localStorage.getItem(归属键);
      if (值 != null && 值 !== "") return 值;
    } catch (e) { /* 读不到就走种子 */ }
    const 种 = String(当前主题() || 0);
    写归属(种);
    return 种;
  }
  function 写归属(值) {
    try { localStorage.setItem(归属键, String(值)); } catch (e) { /* 存不进去就算了 */ }
  }

  const 样 = `
.发菜单{position:fixed;z-index:99;display:none;background:var(--卡片底);border:1px solid var(--borderMuted);
  border-radius:12px;padding:6px;min-width:230px;max-width:min(360px,86vw);
  box-shadow:0 14px 34px rgba(0,0,0,.55)}
.发菜单 a{display:block;padding:7px 11px;border-radius:9px;cursor:pointer;font-size:13px}
.发菜单 a:hover{background:var(--selectedBg)}
.发菜单 a.灰{opacity:.4;cursor:not-allowed}
.发菜单 a.灰:hover{background:none}
.发菜单 .项说{display:block;font-size:11px;color:var(--dim);margin-top:2px;white-space:normal;line-height:1.35}
.发菜单 .项标{font-weight:600}
.发菜单 .项危险 .项标{color:var(--error)}
.发菜单 a.确认{background:var(--toolErrorBg)}
.发菜单 a.确认 .项标{color:#fff}
.发勾{display:flex;align-items:center;gap:4px;font-size:12px;color:var(--muted);white-space:nowrap;cursor:pointer}
.发钮{flex:0 0 auto;padding:4px 9px;border-radius:6px;border:1px solid var(--borderMuted);
  background:var(--底);color:var(--text);font-size:12px;cursor:pointer;white-space:nowrap}
.发钮:hover{background:var(--toolPendingBg)}
.发钮:disabled{opacity:.38;cursor:default}
.发钮:disabled:hover{background:var(--底)}
.发钮.危险{border-color:var(--error);color:var(--error)}
.发言文{display:flex;align-items:flex-start;gap:7px;padding:6px 10px 8px;border:1px solid var(--边);
  border-radius:8px;background:var(--底)}
/* .查选 在 app.css 里是绝对定位（旧版勾在正文左边）；这里勾是内容左边那一格，
   绝对定位会把它抽到块外面去，就地盖回 static。运行时注入的 style 排在 app.css 后面，盖得住。
   ★勾不许再占一整行，也不许缩没：手机上没有 hover，不能靠悬停才露出来（老板 12-06 说过手机上没法操作）。 */
.发言文 .查选{position:static;flex:0 0 auto;margin:3px 0 0;accent-color:var(--success);cursor:pointer}
/* 一条只摆内容：#号、时间、状态、可撤回、会话号、钦没钦定这一排标签全摘了（老板 2026-12-15 令）。
   左边框颜色把两件事留着：绿＝我说的话，黄＝已钦定（.我／.已钦 早写着，不靠文字也认得出）。 */
.发言文.我{border-left:2px solid var(--success)}
.发言文.已钦{border-left-color:var(--warning)}
.发言正{flex:1 1 auto;min-width:0;white-space:pre-wrap;word-break:break-word;font-size:14px;line-height:1.5}
.总列{display:flex;flex-direction:column;gap:6px;padding:8px 0}
.总行{display:flex;align-items:center;gap:8px;padding:6px 10px;border:1px solid var(--边);border-radius:8px;background:var(--底);cursor:pointer}
/* 行左边那颗勾才是「全选」的作用对象（老板 2026-12-15 指出：顶上光有个全选框，下面没有可勾的东西，
   那个框就是空转的）。勾不缩、不越界，手机上也要点得到。 */
.总勾{flex:0 0 auto;margin:0;accent-color:var(--success);cursor:pointer;width:15px;height:15px}
.总行:hover{border-color:var(--border)}
.总行.当前{border-color:var(--success)}
.总主{font-size:12px;color:var(--muted);display:flex;gap:8px;flex-wrap:wrap}
.总摘{font-size:14px;margin-top:2px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.总单列{display:flex;flex-direction:column;gap:8px;min-height:0;flex:1}
/* 文章框：编辑态（textarea）与文章态（图文混排）共用一个边框，切来切去框子不跳。
   图不再排在文末一排——它以〔附件号〕写在正文里，由 markdown.js 在那个位置画出来。 */
.总结文框{flex:1 1 auto;min-height:0;display:flex;flex-direction:column;gap:6px;
  border:1px solid var(--边);border-radius:8px;padding:8px;background:var(--底)}
.总结文框:focus-within{border-color:var(--success)}
/* 框内不再套边框（否则框中框）；获焦也不另变色，整框已经亮了 */
.总结文框 .总结文{flex:1 1 auto;min-height:0;border:none;background:transparent;padding:0 2px;border-radius:0}
.总结文框 .总结文:focus{border-color:transparent}
/* 两态各自 hidden 时必须真消失：上面都是 flex 子项，光靠 [hidden] 的 UA 样式顶不住 */
.总结文框 .总结文[hidden],.总结文章[hidden]{display:none}
/* 文章态：图文混排。图只给上界不给下界（老板 12-03）：自己比文章窄就按原尺寸摆，
   比文章宽才收到整栏宽——所以方寸写 max-width 不写 width，拉伸这种事不能干。 */
.总结文章{flex:1 1 auto;min-height:0;overflow:auto;padding:0 2px;
  font-size:var(--字号);line-height:var(--行高);color:var(--字)}
.总结文章 .md-图{display:block;max-width:100%;height:auto;max-height:none;margin:8px 0;
  border-radius:6px;border:1px solid var(--边);cursor:zoom-in}
/* 上传中/传失败先占着的本地预览，尺寸规矩跟真图一致 */
.文章占位{display:block;max-width:100%;height:auto;border-radius:6px;opacity:.45;
  border:1px dashed var(--边);cursor:zoom-in}
.总行.选中{border-color:var(--success);background:var(--toolSuccessBg)}
.工排{display:flex;gap:6px;flex-wrap:wrap;align-items:center;padding:7px 8px;border-top:1px solid var(--边)}
.题行{display:flex;gap:6px;align-items:center;flex:0 0 auto}
/* 标题只用来「认这份是哪份」，占一整行是浪费（老板 2026-12-14 令：收一收，省出的地方做内容搜索）。
   flex-basis 34 格但允许收缩，窄屏下先缩标题，不许把搜索框挤没。 */
.总结题{flex:0 1 34ch;min-width:10ch;padding:6px 9px;border-radius:8px;border:1px solid var(--borderMuted);
  background:var(--底);color:var(--text);font-size:14px}
.页搜{flex:1 1 18ch;min-width:12ch;display:flex;gap:5px;align-items:center;padding:3px 7px;
  border-radius:8px;border:1px solid var(--borderMuted);background:var(--底)}
.页搜:focus-within{border-color:var(--success)}
.页搜字{flex:1 1 auto;min-width:4ch;border:none;background:transparent;color:var(--text);font-size:13px;
  outline:none;padding:2px 0}
.页搜数{font-size:12px;color:var(--muted);white-space:nowrap;min-width:3.2em;text-align:right}
.页搜钮{border:none;background:transparent;color:var(--muted);cursor:pointer;font-size:12px;padding:2px 5px;
  border-radius:5px;line-height:1.2}
.页搜钮:hover{color:var(--text);background:rgba(255,255,255,.08)}
mark.页击{background:rgba(247,201,72,.33);color:inherit;border-radius:2px}
mark.页前{background:var(--success);color:#10151a}
.说句{font-size:12px;color:var(--muted);margin-left:auto;white-space:normal}`;

  function 装样式() {
    if (取("总结样式")) return;
    const s = document.createElement("style");
    s.id = "总结样式";
    s.textContent = 样;
    document.head.appendChild(s);
  }

  async function 后JSON(路径, 字段) {
    const 响 = await fetch(路径, {
      method: "POST",
      credentials: "same-origin",
      cache: "no-store", // 同 app.js 取JSON：问状态的读口拿不得缓存（服务端停了要能报真错）
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams(字段 || {}).toString(),
    });
    return 响.json().catch(() => ({ 状态: "错", 原因: "HTTP " + 响.status + " 不是 JSON" }));
  }

  // ── 通用弹菜单 ────────────────────────────────────────────────────────────
  // 自己造一个，不复用左栏那个 #右键菜单：它的项数组与显隐都归 app.js 那个 IIFE 管，
  // 从外面塞项等于隔文件改它的私有状态，早晚撞车（左栏 5 秒重画时尤其）。
  let 菜单节点 = null;
  let 刚开菜单 = 0;
  // 菜单开着要单独记一个布尔：光看 style.display 不靠谐——Esc 会先被菜单自己的监听置成 none，
  // 下面那个「Esc 关浮层」的全局监听再去看就是「没开着」，一巴掌把菜单和编辑器连人一起带走。
  let 菜单开着 = false;
  function 关菜单() {
    菜单开着 = false;
    if (菜单节点) 菜单节点.style.display = "none";
  }
  // 朝上=true：整块菜单摆在 上 这条线**之上**（底边离锚点上沿 8px），用于发言框那个「+」——
  // 它锚在屏幕最底下，向下展开会把发言框整个盖住：鼠标滑进输入框其实落在菜单项上，一路误点
  // （老板点名的那个毛病）。其它调用点（题钮下拉、资源右键）传的是 尺.bottom，默认朝下不动。
  function 弹菜单(项集, 左, 上, 锚, 朝上) {
    if (!菜单节点) {
      菜单节点 = document.createElement("div");
      菜单节点.className = "发菜单";
      document.body.appendChild(菜单节点);
      document.addEventListener("click", (事) => {
        if (Date.now() - 刚开菜单 < 250) return;
        if (菜单节点.contains(事.target)) return;
        关菜单();
      });
      document.addEventListener("keydown", (事) => {
        if (事.key === "Escape") 关菜单();
      });
    }
    菜单节点.replaceChildren();
    项集.forEach((项) => {
      const 条 = document.createElement("a");
      if (项.灰) 条.className = "灰";
      if (项.危险) 条.classList.add("项危险");
      const 标 = document.createElement("span");
      标.className = "项标";
      // 有子项的在名字后面点一个 ▸，让人一眼看出这点下去还有第二层，不是直接办事的
      标.textContent = 项.名 + (项.子项 && 项.子项.length ? " ▸" : "");
      条.appendChild(标);
      if (项.说明) {
        const 说 = document.createElement("span");
        说.className = "项说";
        说.textContent = 项.说明;
        条.appendChild(说);
      }
      if (!项.灰) 条.addEventListener("click", () => {
        // 子菜单：原地换一层，位置不动（换位置会让人以为菜单跳走了）。首项挂「← 返回」回上层，
        // 手机上没有 hover 可用，只能给一条明路回去。
        if (项.子项 && 项.子项.length) {
          // 换层要把 朝上 一起带下去：子菜单项数不同、高度不同，位置得按新高度重算，
          // 沿用上一层那个算死的 top 会让菜单浮在半空，离按钮十万八千里。
          弹菜单([{ 名: "← 返回", 动作: () => 弹菜单(项集, 左, 上, 锚, 朝上) }].concat(项.子项), 左, 上, 锚, 朝上);
          return;
        }
        if (!项.危险) { 关菜单(); 项.动作(); return; }
        // 危险项：第一下只变红问一句，1.5 秒内再点才真做（旧版删会话／删总结／删文件同一套手势）。
        // 菜单一关这项就随着 replaceChildren 没了，确认态天然归零——不用自己维护状态机。
        // 不自己写 confirm()：它会挂住整页 JS（11-20 演示时把自动化直接卡死），手机上也不能用。
        if (!条.dataset.确认) {
          条.dataset.确认 = "1";
          条.classList.add("确认");
          标.textContent = 项.确认 || "再点一次确认";
          setTimeout(() => {
            if (条.dataset.确认 === "1" && 标.isConnected) {
              条.dataset.确认 = "";
              条.classList.remove("确认");
              标.textContent = 项.名;
            }
          }, 1500);
          return;
        }
        关菜单();
        项.动作();
      });
      菜单节点.appendChild(条);
    });
    刚开菜单 = Date.now();
    菜单开着 = true;
    菜单节点.style.display = "block";
    const 尺 = 菜单节点.getBoundingClientRect();
    菜单节点.style.left = Math.max(6, Math.min(左, innerWidth - 尺.width - 8)) + "px";
    菜单节点.style.top = Math.max(6, Math.min(朝上 ? 上 - 尺.height - 8 : 上, innerHeight - 尺.height - 8)) + "px";
    if (锚) void 锚; // 锚只给调用方定位用，这里已经拿到坐标
  }

  // 状态词／谁 这两个助手随徽章行一起退役了（2026-12-15：一条只摆内容，没地方摆状态字）。
  // ★要想知道一条是什么状态，看左边框：绿＝我说的，黄＝已钦定；作废／撤回中的本来就不在这份名单里。
  const 时刻 = (毫秒) => new Date(Number(毫秒) || 0).toLocaleString("zh-CN", { hour12: false });
  // 挂定位：把这条的定位数据钉在块上。**字不摆不等于号没了**（老板 2026-12-15 特别叮嘱：
  // 只是界面上不显示，定位功能不能删——下一步就是「删除选中」）。
  // ★原先这些值只以文字形式摆在徽章行上，等于「靠看得见的字定位」；摘了字就得改成 data-* 挂着，
  //   否则将来 删除选中 想知道「勾的这几条是几号、能不能删」只能回头去内存数组里捞。
  const 挂定位 = (块, 条) => {
    const 数 = 块.dataset;
    数.条ID = String(条.ID);
    数.会话ID = String(条.会话ID || 0);
    数.状态 = String(条.状态); // -1 撤回中 0 作废 1 待发 2 已交给插件 3 Pi 已用掉
    数.用户ID = String(条.用户ID || 0);
    数.可撤回 = 条.可撤回 === true ? "1" : "";
    数.总结 = String(条.总结); // 1＝已钦定（界面上靠左边框那道黄色认，不摆字）
  };
  const ID串 = (号集) => 号集.join(",");

  // ── 主题发言（发言框那个「＋」里那两项用）：发言记录里捞回来，勾选着处理（标记为总结／取消标记／作废／撤回）──
  //
  // 为什么读 /增量 而不是新写一个「我的发言」接口：/增量 已经是「给人看」的口径
  //   （排除 作废 与 撤回中，带 可撤回 与 总结），再开一个口子就是两份真相。
  // 范围＝顶栏那个主题下拉正在看的那一档：整个界面都按主题走，这里偷偷换成全局反而没人信。
  // ★拉的是 上限=500 的一批，超过就明说「只看了最近 500 条」，不假装是全量。
  async function 开主题发言(模式) {
    const 层 = 取("查看层");
    if (!层) return;
    const 主题 = 当前主题();
    层.replaceChildren();
    层.hidden = false;
    状态.层开着 = true;

    const 栏 = document.createElement("div"); 栏.className = "查看栏";
    const 题钮 = document.createElement("button"); 题钮.className = "查看题钮"; 题钮.type = "button";
    const 题名 = document.createElement("span"); 题名.className = "题名";
    题名.textContent = "我的发言 ▾";
    题钮.appendChild(题名);
    const 搜 = document.createElement("input"); 搜.className = "查看搜"; 搜.type = "search";
    搜.placeholder = "在本批正文里找（就地筛，不再问服务端）";
    const 只看我 = document.createElement("label"); 只看我.className = "发勾";
    const 我看 = document.createElement("input"); 我看.type = "checkbox"; 我看.checked = 模式 !== "撤回";
    只看我.append(我看, document.createTextNode("只看我说"));
    const 只看钦 = document.createElement("label"); 只看钦.className = "发勾";
    const 钦看 = document.createElement("input"); 钦看.type = "checkbox";
    只看钦.append(钦看, document.createTextNode("只看已钦定"));
    const 只看撤 = document.createElement("label"); 只看撤.className = "发勾";
    const 撤看 = document.createElement("input"); 撤看.type = "checkbox"; 撤看.checked = 模式 === "撤回";
    只看撤.append(撤看, document.createTextNode("只看可撤回"));
    const 计数 = document.createElement("span"); 计数.className = "查看计数";
    栏.append(题钮, 搜, 只看我, 只看钦, 只看撤, 计数);
    加层关(栏);

    const 体 = document.createElement("div"); 体.className = "查看体";
    层.append(栏, 体);

    let 全 = [];
    const 选中 = new Set();

    // 拉 上限 500：服务端 拉增量精确 的上限钳在 500，这里不越过去要，免得以为拿了全量。
    计数.textContent = "正在从发言记录里捞…";
    let 结;
    try {
      const 参 = new URLSearchParams({ 主题ID: 主题, 游标: 0, 游标ID: 0, 上限: 500 });
      const 响 = await fetch("/增量?" + 参.toString(), { credentials: "same-origin", cache: "no-store" });
      结 = await 响.json();
    } catch (e) {
      计数.textContent = "捞不到：" + e;
      return;
    }
    if (结.状态 !== "ok") {
      计数.textContent = "捞不到：" + (结.原因 || "服务端拒绝");
      return;
    }
    全 = 结.发言 || [];
    题名.textContent = `我的发言 · 主题#${主题} · 最近 ${全.length} 条 ▾`;

    const 筛子 = () => {
      const 词 = 搜.value.trim();
      return 全.filter((条) =>
        (!我看.checked || Number(条.用户ID) > 0) &&
        (!钦看.checked || Number(条.总结) === 1) &&
        (!撤看.checked || 条.可撤回 === true) &&
        (!词 || String(条.内容 || "").includes(词)));
    };

    function 画() {
      const 现 = 筛子();
      体.replaceChildren();
      计数.textContent = `显示 ${现.length} / ${全.length} · 已勾 ${选中.size}`;
      if (现.length === 0) {
        const 空 = document.createElement("div"); 空.className = "查空";
        空.textContent = "这一档里没有对得上的发言（换个勾或清空搜索框再试试）";
        体.appendChild(空);
        return;
      }
      现.forEach((条) => {
        const 块 = document.createElement("div");
        块.className = "发言文" + (Number(条.用户ID) > 0 ? " 我" : "") + (Number(条.总结) === 1 ? " 已钦" : "");
        const 勾 = document.createElement("input");
        勾.type = "checkbox"; 勾.className = "查选"; 勾.checked = 选中.has(String(条.ID));
        勾.title = "勾上才能标记／取消标记／删除";
        勾.addEventListener("change", () => {
          const 键 = String(条.ID);
          if (勾.checked) 选中.add(键); else 选中.delete(键);
          计数.textContent = `显示 ${现.length} / ${全.length} · 已勾 ${选中.size}`;
        });
        // 一条只摆内容（老板 2026-12-15 令）：#号／时间／状态／会话号／钦定这些字全不摆。
        // ★不摆字不等于删数据——挂定位 把这些值照挂在块上（data-*），下一步的「删除选中」靠它认号。
        // 勾也必须留：勾上才能标记／作废／撤回，摘了它下面那排按钮就全成了摆设。
        挂定位(块, 条);
        const 正 = document.createElement("div"); 正.className = "发言正"; 正.textContent = 条.内容;
        块.append(勾, 正);
        体.appendChild(块);
      });
    }

    const 勾中 = () => 全.filter((条) => 选中.has(String(条.ID)));
    const 号集 = () => 勾中().map((条) => Number(条.ID));

    // 批量动作统一走这里：服务端回 改动数，界面就报几个，不自己数（幂等重复点会虚报）。
    async function 批量(路径, 字段, 问句) {
      const 号 = 号集();
      if (号.length === 0) { 提示("先勾上至少一条"); return; }
      const 结 = await 后JSON(路径, 字段 || { 发言IDs: ID串(号) });
      if (结.状态 !== "ok") { 提示(问句 + "没成：" + (结.原因 || "服务端拒绝")); return; }
      // 办成了**不摆"删了哪几条"**（老板 2026-12-15 令）：重拉一次，哪些没了用户自己看得见。
      // 但「一条都没动」是另一回事，必须吭声——不吭就是静默失败（等同骗人）。
      // /作废发言 的 SQL 带三道豁免：总结=1 动不了、状态 -1 撤回中动不了、状态 0 早删过的不重复动，
      // 所以勾一批里全是这几种时，服务端回 改动数=0，库里一个字没变。
      if (Number(结.改动数 || 0) === 0) {
        提示(问句 + "一条都没改动：勾的这些要么已钦定（要先取消标记），要么正在撤回中、要么早就删过了");
        await 重拉();
        return;
      }
      await 重拉();
    }

    async function 重拉() {
      选中.clear();
      const 参 = new URLSearchParams({ 主题ID: 主题, 游标: 0, 游标ID: 0, 上限: 500 });
      try {
        const 响 = await fetch("/增量?" + 参.toString(), { credentials: "same-origin", cache: "no-store" });
        const 结 = await 响.json();
        if (结.状态 === "ok") 全 = 结.发言 || [];
      } catch (e) { /* 拉不到就把手里这批留着，别把界面清空给人看笑话 */ }
      画();
    }

    async function 撤回所选() {
      const 条集 = 勾中().filter((条) => 条.可撤回);
      if (条集.length === 0) { 提示("勾的这些里没有被 Pi 用掉的才撤得回（已用掉的撤不回）"); return; }
      let 成 = 0, 败 = "";
      for (const 条 of 条集) {
        const 结 = await 后JSON("/撤回发言", { 发言ID: 条.ID });
        if (结.状态 === "ok") 成++; else 败 = 结.原因 || "服务端拒绝";
      }
      提示(`撤回：${成} 条已挂起` + (败 ? "，另有失败：" + 败 : "") + "。等插件把它从 Pi 的待发列表里摘掉。");
      await 重拉();
    }

    // 菜单项每次点开都照当下的状态现搭：能不能点、删除写着 #几、关闭要不要二次确认，
    // 全跟着选中项变，省掉一套「按钮状态同步」的活（旧项目 我的总结 编辑器同一套做法）。
    const 开菜单 = () => {
      const 尺 = 题钮.getBoundingClientRect();
      const 数 = 选中.size;
      弹菜单([
        { 名: "全选可见项", 动作: () => { 筛子().forEach((条) => 选中.add(String(条.ID))); 画(); } },
        { 名: "取消全选", 动作: () => { 选中.clear(); 画(); } },
        { 名: 数 ? `转成总结 ${数} 条` : "转成总结", 灰: 数 === 0,
          说明: "只写 总结=1，一个状态都不碰：这句照样能再发、也留在时间线里，只是从此在「我的总结」里一眼找得回来",
          动作: () => { void 批量("/收为总结", null, "标记"); } },
        { 名: 数 ? `取消标记 ${数} 条` : "取消标记", 灰: 数 === 0,
          说明: "从「我的总结」里摘掉，回到普通发言。要丢掉它：先取消标记，再点下面的「删除」",
          动作: () => { void 批量("/取消总结", null, "取消标记"); } },
        { 名: 数 ? `撤回 ${数} 条` : "撤回", 灰: 数 === 0,
          说明: "只有还没被 Pi 用掉的撤得回；撤成功后原文放回发言框",
          动作: () => { void 撤回所选(); } },
        // 界面上叫「删除」，走的就是 /作废发言（状态→0）。★这层映射只有这一处，别再新增第二颗钮。
        { 名: 数 ? `删除 ${数} 条` : "删除", 灰: 数 === 0, 危险: true, 确认: "再点一次真删除",
          说明: "等同于从没说过（字仍留在库里，不发 DELETE）。标记过的挡在门外，先取消标记",
          动作: () => { void 批量("/作废发言", null, "删除"); } },
        { 名: "关闭", 动作: 关层 },
      ], 尺.left, 尺.bottom + 4, 题钮);
    };
    题钮.addEventListener("click", 开菜单);
    搜.addEventListener("input", 画);
    [我看, 钦看, 撤看].forEach((框) => 框.addEventListener("change", 画));

    画();
  }

  // ── 我的发言（台账）：只回我说的、还没作废的。两个入口共用这一张表 ──────────────
  //
  // 口径全在服务端 我的发言.go，两个入口只差一根轴（老板 2026-11-28 定）：
  //   左栏那一行 → 范围="会话"，只拿那一个会话里的（会话ID 不传则服务端自己取选中那一行）；
  //   发言框「+」 → 范围="全部"，不限会话＝我在这个库里说过的全部。
  // ★不再走 /增量：那是滚屏追赶的游标口径（还额外按顶栏主题筛），拿它当「我全部的发言」会
  //   悄悄把范围换成「当前这一档」，而且「我说的」是前端拿 用户ID>0 筛的，早晚跟服务端判歪。
  //   现在服务端回什么就摆什么。作废(0) 与 撤回中(-1) 服务端已挡在门外，所以这里没有「只看可撤回」
  //   那个勾；但勾选＋四个动作留着：看自己说过的话就是要动手（钦定／取消钦定／撤回／作废）。
  // ★下面那份工具箱与 开主题发言 里那份同构（那一项现在只剩「撤回发言」在用），改动两处一起看。
  async function 开发言台账(范围, 会话ID, 会话名) {
    const 层 = 取("查看层");
    if (!层) return;
    // 从总结编辑器跳过来时先卸掉它那个 Ctrl+S（同 开我的总结 那一手）：层还开着，不卸的话
    // 在这张列表里按 Ctrl+S 会把编辑器留下的旧正文又存一遍。
    if (关层.按键卸载) { 关层.按键卸载(); 关层.按键卸载 = null; }
    层.replaceChildren();
    层.hidden = false;
    状态.层开着 = true;

    const 栏 = document.createElement("div"); 栏.className = "查看栏";
    const 题钮 = document.createElement("button"); 题钮.className = "查看题钮"; 题钮.type = "button";
    const 题名 = document.createElement("span"); 题名.className = "题名";
    题名.textContent = "我的发言 ▾";
    题钮.appendChild(题名);
    const 搜 = document.createElement("input"); 搜.className = "查看搜"; 搜.type = "search";
    搜.placeholder = "在本批正文里找（就地筛，不再问服务端）";
    const 只看钦 = document.createElement("label"); 只看钦.className = "发勾";
    const 钦看 = document.createElement("input"); 钦看.type = "checkbox";
    只看钦.append(钦看, document.createTextNode("只看已钦定"));
    const 计数 = document.createElement("span"); 计数.className = "查看计数";
    // 题名后面这颗就是老板 12-03 点名的那颗：勾完→点它→挑一档主题，一步落库。
    // 文本固定四个字、不随勾选变长（他说要节约空间，后面还要摆东西），没勾就在点了告诉他。
    const 收钮 = document.createElement("button"); 收钮.className = "查看钮"; 收钮.type = "button";
    收钮.textContent = "收为总结";
    收钮.title = "把勾中的每条都收成一份我的总结：总结=1，并归到你挑的那档主题（图顺手归档进附件仓库）";
    栏.append(题钮, 收钮, 搜, 只看钦, 计数);
    加层关(栏);

    const 体 = document.createElement("div"); 体.className = "查看体";
    层.append(栏, 体);

    let 全 = [];
    const 选中 = new Set();

    async function 重拉() {
      选中.clear();
      const 结 = await 后JSON("/我的发言", { 范围: 范围, 会话ID: 会话ID || 0, 上限: 500 });
      if (结.状态 !== "ok") {
        计数.textContent = "捞不到：" + (结.原因 || "服务端拒绝");
        题名.textContent = "我的发言 ▾";
        体.replaceChildren();
        const 空 = document.createElement("div"); 空.className = "查空";
        空.textContent = 结.原因 || "服务端没回话";
        体.appendChild(空);
        return;
      }
      全 = 结.发言 || [];
      // 题名只留「我的发言 ▾」（老板 12-03：题名那一长串太吃宽度，要腾位置摆钮）；范围与条数进悬停。
      题钮.title = 范围 === "全部"
        ? `全部会话里我说过的话，共 ${全.length} 条 ▸ 点开是菜单（标记/删除/撤回都在那儿）`
        : `会话#${结.会话ID} ${会话名 || ""} 里我说过的话，共 ${全.length} 条 ▸ 点开是菜单`;
      画();
    }

    const 筛子 = () => {
      const 词 = 搜.value.trim();
      return 全.filter((条) =>
        (!钦看.checked || Number(条.总结) === 1) &&
        (!词 || String(条.内容 || "").includes(词)));
    };

    function 画() {
      const 现 = 筛子();
      体.replaceChildren();
      计数.textContent = `显示 ${现.length} / ${全.length} · 已勾 ${选中.size}`;
      if (现.length === 0) {
        const 空 = document.createElement("div"); 空.className = "查空";
        空.textContent = 范围 === "全部"
          ? "没找到你还没删除的发言（换个勾或清空搜索框再试试）"
          : "这个会话里没找到你还没删除的发言（换个勾或清空搜索框再试试）";
        体.appendChild(空);
        return;
      }
      现.forEach((条) => {
        const 块 = document.createElement("div");
        块.className = "发言文 我" + (Number(条.总结) === 1 ? " 已钦" : "");
        const 勾 = document.createElement("input");
        勾.type = "checkbox"; 勾.className = "查选"; 勾.checked = 选中.has(String(条.ID));
        勾.title = "勾上才能标记／取消标记／删除／撤回";
        勾.addEventListener("change", () => {
          const 键 = String(条.ID);
          if (勾.checked) 选中.add(键); else 选中.delete(键);
          计数.textContent = `显示 ${现.length} / ${全.length} · 已勾 ${选中.size}`;
        });
        // 一条只摆内容（老板 2026-12-15 令）。「可撤回」这类状态字也不摆——撤回那颗按钮自己会照
        // 条.可撤回 决定能不能点，界面上再摆一排字是重复；值本身由 挂定位 挂在块上，随时拿得到。
        挂定位(块, 条);
        const 正 = document.createElement("div"); 正.className = "发言正"; 正.textContent = 条.内容;
        块.append(勾, 正);
        体.appendChild(块);
      });
    }

    const 勾中 = () => 全.filter((条) => 选中.has(String(条.ID)));
    const 号集 = () => 勾中().map((条) => Number(条.ID));

    // 点「收为总结」的下一步就是「归到哪儿」（老板 12-03 定的手感）。两条规矩在服务端同一条 UPDATE 里落地：
    // ① 标总结与归档必须一趟，否则中间断掉就留下「在总结里、按主题却筛不出来」的孤儿；
    // ② ★只给原本没主题（主题ID=0）的那些条补档——原本归在哪档的，就还在哪档，这一趟抬不走它。
    // 主题清单拉一次就 caching 住：这张表不常开，不值得每点一次问一回。
    let 题单 = null;
    function 开主题菜单() {
      const 号 = 号集();
      if (号.length === 0) { 提示("先勾上至少一条，再点「收为总结」"); return; }
      if (!题单) {
        void 后JSON("/主题列表", {}).then((结) => { 题单 = 结.主题 || []; 开主题菜单(); });
        return;
      }
      const 项 = 题单.map((题) => ({
        名: 题.名称 || ("主题#" + 题.ID), 说明: `总结=1；原本没主题的归到本档（已有主题的不动）`,
        动作: () => { void 收(号, Number(题.ID)); },
      }));
      项.push({ 名: "未归档（不带主题）", 说明: "总结=1；原本没主题的定成未归档（已有主题的不动）", 动作: () => { void 收(号, 0); } });
      项.push({ 名: "不动原主题", 说明: "只写 总结=1，各条原本归哪儿就还在那儿", 动作: () => { void 收(号, -1); } });
      const 尺 = 收钮.getBoundingClientRect();
      弹菜单(项, 尺.left, 尺.bottom + 4, 收钮);
    }
    收钮.addEventListener("click", 开主题菜单);

    // 主题号 <0 就当这个参数没交（服务端保持各条原主题）；档名从本地那份清单里取，拼成人话报回去
    async function 收(号, 主题号) {
      const 参 = { 发言IDs: 号.join(",") };
      if (主题号 >= 0) 参.主题ID = String(主题号);
      const 结 = await 后JSON("/收为总结", 参);
      if (结.状态 !== "ok") { 提示("收为总结没成：" + (结.原因 || "服务端拒了")); return; }
      const 对 = 题单 ? 题单.find((题) => Number(题.ID) === 主题号) : null;
      const 档 = 主题号 < 0 ? "各条原主题" : (对 ? 对.名称 : "未归档");
      提示(`收为总结：勾了 ${号.length} 条，服务端实际改动 ${结.改动数} 条；没主题的归到「${档}」，原本有主题的保持原档（图也一并归档；列表已重拉）`);
      await 重拉();
    }

    // 批量动作只报服务端给的改动数（幂等重复点不会虚报），拉完必重拉：状态变了列表就得跟上。
    async function 批量(路径, 问句) {
      const 号 = 号集();
      if (号.length === 0) { 提示("先勾上至少一条"); return; }
      const 结 = await 后JSON(路径, { 发言IDs: 号.join(",") });
      if (结.状态 !== "ok") { 提示(问句 + "没成：" + (结.原因 || "服务端拒绝")); return; }
      // 同 主题发言 那处：办成了不摆话，重拉一次让人自己看见哪些没了（老板 2026-12-15 令）。
      // 但「一条都没动」是另一回事，必须吭声——不吭就是静默失败（等同骗人）。
      // /作废发言 的 SQL 带三道豁免：总结=1 动不了、状态 -1 撤回中动不了、状态 0 早删过的不重复动，
      // 所以勾一批里全是这几种时，服务端回 改动数=0，库里一个字没变。
      if (Number(结.改动数 || 0) === 0) {
        提示(问句 + "一条都没改动：勾的这些要么已钦定（要先取消标记），要么正在撤回中、要么早就删过了");
        await 重拉();
        return;
      }
      await 重拉();
    }

    async function 撤回所选() {
      const 条集 = 勾中().filter((条) => 条.可撤回);
      if (条集.length === 0) { 提示("勾的这些里没有还没被 Pi 用掉的才撤得回（已用掉的撤不回）"); return; }
      let 成 = 0, 败 = "";
      for (const 条 of 条集) {
        const 结 = await 后JSON("/撤回发言", { 发言ID: 条.ID });
        if (结.状态 === "ok") 成++; else 败 = 结.原因 || "服务端拒绝";
      }
      提示(`撤回：${成} 条已挂起` + (败 ? "，另有失败：" + 败 : "") + "。等插件把它从 Pi 的待发列表里摘掉。");
      await 重拉();
    }

    const 开菜单 = () => {
      const 尺 = 题钮.getBoundingClientRect();
      const 数 = 选中.size;
      弹菜单([
        { 名: "全选可见项", 动作: () => { 筛子().forEach((条) => 选中.add(String(条.ID))); 画(); } },
        { 名: "取消全选", 动作: () => { 选中.clear(); 画(); } },
        { 名: 数 ? `取消标记 ${数} 条` : "取消标记", 灰: 数 === 0,
          说明: "从「我的总结」里摘掉，回到普通发言。要丢掉它：先取消标记，再点下面的「删除」",
          动作: () => { void 批量("/取消总结", "取消标记"); } },
        { 名: 数 ? `撤回 ${数} 条` : "撤回", 灰: 数 === 0,
          说明: "只有还没被 Pi 用掉的才撤得回；撤成功后原文放回发言框",
          动作: () => { void 撤回所选(); } },
        // 界面上叫「删除」，走的就是 /作废发言（状态→0）。★跟上面那处同一个口径，别写成两种名字。
        { 名: 数 ? `删除 ${数} 条` : "删除", 灰: 数 === 0, 危险: true, 确认: "再点一次真删除",
          说明: "等同于从没说过（字仍留在库里，不发 DELETE）。标记过的挡在门外，先取消标记",
          动作: () => { void 批量("/作废发言", "删除"); } },
        { 名: "重拉一遍", 动作: () => { void 重拉(); } },
        { 名: "关闭", 动作: 关层 },
      ], 尺.left, 尺.bottom + 4, 题钮);
    };
    题钮.addEventListener("click", 开菜单);
    搜.addEventListener("input", 画);
    钦看.addEventListener("change", 画);

    计数.textContent = "正在从发言记录里捞…";
    await 重拉();
  }

  // 挂给 app.js：左栏那一行的菜单要调它（同 archive.js 的 开存档查看 那套挂法）。
  // 挂给 app.js：左栏那一行的菜单要调它（同 archive.js 的 开存档查看 那套挂法）。
  // 界面只递会话号，范围由这里定；拿不到的号交给服务端去挡。
  window.开我的发言 = (会话ID, 会话名) => 开发言台账("会话", 会话ID, 会话名);
  // 同一个口给命令面板（cmdpal.js 那条 /总结）：整块功能关在闭包里，外面进不来，
  // 照 开我的发言 的办法递一个出去（函数名同名，箭头里那份才是调用）。
  window.开我的总结 = () => { void 开我的总结(); };
  // 取这个会话里我说过的话（服务端新→旧）：「我的发言」这条口径（服务端 我的发言.go：
  //   用户ID=登录者 且 状态>0，作废与撤回中天然进不来）归本文件管，别人要就递口子，
  //   不许自己再拼一份 POST /我的发言（后JSON 在每个文件里各自有一份，本来就已经够抵了）。
  // 用 caller：发言框那条 ↑／↓ 翻历史（cmdpal.js）。
  window.取会话发言 = async (会话ID, 上限) => {
    const 结 = await 后JSON("/我的发言", { 范围: "会话", 会话ID: 会话ID || 0, 上限: 上限 || 60 });
    if (结.状态 !== "ok") throw new Error(结.原因 || "服务端拒绝");
    return 结.发言 || [];
  };

  // ── 我的总结：一张列表（点「+」→ 我的总结 就落在这儿）──────────────────────
  // 规则三条，都照着老板 2026-11-23 那句「以 排序 和 时间 排、能被选中、下面一排调整工具、
  // 双击或点打开才打开」来的：
  //   单击＝选中（**单选**，绿框那一行就是它）；双击或点「打开」才进编辑器——
  //   摆顺序的时候不该顺手把几千字全文拉下来；
  //   下排工具只动 排序 那一列：摆完把整列 ID 顺序交回 /总结排序，服务端照位置写号。
  // ★搜索中把四个移动钮灰掉并写明原因：搜索只是把没命中的藏起来，这时候移动等于拿
  //   「看得见的这一截」去重写整列的号，会把藏起来的那几份位置打乱——那是悄悄改坏数据。
  async function 开我的总结() {
    const 层 = 取("查看层");
    if (!层) return;
    // 从编辑器跳回来时先卸掉它那个 Ctrl+S：层还开着，不卸的话在列表里按 Ctrl+S 会把
    // 编辑器留下的那份旧正文又存一遍——那是"我没写它却自己变了"，最难查的一种。
    if (关层.按键卸载) { 关层.按键卸载(); 关层.按键卸载 = null; }
    层.replaceChildren();
    层.hidden = false;
    状态.层开着 = true;

    const 栏 = document.createElement("div"); 栏.className = "查看栏";
    const 题名 = document.createElement("span"); 题名.className = "题名"; 题名.textContent = "我的总结";
    const 搜 = document.createElement("input"); 搜.className = "查看搜"; 搜.type = "search";
    搜.placeholder = "搜标题与正文（服务端 LIKE，回车生效）";
    // 主题筛：只看某一档主题下的总结。顺序照全站——真主题在上，未归档垫底。
    // 它是**筛子**，不是归属框：归属（换主题）在编辑器里改，那儿有正文一起写回去。
    const 筛 = document.createElement("select"); 筛.className = "查看组";
    筛.title = "只看某一档主题（未归档在最后一项）。整列本来就是同主题聚在一起、未归档垫底；" +
      "有主题的档内只按 排序 排（改内容保存不跳序），未归档那档才看时间新旧。" +
      "选中后上下挪只在本档内动，落库交的是整列顺序，别档位置不动";
    const 计数 = document.createElement("span"); 计数.className = "查看计数";
    栏.append(题名, 搜, 筛, 计数);
    加层关(栏);

    const 体 = document.createElement("div"); 体.className = "查看体";
    const 列 = document.createElement("div"); 列.className = "总列";
    体.appendChild(列);

    const 排 = document.createElement("div"); 排.className = "工排";
    // 说句 只装一闪而过的短反馈（「顺序已存」「已经是这一档第一条了」）：挪完钮不给回响，人不知道成了没。
    // 原先那句「搜正文时…摆不了整列」的长说明已按老板令永久删除；手机上连这几句短反馈也不占位置（见 app.css）。
    const 说句 = document.createElement("span"); 说句.className = "说句";
    const 造 = (文, 说, 动作) => {
      const 钮 = document.createElement("button");
      钮.type = "button"; 钮.className = "发钮"; 钮.textContent = 文; 钮.title = 说;
      钮.addEventListener("click", 动作);
      排.appendChild(钮);
      return 钮;
    };
    // 勾集：每行左边那颗勾的集合（键是发言记录号）。**删除只认它**——没勾上就等于没选中，
    // 一颗钮也不该动（老板 2026-12-15 令：有了选择对象才能删除）。
    const 勾集 = new Set();
    // 「全选」框（老板 2026-12-15 令：摆在 ↑上移 左边）：它管的对象就是每行那颗勾，全勾／全松。
    const 全选架 = document.createElement("label"); 全选架.className = "发勾";
    const 全选 = document.createElement("input"); 全选.type = "checkbox";
    全选架.append(全选, document.createTextNode("全选"));
    全选.title = "把当前筛出来的每一行都勾上／全松开（删除只作用在勾上的那些行上）";
    排.insertBefore(全选架, 排.firstChild);
    const 上钮 = 造("↑ 上移", "把单击高亮那条往上挪一格（只改 排序 那一列；行上的勾是给「删除」的）", () => void 挪("上"));
    const 下钮 = 造("↓ 下移", "把单击高亮那条往下挪一格", () => void 挪("下"));
    const 顶钮 = 造("置顶", "把高亮那条摆到第一位", () => void 挪("顶"));
    const 底钮 = 造("置底", "把高亮那条摆到最后一位", () => void 挪("底"));
    const 开钮 = 造("打开", "进编辑器（打开单击高亮的那一行，跟双击它一样）", () => { if (挑) void 开总结编辑(挑); });
    造("新建", "起一份空白页（回来它就排在最前：排序=0、时间最新）", () => void 开总结编辑(0));
    const 摘钮 = 造("取消标记", "把单击高亮的那一份摘回普通发言：字一个没少。要彻底丢掉，勾上行再点旁边的「删除」",
      () => void 摘选中());
    // 「删除」（老板 2026-12-15 令：摆 取消标记 右边，后台就是作废）。
    const 删钮 = 造("删除", "只删**勾上的那些行**（没勾就点不动）：等同从没说过（库里 状态→0，行与字留着，界面上没有恢复入口）。\n"
      + "先摘掉钦定标记才能作废——/作废发言 对 总结=1 的行是豁免的，直接作废一条都动不了",
      () => void 删选中());
    删钮.disabled = true;
    const 删armed = { 刻: 0 };
    const 关钮 = 造("关闭", "关掉这一层，回聊天室", 关层);
    排.insertBefore(说句, 关钮);
    层.append(栏, 体, 排);

    // 初值 = 那个唯一的主题意图（与编辑器同一个），**不去跟顶栏**：顶栏是聊天那边在看什么，
    // 这儿是"我摆总结、写总结归哪一档"，两处必须一致——否则我选过的主题一进列表就变成了没选。
    // 真要全列出来，自己点「全部主题」：那是少数纠错（搞错归档档、忘了入主题找不着）。
    let 列表 = [], 主题清单 = [], 主题筛 = 读归属(), 挑 = 0, 忙 = false, 摘armed = 0;
    const 认 = (项) => 项 ? (String(项.标题 || "").trim() || String(项.摘要 || "").trim() || "（空）") : "（没选中）";
    const 挑中 = () => 列表.find((项) => Number(项.ID) === 挑) || null;
    const 在搜 = () => 搜.value.trim() !== "";
    // ★能不能摆顺序，分的不是「筛没筛」，而是**手里有没有整列**（老板 11-23 纠正了我这条判断）：
    //   主题筛是本地筛，整列就在 列表 里 —— 能摆，同主题的每一条都能上下动，只是在这一段里挪；
    //   搜正文是服务端 LIKE，回来的只有命中的那几条 —— 摆不了，重写会把没露面的那几份踩平。
    const 能摆 = () => !在搜() && 列表.length > 0;
    const 有筛 = () => 在搜() || 主题筛 !== "";
    // ★这一段 = 与选中那条**同一档（同主题ID）**、且没被搜索藏起来的行。
    //   排序 是「档内」的键（第一键是聚档：同主题在一起、未归档自成一档垫底），跨档挪是不动的
    //   ——服务端不会因为串里谁在前就去改谁的 主题ID。所以这里按档切段，不让人白点一下。
    //   位 取的是**整列**里的下标：落库交的是整列顺序，没显示的那些原样跟在串里。
    const 这一段 = () => {
      const 中 = 挑中();
      if (!中) return [];
      const 档 = Number(中.主题ID || 0);
      return 列表.map((项, 位) => ({ 项, 位 }))
        .filter((格) => 筛中(格.项) && Number(格.项.主题ID || 0) === 档);
    };
    const 筛中 = (项) => 主题筛 === "" || Number(项.主题ID || 0) === Number(主题筛);

    function 画筛() {
      筛.replaceChildren();
      const 加 = (值, 文) => {
        const 顶 = document.createElement("option");
        顶.value = 值; 顶.textContent = 文;
        筛.appendChild(顶);
      };
      加("", `全部主题（${列表.length}）`);
      主题清单.forEach((题) => {
        const 几 = 列表.filter((项) => Number(项.主题ID || 0) === Number(题.ID)).length;
        加(String(题.ID), `${题.名称}（${几}）`);
      });
      加("0", `未归档（${列表.filter((项) => !Number(项.主题ID)).length}）`); // 全站统一：未归档垫底
      筛.value = 主题筛;
    }

    function 画() {
      列.replaceChildren();
      列表.forEach((项, 位) => {
        if (!筛中(项)) return; // 位 取的是整列里的位置：「第 N 位」就是它的 排序，筛子不该改号
        const 行 = document.createElement("div");
        行.className = "总行" + (Number(项.ID) === 挑 ? " 选中" : "");
        // ★老板 2026-12-06 定（我第一次搞反了）：**屏幕上留标题**，把那一长串元信息折进提示泡。
        //   认一份总结靠的是标题；「第几位 · #号 · 字数 · 主题 · 时间」只在核对时才用，
        //   所以它进 title（鼠标停一会儿／手机长按就出全文，一个字不丢），省下那一行给列表本身。
        const 元信息 = `第 ${位 + 1} 位 · #${项.ID} · ${项.字数} 字` +
          (Number(项.主题ID) > 0 ? ` · 主题#${项.主题ID}` : " · 未归档") +
          (Number(项.会话ID) > 0 ? ` · 会话#${项.会话ID}` : " · 不带会话") + ` · ${时刻(项.时间)}`;
        const 题 = document.createElement("div"); 题.className = "总摘";
        题.textContent = 认(项);
        // 行左边那颗勾：它才是「全选」与「删除」的作用对象。点勾不许顺带把整行选中（两回事）。
        const 勾 = document.createElement("input");
        勾.type = "checkbox"; 勾.className = "总勾"; 勾.checked = 勾集.has(String(项.ID));
        勾.title = "勾上＝列入「删除」的对象";
        勾.addEventListener("click", (事) => 事.stopPropagation());
        勾.addEventListener("change", () => {
          const 键 = String(项.ID);
          if (勾.checked) 勾集.add(键); else 勾集.delete(键);
          画();
        });
        行.append(勾, 题);
        行.title = `${元信息}\n单击高亮（上移/置顶/打开/取消标记 认它）；双击打开；勾上框＝列入「删除」对象`;
        行.addEventListener("click", () => { 挑 = Number(项.ID); 画(); });
        行.addEventListener("dblclick", () => { 挑 = Number(项.ID); void 开总结编辑(挑); });
        列.appendChild(行);
      });
      const 筛出们 = 列表.filter(筛中);
      const 显 = 筛出们.length;
      // ★看不见的勾就地松开：切了主题筛／换了搜索词，那些行根本没画出来，留着勾就是"屏上看不见、
      //   一删却会中"。宁可让人重勾一遍，也不能删他没看见的东西。
      筛出们.forEach((项) => { if (!Number(项.ID)) 勾集.delete(String(项.ID)); });
      const 还在 = new Set(筛出们.map((项) => String(项.ID)));
      [...勾集].forEach((键) => { if (!还在.has(键)) 勾集.delete(键); });
      if (显 === 0) {
        const 空 = document.createElement("div"); 空.className = "查空";
        空.textContent = 有筛()
          ? "这一筛没有。两种放开法：主题筛点回「全部主题」（搞错了归档档、忘了入主题时靠这个找），或清空搜索框"
          : "一份都还没有。发言里挑一句「标记为总结」，或点下面的「新建」直接写一份";
        列.appendChild(空);
      }
      计数.textContent = `共 ${列表.length} 份` + (有筛() ? ` · 筛出 ${显}（点下拉可放回全部主题）` : "") +
        (挑 ? ` · 高亮 #${挑}` : " · 未高亮") + (勾集.size ? ` · 已勾 ${勾集.size}` : "");
      // 全选框照当下真实状态回显：筛出的行全勾上才算勾；一个没勾就松开
      全选.checked = 显 > 0 && [...勾集].every((键) => 还在.has(键)) && 勾集.size === 显;
      删钮.disabled = 勾集.size === 0 || 忙;
      const 有 = 挑中() !== null;
      [上钮, 下钮, 顶钮, 底钮].forEach((钮) => { 钮.disabled = !有 || 忙 || !能摆(); });
      开钮.disabled = !有;
      摘钮.disabled = !有 || 忙;
      const 段 = 这一段();
      const 序 = 段.findIndex((格) => Number(格.项.ID) === 挑);
      const 档名 = 主题筛 === "" ? "同档" : "本档";
      // 有主题的档只认 排序（改内容保存把 时间 顶到当前也不跳——老板 11-23 点名要的）；
      // 只有未归档那一档才轮到「时间新旧」当第二键。文案跟着选中那条所在的档走。
      const 档内说 = Number((挑中() || {}).主题ID || 0) > 0
        ? "档内只认 排序，改了内容保存也不会跳序"
        : "未归档这一档按 排序 → 时间新旧";
      // ★老板 2026-12-06 令：这一排只留按钮，操作说明整句撤掉（手机上白吃掉半屏）。
      //   原先「搜索时摆不了整列」是靠一句字说的——改成把四个挪钮直接摁灰：不写字也说清，
      //   而且比字更准：摁住的就是不能按的那几个。每颗钮的 title 仍带着各自的说明，悬停能看。
      [上钮, 下钮, 顶钮, 底钮].forEach((钮) => { 钮.disabled = 在搜(); });
    }

    async function 拉() {
      const 结 = await 后JSON("/总结列表", { 关键词: 搜.value.trim(), 上限: 500 });
      if (结.状态 !== "ok") {
        计数.textContent = "列表拉不下来：" + (结.原因 || "服务端拒绝");
        列表 = []; 列.replaceChildren();
        return;
      }
      列表 = 结.总结 || [];
      主题清单 = 结.主题 || [];
      if (挑 && !挑中()) 挑 = 0; // 选中的那份被摘了标记／删掉了：就地丢掉选中，不摆一条不在名单里的
      // "0"＝未归档，永远是个合法的档（它不在主题清单里，别把它当成"那档没了"打回全部）；
      // 真主题被删了才回落到「全部主题」，否则一筛就空，看着像没数据。
      if (主题筛 !== "" && 主题筛 !== "0" && !主题清单.some((题) => String(题.ID) === 主题筛)) 主题筛 = "";
      画筛();
      画();
    }

    // 挪：在**当前筛出来的这一段**里挪（同主题里每条都能上下动；置顶/置底＝挪到本段头/尾），
    // 但落库交的是**整列**顺序——没露面的那几份按原样跟在串里，位置一个不动。
    // 本地先按摆好的样子画出来，服务端点头后重拉一遍为准。
    async function 挪(向) {
      if (!能摆()) { 提示("搜正文的时候摆不了：清空搜索框（那会儿手里只有命中的那几份，没有整列）"); return; }
      const 段 = 这一段();
      const 序 = 段.findIndex((格) => Number(格.项.ID) === 挑);
      if (序 < 0) { 提示("先单击一行让它高亮（行上勾的框只给「删除」用，挪顺序不认勾）"); return; }
      const 位 = 段[序].位;
      const 到 = 向 === "上" ? (序 > 0 ? 段[序 - 1].位 : -1)
        : 向 === "下" ? (序 < 段.length - 1 ? 段[序 + 1].位 : -1)
        : 向 === "顶" ? 段[0].位 : 段[段.length - 1].位;
      if (到 < 0 || 到 === 位) {
        说句.textContent = (向 === "上" || 向 === "顶" ? "已经是这一档的第一条了" : "已经是这一档最后一条了")
          + "（排序 是档内的键；要换档去编辑器里改归属）";
        return;
      }
      if (忙) return;
      const 新列 = 列表.slice();
      const [那条] = 新列.splice(位, 1);
      新列.splice(到, 0, 那条);
      忙 = true; 列表 = 新列; 画();
      const 结 = await 后JSON("/总结排序", { 顺序: 列表.map((项) => Number(项.ID)).join(",") });
      if (结.状态 !== "ok") 提示("顺序没存上：" + (结.原因 || "服务端拒绝"));
      else 说句.textContent = "顺序已存（整列按当下顺序重写过一遍）";
      await 拉(); // 排序号是服务端写的，以它为准
      忙 = false;
    }

    // 危险项照旧版的规矩：第一下只变字，1.5 秒内再点一下才真做。
    // 所选号：**只认勾上的那些行**（老板 2026-12-15 令：有了选择对象才能删除）。
    // 顺序照 列表 走，不照 Set 的插入顺序——交出去的号稳，日志也好对。
    const 所选号 = () => 列表.filter((项) => 筛中(项) && 勾集.has(String(项.ID))).map((项) => Number(项.ID));

    // 删选中：界面上叫删除，后台是作废（状态→0，行与字留着）。**不可逆**——全库没有任何把发言状态
    //   从 0 改回 >0 的代码，界面上也没有恢复入口，所以手势照 摘选中：1.5 秒内点两下才算数。
    // ★必须两趟，顺序不能反：/作废发言 的 SQL 带 AND 总结=0，总结列表里每一条都是 总结=1，
    //   直接作废就是一条都动不了（2026-12-15 读 发言状态.go:618 撞实的）。所以先 /取消总结 解掉豁免。
    async function 删选中() {
      const 号们 = 所选号();
      if (号们.length === 0) { 提示("先勾上至少一行（行左边那颗框），或点「全选」把筛出的都勾上"); return; }
      if (忙) return;
      if (Date.now() - 删armed.刻 > 1500) {
        删armed.刻 = Date.now();
        删钮.textContent = "再点一次真删除"; 删钮.classList.add("危险");
        setTimeout(() => { 删钮.textContent = "删除"; 删钮.classList.remove("危险"); }, 1600);
        return;
      }
      删armed.刻 = 0; 删钮.textContent = "删除"; 删钮.classList.remove("危险");
      const 串 = 号们.join(",");
      忙 = true;
      const 摘 = await 后JSON("/取消总结", { 发言IDs: 串 });
      if (摘.状态 !== "ok") {
        提示("删除没成：" + (摘.原因 || "服务端拒绝"));
        忙 = false; await 拉(); return;
      }
      const 删 = await 后JSON("/作废发言", { 发言IDs: 串 });
      if (删.状态 !== "ok") {
        // 第一趟已经落了：这份现在是「没钦定的普通发言」，字一个没少，在「我的发言」里看得见。
        提示("标记已摘、但没删成：" + (删.原因 || "服务端拒绝") + "（这份回到「我的发言」，字没丢）");
        忙 = false; await 拉(); return;
      }
      if (Number(删.改动数 || 0) === 0) {
        提示("删除一条都没改动（勾了 " + 号们.length + " 条）：要么正在撤回中、要么早就删过了");
        忙 = false; await 拉(); return;
      }
      说句.textContent = ""; // 不报"删了哪几条"（老板 2026-12-15 令）：重拉完自己看得见，消失的就是删掉的
      // 勾集与「全选」框都不用手动清：那几条从列表里没了之后，画() 会把看不见的勾就地松开
      忙 = false; await 拉();
    }

    // 「全选」＝把当前筛出来的每一行都勾上／全松开（作用对象就是每行那颗勾）
    全选.addEventListener("change", () => {
      勾集.clear();
      if (全选.checked) 列表.filter(筛中).forEach((项) => 勾集.add(String(项.ID)));
      画();
    });

    async function 摘选中() {
      const 项 = 挑中();
      if (!项 || 忙) return;
      if (Date.now() - 摘armed > 1500) {
        摘armed = Date.now();
        摘钮.textContent = "再点一次真取消";
        setTimeout(() => { 摘钮.textContent = "取消标记"; }, 1600);
        return;
      }
      摘armed = 0; 摘钮.textContent = "取消标记";
      忙 = true;
      const 结 = await 后JSON("/取消总结", { 发言IDs: String(项.ID) });
      if (结.状态 !== "ok") 提示("摘不掉：" + (结.原因 || "服务端拒绝"));
      else 提示(`#${项.ID}「${认(项).slice(0, 20)}」已取消标记，回到发言台账（要丢掉去「我的发言」里删除）`);
      await 拉();
      忙 = false;
    }

    搜.addEventListener("keydown", (事) => {
      if (事.key === "Enter" && !事.isComposing) { 事.preventDefault(); void 拉(); } // 输入法选词那一下不算回车
    });
    搜.addEventListener("input", () => { if (!搜.value.trim()) void 拉(); });
    筛.addEventListener("change", () => {
      主题筛 = 筛.value;
      if (主题筛 !== "") 写归属(主题筛); // 「全部主题」是临时放开，不该把记忆擦成"我没档"
      画();
    }); // 只换显示，库里一个字不动
    await 拉();
  }

  // ── 我的总结 编辑器：一份份存服务端（发言记录 里的总结行），随时挑回来接着改 ──
  // 复用 #查看层：它已经是「盖在滚动屏之上的独立一层」，关掉即回原位、不碰时间线；
  // 两个浮层不可能同时开着（互相 replaceChildren），这正是想要的行为。
  async function 开总结编辑(起始号) {
    const 层 = 取("查看层");
    if (!层) return;
    层.replaceChildren();
    层.hidden = false;
    状态.层开着 = true;

    const 栏 = document.createElement("div"); 栏.className = "查看栏";
    const 题钮 = document.createElement("button"); 题钮.className = "查看题钮"; 题钮.type = "button";
    const 题名 = document.createElement("span"); 题名.className = "题名";
    题名.textContent = "我的总结 ▾";
    题钮.appendChild(题名);
    const 回钮 = document.createElement("button"); 回钮.className = "查看钮"; 回钮.type = "button";
    回钮.textContent = "← 列表";
    回钮.title = "回那份列表去挑别的需求（有没存的改动会先挡住，不让人默默丢字）";
    // 主题框是「这份的归属」，不是筛子：保存时随正文一起写回去，所以在这儿就能换主题。
    const 主 = document.createElement("select"); 主.className = "查看组";
    主.title = "这份归到哪个主题；换好点「保存」就改过去（0＝不带主题）";
    const 计数 = document.createElement("span"); 计数.className = "查看计数";
    const 贴图钮 = document.createElement("button"); 贴图钮.className = "查看钮"; 贴图钮.type = "button";
    贴图钮.textContent = "贴图";
    const 改钮 = document.createElement("button"); 改钮.className = "查看钮"; 改钮.type = "button";
    改钮.textContent = "改文字";
    // 链到某一份总结：从清单里挑一份，把 [标题](总结:ID) 插到光标处（渲染出来就是一颗能点开的文字按钮）。
    const 链钮 = document.createElement("button"); 链钮.className = "查看钮"; 链钮.type = "button";
    链钮.textContent = "链到总结";
    链钮.title = "指一份自己写过的总结进来，写出来就是能点开的链接（绑发言记录号，改标题不断链）";
    // 串着看另一份时用来回头的那颗：平时藏着，只有真从别处点过来才亮（见 画回退）。
    const 上钮 = document.createElement("button"); 上钮.className = "查看钮"; 上钮.type = "button";
    上钮.style.display = "none";
    栏.append(回钮, 上钮, 题钮, 主, 计数, 贴图钮, 链钮, 改钮);
    // 包一层箭头而不是直接传 关本层：它排在下面（要用到 载入 后才能定下来的 底稿），
    // 这一行执行时那个 const 还没初始化，直接传标识符就是 TDZ 当场报错。
    加层关(栏, () => 关本层());

    const 体 = document.createElement("div"); 体.className = "查看体";
    const 单 = document.createElement("div"); 单.className = "总单列";
    const 题 = document.createElement("input"); 题.className = "总结题"; 题.type = "text";
    题.placeholder = "标题（列表里认一份总结用的那行字；留空就拿正文第一行摆）";
    const 正文 = document.createElement("textarea"); 正文.className = "总结文";
    正文.placeholder = "在这儿写。图直接 Ctrl+V 或拖进来，就配在光标那一处。";
    正文.spellcheck = false;
    正文.hidden = true; // 打开先当文章看；改字才切进纯文本
    // 挂给 attach.js 的接口标：粘贴落在谁身上，图就归谁（它只认这个标，不认样式类名）
    正文.dataset.贴图目标 = "总结";
    // 文章态：同一个框的另一面，渲染完的图文混排（图就长在文字中间）
    const 文章 = document.createElement("div"); 文章.className = "总结文章";
    文章.tabIndex = -1; // 阅读态也得能接住 Ctrl+V（那时插入点是文末）
    文章.dataset.贴图目标 = "总结";
    let 文章态 = true;
    const 图选 = document.createElement("input"); 图选.type = "file"; 图选.accept = "image/*"; 图选.multiple = true; 图选.style.display = "none";
    const 文框 = document.createElement("div"); 文框.className = "总结文框";
    文框.append(正文, 文章);
    // 标题行右边那一格就是页内查找。命名带「找」字：顶栏那颗回退钮已经叫 上钮 了。
    const 题行 = document.createElement("div"); 题行.className = "题行";
    const 找架 = document.createElement("div"); 找架.className = "页搜";
    const 词 = document.createElement("input"); 词.className = "页搜字"; 词.type = "text";
    const 找数 = document.createElement("span"); 找数.className = "页搜数";
    const 找上钮 = document.createElement("button"); 找上钮.className = "页搜钮"; 找上钮.type = "button"; 找上钮.textContent = "▲";
    const 找下钮 = document.createElement("button"); 找下钮.className = "页搜钮"; 找下钮.type = "button"; 找下钮.textContent = "▼";
    const 找清钮 = document.createElement("button"); 找清钮.className = "页搜钮"; 找清钮.type = "button"; 找清钮.textContent = "✕";
    词.placeholder = "在这份里找…";
    词.title = "只在**当前这一份**的正文里找（顶上列表那颗搜的是全库标题＋内容，两回事）。回车下一处，Shift+回车 上一处，Esc 清掉";
    找上钮.title = "上一处（Shift+回车）"; 找下钮.title = "下一处（回车）"; 找清钮.title = "清掉搜索词";
    找架.append(词, 找数, 找上钮, 找下钮, 找清钮);
    题行.append(题, 找架);
    单.append(题行, 文框, 图选);
    体.appendChild(单);
    层.append(栏, 体);

    let 号 = 0;
    let 底稿 = { 题: "", 文: "", 主: 0 };

    // ── 串着看：点进来的路要能退回去 ──────────────────────────────────
    // ★不走 URL 就没有浏览器后退键可用（老板 2026-12-07：地址栏只留 http://IP:端口，不做地址栏直达），
    //   所以这条路自己记一笔：进下一份时把来路压进去，顶上那颗「← 回到」点一下就回去。
    const 来源栈 = [];
    const 栈顶限 = 10; // A→B→A→B 互相指来指去，不该把这条栈套穿
    // 「改动还没存」这句以前只是画态／提示一句就 return——字面上让人「先保存或丢掉」，
    // 手还得自己去找那颗保存钮。现在换成 问存否 那张弹层，下面直接给三颗钮（老板 2026-12-14 定）。

    async function 进总结(目标) {
      const 来路 = { 号: 号, 题: (题.value || "（无题）").slice(0, 24) };
      await 载入(目标);
      // 拉不下来时 载入 不动 号（它只在确认拿到之后才改）——回不来就别压一条假来路进去。
      if (号 !== 目标) return;
      来源栈.push(来路);
      if (来源栈.length > 栈顶限) 来源栈.shift();
      画回退();
    }
    function 画回退() {
      if (!来源栈.length) { 上钮.style.display = "none"; return; }
      const 顶 = 来源栈[来源栈.length - 1];
      上钮.textContent = "← 回到 " + 顶.题;
      上钮.title = "回到上一份总结（#" + 顶.号 + "）";
      上钮.style.display = "";
    }
    // 回退也是一次换屏，只拦真会被冲掉的标题与正文（字脏）。问一句之后要不要真走，交弹层那颗钮决定。
    const 回到顶上 = async () => {
      const 顶 = 来源栈[来源栈.length - 1];
      await 载入(顶.号);
      if (号 === 顶.号) 来源栈.pop(); // 回不去（那份被删了／读不动）就把它留在栈上，别假装回去了
      画回退();
    };
    上钮.onclick = async () => {
      if (!来源栈.length) return;
      if (字脏()) { 问存否(回到顶上); return; }
      await 回到顶上();
    };
    let 忙 = false;

    // 标题与主题都进脏判：两个都是保存时要一起写回去的字段（老板 11-23 定），
    // 换了不存就是改动，不拦住会让人默默丢标题、丢归属。
    // 图先在这里声明：画态 要报图数，声明排在它后面就是拿调用顺序碰运气（let 撞上就是 TDZ 直接报错）
    let 图们 = []; // [{键, 文件, 名, 字节, URL, 号, 状态:'传中'|'就绪'|'失败', 说明, 归档}]
    let 图序 = 0;

    const 脏 = () => 题.value !== 底稿.题 || 正文.value !== 底稿.文 || Number(主.value) !== 底稿.主;
    // 拦换屏只看真会被冲掉的那两项：标题与正文。归属那一档由 读归属() 记着（它本来就是「下次进来还是它」），
    // 换屏冲不掉它 → 拿它拦人等于白添堵：实测人打开一份什么都没动，点链接就被「改动还没存」挡在门外。
    const 字脏 = () => 题.value !== 底稿.题 || 正文.value !== 底稿.文;
    const 画态 = (尾) => {
      const 头 = 号 ? `#${号}` : "新的一份";
      const 归 = Number(主.value) > 0 ? ` · 主题#${主.value}` : " · 未归档";
      const 归变 = Number(主.value) !== 底稿.主;
      const 字变 = 题.value !== 底稿.题 || 正文.value !== 底稿.文;
      // 只动了归属时别只写个笼统的「未保存」——那正是刚才让人反复重选的那一下，要说透。
      const 态 = 脏() ? (归变 && !字变 ? "归属待保存（选择已记住，下次进来还是它）" : "未保存") : "已存";
      const 图数 = 图们.length ? ` · ${图们.length} 图` : ""; // 一眼看出这份带不带图（没图时不添噪音）
      计数.textContent = `${头}${归} · ${[...正文.value].length} 字${图数} · ${态}${尾 ? " · " + 尾 : ""}`;
    };
    const 画主题 = (主题们) => {
      const 现 = Number(主.value) || 0;
      主.replaceChildren();
      // 真主题在上，未归档垫底（与顶栏 主题选择 同一顺序，全站一样）。
      (主题们 || []).forEach((题) => {
        const 顶二 = document.createElement("option");
        顶二.value = String(题.ID); 顶二.textContent = 题.名称;
        主.appendChild(顶二);
      });
      const 底 = document.createElement("option"); 底.value = "0"; 底.textContent = "未归档";
      主.appendChild(底);
      // <select> 赋一个列表里没有的 value 是默不作声地变成空串：主题被删了或清单拉短了，
      // 归属就会「看起来是不带主题」。就地补一个占位项，把真号显出来，宁可写着 #号 也不进默。
      if (现 > 0 && ![...主.options].some((o) => o.value === String(现))) {
        const 补 = document.createElement("option");
        补.value = String(现); 补.textContent = `主题#${现}（已不在主题列表里）`;
        主.appendChild(补);
      }
      主.value = String(现);
    };

    async function 拉列表() {
      const 结 = await 后JSON("/总结列表", { 上限: 500 });
      if (结.状态 !== "ok") { 计数.textContent = "列表拉不下来：" + (结.原因 || "服务端拒绝"); return; }
      画主题(结.主题 || []);
    }

    async function 载入(新号) {
      if (新号 === 0) {
        号 = 0; 题.value = ""; 正文.value = "";
        // 新建这份的归属：用记住的那一档（上次选过的），没有才落回未归档。
        // 新建这份的归属 = 那个唯一值（选过一次就一直是它）。那档被删了才落回清单里选得上的。
        const 记 = 读归属();
        if ([...主.options].some((顶) => 顶.value === 记)) 主.value = 记;
        底稿 = { 题: "", 文: "", 主: Number(主.value) || 0 };
        图们 = []; 画文章(); 看文章(true); // 新的一份不该带着上一份的图
        画态(); 题.focus();
        return;
      }
      const 份 = await 后JSON("/总结读取", { 总结ID: 新号 });
      if (份.状态 !== "ok") {
        // 只往状态条发一句不够：浮层盖在上头，人只看得到下拉自己弹回去了。原因同时写进栏上。
        画态("这份拉不下来：" + (份.原因 || "服务端拒绝"));
        return;
      }
      号 = 新号;
      题.value = 份.标题 || "";
      正文.value = 份.内容 || "";
      主.value = String(份.主题ID || 0);
      if (Number(主.value) !== Number(份.主题ID || 0)) {
        const 补 = document.createElement("option");
        补.value = String(份.主题ID || 0); 补.textContent = `主题#${份.主题ID}（已不在主题列表里）`;
        主.appendChild(补);
        主.value = String(份.主题ID || 0);
      }
      // 库里那份的归属进 底稿（那才是"已存的样子"）；上次在这儿选过另一档就盖回框里——
      // 于是 脏() 自然为真、计数上挂着「归属待保存」：人选的与库里存的永远对得上号。
      // 框里放**唯一值**（不是库里那份的档）——要的就是"来回都是它"。库里那份的档进 底稿，
      // 两者不一致时脏判为真、计数挂「归属待保存」：既不悄悄挪档，也看得出来它原本归哪儿。
      const 记 = 读归属();
      if ([...主.options].some((顶) => 顶.value === 记)) 主.value = 记;
      底稿 = { 题: 题.value, 文: 正文.value, 主: Number(份.主题ID) || 0 };
      // 图从库里拉回来接着摆：/总结读取 把 附件 带回来（图本来就在附件表里按这份总结挂着），
      // 不读它就等于“贴时看得到、下次开没了”——那才是真丢图。
      图们 = (份.附件 || []).map((件) => ({
        键: ++图序, 文件: null, 名: 件.名称 || ("图#" + 件.ID), 字节: Number(件.字节数) || 0,
        URL: 件.URL, 号: Number(件.ID) || 0, 状态: "就绪", 说明: "", 归档: 件.归档 !== false,
      }));
      配好图(); // 库里挂着、正文里却没标记的老图：补到文末，别再悬在框外
      画文章();
      看文章(true);
      画态(份.会话ID ? "记的是会话#" + 份.会话ID : "不带会话");
    }

    function 起新页() {
      if (脏()) { 问存否(() => void 载入(0)); return; }
      void 载入(0);
    }

    // 正文/标题没存过才问（那是会真丢的东西）。只改了归属不问也不拦：选择已经记住，回来还是它，
    // 库里那份的归属等人点保存才动（老板 11-23 定的口径，一个字没动）。
    const 真回列表 = () => {
      if (Number(主.value) !== 底稿.主) 提示("归属还没写进库（选择已记住，下次进来还是它）");
      void 开我的总结();
    };
    const 回列表 = () => {
      if (字脏()) { 问存否(真回列表); return; }
      void 真回列表();
    };
    回钮.addEventListener("click", 回列表);

    const 档名 = (值) => (Number(值) > 0 ? "主题#" + 值 : "未归档");
    // 保存 现在回话（true＝真写进库了）：问存否 那颗「保存」要等它成了才放行。
    // ★不这么改就会「存失败也照样关层／换屏」，等于替人把字丢了——那还不如一开始就不问。
    const 保存 = async () => {
      if (忙 || !脏()) return false;
      const 旧归 = 底稿.主, 旧号 = 号; // 归属要单独报一句，见下面
      忙 = true; 画态("存盘中…");
      const 结 = await 后JSON("/总结保存", {
        总结ID: 号, 标题: 题.value, 主题ID: Number(主.value) || 0, 内容: 正文.value,
      });
      let 成 = false;
      if (结.状态 !== "ok") {
        画态("没存上：" + (结.原因 || "服务端拒绝"));
        提示("总结没存上：" + (结.原因 || "服务端拒绝"));
      } else {
        号 = Number(结.ID);
        底稿 = { 题: 题.value, 文: 正文.value, 主: Number(主.value) || 0 };
        写归属(String(底稿.主)); // 写进库了，这个值同时就是当下意图
        // 粘住的选择可能跟这份原来的档不一样（打开另一档里的总结时最常见）。保存会把它挪过去
        // ——这是老板要的语义，但绝不能挪得悄无声息：改了归属就明说一句。
        if (底稿.主 !== 旧归) 提示(`#${旧号} 的归属改了：${档名(旧归)} → ${档名(底稿.主)}（顺序按新档内摆）`);
        await 拉列表(); // 字数、排序、第一行标题全以服务端为准，本地拼的不算
        画态("存于 " + new Date().toLocaleTimeString("zh-CN", { hour12: false }));
        成 = true;
      }
      忙 = false;
      return 成;
    };

    // ── 问存否：要走／要换之前问一句，下面三颗钮「保存／不保存／取消」（老板 2026-12-14 定）
    // 外观与三条规矩照 app.js 的 弹确认框：挂 body 不进左栏、点外面只关自己、捕获阶段抢在快捷键前。
    // ★焦点停「取消」：回车只关窗、不动数据（全站那条「Enter 不当事务」的规矩，回车不该替人丢字）。
    // ★「保存」那颗必须等 保存() 真成了才办后面的关层／换屏；没存上就留在这儿，让人看得见为什么没走。
    // ★点外面算「取消」不算「不保存」——丢掉改动是破坏性的，不该由一次误点触发。
    const 问存否 = (办) => {
      if (问存否关) return; // 已经问着一张了，不叠第二张
      const 盘 = document.createElement("div");
      盘.className = "弹框 弹宽";
      const 弹题 = document.createElement("span");
      弹题.className = "弹题";
      弹题.textContent = "这份总结还没存";
      const 弹文 = document.createElement("div");
      弹文.className = "弹正文";
      弹文.textContent = "标题或正文改过，还没写进库。要走就先定它怎么办：「保存」存上再走；「不保存」原样走（库里那份不动）；「取消」留下接着写。";
      const 钮区 = document.createElement("div");
      钮区.className = "弹按钮";
      const 造钮 = (字, 样) => {
        const 钮 = document.createElement("button");
        钮.type = "button"; 钮.textContent = 字;
        if (样) 钮.className = 样;
        return 钮;
      };
      const 存钮 = 造钮("保存", "主"), 不钮 = 造钮("不保存"), 取钮 = 造钮("取消");
      钮区.append(存钮, 不钮, 取钮);
      盘.append(弹题, 弹文, 钮区);
      document.body.appendChild(盘);
      取钮.focus();
      let 已收 = false;
      const 收 = () => {
        if (已收) return;
        已收 = true;
        问存否关 = null;
        document.removeEventListener("keydown", 弹键, true);
        document.removeEventListener("pointerdown", 弹外, true);
        盘.remove();
      };
      const 走 = async () => { 收(); await 办(); }; // 先收盘再办事：办 里可能开新层，别让两张盘叠着
      存钮.onclick = async () => {
        存钮.disabled = true; 不钮.disabled = true; 存钮.textContent = "存盘中…";
        const 成 = await 保存();
        if (!成) { // 没存上就留人在这儿（为什么没存，保存() 已经画态＋提示过了）
          存钮.disabled = false; 不钮.disabled = false; 存钮.textContent = "保存";
          return;
        }
        await 走();
      };
      不钮.onclick = () => { void 走(); };
      取钮.onclick = 收;
      const 弹键 = (事) => {
        if (事.key === "Escape") { 事.preventDefault(); 事.stopPropagation(); 收(); return; }
        if ((事.ctrlKey || 事.metaKey) && (事.key === "s" || 事.key === "S")) {
          事.preventDefault(); 事.stopPropagation(); 存钮.click(); // 敲 Ctrl+S 就当点「保存」
        }
      };
      const 弹外 = (事) => { if (!盘.contains(事.target)) 收(); };
      document.addEventListener("keydown", 弹键, true);
      document.addEventListener("pointerdown", 弹外, true);
      问存否关 = 收;
    };

    // 摘标记：只把 总结 那一列放回 0，这条**回到发言台账**，字一个都没少。
    // 要真丢掉是两步（先这儿摘标记、再去「我的发言」里作废）——豁免只有一个出口，界面上不抄近路。
    // ── 文章里的图（老板 12-03 定：手感照发言框——本地 blob 先摆、上传进附件仓库、图就长在这份总结上）
    // 后端早铺好了：/上传附件 落 tmp 并入库，/挂总结图 把号认到这份总结上并立刻归档进 <exe>\attachments，
    // /总结读取 再把 附件 带回来——所以图不写进正文，也不存在“另一套总结的图”。前端以前一行没接。
    const 最多图 = 9; // 与服务端 附件单发言上限 对齐

    // 正文就是文章：图以〔附件号〕写在正文里，由 markdown.js 在那个位置画出来（图样那条正则本来就认）。
    // 所以文末不再摆一排缩略图——那是相册不是文章（老板 12-03 拍的）。
    const 标了 = (号) => "〔附件" + 号 + "〕";

    // 库里挂着、正文里却没标记的图（老数据、从发言标记来的）：补到文末，别再让它悬在框外
    function 配好图() {
      let 补 = 0;
      图们.forEach((条) => {
        if (条.号 > 0 && 正文.value.indexOf(标了(条.号)) < 0) {
          正文.value = 正文.value.replace(/\s*$/, "") + "\n" + 标了(条.号) + "\n";
          补 += 1;
        }
      });
      if (补) {
        // 补标记不是人改的字，不该算「未保存」（否则一打开就被脉在原地：回列表要先多确认一下）。
        // 底稿 跟着走一句就行；想把标记真写进库，Ctrl+S 一下。
        底稿.文 = 正文.value;
        提示("这份有 " + 补 + " 张图没配在正文里，已排到文末（想挪位置点「改文字」；存一下就固定）");
      }
    }

    function 画文章() {
      文章.replaceChildren();
      const 文 = 正文.value;
      if (!文.trim()) {
        文章.appendChild(document.createTextNode("（还没有正文。点「改文字」写两句；图直接 Ctrl+V 贴进来，就配在光标那一处。）"));
      } else if (typeof window.渲染Markdown === "function") {
        window.渲染Markdown(文章, 文);
      } else {
        文章.textContent = 文; // 渲染器没加载也老实把原文摆出来，绝不空屏
      }
      // 总结之间那颗文字按钮（markdown.js 把 [文字](总结:123) 画成 span.md-总结链）：点一下就换屏看那一份。
      文章.querySelectorAll(".md-总结链").forEach((钮) => {
        钮.addEventListener("click", () => {
          const 目标 = Number(钮.getAttribute("data-总结")) || 0;
          if (!目标) { 提示("这串链接没带总结号（得写成 (总结:数字)）"); return; }
          if (目标 === 号) { 提示("这就是这一份"); return; }
          if (字脏()) { 问存否(() => void 进总结(目标)); return; }
          void 进总结(目标);
        });
      });
      文章.querySelectorAll("img").forEach((图) => {
        // markdown.js 给每张图套过「长边 240」的预览尺寸（inline 样式）；文章里的图要跟正文同宽，
        // 尺寸就得交回 CSS——先抹掉 inline，再靠 .总结文章 .md-图 定宽度。
        图.removeAttribute("style");
        图.addEventListener("contextmenu", (事) => {
          事.preventDefault();
          const 址 = 图.getAttribute("src") || "";
          const 匹 = 图们.find((条) => 条.号 > 0 && 址 === "/附件/" + 条.号);
          const 名 = 匹 ? 匹.名 : (址.split("/").pop() || "图.png");
          const 项 = [
            { 名: "复制图片", 说明: "转成 PNG 放进剪贴板，到能贴图的地方直接 Ctrl+V", 动作: () => { void 复制图(址); } },
            { 名: "复制地址", 说明: "复制这张图的完整链接（发给别人、贴到正文里都能用）", 动作: () => { void 复制址(址.indexOf("http") === 0 ? 址 : location.origin + 址); } },
            { 名: "另存为", 说明: "存一份到本机（存哪儿、叫什么由浏览器弹框定）", 动作: () => 另存(址, 名) },
          ];
          if (匹) 项.push({ 名: "删除这张图", 危险: true, 确认: "再点一次真删除",
            说明: "正文和这份总结上一起去掉；同一张图别处还在用就只摘这一处", 动作: () => { void 删图(匹); } });
          else 项.push({ 名: "不是总结的附件", 灰: true, 说明: "（Pi 带出来的图或外链，要删去「改文字」里删那行）" });
          弹菜单(项, 事.clientX, 事.clientY);
        });
      });
      // 〔附件号〕 这种标记会被渲染器当成图片说明，于是每张图底下多一行「附件3」——那是机器号不是人话，文章里去掉
      文章.querySelectorAll(".md-说").forEach((注) => { if (/^附件\d{1,6}$/.test(注.textContent.trim())) 注.remove(); });
      // 上传中／传失败的先拿本地 blob 占位（发言框同款手感：不等网络就看得见）
      图们.filter((条) => 条.状态 !== "就绪").forEach((条) => {
        const 占 = document.createElement("img");
        占.className = "文章占位" + (条.状态 === "失败" ? " 图失败" : "");
        占.src = 条.URL; 占.alt = 条.名;
        占.title = 条.名 + " · " + (条.状态 === "失败" ? "没传上去：" + (条.说明 || "服务端拒了") + "（点它重试）" : "上传中…");
        if (条.状态 === "失败" && 条.文件) 占.addEventListener("click", () => void 传图(条));
        文章.appendChild(占);
      });
      搜重算(); // 画文章 每次 replaceChildren，上回的 mark 早没了；计数不重算就是拿旧账骗人
    }

    // ── 图上右手的三项（老板 12-03 点名：复制图片 / 复制地址 / 另存为）
    // 剪贴板里的图位只认 PNG（Chrome、Firefox 都这德性），而附件可能是 jpg/webp，所以先过一遗 canvas 转掉。
    // 能这么干的前提是图就在同源（/附件/号）——跨源的图画进 canvas 会被污染，toBlob 直接拒。
    async function 复制图(址) {
      try {
        const 图 = new Image();
        图.src = 址;
        await new Promise((成, 败) => { 图.onload = 成; 图.onerror = () => 败(new Error("图读不出来")); });
        const 布 = document.createElement("canvas");
        布.width = 图.naturalWidth || 图.width; 布.height = 图.naturalHeight || 图.height;
        布.getContext("2d").drawImage(图, 0, 0, 布.width, 布.height);
        const 块 = await new Promise((成) => 布.toBlob(成, "image/png"));
        if (!块) throw new Error("转 PNG 没成");
        if (!navigator.clipboard || !window.ClipboardItem) throw new Error("这浏览器不让脚本往剪贴板放图");
        await navigator.clipboard.write([new ClipboardItem({ "image/png": 块 })]);
        提示("图已复制，去能贴图的地方 Ctrl+V");
      } catch (错) { 提示("复制图片没成：" + ((错 && 错.message) || 错)); }
    }

    // 复制字：http://内网IP 不是安全上下文，navigator.clipboard 在那儿直接不可用，execCommand 不是客套
    async function 复制址(址) {
      try {
        if (navigator.clipboard && window.isSecureContext) {
          await navigator.clipboard.writeText(址);
          提示("地址已复制：" + 址);
          return;
        }
      } catch (错) { /* 落到兜底 */ }
      try {
        const 垫 = document.createElement("textarea");
        垫.value = 址;
        垫.style.position = "fixed"; 垫.style.opacity = "0";
        document.body.appendChild(垫);
        垫.select();
        const 成 = document.execCommand("copy");
        垫.remove();
        提示(成 ? "地址已复制：" + 址 : "这浏览器不让脚本复制：已切进发言框，自己复制吧", !成);
        if (!成) { const 返 = document.getElementById("输入"); if (返) { 返.value = 址; 返.focus(); } }
      } catch (错) { 提示("复制地址失败：" + 错.message); }
    }

    // 另存为：同源下 download 属性就能改名，但“存到哪个盘、叫什么”得浏览器弹框问人，前端代不了这个法
    function 另存(址, 名) {
      try {
        const 链 = document.createElement("a");
        链.href = 址; 链.download = 名 || "图.png"; 链.rel = "noopener";
        document.body.appendChild(链);
        链.click();
        链.remove();
        提示("在存了：" + 链.download);
      } catch (错) { 提示("另存为没成：" + 错.message); }
    }

    // 两态同一个框：文章（图文混排，默认）↔ 改文字（textarea，看得到〔附件号〕原文）
    function 看文章(v) {
      文章态 = v;
      正文.hidden = v; 文章.hidden = !v;
      改钮.textContent = v ? "改文字" : "看文章";
      改钮.title = v ? "切回纯文本改字（正文里的图写作 〔附件号〕）" : "回到图文混排的文章样子";
      if (v) 画文章(); else { 正文.focus(); 搜重算(); } // 两态各算各的：阅读态塞 mark，编辑态只选中
    }

    // ── 页内查找：在**当前这一份**的正文里找字（老板 2026-12-14 令：标题框收一收，省出的空间做内容搜索）
    // 两态各干各的：阅读态能真高亮（往渲染好的 DOM 里塞 mark），textarea 塞不进东西，只能选中＋滚过去。
    // ★它跟列表那颗搜索框不是一回事：那颗搜全库（标题＋内容），这颗只管眼前这一份，别混。
    const 击们 = []; // 阅读态＝那些 mark 元素；编辑态＝每处命中的起始下标
    let 指 = -1; // 当前在哪一处
    let 找时 = null; // 输入防抖
    const 刷数 = () => {
      找数.textContent = 击们.length ? 指 + 1 + "/" + 击们.length : (词.value.trim() ? "没找到" : "");
    };
    const 清击 = () => {
      文章.querySelectorAll("mark.页击").forEach((块) => 块.replaceWith(...块.childNodes));
      文章.normalize(); // 被 mark 切碎的文本节点缝回去，否则搜几轮原文就碎成一片节点
      击们.length = 0; 指 = -1;
    };
    const 能进 = (节) => {
      // ★TreeWalker 交出来的是 Text 节点，而 closest() 是 Element 的方法——直接 节.closest 当场
      // TypeError（单测把这一脚探出来了，浏览器里同样炸）。得先上到父元素再问。
      const 爹 = 节.parentElement;
      // 链到总结那颗按钮、图占位里不许塞 mark：塞进去会把点击和尺寸样式搅坏。
      return !!爹 && !爹.closest(".md-总结链") && !爹.closest(".文章占位") && !爹.closest("button");
    };
    const 跳到 = (序) => {
      if (!击们.length) { 刷数(); return; }
      指 = ((序 % 击们.length) + 击们.length) % 击们.length;
      if (文章态) {
        击们.forEach((块, i) => 块.classList.toggle("页前", i === 指));
        击们[指].scrollIntoView({ block: "center", behavior: "smooth" });
      } else {
        const 起 = 击们[指], 长 = 词.value.trim().length;
        正文.focus();
        正文.setSelectionRange(起, 起 + 长);
        // ★textarea 不会自己滚到选区，只能按行号估一位。长行折了几行没算，会偏几行——
        //   居中留了半屏余量，找字够用；真要精确只能另起一套镜像测量，不值当。
        const 行 = (正文.value.slice(0, 起).match(/\n/g) || []).length;
        const 行高 = parseFloat(getComputedStyle(正文).lineHeight) || 20;
        正文.scrollTop = Math.max(0, 行 * 行高 - 正文.clientHeight / 2);
      }
      刷数();
    };
    const 搜重算 = () => {
      const 找 = 词.value.trim().toLowerCase();
      清击();
      if (!找) { 刷数(); return; }
      if (文章态) {
        // 先按文档顺序把「有命中的文本节点」收齐，再逐个拆片段插 mark。
        // ★不能一边 TreeWalker 走一边改 DOM：节点被换掉，Walker 当场走乱（这是这类查找最常踩的一脚）。
        const 树 = document.createTreeWalker(文章, NodeFilter.SHOW_TEXT);
        const 待拆 = [];
        let 节;
        while ((节 = 树.nextNode())) {
          if (节.nodeValue && 能进(节) && 节.nodeValue.toLowerCase().indexOf(找) >= 0) 待拆.push(节);
        }
        待拆.forEach((原节) => {
          const 原 = 原节.nodeValue, 低 = 原.toLowerCase(), 爹 = 原节.parentNode, 片 = [];
          let 起 = 0, 位 = 低.indexOf(找);
          while (位 >= 0) {
            if (位 > 起) 片.push(document.createTextNode(原.slice(起, 位)));
            const 块 = document.createElement("mark");
            块.className = "页击";
            块.textContent = 原.slice(位, 位 + 找.length);
            片.push(块); 击们.push(块);
            起 = 位 + 找.length;
            位 = 低.indexOf(找, 起);
          }
          if (起 < 原.length) 片.push(document.createTextNode(原.slice(起)));
          片.forEach((片儿) => 爹.insertBefore(片儿, 原节));
          爹.removeChild(原节); // 整节点一次换掉，同节点里多处命中也不会互相错位
        });
      } else {
        const 全 = 正文.value.toLowerCase();
        let 位 = 全.indexOf(找);
        while (位 >= 0) { 击们.push(位); 位 = 全.indexOf(找, 位 + 找.length); }
      }
      指 = 击们.length ? 0 : -1;
      刷数();
      if (指 >= 0) 跳到(0); // 搜完先站到第一处，省掉再按一次回车
    };
    词.addEventListener("input", () => { clearTimeout(找时); 找时 = setTimeout(搜重算, 180); });
    词.addEventListener("keydown", (事) => {
      if (事.key === "Enter") { 事.preventDefault(); 事.stopPropagation(); 跳到(指 + (事.shiftKey ? -1 : 1)); }
      else if (事.key === "Escape") { 事.preventDefault(); 事.stopPropagation(); 词.value = ""; 搜重算(); }
    });
    找上钮.onclick = () => 跳到(指 - 1);
    找下钮.onclick = () => 跳到(指 + 1);
    找清钮.onclick = () => { 词.value = ""; 搜重算(); 词.focus(); };
    正文.addEventListener("input", () => { clearTimeout(找时); 找时 = setTimeout(搜重算, 260); }); // 边写边对计数
    // Esc 的归属：框里还有字就先清字（别让全局那条把整层关掉），字空了才放行去关层。
    页搜Esc = (事) => {
      if (!词.value) return false;
      事.preventDefault(); 事.stopPropagation();
      词.value = ""; 搜重算();
      return true;
    };

    // 把标记插进正文：编辑态插在当前光标处（图配在人指的那个位置），阅读态只能落文末
    function 插标记(附件号) {
      const 标 = 标了(附件号);
      if (正文.value.indexOf(标) >= 0) return; // 同一张图不重复配两处
      if (!文章态 && document.activeElement === 正文) {
        正文.setRangeText("\n" + 标 + "\n", 正文.selectionStart, 正文.selectionEnd, "end");
      } else {
        正文.value = 正文.value.replace(/\s*$/, "") + "\n" + 标 + "\n";
      }
      正文.dispatchEvent(new Event("input", { bubbles: true })); // 脏判与字数计数都认这个事件
    }

    function 去掉标记(附件号) {
      正文.value = 正文.value.split(标了(附件号)).join("");
      正文.value = 正文.value.replace(/\n{3,}/g, "\n\n");
      正文.dispatchEvent(new Event("input", { bubbles: true }));
    }

    function 剔掉(条) {
      图们 = 图们.filter((它) => 它 !== 条);
      去掉标记(条.号);
      画文章();
    }

    // 单张一条链：上传 → 挂到这份总结上（立刻归档）。串行不并发：写库 globally 是一把锁。
    async function 传图(条) {
      条.状态 = "传中"; 条.说明 = ""; 画文章();
      try {
        const 体 = new FormData();
        体.append("file", 条.文件, 条.名 || "截图.png");
        const 响 = await fetch("/上传附件", { method: "POST", credentials: "same-origin", cache: "no-store", body: 体 });
        const 结 = await 响.json();
        if (!结 || 结.状态 !== "ok") throw new Error((结 && 结.原因) || ("HTTP " + 响.status));
        条.号 = Number(结.附件 && 结.附件.ID) || 0;
        if (结.附件 && 结.附件.URL) 条.服务URL = 结.附件.URL; // 上传完仍显本地 blob：同一张图，省一次往返
      } catch (错) {
        条.状态 = "失败"; 条.说明 = String((错 && 错.message) || 错); 画文章(); return;
      }
      if (!号) { 条.状态 = "失败"; 条.说明 = "这份还没存进库，图没地方挂"; 画文章(); return; }
      const 挂 = await 后JSON("/挂总结图", { 总结ID: String(号), 附件IDs: String(条.号) });
      if (挂.状态 !== "ok") { 条.状态 = "失败"; 条.说明 = 挂.原因 || "挂不上这份总结"; }
      else { 条.状态 = "就绪"; 条.归档 = 挂.已归档 > 0; 插标记(条.号); }
      画文章();
    }

    // 删一张挂上了的图：行作废；只有同一份文件再没任何一行引用，服务端才真删盘上那份。
    // 它到底删没删文件得照实报（老板 12-03 点名的就是这一句）。
    async function 删图(条) {
      if (!号 || !条.号) { 剔掉(条); return; }
      const 结 = await 后JSON("/摘总结图", { 总结ID: String(号), 附件ID: String(条.号) });
      if (结.状态 !== "ok") { 提示("没删掉：" + (结.原因 || "服务端拒了")); return; }
      剔掉(条);
      提示(结.删文件 ? "图删了，盘上那份也没人用了，一并回收" : "图从这份总结删掉了；同一张别处还在用，文件留着");
      画文章();
    }

    // attach.js 把图交到这里（粘贴插入点在正文里、或拖进正文、或点「贴图」）
    async function 贴到总结(文件们) {
      if (!文框.isConnected) { window.总结收图 = null; return false; } // 这块编辑器已经不在屏上
      const 图件们 = Array.from(文件们 || []).filter((件) => 件 && /^image\//i.test(件.type));
      if (图件们.length === 0) return false; // 不是图，让外面按原路走
      if (号 === 0) {
        // 后端认号不认人（总结ID>0 才能挂）：新写的一份先替人存一下，别让人自己去按 Ctrl+S
        if (!正文.value.trim()) { 提示("正文还空着：先写两句再贴图（存上才有号）"); return true; }
        await 保存();
        if (号 === 0) { 提示("这份没存上，图先不贴"); return true; }
      }
      let 收进 = 0;
      图件们.forEach((件) => {
        if (图们.length >= 最多图) { 提示("一份总结最多带 " + 最多图 + " 张图，多的没收"); return; }
        if (件.size > 20 * 1024 * 1024) { 提示("这张超了 20 MB 上限，没收"); return; }
        图们.push({
          键: ++图序, 文件: 件,
          名: 件.name && 件.name !== "image.png" ? 件.name : ("截图-" + new Date().toTimeString().slice(0, 8).replace(/:/g, "") + ".png"),
          字节: 件.size, URL: URL.createObjectURL(件), 号: 0, 状态: "传中", 说明: "", 归档: null,
        });
        收进 += 1;
      });
      if (!收进) return true;
      画文章(); // 本地 blob 先摆出来，不等网络（发言框同款手感）
      for (const 条 of 图们.filter((条) => 条.状态 === "传中" && 条.文件)) await 传图(条);
      画文章();
      提示("图已配在正文里（存进附件仓库，下次打开还在）");
      return true;
    }
    window.总结收图 = 贴到总结;
    贴图钮.title = "往这份总结贴图（也可以直接在正文里 Ctrl+V，或把图拖进来）；最多 " + 最多图 + " 张";
    贴图钮.onclick = () => 图选.click();
    图选.addEventListener("change", () => { void 贴到总结(图选.files); 图选.value = ""; });
    const 拖里有图 = (事) => {
      const 类 = 事.dataTransfer && 事.dataTransfer.types;
      return !!类 && Array.from(类).indexOf("Files") >= 0;
    };
    正文.addEventListener("dragover", (事) => { if (拖里有图(事)) 事.preventDefault(); });
    正文.addEventListener("drop", (事) => {
      if (!拖里有图(事)) return;
      事.preventDefault();
      void 贴到总结(事.dataTransfer.files);
    });
    文章.addEventListener("dragover", (事) => { if (拖里有图(事)) 事.preventDefault(); });
    文章.addEventListener("drop", (事) => {
      if (!拖里有图(事)) return;
      事.preventDefault();
      void 贴到总结(事.dataTransfer.files);
    });
    文章.addEventListener("paste", () => 文章.focus());
    改钮.onclick = () => 看文章(!文章态);

    // ── 链到另一份总结（老板 2026-12-07 要总结之间能点着串着看）─────────────
    // ★为什么不让人自己打这一串：绑的是 发言记录.ID，人记不住也不该记——清单里点一下就进去了，
    //   手挨打错一个数字就指空；而且这份清单本身就是「他要指的那张到底存不存在」的答案。
    链钮.onclick = () => { void 开总结链菜单(); };
    // 文章里选中的那几行字。★必须在 mousedown 那一下抄：按钮不是可输入区，浏览器一按下按钮
    // 就把文章里那段选中冲掉了，等 click 再到手里已经什么都不剩（老板 2026-12-08 的用法：选中「字节集定义」
    // → 链到总结 → 挑对象，那几行字就该变成链接）。preventDefault 只挡住「抢焦点、清选区」，不挡 click。
    let 选中字 = "";
    链钮.addEventListener("mousedown", (事) => {
      事.preventDefault();
      选中字 = 文章态 && window.getSelection() ? String(window.getSelection()).trim().slice(0, 200) : "";
    });
    // 按主题分档筛（老板 2026-12-08：「链到总结 的筛选 要以 主题 分类进行筛选」，后面又钉了一句「我只在同主题间链接」）。
    // 所以这里只摆当前这一档，不给跳档入口：他要指的一定是同一件事的续篇，混着摆只是让人在里面捞。
    async function 开总结链菜单() {
      const 结 = await 后JSON("/总结列表", { 上限: 500 });
      const 单 = (结.总结 || []).filter((条) => Number(条.ID) !== 号); // 自己指自己没意义：点开还是这一份，白绕一圈
      if (!单.length) {
        提示(号 ? "除了这一份，你还没有别的总结可指" : "你还没有总结可指：先写一份存下来，再回来插链接");
        return;
      }
      // 档内顺序不再自己排：服务端已经把同档按 排序 排过、未归档那档才按时间新旧，重排反而把这套规矩打碎
      const 摆 = (条) => ({
        名: String(条.标题 || 条.摘要 || "（无题）").slice(0, 40),
        说明: "#" + 条.ID + " · " + (条.字数 || 0) + " 字 · " + 时刻(条.时间),
        动作: () => 插总结链(条),
      });
      const 堆 = new Map();
      单.forEach((条) => {
        const 档 = Number(条.主题ID) || 0;
        if (!堆.has(档)) 堆.set(档, []);
        堆.get(档).push(条);
      });
      // 档名直接拿顶那颗下拉现成的 option 文字，不另拉一份主题表——两处名字对不上就又是两个真相
      const 名 = (档) => {
        const 项 = [...主.options].find((o) => Number(o.value) === 档);
        return 项 ? 项.textContent.trim() : "已删的主题#" + 档;
      };
      const 当前档 = Number(主.value) || 0;
      // 0（未归档）沉底；指向已被删的档的孤儿跟它后面——没档的都不许插队
      const 沉 = (档) => (档 === 0 ? 2 : 档 < 0 ? 3 : 1);
      const 别档 = [...堆.keys()].filter((档) => 档 !== 当前档).sort((a, b) => 沉(a) - 沉(b) || a - b);
      const 尺 = 链钮.getBoundingClientRect();
      const 项集 = [];
      if (选中字) 项集.push({ 名: "链接文字用你选中的：「" + 选中字.slice(0, 24) + "」", 灰: true });
      if (堆.has(当前档)) 项集.push({ 名: "本档：" + 名(当前档) + "（" + 堆.get(当前档).length + " 份可指）", 灰: true });
      else 项集.push({ 名: "这一档（" + 名(当前档) + "）还没有别的总结", 灰: true });
      (堆.get(当前档) || []).forEach((条) => 项集.push(摆(条)));
      // 只在同主题之间指（老板 2026-12-08 定案）。别的档不给入口，只说一句为什么在这儿找不到它——
      // 人翻半天没看见某一份，最省事的解法是告诉他那份在别档、要怎么挪过来，而不是让他猜。
      if (别档.length) {
        const 外份数 = 别档.reduce((总, 档) => 总 + 堆.get(档).length, 0);
        项集.push({ 名: "另有 " + 外份数 + " 份在别的主题——这里不跨档指（要指就先把它挪进「" + 名(当前档) + "」）", 灰: true });
      }
      弹菜单(项集, 尺.left, 尺.bottom + 4, 链钮);
    }
    // 插总结链 插入那一串。链接文字优先用人选中的那段字（没选才退回用对方标题）。
    // 三个落点：编辑态有选区→按选区精确换（只有它知道是哪一处）；文章态选中了→在正文里找那段原文换掉；
    // 都没选中→落文末（阅读态没光标，跟 插标记 同一规矩）。
    function 插总结链(条) {
      if (正文.value.indexOf(`(总结:${条.ID})`) >= 0) { 提示("这份里已经指过 #" + 条.ID + " 了，不重复插"); return; }
      const 挑中 = (文章态 ? 选中字 : 正文.value.slice(正文.selectionStart, 正文.selectionEnd).trim());
      const 串 = `[${挑中 || 条.标题 || 条.摘要 || ("总结 #" + 条.ID)}](总结:${条.ID})`;
      const 处 = 挑中 ? 正文.value.indexOf(挑中) : -1;
      let 话;
      if (!文章态 && 挑中 && document.activeElement === 正文) {
        正文.setRangeText(串, 正文.selectionStart, 正文.selectionEnd, "end");
        话 = "把「" + 挑中.slice(0, 24) + "」变成了链接";
      } else if (处 >= 0) {
        const 几 = 正文.value.split(挑中).length - 1;
        正文.value = 正文.value.slice(0, 处) + 串 + 正文.value.slice(处 + 挑中.length);
        // 同样的句子可能出现好几遍，而渲染后的文章反推不回正文偏移（Markdown 会拆节点、转义）——
        // 那就只换最前面那一处，并明声换了哪处，不默默挑一个位置当没事发生。
        话 = "把「" + 挑中.slice(0, 24) + "」变成了链接" + (几 > 1 ? "（这句在正文里有 " + 几 + " 处，换的是最前面那处）" : "");
      } else {
        正文.value = 正文.value.replace(/\s*$/, "") + "\n" + 串 + "\n";
        话 = 挑中 ? ("没在正文里找到「" + 挑中.slice(0, 24) + "」这段原文（多半跟行有关），先插到了文末，你摄一下位置") : "已插到文末：" + 串;
      }
      正文.dispatchEvent(new Event("input", { bubbles: true })); // 走现成那个 input 口刷脏判与高度，不自建第二套
      if (文章态) 画文章(); // 文章是正文渲染出来的：不重画，人插完看不到那颗按钮，会以为没插上（插标记 也是靠调用方补这一画的）
      选中字 = ""; // 拄下来那串用完就丢，下次没选中别拿它当链接文字
      提示(话 + "（存一下才固定）");
    }

    const 摘标记 = async () => {
      if (忙 || 号 === 0) return;
      忙 = true;
      掉的 = 号;
      const 结 = await 后JSON("/取消总结", { 发言IDs: String(掉的) });
      if (结.状态 !== "ok") {
        画态("摘不掉：" + (结.原因 || "服务端拒绝"));
      } else {
        提示(`#${掉的} 已取消标记，回到发言台账（要丢掉去「我的发言」里删除）`);
        void 开我的总结(); // 回列表看：那条已经不在这份名单里了，比在这儿自说自话诚实
      }
      忙 = false;
    };

    const 开菜单 = () => {
      const 尺 = 题钮.getBoundingClientRect();
      const 脏了 = 脏();
      弹菜单([
        { 名: "新建", 说明: "起一份空白页，归到栏上选的那个主题", 动作: 起新页 },
        { 名: "← 回列表", 说明: "回那份列表：挑别的一份、摆顺序都在那儿", 动作: 回列表 },
        { 名: "保存", 灰: !脏了, 说明: 脏了 ? "写回数据库（Ctrl+S 也行）" : "现在没有改动可存", 动作: () => { void 保存(); } },
        { 名: 号 ? `取消标记 #${号}` : "取消标记", 灰: 号 === 0, 危险: true, 确认: "再点一次真取消",
          说明: "只把 总结 放回 0：这份回到发言台账，字一个没少。要丢掉它再去「我的发言」里删除",
          动作: () => { void 摘标记(); } },
        { 名: "关闭", 动作: () => 关本层() },
      ], 尺.left, 尺.bottom + 4, 题钮);
    };
    // 这一句必须排在 开菜单 定义之后：事件监听器当场取值，排在前面会撞上 TDZ 直接报错。
    题钮.addEventListener("click", 开菜单);
    主.addEventListener("change", () => {
      写归属(String(Number(主.value) || 0)); // 一选就粘住：列表与下次进来都是它
      画态();
    });
    正文.addEventListener("input", () => 画态());
    题.addEventListener("input", () => 画态());

    const 按键 = (事) => {
      if (!状态.层开着) return;
      if (问存否关) return; // 那张三钮弹层开着：Ctrl+S 归它管。这儿插手会造成「字存上了、人却没走」
      if (事.key === "Escape") return; // Esc 归全局那个监听管（见 装），一处开关两处写早晚漂
      if ((事.ctrlKey || 事.metaKey) && (事.key === "s" || 事.key === "S")) {
        事.preventDefault(); 事.stopPropagation();
        void 保存(); // 写长东西的手势，不能让人去找按钮
      }
    };
    document.addEventListener("keydown", 按键, true);
    关层.按键卸载 = () => document.removeEventListener("keydown", 按键, true);
    // 关掉这一层（右上角 ✕、菜单里「关闭」、Esc 全走这儿）。挡脏照 回列表 的口径：
    // 只有正文/标题没存才拦——那是真会丢的东西；只改了归属不拦（选择已记住，回来还是它）。
    const 关本层 = () => {
      if (字脏()) { 问存否(() => 关层()); return; }
      关层();
    };

    await 拉列表(); // 主题下拉的清单在这儿灌
    await 载入(Number(起始号) || 0); // 列表里点谁就编谁；0＝新建一份空白页
    正文.focus();
  }

  // 关掉查看层：菜单挂在 body 上、不属于这块浮层，不顺手关掉它会浮在聊天室上变成一张没人认领的空菜单。
  // 问存否关 当前那张「保存／不保存／取消」弹层的收场函数（没开＝null）。
  // 为什么挂在外层而不是编辑器闭包里：Esc 有两条监听（编辑器那条、装() 里全局关层那条），
  // 弹层开着时它俩都得让路，否则按一次 Esc 会叠出第二张弹层。
  let 问存否关 = null;

  // 页搜Esc 编辑器里那颗页内查找框的 Esc 处理（返回 true＝这一下我吃了，别往下关层）。
  // 为什么挂外层：全局关层那条 Esc 监听注册得比这里早，会先撞上——不让路就是「按 Esc 想清搜索词，结果整层关了」。
  let 页搜Esc = null;

  // 关层.脏闸：编辑器进来时挂上自己那个「先挡脏」的版本（见 开总结编辑 里的 关本层）。
  //   右上角 ✕、菜单里「关闭」、键盘 Esc 三条关法全从这一道闸过，免得三条路里有一条默默丢字。
  function 关层() {
    const 层 = 取("查看层");
    if (层) {
      层.hidden = true;
      层.replaceChildren();
    }
    if (关层.按键卸载) 关层.按键卸载();
    关层.脏闸 = null;
    页搜Esc = null; // 层都关了，搜索框那句「先清词」就该失效
    状态.层开着 = false;
    关菜单();
  }

  // 加层关：在栏的右上角钉一颗 ✕，只关当前这一层（老板 2026-12-07 令）。
  // 为什么长在界面上而不是像原先那样在右下角挂一颗全站常驻的叉：那颗谁都不关（只往 document
  // 派一次 Escape），却永久占住屏幕右下角，手机上正好压着正文与滚动条（那段已按老板令从 app.js 删掉）。
  // 关法 不传＝直接 关层（那三层没得丢）；编辑器传自己那个带脏闸的。
  function 加层关(栏, 关法) {
    const 关 = document.createElement("button");
    关.className = "层关"; 关.type = "button"; 关.textContent = "✕";
    关.title = "关掉这一层，回聊天室";
    关.setAttribute("aria-label", "关掉这一层");
    关.onclick = () => (关法 ? 关法() : 关层());
    栏.appendChild(关);
    // 谁最后一个开层，Esc 那道闸就是谁的（闸只有一份）：不这么写的话，从编辑器点「← 列表」
    // 跳回列表后，编辑器那个闸还挂着——它挡的是已经从 DOM 上拆掉的 题/正文，列表就 Esc 也关不掉了。
    关层.脏闸 = 关法 || null;
  }

  // ── 顶栏主题下拉 ───────────────────────────────────────────────────────
  // 取界面正在看的那一档，不自己发一枪问服务端：多一个口径就早晚和左栏漂开。
  function 当前主题() {
    const 主 = 取("主题选择");
    return Number(主 && 主.value ? 主.value : 0) || 0;
  }

  // ── 「+」发言功能菜单（借鉴旧版 发言菜单()，四项全换成新后端真接得住的）────────
  // 旧版那四项是 撤回发言／我的发言／我的总结／附件。前三项这里都有真接口。
  // ★老板 2026-12-01 定：这一层不放解释，只留名字（说明文字全删）；「我的发言」拆二级，
  //   分「当前会话」和「所有会话」——两个口径差一根轴，摆一层里容易点错。
  function 开发言菜单(事) {
    事.preventDefault();
    事.stopPropagation();
    const 钮 = 取("加钮");
    const 尺 = 钮.getBoundingClientRect();
    // 基准取发言框顶、不是加钮顶：加钮长在框里，拿它当基准只高出框沿 3px，看着仍然贴着框。
    const 框 = (钮.closest && 钮.closest(".发言框")) || 钮;
    const 框顶 = 框.getBoundingClientRect().top;
    弹菜单([
      { 名: "撤回发言", 动作: () => { void 开主题发言("撤回"); } },
      { 名: "我的发言", 子项: [
        // 当前会话＝左栏选中的那一行（选中态的唯一真相在 chatbox.js，这里只读不猜）
        { 名: "当前会话", 动作: () => {
            const 会 = typeof window.当前会话号 === "function" ? Number(window.当前会话号()) : 0;
            if (!会) { 提示("当前没有选中会话：先在左栏点一行"); return; }
            void 开发言台账("会话", 会,
              typeof window.当前会话名 === "function" ? window.当前会话名() : "");
          } },
        { 名: "所有会话", 动作: () => { void 开发言台账("全部"); } },
      ] },
      { 名: "我的总结", 动作: () => { void 开我的总结(); } },
      // 待办事务（老板 2026-12-06 定）：读本会话 Pi 进程那张任务表（同 TUI 的「Todos (0/2)」），
      // 只读。面板整块在 todos.js（一个 div），服务端口径在 待办查看.go，这里只摆一项。
      // 名字上不挂计数：那得每次开菜单先为个数字打服务端一枪，面板抬头自己会报。
      // 会话管理（老板 2026-12-10 定）：左栏那个候选列表弹窗的另一张脸——只用来挑着批删，
      // 所以**没有「切换」按钮**，也不需要身份。弹窗本体在 app.js 的 开挑档窗（第三种模式），
      // 这里只摆入口，跟「待办事务／附件」同一套路：谁缺了另一块都不崩。
      { 名: "会话管理", 动作: () => {
          if (typeof window.开会话管理 === "function") window.开会话管理();
          else 提示("会话管理没接线：app.js 没加载成功");
        } },
      { 名: "待办事务", 动作: () => {
          if (typeof window.开待办事务 === "function") window.开待办事务();
          else 提示("待办事务没接线：todos.js 没加载成功");
        } },
      { 名: "附件", 动作: () => {
          if (typeof window.选附件 === "function") window.选附件();
          else 提示("附件没接线：attach.js 没加载成功");
        } },
    // 传 框顶（发言框上沿）而不是 尺.top：间距那 8px 由 弹菜单 在朝上分支里统一留，别两处各减一次
    ], 尺.left, 框顶, 钮, true);
  }

  function 装() {
    if (状态.装好) return;
    const 钮 = 取("加钮");
    if (!钮) return;
    状态.装好 = true;
    装样式();
    钮.onclick = 开发言菜单; // 覆盖 app.js 那个「未接线」占位
    钮.title = "发言功能菜单：撤回发言 / 我的发言 / 我的总结 / 会话管理 / 待办事务 / 附件";
    // Esc 关掉整层（菜单开着先留给菜单，挑框开着由它自己的捕获监听挡掉，不会漏到这一层）
    document.addEventListener("keydown", (事) => {
      if (事.key !== "Escape" || !状态.层开着 || 菜单开着) return;
      // 三钮弹层开着：Esc 就是「取消」（留下接着写）。这条监听排在 关层.脏闸 前头，
      // 不在这里让路的话它会再撞出一道一模一样的弹层。
      if (问存否关) { 事.preventDefault(); 事.stopPropagation(); 问存否关(); return; }
      if (页搜Esc && 页搜Esc(事)) return; // 搜索框里还有字：这一下归它（清词），不该关层
      if (关层.脏闸) { 事.preventDefault(); 事.stopPropagation(); 关层.脏闸(); return; } // 编辑器开着：先过它那道脏闸
      关层();
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => setTimeout(装, 350));
  } else {
    setTimeout(装, 350);
  }
})();
