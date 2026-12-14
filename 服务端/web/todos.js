// 待办事务：发言框那个「+」菜单里的一项。整块功能就一个 div —— #待办层。
//
// ★读的是**本会话 Pi 进程自己那张任务表**，不是网页自己的记事本。Pi 在 TUI 上摆的
//   「Todos (0/2)」跟这里摆的是同一份东西：数据源见 服务端/待办查看.go（会话文件里最后一条
//   rpiv-todo-state 快照），口径只在那一处。
// ★★只读。表归 Pi 维护，网页伸手改它等于两个人抢一张表 —— 所以这里没有添加、没有勾选、
//   没有删除，只有看，和「双击一条把它填进发言框」这个纯本地的转发。
// ★开着面板 3 秒拉一次，跟 TUI 那块一样自己变；页面在后台不拉（同 chatbox.js 的规矩）。
// ★一律 createElement/textContent 建节点，绝不拼 innerHTML（同 summary.js 的铁律）。
// ★文件名 ASCII：中文名进 URL 要百分号编码，go:embed 里路径还匹配不上（实测 404）。
(() => {
  let 层 = null, 抬头 = null, 清单 = null, 底条 = null;
  let 会话号 = 0, 定时器 = null, 上次指纹 = "";

  const 样 = `
/* 一个 div 的待办面板。底/边/阴影跟 .发菜单（summary.js）同一款，看着是同一套东西。 */
#待办层{position:fixed;z-index:97;right:14px;bottom:120px;width:min(430px,94vw);
  max-height:min(56vh,520px);display:flex;flex-direction:column;overflow:hidden;
  background:var(--卡片底);border:1px solid var(--borderMuted);border-radius:12px;
  box-shadow:0 14px 34px rgba(0,0,0,.55)}
#待办层[hidden]{display:none}   /* 铁律：display:flex 顶掉 UA 的 [hidden]，必须自己写回来 */
.待题{display:flex;align-items:center;gap:6px;padding:8px 10px;flex:0 0 auto;
  border-bottom:1px solid var(--borderMuted)}
.待题标{font-weight:600;color:var(--accent)}   /* TUI 上那行标题就是紫色 */
.待题数{font-size:12px;color:var(--accent)}
.待题会{font-size:11px;color:var(--次要);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:120px}
.待撑{flex:1}
.待关{flex:0 0 auto;padding:0 6px;border-radius:5px;color:var(--次要);font-size:16px;line-height:1}
.待关:hover{color:var(--error);background:var(--toolErrorBg)}
.待清单{flex:1;min-height:0;overflow:auto;padding:5px 4px}
.待空{padding:14px 10px;color:var(--dim);font-size:12px;line-height:1.5;white-space:pre-wrap}
.待空.错{color:var(--error)}
.待行{display:flex;align-items:flex-start;gap:7px;padding:4px 8px;border-radius:8px}
.待行:hover{background:var(--selectedBg)}
.待点{flex:0 0 auto;width:9px;height:9px;margin-top:5px;border-radius:50%;border:1px solid var(--borderMuted)}
.待行.进 .待点{background:var(--warning);border-color:var(--warning)}
.待行.完 .待点{background:var(--success);border-color:var(--success)}
.待文{flex:1;min-width:0;white-space:pre-wrap;word-break:break-word;cursor:text}
.待行.完 .待文{text-decoration:line-through;color:var(--dim)}
.待行.进 .待文{color:var(--warning)}
.待号{flex:0 0 auto;font-size:11px;color:var(--dim);margin-top:2px}
.待脚{display:flex;align-items:center;gap:8px;padding:5px 10px;flex:0 0 auto;
  border-top:1px solid var(--borderMuted);font-size:11px;color:var(--次要);
  overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
@media (max-width:820px){#待办层{right:8px;left:8px;width:auto;bottom:104px;max-height:52vh}}
`;

  function 装样式() {
    if (document.getElementById("待办样式")) return;
    const s = document.createElement("style");
    s.id = "待办样式";
    s.textContent = 样;
    document.head.appendChild(s);
  }

  // ── 建那一个 div：标题行 / 清单 / 底条 全是它的子节点 ──────────────────────
  function 建层() {
    层 = document.createElement("div");
    层.id = "待办层";
    层.hidden = true;
    // 点面板不冒泡到全局那个「点外面关菜单」的监听（summary.js），免得开着待办一点就把菜单薅掉
    层.addEventListener("click", (事) => 事.stopPropagation());

    抬头 = document.createElement("div"); 抬头.className = "待题";
    层.appendChild(抬头);

    清单 = document.createElement("div"); 清单.className = "待清单";

    底条 = document.createElement("div"); 底条.className = "待脚";

    层.append(抬头, 清单, 底条);
    document.body.appendChild(层);
  }

  function 摆抬头(条, 会名) {
    抬头.replaceChildren();
    const 标 = document.createElement("span"); 标.className = "待题标"; 标.textContent = "Todos";
    抬头.appendChild(标);
    if (条) {
      const 数 = document.createElement("span"); 数.className = "待题数";
      数.textContent = ` (${条["完成数"] || 0}/${条["总数"] || 0})`;
      抬头.appendChild(数);
    }
    if (会名) {
      const 会 = document.createElement("span"); 会.className = "待题会";
      会.textContent = "· " + 会名; 会.title = 会名;
      抬头.appendChild(会);
    }
    const 撑 = document.createElement("span"); 撑.className = "待撑";
    const 关 = document.createElement("button"); 关.className = "待关"; 关.title = "关闭（Esc）"; 关.textContent = "×";
    关.onclick = 关层;
    抬头.append(撑, 关);
  }

  function 摆空(文字, 是错) {
    清单.replaceChildren();
    const 空 = document.createElement("div");
    空.className = "待空" + (是错 ? " 错" : "");
    空.textContent = 文字;
    清单.appendChild(空);
  }

  function 摆行(项) {
    const 行 = document.createElement("div");
    行.className = "待行" + (项["状态码"] === "completed" ? " 完" : 项["状态码"] === "in_progress" ? " 进" : "");

    const 点 = document.createElement("span"); 点.className = "待点";
    const 号 = document.createElement("span"); 号.className = "待号"; 号.textContent = "#" + (项["序号"] ?? "");

    // 进行中那行摆 activeForm（正在干的事），跟 TUI 一样；其余摆 subject
    const 文 = document.createElement("div");
    文.className = "待文";
    const 正文 = 项["状态码"] === "in_progress" && 项["进行"] ? 项["进行"] : (项["标题"] || 项["进行"] || "");
    文.textContent = 正文;
    文.title = "双击填进发言框（要催就催这一条）" + (项["说明"] ? "\n\n" + 项["说明"] : "");
    文.ondblclick = () => 丢进发言框(正文);

    行.append(点, 号, 文);
    return 行;
  }

  function 画态(响) {
    摆抬头(响, 响["名称"]);
    清单.replaceChildren();
    const 任务 = Array.isArray(响["任务"]) ? 响["任务"] : [];
    if (!任务.length) {
      摆空(响["原因"] || 响["文案"] || "这个会话现在没有待办");
    } else {
      任务.forEach((项) => 清单.appendChild(摆行(项)));
      if (响["未列出"]) {
        const 多 = document.createElement("div");
        多.className = "待空";
        多.textContent = `表太长，另外 ${响["未列出"]} 条没列出`;
        清单.appendChild(多);
      }
    }
    底条.textContent = [
      响["来源"] || "",
      响["快照于"] ? "快照于 " + 响["快照于"].replace("T", " ").replace(/\.\d+Z$/, "Z") : "",
      响["最近动作"] ? "最近动作 " + 响["最近动作"] : "",
    ].filter(Boolean).join("　·　");
    底条.title = 响["文件"] || "";
  }

  // 只读拉一次。指纹没变就别重画——3 秒一次的轮询，重画会让人的选中和滚动一直跳。
  async function 拉一次() {
    if (!层 || 层.hidden) return;
    const 会 = typeof window.当前会话号 === "function" ? Number(window.当前会话号()) : 0;
    if (!会) {
      摆抬头(null, "");
      摆空("先在左栏点一行：待办是跟着会话的，没选中会话就不知道该读谁的表。");
      底条.textContent = "";
      return;
    }
    if (会 !== 会话号) { 会话号 = 会; 上次指纹 = ""; } // 换会话：面板跟着换，指纹作废
    let 响;
    try {
      const 回 = await fetch("/会话待办", {
        method: "POST",
        credentials: "same-origin",
        cache: "no-store",
        headers: { "Content-Type": "application/x-www-form-urlencoded; charset=utf-8" },
        body: "会话ID=" + encodeURIComponent(会),
      });
      响 = await 回.json();
    } catch (e) {
      摆空("拉不到待办：" + (e && e.message ? e.message : e) + "\n（服务端没起，还是这一版没编进去）", true);
      return;
    }
    if (响["状态"] === "错") {
      摆空(响["原因"] || "服务端报错了", true);
      return;
    }
    const 指纹 = [响["总数"], 响["完成数"], 响["进行中数"], 响["快照于"], 响["文案"], 响["原因"], 响["来源"]].join("|");
    if (指纹 === 上次指纹) return;
    上次指纹 = 指纹;
    画态(响);
  }

  // 双击一条 → 原文落进发言框。框里已经写了话就另起一行接上，绝不覆盖人家正在写的东西。
  function 丢进发言框(文) {
    const 框 = document.getElementById("输入");
    if (框) {
      框.value = 框.value.trim() ? 框.value.replace(/\s+$/, "") + "\n" + 文 : 文;
      框.focus();
      框.setSelectionRange(框.value.length, 框.value.length);
      框.dispatchEvent(new Event("input"));   // 让 chatbox.js 自己把框撑高，不在这里抄一遍它的量法
    }
    关层();
  }

  // 摆位：底边贴着发言框上沿。写死 bottom 会在手机/换字号时压住输入区，
  // 所以每次打开照着发言框现量一次（summary.js 那个「+」菜单同理）。
  function 摆位() {
    const 框 = document.querySelector(".发言框");
    if (!框) return;
    const 顶 = 框.getBoundingClientRect().top;
    层.style.bottom = Math.max(8, window.innerHeight - 顶 + 6) + "px";
  }

  function 开层() {
    装样式();
    if (!层) 建层();
    层.hidden = false;
    摆位();
    上次指纹 = "";
    摆抬头(null, "");
    摆空("在读这个会话的待办…");
    void 拉一次();
    clearInterval(定时器);
    定时器 = setInterval(() => { if (!document.hidden) void 拉一次(); }, 3000);
  }
  function 关层() {
    if (层) 层.hidden = true;
    clearInterval(定时器);
    定时器 = null;
  }

  // 对外只给这一个口：summary.js 的菜单项调它。表是 Pi 的，计数只在面板里现问现答，
  // 不挂到菜单名上——那得每次开菜单先发一枪，为一个数字多打一趟不值（老板 2026-12-06 定）。
  window.开待办事务 = 开层;

  // Esc：只关自己。菜单开着时让菜单先关（同 summary.js 那处的让步）。
  document.addEventListener("keydown", (事) => {
    if (事.key !== "Escape" || !层 || 层.hidden) return;
    const 菜 = document.querySelector(".发菜单");
    if (菜 && 菜.style.display === "block") return;
    关层();
  });
})();
