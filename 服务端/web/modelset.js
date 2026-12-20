/* 模型设置 —— 设置面板（⚙）里那张「模型」卡片（老板 2026-12-05 令：参考
 * <DeepSeek目录> Harness 的自定义模型界面，做一个给 Pi 配模型的功能，
 * 比如这台机器上 8080 的本地模型）。
 *
 * 【它到底改哪儿】服务端 模型设置.go：Pi 配置根下的 models.json（提供商与模型）
 * 与 settings.json（默认模型）。这里一个字都不自己推算，画的全是服务端回包。
 *
 * 【界面形状照参考项目那一套】一张提供商卡片 + 展开的编辑器：
 *   提供商：Provider ID / 显示名称 / API 地址 / API 协议 / API 密钥（write-only，留空＝不改）
 *   模型：模型 ID / 显示名称 / 上下文窗口 / 最大输出 / 推理 / 图片输入
 *   外加参考项目里最实用的两颗：「获取可用模型」（问端点 /v1/models，勾了直接进表，
 *   顺带把它报的上下文与最大输出填好）与「测试连通」（真发一条最短对话）。
 *
 * 【密钥】服务端从不把 apiKey 送到浏览器上，界面上这一格永远是空的：
 *   留空保存＝保持已存的不动；勾「清掉已存的密钥」才删。测试/探测要密钥时服务端自己回文件里取。
 *
 * 【自成一套】样式自己注、请求自己发、菜单自己造，不借 app.css 的类；
 *   只在 提示() 可用时顺手往状态条写一句（取不到就算了）。与 resview.js 同一个走法。
 */
(() => {
  const 协议表 = [
    ['openai-completions', 'OpenAI Chat Completions（llama.cpp、vLLM、Ollama、多数中转站都是它）'],
    ['openai-responses', 'OpenAI Responses'],
    ['anthropic-messages', 'Anthropic Messages'],
    ['google-generative-ai', 'Google Generative AI'],
    ['mistral-conversations', 'Mistral Conversations'],
  ];
  // 协议名有两个长度：卡片头上要短的（后面还有地址与密钥状态挤在同一行），
  // 编辑器下拉里要带那句"哪种端点是它"的说明。

  const 样式 = `
.m卡{display:flex;flex-direction:column;gap:8px;padding:2px 0 10px;font-size:13px}
.m顶{display:flex;align-items:center;gap:8px;flex-wrap:wrap;color:var(--muted,#9aa0a6)}
.m顶 code{color:var(--text,#e8e8e8);word-break:break-all}
.m工具{font:inherit;padding:2px 6px;background:var(--bg2,#222);color:var(--text,#e8e8e8);border:1px solid var(--border,#444);border-radius:4px}
/* 端点模型选择窗（照老板给的那两张参考图）。挂在模型夹里面但用 fixed 定位，
   不受面板那层 overflow 裁切，也不会像真 confirm 那样把页面卡住。 */
.m遮{position:fixed;inset:0;background:rgba(0,0,0,.55);z-index:60;display:flex;align-items:center;justify-content:center}
.m窗{width:min(560px,92vw);max-height:78vh;display:flex;flex-direction:column;gap:8px;padding:14px 16px;
  background:var(--bg,#1e2124);border:1px solid var(--border,#444);border-radius:10px;box-shadow:0 12px 40px rgba(0,0,0,.5)}
.m窗头{display:flex;align-items:center;gap:8px;font-size:14px}
.m叉{margin-left:auto}
.m窗体{overflow:auto;flex:1 1 auto;min-height:60px;border:1px solid var(--borderMuted,#4a4f57);border-radius:6px;padding:4px 8px}
.m勾行 button{margin-left:auto}
/* 下半块是可点的：选中哪个模型，上面那张参数表就换成它。 */
.m表 tr[data-挑]{cursor:pointer}
.m表 tr[data-挑]:hover{background:var(--bg2,#222)}
.m表 tr.中{background:var(--bg2,#222);box-shadow:inset 2px 0 0 var(--accent,#5b9dff)}
/* 下半块：整张模型列表用虚线框围起来，里面按「分类」分节摆。 */
.m虚线{border:1px dashed var(--borderMuted);border-radius:8px;padding:8px 10px 10px;margin-top:12px}
.m虚头{color:var(--muted);font-weight:600;margin-bottom:2px}
.m节头{margin:9px 0 3px;color:var(--accent);font-weight:600}
.m节头 i{margin-left:6px;color:var(--dim);font-style:normal;font-weight:400}
/* 列表里每个模型右侧都有自己的「删除」，表头不再换行折字。 */
.m虚线 th{white-space:nowrap}
.m虚线 .m动{text-align:right;white-space:nowrap}
/* 模型表 自己的小标题行（「加一行」归到这里来），以及最下面那颗「保存」。 */
/* m表头 那两条删了（2026-12-13）：按钮行改成 .m行＋.m钮左 后 HTML 里再没人用这个类，
   我之前连着两轮给它加 margin 全是白加——这就是"看着没效果"的真相。间距归 .m探行 管。 */
.m探行{margin-top:26px} /* 「获取可用模型／测试连通」这一行与上面密钥框的间距（老板 2026-12-13：边框贴成一条线了） */
.m右{margin-left:auto}
/* 内存里改过、还没写盘的行，在列表里标出来 */
.m新{margin-left:6px;color:var(--warning);font-size:11px}
.m存底{display:flex;align-items:center;gap:10px;margin:12px 0 2px}
.m存底 button{margin-left:auto;font-weight:60px;padding:6px 22px}
.m存底 button{font-weight:600;padding:6px 22px}
.m存底 button+button{margin-left:8px}
.m窗 input[type=search]{font:inherit;padding:4px 8px;background:var(--bg2,#222);color:var(--text,#e8e8e8);
  border:1px solid var(--border,#444);border-radius:4px}
.m提{margin-left:auto;display:flex;gap:6px}
.m提 button{padding:3px 9px;border-radius:8px;border:1px solid var(--borderMuted,#4a4f57);
  background:transparent;color:var(--text,#e8e8e8);cursor:pointer;font-size:12px}
.m提 button:hover{background:var(--卡片底,#282c34)}
.m卡头{display:flex;align-items:baseline;gap:8px;flex-wrap:wrap;padding:7px 9px;
  border:1px solid var(--borderMuted,#4a4f57);border-radius:10px;background:rgba(255,255,255,.03)}
.m名{font-weight:600}
.m号{color:var(--muted,#9aa0a6);font-family:ui-monospace,Consolas,monospace;font-size:12px}
.m默认{color:#7ee787;font-size:12px}
.m地{flex:1 1 100%;color:var(--muted,#9aa0a6);font-family:ui-monospace,Consolas,monospace;
  font-size:12px;word-break:break-all}
.m钮{margin-left:auto;display:flex;gap:6px}
/* 不靠右的两组小号按钮（表上方那两颗、表头右端那三颗）：.m钮 自带 margin-left:auto，这里不能要 */
.m钮左{display:inline-flex;gap:6px}
.m钮 button,.m动 button,.m钮左 button{padding:2px 8px;border-radius:7px;border:1px solid var(--borderMuted,#4a4f57);
  background:transparent;color:var(--text,#e8e8e8);cursor:pointer;font-size:12px}
.m钮 button:hover,.m动 button:hover,.m钮左 button:hover{background:var(--卡片底,#282c34)}
button.m危险:hover{border-color:#e5534b;color:#ff8a80}
.m表{width:100%;border-collapse:collapse;margin-top:6px;font-size:12px}
.m表 th,.m表 td{padding:3px 6px;border-bottom:1px solid rgba(255,255,255,.07);text-align:left}
.m表 th{color:var(--muted,#9aa0a6);font-weight:400}
/* 容量这两列缩窄：它们就几位数，把空间让给右边的推理／图片／存。 */
.m窄{width:104px}
.m表 input[type=text],.m编辑 input[type=text],.m编辑 input[type=password],.m编辑 select{
  width:100%;box-sizing:border-box;padding:3px 6px;border-radius:6px;
  border:1px solid var(--borderMuted,#4a4f57);background:rgba(0,0,0,.25);color:var(--text,#e8e8e8);font-size:12px}
.m表 input[type=checkbox]{margin:0}
.m键{color:#d29922}
.m无{color:var(--muted,#9aa0a6)}
/* 分组标题行（分类名）：跟提供商卡同一列宽，右边那个「N 家」靠右，一眼看出这堆是一类。 */
.m组{display:flex;align-items:baseline;gap:8px;margin:11px 2px 1px;padding-bottom:3px;
  border-bottom:1px solid var(--borderMuted,#4a4f57);font-size:12px;color:var(--muted,#9aa0a6)}
.m组 b{font-weight:600;color:var(--字,#dfe3e8)}
.m组 span{margin-left:auto}
/* 三块并列，同款虚线框（老板 2026-12-11：有框才像一个整体区域，跟「模型列表」那边统一）。
   外层 .m编辑 只负责竖排与间距，自己不再画框——它原先一路包到最后一行，把「模型列表」套成了框中框。 */
.m编辑{display:flex;flex-direction:column;gap:12px}
.m编辑>.m虚线{margin-top:0}
/* 头一行现在放「分类」输入框：这行光写一句标题太浪费（老板 2026-12-04 令），
   「在动哪一家」缩到右边当小字就够了。 */
.m编头{display:flex;align-items:center;gap:8px;font-size:12px;color:var(--muted,#9aa0a6);
  border-bottom:1px solid var(--borderMuted,#4a4f57);padding-bottom:5px}
.m编头 input{flex:1 1 240px;font-size:13px;padding:3px 6px;background:var(--bg2,#222);
  color:var(--text,#e8e8e8);border:1px solid var(--border,#444);border-radius:4px}
.m谁{margin-left:auto;color:var(--muted,#9aa0a6);font-size:11px;white-space:nowrap}
/* 分类格下面那句说明：下拉列的是全部分类，格子里只管当前这一家——不写这句，上面一个值、下面两节，看着就是矛盾。 */
.m类注{margin:4px 0 1px;font-size:11px;color:var(--muted,#9aa0a6);line-height:1.45}
.m编头 select{flex:0 0 auto;max-width:200px}
.m行{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
.m格{display:flex;flex-direction:column;gap:2px;min-width:150px;flex:1 1 150px}
.m格 b{font-weight:400;color:var(--muted,#9aa0a6);font-size:12px}
 /* 四个勾选一排（老板 2026-12-13）：推理／图片／设为当前使用／启动默认使用。
    ★叫 .m勾排 不叫 .m勾：上面早就有一条 .m勾 是给端点选择窗的勾选列表用的（带 border 跟 max-height:190px），
    同名会把四个勾选套上一圈包线还可能被限高裁掉（老板 2026-12-13 的图）。 */
 .m勾排{display:flex;flex-wrap:wrap;gap:16px;align-items:center;font-size:12px;padding:3px 0}
 .m勾排 label{display:flex;align-items:center;gap:5px;cursor:pointer;white-space:nowrap}
.m话{white-space:pre-wrap;word-break:break-word;font-size:12px;min-height:16px}
.m话.错{color:#ff8a80}
.m话.好{color:#7ee787}
.m勾{max-height:190px;overflow:auto;border:1px solid var(--borderMuted,#4a4f57);border-radius:8px;padding:4px 8px}
.m勾行{display:flex;gap:8px;align-items:center;font-family:ui-monospace,Consolas,monospace;font-size:12px}
/* 面板宽度归 app.css 管（.设置卡.宽 由「模型」夹打开时加上）——
   这屏有选择夹，宽度不能由某一夹自己定，两处打架迟早撞车。 */
`;

  const 编 = (文) => String(文 == null ? '' : 文)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

  let 容器 = null, 清单 = null, 模型编辑 = null, 话 = '', 话类 = '', 端点 = null, 编话 = '', 编话类 = '';

  // ── 与后端唯一的一条线：POST 表单（老板规矩：URL 上永远只有 http://IP:端口 一条）──
  // 顶上组合框选的哪家（Pi / OpenCode / DeepSeek），选一家就重新读一遂那家。
  // 记在 localStorage：盯的就这几家，下次进来不用重选。
  let 工具 = 'Pi';
  try { 工具 = localStorage.getItem('模型工具') || 'Pi'; } catch (e) { /* 隐私模式里 localStorage 会抛，按默认走 */ }
  const 工具表 = ['Pi', 'OpenCode', 'DeepSeek'];
  const 文件名 = (路) => String(路 || '').split(/[\\/]/).pop() || '配置文件';

  // 端点选择窗：探到的模型列表＋勾了哪几个。勾的序号存这里，搜索过滤、窗关再开都不会丢。
  let 端窗 = false;
  // 待删家 两步确认：第一下记下号，第二下才真删。★不能拿按钮文字记状态：画() 一重绘就把它冲回去了。
  let 待删家 = '';
  // 待清空 「清空模型」的两步确认开关（同样不能记在按钮文字上）。
  let 待清空 = false;
  let 端勾 = new Set();
  // 下面列表里选中了哪家哪个模型（上面那张参数表就是它）：拿它给两边都上高亮。
  let 亮家 = '';
  let 亮行 = '';
  // 亮址 跟 亮行 一起才定得住那一行：同一个模型 ID 挂在两个端口上就是两行（老板 2026-12-17），
  //   光看 提供商ID＋模型ID 会两行一起亮、点哪行都装成第一条。空串＝还没定位到具体某一行。
  let 亮址 = '';
  // 当前在编辑的是第几行（按序号，不是按 ID）：同 ID 的两行也能分清楚。
  let 亮序 = null;
  // 密钥格里的占位掩码：设过密钥就摆 8 个星（一眼看出“这家有密码”），提交前一律当“不改”，经不把这串星写进配置。
  const 掩码 = '********';
  const 真密钥 = (值) => (值 === 掩码 ? '' : 值);
  // 【已拆 2026-12-13】内存家（id → 还没写盘的 models）：它与下面的 模型组表 是同一份东西抄两遍，
  //   互抄正是这几天所有串台的根，故连 模型组／内存分类／取组／装组 一起拆光，真值只留 模型组表 一个。
  // ── 模型组表：模型设置的唯一真值（重构 #2）──────────────────────────────────
  // **一行一个模型就是完整的 11 项**（后四项 provName／baseUrl／api／apiKey 就是供应商），一行自成一个完整可存的模型。
  //   「分类」不是实体、也不是另一张表，它只是选择时的筛选条件：按分类筛出来的那份是这张表的**子表**（见 子表()）。
  // 六个动作就够：读配置＝灌表；点一行＝选它填编辑区；确定＝写回这一行；添加＝push 一行；删除＝splice 一行；
  //   保存＝整表交回服务端，由它按「分类＋地址」分组落盘（服务端早就是这个形状，见 模型设置.go 子组／分组）。
  // ★规矩（迁移已完 #10）：模型组表 是唯一真值，读与写都只认它；再出现第二份存模型参数的东西就是 bug。
  //   只留三面管「意图」的旗子，它们不存模型参数：空表（擦过表单）、删光家（逐行删空）、手输分类（新分类名）。
  const 模型组表 = [];
  // 随行 一行模型本身就是完整的 11 项（id／name／contextWindow／maxTokens／reasoning／image ＋
  //   provName／baseUrl／api／apiKey／清——**后四项就是供应商信息**，老板 2026-12-12 定「一个模型 11 项都能调」）。
  //   所以表里不另存供应商字段，只补两样定位用的：模型分组（分类＝筛选条件）、提供商ID（＝算号(分类, baseUrl)，
  //   派生不另存值，免得跟 11 项里的 baseUrl 各改一处对不上）、原键（盘上那条提供商的键名，改了号才找得回旧的）。
  function 随行(提, 行) {
    const 址 = String(行.baseUrl || 提.baseUrl || '');
    const 类 = String(行.chatroomCategory || 提.chatroomCategory || '');
    return Object.assign({}, 行, {
      // ★服务端回包里 baseUrl／api／名称 挂在**提供商**那层，模型那层没有（实测首模型键：contextWindow、
      //   id、input、maxTokens、name、reasoning、密钥状态、有密钥）。表是一行一个模型，那这三项就必须落到
      //   行上，否则装进编辑区地址是空的、端点键也塌（2026-12-13 界面实测抓到：点行后「API 地址」那格空）。
      //   密钥不在这里抄：服务端 剔敏感 已经把 apiKey 摘掉了，界面上只有 密钥状态／有密钥 两个标记。
      baseUrl: 址,
      api: String(行.api || 提.api || ''),
      provName: String(行.provName || 提.name || ''),
      // ★盘上记的是 input: ["text","image"]，界面上那一格是「图片」勾选（行.image）。不派生就一律未勾，
      //   保存时交 input:'' → 服务端按「没图片」把 input 整键抹掉（2026-12-13 实测：input 从
      //   ["text","image"] 变成没有这一项，多模态标记丢了）。
      image: Array.isArray(行.input) ? 行.input.indexOf('image') >= 0 : String(行.input || '').indexOf('image') >= 0,
      模型分组: 类,
      提供商ID: String(提.id || 算号(类, 址)),
      原键: String(提.原键 || 提.id || ''),
    });
  }
  // 灌表 把服务端回包（盘上那一份）摊平成一行一个模型。清表由 读() 重拉清单时做，这里只管搬。
  // 装端点 把某一家的行**按引用**装进编辑区——「编辑＝从表里挑一个去改」的落点：编辑区那几行与 模型组表
  //   里是同一批对象，改一格表就跟着变。表里还没有这一家（手输新建的）返回 null，让调用方回落老路。
  function 装端点(号, 模, 址) {
    const 名 = String(号 || '').trim();
    // ★先按地址挑这一家的**那一端**：同一个模型 ID 挂在两个端口上时，光按 提供商ID 找到的是另一端的行
    const 首 = (址 ? 模型组表.find((行) => 行.提供商ID === 名 && String(行.baseUrl || '') === 址) : null)
      || 模型组表.find((行) => 行.提供商ID === 名);
    if (!首) return null;
    const 行们 = 模型组表.filter((行) => 端点键(行.模型分组, 行.baseUrl) === 端点键(首.模型分组, 首.baseUrl));
    const 指 = 行们.find((行) => String(行.id || '').trim() === String(模 || '').trim() && (!址 || String(行.baseUrl || '') === 址)) || 行们[0];
    const 盘 = ((清单 && 清单.提供商) || []).find((提) => 提.id === 名) || {};
    模型编辑 = {
      id: 名, name: 指.provName || 盘.name || 名, baseUrl: 首.baseUrl, api: 指.api || 盘.api || '',
      key: '', 清: false, 新建: false, 分类: 首.模型分组, 原键: 指.原键 || 盘.id || 名,
      密钥状态: 盘.密钥状态 || '', 有密钥: 盘.有密钥 === true,
      models: 行们, // ★引用：不是拷贝，改这里就是改表
    };
    return 模型编辑;
  }

  function 灌表(来) {
    for (const 提 of ((来 && 来.提供商) || [])) {
      for (const 行 of (提.models || [])) 模型组表.push(随行(提, 行));
    }
    return 模型组表.length;
  }
  // 写表 只管两件事：编辑区有、表里没有的行补进表（新添加的、刚填完 ID 的）；表里挂着、编辑区已经没有
  //   的行摘掉（在编辑区删了那行）。**行是表里的对象引用**，改一格字段表当场跟着变，不用塞回去。
  //   ★先前这里每敲一键就把整家 随行() 拷贝着重塞一遍、只摘新端点不摘旧端点：同一家越塞越多，列表里
  //   同一个模型摆出三行（冒烟当场抓到）。那条弯路记在这儿当教训——真值只能有一份，抄一次就多一份。
  function 写表() {
    if (!模型编辑) return;
    const 编 = 模型编辑.models || [];
    for (const 行 of 编) {
      if (!String(行.id || '').trim()) continue; // 没填模型 ID 的行不进表（与 模型保存一家 同一个口径）
      if (模型组表.indexOf(行) >= 0) continue;
      if (行.模型分组 === undefined) 行.模型分组 = String(模型编辑.分类 || '');
      if (行.提供商ID === undefined) 行.提供商ID = String(模型编辑.id || '');
      if (行.原键 === undefined) 行.原键 = String(模型编辑.原键 || 模型编辑.id || '');
      if (!String(行.baseUrl || '').trim()) 行.baseUrl = String(模型编辑.baseUrl || ''); // 端点身份看行级地址
      模型组表.push(行);
    }
    const 键 = 端点键(模型编辑.分类, 模型编辑.baseUrl);
    const 在 = new Set(编);
    for (let 位 = 模型组表.length - 1; 位 >= 0; 位--) {
      const 行 = 模型组表[位];
      if (端点键(行.模型分组, 行.baseUrl) === 键 && !在.has(行)) 模型组表.splice(位, 1);
    }
  }
  // 换表行 用新行对象**原位替掉** 模型组表 里那个旧引用。「确定」＝整行换掉，不是一格一格往旧对象上写：
  //   旧对象是表与编辑区共用的同一份，往它上面写＝你还没按确定，表里的旧记录就已经改了。
  function 换表行(旧行, 新行) {
    const 位 = 模型组表.indexOf(旧行);
    if (位 >= 0) 模型组表[位] = 新行;
    else 模型组表.push(新行); // 旧行已经不在表里（多半被摘过）：新行补进去，别把它弄丢
  }

  // ── 三个层次先说死（老板 2026-12-13 定，别再混着叫）────────────────────────
  //   ① **供应商＝模型分组（分类）**：llama 就是一家，不论它开了 8079、8080、8082 几个端口。
  //   ② **端点＝同一家供应商下的一个地址**：8079 与 8082 是 llama 的两个端点。配置文件里 提供商ID＝分类名＋端口
  //      （strata8079／strata8082）是 pi 的 providers **被迫拆出的两个条目键**，不是两家供应商——它只是存储形态。
  //   ③ **模型＝分类下 模型ID＋URL 唯一**：同一份 gguf 同时挂 8079 与 8082 就是两个模型、两条记录，互不覆盖。
  // 端点键 判「是不是同一个端点」＝同一分类 ＋ 同一个完整 baseUrl。跟服务端 分组／子组 同一个口径（它也按
  //   「分类＋地址」切组）。★不能只按端口算：同端口不同路径（…/v1 与 …/v1beta）服务端会拆两条，
  //   前端若按端口并成一条，保存就「一条拆两份」。
  function 端点键(类, 址) {
    return String(类 || '').trim().toLowerCase() + '\x00' + String(址 || '').trim();
  }
  // 行键 判「是不是同一个模型」＝**同一分类下，模型 ID ＋ URL 共同决定**（老板 2026-12-13 定的除重依据）。
  //   只按 ID 判会把同 ID 不同端点的两个模型当成一个——点一行把参数填进另一行。
  // 行指纹 把界面上那 11 格折成一个串：**十一项全一样才算同一个模型**（老板 2026-12-18 定，
  //   替掉旧口径「模型 ID 相同就算重复」）。归一只做该归一的：容量折成整数（256K＝262144）、
  //   两颗勾归真假、分类跟 归一() 同一把尺；**地址不转小写、不剪尾巴**（端口差一个字符就是另一台）。
  //   密钥那格的 8 个星是占位不是值（与 收模型编辑 同一口径），否则人人都是「有密钥」。
  const 行指纹 = (行) => [
    归一(行.模型分组 || ''), String(行.provName || '').trim(), String(行.baseUrl || '').trim(),
    String(行.api || '').trim(), String(行.apiKey === 掩码 ? '' : 行.apiKey || '').trim(),
    String(行.id || '').trim(), String(行.name || '').trim(),
    String(容量值(行.contextWindow) || 0), String(容量值(行.maxTokens) || 0),
    行.reasoning ? '1' : '', 行.image ? '1' : '',
  ].join('\u0001');
  const 重行号 = (行, 全部行, 序) => (全部行 || [])
    .findIndex((其, 序2) => 序2 !== 序 && 行指纹(其) === 行指纹(行));
  // 行键 只用来**定位**盘上那一条（补参数、比对原值），不是除重依据。
  function 行键(类, 址, 模) {
    return 端点键(类, 址) + '\x00' + String(模 || '').trim();
  }
  // 表摘端点 把一个端点名下的行全摘掉：一个端点上的模型删空＝它在表里不留行（重构规则①，等价于删提供商条目）。
  function 表摘端点(类, 址) {
    const 键 = 端点键(类, 址);
    for (let 位 = 模型组表.length - 1; 位 >= 0; 位--) {
      const 行 = 模型组表[位];
      if (端点键(行.模型分组, 行.baseUrl) === 键) 模型组表.splice(位, 1);
    }
  }
  // 空表 编辑区被「清空」过的那一面旗：清空只擦上面那张表单，不许顺手把下面表里已经设好的那一组抹了（老板 2026-12-11）。
  // 只要表里又填出真东西（或有删模型这种明摆着的意图），它就自动作废。
  let 空表 = false;

  // 记组 把手上这一组记一遍：落进 模型组表 的行，并顺带钉住这家归哪类（表分类 就是从那几行读出来的）。
  // 空壳 就是「一张还没动过的新表」：新建、没名字、没密钥、表里一个模型 ID 都没填。
  // 它不能当数据使：起新 会把 id 预先填成分类名，于是 归位 拿「id 等不等」判手上是不是这一家时永远命中，
  // 就再不读盘了 → 盘上明明有 Strata，界面却永远空白（老板 2026-12-11「读不出配置文件」）。
  const 空壳 = (稿) => !!稿 && 稿.新建 === true && !String(稿.name || '').trim() && !String(稿.key || '').trim()
    && !(稿.models || []).some((行) => String(行.id || '').trim());

  // 删光家 逐行删到空的组名。这种空是明摆着的意图（见 删模型 里那句注释），许它写回组、也许它占着组名。
  const 删光家 = new Set();
  // 空组不配 组里一个模型 id 都没有 ＋ 不是用户明确删光 ＋ 盘上那家明明有行 → 这份内存组不配代表这一家。
  //   不拦的连锁（老板 2026-12-13 的截图）：手输新建一家，地址一填，并级 就把 id 算成与盘上那家同名 →
  //   记组 把这张空表记成那一组 → 取组 再给它塞一个空行 → 编辑区永远是空行；而下面那张表照旧摆着盘上那一行，
  //   点它只能得到一句「这一行不在参数表里」。提供商那几格反倒有值（读行 会回落到提供商级），看着就像模型参数丢了。
  function 空组不配(号, 模s) {
    if (删光家.has(归一(号))) return false;
    if ((模s || []).some((行) => String(行.id || '').trim())) return false;
    return ((清单 && 清单.提供商) || []).some((提) => String(提.id || '').trim() === String(号 || '').trim() && (提.models || []).length);
  }

  function 记组() {
    const 号 = 模型编辑 ? String(模型编辑.id || '').trim() : '';
    if (!号) return;
    if (空壳(模型编辑)) return; // 空白新表不许占住这个组名，否则切回来拿到的还是这张空表
    // 只是把编辑区清空了、表里一个模型都没填 → 不许拿这张空表去覆盖下面那张表里已经设好的那一组。
    if (空表 && !(模型编辑.models || []).some((行) => String(行.id || '').trim())) return;
    if (空组不配(号, 模型编辑.models)) return; // 这张空表不配占住组名：盘上那一家会被它挡在外面（见 空组不配）
    // 原先这里往 模型组 存一份深拷贝快照，理由只有一个：模型编辑 只有一份、切档就丢。现在每一行都带着
    // 自己那 11 项参数与 模型分组／提供商ID 住在 模型组表 里，切档不再丢 —— 那份快照就成了会跟表打架的
    // 第二本账（2026-12-13 拆）。上面三道防护照旧留着：空白新表、清空后的空表、空组，都不许占住组名。
    记模型保存(); 记分类();
  }

  // 表分类 这一家当前该摆哪个分类——直接从 模型组表 上那一组的行读，不再另记一张地图。
  //   先前那张 表分类（id → 分类名）存在的唯一理由，是 模型编辑 只有一份、点别家会把刚归好的分类抖掉；
  //   现在每一行自带 模型分组，那本第三账就是多余的（2026-12-13 拆掉）。
  function 表分类(号) {
    const 名 = String(号 || '').trim();
    const 行 = 模型组表.find((一) => String(一.提供商ID || '').trim() === 名);
    return 行 ? String(行.模型分组 || '') : '';
  }

  // 载一家 把盘上那家装进模型编辑，并盖回按家记的内存版分类（不然切回这一家时上面那格又是盘上旧值）。
  function 载一家(提) {
    模型编辑 = 起草(提);
    const 有 = 表分类(String((提 && 提.id) || '').trim());
    if (有) 模型编辑.分类 = 有; // 表里那一组的分类就是当前真值
  }
  // 记分类 把当前模型编辑的分类按家号记一份（跟 记模型保存 记模型行同一套路）。
  function 记分类() {
    const 号 = String((模型编辑 && 模型编辑.id) || '').trim();
    if (!号) return;
    const 类 = String(模型编辑.分类 || '').trim();
    模型组表.filter((行) => String(行.提供商ID || '').trim() === 号).forEach((行) => { 行.模型分组 = 类; }); // 改分类＝改表里那一组的行
  }

  // 归入类 把**手上这一整组**搬进 类：行级 模型分组 与 提供商ID（＝配置文件条目键）一起改口。
  //   原键 不动，服务端拿它定位盘上那条并摘旧键 → 换分类是「搬家」：不留旧条目、也不产生重复条目。
  //   ★为什么不挂在分类下拉上：下拉是**筛选器**，浏览一下不该顺手搬家——从 strata 切去 llamacpp 看一眼，
  //     就把 strata 整家拖进 llamacpp 了。真正「改分类」的手势是 手输新分类 ＋「＋ 加进列表」(#8 定)。
  function 归入类(类) {
    if (!模型编辑) return false;
    const 址 = String(模型编辑.baseUrl || '').trim();
    const 有货 = (模型编辑.models || []).some((行) => String(行.id || '').trim());
    if (!址 || !有货) return false; // 手上没真东西就别乱动（新建态交给 归位 把分类填好）
    模型编辑.分类 = 类;
    模型编辑.id = 算号(类, 址);
    (模型编辑.models || []).forEach((行) => { 行.baseUrl = 址; 行.模型分组 = 类; 行.提供商ID = 模型编辑.id; });
    写表(); // 表是唯一真值：改完立刻对齐，下面那张列表与「保存」都直接吃它
    return true;
  }
  // 摆哪一家 照老板 2026-12-11 那两句合起来：编辑区只摆「当前筛选那一家（供应商）下的那个默认模型」。
  // 三种情况全清空：没设默认；默认指着盘上已没有的家；默认模型不在筛选的那一类里。
  function 摆哪一家(筛) {
    const 默 = 清单.默认 || {};
    const 默号 = String(默.defaultProvider || '').trim(), 默模 = String(默.defaultModel || '').trim();
    if (!默号 || !默模) return null;
    const 家 = ((清单 && 清单.提供商) || []).find((提) => 提.id === 默号);
    if (!家) return null;
    if (筛 && 筛 !== 分类全 && 归一(表分类(家.id) || 家.chatroomCategory) !== 归一(筛)) return null;
    // 默认模型得真在那一家的表里（盘上被删过、或 settings 与 models.json 对不上）
    if (!(家.models || []).some((行) => String(行.id || '').trim() === 默模)) return null;
    return { 家: 家, 模型: 默模 };
  }
  // 该摆哪个 当前编辑那一格摆哪一个模型：这一家里若挂着默认模型就摆它，否则摆第一个。
  function 该摆哪个(行s) {
    const 默 = (清单 && 清单.默认) || {};
    const 有 = (行s || []).filter((行) => String(行.id || '').trim());
    const 默模 = String(默.defaultModel || '').trim();
    if (默模 && 有.some((行) => String(行.id).trim() === 默模)) return 默模;
    return 有.length ? String(有[0].id).trim() : '';
  }


  // 档号 把「分类档名」翻译成真正那一家（提供商 ID）。★必须两头认：ID 相等 **或 这一家的分类就是这个名**。
  //   提供商 ID 现在是「分类名＋端口」（strata8080），只按 ID 比就永远找不到盘上那一家 → 切回 Strata 档
  //   编辑区一片空（老板 2026-12-13：分类改了编辑区就得跟着变）。找不到就回原样，让上层开新表。
  function 档号(类名) {
    const 类 = 归一(类名);
    if (!类) return String(类名 || '');
    const 盘 = ((清单 && 清单.提供商) || []).find((提) => 归一(提.id) === 类 || 归一(提.chatroomCategory || '') === 类);
    if (盘) return 盘.id;
    for (const 行 of 模型组表) { // 表就是真值：这一家的号或它归的分类对上了就算找到（先前这里翻 内存家）
      const 号 = String(行.提供商ID || '');
      if (归一(号) === 类 || 归一(String(行.模型分组 || '')) === 类) return 号;
    }
    return String(类名 || '');
  }

  // 归位 切档＝换组：先把手上这组整份记下，再取目标那一组（内存里填过的优先，
  // 其次盘上同名那一家，都没有才开新的），最后把组名与分类对齐到这一档。
  function 归位(类名) {
    记组();
    const 真号 = 档号(类名);
    // 手上这一组算不算目标那一组：光看 id 不够——起新 会把 id 预先填成分类名，那张空壳得重新去取。
    const 手 = 模型编辑 && (归一(String(模型编辑.id || '')) === 归一(真号) || 归一(String(模型编辑.分类 || '')) === 归一(类名)) && !空壳(模型编辑) && !空表;
    if (!手) {
      if (!装端点(真号, '')) { // 表里有这一家 → 按引用装它（编辑区那一格＝表里那一格，改一处就跟着变）
        const 盘 = ((清单 && 清单.提供商) || []).find((提) => 归一(提.id) === 归一(真号));
        if (盘) 载一家(盘); else 模型编辑 = 起新(); // 表里还没有（手输新建的）才回落到盘上那份
      }
    }
    模型编辑.id = 真号; 模型编辑.分类 = 类名;
    记组();
    // ★先画再去挑模型。挑模型 第一句是 收模型编辑()，而这时 DOM 还挂着**上一档**那一家画出来的格子：
    //   不先画就把上一家的模型灌进刚开的这一家（老板 2026-12-13 抓到：从没配过的 Deepseek 档里
    //   冒出 Strata 的 qwen，提供商 ID 还被并级 算成 deepseek8080，凭空多出一家；这点下去「保存」就真写进配置文件了）。
    画();
    挑模型(真号, 该摆哪个(模型编辑.models));
  }

  // 摆进编辑区 一条规则：筛选变了，供应商就变了（老板 2026-12-11）。
  function 摆进编辑区(筛) {
    if (!筛 || 筛 === 分类全) {
      const 挑 = 摆哪一家(筛);
      if (!挑) { 模型编辑 = 起新(); 亮家 = ''; 亮行 = ''; 亮址 = ''; 亮序 = null; return; }
      挑模型(挑.家.id, 挑.模型);
      return;
    }
    归位(筛);
  }

  // 起新 起草一家新的：分类接着下拉当前那一档——「添加」都建立在已选定分类之上（老板 2026-12-11），
  // 所以新建一家的分类不该空着让人现返。当前档是「所有分类／＋手输」时不继承，那两档不是分类。
  function 起新() {
    const 稿 = 起草(null);
    if (筛分类 !== 分类全 && 筛分类 !== 手输新分类) {
      稿.分类 = 筛分类;
      稿.id = 筛分类; // 提供商 ID 就是分类名（老板 2026-12-11）：选哪一档，id 就是哪个
    }
    return 稿;
  }

  // 三颗落表按钮（添加所选／覆盖整表／修改已有）。老板 2026-12-04 令：这三颗要看得见。
  // 手里还没端点清单时置灰：它们全靠端点报的模型往表里落，没清单就是空转；
  // 与其装了让人以为坏了，不如摆着说清差什么。主表单与选择窗共用这份。
  const 灰 = 'disabled title="先点「获取可用模型」：这颗要拿端点报的模型往表里放，现在手里还没清单"';
  const 颗 = (号, 题, 说) => '<button type="button" data-令="' + 号 + '" ' +
    (端点 ? 'title="' + 说 + '"' : 灰) + '>' + 题 + '</button>';

  async function 问(字段) {
    const 形 = Object.assign({ 工具: 工具 }, 字段); // 每家都带上选的哪家；后端认不出一律按 Pi
    const 串 = Object.keys(形)
      .map((名) => encodeURIComponent(名) + '=' + encodeURIComponent(形[名])).join('&');
    const 响 = await fetch('/模型设置', {
      method: 'POST', credentials: 'same-origin', cache: 'no-store',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: 串,
    });
    let 回 = null;
    try { 回 = await 响.json(); } catch (e) { 回 = null; }
    if (!回) throw new Error('HTTP ' + 响.status + '（服务端没回话）');
    if (响.status === 401 && typeof 提示 === 'function') {
      提示('登录已经失效，正在退回登录页…');
      setTimeout(() => location.reload(), 900);
    }
    return 回;
  }

  // 吃回包 只认服务端那份，回包带了 提供商 就换掉整份清单。
  function 吃回包(回) {
    if (回.提供商) { 清单 = 回; 模型组表.length = 0; 灌表(回); }
    if (回.文案) { 话 = 回.文案; 话类 = 回.状态 === 'ok' ? '好' : '错'; }
  }

  async function 动(字段, 保模型编辑) {
    话 = '正在提交…'; 话类 = ''; 画();
    let 回 = null;
    try { 回 = await 问(字段); } catch (错) { 话 = '没成：' + 错; 话类 = '错'; 画(); return; }
    吃回包(回);
    if (!保模型编辑) 模型编辑 = 起新(); // 表常驻最上面，删完／设完默认不能把它抽掉，回到空白新增
    画();
  }

  // ── 提供商 → 编辑模型编辑 ────────────────────────────────────────────────────
  function 起草(提) {
    if (!提) {
      return { id: '', name: '', baseUrl: 'http://127.0.0.1:8080/v1', api: 'openai-completions', key: '', 清: false, 新建: true, 分类: '', 原键: '',
        models: [空模型行()] };
    }
    // ★造行只许有 随行() 这一条路（老板 2026-12-13）：先前这里自己手拼六个字段（id／显示名／两项容量／两颗勾），
    //   把 模型分组、提供商ID、baseUrl、api、provName、apiKey 全丢了——走这条路进来的行天生残缺：
    //   没分类就没供应商，没键就落不了盘（保存只会报「条目键还没成形」）。
    const 行s = (提.models || []).map((任) => 随行(提, 任));
    return {
      id: 提.id || '', name: 提.name || '', baseUrl: 提.baseUrl || '', api: 提.api || 'openai-completions',
      key: '', 清: false, 新建: false, 密钥状态: 提.密钥状态 || '未配置', 有密钥: 提.有密钥 === true, 分类: 提.chatroomCategory || '',
      // 原键＝盘上 providers 下那个键名（服务端按 id＋名称 算，见 Pi提供商键）：
      // 改了 id 或 名称 就靠它找到原来那一条，不交的话会被当成新建一家、旧的还赖在配置里。
      原键: 提.id || '',
      models: 行s.length ? 行s : [空模型行()],
    };
  }

  // 存一家 把一个端点整家交回盘。**入参就是 模型组表 里的那些行**（首＝该端点第一行，行们＝这一组），
  //   中间不再转一份字段字典——2026-12-13 就栽在转字典上：保存段交的是 分类名／API密钥／原提供商ID，
  //   这边读的却是 字.分类／字.密钥／字.原键，全成了 undefined；undefined 被表单编码成字符串 "undefined"
  //   发出去，服务端按「id＝分类名＋端口」重新算号，两家被算成同一个 undefined8079 并互相覆盖，盘上真名
  //   直接没了，settings.json 的 defaultProvider 也跟着变成 undefined8079（老板的真实配置，已当场还原）。
  //   现在只有一个来源（行），键名不可能对不上；交出去的每一项一律 String() 兜底，绝不让 undefined 上牌。
  //   密钥留空＝不改（服务端既有语义），所以这一轮没碰过的那家不会被顺手改动。
  // 放行集：被后端 缺密钥的 那道闸拦过一次、老板又原样点了一次「保存」的分类 → 这一发才带 密钥放行=1。
  // 用「再点一次」当二次确认：界面上没有密钥明文可判（服务端从不下发明文，只有 有密钥/密钥状态 两个标记），
  // 前端另算一份「谁缺」必然跟落盘后的真值对不上（2026-12-14 那次就是「看着像有、其实整条没了」）。
  const 放行集 = new Set();
  async function 存一家(首, 行们, 在手, 密钥, 放行) {
    const 号 = String(首.提供商ID || '');
    const 盘 = ((清单 && 清单.提供商) || []).find((提) => 提.id === 号) || {};
    const 回 = await 问({
      动作: '存提供商',
      提供商ID: 号,
      原提供商ID: String(首.原键 || 盘.id || 号),
      名称: String(首.provName || 盘.name || 号),
      API地址: String(首.baseUrl || ''),
      API协议: String(首.api || 盘.api || 'openai-completions'),
      API密钥: String(密钥 == null ? '' : 密钥),
      模型JSON: 交模型JSON({ models: 行们 }, 在手),
      分类名: String(首.模型分组 || ''),
      密钥放行: 放行 ? '1' : '', // 不带这一格，服务端就当场拦下没密钥的条目（见服务端 缺密钥的）
    });
    if (回.状态 === 'ok') {  // 这一家落盘了：下拉里那个手输的新名字不用再挂着（盘上已经有了，下次从盘上摆）
      手输分类.clear();
    }
    return 回;
  }

  function 交模型JSON(稿, 在手) {
    return JSON.stringify(稿.models.map((行) => ({
      id: String(行.id || '').trim(),
      name: String(行.name || '').trim(),
      contextWindow: String(行.contextWindow || '').trim(),
      maxTokens: String(行.maxTokens || '').trim(),
      reasoning: 行.reasoning ? '1' : '',
      input: 行.image ? 'image' : '',
      // 提供商那 5 项跟着每一行走（服务端据「分类＋地址」分组，一组一个提供商条目）
      providerName: String(行.provName || '').trim(),
      address: String(行.baseUrl || '').trim(),
      api: String(行.api || '').trim(),
      // 密钥交 '-'＝清除、交空＝不改（服务端既有语义）。那串占位星一律当「没改」，绝不上牌。
      // ★同分类多端点现在一次交齐，密钥必须逐行判：只有正在编辑的那一端（在手）才交密钥／清密，
      //   别家一律交空串＝不改，否则会把刚敲的那一个密钥抹到同分类的其它端口上去。不传 在手 的调用照旧。
      key: (在手 != null && 端点键(行.模型分组, 行.baseUrl) !== 在手) ? ''
        : (行.清 ? '-' : String(行.apiKey === 掩码 ? '' : 行.apiKey || '').trim()),
    })));
  }

  // ── 画 ───────────────────────────────────────────────────────────────────
  // 滚顶 把设置面板的滚动区拉回顶上。表单提到列表上面了，可人是在下面那张提供商卡上点的「编辑」，
  // 不拉一下的话表单开到视口外面去了，看着就像“点了没反应”。
  const 滚顶 = () => {
    const 体 = 容器 && (容器.closest('.设置体') || document.getElementById('设置体'));
    if (体) 体.scrollTop = 0;
  };

  // ── 分类这一格（老板 2026-12-11 定形状）───────────────────────────
  // 下拉四段：所有分类 → 各个分类 → （未分类）→ ＋ 手输一个新分类…（永远摆最后）。
  // 选「所有分类」下面那张表才把各类都摆出来；选某个分类就只看那一类，**并顺手把当前编辑的这家归进去**；
  // 只有选「＋ 手输…」才出现右边的编辑框和「＋ 加进列表」，那颗按钮的作用就是把框里的名字加进下拉供以后挑。
  // ★三个哨兵一律用可读字符：\u0000 那类 NUL 进 HTML 属性会被浏览器解析成 U+FFFD，
  //   option 的 value 就与 JS 里回比的常量不相等，「＋ 手输」那条点了等于没反应（上一版就坑在这）。
  const 分类全 = '__所有分类__';
  // ★「（未分类）」这一档已于 2026-12-11 抽掉（老板令）：分类必填，「未分类」不是一个可选的分类。
  //   但盘上旧的、还没定过分类的提供商得看得见，所以下面分节仍用「未分类」这个**显示名**（仅显示，不可选）。
  const 手输新分类 = '__手输新分类__';
  // 手输分类 本轮在内存里加进下拉的新名字；保存成功后盘上就有了，跟着清空。
  const 手输分类 = new Set();
  // 筛分类 是下拉当前选的那一档（视图状态，跟「这家归哪类」分开记）。
  // ★「＋ 手输」是临时动作，不跳页面刷新还挂着：初始化时撞上它一律回「所有分类」。
  let 筛分类 = (() => {
    let 存 = '';
    try { 存 = localStorage.getItem('模型分类筛') || ''; } catch (e) { 存 = ''; }
    return (!存 || 存 === 手输新分类) ? 分类全 : 存;
  })();

  // 预置分类 下拉里天生就有的三家（老板 2026-12-11 点名）：不用手输、盘上没有也摆着，选中它就是把当前这家定进这一类。
  // ★它是常量不是数据：所以保存后不会跟 手输分类 一起清掉，也不会因为「这一类下还没模型」而消失。
  const 预置分类 = ['llamacpp', 'Strata', 'Deepseek'];

  // 归一 比较两个分类名算不算同一个：空格／下划线／连字符 不算差别，大小写也不算
  // （老板 2026-12-11：llama_cpp 跟 llamacpp 只要一个）。只管比较，不用它写盘——写盘用原样写法。
  const 归一 = (类) => String(类).toLowerCase().replace(/[\s_-]/g, '');

  // 分类候选 预置三家 + 盘上已有的 + 本轮手输加进来的（按拼音排，跟下面分节同一口径），同一个只摆一条。
  // ★不拿 模型编辑.分类 往里塞：手输但还没点「加进列表」的名字不算候选，否则那颗按钮就多余了。
  const 分类候选 = () => {
    const 收 = new Map(); // 归一名 → 要显示的写法；谁先进来谁定写法，所以盘上的排最前
    const 塞 = (类) => { const 键 = 归一(类); if (键 && !收.has(键)) 收.set(键, 类); };
    for (const 提 of ((清单 && 清单.提供商) || [])) 塞(String(提.chatroomCategory || '').trim());
    for (const 类 of 手输分类) 塞(类);
    for (const 类 of 预置分类) 塞(类); // 预置垫底：盘上已有 llama_cpp 时就用这个写法，不换名
    return [...收.values()].sort((甲, 乙) => 甲.localeCompare(乙, 'zh'));
  };
  // 校正筛 存着的那一档可能已经被删光了（或旧版本存的空值）：认不出来就回「所有分类」，别空着一张表。
  const 校正筛 = () => {
    if (筛分类 === 分类全 || 筛分类 === 手输新分类) return;
    if (!分类候选().some((类) => 类 === 筛分类)) 筛分类 = 分类全;
  };

  // ── 编辑区那两颗钩的现值（老板 2026-12-13：进编辑区时各判一次，是就钩、不是就摘）─────
  // 两颗都不拿旧账凑数：服务端一次回两样现值——
  //   启动默认使用 ← 全局配置文件里那对 defaultProvider／defaultModel（服务端自己读盘）；
  //   设为当前使用 ← 向「左栏当前选中那条会话」的 Pi 现问它此刻真在用的模型。
  // ★不落库、也不缓存：拉来的串只活在这几个变量里，换一行／换会话就作废重问——
  // 缓存一份就是替 pi 与配置文件各养一个会漂的副本，错一拍就拿旧值给人打对钩。
  let 用模问 = '';     // 这一份答案是为哪一格问的：会话号||提供商ID||模型ID
  let 用模答 = '';     // 那条会话的 Pi 此刻在用的模型，形如 provider/id
  let 用默答 = '';     // 全局配置文件里的默认模型，形如 provider/id；空＝没设
  let 用模话 = '';     // 问不到现用时的人话：宁可钩空着，也要说清为什么空着
  let 用模在问 = false;

  function 左栏当前会话() {
    const 表 = window.左栏表 || [];
    for (const 行 of 表) if (Number(行.选中) === 1) return Number(行.会话ID) || 0;
    return 0;
  }

  // 问一遍编辑区 由 画() 末尾顺手发起（★不 await：拉现用那一头最慢 8 秒，界面不该陪着站住）。
  // 一次回齐两颗钩的现值，所以只发一枪、只挂一条控制令。去重靠 用模问：画() 每重绘一次都会跑，
  // 不能每画一下就往那条会话挂一条控制令。
  // 判钩 算这两颗钩该不该勾、尾部那句现值怎么写。渲染与 刷钩 共用这一份，免得两边各算一套算出两个结果。
  function 判钩() {
    const 稿 = 模型编辑;
    if (!稿) return { 是用: false, 是默: false, 用尾: '' };
    const 会 = 左栏当前会话();
    const 当 = 稿.models[挑位()] || 空模型行();
    // ★本格比的是编辑区此刻的值（老板 2026-12-13）：刚敲的模型 ID、刚改的端口哪怕没点「确定」，
    //   这颗钩也该跟着它——否则钩刚把默认写成新值，钩却按表里的旧值打，两边打架。
    const 现 = 读当前格();
    const 本格 = ((现.家 || 稿.id || '') + '/' + (现.模 || 当.id || '')).toLowerCase();
    // 启动默认使用 ← 全局配置文件那对键（＝TUI 里按 Ctrl+S 记的那本账）。
    const 是默 = !!用默答 && !!本格 && 用默答.toLowerCase() === 本格;
    // 设为当前使用 ← 那条会话的 Pi 此刻真在用；对不上、问不到都摘钩，宁可空着也不骗人。
    const 是用 = !!用模答 && !!本格 && 用模答.toLowerCase() === 本格;
    return {
      是用, 是默,
      用尾: 用模在问 ? '（问着…）' : (!是用 && 用模话 ? '（' + 编(用模话) + '）' : ''),
      // title 也在这儿算：刷钩 要连着它一起刷，不然勾打上了、悬停还写着「没读到默认模型」骗人。
      题模: '点一下＝挑一台在线智能体，把上面这一格设成它当前会话在用的模型（只改那台 Pi 的当前会话，不动配置文件；' +
        '启动默认是旁边那颗钩管）。' +
        '现比的：这一格是不是左栏当前选中那条会话的 Pi 此刻真在用的模型（不问不落库、不缓存；对不上就摘钩）。' +
        编(会 ? (用模答 ? '现值：' + 用模答 : 用模话 || '') : 用模话),
      题默: '点一下＝把上面这一格设为启动默认模型（写进当前工具的 settings.json）。' +
        '现比的：这一格是不是上面那套工具的配置文件里的默认模型（按选中的 Pi／OpenCode／DeepSeek 现读，' +
        '不落库、不缓存，跟左栏选没选无关）。' + 编(用默答 ? '现值：' + 用默答 : '没读到默认模型'),
    };
  }

  // 刷钩 只改那两颗钩：勾、尾部现值。★绝不整块重画 —— 画() 是 innerHTML 重建，参数读回来那一刻要是重建界面，
  //   人正在敲的那一格就没了（老板 2026-12-13：先让界面完整显示出来，再去读参数）。
  function 刷钩() {
    if (!容器) return;
    const 判 = 判钩();
    const 刷 = (名, 勾, 尾, 题) => {
      const 件 = 容器.querySelector('input[data-令="' + 名 + '"]');
      if (!件) return;
      件.checked = !!勾;
      if (题) 件.setAttribute('title', 题);   // ★连悬停一起刷：只改勾不改话，就会出现「钩没勾、话却说没读到」这种自相矛盾
      const 话 = 件.parentNode && 件.parentNode.querySelector('[data-钩话]');
      if (话) 话.textContent = 尾;
    };
    刷('用模', 判.是用, 判.用尾, 判.题模);
    刷('设默', 判.是默, '', 判.题默);
  }

  // 排一次问 等这一轮渲染整块落进 DOM 之后才去读参数：innerHTML 赋值是同步的，画() 一返回界面就是完整的，
  //   所以把询问推到下个宏任务，读到的永远是完整界面之后的事。一轮里不管画几次只发一枪。
  let 问排 = 0;
  function 排一次问() { if (问排) return; 问排 = setTimeout(() => { 问排 = 0; 问一遍编辑区(); }, 0); }

  async function 问一遍编辑区() {
    // ★左栏没选中会话也照问：「启动默认使用」读的是上面选的那套工具的配置根（Pi／OpenCode／DeepSeek 各自的
    //   settings.json），跟左栏选没选毫无关系；只有「设为当前使用」才要那条会话。服务端早就是这么分工的
    //   （会话号无效它只把 当前模型话 写清楚，全局默认照读）。原先这里一 return，两颗钩一起空着，还挂着
    //   「没读到默认模型」骗人（老板 2026-12-13）。
    const 会 = 左栏当前会话();
    if (!亮家 || !亮行) { 用模问 = ''; 用模答 = ''; 用默答 = ''; 用模话 = ''; return; }
    // ★键里要带上顶部选的那套工具：「启动默认使用」读的就是它的配置根，换成 OpenCode／DeepSeek 等于换了一本账，
    //   不带它就不会重问，钩会停在上那一套的现值上。
    const 键 = 会 + '||' + 工具 + '||' + 亮家 + '||' + 亮行;
    if (用模在问 && 用模问 === 键) return;
    if (键 === 用模问 && (用模答 || 用默答 || 用模话)) return; // 这一格问完了（成、败都算），别拿一次失败刷个没完
    用模问 = 键; 用模答 = ''; 用默答 = ''; 用模话 = ''; 用模在问 = true;
    刷钩(); // 只为刷那两颗钩的文案，不能再顺带发起一次询问（会递归重画）
    let 回 = null;
    try { 回 = await 问({ 动作: '编辑区判定', 会话ID: 会 }); } catch (错) { 回 = { 状态: '错', 文案: String(错) }; }
    用模在问 = false;
    if (用模问 !== 键) return; // 等的时候人已经换行／换会话了：这份答案过期，扔掉
    用默答 = (回 && 回.全局默认) ? String(回.全局默认) : '';
    用模答 = 会 ? ((回 && 回.当前模型) ? String(回.当前模型) : '') : '';
    用模话 = 会 ? (用模答 ? '' : ((回 && (回.当前模型话 || 回.文案 || 回.原因)) || '没问到'))
      : '左栏没选中会话，比不出「哪一条在用哪个模型」，这颗钩只能空着。要换模型就点它：会弹出来让你从在线智能体里挑一台，不用先在左栏点行。';
    刷钩(); // 同上：把答案画上去就够，别再发起询问
  }

  function 画() {
    if (!容器) return;
    if (!清单) {
      // 清单还没回来也让表单先站着（老板 2026-12-04 令：这块常驻最上面，不用点就能填），
      // 先摆一张空表单加一句「正在问服务端」。
      容器.innerHTML = '<div class="m卡"><div class="m话">' + 编(话 || '正在问服务端…') + '</div>' + 画编辑() + '</div>';
      接线();
      return;
    }
    let 出 = '<div class="m卡">';

    // 顶上就一颗组合框：选一家就去摸那家的配置根（老板 2026-12-04 令：原来那三行长字弄掉）。
    // 配置根还是留着——它是唯一能证明「摸对了地方」的东西，去掉就只能互相猜。
    出 += '<div class="m顶"><select data-令="工具" class="m工具" title="选一家：切过去就重新读那家的配置">' +
      工具表.map((名) => '<option value="' + 名 + '"' + (名 === 工具 ? ' selected' : '') + '>' + 名 + '</option>').join('') +
      '</select><code>' + 编(清单.配置根 || '（没摸到）') + '</code>' +
      (清单.存在 ? '' : '<span class="m键">还没有 ' + 编(文件名(清单.文件)) + '</span>') +
      (清单.默认 && 清单.默认.文案 ? '<span class="m键">' + 编(清单.默认.文案) + '</span>' : '') +
      (清单.可写 === false ? '<span class="m键">' + 编(清单.工具显示 || '这家') + '：只能看列表、测连通，改配置请切回 Pi</span>' : '') +
      '</div>';

    if (话) 出 += '<div class="m话 ' + 话类 + '">' + 编(话) + '</div>';

    // 编辑表单常驻在提供商列表上面（老板 2026-12-04 令：这块要常驻最前、不用点就能填）。
    // 列表可能有三四家、每家一张表，表单甩在下面就得滚到底才看得见；上面那行 出 += 画编辑() 的位置不能再往下摸。
    // 提供商列表整块去掉了（老板 2026-12-04 令：只留这张表单，其余不要）。
    // 要改哪一家：id 填成那家现成的号，保存就是覆盖；API 密钥留空＝保持盘上原值，填 - 才是清除。
    出 += 画编辑();
    出 += '</div>';
    if (端点 && 端窗) 出 += 窗();
    容器.innerHTML = 出;
    接线();
  }


  // 家标 提供商列后面的小尾巴：没设密钥的那家 Pi 压根不列进 /model（实测 A/B 对照），不标出来人就只能在 Pi 里找不到。
  const 家标 = (提) => 提.有密钥 === false ? '<span class="m新">没密钥·Pi 不列</span>' : '';

  // 模型行HTML 下半块的一行（高亮就看 亮家/亮行 这两个状态）。
  const 模型行HTML = (提, 任, 默, 默模) => {
    const 图 = 任.image === true || (Array.isArray(任.input) && 任.input.indexOf('image') >= 0);
    const 序 = String(任.id || '');
    // 行址＋识：行标识必须带上地址。同一个模型 ID 在 8080 与 8082 上是两个模型（老板 2026-12-17），
    //   只写 提供商ID||模型ID 的话这两行在界面上就是同一个东西：点第二行装载第一行、高亮一起亮，
    //   而 删模型 按 ID 筛——删一条会把另一条也带走。
    const 行址 = String(任.baseUrl || 提.baseUrl || '');
    const 识 = 编(提.id) + '||' + 编(序) + '||' + 编(行址);
    const 中 = 亮家 === 提.id && 亮行 === 序 && (!亮址 || 亮址 === 行址);
    // 列表行上那颗「设默认」已于 2026-12-13 撤掉（老板令）：这件事归编辑区那两个勾选，一处记账
    // （「启动默认使用」写 settings.json 的 defaultProvider／defaultModel）、一处生效（「设为当前使用」换正在跑的会话）。
    // 这里只留徽标——让人一眼看出哪一行是当前默认，但不在这里动手。
    const 是默 = 默 === 提.id && String(默模 || '') === 序;
    const 默钮 = 是默 ? '<span class="m新" title="Pi 新开的会话起手就是它">★ 当前默认</span>' : '';
    return '<tr data-挑="' + 识 + '" title="点它就在上面改这个模型"' +
      (中 ? ' class="中"' : '') + '><td style="text-align:center"><input type="radio" name="m选模" data-挑选="' + 识 +
      '"' + (中 ? ' checked' : '') + ' title="当前在编辑这个模型"></td><td>' +
      编(提.id) + 家标(提) +
      (提.id === 默 ? ' ★' : '') + '</td><td>' + 编(任.name || 序) + (任.内存 ? '<span class="m新">未保存</span>' : '') + '</td><td>' +
      编(任.contextWindow || '—') + '</td><td>' + 编(任.maxTokens || '—') + '</td><td>' +
      (任.reasoning ? '推理 ' : '') + (图 ? '图片' : '') + '</td>' +
      '<td class="m动">' + 默钮 +
      '<button type="button" data-删="' + 识 +
      '" title="从内存表里去掉它；点最下面「保存」才真从配置文件删">删除</button></td></tr>';
  };

  // 删模型 列表行右边那颗：先把这一家整套载进内存表（不载就删会把同家其他模型一起抖掉），
  // 再从内存表里去掉这一行。不落盘——点最下面「保存」才真的从配置文件里删掉。
  function 删模型(号, 模, 址) {
    空表 = false; // 逐行删到空是明摆着的意图，跟「清空」那颗不是一回事，这种要真的写回组里
    if (String((模型编辑 && 模型编辑.id) || '').trim() !== 号) {
      // ★先拿内存表里的那一端（装端点 认的就是表）。旧写法只认盘上清单：刚「添加」出来、还没保存的那一家
      //   盘上根本没有 → 提 找不到 → 直接 return，点删除什事都不干（实测：删 8082 那一行，一条也没少，
      //   回话也不改——表面就是“删钮坏了”）。盘上那份只当退路。
      if (!装端点(号, 模, 址)) {
        const 提 = ((清单 && 清单.提供商) || []).find((项) => 项.id === 号);
        if (!提) return;
        模型编辑 = 起草(提); // 不是正在编的那家才重新载：保存是整套写回，不载会把同家其他模型抖掉
      }
    }
    const 原 = 模型编辑.models.length;
    // ★只删这一端这一条：旧写法只比 ID，同一个模型 ID 挂在两个端口上时一次剔掉两条（老板 2026-12-17）
    const 剩 = 模型编辑.models.filter((行) => !(String(行.id).trim() === String(模) && (!址 || String(行.baseUrl || '') === 址)));
    const 掉 = 原 - 剩.length;
    // 这句赋值先前漏了：算出没被选中的行却没写回，结果点删除只是白点（老板看到的「模型全没了」就是这么来的）。
    模型编辑.models = 剩.length ? 剩 : [{ id: '', name: '', contextWindow: '', maxTokens: '', reasoning: false, image: false }];
    亮家 = 号; 亮行 = ''; 亮址 = ''; 亮序 = null; 端点 = null; 端窗 = false; 端勾 = new Set(); 话 = ''; 话类 = '';
    编话类 = 掉 ? '好' : '错';
    编话 = 掉 ? '已从内存表里去掉 ' + 模 + '（这家在内存里还剩 ' + 剩.length + ' 个），点最下面「保存」才真的从配置文件里删掉。'
      : '内存表里没有 ' + 模 + '，没动它。';
    if (掉 && !剩.length) 编话 += '这是这家最后一个：配置文件里一家至少得留一个模型，就这么保存会被拦下。';
    if (!剩.some((行) => String(行.id || '').trim())) 删光家.add(归一(号)); // 逐行删光是意图：这份空许它占组名
    记模型保存(); // 按家记下：不然切去改另一家，这里删掉的会复活
    画();
  }

  // 模型列表 界面下半块：盘上各家的模型一表列全，点一行就把上面那张参数表换成它
  // （老板 2026-12-04 令：上下两块，上面设参数、下面列表，选中一个模型就到上面改）。
  // 提供商列表整块删掉之后，这里就是「改哪家哪个模型」的唯一入口；保存完清单刷新，这里跟着变。
  const 表头 = '<tr><th></th><th>提供商</th><th>显示名</th><th>上下文窗口</th><th>最大输出</th><th>能力</th><th></th></tr>';

  // 模型列表 下半块那张虚线框：里面按「分类」分节摆——分类名相同的几家算一堆（就是分类那格的用法），
  // 下次添了 Agnes 这类自己成一节，不用改代码；没填分类的归「未分类」一节（老板 2026-12-04 令）。
  // 列表摆 下面那张表摆什么：以盘上清单为底，**正在编辑的这一家换成内存表里的行**——
  // 所以上面点「添加」，下面立刻多一行（标着「未保存」）；盘上还没有的一家也追进来。
  // 记模型保存 把当前这一家的内存版本按家号存下来（删、添加、确定 之后都要调）。
  function 记模型保存() {
    if (!模型编辑) return;
    const 号 = String(模型编辑.id || '').trim();
    if (!号) return;
    // ★空表不配占住一家：切分类 tab、点「添加」时会把编辑区当前这张空表记到别家名下，于是保存时那一家被报
    //   「一个模型都没有」——老板 2026-12-13 截图里 strata8080／llamacpp8079 压根没碰过也被报卡住，就是这么来的。
    //   保存读的是 模型组表（表里没行就没有那一组，压根不去写它）；这条判断管的是「切档带进来的空表单」
    //   ——它不代表任何一端点，一行都不该动。用户逐行删光的（删光家）是另一种意图，见 锁3 那条冒烟。
    const 有行 = (模型编辑.models || []).some((行) => String(行.id || '').trim());
    if (!有行 && !删光家.has(归一(号))) { 表摘端点(模型编辑.分类, 模型编辑.baseUrl); 记分类(); return; }
    写表(); // ★唯一落笔处：编辑区与 模型组表 当场对齐，下面那张表与「保存」都直接吃这张表
    记分类(); // 记下模型就顺带把这家归哪类钉住：模型编辑之后被换掉时，下面列表也不会把它卸进「未分类」
  }

  // 内存行 内存里的行转成列表用的行：空 ID 的行不算，盘上没有的标「未保存」。
  // 「添加」复制出来的那行 ID 跟原行一样，所以重复的第二份才算新的。
  // 有改动 内存行跟盘上那行逐字段比一遍：显示名、容量、能力任何一个不一样就算没保存。
  // 先前只按 ID 判重，改个显示名压根不标「未保存」。
  const 有改动 = (行, 原) => String(行.name || '') !== String(原.name || '') ||
    String(行.contextWindow || '') !== String(原.contextWindow || '') ||
    String(行.maxTokens || '') !== String(原.maxTokens || '') ||
    !!行.reasoning !== (原.reasoning === true) ||
    !!行.image !== (原.image === true || (Array.isArray(原.input) && 原.input.indexOf('image') >= 0));

  // 内存行 那个旧助手已摘（2026-12-13）：列表只吃 模型组表，「未保存」由 列表摆() 拿 行键 跟盘上逐字段比。
  function 列表摆() {
    // ★唯一来源就是 模型组表：按 端点键 聚成一家一家，凑成 模型行HTML 习惯吃的那个形状
    //   （提.id／提.name／提.chatroomCategory／提.models）。旧的「盘上清单＋内存家＋表分类＋模型编辑
    //   四方合并」到此为止——那四份互抄正是这几天串台的根（见 模型组表 上方那三行层次）。
    const 堆 = new Map();
    for (const 行 of 模型组表) {
      const 键 = 端点键(行.模型分组, 行.baseUrl);
      let 提 = 堆.get(键);
      if (!提) {
        提 = { id: 行.提供商ID, name: 行.provName || 行.提供商ID, chatroomCategory: 行.模型分组,
          baseUrl: 行.baseUrl, api: 行.api, models: [] };
        堆.set(键, 提);
      }
      提.models.push(行);
    }
    // 「未保存」标记照旧摆：拿盘上那份逐字段比（有改动() 是现成的），对不上、或盘上压根没这一行 → 未保存。
    //   ★比的是 行键（分类＋URL＋模型ID），所以同 ID 不同端点不会被隔壁那条顶掉、错标成已保存。
    const 盘 = new Map();
    for (const 提 of ((清单 && 清单.提供商) || [])) {
      for (const 任 of (提.models || [])) 盘.set(行键(提.chatroomCategory, 提.baseUrl, 任.id), 任);
    }
    for (const 提 of 堆.values()) {
      for (const 行 of 提.models) {
        const 原 = 盘.get(行键(行.模型分组, 行.baseUrl, 行.id));
        行.内存 = !原 || 有改动(行, 原);
      }
    }
    return [...堆.values()];
  }

  function 模型列表() {
    if (!清单) return '';
    const 默底 = 清单.默认 || {};
    const 默提 = 默底.defaultProvider || '';
    const 默模 = 默底.defaultModel || '';
    const 组 = new Map();
    let 总 = 0;
    const 筛掉 = new Map(); // 被当前那一档筛掉的：提供商号 → 模型数（提示里要点名是哪一家，不然只能让人猜）
    for (const 提 of 列表摆()) {
      const 类 = String(提.chatroomCategory || '').trim() || '未分类';
      // 下拉选到某个分类时只摆那一类（老板 2026-12-11：选「所有分类」才把各分类的模型都显示出来）。
      // ★被这一档筛掉的要数下来开嘴说：不然刚归好类的一家一刷新就不见了，只能让人以为模型丢了。
      const 不摆 = 筛分类 !== 分类全 && 筛分类 !== 手输新分类 && 类 !== 筛分类;
      if (不摆) { 筛掉.set(提.id, (提.models || []).length); continue; }
      const 堆 = 组.get(类) || { 行: [], 家: [] };
      堆.家.push(提.id);
      for (const 任 of (提.models || [])) { 堆.行.push(模型行HTML(提, 任, 默提, 默模)); 总++; }
      组.set(类, 堆);
    }
    const 头 = '<div class="m虚头">模型列表</div>';
    if (!总) {
      const 空话 = 筛分类 === 分类全 ? '盘上还没有任何模型。上面填好一家点「保存」就有了。'
        : '「' + 编(筛分类) + '」这一类下还没有模型——换成「所有分类」就能看见全部分类。';
      return '<div class="m虚线">' + 头 + '<div class="m无">' + 编(空话) + '</div></div>';
    }
    const 节 = [...组.keys()].sort((甲, 乙) => 甲.localeCompare(乙, 'zh')).map((类) => {
      const 堆 = 组.get(类);
      // 标题上顺带把「这一类里有哪几家」摆出来：顶上那格只写着当前一家的分类，
      // 下面却冒出两节时，这句是唯一能自解释的地方（老板 2026-12-10：分类不清）。
      return '<div class="m节头">' + 编(类) + '<i>' + 堆.行.length + ' 个 · ' + 编(堆.家.join('、')) + '</i></div>' +
        '<table class="m表">' + 表头 + 堆.行.join('') + '</table>';
    }).join('');
    const 筛掉数 = [...筛掉.values()].reduce((甲, 乙) => 甲 + 乙, 0);
    const 谁 = [...筛掉].map(([号, 数]) => '「' + 编(号) + '」' + 数 + ' 个').join('、');
    return '<div class="m虚线">' + 头 + 节 +
      (筛掉数 ? '<div class="m无">另有 ' + 筛掉数 + ' 个模型不在「' + 编(筛分类) + '」这一类：' + 谁 +
        '。它们的分类还在、没丢，换成「所有分类」就看得见；点「保存」会跟着一起写进配置文件。</div>' : '') + '</div>';
  }

  // 挑模型 下半块点一行：上面整张参数表换成这一家——连它全部模型行一起载进来，
  // 保存是整套写回，只载被点那一行会把同家其他模型抖掉。
  function 挑模型(号, 模, 址) {
    // 只在**换档前**把手上这一组（提供商那几格＋模型行）记进 模型组表。
    // 同一家内挪个光标绝不能收模型编辑：这时页面格子还是上一次画出来的旧值（常常是空行），
    // 一收就把刚「添加所选」进来的那一行反灌成空（老板 2026-12-11：提示说加进去了，列表与编辑区却都是空的）。
    // ★还得手上真有被点的这一行。只看提供商 id 会误判：手输新建一家、ID 恰好撞上盘上那家时，两份不同步，
    //   于是 原样=true 跳过重装载，可这份模型编辑的 models 里没有被点的这一行 → 下面 findIndex 落 -1 → 回落到 models[0] 那一行空行，
    //   点列表里任何一行都填不进参数；而提供商那几格还有值（读行 会回落到提供商级），看着就像"只有模型参数丢了"（老板 2026-12-13 的截图）。
    const 在手有 = !!模型编辑 && (模型编辑.models || []).some((行) => String(行.id || '').trim() === String(模 || '').trim() && (!址 || String(行.baseUrl || '') === 址));
    const 原样 = 模型编辑 && String(模型编辑.id || '').trim() === 号 && !空壳(模型编辑) && !空表 && 在手有;
    // ★切行**不收集**（老板 2026-12-13 定）：点列表里那一行，只把它的 11 项**单向填进编辑区**，
    //   编辑区里没按 确定／添加 的东西一律不算数据、切走就丢。旧写法在这里先 收模型编辑() 把格子
    //   回写进行对象，而行就是 模型组表 里的引用——切个行就能把旧记录改了，止确的做法是没有这一步。
    if (!原样) {
      址草稿 = null; // 换了行／换了一家：那份没提交的端口草稿是上一行的，不能带过来
      // 优先拿内存里那一组（含没保存的地址与密钥，**并且要装进 模型编辑**），其次盘上；两样都没有 → 没这个对象，别乱画。
      if (!装端点(号, 模, 址)) { // 表里有这一家就按引用装它（改一格＝改表）；还没有才回落到老路
        const 盘 = ((清单 && 清单.提供商) || []).find((提) => 提.id === 号);
        if (盘) 载一家(盘); else return; // 表里没有、盘上也没有：这一行本就不该被点到
      }
    }
    端点 = null; 端窗 = false; 端勾 = new Set(); 编话 = ''; 编话类 = '';
    // ★不播报「上面已经换成 …」：点一行、参数就填进编辑区，这个变化本身就是交代。那句话既不会自己消失，
    //   又说不准此刻手上是谁（换档、清空之后还挂着），留着只会误导（老板 2026-12-13）。
    亮家 = 号; 亮行 = String(模 || ''); 亮址 = String(址 || '');
    const 位 = 模型编辑.models.findIndex((行) => String(行.id).trim() === String(模 || '') && (!址 || String(行.baseUrl || '') === 址));
    亮序 = 位 >= 0 ? 位 : 0;
    话 = ''; 话类 = '';
    画(); // 装载完先画；那两颗钩由 排一次问 等界面完整后再问，不会中途把这块换掉
    // 重装载后还是找不到这一行：那它就不在这家的参数表里（多半是端点新报的、还没加进来）。别说也不说，让人对着空编辑区猜（老板最烦这个）。
    if (位 < 0) { 话 = '这一行不在 ' + 号 + ' 的参数表里：' + 模 + ' —— 先用「获取可用模型」→「添加所选」把它加进来，再改参数。'; 话类 = '错'; 画(); return; }
    const 件 = 容器.querySelector('[data-行="' + 位 + ':name"]');
    if (件) { 件.focus(); 件.select(); } // 光标递到手边，接着打字
    const 表行 = 容器.querySelector('[data-表行="' + 位 + '"]');
    if (表行) 表行.scrollIntoView({ block: 'center' }); // 一家十来个模型时，不然高亮那行在视线外
  }

  // 挑位 当前在编辑的是第几行：看单选框选中的那行（亮行）；没标记就按第一行。
  function 挑位() {
    return 亮序 == null ? 0 : 亮序; // 单选框选了哪一行就是哪一行，不再拿 ID 去反查（同 ID 会认错）
  }

  // 添加行 拿当前选中那一行当模板，原样再复制一行（同一家再加模型最常见：容量、能力基本一样，
  // 就改个模型 ID）。只进内存，点最下面「保存」才写盘（老板 2026-12-04 令）。
  function 添加行() {
    if (!模型编辑) 模型编辑 = 起新();
    const 位 = 挑位();
    const 模 = 模型编辑.models[位];
    if (!模) { 编话 = '还没有可照抄的模型：先在「模型 ID」里填一个，再点添加。'; 编话类 = '错'; return 画(); }
    // ★新行必须换个不撞的模型 ID：#28 定的口径是「同分类＋同模型 ID＋同地址＝同一个模型」，照抄同 ID 添出来的
    //   是一份重复模型——2026-12-13 实测列表 2→3→4 一路摆出同名行（正是 写表 上方注释警告过的「同一个模型摆出
    //   三行」），保存就会把同名模型交上去。ID 之外的参数照抄不变：同一家再加模型，改的本来就只是 ID。
    // ★新行来自编辑区那 11 格：收模型编辑() 把它们收成一个完整模型结构（只读 DOM，不碰任何行）。
    //   旧写法没这一步，而是第一句 收模型编辑() 把格子写回当前行、再 Object.assign({}, 模) 拷它——
    //   那句写回就是「添加顺手把旧记录也改了」的病灶（行是 模型组表 里的引用）。现在旧行一个字不动。
    const 新行 = 收模型编辑();
    if (!新行) return 画();
    // ★提供商ID 拿**这一行自己的端点**算，不拄旧行那一份：拄过来会把新端点那行挂在旧家的键上——
    //   列表按端点把它摆成独立一家（strata8082），点它时 装端点 却拿这个键去表里找行，找不到 → 那行点不动。
    //   （老板 2026-12-17 这条需求才暴露：同一个模型 ID 挂两个端口，两行必须各自认自己的家。）
    const 键自 = 算号(String(新行.模型分组 || 模型编辑.分类 || '').trim(), String(新行.baseUrl || '').trim());
    if (键自) 新行.提供商ID = 键自;
    else if (!String(新行.提供商ID || '').trim()) 新行.提供商ID = String((模 && 模.提供商ID) || 模型编辑.id || '');
    新行.原键 = String((模 && 模.原键) || 新行.提供商ID || '');
    const 号现 = String(新行.id || '').trim();
    // ★除重口径（老板 2026-12-18 定）：**只有十一项全一样才算重复**，模型 ID 相同不再是理由。
    //   旧写法拿「同一端点＋同一 ID」判重复：他要把同一个 GGUF 在 8080 与 8082 两版框架上各挂一份，
    //   两边模型 ID 必然相同，第二发就被挡死；再早还拿整张表的 ID 比，自动错开成 -v31-2／-v31-3，
    //   那名字端点根本没加载过，一发消息就 404（2026-12-14 现场）。现在一律拿 行指纹 比整张表。
    const 撞 = 重行号(新行, 模型组表, -1);
    if (撞 >= 0) {
      // ★拦的是「十一项全一样」那份重复。这里**绝不自动错开**出 -v31-2／-v31-3 那种名字：
      //   那端根本没加载过它，存进去一发消息就是 404。
      // 2026-12-14 现场正是这一步：老板选「8082 那一行」→ 把地址手动改成 8080 → 点添加，
      // 盘上就成了 …-v31-3，而 8080 实际 serving 的是裸名 → "The model '…-v31-3' is not loaded"。
      // 宁可不添、把原因说清，也不能凭空造一个该端点上不存在的模型 ID。
      编话类 = '错';
      编话 = '没添：表里第 ' + (撞 + 1) + ' 行跟这**十一项完全一样**（分组／提供商名称／API 地址／协议／密钥／模型 ID／显示名／'
        + '上下文窗口／最大输出／推理／图片），那是同一个模型，再写一遍没意义。'
        + '要加的是**另一个模型**，就把不一样的那项填出来（端口、上下文窗口、推理／图片…任一不同就算两个）；'
        + '模型 ID 本身必须照抄那一端实际加载的真名（点「获取可用模型」探），改成别的存进去就是 404。';
      return 画();
    }
    模型编辑.models.splice(位 + 1, 0, Object.assign(新行, { id: 号现 })); // ★纯追加，旧行一个字不动；ID 就用真名
    址草稿 = null; // 地址已经随 新行 落进表里，草稿交还画面（再压着就把表里的真值盖住了）
    亮行 = 号现; 亮址 = String(新行.baseUrl || ''); 亮序 = 位 + 1; // 认新行只认序号，不拿 ID 反查（同名会认错，挑位 就是为此）
    编话类 = '好';
    编话 = '已添了一行（' + (端口自(新行.baseUrl) || '这一端') + '，模型 ID 原样不动、没加任何后缀）'
      + '——在列表里标着「未保存」，点最下面「保存」才写进去。' +
      '★模型 ID 必须是那一端实际加载的真名（可用「获取可用模型」探），改成别的存进去就是 404。';
    // 除重放宽到十一项后，同一条提供商条目里可能摆出两条同 ID——那句代价刚加完最该说（不同条目没这问题）。
    const 提新 = 行提醒(新行, 模型组表, 模型组表.indexOf(新行));
    if (提新) 编话 += '【提醒】' + 提新 + '。';
    记模型保存();
    画();
    const 件 = 容器.querySelector('[data-行="' + (位 + 1) + ':id"]');
    if (件) { 件.focus(); 件.select(); } // 光标落在新行的模型 ID 上：添新模型就这一步要改
  }

  function 画编辑() {
    const 稿 = 模型编辑;
    // 提供商那几格也摆成「当前这一行」的格子（老板 2026-12-12：只留一个参数区，11 项都能逐格调）：
    // 行上没填过就拿提供商级那份当开头，新行不会是一片空。
    const 位 = 挑位();
    const 当 = 稿.models[位] || 空模型行();
    稿.models[位] = 当;
    const 读行 = (键, 模型编辑键) => {
      const 值 = 当[键];
      return (值 === undefined || 值 === null || 值 === '') ? (稿[模型编辑键] || '') : 值;
    };
    // ★密钥那一格摆不摆 8 个星，要看**这一行自己那一家**盘上有没有密钥，不能用提供商级 稿.有密钥：
    //   它是点行时从当时那一家抄来的。人把 API 地址从 8080 改成 8082，它还停在 true，格子里摆着星星
    //   像是「已配置」，而 strata8082 这家盘上根本没有 → 点保存只会撞 缺密钥 那道闸（老板 2026-12-18
    //   现场：列表摆出 strata8080＋strata8082，点保存后盘上还是那一家，而界面一句没喍）。
    //   只改“摆不摆星星”，收集那一句（格子里是占位星就不交）一字不动：否则又会把盘上真密钥抹掉。
    // ★拿数据算，不摸 DOM：画编辑() 只是在**拼 HTML 字符串**，此刻 DOM 还是上一帧的画面，
    //   拿 读当前格() 去读会读到上一行（实测：点回 8080 那一行，算出来却是 llama8082）。
    //   当 就是当前编辑行的数据，拿它＋分类算键，不依赖渲染时机。
    const 家现 = 算号(String(稿.分类 || '').trim(), String(当.baseUrl || 稿.baseUrl || '').trim()) || String(稿.id || '');
    const 盘上没这一家 = !((清单 && 清单.提供商) || []).some((提) => 提.id === 家现);
    const 那家有 = !盘上没这一家 && ((清单 && 清单.提供商) || []).some((提) => 提.id === 家现 && 提.有密钥 === true);
    const 内存有钥 = !!String(读行('apiKey', 'key')).trim();
    const 项行 = (行键, 题, 模型编辑键, 提示文, 宽) => '<span class="m格" style="flex:1 1 ' + (宽 || 150) + 'px"><b>' + 题 + '</b>' +
      '<input type="text" data-行="' + 位 + ':' + 行键 + '" value="' + 编(读行(行键, 模型编辑键)) + '" placeholder="' + 编(提示文) + '"></span>';
    const 类们 = 分类候选();
    校正筛();
    const 在手输 = 筛分类 === 手输新分类;
    let 出 = '<div class="m编辑"><div class="m虚线">' +
      '<div class="m虚头">模型参数</div>' +
      '<div class="m编头"><b>模型分组</b>' +
      // ★下拉原先是 <input list=datalist>：Edge/Chrome 的 datalist 会拿框里的现值做前缀过滤，
      //   框里写着 Strata 就只剩 Strata 一条，点开经常是个空浮层（老板 2026-12-10 的截图）。
      '<select data-令="分类挑" class="m工具" title="选「所有分类」下面把各类都摆出来；选某一类就只看那一类（这只是筛选，不改任何一家的归属）。要把眼前这一家改到别的模型分组：选「＋ 手输一个新分类…」打上名字，点「＋ 加进列表」——保存后旧条目键会被摘掉">' +
      '<option value="' + 分类全 + '"' + (筛分类 === 分类全 ? ' selected' : '') + '>所有分类</option>' +
      类们.map((类) => '<option value="' + 编(类) + '"' + (筛分类 === 类 ? ' selected' : '') + '>' + 编(类) + '</option>').join('') +
      '<option value="' + 手输新分类 + '"' + (在手输 ? ' selected' : '') + '>＋ 手输一个新分类…</option>' +
      '</select>' +
      // ★手输框与按钮只在「手输」那一档**整块不渲染**（不是 hidden）：hidden 的 input 还在 DOM 里，
      //   收模型编辑() 会把它的空值写回 模型编辑.分类，等于一刷新就把这家的分类抹掉。
      (在手输 ? '<input type="text" data-模型编辑="分类" value="' + 编(稿.分类) + '" autocomplete="off" ' +
        'placeholder="打一个新分类名，再点右边「＋ 加进列表」">' +
        '<button type="button" data-令="分类加入" class="m工具" ' +
        'title="把格子里的名字加进左边那颗下拉，以后直接选它">＋ 加进列表</button>' : '') +
      (稿.新建 ? '' : '<button type="button" data-令="删家" class="m工具" ' +
        (待删家 === 稿.id ? 'style="border-color:#c9403f;color:#ffb4b3" ' : '') +
        'title="整家从配置文件里摘掉（要点两下确认）：它挂的全部模型跟着一起没。跟下面每行那颗「删除」不是一回事——那颗只删一个模型行">' +
        (待删家 === 稿.id ? '确认删掉整家？' : '删掉这一家') + '</button>') +
      '<span class="m谁">' + (稿.新建 ? '这一家还没落盘（保存＝新建提供商）' : '编辑 ' + 编(稿.id) + '（保存了才落盘）') + '</span>' +
      '</div>' +
      '<div class="m行">' + // 第一行只留两个可编辑项（老板 2026-12-13）：提供商 ID 与 API 协议另摆一排
      项行('provName', '提供商名称（显示用，不参与 ID）', 'name', '留空＝跟分类名一样', 170) +
      项行('baseUrl', 'API 地址', 'baseUrl', 'http://127.0.0.1:8080/v1', 300) +
      '</div>' +
      // 第二行：提供商 ID → API 协议（老板 2026-12-13 按截图顺序写死，不靠 flex 自动挤）。
      // id 不让人填（老板 2026-12-12）：＝分类名＋端口（从 URL 解析），全小写；改分类或换端口就自动换个新 id。
      // 基准宽度给到 250px 让长标题能整条显示；再窄就单行截断，完整说明在悬停提示里。
      '<div class="m行">' +
      '<span class="m格" style="flex:1 1 250px;min-width:0"><b style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis" ' +
      'title="自动生成＝分类名＋端口（小写）：改分类或改 API 地址它就跟着变，这一格不让编辑">提供商 ID（自动=分类名+端口，小写）</b>' +
      '<input type="text" data-模型编辑="id" readonly value="' + 编(稿.id) + '" tabindex="-1" ' +
      'title="自动生成＝分类名＋端口（小写）：改分类或改 API 地址它就跟着变，这一格不让编辑"></span>' +
      '<span class="m格" style="flex:1 1 220px;min-width:0"><b>API 协议</b><select data-行="' + 位 + ':api">' +
      协议表.map((协) => '<option value="' + 协[0] + '"' + (String(读行('api', 'api')) === 协[0] ? ' selected' : '') + '>' +
        编(协[1]) + '</option>').join('') + '</select></span>' +
      '</div>' +
      '<div class="m行">' +
      '<span class="m格" style="flex:1 1 320px"><b>API 密钥' +
      // ★标题、格子里的星星、placeholder 三处一律按「这一行自己那一家」说（见上面 那家有 那段）：
      //   旧写法拿提供商级 稿.有密钥，改完端口它还停在上一家的 true，格子摆着星星像已配置，
      //   点保存只会撞 缺密钥 那道闸，而界面当时一句没吭（老板 2026-12-18）。
      (盘上没这一家 || 稿.新建 ? '（这一家盘上还没有，必须填）' : '（现在：' + 编(稿.密钥状态) + '）') +
      '【只能 ASCII；8 个星＝保持不动，写新值就替换】</b>' +
      '<input type="text" data-行="' + 位 + ':apiKey" data-掩码自="' + (!那家有 && 内存有钥 ? '内存' : '盘') +
      '" autocomplete="off" spellcheck="false" value="' +
      (那家有 || 内存有钥 ? 掩码 : '') + '" placeholder="' +
      (那家有 ? '留空＝保持不动；要清掉勾右边那颗'
        : '这一家盘上没存过密钥，留空保存会被拦下。本地 llama.cpp／Ollama 不收密码也得填个 ASCII 占位（如 local）') + '"></span>' +
      '<span class="m格" style="flex:0 0 auto"><b>&nbsp;</b><label><input type="checkbox" data-行勾="' + 位 + ':清"' +
      ((当.清 || 稿.清) ? ' checked' : '') + '> 清掉已存的密钥</label></span></div>';
      // 提供商与模型不再分两块（老板 2026-12-12：合成一个参数区才方便管理）。

    // 上面这张表只摆**当前选中的那一个模型**：每个模型自成一套 11 项（提供商 5 ＋ 模型 6），
    // 下面列表选中哪个就把哪一套投到这里（老板 2026-12-12：合成一个参数区，不要分开摆）。
    const 格 = (键, 提示文) => '<input type="text" data-行="' + 位 + ':' + 键 + '" value="' +
      编(当[键]) + '" placeholder="' + 编(提示文) + '">';
    // 两颗钩都拿刚拉到的现值比（老板 2026-12-13）：这一格是谁，就比谁（本格由 判钩 算，这里不重复）。
    // 启动默认使用 ← 全局配置文件那对键（＝TUI 里按 Ctrl+S 记的那本账）。
    const 判 = 判钩(); // 两颗钩的勾与尾部现值统一由 判钩 算（渲染、刷钩 同一份）
    // 摆成老板 2026-12-13 那张图（四行）：
    //   一  [获取可用模型][测试连通]
    //   二  模型ID│显示名│上下文窗口│最大输出            ← 表头只有这四列
    //   三  四个输入格
    //   四  ☐设为当前使用 ☐启动默认使用 ☐推理 ☐图片   [清空][添加][确定]
    // 五颗按钮走 .m钮左／.m钮 那套小号样式；.m钮 自带 margin-left:auto，在勾选那一排里天然靠右。
    出 += '<div class="m行 m探行"><span class="m钮左">' +
      '<button type="button" data-令="获取">获取可用模型</button>' +
      '<button type="button" data-令="测编">测试连通</button></span></div>' +
      '<table class="m表"><tr><th>模型 ID</th><th>显示名</th><th class="m窄">上下文窗口</th><th class="m窄">最大输出</th></tr>' +
      '<tr><td>' + 格('id', '必填') + '</td><td>' + 格('name', '留空用 ID') + '</td>' +
      '<td>' + 格('contextWindow', '268288 / 256K') + '</td><td>' + 格('maxTokens', '8192') + '</td></tr></table>' +
      '<div class="m勾排">' +
      // 勾选顺序按老板 2026-12-13 定的：推理｜图片｜设为当前使用｜启动默认使用，再右边三个按钮。
      '<label><input type="checkbox" data-行勾="' + 位 + ':reasoning"' + (当.reasoning ? ' checked' : '') + '> 推理</label>' +
      '<label><input type="checkbox" data-行勾="' + 位 + ':image"' + (当.image ? ' checked' : '') + '> 图片</label>' +
      '<label><input type="checkbox" data-令="用模" data-序="' + 位 + '"' + (判.是用 ? ' checked' : '') + ' ' +
      'title="' + 判.题模 + '"> 设为当前使用<span data-钩话>' + 判.用尾 + '</span></label>' +
      '<label><input type="checkbox" data-令="设默" data-序="' + 位 + '"' + (判.是默 ? ' checked' : '') + ' ' +
      'title="' + 判.题默 + '"> 启动默认使用<span data-钩话></span></label>' +
      '<span class="m钮">' +
      '<button type="button" data-令="清空" title="擦干净重填（这张表单常驻在这儿，不会关掉）">清空</button>' +
      '<button type="button" data-令="添加行" title="照当前选中的那一行添一个新模型：参数全拿过来，只改个模型 ID 就能用（只进内存）">添加</button>' +
      '<button type="button" data-令="存行" data-序="' + 位 +
      '" title="把改好的值确认进内存里这个模型；真正写盘是最下面那颗「保存」">确定</button></span></div>';
    // 「保存」不在这里：它搬到最后面（模型列表下面），意思是「上面全部核对无误，整体写进配置文件」。
    // 「添加所选」也撤了：它只在勾选时有意义，弹窗底部那颗就是唯一入口，摆这里白白占位。

    if (编话) 出 += '<div class="m话 ' + 编话类 + '">' + 编(编话) + '</div>';
    if (端点) {
      // 勾选区搬进选择窗了（老板 2026-12-04 给的参考图：获取→弹窗勾→往表里落），
      // 表单这里只留一句实况加一颗重开的钮：窗关掉后不用重新探测也能再开。
      出 += '<div class="m行"><span class="m无">端点报了 ' + 端点.length + ' 个模型，已勾 ' + 端勾.size + ' 个。</span>' +
        '<span class="m提"><button type="button" data-令="开窗">开选择窗</button></span></div>';
    }
    出 += '</div>'; // 「模型」这一块到这儿结束
    出 += 模型列表();
    出 += '<div class="m存底"><span class="m无">上面这一整套（提供商＋表里全部模型）核对无误，再点这颗——只有这一步才真的写进配置文件</span>' +
      '<button type="button" data-令="清空模型" ' + (待清空 ? 'style="border-color:#c9403f;color:#ffb4b3" ' : '') +
      'title="把配置文件里 providers 下的全部提供商与模型清光（要点两下确认），一家不剩；settings.json 里指向它们的默认模型一并清掉。跟每行那颗「删除」不是一回事——那颗只删一个模型行">' +
      (待清空 ? '确认清空全部？' : '清空模型') + '</button>' +
      '<button type="button" data-令="保存" title="写盘前服务端会先备份原文件">保存</button></div>';
    // ★保存与体检的话在**这一颗旁边再摆一份**（老板 2026-12-18）：那句原本只摆在卡片最顶上，而人是滚到
    //   最底下点「保存」的——服务端那句「拦下保存：落盘后有 1 家没有 API 密钥」他根本看不到，
    //   看见的只是“保存后少了一家”。失败的话就在保存钮下面摆出来，不等人自己滚上去找。
    if (话类 === '错' && 话) 出 += '<div class="m话 错" data-底话="1">' + 编(话) + '</div>';
    排一次问(); // ★渲染完再读参数：界面残缺时去读，读回来的只会把残缺放大（老板 2026-12-13）
    return 出 + '</div>';
  }

  // 窗 端点模型选择窗（照参考图：顶部搜索＋取消全选，中间勾选列表，底部三颗落表）。
  // 搜索框只改行的显隐、不重画：重画会丢滚动位置与输入焦点，勾到一半很难受。
  function 窗() {
    const 行s = 端点.map((任, 序) => '<div class="m勾行" data-端行="' + 序 + '"><label><input type="checkbox" data-端="' + 序 + '"' +
      (端勾.has(序) ? ' checked' : '') + '> ' + 编(任.id) + '</label><span class="m无">上下文 ' + 编(任.contextWindow || '?') +
      '　输出 ' + 编(任.maxTokens || '?') + (任.image ? '　图片' : '') + '</span></div>').join('');
    return '<div class="m遮"><div class="m窗"><div class="m窗头"><b>选择模型</b>' +
      '<button type="button" data-令="关窗" class="m叉" title="关掉这个窗（已勾的留着）">×</button></div>' +
      '<div class="m话 好">端点报来 ' + 端点.length + ' 个：勾上再点「添加所选」，它们就进到<b>下面那张模型列表</b>——<b>只改内存，点最底下「保存」才写进 Pi 的模型列表</b>。<br>' +
      '要改哪个：加完之后在下面的列表里点它那一行（或那行前面的单选框），上面就摆出它的参数，改完点「确定」。</div>' +
      '<div class="m行"><input type="search" data-搜="1" placeholder="搜索模型" autocomplete="off" style="flex:1 1 220px">' +
      '<button type="button" data-令="全">' + (端勾.size === 端点.length ? '取消全选' : '全部勾上') + '</button></div>' +
      '<div class="m窗体">' + 行s + '</div>' +
      '<div class="m行"><span class="m无" data-数="1">已勾 ' + 端勾.size + ' / ' + 端点.length + '</span>' +
      '<span class="m动" style="margin-left:auto"><button type="button" data-令="关窗">取消</button>' +
      颗('端加', '添加所选', '把勾上的放进表里。判重看**十一项是否全一样**（分组／提供商名称／API 地址／协议／密钥／模型 ID／显示名／上下文窗口／最大输出／推理／图片）：同一个模型文件换个端口再跑一遍就是另一个模型，照样加') +
      '</span></div></div></div>';
  }

  // ── 事件：整块 innerHTML 重建，所以每次重画都重新挂一遍 ──────────────────
  // 接线挑选 下面那张表每一行的选中与删除。单独拎出来：接线() 已经够长了。
  function 接线挑选() {
    容器.querySelectorAll('[data-挑选]').forEach(钮 => {
      钮.onchange = () => {
        const 劈 = String(钮.dataset['挑选']).split('||');
        挑模型(劈[0], 劈[1] || '', 劈[2] || ''); // 第三段是地址：同一个模型 ID 挂两个端口靠它分开
      };
    });
    容器.querySelectorAll('[data-挑]').forEach((行) => {
      行.onclick = (事) => {
        if (事.target && 事.target.closest && 事.target.closest('[data-删],[data-挑选]')) return; // 删钮、单选框自己管，别顺带触发两遍
        const 劈 = String(行.dataset['挑']).split('||');
        挑模型(劈[0], 劈[1] || '', 劈[2] || '');
      };
    });
    容器.querySelectorAll('[data-删]').forEach(钮 => {
      钮.onclick = () => {
        const 劈 = String(钮.dataset['删']).split('||');
        删模型(劈[0], 劈[1] || '', 劈[2] || '');
      };
    });
  }

  // 接线选择窗 窗里的勾选、搜索、全选：都只改状态或局部 DOM，不重画整页（重画会顶回滚动位置）。
  function 接线选择窗() {
    容器.querySelectorAll('[data-端]').forEach((勾) => {
      勾.onchange = () => {
        const 序 = Number(勾.dataset['端']);
        if (勾.checked) 端勾.add(序); else 端勾.delete(序);
        const 数 = 容器.querySelector('[data-数]');
        if (数) 数.textContent = '已勾 ' + 端勾.size + ' / ' + 端点.length;
      };
    });
    const 搜 = 容器.querySelector('[data-搜]');
    if (!搜) return;
    搜.oninput = () => {
      const 词 = 搜.value.trim().toLowerCase();
      容器.querySelectorAll('[data-端行]').forEach((行) => {
        行.style.display = 行.textContent.toLowerCase().indexOf(词) >= 0 ? '' : 'none';
      });
    };
  }

  function 接线() {
    接线挑选();
    接线选择窗();
    容器.querySelectorAll('[data-令="工具"]').forEach((框) => {
      框.onchange = () => {
        工具 = 框.value || 'Pi';
        try { localStorage.setItem('模型工具', 工具); } catch (e) { /* 存不上也不影响这一轮 */ }
        模型编辑 = 起新(); // 上一家的模型编辑带到下一家只会误导（号、协议、模型表全不是一回事）
        读();
      };
    });
    容器.querySelectorAll('[data-令="分类挑"]').forEach((框) => {
      框.onchange = () => {
        筛分类 = 框.value || 分类全;
        try { localStorage.setItem('模型分类筛', 筛分类); } catch (e) { /* 存不上也不影响这一轮 */ }
        if (筛分类 === 手输新分类) {
          画();
          const 格 = 容器.querySelector('[data-模型编辑="分类"]');
          if (格) 格.focus();
          return;
        }
        // 「所有分类」这一档不是分类，没有「这一家」可编：编辑区就清空，别把上一档那一家继续挂着
        // （老板 2026-12-13：分类都换了，编辑区却一动不动，右上还写着「编辑 strata8080」）。
        //   手上这一组住在哪里：每一行都带着自己的 11 项住在 模型组表 里，切档不丢，不需要先收一次。
        if (筛分类 === 分类全) {
          模型编辑 = 起新(); 亮家 = ''; 亮行 = ''; 亮序 = null;
          端点 = null; 端窗 = false; 端勾 = new Set();
          编话 = ''; 编话类 = '';   // 不说话：编辑区空了、右上换成「新建」，比一句会赖着的话更明白
          画();
          return;
        }
        // 编辑区只摆「这一类（供应商）下的那个默认模型」；这一类下没有默认→全清空（老板 2026-12-11）。
        摆进编辑区(筛分类);
        if (筛分类 !== 分类全 && 模型编辑 && !String(模型编辑.id || '').trim()) 模型编辑.分类 = 筛分类; // 空白新建态：分类替他填好
        画();
        if (筛分类 === 手输新分类) {
          const 格 = 容器.querySelector('[data-模型编辑="分类"]');
          if (格) 格.focus();
        }
      };
    });
    容器.querySelectorAll('[data-令]').forEach((钮) => { // 选择器跟着属性名一起改：漏了这一句，全面板的事件钮都会点不动
      钮.onclick = () => 点(钮.dataset.令, 钮); // ★属性名用规范的 data-令：原先写成 data-（空后缀），HTML 规范不认这个名字——Chrome 恰好塞进 dataset['']、jsdom 不塞，于是保存这条路径在冒烟里点半天是死的（2026-12-13）
    });
    // 挂回车 地址／分类 那两格按回车就当场把提供商 ID 算出来：只刷那一格，不 画()（重画会抢走还在用的焦点），
    //   也不弹提示——号自己出现在格子里，就是全部该说的话。
    // ★必须两批元素都挂：提供商级那批（手输新建一家时地址在这）与行级那批 data-行="0:baseUrl"
    //   （**编辑一家已有提供商时地址就在这格**）。2026-12-13 就只挂了前一批，界面上按回车一动不动，
    //   而冒烟走的是手输那条路，绿得毫无意义（#18）。
    const 挂回车 = (件) => {
      件.onkeydown = (事) => {
        if (事.key !== 'Enter' || !模型编辑) return;
        事.preventDefault(); // 别顺带把外层表单交出去
        const 旧号 = String(模型编辑.id || '');
        // ★不再 收模型编辑()（那一步的 并级() 已拆）：下面直接从地址那一格读数、算号、刷预览，
        //   不碰任何数据。落数据仍然只有 确定（替换）与 添加（追加）两条路。
        const 类 = String(模型编辑.分类 || '').trim();
        // ★地址取界面上那一格：「API 地址」在界面上只有行级 data-行="0:baseUrl" 这一格（提供商级压根没这格，#18 实测），
        //   收模型编辑() 因此带不上 模型编辑.baseUrl，拿它算就是吃旧地址——这正是「点了已有那一行、改了地址按回车，
        //   ID 一动不动」的真因。顺手写回，省得下一处又拿旧的。
        const 址件 = 容器.querySelector('input[data-行$=":baseUrl"]');
        const 址 = 址件 ? String(址件.value || '').trim() : String(模型编辑.baseUrl || '').trim();
        if (址 && 类 && 类 !== 手输新分类) { 模型编辑.baseUrl = 址; 模型编辑.id = 算号(类, 址); }
        const 格 = 容器.querySelector('[data-模型编辑="id"]');
        if (格) {
          格.value = String(模型编辑.id || '');
          格.dataset['初'] = String(模型编辑.id || ''); // 不补这句，ID 那格下一次 change 会拿旧号去 收换号
        }
        刷钩(); // 号换了，上面那两颗钩的悬停话不能再讲旧号
        if (String(模型编辑.id || '') !== 旧号) 排一次问();
      };
    };
    容器.querySelectorAll('[data-模型编辑]').forEach((件) => {
      const 键 = 件.dataset['模型编辑'];
      const 存 = () => {
        if (!模型编辑) return;
        模型编辑[键] = 件.type === 'checkbox' ? 件.checked : 件.value;
        if (键 === 'baseUrl' || 键 === '分类') {
          // ★2026-12-13 这里原来是一句 forEach：把 地址／分类 连重算的 提供商ID 一起刷进**本家每一行**。
          //   删了：行对象就是 模型组表 里的引用，刷一次＝全家改口，跟「11 项逐行独立」正好相反。
          //   地址现在是行级那一格（#18：界面上唯一的「API 地址」格），它只属于当前摆着的这一个模型；
          //   条目键在 收模型编辑() 里按「分类＋行自己的地址」算。换分类另有 归入类()——搬家本就该整组动，
          //   还要连旧键一起摘（见 定位提供商），那是显式手势，不是改一格地址的顺带效果。
        }
        写表(); // ★表是唯一真值：击键就对齐一次，下面那张表直接吃它，不再另找现值
      };
      件.dataset['初'] = 键 === 'id' ? 件.value : ''; // 重画时记下“这一轮编辑前”的号：oninput 会把新号先存进模型编辑，到 change 就取不到旧号了
      件.oninput = 存;   // 打字途中只存值、不重画：重画会抢焦点，字打到一半手就丢了
      件.onchange = () => {
        存();
        if (键 === 'id') {
          收换号(String(件.dataset['初'] || '').trim());
          件.dataset['初'] = String((模型编辑 && 模型编辑.id) || '').trim();
        }
      };
      // ★API 地址（或分类）一改，按回车就把提供商 ID 当场算出来。原先它只在 收模型编辑() 末尾的 并级() 里
      //   跟着变，而那一步要等保存、切行才走得到：人把地址敲完盯着下面那格看，它一动不动，只能猜端口是不是
      //   没解析出来（老板 2026-12-13 截图指出）。这里只刷那一格，不 画()：重画会抢走还在用的焦点；也不弹
      //   提示——号自己出现在格子里，就是全部该说的话。
      if (键 === 'baseUrl' || 键 === '分类') 挂回车(件);
    });
    容器.querySelectorAll('[data-行]').forEach((件) => {
      const 键 = String(件.dataset['行']).split(':')[1];
      // ★打字不再写回行对象，也不再 写表()（老板 2026-12-13 定：编辑区是表单，表才是数据）。
      //   以前这里是 模型编辑.models[序][键] = 件.value 再加一句 写表()，而那些行就是 模型组表 里的引用：
      //   「API 地址」又是界面上唯一的地址格（#18），于是一敲端口，下面那张表的旧记录当场改口、跳进另一个
      //   端点，接着点「添加」又把这条已改口的行复制一份——截图里两行的提供商一起变成 strata8082、还都标
      //   「未保存」，就是这么来的。现在这里只把「提供商 ID」那一格刷成新样子的**预览**，不碰任何数据：
      //   值只在按 确定／添加 时经 收模型编辑() 收成一个完整模型结构，再由 确定 替换、或由 添加 追加。
      件.oninput = () => {
        if (键 !== 'baseUrl' || !模型编辑) return;
        址草稿 = 件.value; // ★先收下再刷预览：下面几格空就 return，草稿不能跟着一起丢
        const 类 = String(模型编辑.分类 || '').trim(); const 址 = String(件.value || '').trim();
        if (!类 || !址 || 类 === 手输新分类) return;
        const 号格 = 容器.querySelector('[data-模型编辑="id"]');
        if (号格) { 号格.value = 算号(类, 址); 号格.dataset['初'] = 号格.value; } // 只刷预览，落数据要按 确定／添加
      };
      if (键 === 'baseUrl') 挂回车(件); // ★行级地址那格同样要挂：编辑已有提供商时，「API 地址」就是这一格（#18）
    });
    // data-行勾（推理／图片／清掉已存的密钥）同样不再绑写回：跟上面那批 data-行 一个规矩，
    //   按 确定／添加 时才随 收模型编辑() 一起落进那一个模型结构里。
    // 每次重画都要把没提交的那个端口放回格子里，否则点一颗钮就前功尽弃（见 址草稿 那段）。
    if (址草稿 !== null) {
      const 址件 = 容器.querySelector('[data-行$=":baseUrl"]');
      if (址件 && 址件.value !== 址草稿) 址件.value = 址草稿;
    }
  }

  // 已在盘 这个提供商号盘上已经有了吗（盘上有的号是“改这家人”，没有的才是“开另一家人”）。
  const 已在盘 = (号) => ((清单 && 清单.提供商) || []).some((提) => 提.id === 号);
  const 空模型行 = () => ({ id: '', name: '', contextWindow: '', maxTokens: '', reasoning: false, image: false,
    // 提供商那几格也挂在行上（老板 2026-12-12：一个模型 11 项都能调）：同一分类下
    // 8079／8080／8082 各摆各的，改一格不能把其它行一起带走。保存时按「分类＋地址」分组落盘。
    provName: '', baseUrl: '', api: '', apiKey: '', 清: false });

  // 容量值 把「268288／256K／1M／128k」这类写法折成整数，跟服务端 容量数字 同一口径；不合规返回 null，空返回 0（空＝这一项不写，合规）。
  const 容量值 = (文) => {
    // 与服务端 容量数字 同一把尺：去逗号、去尾部 tokens、支持 K／M 后缀（1M＝1048576）。
    const 申 = String(文 || '').trim().replace(/,/g, '').replace(/tokens$/i, '').trim();
    if (!申) return 0;
    const 匹 = 申.match(/^(\d+(?:\.\d+)?|\.\d+)\s*([km])?$/i);
    if (!匹) return null;
    let 数 = parseFloat(匹[1]);
    if (匹[2]) 数 *= 匹[2].toLowerCase() === 'k' ? 1024 : 1048576;
    return Math.round(数);
  };

  // 行毛病 给一个模型行做六项体检，点「确定」与点「保存」共用这一把尺（老板 2026-12-11：别两处口径不一样）。
  // 返回 [[格子键, 给人说的话]]，全合规就是空数组。全部行 用来查同一家里的重名。
  function 行毛病(行, 全部行, 序) {
    const 毛病 = [];
    if (!行) return 毛病;
    const 号 = String(行.id || '').trim();
    const 上 = 容量值(行.contextWindow), 出 = 容量值(行.maxTokens);
    if (!号) 毛病.push(['id', '「模型 ID」是必填的，Pi 就按它认模型']);
    if (上 === null) 毛病.push(['contextWindow', '「上下文窗口」不像个数：只能填 268288 或 256K／1M 这种写法，现在这格是「' + 行.contextWindow + '」']);
    if (出 === null) 毛病.push(['maxTokens', '「最大输出」不像个数：同上，现在这格是「' + 行.maxTokens + '」']);
    // ★旧口径「同一家里 ID 相同就算重名」正是把老板那一枪挡死的地方（同一个 GGUF 挂两个端口，
    //   模型 ID 必然相同）。2026-12-18 他明令清除：除重只看**十一项是否全一样**。
    if (号) {
      const 撞 = 重行号(行, 全部行, 序);
      if (撞 >= 0) {
        毛病.push(['id', '第 ' + (撞 + 1) + ' 行跟这一行**十一项完全一样**（模型分组／提供商名称／API 地址／API 协议／API 密钥／'
          + '模型 ID／显示名／上下文窗口／最大输出／推理／图片）——那就是同一个模型，不必再写一遍。'
          + '只要有一项不同（哪怕只是端口不同、上下文窗口不同）就算两个模型，可以并存。']);
      }
    }
    return 毛病;
  }

  // 行提醒 不算错、但值得提一句的那些（老板 2026-12-11：「我填 256K 也要能过」）。
  // 最大输出 比上下文还大就是这种：端点报的 maxTokens 本来就贴着上下文（差 8 个），你把上下文改成 256K 就会超——
  // 这不是格式错，Pi 实际按较小者用，所以只提醒、不拦你保存。
  function 行提醒(行, 全部行, 序) {
    if (!行) return '';
    const 上 = 容量值(行.contextWindow), 出 = 容量值(行.maxTokens);
    // 除重放宽后要说清代价：同一条**提供商条目**里摆两条同 ID，Pi 只会认一条
    //   （packages/ai/src/models.ts:498-500 用 .find()，合并时键是 type+id，:1132-1136 后一条还会盖掉前一条）。
    //   跨条目（不同端口）没这问题，所以只提醒、不拦。
    const 号 = String(行.id || '').trim();
    if (号 && (全部行 || []).some((其, 序2) => 序2 !== 序 && String(其.id || '').trim() === 号 &&
      String(其.baseUrl || '').trim() === String(行.baseUrl || '').trim())) {
      return '这一条提供商条目（' + (端口自(行.baseUrl) || 行.baseUrl || '这一端') + '）里已经有同 ID 的 ' + 号 +
        '：Pi 按「条目＋ID」找模型，同条目里两条同 ID 只认一条；要两份参数各用各的，多开一个端口才算另一个条目';
    }
    if (上 && 出 && 出 >= 上) {
      return '最大输出（' + 行.maxTokens + '）比上下文窗口（' + 行.contextWindow + '）还大，Pi 会按较小那个用；不影响保存';
    }
    return '';
  }

  const 端口自 = (址) => { const 匹 = String(址 || '').match(/^https?:\/\/[^/]+:(\d{1,5})/i); return 匹 ? 匹[1] : ''; };
  // 算号 提供商 ID 的唯一算法＝分类名＋端口，全小写（老板 2026-12-12 定：ID 不让人填）。
  //   条目键在 收模型编辑() 里按「分类＋行自己的地址」算，「API 地址框按回车」那条预览也走它——算法只写一处。
  const 算号 = (类, 址) => (String(类 || '').trim() + (端口自(址) || '')).toLowerCase();

  // 收模型编辑 把编辑区那 11 格**收集成一个完整的模型行结构，把它返回**——这就是老板 2026-12-13 定的
  //   「确定／添加 的第一步：收集」。返回的就是一个模型的全部 11 项（含派生的 提供商ID）。
  //   ★不往 模型编辑.models[序] 写：那些行对象就是 模型组表 里的同一份引用，一写下去＝你在地址格里敲个端口，
  //   下面那张表的旧记录当场改口、还跳进另一个端点（这次要根治的病灶）。要落数据只有两条路：
  //   确定 拿返回值**替换**被选中那一行，添加 拿它**追加**一行。
  //   ★不 并级()（已删）：provName／baseUrl／api／apiKey 只活在行上，一行就是一个完整可存的模型。
  //   提供商级那批格子（data-模型编辑）照旧收回 模型编辑：它们不进 交模型JSON（保存全读行），只服务于
  //   「手输新建一家」那几格与下拉、密钥掩码，落不到任何一行上，动不了旧记录。
  const 筛值路 = (值) => !!值 && 值 !== 分类全 && 值 !== 手输新分类; // 下拉里只有真分类能当分类用（另两档是筛选条件）
  function 收模型编辑() { // 输入框的值已在 onchange 里回到 模型编辑，这里只补没触发过 change 的最后一次击键
    if (冻编辑) return null; // ★重拉期间旧画面一个字都不许收进表（#19 第二条路）
    const 号件 = 容器.querySelector('[data-模型编辑="id"]');
    const 行 = 空模型行();
    容器.querySelectorAll('[data-模型编辑],[data-行],[data-行勾]').forEach((件) => {
      if (!模型编辑) return;
      const 模型编辑键 = 件.dataset['模型编辑'];
      if (模型编辑键) {
        if (模型编辑键 === 'key') {
          // 格里那 8 个星是界面自己打的占位，不是人打的密钥：来自内存（没保存的那份）时得原着，
          // 否则一收模型编辑就把刚填的密钥抹成空（老板 2026-12-11：明明设置了密码，保存却没写进去）。
          if (件.value === 掩码) return; // ★占位的 8 个星不是人打的密钥，一律不收回（原先只挡「来自内存」那半，盘上那家的掩码不挡 → 一保存就把真密钥换成一串星，2026-12-13 实测毁过老板的 strata8080 密钥）
          模型编辑.key = 真密钥(件.value);
          return;
        }
        模型编辑[模型编辑键] = 件.type === 'checkbox' ? 件.checked : 件.value;
        return;
      }
      const 行座 = 件.dataset['行'] || 件.dataset['行勾']; // 那两颗勾（推理／图片）用的是 data-行勾，先前漏收，只能靠 onchange
      if (!行座) return;
      const [序, 键] = 行座.split(':');
      if (序 !== String(挑位())) return; // 编辑区同一时刻只摆一个模型，只收当前摆着的这一行
      if (键 === 'apiKey' && 件.value === 掩码) return; // ★占位星不写：交空串＝服务端「不改密钥」，盘上真密钥原样留着
      行[键] = 件.type === 'checkbox' ? 件.checked : 件.value;
    });
    if (!模型编辑) return null;
    // 条目键（＝配置文件里那一家的键）按「分类＋这一行自己的地址」算：同分类不同地址就是两条条目。
    // ★分类怎么拿：界面上那颗分类下拉是**筛选器**（data-令="分类挑"），不是 11 格之一，收不到格子里；
    //   所以先拿 模型编辑.分类（装载这一家时填的），它空就回到**这一行自己的 模型分组**——分类本来就是
    //   行的一等字段（保存按「分类＋地址」分组、条目键＝分类名＋端口），不是从谁那里“继承”来的。
    //   两样都没有就诚实地留空：保存那道「还没定分类」会拦，不能抹掉这声警报。
    const 当行 = (模型编辑.models || [])[挑位()];
    // ★分类就从界面上那一格收：「模型分组」下拉就摆在编辑区第一行，没有分类就没有供应商，所以一个
    //   完整的模型结构必须带着它。编辑区同一时刻只摆一行，那一档就是这个模型的分类；真搬家另有显式
    //   入口 归入类()。所有分类／手输 那两档不是分类，回落到装载值与行自己那一份。
    const 挑格 = 容器.querySelector('select[data-令="分类挑"]');
    const 筛值 = 挑格 ? String(挑格.value || '').trim() : '';
    const 类 = (筛值路(筛值) ? 筛值 : (String(模型编辑.分类 || '').trim() || String((当行 && 当行.模型分组) || '').trim()));
    行.模型分组 = 类;
    if (类 && 类 !== 手输新分类 && String(行.baseUrl || '').trim()) 行.提供商ID = 算号(类, 行.baseUrl);
    if (号件) 号件.dataset['初'] = String(行.提供商ID || 模型编辑.id || '').trim();
    记组(); // 顺手把提供商级那几格（下拉分类、密钥掩码）记下——它们是这一家的出身，与行无关
    return 行;
  }

  // 收换号 提供商号换了＝开另一家人，上一家的模型清单不能跟着过来。
  // 老板 2026-12-04 撞到的：点 local8080 那行载入整家、再把号改成 本地8079，那份模型清单还赖在模型编辑里；
  // 而上面只摆当前编辑的一个模型，人看不见剩下的，于是点「添加所选」就成了“把不该加的也加进来了”。
  function 收换号(号前) {
    const 新号 = String(模型编辑.id || '').trim();
    if (!号前 || !新号 || 号前 === 新号 || 已在盘(新号)) return;
    模型编辑.models = [空模型行()];
    if (String(模型编辑.name || '').trim() === 号前) 模型编辑.name = 新号; // 显示名还挂着旧号就跟上，不然列表里两家看着同名
    亮序 = 0; 亮行 = '';
    编话类 = '好';
    编话 = '提供商号换成了 ' + 新号 + '：这是新的一家人，模型表已清空（旧那家的模型不属于它）。' +
      '要模型就点「获取可用模型」勾，或在表里手填。';
  }

  // 编设默认 编辑区那两颗钮（「使用模型」／「设默认」）：把当前这一行写进 settings.json 的默认模型，
  // 服务端 设默认 早写好了，只差界面入口。★拿表里那一份：在格子里改了 ID 但没按「确定」就是
  // 还没提交，不能拿它去问服务端（那会报「这家里没有这个模型」）——要换就先按「确定」。
  async function 编设默认(序, 补) {
    const 稿 = 模型编辑 || {};
    const 行 = (稿.models || [])[Number(序) || 0] || {};
    const 号 = String(行.id || '').trim();
    const 家 = String(稿.id || '').trim();
    if (!号) { 话 = '这一行还没有模型 ID：先在「模型 ID」格里填好，或点「获取可用模型」勾一个'; 话类 = '错'; return 画(); }
    if (!家) { 话 = '这家还没有提供商 ID：先在「模型分组」里挑一个分类'; 话类 = '错'; return 画(); }
    await 动({ 动作: '设默认', 提供商ID: 家, 模型ID: 号 }, true); // 保模型编辑=true：设个默认不该把正在编的表抽成空白
    if (补 && 话类 !== '错') { 话 += 补; 画(); }
  }

  // 读当前格 只读地看一眼「编辑区这一格现在是什么」（提供商ID＋模型 ID）。★不走向 收模型编辑：
  //   那个函数会把值**写回** 模型编辑，而这里有一处在 画() 里跑（判钩），拿旧画面回写会把刚装载的新值盖掉；
  //   它还会在重拉期间返回 null。家 完空就交空串，让调用方自己决定要不要回落。
  function 读当前格() {
    const 位 = 挑位();
    const 格 = (键) => { const 件 = 容器 && 容器.querySelector('[data-行="' + 位 + ':' + 键 + '"]'); return 件 ? String(件.value || '').trim() : ''; };
    const 挑件 = 容器 && 容器.querySelector('[data-令="分类挑"]');
    const 挑值 = 挑件 ? String(挑件.value || '').trim() : '';
    const 类 = 筛值路(挑值) ? 挑值 : String((模型编辑 && 模型编辑.分类) || '');
    const 址 = 格('baseUrl') || String((模型编辑 && 模型编辑.baseUrl) || '');
    return { 家: 算号(类, 址), 模: 格('id') };
  }

  // 设当前为默认 把**编辑区此刻这一格**设成启动默认模型（写当前那套工具的 settings.json：defaultProvider＋defaultModel）。
  // 老板 2026-12-13 定：点「启动默认使用」这颗钩就办这件事。★取的是编辑区里此刻的值（含没点「确定」的改动），
  //   不是表里那一行——不然刚把模型 ID 改完、钩一下，写进默认的还是上一个 ID。
  async function 设当前为默认() {
    const 现 = 读当前格();
    const 号 = String(现.模 || '').trim();
    const 家 = String(现.家 || (模型编辑 && 模型编辑.id) || '').trim();
    if (!号) { 话 = '这一格还没有模型 ID：先在「模型 ID」格里填好，再点「启动默认使用」'; 话类 = '错'; return 画(); }
    if (!家) { 话 = '条目键还没成形（提供商 ID＝分类名＋端口）：先在「模型分组」挑一个、地址格填好，再点「启动默认使用」'; 话类 = '错'; return 画(); }
    if (用默答 && 用默答.toLowerCase() === (家 + '/' + 号).toLowerCase()) {
      话 = '这一格已经是启动默认（' + 家 + ' / ' + 号 + '），不用再设。'; 话类 = '好'; return 画();
    }
    await 动({ 动作: '设默认', 提供商ID: 家, 模型ID: 号 }, true); // 保模型编辑=true：设个默认不该把正在编的表抽成空白
    if (话类 !== '错') {
      用默答 = 家 + '/' + 号; // 钩按刚写进去的值刷，不等下一轮问盘（判钩 就比这个）
      话 = '已把「' + 家 + ' / ' + 号 + '」设为启动默认使用：新会话起手就是它（写进上面那套工具的配置文件）。';
    }
    return 画();
  }

  // 设当前使用 把编辑区这一格设成**某一台在线智能体**的 Pi 此刻在用的模型（老板 2026-12-13 定）。
  // ★走发言那条挑人的路（window.可接收对象／window.挑智能体，见 chatbox.js）：同一张卡、同一个「算不算
  //   在线」的口径，只换文案。自己另弹一张就是两套真相。
  // ★只改那一行 Pi 的当前会话，配置文件一个字不动（Pi setModel 的语义：改当前会话、不动新会话默认）；
  //   「启动默认使用」管的是另一本账，两颗钩各管一头。
  async function 设当前使用() {
    const 现 = 读当前格();
    if (!现.模) { 话 = '这一格还没有模型 ID：先在「模型 ID」格里填好，再点「设为当前使用」'; 话类 = '错'; return 画(); }
    if (!现.家) { 话 = '条目键还没成形（提供商 ID＝分类名＋端口）：先在「模型分组」挑一个、地址格填好，再点「设为当前使用」'; 话类 = '错'; return 画(); }
    if (typeof window.可接收对象 !== 'function' || typeof window.挑智能体 !== 'function') {
      话 = '发言那边还没装好（可接收对象／挑智能体 没挂上来），挑不了人：刷新页面再试。'; 话类 = '错'; return 画();
    }
    const 候 = window.可接收对象();
    if (!候.length) {
      话 = '左栏此刻一个在线智能体都没有（那几行的圆点都是灰的）：先让哪一行把 Pi 连上来，再点「设为当前使用」。';
      话类 = '错'; return 画();
    }
    const 在手 = 左栏当前会话();
    const 挑中 = await window.挑智能体(候, 在手, {
      题: '把「' + 现.家 + ' / ' + 现.模 + '」设成哪一台 Pi 现在用的模型？（↑↓ 选，回车 定，Esc 取消）',
      钮: '就这么定', 尾: '左栏正看这条',
    });
    if (!挑中) return; // Esc 取消：一颗钩也不动
    const 条 = 候.find((项) => 项.会话 === 挑中) || { 名: '会话 #' + 挑中 };
    话 = '正让「' + 条.名 + '」那一行的 Pi 换到 ' + 现.家 + ' / ' + 现.模 + '…'; 话类 = ''; 画();
    let 回 = null;
    try {
      回 = await 问({ 动作: '设现用', 会话ID: 挑中, 提供商ID: 现.家, 模型ID: 现.模 });
    } catch (错) { 话 = '没成：' + 错; 话类 = '错'; return 画(); }
    吃回包(回);
    // ★完事按「左栏当前选中那一行」重核一遍那颗钩（老板问的就是这个）：把上一轮问到的清掉再问，
    //   钩才反映「左栏那一行现在用谁」。挑的若不是左栏那一行，钩照旧不亮——尾那句会写出它现在用谁。
    用模问 = ''; 用模答 = ''; 用默答 = ''; 用模话 = '';
    if (回.状态 !== 'ok') {
      话 = '「' + 条.名 + '」没换成：' + (回.文案 || 回.错误 || '服务端没回话'); 话类 = '错';
    } else {
      话 = '已让「' + 条.名 + '」这一行的 Pi 用上 ' + 现.家 + ' / ' + 现.模 +
        '（只改它当前这一条会话，配置文件没动）。' + (回.文案 ? '　' + 回.文案 : '');
      话类 = '好';
    }
    画();
    问一遍编辑区(); // 不等它：那一头最慢几秒，界面不该陪着站住（与 画() 末尾同一个口径）
  }

  async function 点(事, 钮) {
    const 号 = 钮.dataset['号'] || '', 模 = 钮.dataset['模'] || '';
    if (事 !== '清空模型') 待清空 = false; // 别的动作一插队，那次「确认」就作废，免得下次一点就真清
    if (事 === '工具') return; // 组合框走 onchange，不当按钮使
    if (事 === '开窗') { 端窗 = true; return 画(); }
    if (事 === '关窗') { 端窗 = false; return 画(); }
    if (事 === '全') {
      端勾 = 端勾.size === 端点.length ? new Set() : new Set([...端点.keys()]);
      return 画();
    }
    // OpenCode / DeepSeek 的写动作在界面就挡掉：后端也会拒，但按钮按得动、盘上没动是最坑人的
    // 那种，先给一句能读懂的原因。
    if (清单 && 清单.可写 === false && ['保存', '删', '设默', '用模'].indexOf(事) >= 0) {
      话 = (清单.工具显示 || '这家') + ' 的写入还没接，现在只能看列表、测连通；要改配置请切回 Pi。';
      话类 = '错';
      return 画();
    }
    if (事 === '重摸') return 动({ 动作: '重摸' });
    if (事 === '设默') return 设当前为默认(); // 点「启动默认使用」＝把编辑区这一格设为启动默认（老板 2026-12-13）
    if (事 === '用模') return 设当前使用(); // 点「设为当前使用」＝先挑人、再把这一格设成那台 Pi 现在用的（老板 2026-12-13）
    if (事 === '编') {
      const 提 = (清单.提供商 || []).find((项) => 项.id === 号);
      载一家(提); 端点 = null; 编话 = ''; 编话类 = ''; 话 = ''; 画(); return 滚顶();
    }
    if (事 === '分类加入') {
      const 名 = String((模型编辑 && 模型编辑.分类) || '').trim();
      if (!名) { 编话类 = '错'; 编话 = '格子里还是空的，先打一个分类名。'; return 画(); }
      const 字 = [...名].length;
      if (字 > 24) { 编话类 = '错'; 编话 = '分类名 ' + 字 + ' 字，最多 24 字（它是分组标题，不是模型名）。'; return 画(); }
      const 重 = 分类候选().find((类) => 归一(类) === 归一(名));
      if (重) {
        筛分类 = 重; 归位(重); 编话类 = '好';
        编话 = '「' + 重 + '」已经在列表里了，直接选它就行（已给你选上）。';
        return 画();
      }
      手输分类.add(名); 筛分类 = 名;
      const 搬了 = 归入类(名); // 手输一个新分类名＝把眼前这一家归进去（#8 定的语义）
      if (!搬了) 归位(名);     // 手上是空表／没地址，没什么可搬：照旧给它起一家
      编话类 = '好';
      编话 = '「' + 名 + '」已加进分类下拉，' +
        (清单 && 清单.可写 === false ? '但这家现在只读。' : '还要点最下面「保存」才真的写进配置文件。');
      return 画();
    }
    if (事 === '清空') { 模型编辑 = 起新(); 端点 = null; 端窗 = false; 端勾 = new Set(); 编话 = ''; 编话类 = ''; 亮家 = ''; 亮行 = ''; 亮序 = null; 空表 = true; return 画(); }
    if (事 === '添加行') return 添加行();
    if (事 === '存行') {
      // 行尾这颗「确定」只往内存表里确认这一行（老板 2026-12-04 强调：不是最终保存）——
      // 叫「确定」而不叫「存」，就是为了不跟最下面那颗「保存」撞意思。
      // 真正写盘只有最下面那颗，那里才动配置文件。
      // ★两步（老板 2026-12-13 定版）：① 收模型编辑() 把编辑区那 11 格**收集**成一个完整模型结构（只读 DOM，
      //   不往任何行上写）；② 拿这个结构**替换**被选中那一行（连 模型组表 里那个引用一起换）。
      const 序 = 挑位(); // ★以「编辑区现在摆着哪一行」为准：编辑区同一时刻只摆一行的 11 格，收上来的值就属于那一行。
      // 拿按钮自带的 序 去替换会串台：点错一颗就把隔壁行的参数盖过来（2026-12-13 冒烟当场撞到）。
      const 旧 = (模型编辑.models || [])[序];
      if (!旧) return 画();
      const 行 = 收模型编辑();
      if (!行) { // 重拉清单期间（刚保存完、切工具）编辑区还是旧画面，收不得——但不能点了不动，得说一句
        编话类 = '错';
        编话 = '正在重读配置文件（刚保存完、或切了工具都会重拉一次），等它画完再点「确定」。';
        return 画();
      }
      if (!String(行.提供商ID || '').trim()) 行.提供商ID = String(旧.提供商ID || 模型编辑.id || '');
      // 原键 认旧行那一份：它是配置文件里那条的键名，服务端靠它定位并摘旧键（见 定位提供商）。换成新行
      // 不能把它丢了，否则「改个端口」会被当成新建一家、旧的那条还赖在配置文件里。
      行.原键 = String(旧.原键 || 旧.提供商ID || 行.提供商ID || '');
      // 点「确定」就把六项当场体检一遍，呯哪一格就说哪一格（原先只检查模型 ID，其它要等到「保存」甚至服务端才抵）。
      const 候 = 模型编辑.models.slice(); 候[序] = 行; // 体检拿「换好之后」那张表比，才不会把自己算成重复
      const 毛病 = 行毛病(行, 候, 序);
      if (毛病.length) {
        编话类 = '错';
        编话 = '这一行不能定型：' + 毛病.map((项) => 项[1]).join('；') + '。改好再点「确定」。';
        画();
        const 格 = 容器.querySelector('[data-行="' + 序 + ':' + 毛病[0][0] + '"]');
        if (格) { 格.focus(); 格.select(); } // 光标直接送到出问题那一格
        return;
      }
      模型编辑.models[序] = 行;
      换表行(旧, 行); // 表里那个旧引用原位换掉：表是唯一真值，保存吃的就是它
      址草稿 = null; // 同上：这行的地址已经进了表
      亮家 = String(行.提供商ID || 模型编辑.id || '').trim(); const 行号 = String(行.id || '').trim(); 亮行 = 行号; 亮序 = 序;
      编话类 = '好';
      编话 = '第 ' + (序 + 1) + ' 行（' + 行号 + '）六项都记在内存表里了（这颗只到内存）——上面全部核对好，再点最下面那颗「保存」才真的写进配置文件。'
        + (String(行.name || '').trim() ? '' : '（显示名留空：界面上就拿 ID 当显示名）');
      const 提 = 行提醒(行, 模型编辑.models, 序);
      if (提) { 编话类 = '提'; 编话 += '【提醒】' + 提 + '。'; }
      // 把折算结果回给人看：写进配置文件的一律是整数，256K／1M 只是界面上的写法（老板 2026-12-11）。
      const 折算 = (名, 原样) => {
        const 数 = 容量值(原样), 申 = String(原样 || '').trim();
        return 数 && 申 && 申 !== String(数) ? 名 + ' ' + 申 + '＝' + 数 : '';
      };
      const 换 = [折算('上下文', 行.contextWindow), 折算('最大输出', 行.maxTokens)].filter(Boolean).join('，');
      if (换) 编话 += '（写盘按整数记：' + 换 + '）';
      记模型保存();
      记组(); // 「确定」＝这一行定型，同时也把提供商那几格（地址／协议／密钥）钉进表里那一组：先前只记模型行，切一档密钥就没了
      return 画();
    }
    if (事 === '清空模型') { // 两步确认（不弹阻塞框：prompt/confirm 会卡死整页）
      if (!待清空) {
        待清空 = true;
        话 = '再点一次「确认清空全部？」，就把配置文件里 providers 下的全部提供商与模型清光（一家不剩），settings.json 里指向它们的默认模型也一并清掉。改主意就点别的任何一颗。';
        话类 = '错';
        return 画();
      }
      待清空 = false;
      手输分类.clear(); 待删家 = '';
      return 动({ 动作: '清空模型' });
    }
    if (事 === '删家') {
      // 整家摘掉：服务端 删提供商 本来就有，可界面上一直没入口（原来那个 事==='删' 分支靠 data-令="删" 触发，
      // 而界面上只存在 data-删="家||模型" 这颗删模型行的钮，两者不是一回事）——老板 2026-12-11 要清空配置，
      // 到这一步才发现根本点不到。★两步确认不能用按钮文字记状态：这里一 画() 就把文字冲回去了。
      const 号 = String((模型编辑 && 模型编辑.id) || '').trim();
      if (!号) { 话 = '这一家还没落盘，没得删（点「清空」重填就行）'; 话类 = '错'; return 画(); }
      if (待删家 !== 号) {
        待删家 = 号;
        话 = '再点一次「确认删掉整家？」，就把「' + 号 + '」整家（连它挂的全部模型）从配置文件里摘掉；写盘前服务端会先备份原文件。改主意了就点「清空」或去点别家。';
        话类 = '错';
        return 画();
      }
      待删家 = '';
       
      return 动({ 动作: '删提供商', 提供商ID: 号 });
    }
    // 两个勾选都走服务端 设默认（写 settings.json 的 defaultProvider／defaultModel，
    // Pi 源码 settings-schema.ts 就认这两个键）。后端目前只有这一个动作，两勾写的就是同一对键。
    // 原先这两行写的是 编设默认(序, …)，而外层根本没有 序 这个变量 → 一点就 ReferenceError，钮看着没反。
    const 行序 = 钮.dataset['序'] || '';
    if ((事 === '设默' || 事 === '用模') && 钮.type === 'checkbox' && !钮.checked) {
      话 = '取消勾选不改配置文件：默认模型还指着这一行。要换就勾另一行，或者在 Pi 里按 /model 选。';
      话类 = '好';
      return 画();
    }
    if (事 === '设默') return 编设默认(行序, '');
    if (事 === '用模') return 编设默认(行序,
      '　【生效】Pi 新开的会话起手就是它；正在跑的这个会话要么在 Pi 里按 /model 选一下，要么点聊天室「新会话」。');
    if (事 === '测试' || 事 === '测试模') return 测({ 动作: '测试', 提供商ID: 号, 模型ID: 模 }, false);
    if (事 === '测编') {
      // 模型那一格故意空着：表里第一条未必是端点此刻在服的（llama.cpp 只挂一份 GGUF），
      // 让服务端去挑；地址/协议照表单现填的，新建的那条盘上没有就探端点。
      return 测({ 动作: '测试', 提供商ID: 模型编辑.新建 ? '' : 模型编辑.id,
        API地址: 现址(), API协议: 模型编辑.api, API密钥: 真密钥(模型编辑.key),
        兜底模型ID: (模型编辑.models[0] || {}).id }, true);
    }
    if (事 === '获取') {
      端点 = null; 编话 = '正在问端点…'; 编话类 = ''; 画();
      let 回 = null;
      try {
        回 = await 问({ 动作: '探测', API地址: 现址(), API协议: 模型编辑.api, API密钥: 真密钥(模型编辑.key), 提供商ID: 模型编辑.新建 ? '' : 模型编辑.id });
      } catch (错) { 编话 = '没问到：' + 错; 编话类 = '错'; return 画(); }
      编话 = 回.文案 || '没问到模型'; 编话类 = 回.状态 === '错' ? '错' : '好';
      端点 = 回.端点模型 || null;
      if (!端点 || !端点.length) { 端点 = null; 端窗 = false; }
      else {
        // 探到了就开选择窗（老板 2026-12-04 给的参考流程：获取→弹窗勾选→落表），默认全勾上。
        端勾 = new Set([...端点.keys()]);
        端窗 = true;
      }
      return 画();
    }
    if (事 === '端加') return 添加所选();

    if (事 === '保存') {
      // 保存＝把 **模型组表** 整张交回盘：按 端点键 分组，一个端点一次 存提供商（服务端那个动作早就是这个
      //   形状，一行不用改）。旧写法是「遍历脏集合 内存家、一家一家存」——没在界面上碰过的家也会带着一张
      //   空表进去，撞上「一家至少留一个模型」，报出一串「一个模型都没有」（老板 2026-12-13 的截图）。
      //   表驱动之后这事不可能再发生：表里没有行就没有这一组，压根不会去写它。
      址草稿 = null; // 保存吃的是表；草稿没机会上牌，别让它继续压在画面上误导人
      记模型保存(); // ★表是唯一真值，这里不再从编辑区收东西：没按 确定／添加 的就不是数据（保存只体检这张表）
      if (!模型组表.some((行) => String(行.id || '').trim())) {
        话 = '至少填一个模型 ID（或点「获取可用模型」勾几个）'; 话类 = '错'; return 画();
      }
      // ★按「分类」分组，不是按端点（老板 2026-12-13 定）：服务端 写Pi配置文件 的语义是「这个分类下这次
      //   没写到的条目，摘掉」（模型设置.go 那段摘组日志）。前端若一个端点发一次 HTTP，后一发就会把
      //   前一发刚写进去的那家当僵尸条目删掉——实测拓过：添加出 strata8080＋strata8082，点保存只剩 strata8082。
      //   同一个分类的全部端点一次交齐，服务端的「留下」就覆盖全部，谁也不会被摘。
      // ★两张分组，各管一件事，别合并：
      //   端点组——体检与判重用（除重口径＝分类＋地址＋模型ID，同分类不同端口是**两个模型**，
      //     呷进同一组会被误判成重复而拦下保存——2026-12-13 就这么红过一回）；
      //   组——提交用：按「分类」聚，同分类的多端点**一次交齐**，否则服务端会把后一发没带的那家摘掉。
      const 端点组 = new Map(); const 组 = new Map();
      for (const 行 of 模型组表) {
        if (!String(行.id || '').trim()) continue;
        const 端键 = 端点键(行.模型分组, 行.baseUrl);
        if (!端点组.has(端键)) 端点组.set(端键, []);
        端点组.get(端键).push(行);
        const 类键 = 归一(行.模型分组);
        if (!组.has(类键)) 组.set(类键, []);
        组.get(类键).push(行);
      }
      // ★三方计数的第一方（老板 2026-12-13 令）：保存前内存里摆着什么，先进日志，事后好跟盘上对。
      const 内存行 = 模型组表.filter((行) => String(行.id || '').trim());
      const 内存家 = [...new Set(内存行.map((行) => String(行.提供商ID || '')))];
      console.log('【保存日志】保存前：内存 ' + 内存行.length + ' 个模型／' + 内存家.length + ' 家：' + 内存家.join('、'));
      // 全表用同一把尺过一遍：「确定」只管一行，一次列出十个模型只改了一部分时，漏改的在这儿拦下
      const 拦 = []; const 提醒 = [];
      for (const 行们 of 端点组.values()) {
        行们.forEach((行, 序) => {
          const 名 = 行.提供商ID || 行.模型分组 || '未定';
          行毛病(行, 行们, 序).forEach((项) => 拦.push('「' + 名 + '」第 ' + (序 + 1) + ' 行：' + 项));
          const 提 = 行提醒(行, 行们, 序);
          if (提) 提醒.push('「' + 名 + '」第 ' + (序 + 1) + ' 行：' + 提);
        });
      }
      if (拦.length) {
        话 = '先别保存，这几处得改（在下面那张表点对应那一行；不在这张表里的先去点它）：'
          + 拦.slice(0, 5).join('；') + (拦.length > 5 ? '；另有 ' + (拦.length - 5) + ' 条' : '');
        话类 = '错'; return 画();
      }
      // 新建的那个端点必须带分类（老板 2026-12-11）；盘上已有的允许暂时没分类，否则只想改个密钥也保存不了。
      for (const 行们 of 端点组.values()) {
        // ★逐行判条目键：提供商 ID＝分类名＋端口，有键就能落盘；
        //   盘上已有的那家允许暂时无键（只想改个密钥时不该被卡）。
        for (const 首 of 行们) {
          if (String(首.提供商ID || '').trim()) continue;
          if (((清单 && 清单.提供商) || []).some((提) => 提.id === 首.提供商ID)) continue;
          话 = '「' + (首.模型分组 || '这一组') + '」条目键还没成形（提供商 ID＝分类名＋端口）：在上面「模型分组」挑一个、地址格填好，再点保存。';
          话类 = '错'; return 画();
        }
      }
      const 在手 = 端点键((模型编辑 && 模型编辑.分类) || '', (模型编辑 && 模型编辑.baseUrl) || '');
      const 成 = []; const 败 = [];
      // 本轮放行先取出来就清空：上一轮攒下的只生效一次，中途改过表再点就重新拦一次。
      const 本轮放行 = new Set(放行集); 放行集.clear();
      for (const [类键, 行们] of 组) {
        // 代表行：同分类多家时，拿盘上已有的那一条当代表（原键／名称 要靠它认旧条目），否则用第一行。
        const 首 = 行们.find((行) => ((清单 && 清单.提供商) || []).some((提) => 提.id === 行.提供商ID)) || 行们[0];
        const 号 = String(首.提供商ID || '');
        const 端们 = [...new Set(行们.map((行) => 端点键(行.模型分组, 行.baseUrl)))];
        // ★只有正在编辑的那一端带密钥／清密；同分类别家一律交空串＝不改（密钥是逐行的，见 交模型JSON）
        const 多家 = 端们.length > 1;
        const 密钥 = 多家 ? '' : (端们[0] === 在手 ? (模型编辑.清 ? '-' : 真密钥(模型编辑.key)) : '');
        console.log('【保存日志】交出去：分类「' + (首.模型分组 || 类键) + '」 ' + 行们.length + ' 行 → 拆 ' + 端们.length +
          ' 家：' + 行们.map((行) => (端口自(行.baseUrl) || '?')).join('、') + (多家 ? '（多端点一次交齐，顶层密钥交空）' : ''));
        const 回 = await 存一家(首, 行们, 在手, 密钥, 本轮放行.has(类键));
        // 一家一刷新、一家卡住不阻塞下一家：旧代码把 吃回包 写在 break 后面，界面停在加载时那份旧清单上，
        //   老板 2026-12-11 看到的「保存后再打开又没有了」就是这么来的。
        吃回包(回);
        if (回.状态 !== 'ok') {
          const 原话 = String(回.文案 || 回.原因 || '');
          if (原话.includes('【缺密钥】')) {
            // 拦下就是拦下：这一家一个字节都没写。要落盘就再点一次「保存」（本轮放行只记一轮）。
            放行集.add(类键);
            败.push(号 + '：' + 原话.replace('【缺密钥】', '').trim() + '\n　　→ 这一家一个字节都没写。补上密钥再保存；确实要留空就再点一次「保存」');
            continue;
          }
          败.push(号 + '：' + (回.文案 || '没回话')); continue;
        }
        成.push(号);
      }
      // ★三方计数的第三方：交完之后盘上到底剩几家几个，直接打出来（跟保存前那行一比就知道是不是被摘了）
      const 盘们 = (清单 && 清单.提供商) || [];
      console.log('【保存日志】交完重读：盘上 ' + 盘们.reduce((甲, 提) => 甲 + (提.models || []).length, 0) +
        ' 个模型／' + 盘们.length + ' 家：' + 盘们.map((提) => 提.id).join('、'));
      话类 = 败.length ? '错' : '好';
      话 = 败.length ? '已写入：' + (成.join('、') || '无') + '（已经在下面列表里了）；卡住：' + 败.join('；') + '——补好这一家再保存一次就行'
        : '已保存 ' + 成.length + ' 家：' + 成.join('、') + '。Pi 里按 /model 就能看到（不用重启）'
          + (提醒.length ? '　【提醒】' + 提醒.slice(0, 3).join('；') + (提醒.length > 3 ? '；另有 ' + (提醒.length - 3) + ' 条' : '') : '');
      if (!败.length) { 模型编辑 = 起新(); 端点 = null; 编话 = ''; 编话类 = ''; }
      画();
      // 拦下来了就把画面到那句上（它就摆在保存钮下面，不滚也看得见，滚过去更稳）
      const 底话 = 容器.querySelector('[data-底话]');
      if (底话) 底话.scrollIntoView({ block: 'center' });
      return;
    }
  }

  const 端挑 = () => [...端勾].sort((甲, 乙) => 甲 - 乙).map((序) => (端点 || [])[序]).filter(Boolean);

  // 址草稿 编辑区「API 地址」那一格里人敲进去、还没按 确定／添加 的现值。
  // 为什么非得单留这一份（老板 2026-12-17：本地同一个 GGUF 换一版框架、换个端口，添加不了）：
  // 那一格画的是 模型编辑.models[位].baseUrl，而每点一颗钮都走一次 画()——人把 8080 敲成 8082，
  // 接着点「获取可用模型」，重画当场把 8082 顶回 8080（jsdom 实测：点完钮那格里就是 8080）。
  // 于是探的是旧端口、端行() 造的新行带旧端口、判重也判在旧端口上，界面上的观感就是"端口改不动、模型加不上"。
  // ★这份只回画面，一个字都不写进 模型组表／模型编辑：敲一下就改行对象，正是老板 2026-12-13 定过的病灶
  //   （「API 地址」是界面上唯一的地址格，一敲端口下面那张表的旧记录当场改口）。切行、换家、重灌清单时作废。
  let 址草稿 = null;
  // 现址 读界面上那一格「API 地址」的**当下值**（含还没点 确定／添加 的击键）。
  // 为什么要专门写这一句（老板 2026-12-17：同一个 GGUF 换一版框架、换个端口，添加不了）：
  // 界面上地址只有一格，而它挂在模型行上（data-行="位:baseUrl"）；提供商级那份 模型编辑.baseUrl
  // 是点行时抄的，改了那一格它不跟着动。于是：
  //   · 「获取可用模型」拿旧端口去问 —— 人改到 8082，探回来的还是 8080 那份；
  //   · 端行() 造的新行 baseUrl 写旧端口 —— 加进去了也是同一家，保存时两家摊成一家；
  //   · 判重拿 模型编辑.baseUrl 算端点，也算在旧端口上。
  // 只有 收模型编辑() 读 DOM，所以「添加」那颗一直是对的（实测能加出 llama8082），
  // 「添加所选」这条路没读 DOM，就一直吃旧地址。这里把这三处统一收到一格现值上。
  const 现址 = () => {
    if (址草稿 !== null && String(址草稿).trim() !== '') return String(址草稿).trim();
    const 件 = 容器.querySelector('[data-模型编辑="baseUrl"]') || 容器.querySelector('[data-行$=":baseUrl"]');
    const 值 = 件 ? String(件.value || '').trim() : '';
    return 值 || String((模型编辑 && 模型编辑.baseUrl) || '').trim();
  };

  const 端行 = (任) => ({ id: 任.id, name: '', contextWindow: 任.contextWindow ? String(任.contextWindow) : '',
    maxTokens: 任.maxTokens ? String(任.maxTokens) : '', reasoning: false, image: !!任.image,
    // ★模型分组／提供商ID 不能缺：写表() 靠 端点键(模型分组, baseUrl) 认这一行属哪个端点，
    //   分上去就摘不掉（表里那行永远赖着）：实测删 8082 那一行，点下去一条也没少。
    //   提供商ID 拿 算号(分类, 现址) 自己算，不拄编辑区那一份：同一个模型 ID 挂两个端口时，
    //   拄过来的会是另一端的键，列表「提供商」那列就摆错了家。
    模型分组: String((模型编辑 && 模型编辑.分类) || '').trim(),
    提供商ID: 算号(String((模型编辑 && 模型编辑.分类) || '').trim(), 现址()),
    // 「获取可用模型」是唯一把一批模型的地址填成同一个的地方（老板 2026-12-12）：这一批本来就是
    // 从同一个端点拉回来的。手填的行不这么办，各留各的地址（同分类不同端口各算一家）。
    provName: String((模型编辑 && 模型编辑.name) || '').trim(), baseUrl: 现址(), // ★现址：这批模型就是从这一端探回来的，抄 模型编辑.baseUrl 会把旧端口写进去
    api: String((模型编辑 && 模型编辑.api) || '').trim(), apiKey: '', 清: false });

  // 添加所选 把窗里勾中的模型放进下面那张表：只在内存里加，点「保存」才写到 Pi／OpenCode 的模型列表。
  // 老板 2026-12-04 令：界面里只有「加进表」这一个动作——原来那两颗「覆盖整表／修改已有」撤掉了，
  // 因为下面就是可编辑的表，改已有模型直接在格里改；留着那两颗只会让人以为能绕开保存直接动盘。
  function 添加所选() {
    // 没填 Provider ID 就别加：内存里这一家是按 id 挂的，id 空则加进来的模型在列表里无处可摆（老板 2026-12-11 的截图就是这个）。
    const 家号 = 模型编辑 ? String(模型编辑.id || '').trim() : '';
    if (!家号) {
      编话 = '先在「id」那一格填上提供商 ID（这一家的名字），不然加进来的模型在下面那张表里没有归属，看不见也存不住。'; 编话类 = '错'; return 画();
    }
    const 挑 = 端挑();
    if (!挑.length) { 编话 = '一个都没勾。'; 编话类 = '错'; return 画(); }
    if (!模型编辑.models.some((行) => String(行.id || '').trim())) 模型编辑.models = []; // 表里只剩空行时先清掉，别留一行空白
    // ★除重一律走 行指纹（老板 2026-12-18 定：只有十一项全一样才算重复，模型 ID 相同不再是理由）。
    //   旧写法拿「分类＋地址＋模型 ID」当键：同一个 GGUF 在两版框架上 ID 相同，那一版靠地址勉强分开了；
    //   可只要有一项不同就该并存，拿 ID 判早晚误伤。新行先由 端行() 造出来（11 项齐）再算指纹，
    //   与已有行同一个口径。
    const 址 = 现址(); // 背后还要拿它定位刚加的那一行（挑模型 第三参）与摆端口
    const 有 = new Set(模型编辑.models.map(行指纹));
    let 新加 = 0, 重复 = 0, 首新 = '';
    for (const 任 of 挑) {
      const 试 = 端行(任);
      const 纹 = 行指纹(试);
      if (有.has(纹)) { 重复++; continue; }
      有.add(纹); 新加++; if (!首新) 首新 = 任.id;
      模型编辑.models.push(试);
    }
    记模型保存(); // 按家记下：跟 删模型／添加行 一样，漏了这句，切去改另一家时刚加进来的会没了
    端点 = null; 端窗 = false; 端勾 = new Set();
    if (新加) 挑模型(家号, 首新, 址); // 编辑区摆新加的第一个，逐个核对（址 必须带上：同 ID 挂两端时不带就摆成另一端口那行）
    编话类 = 新加 ? '好' : '错';
    编话 = 新加 ? '已全部列进下面那张表 ' + 新加 + ' 个（端口 ' + (端口自(址) || 址 || '?') + '）' +
      (重复 ? '，另有 ' + 重复 + ' 个在 ' + (端口自(址) || 址 || '这一端') + ' 这个端点下已经有了（没重复加）' : '') +
      '；编辑区摆的是第一个 ' + 首新 + '，点下面那张表哪一行就改哪一个。核对完点最底下「保存」才写进模型列表。'
      : '勾的这些在 ' + (端口自(址) || 址 || '这一端') + ' 下面已经有了，没重复加。'
        + '★同一个模型文件换一版框架再开一个端口，那是**另一个模型**（模型 ID 相同也算）：'
        + '先把上面「API 地址」改成那个端口，再点「获取可用模型」，勾上点添加。';
    return 画();
  }

  // 测 跑一次「测试连通」。在编辑区里点的（in编=true）就把结果写在编辑区里：
  // 人刚在那一堆框里改完地址，眼睛盯着那几行，结果飘到卡片顶上等于没说。
  async function 测(字段, in编) {
    const 说 = (文, 类) => { if (in编) { 编话 = 文; 编话类 = 类; } else { 话 = 文; 话类 = 类; } };
    说('正在试（本地模型正在换入时可能要等十几秒）…', ''); 画();
    let 回 = null;
    try { 回 = await 问(字段); } catch (错) { 说('没跑通：' + 错, '错'); return 画(); }
    if (回.提供商) { 清单 = 回; 模型组表.length = 0; 灌表(回); }
    说(回.文案 || (回.状态 === 'ok' ? '好了' : '没回话'), 回.状态 === 'ok' ? '好' : '错');
    画();
  }

  // 读序 是「读取」的令箭。切工具会连发两次读取（切走一次、切回一次），回包谁后到谁说了算；
  //   2026-12-13 界面实测就中招：Pi→OpenCode→Pi 往返一次，OpenCode 那家 local||qwen3.6 迟到了，
  //   照样灌进 Pi 的表，列表多出第三家，保存直接被「local 还没定分类」拦住——要是那家恰好有分类，
  //   就会把别的工具的模型写进 Pi 的配置。故回包只认「最后发起的那一次、且工具没变」。
  // 冻编辑 重拉清单（读()）期间为真：这时编辑区还挂着上一个工具／上一次装载的旧画面，而 画() 一进来
  //   就先 收模型编辑()（重绘前先把格子收回去），草稿又自带一行空行 → 一收就「有行」，于是 写表 抢在
  //   灌表 之前把别家那一行落进刚清空的表。2026-12-13 插痕抓到的顺序：读 → 收模型编辑 → 写表 local|qwen3.6
  //   → 灌表 —— 列表因此多出盘上没有的一家（#19 第二条路）。故重拉期间 收模型编辑() 一律空转；
  //   等 灌表 把表装好、编辑区按新表摆过之后再解冻。
  let 冻编辑 = false;
  let 读序 = 0;
  // 读() 重问一遂当前这家的清单：首次挂载、切工具、重摸配置根都走它。
  function 读() {
    清单 = null; 端点 = null; 话 = ''; 话类 = ''; 模型组表.length = 0; // 重拉清单（含切工具）就把内存里的改动丢掉，避免拿旧版本写盘
    // ★"丢掉内存里的改动"必须连编辑区一起丢，只清空表不算丢干净：摆进编辑区() 第一步是 收模型编辑()，
    //   它读的是**还没重画的旧 DOM**，于是上一个工具那一家（界面实测：OpenCode 的 local）被收进 模型编辑，
    //   紧跟着 挑模型() 的"换档前先记组"把它写回刚清空的表 → 列表多出盘上没有的一家（#19 第二条路）。
    //   复位成空白草稿后，收模型编辑() 收进来的是一家「一个模型 ID 都没有」的空壳，记模型保存 在那道
    //   「空表不配占住一家」的闸上就早退，压根走不到 写表 → 残留进不了表；保存按表遍历，也就更不可能写盘。
    模型编辑 = 起新(); 亮家 = ''; 亮行 = ''; 亮序 = null; // 用空白草稿复位（不能置 null：画编辑 认它有值，置 null 挂载即崩）
    冻编辑 = true; // 从这一刻起编辑区是旧画面，谁都不许拿它写表（解冻在 灌表＋摆进编辑区 之后）
    // ★原先这里还跟着 内存家.clear()，而 内存家 已在 #10 拆掉 —— 留着就是一句 ReferenceError：
    //   一「切工具」或「重拉清单」就当场崩。这种藏在行内注释后面的漏网，冒烟加了「切工具」那条锁才兜得住。
    const 令 = ++读序; const 当 = 工具; // 记下这次读取是为哪个工具发起的
    画();
    问({ 动作: '读取' }).then((回) => {
      if (令 !== 读序 || 工具 !== 当) return; // ★迟到的回包：人已切到别家/又重拉过，丢掉，一个字都不许灌进表
      清单 = 回.提供商 ? 回 : null;
      if (清单) 灌表(清单); // 读配置＝整理成表：新表的唯一入口
      if (!清单) 话 = 回.文案 || '服务端没回清单';
      // 打开面板就按当前那一档摆「默认模型」；摆不出来（没默认/不在这一类）就留着空白（老板 2026-12-11）。
      if (清单) 摆进编辑区(筛分类 === 手输新分类 ? '' : 筛分类);
      冻编辑 = false; // 表已装好、编辑区已按新表摆过 → 解冻
      画();
    }).catch((错) => { 冻编辑 = false; 话 = '问不到：' + 错; 话类 = '错'; 画(); });
  }

  window.挂载模型设置 = function (目标) {
    if (!目标) return;
    if (!document.getElementById('模样式')) {
      const 式 = document.createElement('style');
      式.id = '模样式';
      式.textContent = 样式;
      document.head.appendChild(式);
    }
    容器 = 目标; 模型编辑 = 起新(); 编话 = ''; 编话类 = '';
    读();
  };
})();
