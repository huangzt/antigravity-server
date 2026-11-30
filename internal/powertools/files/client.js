(function () {
  "use strict";
  if (window.__agyPowertoolsMobileLoaded) return;
  window.__agyPowertoolsMobileLoaded = true;

  var KEY_LANG = "agy_pt_lang";
  var KEY_LEGACY_ZH = "agy_pt_zh";
  var KEY_COMPACT = "agy_pt_compact";

  function detectInitialLang() {
    try {
      var saved = localStorage.getItem(KEY_LANG);
      if (saved === "zh-CN" || saved === "zh-TW" || saved === "en") return saved;
      var ptSaved = localStorage.getItem("agy-powertools-language");
      if (ptSaved === "zh-CN" || ptSaved === "zh-TW" || ptSaved === "en") return ptSaved;
      var legacyZh = localStorage.getItem(KEY_LEGACY_ZH);
      if (legacyZh === "0" || legacyZh === "false") return "en";
      if (legacyZh === "1" || legacyZh === "true") return "zh-CN";
    } catch (e) {}
    var nav = (navigator.language || "en").toLowerCase();
    if (nav.indexOf("zh-tw") === 0 || nav.indexOf("zh-hk") === 0 || nav.indexOf("zh-hant") === 0) return "zh-TW";
    if (nav.indexOf("zh") === 0) return "zh-CN";
    return "en";
  }

  function readFlag(key, defVal) {
    try {
      var v = localStorage.getItem(key);
      if (v === "0" || v === "false") return false;
      if (v === "1" || v === "true") return true;
    } catch (e) {}
    return defVal;
  }
  function saveFlag(key, val) {
    try { localStorage.setItem(key, val ? "1" : "0"); } catch (e) {}
  }

  // 1. Trilingual Dictionary (zh-CN / zh-TW / en)
  var STRINGS = {
    "zh-CN": {
      hubTitle: "增强中心",
      hubSubtitle: "账号额度 · 推送提醒 · 界面设置",
      tabAccounts: "账号与额度",
      tabSettings: "推送与界面",
      close: "关闭",
      refresh: "刷新",
      refreshAll: "刷新全部额度",
      refreshing: "刷新中…",
      accountsCount: "已同步 {n} 个账号",
      noAccountsLoading: "正在读取账号与额度…",
      noAccountsEmpty: "暂未获取到额度信息，点击右上角刷新",
      currentActive: "当前使用",
      switchBtn: "切换",
      confirmSwitchBtn: "确认切换",
      cancel: "取消",
      reloginRequired: "需桌面重登",
      switchWarn: "切换账号会重启电脑端 Antigravity（约 5～10 秒自动重连），请确认当前没有正在运行的长任务。",
      noQuotaCache: "暂无额度缓存，点击「刷新全部额度」获取",
      win5h: "5 小时",
      winWeekly: "周限额",
      win5hShort: "5小时",
      winWeeklyShort: "周限",
      resetSoon: "即将重置",
      resetMins: "{m} 分钟后重置",
      resetHours: "{h} 小时后重置",
      resetHoursMins: "{h} 小时 {m} 分后重置",
      resetDays: "{d} 天后重置",
      resetDaysHours: "{d} 天 {h} 小时后重置",
      bannerRefreshing: "正在刷新全部账号额度，请稍候…",
      bannerRefreshed: "已刷新最新额度数据",
      bannerRefreshFailed: "刷新失败，请稍后重试",
      bannerSwitching: "正在切换到 {email}，电脑端重启后约 5～10 秒自动重连…",
      bannerAlreadyActive: "当前已经是该账号",
      bannerSwitchTriggered: "已触发切号，正在等待电脑端重连…",
      bannerSwitchDone: "已成功切换到 {email}，即将刷新页面…",
      bannerSwitchTimeout: "切号指令已发送，请稍后手动刷新确认。",
      bannerSwitchWaiting: "正在等待电脑端恢复，请稍后刷新页面。",
      bannerSwitchFailed: "切换账号失败，请稍后重试",
      ctxTitle: "上下文窗口",
      ctxTip: "上下文窗口（点击查看详情）",
      ctxUsed: "已使用 {p}%",
      ctxUsedEst: "约已使用 {p}%",
      ctxCompactedEst: "刚完成压缩（估）",
      ctxCompactedCount: "已压缩 {n} 次",
      ctxCacheLine: "最近请求缓存命中 {p}%（缓存 {c} · 新输入 {i}）",
      ctxNoteCompacted: "刚完成上下文压缩{delta}，下次发消息后将自动更新为精确值。",
      ctxNoteExact: "总用量来自最近一次模型真实请求，各分类占比按估算折算。",
      ctxNoteEstimate: "当前为客户端估算值，对话生成后将自动同步精确值。",
      quotaTip: "{g} 5 小时剩余额度（点击查看详情）",
      quotaPopTitle: "当前账号额度",
      quotaPopLoading: "正在获取额度…",
      quotaPopEmpty: "暂无可用额度数据",
      openHubCta: "打开增强中心 · 切号与设置",
      headerHubLabel: "增强中心：账号额度、推送提醒与界面设置",
      pushTitle: "消息推送提醒",
      pushDesc: "AI 回复完成或有操作需要确认时，锁屏也能收到提醒，点击直达对应会话。",
      pushChecking: "检查中…",
      pushOn: "已开启",
      pushOnDevices: "已开启 · {n} 台设备",
      pushOff: "未开启",
      pushNeedHomeScreen: "需从主屏幕打开",
      pushDeniedBadge: "权限已关闭",
      pushUnsupportedBadge: "暂不支持",
      pushEnableBtn: "开启推送提醒",
      pushTestBtn: "发一条测试通知",
      pushDisableBtn: "关闭推送",
      pushInsecureGuide: "消息推送需要通过 HTTPS 安全地址访问才能开启。",
      pushIosGuide: "请点击 Safari 底部分享按钮，选择「添加到主屏幕」，再从主屏幕图标打开本应用即可开启锁屏推送。",
      pushUnsupportedGuide: "当前浏览器暂不支持后台推送（iPhone 需 iOS 16.4 以上并从主屏幕图标打开）。",
      pushDeniedGuide: "通知权限已被关闭。请前往手机「设置 → 通知 → Antigravity」重新允许通知，再回到这里开启。",
      pushMsgEnabled: "已开启！AI 回复完成或需要确认时，锁屏也会收到提醒。",
      pushMsgTestSent: "已发送测试通知，请查看手机通知栏或锁屏提醒。",
      pushMsgDisabled: "已关闭本机推送提醒。",
      pushErrDenied: "通知权限已被关闭，请在系统设置中重新允许通知。",
      pushErrNotGranted: "未授予通知权限，无法开启推送。",
      pushErrFailed: "操作未能完成，请稍后重试。",
      displayTitle: "语言与界面",
      langLabel: "界面语言",
      langDesc: "同时切换官方界面与增强面板显示语言",
      compactLabel: "紧凑排版",
      compactDesc: "收紧消息与工具记录间距，手机一屏看更多内容",
      catSystem: "系统提示词",
      catTools: "工具定义",
      catMessages: "对话消息",
      catSkills: "技能",
      catRules: "规则",
      catMcp: "MCP 工具",
      catSubagents: "子代理",
      catPlugins: "插件",
      catFree: "剩余空间",
      catOther: "其他"
    },
    "zh-TW": {
      hubTitle: "增強中心",
      hubSubtitle: "帳號額度 · 推送提醒 · 介面設定",
      tabAccounts: "帳號與額度",
      tabSettings: "推送與介面",
      close: "關閉",
      refresh: "重新整理",
      refreshAll: "重新整理全部額度",
      refreshing: "更新中…",
      accountsCount: "已同步 {n} 個帳號",
      noAccountsLoading: "正在讀取帳號與額度…",
      noAccountsEmpty: "尚無額度資訊，請點右上角重新整理",
      currentActive: "目前使用",
      switchBtn: "切換",
      confirmSwitchBtn: "確認切換",
      cancel: "取消",
      reloginRequired: "需桌面重登",
      switchWarn: "切換帳號會重啟電腦端 Antigravity（約 5～10 秒自動重連），請確認目前沒有進行中的長任務。",
      noQuotaCache: "尚無額度快取，請點「重新整理全部額度」取得",
      win5h: "5 小時",
      winWeekly: "每週限額",
      win5hShort: "5小時",
      winWeeklyShort: "週限",
      resetSoon: "即將重置",
      resetMins: "{m} 分鐘後重置",
      resetHours: "{h} 小時後重置",
      resetHoursMins: "{h} 小時 {m} 分後重置",
      resetDays: "{d} 天後重置",
      resetDaysHours: "{d} 天 {h} 小時後重置",
      bannerRefreshing: "正在重新整理全部帳號額度，請稍候…",
      bannerRefreshed: "已更新最新額度資料",
      bannerRefreshFailed: "更新失敗，請稍後再試",
      bannerSwitching: "正在切換至 {email}，電腦端重啟後約 5～10 秒自動重連…",
      bannerAlreadyActive: "目前已經是此帳號",
      bannerSwitchTriggered: "已觸發切換帳號，正在等待電腦端重連…",
      bannerSwitchDone: "已成功切換至 {email}，即將重新載入頁面…",
      bannerSwitchTimeout: "切換指令已送出，請稍後手動重新整理確認。",
      bannerSwitchWaiting: "正在等待電腦端恢復，請稍後重新整理頁面。",
      bannerSwitchFailed: "切換帳號失敗，請稍後再試",
      ctxTitle: "上下文視窗",
      ctxTip: "上下文視窗（點擊查看詳情）",
      ctxUsed: "已使用 {p}%",
      ctxUsedEst: "約已使用 {p}%",
      ctxCompactedEst: "剛完成壓縮（估）",
      ctxCompactedCount: "已壓縮 {n} 次",
      ctxCacheLine: "最近請求快取命中 {p}%（快取 {c} · 新輸入 {i}）",
      ctxNoteCompacted: "剛完成上下文壓縮{delta}，下次傳訊後將自動更新為精確值。",
      ctxNoteExact: "總用量來自最近一次模型真實請求，各分類佔比按估算折算。",
      ctxNoteEstimate: "目前為用戶端估算值，對話生成後將自動同步精確值。",
      quotaTip: "{g} 5 小時剩餘額度（點擊查看詳情）",
      quotaPopTitle: "目前帳號額度",
      quotaPopLoading: "正在取得額度…",
      quotaPopEmpty: "暫無可用額度資料",
      openHubCta: "開啟增強中心 · 切號與設定",
      headerHubLabel: "增強中心：帳號額度、推送提醒與介面設定",
      pushTitle: "訊息推送提醒",
      pushDesc: "AI 回覆完成或需要確認操作時，鎖定畫面也能收到通知，點擊直達對應會話。",
      pushChecking: "檢查中…",
      pushOn: "已開啟",
      pushOnDevices: "已開啟 · {n} 台裝置",
      pushOff: "未開啟",
      pushNeedHomeScreen: "需從主畫面開啟",
      pushDeniedBadge: "權限已關閉",
      pushUnsupportedBadge: "暫不支援",
      pushEnableBtn: "開啟推送提醒",
      pushTestBtn: "發送測試通知",
      pushDisableBtn: "關閉推送",
      pushInsecureGuide: "訊息推送需要透過 HTTPS 安全網址存取才能開啟。",
      pushIosGuide: "請點擊 Safari 底部分享按鈕，選擇「加入主畫面」，再從主畫面圖示開啟即可啟用鎖屏推送。",
      pushUnsupportedGuide: "目前瀏覽器暫不支援背景推送（iPhone 需 iOS 16.4 以上並從主畫面圖示開啟）。",
      pushDeniedGuide: "通知權限已被關閉。請前往手機「設定 → 通知 → Antigravity」重新允許通知後再開啟。",
      pushMsgEnabled: "已開啟！AI 回覆完成或需要確認時，鎖定畫面也會收到提醒。",
      pushMsgTestSent: "已發送測試通知，請查看手機通知列或鎖定畫面。",
      pushMsgDisabled: "已關閉本機推送提醒。",
      pushErrDenied: "通知權限已被關閉，請在系統設定中重新允許通知。",
      pushErrNotGranted: "未授予通知權限，無法開啟推送。",
      pushErrFailed: "操作未能完成，請稍後再試。",
      displayTitle: "語言與介面",
      langLabel: "介面語言",
      langDesc: "同步切換官方介面與增強面板顯示語言",
      compactLabel: "緊湊排版",
      compactDesc: "收緊訊息與工具紀錄間距，手機一螢幕顯示更多內容",
      catSystem: "系統提示詞",
      catTools: "工具定義",
      catMessages: "對話訊息",
      catSkills: "技能",
      catRules: "規則",
      catMcp: "MCP 工具",
      catSubagents: "子代理",
      catPlugins: "外掛",
      catFree: "剩餘空間",
      catOther: "其他"
    },
    "en": {
      hubTitle: "Enhance Hub",
      hubSubtitle: "Accounts · Push Alerts · Display",
      tabAccounts: "Accounts",
      tabSettings: "Push & UI",
      close: "Close",
      refresh: "Refresh",
      refreshAll: "Refresh All",
      refreshing: "Refreshing…",
      accountsCount: "{n} synced account(s)",
      noAccountsLoading: "Loading accounts and quotas…",
      noAccountsEmpty: "No quota data yet. Tap Refresh All to fetch.",
      currentActive: "Active",
      switchBtn: "Switch",
      confirmSwitchBtn: "Confirm",
      cancel: "Cancel",
      reloginRequired: "Re-login on Desktop",
      switchWarn: "Switching restarts Antigravity on your desktop (~5–10s auto-reconnect). Make sure no long task is running.",
      noQuotaCache: "No cached quota yet. Tap Refresh All above.",
      win5h: "5-Hour Limit",
      winWeekly: "Weekly Limit",
      win5hShort: "5h",
      winWeeklyShort: "Week",
      resetSoon: "Resets soon",
      resetMins: "Resets in {m}m",
      resetHours: "Resets in {h}h",
      resetHoursMins: "Resets in {h}h {m}m",
      resetDays: "Resets in {d}d",
      resetDaysHours: "Resets in {d}d {h}h",
      bannerRefreshing: "Refreshing quotas for all accounts…",
      bannerRefreshed: "Quotas updated.",
      bannerRefreshFailed: "Refresh failed. Please try again.",
      bannerSwitching: "Switching to {email}. Waiting ~5–10s for desktop reconnect…",
      bannerAlreadyActive: "Already using this account.",
      bannerSwitchTriggered: "Switch started. Waiting for desktop to reconnect…",
      bannerSwitchDone: "Switched to {email}! Reloading…",
      bannerSwitchTimeout: "Switch sent. Refresh the page shortly to verify.",
      bannerSwitchWaiting: "Waiting for desktop to come back online…",
      bannerSwitchFailed: "Could not switch account. Please try again.",
      ctxTitle: "Context Window",
      ctxTip: "Context window (tap for breakdown)",
      ctxUsed: "{p}% used",
      ctxUsedEst: "~{p}% used",
      ctxCompactedEst: "Compacted (est.)",
      ctxCompactedCount: "Compacted {n}x",
      ctxCacheLine: "Latest cache hit {p}% (cached {c} · new {i})",
      ctxNoteCompacted: "Context just compacted{delta}; exact usage updates on your next message.",
      ctxNoteExact: "Total comes from the latest model request; category shares are apportioned.",
      ctxNoteEstimate: "Client estimate; exact provider usage syncs after the next turn.",
      quotaTip: "{g} 5-hour quota remaining (tap for details)",
      quotaPopTitle: "Current Quota",
      quotaPopLoading: "Fetching quota…",
      quotaPopEmpty: "No quota data available.",
      openHubCta: "Open Enhance Hub · Accounts & Push",
      headerHubLabel: "Enhance Hub: Accounts, Push Alerts & Display",
      pushTitle: "Push Notifications",
      pushDesc: "Get lock-screen alerts when the agent finishes or needs approval. Tap to jump straight into the conversation.",
      pushChecking: "Checking…",
      pushOn: "Enabled",
      pushOnDevices: "Enabled · {n} devices",
      pushOff: "Off",
      pushNeedHomeScreen: "Add to Home Screen",
      pushDeniedBadge: "Blocked",
      pushUnsupportedBadge: "Unavailable",
      pushEnableBtn: "Enable Push Alerts",
      pushTestBtn: "Send Test Alert",
      pushDisableBtn: "Turn Off",
      pushInsecureGuide: "Push notifications require an HTTPS connection.",
      pushIosGuide: "In Safari, tap Share → Add to Home Screen, then open the app from your Home Screen icon to enable lock-screen alerts.",
      pushUnsupportedGuide: "This browser doesn't support background push (iPhone requires iOS 16.4+ opened from the Home Screen).",
      pushDeniedGuide: "Notifications are blocked. Re-enable them in your device's Settings → Notifications → Antigravity, then return here.",
      pushMsgEnabled: "Push alerts enabled! You'll be notified even when your screen is locked.",
      pushMsgTestSent: "Test alert sent. Check your notification center or lock screen.",
      pushMsgDisabled: "Push alerts turned off for this device.",
      pushErrDenied: "Notification permission is blocked in your system settings.",
      pushErrNotGranted: "Notification permission was not granted.",
      pushErrFailed: "Action could not be completed. Please try again.",
      displayTitle: "Language & Display",
      langLabel: "Interface Language",
      langDesc: "Updates both the Antigravity UI and Enhance Hub",
      compactLabel: "Compact Layout",
      compactDesc: "Tighter message and tool spacing for mobile screens",
      catSystem: "System Prompt",
      catTools: "Tools",
      catMessages: "Chat Messages",
      catSkills: "Skills",
      catRules: "Rules",
      catMcp: "MCP Tools",
      catSubagents: "Subagents",
      catPlugins: "Plugins",
      catFree: "Free Space",
      catOther: "Other"
    }
  };

  var currentLang = detectInitialLang();
  var compactEnabled = readFlag(KEY_COMPACT, true);
  var overviewData = null;
  var loadingOverview = false;
  var sheetOpen = false;
  var activeTab = "accounts"; // "accounts" | "settings"
  var confirmSwitchId = "";
  var switchingId = "";
  var statusBanner = null; // { kind: 'ok'|'err'|'info', text: string }
  var listeners = [];
  var contextCache = {}; // conversationId -> { data, fetchedAt }

  function t(key, vars) {
    var dict = STRINGS[currentLang] || STRINGS["zh-CN"];
    var out = dict[key] || STRINGS["en"][key] || key;
    if (vars) {
      for (var k in vars) {
        if (Object.prototype.hasOwnProperty.call(vars, k)) {
          out = out.split("{" + k + "}").join(String(vars[k]));
        }
      }
    }
    return out;
  }

  function notify() {
    listeners.forEach(function (fn) { try { fn(); } catch (e) {} });
    updateHeaderButtonBadge();
    if (sheetOpen) renderSheet();
  }

  // Subscribe to headless Web Push state updates when available
  function bindPushController() {
    if (window.__agyWebPush && !window.__agyPowertoolsPushBound) {
      window.__agyPowertoolsPushBound = true;
      window.__agyWebPush.subscribe(function () { notify(); });
    }
  }
  bindPushController();

  // 2. Refined Theme-Aware CSS (Dark & Light Mode Native)
  var styleEl = document.createElement("style");
  styleEl.id = "agy-pt-mobile-style";
  styleEl.textContent = [
    'html[data-agy-compact] [data-testid="agent-response"]{line-height:1.42}',
    'html[data-agy-compact] [data-testid="agent-response"] :is([data-markdown-root],p,li,pre,code,button,.text-base){line-height:1.42}',
    'html[data-agy-compact] [data-testid="agent-response"] :is(.text-sm,.text-compact){line-height:1.4}',
    'html[data-agy-compact] [data-testid="agent-response"] :is([data-testid="worked-for-collapsible"],[data-testid="tool-group-collapsible"],div.group.min-h-8){min-height:24px;padding-block:2px}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root]{line-height:1.42;gap:0}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root] :is(p,ul,ol,blockquote){margin-block:0}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root] > :not(style) + :not(style){margin-block-start:8px}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root] :is(h1,h2,h3,h4,h5,h6){line-height:1.4;margin-block:12px 0!important}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root] li{margin-block:2px}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root] :is(li,blockquote) > :not(style) + :not(style){margin-block-start:6px}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root] hr{margin-block:12px!important}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root] > :first-child{margin-block-start:0!important}',
    'html[data-agy-compact] [data-testid="agent-response"] [data-markdown-root] > :last-child{margin-block-end:0!important}',
    'html[data-agy-compact] [data-testid="user-input-step"]{padding-top:.7rem;line-height:1.42}',

    /* Composer inline cluster */
    '.agy-pt-composer-group{position:relative;display:inline-flex;align-items:center;gap:2px;flex-shrink:0}',
    '.agy-pt-icon-btn{display:inline-flex;align-items:center;justify-content:center;gap:3px;height:28px;padding:0 6px;border-radius:7px;border:none;background:transparent;color:inherit;font-size:12px;line-height:1;font-variant-numeric:tabular-nums;cursor:pointer;white-space:nowrap;touch-action:manipulation;-webkit-tap-highlight-color:transparent;transition:background-color .15s,color .15s}',
    '.agy-pt-icon-btn:hover,.agy-pt-icon-btn[aria-expanded="true"]{background:rgba(128,128,128,0.16)}',
    '.agy-pt-icon-btn.icon-only{width:28px;padding:0}',
    '@media(max-width:365px){.agy-pt-icon-btn{padding:0 4px;font-size:11px;gap:2px}.agy-pt-icon-btn.icon-only{width:26px}}',
    '.agy-pt-popover{position:absolute;bottom:100%;margin-bottom:8px;z-index:80;border-radius:14px;padding:13px;box-shadow:0 12px 32px rgba(0,0,0,0.36);max-height:72vh;overflow-y:auto;-webkit-overflow-scrolling:touch}',

    /* Native-matching top-right header entry button */
    '#agy-pt-header-btn{position:relative;display:inline-flex;align-items:center;justify-content:center;width:32px;height:32px;border-radius:8px;border:none;background:transparent;color:var(--muted-foreground,#a1a1aa);cursor:pointer;flex-shrink:0;touch-action:manipulation;-webkit-tap-highlight-color:transparent;transition:background-color .15s,color .15s}',
    '#agy-pt-header-btn:hover{background:rgba(128,128,128,0.16);color:var(--foreground,#f4f4f5)}',
    '#agy-pt-header-btn .agy-pt-dot{position:absolute;top:6px;right:6px;width:6px;height:6px;border-radius:50%;background:#22c55e;box-shadow:0 0 0 1.5px var(--background,#0b0b0e);display:none}',
    '#agy-pt-header-btn[data-push-on="1"] .agy-pt-dot{display:block}',

    /* Standalone Enhance Hub Sheet / Modal */
    '@keyframes agyPtFadeIn{from{opacity:0}to{opacity:1}}',
    '@keyframes agyPtSlideUp{from{transform:translateY(20px);opacity:0}to{transform:translateY(0);opacity:1}}',
    '#agy-pt-backdrop{position:fixed;inset:0;z-index:9998;background:rgba(0,0,0,0.56);backdrop-filter:blur(6px);-webkit-backdrop-filter:blur(6px);display:flex;align-items:flex-end;justify-content:center;padding:0;animation:agyPtFadeIn .16s ease-out}',
    '@media(min-width:640px){#agy-pt-backdrop{align-items:center;padding:24px}}',
    '#agy-pt-sheet{width:100%;max-width:468px;max-height:86vh;display:flex;flex-direction:column;background:var(--card,#141419);color:var(--foreground,#f4f4f5);border:1px solid var(--border,rgba(255,255,255,0.12));border-radius:22px 22px 0 0;font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",Roboto,sans-serif;box-shadow:0 -12px 40px rgba(0,0,0,0.48);overflow:hidden;animation:agyPtSlideUp .2s cubic-bezier(.16,1,.3,1)}',
    '@media(min-width:640px){#agy-pt-sheet{border-radius:20px;max-height:82vh;box-shadow:0 24px 64px rgba(0,0,0,0.55)}}',
    '.agy-pt-grabber{width:38px;height:4px;border-radius:999px;background:rgba(128,128,128,0.34);margin:10px auto 2px;flex-shrink:0}',
    '@media(min-width:640px){.agy-pt-grabber{display:none}}',
    '.agy-pt-header{display:flex;align-items:center;justify-content:space-between;gap:10px;padding:12px 18px 10px;flex-shrink:0}',
    '.agy-pt-brand{display:flex;align-items:center;gap:10px;min-width:0}',
    '.agy-pt-brand-icon{width:34px;height:34px;border-radius:10px;display:inline-flex;align-items:center;justify-content:center;background:linear-gradient(135deg,rgba(59,130,246,0.22),rgba(139,92,246,0.22));color:#60a5fa;border:1px solid rgba(96,165,250,0.28);flex-shrink:0}',
    '.agy-pt-title{font-size:16px;font-weight:650;letter-spacing:-0.01em;line-height:1.2}',
    '.agy-pt-subtitle{font-size:11.5px;color:var(--muted-foreground,#9ca3af);margin-top:2px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}',
    '.agy-pt-close-btn{width:30px;height:30px;border-radius:999px;border:1px solid var(--border,rgba(128,128,128,0.22));background:var(--secondary,rgba(128,128,128,0.1));color:var(--muted-foreground,#a1a1aa);display:inline-flex;align-items:center;justify-content:center;cursor:pointer;flex-shrink:0;touch-action:manipulation;transition:background-color .15s,color .15s}',
    '.agy-pt-close-btn:hover{background:rgba(128,128,128,0.22);color:var(--foreground,#f4f4f5)}',

    /* Segmented Tabs */
    '.agy-pt-tabs-wrap{padding:0 18px 12px;flex-shrink:0}',
    '.agy-pt-tabs{display:grid;grid-template-columns:1fr 1fr;gap:4px;padding:4px;border-radius:12px;background:var(--secondary,rgba(128,128,128,0.12));border:1px solid var(--border,rgba(128,128,128,0.14))}',
    '.agy-pt-tab{display:inline-flex;align-items:center;justify-content:center;gap:6px;height:34px;border-radius:9px;border:none;background:transparent;color:var(--muted-foreground,#a1a1aa);font-size:13px;font-weight:500;cursor:pointer;touch-action:manipulation;transition:background-color .16s,color .16s,box-shadow .16s}',
    '.agy-pt-tab.active{background:var(--card,#1e1e26);color:var(--foreground,#fff);font-weight:600;box-shadow:0 1px 4px rgba(0,0,0,0.22)}',
    '.agy-pt-tab-dot{width:6px;height:6px;border-radius:50%;background:#22c55e;flex-shrink:0}',

    /* Scrollable Body */
    '.agy-pt-body{flex:1;overflow-y:auto;-webkit-overflow-scrolling:touch;padding:2px 18px calc(env(safe-area-inset-bottom,0px) + 20px)}',
    '@media(min-width:640px){.agy-pt-body{padding-bottom:20px}}',
    '.agy-pt-toolbar{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:10px}',
    '.agy-pt-meta{font-size:12px;color:var(--muted-foreground,#9ca3af)}',

    /* Buttons */
    '.agy-pt-btn{display:inline-flex;align-items:center;justify-content:center;gap:5px;font-size:12.5px;font-weight:500;padding:7px 12px;border-radius:9px;border:1px solid var(--border,rgba(128,128,128,0.26));background:var(--secondary,rgba(128,128,128,0.1));color:var(--foreground,#f4f4f5);cursor:pointer;touch-action:manipulation;transition:opacity .15s,background-color .15s,transform .1s}',
    '.agy-pt-btn:active{transform:scale(0.98)}',
    '.agy-pt-btn.sm{font-size:12px;padding:5px 10px;border-radius:8px}',
    '.agy-pt-btn.primary{background:#3b82f6;border-color:#3b82f6;color:#fff}',
    '.agy-pt-btn.primary:hover{background:#2563eb;border-color:#2563eb}',
    '.agy-pt-btn.ghost-danger{background:transparent;border-color:rgba(239,68,68,0.34);color:#f87171}',
    '.agy-pt-btn:disabled{opacity:.52;cursor:wait}',

    /* Cards */
    '.agy-pt-card{padding:14px;border-radius:14px;border:1px solid var(--border,rgba(128,128,128,0.18));background:var(--secondary,rgba(128,128,128,0.06));margin-bottom:12px}',
    '.agy-pt-card.active{border-color:rgba(34,197,94,0.42);background:linear-gradient(180deg,rgba(34,197,94,0.08),rgba(34,197,94,0.03))}',
    '.agy-pt-card-head{display:flex;align-items:flex-start;justify-content:space-between;gap:10px;margin-bottom:10px}',
    '.agy-pt-card-title-row{display:flex;align-items:center;gap:10px;min-width:0}',
    '.agy-pt-avatar{width:34px;height:34px;border-radius:10px;display:inline-flex;align-items:center;justify-content:center;font-size:13.5px;font-weight:700;background:rgba(59,130,246,0.16);color:#60a5fa;flex-shrink:0}',
    '.agy-pt-card.active .agy-pt-avatar{background:rgba(34,197,94,0.18);color:#4ade80}',
    '.agy-pt-sec-icon{width:34px;height:34px;border-radius:10px;display:inline-flex;align-items:center;justify-content:center;flex-shrink:0}',
    '.agy-pt-sec-icon.blue{background:rgba(59,130,246,0.16);color:#60a5fa}',
    '.agy-pt-sec-icon.green{background:rgba(34,197,94,0.16);color:#4ade80}',
    '.agy-pt-sec-icon.purple{background:rgba(168,85,247,0.16);color:#c084fc}',
    '.agy-pt-email{font-size:13.5px;font-weight:600;word-break:break-all;line-height:1.3}',
    '.agy-pt-sub{font-size:11.5px;color:var(--muted-foreground,#9ca3af);margin-top:2px;line-height:1.45}',
    '.agy-pt-pill-badge{font-size:11px;font-weight:600;padding:3px 8px;border-radius:999px;white-space:nowrap;flex-shrink:0}',
    '.agy-pt-pill-badge.green{background:rgba(34,197,94,0.16);color:#4ade80}',
    '.agy-pt-pill-badge.amber{background:rgba(245,158,11,0.16);color:#fbbf24}',
    '.agy-pt-pill-badge.muted{background:rgba(128,128,128,0.16);color:var(--muted-foreground,#a1a1aa)}',

    /* Quota bars */
    '.agy-pt-group{padding-top:9px;margin-top:9px;border-top:1px solid var(--border,rgba(128,128,128,0.14))}',
    '.agy-pt-group:first-of-type{margin-top:4px}',
    '.agy-pt-gname{font-size:12px;font-weight:600;margin-bottom:6px;display:flex;align-items:center;justify-content:space-between}',
    '.agy-pt-qitem{margin-top:6px}',
    '.agy-pt-qtop{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:11.5px;margin-bottom:4px;font-variant-numeric:tabular-nums}',
    '.agy-pt-qmeta{display:inline-flex;align-items:center;gap:6px}',
    '.agy-pt-bar-bg{width:100%;height:6px;border-radius:999px;background:rgba(128,128,128,0.18);overflow:hidden}',
    '.agy-pt-bar-fg{height:100%;border-radius:999px;transition:width .25s ease}',

    /* Banners & Callouts */
    '.agy-pt-banner{padding:10px 12px;border-radius:11px;font-size:12.5px;margin-bottom:12px;line-height:1.5}',
    '.agy-pt-banner.ok{background:rgba(34,197,94,0.14);color:#4ade80;border:1px solid rgba(34,197,94,0.24)}',
    '.agy-pt-banner.err{background:rgba(239,68,68,0.14);color:#f87171;border:1px solid rgba(239,68,68,0.24)}',
    '.agy-pt-banner.info{background:rgba(59,130,246,0.14);color:#60a5fa;border:1px solid rgba(59,130,246,0.24)}',
    '.agy-pt-callout{padding:10px 12px;border-radius:10px;font-size:12px;line-height:1.55;margin-top:8px;background:rgba(245,158,11,0.11);color:#fbbf24;border:1px solid rgba(245,158,11,0.24)}',

    /* Settings rows & controls */
    '.agy-pt-setting-row{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:10px 0}',
    '.agy-pt-setting-row + .agy-pt-setting-row{border-top:1px solid var(--border,rgba(128,128,128,0.14))}',
    '.agy-pt-seg{display:inline-flex;padding:3px;border-radius:10px;background:rgba(128,128,128,0.14);border:1px solid var(--border,rgba(128,128,128,0.16));gap:2px;flex-shrink:0}',
    '.agy-pt-seg-btn{border:none;background:transparent;color:var(--muted-foreground,#a1a1aa);font-size:12px;font-weight:500;padding:5px 9px;border-radius:7px;cursor:pointer;touch-action:manipulation;transition:background-color .15s,color .15s}',
    '.agy-pt-seg-btn.active{background:#3b82f6;color:#fff;font-weight:600}',

    /* iOS-style switch */
    '.agy-pt-switch{position:relative;width:44px;height:26px;border-radius:999px;border:none;background:rgba(128,128,128,0.32);cursor:pointer;padding:0;flex-shrink:0;touch-action:manipulation;transition:background-color .18s}',
    '.agy-pt-switch[aria-checked="true"]{background:#3b82f6}',
    '.agy-pt-switch-knob{position:absolute;top:3px;left:3px;width:20px;height:20px;border-radius:50%;background:#fff;box-shadow:0 1px 3px rgba(0,0,0,0.32);transition:transform .18s cubic-bezier(.16,1,.3,1)}',
    '.agy-pt-switch[aria-checked="true"] .agy-pt-switch-knob{transform:translateX(18px)}',

    '.agy-pt-actions{display:flex;flex-wrap:wrap;gap:8px;margin-top:10px}',
    '.agy-pt-footer{text-align:center;font-size:11px;color:var(--muted-foreground,#71717a);opacity:0.75;padding-top:4px}'
  ].join("\n");
  (document.head || document.documentElement).appendChild(styleEl);

  function applyCompact(on) {
    compactEnabled = !!on;
    saveFlag(KEY_COMPACT, compactEnabled);
    if (compactEnabled) document.documentElement.setAttribute("data-agy-compact", "1");
    else document.documentElement.removeAttribute("data-agy-compact");
    notify();
  }
  applyCompact(compactEnabled);

  // 3. Localization Loader (reusing installed agy-powertools/lib/native-i18n.js)
  var i18nLoaded = false;
  function loadI18nScript() {
    if (i18nLoaded) return;
    i18nLoaded = true;
    window.__agyInitialSettings = { enabled: true, language: currentLang };
    try { localStorage.setItem("agy-powertools-language", currentLang); } catch (e) {}
    var s = document.createElement("script");
    s.id = "agy-pt-i18n";
    s.src = "/__agy/powertools/i18n.js";
    s.async = true;
    s.onload = function () {
      if (window.__agyLocalization && typeof window.__agyLocalization.apply === "function") {
        window.__agyLocalization.apply(currentLang, true, true);
      }
    };
    (document.head || document.documentElement).appendChild(s);
  }
  loadI18nScript();

  function applyLang(lang) {
    if (lang !== "zh-CN" && lang !== "zh-TW" && lang !== "en") return;
    currentLang = lang;
    try {
      localStorage.setItem(KEY_LANG, lang);
      localStorage.setItem("agy-powertools-language", lang);
      localStorage.setItem(KEY_LEGACY_ZH, lang === "en" ? "0" : "1");
    } catch (e) {}
    if (window.__agyLocalization && typeof window.__agyLocalization.apply === "function") {
      window.__agyLocalization.apply(lang, true, true);
    } else if (lang !== "en") {
      loadI18nScript();
    }
    notify();
  }

  // 4. API Helpers
  function api(path, opts) {
    return fetch(path, Object.assign({ credentials: "same-origin", cache: "no-store" }, opts || {})).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || ("HTTP " + r.status));
        return d;
      });
    });
  }

  function fetchOverview() {
    if (loadingOverview) return Promise.resolve(overviewData);
    loadingOverview = true;
    notify();
    return api("/__agy/api/powertools/overview").then(function (d) {
      overviewData = d;
      return d;
    }).catch(function () {
      return overviewData;
    }).then(function (d) {
      loadingOverview = false;
      notify();
      return d;
    });
  }

  function fetchContext(convId, fresh) {
    if (!convId) return Promise.resolve(null);
    var url = "/__agy/api/powertools/context?conversationId=" + encodeURIComponent(convId) + (fresh ? "&fresh=1" : "");
    return api(url).then(function (d) {
      if (d && d.available) {
        contextCache[convId] = { data: d, fetchedAt: Date.now() };
      }
      return d;
    }).catch(function () {
      return null;
    });
  }

  function refreshAllQuotas() {
    if (loadingOverview) return;
    loadingOverview = true;
    statusBanner = { kind: "info", text: t("bannerRefreshing") };
    notify();
    api("/__agy/api/powertools/refresh-quotas", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}"
    }).then(function (d) {
      overviewData = d;
      statusBanner = { kind: "ok", text: t("bannerRefreshed") };
    }).catch(function (e) {
      statusBanner = { kind: "err", text: (e && e.message) || t("bannerRefreshFailed") };
    }).then(function () {
      loadingOverview = false;
      notify();
    });
  }

  function performSwitchAccount(acctId, email) {
    switchingId = acctId;
    confirmSwitchId = "";
    statusBanner = { kind: "info", text: t("bannerSwitching", { email: email }) };
    notify();
    api("/__agy/api/powertools/switch-account", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ accountId: acctId })
    }).then(function (res) {
      if (res && res.unchanged) {
        switchingId = "";
        statusBanner = { kind: "ok", text: t("bannerAlreadyActive") };
        notify();
        return;
      }
      statusBanner = { kind: "info", text: t("bannerSwitchTriggered") };
      notify();
      var tries = 0;
      var poll = setInterval(function () {
        tries++;
        api("/__agy/api/powertools/overview").then(function (d) {
          if (d && d.currentEmail && d.currentEmail.toLowerCase() === email.toLowerCase()) {
            clearInterval(poll);
            overviewData = d;
            switchingId = "";
            statusBanner = { kind: "ok", text: t("bannerSwitchDone", { email: email }) };
            notify();
            setTimeout(function () { window.location.reload(); }, 900);
          } else if (tries >= 22) {
            clearInterval(poll);
            switchingId = "";
            if (d) overviewData = d;
            statusBanner = { kind: "info", text: t("bannerSwitchTimeout") };
            notify();
          }
        }).catch(function () {
          if (tries >= 22) {
            clearInterval(poll);
            switchingId = "";
            statusBanner = { kind: "info", text: t("bannerSwitchWaiting") };
            notify();
          }
        });
      }, 2000);
    }).catch(function (e) {
      switchingId = "";
      statusBanner = { kind: "err", text: (e && e.message) || t("bannerSwitchFailed") };
      notify();
    });
  }

  // Formatting & Data Helpers
  function pctColor(frac) {
    if (frac == null) return "#71717a";
    if (frac >= 0.5) return "#22c55e";
    if (frac >= 0.2) return "#f59e0b";
    return "#ef4444";
  }
  function fmtPct(frac) {
    if (frac == null || isNaN(frac)) return "--";
    return Math.round(Math.max(0, Math.min(1, frac)) * 100) + "%";
  }
  function fmtTokens(n) {
    var v = Number(n || 0);
    if (!isFinite(v) || v <= 0) return "0";
    if (v < 1000) return String(Math.round(v));
    if (v < 1000000) {
      var k = (v / 1000).toFixed(1);
      return (k.endsWith(".0") ? k.slice(0, -2) : k) + "K";
    }
    var m = (v / 1000000).toFixed(1);
    return (m.endsWith(".0") ? m.slice(0, -2) : m) + "M";
  }
  function fmtReset(ms) {
    if (!ms || ms <= Date.now()) return "";
    var diffMin = Math.max(1, Math.ceil((ms - Date.now()) / 60000));
    if (diffMin < 2) return t("resetSoon");
    if (diffMin < 60) return t("resetMins", { m: diffMin });
    var hours = Math.floor(diffMin / 60);
    var mins = diffMin % 60;
    if (hours < 24) {
      return mins ? t("resetHoursMins", { h: hours, m: mins }) : t("resetHours", { h: hours });
    }
    var days = Math.floor(hours / 24);
    var remH = hours % 24;
    return remH ? t("resetDaysHours", { d: days, h: remH }) : t("resetDays", { d: days });
  }
  function shortGroupName(name) {
    if (/gemini/i.test(name)) return "Gemini";
    if (/claude|gpt/i.test(name)) return "Claude / GPT";
    return name || "Models";
  }
  function activeGroups() {
    var groups = (overviewData && overviewData.liveGroups) || [];
    if (!groups.length && overviewData && Array.isArray(overviewData.accounts)) {
      for (var i = 0; i < overviewData.accounts.length; i++) {
        if (overviewData.accounts[i].active) {
          groups = overviewData.accounts[i].groups || [];
          break;
        }
      }
    }
    return groups;
  }
  function findBucketByWindow(group, win) {
    var bs = (group && group.buckets) || [];
    for (var i = 0; i < bs.length; i++) {
      if (bs[i].window === win) return bs[i];
    }
    return bs[0] || null;
  }
  function resolveActive5hQuota(modelHint) {
    var groups = activeGroups();
    if (!groups.length) return null;
    var hint = String(modelHint || "");
    if (!hint) {
      try {
        var btn = document.querySelector('[data-testid*="model"], button[aria-label*="Model"], button[aria-label*="模型"]');
        if (btn && btn.textContent) hint = btn.textContent.trim();
      } catch (e) {}
    }
    var targetGroup = null;
    if (/claude|gpt|sonnet|opus|haiku|o3|o4/i.test(hint)) {
      for (var i = 0; i < groups.length; i++) {
        if (/claude|gpt/i.test(groups[i].displayName || "")) { targetGroup = groups[i]; break; }
      }
    } else if (/gemini|neon|flash|pro/i.test(hint)) {
      for (var j = 0; j < groups.length; j++) {
        if (/gemini/i.test(groups[j].displayName || "")) { targetGroup = groups[j]; break; }
      }
    }
    if (!targetGroup) targetGroup = groups[0];
    var bucket = findBucketByWindow(targetGroup, "5h");
    if (!bucket || bucket.remainingFraction == null) return null;
    return {
      groupName: shortGroupName(targetGroup.displayName),
      fraction: bucket.remainingFraction,
      percent: Math.round(Math.max(0, Math.min(1, bucket.remainingFraction)) * 100),
      resetTimeMs: bucket.resetTimeMs || null
    };
  }

  // Context Breakdown Palette & Localized Labels
  var CONTEXT_PALETTE = {
    "System Prompt": "#3b82f6",
    "Tools": "#a855f7",
    "Chat Messages": "#10b981",
    "Skills": "#f59e0b",
    "Rules": "#06b6d4",
    "Mcp Tools": "#6366f1",
    "Subagents": "#f43f5e",
    "Plugins": "#14b8a6"
  };
  var FALLBACK_SWATCHES = ["#3b82f6", "#a855f7", "#10b981", "#f59e0b", "#06b6d4", "#6366f1", "#f43f5e", "#14b8a6"];
  var CATEGORY_KEY = {
    "System Prompt": "catSystem",
    "Tools": "catTools",
    "Chat Messages": "catMessages",
    "Skills": "catSkills",
    "Rules": "catRules",
    "Mcp Tools": "catMcp",
    "Subagents": "catSubagents",
    "Plugins": "catPlugins",
    "Free": "catFree",
    "剩余空间": "catFree"
  };
  function categoryRank(label) {
    if (label === "System Prompt") return 1;
    if (label === "Tools") return 2;
    if (label === "剩余空间" || label === "Free") return 99;
    return 10;
  }
  function categoryColor(c, idx) {
    if (c.key === "free" || c.tone === "free") return "rgba(128,128,128,0.28)";
    return CONTEXT_PALETTE[c.label] || FALLBACK_SWATCHES[idx % FALLBACK_SWATCHES.length];
  }
  function categoryLabel(label) {
    var k = CATEGORY_KEY[label];
    return k ? t(k) : (label || t("catOther"));
  }

  function buildFallbackContext(usage, compacted) {
    if (!usage) return null;
    var used = Number(usage.estimatedTokensUsed || 0);
    var max = Number(usage.maxContextTokens || 0);
    if (!(used > 0 && max > 0)) return null;
    var pct = Number(Math.min(100, (used / max) * 100).toFixed(1));
    var cats = [];
    var groups = Array.isArray(usage.tokenGroups) ? usage.tokenGroups : [];
    for (var i = 0; i < groups.length; i++) {
      var tok = Number(groups[i].numTokens || 0);
      if (tok <= 0) continue;
      cats.push({
        key: "fb-" + i,
        label: groups[i].name || "Other",
        tokens: tok,
        percent: Number(((tok / max) * 100).toFixed(1)),
        tone: "active"
      });
    }
    var freeTok = Math.max(0, max - used);
    cats.push({
      key: "free",
      label: "Free",
      tokens: freeTok,
      percent: Number(((freeTok / max) * 100).toFixed(1)),
      tone: "free"
    });
    return {
      usedTokens: used,
      maxTokens: max,
      usedPercent: pct,
      freePercent: Number(Math.max(0, 100 - pct).toFixed(1)),
      compactedPending: !!compacted,
      compactions: 0,
      source: "client-estimate",
      inputTokens: 0,
      cacheReadTokens: 0,
      categories: cats
    };
  }

  // 5. Powertools-Style Inline Composer Slot
  // Renders inside composer toolbar: [Context Ring] [5h Quota Ring] [Enhance Hub Icon]
  function PowertoolsComposerSlot(props) {
    var R = props.React;
    var h = R.createElement;
    var convId = props.conversationId || "";
    var usage = props.usage || null;
    var compacted = !!props.compacted;
    var lastStep = usage && usage.lastStepIndex != null ? usage.lastStepIndex : -1;
    var estTokens = usage && usage.estimatedTokensUsed != null ? Number(usage.estimatedTokensUsed) : 0;

    var tickSt = R.useState(0);
    var setTick = tickSt[1];
    var ctxSt = R.useState(function () {
      return (convId && contextCache[convId]) ? contextCache[convId].data : null;
    });
    var ptCtx = ctxSt[0], setPtCtx = ctxSt[1];
    var popSt = R.useState(null);
    var popover = popSt[0], setPopover = popSt[1];
    var wrapRef = R.useRef(null);

    R.useEffect(function () {
      var fn = function () { setTick(function (x) { return x + 1; }); };
      listeners.push(fn);
      return function () {
        var idx = listeners.indexOf(fn);
        if (idx >= 0) listeners.splice(idx, 1);
      };
    }, []);

    R.useEffect(function () {
      if (!convId) {
        setPtCtx(null);
        return;
      }
      if (contextCache[convId]) {
        setPtCtx(contextCache[convId].data);
      }
      var alive = true;
      var runFetch = function (fresh) {
        fetchContext(convId, fresh).then(function (d) {
          if (alive && d && d.available) setPtCtx(d);
        });
      };
      var t1 = setTimeout(function () { runFetch(lastStep >= 0); }, lastStep >= 0 ? 250 : 0);
      var t2 = lastStep >= 0 ? setTimeout(function () { runFetch(true); }, 1500) : null;
      return function () {
        alive = false;
        clearTimeout(t1);
        if (t2) clearTimeout(t2);
      };
    }, [convId, lastStep, estTokens, compacted]);

    R.useEffect(function () {
      if (!popover) return;
      var onEvent = function (ev) {
        if (ev.type === "keydown") {
          if (ev.key === "Escape") setPopover(null);
        } else if (wrapRef.current && !wrapRef.current.contains(ev.target)) {
          setPopover(null);
        }
      };
      document.addEventListener("pointerdown", onEvent, true);
      document.addEventListener("keydown", onEvent, true);
      return function () {
        document.removeEventListener("pointerdown", onEvent, true);
        document.removeEventListener("keydown", onEvent, true);
      };
    }, [popover]);

    function togglePopover(kind, desiredWidth) {
      if (popover && popover.kind === kind) {
        setPopover(null);
        return;
      }
      var rect = wrapRef.current ? wrapRef.current.getBoundingClientRect() : { left: 12, right: window.innerWidth - 12 };
      var width = Math.min(desiredWidth, Math.max(240, window.innerWidth - 24));
      var clampedAbsLeft = Math.min(Math.max(12, rect.right - width), window.innerWidth - 12 - width);
      setPopover({ kind: kind, left: clampedAbsLeft - rect.left, width: width });
      if (kind === "context" && convId) {
        fetchContext(convId, true).then(function (d) { if (d && d.available) setPtCtx(d); });
      }
      if (kind === "quota" && !overviewData) {
        fetchOverview();
      }
    }

    var cw = (ptCtx && ptCtx.contextWindow && Number(ptCtx.contextWindow.usedTokens) > 0)
      ? ptCtx.contextWindow
      : buildFallbackContext(usage, compacted);
    var showContext = Boolean(cw && Number(cw.usedTokens) > 0);
    var cwPct = cw && cw.usedPercent != null ? Number(cw.usedPercent) : null;
    var cwColor = cwPct != null && cwPct >= 95 ? "#ef4444" : (cwPct != null && cwPct >= 80 ? "#f59e0b" : undefined);
    var cwPrefix = cw && cw.compactedPending ? "≈" : "";
    var cwLabel = cwPct != null ? (cwPrefix + cwPct + "%") : (cw ? cwPrefix + fmtTokens(cw.usedTokens) : "");
    var ringCirc = 40.84;

    var q5 = resolveActive5hQuota(ptCtx && ptCtx.modelName);
    var q5Color = q5 ? pctColor(q5.fraction) : undefined;

    var renderContextPopover = function () {
      if (!cw) return null;
      var cats = (cw.categories || []).slice().sort(function (a, b) {
        var ra = categoryRank(a.label), rb = categoryRank(b.label);
        if (ra !== rb) return ra - rb;
        return (b.tokens || 0) - (a.tokens || 0);
      });
      var headline = cwPct == null
        ? (cwPrefix + fmtTokens(cw.usedTokens))
        : (cw.compactedPending ? t("ctxUsedEst", { p: cwPct }) : t("ctxUsed", { p: cwPct }));
      var capacity = cw.maxTokens == null
        ? (cwPrefix + fmtTokens(cw.usedTokens))
        : (cwPrefix + fmtTokens(cw.usedTokens) + " / " + fmtTokens(cw.maxTokens));
      var stepIn = Number(cw.inputTokens || 0) + Number(cw.cacheReadTokens || 0);
      var cachePct = stepIn > 0 ? ((Number(cw.cacheReadTokens || 0) / stepIn) * 100).toFixed(1) : null;
      var deltaStr = (cw.preCompactPercent != null && cwPct != null)
        ? (" (" + cw.preCompactPercent + "% → ~" + cwPct + "%)")
        : "";
      var footerNote = cw.compactedPending
        ? t("ctxNoteCompacted", { delta: deltaStr })
        : (cw.source === "provider-usage" ? t("ctxNoteExact") : t("ctxNoteEstimate"));

      return h("div", {
        "data-testid": "agy-pt-context-popover",
        role: "dialog",
        "aria-label": t("ctxTitle"),
        className: "agy-pt-popover agy-overlay surface-glass bg-card text-foreground border border-border text-xs",
        style: { left: popover.left + "px", width: popover.width + "px" }
      },
        h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px", marginBottom: "6px" } },
          h("span", { className: "text-muted-foreground", style: { fontWeight: 500 } }, t("ctxTitle")),
          cw.compactedPending
            ? h("span", { style: { fontSize: "11px", padding: "1px 6px", borderRadius: "9999px", background: "rgba(59,130,246,0.16)", color: "#60a5fa" } }, t("ctxCompactedEst"))
            : (cw.compactions > 0
                ? h("span", { style: { fontSize: "11px", padding: "1px 6px", borderRadius: "9999px", background: "rgba(128,128,128,0.18)", opacity: 0.85 } }, t("ctxCompactedCount", { n: cw.compactions }))
                : (ptCtx && ptCtx.modelName ? h("span", { className: "text-muted-foreground", style: { fontSize: "11px", maxWidth: "155px", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, ptCtx.modelName) : null))
        ),
        h("div", { style: { display: "flex", alignItems: "baseline", justifyContent: "space-between", gap: "8px", marginBottom: "8px", fontVariantNumeric: "tabular-nums" } },
          h("span", { style: { fontSize: "14px", fontWeight: 600 } }, headline),
          h("span", { className: "text-muted-foreground", style: { whiteSpace: "nowrap" } }, capacity)
        ),
        h("div", {
          style: { display: "flex", height: "7px", gap: "1px", borderRadius: "9999px", overflow: "hidden", background: "rgba(128,128,128,0.18)", marginBottom: "10px" }
        }, cats.filter(function (c) { return c.key !== "free" && c.tone !== "free" && (c.percent || 0) > 0; }).map(function (c, i) {
          return h("span", {
            key: c.key || ("seg-" + i),
            style: { width: Math.max(0.5, Number(c.percent || 0)) + "%", background: categoryColor(c, i), height: "100%" }
          });
        })),
        h("div", { style: { display: "flex", flexDirection: "column", gap: "4px", marginBottom: "8px", fontVariantNumeric: "tabular-nums" } },
          cats.map(function (c, i) {
            return h("div", { key: c.key || ("row-" + i), style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px" } },
              h("span", { style: { display: "inline-flex", alignItems: "center", gap: "6px", minWidth: 0 } },
                h("span", { style: { width: "7px", height: "7px", borderRadius: "50%", background: categoryColor(c, i), flexShrink: 0 } }),
                h("span", { style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, categoryLabel(c.label))
              ),
              h("span", { style: { display: "inline-flex", alignItems: "center", gap: "6px", flexShrink: 0 } },
                h("span", { className: "text-muted-foreground" }, fmtTokens(c.tokens)),
                c.percent != null ? h("span", { style: { minWidth: "36px", textAlign: "right", opacity: 0.78 } }, c.percent + "%") : null
              )
            );
          })
        ),
        cachePct != null && h("div", {
          style: { paddingTop: "6px", borderTop: "1px solid rgba(128,128,128,0.18)", marginBottom: "6px", fontSize: "11px", opacity: 0.82, fontVariantNumeric: "tabular-nums" }
        }, t("ctxCacheLine", { p: cachePct, c: fmtTokens(cw.cacheReadTokens), i: fmtTokens(cw.inputTokens) })),
        h("div", { className: "text-muted-foreground", style: { fontSize: "11px", lineHeight: 1.45 } }, footerNote)
      );
    };

    var renderQuotaPopover = function () {
      var groups = activeGroups();
      var curEmail = (overviewData && overviewData.currentEmail) || "";
      var curPlan = (overviewData && overviewData.currentPlan) || "";
      return h("div", {
        "data-testid": "agy-pt-quota-popover",
        role: "dialog",
        "aria-label": t("quotaPopTitle"),
        className: "agy-pt-popover agy-overlay surface-glass bg-card text-foreground border border-border text-xs",
        style: { left: popover.left + "px", width: popover.width + "px" }
      },
        h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px", marginBottom: "4px" } },
          h("span", { style: { fontSize: "13px", fontWeight: 600 } }, t("quotaPopTitle")),
          h("button", {
            type: "button",
            disabled: loadingOverview,
            onClick: function () { fetchOverview(); },
            style: { fontSize: "11px", padding: "2px 7px", borderRadius: "6px", border: "1px solid rgba(128,128,128,0.28)", background: "transparent", color: "inherit", cursor: "pointer", opacity: loadingOverview ? 0.5 : 0.88 }
          }, loadingOverview ? t("refreshing") : t("refresh"))
        ),
        (curEmail || curPlan) && h("div", { className: "text-muted-foreground", style: { fontSize: "11px", marginBottom: "8px", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } },
          [curEmail, curPlan].filter(Boolean).join(" · ")
        ),
        groups.length ? h("div", { style: { display: "flex", flexDirection: "column", gap: "10px", marginBottom: "10px" } },
          groups.map(function (g, gi) {
            var bs = (g.buckets || []).slice().sort(function (a, b) {
              return (a.window === "5h" ? 0 : 1) - (b.window === "5h" ? 0 : 1);
            });
            return h("div", { key: "qg-" + gi, style: { display: "flex", flexDirection: "column", gap: "5px" } },
              h("div", { style: { fontWeight: 600, fontSize: "12px" } }, shortGroupName(g.displayName)),
              bs.map(function (b, bi) {
                var pct = b.remainingFraction != null ? Math.round(Math.max(0, Math.min(1, b.remainingFraction)) * 100) : 0;
                var col = pctColor(b.remainingFraction);
                var resetTxt = fmtReset(b.resetTimeMs);
                return h("div", { key: "qb-" + gi + "-" + bi, style: { display: "flex", flexDirection: "column", gap: "2px", fontVariantNumeric: "tabular-nums" } },
                  h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "6px" } },
                    h("span", { className: "text-muted-foreground" }, b.window === "weekly" ? t("winWeekly") : t("win5h")),
                    h("span", { style: { display: "inline-flex", alignItems: "center", gap: "6px" } },
                      resetTxt ? h("span", { className: "text-muted-foreground", style: { fontSize: "10.5px" } }, resetTxt) : null,
                      h("span", { style: { fontWeight: 600, color: col, minWidth: "32px", textAlign: "right" } }, fmtPct(b.remainingFraction))
                    )
                  ),
                  h("div", { style: { height: "5px", borderRadius: "9999px", background: "rgba(128,128,128,0.18)", overflow: "hidden" } },
                    h("div", { style: { width: pct + "%", height: "100%", borderRadius: "9999px", background: col } })
                  )
                );
              })
            );
          })
        ) : h("div", { className: "text-muted-foreground", style: { padding: "8px 0 10px" } }, loadingOverview ? t("quotaPopLoading") : t("quotaPopEmpty")),
        h("button", {
          type: "button",
          onClick: function () { setPopover(null); openSheet("accounts"); },
          style: { width: "100%", padding: "7px 10px", borderRadius: "8px", border: "none", background: "#3b82f6", color: "#fff", fontSize: "12px", fontWeight: 500, cursor: "pointer" }
        }, t("openHubCta"))
      );
    };

    return h("span", { ref: wrapRef, className: "agy-pt-composer-group", "data-agy-no-translate": "1" },
      // 1. Context Window Ring
      showContext && h("button", {
        type: "button",
        "data-testid": "context-usage-indicator",
        "aria-label": t("ctxTitle") + " " + cwLabel,
        "aria-expanded": popover && popover.kind === "context" ? "true" : "false",
        title: t("ctxTip"),
        className: "agy-pt-icon-btn text-muted-foreground",
        style: cwColor ? { color: cwColor } : undefined,
        onClick: function () { togglePopover("context", 296); }
      },
        h("svg", { width: 15, height: 15, viewBox: "0 0 18 18", "aria-hidden": "true", style: { flexShrink: 0, transform: "rotate(-90deg)" } },
          h("circle", { cx: 9, cy: 9, r: 6.5, fill: "none", stroke: "currentColor", strokeOpacity: 0.22, strokeWidth: 2 }),
          h("circle", {
            cx: 9, cy: 9, r: 6.5, fill: "none", stroke: "currentColor", strokeWidth: 2,
            strokeLinecap: "round",
            strokeDasharray: ringCirc,
            strokeDashoffset: ringCirc * (1 - Math.min(100, Math.max(0, cwPct || 0)) / 100)
          })
        ),
        cwLabel ? h("span", null, cwLabel) : null
      ),

      // 2. 5-Hour Quota Ring
      q5 && h("button", {
        type: "button",
        "data-testid": "agy-pt-quota-trigger",
        "aria-label": t("quotaTip", { g: q5.groupName }) + " " + q5.percent + "%",
        "aria-expanded": popover && popover.kind === "quota" ? "true" : "false",
        title: t("quotaTip", { g: q5.groupName }),
        className: "agy-pt-icon-btn text-muted-foreground",
        style: { color: q5Color },
        onClick: function () { togglePopover("quota", 276); }
      },
        h("svg", { width: 15, height: 15, viewBox: "0 0 18 18", "aria-hidden": "true", style: { flexShrink: 0 } },
          h("circle", { cx: 9, cy: 9, r: 6.5, fill: "none", stroke: "currentColor", strokeOpacity: 0.22, strokeWidth: 1.9 }),
          h("circle", {
            cx: 9, cy: 9, r: 6.5, fill: "none", stroke: "currentColor", strokeWidth: 1.9,
            strokeLinecap: "round",
            strokeDasharray: ringCirc,
            strokeDashoffset: ringCirc * (1 - Math.min(100, Math.max(0, q5.percent)) / 100),
            transform: "rotate(-90 9 9)"
          }),
          h("path", { d: "M9.6 5.5L7.1 9.4H9.1L8.4 12.5L10.9 8.6H8.9Z", fill: "currentColor" })
        ),
        h("span", null, q5.percent + "%")
      ),

      // 3. Standalone Enhance Hub Trigger (right beside Context & Quota)
      h("button", {
        type: "button",
        "data-testid": "agy-pt-account-trigger",
        "aria-label": t("headerHubLabel"),
        title: t("headerHubLabel"),
        className: "agy-pt-icon-btn icon-only text-muted-foreground",
        onClick: function () { setPopover(null); openSheet("accounts"); }
      },
        h("svg", { width: 15, height: 15, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: 1.9, strokeLinecap: "round", strokeLinejoin: "round", "aria-hidden": "true" },
          h("path", { d: "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" }),
          h("circle", { cx: 9, cy: 7, r: 4 }),
          h("path", { d: "M17 11l2 2 4-4" })
        )
      ),

      popover && popover.kind === "context" ? renderContextPopover() : null,
      popover && popover.kind === "quota" ? renderQuotaPopover() : null
    );
  }

  window.__agyPowertoolsComposerSlot = PowertoolsComposerSlot;

  // 6. Native-Matching Top-Right Header Entry Button (accessible on every screen)
  function updateHeaderButtonBadge() {
    var btn = document.getElementById("agy-pt-header-btn");
    if (!btn) return;
    btn.title = t("headerHubLabel");
    btn.setAttribute("aria-label", t("headerHubLabel"));
    var ps = window.__agyWebPush && window.__agyWebPush.getState ? window.__agyWebPush.getState() : null;
    btn.setAttribute("data-push-on", ps && ps.status === "on" ? "1" : "0");
  }

  function findHeaderSettingsButton() {
    var buttons = document.querySelectorAll("button");
    var fallbackSearch = null;
    for (var i = 0; i < buttons.length; i++) {
      var b = buttons[i];
      if (b.id === "agy-pt-header-btn") continue;
      if (b.closest('[role="dialog"], #agy-pt-backdrop, [data-testid="agy-pt-context-popover"], [data-testid="agy-pt-quota-popover"]')) continue;
      var rect = b.getBoundingClientRect ? b.getBoundingClientRect() : null;
      if (!rect || rect.width < 18 || rect.height < 18 || rect.top < -4 || rect.top > 84 || rect.right < window.innerWidth * 0.45) continue;
      var label = ((b.getAttribute("aria-label") || "") + " " + (b.getAttribute("title") || "") + " " + (b.getAttribute("data-testid") || "")).trim();
      if (/\bsettings\b|设置|設定/i.test(label)) return b;
      if (/\bsearch\b|搜索|搜尋/i.test(label)) fallbackSearch = b;
    }
    if (fallbackSearch && fallbackSearch.nextElementSibling && fallbackSearch.nextElementSibling.tagName === "BUTTON") {
      return fallbackSearch.nextElementSibling;
    }
    return fallbackSearch;
  }

  function ensureHeaderButton() {
    if (location.pathname.indexOf("/__agy/") === 0) return;
    var existing = document.getElementById("agy-pt-header-btn");
    if (existing && existing.isConnected) {
      updateHeaderButtonBadge();
      return;
    }
    var anchor = findHeaderSettingsButton();
    if (!anchor || !anchor.parentElement) return;
    var btn = document.createElement("button");
    btn.id = "agy-pt-header-btn";
    btn.type = "button";
    btn.setAttribute("data-agy-no-translate", "1");
    btn.setAttribute("data-testid", "agy-pt-hub-trigger");
    btn.innerHTML =
      '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
      '<path d="M12 3l1.9 4.6L18.5 9.5l-4.6 1.9L12 16l-1.9-4.6L5.5 9.5l4.6-1.9L12 3z"/>' +
      '<path d="M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9L19 15z"/>' +
      "</svg>" +
      '<span class="agy-pt-dot" aria-hidden="true"></span>';
    btn.onclick = function (e) {
      e.stopPropagation();
      openSheet(activeTab);
    };
    anchor.parentElement.insertBefore(btn, anchor);
    updateHeaderButtonBadge();
  }

  // 7. Standalone Multilingual Enhance Hub (Bottom Sheet / Modal)
  var backdropEl = null;
  function esc(s) {
    return String(s || "").replace(/[&<>"']/g, function (ch) {
      return ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[ch];
    });
  }

  function openSheet(tab) {
    bindPushController();
    if (tab === "accounts" || tab === "settings") activeTab = tab;
    sheetOpen = true;
    confirmSwitchId = "";
    renderSheet();
    fetchOverview();
    if (window.__agyWebPush && typeof window.__agyWebPush.refresh === "function") {
      window.__agyWebPush.refresh();
    }
  }
  function closeSheet() {
    sheetOpen = false;
    confirmSwitchId = "";
    if (backdropEl && backdropEl.parentNode) backdropEl.parentNode.removeChild(backdropEl);
    backdropEl = null;
  }

  function pushNoticeText(notice) {
    if (!notice) return "";
    var map = {
      enabled: "pushMsgEnabled",
      test_sent: "pushMsgTestSent",
      disabled: "pushMsgDisabled",
      perm_denied: "pushErrDenied",
      perm_not_granted: "pushErrNotGranted",
      enable_failed: "pushErrFailed",
      test_failed: "pushErrFailed",
      disable_failed: "pushErrFailed"
    };
    var key = map[notice.code];
    return key ? t(key) : t("pushErrFailed");
  }

  function renderAccountsTab() {
    var accts = (overviewData && overviewData.accounts) || [];
    var canSwitch = Boolean(overviewData && overviewData.canSwitch);
    var html = "";

    if (statusBanner && statusBanner.text) {
      html += '<div class="agy-pt-banner ' + esc(statusBanner.kind) + '">' + esc(statusBanner.text) + "</div>";
    }

    html += '<div class="agy-pt-toolbar">';
    html += '<span class="agy-pt-meta">' + esc(accts.length ? t("accountsCount", { n: accts.length }) : "") + "</span>";
    html += '<button type="button" class="agy-pt-btn sm" id="agy-pt-refresh"' + (loadingOverview || switchingId ? " disabled" : "") + ">"
      + '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><polyline points="21 3 21 9 15 9"/></svg>'
      + "<span>" + esc(loadingOverview ? t("refreshing") : t("refreshAll")) + "</span></button>";
    html += "</div>";

    if (!accts.length) {
      html += '<div class="agy-pt-card" style="text-align:center;padding:24px 16px"><div class="agy-pt-sub">'
        + esc(loadingOverview ? t("noAccountsLoading") : t("noAccountsEmpty")) + "</div></div>";
      return html;
    }

    var sorted = accts.slice().sort(function (a, b) {
      if (a.active !== b.active) return a.active ? -1 : 1;
      return 0;
    });

    for (var i = 0; i < sorted.length; i++) {
      var a = sorted[i];
      var display = a.alias ? a.alias : a.email;
      var subLine = a.alias ? [a.email, a.tierName].filter(Boolean).join(" · ") : [a.tierName, a.name].filter(Boolean).join(" · ");
      var initial = (display || "A").trim().charAt(0).toUpperCase();

      html += '<div class="agy-pt-card' + (a.active ? " active" : "") + '">';
      html += '<div class="agy-pt-card-head">';
      html += '<div class="agy-pt-card-title-row">';
      html += '<div class="agy-pt-avatar">' + esc(initial) + "</div>";
      html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(display) + "</div>";
      if (subLine) html += '<div class="agy-pt-sub">' + esc(subLine) + "</div>";
      html += "</div></div>";

      if (a.active) {
        html += '<span class="agy-pt-pill-badge green">' + esc(t("currentActive")) + "</span>";
      } else if (canSwitch && a.id !== "current" && !a.disabled && a.hasCredential && !a.quarantined) {
        if (confirmSwitchId === a.id) {
          html += '<div style="display:flex;gap:6px;flex-shrink:0">'
            + '<button type="button" class="agy-pt-btn sm primary" data-confirm-switch="' + esc(a.id) + '" data-email="' + esc(a.email) + '"' + (switchingId ? " disabled" : "") + ">" + esc(t("confirmSwitchBtn")) + "</button>"
            + '<button type="button" class="agy-pt-btn sm" data-cancel-switch="1">' + esc(t("cancel")) + "</button>"
            + "</div>";
        } else {
          html += '<button type="button" class="agy-pt-btn sm primary" style="flex-shrink:0" data-ask-switch="' + esc(a.id) + '"' + (switchingId ? " disabled" : "") + ">" + esc(t("switchBtn")) + "</button>";
        }
      } else if (!a.hasCredential || a.quarantined) {
        html += '<span class="agy-pt-pill-badge amber">' + esc(t("reloginRequired")) + "</span>";
      }
      html += "</div>";

      if (confirmSwitchId === a.id) {
        html += '<div class="agy-pt-callout" style="margin-top:0;margin-bottom:10px">' + esc(t("switchWarn")) + "</div>";
      }

      var groups = a.groups || [];
      if (!groups.length) {
        html += '<div class="agy-pt-sub">' + esc(t("noQuotaCache")) + "</div>";
      } else {
        for (var gIdx = 0; gIdx < groups.length; gIdx++) {
          var g = groups[gIdx];
          html += '<div class="agy-pt-group"><div class="agy-pt-gname"><span>' + esc(shortGroupName(g.displayName)) + "</span></div>";
          var bs = (g.buckets || []).slice().sort(function (x, y) {
            return (x.window === "5h" ? 0 : 1) - (y.window === "5h" ? 0 : 1);
          });
          for (var bIdx = 0; bIdx < bs.length; bIdx++) {
            var b = bs[bIdx];
            var pct = b.remainingFraction != null ? Math.round(Math.max(0, Math.min(1, b.remainingFraction)) * 100) : 0;
            var col = pctColor(b.remainingFraction);
            var winLabel = b.window === "weekly" ? t("winWeekly") : t("win5h");
            var resetTxt = fmtReset(b.resetTimeMs);
            html += '<div class="agy-pt-qitem">'
              + '<div class="agy-pt-qtop">'
              + '<span style="color:var(--muted-foreground,#9ca3af)">' + esc(winLabel) + "</span>"
              + '<span class="agy-pt-qmeta">'
              + (resetTxt ? '<span style="color:var(--muted-foreground,#9ca3af);font-size:11px">' + esc(resetTxt) + "</span>" : "")
              + '<span style="font-weight:600;color:' + col + ';min-width:34px;text-align:right">' + fmtPct(b.remainingFraction) + "</span>"
              + "</span></div>"
              + '<div class="agy-pt-bar-bg"><div class="agy-pt-bar-fg" style="width:' + pct + "%;background:" + col + '"></div></div>'
              + "</div>";
          }
          html += "</div>";
        }
      }
      html += "</div>";
    }
    return html;
  }

  function renderSettingsTab() {
    var ps = (window.__agyWebPush && window.__agyWebPush.getState) ? window.__agyWebPush.getState() : { status: "unsupported", busy: false, count: 0, notice: null };
    var badgeClass = "muted";
    var badgeText = t("pushChecking");
    if (ps.status === "on") {
      badgeClass = "green";
      badgeText = ps.count > 1 ? t("pushOnDevices", { n: ps.count }) : t("pushOn");
    } else if (ps.status === "off") {
      badgeClass = "muted";
      badgeText = t("pushOff");
    } else if (ps.status === "ios-browser") {
      badgeClass = "amber";
      badgeText = t("pushNeedHomeScreen");
    } else if (ps.status === "denied") {
      badgeClass = "amber";
      badgeText = t("pushDeniedBadge");
    } else if (ps.status === "insecure" || ps.status === "unsupported") {
      badgeClass = "muted";
      badgeText = t("pushUnsupportedBadge");
    }

    var html = "";

    // Card 1: Push Notifications
    html += '<div class="agy-pt-card">';
    html += '<div class="agy-pt-card-head" style="margin-bottom:6px">';
    html += '<div class="agy-pt-card-title-row">';
    html += '<div class="agy-pt-sec-icon ' + (ps.status === "on" ? "green" : "blue") + '">'
      + '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'
      + '<path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/>'
      + '<path d="M13.73 21a2 2 0 0 1-3.46 0"/>'
      + "</svg></div>";
    html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(t("pushTitle")) + "</div></div>";
    html += "</div>";
    html += '<span class="agy-pt-pill-badge ' + badgeClass + '">' + esc(badgeText) + "</span>";
    html += "</div>";
    html += '<div class="agy-pt-sub" style="margin-top:0;margin-bottom:4px">' + esc(t("pushDesc")) + "</div>";

    if (ps.status === "on") {
      html += '<div class="agy-pt-actions">'
        + '<button type="button" class="agy-pt-btn primary" id="agy-pt-push-test"' + (ps.busy ? " disabled" : "") + ">" + esc(t("pushTestBtn")) + "</button>"
        + '<button type="button" class="agy-pt-btn ghost-danger" id="agy-pt-push-disable"' + (ps.busy ? " disabled" : "") + ">" + esc(t("pushDisableBtn")) + "</button>"
        + "</div>";
    } else if (ps.status === "off") {
      html += '<div class="agy-pt-actions">'
        + '<button type="button" class="agy-pt-btn primary" id="agy-pt-push-enable"' + (ps.busy ? " disabled" : "") + ">" + esc(t("pushEnableBtn")) + "</button>"
        + "</div>";
    } else if (ps.status === "ios-browser") {
      html += '<div class="agy-pt-callout">' + esc(t("pushIosGuide")) + "</div>";
    } else if (ps.status === "denied") {
      html += '<div class="agy-pt-callout">' + esc(t("pushDeniedGuide")) + "</div>";
    } else if (ps.status === "insecure") {
      html += '<div class="agy-pt-callout">' + esc(t("pushInsecureGuide")) + "</div>";
    } else if (ps.status === "unsupported") {
      html += '<div class="agy-pt-callout">' + esc(t("pushUnsupportedGuide")) + "</div>";
    }

    if (ps.notice) {
      html += '<div class="agy-pt-banner ' + (ps.notice.kind === "ok" ? "ok" : "err") + '" style="margin-top:10px;margin-bottom:0">'
        + esc(pushNoticeText(ps.notice)) + "</div>";
    }
    html += "</div>";

    // Card 2: Language & Display
    html += '<div class="agy-pt-card">';
    html += '<div class="agy-pt-card-head" style="margin-bottom:4px">';
    html += '<div class="agy-pt-card-title-row">';
    html += '<div class="agy-pt-sec-icon purple">'
      + '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'
      + '<circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/>'
      + '<path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>'
      + "</svg></div>";
    html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(t("displayTitle")) + "</div></div>";
    html += "</div></div>";

    // Language Segmented Control
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(t("langLabel")) + '</div><div class="agy-pt-sub">' + esc(t("langDesc")) + "</div></div>";
    html += '<div class="agy-pt-seg" role="radiogroup" aria-label="' + esc(t("langLabel")) + '">'
      + '<button type="button" class="agy-pt-seg-btn' + (currentLang === "zh-CN" ? " active" : "") + '" data-set-lang="zh-CN">简体</button>'
      + '<button type="button" class="agy-pt-seg-btn' + (currentLang === "zh-TW" ? " active" : "") + '" data-set-lang="zh-TW">繁體</button>'
      + '<button type="button" class="agy-pt-seg-btn' + (currentLang === "en" ? " active" : "") + '" data-set-lang="en">EN</button>'
      + "</div>";
    html += "</div>";

    // Compact Layout Toggle Switch
    html += '<div class="agy-pt-setting-row" style="padding-bottom:2px">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(t("compactLabel")) + '</div><div class="agy-pt-sub">' + esc(t("compactDesc")) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-switch-compact" class="agy-pt-switch" aria-checked="' + (compactEnabled ? "true" : "false") + '" aria-label="' + esc(t("compactLabel")) + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";
    html += "</div>";

    html += '<div class="agy-pt-footer">Antigravity Server Enhanced</div>';
    return html;
  }

  function renderSheet() {
    if (!sheetOpen || !document.body) return;
    if (!backdropEl || !backdropEl.isConnected) {
      backdropEl = document.createElement("div");
      backdropEl.id = "agy-pt-backdrop";
      backdropEl.setAttribute("data-agy-no-translate", "1");
      backdropEl.onclick = function (e) { if (e.target === backdropEl) closeSheet(); };
      document.body.appendChild(backdropEl);
    }

    var ps = (window.__agyWebPush && window.__agyWebPush.getState) ? window.__agyWebPush.getState() : null;
    var pushDot = ps && ps.status === "on" ? '<span class="agy-pt-tab-dot" aria-hidden="true"></span>' : "";

    var html = '<div id="agy-pt-sheet" role="dialog" aria-modal="true" aria-label="' + esc(t("hubTitle")) + '">';
    html += '<div class="agy-pt-grabber" aria-hidden="true"></div>';
    html += '<div class="agy-pt-header">';
    html += '<div class="agy-pt-brand">';
    html += '<div class="agy-pt-brand-icon">'
      + '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'
      + '<path d="M12 3l1.9 4.6L18.5 9.5l-4.6 1.9L12 16l-1.9-4.6L5.5 9.5l4.6-1.9L12 3z"/>'
      + '<path d="M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9L19 15z"/>'
      + "</svg></div>";
    html += '<div style="min-width:0"><div class="agy-pt-title">' + esc(t("hubTitle")) + '</div><div class="agy-pt-subtitle">' + esc(t("hubSubtitle")) + "</div></div>";
    html += "</div>";
    html += '<button type="button" class="agy-pt-close-btn" id="agy-pt-close" aria-label="' + esc(t("close")) + '">'
      + '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>'
      + "</button>";
    html += "</div>";

    html += '<div class="agy-pt-tabs-wrap"><div class="agy-pt-tabs" role="tablist">';
    html += '<button type="button" role="tab" aria-selected="' + (activeTab === "accounts" ? "true" : "false") + '" class="agy-pt-tab' + (activeTab === "accounts" ? " active" : "") + '" data-pt-tab="accounts">' + esc(t("tabAccounts")) + "</button>";
    html += '<button type="button" role="tab" aria-selected="' + (activeTab === "settings" ? "true" : "false") + '" class="agy-pt-tab' + (activeTab === "settings" ? " active" : "") + '" data-pt-tab="settings">' + esc(t("tabSettings")) + pushDot + "</button>";
    html += "</div></div>";

    html += '<div class="agy-pt-body">';
    html += activeTab === "settings" ? renderSettingsTab() : renderAccountsTab();
    html += "</div></div>";

    backdropEl.innerHTML = html;

    var closeBtn = document.getElementById("agy-pt-close");
    if (closeBtn) closeBtn.onclick = closeSheet;

    backdropEl.querySelectorAll("[data-pt-tab]").forEach(function (btn) {
      btn.onclick = function () {
        var next = btn.getAttribute("data-pt-tab");
        if (next && next !== activeTab) {
          activeTab = next;
          confirmSwitchId = "";
          renderSheet();
          if (activeTab === "settings" && window.__agyWebPush) window.__agyWebPush.refresh();
        }
      };
    });

    var refBtn = document.getElementById("agy-pt-refresh");
    if (refBtn) refBtn.onclick = refreshAllQuotas;

    backdropEl.querySelectorAll("[data-ask-switch]").forEach(function (btn) {
      btn.onclick = function () {
        confirmSwitchId = btn.getAttribute("data-ask-switch") || "";
        statusBanner = null;
        renderSheet();
      };
    });
    backdropEl.querySelectorAll("[data-cancel-switch]").forEach(function (btn) {
      btn.onclick = function () {
        confirmSwitchId = "";
        renderSheet();
      };
    });
    backdropEl.querySelectorAll("[data-confirm-switch]").forEach(function (btn) {
      btn.onclick = function () {
        performSwitchAccount(btn.getAttribute("data-confirm-switch"), btn.getAttribute("data-email") || "");
      };
    });

    var pushEnableBtn = document.getElementById("agy-pt-push-enable");
    if (pushEnableBtn && window.__agyWebPush) pushEnableBtn.onclick = function () { window.__agyWebPush.enable(); };
    var pushTestBtn = document.getElementById("agy-pt-push-test");
    if (pushTestBtn && window.__agyWebPush) pushTestBtn.onclick = function () { window.__agyWebPush.sendTest(); };
    var pushDisableBtn = document.getElementById("agy-pt-push-disable");
    if (pushDisableBtn && window.__agyWebPush) pushDisableBtn.onclick = function () { window.__agyWebPush.disable(); };

    backdropEl.querySelectorAll("[data-set-lang]").forEach(function (btn) {
      btn.onclick = function () { applyLang(btn.getAttribute("data-set-lang")); };
    });
    var compactSwitch = document.getElementById("agy-pt-switch-compact");
    if (compactSwitch) compactSwitch.onclick = function () { applyCompact(!compactEnabled); };
  }

  // Escape key closes sheet
  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape" && sheetOpen) closeSheet();
  });

  // Expose helper to open hub programmatically
  window.__agyOpenEnhanceHub = openSheet;

  // Boot & Header Button Observer
  function boot() {
    bindPushController();
    fetchOverview();
    ensureHeaderButton();
    if (typeof MutationObserver === "function" && document.body) {
      var headerObs = new MutationObserver(function () {
        if (!document.getElementById("agy-pt-header-btn")) ensureHeaderButton();
      });
      headerObs.observe(document.body, { childList: true, subtree: true });
    }
    setTimeout(ensureHeaderButton, 600);
    setTimeout(ensureHeaderButton, 1800);
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot, { once: true });
  } else {
    boot();
  }
  setInterval(function () {
    if (!document.hidden && !switchingId) fetchOverview();
  }, 120000);
  document.addEventListener("visibilitychange", function () {
    if (!document.hidden && !switchingId) fetchOverview();
  });
})();
