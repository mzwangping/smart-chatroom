// scroll.js —— 滚动跟随（照 pi 源码 ScrollView 的语义搬过来，不是自己另发明一套）。
//
// 学的是 <PI源码目录>\packages\tui\src\components\scroll-view.ts，抄的是它的**语义**：
//   1. 状态就一个布尔 followingEnd（是否跟手）——第 34、62 行；chat-viewport.ts:24 给它开了 follow:"end"。
//   2. 判据是「滚到底＝在跟手」：scrollTo/scrollBy 里一律 next === maxScrollTop（第 132、157 行）。
//   3. 内容变高时 updateLayout()：跟手就贴到新的 maxScrollTop，**不跟手就只把 scrollTop 夹进合法区间，
//      绝不因为下面长了东西把人推走**（第 189-199 行）。这是整套设计最要紧的一条。
//   4. 用户自己滚回底部 → followingEnd 自动恢复 true（scrollBy 第 157 行），不需要「恢复跟随」按钮。
//   5. scrollTo(x,{disableFollow:true}) 是「我就是要停在底部但不被你拽着走」的显式表达（第 131 行）。
//   6. 位置与跟手态都没变就直接 return，不重绘（第 133-141、160 行）。
//
// 与网页这边的两处不得不改，都是有意的，不是随手：
//   ★容差：pi 用像素精确相等，因为终端里 maxScrollTop 是自己算的整数，没有亚像素。浏览器里
//     scrollTop 可能是小数、滚动条占位、还有缩放，精确相等会永远判不出「到底」。这里给 8px。
//     原先 archive.js 的 已到底() 给的是 60px，方向是反的：那等于「离底还差 60px 也算到底」，
//     结果人往上挪半行还在读，就被下一批新内容拽回底部 —— 正是要治的毛病。
//   ★提示条：终端整屏没有「看不见的新内容」这个问题，网页有。所以脱离跟手期间得累计条数、
//     给一颗回到底的钮（等价于用户自己滚到底触发第 157 行那条自动恢复）。
//
// ★文件名 ASCII：中文名进 URL 要百分号编码，embed 里匹配不上（实测 404，chatbox.js 的 script 旁同注）。
(() => {
  const 贴底容差 = 8; // px。离底 8px 以内才算「到底」，见上面 ★容差
  const 样式标识 = "sc-样式";

  // 「有 N 条新内容」那颗：用 pi 的 --accent（紫）做底，跟 pi 里选中项的强调色一路。
  const 样 = `
.sc-提示{position:absolute;left:50%;transform:translateX(-50%);bottom:14px;z-index:3;
  display:block;width:max-content;max-width:90%;background:var(--accent);color:var(--页面底);
  border:1px solid var(--borderAccent);border-radius:14px;font-size:var(--字号);padding:3px 12px;cursor:pointer;
  box-shadow:0 2px 8px #0008}
.sc-提示[hidden]{display:none}`;

  function 装样式() {
    if (document.getElementById(样式标识)) return;
    const 式 = document.createElement("style");
    式.id = 样式标识;
    式.textContent = 样;
    document.head.appendChild(式);
  }

  const 到底 = (台) => 台.scrollHeight - 台.scrollTop - 台.clientHeight <= 贴底容差;

  /**
   * 挂到某个滚动容器上，接管它的跟随语义。
   * @param 台 滚动容器
   * @returns {跟手, 追新, 回到底, 销毁}
   */
  function 滚动跟随(台, 选项) {
    装样式();
    // 提示条挂父容器、不挂滚动容器本身：archive.js 与 chatbox.js 都会 台.replaceChildren() 整屏清空，
    // 挂在里面会被自己抹掉，抹一次就再也没有提示（还不好查）。父容器补上 relative 才能给 absolute 定位。
    const 宿主 = (选项 && 选项.提示容器) || 台.parentNode;
    if (宿主 && getComputedStyle(宿主).position === "static") 宿主.style.position = "relative";
    let 跟手 = true;
    let 攒着 = 0;
    let 内部改 = false; // 程序化贴底也会触发 scroll 事件，用它挡住自激
    let 排过了 = 0; // 已排队的 requestAnimationFrame 号：rAF 合并用

    // 提示条：绝对定位钉在宿主底部，不跟着内容长（终端整屏没这个问题，网页必须补）。
    // ★原先这里还有一个 选项.到底 回调（人自己滚回底部时喊调用方一声，当初用来「回聊天」）：
    //   2026-11-29 中间栏合并成一条流后它就没有调用方了——只有一个视图，不存在「回」去哪，
    //   所以整个机制连 定态 里那声跃变一起删了。留在这儿只会让下一个人以为还有两套视图。
    const 钮 = document.createElement("button");
    钮.type = "button";
    钮.className = "sc-提示";
    钮.hidden = true;
    钮.addEventListener("click", 回到底);
    (宿主 || 台).appendChild(钮);

    function 画提示() {
      // 出现条件照旧：脱离跟手、且确实攒着新内容才露。★2026-11-29 老板拿截图把这条钉住了——
      // 会话在跑，新内容就一直进来，这颗条就一直在、条数一直涨（他截图里是 54 条），
      // 「这个会话还在进行、数据还在增加」本来就是它在说的事，不必再另造一条常驻徽标。
      // 会话静止时它不露，那会儿的出口是自己滚到底（到底就重新跟手，新内容接着往下涨）。
      if (!跟手 && 攒着 > 0) {
        钮.hidden = false;
        钮.textContent = "↓ 有 " + 攒着 + " 条新内容，点我回到底";
      } else {
        钮.hidden = true;
      }
    }

    function 定态() {
      const 新 = 到底(台);
      if (新 === 跟手) return false;
      跟手 = 新;
      if (跟手) 攒着 = 0; // 回到跟手状态就把攒下的新内容清零：那些已经全在眼里了
      画提示();
      return true;
    }

    function 贴到底() {
      // rAF 合并（抄 pi-mirror：“四十次追加只滚一次”）。流式下同一帧内可能连着追新十几次，
      // 每次都写 scrollTop 会抢在浏览器排版中间插一脚，看上去就是一片抖。
      if (排过了) return;
      排过了 = requestAnimationFrame(() => {
        排过了 = 0;
        内部改 = true;
        台.scrollTop = 台.scrollHeight;
        // ★再兜一帧：刚 replaceChildren 整屏重画那一帧，字体、折行、徽标小牌都还没排版完，
        //   拿到的 scrollHeight 常常比最终值小几像素；容差只有 8px，差这几像素就看着“没滚到底”。
        //   跟手写 0 了就不推（人已经上去了）。
        requestAnimationFrame(() => {
          if (!跟手 || 排过了) return;
          内部改 = true;
          台.scrollTop = 台.scrollHeight;
        });
      });
    }

    function 回到底() {
      // ★点那颗钮就是「我要回到底、接着跟手」的主动意图：文案与出现条件都不动，那颗条报的
      //   条数本来就兼着「这个会话还在涨」。原先这里还要顺手喊一声 到底回调（回聊天），
      //   合并成一条流后那个出口没了：回到实时尾部就是回到实时，不需要再切去任何地方。
      起跟随();
    }

    // ★跟手态就是老板要的**一个 0/1 开关**（0＝我在读历史，别动我；1＝实时，新话接着往下涨）。
    //   关键：**凡“我要往上着”的动作必须当场写 0**，不能等 scroll 事件反推——跳转轨那种
    //   scrollTo({behavior:"smooth"}) 是异步的，动画途中跟手还是 1，下一拍轮询的 追新 就把人拽回底部
    //   （老板 2026-12-03 说的“上滚看历史、点发言点，总被拉回来”就是这么来的）。
    function 停跟随() {
      if (!跟手) return;
      跟手 = false;
      画提示();
    }

    function 起跟随() {
      跟手 = true;
      攒着 = 0;
      画提示();
      贴到底();
    }

    // ★向上滚立刻解除跟手：等 scroll 事件要等浏览器落位，手动滚得快会漏判；wheel 的 deltaY 方向
    //   就是人的意图，比位置反推准。触控板/滚轮/拖动滚动条最后都会走 scroll，这里只是抢先一步。
    function 轮盘(事) {
      if (事.deltaY < 0) 停跟随(); // 滚轮往上＝我在读历史，当场写 0
    }
    function 滚了() {
      if (内部改) {
        内部改 = false;
        return;
      }
      定态();
    }
    // 键盘翻页也算「我在往上读」。
    // ★isComposing 那一挡是抄 pi-mirror：中文输入法选词途中按 ↑／PageUp 是在选候选词，
    //   不是在翻历史。不挡的话一选词就解除跟手，底下凭空挂出个提示条，说不清哪来的。
    function 按键(事) {
      if (事.isComposing) return;
      const 上 = ["PageUp", "Home", "ArrowUp"];
      if (上.includes(事.key)) 停跟随(); // 键盘往上翻也算“我在读历史”
    }

    台.addEventListener("wheel", 轮盘, { passive: true });
    台.addEventListener("scroll", 滚了, { passive: true });
    台.addEventListener("keydown", 按键);

    return {
      跟手: () => 跟手,
      停跟随: 停跟随, // 写 0：调用方＝“我要着上面的历史”（点发言点、点右栏某句、整屏重画前…）
      起跟随: 起跟随, // 写 1：开屏默认、回到底、定位完成后接着实时
      // 一批新条目画完之后调。跟手→贴底；不跟手→只累计提示，位置一动不动（对齐 updateLayout 第 194-195 行）。
      追新: (新增) => {
        if (新增 > 0 && !跟手) {
          攒着 += 新增;
          画提示();
        }
        if (跟手) {
          攒着 = 0;
          贴到底(); // 走 rAF 合并，不直接写 scrollTop
          画提示();
        }
      },
      回到底: 回到底,
      销毁: () => {
        if (排过了) cancelAnimationFrame(排过了);
        排过了 = 0;
        台.removeEventListener("wheel", 轮盘);
        台.removeEventListener("scroll", 滚了);
        台.removeEventListener("keydown", 按键);
        if (钮.parentNode) 钮.parentNode.removeChild(钮);
      },
    };
  }

  window.滚动跟随 = 滚动跟随;
})();
