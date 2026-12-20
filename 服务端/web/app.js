// 薄壳前端 —— 配合从旧项目移植过来的 index.html / app.css。
//
// 刻意保持薄：旧 app.js 173 KB 依赖旧后端 25 类 /api/v1/* 接口，那套东西一件都还没实现，
// 搬过来只会得到一个满屏按钮、点了全静的页面。这里只做三件真能做的事：
//   1. 问服务端「我是谁」，据此在 登录视图 / 主视图 之间切换；
//   2. 左右两栏开合（与 app.css 的 body.收左 / body.收右 对应，记忆存 sessionStorage）；
//   3. 还没接线的按钮，点下去在状态条上实话实说——假装有反应的按钮比没按钮更坏。
'use strict';

const 取 = (id) => document.getElementById(id);

// 未接线的按钮集中登记：点了不装成功，只说清还差什么。
const 未接线 = {
  新建会话: '新建会话（已接线：起一个 Pi 进程）',
  刷新会话: '刷新（已接线：主题 + 拉起中）',
  加钮: '发言功能菜单（已由 summary.js 接线：撤回发言 / 我的发言 / 我的总结 / 待办事务 / 附件。点了没菜单就是那个脚本没加载）',
  发送: '发送发言（要等发言入库 + 主题 ID 游标合流，M0 第 7 步）',
  清队: '清空排队（v1 未开放）',
  回底: '回到底部（要等时间线有内容）',
  搜会话: '按会话名称搜：写了字按回车生效，清空再回车＝撤掉这一格',
};

// 页面脚本一报错就摆到状态条上。浏览器内核不认某个写法时，界面只会「少半块」却不吭声，
// 只能互相猜是不是缓存没刷新；这行把猜变成读一行原文。只报第一次，免得每次重绘刷不停。
let 报过 = false;
window.addEventListener('error', (事) => {
  if (报过) return;
  报过 = true;
  try {
    提示('页面脚本报错：' + (事.message || '未知') + '（' +
      String(事.filename || '').split('/').pop() + ':' + 事.lineno + '，按 F12 看详情）');
  } catch (忽略) { /* 状态栏还没长出来（错发生在加载早期），就不报 */ }
});

function 提示(文字) {
  const 条 = 取('状态条');
  if (!条) return;
  条.hidden = false;
  条.textContent = 文字;
}

// 亮灯 改顶栏那颗灯的外观。只有 连接() 拿真回包叫它——灯说的是事实，不是一个不会活的初值。
// ★文字恒为「服务器」（老板 2026-12-03 定）：圆圈颜色已经说了通断，文字再跟着状态变就是把同一件事说两遍；
//   而且换字会让那颗钮在 3～6 字之间跳宽，顶栏跟着抖。具体原因（未登录／连不上）挪进 title，悬停看。
function 亮灯(色, 状态) {
  const 灯 = 取('状态');
  if (!灯) return;
  灯.className = '状态 ' + 色;
  取('状态文字').textContent = '服务器';
  灯.title = 状态 + '：点一下立刻重连一次（默认每 5 秒自动连）';
}

// ---- 顶栏那颗灯：自动连接；点一下＝再连一次 ----
// ★为什么要有这颗钮（老板 2026-12-02）：服务端进程停了，灯还挂着绿「已连接」，
//   跟屏幕下面一水儿的 Failed to fetch 自相矛盾——那盏灯只在开页时定过一次，是个不会活的初值。
// 就两条，没别的状态：
//   ① 自动：每 5 秒 连接() 一次（页面在后台不跑）——服务端停了灯自己转红，回来自己转绿；
//   ② 手动：点这颗钮＝ 连接() 立刻跑一遍，不等下一拍。
let 链路拍 = null;

// 问一次服务 一次真问话（不碰灯也不碰刷新）。★必须带 cache:'no-store'：
// 拿默认值时浏览器会把旧应答（含 304 再验证）喂给 fetch，断掉的服务器照样“请求成功”，
// 灯就永远纠正不过来（老板 2026-12-02 那一屏：上面绿「已连接」、下面一水儿 Failed to fetch）。
async function 问一次服务() {
  const 响 = await fetch('/我', { method: 'POST', credentials: 'same-origin', cache: 'no-store', body: '' });
  if (!响.ok) throw new Error('HTTP ' + 响.status);
  return await 响.json();
}

// 连接() 一次真问话，把灯刷成事实：通→绿，不通→红。后台那一拍、人点这颗钮，叫的都是它。
// 通了才顺手把左栏与时间线重拉一遍（不通时白拉只会多堆几条 Failed to fetch）；
// 登录态从“没登录”变回来（服务端重启过）时把主视图换回去。
// 上一拍不通 链路探到过一次失败；只有"断 → 通"这个跃变才值得把两栏整屏重拉一遍。
let 上一拍不通 = true; // ★初值 true：首拍必须拉一次，否则开页面是空的

async function 连接(手动) {
  const 钮 = 取('状态');
  if (钮) 钮.title = '正在连 ' + location.origin + '…'; // 问话要几百毫秒，鼠标停上去得知道它在动
  let 身 = null;
  try { 身 = await 问一次服务(); } catch (错) { 身 = null; }
  const 登了 = !!(身 && 身.已登录);
  if (!身) {
    上一拍不通 = true; // 记着"这拍是断的"：下一拍恢复时那一声 刷新全部 才该跑
    亮灯('红', '连不上服务端');
    // 只有人亲自点那一下才报一句：后台那一拍每 5 秒一次，刷屏比不说更坑
    if (手动) 提示('连不上 ' + location.origin + '：先确认服务端进程起来了，再点这颗灯。');
    return false;
  }
  // ★只在「断了又通」这一拍、或人亲自点那颗灯时才重拉两栏。
  //   原先这里无条件 刷新全部()：每 5 秒一拍就把中间栏整屏重建一次
  //   （重开实时会话 → 台.replaceChildren() + 见过集清空 + 推流重挂），
  //   所以老板看到「内容不动也闪」——它跟内容无关，是这个定时器在整屏推倒重来。
  //   正常在线时各栏有自己的轮询（左栏 5 秒、中间栏 1.2 秒），根本不需要这里再拉一遍。
  if (手动 || 上一拍不通) 刷新全部();
  上一拍不通 = false;
  // 原来这里给 title 写「已连上 …」：现在 亮灯 统一把状态写进 title（见上），再写一遍就是两处真相
  if (!登了) {
    亮灯('灰', '未登录');
    显示登录('登录态已失效（服务端重启过），请重新登录。');
    return true;
  }
  亮灯('绿', '已连接 ' + location.origin);
  if (取('主视图').hidden) 显示主视图(身);
  return true;
}

function 装链路钮() {
  const 灯 = 取('状态');
  if (!灯) return;
  // 就一个动作：立刻重连一次（不等后台那一拍那 5 秒）。自动连照旧在背地跑。
  灯.onclick = () => 连接(true);
}

// 取JSON 除入口页以外的所有服务端交互：POST + 表单编码，URL 上不带任何参数
// （老板规矩：URL 只出现在 http://IP:端口 这一处，其余一律表单提交）。
// ★cache:'no-store' 是这条链能不能说真话的要点（老板 2026-12-02 那一屏）：
//   拿默认值时浏览器会拿缓存/再验证的旧应答喂给 fetch，服务端都停了还“请求成功”，
//   于是上面绿灯挂着「已连接」、下面一水儿 Failed to fetch，两边自相矛盾。
//   这些都是问状态的读口，要的就是“现在怎样”，拿不得缓存。
async function 取JSON(路径, 字段) {
  const 体 = Object.keys(字段 || {})
    .map((名) => encodeURIComponent(名) + '=' + encodeURIComponent(字段[名]))
    .join('&');
  const 响 = await fetch(路径, {
    method: 'POST', credentials: 'same-origin', cache: 'no-store',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: 体,
  });
  if (!响.ok) throw new Error('HTTP ' + 响.status);
  return 响.json();
}

// 弹输入框 收一行文本，左栏「重命名」用（老板 2026-11-23 定：点重命名要弹对话框）。
// 样式 .弹框 / .弹题 / .弹按钮 / .改名输入 早就在 app.css 里了，只是 JS 一直没接上，在那儿当死样式。
// 三条设计理由照旧版拄过来，每一条都是真踩过的坑：
//  ① 不用 window.prompt：手机上几乎没法用，程序化点击还会拿到 null，结果就是「按了没反应」。
//  ② 绝不在左栏里内联输入：左栏是 容器.replaceChildren() 整栅重建，下面那个 5 秒自动刷新
//     （setInterval(() => 描(false), 5000)）会把正在敲的输入框连字带光标一起抹掉——
//     旧版「重命名根本打不进字」就是这么来的。所以输入框挂 body，不进左栏，两边互不干扰。
//  ③ 不用 .菜单 那套类：藏() 会把菜单节点一并清掉，点卡片就会把输入框误关 → 用独立的 .弹框。
function 弹输入框(标题, 初值, 占位, 确定) {
  const 盘 = document.createElement('div');
  盘.className = '弹框';
  const 题 = document.createElement('span');
  题.className = '弹题';
  题.textContent = 标题;
  const 输入 = document.createElement('input');
  输入.className = '改名输入';
  输入.type = 'text';
  输入.maxLength = 60; // 与后端 会话改名() 的 60 字上限对齐（会话治理.go），超了前端就拦住
  输入.value = 初值 || '';
  输入.placeholder = 占位 || '';
  const 钮区 = document.createElement('div');
  钮区.className = '弹按钮';
  const 造钮 = (文) => { const 钮 = document.createElement('button'); 钮.type = 'button'; 钮.textContent = 文; return 钮; };
  const 取消 = 造钮('取消'), 确认 = 造钮('确定');
  钮区.append(取消, 确认);
  盘.append(题, 输入, 钮区);
  document.body.appendChild(盘);
  输入.focus(); 输入.select();
  let 已关 = false;
  const 关 = () => {
    if (已关) return;
    已关 = true;
    document.removeEventListener('keydown', 全局键, true);
    document.removeEventListener('pointerdown', 点外面, true);
    盘.remove();
  };
  const 交 = async () => {
    const 值 = 输入.value.trim();
    if (!值) { 关(); return; } // 留空＝不改，跟原来 prompt 的语义一致，不发空名字
    关();
    await 确定(值);
  };
  const 全局键 = (事件) => {
    // 用捕获阶段抢在前：全局快捷键也监听 keydown，不抢先就会被它把回车/Esc 吃掉。
    if (事件.key === 'Escape') { 事件.preventDefault(); 事件.stopPropagation(); 关(); }
    else if (事件.key === 'Enter') { 事件.preventDefault(); 事件.stopPropagation(); 交(); }
  };
  // 手机场景的关键一条：想切别的会话而点了弹层外面，那一下该是「关掉输入、该切切」，
  // 既不能变成提交（旧版内联版就是败在 blur 提交），也不能把点击吞掉。
  // 所以这里只关自己，既不 preventDefault 也不 stopPropagation。
  const 点外面 = (事件) => { if (!盘.contains(事件.target)) { 关(); } };
  document.addEventListener('keydown', 全局键, true);
  document.addEventListener('pointerdown', 点外面, true);
  取消.addEventListener('click', 关);
  确认.addEventListener('click', 交);
}

// 弹确认框 干破坏性动作前的二次确认（老板 2026-11-28 定：原生 confirm 那个框太难看，
// 跟「重命名」统一成一套外观，所以直接复用 .弹框 那一套类：同一样边框、同一层遮罩）。
// 三条规矩照 弹输入框，理由见它那段注释：挂 body 不进左栏、点外面只关自己、捕获阶段抢在全局快捷键前。
// ★不用 window.confirm：一是丑（标题栏挂着 IP:端口），二是它阻塞整页 JS——
//   index.html:82 那条「原生对话框把自动化直接卡死」的教训对 confirm 同样成立。
// ★Enter 不当事务：改名可以敲回车交，删除不能。焦点默认停在「取消」上，
//   所以回车天然只会关窗；真要删必须落到点「删除」那一下。
function 弹确认框(标题, 正文, 确词, 确定) {
  const 盘 = document.createElement('div');
  盘.className = '弹框 弹宽';
  const 题 = document.createElement('span');
  题.className = '弹题';
  题.textContent = 标题;
  const 文 = document.createElement('div');
  文.className = '弹正文';
  文.textContent = 正文;
  const 钮区 = document.createElement('div');
  钮区.className = '弹按钮';
  const 造钮 = (文字, 样) => {
    const 钮 = document.createElement('button');
    钮.type = 'button'; 钮.textContent = 文字;
    if (样) 钮.className = 样;
    return 钮;
  };
  const 取消 = 造钮('取消'), 确认 = 造钮(确词 || '确定', '危险');
  钮区.append(取消, 确认);
  盘.append(题, 文, 钮区);
  document.body.appendChild(盘);
  取消.focus();
  let 已关 = false;
  const 关 = () => {
    if (已关) return;
    已关 = true;
    document.removeEventListener('keydown', 全局键, true);
    document.removeEventListener('pointerdown', 点外面, true);
    盘.remove();
  };
  const 全局键 = (事件) => {
    if (事件.key === 'Escape') { 事件.preventDefault(); 事件.stopPropagation(); 关(); }
  };
  const 点外面 = (事件) => { if (!盘.contains(事件.target)) 关(); };
  document.addEventListener('keydown', 全局键, true);
  document.addEventListener('pointerdown', 点外面, true);
  取消.addEventListener('click', 关);
  确认.addEventListener('click', async () => { 关(); await 确定(); });
}

// 弹口令框 改密码用的那一格：旧密码 + 新密码 + 再输一遍新密码（弹输入框 只有一格，装不下三行）。
// 三条规矩照 弹输入框：挂 body 不进左栏、点外面只关自己不提交、捕获阶段抢在全局快捷键前。
// ★autocomplete 各填各的：旧密码走 current-password、新密码走 new-password。填反了浏览器密码管理器
//   会把新密码填到旧密码那行，现场看着就是「旧密码不对」，跟服务端一个字都没关系。
// ★确认那一行不等新密码时不提交、也不关窗：就地给一句话。错字在提交前拦住比提交后报回来便宜。
function 弹口令框(确定) {
  const 盘 = document.createElement('div');
  盘.className = '弹框 弹宽';
  const 题 = document.createElement('span');
  题.className = '弹题';
  题.innerHTML = '换密码　<span style="font-weight:400;opacity:.7">先填现在用的，再填新的</span>';
  const 格 = new Map();
  const 加行 = (键, 标签, 自动) => {
    const 行 = document.createElement('div');
    行.className = '口令行';
    const 标 = document.createElement('label');
    标.textContent = 标签;
    const 输 = document.createElement('input');
    输.className = '改名输入';
    输.type = 'password';
    输.maxLength = 64; // 与后端 口令上限 对齐（用户设置.go）：超出的部分登录框敲不进去
    输.autocomplete = 自动;
    行.append(标, 输);
    盘.appendChild(行);
    格.set(键, 输);
    return 输;
  };
  const 旧 = 加行('旧', '旧密码', 'current-password');
  const 新 = 加行('新', '新密码', 'new-password');
  const 确 = 加行('确', '再输一遍', 'new-password');
  const 话 = document.createElement('div');
  话.className = '设话 现 错';
  盘.appendChild(话);
  const 钮区 = document.createElement('div');
  钮区.className = '弹按钮';
  const 造钮 = (文) => { const 钮 = document.createElement('button'); 钮.type = 'button'; 钮.textContent = 文; return 钮; };
  const 取消 = 造钮('取消'), 确认 = 造钮('换掉它', '主');
  钮区.append(取消, 确认);
  盘.append(钮区);
  document.body.appendChild(盘);
  旧.focus();
  let 已关 = false;
  const 关 = () => {
    if (已关) return;
    已关 = true;
    document.removeEventListener('keydown', 全局键, true);
    document.removeEventListener('pointerdown', 点外面, true);
    盘.remove();
  };
  const 交 = async () => {
    if (!旧.value) { 话.textContent = '旧密码空着——服务端不会凭这一句就换密码'; return; }
    if (!新.value) { 话.textContent = '新密码空着'; return; }
    if (新.value !== 确.value) { 话.textContent = '两遍新密码不一样'; 确.focus(); return; }
    const 参 = { 旧: 旧.value, 新: 新.value };
    关();
    await 确定(参);
  };
  const 全局键 = (事件) => {
    if (事件.key === 'Escape') { 事件.preventDefault(); 事件.stopPropagation(); 关(); }
    else if (事件.key === 'Enter') { 事件.preventDefault(); 事件.stopPropagation(); 交(); }
  };
  const 点外面 = (事件) => { if (!盘.contains(事件.target)) 关(); };
  document.addEventListener('keydown', 全局键, true);
  document.addEventListener('pointerdown', 点外面, true);
  取消.addEventListener('click', 关);
  确认.addEventListener('click', 交);
}

// 表单提交（方案 §0：除打开网页外一律表单，不靠 fetch 也能走通登录与退出）
// ★防连点闸门（老板 2026-11-21）：一次动作只发一次 POST。真用户双击、键盘卡键、
//   自动化点按被浏览器重放，都会走到第二次。服务端自己是干净的（实测全天
//   POST /新建会话 43 次 = 创建会话 43 次，严格 1:1），多出来的会话全由重复提交造成。
//   闸门只活 3 秒：提交会整页跳转，3 秒后页面早换了，不会把人锁在界面上。
let 提交闸门 = 0;
function 提交表单(路径, 字段) {
  const 刻 = Date.now();
  if (刻 - 提交闸门 < 3000) return false; // 3 秒内的第二次提交，吞掉
  提交闸门 = 刻;
  const 表 = document.createElement('form');
  表.method = 'post';
  表.action = 路径;
  for (const 名 in 字段 || {}) {
    const 藏 = document.createElement('input');
    藏.type = 'hidden';
    藏.name = 名;
    藏.value = 字段[名];
    表.appendChild(藏);
  }
  document.body.appendChild(表);
  表.submit();
}

// 提交动作（老板 2026-11-23 定：URL 永远只有 http://IP:端口 一条，其余交互一律 POST 且不跳转）
// 取代 提交表单 在「新建会话／托管会话／收摊」三处的用法：fetch POST → 原话进状态条 →
// 页面自己重载。不跟 302，所以地址栏上不会再出现 ?msg=… 那种带参数的回显 URL。
// ★防连点闸门沿用 提交表单 的语义，而且比表单那版更要紧：整页跳转没了，闸门是唯一防线。
let 动作闸门 = 0;
async function 提交动作(路径, 字段) {
  const 刻 = Date.now();
  if (刻 - 动作闸门 < 3000) return false; // 3 秒内的第二次，吞掉
  动作闸门 = 刻;
  let 回;
  try {
    回 = await 取JSON(路径, 字段);
  } catch (错) {
    动作闸门 = 0; // 网络没通不该把人锁 3 秒
    提示(路径 + ' 提交失败：' + 错);
    return false;
  }
  const 话 = (回 && 回.msg) || (路径 + '：服务端没回话');
  提示(话);
  // 重载后状态条会被清空，原话交给 sessionStorage 递一手（不占 URL）。
  try { sessionStorage.setItem('上次动作', 话); } catch (错) { /* 隐私模式存不进：已经显示过一次，不拦路 */ }
  setTimeout(() => location.reload(), 1200); // 重载仍停在 http://IP:端口，不带查询串
  return true;
}

// ---- 视图切换 ----

function 显示登录(原因) {
  取('登录').hidden = false;
  取('主视图').hidden = true;
  if (原因) 取('登录提示').textContent = 原因;
}

// 刷新全部 手动重连后把各条自动刷新重新拉起一遍。
// ★刻意走 window 钩子而不是 import：archive.js / chatbox.js 各是独立 IIFE，
// app.js 排在它们前面（定义顺序在前、执行顺序在后），启动时拿不到它们——所以一律运行期按名取，
// 哪个脚本没加载就跳过哪个，绝不因为缺一个钩子把整条重连卡死。
// 刷新全部 连上之后把两栏立刻重拉一遍，不让人卡在下一拍那 5 秒／1.2 秒上。
// ★按名取 window 上的东西，不 import：app.js 排在这堆脚本最前面，启动时后面那几个还没跑；
//   哪个没加载就跳过哪个，绝不因为少一个名字把整条重连卡死。
function 刷新全部() {
  填主题();
  看拉起中(false);
  if (typeof window.刷新左栏 === 'function') window.刷新左栏();
  if (typeof window.重开实时会话 === 'function') {
    try { window.重开实时会话(); } catch (错) { console.warn('[链路] 时间线重开报错（不碍其它）：', 错); }
  }
}

// 写我是谁 顶栏左下角那一行「昵称 · ID」。改昵称／改登录名之后也要刷它，
// 不刷的话：库里已经换了名字，屏幕上还顶着旧的——界面上就同时存在两个名字。
function 写我是谁(身份) {
  取('我是谁').textContent = (身份.昵称 || 身份.用户名) + ' · ID ' + 身份.用户ID;
}

function 显示主视图(身份) {
  取('登录').hidden = true;
  取('主视图').hidden = false;
  写我是谁(身份);
  亮灯('绿', '已连接 ' + location.origin);
  提示('界面骨架已就绪。左栏列表、时间线都要等接口，下方按钮点了会告诉你还差哪一步。');
}

// ── 设置面板（⚙ 打开）：里面是选择夹（老板 2026-12-05 令：用户／模型／帮助做成夹，别一张接一张往下排）──
// 「用户」那一夹是真能动手的：改昵称／改登录名／换密码，全走 POST /用户设置（后端见 用户设置.go）。
// 其余夹只摊服务端答得出的真数据——不放能点却没用的开关，假按钮比没按钮更坏。
// ★三件事同一个走法：「弹框收字 → POST → 拿服务端回包重画卡片」，界面一个字都不自己推算。
//   改登录名尤其要紧：它背后还连着 用户名MD5，改成什么只能听服务端那一行。
// ★夹的三条约定：① 三页一次性全画出来，靠 hidden 切，不移 DOM——模型夹里挂着 modelset.js 的状态
//   （探到的端点列表、没保存的模型稿），移掉就丢；② 停在哪个夹记进 localStorage，下次开还回那一夹；
//   ③ 只给模型夹把面板撑宽（它有张宽表），其余夹维持原来的窄尺寸，不跟着表一起变肥。
async function 开设置面板() {
  const 层 = 取('设置层');
  层.hidden = false;
  const 体 = 取('设置体');
  const 壳 = 层.querySelector('.设置卡');
  // 昵称是人家自己填的，回显前必须转义（服务端只剔控制字符，不管 < >）
  const 编 = (文) => String(文 == null ? '' : 文).replace(/&/g, '&amp;').replace(/</g, '&lt;')
    .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  const 行 = (名, 值) => '<div class="设置行"><span class="设置名">' + 名 +
    '</span><span class="设置值">' + 编(值) + '</span></div>';
  const 时刻 = (毫秒) => {
    const 数 = Number(毫秒 || 0);
    return 数 ? new Date(数).toLocaleString('zh-CN', { hour12: false }) : '—（这一列还没人写过）';
  };
  // 贴 是这一屏唯一的注 HTML 口子：DOMParser 解析完再 replaceChildren 进去，不碰 .innerHTML。
  // 未接进文档的节点，属性里带的 onclick／onerror 都不会执行，比 innerHTML 少一层风险；
  // 用户填进来的字照样得先过 编()，两道都要有。
  const 贴 = (容器, 文) => {
    const 包 = new DOMParser().parseFromString('<i>' + 文 + '</i>', 'text/html').body.firstChild;
    容器.replaceChildren(...包.childNodes);
  };
  const 段 = (题, 文) => '<span class="设标">' + 题 + '</span><div class="设置脚">' + 文 + '</div>';
  // 帮助页只写当得起是真的话：能动手的把后果说在前面，位置只摆真路径，服务端那段沿用原来那张卡的原话。
  const 帮助 =
    段('这四夹各管什么',
      'Esc 或右上角 ✕ 关掉这一屏。\n' +
      '督查——勾选要盯的智能体；它空闲满指定时长、而「待办事务」还没清完，服务端就替你说一句催它。\n' +
      '用户——你自己的昵称／登录名／密码，只动库里你这一行。\n' +
      '模型——给 pi 配自定义模型 API，动的是 pi 自己配置根里的 models.json 与 settings.json，不是这个聊天室的库。\n' +
      '帮助——就是这一页：说法、位置、服务端现状。') +
    段('用户夹那三个按钮的后果',
      '改昵称：只改显示出来的名字，登录不受影响。\n' +
      '改登录名：从改完那一刻起就得用新名字登录，旧名字立刻失效（眼下这次登录还能用，重登才算）。' +
      '改成功了界面顶上「我是谁」那一档跟着换，那是服务端回包里的新身份，界面一个字都不自己推算。\n' +
      '换密码：要填旧密码；改完当前这次登录不断，下次登录用新的。') +
    段('模型夹的规矩',
      '改完在 pi 里按 /model 立刻看得到，不用重启 pi；但已经在跑的会话不会换模型，只有新开的会话才用新的。\n' +
      '「测试连通」是真发一句短对话过去，不是只探地址；本地模型正在换入时可能要等十几秒。\n' +
      '密钥只写不回显：那一格留空＝原值不动，勾上「清除」才抹掉。\n' +
      '上下文／最大输出用「获取可用模型」从端点一次性带回来，别手填——填成 268k 这种非纯数字会被 pi 整条丢掉。\n' +
      '每次落盘前先备份到「Pi 配置根\\备份-模型设置\\」，留最近 20 份；备份写不进去就直接拒写，宁可不改。\n' +
      '分类名（Strata／Agnes／DeepSeek 这种）只用来在聊天室里分组显示，它写在这一家自己的条目上（自定义键 chatroomCategory），' +
      '实测 Pi 读到不报错、照常列模型；删掉这一家，分组也就跟着没了。\n' +
      'Pi 配置根由 bin\\聊天室配置.txt 的 Pi配置根 指定；留空就自动摸（先拿已装插件的位置反推，再看 PI_CODING_AGENT_DIR、当前用户目录）。') +
    段('这台机器上的位置',
      '配置：bin\\聊天室配置.txt（监听端口、数据库、Pi程序／Pi插件区／Pi配置根 都在这）\n' +
      '日志：bin\\logs\\运行-日期.log\n' +
      '数据库：bin\\data\\smart-chatroom.db\n' +
      'pi 插件：装在 pi 自己配置根的 extensions\\pi-ChatAgent，由 pi 启动时自己加载') +
    段('服务端',
      '服务端结构版本 3｜四张表（目录树／用户／发言记录／附件）｜库为明文（加密待老板通知）。\n' +
      '「我的总结」已于 2026-11-23 合进 发言记录（旧库那张 我的总结 字段与发言记录一样，两套口径迟早对不齐）。\n' +
      '其余设置项（路径白名单、附件配额）都还没接入——不放能点却没用的开关。');
  贴(体,
    '<div class="设夹" role="tablist">' +
    '<button type="button" role="tab" class="设夹钮" data-夹="督">督查</button>' +
    '<button type="button" role="tab" class="设夹钮" data-夹="用">用户</button>' +
    '<button type="button" role="tab" class="设夹钮" data-夹="模">模型</button>' +
    '<button type="button" role="tab" class="设夹钮" data-夹="帮">帮助</button>' +
    '</div>' +
    '<div class="设夹页" data-页="督"><div id="督卡">正在问服务端…</div></div>' +
    '<div class="设夹页" data-页="用">' +
    '<div id="用卡">正在问服务端…</div>' +
    '<div class="设钮排">' +
    '<button type="button" data-用="昵称">改昵称</button>' +
    '<button type="button" data-用="登录名">改登录名</button>' +
    '<button type="button" data-用="密码">换密码</button></div>' +
    '<div class="设话" id="用话"></div>' +
    '</div>' +
    // 模型夹（老板 2026-12-05 令：参考 DeepSeek Harness 的自定义模型界面，做给 Pi 配模型）。
    // 这里只摆一个空容器：里面画什么、问哪几条接口，全在 modelset.js 那一个文件里
    // （同右栏资源管理器的走法：谁改动都不互相带崩）。脚本没加载成功时说实话，不装画好了。
    '<div class="设夹页" data-页="模"><div id="模卡">正在加载模型设置…</div></div>' +
    '<div class="设夹页" data-页="帮">' + 帮助 + '</div>');

  // 切夹。记=true 才写 localStorage——恢复起手那一次不算「人挑的」，别把默认值钉死。
  const 切夹 = (号, 记) => {
    体.querySelectorAll('[data-页]').forEach((页) => { 页.hidden = 页.dataset['页'] !== 号; });
    体.querySelectorAll('[data-夹]').forEach((钮) => {
      const 中 = 钮.dataset['夹'] === 号;
      钮.classList.toggle('中', 中);
      钮.setAttribute('aria-selected', 中 ? 'true' : 'false');
    });
    if (壳) 壳.classList.toggle('宽', 号 === '模');
    if (记) { try { localStorage.setItem('设置夹', 号); } catch (e) { /* 记不上就算了，不影响用 */ } }
  };
  体.querySelectorAll('[data-夹]').forEach((钮) => { 钮.onclick = () => 切夹(钮.dataset['夹'], true); });
  // 夹条上接左右键，跟浏览器里其它 tablist 一个习惯。stopPropagation 是必需的：
  // 全局快捷键也听着 keydown（老板那套一键收发），不抢下来会把人按的键串到那边去。
  const 条 = 体.querySelector('.设夹');
  const 序 = ['督', '用', '模', '帮'];
  if (条) {
    条.onkeydown = (e) => {
      const 跳 = e.key === 'ArrowRight' ? 1 : (e.key === 'ArrowLeft' ? -1 : 0);
      if (!跳) return;
      e.preventDefault();
      e.stopPropagation();
      const 中 = 体.querySelector('.设夹钮.中');
      const 当 = 序.indexOf(中 ? 中.dataset['夹'] : '用');
      const 新 = 序[(当 + 跳 + 序.length) % 序.length];
      切夹(新, true);
      const 钮 = 体.querySelector('.设夹钮[data-夹="' + 新 + '"]');
      if (钮) 钮.focus();
    };
  }
  let 起手 = '用';
  try { 起手 = localStorage.getItem('设置夹') || '用'; } catch (e) { 起手 = '用'; }
  切夹(体.querySelector('[data-页="' + 起手 + '"]') ? 起手 : '用', false);

  // 模型卡片交给 modelset.js 画（它自己问 /模型设置、自己注样式）。取不到函数就留一句话，
  // 比摆一张空卡强：界面得说清这里为什么没东西。
  const 模卡 = 体.querySelector('#模卡');
  if (模卡) {
    if (typeof window.挂载模型设置 === 'function') window.挂载模型设置(模卡);
    else 模卡.textContent = '模型设置脚本没加载（web/modelset.js 不在包里），重启服务端或检查构建。';
  }

  // ── 督查夹：盯谁、盯多久、说什么，全在这一夹（后端 督工设置.go ＋ 待办督工.go）──
  // 跟用户夹一个走法：打开就问 /督工设置 拿现状 → 改完 POST → 拿回包重画，界面一个字都不自己推算。
  const 督卡 = 体.querySelector('#督卡');
  let 督现 = null;
  const 说督 = (文, 是错) => {
    const 格 = 督卡 ? 督卡.querySelector('#督话') : null;
    if (!格) return;
    格.textContent = 文 || '';
    格.className = '设话' + (文 ? ' 现' : '') + (是错 ? ' 错' : '');
  };
  const 数勾 = () => (督卡 ? 督卡.querySelectorAll('[data-勾]:checked').length : 0);
  const 记勾 = () => {
    const 格 = 督卡 ? 督卡.querySelector('#督数') : null;
    if (格) 格.textContent = '已勾 ' + 数勾() + ' 个（一个都没勾＝谁都不催）';
  };
  const 画督 = (数) => {
    督现 = 数;
    // 候选由服务端组（身份／会话号／会话名／状态／待办 N／M／是否已勾），界面只负责摆出来与把勾中的收回去。
    // ★身份（pi-真身键-进程号）只待在 data-勾 里当键，不占版面：它四十多个字符，摊出来每行被顶成两行，
    //   而这一屏要看的是“谁闲、欠多少活”。要查真身去 bin\data\督工设置.txt，那里一行一个。
    const 队 = Array.isArray(数.候选) ? 数.候选 : [];
    const 员串 = 队.map((录) =>
      '<label style="display:flex;gap:.6em;align-items:baseline;padding:.15em 0">' +
      '<input type="checkbox" data-勾="' + 编(录.身份) + '"' + (录.已勾 ? ' checked' : '') + '>' +
      '<span style="opacity:.5;min-width:2.2em">#' + 编(录.会话号) + '</span>' +
      '<b style="flex:1">' + 编(录.会话名 || '（还没名字）') + '</b>' +
      '<span style="opacity:.75;min-width:4.5em">' + 编(录.状态) + '</span>' +
      '<span style="opacity:.75;min-width:6em">待办 ' + 编(录.待办) + '</span></label>').join('');
    // 一件事一块，两块布局相同：上面一行全是文字，下面一行是复选框＋两个编辑框＋换回缺省钮
    // （同一生成函数画出来的，不会出现“第二块跟第一块长得不一样”这种事）。
    // 两组各有开关／秒数／发话，【名单只有一份】——盯的本来就是同一批在线智能体，两件事共用。
    const 矮框 = 'padding:.15em .35em;box-sizing:border-box';
    const 一组 = (键, 题, 标注1, 标注2, 组) =>
      '<span class="设标">' + 编(题) + '</span>' +
      '<div style="display:grid;grid-template-columns:auto auto 1fr auto;gap:.3em .8em;align-items:end">' +
      // 第一行全是文字，末尾那个就是「换回缺省」——排在它管的哪个编辑框同一列，一眼知道它负什么责。
      '<span>' + 编(标注1) + '</span><span>' + 编(标注2) + '</span><span>发话内容</span>' +
      '<button type="button" data-督复位="' + 键 + '">换回缺省</button>' +
      // 复选框不再配个“开”字、秒数框边上不再写“0＝关”：上面那行字已经说了是什么，再写就是噪点；
      // 它是什么拿 title 兑提示。数字框改成 text＋inputmode：浏览器那对上下箭头就没了，
      // 要多少直接填（填错了 服务端 会退回一句原话，界面不自己猜）。
      '<label><input type="checkbox" id="' + 键 + '开"' + (Number(组.开) ? ' checked' : '') +
      ' title="' + 编(标注1) + '：勾上＝开"></label>' +
      '<input type="text" inputmode="numeric" id="' + 键 + '秒" style="' + 矮框 + ';width:5.5em" value="' + 编(组.秒) + '">' +
      '<input type="text" id="' + 键 + '话" style="' + 矮框 + ';width:100%" value="' + 编(组.话) + '">' +
      '</div>';
    贴(督卡,
      一组('待办', '一、待办没清完就催——空闲满这些秒、而「待办事务」还没清完', '督查', '空闲满多少秒', 数.待办 || {}) +
      一组('死等', '二、等太久就按 ESC——忙 且 等候时间 满这些秒，递一次 /停止处理 再让它换方案', '死等', '等候满多少秒', 数.死等 || {}) +
      段('盯谁——只列此刻在线的（忙和等待审核的也列：现在勾上，等它空下来才轮得到它）',
        员串 || '此刻没有在线的智能体（在线＝插件心跳回来了）。等它上线再开这一夹就能勾。') +
      '<div class="设钮排"><button type="button" data-督="存">保存</button>' +
      '<span id="督数" style="align-self:center"></span></div>' +
      '<div class="设话" id="督话"></div>' +
      段('四条要当真的规矩',
        '只有勾中的才管；一个都没勾＝既不催、也不按 ESC。\n' +
        '名单认的是身份（pi-真身键-进程号）：重开 Pi 就是换了身份，勾会自动失效，得回这一夹重新勾——不会替新进程续上旧账。\n' +
        '改发话内容＝换一本账：服务端认「整句相同」防重复，所以字眼一改，之前那句的时间与状态就不再拦新句，下一轮到点会照新句发一次。\n' +
        '发话内容不能清空——那一格留空保存＝原句不动（空发言服务端会当场拒）。\n' +
        '这些都存 bin\\data\\' + 编(数.存于 || '督工设置.txt') + '，保存后立刻生效、不用重启；重启也还在。'));
  };
  // 自己发这一趟，不用通用助手：出错时服务端回 400 + 一句原话（空闲秒不是整数、负数…），
  // 通用助手碰见非 2xx 直接抛 HTTP 400——恰好把最有用的那句话丢了（同用户夹那条理由）。
  const 问督 = async (字段) => {
    const 串 = Object.keys(字段).map((名) => encodeURIComponent(名) + '=' + encodeURIComponent(字段[名])).join('&');
    const 响 = await fetch('/督工设置', {
      method: 'POST', credentials: 'same-origin', cache: 'no-store',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: 串,
    });
    let 回 = null;
    try { 回 = await 响.json(); } catch (错) { 回 = null; }
    if (!回) throw new Error('HTTP ' + 响.status + '（服务端没回话）');
    if (响.status === 401) { 提示('登录已经失效，正在退回登录页…'); setTimeout(() => location.reload(), 900); }
    return 回;
  };
  const 拉督 = async () => {
    let 回 = null;
    try { 回 = await 问督({}); } catch (错) { 督卡.textContent = '问不到督工设置：' + 错; return; }
    if (回.状态 !== 'ok') { 督卡.textContent = '问不到督工设置：' + (回.原因 || '服务端没答'); return; }
    画督(回);
    记勾();
  };
  if (督卡) {
    // 勾一下就算个数：不保存也看得见自己勾了几个。
    督卡.onchange = 记勾;
    // 画完 DOM 就换了一批，所以只在这一张卡上挂委托，不逐个按钮贴 onclick。
    督卡.onclick = async (e) => {
      // 两块各带一个「换回缺省」，所以先认它（data-督复位 的值就是 待办／死等，跟服务端表单同前缀）。
      const 复位键 = e.target && e.target.dataset ? e.target.dataset['督复位'] : '';
      if (复位键) {
        const 格 = 督卡.querySelector('#' + 复位键 + '话');
        const 缺 = 督现 && 督现[复位键] ? 督现[复位键].缺省话 : '';
        if (格 && 缺) 格.value = 缺;
        说督('填回去了，还没保存');
        return;
      }
      if (!(e.target && e.target.dataset && e.target.dataset['督'] === '存')) return;
      // 字段名与服务端表单同名（待办开／待办秒／待办话、死等开／死等秒／死等话），所以两块一个收法。
      const 收 = (键) => {
        const 开 = 督卡.querySelector('#' + 键 + '开'), 秒 = 督卡.querySelector('#' + 键 + '秒'), 话 = 督卡.querySelector('#' + 键 + '话');
        return {
          话格: 话,
          串: { [键 + '开']: 开.checked ? '1' : '0', [键 + '秒']: String(秒.value || '').trim(), [键 + '话']: 话.value },
        };
      };
      const 待办 = 收('待办'), 死等 = 收('死等');
      const 勾列 = Array.from(督卡.querySelectorAll('[data-勾]:checked')).map((格) => 格.dataset['勾']);
      [待办.话格, 死等.话格].forEach((格) => { if (格) 格.readOnly = true; }); // 一路在路上的那几秒别让人接着改
      let 回 = null;
      try {
        // ★勾 一定要交（一个都没勾也得交 勾=）：服务端拿 Form.Has 区分"没交"与"交空"，
        //   否则"取消了全部勾选"这事永远存不下去。
        回 = await 问督(Object.assign({}, 待办.串, 死等.串, { 勾: 勾列.join(',') }));
      } catch (错) {
        [待办.话格, 死等.话格].forEach((格) => { if (格) 格.readOnly = false; });
        说督('没存上：' + 错, true); return;
      }
      [待办.话格, 死等.话格].forEach((格) => { if (格) 格.readOnly = false; });
      if (回.状态 !== 'ok') { 说督('没存上：' + (回.原因 || '服务端没接受'), true); return; }
      画督(回);
      const 说组 = (名, 组) => 名 + '=' + (组 && Number(组.开) ? '开' : '关') + '／' + (组 ? 组.秒 : '?') + ' 秒';
      说督('已保存并生效：' + 说组('待办', 回.待办) + '，' + 说组('死等', 回.死等) + '，勾了 ' + 勾列.length + ' 个');
    };
    void 拉督();
  }

  const 卡 = 体.querySelector('#用卡'), 话 = 体.querySelector('#用话');
  let 人 = null;
  const 说 = (文, 是错) => {
    话.textContent = 文 || '';
    话.className = '设话' + (文 ? ' 现' : '') + (是错 ? ' 错' : '');
  };
  const 画 = () => {
    if (!人) { 卡.textContent = '库里查不到你的账号（可能已被停用），重新登录就好了。'; return; }
    卡.innerHTML =
      行('登录名', 人.用户名) + 行('昵称', 人.昵称) + 行('用户ID', 人.用户ID) +
      行('权限', 人.权限文字 || 人.权限) + 行('注册时间', 时刻(人.注册时间)) + 行('最后在线', 时刻(人.最后在线));
  };
  // 问用户 自己发这一趟，不用通用助手 取JSON：出错时服务端回 400 + 一句原话（旧密码不对、
  // 这个名字被占了……），而 取JSON 碰见非 2xx 直接抛 HTTP 400——恰好把最有用的那句话丢了。
  const 问用户 = async (字段) => {
    const 串 = Object.keys(字段).map((名) => encodeURIComponent(名) + '=' + encodeURIComponent(字段[名])).join('&');
    const 响 = await fetch('/用户设置', {
      method: 'POST', credentials: 'same-origin', cache: 'no-store',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: 串,
    });
    let 回 = null;
    try { 回 = await 响.json(); } catch (错) { 回 = null; }
    if (!回) throw new Error('HTTP ' + 响.status + '（服务端没回话）');
    if (响.status === 401) { 提示('登录已经失效，正在退回登录页…'); setTimeout(() => location.reload(), 900); }
    return 回;
  };
  const 交 = async (字段) => {
    说('正在提交…');
    let 回 = null;
    try { 回 = await 问用户(字段); } catch (错) { 说('没改成：' + 错, true); return; }
    if (回.用户) 人 = 回.用户;
    画();
    if (回.动了身份 && 人) 写我是谁({ 用户名: 人.用户名, 昵称: 人.昵称, 用户ID: 人.用户ID });
    说(回.文案 || (回.状态 === 'ok' ? '好了' : '没改成'), 回.状态 !== 'ok');
  };

  体.querySelectorAll('[data-用]').forEach((钮) => {
    钮.onclick = () => {
      if (!人) { 说('还没拿到你的账号，关掉面板重开一次试试。', true); return; }
      const 事 = 钮.dataset['用'];
      if (事 === '昵称') {
        弹输入框('改成什么昵称', 人.昵称 || '', '只是显示在界面上的名字，不影响登录',
          (值) => 交({ 动作: '改昵称', 昵称: 值 }));
      } else if (事 === '登录名') {
        弹输入框('新的登录名（以后登录就用它）', 人.用户名 || '', '小写字母数字都行，不能用空格',
          (值) => 交({ 动作: '改登录名', 登录名: 值 }));
      } else {
        弹口令框((参) => 交({ 动作: '改密码', 旧密码: 参.旧, 新密码: 参.新 }));
      }
    };
  });

  说('');
  try {
    const 回 = await 问用户({ 动作: '读取' });
    人 = 回.用户 || null;
    画();
    if (回.状态 !== 'ok' && 回.文案) 说(回.文案, true);
  } catch (错) { 卡.textContent = '问不到：' + 错; 说('那三个按钮现在都动不了。', true); }
}

// ---- 两栏开合：只认 body.收左 / body.收右 这两个类（app.css 骨架那段）----

function 装栏位开合() {
  const 键 = '栏位开合';
  let 态 = {};
  try { 态 = JSON.parse(sessionStorage.getItem(键) || '{}'); } catch (e) { 态 = {}; }
  // ★窄屏口径跟 app.css 的 @media (max-width:820px) 同一把尺（2026-12-05 对齐）：那一段里左栏是
  //   position:absolute 浮起来的抽屉，盖在正文上面。原先这里按 720 判，720~820 那一段 CSS 已经按
  //   抽屉排版、JS 却不认，抽屉就开着挡正文还不自己收（右栏仍按 1080：那是「更常收」，不会漏收，不动）。
  const 抽屉宽 = () => matchMedia('(max-width: 820px)').matches;
  // 窄屏且这个人从没表过态：默认收起，把屏幕让给正文；存过一次就永远听他的
  if (态.左 === undefined) 态.左 = 抽屉宽();
  if (态.右 === undefined) 态.右 = innerWidth < 1080;

  const 落 = () => {
    document.body.classList.toggle('收左', !!态.左);
    document.body.classList.toggle('收右', !!态.右);
    取('折叠左').title = 态.左 ? '展开左栏' : '收起左栏';
    取('折叠右').title = 态.右 ? '展开右栏' : '收起右栏';
    try { sessionStorage.setItem(键, JSON.stringify(态)); } catch (e) { /* 隐私模式存不进去，不影响用 */ }
  };
  落();
  取('折叠左').onclick = () => { 态.左 = !态.左; 落(); };
  取('折叠右').onclick = () => { 态.右 = !态.右; 落(); };

  // ★手机端选完就收（老板 2026-12-05 令）：窄屏下左栏是浮层，点完一行不收就一直盖着刚选中的那条流，
  //   等于选完还得再去摸一把 ☰。只在抽屉口径下收，桌面宽屏一律不动 —— 桌面缩一下、下一行又要展开，纯捣乱。
  //   页签／主题下拉选完**不**收：那是筛选器，收了当场就看不见筛选结果。
  window.选完收左栏 = () => {
    if (!抽屉宽() || 态.左) return;
    态.左 = true;
    落();
  };
}

// ---- 启动 ----


// ---- 起会话 / 收摊（M0 第 4 步：服务端拉 Pi，§4.2.1 那条拉壳路；★ 11-27 起 /wait 必须省去）----

async function 填主题() {
  const 选 = 取('主题选择');
  if (!选) return;
  try {
    const 数 = await 取JSON('/主题列表'); // 取JSON 已经把 JSON 解析好、非 2xx 直接抛
    const 项 = (数.主题 || []).map(r => '<option value="' + r.ID + '">' + r.名称 + '</option>');
    // ★未归档 一律垫底（老板 2026-11-23 定：全站都一样）。它不是一档主题，是「还没归到哪一档」，
    //   摆在最前面会让人以为默认就该选它。summary.js 里的两处主题下拉同一顺序。
    const 原 = 选.value; // 重填（重登录/刷新清单）时保住人已选的那档
    选.innerHTML = 项.join('') + '<option value="0">未归档</option>';
    // ★默认**仍然**是未归档，只是它排在最后：时间线那一路直接读这个下拉的值，
    //   左栏顶上那个「＋」已经不读它了（启动智能体 只起进程，主题没有落点）。
    //   把默认悄悄变成「第一个真主题」会让新建的会话神不知鬼不觉归到某个主题底下。
    选.value = 原 && [...选.options].some((o) => o.value === 原) ? 原 : '0';
    // ★填完补一次重画：左栏那个列表现在就按这个下拉收窄（老板 2026-12-05），而本函数是异步填的——
    //   不等这一拍，首帧会按「没收窄」多列一批，得等 5 秒那一拍才对得上。
    if (window.重画左栏) window.重画左栏();
  } catch (e) { /* 没登录或接口没起：留空下拉，别把整页卡住 */ }
}

async function 看拉起中(要不要提示) {
  const 区 = 取('拉起中区');
  try {
    const 列 = (await 取JSON('/拉起中')).拉起中 || [];
    if (区) {
      区.innerHTML = 列.length === 0
        ? '<span class="次要">没有服务端拉起的进程</span>'
        // 收摊不再用 <form action="/收摊">：表单提交要整页跳转，地址栏会跟着变（老板 11-23）
        : 列.map(x => '<div class="拉起项">' +
            '<span class="拉起名' + (x.在不在 ? '' : ' 退') + '">#' + x.会话ID +
              (x.在不在 ? ' 在' : ' 已退') + ' · ' + x.壳pid + '</span>' +
            '<button type="button" class="图标钮 小" data-收摊="' + x.会话ID + '" title="收摊：停掉这个会话的整棵进程树">◼</button>' +
            '</div>').join('');
      // 收摊走 fetch：原话进状态条，地址栏始终是 http://IP:端口
      区.querySelectorAll('[data-收摊]').forEach((钮) => {
        钮.onclick = () => 提交动作('/收摊', { 会话ID: 钮.dataset['收摊'] });
      });
    }
    if (要不要提示) {
      提示(列.length === 0 ? '当前没有服务端拉起的 Pi 进程。'
        : '服务端拉起中 ' + 列.length + ' 个：' + 列.map(x => '#' + x.会话ID).join('，') + '（点每项右边的 ◼ 收摊）');
    }
    return 列;
  } catch (e) { return []; }
}

function 装起会话() {
  // 启动智能体：就一个动作——POST /启动智能体，不带任何字段、不弹任何东西。
  // ★老板 2026-11-29 定：这个按钮只有一个功能，就是把智能体起来。服务端不建会话文件、
  //   也不拿某一份档交给它去托管；它的各项数据由插件上报那条链自己入库。
  //   所以这里连 会话名称／主题ID 都不再发：库里没有那一行，它们没有落点。
  const 新会 = 取('新建会话');
  if (新会) 新会.onclick = () => 提交动作('/启动智能体', {});
  // 「收摊」（一把停掉服务端拉起的全部 Pi 进程树）按老板 2026-12-02 令**整条撤掉**：
  //   用不上，而且它就在左栏顶栏、和「刷新」长得几乎一样，误点一次就把所有在跑的活砍光。
  //   要收单个进程用右键「结束进程」（善终），要掐当前这一轮用右键「停止处理」。
  const 刷新 = 取('刷新会话');
  if (刷新) 刷新.onclick = () => { 填主题(); 看拉起中(true); };
}

async function 启动() {
  装起会话(); // 已接线的先绑上：下面的 未接线 循环只补 !onclick 的，不会覆盖

  // 未接线的按钮先登记上，别让它静默
  for (const id in 未接线) {
    const 钮 = 取(id);
    if (钮 && !钮.onclick) 钮.onclick = () => 提示('「' + 未接线[id] + '」');
  }
  const 设钮 = 取('设置钮');
  if (设钮) 设钮.onclick = 开设置面板; // 面板里有什么卡片、哪几张能动，全在 开设置面板 那一个函数里

  const 设关 = 取('设置关');
  if (设关) 设关.onclick = () => { 取('设置层').hidden = true; };
  addEventListener('keydown', (e) => { if (e.key === 'Escape') 取('设置层').hidden = true; });

  const 退 = 取('退出');
  if (退) 退.onclick = () => 提交表单('/退出', {});

  装栏位开合();
  装链路钮();

  // 登录失败仍带 ?e=1（登录框是原生 form，这批没动）；起会话/收摊的原话改由 sessionStorage 递一手：
  // 服务端已不再 302 到 /?msg=，URL 上永远只有 http://IP:端口（老板 11-23）。
  const 参 = new URLSearchParams(location.search);
  const 错 = 参.get('e');
  let 话 = '';
  try { 话 = sessionStorage.getItem('上次动作') || ''; sessionStorage.removeItem('上次动作'); } catch (e) { 话 = ''; }

  亮灯('黄', '问服务端中…');
  let 身份 = null;
  try {
    const 响 = await fetch('/我', { method: 'POST', credentials: 'same-origin', cache: 'no-store', body: '' });
    if (!响.ok) throw new Error('HTTP ' + 响.status);
    身份 = await 响.json();
  } catch (e) {
    亮灯('红', '连不上服务端');
    显示登录('服务端没应答：' + e);
    装链路探测(); // 页面都开起来了，服务器半道死了也要看得见：绿变红 + 按钮可点回来
    return;
  }

  if (身份 && 身份.已登录) {
    显示主视图(身份);
    if (话) 提示(话);
    填主题();
    看拉起中(false);
    if (错 === '1') 提示('登录失败：用户名或密码不对。');
    if (错 === '2') 提示('登录已过期，请重新登录。');
    装链路探测();
  } else {
    亮灯('灰', '未登录');
    显示登录(错 === '1' ? '用户名或密码不对' : (错 === '2' ? '登录已过期，请重新登录' : ''));
  }
}


// ── 左栏会话清单（POST /左栏）：一条会话一行，名称 + 状态词 + 动作 ──────────────
// ★这段刻意只用 document.*，不碰 app.js 内部 IIFE 里的助手（取 等）：文件末尾在 IIFE 作用域之外，
//   用内部函数会 ReferenceError 并静默不渲染（11-20 就栽在这儿，界面一行都不出）。
// 状态词取自服务端 实时会话托管表.智能体状态（0 不在线 / 1 挂着 / 2 在跑 / 3 等你）。
(function 画左栏会话() {
  // 母版是服务端的会话托管表（POST /左栏）。这行上挂两套判据，各管各的，别混：
  //   圆点看 智能体状态 —— 回答「这个智能体此刻在不在线、在不在干活」（老板 2026-12-02 定：圆点就是这个字段的直映射）；
  //   右键菜单也看 智能体状态 —— 回答「该不该摆『托管会话』」（老板 2026-11-24 定，11-30 改成单向：只摆『托管会话』）。
  // ★两处都不再看 进程ID：它在服务重启那一刻被清零（托管表按 目录树 预建，Pid=0），
  //   智能体状态 是插件活着就一直刷的实时上报，重启后仍在，比一个会被清零的号可靠。
  const 区 = document.getElementById('会话列表') || document.getElementById('左栏会话');
  if (!区) return;
  const 计数 = document.getElementById('列表计数');
  const 净 = (s) => String(s == null ? '' : s).replace(/[<>&"]/g, '');
  // 秒文 一个形状（老板 2026-12-07 定：「显示成 ？秒 就成，数据库里以 ms 保存方便使用」）：
  //   界面上只给整秒＋「秒」，库里那一格仍是毫秒（实时会话托管表.等候时间），算账、比阈值都拿毫秒去算。
  const 秒文 = (毫秒) => Math.round(Math.max(0, Number(毫秒 || 0)) / 1000) + '秒';
  // 死等门槛 等过 180 分钟就按"卡死"看待（老板 2026-12-07 定）：正常活儿不该让人等三小时，
  // 多半是死循环，或在等一个没人去点的权限门。界面上必须一眼分辨得出来，别混在普通"等候中"里。
  const 死等门槛毫秒 = 180 * 60 * 1000;
  const 编 = (s) => String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

  // ── 左栏分类（老板 2026-12-01 定四页，2026-12-05 撤掉「我的」那张卡片）─────────
  // 「我的」不再是页签，也不再是一勾：归属改由服务端当**地板**钉在每一页里（见 左栏查询 的归属地板），
  //   别人的会话在任何一页都不该冒出来。页签只管一件事：按不按主题分、看哪一档。
  // sessionStorage 里可能还存着旧值「我的」：分类开() 把它折成「全部」，不认得就整栏跳默认页，看着像页签自己动了。
  const 分类开 = () => {
    let 分 = '';
    try { 分 = sessionStorage.getItem('左栏分类') || ''; } catch (e) { /* 隐私模式存不进：这一选只活在当前这一页 */ }
    return (分 === '主题' || 分 === '无主题') ? 分 : '全部';
  };

  // ── 主题归档对话框（老板 2026-12-01 令，第二版）：所有主题**列成一张表**，工具按钮**压在最底一排**。
  //   表里一眼看清顺序——点 上移／下移 行就换位置，效果直接看得见，不用拿下拉框猜谁在前。
  //   更名不摆按钮也不单开输入栏：**双击那一行就地改，回车定、Esc 撤**；新建也一样，末尾冒出一个空行等你写。
  //   表头那行「（无主题）」是真的可选项：选中它点 确定归档 ＝把这条会话退回未归档。
  //   ★绝不弹原生 confirm/prompt（index.html:82：原生对话框把自动化直接卡死）；三条规矩照 弹输入框。
  function 开主题归档(会ID) {
    document.querySelectorAll('.主题框').forEach((节) => 节.remove());
    const 盘 = document.createElement('div');
    盘.className = '弹框 主题框';
    盘.style.width = 'min(92vw, 560px)'; // 表要装下 序号／主题名／名下条数／选中提示，比旧那版下拉框宽一截
    盘.innerHTML =
      '<div class="弹题">主题归档 · 会话 #' + 编(会ID) + '　<span style="font-weight:400;opacity:.7">点一行选中它 · 双击就地改名 · 回车定 Esc 撤</span></div>' +
      '<div id="题表" style="max-height:46vh;overflow:auto;border:1px solid #444;border-radius:6px;margin:6px 0"></div>' +
      '<div id="题话" style="display:none;opacity:.9;font-size:12px;margin:2px 2px 6px;color:#e5534b"></div> <!-- ★只在出错时出现：上下移点一下顺序就换了，肉眼可见，不摆一句"已下移到第 2 位"占地方 -->' +
      '<div style="display:flex;gap:6px;justify-content:flex-end">' +
      '<button type="button" data-管="新建">新建</button><button type="button" data-管="上移">上移</button>' +
      '<button type="button" data-管="下移">下移</button><button type="button" data-管="删除">删除</button>' +
      '<button type="button" id="题定" style="margin-left:auto">确定归档</button><button type="button" id="题关">关闭</button></div>';
    document.body.appendChild(盘);
    const 表 = 盘.querySelector('#题表'), 话 = 盘.querySelector('#题话');
    let 列 = [], 数 = {}, 选中 = '0', 编辑 = null;
    const 题话 = (文) => { 话.textContent = 文 || ''; 话.style.display = 文 ? '' : 'none'; }; // 选中/号：'0'＝无主题，'新'＝正在写的新主题
    const 名_of = (号) => { const 行 = 列.find((题) => String(题.ID) === String(号)); return 行 ? 行.名称 : ''; };
    let 上次 = { 号: '', 时: 0 }; // 自己计时的双击（320ms 内同一点两下）：浏览器那个 dblclick 容易被别的捕获阶段监听拦掉，两条路都通
    const 开改 = (号) => { if (号 && 号 !== '0' && !编辑) { 编辑 = { 号: 号, 名: 名_of(号) }; 画(); } };
    const 画 = () => {
      const 行们 = [];
      const 加行 = (号, 显示, 序, 可改) => {
        if (编辑 && String(编辑.号) === String(号)) {
          行们.push('<div data-号="' + 号 + '" style="display:flex;align-items:center;padding:2px 6px;background:#1f6feb33">' +
            '<span style="width:34px;opacity:.6">' + 序 + '</span>' +
            '<input data-输="1" value="' + 编(编辑.名) + '" style="flex:1;padding:4px 6px"></div>');
          return;
        }
        const 中 = String(选中) === String(号);
        行们.push('<div data-号="' + 号 + '"' + (可改 ? ' title="双击改名"' : '') +
          ' style="display:flex;align-items:center;gap:6px;padding:6px;cursor:pointer;border-bottom:1px solid #2c2c2c' +
          (中 ? ';background:#1f6feb66;font-weight:600;box-shadow:inset 3px 0 0 #4c8dff' : '') + '">' +
          '<span style="width:34px;opacity:.6">' + 序 + '</span>' +
          '<span style="flex:1' + (可改 ? '' : ';opacity:.7;font-style:italic') + '">' + 编(显示) + '</span>' +
          '<span style="opacity:.55;font-size:12px">' + (号 === '0' ? (数['0'] || 0) + ' 条' : (数[String(号)] || 0) + ' 条') + '</span>' +
          (中 ? '<span style="opacity:.8">→ 将归档到这里</span>' : '') + '</div>');
      };
      列.forEach((题, 位) => 加行(String(题.ID), 题.名称, 位 + 1, true));
      // ★「无主题」垫到最后（老板 2026-12-01）：它是「还没归到哪一档」，不是一个档，摆在头顶
      //   就把真正在用的主题往下顶——与左栏那条「未归档一律垫底」全站一个样。
      加行('0', '（无主题／退回未归档）', '—', false);
      if (编辑 && 编辑.号 === '新') 加行('新', '', '+', true);
      表.innerHTML = 行们.join('');
      const 输 = 表.querySelector('[data-输]');
      // ★延一拍再聚焦：双击的第二下之后浏览器还要设一次默认焦点，抢在它前面聚焦会被它抢走，
      //   紧接着 focusout 就把输入框撤了——现场就是"双击像没反应"。
      if (输) { setTimeout(() => { 输.focus(); 输.select(); }, 0); return; }
      // ★被选项始终高亮、而且始终看得见（老板 2026-12-01）：上下移把它挪出可视区就自动滚回来，
      //   省得表一长就以为"高亮丢了"。
      const 中 = 表.querySelector('[data-号="' + 选中 + '"]');
      if (中 && 中.scrollIntoView) 中.scrollIntoView({ block: 'nearest' });
    };
    const 拉 = () => 取JSON('/主题列表', {}).then((回) => { 列 = (回 && 回.主题) || []; 画(); }).catch((错) => { 题话('主题列表读不到：' + 错); });
    const 交 = async (动, 号, 名) => {
      编辑 = null;
      try {
        const 回 = await 取JSON('/主题管理', { 动作: 动, 主题ID: 号 || 0, 名称: 名 || '' });
        if (!回 || 回.状态 !== 'ok') { 题话((回 && 回.文案) || '服务端没回话'); 画(); return; } // ★成功不回话：表刷新后顺序自己会说话
        列 = (回.主题) || [];
        if (选中 !== '0' && 选中 !== '新' && !列.some((题) => String(题.ID) === String(选中))) 选中 = '0'; // 选中那档没了（被删）：退回「无主题」，别留一格看不见的高亮
        if (动 === '新建' && 回.主题ID) 选中 = String(回.主题ID); // 新建完就选中它，直接点 确定归档 就行
        画();
      } catch (错) { 题话('操作失败：' + 错); 画(); }
    };
    表.addEventListener('click', (e) => {
      const 行 = e.target.closest('[data-号]');
      if (!行 || 编辑) return;
      const 号 = 行.dataset['号'], 刻 = Date.now();
      if (上次.号 === 号 && 刻 - 上次.时 < 320) { 上次 = { 号: '', 时: 0 }; 开改(号); return; } // 两下点同一行＝双击
      上次 = { 号: 号, 时: 刻 };
      选中 = 号; 画();
    });
    表.addEventListener('dblclick', (e) => { const 行 = e.target.closest('[data-号]'); if (行) 开改(行.dataset['号']); });
    表.addEventListener('keydown', (e) => {
      if (!编辑) return;
      if (e.key === 'Enter') {
        e.preventDefault();
        const 值 = String(e.target.value || '').trim();
        if (!值) { 题话('名字不能空着'); 画(); return; }
        if (编辑.号 === '新') 交('新建', 0, 值); else 交('更名', 编辑.号, 值);
      } else if (e.key === 'Escape') { 编辑 = null; 画(); }
      e.stopPropagation(); // 别串到全局快捷键（老板那套一键收发）
    });
    表.addEventListener('focusout', (e) => {
      if (!编辑 || !e.target || !e.target.dataset['输']) return;
      // ★延一拍再看焦点真去了哪：改名时焦点会在容器与输入框之间闪一下，立刻判"离开了"就把输入框自己撤了。
      setTimeout(() => { if (编辑 && !盘.contains(document.activeElement)) { 编辑 = null; 画(); } }, 60);
    });
    盘.querySelectorAll('[data-管]').forEach((钮) => {
      钮.onclick = () => {
        const 动 = 钮.dataset['管'];
        if (动 === '新建') { 选中 = '新'; 编辑 = { 号: '新', 名: '' }; 画(); return; }
        if (选中 === '0' || 选中 === '新') { 题话('先在表里点选一个主题'); return; }
        交(动, 选中, '');
      };
    });
    盘.querySelector('#题定').onclick = async () => {
      if (编辑) { 题话('先把名字那格定下来（回车或 Esc）'); return; }
      try {
        const 回 = await 取JSON('/会话归主题', { 会话ID: 会ID, 主题ID: 选中 === '新' ? 0 : 选中 });
        提示((回 && (回.文案 || 回.原因)) || (选中 === '0' ? '已退回「无主题」' : '已归档到「' + 名_of(选中) + '」'));
        盘.remove(); 描(true);
      } catch (错) { 题话('归档失败：' + 错); }
    };
    盘.querySelector('#题关').onclick = () => 盘.remove();
    盘.addEventListener('click', (e) => { if (e.target === 盘) 盘.remove(); }, true);
    // 打开时：预选这一行当前所属主题，并顺手数出每个主题名下几条会话（表右边那个数）
    取JSON('/左栏', { 分类: '全部' })
      .then((数回) => {
        const 会话们 = (数回 && 数回.会话) || [];
        会话们.forEach((会) => { const 键 = String(会.主题ID || 0); 数[键] = (数[键] || 0) + 1; });
        const 行 = 会话们.find((会) => String(会.会话ID) === String(会ID));
        if (行) 选中 = String(行.主题ID || 0);
      })
      .catch(() => { })
      .then(拉);
  }

  // ── 「结束进程」的进度跟踪（2026-12-02 老板令：不忙时也该很快，而且过程要看得见）──
  // 点下去到左栏转「未托管」，中间最快也要好几秒（插件取走 + 进程真退 + 探测 3 秒一拍）。
  // 原来这一段时间界面上一个字都没有，看着就是「操作失败」。这里把这段时间变成可见：
  // 那一行先标「结束中」，另开 1.2 秒一拍盯着它，真退了立刻报耗时。
  // ★只改显示、不动判据：死没死仍以服务端 进程ID／智能体状态 为准，这里一个字节都不写库。
  const 结束中 = new Map(); // 会话ID（字符串）→ 点下去的时刻
  const 结束等待毫秒 = 90000; // 超这么久还没退＝Pi 正忙，/q 得等它这一轮跑完，实话实说后收手
  let 结束拍 = null;
  const 停结束拍 = () => { if (结束拍) { clearInterval(结束拍); 结束拍 = null; } };
  const 结束盯梢 = () => {
    if (结束拍 || !结束中.size) return;
    结束拍 = setInterval(() => {
      const 现在 = Date.now();
      结束中.forEach((刻, 键) => {
        if (现在 - 刻 <= 结束等待毫秒) return;
        结束中.delete(键);
        提示('会话 #' + 键 + ' 到现在还没退：它可能正忙（退出令要等这一轮跑完），也可能那句没递到。要立刻掐这一轮用右键「停止处理」');
      });
      if (!结束中.size) { 停结束拍(); return; }
      // ★这里原先是 旧签='' + 描()：为了把「已令退」画出来，绕过签名闸门每 1.2 秒硬重画一次，
      //   数据一个字没动也把别人正要点的那行换掉。现在「结束中」已经并进签名（见下面 签），
      //   令下了/令解了签名自然变，描() 自己就知道该不该重画——相同就不重画。
      描(false);
    }, 1200);
  };

  // ── 搜会话（老板 2026-12-14 令：这一格输入文字后按回车＝按会话名称搜）───────
  // ★为什么在前端筛、不发给服务端：/左栏 每 5 秒就把**当前这一档**整份拉回来（下面那道签名闸门就是拿整份算的），
  //   名字筛选在手头这份上做就够了；为它单开一条查询就是多养一份真相。
  // ★只认回车、不随敲随筛：老板要的就是“回车就搜”那一下；一路筛还会把每 5 秒那一拍搅得行乱跳。
  //   匹配：会话名称 子串、大小写不敏感（没名称的行不参与——界面上它叫「无名称」）。
  const 搜框 = document.getElementById('搜会话');
  let 搜词 = '';
  const 按名筛 = (全) => {
    if (!搜词) return 全;
    return 全.filter((会) => String(会.名称 || '').toLowerCase().includes(搜词));
  };
  if (搜框) {
    搜框.addEventListener('keydown', (事) => {
      if (事.key !== 'Enter') return;
      事.preventDefault(); // 这格不在 form 里也不挡：万一哪天有人给它包个 form，回车就变成刷新页面
      搜词 = String(搜框.value || '').trim().toLowerCase();
      描(false); // 搜词 已经算进 签（见下），不会被那道“内容没变就不重画”的闸门挡回来
    });
  }

  const 描 = (收盘) => {
    const 单 = [];
    if (收盘) 单.push('刷新=1'); // 表单字段，不再拼查询串（老板：URL 只出现在入口）
    单.push('分类=' + encodeURIComponent(分类开())); // ★左栏 v2：每个分类就是一条查询，渲染共用同一套
    // ★主题下拉（老板 2026-12-05：选完档列表没反应）：只在「主题」页参与取数，选了哪一档就只列那一档。
    //   「未归档」的值就是 0，照传：那一档跟「无主题」页本来就是同一批，两边不打架。
    //   另两页（全部／无主题）不按档分，下面 画主题下拉() 把下拉置灰，不让人对着一个不起作用的框猜。
    if (分类开() === '主题') {
      const 主 = document.getElementById('主题选择');
      if (主 && 主.value !== '') 单.push('主题ID=' + encodeURIComponent(主.value));
    }
    return fetch('/左栏', {                          //   （旧 /会话列表 已脱钩，验过即删）
      method: 'POST', credentials: 'same-origin',
      // ★no-store：同 app.js 取JSON 那条。这里尤其要紧：拿到缓存旧应答会把“服务端已停”
      //   当成“列表没变”，左栏就冻在最后一帧，上面那颗绿灯也就跟着继续骗人。
      cache: 'no-store',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: 单.join('&'),
    })
    .then((响) => { if (!响.ok) throw new Error('HTTP ' + 响.status); return 响.json(); })
    .then((数) => {
      const 全 = 数.会话 || []; // 当前这一档的**整份**（没筛过）；筛是下面 按名筛 的事
      // ★把**当前这一档口径**（带主题／无主题／全部，上面那三档）下的左栏挂出去，给 chatbox.js 对选中态用。
      //   原先 校验会话 自己再发一枪、还固定按「全部」取，等于全站养着两套左栏结果：人一切档，
      //   它那份里没有当前这一行，就把人选中的会话判成“没了”、发送钮跟着锁死（2026-12-06 实测）。
      //   全站只留一套口径；顺带每 5 秒那趟重复查询也省了（同一条 SQL 不再打两遍）。
      //   表时刻 只在**取数成功**时推进：服务端停了／掉登录走 catch，它就不动，下面那个新鲜度闸门
      //   会让 校验会话 自己跳过本轮——不拿一份过期的表去清人的选中。
      window.左栏表 = 全;
      window.左栏表时刻 = Date.now();
      // ★「结束中」的账在 签 那一句之前就结：服务端回包一模一样时下面会提前 return，
      //   把结账挤到后面去就漏掉最后一拍（那一行已经转未托管了却一个字的都没有）。
      结束中.forEach((刻, 键) => {
        const 行 = 全.find((会) => String(会.会话ID) === 键);
        if (行 && Number(行.进程ID) > 0 && Number(行.智能体状态 || 0) !== 0) return; // 进程还在，继续盯
        结束中.delete(键);
        提示(行
          ? '会话 #' + 键 + ' 的进程已结束（' + ((Date.now() - 刻) / 1000).toFixed(1) + ' 秒）'
          : '会话 #' + 键 + ' 已从右栏消失（进程没了或这一行被移出当前分类）');
      });
      if (!结束中.size) 停结束拍();
      const 表 = 按名筛(全); // 界面只摆对上名字的；★左栏表 上面已经挂过没筛的那一份，这里筛不动它
      // 签名＝服务端回包 ＋ 这一格的搜词 ＋ 本机进度（哪些行已令退）。
      // ★为什么 结束中 也要算进来：它不在回包里，只算回包就会出现
      //   「本机状态变了、签名却没变 → 被这道闸门挡回来，已令退死活显示不出来」，
      //   而我上一次的对策是直接抹签名硬重画——那是拿"每 1.2 秒白画一次"换"能显示"，两头都错。
      // ★搜词 同理必须算进来：搜一次 回包一个字没变，不带进签名就是“搜了等于没搜”。
      const 签 = JSON.stringify(全) + '#' + 搜词 + '#' + [...结束中.keys()].sort().join(',');
      if (签 === 画左栏会话.旧签) return; // 内容一模一样就别重画，别把别人正要点的那行换掉
      画左栏会话.旧签 = 签;
      // ★归属账读不到时服务端自己退回全部，开一句提醒就行（同一个原因只说一次，不拖住 5 秒一拍刷屏）
      if (计数) {
        计数.textContent = String(表.length);
        // 筛过时把两个数都写上：只看一个数会把“这一档只剩 3 条”误当成会话被删了。
        计数.title = 搜词
          ? ('按名称筛过「' + 搜词 + '」：这一档共 ' + 全.length + ' 条，对上 ' + 表.length + ' 条（清空再回车＝撤掉）')
          : '';
      }
      if (!表.length) {
        // 空列表要说得出为什么空：主题页十有八九是那一档本来就还没东西；筛过就是名字没对上。
        区.innerHTML = '<span class="次要">'
          + (搜词 ? '名字里没有带「' + 编(搜词) + '」的会话（这一档共 ' + 全.length + ' 条，清空再回车撤掉这一格）'
            : (分类开() === '主题' ? '这一档主题下还没有会话' : '还没有会话，点上面的 ＋ 起一个'))
          + '</span>';
        return;
      }
      区.innerHTML = 表.map((会) => {
        // ★那颗圆点就只说一件事：实时会话托管表.智能体状态（老板 2026-12-02 定死，不再掺第二个判据）
        //   0 不在线/无智能体进程（灰） 1 挂着（绿） 2 在跑（橙红） 3 等你（黄）。
        //   服务端那边也是这么定的（会话托管.go：0 只能探测协程写，1/2/3 只有插件上报能写），
        //   颜色就是这四个值的直映射——一处真相，不拿 进程ID 插手。
        // ★为什么不再看 进程ID（上一版错就错在这儿）：它在服务重启那一刻被清零（托管表按 目录树 预建），
        //   可 Pi 进程不跟着死、还在上报状态——旧判据就把活着的会话画成灰「未托管」；
        //   而 状态=0（有进程但插件没心跳，真出事）又被当成“还没起进程”画成同一个灰，两件不同的事看不出差别。
        //   进程ID 降为悬浮提示里的补充信息（“壳 pid N”），不再参与颜色判定。
        const 态 = Number(会.智能体状态 || 0);
        const 壳 = Number(会.进程ID || 0);
        const 色 = ({ 1: '空闲', 2: '忙', 3: '等待审查' })[态] || '未托管';
        const 词 = ({ 1: '挂着（空闲）', 2: '在跑（忙）', 3: '等你' })[态] || '不在线（无智能体进程／插件未上报）';
        // ★盯梢中只改**文字**，颜色一律跟服务端 智能体状态 走。
        //   原先写 头色 = 盯 ? '忙' : 色，为了"让这段时间看得见"借用状态色，结果空闲的 Pi
        //   被画成橙色"忙"，老板据此以为那句 /q 被送进模型跑了一轮（2026-12-02）。
        const 盯 = 结束中.get(String(会.会话ID));
        // ★第二行（老板 2026-12-06 定）：**只摆上下文使用**，而且只摆给有智能体的那一行。
        //   这一行原先摆的是存档文件名（会话文件），该功能按老板令已淘汰；它携带的两个提示没丢：
        //   「还没会话文件」升到第一行的状态词后面（导引），「它自己在写哪份档」随会话文件一起退——
        //   那一键（自报档）本来就是内存字段、库里没这列，走数据库这条路永远传不上来。
        //   ★服务端那个内存字段（外部报档）已于 2026-12-06 按老板令删除：读方只剩测试，
        //   原串本来就在日志里（上报的档过不了运行根闸门 那句警告），别再往回加。
        const 导引 = 会.待接会话 ? ' · 还没会话文件：右键→切换会话，挑一份让它接手' : '';
        const 头词 = (盯 ? (态 > 0 ? '已令退（Pi 忙，等这轮跑完）' : '正在退出…') : 词) + 导引;
        const 头色 = 色;
        // 值长这样：70.3%/268k（百分比/上下文窗口，与 Pi 自己页脚那一句同一个形状）。
        // 空串＝这个插件还没报过（老插件没重载、或刚上线来不及报），一个字节也不占位。
        const 上下 = (态 > 0 && 会.上下文使用) ? '<span class="会上下" title="它自己报的上下文占用：百分比/上下文窗口大小">' + 净(会.上下文使用) + '</span>' : '';
        // 它在等结果等了多久（老板 2026-12-06 定）：数从插件每拍量过来（实时会话托管表.等候时间），
        // 跟 Pi 界面那一行末尾的 `Elapsed 4m 55s` 同一个口径。0 不占位：那一拍它没在等结果。
        // ★这一格可以一直涨下去——等一条十分钟的编译、等一个没人点的权限门，它没上限；
        //   界面上它就是在告诉你“这个智能体卡在这一步多久了”。
        const 等数 = Number(会.等候时间 || 0);
        const 死等 = 等数 >= 死等门槛毫秒;
        const 等 = (态 > 0 && 等数 > 0)
          ? '<span class="会等' + (死等 ? ' 会死等' : '') + '" title="'
            + (死等 ? '等过 3 小时了——多半卡在死循环，或在等一个没人点的权限门'
                    : '它在等结果回来，已经等了这么久（Pi 界面那一行末尾的 Elapsed）')
            + '">' + (死等 ? '死等 ' : '耗时 ') + 秒文(等数) + '</span>'
          : '';
        const 二行 = (上下 || 等) ? '<div class="会二">' + 上下 + 等 + '</div>' : '';
        // data-进程/data-态 给右键菜单判状态用；行内不再摆按钮（老板：动作全收进右键菜单）
        // 只有"有会话文件"的才有名称（目录树 记着）。外部方式接进来的进程没建档 → 名称空，
        // 圆点只说 智能体状态：有颜色＝插件在上报（1/2/3），灰＝不在线（状态 0，无进程或插件没心跳）。
        // 名称空就真的是无名称（点「+」起的智能体本来就是空，等人事后重命名）。
        // ★不猜谁是「外部接入」（老板 2026-11-30：动不了本台设备的人都不可能外部接入，
        //   他自己外部接入他自己知道）。左栏只管一件事：**哪个是新起来的**——
        //   次序全在服务端那条 ORDER BY（会话托管DAO 取全部记录）：**首连时间 整数倒序**（老板 2026-12-01）。
        //   刚连接上来、还没档的那批时间最新，天然在最上面等着被接上会话；不需要按有没有档再分组。
        const 有名 = 会.名称 && String(会.名称).trim();
        const 名 = 净(有名 ? 会.名称 : '无名称' + (会.进程ID ? ' · 进程 ' + 会.进程ID : ''));
        const 无主 = 会.会话ID && !Number(会.用户ID || 0); // 库里 用户ID=0＝还没人认过领（插件自己接入、或者历史存量）
        // ★项前不再摆 #会话ID（老板 2026-12-01）：左栏按 首连时间 排，会话ID 只是库里的内部编号、
        //   还会被回收重发，摆在名字前面只会让人拿它当顺序读。主键仍留在 data-会话 里给右键菜单用。
        const 头 = 名 + (无主 ? '（无主）' : '') + (盯 ? ' · 结束中' : '');
        return '<div class="会话' + (有名 ? '' : ' 无名') + '" data-会话="' + 会.会话ID + '" data-身份="' + 净(会.身份) + '" data-进程="' + (会.进程ID || 0) + '" data-态="' + 态 + '" data-名="' + 净(会.名称) + '" data-选中="' + (Number(会.选中) || 0) + '">' +
               '<div class="会话主"><i class="点 ' + 头色 + '" title="' + 头词 + (壳 ? ' · 壳 ' + 壳 : '') + '"></i>' +
               '<span class="会名' + (有名 ? '' : ' 灰字') + '">' + 头 + '</span></div>' + 二行 +
               '<span class="会更多" title="操作">…</span></div>';
      }).join('');
    })
    .catch((错) => { 区.innerHTML = '<span class="次要">会话清单读不到：' + 错 + '</span>'; });
  };

  // ── 左栏分类页签（老板 2026-12-01 定四页，2026-12-05 按令撤「我的」）。渲染函数一个都不改，只换参数。──
  const 页签们 = [['页全部', '全部'], ['页主题', '主题'], ['页无主题', '无主题']];
  // 主题下拉跟页签同一根轴：只有「主题」页拿它挑具体那一档，其它页置灰并说出为什么。
  const 画主题下拉 = () => {
    const 主 = document.getElementById('主题选择');
    if (!主) return;
    const 用得上 = 分类开() === '主题';
    主.disabled = !用得上;
    主.title = 用得上 ? '只看某一档主题（「未归档」在最后一项）。左栏列表与右边那个数跟着变。'
      : '这一页不按主题分，所以这个框不动；要看具体哪一档，点上面的「主题」。';
  };
  const 画页签 = () => {
    const 当 = 分类开();
    for (const [识, 分] of 页签们) { const 钮 = document.getElementById(识); if (钮) 钮.className = 当 === 分 ? '段 选' : '段'; }
    画主题下拉();
  };
  for (const [识, 分] of 页签们) {
    const 钮 = document.getElementById(识);
    if (钮) 钮.onclick = () => {
      try { sessionStorage.setItem('左栏分类', 分); } catch (e) { /* 隐私模式存不进：这一选就只活在当前这一页 */ }
      画页签(); 画左栏会话.旧签 = ''; 描(true);
    };
  }
  画页签();

  // 主题下拉变了：抹掉旧签（不抹会被「内容一模一样就别重画」那道闸门挡回来，看着像失灵）、立刻重画。
  // chatbox.js 在那同一个下拉上还挂了一手（发言取数），两边各管各的，互不覆盖。
  const 主题下拉 = document.getElementById('主题选择');
  if (主题下拉) 主题下拉.onchange = () => { 画左栏会话.旧签 = ''; 描(true); };

  // ── 右键菜单（老板 §左边栏）────────────────────────────────────────────
  // ★第 1 项「停止处理」是老板 2026-11-30 加的（就在最上面）。
  // 「托管会话」只在 智能体状态 = 0（这一行没进程）时摆出来（老板 2026-11-24 定，11-30 收窄成单向）：
  //   原来它在 智能体状态 > 0 时翻成另一面「取消托管」，老板 11-30 令删掉那面 —— 下面已有「结束进程」，重复。
  //   ★不再看 进程ID：那个号服务一重启就清零，而 Pi 进程不跟着死，照老判据会把还在跑的会话判成未托管、再点就双开。
  //   智能体状态 是插件活着就一直刷的实时上报，重启后仍在，比一个会被清零的号可靠。
  // 「结束进程」（老板 2026-11-29 加，排在删除会话上面）是现在唯一的收法：不砍进程，往这一行发一句 /q，
  //   让 Pi 自己收，见下面那一项的注释。服务端 /收摊（taskkill 树）这个端点还在，只是界面上不给入口了。
  // 重命名／主题归档／删除会话 早在 2026-11-22 就接上后端（/会话改名、/会话归主题、/会话删除）。
  //   ★重命名 从 2026-11-28 起是两边一起改：库里换名 ＋ 服务端递名字给 Pi（Pi 当前会话跟着改名）；
  //     文案里那句“Pi 那边最多一秒跟上／下次上线自动补上”是服务端给的，界面不自己猜在线不在线。
  // ★「查看存档」这一项已于 2026-11-30 按老板令删掉：左键点左栏那一行就把它同一份内容（archive.js）画进中间栏，
  //   菜单里再摆一个“只读”就是同一个视图两个入口。后端 /存档内容 照旧服 archive.js，没动。
  // 「我的发言」已于 2026-11-28 接上（/我的发言）：只拿**这一行那个会话**里我说的、还没作废的话。
  //   ★与发言框「+」里那项同名但不同口径：那一项是按顶栏主题捣一整档（走 /增量），这一项按会话走。
  //   数据口径全在服务端 我的发言.go，界面不自己判“这条是不是我说的”。
  // ★菜单词一律只摆动作本身，后面不拖括号补充（老板 2026-11-30 令）：原因与后果说在弹出来的确认框里。
  const 菜 = document.createElement('div'); 菜.id = '右键菜单'; document.body.appendChild(菜);
  let 刚开 = 0;
  const 藏 = () => { if (Date.now() - 刚开 < 250) return; 菜.style.display = 'none'; };
  // 表单提交（老板规矩：URL 只出现在入口，其余一律表单）。
  const 提 = (路, 参) => {
    // 优先走全局 提交表单：它带防连点闸门，左栏右键菜单连点不会多建/多发。
    // 拿不到就退回自己这份，宁可少一层闸门也不能不渲染（这段踩过一次 ReferenceError）。
    if (typeof 提交表单 === 'function') { 提交表单(路, 参); return; }
    const 表 = document.createElement('form'); 表.method = 'post'; 表.action = 路; 表.style.display = 'none';
    Object.keys(参).forEach((名) => {
      const 目 = document.createElement('input'); 目.type = 'hidden'; 目.name = 名; 目.value = 参[名];
      表.appendChild(目);
    });
    document.body.appendChild(表); 表.submit();
  };
  // 画菜单 把一项项摆出来并定位。抽出来是因为左栏现在有两套菜单：常规会话一套，
  // 排在表最前的“没会话文件”那批只有一项（切换会话）。
  const 画菜单 = (项, 左, 上, 底) => {
    菜.innerHTML = 项.map((字, 序) => '<a data-i="' + 序 + '"' + (字.灰 ? ' class="灰"' : '') + '>' + 字.词 + '</a>').join('');
    刚开 = Date.now();
    菜.style.display = 'block';
    菜.style.left = Math.max(6, Math.min(左, innerWidth - 230)) + 'px';
    菜.style.top = Math.max(6, Math.min(上, innerHeight - (底 || 250))) + 'px';
    菜.onclick = (点) => {
      const 条 = 点.target.closest('a'); if (!条) return;
      const 一 = 项[Number(条.dataset.i)]; 藏();
      // ★置灰那一项本来就没有 动（它只是个状态说明）：CSS 只给了 opacity／cursor:not-allowed，
      //   井没有 pointer-events:none，所以它点得动——直接 一.动() 就是一句 TypeError
      //   （「结束进程」置灰时同样中招，2026-12-14 查样式才发现）。灰条就让它什么都不得干。
      if (一 && typeof 一.动 === 'function') 一.动();
    };
  };
  // 开挑档窗 —— 「挑一份现成的会话档」那张弹框（老板叫它「会话列表单」；名字里的"派活"是历史遗留）。
  // 把 <exe>\sessions 下**现在没被任何进程用着**的会话文件列出来，每页 10 条、能翻页。现在两张脸：
  //   切换会话＝挑一份递给那个活着的进程去写（发 /切会话）；会话管理＝只挑着批删（发 /会话删除）。
  //
  // 2026-12-12 拆掉第三张脸「派活」（只把档记到那一行、等进程重启才生效）与 /派活 端点；更早 2026-12-06
  //   连"服务端造档"那条链（新建一份并派给它）一起拆了——会话文件都由智能体自己建。
  // ★挂 body、不进左栏：左栏 5 秒整栅重建，把弹窗塞进去会被连框带字一起抹掉（同 弹输入框 那条理由）。
  // ★两段式而不是「点一下就派」：档挂错了界面上没有反悔入口，所以点条目只算选中，
  //   还得再按下「切换」。少一次点击换一次误点，不划算。
  // ★走 取JSON 不走 提()：两个端点都回 JSON，而 提() 会整页导航把 JSON 当页面画（同 改名 那一处）。
  //
  // 2026-11-28 老板令：左栏右键再加一个「切换会话」，连的就是这同一个弹框（老板叫它「会话列表单」）。
  // 所以它按 模式 分两张脸：切换会话＝给活着的那个进程换一份档；会话管理＝只浏览、批删。
  //
  // 2026-12-02 接通（老板令：完成「切到这一份」）：切换会话走 /切会话（递一句「你接过这份会话继续干」，
  //   插件像 pi 自己 /resume 那样把那份的
  //   历史读进界面并接着写它，**进程不重开**）。★2026-12-03 纠正：上一版这里写的「插件调
  //   setSessionFile」是半载入——模型看得见历史、界面上是空的，老板没法判断切对没切对。
  // ★两种模式都只剩一件事：从列表里挑一份现成的档（那颗「新建一份」2026-12-06 已拆，见下面分页那条行尾的动作钮）。
  //   服务端那句「已经挂在会话#N 上」的挡语归 处理切会话 用。
  const 开挑档窗 = (身份, 模式) => {
    const 切 = 模式 !== '会话管理'; // 只剩两张脸：切换会话（给那个进程递令）／会话管理（只浏览批删）
    // ★第三种脸：会话管理（老板 2026-12-10 令，发言框「＋」菜单进来）。同一张候选列表，
    //   只用来挑着批删：没有那颗递令钮，也不需要 身份（它不递令给任何一个进程）。
    const 管 = 模式 === '会话管理';
    if (!身份 && !管) { 提示('这一行连身份都没有，切不了会话（刷一下左栏再试）'); return; }
    let 页 = 1, 总数 = 0, 每页 = 10, 选中 = null, 在忙 = false;
    // 勾中的档：文件 → 会话ID（就是 实时会话托管表.ID，与左栏那一行同一个号）。用 Map 不用 Set
    // 是因为**跨页**也得留着——翻两页各勾几条，最后按一个「删除」一次收干。
    const 勾 = new Map();
    let 本页 = [], 本页回 = null; // 全选只管本页，删了得能就地重画一次

    const 造 = (文字, 样) => { const 后 = document.createElement('button'); 后.type = 'button'; 后.textContent = 文字; if (样) 后.className = 样; return 后; };
    const 盘 = document.createElement('div');
    盘.className = '弹框 挑档窗';
    const 题 = document.createElement('span'); 题.className = '弹题';
    题.textContent = 管 ? '会话管理：勾选要扔的会话，按右边「删除」批量删（只删，不切）'
                       : '切换会话：挑一份现成的会话档，那个 Pi 接下来就写它（进程不重开）';
    const 列 = document.createElement('div'); 列.className = '挑档列';
    // ★全选（老板 2026-12-10 令：挑到最底行最左边，名字就叫「全选」）。它只管**本页**：候选几十页，
    //   一键勾穿全部再按删除实在太容易手滑，勾中的按文件跨页留着、删除一次收干。原先它单占一行摆在
    //   标题下，跟下面的「删除」隔着整个列表，勾完还得上下找按钮。
    const 全选 = document.createElement('input'); 全选.type = 'checkbox';
    const 选字 = document.createElement('span'); 选字.textContent = '全选';
    const 勾字 = document.createElement('span'); 勾字.className = '勾字';
    const 页行 = document.createElement('div'); 页行.className = '挑档页';
    const 上页 = 造('‹ 上一页'), 下页 = 造('下一页 ›'), 页字 = document.createElement('span');
    // ★上一页／页码／下一页 一律靠左，右边那一截让给动作钮（老板 2026-12-10 令：下一页往左挪）。
    //   顺带治一个老毛病：关闭／切到这一份 原来自己占一行，弹框一超出屏幕那行就掉到屏外，
    //   人只看得见分页行、找不到按钮。动作钮并进这条看得见的最底行，还省掉一行高度。
    const 撑 = document.createElement('span'); 撑.className = '撑';
    const 关闭 = 造('关闭'), 派这份 = 造('切换');
    // ★会话管理模式下这个钮**照样造、但不摆上底行**（下面 页行.append 里排除）：上面 画()／刷新勾态
    //   好几处要写它的 disabled 与 title，造而不摆就一处也不用判 null，改动面最小。
    派这份.disabled = true;
    派这份.className = '主'; // 这一步的主操作，跟「关闭」分色（样式在 app.css .挑档页 button.主）
    派这份.title = '把高亮选中那一份切给这个 Pi（进程不重开）；要一次删几份就勾上左边那些框';
    const 删除 = 造('删除'); 删除.disabled = true;
    // ★这个钮平时不红（老板 2026-12-10 令：不弹确认框，第一次点变红就是提醒，再点一下就是确认，
    //   超时就不再删）。红底因而留给「已武装」那一态，平时它跟「关闭」一个长相。
    删除.title = '第一次点＝变红提醒（一个也不删），两秒到五秒之间再点一下才真删：库里那行 状态=0，磁盘上那份存档一起删，不进回收站';
    // ★只有这一个动作（2026-12-06 老板令拆掉「新建一份并派给它」：会话文件都由智能体自己建，
    //   服务端不再凭空造一份）。两种模式都只有一件事：从列表里挑一份现成的档。
    页行.append(全选, 选字, 勾字, 上页, 页字, 下页, 撑, 删除, ...(管 ? [] : [派这份]), 关闭);
    盘.append(题, 列, 页行);
    document.body.appendChild(盘);

    let 已关 = false;
    const 关 = () => {
      if (已关) return;
      已关 = true;
      删解除(); // 窗口都关了，别让那个五秒计时器在背后空转
      document.removeEventListener('keydown', 键, true);
      document.removeEventListener('pointerdown', 外面, true);
      盘.remove();
    };
    const 键 = (事) => { if (事.key === 'Escape') { 事.preventDefault(); 事.stopPropagation(); 关(); } };
    const 外面 = (事) => { if (!盘.contains(事.target)) 关(); };
    document.addEventListener('keydown', 键, true);
    document.addEventListener('pointerdown', 外面, true);

    const 画 = (条们, 回) => {
      列.replaceChildren();
      选中 = null;
      派这份.disabled = true;
      本页 = 条们 || []; 本页回 = 回 || null;
      if (!条们.length) {
        const 空 = document.createElement('div');
        空.className = '挑档项 灰';
        // ★一句实话胜过一句笼统话（2026-12-03：开发环境整页 0 条，服务端只说「都被进程用着」，
        //   人根本分不清是真没了、被在线进程占着、还是被一个早散了的旧进程的死账挡着）。
        const 扫到 = (回 && 回.扫到) || 0;
        const 挡 = (回 && 回.挡住) || [];
        let 话 = 扫到 === 0
          ? '会话目录里一份 .jsonl 都没有。'
          : '会话目录里 ' + 扫到 + ' 份，此刻都不能挑：' + 挡.slice(0, 3).join('；') + (挡.length > 3 ? ' …' : '');
        if (!切 && !管) 话 += ' 或者先让那个 Pi 自己起一份会话（它会自己报上会话文件）。';
        空.textContent = 话;
        列.appendChild(空);
      }
      for (const 条 of 条们) {
        const 项 = document.createElement('div');
        项.className = '挑档项';
        const 号 = Number(条.会话ID) || 0;
        // ★两套选择各管各的，别混：勾选＝这批要删（可多选，给下面的「删除」批删）；
        //   点行＝高亮选中那一份（单选，给「切换」那颗钮）——一个 Pi 一次只能接一份档，
        //   切换没有批的意义。
        const 勾框 = document.createElement('input');
        勾框.type = 'checkbox';
        勾框.checked = 勾.has(条.文件);
        if (号 <= 0) {
          // 盘上有这份 .jsonl、库里却还没有有它的一行（会话ID=0），没东西可删。
          勾框.disabled = true;
          勾框.title = '这份盘上有、库里还没建行，没有可删的东西（要用它就点这一行，再按「切换」）';
        } else {
          勾框.title = '勾上它，右边的「删除」可以连着删一批';
        }
        勾框.addEventListener('click', (事) => 事.stopPropagation()); // 勾一下不该顺带把整行也选中
        勾框.addEventListener('change', () => {
          if (勾框.checked) 勾.set(条.文件, 号); else 勾.delete(条.文件);
          刷新勾态();
        });
        const 文 = document.createElement('div'); 文.className = '挑档文';
        const 名 = document.createElement('b'); 名.className = '挑档名';
        名.textContent = (条.名称 || '（未建档）') + (条.会话ID ? '　#' + 条.会话ID : '');
        const 小 = document.createElement('span'); 小.className = '挑档小';
        小.textContent = (条.文件 || '') + '　·　' + Math.max(1, Math.round((条.大小 || 0) / 1024)) + ' KB　·　' + (条.改于 || '');
        文.append(名, 小);
        项.append(勾框, 文);
        项.title = 管 ? '勾左边的框，再按右边「删除」批量删（这里只删，不切不派）'
                     : 切 ? '选中它，再按右边「切换」（勾框是另一回事：那是勾给「删除」批删的）'
                          : '选中它，再按右边「切换」';
        // ★会话管理模式下点行不高亮：高亮是「切换要作用在哪一份上」的凭据，这里两个钮都没摆，
        //   亮起来只会让人以为选中了就能按个什么键。
        if (管) 项.classList.add('不点');
        else 项.addEventListener('click', () => {
          选中 = 条;
          列.querySelectorAll('.挑档项').forEach((其) => 其.classList.remove('选中'));
          项.classList.add('选中');
          刷新勾态(); // 主钮能不能点统一在这里判（见 刷新勾态 里那一段）
        });
        列.appendChild(项);
      }
      刷新勾态();
    };
    // 刷新勾态 把「本页勾了几条／一共勾了几条」同步到全选框、计数与删除钮上。
    // 全选框的三态：本页可删的全勾上＝实勾，一条没勾＝空，勾了一半＝indeterminate。
    const 刷新勾态 = () => {
      删解除(); // 勾一变（含翻页、重画）就解除武装：文案里那个个数得跟当前勾的对得上；
               // 刚武装完乂让人接着勾，等于把危坠推到下一次误点附近
      const 可删 = 本页.filter((条) => Number(条.会话ID) > 0);
      const 本页已勾 = 可删.filter((条) => 勾.has(条.文件)).length;
      全选.checked = 可删.length > 0 && 本页已勾 === 可删.length;
      全选.indeterminate = 本页已勾 > 0 && 本页已勾 < 可删.length;
      勾字.textContent = 勾.size ? '已勾 ' + 勾.size + ' 项' : '';
      删除.disabled = 勾.size === 0 || 在忙;
      全选.disabled = 在忙; // 取数那一拍 本页 还是上一页的旧数据，这时候勾下去对不上号
      // ★高亮只能有一项（老板 2026-12-10 定）：点一行先把别的行 .选中 摘掉，只留这一行（见上面
      //   项点击那段）。切换永远只作用在**高亮那一项**上，跟勾了几条无关：勾选是喂「删除」
      //   批删的，两套各走各的，所以勾了多条也**不禁**这个钮——禁了反而像两者有关系。
      派这份.disabled = 在忙 || !选中;
      派这份.title = '把高亮选中那一份切给这个 Pi（进程不重开）；左边的勾是喂「删除」批删的，两者互不相干';
    };
    全选.addEventListener('change', () => {
      for (const 条 of 本页) {
        if (Number(条.会话ID) <= 0) continue;
        if (全选.checked) 勾.set(条.文件, Number(条.会话ID)); else 勾.delete(条.文件);
      }
      画(本页, 本页回); // 重画一次，把每行那个框同步上
    });
    const 翻 = () => {
      页字.textContent = '第 ' + 页 + ' / ' + Math.max(1, Math.ceil(总数 / 每页)) + ' 页　·　共 ' + 总数 + ' 条';
      上页.disabled = 页 <= 1 || 在忙;
      下页.disabled = 页 * 每页 >= 总数 || 在忙;
    };
    const 取 = async () => {
      在忙 = true; 翻(); 刷新勾态();
      列.textContent = '正在取列表…';
      try {
        const 回 = await 取JSON('/候选档', { 页码: 页, 每页: 每页 });
        if (!回 || 回.状态 !== 'ok') { 列.textContent = '列表没取到：' + ((回 && 回.原因) || '服务端没回话'); return; }
        每页 = 回.每页 || 每页; 总数 = 回.总数 || 0; 页 = 回.页码 || 页;
        画(回.条 || [], 回);
      } catch (错) {
        列.textContent = '列表取失败：' + 错;
      } finally {
        在忙 = false; 翻(); 刷新勾态();
      }
    };
    // 切 —— 「切到这一份」：递一句「你接过这份会话继续干」给那一个活着的进程（服务端 切会话.go）。
    // 插件那头走 ctx.switchSession（= /resume 真身）：**目标会话的历史会重画到那块屏上**，不是开一场空的。
    // ★服务端只挂账、**不改库里的归属**：谁写哪份档由插件下一拍上报的 实际档 定，会话托管 按档认主。
    //   所以切成功以后这一行的会话号会换（会话就是那份文件），提示里这句实话由服务端那句文案带着。
    const 切这一份 = async () => {
      if (在忙 || !选中) return;
      在忙 = true; 翻();
      try {
        const 回 = await 取JSON('/切会话', { 身份: 身份, 会话文件: 选中.文件 });
        if (回 && 回.状态 === 'ok') {
          提示(回.文案 || ('已递切档令：' + (选中.文件 || '')));
          关();
        } else {
          提示('切会话没成：' + ((回 && (回.原因 || 回.文案)) || '服务端没回话'));
          在忙 = false; 翻();
        }
      } catch (错) { 提示('切会话失败：' + 错); 在忙 = false; 翻(); }
    };
    上页.addEventListener('click', () => { if (页 > 1) { 页--; 取(); } });
    下页.addEventListener('click', () => { if (页 * 每页 < 总数) { 页++; 取(); } });
    关闭.addEventListener('click', 关);
    // 删勾中 批量删掉勾中的每一份（老板 2026-12-10 令：跟左栏右键「删除会话」是同一件事，
    // 只是能一批一起删）。
    // ★不弹确认框（老板同日改口径：第一次点变红就是提醒，再点一次就是确认，超时就不再删）。
    //   弹框盖在列表上，人看不到自己刚勾了哪几条、还得先关掉才对账，反而更容易点错。
    // ★确认窗口卡在 2 秒与 5 秒之间（老板 2026-12-10 令）：前 2 秒点不算——连点／双击误触正落在
    //   这一段；超过 5 秒自动解除，犹豫过了头就当没这回事。只有中间那三秒算「看清了再点」。
    // 后端只有按单个 会话ID 的 /会话删除（会话治理.go 会话删除），所以这里一条条**串着**调、
    // 不并发：服务端本来就串行执行 SQLite，并发只会排队，还看不出哪条到底怎么了；一条条来
    // 正好把每条的成败各自收进账。进程还在跑的那几条会被服务端自己拒（“先结束进程”），
    // 那一条进失败名单，其余照删。
    const 删冷却毫秒 = 2000, 删武装毫秒 = 5000;
    let 删武装 = 0, 删解锁 = null, 删计时 = null;
    const 删解除 = () => {
      删武装 = 0;
      if (删解锁) { clearTimeout(删解锁); 删解锁 = null; }
      if (删计时) { clearTimeout(删计时); 删计时 = null; }
      删除.textContent = '删除';
      删除.classList.remove('待确认');
    };
    const 真删 = async () => {
      const 项们 = [...勾.entries()]; // [文件, 会话ID]
      在忙 = true; 翻(); 刷新勾态();
      let 成 = 0;
      const 败 = [];
      for (const [件, 号] of 项们) {
        try {
          const 回 = await 取JSON('/会话删除', { 会话ID: 号 });
          if (回 && 回.状态 === 'ok') { 成++; 勾.delete(件); }
          else 败.push('#' + 号 + ' ' + ((回 && (回.原因 || 回.文案)) || '服务端没回话'));
        } catch (错) { 败.push('#' + 号 + ' ' + 错); }
      }
      提示('批量删除：成功 ' + 成 + ' 个'
        + (败.length ? '，失败 ' + 败.length + ' 个（' + 败.slice(0, 3).join('；') + (败.length > 3 ? ' …' : '') + '）' : ''));
      在忙 = false;
      取(); // 重拉本页：删掉的档要从候选里下去
      if (window.刷新左栏) window.刷新左栏(); // 左栏那些行跟着没，不等 5 秒那一拍
      刷新勾态();
    };
    const 删勾中 = () => {
      if (在忙 || 勾.size === 0) return;
      if (!删武装) {
        删武装 = Date.now();
        删除.classList.add('待确认'); // 红底在 app.css .挑档页 button.待确认
        // 冷却期里钮上直接写着「在等什么」，到点换文案：不然人不明白这钮怎么点不动，只会连点更密。
        删除.textContent = '别急 · 等 2 秒再点';
        删解锁 = setTimeout(() => {
          删解锁 = null;
          if (删武装) 删除.textContent = '再点一次确认删除 ' + 勾.size + ' 个';
        }, 删冷却毫秒);
        删计时 = setTimeout(() => {
          删计时 = null; 删解除();
          提示('已取消：变红后 5 秒内没点第二下，这批一个都没删');
        }, 删武装毫秒);
        return;
      }
      if (Date.now() - 删武装 < 删冷却毫秒) {
        // 不算确认，但也**不解除**：红着不动，让他过了两秒再点，不必从头武装一次。
        提示('手太快了 · 变红后隔两秒再点第二下才算确认（这里挡的是连点误删）');
        return;
      }
      删解除();
      真删();
    };
    派这份.addEventListener('click', 切这一份);
    // ★这一行必须排在 删勾中 定义**之后**。上一版把它跟上面那组绑定写在一起，const 还在暂时性
    //   死区（TDZ），当场抛 ReferenceError，整个函数从这里中断：最后一行 取() 没跑到（列表空白、
    //   页码没字、翻页钮没禁用），而 关() 里那句 删解除() 同样落在死区，于是关闭／点外面／Esc
    //   三条关窗路全抛错、窗子关不掉（老板 2026-12-10 报）。语法合法，node --check 拓不到。
    删除.addEventListener('click', 删勾中);
    取();
  };
  // 开会话管理 发言框「＋」菜单那一项的入口（菜单在 summary.js 摆，它跨文件只递这个函数）。
  // 不需要 身份：会话管理只浏览候选 + 批删，不递令给任何进程（见 开挑档窗 里的 管 分支）。
  window.开会话管理 = () => 开挑档窗('', '会话管理');
  // 问模型设置 与 取JSON 的差别只有一处，但是关键的：服务端把控制令挡下来时回的是 **400 + 一句人话**，
  //   而 取JSON 在 !ok 时直接抛「HTTP 400」——那句能办的话就丢了。这里把回包原样交出去，让调用方把原话说完。
  const 问模型设置 = async (字段) => {
    const 体 = Object.keys(字段).map((名) => encodeURIComponent(名) + '=' + encodeURIComponent(字段[名])).join('&');
    const 响 = await fetch('/模型设置', {
      method: 'POST', credentials: 'same-origin', cache: 'no-store',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: 体,
    });
    let 回 = null;
    try { 回 = await 响.json(); } catch (错) { 回 = null; }
    if (!回) throw new Error('HTTP ' + 响.status + '（服务端没回话）');
    return 回;
  };

  // 开换模窗 左栏右键「使用模型」那张卡（老板 2026-12-14 令，菜单名叫「使用模型」）：把所有能选的模型列出来，挑一个、按下
  //   「就这么换」，那一行的 Pi 就把**当前会话**换成它（只改那一台：Pi setModel 不动配置文件里的默认，
  //   所以跟「设置-模型」里那颗「启动默认使用」各管一头）。
  // ★清单就是「设置-模型」下面那张表同一份数据（动作=读取）：界面上有的这里就有，所见即所得。
  //   配置文件里没写的（Pi 自带的内置提供商之类）不在这一列里——标题明说，不假装这是全宇宙。
  // ★标题那句「现在用 …」是**现问那一台**（挂一条 /当前模型 令，最慢几秒）：先把列表摆出来，
  //   不让人对着一个空框干等；问到才补上去，问不到就在标题上说不问到了（呰白不装）。
  const 开换模窗 = async (会ID, 名) => {
    const 层 = document.createElement('div'); 层.className = '挑层';
    const 卡 = document.createElement('div'); 卡.className = '挑卡';
    const 题 = document.createElement('div'); 题.className = '挑题';
    const 列 = document.createElement('div');
    // 模型动辄几十上百个：不给这一列封顶，整张卡会顶出屏幕，下面的确定钮就看不见了。
    列.style.cssText = 'max-height:52vh;overflow-y:auto';
    const 底 = document.createElement('div'); 底.className = '挑底';
    const 取钮 = document.createElement('button'); 取钮.type = 'button'; 取钮.className = '挑钮'; 取钮.textContent = '取消';
    // 三颗钮（老板 2026-12-14 定的名字与顺序）：启动默认使用｜设为当前使用｜取消。两颗动作钮各写各的账：
    //   启动默认＝写 settings.json（新会话、新起来的 Pi 起手用它）；设为当前＝只改这一行 Pi 正在跑的会话。
    // ★为什么启动默认不能拿 Pi 的 setModel 去做：源码里 ExtensionAPI.setModel 不透出 options.persist
    //   （agent-session.ts:3652-3656：先查认证，再 `await this.setModel(model)` 不带 options）→ 它永远只改
    //   当前会话；写默认只能走服务端 设默认 那条写盘路。两者不是一个口子，所以分成两颗钮而不是一个开关。
    const 默钮 = document.createElement('button'); 默钮.type = 'button'; 默钮.className = '挑钮';
    默钮.textContent = '启动默认使用'; 默钮.disabled = true;
    默钮.title = '写进配置文件（settings.json 那对默认键）：新会话、新起来的 Pi 起手用它；不动任何在跑的 Pi。';
    const 确钮 = document.createElement('button'); 确钮.type = 'button'; 确钮.className = '挑钮 主';
    确钮.textContent = '设为当前使用'; 确钮.disabled = true;
    确钮.title = '挂一条控制令给那一行的 Pi，换它**当前这一条会话**在用的模型；配置文件一个字不动。';
    底.append(默钮, 确钮, 取钮);
    卡.append(题, 列, 底); 层.append(卡); document.body.appendChild(层);

    const 头 = '会话 #' + 会ID + (名 ? '　' + 名 : '') + '：挑一个模型（↑↓ 选，底下两颗钮各管一本账，Esc 取消）';
    let 现文 = '', 现尾 = '', 默认 = ''; // 现文＝这一行现在用谁；默认＝配置文件里的启动默认；现尾＝清单来源
    const 写题 = () => {
      题.style.whiteSpace = 'pre-line'; // 三行：标题／现在用谁｜启动默认／清单来源
      const 中 = [];
      if (现文) 中.push(现文);
      if (默认) 中.push('启动默认 ' + 默认);
      题.textContent = [头, 中.join('　｜　'), 现尾].filter(Boolean).join('\n');
    };
    写题();

    let 全 = [], 指 = -1, 项们 = [], 现值 = ''; // 现值＝那一行现在用的「provider/id」（小写，只用来比，不参与写）
    // 画选 只认 指 这一个真值：单选框、亮边、两颗动作钮的可点性全从它算，不另记一份（两处真相迟早漂）。
    const 画选 = () => {
      项们.forEach((件, 序) => {
        件.classList.toggle('选', 序 === 指);
        const 钉 = 件.querySelector('input[type="radio"]');
        if (钉) 钉.checked = 序 === 指;
      });
      确钮.disabled = 指 < 0; 默钮.disabled = 指 < 0;
    };
    // 标当前 把「现在用的那一个」标出来（老板 2026-12-14 令：当前模型要高亮）：单选框钉上、左边一道亮边、
    //   尾部补一句「现在用的」，并把它当默认选中项。现值是**现问**那一台换来的，比清单晚到，
    //   所以清单先摆出来、问到再回来钉；用户已经挑了别的就绝不抢他的选择，高亮照标。
    const 标当前 = () => {
      全.forEach((条, 序) => {
        const 名串 = (条.家 + '/' + 条.号).toLowerCase();
        const 是当前 = !!现值 && 名串 === 现值;
        const 是默认 = !!默认 && 名串 === 默认.toLowerCase();
        const 件 = 项们[序];
        if (!件) return;
        件.style.borderLeft = 是当前 ? '3px solid #4a9eff' : '3px solid transparent';
        const 态 = 件.querySelector('.挑态');
        // 两个身份分开标：这一行现在用谁（亮边＋字）与配置文件里的启动默认（只标字）——它们可以不是
        //   同一个，合成一句就是骗人。
        if (态) 态.textContent = [条.类, 条.窗].filter(Boolean).join(' · ')
          + (是当前 ? ' · 现在用的' : '') + (是默认 ? ' · 启动默认' : '');
        if (是当前 && 指 < 0) 指 = 序; // 默认就停在这一项
      });
      画选();
    };
    const 收 = () => { document.removeEventListener('keydown', 键, true); 层.remove(); };
    const 交 = async () => {
      if (指 < 0 || !全[指]) return;
      const 条 = 全[指];
      确钮.disabled = true; 取钮.textContent = '等回话…';
      let 回 = null;
      try {
        回 = await 问模型设置({ 动作: '设现用', 会话ID: 会ID, 提供商ID: 条.家, 模型ID: 条.号 });
      } catch (错) { 收(); 提示('会话 #' + 会ID + ' 没换成：' + 错); return; }
      收();
      // ★失败把原话贴回去，尤其是这一句：那一行的 Pi 跑的还是旧插件、不认这条控制令（服务端会先挡下来）。
      //   不拦就会把令当正文喂给模型，模型回你一大段「我做不到切换模型」（2026-12-14 实测翻过）。
      提示((回 && (回.文案 || 回.原因)) || ('已让会话 #' + 会ID + ' 换成 ' + 条.家 + '/' + 条.号));
    };
    // 交默认 按「启动默认使用」：写配置文件，不递令。**按完不关这张卡**——常见流程是
    //   「先把默认定下来，再顺手把自己这一行也换过去」，关掉就得重新等一轮模型表（那一头最慢几秒）。
    const 交默认 = async () => {
      if (指 < 0 || !全[指]) return;
      const 条 = 全[指];
      默钮.disabled = true; 取钮.textContent = '等回话…';
      let 回 = null;
      try {
        回 = await 问模型设置({ 动作: '设默认', 提供商ID: 条.家, 模型ID: 条.号 });
      } catch (错) {
        取钮.textContent = '取消'; 默钮.disabled = false; 提示('启动默认没设上：' + 错); return;
      }
      取钮.textContent = '取消'; 默钮.disabled = false;
      if (回 && 回.状态 === 'ok') {
        默认 = 条.家 + '/' + 条.号;
        标当前(); 写题(); // 标题与那一行的尾部标注都跟着新默认走
        提示((回 && 回.文案) || ('已把 ' + 默认 + ' 设为启动默认：新会话起手就是它，在跑的 Pi 不受影响'));
      } else 提示('启动默认没设上：' + ((回 && (回.文案 || 回.原因)) || '服务端没回话'));
    };
    function 键(事) {
      if (事.key === 'ArrowDown') { 事.preventDefault(); 事.stopPropagation(); 指 = 全.length ? (指 + 1) % 全.length : -1; 画选(); }
      else if (事.key === 'ArrowUp') { 事.preventDefault(); 事.stopPropagation(); 指 = 全.length ? (指 - 1 + 全.length) % 全.length : -1; 画选(); }
      else if (事.key === 'Enter') { 事.preventDefault(); 事.stopPropagation(); 交(); }
      else if (事.key === 'Escape') { 事.preventDefault(); 事.stopPropagation(); 收(); }
    }
    document.addEventListener('keydown', 键, true);
    取钮.onclick = () => 收();
    默钮.onclick = () => 交默认();
    确钮.onclick = () => 交();
    层.onclick = (事) => { if (事.target === 层) 收(); };

    // 清单**先问那一台 Pi 要**（老板 2026-12-14）：Pi 才是模型配置文件的消费者——内置提供商、
    //   enabledModels／--models 的 scope、认证状态都由它那份 modelRegistry 定；服务端读盘那份与它内存里
    //   那份一旦不同步，界面就成了「列表里有、点下去换不了」。问不到（旧插件不认这条令、或那一拍没回话）
    //   才退回读盘那一份，并在标题上明说是退回的，不让人以为看到的是那一台的真表。
    现文 = '（正问那一台 Pi 要它的模型表…）'; 写题();
    let 记 = '', 是Pi报的 = false;
    try {
      const 答 = await 问模型设置({ 动作: '可用模型', 会话ID: 会ID });
      const 串 = (答 && 答.可用模型) ? String(答.可用模型) : '';
      记 = String((答 && 答.模型表标记) || ''); // 空＝已重读 models.json 且只给了可用表
      if (答 && 答.状态 === 'ok' && 串) {
        串.split('\n').forEach((行) => {
          const 断 = 行.indexOf('/'); // provider 里不会有斜杠；模型 ID 里可能有（GGUF 全路径、hf 风格名）
          if (断 > 0) { 全.push({ 家: 行.slice(0, 断), 号: 行.slice(断 + 1), 类: '', 窗: '' }); 是Pi报的 = true; }
        });
        // ★一次收齐（老板 2026-12-14 令：「让插件一次性的把数据收集完整再发过来，以免等待很久」）：
        //   清单与「现在用哪个」是同一条控制令带回来的，启动默认由服务端读盘同批交回 → 这里不再另开一问。
        const 当 = String((答 && 答.当前模型) || '').trim();
        现值 = 当.toLowerCase();   // 比的是那一台报回来的原文（带反斜杠与空格）：只 trim＋小写
        默认 = String((答 && 答.全局默认) || '').trim();
        现文 = 当 ? ('现在用 ' + 当) : '没问到它现在用哪个（那一版插件的回报里没带这一行）';
        写题();
      } else {
        现文 = '问那一台要模型表没成：' + ((答 && (答.文案 || 答.原因)) || '无回话') + ' → 退回读配置文件那一份';
      }
    } catch (错) { 现文 = '问那一台要模型表没成：' + 错 + ' → 退回读配置文件那一份'; }
    if (!是Pi报的) {
      let 清 = null;
      try { 清 = await 问模型设置({ 动作: '读取' }); } catch (错) { 现文 += '；★连盘上那份也读不到：' + 错; 写题(); return; }
      (清.提供商 || []).forEach((提) => (提.models || []).forEach((任) => {
        全.push({ 家: String(提.id || ''), 号: String(任.id || ''), 类: String(提.chatroomCategory || ''), 窗: 任.contextWindow ? String(任.contextWindow) : '' });
      }));
    }
    全 = 全.filter((条) => 条.家 && 条.号)
      .sort((甲, 乙) => (甲.类 + '/' + 甲.家 + '/' + 甲.号).localeCompare(乙.类 + '/' + 乙.家 + '/' + 乙.号, 'zh'));
    if (!全.length) { 现尾 = '★一份可选模型都没拿到（那一台报空了，配置文件里也没写）'; 写题(); return; }
    项们 = 全.map((条, 序) => {
      const 件 = document.createElement('div');
      件.className = '挑项';
      // 单选框（老板 2026-12-14 令）：它的语义就是「先选一个、再定」，所以这里也从「点一下就换」改成
      //   两段式——点条目（或点那个圈）只算选中，再按底下那两颗钮之一才动手：手滑点错还有反悔的地方
      //   （同 开挑档窗 那句理由）。要快节奏就双击那一行（＝设为当前使用）。
      件.innerHTML = '<input type="radio" name="换模' + 会ID + '" tabindex="-1"><span class="挑名"></span><span class="挑态"></span>';
      件.querySelector('.挑名').textContent = 条.家 + '/' + 条.号;
      件.querySelector('.挑态').textContent = [条.类, 条.窗].filter(Boolean).join(' · ');
      const 钉 = 件.querySelector('input[type="radio"]');
      钉.style.cssText = 'accent-color:#4a9eff;margin:0 2px 0 0;flex:0 0 auto';
      钉.onclick = (事) => { 事.stopPropagation(); 指 = 序; 画选(); }; // 别让 radio 自己与整行各跑一遍
      件.onclick = () => { 指 = 序; 画选(); };
      件.ondblclick = () => { 指 = 序; 画选(); 交(); };
      件.style.borderLeft = '3px solid transparent'; // 现在用的那一项由 标当前 换成亮边
      return 件;
    });
    项们.forEach((件) => 列.appendChild(件));
    标当前(); // 现值多半还没到（现问要几秒）：先按「没有当前」摆好，到了 标当前 会再钉一次
    // 来源要说出口：那一台到底重读过配置文件没有、退过全表没有，不当面向人保密。
    const 来源 = !是Pi报的
      ? '★清单来自服务端读配置文件（没能问到那一台 Pi），可能与它真能换的那份不一样'
      : (记.indexOf('刷新失败') >= 0
        ? '★那一台重读配置文件没成（' + 记.replace('刷新失败:', '') + '），这份是它内存里的旧表，刚加的模型可能不在里面'
        : (记.indexOf('全表') >= 0
          ? '已重读配置文件；报的是全表（含没配认证的，选中了 Pi 会拒）'
          : '已让那一台先重读配置文件，报的是它现在的可用模型'));
    现尾 = '(' + 全.length + ' 个可选；' + 来源 + ')';
    写题(); 画选();

    // 退路：只有那条控制令**没能**带回「现在用哪个」（旧插件、或整条走了读盘那份）才另开一问补。
    // 新插件那一路这儿一个请求都不发——省下来的就是一整趟往返（那一头最慢几秒）。仍不 await：列表不该陪着站住。
    if (!现值 || !默认) {
    问模型设置({ 动作: '编辑区判定', 会话ID: 会ID }).then((答) => {
      if (!层.isConnected) return; // 框已经关了，不必再写
      if (!现值) 现文 = 答 && 答.当前模型 ? ('现在用 ' + 答.当前模型) : ('没问到它现在用哪个：' + ((答 && (答.当前模型话 || 答.文案)) || '无回话'));
      // 启动默认也在这个回包里（顺带读了盘上那对默认键）——一条令那份已经带来了就别再覆盖。
      if (!默认) 默认 = String((答 && 答.全局默认) || '').trim();
      写题();
      // ★比的是那一行报回来的原文：它带反斜杠与空格（llamcpp8079/<模型目录>\...\xx.gguf），
      //   所以只 trim＋小写，别拿 split／正则去猜形状。
      if (!现值) 现值 = String((答 && 答.当前模型) || '').trim().toLowerCase();
      标当前();
    }).catch(() => { if (层.isConnected && !现值) { 现文 = '没问到它现在用哪个'; 写题(); } });
    }
  };

  const 开 = (行, 左, 上) => {
    // ★老板 2026-12-06 令：右键与行末「…」也算**选中这一行**——库里 实时会话托管表.选中 立刻换到它，
    //   写成了就立刻重拉左栏，不等 5 秒那一拍。菜单里每一项（改名／结束进程／删除…）都围着
    //   “这一行”转，菜单所指必须跟库里那一行 选中 对上，否则菜单写着会话 #5、
    //   而库里还钉在会话 #3——滚屏、发言锚点、那些没会话文件的发言全指错行（收件人不看这里：发送时另弹「发给谁」挑）。
    // ★走 chatbox.js 那个唯一入口（左键用的就是它），不在这里另开一条写库的路：两处写就是两处真相。
    if (window.左栏点中) window.左栏点中(行);
    const 会ID = Number(行.dataset['会话']), 态 = Number(行.dataset['态'] || 0), 名 = 行.dataset['名'] || '';
    const 身份 = 行.dataset['身份'] || '';
    // ★排在表最前那批：没会话文件→没会话ID，托管/改名/存档/归档/删除 全都没有主键可使唤。
    //   唯一该做的就一件事：切换会话。有了会话ID 上面那一整套才归它（老板 2026-11-25）。
    if (!会ID) {
      画菜单([
        { 词: '切换会话', 动: () => 开挑档窗(身份, '切换会话') },
        { 词: '还没有会话文件：其余动作都用不上', 灰: 1 },
      ], 左, 上, 190);
      return;
    }
    const 项 = [
      // 老板 2026-11-30 令：菜单最上面加一项「停止处理」，作用就等同在那台 Pi 的屏幕上按一下 ESC。
      //   它砍的是**当前这一轮**：Pi 进程、会话档、左栏这一行统统不动，砍完还能接着说话。
      // ★跟下面那项「结束进程」的分工：这一项只掐这一轮（≈1 秒到 Pi，走回包 停止 键，见 停止处理.go），
      //   进程还在、砍完能接着说话；「结束进程」发一句 /q，Pi 自己收，手上的活跑完才真退。
      // ★只有「忙」才给点（老板 2026-11-30 补的一句）：那颗圆点橙红（智能体状态=2）就是真有一轮在跑，
      //   才用得上 ESC。空闲（绿）／等待审查／没进程 都没东西可砍，一律置灰（老板 11-30 令：灰条也不拖解释，菜单只摆动作）。
      //   （服务端 挂停止 不跟着卡这一道：abort 在空闲时本来就是 pi 自己的空转，两处判据只会漂成两处真相。）
      态 === 2 ? { 词: '停止处理', 动: async () => {
          // 走 取JSON 不走 提交动作：后者成功后要整页重载，把中间栏正读的存档甩没；
          //   而这一项本来也不需要重载——左栏 5 秒一拍自己会把圆点从「忙」刷回「空闲」。
          try {
            const 回 = await 取JSON('/停止处理', { 会话ID: 会ID });
            提示((回 && (回.文案 || 回.原因)) || '已提交停止处理');
          } catch (错) { 提示('停止处理失败：' + 错); }
        } }
             : { 词: '停止处理', 灰: 1 },
      // 老板 2026-11-28 令：每行都要有「切换会话」，连的是「会话列表单」那个弹框（同 开挑档窗）。
      { 词: '切换会话', 动: () => 开挑档窗(身份, '切换会话') },
      // 老板 2026-12-14 令：有智能体的那一行加一项「使用模型」（名字他定的：这一项就是给那一行挑一个模型用）——
      //   弹出全部可选模型，挑一个、确定，那一行的 Pi 就把当前会话换成它（只改那一台，settings.json 的默认不动）。
      // ★只有 态 > 0（圆点有色＝真有个 Pi 挂在上面）才给按：没进程就没人能换，跟「停止处理」一个做法——灰条不拖解释。
      态 > 0 ? { 词: '使用模型', 动: () => 开换模窗(会ID, 名) } : { 词: '使用模型', 灰: 1 },
      // ★老板 2026-11-30 令：原来这一项是「托管会话 / 取消托管」一对开关，「取消托管」删掉——
      //   下面那项「结束进程」就是收进程的入口，同一份菜单里摆两个是重复。
      //   「托管会话」留着，它只在没进程时摆（起进程，跟收进程不是一回事）；托管走 提交动作（fetch POST + 状态条回话，服务端这个端点已改回 JSON，不再 302）。
      //   服务端 /收摊（taskkill 硬砍进程树）端点原样保留，只是界面上不再给入口。
      ...(态 > 0 ? [] : [{ 词: '托管会话', 动: () => 提交动作('/托管会话', { 会话ID: 会ID }) }]),
      { 词: '重命名', 动: () => 弹输入框('会话改名', 名, '最多 60 字，留空不改', async (新) => {
          // ★名字没变也照发：服务端那笔“等 Pi 认账”的账只在内存里（改名.go），服务端一重启就没了。
          //   名字早改过、Pi 却还叫旧的，就得靠人再点一次同名把它补上；服务端是覆盖挂账，多这一发没副作用。
          // 走 fetch 不走 提()：/会话改名 回的是 JSON（会话治理.go 回JSON {状态,文案}），
          // 而 提() 会退回原生 form.submit() 整页导航，浏览器会把那一坨 JSON 当成页面画出来。
          // 成功后也不整页重载：左栏 5 秒自动重画（描），新名字自然会出来；Pi 那边最多一秒跟上。
          try {
            const 回 = await 取JSON('/会话改名', { 会话ID: 会ID, 名称: 新 });
            提示((回 && (回.文案 || 回.原因)) || '已提交改名');
          } catch (错) { 提示('改名失败：' + 错); }
        } ) },
      // ★老板 2026-11-30 令：「查看存档」删掉——左键点这一行已经把同一份档画进中间栏（archive.js），菜单里不再摆第二个入口。
      //   后端 /存档内容 照旧由 archive.js 使，一个字没动。
      { 词: '我的发言', 动: () => {
          // 数据源 /我的发言（会话ID 就是这一行）；summary.js 没加载就实话实说，不拿“没反应”骗人
          if (typeof 开我的发言 === 'function') { void 开我的发言(会ID, 名); return; }
          提示('我的发言没加载：summary.js 没取到（F12 看 Network）');
        } },
      { 词: '主题归档', 动: () => {
          // 不另开一个主题下拉：顶栏那个已经是左栏正在看的同一个主题，再摆一个就是两个真相。
          开主题归档(会ID); // ★不再拿顶栏主题、也不再 confirm：归档到哪由这个框里的组合框决定（老板 2026-12-01）
        } },
      // 「结束进程」（老板 2026-11-29 加，2026-12-02 改走控制令）：
      //   ★服务端只发一句「/结束进程」，翻译成 /q 是插件 命令表 的事（结束进程.go）。
      //   不再走 /发言 —— 一条「结束进程」画进聊天记录就是撒谎，谁也没说过这句话，
      //   它还白占一次撤回窗口和一整条 1→2→3 状态机跳转。
      //   ★不改 智能体状态：那一列只说真话（插件报 1/2/3、探测按 打开事件=0 写 0）。
      //     Pi 正忙时这一行照实显示「忙」，进度另写一句「已令退」，两者不互相冒充。
      //   ★没进程时置灰不给点：退出令不许攒着等它上线——那会让下一个进程刚睁眼就被敲死
      //     （老板 11-29：「那不是结束进程，那是埋雷」）。服务端那边同样过期作废不补投。
      态 > 0 ? { 词: '结束进程', 动: () => 弹确认框('结束会话 #' + 会ID + '　' + 名 + ' 的进程',
          '给它递一句「结束进程」，Pi 自己收：手上的活跑完、空下来那一刻才真退。\n正忙的话点了就是举个「该退了」的牌子，得等这一轮结束；要立刻掐这一轮用上面的「停止处理」。\n\n这一句不进聊天记录（它是控制指令，不是发言）。',
          '结束', async () => {
            try {
              const 回 = await 取JSON('/结束进程', { 会话ID: 会ID });
              if (回 && 回.状态 === 'ok') {
                结束中.set(String(会ID), Date.now());
                结束盯梢();
                描(false); // 不等 5 秒那一拍：结束中 已并进签名，描() 自己会看出"这行变了" 
                提示(回.文案 || ('已给会话 #' + 会ID + ' 递「结束进程」：Pi 空下来就退'));
              } else {
                提示('结束进程没发出去：' + ((回 && (回.原因 || 回.文案)) || '服务端没回话'));
              }
            } catch (错) { 提示('结束进程失败：' + 错); }
          }) }
        : { 词: '结束进程', 灰: 1 },
      { 词: '删除会话', 动: () => 弹确认框('删除会话 #' + 会ID + '　' + 名,
          // ★表名与列名按实现说话（老板 2026-12-02 令）：会话早就不在 目录树 上占行，
          //   库里那一行是 实时会话托管表，档路径在它自己的 会话文件全名 列（会话治理.go 会话删除）。
          //   原来这句写「目录树.内容」，等于告诉老板去一张根本不挨着的表里找这一行。
          // ★原来写「会话 ID 不回收」，与实现相反：会话删除 只写 状态=0，那一行留下的空槽
          //   会被 取空槽裸／收回空槽 按 ID 从小到大收回去重用（会话托管DAO.go），界面上说反了更坑人。
          '两件事一起做，都不进回收站：\n① 实时会话托管表 里这一行 状态=0，左栏不再显示（这个会话 ID 之后会被新起来的会话收回重用）；\n② 磁盘上那份会话文件（实时会话托管表.会话文件全名）直接删掉，找不回来。\n存档里的对话内容也就一起没了。\n\n进程还在跑的话先「结束进程」，等左栏这一行转成「不在线」再删——服务端对还在跑的进程会拒绝删。',
          '删除', async () => {
            // 走 取JSON 不走 提()：/会话删除 回的是 JSON，而 提() 会退回原生 form.submit() 整页导航，
            // 浏览器会把那一坨 JSON 当页面画出来（同 重命名 那一处）。左栏 5 秒自动重画，不重载。
            try {
              const 回 = await 取JSON('/会话删除', { 会话ID: 会ID });
              提示((回 && (回.文案 || 回.原因)) || '已提交删除');
            } catch (错) { 提示('删除会话失败：' + 错); }
          }) },
    ];
    // 底部留空按项数算（每项约 36px ＋ 上下内边）：写死一个数迟早被下一项顶穿——
    // 菜单拉到屏底外面就是把「删除会话」藏起来，让人误以为它没了。
    画菜单(项, 左, 上, 24 + 项.length * 36);
  };
  // 空白处右键＝启动智能体的第二个入口（原来的「起」表单已按老板令删除）。不带名称也不问名称，
  // 服务端落空名＝无名称；主题取界面上的 主题选择 下拉值，跟左栏看到的是同一个主题。
  // 空白处右键＝启动智能体的第二个入口（跟顶上那个「＋」同一个端点、同一个处理器）。
  // 不带名称也不带主题：服务端就只把进程起来，库里没有那一行，那些字段没有落点。
  const 开新建 = (左, 上) => {
    刚开 = Date.now();
    菜.innerHTML = '<a data-i="0">启动智能体</a>';
    菜.style.display = 'block';
    菜.style.left = Math.max(6, Math.min(左, innerWidth - 260)) + 'px';
    菜.style.top = Math.max(6, Math.min(上, innerHeight - 110)) + 'px';
    菜.onclick = (点) => {
      const 条 = 点.target.closest('a'); if (!条) return;
      藏(); 提('/启动智能体', {});
    };
  };
  区.addEventListener('contextmenu', (事) => {
    const 行 = 事.target.closest ? 事.target.closest('.会话') : null;
    事.preventDefault(); // 空白处也要挡掉浏览器原生菜单，否则这儿弹的是 Chrome 的菜单
    if (行 && 行.dataset['会话']) { 开(行, 事.clientX, 事.clientY); return; }
    开新建(事.clientX, 事.clientY);
  });
  // 行末「…」＝给不用右键的人一个入口，打开的是同一个菜单（老板 2026-11-20）
  const 应钮 = (事) => {
    const 钮 = 事.target.closest ? 事.target.closest('.会更多') : null;
    if (!钮) return;
    事.preventDefault(); 事.stopPropagation(); // 别被下面那个『点别处就收菜单』的监听吃掉
    const 行 = 钮.closest('.会话'), 块 = 钮.getBoundingClientRect();
    开(行, 块.left - 176, 块.bottom + 4);
  };
  // ★pointerdown 也接：万一 5 秒重画把节点换了，click 可能根本不发，按下这一下足够开菜单
  区.addEventListener('pointerdown', 应钮);
  区.addEventListener('click', 应钮);

  document.addEventListener('click', 藏);
  document.addEventListener('keydown', (事) => { if (事.key === 'Escape') 藏(); });
  区.addEventListener('scroll', 藏);
  描(true); // 打开页面这一段先收盘（手动刷新＝F5 也会走到这里）
  setInterval(() => 描(false), 5000); // 真刷新；上一版只往容器上盖了个时间戳属性，界面并不重画
  // 挂给顶栏那颗灯（app.js 连接() → 刷新全部）：点一下就把清单重拉一遍，不卡在下一拍那 5 秒上。
  window.刷新左栏 = () => { 画左栏会话.旧签 = ''; void 描(true); };
  // 只重画、不收盘：主题下拉填完（填主题() 在 app.js 前面那个 IIFE 里，是异步的）用它——
  // 不等这一拍，首帧会按「没收窄」多列一批，5 秒后才自己对上，看着像下拉慢半拍。
  window.重画左栏 = () => { 画左栏会话.旧签 = ''; void 描(false); };
})();
启动();

// 装链路探测 后台每 5 秒自动 连接() 一次：服务器半道停了灯自己转红，回来自己转绿。
// ★这就是治老板那一屏的主力——默认自动连，绿灯不用人管也是活的；点那颗钮只是提前跑一遍。
// 页面在后台（document.hidden）不跑，省得几十个标签页一起打服务端。
function 装链路探测() {
  if (链路拍) return;
  链路拍 = setInterval(() => { if (!document.hidden) 连接(); }, 5000);
}



// ── 手机右下角那颗常驻的 Esc 叉：已按老板 2026-12-07 令删除 ──────────────────────────
// 它本是为「手机上按不了 Esc、弹层消不掉」补的（2026-12-06）：一颗 ✕ 常驻右下，点它往 document
// 捕获阶段派一次 Escape。代价是它在每一屏都占住右下角，正好压在正文右下角与滚动条上——老板：碍事。
// 而它派的那次 Escape 对已经开着的层根本是“隔靴挠痒”：开着一张自带关闭入口的层时它无事可做，
// 真需要它的那些层自己也已经能关：
//   查看层（我的总结／我的发言／台账）→ 右上角那颗 ✕，只关本层（summary.js 加层关，app.css .层关）
//   设置层 #设置关・灯箱 .灯箱关・待办层关钮・模型窗 m叉；弹框/确认框/右键菜单/各类小菜单/挑框→ 点外面就关。
// 所以不需要一颗全局常驻的叉。以后要是又冒出“只能 Esc 关、又没处点外面”的层，
// 规矩是：给那一层自己长一颗右上角 ✕，不要再回到全局常驻这条路。

