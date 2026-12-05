/* pi_event.c —— 给 pi 插件用的原生事件模块（N-API，纯 C，gcc 直接编）
 *
 * 为什么要它：pi 的扩展入口只认 .ts 与 .js，而判活要的 CreateEventW 在 node 里够不着
 * （node 不能按导出名调任意 kernel32 函数）。所以插件做成「index.ts 薄壳 + 本模块」：
 * JS 负责 session_start 与界面提示，这里负责把**身份串变成进程内的命名内核对象**。
 *
 * ★生命周期就是判活的全部依据：句柄由本模块持有，住在 pi 进程里。pi 一死，
 *   Windows 回收它全部句柄 → 事件名从内核里消失 → 服务端 OpenEventW 立刻打不开。
 *   服务端绝不缓存句柄（否则引用计数被钉在 ≥1，死会话永远显示在线——§3.3 约束 1）。
 *
 * 键名一律 ASCII（createEvent/probeEvent/closeEvent/selfPid）：JS 侧函数名可以中文，
 * 但跨语言契约按《编译环境说明》的铁律走 ASCII，省掉编码与 percent-encoding 的麻烦。
 */
#include <windows.h>
#include <node_api.h>
#include <string.h>

/* 这套头里没给这个常量（值取自 WinSDK：EVENT_MODIFY_STATE=0x2，SYNCHRONIZE=0x100000）。
 * 自己兑一份，不去碰 _WIN32_WINNT 那些版本宏——服务端 Go 那边用的就是硬值 0x100001。*/
#ifndef EVENT_QUERY_LIMITED_INFORMATION
#define EVENT_QUERY_LIMITED_INFORMATION (0x0002L | 0x100000L)
#endif

static HANDLE g_事件 = NULL; /* 只持有这一个：一条 pi 会话就一个身份 */

static napi_value 布尔(napi_env env, int 值) {
	napi_value 出;
	napi_get_boolean(env, 值 != 0, &出);
	return 出;
}

/* 把第 0 个参数（UTF-8 字符串）转成 UTF-16 事件名。失败返回 0。 */
static int 取事件名(napi_env env, napi_callback_info info, WCHAR *宽, int 宽容量) {
	size_t 个数 = 1;
	napi_value 参数[1];
	char 文本[512];
	size_t 长度 = 0;

	if (napi_get_cb_info(env, info, &个数, 参数, NULL, NULL) != napi_ok) return 0;
	if (个数 < 1) return 0;
	if (napi_get_value_string_utf8(env, 参数[0], NULL, 0, &长度) != napi_ok) return 0;
	if (长度 == 0 || 长度 + 1 > (int)sizeof(文本)) return 0;
	if (napi_get_value_string_utf8(env, 参数[0], 文本, sizeof(文本), &长度) != napi_ok) return 0;
	if (MultiByteToWideChar(CP_UTF8, 0, 文本, -1, 宽, 宽容量) <= 0) return 0;
	return 1;
}

/* createEvent(名字) -> bool  建命名事件并**握住不放** */
static napi_value js_建(napi_env env, napi_callback_info info) {
	WCHAR 名[512];
	if (!取事件名(env, info, 名, 512)) return 布尔(env, 0);
	if (g_事件) {
		CloseHandle(g_事件); /* 同一进程重复挂号：换名字，旧的一律放掉 */
		g_事件 = NULL;
	}
	g_事件 = CreateEventW(NULL, FALSE, FALSE, 名);
	return 布尔(env, g_事件 != NULL);
}

/* probeEvent(名字) -> bool  打开即关，跨进程验证名字在不在 */
static napi_value js_探(napi_env env, napi_callback_info info) {
	WCHAR 名[512];
	HANDLE 句柄;
	if (!取事件名(env, info, 名, 512)) return 布尔(env, 0);
	句柄 = OpenEventW(EVENT_QUERY_LIMITED_INFORMATION | SYNCHRONIZE, FALSE, 名);
	if (!句柄) return 布尔(env, 0);
	CloseHandle(句柄); /* ★打开即关，绝不持有 */
	return 布尔(env, 1);
}

/* closeEvent() -> bool  主动放掉（插件退出时可选调用；不调也对，进程死了自动放） */
static napi_value js_关(napi_env env, napi_callback_info info) {
	(void)info;
	if (g_事件) {
		CloseHandle(g_事件);
		g_事件 = NULL;
	}
	return 布尔(env, 1);
}

/* selfPid() -> number  给日志对账用：JS 侧 process.pid 与内核看到的应当一致 */
static napi_value js_pid(napi_env env, napi_callback_info info) {
	napi_value 出;
	(void)info;
	napi_create_int32(env, (int32_t)GetCurrentProcessId(), &出);
	return 出;
}

static void 挂(napi_env env, napi_value 导出, const char *名, napi_callback 函数) {
	napi_value f;
	napi_create_function(env, 名, NAPI_AUTO_LENGTH, 函数, NULL, &f);
	napi_set_named_property(env, 导出, 名, f);
}

/* node 加载 N-API 模块时优先找这个符号，不需要 napi_module_register */
napi_value napi_register_module_v1(napi_env env, napi_value 导出) {
	挂(env, 导出, "createEvent", js_建);
	挂(env, 导出, "probeEvent", js_探);
	挂(env, 导出, "closeEvent", js_关);
	挂(env, 导出, "selfPid", js_pid);
	return 导出;
}
