// 发言框接线 —— M1 第一步：选会话、发得出去、看得见、能撤回。
//
// 为什么单独一个文件：app.js 那 360 行全是左栏／登录的事，发言这条链子自己一套
// 状态（选中会话、增量游标）。混进去以后两边都不敢动。
// 依赖 app.js 的全局助手：提示(文字) —— 所以 <script> 必须排在它后面。
//
// ★发言目标 = 左栏点中的那一行（老板 2026-11-22：必须选中左栏的对象才能发送）。
//   ★2026-11-29 解限：那一行只要有会话文件（会话ID>0）**或**有一个明确的 Pi 进程（带身份）
//   就能发——原先只有前一种，于是「进程明明连着、档还没派」那一行怎么看都发不出去。
//   不弄「发到 ▾」下拉：左栏本来就是会话清单，再摆一个选择器等于把同一个决定问两遍，
//   还会两边不同步。app.js 每行都带 data-会话，左键又没绑过东西，直接拿来做选中。
(() => {
  const 状态 = { 会话: 0, 身份: "", 会话名: "", 游标: 0, 游标ID: 0, 装好: false };

  // 滚动跟随不在这里：整块 #时间线 现在只有一条流（archive.js 画的会话档条目），
  // 那份 滚动跟随 也只有一枚，挂在 archive.js 的 开实时会话 里（语义全在 scroll.js）。
  // 原先这里还有一份、还靠 window.聊天室模式 跟 archive 抢这块屏——2026-11-29 合并后没有那两回事了。

  // 气泡配色跟 pi：人说的话用 --userMessageBg（pi 导出里 user-message 就是这块蓝底、不描边），
  // Pi 说的话在 pi 里连底色都没有——这里给一层 --卡片底，是为了长流里还看得出块边界。
  const 样 = `
.fw-标{color:var(--dim)}
.fw-气{margin:0 0 calc(var(--行高) / 2);padding:calc(var(--行高) / 2) 10px;border-radius:4px;
  background:var(--页面底);border:1px solid var(--边);max-width:100%}
/* 我发出去的那一侧靠右摆（.时间线 是 flex column，align-self 才推得动）：流里一眼分得清哪句是自己说的。
   宽度卡到 min(92%,760px)：不给上限的话气泡仍是整宽，右对齐根本看不出来。 */
.fw-气.我{background:var(--userMessageBg);border-color:var(--border);color:var(--userMessageText);
  align-self:flex-end;max-width:min(92%,760px)}
.fw-头{display:flex;align-items:center;gap:8px;font-size:10px;color:var(--dim);opacity:.8;margin-bottom:3px}
.fw-体{white-space:pre-wrap;word-break:break-word;font-size:var(--字号);line-height:var(--行高)}
.fw-撑{background:none;border:1px solid var(--borderMuted);border-radius:3px;color:var(--muted);
  font-size:11px;padding:0 5px;cursor:pointer}
.fw-撑:hover{color:var(--error);border-color:var(--error)}
.fw-令{color:var(--warning);border:1px solid var(--warning);border-radius:3px;padding:0 5px}`;

  function 装样式() {
    if (document.getElementById("fw-样式")) return;
    const s = document.createElement("style");
    s.id = "fw-样式";
    s.textContent = 样;
    document.head.appendChild(s);
  }

  async function 后JSON(路径, 字段) {
    const 响 = await fetch(路径, {
      method: "POST",
      credentials: "same-origin",
      // ★no-store：同 archive.js 拉一回 那条——服务端停了不能拿缓存旧应答假装“成功”。
      //   这里尤其要紧：校验会话 拿“成功但列表空”会把人选中的那一行默默清掉。
      cache: "no-store",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams(字段 || {}).toString(),
    });
    return 响.json().catch(() => ({ 状态: "错", 原因: "HTTP " + 响.status + " 不是 JSON" }));
  }

  // ── 选中态 ─────────────────────────────────────────────────────────────
  // 是中 这一行是不是选中的那条。★两把键，与服务端 托管置选中 一模一样：
  // 有会话号按会话号认；只有这一行本身没会话号（无会话文件、排在表最前那批）才按 身份 认。
  // ★它只看界面自己那份 状态——所以只能当「本地即时反馈」用；作废号、F5 后为空这两种情形
  //   它全都对不上，得由 画选中 退回 data-选中（服务端带回的那一列）去兜。
  function 是中(行) {
    const 号 = Number(行.dataset["会话"]) || 0;
    if (号) return 号 === 状态.会话;
    return !!状态.身份 && !状态.会话 && (行.dataset["身份"] || "") === 状态.身份;
  }

  function 画选中() {
    const 行们 = Array.from(document.querySelectorAll("#会话列表 [data-会话]"));
    // ★本地这份优先（刚点下去、服务端还没落库也要立刻亮）；但它指的是一个不在这张表里的号时
    //   就当没有，改看库里那一列。不这样就会：接管之后 选中 已经跟着挑到目标行，界面还攒着那条
    //   作废的旧号 → 整栏一行都不亮，中间那块屏也跟着空（2026-12-03 实测就是这个形状）。
    const 目标 = 行们.find(是中) || 行们.find((行) => Number(行.dataset["选中"] || 0) === 1);
    行们.forEach((行) => {
      const 中 = 行 === 目标;
      行.style.outline = 中 ? "1px solid var(--border)" : "";
      行.style.outlineOffset = 中 ? "-1px" : "";
    });
    // ★没选中就不给发：按钮直接 disabled，比"点了再弹一句提示"诚实。
    //   ★2026-11-29 解限（老板：「只要有明确的 Pi 进程或会话文件，被选中，就能发言」）：
    //   两把键命中一把就亮——有会话ID（有档）或有 身份（那一行确实有一个 Pi 进程）。
    //   服务端 处理发言 拿同一口径再挡一遍，不靠界面自觉。
    const 钮 = document.getElementById("发送");
    if (钮) {
      const 可发 = !!(状态.会话 || 状态.身份);
      钮.disabled = !可发;
      钮.style.opacity = 可发 ? "1" : ".38";
      钮.style.cursor = 可发 ? "pointer" : "not-allowed";
      钮.title = 状态.会话
        ? "发送"
        : (状态.身份
          ? "发给这个 Pi 进程（它还没有会话文件：Pi 收到第一句会自己建一份，那一行会自己换上会话号）"
          : "先在左栏点一行：有会话文件或有 Pi 进程的那一行都能当发言对象");
    }
  }

  let 本地刚点 = 0; // 最近一次「人在界面上亲手点了一行」的时刻（防抖用，见 校验会话）

  function 选中会话(号, 身份, 名) {
    本地刚点 = Date.now();
    状态.会话 = Number(号) || 0;
    状态.身份 = 身份 || "";
    状态.会话名 = 名 || ""; // 递给 archive.js 当抬头用（会话#N 后面那个名字）
    状态.游标 = 0;
    状态.游标ID = 0; // 换会话＝换屏：徽标要整条会话的账，不能拿上一条的游标去接
    画选中();
    报选中(); // ★把“选了哪一行”同步给服务端的会话托管表（那一行 选中=1，其余清零）
    void 拉徽标(true); // 立刻换屏，不等下一轮那 3 秒
  }

  // 报选中 服务端那张内存表也要知道“界面此刻在哪一行”（老板 2026-11-25）。
  // 定位键两把，照老板原话“对应的会话ID或身份（无会话时）”：有会话用 会话ID，没有就用 身份。
  // ★不卡界面：报失败只进 console，不弹提示也不抖本地高亮——那一行在眼前就是选上了，
  //   服务端那一格下一轮 校验会话 会补报（页面开在服务端重启之后也能重新对上新表）。
  function 报选中() {
    if (!状态.会话 && !状态.身份) return;
    后JSON("/置选中", { 会话ID: 状态.会话, 身份: 状态.身份 }).then((结) => {
      if (结 && 结.状态 !== "ok") console.warn("[发言框] 置选中未被接受：", 结.原因 || 结);
    });
  }

  // 按选中补 把界面这份状态对齐到列表里带着 选中=1 的那一行——服务端那一格才是真值。
  // 抽出来是因为两种情形都要它：① 界面本来就是空的（F5、重开页面）；② 界面攒着的那个号已经不作数了
  // （接管之后原来那行被作废，号还留在手里）。②以前只清空、等下一轮才补，中间十来秒既没高亮
  //   也没内容，还甲一句「刚才选的那条会话没了」——其实是挑到目标行去了，不是没了。
  function 按选中补(表) {
    const 记 = 表.find((会) => Number(会.选中 || 0) === 1);
    if (!记) {
      画选中();
      return false;
    }
    // ★就调 选中会话——它就是「左栏那一行被点了一下」的全部动作：设状态 → 画高亮 → 换屏。
    //   老板 2026-12-03 定的正是这一句：显示被选项的同时再走一次点击，两边一次对齐。
    //   （它多带一次 报选中 往返不算问题：库里那一格本来就是真值，报回去还是同一个数。）
    选中会话(记.会话ID || 记.ID || 0, 记.身份 || "", 记.名称 || "");
    return true;
  }

  // 校验会话 左栏每 5 秒重画一次，行对象是新的；服务端也可能把会话收掉。
  // 所以只问"我选的那条还在不在"，不在就清空——不拿列表去覆盖人的选择。
  //
  // ★反向也得对账（修"刷新后被选项失焦"）：F5、点派活/归档这类整页导航、重开页面之后，
  //   界面这份状态是空的，而服务端托管表那格 选中=1 一直记着人停在第几行，/会话列表
  //   本来就把 选中 一路带回来。原先 状态 空 就直接 return，于是刷新一次左栏一片没高亮、
  //   发送钮灰死，非得再点一行才回来——那一行明明还挂在服务端的账上。现在先按它把自己补回来。
  async function 校验会话() {
    const 结 = await 后JSON("/会话列表", {});
    const 表 = 结.会话 || 结.列表 || [];
    if (!状态.会话 && !状态.身份) {
      按选中补(表);
      return;
    }
    if (状态.会话) {
      const 在 = 表.find((会) => String(会.会话ID || 会.ID) === String(状态.会话));
      if (!在) {
        状态.会话 = 0;
        状态.身份 = "";
        // ★就地按库里的 选中 补回来，不等下一轮：接管之后那一格已经跟着挑到目标行了，照它回来就完。
        //   补不上（确实一行都没有）才甲那句提示。
        if (!按选中补(表)) 提示("刚才选的那条会话没了，重新点一行");
      } else {
        // 库里确实有一行 选中=1、却不是界面这一行 → 服务端那一格是权威（切档接管就是把 选中 挑到目标行），
        // 以库为准再「点」一次。★但人刚点过就给他 8 秒：报选中 是异步的，那几秒库里还停在旧行，
        // 不防这一手会把人正在看的屏抢走。
        const 库中 = 表.find((会) => Number(会.选中 || 0) === 1);
        const 刚点过 = Date.now() - 本地刚点 < 8000;
        if (库中 && !刚点过 && String(库中.会话ID || 库中.ID) !== String(状态.会话)) {
          按选中补(表);
        } else if (Number(在.选中 || 0) !== 1) {
          报选中(); // 服务端重启过、那张内存表重建了 → 把选中重新挂回去
        }
      }
    } else {
      // 选中的是排在表最前那批（无会话文件）：没会话ID 可查，只能按 身份 对
      const 在 = 表.find((会) => !Number(会.会话ID || 0) && String(会.身份 || "") === 状态.身份);
      if (!在) {
        状态.身份 = "";
        提示("刚才选的那条“等派活”进程没了（被摘掉了，或已经派过活），重新点一行");
      } else if (Number(在.选中 || 0) !== 1) {
        报选中();
      }
    }
    画选中();
  }

  // ── 拉徽标：中间那条流的「发言侧」账，交给 archive.js 贴回对应那条 user 气泡 ──────────
  //   ★2026-11-29 老板令合并：这里**不再往 #时间线 画发言气泡**。那块屏只有一条流（会话档条目），
  //   网页发言本来就是档里那条 user 条目（插件把它 sendUserMessage 喂进 Pi），所以只把 发言记录
  //   身上那几根轴（谁说的／状态／能否撤回）做成徽标，按正文对回原处。一条流、零重复。
  //   游标仍是复合的（时间, ID），跟服务端取序同一根轴：除重后重说复用旧行、ID 保持小值，
  //   服务端按时间取序，这边换轴就会让重说的那句永远落在游标后面、界面一动不动。
  const 没会话话术 =
    "还没选会话：点左栏任意一行，看的就是那条会话的内容——往上翻是这份会话文件本身，新内容一直在底下涨。";

  // ── 无档流水：选中的那一行只有 Pi 进程、还没会话文件时，中间栏摆「你对它说过哪些话」───
  //   ★这不违反「绝不自己画一堆发言气泡」那条禁令：那条针对的是**有档**的会话——那块屏只有
  //   一条流（archive.js 画的会话档条目），网页发言就是档里那条 user 条目，画两遍就是两套并存。
  //   无档那一行根本没有档可读，这块屏除它以外没人画，所以这里画的就是唯一的一条流。
  //   取数只多一个哨兵：会话ID=无档哨兵（服务端 -2），服务端按「当前登录用户 ＋ 那些 会话ID=0
  //   的发言」筛（发言.go 处理增量），界面传不进别人的号。
  const 无档哨兵 = -2; // 与服务端 时间线仅无档 同值，两处必须一起改
  const 无档抬头 = "";   // ★老板 2026-11-30：选中了对象，没有内容就没有内容，**不提示**（句子从界面拿掉了，要查去看运行日志）。
  const 无档屏 = { 身份: "", 条目: [], 画完: -1 };

  function 无档气泡(条) {
    const 气 = document.createElement("div");
    气.className = "fw-气 我";
    const 头 = document.createElement("div");
    头.className = "fw-头";
    头.textContent = 发言号(条) + " " + 状态名(条.状态);
    气.appendChild(头);
    const 体 = document.createElement("div");
    体.className = "fw-体";
    体.textContent = 条.内容;
    气.appendChild(体);
    if (条.可撤回) {
      const 脚 = document.createElement("div");
      const 钮 = document.createElement("button");
      钮.className = "fw-撑";
      钮.textContent = "撤回";
      钮.title = "让插件把它从 Pi 的待发列表里摘掉；已经被 Pi 用掉的撤不回";
      钮.addEventListener("click", () => 撤回(条));
      脚.appendChild(钮);
      气.appendChild(脚);
    }
    return 气;
  }

  function 画无档(台) {
    if (无档屏.画完 === 无档屏.条目.length && 台.childElementCount === 无档屏.条目.length + 1) return; // 没新东西，别抖屏
    // ★容差与 scroll.js 统一成 8px。原先这里写 80：离底还有 80px（大半个行高）也算“在跟手”，
    //   于是人往上翻一点，下一拍整屏重画就把他拽回底部——跟“历史／实时”那个 0/1 开关拧着一干。
    //   不跟手时不跳底，而是把位置**还原**到重画前的地方（整屏重画会改高度，不管它就漂）。
    const 原顶 = 台.scrollTop;
    const 贴底 = 台.scrollHeight - 台.scrollTop - 台.clientHeight <= 8;
    台.replaceChildren(); // 整屏重画：条目少（上限 300），比「只补新增」少一套会错的账
    const 抬 = document.createElement("div");
    抬.className = "档-条";
    if (无档抬头) 抬.textContent = 无档抬头;
    台.appendChild(抬);
    for (const 条 of 无档屏.条目) 台.appendChild(无档气泡(条));
    无档屏.画完 = 无档屏.条目.length;
    台.scrollTop = 贴底 ? 台.scrollHeight : 原顶;
  }

  async function 拉无档流水(强制) {
    const 台 = document.getElementById("时间线");
    if (!台) return;
    if (强制 || 无档屏.身份 !== 状态.身份) {
      // 换行／人按了刷新：游标归零、整屏重摆。★先让 archive.js 停手并把抬头写上去——
      //   它内部会 停刷新 ＋ 现场=null，之后这块屏只剩我们一家在画，不会两头刷。
      无档屏.身份 = 状态.身份;
      无档屏.条目 = [];
      无档屏.画完 = -1;
      状态.游标 = 0;
      状态.游标ID = 0;
      const 屏 = window.会话屏;
      if (无档抬头 && 屏 && typeof 屏.留话 === "function") 屏.留话(无档抬头);
      else 台.replaceChildren();
    }
    const 参 = new URLSearchParams({
      主题ID: -1, 会话ID: 无档哨兵, 游标: 状态.游标, 游标ID: 状态.游标ID, 上限: 300,
    });
    let 结;
    try {
      const 响 = await fetch("/增量?" + 参.toString(), { credentials: "same-origin", cache: "no-store" });
      结 = await 响.json();
    } catch (e) {
      return; // 断线不刷提示：顶上那颗灯负责报链路
    }
    if (结.状态 !== "ok") return;
    for (const 条 of 结.发言 || []) 无档屏.条目.push(条);
    状态.游标 = 结.游标 || 状态.游标;
    状态.游标ID = 结.游标ID || 状态.游标ID;
    画无档(台);
  }

  async function 拉徽标(强制) {
    // ★发言解限（2026-11-29）：选中的那一行只有进程、没会话文件 → 这块屏改摆无档流水。
    if (!状态.会话 && 状态.身份) {
      await 拉无档流水(强制);
      return;
    }
    const 屏 = window.会话屏;
    // archive.js 没加载：这块屏没人画。宁可什么都不动，也绝不退回"自己画一堆发言气泡"——
    // 那正是合并要抹掉的两套并存。
    if (!屏 || typeof 屏.挂徽标 !== "function") return;
    // ★徽标只按会话轴取（2026-12-05）：上面拿的还是主题时间线、拿回来又只留当前会话那几条，
    //   而 /增量 是复合游标——主题与这条会话对不上时那几条被跳过去、游标跟着推进，之后再切回来也补不回来，
    //   表现就是「我发的那句状态牌没了」。左栏那个主题下拉现在真拿去筛左栏列表了（老板 2026-12-05），
    //   人会频繁切档，不拆掉主题轴就是拿徽标的账去陪它。
    if (!状态.会话) {
      if (屏.留话) 屏.留话(没会话话术);
      return;
    }
    // 屏上不是这条会话（或人按了刷新）→ 先让 archive 换过来：整屏重画、1.2 秒轮询、逐字推流全在它那边
    if (强制 || 屏.当前会话() !== Number(状态.会话)) {
      if (typeof window.开实时会话 !== "function") {
        if (屏.留话) 屏.留话("会话内容没加载：archive.js 没取到（F12 看 Network）");
        return;
      }
      await window.开实时会话(状态.会话, 状态.会话名 || "");
    }
    const 参 = new URLSearchParams({
      主题ID: -1, 会话ID: 状态.会话, 游标: 状态.游标, 游标ID: 状态.游标ID, 上限: 300,
    });
    let 结;
    try {
      const 响 = await fetch("/增量?" + 参.toString(), { credentials: "same-origin", cache: "no-store" });
      结 = await 响.json();
    } catch (e) {
      return; // 断线不刷提示：顶上那颗灯负责报链路，重复报反而看不清哪条真要命
    }
    if (结.状态 !== "ok") return;
    // 只留这一条会话的、且没作废的（作废＝等同于这句从没说过，界面上不该再有它的影子）
    const 单 = (结.发言 || [])
      .filter((条) => String(条.会话ID) === String(状态.会话) && Number(条.状态) !== 0)
      .map((条) => ({ 键: 屏.徽标键(条.内容), 画: () => 画徽标(条), 附件: 条.附件 || [] }));
    const 中 = 屏.挂徽标(状态.会话, 单);
    // ★对不上要吭声：徽标按正文对账，Pi 那边改过字（重说、补进上下文、被模板改写）就会对不上。
    //   瞒着不报，人只会以为"我发的那句不见了"——这是合并后唯一会丢可见性的地方，必须自己报。
    if (单.length && 中 < 单.length) {
      提示(单.length - 中 + " 条发言没在会话档里对上（档里的正文与这里不完全相同），它们仍留在库里的账上");
    }
    状态.游标 = 结.游标 || 状态.游标;
    状态.游标ID = 结.游标ID || 状态.游标ID;
  }

  function 状态名(s) {
    const 表 = { "-1": "撤回中", 0: "作废", 1: "待发", 2: "已交给插件", 3: "Pi 已用掉" };
    return 表[String(s)] || String(s);
  }

  // 画徽标 一枚贴在那条 user 气泡头上的小牌：发言号＋状态，能撤的带一颗「撤回」。
  // ★一律 textContent 建节点，不拼 innerHTML：状态名 碰上库里冒出的新值会原样回显，
  //   拼进 HTML 等于拿服务端字段当模板用（这条规矩从旧的 画() 原样继承过来）。
  function 画徽标(条) {
    const 片 = document.createElement("span");
    const 加 = (文, 类) => {
      const 个 = document.createElement("span");
      个.textContent = 文;
      if (类) 个.className = 类;
      return 个;
    };
    片.appendChild(加(发言号(条) + " " + 状态名(条.状态)));
    if (条.可撤回) {
      const 钮 = document.createElement("button");
      钮.className = "fw-撑";
      钮.textContent = "撤回";
      钮.title = "让插件把它从 Pi 的待发列表里摘掉；已经被 Pi 用掉的撤不回";
      钮.addEventListener("click", () => 撤回(条));
      片.appendChild(钮);
    }
    return 片;
  }
  // 发言号 徽标上那个号：合并后发言不占独立气泡，号得靠徽标递到档条目头上去。
  const 发言号 = (条) => "发言#" + 条.ID;

  async function 撤回(条) {
    const 结 = await 后JSON("/撤回发言", { 发言ID: 条.ID });
    if (结.状态 !== "ok") {
      提示("撤不回：" + (结.原因 || "服务端拒绝"));
      return;
    }
    提示(结.文案 || "已挂起撤回");
    const 框 = document.getElementById("输入");
    if (框) {
      // 撤回目的之二：改好重发。内容先回到发言框，别让人重新打一遍。
      框.value = 条.内容;
      框.focus();
    }
    await 拉徽标();
  }

  async function 发送() {
    const 框 = document.getElementById("输入");
    if (!框) return;
    const 内容 = 框.value.trim();
    const 图 = typeof window.待发附件 === "function" ? window.待发附件() : { IDs: "", 数: 0, 在传: false, 没传成: false };
    if (!内容 && 图.数 === 0) return; // 只贴图不打字也算一句（服务端会兜成【图片】）
    if (!状态.会话 && !状态.身份) {
      // 兜底：按钮已经 disabled，这里防的是键盘绕过（回车）和将来别处直接调 发送()
      提示("还没选对象：先点左栏里那一行——有会话文件或有 Pi 进程的那一行都能发");
      return;
    }
    // ★图没齐就不发：图比字娇贵——字进了库就丢不了，图还在浏览器手里／还在路上，
    //   此时发出去就是「话发了图没了」，事后补不回来。宁可让人多等半秒。
    if (图.在传) { 提示("图还在传，传完再发"); return; }
    if (图.没传成) { 提示("有图没传上去：点那块红图重传，或删掉它再发"); return; }
    const 结 = await 后JSON("/发言", { 会话ID: 状态.会话, 内容, 附件IDs: 图.IDs });
    if (结.状态 !== "ok") {
      提示("没发出去：" + (结.原因 || "未知"));
      return;
    }
    框.value = "";
    框.style.height = "auto";
    if (typeof window.待发附件清空 === "function") window.待发附件清空(); // 图已经挂到发言上了，排里不该再摆一份
    // 图数 以服务端报回来的为准。挂不满不是错：重说同一句时 同内容顶回 会复用原行，
    // 而重贴的那张图 sha256 一模一样——服务端按「这句上已经有这张图」把它剔掉（剔重），不该摆两份。
    let 图报 = "";
    if (图.数) {
      const 实挂 = 结.图数 == null ? 图.数 : 结.图数;
      const 剔 = 结.剔重 || 0;
      图报 = "，图 " + 实挂 + " 张"
        + (剔 ? "（同一张图本来就在这句上，重复的 " + 剔 + " 张已并掉）"
          : (实挂 < 图.数 ? "（有图对不上号，原因在服务端日志）" : ""));
    }
    提示("已发（发言#" + 结.ID + 图报 + "）");
    // 合并后这句会自己浮到屏上：它以 user 条目落进智能体的档，archive.js 那一轮（1.2 秒）摆出来，
    // 下一轮 拉徽标 再把「发言#N 状态」贴到它头上。什么都不用跳，跳了反而把人家正看着的东西抖掉。
    // ★徽标按会话轴取，与主题无关（见 拉徽标 里那条），所以发完不需要再“把时间线对齐到会话所属主题”——
    //   那是旧那版拿主题时间线当屏时留下的动作，2026-12-05 拆主题轴时一起退。
    if (!状态.会话) {
      await 拉无档流水(); // 无档那一行：流水自己会涨
      return;
    }
    await 拉徽标(); // 立刻刷一次：等下一轮要几秒，发完看不到东西最容易被当成没发出去
  }

  function 装() {
    if (状态.装好 || !document.getElementById("发送")) return;
    状态.装好 = true;
    装样式();

    // 输入区顶上那条「当前会话 会话#113 ＋一句长提示」已于 2026-11-28 按老板令整行删除，连容器一起：
    //   发给谁，左栏那一行的高亮与发送钮灰不灰已经说了。它身上那颗「← 回聊天」也于 2026-11-29 合并时抹掉：
    //   中间只有一条流，往上翻是历史、到底就是实时，不存在「回」去哪。

    // 左键选中：事件委托挂在 #会话列表 上。app.js 每 5 秒重画一次行，给单行绑是绑不住的
    // （新行没有监听器），挂在容器上才活得下来；重画完靠 MutationObserver 把高亮补回来。
    const 列表 = document.getElementById("会话列表");
    if (列表) {
      列表.addEventListener("click", (事) => {
        const 行 = 事.target.closest && 事.target.closest("[data-会话]");
        if (!行) return;
        选中会话(行.dataset["会话"], 行.dataset["身份"] || "", 行.dataset["名"] || "");
        // ★老板 2026-11-24 定、2026-11-29 合并到位：点一行＝这块屏就换成那条会话的内容，
        //   同一条流里往上翻就是这份会话文件本身，到底就是实时——没有「切视图」这回事，
        //   所以这里只调 选中会话（它自己会叫 拉徽标 去换屏），不再另点一次 开实时会话。
        if (!(Number(行.dataset["会话"]) || 0)) {
          // 排在表最前那批还没有会话文件，也就没有档可读——但话能发（2026-11-29 解限），
          // 所以这里只报实情＋下一步，不再拦着人说“发不了”。
          // ★老板 2026-11-30：选中了对象，没有内容就没有内容，**不提示**（句子从界面拿掉了，要查去看运行日志）。
        }
      });
      new MutationObserver(() => 画选中()).observe(列表, { childList: true, subtree: true });
    }

    const 钮 = document.getElementById("发送");
    const 框 = document.getElementById("输入");
    钮.addEventListener("click", 发送);
    框.addEventListener("keydown", (事) => {
      // 回车发送、Shift+回车换行（占位文案就是这么写的）；isComposing 防中文输入法
      // 选词那一下回车被当成发送——那会把半截拼音发出去。
      if (事.key === "Enter" && !事.shiftKey && !事.isComposing) {
        事.preventDefault();
        发送();
      }
    });
    框.addEventListener("input", () => {
      框.style.height = "auto";
      框.style.height = Math.min(框.scrollHeight, 160) + "px";
    });

    // 左栏那个主题下拉不再往这块屏上伸一手（2026-12-05）：徽标只按会话轴取，取数与主题无关；
    // 它现在唯一的用户是左栏列表（app.js 描() 拿它收窄到那一档），少一处“同一个下拉两处各自解读”。

    // 这块屏只有一个刷新入口：拉徽标（它顺带负责把屏换成当前这条会话，画条目与逐字流在 archive.js）。
    // 旧的 window.时间线重拉 随「聊天视图」一起于 2026-11-29 删除——没有两个视图，就没有互相喊话的必要。
    // 当前会话号／名递给 attach.js：上传时登记归属用（那边只读不写，选中态的唯一真相仍在这儿）。
    window.当前会话号 = () => 状态.会话;
    window.当前会话名 = () => 状态.会话名 || "";

    画选中();
    setInterval(校验会话, 5000); // 选中的那条被收掉了要说一声
    setInterval(async () => {
      if (document.hidden) return; // 页面在后台不拉，省得几十个标签页一起打服务端
      await 拉徽标();
    }, 3000);
  }

  // 输入区本来就在页面上（只是先前被 hidden），所以 DOM 就绪就能接线
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => setTimeout(装, 300));
  } else {
    setTimeout(装, 300);
  }
})();
