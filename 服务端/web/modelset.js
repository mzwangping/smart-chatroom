/* 模型设置 —— 设置面板（⚙）里那张「模型」卡片（老板 2026-12-05 令：参考
 * <参考工程>\DeepSeek Harness 的自定义模型界面，做一个给 Pi 配模型的功能，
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
.m表头{display:flex;align-items:center;gap:8px;margin:10px 0 4px}
.m表头 button{margin-left:auto}
.m右{margin-left:auto}
/* 内存里改过、还没写盘的行，在列表里标出来 */
.m新{margin-left:6px;color:var(--warning);font-size:11px}
.m存底{display:flex;align-items:center;gap:10px;margin:12px 0 2px}
.m存底 button{margin-left:auto;font-weight:600;padding:6px 22px}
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
.m钮 button,.m动 button{padding:2px 8px;border-radius:7px;border:1px solid var(--borderMuted,#4a4f57);
  background:transparent;color:var(--text,#e8e8e8);cursor:pointer;font-size:12px}
.m钮 button:hover,.m动 button:hover{background:var(--卡片底,#282c34)}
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
.m编辑{border:1px dashed var(--borderMuted,#4a4f57);border-radius:10px;padding:8px 9px;display:flex;
  flex-direction:column;gap:7px}
/* 头一行现在放「分类」输入框：这行光写一句标题太浪费（老板 2026-12-04 令），
   「在动哪一家」缩到右边当小字就够了。 */
.m编头{display:flex;align-items:center;gap:8px;font-size:12px;color:var(--muted,#9aa0a6);
  border-bottom:1px solid var(--borderMuted,#4a4f57);padding-bottom:5px}
.m编头 input{flex:1 1 240px;font-size:13px;padding:3px 6px;background:var(--bg2,#222);
  color:var(--text,#e8e8e8);border:1px solid var(--border,#444);border-radius:4px}
.m谁{margin-left:auto;color:var(--muted,#9aa0a6);font-size:11px;white-space:nowrap}
.m行{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
.m格{display:flex;flex-direction:column;gap:2px;min-width:150px;flex:1 1 150px}
.m格 b{font-weight:400;color:var(--muted,#9aa0a6);font-size:12px}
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

  let 容器 = null, 清单 = null, 草稿 = null, 话 = '', 话类 = '', 端点 = null, 编话 = '', 编话类 = '';

  // ── 与后端唯一的一条线：POST 表单（老板规矩：URL 上永远只有 http://IP:端口 一条）──
  // 顶上组合框选的哪家（Pi / OpenCode / DeepSeek），选一家就重新读一遂那家。
  // 记在 localStorage：盯的就这几家，下次进来不用重选。
  let 工具 = 'Pi';
  try { 工具 = localStorage.getItem('模型工具') || 'Pi'; } catch (e) { /* 隐私模式里 localStorage 会抛，按默认走 */ }
  const 工具表 = ['Pi', 'OpenCode', 'DeepSeek'];
  const 文件名 = (路) => String(路 || '').split(/[\\/]/).pop() || '配置文件';

  // 端点选择窗：探到的模型列表＋勾了哪几个。勾的序号存这里，搜索过滤、窗关再开都不会丢。
  let 端窗 = false;
  let 端勾 = new Set();
  // 下面列表里选中了哪家哪个模型（上面那张参数表就是它）：拿它给两边都上高亮。
  let 亮家 = '';
  let 亮行 = '';
  // 当前在编辑的是第几行（按序号，不是按 ID）：同 ID 的两行也能分清楚。
  let 亮序 = null;
  // 密钥格里的占位掩码：设过密钥就摆 8 个星（一眼看出“这家有密码”），提交前一律当“不改”，经不把这串星写进配置。
  const 掩码 = '********';
  const 真密钥 = (值) => (值 === 掩码 ? '' : 值);
  // 内存家 各提供商「还没写盘的那一版模型行」：id → models 数组。
  // 先前内存里只有「当前正在编辑那一家」的副本，切去改别家就把这家的改动丢了（删掉的模型会复活）。
  const 内存家 = new Map();

  // 三颗落表按钮（添加所选／覆盖整表／修改已有）。老板 2026-12-04 令：这三颗要看得见。
  // 手里还没端点清单时置灰：它们全靠端点报的模型往表里落，没清单就是空转；
  // 与其装了让人以为坏了，不如摆着说清差什么。主表单与选择窗共用这份。
  const 灰 = 'disabled title="先点「获取可用模型」：这颗要拿端点报的模型往表里放，现在手里还没清单"';
  const 颗 = (号, 题, 说) => '<button type="button" data-="' + 号 + '" ' +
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
    if (回.提供商) 清单 = 回;
    if (回.文案) { 话 = 回.文案; 话类 = 回.状态 === 'ok' ? '好' : '错'; }
  }

  async function 动(字段, 保草稿) {
    话 = '正在提交…'; 话类 = ''; 画();
    let 回 = null;
    try { 回 = await 问(字段); } catch (错) { 话 = '没成：' + 错; 话类 = '错'; 画(); return; }
    吃回包(回);
    if (!保草稿) 草稿 = 起草(null); // 表常驻最上面，删完／设完默认不能把它抽掉，回到空白新增
    画();
  }

  // ── 提供商 → 编辑草稿 ────────────────────────────────────────────────────
  function 起草(提) {
    if (!提) {
      return { id: '', name: '', baseUrl: 'http://127.0.0.1:8080/v1', api: 'openai-completions', key: '', 清: false, 新建: true, 分类: '',
        models: [{ id: '', name: '', contextWindow: '', maxTokens: '', reasoning: false, image: false }] };
    }
    const 行s = (提.models || []).map((任) => ({
      id: 任.id || '', name: 任.name || '',
      contextWindow: 任.contextWindow ? String(任.contextWindow) : '',
      maxTokens: 任.maxTokens ? String(任.maxTokens) : '',
      reasoning: 任.reasoning === true,
      image: Array.isArray(任.input) && 任.input.indexOf('image') >= 0,
    }));
    return {
      id: 提.id || '', name: 提.name || '', baseUrl: 提.baseUrl || '', api: 提.api || 'openai-completions',
      key: '', 清: false, 新建: false, 密钥状态: 提.密钥状态 || '未配置', 有密钥: 提.有密钥 === true, 分类: 提.chatroomCategory || '',
      models: 行s.length ? 行s : [{ id: '', name: '', contextWindow: '', maxTokens: '', reasoning: false, image: false }],
    };
  }

  // 存一家 把内存里这一家写盘。提供商级字段用调用方给的快照：密钥留空＝不改，
  // 所以这一轮没碰过的那家不会被顺手改动（分类原样回传也是同一个道理）。
  async function 存一家(号, 字) {
    const 实 = (内存家.get(号) || []).filter((行) => String(行.id || '').trim());
    if (!实.length) return { 状态: '错', 文案: '一个模型都没有（配置文件里一家至少留一个），没写' };
    const 回 = await 问({
      动作: '存提供商', 提供商ID: 号, 名称: 字.名称, API地址: 字.API地址, API协议: 字.API协议,
      API密钥: 字.密钥, 模型JSON: 交模型JSON({ models: 实 }), 分类名: 字.分类,
    });
    if (回.状态 === 'ok') 内存家.delete(号);
    return 回;
  }

  function 交模型JSON(稿) {
    return JSON.stringify(稿.models.map((行) => ({
      id: String(行.id || '').trim(),
      name: String(行.name || '').trim(),
      contextWindow: String(行.contextWindow || '').trim(),
      maxTokens: String(行.maxTokens || '').trim(),
      reasoning: 行.reasoning ? '1' : '',
      input: 行.image ? 'image' : '',
    })));
  }

  // ── 画 ───────────────────────────────────────────────────────────────────
  // 滚顶 把设置面板的滚动区拉回顶上。表单提到列表上面了，可人是在下面那张提供商卡上点的「编辑」，
  // 不拉一下的话表单开到视口外面去了，看着就像“点了没反应”。
  const 滚顶 = () => {
    const 体 = 容器 && (容器.closest('.设置体') || document.getElementById('设置体'));
    if (体) 体.scrollTop = 0;
  };

  // 分类建议 把盘上已有的分类名喂给 datalist 当候选：重复分一组时不用重打（手输新名字照样认）。
  const 分类建议 = () => [...new Set(((清单 && 清单.提供商) || [])
    .map((提) => String(提.chatroomCategory || '').trim()).filter(Boolean))];

  function 画() {
    if (!容器) return;
    if (!清单) {
      // 清单还没回来也让表单先站着（老板 2026-12-04 令：这块常驻最上面，不用点就能填），
      // 先摆一张空表单加一句「正在问服务端」。重绘前先 收草稿，否则手快的人刚打的字会被重绘抹掉。
      收草稿();
      容器.innerHTML = '<div class="m卡"><div class="m话">' + 编(话 || '正在问服务端…') + '</div>' + 画编辑() + '</div>';
      接线();
      return;
    }
    let 出 = '<div class="m卡">';

    // 顶上就一颗组合框：选一家就去摸那家的配置根（老板 2026-12-04 令：原来那三行长字弄掉）。
    // 配置根还是留着——它是唯一能证明「摸对了地方」的东西，去掉就只能互相猜。
    出 += '<div class="m顶"><select data-="工具" class="m工具" title="选一家：切过去就重新读那家的配置">' +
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
  const 模型行HTML = (提, 任, 默) => {
    const 图 = 任.image === true || (Array.isArray(任.input) && 任.input.indexOf('image') >= 0);
    const 序 = String(任.id || '');
    return '<tr data-挑="' + 编(提.id) + '||' + 编(序) + '" title="点它就在上面改这个模型"' +
      (亮家 === 提.id && 亮行 === 序 ? ' class="中"' : '') + '><td style="text-align:center"><input type="radio" name="m选模" data-挑选="' +
      编(提.id) + '||' + 编(序) +
      '"' + (亮家 === 提.id && 亮行 === 序 ? ' checked' : '') + ' title="当前在编辑这个模型"></td><td>' +
      编(提.id) + 家标(提) +
      (提.id === 默 ? ' ★' : '') + '</td><td>' + 编(任.name || 序) + (任.内存 ? '<span class="m新">未保存</span>' : '') + '</td><td>' +
      编(任.contextWindow || '—') + '</td><td>' + 编(任.maxTokens || '—') + '</td><td>' +
      (任.reasoning ? '推理 ' : '') + (图 ? '图片' : '') + '</td>' +
      '<td class="m动"><button type="button" data-删="' + 编(提.id) + '||' + 编(序) +
      '" title="从内存表里去掉它；点最下面「保存」才真从配置文件删">删除</button></td></tr>';
  };

  // 删模型 列表行右边那颗：先把这一家整套载进内存表（不载就删会把同家其他模型一起抖掉），
  // 再从内存表里去掉这一行。不落盘——点最下面「保存」才真的从配置文件里删掉。
  function 删模型(号, 模) {
    收草稿();
    if (String((草稿 && 草稿.id) || '').trim() !== 号) {
      const 提 = ((清单 && 清单.提供商) || []).find((项) => 项.id === 号);
      if (!提) return;
      草稿 = 起草(提); // 不是正在编的那家才重新载：保存是整套写回，不载会把同家其他模型抖掉
    }
    const 原 = 草稿.models.length;
    const 剩 = 草稿.models.filter((行) => String(行.id).trim() !== String(模));
    const 掉 = 原 - 剩.length;
    // 这句赋值先前漏了：算出没被选中的行却没写回，结果点删除只是白点（老板看到的「模型全没了」就是这么来的）。
    草稿.models = 剩.length ? 剩 : [{ id: '', name: '', contextWindow: '', maxTokens: '', reasoning: false, image: false }];
    亮家 = 号; 亮行 = ''; 亮序 = null; 端点 = null; 端窗 = false; 端勾 = new Set(); 话 = ''; 话类 = '';
    编话类 = 掉 ? '好' : '错';
    编话 = 掉 ? '已从内存表里去掉 ' + 模 + '（这家在内存里还剩 ' + 剩.length + ' 个），点最下面「保存」才真的从配置文件里删掉。'
      : '内存表里没有 ' + 模 + '，没动它。';
    if (掉 && !剩.length) 编话 += '这是这家最后一个：配置文件里一家至少得留一个模型，就这么保存会被拦下。';
    记内存(); // 按家记下：不然切去改另一家，这里删掉的会复活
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
  // 记内存 把当前这一家的内存版本按家号存下来（删、添加、确定 之后都要调）。
  function 记内存() {
    if (!草稿) return;
    const 号 = String(草稿.id || '').trim();
    if (号) 内存家.set(号, (草稿.models || []).map((行) => Object.assign({}, 行)));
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

  const 内存行 = (行s, 盘行) => {
    const 盘 = new Map((盘行 || []).map((任) => [String(任.id || '').trim(), 任]));
    const 见过 = new Set();
    return (行s || []).filter((行) => String(行.id || '').trim()).map((行) => {
      const 名 = String(行.id || '').trim();
      const 原 = 盘.get(名);
      const 新 = !原 || 见过.has(名) || 有改动(行, 原);
      见过.add(名);
      return Object.assign({}, 行, { 内存: 新 });
    });
  };

  function 列表摆() {
    const 摆 = ((清单 && 清单.提供商) || []).map((提) => Object.assign({}, 提));
    for (const 提 of 摆) if (内存家.has(提.id)) 提.models = 内存行(内存家.get(提.id), 提.models);
    for (const [号, 行s] of 内存家) { // 盘上还没有的一家（新建的）也摆进来
      if (摆.some((提) => 提.id === 号)) continue;
      const 稿 = 草稿 && String(草稿.id || '').trim() === 号 ? 草稿 : {};
      摆.push({ id: 号, name: 稿.name || 号, chatroomCategory: 稿.分类 || '', models: 内存行(行s, []) });
    }
    return 摆;
  }

  function 模型列表() {
    if (!清单) return '';
    const 默 = (清单.默认 || {}).defaultProvider || '';
    const 组 = new Map();
    let 总 = 0;
    for (const 提 of 列表摆()) {
      const 类 = String(提.chatroomCategory || '').trim() || '未分类';
      const 摆 = 组.get(类) || [];
      for (const 任 of (提.models || [])) { 摆.push(模型行HTML(提, 任, 默)); 总++; }
      组.set(类, 摆);
    }
    const 头 = '<div class="m虚头">模型列表<span class="m无">（按分类摆；点一行，上面那张参数表就换成它）</span></div>';
    if (!总) return '<div class="m虚线">' + 头 + '<div class="m无">盘上还没有任何模型。上面填好一家点「保存」就有了。</div></div>';
    const 节 = [...组.keys()].sort((甲, 乙) => 甲.localeCompare(乙, 'zh')).map((类) =>
      '<div class="m节头">' + 编(类) + '<i>' + 组.get(类).length + ' 个</i></div>' +
      '<table class="m表">' + 表头 + 组.get(类).join('') + '</table>').join('');
    return '<div class="m虚线">' + 头 + 节 + '</div>';
  }

  // 挑模型 下半块点一行：上面整张参数表换成这一家——连它全部模型行一起载进来，
  // 保存是整套写回，只载被点那一行会把同家其他模型抖掉。
  function 挑模型(号, 模) {
    const 提 = ((清单 && 清单.提供商) || []).find((项) => 项.id === 号);
    if (提) 草稿 = 起草(提);
    // 盘上还没有的那一家（内存里新建的）也摆在下面列表里，不能点它没反应。
    // 但也只能认手上这份草稿：列表摆() 交出的那份只带 id／名称／分类，拿它重建草稿会把地址和协议弄丢。
    else if (!草稿 || String(草稿.id || '').trim() !== 号) return;
    端点 = null; 端窗 = false; 端勾 = new Set(); 编话类 = '好';
    编话 = '上面已经换成 ' + 号 + ' 的 ' + 模 + '（这家共 ' + 草稿.models.length + ' 个模型），改完点「保存」才落盘。';
    亮家 = 号; 亮行 = String(模 || '');
    const 位 = 草稿.models.findIndex((行) => String(行.id).trim() === String(模 || ''));
    亮序 = 位 >= 0 ? 位 : 0;
    话 = ''; 话类 = '';
    画();
    if (位 < 0) return;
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
    收草稿();
    if (!草稿) 草稿 = 起草(null);
    const 位 = 挑位();
    const 模 = 草稿.models[位];
    if (!模) { 编话 = '还没有可照抄的模型：先在「模型 ID」里填一个，再点添加。'; 编话类 = '错'; return 画(); }
    草稿.models.splice(位 + 1, 0, Object.assign({}, 模));
    亮行 = String(模.id || '').trim(); 亮序 = 位 + 1;
    编话类 = '好';
    编话 = '已按上面的参数往下面的模型列表里添了一个' + (模.id ? '（照 ' + 模.id + ' 抄的）' : '') +
      '，在列表里标着「未保存」——把模型 ID 改成新的，再点最下面「保存」才写进配置文件。';
    记内存();
    画();
    const 件 = 容器.querySelector('[data-行="' + (位 + 1) + ':id"]');
    if (件) { 件.focus(); 件.select(); } // 光标落在新行的模型 ID 上：添新模型就这一步要改
  }

  function 画编辑() {
    const 稿 = 草稿;
    const 项 = (键, 提示文, 宽) => '<span class="m格" style="flex:1 1 ' + (宽 || 150) + 'px"><b>' + 键 + '</b>' +
      '<input type="text" data-稿="' + 键 + '" value="' + 编(稿[键]) + '" placeholder="' + 编(提示文) + '"></span>';
    let 出 = '<div class="m编辑"><div class="m编头"><b>分类</b>' +
      // 分类挪到头一行（老板 2026-12-04 令：这个位置放分类编辑框）——头一行原来只写一句标题，
      // 白占一行；下面那格跟着删掉，同一件事不摆两处。datalist 候选照旧。
      '<input type="text" data-稿="分类" value="' + 编(稿.分类) + '" list="m类建议" autocomplete="off" ' +
      'placeholder="Strata／Agnes／DeepSeek／本地……留空＝不分组">' +
      '<datalist id="m类建议">' + 分类建议().map((类) => '<option value="' + 编(类) + '"></option>').join('') + '</datalist>' +
      '<span class="m谁">' + (稿.新建 ? '＋ 新增一家' : '编辑 ' + 编(稿.id) + '（保存了才落盘）') + '</span>' +
      '</div><div class="m行">' +
      项('id', 'local8080（小写字母开头）', 150) + 项('name', '显示名称（界面上叫它什么）', 170) +
      '</div>' +
      '<div class="m行">' + 项('baseUrl', 'http://127.0.0.1:8080/v1', 320) +
      '<span class="m格" style="flex:1 1 260px"><b>API 协议</b><select data-稿="api">' +
      协议表.map((协) => '<option value="' + 协[0] + '"' + (稿.api === 协[0] ? ' selected' : '') + '>' +
        编(协[1]) + '</option>').join('') + '</select></span></div>' +
      '<div class="m行">' +
      '<span class="m格" style="flex:1 1 320px"><b>API 密钥' +
      (稿.新建 ? '（这家还没存过）' : '（现在：' + 编(稿.密钥状态) + '）') +
      '【只能 ASCII；8 个星＝保持不动，写新值就替换】</b>' +
      '<input type="text" data-稿="key" autocomplete="off" spellcheck="false" value="' +
      (稿.有密钥 ? 掩码 : '') + '" placeholder="' +
      (稿.新建 ? '还没设过——本地 llama.cpp／Ollama 也要填个 ASCII 占位（如 local），不填 Pi 不列这家'
        : '清空＝保持不动；要清掉勾右边那颗') + '"></span>' +
      '<span class="m格" style="flex:0 0 auto"><b>&nbsp;</b><label><input type="checkbox" data-稿="清"' +
      (稿.清 ? ' checked' : '') + '> 清掉已存的密钥</label></span></div>';

    // 上面这张表只摆**当前选中的那一个模型**：每个模型自成一套参数（提供商＋它自己的容量能力），
    // 下面列表选中哪个，就把那一套投到这里（老板 2026-12-04 把结构讲清了）。
    // 原来这里是多行表＋「＋ 加一行」＋单选框，跟下面列表重复，全撤了；要新增模型用右边那颗「添加」。
    const 位 = 挑位();
    const 当 = 稿.models[位] || { id: '', name: '', contextWindow: '', maxTokens: '', reasoning: false, image: false };
    const 格 = (键, 提示文) => '<input type="text" data-行="' + 位 + ':' + 键 + '" value="' +
      编(当[键]) + '" placeholder="' + 编(提示文) + '">';
    出 += '<div class="m表头"><b>模型</b><span class="m无">当前编辑：' + 编(当.id || '（还没填 ID）') + '</span>' +
      '<button type="button" data-="存行" data-序="' + 位 +
      '" title="把改好的值确认进内存里这个模型；真正写盘是最下面那颗「保存」">确定</button></div>' +
      '<table class="m表"><tr><th>模型 ID</th><th>显示名</th><th class="m窄">上下文窗口</th><th class="m窄">最大输出</th>' +
      '<th>推理</th><th>图片</th></tr><tr><td>' + 格('id', '必填') + '</td><td>' + 格('name', '留空用 ID') + '</td>' +
      '<td>' + 格('contextWindow', '268288 / 256K') + '</td><td>' + 格('maxTokens', '8192') + '</td>' +
      '<td style="text-align:center"><input type="checkbox" data-行勾="' + 位 + ':reasoning"' +
      (当.reasoning ? ' checked' : '') + '></td>' +
      '<td style="text-align:center"><input type="checkbox" data-行勾="' + 位 + ':image"' +
      (当.image ? ' checked' : '') + '></td></tr></table>';
    出 += '</table><div class="m行"><span class="m动">' +
      '<button type="button" data-="获取">获取可用模型</button>' +
      '<button type="button" data-="测编">测试连通</button>' +
      '<button type="button" data-="清空" title="擦干净重填（这张表单常驻在这儿，不会关掉）">清空</button></span>' +
      '<button type="button" data-="添加行" class="m右" title="照当前选中的那一行添一个新模型：参数全拿过来，只改个模型 ID 就能用（只进内存）">添加</button></div>';
    // 「保存」不在这里：它搬到最后面（模型列表下面），意思是「上面全部核对无误，整体写进配置文件」。
    // 「添加所选」也撤了：它只在勾选时有意义，弹窗底部那颗就是唯一入口，摆这里白白占位。

    if (编话) 出 += '<div class="m话 ' + 编话类 + '">' + 编(编话) + '</div>';
    if (端点) {
      // 勾选区搬进选择窗了（老板 2026-12-04 给的参考图：获取→弹窗勾→往表里落），
      // 表单这里只留一句实况加一颗重开的钮：窗关掉后不用重新探测也能再开。
      出 += '<div class="m行"><span class="m无">端点报了 ' + 端点.length + ' 个模型，已勾 ' + 端勾.size + ' 个。</span>' +
        '<span class="m提"><button type="button" data-="开窗">开选择窗</button></span></div>';
    }
    出 += 模型列表();
    出 += '<div class="m存底"><span class="m无">上面这一整套（提供商＋表里全部模型）核对无误，再点这颗——只有这一步才真的写进配置文件</span>' +
      '<button type="button" data-="保存" title="写盘前服务端会先备份原文件">保存</button></div>';
    return 出 + '</div>';
  }

  // 窗 端点模型选择窗（照参考图：顶部搜索＋取消全选，中间勾选列表，底部三颗落表）。
  // 搜索框只改行的显隐、不重画：重画会丢滚动位置与输入焦点，勾到一半很难受。
  function 窗() {
    const 行s = 端点.map((任, 序) => '<div class="m勾行" data-端行="' + 序 + '"><label><input type="checkbox" data-端="' + 序 + '"' +
      (端勾.has(序) ? ' checked' : '') + '> ' + 编(任.id) + '</label><span class="m无">上下文 ' + 编(任.contextWindow || '?') +
      '　输出 ' + 编(任.maxTokens || '?') + (任.image ? '　图片' : '') + '</span></div>').join('');
    return '<div class="m遮"><div class="m窗"><div class="m窗头"><b>选择模型</b>' +
      '<button type="button" data-="关窗" class="m叉" title="关掉这个窗（已勾的留着）">×</button></div>' +
      '<div class="m话 好">端点报来 ' + 端点.length + ' 个：勾上再点「添加所选」，它们就进到<b>下面那张模型列表</b>——<b>只改内存，点最底下「保存」才写进 Pi 的模型列表</b>。<br>' +
      '要改哪个：加完之后在下面的列表里点它那一行（或那行前面的单选框），上面就摆出它的参数，改完点「确定」。</div>' +
      '<div class="m行"><input type="search" data-搜="1" placeholder="搜索模型" autocomplete="off" style="flex:1 1 220px">' +
      '<button type="button" data-="全">' + (端勾.size === 端点.length ? '取消全选' : '全部勾上') + '</button></div>' +
      '<div class="m窗体">' + 行s + '</div>' +
      '<div class="m行"><span class="m无" data-数="1">已勾 ' + 端勾.size + ' / ' + 端点.length + '</span>' +
      '<span class="m动" style="margin-left:auto"><button type="button" data-="关窗">取消</button>' +
      颗('端加', '添加所选', '只把勾上的、表里还没有的放进表里（已有同 ID 的不动）') +
      '</span></div></div></div>';
  }

  // ── 事件：整块 innerHTML 重建，所以每次重画都重新挂一遍 ──────────────────
  // 接线挑选 下面那张表每一行的选中与删除。单独拎出来：接线() 已经够长了。
  function 接线挑选() {
    容器.querySelectorAll('[data-挑选]').forEach(钮 => {
      钮.onchange = () => {
        const 劈 = String(钮.dataset['挑选']).split('||');
        挑模型(劈[0], 劈[1] || ''); // 单选框选中的就是「当前在编辑的那个模型」
      };
    });
    容器.querySelectorAll('[data-挑]').forEach((行) => {
      行.onclick = (事) => {
        if (事.target && 事.target.closest && 事.target.closest('[data-删],[data-挑选]')) return; // 删钮、单选框自己管，别顺带触发两遍
        const 劈 = String(行.dataset['挑']).split('||');
        挑模型(劈[0], 劈[1] || '');
      };
    });
    容器.querySelectorAll('[data-删]').forEach(钮 => {
      钮.onclick = () => {
        const 劈 = String(钮.dataset['删']).split('||');
        删模型(劈[0], 劈[1] || '');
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
    容器.querySelectorAll('[data-="工具"]').forEach((框) => {
      框.onchange = () => {
        工具 = 框.value || 'Pi';
        try { localStorage.setItem('模型工具', 工具); } catch (e) { /* 存不上也不影响这一轮 */ }
        草稿 = 起草(null); // 上一家的草稿带到下一家只会误导（号、协议、模型表全不是一回事）
        读();
      };
    });
    容器.querySelectorAll('[data-]').forEach((钮) => {
      钮.onclick = () => 点(钮.dataset[''], 钮);
    });
    容器.querySelectorAll('[data-稿]').forEach((件) => {
      const 键 = 件.dataset['稿'];
      const 存 = () => { if (草稿) 草稿[键] = 件.type === 'checkbox' ? 件.checked : 件.value; };
      件.dataset['初'] = 键 === 'id' ? 件.value : ''; // 重画时记下“这一轮编辑前”的号：oninput 会把新号先存进草稿，到 change 就取不到旧号了
      件.oninput = 存;   // 打字途中只存值、不重画：重画会抢焦点，字打到一半手就丢了
      件.onchange = () => {
        存();
        if (键 === 'id') {
          收换号(String(件.dataset['初'] || '').trim());
          件.dataset['初'] = String((草稿 && 草稿.id) || '').trim();
          画(); // id 一离开焦点就重画：下面那块跟着换成这一家的模型（换号还兼着清空模型表）
        }
      };
    });
    容器.querySelectorAll('[data-行]').forEach((件) => {
      const [序, 键] = 件.dataset['行'].split(':');
      件.onchange = 件.oninput = () => { if (草稿 && 草稿.models[序]) 草稿.models[序][键] = 件.value; };
    });
    容器.querySelectorAll('[data-行勾]').forEach((件) => {
      const [序, 键] = 件.dataset['行勾'].split(':');
      件.onchange = () => { if (草稿 && 草稿.models[序]) 草稿.models[序][键] = 件.checked; };
    });
  }

  // 已在盘 这个提供商号盘上已经有了吗（盘上有的号是“改这家人”，没有的才是“开另一家人”）。
  const 已在盘 = (号) => ((清单 && 清单.提供商) || []).some((提) => 提.id === 号);
  const 空模型行 = () => ({ id: '', name: '', contextWindow: '', maxTokens: '', reasoning: false, image: false });

  function 收草稿() { // 输入框的值已在 onchange 里回到 草稿，这里只补没触发过 change 的最后一次击键
    const 号件 = 容器.querySelector('[data-稿="id"]');
    const 号前 = 号件 ? String(号件.dataset['初'] || '').trim() : '';
    容器.querySelectorAll('[data-稿],[data-行]').forEach((件) => {
      if (!草稿) return;
      const 稿键 = 件.dataset['稿'];
      if (稿键) {
        草稿[稿键] = 件.type === 'checkbox' ? 件.checked : 件.value;
        if (稿键 === 'key') 草稿.key = 真密钥(草稿.key); // 格里那 8 个星是占位，不是人打的密钥
        return;
      }
      const [序, 键] = 件.dataset['行'].split(':');
      if (!草稿.models[序]) 草稿.models[序] = 空模型行();
      草稿.models[序][键] = 件.value;
    });
    if (!草稿) return;
    收换号(号前);
    if (号件) 号件.dataset['初'] = String(草稿.id || '').trim();
  }

  // 收换号 提供商号换了＝开另一家人，上一家的模型清单不能跟着过来。
  // 老板 2026-12-04 撞到的：点 local8080 那行载入整家、再把号改成 本地8079，那份模型清单还赖在草稿里；
  // 而上面只摆当前编辑的一个模型，人看不见剩下的，于是点「添加所选」就成了“把不该加的也加进来了”。
  function 收换号(号前) {
    const 新号 = String(草稿.id || '').trim();
    if (!号前 || !新号 || 号前 === 新号 || 已在盘(新号) || 内存家.has(新号)) return;
    草稿.models = [空模型行()];
    if (String(草稿.name || '').trim() === 号前) 草稿.name = 新号; // 显示名还挂着旧号就跟上，不然列表里两家看着同名
    亮序 = 0; 亮行 = '';
    编话类 = '好';
    编话 = '提供商号换成了 ' + 新号 + '：这是新的一家人，模型表已清空（旧那家的模型不属于它）。' +
      '要模型就点「获取可用模型」勾，或在表里手填。';
  }

  async function 点(事, 钮) {
    const 号 = 钮.dataset['号'] || '', 模 = 钮.dataset['模'] || '';
    if (事 === '工具') return; // 组合框走 onchange，不当按钮使
    if (事 === '开窗') { 端窗 = true; return 画(); }
    if (事 === '关窗') { 端窗 = false; return 画(); }
    if (事 === '全') {
      端勾 = 端勾.size === 端点.length ? new Set() : new Set([...端点.keys()]);
      return 画();
    }
    // OpenCode / DeepSeek 的写动作在界面就挡掉：后端也会拒，但按钮按得动、盘上没动是最坑人的
    // 那种，先给一句能读懂的原因。
    if (清单 && 清单.可写 === false && ['保存', '删', '默认', '默认模'].indexOf(事) >= 0) {
      话 = (清单.工具显示 || '这家') + ' 的写入还没接，现在只能看列表、测连通；要改配置请切回 Pi。';
      话类 = '错';
      return 画();
    }
    if (事 === '重摸') return 动({ 动作: '重摸' });
    if (事 === '编') {
      const 提 = (清单.提供商 || []).find((项) => 项.id === 号);
      草稿 = 起草(提); 端点 = null; 编话 = ''; 编话类 = ''; 话 = ''; 画(); return 滚顶();
    }
    if (事 === '清空') { 草稿 = 起草(null); 端点 = null; 端窗 = false; 端勾 = new Set(); 编话 = ''; 编话类 = ''; 亮家 = ''; 亮行 = ''; 亮序 = null; return 画(); }
    if (事 === '添加行') return 添加行();
    if (事 === '存行') {
      // 行尾这颗「确定」只往内存表里确认这一行（老板 2026-12-04 强调：不是最终保存）——
      // 叫「确定」而不叫「存」，就是为了不跟最下面那颗「保存」撞意思。
      // 真正写盘只有最下面那颗，那里才动配置文件。
      收草稿();
      const 序 = Number(钮.dataset['序']);
      const 号 = String((草稿.models[序] || {}).id || '').trim();
      亮家 = String(草稿.id || '').trim(); 亮行 = 号; 亮序 = 序;
      编话类 = 号 ? '好' : '错';
      编话 = 号 ? '第 ' + (序 + 1) + ' 行（' + 号 + '）已经记在内存表里了（这颗只到内存）——上面全部核对好，再点最下面那颗「保存」才真的写进配置文件。'
        : '这一行还没填模型 ID，先填上再点这颗。';
      记内存();
      return 画();
    }
    if (事 === '删') { // 两步确认：第一下只把钮换成「确认删」，不弹阻塞对话框（prompt/confirm 会卡死整个页面）
      if (钮.textContent !== '确认删除？') {
        钮.textContent = '确认删除？';
        钮.onclick = () => 动({ 动作: '删提供商', 提供商ID: 号 });
        return;
      }
      return;
    }
    if (事 === '默认') return 动({ 动作: '设默认', 提供商ID: 号, 模型ID: 默认模型(号) });
    if (事 === '默认模') return 动({ 动作: '设默认', 提供商ID: 号, 模型ID: 模 });
    if (事 === '测试' || 事 === '测试模') return 测({ 动作: '测试', 提供商ID: 号, 模型ID: 模 }, false);
    if (事 === '测编') {
      收草稿();
      // 模型那一格故意空着：表里第一条未必是端点此刻在服的（llama.cpp 只挂一份 GGUF），
      // 让服务端去挑；地址/协议照表单现填的，新建的那条盘上没有就探端点。
      return 测({ 动作: '测试', 提供商ID: 草稿.新建 ? '' : 草稿.id,
        API地址: 草稿.baseUrl, API协议: 草稿.api, API密钥: 真密钥(草稿.key),
        兜底模型ID: (草稿.models[0] || {}).id }, true);
    }
    if (事 === '获取') {
      收草稿();
      端点 = null; 编话 = '正在问端点…'; 编话类 = ''; 画();
      let 回 = null;
      try {
        回 = await 问({ 动作: '探测', API地址: 草稿.baseUrl, API协议: 草稿.api, API密钥: 真密钥(草稿.key), 提供商ID: 草稿.新建 ? '' : 草稿.id });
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
      // 保存 = 把内存里**改过的每一家**都写盘（一家一次 存提供商）。先前只写当前那一家，
      // 在两家都改过时点保存会悄悄漏掉另一家——正是老板最恨的「按钮按得动、盘上没动」。
      收草稿(); 记内存();
      if (!String(草稿.id).trim()) { 话 = 'Provider ID 不能空着，例如 local8080'; 话类 = '错'; return 画(); }
      if (!(草稿.models || []).some((行) => String(行.id).trim())) {
        话 = '至少填一个模型 ID（或点「获取可用模型」勾几个）'; 话类 = '错'; return 画();
      }
      const 字段 = new Map(); // 先快照提供商级字段：中途 吃回包 会换 清单，别让它影响到后面几家
      for (const 号 of 内存家.keys()) {
        const 当 = String(草稿.id || '').trim() === 号 ? 草稿 : null;
        const 盘 = ((清单 && 清单.提供商) || []).find((项) => 项.id === 号) || {};
        字段.set(号, {
          名称: ((当 || 盘).name || 号), API地址: ((当 || 盘).baseUrl || 盘.baseUrl || ''),
          API协议: ((当 || 盘).api || 'openai-completions'), 密钥: 当 ? (当.清 ? '-' : 真密钥(当.key)) : '',
          分类: 当 ? (当.分类 || '') : (盘.chatroomCategory || ''),
        });
      }
      const 成 = [], 败 = [];
      for (const 号 of [...内存家.keys()]) {
        const 回 = await 存一家(号, 字段.get(号));
        if (回.状态 !== 'ok') { 败.push(号 + '：' + (回.文案 || '没回话')); break; }
        吃回包(回); 成.push(号);
      }
      话类 = 败.length ? '错' : '好';
      话 = 败.length ? '已写入：' + (成.join('、') || '无') + '；卡住：' + 败.join('；')
        : '已保存 ' + 成.length + ' 家：' + 成.join('、') + '。Pi 里按 /model 就能看到（不用重启）';
      if (!败.length) { 草稿 = 起草(null); 端点 = null; 编话 = ''; 编话类 = ''; }
      return 画();
    }
  }

  const 端挑 = () => [...端勾].sort((甲, 乙) => 甲 - 乙).map((序) => (端点 || [])[序]).filter(Boolean);

  const 端行 = (任) => ({ id: 任.id, name: '', contextWindow: 任.contextWindow ? String(任.contextWindow) : '',
    maxTokens: 任.maxTokens ? String(任.maxTokens) : '', reasoning: false, image: !!任.image });

  // 添加所选 把窗里勾中的模型放进下面那张表：只在内存里加，点「保存」才写到 Pi／OpenCode 的模型列表。
  // 老板 2026-12-04 令：界面里只有「加进表」这一个动作——原来那两颗「覆盖整表／修改已有」撤掉了，
  // 因为下面就是可编辑的表，改已有模型直接在格里改；留着那两颗只会让人以为能绕开保存直接动盘。
  function 添加所选() {
    收草稿();
    const 挑 = 端挑();
    if (!挑.length) { 编话 = '一个都没勾。'; 编话类 = '错'; return 画(); }
    if (!草稿.models.some((行) => String(行.id || '').trim())) 草稿.models = []; // 表里只剩空行时先清掉，别留一行空白
    const 有 = new Set(草稿.models.map((行) => String(行.id || '').trim()));
    let 新加 = 0, 重复 = 0;
    for (const 任 of 挑) {
      if (有.has(任.id)) { 重复++; continue; }
      有.add(任.id); 新加++;
      草稿.models.push(端行(任));
    }
    记内存(); // 按家记下：跟 删模型／添加行 一样，漏了这句，切去改另一家时刚加进来的会没了
    端点 = null; 端窗 = false; 端勾 = new Set();
    编话类 = 新加 ? '好' : '错';
    编话 = 新加 ? '已加进下面那张表 ' + 新加 + ' 个' + (重复 ? '，另有 ' + 重复 + ' 个本来就在表里（没重复加）' : '') +
      '。要改就在下面点它那一行；核对完点最底下「保存」才写进模型列表。'
      : '勾的这些表里已经有了，没重复加。';
    return 画();
  }

  function 默认模型(号) {
    const 提 = (清单.提供商 || []).find((项) => 项.id === 号);
    const 模s = (提 && 提.models) || [];
    return 模s.length ? (模s[0].id || '') : '';
  }

  // 测 跑一次「测试连通」。在编辑区里点的（in编=true）就把结果写在编辑区里：
  // 人刚在那一堆框里改完地址，眼睛盯着那几行，结果飘到卡片顶上等于没说。
  async function 测(字段, in编) {
    const 说 = (文, 类) => { if (in编) { 编话 = 文; 编话类 = 类; } else { 话 = 文; 话类 = 类; } };
    说('正在试（本地模型正在换入时可能要等十几秒）…', ''); 画();
    let 回 = null;
    try { 回 = await 问(字段); } catch (错) { 说('没跑通：' + 错, '错'); return 画(); }
    if (回.提供商) 清单 = 回;
    说(回.文案 || (回.状态 === 'ok' ? '好了' : '没回话'), 回.状态 === 'ok' ? '好' : '错');
    画();
  }

  // 读() 重问一遂当前这家的清单：首次挂载、切工具、重摸配置根都走它。
  function 读() {
    清单 = null; 端点 = null; 话 = ''; 话类 = ''; 内存家.clear(); // 重拉清单（含切工具）就把内存里的改动丢掉，避免拿旧版本写盘
    画();
    问({ 动作: '读取' }).then((回) => {
      清单 = 回.提供商 ? 回 : null;
      if (!清单) 话 = 回.文案 || '服务端没回清单';
      画();
    }).catch((错) => { 话 = '问不到：' + 错; 话类 = '错'; 画(); });
  }

  window.挂载模型设置 = function (目标) {
    if (!目标) return;
    if (!document.getElementById('模样式')) {
      const 式 = document.createElement('style');
      式.id = '模样式';
      式.textContent = 样式;
      document.head.appendChild(式);
    }
    容器 = 目标; 草稿 = 起草(null); 编话 = ''; 编话类 = '';
    读();
  };
})();
