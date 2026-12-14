// pi-ChatAgent · 最简接入插件
//
// 就干一件事：与聊天室服务端交流。全插件只有一个出口，一次往返一趟拿回内容——
//     流入内容 = await 插件.交流数据(流出内容)   ← 一个入参一张表，中文键；详见下方函数注释
// 服务端那一侧的对等表达是 内容 = 服务端.交流(上行)（处理上报，上报.go）。
// 其中 会话文件 传 ""（还没定档）。★2026-11-25 服务端改了口径：它**不再**替空手来的进程建档，
// 而是把这条挂进「无档区」排在会话托管表最前面，等人在界面上点「派活」才拿到一份档。
// ★2026-11-29 发言解限：没档也收得到 待发——只要界面上正选中这一行（服务端 无档在选中）。
// 插件**不用改一行代码**：收到就照原样喂 pi.sendUserMessage，Pi 会自己把会话档建出来，
// 下一拍上报带上新档 → 服务端 无档转正 就地挂上会话ID，之前那几句也跟着挂到新会话上。
// 但 status/seq 照刷、在线照判，也别去重试“要档”。
//
// 身份格式（定版，明文 - 分隔）：pi-<md5(<MachineGuid>-<随机16位hex>)>-<pid>
//   随机段只用一次，不落盘、不外传；服务端拿它当凭证，格式对不上就认不了这条在线。
//
// 加载方式见 pi 文档 packages/coding-agent/docs/extensions.md：
//   默认导出一个工厂，收 ExtensionAPI；长驻资源从 session_start 起，不在工厂里起。
import crypto from "node:crypto";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { fileURLToPath } from "node:url";

// ── 类型层（2026-11-28 客户端 TS 化时加）─────────────────────────────────────
// 只描述形状，不参与运行：pi 走 jiti 加载，类型整段剥掉，执行的部分与旧 index.js 一字不差。
// 标它们的唯一目的：把两端契约的字段写在一处读得到的地方（服务端那一份在 上报.go 的 解流入数据）。
// ★别在这里追求 strict：契约键不受任何一侧编译器保护，写错了只静默不报错（见 交流契约.md §6 那回掉包）。

/** 服务端 上报.go 回包里的发言条（中文键）。字段全部可选：服务端按档区/指令等情况少给谁都不奇怪。 */
type 发言条 = {
  ID?: number;
  内容?: string;
  流水号?: string;
  版本?: string;
  状态?: number;
  投递方式?: string;
  图片?: any[]; // 服务端 补附件 挂在自家那条上的附件清单（超大的那张不在这儿，路径已写进正文）
};

/** 下行滚屏条：服务端 滚屏.go 往这块屏幕上递的一句话，取走即清。 */
type 滚屏条 = { 身份?: string; 文字?: string; 级别?: string; 来源?: string; 发言ID?: number };

/** 交流数据 的回包形状；连不上／非 200 时整个是 null（账留在待回报里下一班再交）。 */
type 下行 = { 待发?: 发言条[]; 待撤?: 发言条[]; 滚屏?: 滚屏条[]; 选中?: number; 改名?: string; 停止?: boolean; 退出?: string; 切档?: string } | null;

/** 插件自己排的待发条目：同一个 ID 只留服务端那一行的当前版本。 */
/** 服务端 待发 里带下来的一张图（形状就是 pi 的 ImageContent，外加两个展示用的键）。 */
type 图块 = { ID?: number; 名称?: string; type?: string; mimeType: string; data: string };

type 待发行 = { ID: number; 内容: string; 投递方式: string; 图片: 图块[] };

/** 滚屏显示 收的那一项。 */
type 滚屏项 = { 文字: string; 级别?: string; 来源?: string; 发言ID?: number };

/** 在途账的一条：投出去了，要等 Pi 真开始用才算已用。 */
type 在途条 = { 文本: string; ID: number[]; 方式: string; 时刻: number };

// 四串回执的账本形状：键名故意不写进类型——那四串（已用／已撤回／撤回失败／已收到）由服务端
// 取ID串 认，插件这边只用 账本 变量名跟上行映射那张表走，抄错一个字节就静默失效。

/** 递给 上行表单 的那一张表（中文键）；缺的键上线就不贴，免得服务端分不清。 */
type 流出内容 = {
  身份?: string;
  会话文件?: string;
  智能体状态?: number;
  上下文使用?: string; // 形如「70.3%/268k」：pi 的 ctx.getContextUsage() 算出来的占用（老板 2026-12-06 定）
  模型?: string; // 本插件所在的这个 Pi 进程**此刻真在用**的模型，形如「provider/id」（老板 2026-12-13 定：先让插件读得出当前模型）
  等候时间?: number; // 毫秒：它在等结果、已经等了多久（pi 界面那行的 Elapsed）；0＝当下没在等（老板 2026-12-06 定）
  上报序号?: number;
  正文?: string;
  正文md5?: string;
  // 其余全是那四串回执与「实际档」那一族，键名跟服务端同名，这里不逐条钉死。
  [键: string]: unknown;
};

/** 上行 ASCII 表单：全插件只有 上行表单 一处能拼它。 */
type 上行表 = Record<string, string>;

// 上报目标地址的三级来源，谁先命中用谁（2026-11-23 给它加了第二级）：
//   ① 环境变量 CHATROOM_URL —— 服务端拉起 pi 时按它自己的「监听」注入，这条永远最优先；
//   ② 插件目录旁的 服务器参数.txt —— 由**服务端**写（启动、每次拉起 pi 各刷一次，见 服务端\插件地址.go），
//      里面就一条 ip:端口，再没别的：插件连上服务端就什么都能问到（状态、待发、撤回、档名），
//      不靠在这儿堆配置。它管的是**人手工起的 pi**：没环境变量时插件自己来这儿认地址。
//      以前这一级全靠 启动Pi.bat 现算再 set，绕开那个 bat（直接在窗口里敲 pi）就只剩 ③，
//      而兜底那个端口在正式机上根本没人在听 —— 表现就是 pi 起来看着正常、网页上永远「不在线」、
//      日志里一个字都没有。环境变量名留 ASCII 是跨端的老约定，不跟着中文走。
//   ③ 内置兜底 http://127.0.0.1:38411 —— ①② 都拿不到才用它（端口跟测试服走；正式机上必须靠 ①② 拿到地址）。
// ★地址只在加载时读一次，不在心跳里反复读盘：换地址要重开 pi 或发 /reload。
const 兜底地址 = "http://127.0.0.1:38411";

// 规范地址 —— 只写 ip:端口 就给它补上 http://，尾部斜杠削掉（下面拼 /上报 靠这个）。
function 规范地址(原值: string | undefined): string {
  // ★记事本存的 UTF-8 开头带 BOM，不削掉第一条会变成「锘縖92.168...」，地址整个作废
  let 串 = String(原值 || "").replace(/^\uFEFF/, "").trim();
  if (!串) return "";
  if (!/^https?:\/\//i.test(串)) 串 = `http://${串}`;
  return 串.replace(/\/+$/, "");
}

// 地址文件名 —— 新名在前，旧名只作回退。两条都读、按顺序命中第一条。
// ★旧名 服务地址.txt 的回退早已删掉，只认新名：正式服那台 11-28 已是会刷 服务器参数.txt 的新 exe。
//   插件要是只认新名，那台机上手工起的 pi 就一路掉到内置兜底 —— 正是 11-23 查了半宿
//   的那个症状（pi 看着正常、网页永远「不在线」）。服务端侧只写新名，不回写旧名。
const 地址文件名: string[] = ["服务器参数.txt"];

// 读地址文件 —— 取第一条非注释非空行。服务端只写一条地址，这里仍然容忍注释、空行与 BOM：
// 人总会拿记事本去看一眼、顺手注一行，插件不能因此就连错地址。读不到只算「这级没有」，不喊错。
function 读地址文件(目录: string) {
  for (const 名 of 地址文件名) {
    try {
      const 文 = fs.readFileSync(path.join(目录, 名), "utf8");
      for (const 行 of 文.split(/\r?\n/)) {
        const 条 = 行.trim();
        if (!条 || 条.startsWith("#") || 条.startsWith(";")) continue;
        const 地址 = 规范地址(条);
        if (地址) return 地址;
      }
    } catch {
      /* 没配置文件是正常情况：试下一个名字，绝不能把插件带倒 */
    }
  }
  return "";
}

const 插件目录 = path.dirname(fileURLToPath(import.meta.url));
// 地址来源优先级 —— 环境变量 CHATROOM_URL（只有「托管会话」那条会注入）→ 服务器参数.txt
// （服务端每次拉起 pi 之前刷，见 服务端/插件地址.go）→ 内置兜底。★12-13 起：每拍现读，不再锁。

// 定服务地址 —— 环境地址 → 服务器参数.txt → 内置兜底，定完把结果锁进 process.env。
// ★只锁真拿到的那一级（环境变量／文件），**兜底不锁**：兜底是「这一拍没读到」而不是「地址就是这个」，
//   把它锁死会让后面每一拍 reload 再也没机会认回真地址（等于把 11-23 查了半宿那个症状永久化）。
// 定服务地址 —— 环境变量 → 服务器参数.txt → 内置兜底，★每一拍都重新读。
// ★★「地址锁」已于 12-13 撤掉（原 12-07 立：定过一次就锁进 process.env，为的是 /reload 那一拍
//   不被文件抖动带跑）。撤它的理由是硬的：锁写在 process.env 里就会顺着父子链往下传，
//   谁家的值都能冒充成「给它值的」——12-12 生产左栅多出一堆无主行、12-13「＋」起的 pi 注册到
//   38410（文件明明写 38411），根子都在它；加了 pid 校验也只是挡住一部分，环境本身还在传。
//   老板 2026-12-13 定：取消锁，改成每拍现读。文件由服务端拉起前刷，读不到就走兜底，
//   下一拍还会再读——比锁着一把别人家的地址稳。
function 定服务地址(): { 地址: string; 来源: string } {
  const 环境 = 规范地址(process.env.CHATROOM_URL);
  const 文件 = 读地址文件(插件目录);
  const 定下 = 环境 || 文件;
  return 定下
    ? { 地址: 定下, 来源: 环境 ? "环境变量" : "服务器参数.txt" }
    : { 地址: 兜底地址, 来源: "内置兜底" };
}

const 定址 = 定服务地址();
const 服务地址 = 定址.地址;
// 地址来源 只为排障服务：连不上时一眼看出这个地址是谁给的（「进程内沿用」＝本进程早前就定过了）。
const 地址来源 = 定址.来源;

// 取机器Guid —— HKLM\SOFTWARE\Microsoft\Cryptography 里的 MachineGuid。
// reg.exe 的输出跟着控制台码页走，但这个值本身是纯 ASCII 的 GUID，
// 所以按 latin1 解字节再正则抠出来，一个字都不碰码页。读不到就退化成纯随机，
// 身份串照样成形，只是少了"哪台机"这一段的可信度。
function 取机器Guid() {
  try {
    const 注册表 = `${process.env.SystemRoot || "C:\\Windows"}\\System32\\reg.exe`;
    const 输出 = execFileSync(
      注册表,
      ["query", "HKLM\\SOFTWARE\\Microsoft\\Cryptography", "/v", "MachineGuid"],
      { encoding: "buffer", windowsHide: true },
    );
    const 命中 = 输出.toString("latin1").match(/MachineGuid\s+REG_SZ\s+([0-9a-fA-F-]+)/);
    return 命中 ? 命中[1] : "";
  } catch {
    return "";
  }
}

// 身份随机段挂在 process.env 上 —— ★老板 2026-11-29 定：**进程不变，身份不换**。
// pi 里 /reload 会重新加载本模块、重跑 建身份()，每次现掷随机段就等于换身份串：
// 服务端只认身份串，认不出是同一个智能体，就在托管表前劈出一行新记录、对外会话号跟着跳。
// 现场：ID=29 身份尾 …dc29a7e19-5740 → ID=30 身份尾 …a9478bddd-5740，pid 两次都是 5740。
// process.env 是 pi 进程级的：模块重载照样读得到，进程退出才没了 —— 正好就是"进程不变"的边界。
const 身份随机段环境变量 = "CHATROOM_PI_ID_SEED";

// 建身份 —— pi-<md5(MachineGuid-随机16位hex)>-<pid>，pid 是当前 pi 进程的。
function 建身份(): string {
  let 随机 = (process.env[身份随机段环境变量] ?? "").trim();
  if (!/^[0-9a-f]{16}$/.test(随机)) {
    随机 = crypto.randomBytes(8).toString("hex"); // 8 字节＝16 位 hex，本进程第一次建身份时掷一次
    process.env[身份随机段环境变量] = 随机;
  }
  const 摘要 = crypto.createHash("md5").update(`${取机器Guid()}-${随机}`).digest("hex");
  return `pi-${摘要}-${process.pid}`;
}

// 最后上下文 插件见过的最后一个 ctx（session_start 里刷新）。取实际档 的兵底就读它。
let 最后上下文: any = null;

// 交流数据 —— 全插件与服务端交流的【唯一】出口：一次 POST 一趟往返，去的是 流出内容，回的是 流入内容。
//     流入内容 = await 插件.交流数据(流出内容)      ★一个入参、一张表，不是六个位置参数
// 服务端那一侧的对等表达（上报.go，2026-11-25 名字落实）：
//     流出数据 = 服务端.交流数据(流入数据)，里面就两步：处理数据(流入数据) + 发送数据(身份, 流出数据)。
//
// ★流出内容 是一张中文键的表，与服务端的 流入数据 逐键同名，两边都能直接按键解析：
//     { 身份, 会话文件, 智能体状态, 上报序号,          // 前三个是主线；序号可省（见下）
//       实际档, 实际目录, 实际档号, 实际档名,          // pi 此刻真在写哪份；取不到就别给这个键
//       正文, 正文md5,                                // 有正文才带；md5 不给就在这里现算
//       已用, 已撤回, 撤回失败, 已收到 }               // 四个 ID 数组，顺路回报
// ★流入内容 也是张表（服务端 上报.go 的 流出数据，恒含全部键，见 交流契约 §3）：
//     { 状态, 原因, 会话ID, 会话文件, pid, 发言ID, 待发, 待撤, md5 }
//
// ★★中文键只活在「内容」这一层。HTTP 表单键仍然 ASCII（identity/session/status/seq/used/…）：
//   中文键要过 percent-encoding，node 与 Go 两端对不上时最难排。映射全插件只有 上行表单 那一份。
// ★叫「交流」是有讲究的：去与回是同一次往返，不是两条管道。服务端从不主动敲门，
//   它要投给 pi 的东西只能随这一次的应答带回来，而且 待发 是取走即置 2（上报.go 里写明）——
//   所以拿到回包不处理，那条发言就卡在「已投递」出不去了。
// 2026-11-24 合成：以前这里是两副面孔各自 fetch —— 发送数据（能带正文，返回值只当布尔用，
//   回包扔掉）与 上报并取回（带 seq 与回执，读回包）。加字段两边都得贴，只贴一条等于没贴；
//   更要命的是 发送数据 那次照样会触发服务端把 待发 取走并置 2，却又把回包丢掉。
//   2026-11-25 收成一个参数：以后加字段只动 流出内容 这张表，函数签名永远不再变。
// 上报序号 不给就在这里自增——序号跟着「一次交流」走，由各调用点自己加谁都能漏（以前真漏过）。
// 返回值：服务端的 流入内容（含 会话ID／待发／待撤／md5 等）；没连上或解不出 → null。
//   null 就是「这次没交流成」：账留在 待回报 里，下一次心跳一并再交，绝不丢。
// ★带了正文时「成功」不只看出 HTTP 200：要 流入内容.md5 以「-正确」结尾才算真落库；
//   回「-错误」是服务端明说这条没入库（HTTP 照样 200），拿 200 当成功等于自己骗自己。
// 内部把错全吞掉：交流不成也只是掉线，绝不能把错抛回 pi。
// 取实际档 —— 问 pi 本尊「这个会话的档到底在哪」，而不是照抄我们塞给它的环境变量。
//
// 为什么要问它（2026-11-24 实测）：服务端预建的占位档与 pi 真写的档是两本账。
//
//	库里登记（→ 会话托管表）…T02-08-43-000Z_9d20a5.jsonl   0 字节
//	pi 实际在写（~\.pi\agent\sessions\<cwd>\）…T02-08-43-335Z_01a20b50-…  404524 字节
//
// 同一次起会话留下两份，偏差 0 秒——拿环境变量那份去「查看存档」永远是空的。
//
// 四个 getter 都在扩展可见的 ReadonlySessionManager 里（源码
// packages/coding-agent/src/core/session-manager.ts:245-261 的 Pick 清单；
// 同目 core/extensions/types.ts:335 把它交给扩展的 ctx.sessionManager）。
// ★两个必须当回事的细节：
//   ① getSessionFile(): string | undefined（session-manager.ts:1156）——**会空**；
//   ② 它上面那条注释："A new session file is created only once the session contains a user or
//      assistant message. Setup entries alone (model, thinking level, system prompt) stay in
//      memory"——没说过话的新会话本来就没有档，**取不到是设计如此，不是出错**。
//   所以这里一律容错成空串、并且只在取到值时才带键，由服务端自己判、下次心跳再取。
function 取实际档(上下文) {
  // ★不传参也有兵底：5 秒一跳的心跳与即时插报都必须带得上档名，靠每个调用点记得传一个参数靠不住
  //   （出口已合成一个 交流数据；以前是两个各自 fetch，见下面那段坑注）。
  const 管 = ((上下文 || 最后上下文) && (上下文 || 最后上下文).sessionManager);
  const 取 = (名) => {
    try {
      const 功 = 管 && 管[名];
      return typeof 功 === "function" ? String(功.call(管) ?? "").trim() : "";
    } catch {
      return ""; // getter 报错（会话实例被换掉那类）当「这次没取到」，下次心跳再取，绝不把宿主带走
    }
  };
  // ★落盘闸（老板 2026-12-01 定）：档名一跟会话对象一起定下来，可文件要等会话里真出现一条
  //   user/assistant 消息才建出来（就是上面 session-manager.ts 那条注释）。这段空窗里
  //   getSessionFile() 有值、盘上却没这个文件，原样报上去服务端就把 实时会话托管表.会话文件全名
  //   填成一条死路径：左栏看着「有档」，点「查看存档」是空的，派活 --resume 指向不存在的文件
  //   （11-30 实测 会话#1 就这么挂了 53 分钟，心跳每 5 秒把同一个死名字再报一遍）。
  //   所以：**没落盘就当这个键没取到**，不报全名、只报 session-dir；服务端 窗口该认吗 有
  //   「只报了 session-dir，而且归服务端管」那一支，归属照旧认得上，进程照旧进无档区排队。
  //   pi 把档真落盘了，下一拍心跳自然把全名带上去，无档转正 就地挂上会话ID。
  const 已落盘 = (档) => {
    // ★只认具体那份 .jsonl：pi 偶尔只给到目录（接入那一拍），服务端 定位托管 第一步也只认 .jsonl，
    //   目录串报上去会让好几个新进程顶成一行（老板 2026-12-01 第一步那道闸，挪到这里先挡住）。
    if (!档 || !档.endsWith(".jsonl")) return "";
    try {
      return fs.existsSync(档) ? 档 : "";
    } catch {
      return ""; // 判不动就当没落盘：宁可不报，也不给服务端一条死路径
    }
  };
  return {
    sessionFileReal: 已落盘(取("getSessionFile")),
    sessionDirReal: 取("getSessionDir"),
    sessionIdReal: 取("getSessionId"),
    sessionNameReal: 取("getSessionName"),
  };
}

// 取上下文使用 —— 问 pi 本尊「这块屏的上下文用了多少」，塑成服务端要的那一句短文本。
//
// 数据源 ctx.getContextUsage()，形状与算法以 pi 源码为准（<PI源码目录>
// packages/coding-agent/src/core/agent-session.ts:4297，无 model 或 contextWindow<=0 直接
// 回 undefined；压缩之后、下一条 LLM 回应之前 percent/tokens 是 null）。
//
// ★形状拄 pi 自己页脚那一句（modes/interactive/components/footer.ts:203-206）：
//	`${contextPercent}%/${formatTokens(contextWindow)}`
//   ——斜杠后面是**上下文窗口大小**，不是已用 token；percent 拿不到时 pi 显示 `?/268k`，
//   这里也这么塑（窗口是已知的，报出来比空着有用）。老板要的就是页脚那个形状。
// 千分位也拄 formatTokens（footer.ts:25-31）同一段规则：两端同一个数塑出同一个串，不致于
// 网页上 268k、pi 页脚上 267.5k 看着像两个东西。
//
// ★整个口子不存在／报错／窗口<=0 → 交空串：空串上行时根本不带这个键（上行表单 空值不贴），
//   服务端 上下文使用落库 见空也不写库，上一拍的真值因此不会被抹掉。
// 模型直报 最近一次 model_select 事件带来的「provider/id」。★为什么要它：ctx.model 是 ctx
// 构造时注进去的那一份，会话中途换模型时不一定跟着新（真值在 ModelSelectEvent.model 里，
// PI 源码 core/agent-session.ts:2716-2729 先改 this.model 再 emit）；所以上面事件报过的那一份优先。
let 模型直报 = "";

// 流上模型 从 provider_stream_event 攒下的「这一轮真打给哪家哪个模型」（types.ts:954-960：provider／api／model 都是字符串）。
//   ★为什么要它兜底：ctx.model 按 Pi 注释可为 undefined；model_select 又只在 setModel 里触发（agent-session.ts:2695），
//   启动后从没换过模型就一发都不来。可只要这个会话真跑过一轮，provider_stream_event 必然带来过模型名。
let 流上模型 = "";

// 模型待交 服务端挂了 模型令、这里取到了答案，在等下一趟车（★交完即清，不变成每拍都报）。
let 模型待交 = "";

// 交模型待交 取走并清账：一次问答只交一次，下一次服务端要再问就再挂一条令。
function 交模型待交(): string {
  const 串 = 模型待交;
  模型待交 = "";
  return 串;
}

// 模串 把一个 Model 对象收成「provider/id」；字段名照 packages/ai/src/types.ts 的 BaseModel。
function 模串(模: any): string {
  if (!模 || typeof 模 !== "object") return "";
  const 纯 = (值: any) => (typeof 值 === "string" ? 值.trim() : "");
  const 家 = 纯(模.provider), 号 = 纯(模.id);
  if (!家 || !号) return ""; // 认不出 provider/id 就不报：拼个 "undefined/x" 上去，界面只能跟着错
  return `${家}/${号}`;
}

// 取当前模型 读出本插件所在的这个 Pi 进程**此刻真在用**的模型，报成「provider/id」。
// 平时读 ctx.model（PI 源码 core/extensions/types.ts:366「Current model (may be undefined)」，
// 宿主那一份 getter 在 core/agent-session.ts:3661 `getModel: () => this.model`）；
// 会话中途换过模型就读 模型直报。读不到回空串，空串在服务端不写（与 取上下文使用 一个待遇）：
// 宁可不报，不拿假值把上一拍的真值抹了。
  // ★「换成指定那一个」是有口子的（2026-12-13 查源码纠正，别再照我旧注释说没有）：ExtensionAPI 上就有 setModel(model)
  //   （types.ts:1852-1855，注释明写「改当前会话、不动新会话的默认」＝正是「设为当前使用」要的动作），Model 实例
  //   从 ctx.modelRegistry／getScopedModels()（types.ts:364、367）按 provider+id 取。★本函数只管读，切换另开一条令办。
function 取当前模型(上下文: any): string {
  if (模型直报) return 模型直报;
  const 屏 = 上下文 || 最后上下文;
  const 模: any = 屏 && (屏 as any).model;
  const 串 = 模串(模);
  if (串) return 串;
  if (流上模型) return 流上模型; // ctx.model 给不出来时，用这一轮真打过的模型名（同一种 provider/id 形态）
  // ★读不到别只甩一句「读不到」——把现场带回去，服务端日志一就能说清卡在哪一层（值照样不写库）。
  if (!屏) return "读不到·没有上下文";
  if (!模) return "读不到·ctx.model 为空（Pi 源码 core/extensions/types.ts:366 写明它可为 undefined）";
  return `读不到·ctx.model 有对象但认不出 provider/id（provider=${typeof 模.provider} id=${typeof 模.id}）`;
}

function 取上下文使用(上下文: any): string {
  const 屏 = 上下文 || 最后上下文;
  let 用: any = null;
  try {
    const 函 = 屏 && (屏 as any).getContextUsage;
    if (typeof 函 !== "function") return ""; // pi 太老，没这个口子
    用 = 函.call(屏);
  } catch {
    return "";
  }
  if (!用) return "";
  const 数 = (值: any): number | null => (typeof 值 === "number" && Number.isFinite(值) ? 值 : null);
  const 窗口 = 数(用.contextWindow) || 0;
  if (窗口 <= 0) return ""; // pi 自己在这种情形直接回 undefined，这里也不报
  const 百分 = 数(用.percent);
  // ★拄 pi 那两个分支（footer.ts:203-206）：percent 拿不到时整串是 `?/268k`——**不带那个 %**。
  //   写成 `?%` 是我这里自己塑的，页脚上可没那个字。
  return 百分 === null ? `?/${令牌数文本(窗口)}` : `${百分.toFixed(1)}%/${令牌数文本(窗口)}`;
}

// 令牌数文本 —— 逐字拄 pi 的 formatTokens（footer.ts:25-31），规则一字不改。
function 令牌数文本(n: number): string {
  if (n < 1000) return n.toString();
  if (n < 10000) return `${(n / 1000).toFixed(1)}k`;
  if (n < 1000000) return `${Math.round(n / 1000)}k`;
  if (n < 10000000) return `${(n / 1000000).toFixed(1)}M`;
  return `${Math.round(n / 1000000)}M`;
}

// 贴实际档 把上面那份塑进上行表单。★正式链路已不走它——上行键的映射全在 上行表单 那一份里
// （内容层中文键 → 表单层 ASCII 键）。留着只给测试台验四种 ctx 形态（它直接喂 ASCII 那份）。
// 上行键一律 ASCII（中文键要过 percent-encoding，两端最难对）。
// 取不到的键不贴：贴个空串上去，服务端分不清「pi 说现在确实没档」与「插件根本没报」。
function 贴实际档(表: Record<string, string>, 实际: any) {
  if (!实际) return 表;
  for (const 键 of ["sessionFileReal", "sessionDirReal", "sessionIdReal", "sessionNameReal"]) {
    if (实际[键]) 表[键] = 实际[键];
  }
  return 表;
}

// 上行表单 —— 中文键的 流出内容 → ASCII 的 HTTP 表单。
// ★全插件唯一一份映射表，别处一律不许自己拼表单。服务端对应的那份在 上报.go 的 解流入数据。
// 空值不贴：贴个空串上去，服务端分不清「pi 现在确实没档」与「插件根本没报」。
const 上行映射: [string, string][] = [
  ["已用", "used"], ["已撤回", "retracted"], ["撤回失败", "retract_fail"], ["已收到", "received"],
  ["实际档", "sessionFileReal"], ["实际目录", "sessionDirReal"],
  ["实际档号", "sessionIdReal"], ["实际档名", "sessionNameReal"],
  ["上下文使用", "ctxUsage"], // 形如「70.3%/268k」；服务端 上下文使用落库 把它写进 实时会话托管表.上下文使用
  ["段报", "parts"], // ★整批段就靠这一个键上来：以后加回程**不再加键**，映射表从此不动
  ["插件代码", "pluginCode"], // ★版本指纹：漏加这一行时它会被 上行表单 静默丢掉，害我把「没吃到新代码」冤枉了两轮（2026-12-13）
  ["模型", "model"], // 形如「strata8080/qwen3-max」；★只在服务端挂了 /当前模型 那一拍才带，服务端交给等着的人，不落库
  ["等候时间", "waitMs"], // 毫秒：它在等结果等了多久（pi 那行的 Elapsed）；服务端 等候时间落库 → 实时会话托管表.等候时间
                          // ★0 必须贴（上面“空值不贴”只拦 undefined/null/""，数字 0 过得去）：那一拍它就是没在等
];
function 上行表单(流出内容: 流出内容, 序号文本: string | number): 上行表 {
  const 内 = 流出内容 || {};
  const 表: 上行表 = {
    identity: 内.身份 || "",
    session: 内.会话文件 || "",
    status: String(内.智能体状态 ?? ""),
    seq: String(序号文本),
  };
  if (内.正文) {
    表.body = String(内.正文); // 内容
    // md5 默认在这里现算：让调用方自己算就是多留一个算错的机会（正文与字节数必须同源自证）
    表.md5 = 内.正文md5 || crypto.createHash("md5").update(String(内.正文)).digest("hex");
  }
  for (const [中, 英] of 上行映射) {
    const 值 = 内[中];
    if (值 === undefined || 值 === null || 值 === "") continue;
    // 回报那四串在内容里是数组，上线仍是逗号串；服务端 取ID串 认逗号与空格
    表[英] = Array.isArray(值) ? 值.join(",") : String(值);
  }
  return 表;
}

async function 交流数据(流出内容: 流出内容): Promise<any> {
  try {
    序号 += 1; // 序号跟着「一次交流」走；调用点给了 上报序号 就用它
    const 表 = 上行表单(流出内容, (流出内容 && 流出内容.上报序号) || 序号);
    const 响应 = await fetch(`${服务地址}/上报`, {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded; charset=utf-8" },
      body: new URLSearchParams(表),
      signal: AbortSignal.timeout(3000),
    });
    if (!响应.ok) return null;
    return await 响应.json().catch(() => null);
  } catch {
    return null; // 交流不成只是掉线：账留在 待回报 里下次再交，绝不能把错抛回 pi、更不能带走宿主
  }
}

// 原生事件模块（C 编的 pi_event.node）—— 判活的正解。
//
// 为什么需要它：pi 的扩展入口只认 .ts/.js，而 CreateEventW 在 node 里够不着（node 不能按
// 导出名调任意 kernel32 函数）。所以入口仍是 JS，原生部分交给 .node：句柄就住在 pi 进程里，
// pi 一死 Windows 回收句柄 → 事件名从内核消失 → 服务端 OpenEventW 立刻打不开。
// 实测（2026-11-21 晚）：node 期间 OpenEventW 在=True；退出后 在=False 错误=2。
//
// 本包是 ESM（package.json 里 type:module），.node 只能用 createRequire 加载。
// ★加载失败绝不让插件趴下：退回下面那个文件锁，服务端 在线判据 两条都认。
const 本地 = createRequire(import.meta.url);
let 事件模块: any = null;
try {
  事件模块 = 本地("./pi_event.node");
} catch {
  事件模块 = null; // 没编译、平台不对、node ABI 不配套——都退到文件锁，不影响上报
}

// 挂事件 —— 把身份串变成进程内的命名事件。返回是否挂上。
// ── 逐字推流（网页上要看到 Pi 一边生成一边长）────────────────────────────────
// ★为什么非得走这条路：pi 写会话文件是「整行 append」，一条 assistant 消息写完才落盘，
//   服务端读文件永远只能看到已完成的条目——轮询调到多快都变不出逐字，这不是调参能解的。
//   唯一的实时来源是 pi 进程内的 message_update，所以只能由插件这里把它拐出来。
// ★上报的是「到目前为止的全量文本」，不是 token 差量：两端各记偏移，重启、乱序、丢包
//   任一种都会错位，而错位的表现是气泡里长出半截重复的字，现场最难查。报全量让前端整段重写，天然幂等。
// ★节流 250ms：一轮回复可能上百个 delta，不节流就是几十 KB 白跑还拖慢 pi。队列只留最后一帧。
const 流节流毫秒 = 250;
let 流待送: any = null;
let 流定时器: any = null;
let 流上次推刻 = 0;
let 流喊过 = false; // 服务端没起、地址错这类情况只抱怨一次，别把 pi 界面刷满

async function 推流增量(身份值, 文本, 收口, 角色) {
  const 串 = String(文本 || "");
  if (!串 && !收口) return; // 纯工具调用的一轮没有正文，半成品阶段没什么可推
  流上次推刻 = Date.now();
  try {
    const 表 = new URLSearchParams();
    表.set("identity", 身份值);
    表.set("kind", 收口 ? "final" : "growth");
    // ★role 分两路：assistant＝说出口的话，thinking＝还在想的字。服务端 流事件.Role 本来就是透传的，
    //   原先这里硬编码 assistant，前端只有一个生长气泡——于是 thinking 就算推上来也没地方画。
    表.set("role", 角色 || "assistant");
    表.set("text", 串);
    const 响 = await fetch(`${服务地址}/stream-push`, { method: "POST", body: 表 });
    if (!响.ok && !流喊过) {
      流喊过 = true;
      console.warn(`警告：逐字推送被服务端拒 ${响.status}（只报一次，不影响 pi 干活）`);
    }
  } catch (错) {
    if (!流喊过) {
      流喊过 = true;
      console.warn(`警告：逐字推送发不出去（只报一次）：${String((错 && 错.message) || 错)}`);
    }
  }
}

function 排一次流推(身份值, 思考, 正文) {
  流待送 = { 思考, 正文 };
  if (流定时器) return; // 已经排了一班：后面的 delta 只更新内容，不再另起一班
  const 等 = Math.max(0, 流节流毫秒 - (Date.now() - 流上次推刻));
  流定时器 = setTimeout(() => {
    流定时器 = null;
    const 待 = 流待送;
    流待送 = null;
    if (!待) return;
    // 两路各推一趟、role 分开：前端靠它决定这串字进「Pi 正在想」还是「Pi 正在生成」。
    // 不串起来等：两路各自全量幂等，并发到了也只是各自重画自己那个气泡。
    if (待.思考) 推流增量(身份值, 待.思考, false, "thinking");
    if (待.正文) 推流增量(身份值, 待.正文, false, "assistant");
  }, 等);
}

// ── 工具实时推送（网页中间栏要像 TUI 那样当场冒出一行工具调用）──────────────
// ★为什么不能等落盘：pi 是**跑完才 append 那一行**，bash 跑四十秒网页就四十秒空白，
//   而 TUI 是当场挂上那一行、边跑边刷输出。唯一的实时源就是 tool_execution_start/update/end
//   这三件事，它们只在进程内，所以只能插件这里拐出来（跟逐字推流同一个道理）。
// ★节流 120ms、只留每个调用号的最新一帧：bash 输出是成块来的，不节流就是几十趟白跑。
//   键名全 ASCII：这是 node↔Go 的线上东西，与契约 §2「上行键必须 ASCII」同口径。
// ★入参与输出都先截：write 的 content 能到几百 KB，一帧就能把环形缓冲顶满、把别人的帧挤掉。
const 工具节流毫秒 = 120;
const 工具入参上限 = 4000;
const 工具输出上限 = 8000; // ★与 入参 相加要远小于服务端 流工具上限（20000），否则整帧被丢
const 工具待送 = new Map(); // 调用号 → 最新一帧（只留最新）
const 工具起表 = new Map(); // 调用号 → 收到 tool_execution_start 那刻的 performance.now()
const 工具父号 = new Map(); // 调用号 → 是别人（codemode 脚本）代开的哪个工具的下级；算等候时间时要跳过
let 工具定时器 = null;

/**
 * 这条工具跑到这会儿已经跑了多久（毫秒）——就是 pi 界面上一行末尾那个 `Elapsed 4m 55s` 的口径。
 * ★pi 那个数**不是数据，是 TUI 现画的**：render-utils.ts 的 toolTimerText 在 renderCall 里自己
 *   Date.now() 起表、每秒重画一次，扩展拿不到它。能程序化拿到的只有 tool_execution_end 的
 *   durationMs（agent-loop.ts:838 用 performance.now() 量 execute() 的净耗时，TUI 收口时拿它换成
 *   `Took …`）。所以执行中的实时值只能由我们自己起表：起表点在 tool_execution_start，而 pi 是先
 *   emit start 再进 execute（agent-loop.ts:605 → 838），中间只隔一个 prepareToolCall，跟 TUI 的起表点
 *   同一个位置。收口仍以 durationMs 为准（它是 pi 自己量的，且随会话档持久化、重载后还在）。
 */
function 算已毫秒(号) {
  const 起 = 工具起表.get(号);
  return 起 === undefined ? undefined : Math.max(0, Math.round(performance.now() - 起));
}

function 清工具起表() {
  工具起表.clear();
  工具父号.clear(); // 只给探针用
}

// 取工具起表／取工具父号 只给探针拿在手里造场景（工具事件只能由 pi 自己发，探针发不了）。
// 交的是真 Map，探针能直接往里摆“五秒前起的一条”，不用拿真时间干等。
function 取工具起表() {
  return 工具起表;
}
function 取工具父号() {
  return 工具父号;
}

/**
 * 这个智能体此刻“在等结果、已经等了多久”（毫秒）——就是 pi 界面上一行末尾那个 `Elapsed 4m 55s`，
 * 也是服务端 实时会话托管表.等候时间 那一格的数（老板 2026-12-06 定）。
 * ★取“当下在跑的那几条里跑得最久的”：一轮里工具是一个接一个的，正在跑的才是“它在等”的证据；
 *   一个都没在跑（它在说话、在想、在等你回话）就是 0，**0 是真值不是“没数”**，照报。
 * ★带 parentToolCallId 的那几条不算：codemode 脚本里再开的工具，它外层那条自己已经在计时了，
 *   算进去就是拿子任务的零碎时长盖掉外层那条真正“卡住”的时长。
 */
function 取等候毫秒() {
	// ★口径跟滚屏那一行末尾的 `耗时 48.1s` **完全同一个数**（老板 2026-12-07 指着那一行说"我要的就是这个数据"）：
	//   滚屏那行是 算已毫秒(号) 从 工具起表 里按调用号算的，所以这里也只能从同一张表取，别再另加过滤。
	// ★原来这里有一句 `if (工具父号.has(号)) continue;`（想排掉 codemode 脚本代开的子工具），实测正是它把号
	//   跳光、恒回 0：codemode 会话里正在跑的恰恰是被登记成"子调用"的那条，滚屏给它显示 48.1s，这边却 0。
	//   父号照旧记（1868 行，别的用途还要用），只是不再拿它当"不算在等"的理由。
	let 最长 = 0;
	const 此刻 = performance.now();
	for (const 起 of 工具起表.values()) {
		const 已 = Math.round(此刻 - 起);
		if (已 > 最长) 最长 = 已;
	}
	return 最长;
}

function 缩值(值, 上限) {
  if (值 == null) return "";
  const 文 = typeof 值 === "string" ? 值 : (JSON.stringify(值) ?? String(值));
  return 文.length > 上限 ? 文.slice(0, 上限) + "…（已截，全量在会话档里）" : 文;
}

// 缩入参 把工具入参压成**一定合法**的 JSON 文本。
// ★为什么不能用 缩值：缩值 是先 stringify 再按字符切，write 的 content 动辄几十 KB，切完就是半截
//   JSON；前端 上工具帧 里 JSON.parse 一抛错就整帧 return 丢掉 → write 那一行从 start 到 end **一帧都上不了屏**
//   （老板 2026-12-03：“重复没了，但 write 过程不同步”）。所以不能切字，只能**拆字段**。
// 大字段（write 的 content、edit 的 oldText/newText）截前段并标上原长；数组只留前几项；
// 实在压不下就退化成“只留键名与长度”的骨架——**吐出去的一定能 parse**。
function 缩入参(入参: any): string {
  if (入参 == null) return "";
  let 象 = 入参;
  if (typeof 象 === "string") {
    try {
      象 = JSON.parse(象);
    } catch {
      return 缩值(入参, 工具入参上限); // 本来就不是 JSON（自定义工具的字符串入参）：按旧路截，前端也不 parse 它
    }
  }
  if (!象 || typeof 象 !== "object") return 缩值(象, 工具入参上限);
  const 单项 = 1200; // 单个字符串字段留这么多字：够 write 预览前几十行，又远不到上限
  const 瘦 = (对: any): any => {
    const 出: any = {};
    for (const [键, 值] of Object.entries(对)) {
      if (typeof 值 === "string") {
        出[键] = 值.length > 单项 ? 值.slice(0, 单项) + `…（共 ${值.length} 字符，全量在会话档里）` : 值;
      } else if (Array.isArray(值)) {
        出[键] = 值.slice(0, 24).map((项) => (项 && typeof 项 === "object" ? 瘦(项) : 项));
        if (值.length > 24) 出[`${键}__还有`] = 值.length - 24;
      } else if (值 && typeof 值 === "object") 出[键] = 瘦(值);
      else 出[键] = 值;
    }
    return 出;
  };
  let 文 = "";
  try {
    文 = JSON.stringify(瘦(象));
  } catch {
    return 缩值(象, 工具入参上限);
  }
  if (文.length > 工具入参上限) {
    const 骨架: any = {};
    for (const [键, 值] of Object.entries(象)) {
      骨架[键] = typeof 值 === "string" ? `${值.length} 字符` : Array.isArray(值) ? `${值.length} 项` : 值;
    }
    try {
      文 = JSON.stringify({ 入参过大只留骨架: true, 骨架 });
    } catch {
      文 = "{}";
    }
  }
  return 文;
}

// 取输出 把 ToolResult（content 里一堆 text 块）摊成一串字；image 块不管（中间栏不做图片预览）。
function 取输出(结果) {
  if (!结果) return "";
  const 块 = 结果.content || 结果;
  if (!Array.isArray(块)) return 缩值(块, 工具输出上限);
  return 缩值(
    块.filter((片) => 片 && 片.type === "text").map((片) => 片.text || "").join("\n"),
    工具输出上限,
  );
}

async function 推工具(身份值, 录) {
  let 串;
  try {
    串 = JSON.stringify(录);
  } catch (错) {
    return; // 抽风形状（循环引用那种）就丢这一帧，绝不能把 pi 干活带倒
  }
  if (!串 || 串.length > 18000) return; // 与服务端 流工具上限 对齐：宁可不发，不发半截 JSON
  try {
    const 表 = new URLSearchParams();
    表.set("identity", 身份值);
    表.set("kind", "tool");
    表.set("tool", 串);
    await fetch(`${服务地址}/stream-push`, { method: "POST", body: 表 });
  } catch (错) {
    // 不喊：落盘条目那 1.2 秒一轮的轮询照样会补上，实时行只是差一拍，不是丢内容。
  }
}

function 排工具推(身份值, 录) {
  工具待送.set(录.toolCallId, 录);
  if (工具定时器) return;
  工具定时器 = setTimeout(() => {
    工具定时器 = null;
    const 批 = [...工具待送.values()];
    工具待送.clear();
    for (const 一 of 批) 推工具(身份值, 一);
  }, 工具节流毫秒);
}

function 收流推(身份值, 思考, 正文) {
  if (流定时器) {
    clearTimeout(流定时器);
    流定时器 = null;
  }
  流待送 = null;
  // 收口两路都发（空串也发）：只发正文的话，「Pi 正在想」那个气泡会永远挂在屏上不动。
  // 服务端 处理流增量 对空 text 不拦，前端 final 按 role 各自定住，不会串。
  推流增量(身份值, 思考 || "", true, "thinking");
  推流增量(身份值, 正文 || "", true, "assistant"); // 收口：最终全量必须送出去一次，前端靠它定稿
}

function 挂事件(身份值: string) {
  try {
    return 事件模块 ? !!事件模块.createEvent(身份值) : false;
  } catch {
    return false;
  }
}

// 持在线锁 —— 服务端判活用的**文件独占句柄**，等价于命名事件，但 node 零依赖。
//
// 为什么不是真事件：node 调不了 kernel32（只能 dlopen 符合 N-API 的 .node，不能按导出名调任意
// 函数），要真上 CreateEventW 就得给插件装 koffi 或多养一个 helper exe，两者都跟
// 「正式版只拷 bin\」相冲。文件独占锁与事件是同一条命：**进程一死，Windows 回收它全部
// 句柄，锁自动释放**，消失时机一模一样。
//
// ★openSync 之后**绝不关闭**，也别给它注册任何退出钩子去关：一关就相等于“我下线了”，
//   而我们要的是“进程还在不在”。服务端拿 dwShareMode=0 去开：开得开＝离线，开不进来＝在线。
// 锁文件里写 pid 与启动时间：pid 万一被系统复用，服务端还能拿这两样二次核验。
let 在线锁句柄: any = null;
function 持在线锁(身份值: string) {
  try {
    const 目录 = (process.env.CHATROOM_ONLINE_DIR || "").trim();
    if (!目录 || !身份值) return false;
    fs.mkdirSync(目录, { recursive: true });
    在线锁句柄 = fs.openSync(path.join(目录, `${身份值}.lock`), "w");
    fs.writeFileSync(
      在线锁句柄,
      JSON.stringify({ pid: process.pid, 启动时间: new Date().toISOString(), 身份: 身份值 }),
    );
    return true;
  } catch {
    return false; // 锁拿不到不影响上报：服务端还有事件那一条路，只是判活退回心跳
  }
}

// ── 心跳与发言投递（2026-11-22）─────────────────────────────────────────
//
// 光有 session_start 那一次上报，服务端只能知道“这个进程活着”，永远等不到
// 「这条已喂进 Pi」这种回话，所以 投给插件／取待撤销 两个口一直空转：网页上发的话
// 停在 待发，撤回停在 撤回中。这一段就是把最后这一环接上。
//
// 一次 HTTP 办四件事：交上当前状态与三串回报，把该投递的、该撤回的、该执行的指令带回来。
// ★2026-12-02 老板令「不忙时结束进程也应该很快」：5 秒这一拍是链路上最大的一块空等——
//   网页按下去到插件取走这条，平均要等 2.5 秒、最坏 5 秒。压到 2.5 秒后平均 1.25 秒。
//   ★2026-12-06 老板令再压到 1 秒：2.5 秒那一拍仍是链路上最大的一块空等（网页按下去到插件
//   取走这条平均还要等 1.25 秒），左栏那一下的选中与滚屏也跟着这一拍走。判活阈值一个都没动
//   （服务端 通道在线宽限毫秒=15000、心跳超时毫秒=60000）：1 秒一趟相当于宽限里容 15 趟没回话，
//   比 2.5 秒那档（6 趟）更宽松，只会更少误判掉线。★代价要认：每拍都写一次库（接收时间），
//   会话多了会撞全局 DB 锁（旧版记过这一笔）。
const 心跳毫秒 = 1000;   // ★没事也最迟这么久必发一趟（报平安）：服务端只能靠“多久没交流”算掉线
const 检查毫秒 = 1000;   // 定时器跳距：有事／状态突变最多 1 秒就发车，不必等满 心跳毫秒
const 搬运超时毫秒 = 10000; // 看门狗：一趟最多认 10 秒，超时就放行下一班（不复位会从此闭嘴）
// ★注入窗口：网页发言进队后要等这么久才真地塞给 Pi。撤回只有在这段窗口里才真地
//   撤得回——sendUserMessage 一交出去，Pi 就吃到它了，谁也摸不回来。
//   指令吃的也是这段窗口：人敲错了 /退出，只要窗口没过就还能撤回来。
// 写法注意：原先是 `Number(env || 3000) || 3000`，那句把 **0 顶回 3000**——想设成
// 0（进队就注入、不等窗口）根本设不动，测试也没法把这一段绕开。现在只有「没给／给了
// 非数字／给了负数」才回到默认 3000，合法的 0 就用 0。
const 窗口配置 = Number(process.env.CHATROOM_INJECT_MS);
const 注入窗口毫秒 = Number.isFinite(窗口配置) && 窗口配置 >= 0 ? 窗口配置 : 3000;

// ── 插言模式：Pi 支持的投递方式全部做出来，用 CHATROOM_INJECT_MODE 挑一档当默认 ────
// 依据 Pi 源码（packages/coding-agent/src）：interactive／rpc／extension 三条输入来源最后全部汇进
// AgentSession.prompt()，差别只在 deliverAs（怎么排队）与用哪个 API：
//   core/agent-session.ts:2092 prompt()          统一入口：空闲开一轮，流式中按 streamingBehavior 排队
//   core/agent-session.ts:2140                   ★流式中没给 streamingBehavior 直接抛错——忙时不能裸发
//   core/agent-session.ts:2275 steer() / 2291 followUp()  打断当前这轮 / 等本轮工具与 steer 队列清空
//   core/agent-session.ts:2429 sendUserMessage()  插件 API，就是转调 prompt()，只把 source 标成 extension
//   core/extensions/types.ts:1735 sendMessage()  自定义消息：triggerTurn 定要不要开轮，deliverAs 多一个 nextTurn
//   core/extensions/types.ts:1751 appendEntry()  只进会话库存状态，一个字都不进模型
// TUI 那边：普通回车空闲开轮、流式中一律 steer（interactive-mode.ts:3338），Alt+Enter 才是 followUp
// （keybindings.ts:67 app.message.followUp）。所以「和 TUI 现在一样」= steer。
const 插言模式表 = {
  // 默认那档：与 TUI 普通回车同一条路（空闲开一轮；Pi 在跑就打断插进当前这轮）
  steer: { 要空闲: false, 说明: "同 TUI 普通回车：空闲开一轮，Pi 在跑就插进当前这轮" },
  follow_up: { 要空闲: false, 说明: "同 TUI Alt+Enter：排队，等本轮工具调用与 steer 队列都清空才投" },
  idle_only: { 要空闲: true, 说明: "只在 Pi 空闲时投，忙就攒着——本插件 2026-11-23 之前的老行为，留着当最保守档" },
  next_turn: { 要空闲: false, 说明: "自定义消息，不单独触发一轮：Pi 把它当上下文，随下一条启动消息一起注入" },
  custom_turn: { 要空闲: false, 说明: "自定义消息 + triggerTurn，按 steer 排队；能在会话记录里把聊天室发言与人工输入分开看" },
  entry_only: { 要空闲: false, 说明: "只写会话库存档，一个字都不进模型——留审计排障用，不是给模型看的" },
};
const 默认插言模式 = "steer";

// 解析模式 把配置里的写法归一成表里的键：steer／follow-up／followUp／FOLLOW_UP 都认。
// 认不了返回空串，由调用方决定怎么处理（绝不默默当成某一档）。
function 解析模式(串) {
  const 键 = String(串 || "").trim().toLowerCase().replace(/[\s-]+/g, "_");
  if (插言模式表[键]) return 键;
  const 拼 = 键.replace(/_+/g, "");
  for (const 名 of Object.keys(插言模式表)) if (名.replace(/_+/g, "") === 拼) return 名;
  return "";
}

const 环境模式原值 = String(process.env.CHATROOM_INJECT_MODE || "").trim();
const 环境模式 = 解析模式(环境模式原值);
const 插言模式 = 环境模式 || 默认插言模式;
// 写了却不认识→当场拼一句提醒（session_start 里喊一次）：宁可他看见一句废话，
// 也不能让“配置写错”退化成“发言静默丢了”——那一类坑本文件已经记了三回。
const 模式警告 = 环境模式原值 && !环境模式
  ? `聊天室插言模式「${环境模式原值}」不认识，已回落到 ${默认插言模式}（可用：${Object.keys(插言模式表).join("/")}）`
  : "";

// 挑方式 这批用哪一档：谁在队头谁定（整批一纵喂给 Pi，也就只有一种投递方式）。
// 单条的 投递方式 由服务端下行带下来，将来「停！」走 steer、「补充说明」走 follow_up 就靠它。
function 挑方式(批) {
  for (const 条 of 批) {
    const 试 = 解析模式(条.投递方式);
    if (试) return 试;
  }
  return 插言模式;
}

// ── 在途账：投出去了，但要等 Pi 真开始用才算「已用」──────────────────────
// 为什么必须有这一段（老板 2026-11-23 定案的状态机，服务端 发言状态.go）：
//   1 有效 → 2 已投递（插件收进待发列表，Pi 还没吃，**撤得回来**）
//         → 3 已使用（喂进模型了，**撤不回**：服务端对 3 直接拒撤回）
// 旧写法是 `await 投递()` 一返回就把这批记成已用。可 pi.sendUserMessage 是 fire-and-forget
// （agent-session.ts:3456 把 rejection 换成 emitError），返回只代表“喊了一嗓子”，不代表 Pi 吃了：
// follow_up 可能排好几轮队。于是 Pi 还没吃到的发言被标成 3，网页上撤回入口当场消失——
// 把“撤得回”的说成“撤不回”，比报慢了方向更坏。
// 现在：投出去先挂在途账，等 Pi 的 message_start(user) 把这条端出来（Pi 在 agent-session.ts:1122
// 是先摘队列、后 emit，顺序对我们有利），再记已用并**立刻**回报，不等下一轮心跳。
let 在途账: 在途条[] = []; // [{ 文本, ID: [], 方式, 时刻 }]
// 在途超时：投出去却迟迟等不到 message_start（被 abort、被取回队列、Pi 崩了一半）。
// 到点只从账上摸掉并喊一声，服务端那条**留在 2**：留在 2 是诚实的，它确实没进模型。
const 在途超时毫秒 = 90000;

function 挂在途(文本: string, 批: 待发行[], 方式: string) {
  在途账.push({ 文本: String(文本), ID: 批.map((条) => 条.ID), 方式, 时刻: Date.now() });
}

// 核在途 拿 Pi 端出来的 user 文本去账上认亲，命中就把那批发言号交回去（并从账上摸掉）。
// 只认 trim 后完全相等：我们投的是整段 join，Pi 端出来的也应该是整段。
// 极小概率撞车（人在 TUI 手打了一模一样一段话）→ 顶多提前置 3，不会丢发言。
function 核在途(文本: string) {
  const 文 = String(文本 || "").trim();
  if (!文) return null;
  const 位 = 在途账.findIndex((记) => 记.文本.trim() === 文);
  return 位 < 0 ? null : 在途账.splice(位, 1)[0];
}

// 清在途超时 由心跳顺手调，不另开定时器。返回被摸掉的几条，供调用方喊人。
function 清在途超时() {
  const 刻 = Date.now();
  const 到点 = 在途账.filter((记) => 刻 - 记.时刻 > 在途超时毫秒);
  if (到点.length) 在途账 = 在途账.filter((记) => 刻 - 记.时刻 <= 在途超时毫秒);
  return 到点;
}

// ★命令由插件自己认：发言里出现这些，就是要让智能体做对应的动作，服务端不管定性。
//   /q ／ /exit ／ /退出  → 退出令：Pi 自己收（左栏右键菜单那项「结束进程」就是发这一句）
//   /reload ／ /重新加载 → 重载令：重载扩展/技能/提示词，改完 index.ts 不用重启会话
//   /new ／ /新建会话    → 新会话令：让 Pi 换一份全新的会话档（旧档不删，parentSession 指回去）
//   /compact ／ /压缩上下文 → 压缩令：把旧对话压成一份摘要、腾出上下文（就是那块屏幕上的 /compact）
// ★整句逐字相等才算命令（去首尾空白、去**末尾一个**句末标点、比小写）：句子里夹一个 /q
//   不算，那是要给模型看的正文。剥末尾标点是为手机输入法自动补的「。」（2026-12-02 老板报）。
// ★服务端不参与定性（服务端 发言.go:256「内容整句是不是命令服务端不管：发言就是发言」），
//   而且 迁移 4 已把 发言记录.类型 那一列删掉，库里根本没有「命令」这一档 —— 所以这里加一条别名，
//   服务端一个字都不用改。
const 退出令 = "/q";
const 重载令 = "/reload";
const 新会话令 = "/new";
const 压缩令 = "/compact"; // ★把旧对话压成摘要、腾出上下文：就是那块屏幕上的 /compact（老板 2026-12-08 要网页上也有这一条）
const 停止令 = "/停止处理"; // ★服务端把网页上那一下记成这个串的一条控制令（见上行注释）
// ★模型令（2026-12-13 老板定）：服务端**要用了才挂这一条**（如：设置-模型 里编辑区刚摆出某一行，
// 要知道它是不是当前选中那条会话的 Pi 正在用的模型）。插件收到就把现值交一次就清，
// ★绝不每拍报、也不在两端留记录——每拍报等于替 pi 养一份会漂的副本，错一拍就拿旧值打对钩。
const 模型令 = "/当前模型";
// ★设模型令（2026-12-13 老板定「设为当前使用」）：服务端把「把这一行的 Pi 换成哪个模型」记成
// 一条**带参控制令**：内容形如「/设当前模型 strata8080/qwen3-max」。★只改当前会话，不动配置文件
// 里的默认（PI 源码 setModel 的语义，types.ts:1852-1855），跟设置里那颗「启动默认使用」各管一头。
const 设模型令 = "/设当前模型";
// ★可用模型令（2026-12-14 老板定）：问那一台 Pi 要它**真读进来的那份模型表**，一行一个 provider/id。
// 为什么要问它而不是服务端读盘：Pi 才是那份配置文件的消费者，它有自己的读法（内置提供商、
// enabledModels／--models 的 scope、认证状态），而且服务端读盘时它可能已经带着旧表在跑。
// 界面上摆的就该是它换得到的那些，否则就是「列表里有、点下去换不了」。
const 可用模型令 = "/可用模型";

// 插件码 本插件这份 .ts 的落盘时刻，当版本指纹用（老板 2026-12-13 定）。
//   为什么要有它：今天两次排障都卡在「扩展区已是新的，可跑着的 pi 加载的是它启动那一刻那份」，
//   光看文件猜不出来。这串随每拍上报，服务端只在它变化时记一条日志 → reload／重启一眼可见。
let 插件码 = "2026-12-13-1345-D"; // ★硬编码版本记号：改一次插件就抬一下尾缀。取到 mtime 会被它覆盖，取不到它也还在
try {
  const 自身 = (() => {
    try { if (typeof __filename !== "undefined") return __filename as string; } catch {}
    try { return decodeURIComponent(new URL(import.meta.url).pathname.replace(/^\//, "")); } catch {}
    return "";
  })();
  if (自身) 插件码 += " / " + new Date(fs.statSync(自身).mtimeMs).toLocaleString("sv").replace("T", " ");
} catch { 插件码 = ""; } // 认不出就当没有这格，绝不为一个诊断字段把宿主带走
// ★停止令（2026-12-06 老板改案）：网页上点「停止处理」不再生成一颗 回.停止，而是把这一个串
// 记到那条会话ID 名下当一条**控制令发言**（服务端 控制令.go）。它跟 /q 同一条路：
// 走 待发 下来、被本表认住、在 执行指令 里办掉，**不吃注入窗口那三秒**；办完上报已用，
// 库里那条自己走到 3。不错位（发言自带会话ID）、不错过（离线就攒在库里，服务端重启也不丢，
// 也没有「过期作废」这一说）。
const 命令表 = new Map([
  ["/q", 退出令], ["/exit", 退出令], ["/退出", 退出令],
  ["/结束进程", 退出令], ["/quit", 退出令], // ★二期（2026-12-06）：网页上那一下现在也落成一个串了
  ["/停止处理", 停止令], ["/halt", 停止令], ["/stop", 停止令],
  ["/reload", 重载令], ["/重新加载", 重载令],
  ["/new", 新会话令], ["/new-session", 新会话令], ["/newsession", 新会话令],
  ["/新建会话", 新会话令], ["/新会话", 新会话令],
  ["/compact", 压缩令], ["/压缩上下文", 压缩令],
  ["/当前模型", 模型令], ["/查模型", 模型令],
  ["/设当前模型", 设模型令], ["/换模型", 设模型令], // 不带参的裸令也认住：办的时候会明说「没给参数」，比认不得强
  ["/可用模型", 可用模型令], ["/列模型", 可用模型令],
]);

// 带参令集 命令表里只能存不带参的名字，这些令的实际内容带一段参数，所以要比前缀。
const 带参令集 = new Set([设模型令]);

// 是设模型令 这条内容是不是「/设当前模型 …」。
function 是设模型令(内容: string): boolean {
  const 串 = String(内容 || "").trim().toLowerCase();
  return 串 === 设模型令 || 串.startsWith(设模型令 + " ");
}

// 设模型参数 切出「提供商/模型 ID」。★从**原文**切，不能用 去句末 的结果：它把整行小写化了，
//   而提供商 ID 与模型 ID 正是两端比对的依据（服务端 归一 也只用来比，不用来写）。
function 设模型参数(内容: string): string {
  return String(内容 || "").trim().slice(设模型令.length).trim();
}
// 替换令集 会拆掉当前会话/运行时的命令：Pi 不允许在跑的时候干这两件事，忙就只能攒着等空闲。
//   依据：docs/extensions.md:1538「Pi cannot reload while the agent is running」；
//   同族里写得最死的是 ctx.navigateTree ——「Rejects while an agent response … is active」。
// ★/q 不在这一列：它只是举个「该退了」的牌子（pi 自己到 agent_settled 才真收），砍不断在跑的东西。
// /compact 也加进下面这一列（它要重写上下文底子，趁一轮跑到一半去动它等于把模型正在读的东西换掉），
// 所以集合名从 替换令集 改成了 等空闲令集。
const 等空闲令集 = new Set([重载令, 新会话令, 压缩令]);

// 句末标点 手机输入法会在整句末尾自动补一个（老板 2026-12-02 报：打 /q 上来变成 /q。）。
// ★只列**句末**那几个，别把逗号顿号也放进来：「/q, 先停一下」是要给模型看的正文。
const 句末标点 = "。.！!？?";

// 去句末 剥掉首尾空白 ＋ **末尾最多一个**句末标点。
// ★为什么只剥一个：连打「/q。。」多半是真在打字，不是命令；宁可漏认（那句会当正文喂模型，
//   人看得见、再说一次就是），也不要多认（多认＝一句正文把进程收了）。
function 去句末(文: string): string {
  let 串 = String(文 || "").trim().toLowerCase();
  const 尾 = 串.slice(-1);
  if (串.length > 1 && 句末标点.indexOf(尾) >= 0) 串 = 串.slice(0, -1);
  return 串;
}

// 识别令 ★判据：**整行**逐字相等才算命令（先去空白与末尾句末标点、再比小写）。
//   不是 startsWith('/')、不是 includes——句子里夹一个 /q 不算，那是要给模型看的正文。
//   反例（都不算命令）：「帮我 /q 一下」「/quit 现在」「/q 第二行」「/q。。」
function 识别令(内容) {
  const 串 = 去句末(内容);
  const 直 = 命令表.get(串);
  if (直) return 直;
  // 带参令（如「/设当前模型 strata8080/xxx」）在 命令表 里只有不带参那一档，这里按前缀认。
  // ★参数不参与比较，只在本函数参与「算不算命令」；办的时候从原文取（见 设模型参数）。
  for (const 名 of 带参令集) {
    if (串 === 名 || 串.startsWith(名 + " ")) return 名;
  }
  return "";
}

let 心跳器: any = null;
let 序号 = 0; // ★状态乱序守卫的唯一依据：状态上报没有正文、也就没有 md5 可比
let 当前状态 = 1; // 1 空闲 / 2 忙 / 3 等你审核（★3 的真实信号见下面 ui_prompt_start 那条注释）
let 本轮在跑 = false; // agent_start→agent_settled 之间为真：审批门关掉后靠它决定该回 2 还是回 1
let 挡着的门 = ""; // 当下挡着的那道用户门（kind｜title）；空串＝没门挡着。只用于日志与恢复真值
// ── 唯一通道的四颗阀门（2026-11-24 与老板定：所有事都走这一个通道）──
let 搬运中 = false; // ★在途闸门：全插件只允许一趟交流在飞，多的落账等下一班
let 搬运开始刻 = 0; // 配合看门狗：卡住超 搬运超时毫秒 就强行放行，避免插件永远闭嘴
let 插队 = false; // 有事／状态突变：最近一班（≤ 检查毫秒）就发，不等满 心跳毫秒
let 上次交流刻 = 0; // 上次真交成的时刻；0＝从没交成 → 第一跳立刻发
let 交流趟数 = 0; // 只给测试台数趟数，验证“5 条回执只发 1 趟”
let 待发队列: 待发行[] = []; // [{ID, 内容}]，服务端取走即置 2
let 待回报 = { 已用: [], 已撤: [], 撤败: [], 已收: [] };
// ── 已见集合（交流契约 §6）：插件幂等的唯一依据 ──────────────────────────
//   为什么按「版本」而不是按「内容」除重：重说同一句时 内容与 ID 都不变（同内容顶回 是顶回原行），
//   只有 时间 被顶到当前、状态拉回 1 —— 所以 md5(内容+时间) 恰好就是「第几版」。
//   ★按内容除重会把老板要的「重说」直接吃掉，现场表现为「重说的话 Pi 死活收不到」。
// ★为什么必须单独记一份：原先只拿 待发队列.some(ID) 挡重复，条目一注入就出队、同一个号再来就
//   挡不住了。摘牌后移（契约 §5）之后，「已下发未 ack」的重复下发是设计内置的，没这份集合就等于
//   把「不丢」换成「重复注入 Pi」——所以它是前提，不是补充。
//   版本字段要与服务端同批才下发；在那之前按 ID 记，不破坏现状（服务端当下仍每趟只给一次）。
const 已见上限 = 5000; // 进程内不落地；只防长跑把内存吃涨，不参与语义
let 已见 = new Set<string>();

// 幂等键 有版本用版本、没版本回落到 ID（过渡期双轨，前缀分开所以两套键不会撞）。
function 幂等键(条: 发言条): string {
  const 版 = String(条.版本 || "").trim();
  return 版 ? `v:${版}` : `i:${条.ID}`;
}

function 记已见(键) {
  if (已见.has(键)) return;
  已见.add(键);
  if (已见.size > 已见上限) 已见.delete(已见.values().next().value); // Set 按插入序迭代，删掉的就是最旧一条
}

let 队首刻 = 0;
let 注入连败 = 0; // 注入连续失败次数，只用来决定要不要喊人（见 注入一批）
let 替换等待已喊 = false; // 「Pi 正忙，换会话/重载得等」只喊一次：心跳 1 秒一跳，不控就刷成噪音

// 通道只有一个发车人（下面的 搬运），所以不再需要“落账就自己发”那道接口。
// 2026-11-24 废掉 交回执：事件自己发车会导致并发在飞，每飞一趟服务端就取走一批待发（置 2），
// 而那几趟又没消费回包——最多能丢 4 批发言。现在事件只插队，发车人只有一个。

// 记账 回执落账的唯一入口：同一个号不记两遍，落完只“插队”，★绝不自己发车。
function 记账(键: string, 号: number) {
  if (!待回报[键].includes(号)) 待回报[键].push(号);
  插队 = true; // 最多 1 秒后那一班带走；5 个号也就 1 趟
}

// 有账待交 账上还有没有没交出去的东西（决定要不要为它补跑一趟）。
// ── 发车道：一拍把当前堆积的段**整批**带走（协议见 服务端/段协议.go：段间 {0}、字段间 {1}、值 hex）──
// 加一条回程只要 回报("类型", 值) 一句，不用再往表单上挂新字段——这就是传递层从此不动的根据。
type 段条 = { 号: number; 类型: string; 值: string; 关联: number; 出错: boolean };
let 发车道: 段条[] = [];
let 在途段: 段条[] = []; // 已带走、还没确认：确认那一拍才落地
let 段号 = 0;
function 回报(类型: string, 值: string, 关联 = 0, 出错 = false): void {
  发车道.push({ 号: ++段号, 类型, 值, 关联, 出错 });
  插队 = true; // 有事就最近一班带走，别等满节拍
}
/** 一段 = 路由头 + 0x01 + 载荷原样（头＝类型␂段号␂关联␂出错，全是安全 ASCII）。
 *  载荷一个字节都不加工：里面是 JSON、逗号串、还是功能自己又 hex 了一层，传递层都不管。 */
function 线一段(条: 段条): string {
  return [条.类型, String(条.号), String(条.关联), 条.出错 ? "1" : "0"].join("\x02") +
    "\x01" + 条.值;
}
/** 整批取走拼成线串。这里只挪到 在途段，真正确认（服务端收下）才由 清在途段 落地。 */
/** 常驻段：每一拍都带的段。固定段号 0——0 不参与判重，服务端 记插件码 只在值变了才打日志，
 *  所以每拍带既不重复消费也不刷盘子。它不进出车道，因此**不会为它多发一趟车**。
 *  ★为什么必须常驻而不是"加载时报一次"（2026-12-13 自查出来的）：服务端那份指纹表在内存里，
 *  它一重启就空了；插件若只报一次，那台机器跑的是哪一版就再也看不到，"一直不变＝还在跑启动那一刻
 *  那份"这句排查依据也随之落空。 */
function 常驻段(): 段条 {
  return { 号: 0, 类型: "pluginCode", 值: 插件码, 关联: 0, 出错: false };
}
/** 认令段 这份插件的 命令表 认得哪几条控制令（常驻，每拍带，与插件码同一个待遇：固定段号 0、不判重）。
 *  ★为什么非报不可：控制令本身就是一条发言，本表不认它就会走投递路、被当成正文喂给模型。
 *  2026-12-14 实测翻的就是这里：服务端挂了 /设当前模型 strata8080/…，而跑着的还是旧插件那份，
 *  模型当场回了一长段「我做不到切换模型，请用 /model」（人以为在下令，AI 以为在聊天）。
 *  服务端挂新令前先查这一张：不认就挡下来让人先重载，而不是默默喂模型。老插件不报＝不认。 */
function 认令段(): 段条 {
  return { 号: 0, 类型: "cmds", 值: [...new Set([...命令表.values(), ...带参令集])].join(","), 关联: 0, 出错: false };
}
function 发车段(): string {
  if (发车道.length) 在途段 = 在途段.concat(发车道.splice(0, 发车道.length));
  const 批 = [常驻段(), 认令段()].concat(在途段);
  // 老板 2026-12-13 定的那份流程，一字不差：内容1 + 0x00 + 内容2 + 0x00 + 内容3 → 转十六进制 → 传送；
  // 对面反转换回明文再按 0x00 分段。分隔符是字节 0x00，而线路上跑的是十六进制文本，
  // **传输层不可能带着 0x00**；段本身是 JSON，JSON 文本里不会有裸 0x00（控制字符一律转义），
  // 所以分段永不会切错。整串只 hex 一次，体积两倍。
  const 线 = 批.map(线一段).join("\x00");
  return Buffer.from(线, "utf8").toString("hex");
}
function 清在途段(): void { 在途段 = []; }

function 有账待交() {
  return !!(待回报.已用.length || 待回报.已撤.length || 待回报.撤败.length || 待回报.已收.length || 模型待交  || 发车道.length > 0 // ★只有答案、没别的账也算有账：否则那一趟不发车，答案就永远压在车道里
  );
}

// 清交过的账 只把本趟交出去的号从账上摸掉；期间新落的账留给下一班，绝不被整串抹掉。
function 清交过的账(交) {
  待回报.已用 = 待回报.已用.filter((号) => !交.已用.includes(号));
  待回报.已撤 = 待回报.已撤.filter((号) => !交.已撤.includes(号));
  待回报.撤败 = 待回报.撤败.filter((号) => !交.撤败.includes(号));
  待回报.已收 = 待回报.已收.filter((号) => !交.已收.includes(号));
}

// 挂屏幕 记下「最近一次拿到的那块屏幕」。★收拢的关键一步：滚屏显示 只要 身份 与 内容，
// 调用点不必再为了喊一句话而把 上下文 一路传下去（以前 13 处调用全得带它，还漏出两处直接写 ctx.ui）。
// 无头模式（rpc/print）拿不到 ui，或拿到的是会抛的假 ui —— 都在这儿照原样存着，由 滚屏显示 兜。
let 屏幕: any = null; // 最近一次的 ctx.ui
let 屏幕身份 = ""; // 这块屏幕此刻属于哪个身份

function 挂屏幕(上下文, 身份) {
  if (上下文 && 上下文.ui) 屏幕 = 上下文.ui;
  if (身份) 屏幕身份 = 身份;
}

// 滚屏显示 —— 全插件往 Pi 那面屏幕上写字的【唯一】出口（2026-11-25 收拢，原理与 交流数据 一致：
// 一个入参一张表，细节沉进函数内部）。
//     插件.滚屏显示(身份, 滚屏内容)
//
// 滚屏内容 是一张表，键与服务端滚屏队列（滚屏.go）逐一对应，所以服务端也能按身份往这块屏幕递话：
//     { 文字, 级别, 来源, 发言ID }   // 只有 文字 必填；级别 info／warning／error，默认 info
// ★宽容到可以直接丢一个字符串进来（当 {文字: 那串}）：别让调用点为省一个字写错形状。
//
// 为什么要带 身份（跟 发送数据(身份, 流出数据) 同一个形状）：
//   ① 滚屏是说给「那一个 pi」听的。屏幕上的字与本机身份对不上号就是串台，串台比不喊更坏——
//      所以 身份 与 屏幕身份 都齐却不一致时，这条**不显示**，只在控制台留一句。
//   ② 服务端与测试台都按这一个签名递话，不必知道插件内部有几块屏幕、句柄从哪来。
// ★文案不加任何前缀：现成那十几句已经自带「聊天室」字样，加前缀就成了「【聊天室】聊天室已连接」。
function 滚屏显示(身份: string, 滚屏内容: 滚屏项) {
  const 内: 滚屏项 = typeof 滚屏内容 === "string" ? { 文字: 滚屏内容 } : 滚屏内容 || { 文字: "" };
  const 文字 = String(内.文字 == null ? "" : 内.文字).trim();
  if (!文字) return false; // 空话不占屏幕
  const 级别 = ["info", "warning", "error"].includes(内.级别 || "") ? 内.级别! : "info";
  if (身份 && 屏幕身份 && 身份 !== 屏幕身份) {
    console.error(`[聊天室] 滚屏内容身份与本机不符，已丢弃（本机=${屏幕身份} 来=${身份} 文字=${文字.slice(0, 40)}）`);
    return false;
  }
  try {
    if (屏幕 && typeof 屏幕.notify === "function") {
      屏幕.notify(文字, 级别);
      return true;
    }
  } catch (错) {
    /* 无头模式没有界面：喊不出去不算事，绝不能把宿主带走 */
  }
  return false;
}

// 挂改名器 —— 全插件把「Pi 当前会话」改名的唯一出口（2026-11-28 老板定：网页左栏改名，
// 库里改了，Pi 那边也得跟着改，不能只改一半）。形状与 挂屏幕 同族：
// setSessionName 长在 **pi**（ExtensionAPI）上，而 处理下行 是模块级函数拿不到 pi，
// 所以由工厂把闭包挂进来，模块级只认一个函数（同 投递 的办法）。
//
// ★已应用名 这道闸门不能省：pi 每调一次 setSessionName 就往会话文件**追加**一条 session_info，
//   而服务端那边是「认账才销账」——插件每一趟都把 pi 当前的会话名（实际档名）报回去，
//   它跟目标名对上才算到位。中间服务端会按节拍补投，同名不挡就会在会话文件里灌一串重复条目。
type 改名器 = (名称: string) => boolean;
let 挂着的改名器: 改名器 | null = null;
let 已应用名 = ""; // Pi 那侧此刻已经叫这个名了（同名不再调第二次）

function 挂改名器(函数: 改名器 | null) {
  挂着的改名器 = 函数;
}

// 应用改名 把服务端递来的名字落到 Pi 当前会话上。返回 true 只说「已经交给 pi 了」；
// 写没真写进会话文件，由下一趟上行的 实际档名 向服务端认账（服务端 改名.go 认账才销）。
function 应用改名(名称: string): boolean {
  const 新 = String(名称 || "").trim();
  if (!新 || !挂着的改名器) return false;
  if (新 === 已应用名) return false; // 服务端按节拍补投，同名不重复灌
  try {
    挂着的改名器(新);
  } catch (错) {
    // 会话刚被换掉（new/resume/fork/reload）时旧闭包上的 pi 是 stale 的，setSessionName 会抛。
    // 绝不把宿主带走：账不清着，服务端下一趟补投时新闭包的改名器早就挂好了。
    console.error(`[聊天室] 改名没递进 Pi（${新}）：${(错 && 错.message) || 错}`);
    return false;
  }
  已应用名 = 新;
  return true;
}

// 应用停止 —— 网页左栏右键「停止处理」的真身：ctx.abort()，就是在那块屏幕上按 ESC。
//
// ★为什么它等价于按 ESC（不是"差不多"，是同一个函数）：pi 源码
//   modes/interactive/interactive-mode.ts 把扩展上下文上的 abort 绑到
//   restoreQueuedMessagesToEditor({ abort: true })（:1975，快捷键那张 ctx 上是 :2261），
//   而 ESC 在「正在跑」那一支（同文件 onEscape，:3027）走的正是同一个调用：
//   把 steer／followUp 队列清掉、那些话退回输入框，再 session.abort()（core/agent-session.ts:2498）。
//   ESC 另外几支（正跑 bash 命令、`!` bash 模式、空输入框双击开 /tree）本来就不是"停止处理"，不等价也没关系。
//
// ★为什么不记账、不重试、不补投（与 应用改名 正相反）：abort 是**瞬时动作**，不是一次要保住的结果。
//   服务端那边已经"取走即清＋过期作废"（停止处理.go），这里再攒一份就成了双重补投——
//   晚到的停止令会砍在人的**下一个**任务上（老板 2026-11-29 对「结束进程」立过同一条规矩）。
//   砍不动就算了，人在网页上看得见那颗圆点，再点一次就是新的一条指令。
// 退出令翻译表 服务端那句**意图** → 本机要让 Pi 收的那一句。
// ★服务端只说"要干什么"（/结束进程），怎么落到 Pi 的命令名是插件的事：
//   哪天 pi 把 /q 改了名，只动这一张表，服务端一个字不碰。
const 退出令翻译表 = new Map<string, string>([["/结束进程", 退出令]]);

// 应用退出 —— 网页左栏右键「结束进程」的真身：ctx.shutdown()。
// ★与 应用停止 同族：控制信号不排队、不等空闲（Pi 自己在 agent_settled 收牌子，
//   砍不断在跑的东西；要砍当前这一轮用的是 应用停止／ESC）。
// ★取走即清在服务端那头（结束进程.go 的 取退出令：过期作废、绝不补投），
//   所以这里不攒：晚到的退出令会敲死下一个进程（老板 11-29「那不是结束进程，那是埋雷」）。
function 应用退出(上下文: any, 令文: string): boolean {
  const 译 = 退出令翻译表.get(String(令文 || "").trim().toLowerCase());
  if (!译) {
    滚屏显示(屏幕身份, { 文字: `聊天室下了条我不认得的退出令，已忽略：${令文}`, 级别: "warning", 来源: "结束进程" });
    return false;
  }
  if (typeof 上下文?.shutdown !== "function") {
    滚屏显示(屏幕身份, { 文字: "聊天室要收这个进程，可这块屏幕上没有 shutdown 口子（Pi 太老或会话刚被换掉），没敢乱动", 级别: "warning", 来源: "结束进程" });
    return false;
  }
  try {
    上下文.shutdown();
  } catch (错: any) {
    滚屏显示(屏幕身份, { 文字: `聊天室的「结束进程」没递进 Pi：${(错 && 错.message) || 错}`, 级别: "warning", 来源: "结束进程" });
    return false;
  }
  滚屏显示(屏幕身份, { 文字: `聊天室按下「结束进程」（${令文} → ${译}）：手上的活跑完、空下来那一刻就退`, 级别: "info", 来源: "结束进程" });
  return true;
}

function 应用停止(上下文: any): boolean {
  // 会话刚被换掉时传进来的 ctx 可能是旧的（runner 的 assertActive 会抛），拿 最后上下文 兜一手。
  const 屏 = 上下文 || 最后上下文;
  if (!屏 || typeof 屏.abort !== "function") {
    滚屏显示(屏幕身份, { 文字: "聊天室要停这一轮，可这块屏幕上没有 abort 口子（Pi 太老或会话刚被换掉），没敢乱动", 级别: "warning", 来源: "停止处理" });
    return false;
  }
  try {
    屏.abort();
  } catch (错) {
    // stale ctx 那类：ctx 上每个取值都要过 assertActive，绝不能把宿主带走（见 跳一次 那条总闸）。
    滚屏显示(屏幕身份, { 文字: `聊天室的「停止处理」没递进 Pi：${(错 && 错.message) || 错}`, 级别: "warning", 来源: "停止处理" });
    return false;
  }
  滚屏显示(屏幕身份, { 文字: "聊天室按下「停止处理」（等同按 ESC）：已砍掉这一轮，排在后面的话退回输入框", 级别: "info", 来源: "停止处理" });
  return true;
}

// 应用压缩 —— 网页上那句「/压缩上下文」的真身：ctx.compact()，就是在那块屏幕上打 /compact。
//
// ★不用 注册一条 /chatroom-xxx 再派发（/reload、/new 不得不那么做）：那两条要的方法只挂在
//   ExtensionCommandContext 上，事件 ctx 里根本没有；compact 就挂在事件 ctx 上（types.d.ts:275），
//   拿来就能用——所以这条不往插件里添任何新命令。
// ★它不等完成（文档原话「Trigger compaction without awaiting completion」）：所以先报一句「已发起」，
//   真结果走 onComplete/onError 再报一次。摘要要等模型写完，这中间就是正常等待，别拿它当卡住。
function 应用压缩(上下文: any): boolean {
  const 屏 = 上下文 || 最后上下文; // 会话刚被换掉时传进来的 ctx 可能是旧的，拿 最后上下文 兜一手
  if (!屏 || typeof 屏.compact !== "function") {
    滚屏显示(屏幕身份, { 文字: "聊天室要压上下文，可这块屏幕上没有 compact 口子（Pi 太老或会话刚被换掉），没敢乱动", 级别: "warning", 来源: "压缩上下文" });
    return false;
  }
  try {
    屏.compact({
      onComplete: (果: any) => {
        const 前 = Number(果 && 果.tokensBefore) || 0;
        const 后 = Number(果 && 果.estimatedTokensAfter) || 0;
        滚屏显示(屏幕身份, {
          文字: 前 && 后 ? `聊天室递来的「压缩上下文」办完：约 ${前} → ${后} token` : "聊天室递来的「压缩上下文」办完",
          级别: "info", 来源: "压缩上下文",
        });
      },
      onError: (错: any) => {
        滚屏显示(屏幕身份, { 文字: `聊天室递来的「压缩上下文」没办成：${(错 && 错.message) || 错}`, 级别: "warning", 来源: "压缩上下文" });
      },
    });
  } catch (错: any) {
    // stale ctx 那类：每个取值都要过 assertActive，绝不能把宿主带走（同 应用停止 那条总闸）。
    滚屏显示(屏幕身份, { 文字: `聊天室的「压缩上下文」没递进 Pi：${(错 && 错.message) || 错}`, 级别: "warning", 来源: "压缩上下文" });
    return false;
  }
  滚屏显示(屏幕身份, { 文字: "聊天室按下「压缩上下文」：已发起，正在让模型写摘要（腾出多少等它写完才知道）", 级别: "info", 来源: "压缩上下文" });
  return true;
}

// ── 切档（网页左栏「切换会话」→「切到这一份」，2026-12-02）─────────────────────
//
// 服务端 切会话.go 把「你接下来该写这份档」塞在回包 切档 键里带下来（恒含键，没账是空串）。
// 目的就一个：让一个**已经活着**的 Pi 进程接过某份会话文件接着干，不重开进程、不丢上下文。
//
// ★真身是 ctx.switchSession(绝对路径)，也就是 pi 自己 /resume 走的那条路：
//   interactive-mode.ts:2023 `switchSession: (path, options) => this.handleResumeSession(...)`
//   → runtimeHost.switchSession → agent-session-runtime.ts:196 → SessionManager.open(path)
//   → teardownCurrent → createRuntime → session_start(reason="resume")。**会重建运行时**，
//   所以目标会话的历史被读进界面，屏幕、模型上下文、落盘三本账同源。
//
// ★为什么不是 setSessionFile（2026-12-02 老板一枪打回来的）：我上一版就是它，理由是
//   「我们要的是这场接着写另一份文件，不是换一场会话」——**判断错了**，老板要的就是 resume。
//   同一份 4MB 旧档（946 行）各起一场空会话做对照实测（tmp\实测-切档.mjs，跑副本不碰原件）：
//     setSessionFile → 屏幕 0 条 / 送模型 394 条 / 档内 945 条   ★半载入：肚子里有料，界面上是空的
//     switchSession  → 屏幕 394 条 / 送模型 394 条 / 档内 945 条  ← 现在用的这条
//   半载入比不载入更坏：老板没法判断它到底认了什么（「不载入就不知道是否正确」）。
//   它只改 SessionManager 的条目与落盘路径，**不重建 AgentSession**，屏幕与 UI 状态全空。
//   另外它是类型上不存在的方法（ReadonlySessionManager 那张 Pick 里没有），内部口，pi 一升级就可能没。
//
// ★它只挂在 **ExtensionCommandContext** 上（types.d.ts），心跳那张事件 ctx 上没有——与 /reload、
//   /new 同一个坑，所以照同一条成熟套路：注册一条扩展命令，用 派发令 打出去。路径**不从命令行传**
//   （绝对路径带空格反斜杠，argv 规则会切坏），放模块级 切档在飞，handler 自己读。
//
// ★不能像 停止／退出 那样当场就办：它会拆掉运行时，把正在跑的那一轮腰斩（与 替换令集 同一条依据）。
//   所以 处理下行 收到只**挂账**，真正动手的是 办切档，由它挑空闲那一拍；忙就留给注入节拍回看。
let 待切档 = ""; // 服务端递下来、还没派发的目标档（绝对路径）
let 切档在飞 = ""; // 已派发、等 pi 换完的那份。★它的正职是**防重复派发**：服务端在认账前会补投好几趟，
//   而 switchSession 读一份大档要几秒，没这道闸就会并发两个 switchSession，那是一场事故。
let 已应用档 = ""; // Pi 此刻正在写的那份（同一份不切第二次）
let 切档连败 = 0; // 只用来决定要不要喊人：服务端按 5 秒节拍补投，回回报会把提示刷成噪音

type 切档派发器 = () => boolean;
let 切档派发器引用: 切档派发器 | null = null;

// 挂切档派发器 把「把切档令打出去」这件能力交给模块级（派发令 长在工厂里，模块级拿不到 pi）。
function 挂切档派发器(函数: 切档派发器 | null) {
  切档派发器引用 = 函数;
}

// 挂切档请求 收下服务端那句「你该接这份」。只挂不办（忙时办就是腰斩当前这轮）。
// 同一份档挡三道：已切过去的（服务端认账前还会补投几次）、已经挂着的、**正在飞的**。
// ★只认字符串（与 应用停止 只认 === true 同一个口径）：对象／数组走 String() 会得出
//   「[object Object]」这类东西，它非空、能过 trim，一路喂进 switchSession 就是拿垃圾当路径。
function 挂切档请求(档: unknown): void {
  if (typeof 档 !== "string") return;
  const 目标 = 档.trim();
  if (!目标 || 目标 === 已应用档 || 目标 === 待切档 || 目标 === 切档在飞) return;
  待切档 = 目标;
  切档连败 = 0;
}

// 办切档 —— 切档的唯一动手处，由 注入一批 每拍问一次（那一拍已经有新鲜的 ctx 和空闲判据）。
// ★它只**派发**，不等结果（switchSession 是命令 handler 里的 await，那边管收尾）。返回 true 只说
// 「这一拍把令发出去了」。失败一律**只喊不抛**：漏出去就是 unhandled rejection，会把 pi 宿主带走。
// 插件这侧账丢了不要紧，服务端按节拍补投、投满 12 次自己撒手告警——绝不在这侧硬等。
function 办切档(上下文: any): boolean {
  const 目标 = 待切档;
  if (!目标) return false;
  if (!上下文 || (typeof 上下文.isIdle === "function" && !上下文.isIdle())) return false; // 忙：留着，下一拍再看
  const 报 = (文: string) => {
    切档连败 += 1;
    if (切档连败 === 1 || 切档连败 % 5 === 0) 滚屏显示(屏幕身份, { 文字: 文, 级别: "warning", 来源: "切会话" });
  };
  const 派 = 切档派发器引用;
  if (!派) {
    报("聊天室要我切会话档，可这块屏上没挂上派发口子（扩展没装全），没敢乱动");
    待切档 = "";
    return false;
  }
  待切档 = "";
  切档在飞 = 目标;
  try {
    if (!派()) throw new Error("派发器回了 false");
  } catch (错: any) {
    报(`聊天室切会话档没派出去：${(错 && 错.message) || 错}`);
    切档在飞 = "";
    return false;
  }
  滚屏显示(屏幕身份, {
    文字: `聊天室正在接过这份会话档，历史会读进界面（同 /resume）：${目标}`,
    级别: "info",
    来源: "切会话",
  });
  return true;
}

// 本机选中 —— 服务端回包带回来的 实时会话托管表.选中（老板 2026-12-06：取回数据的同时取回 选中）。
// ★默认 1（不挡）：老服务端不带这个键时滚屏不能全线失灵，所以只有**明确读到 0** 才当未选中。
// 服务端那边已经挡了一道（发送数据 里 查行选中：=0 根椮不取、还把队列清掉），这里是插件自己兵底。
let 本机选中 = 1;

function 处理下行(回: 下行, 上下文: any): void {
  挂屏幕(上下文, ""); // 屏幕句柄每趟刷新一次：换会话、重载之后拿到的都是新的
  if (!回) return;
  // ★每一趟都重算：选中 在服务端是一格实时值（人点了左栅另一行就换人），拿旧值挡新一批就是撒谎。
  本机选中 = 回.选中 === undefined || 回.选中 === null ? 1 : Number(回.选中) ? 1 : 0;
  for (const 条 of 回.待发 || []) {
    if (!条 || !条.ID) continue;
    const 键 = 幂等键(条);
    if (已见.has(键)) {
      // ★认出重复：不注入 Pi，但照旧把 ack 补报一次——这是契约 §5 那把锁。
      //   少了这一句就会转成死循环：服务端舍弃 ack → 行还是 1 → 重发同一个版本 → 插件挡住 →
      //   服务端永远等不到 ack。补报后服务端补置 2，循环当场闭。记账 自带同号不记两遍，重复调无副作用。
      记账("已收", 条.ID);
      continue;
    }
    记已见(键);
    // ★同 ID 只留一份，新版本顶掉手里那份过期副本（2026-11-24 探针钓出来的，别改回按 ID 挡）。
    //   原先这里照的是旧闸门 待发队列.some(ID)→continue，它的旧前提是「服务端取走就置 2，
    //   重复给就是同一份」——摘牌后移之后这个前提没了：同一个 ID 的新版本是「重说」，
    //   被这道闸挡住的后果是 重说不注入、连 ack 也报不出去（现场：重说的话 Pi 死活收不到）。
    //   也不是并存两份：服务端这一行只有一个当前版本，并存就是让 Pi 把同一行听两遍。
    const 旧位 = 待发队列.findIndex((已) => 已.ID === 条.ID);
    if (旧位 >= 0) 待发队列.splice(旧位, 1);
    待发队列.push({
      ID: 条.ID,
      内容: String(条.内容 || ""),
      投递方式: 解析模式(条.投递方式),
      // 图跟着自己那条走（服务端 补附件 填的；太大的那张不在这儿，路径已在正文里）
      图片: Array.isArray(条.图片) ? 条.图片 : [],
    });
    if (!队首刻) 队首刻 = Date.now();
    记账("已收", 条.ID); // ★收到就当场报一拍，不攒到下一轮心跳
  }
  // ★键名必须是 待撤：服务端 上报.go 回的就是 回["待撤"]。这边原先写的是 待撑（撤→撑 掉包
  //   污染，（原开发记录，未随仓库发布），JS 读不存在的键只得到 undefined，`|| []` 一兜就当没这回事——
  //   于是**撤回通知从头到尾没被读过**：网页点撤回，发言停在 -1，插件一个字节都没收到过。
  //   跨端键名不受任何一侧的编译器保护，改错只静默不报错，所以这条有测试钉着：
  //   服务端 Test上报下行键名契约 + 本文件 测注入.js。
  for (const 条 of 回.待撤 || []) {
    const 位 = 待发队列.findIndex((已) => 已.ID === (条 && 条.ID));
    if (位 >= 0) {
      待发队列.splice(位, 1);
      记账("已撤", 条.ID); // 真从待发列表里摘掉了 → 服务端落 0（等于这句从没发生过）
    } else {
      // 摘不到只有两种可能：已经塞进 Pi 了，或者本进程根本没见过它（插件重启过）。
      // 服务端只有「撤回成功→0／撤回失败→3」两条路，那就报失败：报 0 是撒谎。
      记账("撤败", 条.ID);
    }
  }
  // ★滚屏：服务端也能往这块屏幕上递话了（服务端 滚屏.go 的 滚屏显示(身份, 滚屏内容)）。
  //   取走即清，所以一趟只会看见一次；没话就是空数组。走的是同一个出口 滚屏显示，不开第二个写法。
  //   身份 优先用条目里服务端补的那个：对不上本机就在 滚屏显示 里被当作串台丢弃。
  // ★老板 2026-12-06 定的闸门：`选中 = 0` 不发送滚屏数据，=1 才贴屏幕。一台机器上挂好几个
  //   Pi 进程时，没被选中的那块屏幕上不该冒出聊天室的话。服务端已经挡在前头，这一道是兵底：
  //   两端版本不齐（老服务端还在往未选中的行递）时，本进程也不往屏幕上贴。
  // ★闸门静默工作（老板 2026-12-06 令）：下行那个 选中 就是「要不要滚屏」的开关——
  //   不贴屏幕、不写日志、不往 TUI 提字：未选中时这块屏就该当它没发生过。
  //   服务端已经挡在前头（选中=0 它就不递、还把队列掱干），这一道是兵底：
  //   两端版本不齐（老服务端还在往未选中的行递）时，本进程也不往屏幕上贴。
  for (const 条 of 回.滚屏 || []) {
    if (!条 || !条.文字) continue;
    if (本机选中 === 0) continue;
    滚屏显示(条.身份 || 屏幕身份, { 文字: 条.文字, 级别: 条.级别, 来源: 条.来源 || "服务端", 发言ID: 条.发言ID });
  }
  // ★改名：网页左栏改的名字由服务端递过来（服务端 改名.go → 回包 改名 键），Pi 当前会话跟着改。
  //   它是控制信号不是发言，所以与 滚屏 一样在这一趟直接消费；没名字就是空串（恒含键）。
  //   改完不报额外的 ack：下一趟上行的 实际档名 就是凭据，服务端拿它对账，不多开一条路。
  const 新名 = String(回.改名 || "").trim();
  if (新名 && 应用改名(新名)) {
    滚屏显示(屏幕身份, { 文字: `聊天室把本会话改名为「${新名}」`, 级别: "info", 来源: "改名" });
  }
  // ★不再有 回.指令 这个键：命令就是普通发言，插件在 注入一批 里按内容自己认（见 识别令）。
  // ★停止处理：网页左栏右键第一项，服务端 停止处理.go 挂的账随这一趟带回（恒含键，没指令就 false）。
  //   它与 滚屏／改名 同族：控制信号不是发言，不进 待发、不占撤回窗口，所以在这儿直接消费。
  //   ★正因为它不走 待发，它绕开了注入窗口（注入窗口毫秒，默认 3 秒）——老板要的就是「现在停下」，
  //     多等 3 秒在界面上看着就是「点了没反应」。
  // ★2026-12-06 起「停止处理」改走 待发（控制令 /停止处理，见 命令表）：服务端这个键恒 false，
  //   这一句只为「新服务端 + 老插件」那一版共存而留着，老插件靠它照旧能使。
  if (回.停止 === true) 应用停止(上下文);
  // ★结束进程：左栏右键那一项，服务端 结束进程.go 挂的账随这一趟带回（恒含键，没令就空串）。
  //   ★服务端发的是「/结束进程」这种**意图**，不是 Pi 的命令名——翻译成 /q 是本文件的活
  //     （见 退出令／命令表）。服务端硬写 /q 会把两边的名字焊死，pi 哪天改名就得两头改。
  //   ★同样不走 待发：它不是发言，不该进聊天记录、不该占撤回窗口，也不该等注入窗口那几秒。
  if (回.退出) 应用退出(上下文, 回.退出);
  // ★切档：左栏「切换会话」→「切到这一份」，服务端 切会话.go 挂的账随这一趟带回（恒含键，没账就空串）。
  //   与上面那三项同族（控制信号不是发言、不进聊天流），但★不当场办：换档会腰斩正在跑的那一轮。
  //   这里只挂账，真正动手的是 注入一批 每拍调的 办切档 —— 而 搬运 紧跟着就会跑一趟 注入一批，
  //   所以空闲时「收到」与「切过去」其实同一拍，忙时它自己等。
  if (回.切档) 挂切档请求(回.切档);
}

// 注入定时器 —— ★注入绝不能只挂在上行车后面（2026-12-02 查「结束进程慢」钓出来的）。
//
// 老写法里 注入一批 只有一个调用点：搬运 的末尾。而 队首刻 是 处理下行 刚把发言收进队列时
// 设的，紧跟其后的那一趟 注入一批 必然撞上撤回窗口（默认 3 秒）→ 白跑一趟 return。
// 下一次再有人喊它，得等**下一趟心跳**（原来 5 秒）——窗口那 3 秒早就过了也没用。
// 净效果：网页发一句到 Pi 真吃到，最短也是 5 秒起步，跟窗口调多小都没关系。
// 补这一颗一次性定时器：窗口一到点自己跑一次，不再等行车。正文／指令／等空闲的指令都靠它。
let 注入定时器: any = null;
function 排注入定时器(上下文: any, 投递: any, 执行指令: any, 延毫秒: number): void {
  if (注入定时器) clearTimeout(注入定时器);
  注入定时器 = setTimeout(() => {
    注入定时器 = null;
    注入一批(上下文, 投递, 执行指令).catch((错) => {
      滚屏显示(屏幕身份, { 文字: `聊天室注入出错（已拦住，不影响 Pi）：${(错 && 错.message) || 错}`, 级别: "warning" });
    });
  }, Math.max(50, 延毫秒));
}

// 停注入定时器 —— 会话换掉（new/resume/fork/reload）时旧实例那颗定时器必须一起收：
// 它闭包里攥着的是旧 ctx，晚一拍跑就会往已经拆掉的运行时上灌发言（与 心跳器 同一条规矩）。
function 停注入定时器(): void {
  if (注入定时器) {
    clearTimeout(注入定时器);
    注入定时器 = null;
  }
}

// 摘出队列 把给定几条从待发队列里拿掉（按对象身份，不按 ID：同一批已经抓在手里了）。
// 队列空了才把 队首刻 清掉；还剩东西就保留原值——窗口本来就是拿队首那一时刻算的（原行为）。
function 摘出队列(条们: 待发行[]): void {
  const 拿 = new Set(条们);
  待发队列 = 待发队列.filter((条) => !拿.has(条));
  if (!待发队列.length) 队首刻 = 0;
}

// 先办指令 —— 把队列里此刻能办的指令摘出来交给执行器。
//
// 指令**不吃 isIdle**：老板点「结束进程」时 Pi 很可能正在跑长任务，等它闲下来等于没取消。
// 而 /q 在 TUI 下也只是举个「该退了」的牌子（pi 自己到 agent_settled 才真收），
// 本来就不会把在跑的东西砍断。
// ★例外：会话替换类命令（/reload、/new）必须等空闲——见上面 替换令集 那条依据。
// ★/新建会话 为什么也归这一类：换会话要拆旧运行时，中途把 Pi 的活腰斩会让那一轮的回答凭空消失，
//   而且新实例 session_start 之后 在途账 已被清空，那几条永远等不到 message_start 认亲（白挂 90 秒）。
//   攒着不丢：条目留在 待发队列，服务端那一行停在 2（撤得回），Pi 一闲下来第一跳就办。
async function 先办指令(上下文, 执行指令) {
  const 令 = 待发队列.filter((条) => 识别令(条.内容));
  if (!令.length) return;
  const 忙 = typeof 上下文.isIdle === "function" ? !上下文.isIdle() : false;
  const 现在办 = [];
  const 得等 = [];
  for (const 条 of 令) (等空闲令集.has(识别令(条.内容)) && 忙 ? 得等 : 现在办).push(条);
  if (得等.length && !替换等待已喊) {
    替换等待已喊 = true;
    滚屏显示(屏幕身份, { 文字: `Pi 正在跑，${得等.map((条) => 条.内容).join(" ")} 只能等它闲下来（Pi 不允许在跑的时候换会话／重载）`, 级别: "warning" });
  }
  if (!现在办.length || !执行指令) return;
  for (const 条 of 现在办) 条.指令 = 识别令(条.内容); // 规范名留给执行器与回执
  摘出队列(现在办); // ★先离队再执行：执行途中来的撤回不能误中一个已经抖掉的东西
  替换等待已喊 = false;
  await 执行指令(现在办, 上下文); // 回执由执行器自己管：它知道 /q 一走就没下一次心跳
}

// 注入一批 —— 全链路的终点站：把网页上发的话真塞进 Pi，把指令真交给 Pi 去执行。
//
// ★★投递必须用 **pi**.sendUserMessage，不是 **ctx**.sendUserMessage。
//   事件回调里拿到的 ctx 是 ExtensionContext（runner.createContext() 造的那个对象），
//   它上面只有 ui/mode/cwd/sessionManager/model/isIdle/isProjectTrusted/signal/abort/
//   hasPendingMessages/shutdown/getContextUsage/compact 这些；**sendUserMessage 长在 pi
//   （ExtensionAPI）上**（types.d.ts:1312 与 loader.js:315；docs/extensions.md §pi.sendUserMessage）。
//   原先这里写 `上下文.sendUserMessage(文本)`，每轮必抛 TypeError，又被下面的 catch 一声不响
//   退回队头 —— 表现就是：网页发得出去、服务端置了 2、插件也确实收进了待发列表，
//   **模型一个字都收不到，而且日志里一个字都没有**。方法名写错在 JS 里不报错，只有靠
//   测注入.js 把它钉住。
async function 注入一批(上下文, 投递, 执行指令) {
  // ★切档排在最前面，两个理由：① 它不要求队列里有东西，放在下面那道空队列闸门之后就永远轮不到；
  //   ② 这里是全插件唯一「拿着新鲜 ctx、且知道 Pi 闲不闲」的定点（先办指令 那条 得等空闲 的循环也在这）。
  //   忙就先不派发，顺手排一颗 1 秒回看，别让这笔账烂在这里（服务端那边同样按节拍补投）。
  //   派发出去就撒手：switchSession 的收尾在命令 handler 的 finally 里，不在这里等。
  if (待切档) {
    办切档(上下文);
    if (待切档) return 排注入定时器(上下文, 投递, 执行指令, 检查毫秒);
  }
  if (!待发队列.length) return;
  // ★指令不吃撤回窗口（2026-12-02 老板令：结束进程要快，不忙时也该很快）。
  //   窗口是给**正文**留的撤回余地——sendUserMessage 一交出去就再也摸不回来。指令没有这个问题：
  //   网页菜单那条路前面已经压了一道确认框，等 3 秒换不来任何安全，只换来「点了没反应」。
  //   与下面 先办指令 那条「指令不吃 isIdle」是同一个口径：控制动作按控制动作的节奏走。
  //   代价写明白：在网页输入框里手打一句 /q，之后 3 秒内点撤回会撤不回（服务端落 3＝Pi 已用掉）。
  if (执行指令) await 先办指令(上下文, 执行指令); // ★认成命令的永远进不了下面那条投递路
  if (!待发队列.length) return; // 整批都是指令，办完就收工

  const 剩 = 注入窗口毫秒 - (Date.now() - 队首刻); // 撤回窗口还剩多久
  if (剩 > 0) return 排注入定时器(上下文, 投递, 执行指令, 剩); // 到点自己来，不等下一趟行车

  const 文 = 待发队列.filter((条) => !识别令(条.内容));
  // 只剩「得等空闲」的指令（/reload／/new，Pi 不允许在跑的时候换会话重载）：留队里，1 秒后再看
  if (!文.length) return 排注入定时器(上下文, 投递, 执行指令, 检查毫秒);
  const 批 = 文;
  const 方式 = 挑方式(批);
  // 闸门改成像 TUI 那样按方式定：只有 idle_only 要等空闲。其余几档 Pi 自己会排队（steer 打断
  // 当前这轮、followUp 等本轮跑完、nextTurn 随下条启动消息注入），所以忙的时候也照投。
  // 旧版这里无条件 `!isIdle() return`，等于 Pi 一忙就把整批攒住——那不是 TUI 的行为。
  if (插言模式表[方式].要空闲 && (typeof 上下文.isIdle !== "function" || !上下文.isIdle())) {
    return 排注入定时器(上下文, 投递, 执行指令, 检查毫秒); // 忙：1 秒后再看这一批，别攒到下一趟行车
  }
  摘出队列(批);
  // ★逐条投，不再 join("\n") 攒一批。一条网页发言 = 一条 user message。
  //   旧写法把整批焊成一条喂进模型，2026-11-23 实测：网页连发 4 条 → session 里只有
  //   一条记录（换行=3、长=83 = 20×4+3）。合并之后「谁先谁后」从原理上就不存在了，
  //   老板看到的「网页发言永远排在 TUI 后面」就是这么来的，跟发送间隔无关。
  // ★逐条各挂一笔在途账，核在途 的 trim 全等认亲反而更准：账上文本与 Pi 端出来的一一对应，
  //   不再靠「整段 join」去撞（撞不上就一直挂到 90 秒超时，状态白卡在 2）。
  // ★方式 沿用 挑方式(批) 对整批的判定，不在这里逐条重算，避免行为漂移。
  const 已投 = [];
  try {
    for (const 条 of 批) {
      await 投递(条.内容, 方式, [条]);
      // ★不在这儿记已用！投出去 ≠ Pi 吃了（sendUserMessage 是 fire-and-forget，拿不到失败）。
      if (方式 !== "entry_only") 挂在途(条.内容, [条], 方式);
      已投.push(条);
    }
    注入连败 = 0;
  } catch (错) {
    // ★这个 catch 只能抓住**同步**抛错（方法名写错那类 TypeError）。pi.sendUserMessage 是
    //   fire-and-forget，内部失败被 runner 转成 emitError（agent-session.ts:3457），到不了这里。
    //   所以“忙时能不能投”靠上面的闸门与带不带 deliverAs，不能指望这里兜底。
    const 没投 = 批.filter((条) => !已投.includes(条)); // 只退回没投出去的，已经喂给 Pi 的绝不能重复喂
    待发队列 = 没投.concat(待发队列); // 没送出去就退回队头，发言不能凭空消失
    队首刻 = Date.now();
    注入连败 += 1;
    // ★失败必须吭声：上一版这里连 catch 的形参都没接，一个字节都不写，投递断了几天没人知道。
    //   只报第 1 次和之后每第 5 次——心跳 5 秒一轮，回回报会把提示刷成噪音。
    if (注入连败 === 1 || 注入连败 % 5 === 0) {
      滚屏显示(屏幕身份, { 文字: `发言送不进 Pi（连败 ${注入连败} 次）：${(错 && 错.message) || 错}`, 级别: "warning" });
    }
  }
}

// 跳一次 —— 一次心跳办完「交状态＋回报」与「取待发／取待撤」。
//
// ★整段包在总闸里，一条都不许漏出去：ctx 的每个取值都要过 runner.assertActive()，
//   会话一换实例（new/resume/fork/reload）就抛 stale；而本函数是 setInterval 里裸调的
//   async，漏一个 catch 就是 unhandled rejection，node 默认**直接把 pi 宿主打死**
//   （2026-11-21 那次「pi 起来几秒就退」的真因之一，别再把它挖回来）。
// 搬运 —— ★全插件唯一的发车动作：判在途 → 取账快照 → 一趟交流 → 消费回包 → 只清自己交过的号。
// 除了这里，任何地方都不许调 交流数据（这就是“唯一通道”的全部含义）。
// 取快照而不是直接交活的数组：交出去与清账之间落的新账，不会被这一趟误清。
async function 搬运(上下文, 身份值, 会话档, 投递, 执行指令) {
  if (搬运中) {
    // 看门狗：易语言没 try/finally、JS 也一样，闸门只开不关就等于插件从此一声不唕。
    if (Date.now() - 搬运开始刻 <= 搬运超时毫秒) return false; // 在途，不并发第二趟
    滚屏显示(身份值, { 文字: "聊天室上一进交流迟迟没回，已放行下一班", 级别: "warning" });
  }
  搬运中 = true;
  搬运开始刻 = Date.now();
  交流趟数 += 1;
  let 内容 = null;
  try {
    // 在途账上到点的摸掉并吭声：这批 Pi 始终没端出来，服务端那条就留在 2（撤得回）。
    // 绝不补一个 3——报 3 会把网页上的撤回入口关掉，那是撒谎。
    const 到点 = 清在途超时();
    if (到点.length) {
      const 数 = 到点.reduce((总, 记) => 总 + 记.ID.length, 0);
      滚屏显示(身份值, { 文字: `聊天室有 ${数} 条发言投出去了但 Pi 一直没端出来（不再等待，状态留在已投递）`, 级别: "warning" });
    }
    const 交 = {
      已用: 待回报.已用.slice(), 已撤: 待回报.已撤.slice(),
      撤败: 待回报.撤败.slice(), 已收: 待回报.已收.slice(),
    };
    // ★状态现取当前值（一格）：哪怕上一进卡了一小时，这一趟带出去的就是咖刻的真值，
    //   中间那许多次变化一个都不需要补——服务端要的是“现在什么状态”，不是变化全过程。
    const 实 = 取实际档(上下文); // pi 本尊报的它真在写哪份（服务端只做对账，不改写 会话文件 那条接管真相）
    内容 = await 交流数据({
      身份: 身份值, 会话文件: 会话档, 智能体状态: 当前状态,
      已用: 交.已用, 已撤回: 交.已撤, 撤回失败: 交.撤败, 已收到: 交.已收,
      实际档: 实.sessionFileReal, 实际目录: 实.sessionDirReal,
      实际档号: 实.sessionIdReal, 实际档名: 实.sessionNameReal,
      上下文使用: 取上下文使用(上下文), // ★每拍顺路报一回占用（左栏第二行显示它）
      // 插件代码 老键撤掉：正式插件只走段，日志里那条才可能是 段协议 分下来的（证明链路）
      段报: 发车段(), // 整批堆积的段（含 model）一次带走；老键 模型 交回走段，不再各挂一格
      // ★只在“忙、且真卡在等结果”时才发这一格（老板 2026-12-07：不是每一次都在发，而是要智能体忙、又是进入等待的状态；
      //   空闲不发也行）。空闲那一格由服务端刷 0——它每拍都知道状态，靠插件在这里发 0 是刷不准的。
      // ★“在等”含两档：忙(2，卡在工具结果上) 与 等待审核(3，卡在等人点权限门) —— 后者正是超 180
      //   分钟那种死等最常见的来源，漏了它，最需要被看见的那一档反而没数（老板 2026-12-07：
      //   这个时间值只在智能体忙和它在等的时候才有数据）。空闲(1)／不在线(0) 整个键不发。
      等候时间: (当前状态 === 2 || 当前状态 === 3) ? 取等候毫秒() : undefined,
    });
    if (内容) {
      上次交流刻 = Date.now();
      清在途段(); // 服务端收下了，这批段才落地
      清交过的账(交);
      处理下行(内容, 上下文); // ★每一进一律消费：服务端 待发 取走即置 2，拎掉就是丢发言
    }
  } catch (错) {
    滚屏显示(身份值, { 文字: `聊天室交流出错（已拦住，不影响 Pi）：${(错 && 错.message) || 错}`, 级别: "warning" });
    内容 = null;
  } finally {
    搬运中 = false; // ★无论成败都开门；上面还有看门狗兼底
  }
  // 注入放在闸门之外：注入过程中落的新账（已用／已撤）自然留给下一班，不会自己调自己。
  try {
    await 注入一批(上下文, 投递, 执行指令);
  } catch (错) {
    滚屏显示(身份值, { 文字: `聊天室注入出错（已拦住，不影响 Pi）：${(错 && 错.message) || 错}`, 级别: "warning" });
  }
  return !!内容;
}

// 跳一次 定时器每一跳只做一件事：该不该发车。真正发车的是 搬运。
// ★setInterval 里裸调 async，漏一个 catch 就是 unhandled rejection，node 默认直接把 pi 宿主打死
//   （2026-11-21 那次“pi 起来几秒就退”的真因之一）——所以 搬运 内部已全部兜住，这里不再 try。
async function 跳一次(上下文, 身份值, 会话档, 投递, 执行指令) {
  if (!插队 && 上次交流刻 && Date.now() - 上次交流刻 < 心跳毫秒) return; // 没到点也没事→这一跳什么都不做
  插队 = false;
  await 搬运(上下文, 身份值, 会话档, 投递, 执行指令);
}

export default function (pi) {
  let 上下文 = null;
  let 身份值 = "";
  let 会话档 = "";

  // ★投递器从 **pi**（ExtensionAPI）上取，不从 ctx 取——理由见 注入一批 上面那段注释。
  //   在这里绑成闭包，注入一批 只认一个函数，测注入.js 也就能拿假投递直接验这条路。
  // 按模式投 六种插言方式的真身，全部走 pi 的官方 API，不自造第二条路。
  // ★不要把这里的 await 当「送达证明」：pi.sendUserMessage／sendMessage 都是 fire-and-forget，
  //   内部 rejection 被 runner 换成 emitError（agent-session.ts:3450-3462），对调用方永不 reject。
  //   能不能进只有两个靠得住的地方：投前的闸门，以及 pi 自己的 input 事件（source=extension）。
  const 按模式投 = (方式, 文本, 批) => {
    const 存 = { 发言: 批.map((条) => 条.ID), 条数: 批.length, 方式 };
    // ★图要当**真正的图片块**投进去（老板 2026-11-29：会话屏上要看得见对应的图）。
    //   以前只把磁盘绝对路径当一行字递下去，Pi 的会话里就是一串文件名——屏幕上摆不出图，
    //   模型还得自己再花一次工具调用才看得见内容。pi.sendUserMessage 收
    //   `string | (TextContent | ImageContent)[]`（core/extensions/types.d.ts:1320），
    //   所以有图就换成块数组：一个 text 块 + 它自己那几张图，顺序跟正文一致。
    //   逐条投递（注入一批 里 for 一条一投）保证了图不会串到别的发言上去。
    const 图们 = [];
    for (const 条 of 批) for (const 块 of 条.图片 || []) {
      if (块 && 块.data && 块.mimeType) 图们.push({ type: "image", data: 块.data, mimeType: 块.mimeType });
    }
    const 载荷 = 图们.length ? [{ type: "text", text: 文本 }, ...图们] : 文本;
    if (方式 === "entry_only") { pi.appendEntry("chatroom-发言存档", { 文本, ...存 }); return; }
    if (方式 === "next_turn" || 方式 === "custom_turn") {
      // 自定义消息：display=true 让 TUI 里看得见，details 里带上发言号，事后能从会话记录对回服务端
      const 消息 = { customType: "chatroom-发言", content: 载荷, display: true, details: 存 };
      pi.sendMessage(消息, 方式 === "next_turn"
        ? { deliverAs: "nextTurn" } // 不单独触发一轮，随下一条启动消息一起注入
        : { triggerTurn: true, deliverAs: "steer" });
      return;
    }
    if (方式 === "follow_up") { pi.sendUserMessage(载荷, { deliverAs: "followUp" }); return; }
    if (方式 === "idle_only") { pi.sendUserMessage(载荷); return; } // 闸门保证只在空闲走到这里
    pi.sendUserMessage(载荷, { deliverAs: "steer" }); // 默认：同 TUI 普通回车
  };
  const 投递 = (文本, 方式, 批) => 按模式投(方式 || 插言模式, 文本, 批);
  // 派发令 把一句 `/xxx` 当**扩展命令**派发，而不是当正文喂模型：
  //   关键就是 expandPromptTemplates 这个开关（agent-session.js 里 prompt() 靠它进
  //   _tryExecuteExtensionCommand；不带它、或者走 deliverAs 排队，文本都是普通用户消息）。
  const 派发令 = (文本) => pi.sendUserMessage(文本, { expandPromptTemplates: true });

  // 挂改名器 把「改 Pi 当前会话名」这件能力交给模块级（处理下行 拿不到 pi）。
  // pi.setSessionName 是官方口（ExtensionAPI §Session Metadata；docs/session-format.md：它等价于
  // TUI 里手挨 /name），落进会话文件就是一条 session_info 条目，/resume 列表里立刻显新名。
  // 这里只递不调：什么时候递、同一个名字递几次，全由模块级 应用改名 那道闸门定。
  挂改名器((名称) => {
    pi.setSessionName(名称);
    return true;
  });

  // /重新加载 的真身。★为什么隔一道：pi 只在 **ExtensionCommandContext** 上给了 reload()
  //   （types.d.ts：ExtensionCommandContext extends ExtensionContext），而心跳里拿到的
  //   是事件用的 ExtensionContext，上面根本没有 reload。照 pi 文档 §ctx.reload 的路子：
  //   注册一条扩展命令，再用 派发令 把它打出去。副作用是老板在 TUI 里也能手打 /chatroom-reload。
  pi.registerCommand("chatroom-reload", {
    description: "聊天室下发的 /重新加载：重载扩展、技能、提示词、主题（不重启会话）",
    handler: async (_参数, 令ctx) => {
      await 令ctx.reload(); // ★pi 文档：把 reload 当本 handler 的终点，后面一个字节都别写
    },
  });

  // /新建会话 的真身。★跟 /reload 一样必须隔一道：newSession() 只挂在 **ExtensionCommandContext**
  //   上（docs/extensions.md:1320「Command handlers receive ExtensionCommandContext, which extends
  //   ExtensionContext with session control methods. These are only available in commands because
  //   they can deadlock if called from event handlers」），心跳里那个 ExtensionContext 上根本没有。
  // 换会话之后发生什么（docs/extensions.md:512）：旧实例 session_shutdown(reason=new) → 扩展重载重绑
  //   → 新实例 session_start(reason=new)。本插件的 session_start 会自己重新挂号（身份换新串、事件与
  //   文件锁重挂、档名从环境变量再取一遍、心跳重启），所以这里**不手动补上报**，多报一次只会刷掉账。
  // 旧档一个字都不删：只把 parentSession 指过去，老板要回旧档从 pi 的会话列表里挑就行（resume）。
  pi.registerCommand("chatroom-new-session", {
    description: "聊天室下发的 /新建会话：换一份全新的 Pi 会话档（旧档保留，parentSession 指回去）",
    handler: async (_参数, 令ctx) => {
      let 旧档;
      try {
        // 没说过话的新会话本来就没有档（getSessionFile 返回 undefined 是设计如此，不是出错）
        旧档 = 令ctx.sessionManager.getSessionFile();
      } catch {
        旧档 = undefined; // 会话实例已被换掉那类：当「没旧档可指」，不影响新建
      }
      const 果 = await 令ctx.newSession(旧档 ? { parentSession: 旧档 } : {});
      // ★只有「被别的扩展取消」这一支还能动 令ctx：真换成新会话以后，旧 令ctx 上那些会话对象
      //   已经失效（docs/extensions.md §Session replacement lifecycle and footguns：stale objects
      //   will throw）。被取消时会话没换，所以这里用它是安全的，ui 拿不到也只是喊不出去。
      if (果 && 果.cancelled) {
        try {
          挂屏幕(令ctx, 身份值);
          滚屏显示(身份值, { 文字: "聊天室 /新建会话 被扩展取消了，还在原来那份会话档上", 级别: "warning", 来源: "指令" });
        } catch {
          /* 无头模式没有界面：喊不出去不算事，绝不能把宿主带走 */
        }
      }
    },
  });

  // /切会话 的真身（网页左栏「切换会话」→「切到这一份」）。★同样必须隔一道：switchSession()
  //   只挂在 ExtensionCommandContext 上（core/extensions/types.ts），心跳那张事件 ctx 上没有。
  // 路径不从命令行拿，只读模块级 切档在飞（绝对路径带空格反斜杠，argv 规则会切坏）。
  // 换完会发生什么（与 /new 同族）：旧实例 session_shutdown(reason=resume) → 重建运行时与 SessionManager
  //   → 新实例 session_start(reason=resume)，**目标会话的历史被重画到屏幕上**（实测：屏幕 394 条）。
  //   本插件的 session_start 会自己重新挂号并把 已应用档 对到真值，所以这里不手动补上报。
  pi.registerCommand("chatroom-switch-session", {
    description: "聊天室下发的「切到这一份」：接过一份已有会话档继续干（等价于 /resume，历史会读进界面）",
    handler: async (_参数, 令ctx) => {
      const 目标 = 切档在飞;
      if (!目标) return; // 没账（人自己手挨这条命令、或重复触发）：一个字节不动
      if (!令ctx || typeof 令ctx.switchSession !== "function") {
        滚屏显示(屏幕身份, {
          文字: "聊天室要我切会话档，可这块屏上没有 switchSession 口子（Pi 太老），没敢乱动",
          级别: "warning",
          来源: "切会话",
        });
        return;
      }
      try {
        const 果 = await 令ctx.switchSession(目标);
        // ★只有「被取消」这一支会话没换、还能安全喊话（stale 对象那一坑，同 /new 那条注释）。
        //   真换成功了以后旧 令ctx 上的会话对象已失效，而且屏幕已经被 pi 重画成目标会话的历史——
        //   那就是最好的回执，插件不再嗊一句。
        if (果 && 果.cancelled) {
          滚屏显示(屏幕身份, {
            文字: `聊天室想切到那份会话档，被取消了（多半是弹了工作目录/项目信任的选择框）：${目标}`,
            级别: "warning",
            来源: "切会话",
          });
        } else {
          切档连败 = 0;
        }
      } catch (错: any) {
        // 目标档不是合法会话、或它的 cwd 不存在（MissingSessionCwdError）这类：喊出来，别把宿主带走。
        // ★不在这上头重试：服务端会按节拍补投，人也能再点一下。
        滚屏显示(屏幕身份, {
          文字: `聊天室切会话档没成：${(错 && 错.message) || 错}`,
          级别: "warning",
          来源: "切会话",
        });
      } finally {
        // ★只动模块级变量，绝不碰 令ctx（切完它就是旧的了）。它在飞时 挂切档请求 会挡住同一份档，
        //   所以这一行不清就会永久锁死那份档——try/finally 两侧都得清到。
        切档在飞 = "";
      }
    },
  });

  // 挂切档派发器 把「把切档令打出去」交给模块级；什么时候发、同一份发几次，全由 办切档 那道闸门定。
  挂切档派发器(() => {
    派发令("/chatroom-switch-session");
    return true;
  });

  // 交回报 现在只做一件事：挤进唯一通道，并等它真发出去。
  // ★给 执行指令 用：/q 一走进程就没了，回执没上车就退出＝这条永远卡在「已交给插件」（11-22 那条死路）。
  // 等闸门最多 3 秒：在途那一趟如果已把账带走，就不用再跑；还剩账就自己发车补上一趟。
  async function 交回报() {
    for (let 次 = 0; 次 < 30 && 搬运中; 次++) await new Promise((解) => setTimeout(解, 100));
    if (!有账待交()) return;
    插队 = false;
    await 搬运(上下文, 身份值, 会话档, 投递, 执行指令);
  }

  // 不再往模块级挂 交回执：事件落账只置 插队，发车人只有一个（搬运），所也不存在重入。

  // 执行指令 —— 指令的终点站：先回执，再动手。★顺序不能反。
  // /q 一走进程就没了，回执拖到下一轮就等于这条永远卡在「已交给插件」——
  // 界面挂着一个永远不动的 /q，跟 11-22 查出的那条死路一模一样。
  // 换模型 把本插件所在的这个 Pi 的**当前会话**换成 提供商/模型 ID（老板 2026-12-13 定「设为当前使用」）。
  // 依据 PI 源码：ExtensionAPI.setModel(model)（core/extensions/types.ts:1852-1855）明写
  //   「改当前会话、不动新会话的默认」，返回 false ＝那一家的认证没配好；模型实例从
  //   ctx.modelRegistry.find(provider, modelId) 取（core/model-registry.ts:72）。
  // ★交回去的是「换完之后真在用的 provider/id」，不是「我收到了」：服务端拿它跟要的那个比，
  //   所以换不成、或者中途人又在界面上换了一次，当场露得出。
  // ★正在跑的那一轮不会被中途换掉（请求开局就拿走了 model）：setModel 改的是会话当前的那一份，
  //   所以回报的现值是新的，而跑了一半的那一轮仍用旧的跑完——这是 Pi 自己的行为，不是本插件拖了。
  async function 换模型(目标: string, 上下文: any): Promise<string> {
    const 串 = String(目标 || "").trim();
    const 断 = 串.indexOf("/");
    if (断 <= 0 || 断 >= 串.length - 1) return `换不了：没给「提供商/模型 ID」这一形（收到「${串}」）`;
    const 家 = 串.slice(0, 断); const 号 = 串.slice(断 + 1);
    const 屏 = 上下文 || 最后上下文;
    const 表 = 屏 && (屏 as any).modelRegistry;
    if (!表 || typeof 表.find !== "function") {
      return "换不了：这一版 Pi 的上下文里没有 modelRegistry（换模型靠它按 provider＋id 拿模型实例）";
    }
    if (typeof pi.setModel !== "function") return "换不了：这一版 Pi 的扩展接口上没有 setModel";
    const 模: any = 表.find(家, 号);
    if (!模) {
      // 把这一家真有哪些型号带回去：界面上那个 ID 是从配置文件抄的，抄了个表里没有的就靠这句定位
      const 同家 = (typeof 表.getAll === "function" ? 表.getAll() : [])
        .filter((m: any) => m && m.provider === 家).map((m: any) => m.id);
      return `换不了：模型表里没有 ${家}/${号}` + (同家.length
        ? `（${家} 这一家有：${同家.slice(0, 8).join("、")}）`
        : "（这一家一个模型都没有，多半是配置文件里那一家没被 Pi 读到）");
    }
    let 成: any = false;
    try { 成 = await pi.setModel(模); } catch (错: any) { return `换不了：setModel 抛了（${(错 && 错.message) || 错}）`; }
    if (!成) return `换不了：${家} 这一家的认证没配好，Pi 不肯换过去`;
    // setModel 会 emit model_select，那条钩也会写 模型直报；先落一份，免得下一拍心跳抢先把旧值报上去。
    模型直报 = 模串(模) || `${家}/${号}`;
    return 模型直报;
  }

  // 列可用模型 把这一台 Pi 的模型表报回去，一行一个 provider/id（2026-12-14 老板定）。
  // ★**先重读模型配置文件、再列**：老板的流程是「先在聊天室里把新模型加好，再来给某一台挑当前模型」，
  //   不重读的话，刚写进去那一个不在它内存那份表里，界面上永远选不到它。
  //   依据 PI 源码：ModelRegistry.refresh()（core/model-registry.ts:55-58）注释明写
  //   「Reload models.json asynchronously. Await before making synchronous registry reads」——重读的是文件。
  // 列表本身取 ctx.modelRegistry.getAvailable()（:68 可用快照），空了才退 getAll()（:64 全表）。
  // 第一行可能是标记（#全表、#刷新失败:…）：退过哪一路、没刷成功都得上报，不能让界面把旧表当成最新的。
  async function 列可用模型(上下文: any): Promise<string> {
    const 屏 = 上下文 || 最后上下文;
    const 表 = 屏 && (屏 as any).modelRegistry;
    if (!表) return "换不了：这一版 Pi 的上下文里没有 modelRegistry";
    const 记: string[] = [];
    if (typeof 表.refresh === "function") {
      try {
        const 果: any = await 表.refresh();
        if (果 && 果.ok === false) 记.push("#刷新失败:" + (果.error || "未知"));
      } catch (错: any) {
        记.push("#刷新失败:" + ((错 && 错.message) || 错));
      }
    } else 记.push("#刷新失败:这一版没有 refresh");
    let 取: any[] = [];
    try { 取 = typeof 表.getAvailable === "function" ? 表.getAvailable() : []; } catch { 取 = []; }
    if (!取.length && typeof 表.getAll === "function") {
      try { 取 = 表.getAll(); 记.push("#全表"); } catch { 取 = []; }
    }
    const 串 = (取 || []).map((m: any) => 模串(m)).filter(Boolean).join("\n");
    if (!串) return "换不了：这一台的模型表是空的（配置文件没读到？）";
    // ★同一条令顺手把「现在用哪个」也带回去（老板 2026-12-14 令：一次收集完整，别让人等两控令）：
    //   一条令往返最慢 8 秒，清单与当前分两条问就是两次 8 秒串起来。读不到就**不带这一行**：
    //   拿「读不到…」上去，界面只能照着错。
    const 头: string[] = [];
    if (记.length) 头.push(记.join(" "));
    const 当 = 取当前模型(上下文);
    if (当 && !当.startsWith("读不到")) 头.push("#当前=" + 当);
    return (头.length ? 头.join("\n") + "\n" : "") + 串;
  }

  async function 执行指令(令们, 上下文) {
    const 认不得 = [];
    let 要退 = false;
    let 要重 = false;
    let 要新 = false;
    let 要停 = false;
    let 要压 = false;
    let 要报模型 = false;
    let 模型令号 = 0; // 绑答案到那条令：段里的 关联 就填它
    let 设模型参数串 = ""; let 设模型令号 = 0; // 同一条令上带的目标与它的发言号（答案同一个口子交回去）
    let 要列模型 = false; let 列模型令号 = 0; // /可用模型：把这一台的模型表从 model 段带回去
    for (const 条 of 令们) {
      待回报.已用.push(条.ID); // ★回执先记上，下面 交回报 才带得走
      if (条.指令 === 退出令) 要退 = true;
      else if (条.指令 === 模型令) { 要报模型 = true; 模型令号 = 条.ID; }
      else if (条.指令 === 重载令) 要重 = true;
      else if (条.指令 === 新会话令) 要新 = true;
      else if (条.指令 === 停止令) 要停 = true;
      else if (条.指令 === 压缩令) 要压 = true;
      else if (条.指令 === 可用模型令) { 要列模型 = true; 列模型令号 = 条.ID; }
      else if (是设模型令(条.指令)) {
        // ★参数只活在 条.内容 里：先办指令 离队前把 条.指令 覆盖成了 识别令 的规范名（就是
        //   「/设当前模型」这几个字），从 指令 切参数永远切到空串——实测拓过：
        //   「换不了：没给「提供商/模型 ID」这一形（收到「」）」（2026-12-14）。
        设模型参数串 = 设模型参数(条.内容 || 条.指令); 设模型令号 = 条.ID;
      }
      else 认不得.push(条.指令); // 不认得的也当“用掉了”记账：卡在 2 只会等超时重投，转一圈文火
      // 滚屏把**原文**带上去（带参令光看规范名看不出要换哪个模型，排查时只能猜）。
      滚屏显示(身份值, { 文字: `聊天室指令 ${条.内容 || 条.指令}（发言#${条.ID}）`, 级别: "info" });
    }
    // ★模型令要在 交回报 之前就把答案放好：否则它赶不上这一趟车，得等下一拍心跳（最多 2.5 秒），
    //   而界面那一颗钩正等着这个答案。取不到就交「读不到」三个字：比超时干等强，也比空串好排查。
    if (要报模型) 回报("model", 取当前模型(上下文) || "读不到", 模型令号); // 纯段消费者
    if (要列模型) 回报("model", await 列可用模型(上下文), 列模型令号); // 同一个口子：服务端按令号收货
    if (设模型令号) {
      // ★先换、换完再交回报：交回去的那一句就是「现在真在用谁」（失败是「换不了：…」），
      //   服务端拿它跟要的那个比，不用靠「令用掉了」就当成功。
      const 信 = await 换模型(设模型参数串, 上下文);
      回报("model", 信, 设模型令号);
      滚屏显示(身份值, { 文字: `聊天室换模型：${信}`, 级别: 信.startsWith("换不了") ? "warning" : "info" });
    }
    await 交回报();
    // ★先办停止：它只砍当前这一轮，与 /q（举个牌子等 pi 自己收）不打架；同批都到时先停再退反而干净。
    // 回报已在上面带走，所以库里这条令随后自己变 3（已使用）——服务端为本功能没写一行新代码。
    if (要停) {
      if (应用停止(上下文)) {
        滚屏显示(身份值, { 文字: "聊天室递来的「停止处理」：已砍掉这一轮（等同按 ESC）", 级别: "info" });
      } else {
        滚屏显示(身份值, { 文字: "聊天室递来的「停止处理」没砍动：此刻没有正在跑的一轮", 级别: "info" });
      }
    }
    if (认不得.length) {
      滚屏显示(身份值, { 文字: `插件不认得的指令，已忽略：${认不得.join(" ")}`, 级别: "warning" });
    }
    if (要退) {
      // 同批既有 /q 又有 /reload：只走 /q。重载完紧跟着退出是自找乱序，而且重载会把这条
      // 扩展实例换掉，后面的代码跑在旧帧上（pi 文档明说）。
      // ★TUI 下 shutdown() 只是举个「该退了」的牌子，pi 自己到 agent_settled 才真收；
      //   所以 Pi 在跑长任务时「结束进程」不会把它砍断——真需要立刻砍，才靠服务端的 taskkill 兑底
      //   （那个 /收摊 的菜单入口已按老板 2026-11-30 令删掉，端点还在）。
      try {
        上下文.shutdown();
      } catch {
        /* 无头模式或老版本没这个口子：喊一声就好，不能把宿主带走 */
      }
      return;
    }
    if (要新) {
      // 同批既有 /新建会话 又有 /reload：只走 /新建会话。换会话本身自带一次运行时重载
      //（旧实例拆掉 → 扩展重载 → 新实例 session_start），再派一条 /chatroom-reload 只会打在
      // 已经拆掉的旧帧上。★优先级 /q ＞ /new ＞ /reload：上面 要退 那一支已经先 return 了。
      if (要重) 滚屏显示(身份值, { 文字: "同批还有 /重新加载，已并入 /新建会话（换会话自带一次重载）", 级别: "info" });
      替换等待已喊 = false;
      // 派发出去就收手，理由同 /reload：本实例会被拆掉，新实例从 session_start(reason=new) 重新挂号。
      派发令("/chatroom-new-session");
      return;
    }
    if (要重) {
      替换等待已喊 = false;
      // 派发出去就收手：reload 会拆掉本实例（session_shutdown → 心跳关掉），
      // 新实例从 session_start(reason=reload) 重新挂号。sendUserMessage 本身不等完成，
      // 错会走 pi 的 emitError 到界面上，这里拿不到——所以下面不假装“已重载”。
      派发令("/chatroom-reload");
    }
    // 压上下文排最后：上面 /q ／/new ／/reload 那三支都 return 了——它们会把本实例或整份会话换掉，
    // 把一份新摘要打在半截运行时上没有意义。同批又压又重也不卡账：已用 在上面已经记了。
    if (要压) void 应用压缩(上下文);
  }

  // 报状态 只盖格子＋插队：状态是“最新值”不是事件流——卡住期间的新值不会丢，
  // 恢复后第一趟带的就是咖刻的真值。左栏那颗灯靠 插队 做到“现在就变”（≤ 检查毫秒）。
  function 报状态(新值) {
    当前状态 = 新值;
    if (上下文 && 身份值) 插队 = true;
  }

  pi.on("session_start", (_事件, ctx) => {
    上下文 = ctx;
    最后上下文 = ctx; // 取实际档 的兵底；会话一换实例（new/resume/fork/reload）这里跟着换，不会拿旧档
    模型直报 = ""; // 新实例上的 ctx.model 才是真值，上一份会话中途报过的那个不算
    身份值 = 建身份();
    // 两道挂号都要在上报之前：服务端收到上报后下一轮探测（3 秒）就要能查到活着。
    挂事件(身份值); // 首选：命名事件，句柄住在 pi 进程里。★返回值不再上界面，但**调用绝不能删**——服务端判活靠它
    持在线锁(身份值); // 保脸：事件挂不上（.node 缺失等）时，服务端还能靠锁判活。同上，调用绝不能删
    // ★加载即自报（2026-12-13）：把自家那份 .ts 的落盘时刻直接打到 pi 界面上。
    //   为什么值得占一行界面：今天为「扩展区明明是新的、跑着的却全是旧代码」绕了两回，服务端日志那头
    //   还得靠插件把格交回来才看得见——插件要是旧的，它压根没这一格，就成了死循环。这行不需要服务端，
    //   /reload 或重开后有没有这行、时间对不对，一眼就定死了。
    滚屏显示(身份值, {
      文字: `插件代码于 ${插件码 || "?"}（与源码不一致就是没吃到新代码：/reload 若无效就重开这个 pi）`,
      级别: "info",
      来源: "指令",
    });
    // 会话档名从环境变量拿：服务端点「+」时已经把给这条会话钉好的档写进 CHATROOM_SESSION_FILE，
    // 报上去服务端才能把这条上报认到**它点出来的那条会话**上。
    // 不报就拿不到档：服务端只好按身份另建一份未归档档，结枓是点一次「+」网页上多两条——
    // 点出来的那条永远「不在线 pid=0」，pi 却挂在另一条上（2026-11-21 21:31 实测 #101→#102）。
    // ★环境变量不是命令行参数，pi 后面依然零参数。
    // ★别把它换成「pi 此刻真在写哪份」（那是 实际档 那一路，只进内存对账）：库里 会话文件全名 必须是相对
    //   exe 根的形态（路径铁律 A 条），拿 getSessionFile() 那种绝对路径顶上去，换机器就是死链，还会把
    //   「服务端与 pi 各一本账」缝成一条假账（2026-11-24 实测两份档，见 服务端/实时会话档.go 文件头）。
    会话档 = (process.env.CHATROOM_SESSION_FILE || "").trim();
    // Pi 那侧此刻叫什么只有 pi 自己知道（resume 旧档、上一轮已经改过名……）。把 已应用名 对到真值，
    // 而不是清成空串：服务端那边是「认账才销账」，对不上就会多补一次，白在会话文件里灌一条。
    // 取不到当「不知道」：下次心跳的 实际档名 会把真值带回去，服务端自己会重算要不要递。
    try {
      已应用名 = String(pi.getSessionName() ?? "").trim();
    } catch {
      已应用名 = ""; // 会话实例没就绪那类：不影响上报，下一趟再说
    }
    当前状态 = 1;
    本轮在跑 = false; // 新实例：上一轮「在跑」不作数
    挡着的门 = ""; // 同理：旧实例那扇挡着的框随实例一起没了，别把新实例画成「等你」
    待发队列 = [];
    在途账 = [];
    待回报 = { 已用: [], 已撤: [], 撤败: [], 已收: [] };
    队首刻 = 0;
    注入连败 = 0;
    替换等待已喊 = false;
    待切档 = ""; // 换会话/重载之后旧实例那笔切档账作废：新实例该写哪儿由服务端重新认定，不拿旧账去切新会话
    // 切档在飞 同理一律作废：它的正职是防重复派发，而在飞的收尾靠命令 handler 的 finally——万一 pi
    // 在切换途中被拆掉、handler 没跑到最后，不清就会永久锁死那份档（人再点也被挡）。新实例从零开始。
    切档在飞 = "";
    // 已应用档 同 已应用名：对到 Pi 此刻的真值，而不是清成空串。清了空串，服务端在认账前补投的
    // 最后那几趟会再把同一份档切一遍——而切一份大档要把整档重新读一遍、屏幕重画一遍。
    try {
      已应用档 = String(上下文?.sessionManager?.getSessionFile?.() ?? "").trim();
    } catch {
      已应用档 = ""; // 取不到当「不知道」：下一趟心跳的 实际档 会把真值带回去，服务端自己会重算要不要递
    }
    if (模式警告) 滚屏显示(身份值, { 文字: 模式警告, 级别: "warning" }); // 配置写错当场看见，别等发言丢了才查

    // 不在 handler 里 await 网络：会话启动不该被一条上报拖住，结果回来再喊。
    // 首发也走唯一通道（搬运）：回包消费、清账、闸门全部同一条路，不开特例。
    搬运(上下文, 身份值, 会话档, 投递, 执行指令).then((连上了) => {
      try {
        // 界面只留「聊天室已连接 http://IP:端口（pid）」这一行（老板 11-20 定的口径）。
        // 判活走的是事件还是文件锁不再上界面；真要查，用 在线锁目录 与 服务端 在线判据 对账。
        // ★连不上的那句多带一个地址来源：地址读错（配置文件注错行、环境变量没清）是这类
        //   「pi 活着但网页不在线」的头号成因，光看端口看不出是谁给的值。
        挂屏幕(ctx, 身份值); // 这条链上是最新的一块屏幕，先挂再喊
        滚屏显示(身份值, {
          文字: 连上了
            ? `聊天室已连接 ${服务地址}（${process.pid}）`
            : `聊天室没连上 ${服务地址}，地址来自${地址来源}（${process.pid}）`,
          级别: 连上了 ? "info" : "warning",
          来源: "启动",
        });
      } catch {
        // 无头模式（rpc）下没有可弹的界面，喊不出去不算事，更不能把宿主带走。
      }
      // 心跳＝唯一发送者的节拍：1 秒查一次该不该发车，有事最多 1 秒就走，没事最迟 5 秒一趟。
      if (心跳器) clearInterval(心跳器);
      心跳器 = setInterval(() => 跳一次(上下文, 身份值, 会话档, 投递, 执行指令), 检查毫秒);
    });
  });

  // 取文本 把 message.content 摊成纯文本，用来跟在途账上比对。
  const 取文本 = (内容) => {
    if (typeof 内容 === "string") return 内容;
    if (!Array.isArray(内容)) return "";
    return 内容.filter((块) => 块 && 块.type === "text").map((块) => 块.text).join("\n");
  };

  // ★逐字转发：只转 assistant 的 text 块。thinking 不推——前端存档里思考是折叠片段，
  //   把它混进生长气泡会和最终条目的思考片段对不上，看着像同一段话长了两遍。
  // 事件.message 是「当前全量消息」而不是 token 差量（pi types.ts:1081 MessageUpdateEvent），
  // 正好配合上面「报全量不报差量」的决定。
  // 取逐字正文 取的是「正在长的那一条」的全量文本。
  // ★为什么不用 事件.message：实测它在流式中途不增长（2026-11-24 现场：连续 9 帧 growth
  //   文本长全是 8，直到 final 才变 84），里面只有已定稿的块。真正在长的是
  //   assistantMessageEvent.partial（ai/src/types.ts:824：text_delta 带 partial=当前已生成的整条）。
  // 拿不到 partial 才退回 事件.message，宁可慢一帧也不能不推。
  // 取思考 摄 thinking 块。★滚屏的主体就在这里：实测当前会话真档 16 条 thinking 对 4 条 text，
  // 而 取文本 只认 type==="text"——所以 thinking_delta 一路推上来全是一条一个字节都不取，
  // 网页的生长气泡永远空白，屏幕上却泻泻在滚（2026-11-25 实测：
  // ev=thinking_delta 逐字正文长=0）。原先「thinking 不推」的口径是在正文为主的模型下定旳，
  // 对这个把推理当主体输出的模型，不推 thinking 就等于不同步。
  const 取思考 = (内容) => {
    if (!Array.isArray(内容)) return "";
    return 内容
      .filter((块) => 块 && 块.type === "thinking")
      .map((块) => 块.thinking || "")
      .join("\n");
  };

  // 取逐字两路 取的是「正在长的那一条」的全量 思考 与 正文（不是 diff）。
  // ★为什么不用 事件.message：实测它在流式中途不增长（2026-11-24 现场：连续 9 帧 growth
  //   文本长全是 8，直到 final 才变 84），里面只有已定稿的块。真正在长的是
  //   assistantMessageEvent.partial（ai/src/types.ts:824：text_delta 带 partial=当前已生成的整条）。
  // 拿不到 partial 才退回 事件.message，宁可慢一帧也不能不推。
  const 取逐字两路 = (事件) => {
    const 流 = 事件 && 事件.assistantMessageEvent;
    if (流 && 流.partial) {
      const 内容 = 流.partial.content;
      const 对 = { 思考: 取思考(内容), 正文: 取文本(内容) };
      if (对.思考 || 对.正文) return 对;
    }
    // done / error 这两型没有 partial，但带完整的 message。
    const 定稿 = 流 && (流.type === "done" || 流.type === "error") ? 流.message : null;
    const 兼 = (定稿 || (事件 && 事件.message) || {}).content;
    return { 思考: 取思考(兼), 正文: 取文本(兼) };
  };

  pi.on("message_update", (事件) => {
    const 消息 = 事件 && 事件.message;
    if (!消息 || 消息.role !== "assistant") return;
    const 两 = 取逐字两路(事件);
    if (!两.思考 && !两.正文) return;
    排一次流推(身份值, 两.思考, 两.正文);
  });

  // 收口一定发：节流可能把最后一帧挡在 250ms 里，而漏掉这一帧的话，网页上那句会永远差半截。
  pi.on("message_end", (事件) => {
    const 消息 = 事件 && 事件.message;
    if (!消息 || 消息.role !== "assistant") return;
    收流推(身份值, 取思考(消息.content), 取文本(消息.content));
  });

  // ★服务端置 3（已使用）的唯一依据：Pi 把这条 user 消息端进了消息流。
  // Pi 自己是在 agent-session.ts:1122 先把消息从 steering/followUp 队列摸掉、再 emit 的，
  // 所以我们看到的 message_start 一定发生在“它开始用这条”那一刻，不会更早。
  // 命中就 记账——记账 只落账＋插队，不自己发车（唯一通道：最多 1 秒后那一班带走）。
  pi.on("message_start", (事件) => {
    const 消息 = 事件 && 事件.message;
    if (!消息 || 消息.role !== "user") return;
    const 认 = 核在途(取文本(消息.content));
    if (!认) return;
    for (const 号 of 认.ID) 记账("已用", 号); // 记账 落账即触发上报，不再单独调 交回报
  });

  // ★状态用 agent_start / agent_settled 这对，不用 agent_end：文档明说 agent_end 之后 Pi
  //   还可能自动重试、压缩后重试、接着吃排队的消息，拿它当“空闲”会提前把灯刷成空闲。
  // ★“等待用户审核”（状态 3）的信号在下面 ui_prompt_start/ui_prompt_end 那一对（2026-12-10 起）。
  //   仍然**不拿** tool_execution 跑很久当依据：长命令也在跑，那不是等人。
  // ★工具执行的三件事 → 中间栏当场那一行。end 不等节流：那是收口，迟一拍就会跟落盘的
  //   真条目撞车（同一件事两条），所以先摘掉队列里同调用号那一帧，当场发收口帧。
  pi.on("tool_execution_start", (事件) => {
    const 号 = String(事件.toolCallId || "");
    工具起表.set(号, performance.now());
    if (事件.parentToolCallId) 工具父号.set(号, String(事件.parentToolCallId)); // 子调用：只记账，不当“它在等”
    排工具推(身份值, {
      state: "start",
      toolCallId: 号,
      toolName: String(事件.toolName || ""),
      args: 缩入参(事件.args),
      elapsedMs: 0,
    });
  });
  pi.on("tool_execution_update", (事件) => {
    const 号 = String(事件.toolCallId || "");
    排工具推(身份值, {
      state: "update",
      toolCallId: 号,
      toolName: String(事件.toolName || ""),
      args: 缩入参(事件.args),
      output: 取输出(事件.partialResult),
      elapsedMs: 算已毫秒(号), // 每 120 毫秒一拍把实时值带上去，网页那边不用自己起表
    });
  });
  pi.on("tool_execution_end", (事件) => {
    const 号 = String(事件.toolCallId || "");
    工具待送.delete(号);
    const 自算 = 算已毫秒(号);
    工具起表.delete(号);
    工具父号.delete(号);
    推工具(身份值, {
      state: "end",
      toolCallId: 号,
      toolName: String(事件.toolName || ""),
      args: 缩入参(事件.args),
      output: 取输出(事件.result),
      isError: !!事件.isError,
      durationMs: typeof 事件.durationMs === "number" ? 事件.durationMs : undefined,
      elapsedMs: 自算, // pi 没给 durationMs 的那几档（参数没校验过、被拒、消息截断）就拿它兜底，别让这一行没时间
    });
  });

  pi.on("agent_start", () => {
    // next_turn 这一档不单独产生 user 消息（它是“随下一条启动消息一起注入”的上下文），
    // 所以等不到 message_start。一轮开起来就是它已经进了上下文的证据 → 这时才认已用。
    const 该认 = 在途账.filter((记) => 记.方式 === "next_turn");
    if (该认.length) {
      在途账 = 在途账.filter((记) => 记.方式 !== "next_turn");
      for (const 记 of 该认) for (const 号 of 记.ID) 记账("已用", 号);
    }
    本轮在跑 = true;
    报状态(挡着的门 ? 3 : 2); // 门还挡着就继续显示「等你」，别让一轮重启把 3 冲成 2
  });
  pi.on("agent_settled", (_事件, ctx) => {
    上下文 = ctx;
    本轮在跑 = false;
    报状态(挡着的门 ? 3 : 1);
  });

  // 模型一切就当场记下来（PI 源码 core/extensions/types.ts:1163-1169 ModelSelectEvent：
  // {type:"model_select", model, previousModel, source:"set"|"cycle"|"restore"}）。
  // source 三种都算：set 是上面程序换的（将来「设为当前使用」走这条）、cycle 是人在 TUI 里
  // ctrl+⌥ 换的、restore 是接着旧档恢复的——不管谁换的，网页上一行都要跟着实话实说。
  // ★不在这里吭声上界面：老板 2026-12-07 明确讨厌插件在 Pi 界面里打字。
  // provider_stream_event —— 每次真打 provider 都会来一发（types.ts:1692 可订阅）。拿它当「此刻真在用哪个模型」的兜底证据。
  pi.on("provider_stream_event", (事件: any) => {
    try {
      const 家 = 事件 && typeof 事件.provider === "string" ? 事件.provider.trim() : "";
      const 号 = 事件 && typeof 事件.model === "string" ? 事件.model.trim() : "";
      if (家 && 号) 流上模型 = `${家}/${号}`; // 只认成对的，半串不记
    } catch {} // 诊断字段而已，绝不为它把宿主带走
  });

  pi.on("model_select", (事件: any, ctx) => {
    if (ctx) { 上下文 = ctx; 最后上下文 = ctx; }
    模型直报 = 模串(事件 && 事件.model);
  });

  // ★状态 3「等你审核」的唯一真实信号：ui_prompt_start / ui_prompt_end 这一对。
  //   依据（PI 源码，逐处对上）：
  //   · core/extensions/runner.ts:577-616  wrapUIPromptContext 把 ctx.ui 的
  //     select/confirm/input/editor/custom 全包进 withUIPrompt；uiPromptDepth 从 0 起跳那一层
  //     发 ui_prompt_start，减回 0 发 ui_prompt_end —— 套娃（confirm 里再弹 confirm）只发一对。
  //   · core/extensions/types.ts:1040-1055  UIPromptStartEvent/UIPromptEndEvent，kind 取
  //     "select"|"confirm"|"input"|"editor"|"custom"，带 title；两者都在 ExtensionEvent 联合里，扩展可订阅。
  //   · core/extensions/runner.ts:1096-1125  emit() 遍历 this.extensions 的全部 handler ——
  //     所以**别的扩展**弹的框这里照样收得到。老板截图那道「要往全局规则文件里写东西？」
  //     就是 extensions/agents-md-lock.ts:343 的 ctx.ui.confirm，kind="confirm"。
  //   · 与 TUI 自己那份是同一时刻：modes/interactive/program-status-reporter.ts 的
  //     {state:"blocked", kind:"permission"}（ctx.ui.confirm → interactive-mode.ts:2756-2763），
  //     但它只经 OSC 7501 发给终端（tui/src/program-status.ts），扩展读不到——所以要的是上面那对事件。
  //   ★门关掉后回哪：那一轮还在跑就回 2（忙），已经 settled 就回 1（空闲）——靠 本轮在跑 判，
  //     不猜。服务端 3 不做超时回落（会话托管.go 托管待用户审），所以人不去点就一直挂着「等你」。
  pi.on("ui_prompt_start", (事件) => {
    挡着的门 = `${(事件 && 事件.kind) || "custom"}｜${(事件 && 事件.title) || "无标题"}`;
    报状态(3);
  });
  pi.on("ui_prompt_end", () => {
    挡着的门 = "";
    报状态(本轮在跑 ? 2 : 1);
  });

  // 心跳是会话级资源：会话换掉（new/resume/fork/reload）旧实例就该收干净，否则两个
  // 实例同时往同一条会话灌发言。session_shutdown 要写成幂等的，它会跑多次。
  pi.on("session_shutdown", () => {
    if (心跳器) {
      clearInterval(心跳器);
      心跳器 = null;
    }
    停注入定时器(); // 那颗定时器攥着旧 ctx，不收就会晚一拍打在已拆掉的运行时上
    if (工具定时器) {
      clearTimeout(工具定时器);
      工具定时器 = null;
    }
    工具待送.clear(); // 旧实例的工具帧不许再发给服务端：那张屏早换成另一个实例的内容了
    工具起表.clear(); // 同理，起表点也不许跨实例留着（不然换档后第一帧会拿到上一个人的耗时）
    工具父号.clear();
    待切档 = ""; // 同理：旧实例不许再去换一份档（它攥着的 sessionManager 已经是拆掉那个）
    待发队列 = [];
    在途账 = [];
    待回报 = { 已用: [], 已撤: [], 撤败: [], 已收: [] };
  });
}

// 给 tmp 下的探针与 测注入.js 直连真身用（pi 只认默认导出，多给几个具名导出不影响加载）。
// 收进待发／取待回报 是两条只读口子：测试要验「服务端回包 → 摘除 → 回报」这一整圈，
// 靠导出的 处理下行 喂假回包，再从这里读回队列与待回报，不必碰私有变量。
export {
  建身份, 交流数据, 取机器Guid, 持在线锁, 挂事件, 注入窗口毫秒, 滚屏显示, 挂屏幕,
  取实际档, 贴实际档, // 实际档那条链的口子：测试台验四种 ctx 形态（正常／档未落盘／getter 报错／老版本没这接口）
  处理下行, 注入一批, 收进待发, 取待回报, 取待发, 清待回报, 清队列, 识别令, 停注入定时器,
  挂改名器, 应用改名, 取已应用名, 清已应用名, // 改名那条链的口子：探针验「服务端递名字 → setSessionName → 同名不重灌」
  应用停止, // 停止处理那条链的口子：探针验「回包 停止=true → ctx.abort() → 没口子时只喊不动」
  挂切档请求, 办切档, 挂切档派发器, 取切档账, 清切档账, // 切档那条链的口子：探针验「回包 切档=路径 → 派发 switchSession 令 → 同档不重发／忙不发／没口子只喊」
  取在途, 核在途公开, 挑方式, 解析模式, 插言模式, 插言模式表, 在途超时毫秒, 取插言模式,
  排工具推, 取工具待送, 清工具待送, 取输出, 算已毫秒, 取等候毫秒, 清工具起表, 取工具起表, 取工具父号, // 工具实时推送的口子：探针验「start/update/end 各自成帧、同调用号只留最新、end 当场发、超长丢、实时时长跟得上、等候时间算得对」
  规范地址, 读地址文件, 插件目录, 服务地址, 地址来源, 兜底地址, 定服务地址,
  搬运, 取通道体检, 有账待交, // 唯一通道的口子：压测要数进数、验闸门、看账上少不少东西
  取已见, 清已见, // 幂等集合的口子：验「同版本下发两次只注入一次、且两次都报 ack」
  取上下文使用, 令牌数文本, 上行表单, 心跳毫秒, // 上下文使用那条链的口子：探针验「ctx.getContextUsage() → 与 pi 页脚同形」与滚屏的 选中 闸门
  停止令, 退出令, 命令表, 设模型令, 是设模型令, 设模型参数, // 控制令那条链的口子：探针验「/停止处理 能被 识别令 认住，与服务端 控制令.go 同一个串」
};

// 取通道体检 只读：验“5 条回执只发 1 进”这类断言用（搬运中/插队/序号/趟数/账/状态）。
function 取通道体检() {
  return { 搬运中, 插队, 序号, 趟数: 交流趟数, 账: 待回报, 状态: 当前状态 };
}

function 收进待发(条们) {
  处理下行({ 待发: 条们 }, null);
}
function 取待回报() { return 待回报; }
function 取插言模式() { return { 当前: 插言模式, 可用: Object.keys(插言模式表), 警告: 模式警告, 挑: 挑方式 }; }
function 取待发() { return 待发队列; }
function 取在途() { return 在途账; }
function 核在途公开(文本: string) { return 核在途(文本); }
function 清待回报() { 待回报 = { 已用: [], 已撤: [], 撤败: [], 已收: [] }; }
// 清队列 只给测试用：模块级那条待发队列是跨用例共享的，上一条留下的正文会串到下一条断言里。
// 生产代码一个调用点都没有（也不该有：真把待发清空就是丢发言）。
function 清队列() { 待发队列 = []; 队首刻 = 0; }

// 取已见／清已见 只给测试用（生产代码零调用点）。
// ★故意不并进 清队列：清队列 丢的是「还没注入的东西」，清已见 丢的是「见过的凭证」——
//   后者在生产里被误调，重复下发的防线当场消失（等于亲手把重复注入 Pi 的口子推开），
//   所以两者分开摆，谁要用都得点名。
function 取已见() { return 已见; }
function 清已见() { 已见 = new Set(); }
function 取已应用名() { return 已应用名; }
function 清已应用名() { 已应用名 = ""; }

// 取工具待送／清工具待送 只给探针用（生产零调用点）：要看「同一拍里同一调用号只留最新一帧」
// 就得读模块级那张 Map；清它是为了用例之间不串帧。
function 取工具待送() { return 工具待送; }
function 清工具待送() {
  工具待送.clear();
  if (工具定时器) {
    clearTimeout(工具定时器);
    工具定时器 = null;
  }
}

// 取切档账／清切档账 只给探针用（生产代码零调用点）：验「挂上→空闲切／忙不切／同档不重灌」
// 要看模块级那三格，别处一律不许读它们（业务只走 挂切档请求／办切档 这一进一出）。
function 取切档账() { return { 待切档, 切档在飞, 已应用档, 连败: 切档连败 }; }
function 清切档账() { 待切档 = ""; 切档在飞 = ""; 已应用档 = ""; 切档连败 = 0; }
