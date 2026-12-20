// 发言框的两件顺手事（老板 2026-12-07 令）：
//   ① 按 ↑（手机上长按发言框约半秒）列出**这个会话里我说过的话**，↑／↓ 挑一条、回车填回输入框——手机敲一句几十下，复用比重打快得多；
//   ② 按「/」列出能用的命令，同样 ↑／↓ 挑、回车落定——手机上没有键盘翻手册，命令名记不住就等于没有。
//   两件事共用一张浮层、一套按键（模式 令／言），因为交互本来就是一回事：列东西、上下挑、回车定。
//
// ★①的查询口径（老板 2026-12-07 逐字给过）：
//     发言记录.用户ID = 登录者（老板这儿是 1） 且 会话 = 当前会话 且 状态 > 0，按时间排序；
//     候选里的每一项就是库里一行，挑中谁按谁的 发言记录.ID 算。
//   ★候选剔掉以 `/` 开头的命令（老板 2026-12-07：不然满屏是 /结束进程、/停止处理 这类控制令，
//   真正说过的话反而前后选不着）；剔多少会在面板抬头上写出来，不让老板以为话丢了。
//   取数走 POST /我的发言（范围=会话）：服务端 我的发言.go 那条 SQL 就是这三条
//     （用户ID=登录者 且 状态>0，所以 作废 与 撤回中 天然进不来；ORDER BY 时间 DESC ＝ 最近在上）。
//   不在本文件自己拼 POST：由「我的发言」的正主 summary.js 递 window.取会话发言 出来（后JSON 那层各文件私有）。
//   ★绝不再在本机 localStorage 另记一份（我第一版就这么干的）：换浏览器／清缓存就空，还跟台账迟早对不齐。
//
// ★②的 "/" 只列下面那几条，不把 pi 自己的 /model /theme 之类摆上来：插件 识别令 的判据是**整行逐字相等**
//   才当命令（客户端\Pi\pi-ChatAgent\index.ts 的 命令表），认不住的串会整句当正文喂给模型。
//   摆一条 pi 不认的命令＝骗人点一下。英文别名（/quit /halt /stop /reload /new…）是人手打的容错，列出来是噪音。
//   ★面板一律摆**中文名**（老板定：/重新加载 而不是 /reload，/新建会话 而不是 /new）。
//   ★真源在那份 命令表；漂了以它为准——这儿填的串只是落回输入框，判据一头始终在插件。
(() => {
  // 一次拉这么多，不是要摆这么多（服务端钳 500，见 我的发言.go 我的发言上限）：
  // 候选要把 /开头 的命令剔掉（老板 2026-12-07：不然满屏是 /结束进程、/停止处理，真正说过的话反而前后选不着），
  // 而网页上点一下按钮就落库一条这种控制令，一个会话里连着几十条很常见（实测会话 #3：35 句里前几条全是）。
  // 只取 60 条会出现“剔完就空”：真发言根本挤不进这批。取 200 再筛，才翻得到。
  const 拉上限 = 200;
  let 言表 = [], 言会话 = -1, 言中 = null, 言剔了 = 0; // 会话发言候选的缓存：属于哪个会话、并发那一趟请求、这轮剔掉了多少条命令

  const 会话号 = () => (typeof window.当前会话号 === "function" ? Number(window.当前会话号()) || 0 : 0);
  // 0 这一档界面里永不露出（服务端只回 状态>0），留着只为跟库对得上号；界面上那颗动作钮叫「删除」（老板 2026-12-15 定）。
  const 状态词 = (s) => ({ "-1": "撤回中", 0: "已删除", 1: "待发", 2: "已交给插件", 3: "Pi 已用掉" })[String(s)] || String(s);
  const 时刻 = (毫秒) => {
    const 日 = new Date(Number(毫秒) || 0);
    const 补 = (n) => String(n).padStart(2, "0");
    return `${补(日.getMonth() + 1)}-${补(日.getDate())} ${补(日.getHours())}:${补(日.getMinutes())}`;
  };

  // 拉这个会话我的发言（服务端已按时间倒序、已剔 作废／撤回中）。同一会话只拉一趟。
  async function 取言(会) {
    if (言会话 === 会 && 言表.length) return 言表;
    if (言会话 !== 会) { 言表 = []; 言会话 = 会; }
    if (!言中) {
      言中 = (async () => {
        try {
          if (typeof window.取会话发言 !== "function") { 提示("最近发言没接线：summary.js 没加载成功"); return []; }
          const 回 = await window.取会话发言(会, 拉上限);
          const 只 = 回.map((条) => ({
            ID: Number(条.ID) || 0,                                     // ★挑中谁按这条 ID 算
            文: String(条.内容 || "").trim(),
            时: 时刻(条.时间), 态: 状态词(条.状态),
          })).filter((条) => 条.文 && !条.文.startsWith("/")); // 没字的、与 /开头 的命令全部别进候选
          //★判据就一条“开头是个斜杠”，不拄插件那份 命令表 去判“算不算命令”：那份表会漂（别名一堆），
          //   前端再抄一份就是第二份真相；而以斜杠开头的中文正文几乎不存在，真发生了也能去「我的发言」台账里找到它（台账不剔）。
          if (言会话 === 会) 言剔了 = 回.length - 只.length; // 剔了多少要给老板看，不然他以为话丢了
          if (言会话 === 会) 言表 = 只; // 期间切了会话就别把旧会话的话灌进新表
          return 只;
          if (言会话 === 会) 言表 = 只; // 期间切了会话就别把旧会话的话灌进新表
          return 只;
        } catch (错) { 提示("最近发言拉不下来：" + (错 && 错.message ? 错.message : 错)); return []; }
        finally { 言中 = null; }
      })();
    }
    return 言中;
  }

  // 发出去那句：只把缓存作废，下一趟 ↑ 现从服务端拿。
  // ★不在这儿顺手往表头塞一条：那张表是「我的发言」的镜像，本地自己长一行就是第二份真相。
  window.记发言历史 = () => { 言会话 = -1; };

  let 程序写入 = false; // 我自己写框那一下不算「人改内容」，别拿它去弹／关面板
  const 首行 = (框) => 框.value.slice(0, 框.selectionStart).indexOf("\n") < 0;

  function 写框(框, 文) {
    程序写入 = true;
    框.value = 文;
    框.selectionStart = 框.selectionEnd = 文.length; // 光标落到句尾，接着打字不用手挪
    框.dispatchEvent(new Event("input", { bubbles: true })); // 蹭 chatbox.js 那个高度自适应
    程序写入 = false;
  }

  // ── 浮层：一张面板摆两种候选 ──────────────────────────────────────────────
  const 令集 = [
    { 令: "/施工单", 名: "施工单（待办事务）", 说: "列出这个会话现在的待办清单，开着每 3 秒自己刷",
      办: () => 叫(window.开待办事务, "待办事务没接线：todos.js 没加载成功") },
    { 令: "/总结", 名: "我的总结", 说: "打开总结列表（挑一份、摆顺序都在那儿）",
      办: () => 叫(window.开我的总结, "总结没接线：summary.js 没加载成功") },
    { 令: "/发言", 名: "我的发言", 说: "这个会话我说过的话，勾着能撤回／删除",
      办: () => {
        const 会 = 会话号();
        if (!会) { 提示("还没选会话：先点左栏里那一行"); return; }
        void window.开我的发言(会, typeof window.当前会话名 === "function" ? window.当前会话名() : "");
      } },
    { 令: "/设置", 名: "设置", 说: "打开设置这一屏",
      办: () => { const 钮 = document.getElementById("设置钮"); if (钮) 钮.click(); } },
    { 令: "/停止处理", 类: "令", 名: "掐掉这一轮", 说: "停掉 Pi 正在跑的这一轮，一个字都不喂模型（左栏右键也有一颗）" },
    { 令: "/结束进程", 类: "令", 名: "收掉这个 Pi", 说: "让 Pi 自己收（等同 /q）；它正忙会先等这一轮跑完" },
    { 令: "/重新加载", 类: "令", 名: "重载 Pi", 说: "还是这份会话档、同一个身份（英文 /reload 也认）；正忙时攒着等空闲才办" },
    { 令: "/新建会话", 类: "令", 名: "起新会话", 说: "换一份全新的会话档，旧档保留、parentSession 指回去（英文 /new 也认）" },
    { 令: "/压缩上下文", 类: "令", 名: "压上下文", 说: "让 Pi 把旧对话压成一份摘要、腾出上下文（英文 /compact 也认）；正忙时攢着等空闲才办" },
  ];
  const 叫 = (fn, 错) => (typeof fn === "function" ? fn() : 提示(错));

  let 层 = null, 表头 = null, 滚 = null, 模式 = "", 现 = [], 指 = 0;

  // 样式跟着自己走（同 todos.js / archive.js 那份习惯）：app.css 已经五万字符，
  // 一个局部浮层再去那儿插一块，以后谁也不敢删。
  const 样 = `
/* 候选面板：长在发言框上沿之上，底色/圆角/阴影跟 #待办层（todos.js）同一款，看着是一套东西。 */
#令单{position:fixed;z-index:96;display:flex;flex-direction:column;overflow:hidden;
  max-height:min(46vh,340px);background:var(--卡片底);border:1px solid var(--borderMuted);
  border-radius:12px;box-shadow:0 14px 34px rgba(0,0,0,.55)}
#令单[hidden]{display:none}   /* 铁律：display:flex 顶掉 UA 的 [hidden]，必须自己写回来 */
.令题{flex:0 0 auto;padding:6px 11px 4px;font-size:11px;color:var(--dim);
  border-bottom:1px solid var(--borderMuted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.令滚{flex:1;min-height:0;overflow:auto;padding:3px 0}
.令项{display:flex;align-items:baseline;gap:8px;padding:6px 11px;cursor:pointer}
.令项.选{background:var(--selectedBg);outline:1px solid var(--mdLink,#4a9eff)}
.令名{flex:0 0 auto;color:var(--accent);font-size:13px;white-space:nowrap}
.令说{flex:1 1 auto;min-width:0;color:var(--次要);font-size:12px;
  overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.言文{flex:1 1 auto;min-width:0;color:var(--字);font-size:13px;
  overflow:hidden;text-overflow:ellipsis;white-space:nowrap}   /* 候选就是那句原话，一行摆不下就截，鼠标停上去看全 */
.言尾{flex:0 0 auto;font-size:11px;color:var(--dim)}
/* 手机上那一行装不下「名字＋一句说明」：改成上下两句，说明允许折行——
   看不懂的那句才是重点，trunc 掉就白列了。 */
@media (max-width:820px){
  .令项{flex-direction:column;align-items:flex-start;gap:1px;padding:7px 11px}
  .令说{white-space:normal}
  .言尾{align-self:flex-end}
}
`;

  function 装样式() {
    if (document.getElementById("令单样式")) return;
    const s = document.createElement("style");
    s.id = "令单样式";
    s.textContent = 样;
    document.head.appendChild(s);
  }

  function 建层() {
    装样式();
    层 = document.createElement("div");
    层.id = "令单";
    层.hidden = true;
    表头 = document.createElement("div"); 表头.className = "令题";
    滚 = document.createElement("div"); 滚.className = "令滚";
    层.append(表头, 滚);
    document.body.appendChild(层);
    // mousedown 只挡失焦（点面板别把输入框的焦点丢了），动作留在 click 上做一遍就够。
    层.addEventListener("mousedown", (事) => 事.preventDefault());
  }

  function 摆位() {
    const 框 = document.querySelector(".发言框");
    if (!框 || !层) return;
    const 尺 = 框.getBoundingClientRect();
    层.style.left = Math.max(8, 尺.left) + "px";
    层.style.right = Math.max(8, window.innerWidth - 尺.right) + "px";
    层.style.bottom = Math.max(8, window.innerHeight - 尺.top + 6) + "px"; // 长在发言框上沿之上，不盖住它
  }

  function 关面板() { if (层) 层.hidden = true; 模式 = ""; 现 = []; 指 = 0; }

  function 开面板(模, 题, 项集) {
    if (!层) 建层();
    模式 = 模; 现 = 项集; 指 = 0;
    表头.textContent = 题;
    画();
    摆位();
    层.hidden = false;
  }

  function 画() {
    滚.replaceChildren();
    现.forEach((项, 序) => {
      const 条 = document.createElement("div");
      条.className = "令项" + (序 === 指 ? " 选" : "");
      if (模式 === "令") {
        const 名 = document.createElement("b"); 名.className = "令名"; 名.textContent = 项.令;
        const 说 = document.createElement("span"); 说.className = "令说";
        说.textContent = 项.名 + "｜" + 项.说 + (项.类 === "令" ? "（发给 Pi）" : "（本站）");
        条.append(名, 说);
      } else {
        const 文 = document.createElement("span"); 文.className = "言文"; 文.textContent = 项.文;
        条.title = 项.文; // 一行截断了，鼠标停一会儿／手机长按看全文
        const 尾 = document.createElement("span"); 尾.className = "言尾";
        尾.textContent = `#${项.ID} ${项.时} ${项.态}`; // 把库里那行的号摆出来：一眼对得上是哪一行
        条.append(文, 尾);
      }
      条.onclick = () => 落定(序);
      滚.appendChild(条);
    });
  }

  function 挪(朝上) {
    指 = (指 + (朝上 ? -1 : 1) + 现.length) % 现.length; // 到底到顶、到顶到底（老板 2026-12-07 重申）：没挑中之前单子不消失、也不许把按键当“到头了”吞掉
    画();
    const 条 = 滚.children[指];
    if (条 && 条.scrollIntoView) 条.scrollIntoView({ block: "nearest" });
  }

  function 落定(序) {
    const 项 = 现[序];
    const 框 = document.getElementById("输入");
    if (!项 || !框) return;
    const 模 = 模式; // ★先抓在手再关面板：关面板() 会把 模式 清成空串，在那以后读它就永远认不出「言」了
    关面板();
    if (模 === "言") { 写框(框, 项.文); 框.focus(); return; }   // 挑中那句 → 原话填回框，接着改或直接发
    if (项.办) { 写框(框, ""); 项.办(); return; }                     // 本站动作：那个「/」是手势，一起吃掉
    写框(框, 项.令);                                                  // Pi 指令只填不发：回车这一下得人自己按
    框.focus();
    提示("命令已填好，按回车发出");
  }

  // "/" 那一头：整段就是一个 /词 才列，写了第二个词就是人在打正文，立刻闭嘴
  function 刷命令() {
    const 框 = document.getElementById("输入");
    if (!框) return;
    const 串 = 框.value.replace(/^\s+/, "");
    if (!串.startsWith("/") || /\s/.test(串)) { if (模式) 关面板(); return; } // 两种候选都得让路：人在打正文
    const 筛 = 串.slice(1).toLowerCase();
    const 中 = 令集.filter((项) => !筛
      || 项.令.toLowerCase().includes(筛) || 项.名.toLowerCase().includes(筛) || 项.说.toLowerCase().includes(筛));
    // 名字打头命中的排前面，再按表序：光按包含匹，「/新」会把「/重新加载」（“重新”含个“新”）
    // 压到「/新建会话」前面，回车就落错一条。
    const 分 = (项) => 项.令.toLowerCase().startsWith(串) ? 0  // ★比的是带斜杠的 串：拿 筛 比，命令名开头是个「/」，永不成立
      : (项.令.toLowerCase().includes(筛) ? 1 : 2);
    中.sort((a, b) => 分(a) - 分(b));
    if (!中.length) { if (模式) 关面板(); return; } // 越打越不像命令就别拦路
    开面板("令", "命令：↑／↓ 挑，回车填好（发给 Pi 的那几条要再按一次回车才发出去）", 中);
  }

  // ↑ 那一头：把这个会话我的发言列出来（服务端已按时间倒序）
  async function 开言面板() {
    const 会 = 会话号();
    if (!会) { 提示("还没选会话：先点左栏里那一行，最近发言是跟着会话走的"); return; }
    const 只 = await 取言(会);
    if (!只.length) {
      提示(言剔了 ? `这一会话最近 ${拉上限} 句里没挑出发言：净是 / 开头的命令（剔了 ${言剔了} 条）`
                   : "这个会话里你还没说过话");
      return;
    }
    const 框 = document.getElementById("输入");
    if (!框) return;
    const 尾 = 言剔了 ? `，已剔掉 ${言剔了} 条 / 开头的命令` : "";
    开面板("言", `这个会话我说过的 ${只.length} 句（最近在上${尾}）：↑／↓ 挑，回车填回发言框`, 只);
  }

  // ── 按键：一处管到底 ──────────────────────────────────────────────────────
  // ★挂 document 的**捕获**阶段：同元素上的监听按注册顺序跑，capture 标志在 target 上不管用，
  //   只有排在祖先上的捕获一定先于 #输入 自己那批（chatbox.js 的回车发送就在那儿）。跟 弹输入框 同一招。
  document.addEventListener("keydown", (事) => {
    const 框 = document.getElementById("输入");
    if (!框 || 事.target !== 框 || 事.isComposing) return; // 输入法选词那一下不抢，半截拼音不算键
    if (层 && !层.hidden) {
      if (事.key === "ArrowDown") { 事.preventDefault(); 事.stopPropagation(); 挪(false); }
      else if (事.key === "ArrowUp") { 事.preventDefault(); 事.stopPropagation(); 挪(true); }
      else if (事.key === "Enter" || 事.key === "Tab") { 事.preventDefault(); 事.stopPropagation(); 落定(指); }
      else if (事.key === "Escape") { 事.preventDefault(); 事.stopPropagation(); 关面板(); } // 先关面板，别把框里的字一起清了
      return;
    }
    if (事.key !== "ArrowUp") return;
    // 光标落在多行中间那是挪光标，绝不抢（否则一段话根本没法编辑）
    if (框.value !== "" && !首行(框)) return;
    事.preventDefault(); 事.stopPropagation(); // 取数要等网络，preventDefault 必须现在就做，等回来就来不及了
    void 开言面板();
  }, true);

  // 输入与选词落定后都重算一次：手机输入法把「/」打上屏走的是 input，不保证有 keydown
  document.addEventListener("input", (事) => {
    const 框 = document.getElementById("输入");
    if (!框 || 事.target !== 框) return;
    if (程序写入) { 关面板(); return; } // 我自己写进框的那一下（挑中的那句、落定的命令）不该把面板弹回来：
                                        // 挑中一句 /结束进程 就弹候选，下一次 ↑ 会被面板接走，历史再也翻不动
    // ★没真正挑中之前，候选不许消失（老板 2026-12-07）：挑发言那一头挂的就是那张名单，
    //   框里多一个字少一个字都不代​​表“不选了”；只有挑中、Esc、点了面板外才算。打「/」那一头相反：它靠输入现筛。
    if (模式 === "言" && !框.value.replace(/^\s+/, "").startsWith("/")) return;
    刷命令();
  }, true);

  // 点别处：面板收起（点输入框不算，那还在挑）。★滚动不再关面板：面板是 fixed 贴在发言框上方的，
  // 中间栏每 1.2 秒刷新那一滚、还有 ↑↓ 挑时 scrollIntoView 自己那一滚，都跟发言框没关系——
  // 原先拿捕获阶段抓“任何元素滚动”，等于人还在挑、名单被中间屏自己刷新一把关掉（老板 2026-12-07 报）。
  document.addEventListener("pointerdown", (事) => {
    if (!层 || 层.hidden) return;
    if (层.contains(事.target) || 事.target.id === "输入") return;
    关面板();
  }, true);
  addEventListener("resize", () => { if (层 && !层.hidden) 摆位(); });
  addEventListener("resize", () => { if (层 && !层.hidden) 摆位(); }); // 窗口改了重摆位就行，不关：关了等于又把单子持了

  // 手机上没有 ↑ 这颗键（老板主力就是手机）。原先在发言框左边放了一颗同款小钮，老板 2026-12-08 定：
  // 钮摘掉（电脑上用不上），改成**长按发言框约半秒**——同一个入口 开言面板()，不开第二条取数路。
  // 键盘 ↑ 照旧留着：电脑上它比长按顺手得多。
  const 言框 = document.getElementById("输入");
  if (言框) {
    let 表时 = 0, 起点 = null;
    const 收手 = () => { if (表时) { clearTimeout(表时); 表时 = 0; } 起点 = null; };
    言框.addEventListener("touchstart", (事) => {
      收手();
      const 点 = 事.touches[0];
      起点 = { x: 点.clientX, y: 点.clientY };
      表时 = setTimeout(() => {
        表时 = 0;
        言框.focus();
        // 长按到半秒系统已经在选词了（手机输入法那套放大镜／把手），先把选区折回一个点，
        // 再把面板递出去。★不在 touchstart 里 preventDefault：那一挡会连“点一下发言框”的聚焦与弹键盘一起挡掉。
        const 头 = 言框.selectionStart || 0;
        try { 言框.setSelectionRange(头, 头); } catch (e) {}
        if (navigator.vibrate) { try { navigator.vibrate(8); } catch (e) {} } // 震一下当“够久了”的准信，不震就再按住
        void 开言面板();
      }, 550);
    }, { passive: true });
    言框.addEventListener("touchmove", (事) => {
      if (!表时 || !起点) return;
      const 点 = 事.touches[0];
      // 挪手指是在划字、找光标，不算长按；阈值给宽一点，人按住不动本来就会飘
      if (Math.abs(点.clientX - 起点.x) > 12 || Math.abs(点.clientY - 起点.y) > 12) 收手();
    }, { passive: true });
    言框.addEventListener("touchend", 收手, { passive: true });
    言框.addEventListener("touchcancel", 收手, { passive: true });
  }
})();
