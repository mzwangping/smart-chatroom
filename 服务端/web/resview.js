// 右栏资源管理器 —— 面包屑 + 此电脑 → 盘符 → 目录树，外加上传/下载/新建/改名/删除。
//
// 2026-12-01 重写。功能形状借鉴 <新版工程目录> 的右栏，但按本项目口径重接：
//   1. 一条 GET 都没有（除下载）：全部 POST 表单，URL 上永远只有 http://IP:端口（老板 11-23 定）；
//   2. 单文件上限 5G 由服务端报下来（单文件上限 字段），界面不写死数字——改配置那头的常量，
//      界面跟着变，不会出现「界面说 5G、服务端按 32MB 拒」这种两头打架；
//   3. 样式自己注一份（照 summary.js 的做法）：不挤进 app.css，也就不跟别人的改动撞车。
//
// 与 Pi 智能体无关：左栏那盏「托管中」是灰的，这里照样浏览、照样传文件。
// 本文件从不拼 innerHTML，节点全用 DOM 造。
'use strict';

(() => {
  const 样式 = `
/* ── 右栏资源管理器：栏位骨架（#右栏/#条右/--rw/body.收右）是 app.css 的，这里只管栏里的东西 ── */
.右栏体.有资源{padding:0;overflow:hidden;display:flex;flex-direction:column;min-height:0}
.资栏{display:flex;flex-direction:column;flex:1;min-height:0}
.资条{display:flex;align-items:center;gap:6px;padding:6px 8px;border-bottom:1px solid var(--边)}
.资条 b{font-size:12px;font-weight:600}
/* 面包屑：选中那一行的完整路径拆成可点的一段，点一段跳回树上那一层。它顶替了原来那行干说说的提示语。 */
.资屑{display:flex;flex-wrap:wrap;align-items:center;gap:1px;padding:4px 8px;
  border-bottom:1px solid var(--边);font-size:11px;line-height:1.5}
.资屑:empty{display:none}
.屑段{cursor:pointer;padding:0 3px;border-radius:3px;color:var(--次要);max-width:100%;
  overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.屑段:hover{background:var(--卡片底);color:var(--字)}
.屑段.当前{color:var(--字);font-weight:600;cursor:default}
.屑段.当前:hover{background:none;color:var(--字)}
.屑隔{color:var(--dim);flex:0 0 auto}
/* 状态行：只装真正发生过的文件操作的反馈（进进 · 报错 · 结果），没事就别占一块地方。
   两行封顶，多的进 title（手机上长按能看全）。 */
.资状{padding:4px 8px;font-size:11px;color:var(--次要);border-bottom:1px solid var(--边);
  word-break:break-all;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}
.资状:empty{display:none}
.资状.错{color:var(--红)}
.资树{flex:1;overflow:auto;padding:2px 0 12px}
.树行{display:flex;align-items:center;gap:4px;padding:2px 6px;font-size:12px;cursor:pointer;
  white-space:nowrap;user-select:none}
.树行:hover{background:var(--卡片底)}
.树行.选中{background:var(--选背);outline:1px solid var(--绿);outline-offset:-1px}
.树折{width:12px;flex:0 0 12px;text-align:center;color:var(--次要);font-size:11px}
.树标{flex:0 0 auto}
.树名{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis}
.树备{flex:0 0 auto;color:var(--dim);font-size:11px;margin-left:6px}
.树时{flex:0 0 auto;color:var(--dim);font-size:11px;margin-left:6px}
.树行.锁定 .树名{color:var(--次要)}
.树行.锁定 .树备::after{content:' 🔒';font-size:10px}
.树行.不可达{opacity:.5}
.树行.超限 .树备{color:var(--黄)}
.树注{padding:2px 10px 2px 28px;font-size:11px;color:var(--dim)}
.树注.错{color:var(--红)}
/* 手机上文件名被时间挤没了：把「月-日 时:分」单摘成 .树时 直接不显示。
   大小与盘符剩余空间留着——挑往哪儿存全靠它，时间不是。 */
@media (max-width:900px){.树时{display:none}}
/* 右键菜单：类名自成一套，不借 summary.js 的 .发菜单——那套样式归它注入，
   它没加载成功时我的菜单会掉成裸列表。 */
.资菜单{position:fixed;z-index:120;display:none;min-width:180px;max-width:min(320px,92vw);
  padding:4px;border-radius:6px;background:var(--卡片底);border:1px solid var(--borderMuted)}
.资菜单 a{display:block;padding:6px 10px;border-radius:5px;cursor:pointer;font-size:13px}
.资菜单 a:hover{background:var(--selectedBg)}
.资菜单 a.灰{opacity:.4;cursor:help}
.资菜单 a.灰:hover{background:none}
.资菜单 .项标{font-weight:600}
.资菜单 .项说{display:block;font-size:11px;color:var(--dim);margin-top:2px;line-height:1.35;white-space:normal}
.资菜单 .项危险 .项标{color:var(--红)}
.资菜单 a.确认{background:var(--toolErrorBg)}
.资菜单 a.确认 .项标{color:#fff}
`;

  const 取 = (id) => document.getElementById(id);
  const 树展开键 = 'scr.树展开';
  const 树节点表 = new Map(); // 规范化路径 → 节点
  let 树盘缓存 = null;        // 盘符一次页面加载问一次；要看新插的盘刷一下页面
  let 树选中行 = null;
  let 树当前节点 = null;      // 面包屑画的就是这一行的路径
  let 面包屑全展 = false;      // 路径很深时默认只收头尾，点一下省略号才全展开
  let 自展开名额 = 30;        // 恢复展开状态时的上限，防一开页几十层并发请求
  let 单文件上限 = 0;         // 服务端报下来的数，0＝还没问过

  function 装样式() {
    if (document.getElementById('资样式')) return;
    const 牌 = document.createElement('style');
    牌.id = '资样式';
    牌.textContent = 样式;
    document.head.appendChild(牌);
  }

  // ---- 路径小工具（形状全在服务端判，这里只管拼得对、比得准）----
  function 树键(路径) { return String(路径 || '').toLowerCase().replace(/[\\/]+$/, ''); }
  function 树规范(路径) {
    const 净 = String(路径).replace(/[\\/]+$/, '');
    return /^[A-Za-z]:$/.test(净) ? 净 + '\\' : 净;
  }
  function 树拼接(父, 名) { return String(父).replace(/[\\/]+$/, '') + '\\' + 名; }
  function 基名(路径) { return String(路径).replace(/^.*[\\/]/, ''); }
  function 树上级(节点) {
    if (!节点) return '';
    if (节点.上级 !== undefined) return 节点.上级;
    const 净 = 树规范(节点.路径);
    if (/^[A-Za-z]:\\$/.test(净)) return '';
    const 上 = 净.replace(/[\\/][^\\/]*$/, '');
    return 上 === 净 ? '' : 上;
  }
  // 编下载段 与 服务端 下载URL 同一规则：base64url、不带填充。
  // 不用百分号编码：路径里全是 : 和 \，编码后带 %2F，而 Go 的 mux 拿已解码路径匹配会打架。
  function 编下载段(路径) {
    const 节 = new TextEncoder().encode(路径);
    let 二进 = '';
    for (let i = 0; i < 节.length; i += 8192) {
      二进 += String.fromCharCode.apply(null, 节.subarray(i, i + 8192));
    }
    return btoa(二进).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }
  function 字节人话(字节) {
    if (typeof 字节 !== 'number') return '';
    if (字节 >= 1099511627776) return (字节 / 1099511627776).toFixed(2) + 'T';
    if (字节 >= 1073741824) return (字节 / 1073741824).toFixed(2) + 'G';
    if (字节 >= 1048576) return (字节 / 1048576).toFixed(1) + 'M';
    if (字节 >= 1024) return Math.round(字节 / 1024) + 'K';
    return 字节 + 'B';
  }
  function 日期人话(毫秒) {
    if (!毫秒) return '';
    const 日 = new Date(毫秒);
    const 补 = (n) => String(n).padStart(2, '0');
    return `${日.getMonth() + 1}-${日.getDate()} ${补(日.getHours())}:${补(日.getMinutes())}`;
  }
  function 上限话() { return 单文件上限 ? 字节人话(单文件上限) : '5G'; }

  // ---- 与服务端对话 ----
  // 不用 app.js 的 取JSON：它非 2xx 直接抛 HTTP xxx，把服务端那句人话原因（「不在放行的资源根里，
  // 能进的根是…，加一行 资源根= 就行」）整个丢了。资源这一路的报错全是靠那句话才能自助的。
  async function 请(路径, 字段) {
    const 体 = new URLSearchParams();
    for (const 名 in 字段 || {}) {
      const 值 = 字段[名];
      if (Array.isArray(值)) 值.forEach((份) => 体.append(名, 份));
      else 体.append(名, 值 == null ? '' : 值);
    }
    const 响 = await fetch(路径, {
      method: 'POST', credentials: 'same-origin',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: 体.toString(),
    });
    const 回 = await 响.json().catch(() => null);
    if (!回 || 回.状态 !== 'ok') {
      const 错 = new Error((回 && 回.原因) || ('HTTP ' + 响.status));
      错.状态码 = 响.status;
      throw 错;
    }
    if (回.单文件上限) 单文件上限 = 回.单文件上限;
    return 回;
  }

  // ---- 右栏状态位 ----
  function 报(文本, 是错) {
    const 位 = 取('资源状态');
    if (!位) return;
    位.textContent = 文本;
    位.title = 文本;
    位.classList.toggle('错', !!是错);
  }

  // ---- 树 ----
  function 图标(种类, 名) {
    if (种类 === 'pc') return '🖥';
    if (种类 === 'drive') return '💾';
    if (种类 === 'pin') return '📌';
    if (种类 === true) return '📁';
    return /\.jsonl$/i.test(名 || '') ? '💬' : '📄';
  }

  function 建树节点(路径, 名, 种类, 深度, 备注, 父容器, 父) {
    const 行 = document.createElement('div');
    行.className = '树行';
    if (种类 === 'drive' || 种类 === 'pc') 行.classList.add('树盘');
    行.style.paddingLeft = (深度 * 12) + 'px';
    const 折 = document.createElement('span'); 折.className = '树折';
    const 标 = document.createElement('span'); 标.className = '树标'; 标.textContent = 图标(种类, 名);
    const 名位 = document.createElement('span'); 名位.className = '树名'; 名位.textContent = 名;
    名位.title = 路径 || '此电脑';
    const 备 = document.createElement('span'); 备.className = '树备';
    // 备注尾巴上那个「月-日 时:分」单拆成 .树时：窄屏直接不显示——手机上文件名被时间挤没了，
    // 而大小与盘符剩余空间得留着（挑往哪儿存全靠它，时间不是）。按格式认，不靠位置切。
    const 全备 = String(备注 || '');
    const 拆 = 全备.match(/^(.*?)\s*(\d{1,2}-\d{1,2} \d{2}:\d{2})$/);
    备.textContent = 拆 ? 拆[1] : 全备;
    行.append(折, 标, 名位, 备); // ★少了这一句，整行就是个空 div：界面上只有一排空白行
    if (拆) {
      const 时位 = document.createElement('span');
      时位.className = '树时';
      时位.textContent = 拆[2];
      行.appendChild(时位);
    }
    const 包 = document.createElement('div');
    const 子 = document.createElement('div'); 子.hidden = true;
    包.append(行, 子);
    父容器.appendChild(包);
    const 是目录 = 种类 === true || 种类 === 'pc' || 种类 === 'drive' || 种类 === 'pin';
    const 节点 = { 路径, 名, 种类, 是目录, 行, 折, 子, 已加载: false, 已展开: false, 深度, 父: 父 || null };
    if (路径) 树节点表.set(树键(路径), 节点);
    if (是目录) 节点.折.textContent = '+';
    节点.折.addEventListener('click', (事件) => { 事件.stopPropagation(); void 开合(节点); });
    行.addEventListener('click', () => 选中行(节点));
    // 双击是开关而不是「强制展开」：写死强制的话展开后就再也关不上，只能去点那 12px 的三角。
    行.addEventListener('dblclick', () => { if (是目录) void 开合(节点); });
    行.addEventListener('contextmenu', (事件) => {
      事件.preventDefault();
      选中行(节点);
      弹菜单(资源菜单(节点), 事件.clientX, 事件.clientY);
    });
    return 节点;
  }

  function 选中行(节点) {
    if (树选中行) 树选中行.classList.remove('选中');
    树选中行 = 节点.行;
    树当前节点 = 节点;
    节点.行.classList.add('选中');
    // 行上挂一个节点句柄：拖拽上传要从 DOM 行反查回节点。比另养一张反查表少一处会不同步的东西。
    节点.行.__节点 = 节点;
    刷面包屑(节点);
  }

  // 祖先链 从根（此电脑）排到该节点。链上每一层都是被展开出来的，节点表里一定摸得到。
  function 祖先链(节点) {
    const 链 = [];
    for (let 当 = 节点; 当; 当 = 当.父) 链.unshift(当);
    return 链;
  }

  // 刷面包屑 把当前路径拆成一段一段。深层路径默认只留「此电脑 … 末三层」，
  // 不然十几层的网络盘能把树顶下去半屏；点省略号就全展开。
  function 刷面包屑(节点) {
    const 屑 = 取('资源面包屑');
    if (!屑) return;
    if (!节点) { 屑.replaceChildren(); return; }
    const 链 = 祖先链(节点);
    const 限 = 7;
    let 显 = 链;
    if (!面包屑全展 && 链.length > 限) 显 = [链[0], null].concat(链.slice(-(限 - 2)));
    屑.replaceChildren();
    显.forEach((段节点, 序) => {
      if (序) {
        const 隔 = document.createElement('span');
        隔.className = '屑隔';
        隔.textContent = '›';
        屑.appendChild(隔);
      }
      const 段 = document.createElement('span');
      if (!段节点) {
        段.className = '屑段';
        段.textContent = '…';
        段.title = '展开完整路径：' + (节点.路径 || '此电脑');
        段.addEventListener('click', () => { 面包屑全展 = true; 刷面包屑(树当前节点); });
        屑.appendChild(段);
        return;
      }
      const 末段 = 段节点 === 链[链.length - 1];
      段.className = '屑段' + (末段 ? ' 当前' : '');
      段.textContent = 段节点.名;
      段.title = 段节点.路径 || '此电脑';
      段.addEventListener('click', () => 跳到(段节点));
      屑.appendChild(段);
    });
  }

  // 跳到 从面包屑回树上那一行：先把折起来的祖先张开，否则 scrollIntoView 对 hidden 行没反应。
  function 跳到(节点) {
    祖先链(节点).forEach((上) => {
      if (上 !== 节点 && 上.是目录 && 上.子.hidden) void 开合(上, true);
    });
    选中行(节点);
    节点.行.scrollIntoView({ block: 'nearest' });
  }

  function 记一行(节点, 文本, 是错) {
    const 注 = document.createElement('div');
    注.className = '树注' + (是错 ? ' 错' : '');
    注.textContent = 文本;
    节点.子.appendChild(注);
  }

  function 存展开() {
    try {
      const 留 = [...树节点表.values()]
        .filter((n) => n.路径 && n.是目录 && n.已展开).map((n) => n.路径).slice(-200);
      localStorage.setItem(树展开键, JSON.stringify(留));
    } catch (错) { /* 记不住只是少了记忆，不影响浏览 */ }
  }
  function 该展开(路径) {
    if (!路径 || 自展开名额 <= 0) return false;
    自展开名额--;
    try {
      return (JSON.parse(localStorage.getItem(树展开键) || '[]')).some((x) => 树键(x) === 树键(路径));
    } catch (错) { return false; }
  }

  async function 装目录(节点) {
    节点.子.replaceChildren();
    let 数据;
    try {
      数据 = await 请('/资源列目录', { 路径: 节点.路径 });
    } catch (错) {
      记一行(节点, '打不开：' + 错.message, true); // 服务端那句原因原样端出来，别只报个 HTTP 403
      return;
    }
    const 加 = async (项, 是目录) => {
      const 全 = 树拼接(数据.路径, 项.名);
      const 超限 = !是目录 && 项.超限;
      // 备注尾巴必须落在「月-日 时:分」上，窄屏才拆得出 .树时 把它隐掉；
      // 所以上限那句只能往 后 追，不能夹在大小与时间中间（夹进去时间就认不出来了）。
      const 备 = 是目录 ? 日期人话(项.改动) : 字节人话(项.字节) + ' ' + 日期人话(项.改动);
      const 子 = 建树节点(全, 项.名, 是目录, 节点.深度 + 1, 备, 节点.子, 节点);
      子.字节 = 项.字节;
      if (超限) {
        子.行.classList.add('超限');
        子.行.title = '单文件上限 ' + 上限话() + '：这份太大，下载钮是灰的';
        const 备位 = 子.行.querySelector('.树备');
        if (备位) 备位.textContent += '（超 ' + 上限话() + '）';
      }
      if (项.联接) {
        子.行.title = (子.行.title ? 子.行.title + '｜' : '') + '软链/联接，能不能进去由服务端的路径闸门定';
      }
      if (项.锁定) {
        子.行.classList.add('锁定');
        子.行.title = '核心程序／配置／数据库／会话根／日志：程序不碰它';
      }
      if (是目录 && 该展开(全)) await 开合(子, true);
    };
    for (const 项 of (数据.目录 || [])) await 加(项, true);
    for (const 项 of (数据.文件 || [])) await 加(项, false);
    if (数据.截断) 记一行(节点, `这个目录条目很多，只列了前 ${数据.条目上限} 条`);
    if (!(数据.目录 || []).length && !(数据.文件 || []).length) 记一行(节点, '空目录');
  }

  async function 装盘符(节点) {
    节点.子.replaceChildren();
    if (!树盘缓存) {
      try { 树盘缓存 = await 请('/资源盘符', {}); }
      catch (错) { 记一行(节点, '问不到这台机器的磁盘：' + 错.message, true); return; }
    }
    // 钉住的快捷节点（运行根/会话根/日志/附件仓库…）由服务端给：路径让它猜迟早猜错。
    for (const 钉 of (树盘缓存.钉 || [])) {
      const 子 = 建树节点(树规范(钉.路径), 钉.名称, 'pin', 节点.深度 + 1, '', 节点.子, 节点);
      if (该展开(钉.路径)) await 开合(子, true);
    }
    for (const 盘 of (树盘缓存.盘符 || [])) {
      const 名 = (盘.卷标 ? 盘.卷标 + ' ' : '') + String(盘.根).slice(0, 2);
      const 备 = 盘.总量 ? 字节人话(盘.可用) + ' 空' : '';
      const 子 = 建树节点(盘.根, 名, 'drive', 节点.深度 + 1, 备, 节点.子, 节点);
      子.行.title = 盘.种类 || '';
      if (盘.放开 === false) {
        子.行.classList.add('不可达');
        子.行.title = '这块盘被 聊天室配置.txt 的 资源根= 收窄掉了（那行写了值就是完全替代）；'
          + '想放开整台机器的盘，把它留空再重启服务端';
      }
      if (该展开(盘.根)) await 开合(子, true);
    }
  }

  async function 开合(节点, 强制) {
    if (!节点 || !节点.是目录) return;
    if (!节点.已加载) {
      节点.折.textContent = '…';
      if (节点.种类 === 'pc') await 装盘符(节点); else await 装目录(节点);
      节点.已加载 = true;
    }
    节点.已展开 = 强制 === undefined ? !节点.已展开 : !!强制;
    节点.子.hidden = !节点.已展开;
    节点.折.textContent = 节点.已展开 ? '−' : '+';
    // 展开和收起都存：存展开() 按当前状态重算整份名单，只在展开时存的话，收起的路径会留在
    // localStorage 里，刷新后自己张开——等于「记性比你好」。
    if (节点.路径) 存展开();
  }

  async function 重开(目录节点) {
    if (!目录节点) { 装树(); return; }
    目录节点.已加载 = false;
    await 开合(目录节点, true);
  }

  function 装树() {
    树节点表.clear();
    树选中行 = null;
    自展开名额 = 30;
    const 容器 = 取('资源树');
    if (!容器) return;
    容器.replaceChildren();
    const 根节点 = 建树节点('', '此电脑', 'pc', 0, '', 容器);
    刷面包屑(根节点); // 一开页面包屑就是「此电脑」，不是空一条横杠
    void 开合(根节点, true);
  }

  // ---- 右键菜单（自成一套：不借 summary.js 的私有 弹菜单，跨文件动它的状态早晚撞车）----
  let 菜单节点 = null;
  let 刚开菜单 = 0;
  function 关菜单() { if (菜单节点) 菜单节点.style.display = 'none'; }
  function 弹菜单(项集, 左, 上) {
    if (!菜单节点) {
      菜单节点 = document.createElement('div');
      菜单节点.className = '资菜单';
      document.body.appendChild(菜单节点);
      document.addEventListener('click', (事) => {
        if (Date.now() - 刚开菜单 < 250 || 菜单节点.contains(事.target)) return;
        关菜单();
      });
      document.addEventListener('keydown', (事) => { if (事.key === 'Escape') 关菜单(); });
    }
    菜单节点.replaceChildren();
    项集.forEach((项) => {
      const 条 = document.createElement('a');
      if (项.灰) 条.className = '灰';
      if (项.危险) 条.classList.add('项危险');
      const 标 = document.createElement('span');
      标.className = '项标';
      标.textContent = 项.名;
      条.appendChild(标);
      if (项.说明) {
        const 说 = document.createElement('span');
        说.className = '项说';
        说.textContent = 项.说明;
        条.appendChild(说);
      }
      // 灰项也留 click：点一下把「为什么点不动」写进状态位，而不是让人对着灰杬猜。
      条.addEventListener('click', () => {
        if (项.灰) { 关菜单(); 报(项.名 + '：' + (项.说明 || '这儿不能做'), true); return; }
        if (!项.危险) { 关菜单(); 项.动作(); return; }
        // 危险项：第一下只变红问一句，1.5 秒内再点才真做。不用 confirm()——它挂住整页 JS，
        // 手机上也没法用；菜单一关确认态随 replaceChildren 天然归零，不必自己维护状态机。
        if (!条.dataset.确认) {
          条.dataset.确认 = '1';
          条.classList.add('确认');
          标.textContent = 项.确认 || '再点一次确认';
          setTimeout(() => {
            if (条.dataset.确认 === '1' && 标.isConnected) {
              条.dataset.确认 = '';
              条.classList.remove('确认');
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
    菜单节点.style.display = 'block';
    const 尺 = 菜单节点.getBoundingClientRect();
    菜单节点.style.left = Math.max(6, Math.min(左, innerWidth - 尺.width - 8)) + 'px';
    菜单节点.style.top = Math.max(6, Math.min(上, innerHeight - 尺.height - 8)) + 'px';
  }

  // ---- 各项动作 ----
  function 资源目录(节点) { // 动作落点：目录就是它自己，文件是它所在那个目录
    if (!节点.路径) return '';
    return 节点.是目录 ? 节点.路径 : 树上级(节点);
  }

  async function 重开所在(节点) {
    const 目录 = 资源目录(节点);
    await 重开(目录 ? 树节点表.get(树键(目录)) : null);
  }

  function 资源新建(节点) {
    const 目录 = 资源目录(节点);
    弹输入框('新建文件夹', '新文件夹', '建在：' + 目录, async (名) => {
      名 = String(名 || '').trim();
      if (!名) return;
      try {
        await 请('/资源新建', { 路径: 树拼接(目录, 名) });
        报('已建 ' + 名);
        await 重开所在(节点);
      } catch (错) { 报('建不了：' + 错.message, true); }
    });
  }

  function 资源改名(节点) {
    const 目录 = 资源目录(节点);
    弹输入框('重命名', 节点.名, '只改这一个名字', async (名) => {
      名 = String(名 || '').trim();
      if (!名 || 名 === 节点.名) return;
      try {
        const 果 = await 请('/资源改名', { 从: 节点.路径, 到: 树拼接(目录, 名) });
        报('已改名为 ' + 基名(果.到 || 名));
        await 重开所在(节点);
      } catch (错) { 报('改不了：' + 错.message, true); }
    });
  }

  async function 资源删除(节点) {
    try {
      const 果 = await 请('/资源删除', { 路径: [节点.路径] });
      const 跳 = 果.跳过 || [];
      if (跳.length) {
        报('没删掉：' + (跳[0].原因 || '服务端拒了'), true);
        await 重开所在(节点);
        return;
      }
      报('已删 ' + 基名(节点.路径) + '（不进回收站）');
      节点.行.parentElement.remove(); // 直接摘行，不整层重拉：重拉会把人正看着的展开状态打散
      if (树选中行 === 节点.行 && 节点.父) 选中行(节点.父); // 拿掉的正是当前行：面包屑跟到上级，别停在一个没了的行上
    } catch (错) { 报('删不了：' + 错.message, true); }
  }

  function 资源下载(节点) {
    const 链接 = document.createElement('a');
    链接.href = '/资源下载/' + 编下载段(节点.路径);
    链接.download = '';
    链接.click(); // 同源 <a> 自动带 cookie，不把令牌塞进 URL（那会落进浏览器历史与访问日志）
    报('开始下载 ' + 节点.名 + (typeof 节点.字节 === 'number' ? '（' + 字节人话(节点.字节) + '）' : ''));
  }

  let 上传控件 = null;
  function 资源上传(节点) {
    const 到 = 节点.路径;
    if (!上传控件) {
      上传控件 = document.createElement('input');
      上传控件.type = 'file';
      上传控件.multiple = true;
      上传控件.style.display = 'none';
      document.body.appendChild(上传控件);
      上传控件.addEventListener('change', () => 交上传(上传控件.files, 上传控件.dataset.to));
    }
    上传控件.dataset.to = 到;
    上传控件.value = ''; // 同一次挑了同样的文件也要触发 change
    上传控件.click();
  }

  // 交上传 用 XHR 而不是 fetch：5G 的东西得看见走到哪儿了，fetch 的 upload 没有进度事件。
  // 上限服务端也会卡一道（超限删半成品并把原因报回来）；这里先筛一遍只为省掉白跑的流量。
  async function 交上传(档, 到) {
    const 清单 = [...(档 || [])];
    if (!清单.length || !到) return;
    const 形 = new FormData();
    形.append('目录', 到);
    const 过大 = [];
    清单.forEach((份) => {
      if (单文件上限 && 份.size > 单文件上限) 过大.push(份.name);
      else 形.append('文件', 份);
    });
    if (过大.length) {
      报('跳过 ' + 过大.length + ' 份超过 ' + 上限话() + ' 的：' + 过大.join('、'), true);
      if (!形.has('文件')) return;
    }
    await new Promise((结) => {
      const 器 = new XMLHttpRequest();
      器.open('POST', '/资源上传');
      器.withCredentials = true;
      器.upload.onprogress = (事) => {
        if (事.lengthComputable) {
          报('上传中 ' + Math.round(事.loaded / 事.total * 100) + '%（共 ' + 字节人话(事.total) + '）');
        }
      };
      器.onload = async () => {
        let 回 = null;
        try { 回 = JSON.parse(器.responseText); } catch (错) { /* 非 JSON 走下面那句 */ }
        if (!回 || 回.状态 !== 'ok') {
          报('上传失败：' + ((回 && 回.原因) || ('HTTP ' + 器.status)), true);
        } else {
          const 跳 = 回.跳过 || [];
          报('存了 ' + (回.存了 || []).length + ' 份'
            + (跳.length ? '；' + 跳.length + ' 份被拒：' + 跳[0].原因 : ''), 跳.length > 0);
          await 重开(树节点表.get(树键(到)));
        }
        结();
      };
      器.onerror = () => { 报('上传断了：连不上服务端', true); 结(); };
      器.onabort = () => { 报('上传已中止', true); 结(); };
      器.send(形);
    });
  }

  async function 复制文本(文本, 标签) {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(文本);
        报('已复制' + 标签);
        return;
      }
    } catch (错) { /* 落到兜底 */ }
    try {
      // http://192.168.x.x 不是安全上下文，navigator.clipboard 在那儿直接不可用，execCommand 不是客套。
      const 垫 = document.createElement('textarea');
      垫.value = 文本;
      垫.style.position = 'fixed';
      垫.style.opacity = '0';
      document.body.appendChild(垫);
      垫.select();
      const 成 = document.execCommand('copy');
      垫.remove();
      报(成 ? '已复制' + 标签 : '这浏览器不让脚本复制：给你开了个能手抄的框', !成);
      if (!成) 弹输入框(标签, 文本, '全选后长按/右键复制', () => {});
    } catch (错) { 报('复制失败：' + 错.message, true); }
  }

  function 填入发言(路径) {
    const 框 = 取('输入');
    if (!框) { 报('发言框不在，没能填进去', true); return; }
    框.value = 框.value ? (框.value + ' ' + 路径) : 路径;
    框.dispatchEvent(new Event('input', { bubbles: true })); // 让发言框自己重算行高
    框.focus();
    报('路径已填进发言框：Pi 用它自己的读文件工具就能看');
  }

  // 资源菜单 一份定义，右键从它生成。差异全用「灰 + 说明」表达：灰项必须答得出为什么点不动。
  function 资源菜单(节点) {
    const 目录 = 资源目录(节点);
    const 锁 = 节点.行.classList.contains('锁定');
    const 顶层 = !节点.路径;
    const 不可达 = 节点.行.classList.contains('不可达');
    const 超限 = 节点.行.classList.contains('超限');
    // 整块盘的盘根（种类 drive）不给建/删/改名：服务端那条硬线先在这儿说清楚，
    // 而不是等人点下去才吃一句 403。防线仍在服务端（受保护目标），这里只是少跑一趟。
    const 盘根 = 节点.种类 === 'drive';
    const 可写 = !顶层 && !锁 && !不可达 && !盘根;
    return [
      { 名: '新建文件夹', 说明: 顶层 ? '此电脑这一层不能建，进到一个目录里再建' : ('建在：' + 目录), 灰: !可写, 动作: () => 资源新建(节点) },
      { 名: '重命名', 说明: 顶层 ? '此电脑不是一个文件' : (盘根 ? '整块盘不能改名' : (锁 ? '受保护：改了下次可能起不来' : '只改这一个名字')), 灰: 顶层 || 锁 || 盘根, 动作: () => 资源改名(节点) },
      {
        名: '删除', 危险: true, 确认: '再点一次确认删除',
        说明: 顶层 ? '此电脑不能删' : (盘根 ? '整块盘不许删——那会把一块盘整个端掉'
          : (锁 ? '受保护：核心程序／配置／数据库／会话根／日志' : '不进回收站；目录连里面内容一起没')),
        灰: 顶层 || 锁 || 盘根, 动作: () => 资源删除(节点),
      },
      { 名: '下载', 说明: 顶层 ? '此电脑没有内容' : (节点.是目录 ? '目录打包下载还没做，先进去逐个下' : (超限 ? '超过单文件上限 ' + 上限话() : '存到本机')), 灰: 顶层 || 节点.是目录 || 超限, 动作: () => 资源下载(节点) },
      { 名: '上传到此', 说明: 可写 ? ('单份上限 ' + 上限话() + '；撞名自动排 -1，绝不覆盖') : (!节点.是目录 ? '只有目录能收文件' : '这个位置程序不碰'), 灰: !可写 || !节点.是目录, 动作: () => 资源上传(节点) },
      { 名: '填入发言', 说明: '把这份文件的路径写进发言框：Pi 用它自己的读文件工具就能看', 灰: 顶层 || 节点.是目录, 动作: () => 填入发言(节点.路径) },
      { 名: '复制名称', 说明: '只复制这一行的名字', 动作: () => 复制文本(节点.名, '名称') },
      { 名: '复制全路径', 说明: 顶层 ? '此电脑没有路径' : '复制完整路径', 灰: 顶层, 动作: () => 复制文本(节点.路径, '全路径') },
      { 名: '刷新这一层', 说明: '重读一遍，把别人刚加的文件拉进来', 动作: () => void 重开(节点.是目录 ? 节点 : 树节点表.get(树键(目录))) },
    ];
  }

  // ---- 装进右栏 ----
  function 装资源管理() {
    装样式();
    const 栏 = 取('右栏');
    const 体 = 栏 && 栏.querySelector('.右栏体');
    if (!体) return false; // 栏位骨架不在（页面改版了），安静退出而不是把整页 JS 带崩
    if (取('资源树')) return true;
    体.classList.add('有资源');

    const 面板 = document.createElement('div');
    面板.className = '资栏';
    const 条 = document.createElement('div');
    条.className = '资条';
    const 题 = document.createElement('b');
    题.textContent = '资源';
    // 栏头只留标题，不摆按钮也不写说明书：上传走右键菜单「上传到此」或把文件拖进树。
    条.append(题);
    const 屑 = document.createElement('div');
    屑.className = '资屑';
    屑.id = '资源面包屑';
    const 状态 = document.createElement('div');
    状态.className = '资状';
    状态.id = '资源状态'; // 平时空着（CSS :empty 直接不占位），只在真有事时出来说一句
    const 树 = document.createElement('div');
    树.className = '资树';
    树.id = '资源树';
    面板.append(条, 屑, 状态, 树);
    体.appendChild(面板);

    // 拖文件进右栏 = 上传到选中的目录：与「上传到此」同一条路，不另开一套上传。
    树.addEventListener('dragover', (事件) => { 事件.preventDefault(); });
    树.addEventListener('drop', (事件) => {
      事件.preventDefault();
      const 目标 = 选中行节点();
      if (!目标 || !目标.是目录) { 报('先在树上点一个目录，再把文件拖进来', true); return; }
      void 交上传(事件.dataTransfer && 事件.dataTransfer.files, 目标.路径);
    });
    void 装树();
    return true;
  }

  // 选中行节点 从 树选中行 那个 DOM 行反查节点（句柄在 选中行() 里挂上行对象）。
  function 选中行节点() { return 树选中行 ? 树选中行.__节点 : null; }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', 装资源管理);
  } else {
    装资源管理();
  }
})();
