(function () {
  "use strict";
  if (window.__agyPowertoolsMobileLoaded) return;
  window.__agyPowertoolsMobileLoaded = true;

  var KEY_LANG = "agy_pt_lang";
  var KEY_LEGACY_ZH = "agy_pt_zh";
  var KEY_COMPACT = "agy_pt_compact";
  var KEY_HIDE_CLAUDE = "agy_pt_hide_claude";
  var KEY_SIDEBAR_LIMIT = "agy_pt_sidebar_project_limit";
  var KEY_HIDE_LOCAL_MACHINE = "agy_pt_hide_local_machine";
  var KEY_CONFIRM_ARCHIVE = "agy_pt_confirm_archive";
  var KEY_PINNED_PROJECT = "agy_pt_sidebar_pinned_project";
  var KEY_CENTER_CONVERSATION = "agy_pt_center_conversation";
  var SIDEBAR_LIMIT_OPTIONS = [0, 1, 2, 3, 4, 5, 10, -1];

  var LANGUAGE_LABELS = {
    "zh-CN": "简体中文",
    "zh-TW": "繁體中文",
    "en": "English",
    "ja": "日本語",
    "ko": "한국어",
    "fr": "Français",
    "de": "Deutsch",
    "es": "Español",
    "pt-BR": "Português (Brasil)",
    "ru": "Русский",
    "vi": "Tiếng Việt",
    "tr": "Türkçe",
    "th": "ไทย"
  };
  var SUPPORTED_LANGS = Object.keys(LANGUAGE_LABELS);
  var PACK_LANGS = { fr: 1, ja: 1, ko: 1, de: 1, es: 1, ru: 1, vi: 1, "pt-BR": 1, tr: 1, th: 1 };

  function matchLocale(raw) {
    var tag = String(raw || "").split(/[.@]/)[0].trim().replace(/_/g, "-").toLowerCase();
    if (/^zh(?:-|$)/.test(tag)) return /^zh-(?:hant|tw|hk|mo)(?:-|$)/.test(tag) ? "zh-TW" : "zh-CN";
    var base = tag.split("-")[0];
    if (base === "pt") return "pt-BR";
    return SUPPORTED_LANGS.indexOf(base) >= 0 ? base : "en";
  }

  function detectInitialLang() {
    try {
      var saved = localStorage.getItem(KEY_LANG);
      if (saved && Object.prototype.hasOwnProperty.call(LANGUAGE_LABELS, saved)) return saved;
      var ptSaved = localStorage.getItem("agy-powertools-language");
      if (ptSaved && Object.prototype.hasOwnProperty.call(LANGUAGE_LABELS, ptSaved)) return ptSaved;
      var legacyZh = localStorage.getItem(KEY_LEGACY_ZH);
      if (legacyZh === "0" || legacyZh === "false") return "en";
      if (legacyZh === "1" || legacyZh === "true") return "zh-CN";
    } catch (e) {}
    return matchLocale(navigator.language || "en");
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
      ctxTip: "上下文与会话统计（点击查看详情）",
      ctxTabContext: "上下文",
      ctxTabStats: "会话统计",
      ctxUsed: "已使用 {p}%",
      ctxUsedEst: "约已使用 {p}%",
      ctxCompactedEst: "刚完成压缩（估）",
      ctxCompactedCount: "已压缩 {n} 次",
      ctxCacheLine: "最近请求缓存命中 {p}%（缓存 {c} · 新输入 {i}）",
      ctxCacheReuse: "缓存复用上下文",
      ctxStepNewInput: "本步新增输入",
      ctxSubagentsTitle: "子智能体上下文",
      ctxNoteCompacted: "刚完成上下文压缩{delta}，下次发消息后将自动更新为精确值。",
      ctxNoteExact: "总用量来自最近一次模型真实请求，各分类占比按估算折算。",
      ctxNoteEstimate: "当前为客户端估算值，对话生成后将自动同步精确值。",
      statsTurnsSteps: "轮次 / 步数",
      statsActualModel: "实际模型",
      statsTotalTokens: "累计 Token",
      statsApiCost: "API 参考费用",
      statsSpeedTriple: "速度 (均/峰/近)",
      statsCacheHit: "缓存命中",
      statsModelToolTime: "模型 / 工具用时",
      statsTtft: "首 Token 延迟",
      statsSubSummary: "子智能体汇总",
      statsSubTokens: "子智能体 / 含子总计",
      statsSubReqTools: "请求 / 工具调用",
      statsSubCacheHit: "子智能体缓存命中",
      statsSubCost: "子智能体 / 总费用",
      statsEmpty: "暂无当前会话统计数据",
      statsSubTotalShort: "总",
      statsSubCacheShort: "缓存",
      paceDayOf: "第 {d} / {t} 天",
      paceStarted: "周期刚开始",
      paceSurplus: "结余 +{p}%",
      paceAhead: "超前 {p}%",
      paceSteady: "节奏平稳",
      paceFinalDay: "最后一天剩余 {p}%",
      paceDailyAvg: "后续日均 {p}%/天",
      paceLastsReset: "预计可撑至重置",
      paceEstDays: "预计可撑 {d} 天",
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
      ctxTip: "上下文與會話統計（點擊查看詳情）",
      ctxTabContext: "上下文",
      ctxTabStats: "會話統計",
      ctxUsed: "已使用 {p}%",
      ctxUsedEst: "約已使用 {p}%",
      ctxCompactedEst: "剛完成壓縮（估）",
      ctxCompactedCount: "已壓縮 {n} 次",
      ctxCacheLine: "最近請求快取命中 {p}%（快取 {c} · 新輸入 {i}）",
      ctxCacheReuse: "快取複用上下文",
      ctxStepNewInput: "本步新增輸入",
      ctxSubagentsTitle: "子智慧體上下文",
      ctxNoteCompacted: "剛完成上下文壓縮{delta}，下次傳訊後將自動更新為精確值。",
      ctxNoteExact: "總用量來自最近一次模型真實請求，各分類佔比按估算折算。",
      ctxNoteEstimate: "目前為用戶端估算值，對話生成後將自動同步精確值。",
      statsTurnsSteps: "輪次 / 步數",
      statsActualModel: "實際模型",
      statsTotalTokens: "累計 Token",
      statsApiCost: "API 參考費用",
      statsSpeedTriple: "速度 (均/峰/近)",
      statsCacheHit: "快取命中",
      statsModelToolTime: "模型 / 工具用時",
      statsTtft: "首 Token 延遲",
      statsSubSummary: "子智慧體彙總",
      statsSubTokens: "子智慧體 / 含子總計",
      statsSubReqTools: "請求 / 工具呼叫",
      statsSubCacheHit: "子智慧體快取命中",
      statsSubCost: "子智慧體 / 總費用",
      statsEmpty: "暫無目前會話統計資料",
      statsSubTotalShort: "總",
      statsSubCacheShort: "快取",
      paceDayOf: "第 {d} / {t} 天",
      paceStarted: "週期剛開始",
      paceSurplus: "結餘 +{p}%",
      paceAhead: "超前 {p}%",
      paceSteady: "節奏平穩",
      paceFinalDay: "最後一天剩餘 {p}%",
      paceDailyAvg: "後續日均 {p}%/天",
      paceLastsReset: "預計可撐至重置",
      paceEstDays: "預計可撐 {d} 天",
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
      ctxTip: "Context & session stats (tap for details)",
      ctxTabContext: "Context",
      ctxTabStats: "Session Stats",
      ctxUsed: "{p}% used",
      ctxUsedEst: "~{p}% used",
      ctxCompactedEst: "Compacted (est.)",
      ctxCompactedCount: "Compacted {n}x",
      ctxCacheLine: "Latest cache hit {p}% (cached {c} · new {i})",
      ctxCacheReuse: "Cached context",
      ctxStepNewInput: "New input this step",
      ctxSubagentsTitle: "Subagent Contexts",
      ctxNoteCompacted: "Context just compacted{delta}; exact usage updates on your next message.",
      ctxNoteExact: "Total comes from the latest model request; category shares are apportioned.",
      ctxNoteEstimate: "Client estimate; exact provider usage syncs after the next turn.",
      statsTurnsSteps: "Turns / Steps",
      statsActualModel: "Actual model",
      statsTotalTokens: "Total tokens",
      statsApiCost: "Est. API cost",
      statsSpeedTriple: "Speed (avg/peak/last)",
      statsCacheHit: "Cache hit",
      statsModelToolTime: "Model / Tool time",
      statsTtft: "Avg TTFT",
      statsSubSummary: "Subagents summary",
      statsSubTokens: "Subagents / Combined",
      statsSubReqTools: "Requests / Tools",
      statsSubCacheHit: "Subagent cache hit",
      statsSubCost: "Subagent / Total cost",
      statsEmpty: "No session telemetry yet.",
      statsSubTotalShort: "Tot",
      statsSubCacheShort: "Cache",
      paceDayOf: "Day {d} / {t}",
      paceStarted: "Cycle started",
      paceSurplus: "+{p}% surplus",
      paceAhead: "{p}% ahead",
      paceSteady: "Steady pace",
      paceFinalDay: "Final day: {p}% left",
      paceDailyAvg: "Avg {p}%/day left",
      paceLastsReset: "Lasts until reset",
      paceEstDays: "Est. {d}d left",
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
    },
    "ja": {
      hubTitle: "拡張ハブ",
      hubSubtitle: "アカウント · 通知 · 表示設定",
      tabAccounts: "アカウント",
      tabSettings: "通知と表示",
      close: "閉じる",
      refresh: "更新",
      refreshAll: "すべて更新",
      refreshing: "更新中…",
      accountsCount: "{n} 件のアカウントを同期済み",
      noAccountsLoading: "アカウントと残量を読み込み中…",
      noAccountsEmpty: "残量データがありません。「すべて更新」をタップしてください。",
      currentActive: "使用中",
      switchBtn: "切替",
      confirmSwitchBtn: "切替を確定",
      cancel: "キャンセル",
      reloginRequired: "デスクトップで再ログイン",
      switchWarn: "アカウントを切り替えるとデスクトップ版 Antigravity が再起動します（約 5〜10 秒で自動再接続）。進行中の長いタスクがないかご確認ください。",
      noQuotaCache: "キャッシュがありません。「すべて更新」をタップしてください。",
      win5h: "5時間上限",
      winWeekly: "週間上限",
      win5hShort: "5時間",
      winWeeklyShort: "週間",
      resetSoon: "まもなくリセット",
      resetMins: "{m}分後にリセット",
      resetHours: "{h}時間後にリセット",
      resetHoursMins: "{h}時間{m}分後にリセット",
      resetDays: "{d}日後にリセット",
      resetDaysHours: "{d}日{h}時間後にリセット",
      bannerRefreshing: "全アカウントの残量を更新しています…",
      bannerRefreshed: "最新の残量データに更新しました。",
      bannerRefreshFailed: "更新に失敗しました。しばらくしてからお試しください。",
      bannerSwitching: "{email} に切り替えています。約 5〜10 秒で自動再接続します…",
      bannerAlreadyActive: "すでにこのアカウントを使用中です。",
      bannerSwitchTriggered: "切り替えを開始しました。再接続を待っています…",
      bannerSwitchDone: "{email} に切り替えました。ページを再読み込みします…",
      bannerSwitchTimeout: "切り替えを送信しました。しばらくしてからページを更新してください。",
      bannerSwitchWaiting: "デスクトップの復帰を待っています…",
      bannerSwitchFailed: "アカウントを切り替えられませんでした。",
      ctxTitle: "コンテキストウィンドウ",
      ctxTip: "コンテキストウィンドウ（タップで詳細）",
      ctxUsed: "{p}% 使用中",
      ctxUsedEst: "約 {p}% 使用中",
      ctxCompactedEst: "圧縮直後（推定）",
      ctxCompactedCount: "{n} 回圧縮済み",
      ctxCacheLine: "直近キャッシュ一致率 {p}%（キャッシュ {c} · 新規 {i}）",
      ctxNoteCompacted: "コンテキストを圧縮しました{delta}。次の送信後に正確な値へ更新されます。",
      ctxNoteExact: "総使用量は直近のモデル応答から取得し、内訳は比率で按分しています。",
      ctxNoteEstimate: "クライアント推定値です。次の応答後に正確な値と同期します。",
      quotaTip: "{g} 5時間残量（タップで詳細）",
      quotaPopTitle: "現在の残量",
      quotaPopLoading: "残量を取得中…",
      quotaPopEmpty: "残量データがありません。",
      openHubCta: "拡張ハブを開く · アカウントと通知",
      headerHubLabel: "拡張ハブ：アカウント・通知・表示設定",
      pushTitle: "プッシュ通知",
      pushDesc: "応答完了や確認待ちのときにロック画面へ通知します。タップで該当チャットへ移動します。",
      pushChecking: "確認中…",
      pushOn: "オン",
      pushOnDevices: "オン · {n} 台",
      pushOff: "オフ",
      pushNeedHomeScreen: "ホーム画面に追加が必要",
      pushDeniedBadge: "許可なし",
      pushUnsupportedBadge: "未対応",
      pushEnableBtn: "通知をオンにする",
      pushTestBtn: "テスト通知を送信",
      pushDisableBtn: "通知をオフ",
      pushInsecureGuide: "プッシュ通知を利用するには HTTPS 接続が必要です。",
      pushIosGuide: "Safari の共有ボタンから「ホーム画面に追加」を選び、ホーム画面のアイコンから開くと通知をオンにできます。",
      pushUnsupportedGuide: "このブラウザはバックグラウンド通知に対応していません（iPhone は iOS 16.4 以上でホーム画面から起動してください）。",
      pushDeniedGuide: "通知がブロックされています。端末の「設定 → 通知 → Antigravity」で許可してから再度お試しください。",
      pushMsgEnabled: "通知をオンにしました。ロック中でもお知らせが届きます。",
      pushMsgTestSent: "テスト通知を送信しました。通知センターをご確認ください。",
      pushMsgDisabled: "この端末の通知をオフにしました。",
      pushErrDenied: "システム設定で通知がブロックされています。",
      pushErrNotGranted: "通知の許可が得られませんでした。",
      pushErrFailed: "操作を完了できませんでした。もう一度お試しください。",
      displayTitle: "言語と表示",
      langLabel: "表示言語",
      langDesc: "公式画面と拡張ハブの両方を切り替えます",
      compactLabel: "コンパクト表示",
      compactDesc: "余白を詰めてスマホ画面でより多く表示",
      catSystem: "システム指示",
      catTools: "ツール定義",
      catMessages: "会話履歴",
      catSkills: "スキル",
      catRules: "ルール",
      catMcp: "MCP ツール",
      catSubagents: "サブエージェント",
      catPlugins: "プラグイン",
      catFree: "空き容量",
      catOther: "その他"
    },
    "ko": {
      hubTitle: "확장 허브",
      hubSubtitle: "계정 할당량 · 푸시 알림 · 화면 설정",
      tabAccounts: "계정 및 할당량",
      tabSettings: "알림 및 화면",
      close: "닫기",
      refresh: "새로고침",
      refreshAll: "전체 새로고침",
      refreshing: "새로고침 중…",
      accountsCount: "동기화된 계정 {n}개",
      noAccountsLoading: "계정 및 할당량을 불러오는 중…",
      noAccountsEmpty: "할당량 데이터가 없습니다. 전체 새로고침을 눌러 주세요.",
      currentActive: "사용 중",
      switchBtn: "전환",
      confirmSwitchBtn: "전환 확인",
      cancel: "취소",
      reloginRequired: "데스크톱 재로그인 필요",
      switchWarn: "계정을 전환하면 데스크톱 Antigravity가 재시작됩니다(약 5~10초 후 자동 재연결). 진행 중인 긴 작업이 없는지 확인해 주세요.",
      noQuotaCache: "저장된 할당량이 없습니다. 전체 새로고침을 눌러 주세요.",
      win5h: "5시간 한도",
      winWeekly: "주간 한도",
      win5hShort: "5시간",
      winWeeklyShort: "주간",
      resetSoon: "곧 초기화",
      resetMins: "{m}분 후 초기화",
      resetHours: "{h}시간 후 초기화",
      resetHoursMins: "{h}시간 {m}분 후 초기화",
      resetDays: "{d}일 후 초기화",
      resetDaysHours: "{d}일 {h}시간 후 초기화",
      bannerRefreshing: "모든 계정의 할당량을 새로고침하는 중…",
      bannerRefreshed: "최신 할당량으로 업데이트되었습니다.",
      bannerRefreshFailed: "새로고침에 실패했습니다. 잠시 후 다시 시도해 주세요.",
      bannerSwitching: "{email} 계정으로 전환 중입니다. 약 5~10초 후 자동 재연결됩니다…",
      bannerAlreadyActive: "이미 사용 중인 계정입니다.",
      bannerSwitchTriggered: "계정 전환을 시작했습니다. 데스크톱 재연결 대기 중…",
      bannerSwitchDone: "{email} 계정으로 전환되었습니다. 페이지를 새로고침합니다…",
      bannerSwitchTimeout: "전환 요청을 보냈습니다. 잠시 후 새로고침하여 확인해 주세요.",
      bannerSwitchWaiting: "데스크톱 복구를 기다리는 중…",
      bannerSwitchFailed: "계정을 전환하지 못했습니다.",
      ctxTitle: "컨텍스트 창",
      ctxTip: "컨텍스트 창 (탭하여 상세 보기)",
      ctxUsed: "{p}% 사용 중",
      ctxUsedEst: "약 {p}% 사용 중",
      ctxCompactedEst: "방금 압축됨(추정)",
      ctxCompactedCount: "{n}회 압축됨",
      ctxCacheLine: "최근 캐시 적중률 {p}% (캐시 {c} · 신규 {i})",
      ctxNoteCompacted: "컨텍스트가 방금 압축되었습니다{delta}. 다음 메시지 후 정확한 값으로 갱신됩니다.",
      ctxNoteExact: "총 사용량은 최근 모델 요청 기준이며 항목별 비중은 추정 비율로 계산됩니다.",
      ctxNoteEstimate: "클라이언트 추정치이며 다음 응답 후 정확한 값으로 동기화됩니다.",
      quotaTip: "{g} 5시간 잔여 할당량 (탭하여 상세 보기)",
      quotaPopTitle: "현재 계정 할당량",
      quotaPopLoading: "할당량 불러오는 중…",
      quotaPopEmpty: "사용 가능한 할당량 데이터가 없습니다.",
      openHubCta: "확장 허브 열기 · 계정 및 알림",
      headerHubLabel: "확장 허브: 계정, 푸시 알림 및 화면 설정",
      pushTitle: "푸시 알림",
      pushDesc: "응답이 완료되거나 확인이 필요할 때 잠금 화면으로 알림을 받습니다. 탭하면 해당 대화로 이동합니다.",
      pushChecking: "확인 중…",
      pushOn: "켜짐",
      pushOnDevices: "켜짐 · 기기 {n}대",
      pushOff: "꺼짐",
      pushNeedHomeScreen: "홈 화면에 추가 필요",
      pushDeniedBadge: "차단됨",
      pushUnsupportedBadge: "미지원",
      pushEnableBtn: "푸시 알림 켜기",
      pushTestBtn: "테스트 알림 보내기",
      pushDisableBtn: "알림 끄기",
      pushInsecureGuide: "푸시 알림을 사용하려면 HTTPS 연결이 필요합니다.",
      pushIosGuide: "Safari 하단 공유 버튼을 눌러 '홈 화면에 추가'한 뒤, 홈 화면 아이콘으로 열어 알림을 켜세요.",
      pushUnsupportedGuide: "현재 브라우저에서는 백그라운드 알림을 지원하지 않습니다(iPhone은 iOS 16.4 이상에서 홈 화면 앱으로 실행).",
      pushDeniedGuide: "알림 권한이 꺼져 있습니다. 기기 '설정 → 알림 → Antigravity'에서 허용한 뒤 다시 시도해 주세요.",
      pushMsgEnabled: "푸시 알림이 켜졌습니다. 화면이 잠겨 있어도 알림을 받을 수 있습니다.",
      pushMsgTestSent: "테스트 알림을 보냈습니다. 알림 센터를 확인해 주세요.",
      pushMsgDisabled: "이 기기의 푸시 알림을 껐습니다.",
      pushErrDenied: "시스템 설정에서 알림 권한이 차단되어 있습니다.",
      pushErrNotGranted: "알림 권한이 허용되지 않았습니다.",
      pushErrFailed: "작업을 완료하지 못했습니다. 다시 시도해 주세요.",
      displayTitle: "언어 및 화면",
      langLabel: "인터페이스 언어",
      langDesc: "공식 화면과 확장 허브 언어를 함께 변경합니다",
      compactLabel: "컴팩트 레이아웃",
      compactDesc: "메시지 간격을 줄여 모바일에서 더 많은 내용을 표시",
      catSystem: "시스템 지침",
      catTools: "도구 정의",
      catMessages: "대화 메시지",
      catSkills: "스킬",
      catRules: "규칙",
      catMcp: "MCP 도구",
      catSubagents: "하위 에이전트",
      catPlugins: "플러그인",
      catFree: "남은 공간",
      catOther: "기타"
    },
    "fr": {
      hubTitle: "Centre avancé",
      hubSubtitle: "Comptes · Alertes push · Affichage",
      tabAccounts: "Comptes",
      tabSettings: "Push & UI",
      close: "Fermer",
      refresh: "Actualiser",
      refreshAll: "Tout actualiser",
      refreshing: "Actualisation…",
      accountsCount: "{n} compte(s) synchronisé(s)",
      noAccountsLoading: "Chargement des comptes et quotas…",
      noAccountsEmpty: "Aucun quota disponible. Appuyez sur Tout actualiser.",
      currentActive: "Actif",
      switchBtn: "Changer",
      confirmSwitchBtn: "Confirmer",
      cancel: "Annuler",
      reloginRequired: "Reconnexion requise",
      switchWarn: "Le changement redémarre Antigravity sur l'ordinateur (reconnexion auto en 5–10 s). Vérifiez qu'aucune longue tâche n'est en cours.",
      noQuotaCache: "Aucun quota en cache. Appuyez sur Tout actualiser.",
      win5h: "Limite 5 h",
      winWeekly: "Limite hebdo",
      win5hShort: "5 h",
      winWeeklyShort: "Hebdo",
      resetSoon: "Réinitialisation imminente",
      resetMins: "Réinit. dans {m} min",
      resetHours: "Réinit. dans {h} h",
      resetHoursMins: "Réinit. dans {h} h {m} min",
      resetDays: "Réinit. dans {d} j",
      resetDaysHours: "Réinit. dans {d} j {h} h",
      bannerRefreshing: "Actualisation des quotas de tous les comptes…",
      bannerRefreshed: "Quotas mis à jour.",
      bannerRefreshFailed: "Échec de l'actualisation. Veuillez réessayer.",
      bannerSwitching: "Passage vers {email}. Reconnexion dans ~5–10 s…",
      bannerAlreadyActive: "Ce compte est déjà actif.",
      bannerSwitchTriggered: "Changement lancé. En attente de reconnexion…",
      bannerSwitchDone: "Passé sur {email} ! Rechargement…",
      bannerSwitchTimeout: "Demande envoyée. Actualisez la page dans un instant.",
      bannerSwitchWaiting: "En attente du retour de l'ordinateur…",
      bannerSwitchFailed: "Impossible de changer de compte.",
      ctxTitle: "Fenêtre de contexte",
      ctxTip: "Fenêtre de contexte (appuyer pour les détails)",
      ctxUsed: "{p}% utilisés",
      ctxUsedEst: "~{p}% utilisés",
      ctxCompactedEst: "Compacté (est.)",
      ctxCompactedCount: "Compacté {n}x",
      ctxCacheLine: "Cache récent {p}% (cache {c} · nouveau {i})",
      ctxNoteCompacted: "Contexte compacté{delta} ; la valeur exacte s'actualisera au prochain message.",
      ctxNoteExact: "Total issu de la dernière requête réelle ; répartition estimée par catégorie.",
      ctxNoteEstimate: "Estimation locale ; les valeurs exactes se synchronisent après le tour suivant.",
      quotaTip: "Quota 5 h {g} restant (appuyer pour les détails)",
      quotaPopTitle: "Quota actuel",
      quotaPopLoading: "Chargement du quota…",
      quotaPopEmpty: "Aucune donnée de quota.",
      openHubCta: "Ouvrir le Centre avancé · Comptes & Push",
      headerHubLabel: "Centre avancé : comptes, alertes push et affichage",
      pushTitle: "Notifications push",
      pushDesc: "Recevez des alertes sur l'écran verrouillé lorsqu'une réponse se termine ou attend votre accord.",
      pushChecking: "Vérification…",
      pushOn: "Activé",
      pushOnDevices: "Activé · {n} appareils",
      pushOff: "Désactivé",
      pushNeedHomeScreen: "Ajouter à l'écran d'accueil",
      pushDeniedBadge: "Bloqué",
      pushUnsupportedBadge: "Indisponible",
      pushEnableBtn: "Activer les alertes",
      pushTestBtn: "Envoyer un test",
      pushDisableBtn: "Désactiver",
      pushInsecureGuide: "Les notifications push nécessitent une connexion HTTPS.",
      pushIosGuide: "Dans Safari, touchez Partager → Sur l'écran d'accueil, puis ouvrez l'app depuis son icône pour activer les alertes.",
      pushUnsupportedGuide: "Ce navigateur ne prend pas en charge les notifications en arrière-plan (iPhone : iOS 16.4+ depuis l'écran d'accueil).",
      pushDeniedGuide: "Les notifications sont bloquées. Réactivez-les dans Réglages → Notifications → Antigravity.",
      pushMsgEnabled: "Alertes activées ! Vous serez averti même écran verrouillé.",
      pushMsgTestSent: "Notification de test envoyée.",
      pushMsgDisabled: "Alertes désactivées sur cet appareil.",
      pushErrDenied: "L'autorisation de notification est bloquée dans les réglages.",
      pushErrNotGranted: "Autorisation de notification refusée.",
      pushErrFailed: "Impossible de terminer l'action. Réessayez.",
      displayTitle: "Langue et affichage",
      langLabel: "Langue de l'interface",
      langDesc: "Appliqué à l'interface officielle et au Centre avancé",
      compactLabel: "Mise en page compacte",
      compactDesc: "Espacement réduit pour afficher plus de contenu sur mobile",
      catSystem: "Prompt système",
      catTools: "Outils",
      catMessages: "Messages",
      catSkills: "Compétences",
      catRules: "Règles",
      catMcp: "Outils MCP",
      catSubagents: "Sous-agents",
      catPlugins: "Plugins",
      catFree: "Espace libre",
      catOther: "Autre"
    },
    "de": {
      hubTitle: "Erweiterungs-Hub",
      hubSubtitle: "Konten · Push-Hinweise · Darstellung",
      tabAccounts: "Konten",
      tabSettings: "Push & UI",
      close: "Schließen",
      refresh: "Aktualisieren",
      refreshAll: "Alle aktualisieren",
      refreshing: "Aktualisiere…",
      accountsCount: "{n} synchronisierte(s) Konto(en)",
      noAccountsLoading: "Konten und Kontingente werden geladen…",
      noAccountsEmpty: "Noch keine Kontingentdaten. Tippe auf Alle aktualisieren.",
      currentActive: "Aktiv",
      switchBtn: "Wechseln",
      confirmSwitchBtn: "Bestätigen",
      cancel: "Abbrechen",
      reloginRequired: "Am Desktop neu anmelden",
      switchWarn: "Beim Wechsel startet Antigravity am Desktop neu (~5–10 Sek. automatische Wiederverbindung). Stelle sicher, dass keine lange Aufgabe läuft.",
      noQuotaCache: "Noch kein Cache vorhanden. Tippe auf Alle aktualisieren.",
      win5h: "5-Std.-Limit",
      winWeekly: "Wochenlimit",
      win5hShort: "5 Std.",
      winWeeklyShort: "Woche",
      resetSoon: "Bald zurückgesetzt",
      resetMins: "Reset in {m} Min.",
      resetHours: "Reset in {h} Std.",
      resetHoursMins: "Reset in {h} Std. {m} Min.",
      resetDays: "Reset in {d} T.",
      resetDaysHours: "Reset in {d} T. {h} Std.",
      bannerRefreshing: "Kontingente aller Konten werden aktualisiert…",
      bannerRefreshed: "Kontingente aktualisiert.",
      bannerRefreshFailed: "Aktualisierung fehlgeschlagen. Bitte erneut versuchen.",
      bannerSwitching: "Wechsle zu {email}. Warte ~5–10 Sek. auf Wiederverbindung…",
      bannerAlreadyActive: "Dieses Konto ist bereits aktiv.",
      bannerSwitchTriggered: "Wechsel gestartet. Warte auf Desktop…",
      bannerSwitchDone: "Zu {email} gewechselt! Seite wird neu geladen…",
      bannerSwitchTimeout: "Wechsel gesendet. Bitte kurz neu laden zum Prüfen.",
      bannerSwitchWaiting: "Warte auf Desktop-Wiederverbindung…",
      bannerSwitchFailed: "Kontowechsel fehlgeschlagen.",
      ctxTitle: "Kontextfenster",
      ctxTip: "Kontextfenster (tippen für Details)",
      ctxUsed: "{p}% belegt",
      ctxUsedEst: "~{p}% belegt",
      ctxCompactedEst: "Komprimiert (ca.)",
      ctxCompactedCount: "{n}x komprimiert",
      ctxCacheLine: "Letzte Cache-Trefferquote {p}% (Cache {c} · neu {i})",
      ctxNoteCompacted: "Kontext wurde komprimiert{delta}; exakter Wert folgt nach der nächsten Nachricht.",
      ctxNoteExact: "Gesamtwert aus letzter Modellanfrage; Kategorieanteile anteilig geschätzt.",
      ctxNoteEstimate: "Lokale Schätzung; exakte Werte folgen nach der nächsten Antwort.",
      quotaTip: "{g} 5-Std.-Kontingent übrig (tippen für Details)",
      quotaPopTitle: "Aktuelles Kontingent",
      quotaPopLoading: "Lade Kontingent…",
      quotaPopEmpty: "Keine Kontingentdaten verfügbar.",
      openHubCta: "Hub öffnen · Konten & Push",
      headerHubLabel: "Erweiterungs-Hub: Konten, Push & Darstellung",
      pushTitle: "Push-Benachrichtigungen",
      pushDesc: "Erhalte Sperrbildschirm-Hinweise, wenn eine Antwort fertig ist oder eine Freigabe benötigt wird.",
      pushChecking: "Prüfe…",
      pushOn: "Aktiv",
      pushOnDevices: "Aktiv · {n} Geräte",
      pushOff: "Aus",
      pushNeedHomeScreen: "Zum Home-Bildschirm",
      pushDeniedBadge: "Blockiert",
      pushUnsupportedBadge: "Nicht verfügbar",
      pushEnableBtn: "Benachrichtigungen aktivieren",
      pushTestBtn: "Test senden",
      pushDisableBtn: "Deaktivieren",
      pushInsecureGuide: "Push-Benachrichtigungen erfordern eine HTTPS-Verbindung.",
      pushIosGuide: "Tippe in Safari auf Teilen → Zum Home-Bildschirm und öffne die App über das Symbol, um Push zu aktivieren.",
      pushUnsupportedGuide: "Dieser Browser unterstützt kein Hintergrund-Push (iPhone: iOS 16.4+ über Home-Bildschirm).",
      pushDeniedGuide: "Benachrichtigungen sind blockiert. Erlaube sie unter Einstellungen → Mitteilungen → Antigravity.",
      pushMsgEnabled: "Push aktiviert! Du erhältst Hinweise auch im Sperrbildschirm.",
      pushMsgTestSent: "Test-Benachrichtigung gesendet.",
      pushMsgDisabled: "Push für dieses Gerät deaktiviert.",
      pushErrDenied: "Benachrichtigungen sind in den Systemeinstellungen blockiert.",
      pushErrNotGranted: "Benachrichtigungsberechtigung wurde nicht erteilt.",
      pushErrFailed: "Aktion fehlgeschlagen. Bitte erneut versuchen.",
      displayTitle: "Sprache & Darstellung",
      langLabel: "Oberflächensprache",
      langDesc: "Ändert sowohl die offizielle Oberfläche als auch diesen Hub",
      compactLabel: "Kompaktes Layout",
      compactDesc: "Engere Abstände für mehr Inhalt auf mobilen Bildschirmen",
      catSystem: "System-Prompt",
      catTools: "Werkzeuge",
      catMessages: "Chat-Nachrichten",
      catSkills: "Fähigkeiten",
      catRules: "Regeln",
      catMcp: "MCP-Tools",
      catSubagents: "Sub-Agenten",
      catPlugins: "Plugins",
      catFree: "Freier Platz",
      catOther: "Sonstiges"
    },
    "es": {
      hubTitle: "Centro de mejoras",
      hubSubtitle: "Cuentas · Alertas push · Pantalla",
      tabAccounts: "Cuentas",
      tabSettings: "Push y UI",
      close: "Cerrar",
      refresh: "Actualizar",
      refreshAll: "Actualizar todo",
      refreshing: "Actualizando…",
      accountsCount: "{n} cuenta(s) sincronizada(s)",
      noAccountsLoading: "Cargando cuentas y cuotas…",
      noAccountsEmpty: "Sin datos de cuota. Toca Actualizar todo.",
      currentActive: "Activa",
      switchBtn: "Cambiar",
      confirmSwitchBtn: "Confirmar",
      cancel: "Cancelar",
      reloginRequired: "Inicia sesión en PC",
      switchWarn: "Cambiar reinicia Antigravity en tu equipo (~5–10 s de reconexión). Asegúrate de no tener tareas largas en curso.",
      noQuotaCache: "Sin cuota en caché. Toca Actualizar todo.",
      win5h: "Límite 5 h",
      winWeekly: "Límite semanal",
      win5hShort: "5 h",
      winWeeklyShort: "Sem.",
      resetSoon: "Se reinicia pronto",
      resetMins: "Reinicio en {m} min",
      resetHours: "Reinicio en {h} h",
      resetHoursMins: "Reinicio en {h} h {m} min",
      resetDays: "Reinicio en {d} d",
      resetDaysHours: "Reinicio en {d} d {h} h",
      bannerRefreshing: "Actualizando cuotas de todas las cuentas…",
      bannerRefreshed: "Cuotas actualizadas.",
      bannerRefreshFailed: "Error al actualizar. Inténtalo de nuevo.",
      bannerSwitching: "Cambiando a {email}. Reconectando en ~5–10 s…",
      bannerAlreadyActive: "Esta cuenta ya está activa.",
      bannerSwitchTriggered: "Cambio iniciado. Esperando reconexión…",
      bannerSwitchDone: "¡Cambiado a {email}! Recargando…",
      bannerSwitchTimeout: "Cambio enviado. Recarga la página en unos segundos.",
      bannerSwitchWaiting: "Esperando a que vuelva el escritorio…",
      bannerSwitchFailed: "No se pudo cambiar de cuenta.",
      ctxTitle: "Ventana de contexto",
      ctxTip: "Ventana de contexto (toca para ver el desglose)",
      ctxUsed: "{p}% usado",
      ctxUsedEst: "~{p}% usado",
      ctxCompactedEst: "Compactado (est.)",
      ctxCompactedCount: "Compactado {n}x",
      ctxCacheLine: "Acierto de caché {p}% (caché {c} · nuevo {i})",
      ctxNoteCompacted: "Contexto compactado{delta}; el valor exacto se actualizará en el próximo mensaje.",
      ctxNoteExact: "Total obtenido de la última petición real; reparto estimado por categoría.",
      ctxNoteEstimate: "Estimación local; se sincroniza tras la siguiente respuesta.",
      quotaTip: "Cuota 5 h de {g} restante (toca para detalles)",
      quotaPopTitle: "Cuota actual",
      quotaPopLoading: "Obteniendo cuota…",
      quotaPopEmpty: "Sin datos de cuota disponibles.",
      openHubCta: "Abrir Centro · Cuentas y Push",
      headerHubLabel: "Centro de mejoras: cuentas, alertas push y pantalla",
      pushTitle: "Notificaciones push",
      pushDesc: "Recibe alertas en pantalla bloqueada al terminar una respuesta o requerir confirmación.",
      pushChecking: "Comprobando…",
      pushOn: "Activado",
      pushOnDevices: "Activado · {n} disp.",
      pushOff: "Desactivado",
      pushNeedHomeScreen: "Añadir a inicio",
      pushDeniedBadge: "Bloqueado",
      pushUnsupportedBadge: "No disponible",
      pushEnableBtn: "Activar notificaciones",
      pushTestBtn: "Enviar prueba",
      pushDisableBtn: "Desactivar",
      pushInsecureGuide: "Las notificaciones push requieren una conexión HTTPS.",
      pushIosGuide: "En Safari, toca Compartir → Añadir a pantalla de inicio y ábrela desde el icono para activar alertas.",
      pushUnsupportedGuide: "Este navegador no admite push en segundo plano (en iPhone requiere iOS 16.4+ desde inicio).",
      pushDeniedGuide: "Las notificaciones están bloqueadas. Actívalas en Ajustes → Notificaciones → Antigravity.",
      pushMsgEnabled: "¡Alertas activadas! Recibirás avisos incluso con pantalla bloqueada.",
      pushMsgTestSent: "Notificación de prueba enviada.",
      pushMsgDisabled: "Alertas desactivadas en este dispositivo.",
      pushErrDenied: "El permiso de notificaciones está bloqueado en el sistema.",
      pushErrNotGranted: "No se concedió el permiso de notificaciones.",
      pushErrFailed: "No se pudo completar la acción. Inténtalo de nuevo.",
      displayTitle: "Idioma y pantalla",
      langLabel: "Idioma de la interfaz",
      langDesc: "Cambia tanto la interfaz oficial como este panel",
      compactLabel: "Diseño compacto",
      compactDesc: "Reduce el espaciado para ver más en pantalla móvil",
      catSystem: "Prompt del sistema",
      catTools: "Herramientas",
      catMessages: "Mensajes",
      catSkills: "Habilidades",
      catRules: "Reglas",
      catMcp: "Herramientas MCP",
      catSubagents: "Subagentes",
      catPlugins: "Plugins",
      catFree: "Espacio libre",
      catOther: "Otro"
    },
    "pt-BR": {
      hubTitle: "Central de melhorias",
      hubSubtitle: "Contas · Alertas push · Tela",
      tabAccounts: "Contas",
      tabSettings: "Push e UI",
      close: "Fechar",
      refresh: "Atualizar",
      refreshAll: "Atualizar tudo",
      refreshing: "Atualizando…",
      accountsCount: "{n} conta(s) sincronizada(s)",
      noAccountsLoading: "Carregando contas e cotas…",
      noAccountsEmpty: "Sem dados de cota. Toque em Atualizar tudo.",
      currentActive: "Ativa",
      switchBtn: "Trocar",
      confirmSwitchBtn: "Confirmar",
      cancel: "Cancelar",
      reloginRequired: "Refazer login no PC",
      switchWarn: "A troca reinicia o Antigravity no computador (~5–10 s para reconectar). Verifique se não há tarefas longas rodando.",
      noQuotaCache: "Sem cache de cota. Toque em Atualizar tudo.",
      win5h: "Limite de 5 h",
      winWeekly: "Limite semanal",
      win5hShort: "5 h",
      winWeeklyShort: "Sem.",
      resetSoon: "Reinicia em breve",
      resetMins: "Reinicia em {m} min",
      resetHours: "Reinicia em {h} h",
      resetHoursMins: "Reinicia em {h} h {m} min",
      resetDays: "Reinicia em {d} d",
      resetDaysHours: "Reinicia em {d} d {h} h",
      bannerRefreshing: "Atualizando cotas de todas as contas…",
      bannerRefreshed: "Cotas atualizadas.",
      bannerRefreshFailed: "Falha ao atualizar. Tente novamente.",
      bannerSwitching: "Trocando para {email}. Reconectando em ~5–10 s…",
      bannerAlreadyActive: "Esta conta já está em uso.",
      bannerSwitchTriggered: "Troca iniciada. Aguardando reconexão…",
      bannerSwitchDone: "Trocado para {email}! Recarregando…",
      bannerSwitchTimeout: "Troca enviada. Atualize a página em instantes.",
      bannerSwitchWaiting: "Aguardando o desktop voltar…",
      bannerSwitchFailed: "Não foi possível trocar de conta.",
      ctxTitle: "Janela de contexto",
      ctxTip: "Janela de contexto (toque para detalhes)",
      ctxUsed: "{p}% usado",
      ctxUsedEst: "~{p}% usado",
      ctxCompactedEst: "Compactado (est.)",
      ctxCompactedCount: "Compactado {n}x",
      ctxCacheLine: "Cache recente {p}% (cache {c} · novo {i})",
      ctxNoteCompacted: "Contexto compactado{delta}; o valor exato atualiza na próxima mensagem.",
      ctxNoteExact: "Total da última requisição real; categorias estimadas proporcionalmente.",
      ctxNoteEstimate: "Estimativa local; sincroniza o valor exato na próxima resposta.",
      quotaTip: "Cota de 5 h ({g}) restante (toque para detalhes)",
      quotaPopTitle: "Cota atual",
      quotaPopLoading: "Buscando cota…",
      quotaPopEmpty: "Nenhum dado de cota disponível.",
      openHubCta: "Abrir Central · Contas e Push",
      headerHubLabel: "Central de melhorias: contas, alertas push e tela",
      pushTitle: "Notificações push",
      pushDesc: "Receba alertas na tela bloqueada quando o agente terminar ou precisar de aprovação.",
      pushChecking: "Verificando…",
      pushOn: "Ativado",
      pushOnDevices: "Ativado · {n} disp.",
      pushOff: "Desativado",
      pushNeedHomeScreen: "Adicionar à Tela Inicial",
      pushDeniedBadge: "Bloqueado",
      pushUnsupportedBadge: "Indisponível",
      pushEnableBtn: "Ativar notificações",
      pushTestBtn: "Enviar teste",
      pushDisableBtn: "Desativar",
      pushInsecureGuide: "As notificações push exigem conexão HTTPS.",
      pushIosGuide: "No Safari, toque em Compartilhar → Adicionar à Tela de Início e abra pelo ícone para ativar alertas.",
      pushUnsupportedGuide: "Este navegador não suporta push em segundo plano (iPhone exige iOS 16.4+ pela Tela Inicial).",
      pushDeniedGuide: "Notificações bloqueadas. Ative em Ajustes → Notificações → Antigravity.",
      pushMsgEnabled: "Alertas ativados! Você será avisado mesmo com a tela bloqueada.",
      pushMsgTestSent: "Notificação de teste enviada.",
      pushMsgDisabled: "Alertas desativados neste dispositivo.",
      pushErrDenied: "Permissão de notificação bloqueada nas configurações do sistema.",
      pushErrNotGranted: "Permissão de notificação não concedida.",
      pushErrFailed: "Não foi possível concluir. Tente novamente.",
      displayTitle: "Idioma e tela",
      langLabel: "Idioma da interface",
      langDesc: "Atualiza a interface oficial e esta central",
      compactLabel: "Layout compacto",
      compactDesc: "Espaçamento reduzido para caber mais na tela do celular",
      catSystem: "Prompt do sistema",
      catTools: "Ferramentas",
      catMessages: "Mensagens",
      catSkills: "Habilidades",
      catRules: "Regras",
      catMcp: "Ferramentas MCP",
      catSubagents: "Subagentes",
      catPlugins: "Plugins",
      catFree: "Espaço livre",
      catOther: "Outro"
    },
    "ru": {
      hubTitle: "Центр улучшений",
      hubSubtitle: "Аккаунты · Push-уведомления · Вид",
      tabAccounts: "Аккаунты",
      tabSettings: "Push и вид",
      close: "Закрыть",
      refresh: "Обновить",
      refreshAll: "Обновить все",
      refreshing: "Обновление…",
      accountsCount: "Синхронизировано аккаунтов: {n}",
      noAccountsLoading: "Загрузка аккаунтов и квот…",
      noAccountsEmpty: "Нет данных о квотах. Нажмите «Обновить все».",
      currentActive: "Активный",
      switchBtn: "Переключить",
      confirmSwitchBtn: "Подтвердить",
      cancel: "Отмена",
      reloginRequired: "Войти на ПК",
      switchWarn: "Переключение перезапустит Antigravity на компьютере (автопереподключение за 5–10 сек). Убедитесь, что нет долгих задач.",
      noQuotaCache: "Нет сохранённых квот. Нажмите «Обновить все».",
      win5h: "Лимит 5 ч",
      winWeekly: "Недельный лимит",
      win5hShort: "5 ч",
      winWeeklyShort: "Нед.",
      resetSoon: "Скоро сброс",
      resetMins: "Сброс через {m} мин",
      resetHours: "Сброс через {h} ч",
      resetHoursMins: "Сброс через {h} ч {m} мин",
      resetDays: "Сброс через {d} дн",
      resetDaysHours: "Сброс через {d} дн {h} ч",
      bannerRefreshing: "Обновляем квоты для всех аккаунтов…",
      bannerRefreshed: "Квоты обновлены.",
      bannerRefreshFailed: "Не удалось обновить. Попробуйте ещё раз.",
      bannerSwitching: "Переключение на {email}. Переподключение через ~5–10 сек…",
      bannerAlreadyActive: "Этот аккаунт уже используется.",
      bannerSwitchTriggered: "Переключение запущено. Ждём переподключения…",
      bannerSwitchDone: "Переключено на {email}! Обновляем страницу…",
      bannerSwitchTimeout: "Команда отправлена. Обновите страницу чуть позже.",
      bannerSwitchWaiting: "Ожидание восстановления подключения…",
      bannerSwitchFailed: "Не удалось переключить аккаунт.",
      ctxTitle: "Окно контекста",
      ctxTip: "Окно контекста (нажмите для подробностей)",
      ctxUsed: "Занято {p}%",
      ctxUsedEst: "Около {p}%",
      ctxCompactedEst: "Сжато (оценка)",
      ctxCompactedCount: "Сжато {n} раз",
      ctxCacheLine: "Попадание в кэш {p}% (кэш {c} · новое {i})",
      ctxNoteCompacted: "Контекст только что сжат{delta}; точное значение обновится после следующего сообщения.",
      ctxNoteExact: "Итого из последнего запроса модели; доли категорий рассчитаны пропорционально.",
      ctxNoteEstimate: "Локальная оценка; точные данные появятся после следующего ответа.",
      quotaTip: "Остаток 5 ч квоты {g} (нажмите для деталей)",
      quotaPopTitle: "Текущая квота",
      quotaPopLoading: "Загрузка квоты…",
      quotaPopEmpty: "Нет данных о квоте.",
      openHubCta: "Открыть центр · Аккаунты и Push",
      headerHubLabel: "Центр улучшений: аккаунты, уведомления и вид",
      pushTitle: "Push-уведомления",
      pushDesc: "Уведомления на экране блокировки при завершении ответа или запросе подтверждения.",
      pushChecking: "Проверка…",
      pushOn: "Включено",
      pushOnDevices: "Вкл · {n} устр.",
      pushOff: "Выключено",
      pushNeedHomeScreen: "На экран «Домой»",
      pushDeniedBadge: "Запрещено",
      pushUnsupportedBadge: "Недоступно",
      pushEnableBtn: "Включить уведомления",
      pushTestBtn: "Отправить тест",
      pushDisableBtn: "Выключить",
      pushInsecureGuide: "Для push-уведомлений требуется HTTPS-соединение.",
      pushIosGuide: "В Safari нажмите «Поделиться» → «На экран „Домой“», затем откройте приложение с главного экрана.",
      pushUnsupportedGuide: "Браузер не поддерживает фоновые уведомления (на iPhone нужна iOS 16.4+ с главного экрана).",
      pushDeniedGuide: "Уведомления запрещены. Разрешите их в Настройки → Уведомления → Antigravity.",
      pushMsgEnabled: "Уведомления включены! Они будут приходить даже на заблокированный экран.",
      pushMsgTestSent: "Тестовое уведомление отправлено.",
      pushMsgDisabled: "Уведомления отключены на этом устройстве.",
      pushErrDenied: "Доступ к уведомлениям заблокирован в настройках системы.",
      pushErrNotGranted: "Разрешение на уведомления не выдано.",
      pushErrFailed: "Не удалось выполнить действие. Попробуйте снова.",
      displayTitle: "Язык и интерфейс",
      langLabel: "Язык интерфейса",
      langDesc: "Переключает официальный интерфейс и этот центр",
      compactLabel: "Компактный режим",
      compactDesc: "Плотные отступы, чтобы на телефоне помещалось больше текста",
      catSystem: "Системный промпт",
      catTools: "Инструменты",
      catMessages: "Сообщения",
      catSkills: "Навыки",
      catRules: "Правила",
      catMcp: "MCP-инструменты",
      catSubagents: "Субагенты",
      catPlugins: "Плагины",
      catFree: "Свободно",
      catOther: "Другое"
    },
    "vi": {
      hubTitle: "Trung tâm tiện ích",
      hubSubtitle: "Tài khoản · Thông báo đẩy · Giao diện",
      tabAccounts: "Tài khoản",
      tabSettings: "Thông báo & UI",
      close: "Đóng",
      refresh: "Làm mới",
      refreshAll: "Làm mới tất cả",
      refreshing: "Đang làm mới…",
      accountsCount: "Đã đồng bộ {n} tài khoản",
      noAccountsLoading: "Đang tải tài khoản và hạn mức…",
      noAccountsEmpty: "Chưa có dữ liệu hạn mức. Nhấn Làm mới tất cả.",
      currentActive: "Đang dùng",
      switchBtn: "Chuyển",
      confirmSwitchBtn: "Xác nhận",
      cancel: "Hủy",
      reloginRequired: "Đăng nhập lại trên máy tính",
      switchWarn: "Chuyển tài khoản sẽ khởi động lại Antigravity trên máy tính (tự kết nối lại sau ~5–10 giây). Đảm bảo không có tác vụ dài đang chạy.",
      noQuotaCache: "Chưa có bộ nhớ đệm hạn mức. Nhấn Làm mới tất cả.",
      win5h: "Giới hạn 5 giờ",
      winWeekly: "Giới hạn tuần",
      win5hShort: "5 giờ",
      winWeeklyShort: "Tuần",
      resetSoon: "Sắp đặt lại",
      resetMins: "Đặt lại sau {m} phút",
      resetHours: "Đặt lại sau {h} giờ",
      resetHoursMins: "Đặt lại sau {h} giờ {m} phút",
      resetDays: "Đặt lại sau {d} ngày",
      resetDaysHours: "Đặt lại sau {d} ngày {h} giờ",
      bannerRefreshing: "Đang cập nhật hạn mức tất cả tài khoản…",
      bannerRefreshed: "Đã cập nhật hạn mức mới nhất.",
      bannerRefreshFailed: "Làm mới thất bại. Vui lòng thử lại.",
      bannerSwitching: "Đang chuyển sang {email}. Tự kết nối lại sau ~5–10 giây…",
      bannerAlreadyActive: "Đang sử dụng tài khoản này.",
      bannerSwitchTriggered: "Đã bắt đầu chuyển tài khoản. Đang chờ kết nối lại…",
      bannerSwitchDone: "Đã chuyển sang {email}! Đang tải lại…",
      bannerSwitchTimeout: "Đã gửi yêu cầu chuyển. Hãy tải lại trang sau giây lát.",
      bannerSwitchWaiting: "Đang chờ máy tính khôi phục kết nối…",
      bannerSwitchFailed: "Không thể chuyển tài khoản.",
      ctxTitle: "Cửa sổ ngữ cảnh",
      ctxTip: "Cửa sổ ngữ cảnh (chạm để xem chi tiết)",
      ctxUsed: "Đã dùng {p}%",
      ctxUsedEst: "Khoảng {p}%",
      ctxCompactedEst: "Vừa nén (ước tính)",
      ctxCompactedCount: "Đã nén {n} lần",
      ctxCacheLine: "Tỷ lệ dùng cache gần nhất {p}% (cache {c} · mới {i})",
      ctxNoteCompacted: "Ngữ cảnh vừa được nén{delta}; số liệu chính xác sẽ cập nhật sau tin nhắn tiếp theo.",
      ctxNoteExact: "Tổng lấy từ lần gọi mô hình gần nhất; tỷ lệ từng mục được ước tính.",
      ctxNoteEstimate: "Ước tính phía máy khách; đồng bộ số chính xác sau lượt kế tiếp.",
      quotaTip: "Hạn mức 5 giờ của {g} còn lại (chạm để xem)",
      quotaPopTitle: "Hạn mức hiện tại",
      quotaPopLoading: "Đang tải hạn mức…",
      quotaPopEmpty: "Không có dữ liệu hạn mức.",
      openHubCta: "Mở Trung tâm · Tài khoản & Thông báo",
      headerHubLabel: "Trung tâm tiện ích: tài khoản, thông báo và giao diện",
      pushTitle: "Thông báo đẩy",
      pushDesc: "Nhận cảnh báo ngay trên màn hình khóa khi AI trả lời xong hoặc cần bạn xác nhận.",
      pushChecking: "Đang kiểm tra…",
      pushOn: "Đã bật",
      pushOnDevices: "Đã bật · {n} thiết bị",
      pushOff: "Đang tắt",
      pushNeedHomeScreen: "Thêm vào Màn hình chính",
      pushDeniedBadge: "Đã chặn",
      pushUnsupportedBadge: "Không hỗ trợ",
      pushEnableBtn: "Bật thông báo đẩy",
      pushTestBtn: "Gửi thông báo thử",
      pushDisableBtn: "Tắt thông báo",
      pushInsecureGuide: "Thông báo đẩy yêu cầu kết nối HTTPS.",
      pushIosGuide: "Trong Safari, chạm Chia sẻ → Thêm vào MH chính, sau đó mở ứng dụng từ biểu tượng trên màn hình chính để bật thông báo.",
      pushUnsupportedGuide: "Trình duyệt này không hỗ trợ thông báo nền (iPhone cần iOS 16.4+ mở từ Màn hình chính).",
      pushDeniedGuide: "Quyền thông báo đang bị chặn. Hãy bật lại trong Cài đặt → Thông báo → Antigravity.",
      pushMsgEnabled: "Đã bật thông báo! Bạn sẽ nhận tin ngay cả khi khóa màn hình.",
      pushMsgTestSent: "Đã gửi thông báo thử nghiệm.",
      pushMsgDisabled: "Đã tắt thông báo trên thiết bị này.",
      pushErrDenied: "Quyền thông báo đang bị chặn trong cài đặt hệ thống.",
      pushErrNotGranted: "Chưa được cấp quyền thông báo.",
      pushErrFailed: "Không thể hoàn tất thao tác. Vui lòng thử lại.",
      displayTitle: "Ngôn ngữ & Giao diện",
      langLabel: "Ngôn ngữ hiển thị",
      langDesc: "Đổi đồng thời giao diện chính và Trung tâm tiện ích",
      compactLabel: "Bố cục gọn",
      compactDesc: "Thu gọn khoảng cách để xem nhiều nội dung hơn trên điện thoại",
      catSystem: "Lời nhắc hệ thống",
      catTools: "Công cụ",
      catMessages: "Tin nhắn",
      catSkills: "Kỹ năng",
      catRules: "Quy tắc",
      catMcp: "Công cụ MCP",
      catSubagents: "Tác nhân con",
      catPlugins: "Tiện ích mở rộng",
      catFree: "Còn trống",
      catOther: "Khác"
    },
    "tr": {
      hubTitle: "Geliştirme Merkezi",
      hubSubtitle: "Hesaplar · Anlık Bildirim · Görünüm",
      tabAccounts: "Hesaplar",
      tabSettings: "Bildirim & UI",
      close: "Kapat",
      refresh: "Yenile",
      refreshAll: "Tümünü yenile",
      refreshing: "Yenileniyor…",
      accountsCount: "{n} eşitlenmiş hesap",
      noAccountsLoading: "Hesaplar ve kotalar yükleniyor…",
      noAccountsEmpty: "Kota verisi yok. Tümünü yenile'ye dokunun.",
      currentActive: "Aktif",
      switchBtn: "Değiştir",
      confirmSwitchBtn: "Onayla",
      cancel: "İptal",
      reloginRequired: "Masaüstünde giriş yapın",
      switchWarn: "Hesap değişikliği masaüstündeki Antigravity'yi yeniden başlatır (~5–10 sn içinde otomatik bağlanır). Uzun bir görevin çalışmadığından emin olun.",
      noQuotaCache: "Önbellekte kota yok. Tümünü yenile'ye dokunun.",
      win5h: "5 saatlik sınır",
      winWeekly: "Haftalık sınır",
      win5hShort: "5 sa",
      winWeeklyShort: "Haftalık",
      resetSoon: "Yakında sıfırlanır",
      resetMins: "{m} dk sonra sıfırlanır",
      resetHours: "{h} sa sonra sıfırlanır",
      resetHoursMins: "{h} sa {m} dk sonra sıfırlanır",
      resetDays: "{d} gün sonra sıfırlanır",
      resetDaysHours: "{d} gün {h} sa sonra sıfırlanır",
      bannerRefreshing: "Tüm hesap kotaları yenileniyor…",
      bannerRefreshed: "Kotalar güncellendi.",
      bannerRefreshFailed: "Yenileme başarısız. Lütfen tekrar deneyin.",
      bannerSwitching: "{email} hesabına geçiliyor. ~5–10 sn içinde yeniden bağlanılacak…",
      bannerAlreadyActive: "Bu hesap zaten aktif.",
      bannerSwitchTriggered: "Geçiş başlatıldı. Masaüstü bekleniyor…",
      bannerSwitchDone: "{email} hesabına geçildi! Sayfa yenileniyor…",
      bannerSwitchTimeout: "İstek gönderildi. Birazdan sayfayı yenileyip kontrol edin.",
      bannerSwitchWaiting: "Masaüstünün geri dönmesi bekleniyor…",
      bannerSwitchFailed: "Hesap değiştirilemedi.",
      ctxTitle: "Bağlam Penceresi",
      ctxTip: "Bağlam penceresi (ayrıntılar için dokunun)",
      ctxUsed: "%{p} kullanıldı",
      ctxUsedEst: "~%{p} kullanıldı",
      ctxCompactedEst: "Sıkıştırıldı (tahmini)",
      ctxCompactedCount: "{n} kez sıkıştırıldı",
      ctxCacheLine: "Son önbellek isabeti %{p} (önbellek {c} · yeni {i})",
      ctxNoteCompacted: "Bağlam az önce sıkıştırıldı{delta}; kesin değer sonraki mesajda güncellenir.",
      ctxNoteExact: "Toplam son gerçek model isteğinden alınır; kategori dağılımı orantılıdır.",
      ctxNoteEstimate: "Yerel tahmin; sonraki yanıttan sonra kesin değer eşitlenir.",
      quotaTip: "{g} 5 saatlik kalan kota (ayrıntılar için dokunun)",
      quotaPopTitle: "Güncel Kota",
      quotaPopLoading: "Kota alınıyor…",
      quotaPopEmpty: "Kota verisi bulunamadı.",
      openHubCta: "Merkezi Aç · Hesaplar ve Bildirim",
      headerHubLabel: "Geliştirme Merkezi: hesaplar, bildirimler ve görünüm",
      pushTitle: "Anlık Bildirimler",
      pushDesc: "Yanıt tamamlandığında veya onay gerektiğinde kilit ekranında bildirim alın.",
      pushChecking: "Kontrol ediliyor…",
      pushOn: "Açık",
      pushOnDevices: "Açık · {n} cihaz",
      pushOff: "Kapalı",
      pushNeedHomeScreen: "Ana Ekrana Ekle",
      pushDeniedBadge: "Engellendi",
      pushUnsupportedBadge: "Kullanılamıyor",
      pushEnableBtn: "Bildirimleri aç",
      pushTestBtn: "Test bildirimi gönder",
      pushDisableBtn: "Kapat",
      pushInsecureGuide: "Anlık bildirimler için HTTPS bağlantısı gerekir.",
      pushIosGuide: "Safari'de Paylaş → Ana Ekrana Ekle'ye dokunun, ardından bildirimleri açmak için uygulamayı Ana Ekran simgesinden başlatın.",
      pushUnsupportedGuide: "Bu tarayıcı arka plan bildirimlerini desteklemiyor (iPhone için iOS 16.4+ ve Ana Ekran uygulaması gerekir).",
      pushDeniedGuide: "Bildirimler engellendi. Ayarlar → Bildirimler → Antigravity üzerinden tekrar izin verin.",
      pushMsgEnabled: "Bildirimler açıldı! Ekran kilitliyken bile uyarı alacaksınız.",
      pushMsgTestSent: "Test bildirimi gönderildi.",
      pushMsgDisabled: "Bu cihazda bildirimler kapatıldı.",
      pushErrDenied: "Bildirim izni sistem ayarlarında engellenmiş.",
      pushErrNotGranted: "Bildirim izni verilmedi.",
      pushErrFailed: "İşlem tamamlanamadı. Lütfen tekrar deneyin.",
      displayTitle: "Dil ve Görünüm",
      langLabel: "Arayüz dili",
      langDesc: "Hem resmi arayüzü hem de bu merkezi değiştirir",
      compactLabel: "Kompakt düzen",
      compactDesc: "Mobil ekranda daha fazla içerik için daha sıkı aralık",
      catSystem: "Sistem İstemi",
      catTools: "Araçlar",
      catMessages: "Mesajlar",
      catSkills: "Yetenekler",
      catRules: "Kurallar",
      catMcp: "MCP Araçları",
      catSubagents: "Alt Ajanlar",
      catPlugins: "Eklentiler",
      catFree: "Boş Alan",
      catOther: "Diğer"
    },
    "th": {
      hubTitle: "ศูนย์เสริมพลัง",
      hubSubtitle: "โควตาบัญชี · แจ้งเตือน · การแสดงผล",
      tabAccounts: "บัญชี & โควตา",
      tabSettings: "แจ้งเตือน & UI",
      close: "ปิด",
      refresh: "รีเฟรช",
      refreshAll: "รีเฟรชโควตาทั้งหมด",
      refreshing: "กำลังรีเฟรช…",
      accountsCount: "ซิงก์แล้ว {n} บัญชี",
      noAccountsLoading: "กำลังโหลดบัญชีและโควตา…",
      noAccountsEmpty: "ยังไม่มีข้อมูลโควตา แตะรีเฟรชด้านบนขวา",
      currentActive: "กำลังใช้งาน",
      switchBtn: "สลับ",
      confirmSwitchBtn: "ยืนยันการสลับ",
      cancel: "ยกเลิก",
      reloginRequired: "ต้องลงชื่อเข้าใช้บนเดสก์ท็อป",
      switchWarn: "การสลับบัญชีจะรีสตาร์ต Antigravity บนเดสก์ท็อป (เชื่อมต่อใหม่อัตโนมัติใน 5–10 วินาที) โปรดตรวจสอบว่าไม่มีงานสำคัญกำลังทำงานอยู่",
      noQuotaCache: "ยังไม่มีแคชโควตา แตะ「รีเฟรชโควตาทั้งหมด」",
      win5h: "รอบ 5 ชม.",
      winWeekly: "รายสัปดาห์",
      win5hShort: "5 ชม.",
      winWeeklyShort: "รายสัปดาห์",
      resetSoon: "รีเซ็ตเร็วๆ นี้",
      resetMins: "รีเซ็ตใน {m} นาที",
      resetHours: "รีเซ็ตใน {h} ชม.",
      resetHoursMins: "รีเซ็ตใน {h} ชม. {m} นาที",
      resetDays: "รีเซ็ตใน {d} วัน",
      resetDaysHours: "รีเซ็ตใน {d} วัน {h} ชม.",
      bannerRefreshing: "กำลังรีเฟรชโควตาทุกบัญชี…",
      bannerRefreshed: "อัปเดตข้อมูลโควตาล่าสุดแล้ว",
      bannerRefreshFailed: "รีเฟรชไม่สำเร็จ โปรดลองอีกครั้ง",
      bannerSwitching: "กำลังสลับไปที่ {email}…",
      bannerAlreadyActive: "กำลังใช้งานบัญชีนี้อยู่แล้ว",
      bannerSwitchTriggered: "ส่งคำสั่งสลับบัญชีแล้ว กำลังรอเชื่อมต่อใหม่…",
      bannerSwitchDone: "สลับไปที่ {email} แล้ว กำลังโหลดหน้าใหม่…",
      bannerSwitchTimeout: "ส่งคำสั่งแล้ว โปรดรีเฟรชหน้าด้วยตนเองในภายหลัง",
      bannerSwitchWaiting: "กำลังรอเดสก์ท็อปกลับมาทำงาน โปรดรีเฟรชภายหลัง",
      bannerSwitchFailed: "สลับบัญชีไม่สำเร็จ โปรดลองอีกครั้ง",
      ctxTitle: "หน้าต่างบริบท",
      ctxTip: "หน้าต่างบริบท (แตะเพื่อดูรายละเอียด)",
      ctxUsed: "ใช้ไป {p}%",
      ctxUsedEst: "ใช้ไปประมาณ {p}%",
      ctxCompactedEst: "เพิ่งบีบอัด (ประมาณ)",
      ctxCompactedCount: "บีบอัดแล้ว {n} ครั้ง",
      ctxCacheLine: "แคชฮิตล่าสุด {p}% (แคช {c} · ใหม่ {i})",
      ctxNoteCompacted: "เพิ่งบีบอัดบริบท{delta} ค่าที่แม่นยำจะอัปเดตในข้อความถัดไป",
      ctxNoteExact: "ปริมาณรวมมาจากคำขอจริงล่าสุด สัดส่วนแต่ละหมวดเป็นการประมาณ",
      ctxNoteEstimate: "ค่าประมาณฝั่งไคลเอนต์ จะซิงก์ค่าจริงหลังการตอบกลับถัดไป",
      quotaTip: "โควตา 5 ชม. ของ {g} ที่เหลือ (แตะเพื่อดูรายละเอียด)",
      quotaPopTitle: "โควตาบัญชีปัจจุบัน",
      quotaPopLoading: "กำลังดึงข้อมูลโควตา…",
      quotaPopEmpty: "ไม่มีข้อมูลโควตา",
      openHubCta: "เปิดศูนย์เสริมพลัง · บัญชี & ตั้งค่า",
      headerHubLabel: "ศูนย์เสริมพลัง (บัญชี · แจ้งเตือน · UI)",
      pushTitle: "การแจ้งเตือนแบบพุช",
      pushDesc: "รับการแจ้งเตือนทันทีเมื่อการสนทนาเสร็จสิ้นหรือรอการยืนยัน",
      pushOn: "เปิดอยู่",
      pushOnDevices: "เปิดอยู่ · {n} อุปกรณ์",
      pushOff: "ปิดอยู่",
      pushChecking: "กำลังตรวจสอบ…",
      pushNeedHomeScreen: "ต้องเพิ่มลงหน้าจอโฮม",
      pushDeniedBadge: "ถูกปฏิเสธ",
      pushUnsupportedBadge: "ไม่รองรับ",
      pushEnableBtn: "เปิดการแจ้งเตือน",
      pushTestBtn: "ส่งทดสอบ",
      pushDisableBtn: "ปิดการแจ้งเตือน",
      pushIosGuide: "บน iOS ให้แตะปุ่มแชร์ใน Safari แล้วเลือก「เพิ่มไปยังหน้าจอโฮม」และเปิดจากไอคอนนั้นเพื่อเปิดพุช",
      pushDeniedGuide: "สิทธิ์การแจ้งเตือนถูกปิดกั้น โปรดเปิดในตั้งค่าเบราว์เซอร์หรือระบบ",
      pushInsecureGuide: "การแจ้งเตือนแบบพุชต้องใช้งานผ่าน HTTPS",
      pushUnsupportedGuide: "เบราว์เซอร์นี้ไม่รองรับ Web Push",
      pushMsgEnabled: "เปิดการแจ้งเตือนแล้ว",
      pushMsgTestSent: "ส่งการแจ้งเตือนทดสอบแล้ว",
      pushMsgDisabled: "ปิดการแจ้งเตือนแล้ว",
      pushErrDenied: "ไม่ได้รับอนุญาตการแจ้งเตือน",
      pushErrNotGranted: "ยังไม่ได้อนุญาตการแจ้งเตือน",
      pushErrFailed: "ดำเนินการไม่สำเร็จ โปรดลองอีกครั้ง",
      displayTitle: "ภาษาและการแสดงผล",
      langLabel: "ภาษาของอินเทอร์เฟซ",
      langDesc: "สลับภาษาของเมนูและข้อความระบบทันที",
      compactLabel: "เลย์เอาต์แบบกะทัดรัด",
      compactDesc: "ลดระยะห่างเพื่อให้แสดงเนื้อหาได้มากขึ้นบนหน้าจอมือถือ",
      catSystem: "คำสั่งระบบ",
      catTools: "เครื่องมือ",
      catMessages: "ข้อความสนทนา",
      catSkills: "ทักษะ",
      catRules: "กฎ",
      catMcp: "เครื่องมือ MCP",
      catSubagents: "เอเจนต์ย่อย",
      catPlugins: "ปลั๊กอิน",
      catFree: "พื้นที่ว่าง",
      catOther: "อื่นๆ"
    }
  };

  function readOptionalFlag(key) {
    try {
      var v = localStorage.getItem(key);
      if (v === "0" || v === "false") return false;
      if (v === "1" || v === "true") return true;
    } catch (e) {}
    return null;
  }

  function readOptionalSidebarLimit() {
    try {
      var raw = localStorage.getItem(KEY_SIDEBAR_LIMIT);
      if (raw === null || raw === "") return null;
      var n = Number(raw);
      if (SIDEBAR_LIMIT_OPTIONS.indexOf(n) >= 0) return n;
    } catch (e) {}
    return null;
  }

  var currentLang = detectInitialLang();
  var compactEnabled = readFlag(KEY_COMPACT, false);
  var hideClaudeLocal = readOptionalFlag(KEY_HIDE_CLAUDE);
  var hideClaudeQuota = hideClaudeLocal !== null ? hideClaudeLocal : false;
  var sidebarLimitLocal = readOptionalSidebarLimit();
  var sidebarProjectLimit = sidebarLimitLocal !== null ? sidebarLimitLocal : 0;
  var hideLocalMachine = readFlag(KEY_HIDE_LOCAL_MACHINE, false);
  var confirmArchive = readFlag(KEY_CONFIRM_ARCHIVE, false);
  var sidebarPinnedProject = readFlag(KEY_PINNED_PROJECT, false);
  var centerConversation = readFlag(KEY_CENTER_CONVERSATION, true);

  // Sidebar / Mobile Home per-project conversation count override (ported from agy-powertools)
  var cachedFallbackFiberKey = "";
  var sidebarLimitApplied = false;
  var sidebarLimitRefreshTimer = null;
  var sidebarLimitRefreshAttempt = 0;
  var SIDEBAR_LIMIT_RETRY_DELAYS = [120, 300, 700, 1500, 3000];

  function clearSidebarLimitRefreshRetry() {
    if (sidebarLimitRefreshTimer && typeof clearTimeout === "function") {
      clearTimeout(sidebarLimitRefreshTimer);
    }
    sidebarLimitRefreshTimer = null;
    sidebarLimitRefreshAttempt = 0;
  }

  function dispatchSidebarRefreshOnFiber(node, resetExpanded) {
    for (var h = node && node.memoizedState; h && typeof h === "object"; h = h.next) {
      if (h.memoizedState && typeof h.memoizedState === "object" && "onlyShowFirstFewConvos" in h.memoizedState && h.queue && typeof h.queue.dispatch === "function") {
        h.queue.dispatch(function (prev) {
          if (!prev) return { onlyShowFirstFewConvos: {} };
          return resetExpanded ? Object.assign({}, prev, { onlyShowFirstFewConvos: {} }) : Object.assign({}, prev);
        });
        return true;
      }
    }
    return false;
  }

  function refreshSidebarList(opts) {
    var resetExpanded = Boolean(opts && opts.resetExpanded);
    try {
      var F = window.__agyFiber;
      var getFiber = F && typeof F.fiber === "function" ? F.fiber : function (el) {
        if (!el || typeof el !== "object") return null;
        if (cachedFallbackFiberKey && Object.prototype.hasOwnProperty.call(el, cachedFallbackFiberKey)) {
          return el[cachedFallbackFiberKey] || null;
        }
        var ks = Object.keys(el);
        for (var i = 0; i < ks.length; i++) {
          if (ks[i].indexOf("__reactFiber$") === 0) {
            cachedFallbackFiberKey = ks[i];
            return el[ks[i]] || null;
          }
        }
        return null;
      };
      var roots = [];
      var nav = document.querySelector('[role="navigation"][aria-label="Sidebar"]')
        || document.querySelector('[role="navigation"][data-agy-original-aria-label="Sidebar"]')
        || document.querySelector('[data-testid="sidebar"]');
      if (!nav) {
        var navItems = document.querySelector('[data-testid="sidebar-navigation-items"]');
        if (navItems && typeof navItems.closest === "function") nav = navItems.closest("aside");
      }
      if (nav) roots.push(nav);
      var mobileList = document.querySelector('[data-sidebar-scroll-container="true"]');
      if (mobileList) roots.push(mobileList);
      var appRoot = document.getElementById("root");
      if (!roots.length && appRoot && appRoot.firstElementChild) roots.push(appRoot.firstElementChild);

      var seen = new Set();
      var dispatched = 0;
      for (var r = 0; r < roots.length; r++) {
        var rootFiber = getFiber(roots[r]);
        if (rootFiber && roots[r] === mobileList) {
          var up = rootFiber;
          for (var u = 0; u < 18 && up && up.return; u++) up = up.return;
          rootFiber = up || rootFiber;
        }
        if (!rootFiber) continue;
        var stack = [rootFiber];
        while (stack.length) {
          var node = stack.pop();
          if (!node || seen.has(node)) continue;
          seen.add(node);
          if (dispatchSidebarRefreshOnFiber(node, resetExpanded)) {
            dispatched++;
            break;
          }
          if (node.child) stack.push(node.child);
          if (node !== rootFiber && node.sibling) stack.push(node.sibling);
        }
        if (!dispatched) {
          // Fallback: inspect up to 6 ancestor fibers' own hooks without traversing ancestor siblings.
          var ancestor = rootFiber.return;
          for (var depth = 0; depth < 6 && ancestor; depth++, ancestor = ancestor.return) {
            if (seen.has(ancestor)) continue;
            seen.add(ancestor);
            if (dispatchSidebarRefreshOnFiber(ancestor, resetExpanded)) {
              dispatched++;
              break;
            }
          }
        }
      }
      if (!dispatched && appRoot && appRoot.firstElementChild) {
        var fb = getFiber(appRoot.firstElementChild);
        if (fb) {
          var st2 = [fb];
          while (st2.length) {
            var n2 = st2.pop();
            if (!n2 || seen.has(n2)) continue;
            seen.add(n2);
            if (dispatchSidebarRefreshOnFiber(n2, resetExpanded)) {
              dispatched++;
              break;
            }
            if (n2.child) st2.push(n2.child);
            if (n2.sibling) st2.push(n2.sibling);
          }
        }
      }
      return dispatched > 0;
    } catch (_) {
      return false;
    }
  }

  function ensureSidebarLimitApplied(opts) {
    var resetExpanded = Boolean(opts && opts.resetExpanded);
    if (refreshSidebarList({ resetExpanded: resetExpanded })) {
      sidebarLimitApplied = true;
      clearSidebarLimitRefreshRetry();
      return true;
    }
    if (sidebarProjectLimit !== 0 && !sidebarLimitApplied && !sidebarLimitRefreshTimer && sidebarLimitRefreshAttempt < SIDEBAR_LIMIT_RETRY_DELAYS.length && typeof setTimeout === "function") {
      var delay = SIDEBAR_LIMIT_RETRY_DELAYS[sidebarLimitRefreshAttempt++];
      sidebarLimitRefreshTimer = setTimeout(function () {
        sidebarLimitRefreshTimer = null;
        ensureSidebarLimitApplied({ resetExpanded: false });
      }, delay);
    }
    return false;
  }

  window.__agySidebarItemsWrap = function (origFn, args) {
    if (sidebarProjectLimit === 0 || !args || args.groupBy === "none" || !Array.isArray(args.groups)) {
      return origFn(Object.assign({}, args, { __agyRaw: true }));
    }
    var origFlags = args.onlyShowFirstFewConvos || {};
    var allExpanded = Object.assign({}, origFlags);
    var totals = new Map();
    for (var gi = 0; gi < args.groups.length; gi++) {
      var grp = args.groups[gi];
      if (grp && grp.id && grp.id !== "standalone") {
        allExpanded[grp.id] = false;
        totals.set(grp.id, Array.isArray(grp.items) ? grp.items.length : 0);
      }
    }
    var full = origFn(Object.assign({}, args, { onlyShowFirstFewConvos: allExpanded, __agyRaw: true }));
    if (!Array.isArray(full)) return full;
    if (sidebarProjectLimit === -1) {
      return full.filter(function (item) {
        return !(item && item.type === "show-more" && totals.has(item.groupId));
      });
    }
    var out = [];
    var seen = new Map();
    for (var i = 0; i < full.length; i++) {
      var item = full[i];
      if (item && item.type === "show-more" && totals.has(item.groupId)) continue;
      if (item && item.type === "row" && item.isIndented && totals.has(item.groupId)) {
        var gid = item.groupId;
        var total = totals.get(gid);
        var collapsed = origFlags[gid] !== undefined ? origFlags[gid] : true;
        var idx = seen.get(gid) || 0;
        seen.set(gid, idx + 1);
        if (!collapsed || idx < sidebarProjectLimit) out.push(item);
        var nextItem = full[i + 1];
        var isLastOfGroup = !nextItem || nextItem.type !== "row" || !nextItem.isIndented || nextItem.groupId !== gid;
        if (isLastOfGroup && total > sidebarProjectLimit) {
          out.push({
            type: "show-more",
            id: "show-more-" + gid,
            label: collapsed ? ("See all (" + total + ")") : "See less",
            groupId: gid,
            isIndented: true
          });
        }
        continue;
      }
      out.push(item);
    }
    return out;
  };

  function applySidebarProjectLimit(limit, persist) {
    var next = SIDEBAR_LIMIT_OPTIONS.indexOf(Number(limit)) >= 0 ? Number(limit) : 0;
    var changed = sidebarProjectLimit !== next;
    sidebarProjectLimit = next;
    if (persist !== false) {
      sidebarLimitLocal = next;
      try { localStorage.setItem(KEY_SIDEBAR_LIMIT, String(next)); } catch (e) {}
    }
    if (changed) {
      sidebarLimitApplied = false;
      clearSidebarLimitRefreshRetry();
      ensureSidebarLimitApplied({ resetExpanded: true });
      notify();
    }
  }

  function sidebarLimitTitle() {
    if (currentLang === "zh-CN") return "项目默认显示会话数";
    if (currentLang === "zh-TW") return "專案預設顯示會話數";
    if (currentLang === "ja") return "プロジェクトごとの初期表示件数";
    if (currentLang === "ko") return "프로젝트별 기본 표시 대화 수";
    if (currentLang === "th") return "จำนวนแชทเริ่มต้นต่อโปรเจกต์";
    return "Conversations per project";
  }
  function sidebarLimitDesc() {
    if (currentLang === "zh-CN") return "控制侧栏每个项目默认展示的会话数量，超出部分收起至“查看全部”。";
    if (currentLang === "zh-TW") return "控制側欄每個專案預設展示的會話數量，超出部分收合至「查看全部」。";
    if (currentLang === "ja") return "サイドバーで各プロジェクトに初期表示する件数。超過分は「すべて表示」に折りたたみます。";
    if (currentLang === "ko") return "사이드바에서 프로젝트당 기본 표시할 대화 수입니다. 초과분은 「모두 보기」로 접힙니다.";
    if (currentLang === "th") return "จำนวนการสนทนาที่แสดงเริ่มต้นต่อโปรเจกต์ในแถบข้าง ส่วนที่เกินจะพับไว้ใน「ดูทั้งหมด」";
    return "Number of conversations shown per project before collapsing into \"See all\".";
  }
  function sidebarLimitOptionLabel(val) {
    if (val === 0) {
      if (currentLang === "zh-CN") return "默认 (6)";
      if (currentLang === "zh-TW") return "預設 (6)";
      if (currentLang === "ja") return "デフォルト (6)";
      if (currentLang === "ko") return "기본값 (6)";
      if (currentLang === "th") return "ค่าเริ่มต้น (6)";
      return "Default (6)";
    }
    if (val === -1) {
      if (currentLang === "zh-CN") return "全部展开";
      if (currentLang === "zh-TW") return "全部展開";
      if (currentLang === "ja") return "すべて展開";
      if (currentLang === "ko") return "모두 펼치기";
      if (currentLang === "th") return "ขยายทั้งหมด";
      return "Show all";
    }
    if (currentLang === "zh-CN") return val + " 条";
    if (currentLang === "zh-TW") return val + " 筆";
    if (currentLang === "ja") return val + " 件";
    if (currentLang === "ko") return val + "개";
    if (currentLang === "th") return val + " รายการ";
    return String(val);
  }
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
    if (window.__agyPowertoolsEffects && typeof window.__agyPowertoolsEffects.sync === "function") {
      window.__agyPowertoolsEffects.sync();
    }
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
    '.agy-pt-runtime-host{display:inline-flex;align-items:center;flex-shrink:0}',
    '[data-agy-pt-hidden-native="1"]{display:none!important}',
    '.agy-pt-composer-group{position:relative;display:inline-flex;align-items:center;gap:2px;flex-shrink:0}',
    '.agy-pt-icon-btn{display:inline-flex;align-items:center;justify-content:center;gap:3px;height:28px;padding:0 6px;border-radius:7px;border:none;background:transparent;color:inherit;font-size:12px;line-height:1;font-variant-numeric:tabular-nums;cursor:pointer;white-space:nowrap;touch-action:manipulation;-webkit-tap-highlight-color:transparent;transition:background-color .15s,color .15s}',
    '.agy-pt-icon-btn:hover,.agy-pt-icon-btn[aria-expanded="true"]{background:rgba(128,128,128,0.16)}',
    '.agy-pt-icon-btn.icon-only{width:28px;padding:0}',
    '@media(max-width:365px){.agy-pt-icon-btn{padding:0 4px;font-size:11px;gap:2px}.agy-pt-icon-btn.icon-only{width:26px}}',
    '.agy-pt-popover{position:absolute;bottom:100%;margin-bottom:8px;z-index:80;border-radius:14px;padding:13px;box-shadow:0 12px 32px rgba(0,0,0,0.36);max-height:72vh;overflow-y:auto;-webkit-overflow-scrolling:touch;overscroll-behavior:contain}',
    '.agy-pt-seg-tabs{display:inline-flex;align-items:center;padding:2px;border-radius:9px;background:rgba(128,128,128,0.14);gap:2px}',
    '.agy-pt-seg-tab{border:none;background:transparent;color:var(--muted-foreground,#9ca3af);font-size:11.5px;font-weight:500;padding:3px 9px;border-radius:7px;cursor:pointer;line-height:1.35;transition:background-color .15s,color .15s}',
    '.agy-pt-seg-tab.active{background:var(--background,#18181b);color:var(--foreground,#f4f4f5);font-weight:600;box-shadow:0 1px 3px rgba(0,0,0,0.18)}',
    '.agy-pt-stat-row{display:flex;align-items:baseline;justify-content:space-between;gap:10px;padding:2.5px 0;font-variant-numeric:tabular-nums}',
    '.agy-pt-stat-k{color:var(--muted-foreground,#9ca3af);font-size:11.5px;flex-shrink:0}',
    '.agy-pt-stat-v{font-size:12px;font-weight:600;text-align:right;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}',
    '.agy-pt-sub-badge{display:inline-flex;align-items:center;justify-content:center;font-size:10px;font-weight:600;padding:0 5px;min-width:16px;height:16px;border-radius:999px;background:rgba(128,128,128,0.18);color:var(--foreground,inherit)}',
    '.agy-pt-model-chip{font-size:10px;font-weight:500;padding:1px 5px;border-radius:5px;background:rgba(128,128,128,0.14);color:var(--muted-foreground,#9ca3af);flex-shrink:0}',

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
    '.agy-pt-tabs{display:grid;grid-template-columns:1fr 1fr 1fr;gap:4px;padding:4px;border-radius:12px;background:var(--secondary,rgba(128,128,128,0.12));border:1px solid var(--border,rgba(128,128,128,0.14))}',
    '.agy-pt-tab{display:inline-flex;align-items:center;justify-content:center;gap:5px;height:34px;padding:0 6px;border-radius:9px;border:none;background:transparent;color:var(--muted-foreground,#a1a1aa);font-size:12.5px;font-weight:500;cursor:pointer;white-space:nowrap;touch-action:manipulation;transition:background-color .16s,color .16s,box-shadow .16s}',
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
    '.agy-pt-btn.gemini-on{background:rgba(59,130,246,0.16);border-color:rgba(59,130,246,0.45);color:#60a5fa}',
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
    '.agy-pt-email-row{display:flex;align-items:center;gap:6px;flex-wrap:wrap;min-width:0}',
    '.agy-pt-email{font-size:13.5px;font-weight:600;word-break:break-all;line-height:1.3}',
    '.agy-pt-plan-mini{display:inline-flex;align-items:center;gap:3px;font-size:10px;line-height:16px;padding:0 6px;border-radius:9999px;font-weight:600;white-space:nowrap;flex-shrink:0;border:1px solid var(--border,rgba(128,128,128,0.28));background:var(--secondary,rgba(128,128,128,0.14));color:var(--secondary-foreground,inherit)}',
    '.agy-pt-plan-mini[data-plan="pro"]{background:linear-gradient(115deg,#e0edff,#e0faf4);color:#155b69;border-color:#bbd9f3}',
    '.agy-pt-plan-mini[data-plan="plus"]{background:linear-gradient(110deg,#fff0d7,#fff8ed);color:#815013;border-color:#ecd3a7}',
    '.agy-pt-plan-mini[data-plan="team"]{background:linear-gradient(110deg,#efe3ff,#fae9f4);color:#643785;border-color:#dec7ee}',
    '.agy-pt-plan-mini[data-plan^="ultra"]{color:#f3d28f;background:#202124;border-color:#ad905b}',
    '.agy-pt-plan-mini[data-plan="ultra5"]{color:#f3d28f;background:#202124;border-color:#ad905b}',
    '.agy-pt-plan-mini[data-plan="ultra20"]{color:#f9df9b;background:linear-gradient(110deg,#171819,#303033 60%,#24211a);border-color:#e7c37b;box-shadow:inset 0 1px 0 rgba(255,240,201,0.2)}',
    '.dark .agy-pt-plan-mini[data-plan="pro"]{background:linear-gradient(110deg,#1c3b54,#204539);color:#d6f1ff;border-color:#426b79}',
    '.dark .agy-pt-plan-mini[data-plan="plus"]{background:linear-gradient(110deg,#4a3521,#453d27);color:#ffedcf;border-color:#79633f}',
    '.dark .agy-pt-plan-mini[data-plan="team"]{background:linear-gradient(110deg,#3c2854,#4d2c47);color:#f3e1ff;border-color:#795689}',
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
    '.agy-pt-gemini-dual{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px;margin-top:6px}',
    '.agy-pt-gemini-cell{padding:8px 10px;border-radius:10px;background:rgba(128,128,128,0.08);border:1px solid var(--border,rgba(128,128,128,0.14));min-width:0}',
    '.agy-pt-gemini-cell .agy-pt-qtop{margin-bottom:5px}',
    '.agy-pt-gemini-reset{font-size:10.5px;color:var(--muted-foreground,#9ca3af);margin-top:4px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-variant-numeric:tabular-nums}',

    /* Banners & Callouts */
    '.agy-pt-banner{padding:10px 12px;border-radius:11px;font-size:12.5px;margin-bottom:12px;line-height:1.5}',
    '.agy-pt-banner.ok{background:rgba(34,197,94,0.14);color:#4ade80;border:1px solid rgba(34,197,94,0.24)}',
    '.agy-pt-banner.err{background:rgba(239,68,68,0.14);color:#f87171;border:1px solid rgba(239,68,68,0.24)}',
    '.agy-pt-banner.info{background:rgba(59,130,246,0.14);color:#60a5fa;border:1px solid rgba(59,130,246,0.24)}',
    '.agy-pt-callout{padding:10px 12px;border-radius:10px;font-size:12px;line-height:1.55;margin-top:8px;background:rgba(245,158,11,0.11);color:#fbbf24;border:1px solid rgba(245,158,11,0.24)}',

    /* Settings rows & controls */
    '.agy-pt-setting-row{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:10px 0}',
    '.agy-pt-setting-row + .agy-pt-setting-row{border-top:1px solid var(--border,rgba(128,128,128,0.14))}',
    '.agy-pt-select-wrap{position:relative;display:inline-flex;align-items:center;flex-shrink:0}',
    '.agy-pt-select{appearance:none;-webkit-appearance:none;background:var(--card,#1e1e26);color:var(--foreground,#f4f4f5);border:1px solid var(--border,rgba(128,128,128,0.28));border-radius:10px;padding:7px 28px 7px 11px;font-size:12.5px;font-weight:500;cursor:pointer;outline:none;max-width:168px;transition:border-color .15s}',
    '.agy-pt-select:focus{border-color:#3b82f6}',
    '.agy-pt-select-chevron{position:absolute;right:9px;pointer-events:none;color:var(--muted-foreground,#9ca3af);display:inline-flex}',

    /* iOS-style switch */
    '.agy-pt-switch{position:relative;width:44px;height:26px;border-radius:999px;border:none;background:rgba(128,128,128,0.32);cursor:pointer;padding:0;flex-shrink:0;touch-action:manipulation;transition:background-color .18s}',
    '.agy-pt-switch[aria-checked="true"]{background:#3b82f6}',
    '.agy-pt-switch-knob{position:absolute;top:3px;left:3px;width:20px;height:20px;border-radius:50%;background:#fff;box-shadow:0 1px 3px rgba(0,0,0,0.32);transition:transform .18s cubic-bezier(.16,1,.3,1)}',
    '.agy-pt-switch[aria-checked="true"] .agy-pt-switch-knob{transform:translateX(18px)}',

    '.agy-pt-actions{display:flex;flex-wrap:wrap;gap:8px;margin-top:10px}',
    '.agy-pt-palettes{display:flex;flex-wrap:wrap;gap:6px;margin-top:8px}',
    '.agy-pt-pal-btn{display:inline-flex;align-items:center;gap:6px;padding:5px 10px;border-radius:999px;border:1px solid var(--border,rgba(128,128,128,0.26));background:var(--card,#1a1a22);color:var(--foreground,#e4e4e7);font-size:12px;font-weight:500;cursor:pointer;touch-action:manipulation;transition:border-color .15s,background-color .15s}',
    '.agy-pt-pal-btn.active{border-color:#3b82f6;background:rgba(59,130,246,0.16);color:#60a5fa;font-weight:600}',
    '.agy-pt-swatch{width:11px;height:11px;border-radius:50%;flex-shrink:0;display:inline-block;box-shadow:0 0 0 1px rgba(255,255,255,0.18)}',
    '.agy-pt-slider-row{display:flex;align-items:center;gap:10px;margin-top:10px}',
    '.agy-pt-slider{flex:1;accent-color:#3b82f6;height:4px;cursor:pointer}',
    '.agy-pt-slider-val{font-size:12px;font-weight:600;font-variant-numeric:tabular-nums;min-width:34px;text-align:right;color:var(--muted-foreground,#a1a1aa)}',
    '.agy-pt-sb-preview{position:relative;margin-top:10px;padding:10px 12px;border-radius:10px;border:1px solid var(--border,rgba(128,128,128,0.18));background:var(--card,#141419);display:flex;align-items:center;justify-content:space-between;gap:8px;overflow:hidden}',
    '.agy-pt-net-item{display:flex;align-items:center;justify-content:space-between;gap:10px;padding:9px 0;border-top:1px solid var(--border,rgba(128,128,128,0.14))}',
    '.agy-pt-net-url{font-size:12.5px;font-weight:550;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}',
    '.agy-pt-net-meta{display:flex;align-items:center;gap:6px;margin-top:2px;font-size:11px;color:var(--muted-foreground,#9ca3af)}',
    '.agy-pt-net-add{display:flex;gap:6px;margin-top:10px;padding-top:10px;border-top:1px solid var(--border,rgba(128,128,128,0.14))}',
    '.agy-pt-input{flex:1;min-width:0;height:32px;padding:0 10px;border-radius:8px;border:1px solid var(--border,rgba(128,128,128,0.26));background:var(--card,#18181f);color:var(--foreground,#f4f4f5);font-size:12px;outline:none}',
    '.agy-pt-input:focus{border-color:#3b82f6}',
    '#agy-pt-net-banner{position:fixed;left:50%;bottom:calc(env(safe-area-inset-bottom,0px) + 74px);transform:translateX(-50%);z-index:9990;display:flex;align-items:center;gap:8px;max-width:min(94vw,420px);padding:8px 10px 8px 13px;border-radius:999px;background:rgba(20,20,26,0.94);color:#f4f4f5;border:1px solid rgba(52,211,153,0.42);box-shadow:0 8px 28px rgba(0,0,0,0.45);backdrop-filter:blur(10px);-webkit-backdrop-filter:blur(10px);font:500 12px/1.3 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif}',
    /* Markdown single-tilde strikethrough fix */
    '[data-markdown-root] del[data-agy-single-tilde="1"]{text-decoration:none!important}',
    '[data-markdown-root] del[data-agy-single-tilde="1"]::before,[data-markdown-root] del[data-agy-single-tilde="1"]::after{content:"~"}',
    /* Pinned chat subtitle project name prefix */
    '[data-agy-pinned-project]::before{content:attr(data-agy-pinned-project) " / "}',
    /* Layout-only conversation centering when right overview panel is open on wide viewports */
    '@scope (html[data-agy-center-conversation] [data-testid="overview-panel-host"]:has(> [data-testid="overview-panel-host-gutter"]:not([data-ending-style]))) to ([data-testid="overview-panel-host"]) {',
    '  [data-testid="conversation-view"]{padding-right:var(--agy-overview-gutter-reserve, 0px)!important}',
    '  [data-testid="conversation-view"] > .sticky.top-0{padding-right:1rem!important}',
    '  [data-testid="conversation-view"] .md-table-bleed .md-table-host[data-width-mode]{--md-table-end-reserve:0px!important}',
    '}',
    /* Confirm archive dialog */
    '#agy-pt-confirm-backdrop{position:fixed;inset:0;z-index:10020;background:rgba(0,0,0,0.58);backdrop-filter:blur(5px);-webkit-backdrop-filter:blur(5px);display:flex;align-items:center;justify-content:center;padding:20px;animation:agyPtFadeIn .14s ease-out}',
    '#agy-pt-confirm-box{width:100%;max-width:340px;border-radius:16px;padding:18px;background:var(--card,#141419);color:var(--foreground,#f4f4f5);border:1px solid var(--border,rgba(255,255,255,0.14));box-shadow:0 20px 56px rgba(0,0,0,0.52);font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",Roboto,sans-serif}',
    '#agy-pt-confirm-title{font-size:15px;font-weight:650;margin-bottom:6px;line-height:1.3}',
    '#agy-pt-confirm-desc{font-size:12.5px;color:var(--muted-foreground,#9ca3af);line-height:1.5;word-break:break-word;margin-bottom:14px}',
    '#agy-pt-confirm-actions{display:flex;justify-content:flex-end;gap:8px}',
    '.agy-pt-footer{text-align:center;font-size:11px;color:var(--muted-foreground,#71717a);opacity:0.75;padding-top:4px}'
  ].join("\n");
  (document.head || document.documentElement).appendChild(styleEl);

  var localMachineStyleEl = null;
  function buildHideLocalMachineCss() {
    var labels = ["This computer", "这台电脑", "這台電腦", "このコンピューター", "이 컴퓨터"];
    try {
      var localized = window.chrome && window.chrome.i18n && typeof window.chrome.i18n.getMessage === "function"
        ? String(window.chrome.i18n.getMessage("7003307161657259458") || "").trim()
        : "";
      if (localized && localized.length <= 64 && !/[\u0000-\u001f\u007f"\\]/.test(localized) && labels.indexOf(localized) < 0) {
        labels.push(localized);
      }
    } catch (_) {}
    var rules = [
      'html[data-agy-hide-local-machine] [data-testid="project-header"][data-location-id="local"] [data-testid="project-header-machine"]{display:none!important}',
      'html[data-agy-hide-local-machine] [data-testid="project-header"][data-location-id="local"] [data-testid="project-header-name"]{max-width:none!important;flex-shrink:1!important}'
    ];
    for (var i = 0; i < labels.length; i++) {
      var escLabel = labels[i].replace(/\\/g, "\\\\").replace(/"/g, '\\"');
      var sel = '[data-testid="conversation-row-sidebar"][data-subtext="' + escLabel + '" i]';
      var tailSel = '[data-testid="conversation-row-sidebar"][data-subtext$=" / ' + escLabel + '" i]';
      rules.push("html[data-agy-hide-local-machine] " + sel + " > div > div.flex-col > span.text-muted-foreground.select-none:has(> span.flex-1.min-w-0.truncate:only-child){display:none!important}");
      rules.push("html[data-agy-hide-local-machine] " + sel + ":has(> div > div.flex-col > span.text-muted-foreground.select-none > span.flex-1.min-w-0.truncate:only-child){align-items:center!important}");
      rules.push("html[data-agy-hide-local-machine] " + tailSel + " > div > div.flex-col > span.text-muted-foreground.select-none > span.flex-1.min-w-0.truncate:last-child{display:none!important}");
    }
    return rules.join("\n");
  }

  function applyHideLocalMachine(on) {
    hideLocalMachine = !!on;
    saveFlag(KEY_HIDE_LOCAL_MACHINE, hideLocalMachine);
    if (hideLocalMachine) {
      if (!localMachineStyleEl) {
        localMachineStyleEl = document.createElement("style");
        localMachineStyleEl.id = "agy-pt-hide-local-machine-style";
        localMachineStyleEl.textContent = buildHideLocalMachineCss();
        (document.head || document.documentElement).appendChild(localMachineStyleEl);
      }
      document.documentElement.setAttribute("data-agy-hide-local-machine", "1");
    } else {
      document.documentElement.removeAttribute("data-agy-hide-local-machine");
    }
    notify();
  }

  function hideLocalMachineTitle() {
    if (currentLang === "zh-CN") return "隐藏“这台电脑”标签";
    if (currentLang === "zh-TW") return "隱藏「這台電腦」標籤";
    if (currentLang === "ja") return "「このコンピューター」表示を隠す";
    if (currentLang === "ko") return "「이 컴퓨터」 라벨 숨기기";
    return 'Hide "This computer" label';
  }
  function hideLocalMachineDesc() {
    if (currentLang === "zh-CN") return "在侧栏项目标题和会话副标题中隐藏本机来源提示。";
    if (currentLang === "zh-TW") return "在側欄專案標題和會話副標題中隱藏本機來源提示。";
    if (currentLang === "ja") return "サイドバーのプロジェクト見出しと会話の補足からローカル表示を隠します。";
    if (currentLang === "ko") return "사이드바 프로젝트 헤더 및 대화 부제목에서 로컬 컴퓨터 표시를 숨깁니다.";
    return "Hide the local machine tag from sidebar project headers and row subtitles.";
  }

  function confirmArchiveTitle() {
    if (currentLang === "zh-CN") return "归档前二次确认";
    if (currentLang === "zh-TW") return "封存前二次確認";
    if (currentLang === "ja") return "アーカイブ前に確認する";
    if (currentLang === "ko") return "보관하기 전 확인";
    return "Confirm before archiving";
  }
  function confirmArchiveDesc() {
    if (currentLang === "zh-CN") return "归档会话或项目前弹出确认框，避免手机端误触。";
    if (currentLang === "zh-TW") return "封存會話或專案前彈出確認框，避免手機端誤觸。";
    if (currentLang === "ja") return "会話やプロジェクトをアーカイブする前に確認ダイアログを表示します。";
    if (currentLang === "ko") return "대화나 프로젝트를 보관하기 전에 확인 창을 표시합니다.";
    return "Show a confirmation dialog before archiving conversations or projects.";
  }
  function archiveDialogText(kind, name) {
    var isProject = kind === "project";
    if (currentLang === "zh-CN") {
      return {
        title: isProject ? "确认归档此项目？" : "确认归档此会话？",
        desc: name ? ("即将归档「" + name + "」，归档后可在已归档列表中找回。") : (isProject ? "归档后可在已归档列表中找回。" : "归档后可在已归档列表中找回。"),
        cancel: "取消",
        ok: "确认归档"
      };
    }
    if (currentLang === "zh-TW") {
      return {
        title: isProject ? "確認封存此專案？" : "確認封存此會話？",
        desc: name ? ("即將封存「" + name + "」，封存後可在已封存列表中找回。") : "封存後可在已封存列表中找回。",
        cancel: "取消",
        ok: "確認封存"
      };
    }
    if (currentLang === "ja") {
      return {
        title: isProject ? "プロジェクトをアーカイブしますか？" : "会話をアーカイブしますか？",
        desc: name ? ("「" + name + "」をアーカイブします。") : "アーカイブ後も一覧から復元できます。",
        cancel: "キャンセル",
        ok: "アーカイブ"
      };
    }
    if (currentLang === "ko") {
      return {
        title: isProject ? "프로젝트를 보관할까요?" : "대화를 보관할까요?",
        desc: name ? ("「" + name + "」을(를) 보관합니다.") : "보관함에서 다시 복원할 수 있습니다.",
        cancel: "취소",
        ok: "보관"
      };
    }
    return {
      title: isProject ? "Archive this project?" : "Archive this conversation?",
      desc: name ? ('"' + name + '" will be moved to archived.') : "You can restore it later from archived items.",
      cancel: "Cancel",
      ok: "Archive"
    };
  }

  var archiveBypassTarget = null;
  var archiveConfirmEl = null;
  function closeArchiveConfirm() {
    if (archiveConfirmEl && archiveConfirmEl.parentNode) {
      archiveConfirmEl.parentNode.removeChild(archiveConfirmEl);
    }
    archiveConfirmEl = null;
  }

  function openArchiveConfirm(kind, name, targetEl) {
    closeArchiveConfirm();
    var copy = archiveDialogText(kind, name);
    var backdrop = document.createElement("div");
    backdrop.id = "agy-pt-confirm-backdrop";
    backdrop.setAttribute("role", "alertdialog");
    backdrop.setAttribute("aria-modal", "true");
    backdrop.innerHTML =
      '<div id="agy-pt-confirm-box">'
      + '<div id="agy-pt-confirm-title">' + esc(copy.title) + "</div>"
      + '<div id="agy-pt-confirm-desc">' + esc(copy.desc) + "</div>"
      + '<div id="agy-pt-confirm-actions">'
      + '<button type="button" class="agy-pt-btn sm" id="agy-pt-confirm-cancel">' + esc(copy.cancel) + "</button>"
      + '<button type="button" class="agy-pt-btn sm ghost-danger" id="agy-pt-confirm-ok">' + esc(copy.ok) + "</button>"
      + "</div></div>";
    backdrop.addEventListener("click", function (ev) {
      if (ev.target === backdrop) closeArchiveConfirm();
    });
    (document.body || document.documentElement).appendChild(backdrop);
    archiveConfirmEl = backdrop;
    var cancelBtn = backdrop.querySelector("#agy-pt-confirm-cancel");
    var okBtn = backdrop.querySelector("#agy-pt-confirm-ok");
    if (cancelBtn) cancelBtn.onclick = closeArchiveConfirm;
    if (okBtn) {
      okBtn.onclick = function () {
        closeArchiveConfirm();
        if (targetEl && targetEl.isConnected && typeof targetEl.click === "function") {
          archiveBypassTarget = targetEl;
          try { targetEl.click(); } finally {
            setTimeout(function () { if (archiveBypassTarget === targetEl) archiveBypassTarget = null; }, 0);
          }
        }
      };
    }
  }

  function resolveArchiveTargetInfo(el) {
    if (!el || !el.closest) return null;
    var projItem = el.closest('[data-testid="project-archive-menu-item"]');
    if (projItem) {
      var projHeader = null;
      try {
        projHeader = document.querySelector('[data-testid="project-header-container"]:has([aria-expanded="true"]) [data-testid="project-header"]');
      } catch (_) {}
      if (!projHeader) {
        projHeader = document.querySelector('[data-testid="project-header"][data-project-label]');
      }
      var pLabel = projHeader && projHeader.getAttribute ? (projHeader.getAttribute("data-project-label") || "") : "";
      return { el: projItem, kind: "project", name: pLabel.trim() };
    }
    var convItem = el.closest('[data-testid="conversation-archive-menu-item"]');
    if (convItem) {
      var row = convItem.closest('[data-testid^="conversation-row-"]');
      var link = row && row.querySelector ? row.querySelector('a[aria-label]') : null;
      var cLabel = link && link.getAttribute ? (link.getAttribute("aria-label") || "") : "";
      return { el: convItem, kind: "conversation", name: cLabel.trim() };
    }
    var btn = el.closest('button,[role="button"]');
    if (btn) {
      var testId = String(btn.getAttribute("data-testid") || "");
      var aria = String(btn.getAttribute("aria-label") || "");
      var isArchiveBtn = /archive/i.test(testId) && !/unarchive/i.test(testId)
        || (/(^|\s)(archive|归档|封存|アーカイブ|보관)(\s|$)/i.test(aria) && !/unarchive|取消归档|取消封存|已归档/i.test(aria));
      if (isArchiveBtn) {
        var isProj = Boolean(btn.closest('[data-testid="project-header-container"]'));
        var pHdr = isProj ? btn.closest('[data-testid="project-header-container"]').querySelector('[data-testid="project-header"]') : null;
        var cRow = !isProj ? btn.closest('[data-testid^="conversation-row-"]') : null;
        var cLink = cRow && cRow.querySelector ? cRow.querySelector('a[aria-label]') : null;
        var name = isProj
          ? (pHdr ? String(pHdr.getAttribute("data-project-label") || "").trim() : "")
          : (cLink ? String(cLink.getAttribute("aria-label") || "").trim() : "");
        return { el: btn, kind: isProj ? "project" : "conversation", name: name };
      }
    }
    return null;
  }

  function applyConfirmArchive(on) {
    confirmArchive = !!on;
    saveFlag(KEY_CONFIRM_ARCHIVE, confirmArchive);
    if (!confirmArchive) closeArchiveConfirm();
    notify();
  }

  if (typeof document.addEventListener === "function") {
    document.addEventListener("click", function (ev) {
      if (!confirmArchive) return;
      var info = resolveArchiveTargetInfo(ev.target);
      if (!info) return;
      if (archiveBypassTarget === info.el) return;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      if (typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
      openArchiveConfirm(info.kind, info.name, info.el);
    }, true);
  }

  function applyCompact(on) {
    compactEnabled = !!on;
    saveFlag(KEY_COMPACT, compactEnabled);
    if (compactEnabled) document.documentElement.setAttribute("data-agy-compact", "1");
    else document.documentElement.removeAttribute("data-agy-compact");
    notify();
  }

  // ── Markdown single-tilde strikethrough fix (ported from agy-powertools #618) ──
  var singleTildeCache = new WeakMap();
  function normalizeSingleTildeText(raw) {
    return String(raw || "")
      .replace(/\\([\\`*_{}[\]()#+\-.!~<>])/g, "$1")
      .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
      .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
      .replace(/`([^`]+)`/g, "$1")
      .replace(/(\*\*|__|\*|_)([\s\S]*?)\1/g, "$2")
      .replace(/\s+/g, " ")
      .trim();
  }
  function scanMarkdownDelSpans(markdown) {
    var src = String(markdown || "");
    if (src.indexOf("~") === -1 && !/<del\b/i.test(src)) return [];
    var spans = [];
    var stack = [];
    var n = src.length;
    var isSpace = function (ch) { return !ch || /\s/.test(ch); };
    var isPunct = function (ch) { return Boolean(ch && /[\p{P}\p{S}]/u.test(ch)); };
    var isCjk = function (ch) { return Boolean(ch && /[\u3000-\u9fff\uf900-\ufaff\uac00-\ud7af]/u.test(ch)); };
    var isTableDelimLine = function (line) { return /^\s*\|?\s*:?-{1,}:?\s*(?:\|\s*:?-{1,}:?\s*)+\|?\s*$/.test(line); };
    var i = 0;
    var atLineStart = true;
    var fenceChar = "";
    var fenceLen = 0;
    var quoteDepth = 0;
    var lineIsHeading = false;
    var inTableRow = false;
    while (i < n) {
      var ch = src[i];
      if (atLineStart) {
        var j = i;
        var qDepth = 0;
        while (j < n && (src[j] === " " || src[j] === "\t" || src[j] === ">")) {
          if (src[j] === ">") qDepth++;
          j++;
        }
        if (fenceChar) {
          var fk = j;
          while (fk < n && src[fk] === fenceChar) fk++;
          var frest = fk;
          while (frest < n && (src[frest] === " " || src[frest] === "\t")) frest++;
          if (fk - j >= fenceLen && (frest === n || src[frest] === "\n" || src[frest] === "\r")) {
            fenceChar = "";
            fenceLen = 0;
          }
          var fnl = src.indexOf("\n", i);
          i = fnl === -1 ? n : fnl + 1;
          continue;
        }
        if (src[j] === "`" || src[j] === "~") {
          var ok = j;
          while (ok < n && src[ok] === src[j]) ok++;
          if (ok - j >= 3) {
            var onl = src.indexOf("\n", ok);
            var info = src.slice(ok, onl === -1 ? n : onl);
            if (src[j] === "~" || info.indexOf("`") === -1) {
              fenceChar = src[j];
              fenceLen = ok - j;
              stack.length = 0;
              lineIsHeading = false;
              inTableRow = false;
              i = onl === -1 ? n : onl + 1;
              continue;
            }
          }
        }
        var nl = src.indexOf("\n", j);
        var lineRest = src.slice(j, nl === -1 ? n : nl).replace(/\r$/, "");
        if (qDepth !== quoteDepth) {
          stack.length = 0;
          quoteDepth = qDepth;
        }
        if (!lineRest.trim()) {
          stack.length = 0;
          lineIsHeading = false;
          inTableRow = false;
        } else if (/^#{1,6}(?:\s|$)/.test(lineRest)) {
          stack.length = 0;
          lineIsHeading = true;
          inTableRow = false;
        } else if (/^(?:[-*+]\s|\d{1,9}[.)]\s)/.test(lineRest)) {
          stack.length = 0;
          lineIsHeading = false;
          inTableRow = false;
        } else if (/^([-*_])(?:\s*\1){2,}\s*$/.test(lineRest)) {
          stack.length = 0;
          lineIsHeading = false;
          inTableRow = false;
        } else if (lineRest.charAt(0) === "|" || (inTableRow && lineRest.indexOf("|") !== -1)) {
          stack.length = 0;
          lineIsHeading = false;
          inTableRow = true;
        } else if (lineRest.indexOf("|") !== -1 && nl !== -1) {
          var nextNl = src.indexOf("\n", nl + 1);
          var nextLine = src.slice(nl + 1, nextNl === -1 ? n : nextNl).replace(/\r$/, "").replace(/^[\s>]+/, "");
          if (isTableDelimLine(nextLine)) {
            stack.length = 0;
            lineIsHeading = false;
            inTableRow = true;
          } else if (lineIsHeading || inTableRow) {
            stack.length = 0;
            lineIsHeading = false;
            inTableRow = false;
          }
        } else if (lineIsHeading || inTableRow) {
          stack.length = 0;
          lineIsHeading = false;
          inTableRow = false;
        }
        atLineStart = false;
      }
      if (fenceChar) {
        var cnl = src.indexOf("\n", i);
        i = cnl === -1 ? n : cnl + 1;
        atLineStart = true;
        continue;
      }
      if (ch === "\n") {
        if (lineIsHeading || inTableRow) stack.length = 0;
        var sk = i + 1;
        while (sk < n && (src[sk] === " " || src[sk] === "\t" || src[sk] === "\r")) sk++;
        if (sk < n && src[sk] === "\n") stack.length = 0;
        atLineStart = true;
        i++;
        continue;
      }
      if (ch === "\\" && i + 1 < n) { i += 2; continue; }
      if (inTableRow && ch === "|") { stack.length = 0; i++; continue; }
      if (ch === "`") {
        var tk = i;
        while (tk < n && src[tk] === "`") tk++;
        var tickLen = tk - i;
        var tclose = tk;
        var tfound = -1;
        while (tclose < n) {
          if (src[tclose] === "`") {
            var tend = tclose;
            while (tend < n && src[tend] === "`") tend++;
            if (tend - tclose === tickLen) { tfound = tend; break; }
            tclose = tend;
          } else {
            tclose++;
          }
        }
        i = tfound !== -1 ? tfound : tk;
        continue;
      }
      if (ch === "$") {
        var dk = i;
        while (dk < n && src[dk] === "$") dk++;
        var dollarLen = dk - i;
        if (dollarLen === 1 || dollarLen === 2) {
          var dclose = dk;
          var dfound = -1;
          while (dclose < n) {
            if (src[dclose] === "\\" && dclose + 1 < n) { dclose += 2; continue; }
            if (dollarLen === 1 && src[dclose] === "\n") {
              var dbn = dclose + 1;
              while (dbn < n && (src[dbn] === " " || src[dbn] === "\t" || src[dbn] === "\r")) dbn++;
              if (dbn < n && src[dbn] === "\n") break;
            }
            if (src[dclose] === "$") {
              var dend = dclose;
              while (dend < n && src[dend] === "$") dend++;
              if (dend - dclose === dollarLen) { dfound = dend; break; }
              dclose = dend;
            } else {
              dclose++;
            }
          }
          i = dfound !== -1 ? dfound : dk;
          continue;
        }
        i = dk;
        continue;
      }
      if (ch === "]" && src[i + 1] === "(") {
        var p = i + 2;
        var pdepth = 1;
        while (p < n && pdepth > 0) {
          if (src[p] === "\\" && p + 1 < n) { p += 2; continue; }
          if (src[p] === "\n") {
            var pbn = p + 1;
            while (pbn < n && (src[pbn] === " " || src[pbn] === "\t" || src[pbn] === "\r")) pbn++;
            if (pbn < n && src[pbn] === "\n") break;
          }
          if (src[p] === "(") pdepth++;
          else if (src[p] === ")") pdepth--;
          p++;
        }
        if (pdepth === 0) { i = p; continue; }
      }
      if (ch === "<") {
        if (/^<del(?:\s[^>]*)?>/i.test(src.slice(i, i + 64))) {
          var openMatch = /^<del(?:\s[^>]*)?>/i.exec(src.slice(i));
          var closeIdx = openMatch ? src.slice(i + openMatch[0].length).search(/<\/del\s*>/i) : -1;
          if (openMatch && closeIdx !== -1) {
            var hinner = src.slice(i + openMatch[0].length, i + openMatch[0].length + closeIdx);
            var closeEnd = src.indexOf(">", i + openMatch[0].length + closeIdx) + 1;
            spans.push({ kind: "html", text: normalizeSingleTildeText(hinner) });
            i = closeEnd > i ? closeEnd : i + openMatch[0].length;
            continue;
          }
        } else {
          var autoMatch = /^<[a-zA-Z][a-zA-Z0-9+.-]{1,31}:[^\s<>]*>/.exec(src.slice(i, i + 512));
          if (autoMatch) { i += autoMatch[0].length; continue; }
        }
      }
      if (ch === "~") {
        var wk = i;
        while (wk < n && src[wk] === "~") wk++;
        var runLen = wk - i;
        if (runLen === 1 || runLen === 2) {
          var prev = i > 0 ? src[i - 1] : "";
          var next = wk < n ? src[wk] : "";
          var allowCjk = runLen === 2;
          var canOpen = !isSpace(next) && (!isPunct(next) || isSpace(prev) || isPunct(prev) || (allowCjk && isCjk(prev)));
          var canClose = !isSpace(prev) && (!isPunct(prev) || isSpace(next) || isPunct(next) || (allowCjk && isCjk(next)));
          var matchedIdx = -1;
          if (canClose) {
            for (var s = stack.length - 1; s >= 0; s--) {
              if (stack[s].len === runLen && i > stack[s].bodyStart) { matchedIdx = s; break; }
            }
          }
          if (matchedIdx !== -1) {
            var opener = stack[matchedIdx];
            stack.length = matchedIdx;
            spans.push({ kind: runLen === 1 ? "single" : "double", text: normalizeSingleTildeText(src.slice(opener.bodyStart, i)) });
          } else if (canOpen) {
            stack.push({ len: runLen, bodyStart: wk });
          }
        }
        i = wk;
        continue;
      }
      i++;
    }
    return spans;
  }
  function getFiberNode(el) {
    if (!el || typeof el !== "object") return null;
    if (window.__agyFiber && typeof window.__agyFiber.fiber === "function") {
      return window.__agyFiber.fiber(el);
    }
    if (cachedFallbackFiberKey && Object.prototype.hasOwnProperty.call(el, cachedFallbackFiberKey)) {
      return el[cachedFallbackFiberKey] || null;
    }
    try {
      var ks = Object.keys(el);
      for (var i = 0; i < ks.length; i++) {
        if (ks[i].indexOf("__reactFiber$") === 0) {
          cachedFallbackFiberKey = ks[i];
          return el[ks[i]] || null;
        }
      }
    } catch (_) {}
    return null;
  }
  function readMarkdownSourceForRoot(root) {
    if (!root) return null;
    try {
      var fiber = getFiberNode(root);
      for (var depth = 0; fiber && depth < 8; depth++, fiber = fiber.return) {
        if (fiber.memoizedProps && typeof fiber.memoizedProps.markdown === "string") {
          return fiber.memoizedProps.markdown;
        }
      }
    } catch (_) {}
    return null;
  }
  function fixSingleTildeInRoot(root) {
    if (!root || typeof root.querySelectorAll !== "function") return;
    var rawDels = root.querySelectorAll("del");
    var dels = [];
    for (var di = 0; di < rawDels.length; di++) {
      var delEl = rawDels[di];
      if (!delEl.closest || !delEl.closest("code, pre")) dels.push(delEl);
    }
    if (!dels.length) {
      var prevEmpty = singleTildeCache.get(root);
      if (prevEmpty) prevEmpty.applied = false;
      return;
    }
    var markdown = readMarkdownSourceForRoot(root);
    if (typeof markdown !== "string") return;
    var cached = singleTildeCache.get(root);
    if (cached && cached.markdown === markdown && cached.applied && cached.dels && cached.dels.length === dels.length) {
      var same = true;
      for (var ci = 0; ci < dels.length; ci++) {
        if (dels[ci] !== cached.dels[ci]) { same = false; break; }
      }
      if (same) return;
    }
    var spans = (cached && cached.markdown === markdown) ? cached.spans : scanMarkdownDelSpans(markdown);
    cached = { markdown: markdown, spans: spans, dels: dels, applied: true };
    singleTildeCache.set(root, cached);
    var cursor = 0;
    var exactCount = spans.length === dels.length;
    for (var idx = 0; idx < dels.length; idx++) {
      var del = dels[idx];
      var domText = normalizeSingleTildeText(del.textContent);
      var matched = null;
      for (var sp = cursor; sp < spans.length; sp++) {
        if (spans[sp].text === domText) {
          matched = spans[sp];
          cursor = sp + 1;
          break;
        }
      }
      if (!matched && exactCount && cursor === idx) {
        matched = spans[idx];
        cursor = idx + 1;
      }
      if (matched && matched.kind === "single") del.setAttribute("data-agy-single-tilde", "1");
      else if (del.removeAttribute) del.removeAttribute("data-agy-single-tilde");
    }
  }
  function fixSingleTildeInScope(scope) {
    var target = scope || document;
    if (!target || typeof target.querySelectorAll !== "function") return;
    var delNodes = target.querySelectorAll("[data-markdown-root] del");
    if (!delNodes || !delNodes.length) return;
    var rootsSet = new Set();
    for (var i = 0; i < delNodes.length; i++) {
      var mdRoot = delNodes[i].closest ? delNodes[i].closest("[data-markdown-root]") : null;
      if (mdRoot) rootsSet.add(mdRoot);
    }
    rootsSet.forEach(function (mdRoot) { fixSingleTildeInRoot(mdRoot); });
  }

  // ── Pinned chat subtitle project name prefix (ported from agy-powertools #712) ──
  var pinnedProjectEls = new Set();
  var PINNED_PROJECT_ATTR = "data-agy-pinned-project";
  var PINNED_REL_TIME_RE = /^(?:now|just now|\d+\s*(?:s|sec|secs|m|min|mins|h|hr|hrs|d|day|days|w|wk|wks|mo|y|yr|yrs)(?:\s+ago)?|刚刚|剛剛|\d+\s*(?:秒|分钟|分鐘|小时|小時|天|周|週|个月|個月|年)(?:前)?)$/i;

  function pinnedProjectTitle() {
    if (currentLang === "zh-CN") return "置顶会话显示项目名";
    if (currentLang === "zh-TW") return "置頂會話顯示專案名";
    if (currentLang === "ja") return "ピン留め会話にプロジェクト名を表示";
    if (currentLang === "ko") return "고정 대화에 프로젝트명 표시";
    return "Show project name on pinned chats";
  }
  function pinnedProjectDesc() {
    if (currentLang === "zh-CN") return "在侧栏置顶区的会话副标题前加上所属项目名。";
    if (currentLang === "zh-TW") return "在側欄置頂區的會話副標題前加上所屬專案名。";
    if (currentLang === "ja") return "サイドバーのピン留め欄のサブタイトルにプロジェクト名を表示します。";
    if (currentLang === "ko") return "사이드바 고정 영역의 대화 부제목 앞에 프로젝트 이름을 표시합니다.";
    return "Prefix pinned conversation subtitles in the sidebar with their project name.";
  }

  function workspaceBasenameFromUri(uri) {
    if (!uri || typeof uri !== "string") return "";
    var clean = uri.replace(/[?#].*$/, "").replace(/\/+$/, "");
    var parts = clean.split("/");
    var last = parts[parts.length - 1] || "";
    try { return decodeURIComponent(last).trim(); } catch (_) { return last.trim(); }
  }
  function resolvePinnedProjectsMap(ids) {
    var out = new Map();
    if (!ids || !ids.length) return out;
    var F = window.__agyFiber;
    var store = F && typeof F.store === "function" ? F.store() : null;
    var state = store && typeof store.getState === "function" ? store.getState() : null;
    var summaries = state && state.trajectorySummaries && state.trajectorySummaries.summaries;
    if (!summaries) return out;
    var storeProjects = (state.projects && state.projects.projects) || (state.workspaces && state.workspaces.workspaces) || null;
    var serviceProjects = null;
    var getServiceProjects = function () {
      if (serviceProjects) return serviceProjects;
      serviceProjects = new Map();
      try {
        var svc = F && typeof F.projectService === "function" ? F.projectService() : null;
        var list = svc && svc.projectsStateProvider && typeof svc.projectsStateProvider.getState === "function"
          ? svc.projectsStateProvider.getState()
          : null;
        if (Array.isArray(list)) {
          for (var i = 0; i < list.length; i++) {
            var p = list[i] && list[i].project;
            var pid = String((p && p.id) || "").trim();
            if (pid) serviceProjects.set(pid, p);
          }
        }
      } catch (_) {}
      return serviceProjects;
    };
    for (var i = 0; i < ids.length; i++) {
      var id = ids[i];
      var summary = summaries[id];
      if (!summary || isAutoCommitTrajectory(summary)) continue;
      if (!summary.annotations || !summary.annotations.pinned) continue;
      var meta = summary.trajectoryMetadata || {};
      var projectId = String(meta.projectId || summary.projectId || "").trim();
      var name = "";
      if (projectId && storeProjects) {
        var sp = Array.isArray(storeProjects)
          ? storeProjects.find(function (x) { return x && x.id === projectId; })
          : storeProjects[projectId];
        if (sp) name = String(sp.name || sp.title || "").trim();
      }
      if (!name && projectId) {
        var svcP = getServiceProjects().get(projectId);
        if (svcP) name = String(svcP.name || svcP.title || "").trim();
      }
      if (!name) {
        var uris = (meta.workspaceUris || summary.workspaceUris || []);
        var firstUri = Array.isArray(uris) && uris.length ? uris[0] : (meta.workspaces && meta.workspaces[0] && meta.workspaces[0].workspaceFolderAbsoluteUri) || "";
        name = workspaceBasenameFromUri(firstUri);
      }
      if (name) out.set(id, name.slice(0, 32));
    }
    return out;
  }
  function isRowInsideProjectGroup(row) {
    if (!row) return false;
    if (row.closest && row.closest('[data-testid="project-header-container"],[data-project-id]')) return true;
    var parent = row.parentElement;
    if (parent && parent.previousElementSibling) {
      var prev = parent.previousElementSibling;
      if (prev.getAttribute && (prev.getAttribute("data-testid") === "project-header-container" || prev.getAttribute("data-testid") === "project-header")) {
        return true;
      }
    }
    return false;
  }
  function findPinnedSubtitleTarget(row) {
    if (!row || !row.querySelectorAll) return null;
    var spans = row.querySelectorAll("span.text-muted-foreground, [data-subtext] span.truncate");
    for (var i = 0; i < spans.length; i++) {
      var el = spans[i];
      if (!el || el.closest && el.closest("[data-agy-powertools-root]")) continue;
      var txt = String(el.textContent || "").trim();
      if (!txt || PINNED_REL_TIME_RE.test(txt)) continue;
      if (el.children && el.children.length === 1 && String(el.children[0].textContent || "").trim() === txt) {
        return el.children[0];
      }
      return el;
    }
    return null;
  }
  function clearPinnedProjects() {
    pinnedProjectEls.forEach(function (el) {
      if (el && el.removeAttribute) el.removeAttribute(PINNED_PROJECT_ATTR);
    });
    pinnedProjectEls.clear();
    if (typeof document.querySelectorAll === "function") {
      var stale = document.querySelectorAll("[" + PINNED_PROJECT_ATTR + "]");
      for (var i = 0; i < stale.length; i++) stale[i].removeAttribute(PINNED_PROJECT_ATTR);
    }
  }
  function syncPinnedProjects() {
    if (!sidebarPinnedProject) {
      if (pinnedProjectEls.size) clearPinnedProjects();
      return;
    }
    if (typeof document.querySelectorAll !== "function") return;
    var rows = document.querySelectorAll('[data-testid="conversation-row-sidebar"][data-cascade-id]');
    var candidates = [];
    var ids = [];
    for (var i = 0; i < rows.length; i++) {
      var row = rows[i];
      if (isRowInsideProjectGroup(row)) continue;
      var cid = row.getAttribute("data-cascade-id");
      if (cid) {
        candidates.push({ id: cid, row: row });
        ids.push(cid);
      }
    }
    var map = resolvePinnedProjectsMap(ids);
    var next = new Set();
    for (var j = 0; j < candidates.length; j++) {
      var item = candidates[j];
      var project = map.get(item.id);
      if (!project) continue;
      var subEl = findPinnedSubtitleTarget(item.row);
      if (!subEl) continue;
      var curText = String(subEl.textContent || "").trim();
      if (curText === project || curText.indexOf(project + " ") === 0 || curText.indexOf(project + "/") === 0 || curText.indexOf(project + "·") === 0 || curText.indexOf(project + " ·") === 0) {
        continue;
      }
      if (subEl.getAttribute(PINNED_PROJECT_ATTR) !== project) {
        subEl.setAttribute(PINNED_PROJECT_ATTR, project);
      }
      next.add(subEl);
    }
    pinnedProjectEls.forEach(function (el) {
      if (!next.has(el) && el && el.removeAttribute) el.removeAttribute(PINNED_PROJECT_ATTR);
    });
    pinnedProjectEls = next;
  }
  function applyPinnedProject(on) {
    sidebarPinnedProject = !!on;
    saveFlag(KEY_PINNED_PROJECT, sidebarPinnedProject);
    syncPinnedProjects();
    notify();
  }

  // ── Center conversation with open right Overview panel (ported from agy-powertools #760) ──
  var observedOverviewHosts = new Set();
  var measuredOverviewReserves = new Map();
  var overviewGutterRO = null;

  function centerConversationTitle() {
    if (currentLang === "zh-CN") return "展开概览时居中对话区";
    if (currentLang === "zh-TW") return "展開概覽時置中對話區";
    if (currentLang === "ja") return "概要展開時に会話を中央寄せ";
    if (currentLang === "ko") return "개요 펼침 시 대화 영역 가운데 정렬";
    return "Center conversation with overview";
  }
  function centerConversationDesc() {
    if (currentLang === "zh-CN") return "宽窗口展开右侧概览面板时，按实际可用宽度居中对话内容与输入框。";
    if (currentLang === "zh-TW") return "寬視窗展開右側概覽面板時，依實際可用寬度置中對話內容與輸入框。";
    if (currentLang === "ja") return "広い画面で右側の概要パネルを開いた際、有効幅の中央に会話と入力欄を配置します。";
    if (currentLang === "ko") return "넓은 화면에서 오른쪽 개요 패널을 열 때 사용 가능한 너비 기준으로 대화를 가운데 정렬합니다.";
    return "Center messages and composer within the remaining width when the right Overview panel is open.";
  }

  function clearOverviewGutterReserves() {
    if (overviewGutterRO) {
      try { overviewGutterRO.disconnect(); } catch (_) {}
      overviewGutterRO = null;
    }
    observedOverviewHosts.forEach(function (host) {
      try { host.style.removeProperty("--agy-overview-gutter-reserve"); } catch (_) {}
    });
    observedOverviewHosts.clear();
    measuredOverviewReserves.clear();
  }
  function findDirectOverviewGutter(host) {
    var list = host && (host.children || host.childNodes);
    if (!list) return null;
    for (var i = 0; i < list.length; i++) {
      var child = list[i];
      if (child && child.getAttribute && child.getAttribute("data-testid") === "overview-panel-host-gutter") {
        return child;
      }
    }
    return null;
  }
  function measureOverviewGutterReserve(host, gutter) {
    var hostRect = host && host.getBoundingClientRect ? host.getBoundingClientRect() : null;
    var gutterRect = gutter && gutter.getBoundingClientRect ? gutter.getBoundingClientRect() : null;
    if (!gutterRect || !(gutterRect.width > 0)) return 0;
    if (hostRect && hostRect.width > 0) {
      var rightGap = Math.max(0, hostRect.right - gutterRect.right);
      var occupied = Math.max(gutterRect.width, hostRect.right - gutterRect.left + rightGap);
      return Math.max(0, Math.min(Math.round(occupied), Math.floor(hostRect.width / 2)));
    }
    return Math.max(0, Math.round(gutterRect.width));
  }
  function syncOverviewGutterReserves() {
    if (!centerConversation) {
      if (observedOverviewHosts.size || overviewGutterRO) clearOverviewGutterReserves();
      return;
    }
    if (typeof document.querySelectorAll !== "function") return;
    var hosts = document.querySelectorAll('[data-testid="overview-panel-host"]');
    if (!hosts || !hosts.length) {
      if (observedOverviewHosts.size || overviewGutterRO) clearOverviewGutterReserves();
      return;
    }
    var nextHosts = new Set();
    var hasRO = typeof ResizeObserver === "function";
    if (hasRO && !overviewGutterRO) {
      overviewGutterRO = new ResizeObserver(function () {
        syncOverviewGutterReserves();
      });
    }
    for (var i = 0; i < hosts.length; i++) {
      var host = hosts[i];
      var gutter = findDirectOverviewGutter(host);
      if (!gutter || (gutter.hasAttribute && gutter.hasAttribute("data-ending-style"))) {
        if (observedOverviewHosts.has(host)) {
          try { host.style.removeProperty("--agy-overview-gutter-reserve"); } catch (_) {}
          observedOverviewHosts.delete(host);
        }
        measuredOverviewReserves.delete(host);
        continue;
      }
      var px = measureOverviewGutterReserve(host, gutter);
      if (measuredOverviewReserves.get(host) !== px) {
        measuredOverviewReserves.set(host, px);
        try { host.style.setProperty("--agy-overview-gutter-reserve", px + "px"); } catch (_) {}
      }
      nextHosts.add(host);
      if (overviewGutterRO && !observedOverviewHosts.has(host)) {
        try { overviewGutterRO.observe(host); overviewGutterRO.observe(gutter); } catch (_) {}
      }
    }
    observedOverviewHosts.forEach(function (oldHost) {
      if (!nextHosts.has(oldHost)) {
        try { oldHost.style.removeProperty("--agy-overview-gutter-reserve"); } catch (_) {}
        measuredOverviewReserves.delete(oldHost);
      }
    });
    observedOverviewHosts = nextHosts;
  }
  function applyCenterConversation(on) {
    centerConversation = !!on;
    saveFlag(KEY_CENTER_CONVERSATION, centerConversation);
    if (centerConversation) document.documentElement.setAttribute("data-agy-center-conversation", "1");
    else document.documentElement.removeAttribute("data-agy-center-conversation");
    syncOverviewGutterReserves();
    notify();
  }
  applyCenterConversation(centerConversation);
  applyCompact(compactEnabled);
  applyHideLocalMachine(hideLocalMachine);
  if (sidebarProjectLimit !== 0) {
    ensureSidebarLimitApplied({ resetExpanded: false });
  }

  // 3. Localization Loader (reusing installed agy-powertools native-i18n.js + all 12 locale packs)
  var i18nLoaded = false;
  var zhTwPromise = null;
  var localePackCache = {};

  function ensureZhTw() {
    if (typeof window.__agyToZhTw === "function") return Promise.resolve();
    if (!zhTwPromise) {
      zhTwPromise = new Promise(function (resolve) {
        var s = document.createElement("script");
        s.id = "agy-pt-zhtw";
        s.src = "/__agy/powertools/zh-tw.js";
        s.async = true;
        s.onload = resolve;
        s.onerror = resolve;
        (document.head || document.documentElement).appendChild(s);
      });
    }
    return zhTwPromise;
  }

  function ensureLocaleAsset(lang) {
    window.__agyLanguages = LANGUAGE_LABELS;
    if (lang === "zh-TW") return ensureZhTw();
    if (!PACK_LANGS[lang]) return Promise.resolve();
    if (Object.prototype.hasOwnProperty.call(localePackCache, lang)) {
      window.__agyLocalePack = localePackCache[lang];
      return Promise.resolve();
    }
    return fetch("/__agy/api/powertools/locale?lang=" + encodeURIComponent(lang), { credentials: "same-origin" })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) {
        var pack = d && d.pack ? d.pack : null;
        localePackCache[lang] = pack;
        if (currentLang === lang && pack) window.__agyLocalePack = pack;
      })
      .catch(function () {});
  }

  function loadI18nScript() {
    if (i18nLoaded) return;
    i18nLoaded = true;
    window.__agyLanguages = LANGUAGE_LABELS;
    window.__agyInitialSettings = { enabled: true, language: currentLang };
    try { localStorage.setItem("agy-powertools-language", currentLang); } catch (e) {}
    ensureLocaleAsset(currentLang).then(function () {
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
    });
  }
  loadI18nScript();

  function applyLang(lang) {
    if (!Object.prototype.hasOwnProperty.call(LANGUAGE_LABELS, lang)) return;
    currentLang = lang;
    try {
      localStorage.setItem(KEY_LANG, lang);
      localStorage.setItem("agy-powertools-language", lang);
      localStorage.setItem(KEY_LEGACY_ZH, lang === "en" ? "0" : "1");
    } catch (e) {}
    notify();
    ensureLocaleAsset(lang).then(function () {
      if (currentLang !== lang) return;
      if (window.__agyLocalization && typeof window.__agyLocalization.apply === "function") {
        window.__agyLocalization.apply(lang, true, true);
      } else if (lang !== "en") {
        loadI18nScript();
      }
    });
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

  var overviewRetryQueued = false;
  function fetchOverview() {
    if (loadingOverview) {
      overviewRetryQueued = true;
      return Promise.resolve(overviewData);
    }
    loadingOverview = true;
    overviewRetryQueued = false;
    notify();
    return api("/__agy/api/powertools/overview").then(function (d) {
      overviewData = d;
      if (hideClaudeLocal === null && d && typeof d.hideClaudeQuota === "boolean") {
        hideClaudeQuota = d.hideClaudeQuota;
      }
      if (sidebarLimitLocal === null && d && typeof d.sidebarProjectLimit === "number" && SIDEBAR_LIMIT_OPTIONS.indexOf(d.sidebarProjectLimit) >= 0) {
        if (sidebarProjectLimit !== d.sidebarProjectLimit) {
          sidebarProjectLimit = d.sidebarProjectLimit;
          sidebarLimitApplied = false;
          clearSidebarLimitRefreshRetry();
          ensureSidebarLimitApplied({ resetExpanded: true });
        }
      }
      return d;
    }).catch(function () {
      return overviewData;
    }).then(function (d) {
      loadingOverview = false;
      notify();
      if (overviewRetryQueued) {
        overviewRetryQueued = false;
        setTimeout(function () {
          if (!document.hidden && !switchingId) fetchOverview();
        }, 120);
      }
      return d;
    });
  }

  function normalizeRunStatus(v) {
    if (typeof v === "number") return v;
    if (typeof v === "string") {
      if (v === "CASCADE_RUN_STATUS_IDLE" || v === "1") return 1;
      if (v === "CASCADE_RUN_STATUS_RUNNING" || v === "2") return 2;
      if (v === "CASCADE_RUN_STATUS_CANCELING" || v === "CASCADE_RUN_STATUS_STOPPING" || v === "3") return 3;
      if (v === "CASCADE_RUN_STATUS_WAITING_FOR_USER" || v === "4") return 4;
      var n = Number(v);
      if (isFinite(n)) return n;
    }
    return 0;
  }

  function isTerminalExecReason(reason) {
    var r = Number(reason);
    return r === 1 || r === 2 || r === 3 || r === 6 || r === 11;
  }

  function isAutoCommitTrajectory(entry) {
    if (!entry || typeof entry !== "object") return false;
    return entry.trajectoryType === 23
      || (entry.trajectoryMetadata && entry.trajectoryMetadata.trajectoryType === 23)
      || (entry.metadata && entry.metadata.trajectoryType === 23);
  }

  function isSideQuestionSummary(entry) {
    if (!entry || typeof entry !== "object") return false;
    var meta = entry.trajectoryMetadata || {};
    return entry.trajectoryType === 22
      || meta.trajectoryType === 22
      || Boolean(entry.isSideQuestion || meta.isSideQuestion)
      || Boolean(
        (entry.baseTrajectoryIdentifier && entry.baseTrajectoryIdentifier.identifier && entry.baseTrajectoryIdentifier.identifier.value)
        || (meta.baseTrajectoryIdentifier && meta.baseTrajectoryIdentifier.identifier && meta.baseTrajectoryIdentifier.identifier.value)
        || entry.parentCascadeId
        || meta.parentCascadeId
      );
  }

  function parentIdOfSummary(entry) {
    if (!entry || typeof entry !== "object") return "";
    var meta = entry.trajectoryMetadata || {};
    return String(
      meta.parentConversationId
      || entry.parentConversationId
      || meta.parentCascadeId
      || entry.parentCascadeId
      || (entry.baseTrajectoryIdentifier && entry.baseTrajectoryIdentifier.identifier && entry.baseTrajectoryIdentifier.identifier.value)
      || (meta.baseTrajectoryIdentifier && meta.baseTrajectoryIdentifier.identifier && meta.baseTrajectoryIdentifier.identifier.value)
      || ""
    ).trim();
  }

  function rootIdOfSummary(summaries, id) {
    var cur = id;
    for (var depth = 0; depth < 8 && cur; depth++) {
      var item = summaries[cur];
      if (!item) return cur;
      var meta = item.trajectoryMetadata || {};
      var root = meta.rootConversationId || item.rootConversationId || "";
      if (root && root !== cur) return root;
      var parent = parentIdOfSummary(item);
      if (!parent || parent === cur) return cur;
      cur = parent;
    }
    return cur;
  }

  function terminationReasonOf(entry) {
    if (!entry || typeof entry !== "object") return undefined;
    var execTerm = entry.executorMetadata ? entry.executorMetadata.terminationReason : undefined;
    if (execTerm != null && execTerm !== 0) return execTerm;
    if (entry.latestExecutorTerminationReason != null) return entry.latestExecutorTerminationReason;
    if (entry.terminationReason != null) return entry.terminationReason;
    return execTerm;
  }

  function isLiveTurnResponseComplete(snap) {
    if (!snap || typeof snap !== "object") return false;
    var turns = Array.isArray(snap.turns) ? snap.turns : null;
    var slice = snap.trajectorySlice;
    var steps = (slice && Array.isArray(slice.stepsInSlice)) ? slice.stepsInSlice : null;
    if (!turns || !turns.length || !steps || !steps.length) return false;
    var lastTurn = turns[turns.length - 1];
    var startIdx = lastTurn ? lastTurn.startStepIndex : null;
    if (!Number.isInteger(startIdx)) return false;
    var tail = [];
    for (var i = 0; i < steps.length; i++) {
      var step = steps[i];
      var sIdx = step && step.metadata && step.metadata.sourceTrajectoryStepInfo ? step.metadata.sourceTrajectoryStepInfo.stepIndex : -1;
      if (Number.isInteger(sIdx) && sIdx >= startIdx) tail.push(step);
    }
    if (!tail.length) return false;
    for (var j = 0; j < tail.length; j++) {
      var st = Number(tail[j] && tail[j].status || 0);
      if (st === 2 || st === 9) return false;
    }
    var last = tail[tail.length - 1];
    var lastCase = String(last && last.step && last.step.case || "");
    if (lastCase !== "plannerResponse") return false;
    var val = (last && last.step && last.step.value) || {};
    var toolCalls = Array.isArray(val.toolCalls) ? val.toolCalls : [];
    if (toolCalls.length > 0) return false;
    var respText = (typeof val.modifiedResponse === "string" && val.modifiedResponse.trim())
      ? val.modifiedResponse
      : (typeof val.response === "string" ? val.response : "");
    return Boolean(respText.trim());
  }

  function inspectTrajectorySummary(entry, waitingOverride) {
    if (!entry || typeof entry !== "object") return null;
    if (entry.killed) return { active: false, waiting: false, stopping: false };
    var st = normalizeRunStatus(entry.status);
    var reason = terminationReasonOf(entry);
    var waiting = waitingOverride != null
      ? Boolean(waitingOverride)
      : (Array.isArray(entry.waitingSteps) && entry.waitingSteps.length > 0);
    var active = st === 2 || st === 3 || st === 4 || waiting
      || (st === 1 && !isTerminalExecReason(reason) && Boolean(entry.notFullyIdle));
    if (active || st === 1 || isTerminalExecReason(reason)) {
      return { active: active, waiting: waiting || st === 4, stopping: st === 3 };
    }
    return null;
  }

  function getReduxSummaries() {
    try {
      var st = window.__agyFiber && typeof window.__agyFiber.store === "function" ? window.__agyFiber.store() : null;
      var state = st && typeof st.getState === "function" ? st.getState() : null;
      var summaries = state && state.trajectorySummaries && state.trajectorySummaries.summaries;
      return (summaries && typeof summaries === "object") ? summaries : null;
    } catch (_) {
      return null;
    }
  }

  function belongsToConversation(summaries, id, targetConvId) {
    var cur = id;
    for (var depth = 0; depth < 8 && cur; depth++) {
      var entry = summaries[cur];
      if (!entry) break;
      var meta = entry.trajectoryMetadata || {};
      var parent = parentIdOfSummary(entry);
      var root = meta.rootConversationId || entry.rootConversationId || "";
      if (parent === targetConvId || root === targetConvId) return true;
      if (!parent || parent === cur) break;
      cur = parent;
    }
    return false;
  }

  function discoverConversationSubagents(convId) {
    var out = { ids: [], metaById: {} };
    if (!convId) return out;
    try {
      var summaries = getReduxSummaries();
      if (!summaries) return out;

      var matched = [];
      var keys = Object.keys(summaries);
      for (var i = 0; i < keys.length; i++) {
        var id = keys[i];
        if (!id || id === convId) continue;
        var entry = summaries[id];
        if (!entry || isAutoCommitTrajectory(entry) || !belongsToConversation(summaries, id, convId)) continue;
        var meta = entry.trajectoryMetadata || {};
        var spec = meta.subagentSpec || {};
        var modified = Number((entry.lastModifiedTime && entry.lastModifiedTime.seconds) || (meta.createdAt && meta.createdAt.seconds) || 0);
        var isSq = isSideQuestionSummary(entry);
        var title = String(spec.role || entry.summary || spec.typeName || (isSq ? "Side question" : id.slice(0, 8))).trim();
        var inspected = inspectTrajectorySummary(entry);
        var status = entry.killed ? "killed"
          : (inspected && inspected.stopping ? "stopping"
            : (inspected && inspected.active ? "running" : "done"));
        matched.push({ id: id, title: title, status: status, modified: modified, isSideQuestion: isSq });
      }
      matched.sort(function (a, b) { return b.modified - a.modified; });
      for (var j = 0; j < matched.length && j < 16; j++) {
        out.ids.push(matched[j].id);
        out.metaById[matched[j].id] = matched[j];
      }
    } catch (_) {}
    return out;
  }

  function evaluateComposerRunning(convId, inputBox) {
    var F = window.__agyFiber;
    var found = (F && typeof F.agentState === "function") ? F.agentState(inputBox || null, convId || "") : null;
    var snap = found && found.state ? found.state : null;
    var summaries = getReduxSummaries();
    var cid = convId || (snap && typeof snap.conversationId === "string" ? snap.conversationId : "") || currentRouteConversationId();
    var summary = (cid && summaries) ? summaries[cid] : null;
    if (!snap && !summary) {
      return { known: false, running: false, provider: found ? found.provider : null, snap: null };
    }
    if ((snap && isAutoCommitTrajectory(snap)) || (summary && isAutoCommitTrajectory(summary))) {
      return { known: true, running: false, provider: found ? found.provider : null, snap: snap };
    }

    var st = snap ? normalizeRunStatus(snap.status) : normalizeRunStatus(summary && summary.status);
    var snapTr = snap ? terminationReasonOf(snap) : undefined;
    var tr = (snapTr != null && snapTr !== 0) ? snapTr : (summary ? terminationReasonOf(summary) : snapTr);

    // 1. Direct active states on the conversation itself (RUNNING / WAITING_FOR_USER / waitingSteps)
    var waitingSteps = (snap && Array.isArray(snap.waitingSteps) && snap.waitingSteps.length > 0)
      || (summary && Array.isArray(summary.waitingSteps) && summary.waitingSteps.length > 0);
    if (st === 2 || st === 4 || waitingSteps) {
      return { known: true, running: true, provider: found ? found.provider : null, snap: snap };
    }

    // 2. Scan active child trajectories (real subagents vs /btw side questions)
    var hasActiveRealSubagent = false;
    var hasActiveSideQuestion = false;
    var hasCompletedRealSubagent = false;
    if (cid && summaries) {
      var parentIsTerminalIdle = (st === 1 && isTerminalExecReason(tr));
      var keys = Object.keys(summaries);
      for (var i = 0; i < keys.length; i++) {
        var childId = keys[i];
        if (!childId || childId === cid) continue;
        var entry = summaries[childId];
        if (!entry || isAutoCommitTrajectory(entry) || !belongsToConversation(summaries, childId, cid)) continue;
        var isSq = isSideQuestionSummary(entry);
        var childStatus = inspectTrajectorySummary(entry);
        if (!childStatus || !childStatus.active) {
          if (!isSq) hasCompletedRealSubagent = true;
          continue;
        }
        // Ignore zombie child carrying only stale notFullyIdle when parent already ended terminally.
        var childSt = normalizeRunStatus(entry.status);
        var childWaiting = Array.isArray(entry.waitingSteps) && entry.waitingSteps.length > 0;
        if (parentIsTerminalIdle && childSt === 1 && !childWaiting && Boolean(entry.notFullyIdle)) {
          if (!isSq) hasCompletedRealSubagent = true;
          continue;
        }
        if (isSq) hasActiveSideQuestion = true;
        else hasActiveRealSubagent = true;
      }
    }

    // Real running subagent always lights up the parent composer beam (even if parent turned idle with terminationReason=2/4).
    if (hasActiveRealSubagent) {
      return { known: true, running: true, provider: found ? found.provider : null, snap: snap };
    }

    // 3. Background task with notFullyIdle on either Redux summary or live snapshot (matches agy-powertools):
    //    - Must NOT fire on terminal terminationReason (guards stale notFullyIdle)
    //    - Must NOT fire when ONLY /btw side questions are running
    //    - Suppress stale notFullyIdle left behind after subagents finish when the main turn
    //      is idle, has no live steps, and ended with a response-only plannerResponse (#792).
    var rawNotFullyIdle = Boolean((summary && summary.notFullyIdle) || (snap && snap.notFullyIdle));
    var staleNotFullyIdle = Boolean(
      rawNotFullyIdle
      && st === 1
      && !hasActiveRealSubagent
      && hasCompletedRealSubagent
      && isLiveTurnResponseComplete(snap)
    );
    var notFullyIdle = rawNotFullyIdle && !staleNotFullyIdle;
    var onlySideQuestions = hasActiveSideQuestion && !hasActiveRealSubagent;
    var running = Boolean(st === 1 && !isTerminalExecReason(tr) && notFullyIdle && !onlySideQuestions);
    return { known: true, running: running, provider: found ? found.provider : null, snap: snap, staleNotFullyIdle: staleNotFullyIdle };
  }

  function getSidebarConversationRunStatus(convId) {
    if (!convId) return "";
    var summaries = getReduxSummaries();
    if (!summaries) return "";
    var own = summaries[convId];
    var status = "";
    var ownStNum = own ? normalizeRunStatus(own.status) : 0;
    var ownTerminalIdle = Boolean(own && ownStNum === 1 && isTerminalExecReason(terminationReasonOf(own)));
    var activeCid = currentRouteConversationId();
    var staleOwnIdle = false;
    if (own && ownStNum === 1 && own.notFullyIdle && !ownTerminalIdle && convId === activeCid) {
      var activeEv = evaluateComposerRunning(convId);
      staleOwnIdle = Boolean(activeEv && activeEv.staleNotFullyIdle);
    }
    if (own && !isAutoCommitTrajectory(own)) {
      var ownSt = inspectTrajectorySummary(own);
      if (ownSt && ownSt.active && !(staleOwnIdle && ownStNum === 1 && !ownSt.waiting && !ownSt.stopping)) {
        status = ownSt.waiting ? "waiting" : "running";
      }
    }
    var keys = Object.keys(summaries);
    for (var i = 0; i < keys.length; i++) {
      var id = keys[i];
      if (!id || id === convId) continue;
      var entry = summaries[id];
      if (!entry || isAutoCommitTrajectory(entry)) continue;
      if (rootIdOfSummary(summaries, id) !== convId && !belongsToConversation(summaries, id, convId)) continue;
      var chSt = inspectTrajectorySummary(entry);
      if (!chSt || !chSt.active) continue;
      // Suppress zombie child entries that only have stale notFullyIdle under a terminally idle parent.
      var chStNum = normalizeRunStatus(entry.status);
      var chWaiting = Array.isArray(entry.waitingSteps) && entry.waitingSteps.length > 0;
      if (ownTerminalIdle && chStNum === 1 && !chWaiting && !chSt.stopping && Boolean(entry.notFullyIdle)) {
        continue;
      }
      if (chSt.waiting) return "waiting";
      status = "running";
    }
    return status;
  }

  window.__agyPowertoolsExec = {
    evalComposerRunning: function (convId, inputBox) {
      var r = evaluateComposerRunning(convId, inputBox);
      return r.known ? r.running : null;
    },
    runningSidebarStatus: getSidebarConversationRunStatus,
    discoverSubagents: discoverConversationSubagents,
    extractConversationIdFromPath: extractConversationIdFromPath,
    ensureSidebarLimitApplied: ensureSidebarLimitApplied,
    applySidebarProjectLimit: applySidebarProjectLimit,
    applyHideLocalMachine: applyHideLocalMachine,
    applyConfirmArchive: applyConfirmArchive,
    applyPinnedProject: applyPinnedProject,
    applyCenterConversation: applyCenterConversation,
    fixSingleTildeInScope: fixSingleTildeInScope,
    scanMarkdownDelSpans: scanMarkdownDelSpans,
    syncPinnedProjects: syncPinnedProjects,
    syncOverviewGutterReserves: syncOverviewGutterReserves
  };

  function fetchContext(convId, fresh) {
    if (!convId) return Promise.resolve(null);
    var subs = discoverConversationSubagents(convId);
    var url = "/__agy/api/powertools/context?conversationId=" + encodeURIComponent(convId) + (fresh ? "&fresh=1" : "");
    if (subs.ids.length > 0) {
      url += "&subagentIds=" + encodeURIComponent(subs.ids.join(","));
    }
    return api(url).then(function (d) {
      if (d && d.available) {
        if (Array.isArray(d.subagents)) {
          for (var i = 0; i < d.subagents.length; i++) {
            var meta = subs.metaById[d.subagents[i].id];
            if (meta) {
              d.subagents[i].title = meta.title;
              d.subagents[i].status = meta.status;
            }
          }
        }
        contextCache[convId] = { data: d, fetchedAt: Date.now() };
      }
      return d;
    }).catch(function () {
      return null;
    });
  }

  // Exact port of agy-powertools/lib/account-helpers.mjs weeklyPaceSummary
  function computeWeeklyPace(bucket, now) {
    if (!bucket || typeof bucket !== "object") return null;
    if (bucket.window !== "weekly" && !/weekly/i.test(String(bucket.bucketId || ""))) return null;
    var rawFraction = typeof bucket.remainingFraction === "number" ? bucket.remainingFraction : NaN;
    if (!isFinite(rawFraction) || rawFraction < 0 || rawFraction > 1) return null;
    var resetTimeMs = typeof bucket.resetTimeMs === "number" ? bucket.resetTimeMs : NaN;
    if (!isFinite(resetTimeMs) || resetTimeMs <= now) return null;
    if (rawFraction >= 1 && !bucket.description) return null;

    var DAY_MS = 86400000;
    var SEVEN_DAYS_MS = 7 * DAY_MS;
    var EARLY_MS = 6 * 3600000;
    var EPS = 1e-9;

    var cycleStartMs = resetTimeMs - SEVEN_DAYS_MS;
    var cycleDurationMs = Math.max(DAY_MS, resetTimeMs - cycleStartMs);
    var elapsedMs = Math.max(0, Math.min(cycleDurationMs, now - cycleStartMs));
    var remainingMs = Math.max(0, resetTimeMs - now);
    var elapsedDays = elapsedMs / DAY_MS;
    var totalDays = cycleDurationMs / DAY_MS;
    var remainingDays = remainingMs / DAY_MS;
    var totalCycleDays = Math.max(1, Math.round(totalDays));
    var dayIndex = Math.min(totalCycleDays, Math.max(1, Math.floor(elapsedDays) + 1));
    var expectedRemainingFraction = Math.max(0, Math.min(1, remainingMs / cycleDurationMs));
    var usedFraction = Math.max(0, Math.min(1, 1 - rawFraction));
    var deltaFraction = rawFraction - expectedRemainingFraction;

    var status = "steady";
    if (rawFraction >= 0.999) status = "untouched";
    else if (elapsedMs < EARLY_MS) status = "early";
    else if (deltaFraction <= -0.10 + EPS) status = "fast";
    else if (deltaFraction >= 0.05 - EPS) status = "surplus";

    var isFinalDay = remainingDays > 0 && remainingDays < 1;
    var dailyBudgetFraction = remainingDays >= 1
      ? rawFraction / remainingDays
      : (remainingDays > 0 ? rawFraction : 0);

    var projectedDaysLeft = null;
    if (elapsedMs >= EARLY_MS && usedFraction >= 0.02 - EPS && elapsedDays > 0) {
      var usedRatePerDay = usedFraction / elapsedDays;
      if (usedRatePerDay > 0) {
        projectedDaysLeft = Math.min(99, rawFraction / usedRatePerDay);
      }
    }
    var willLastUntilReset = projectedDaysLeft != null && projectedDaysLeft >= remainingDays - EPS;

    return {
      dayIndex: dayIndex,
      totalCycleDays: totalCycleDays,
      remainingFraction: rawFraction,
      expectedRemainingFraction: expectedRemainingFraction,
      deltaFraction: deltaFraction,
      status: status,
      dailyBudgetFraction: dailyBudgetFraction,
      isFinalDay: isFinalDay,
      projectedDaysLeft: projectedDaysLeft,
      willLastUntilReset: willLastUntilReset
    };
  }

  function fmtDailyPct(frac) {
    var pct = Math.max(0, Math.min(100, Number(frac || 0) * 100));
    return pct >= 10 ? String(Math.round(pct)) : pct.toFixed(1).replace(/\.0$/, "");
  }

  function fmtMoney(usd) {
    if (usd == null || !isFinite(Number(usd))) return "";
    var v = Number(usd);
    if (v > 0 && v < 0.01) return "<$0.01";
    return "$" + v.toFixed(2);
  }

  function fmtDurationMs(ms) {
    if (ms == null || !isFinite(Number(ms)) || Number(ms) <= 0) return "-";
    var sec = Number(ms) / 1000;
    var isZh = currentLang === "zh-CN" || currentLang === "zh-TW";
    if (sec < 60) {
      var s1 = sec < 10 ? sec.toFixed(1) : String(Math.round(sec));
      return isZh ? (s1 + "秒") : (s1 + "s");
    }
    var totalMin = Math.floor(sec / 60);
    var remSec = Math.round(sec % 60);
    if (totalMin < 60) {
      if (isZh) return totalMin + "分" + (remSec > 0 ? remSec + "秒" : "");
      return totalMin + "m" + (remSec > 0 ? " " + remSec + "s" : "");
    }
    var hrs = Math.floor(totalMin / 60);
    var remMin = totalMin % 60;
    if (isZh) return hrs + (currentLang === "zh-TW" ? "小時" : "小时") + (remMin > 0 ? remMin + "分" : "");
    return hrs + "h" + (remMin > 0 ? " " + remMin + "m" : "");
  }

  function fmtSpeedVal(v) {
    if (v == null || !isFinite(Number(v)) || Number(v) <= 0) return "-";
    return Number(v).toFixed(1);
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
  function isGeminiGroup(g) {
    if (!g) return false;
    if (/gemini/i.test(g.displayName || "")) return true;
    var bs = g.buckets || [];
    for (var i = 0; i < bs.length; i++) {
      if (/gemini/i.test((bs[i] && bs[i].bucketId) || "")) return true;
    }
    return false;
  }

  function filterQuotaGroups(groups) {
    if (!Array.isArray(groups) || !groups.length || !hideClaudeQuota) return groups || [];
    var onlyGemini = groups.filter(isGeminiGroup);
    return onlyGemini.length ? onlyGemini : groups;
  }

  function toggleHideClaudeQuota() {
    hideClaudeQuota = !hideClaudeQuota;
    hideClaudeLocal = hideClaudeQuota;
    saveFlag(KEY_HIDE_CLAUDE, hideClaudeQuota);
    notify();
  }

  function geminiOnlyLabel() {
    if (currentLang === "zh-CN") return hideClaudeQuota ? "仅看 Gemini" : "全部模型";
    if (currentLang === "zh-TW") return hideClaudeQuota ? "僅看 Gemini" : "全部模型";
    if (currentLang === "ja") return hideClaudeQuota ? "Gemini のみ" : "全モデル";
    if (currentLang === "ko") return hideClaudeQuota ? "Gemini만" : "전체 모델";
    if (currentLang === "th") return hideClaudeQuota ? "เฉพาะ Gemini" : "ทุกโมเดล";
    return hideClaudeQuota ? "Gemini Only" : "All Models";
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
    return filterQuotaGroups(groups);
  }
  function findBucketByWindow(group, win) {
    var bs = (group && group.buckets) || [];
    for (var i = 0; i < bs.length; i++) {
      if (bs[i].window === win) return bs[i];
    }
    return bs[0] || null;
  }
  function findExactBucket(group, win) {
    var bs = (group && group.buckets) || [];
    for (var i = 0; i < bs.length; i++) {
      if (bs[i] && bs[i].window === win && bs[i].remainingFraction != null) return bs[i];
    }
    return null;
  }
  function resolveActiveQuotaPair(modelHint) {
    var groups = activeGroups();
    if (!groups.length) return null;
    var hint = String(modelHint || "");
    if (!hint) {
      try {
        var btn = document.querySelector('[data-testid="model-selector-trigger"], [data-testid*="model"], button[aria-label*="Model"], button[aria-label*="模型"]');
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
    var toItem = function (b, win) {
      if (!b || b.remainingFraction == null) return null;
      return {
        window: win,
        fraction: b.remainingFraction,
        percent: Math.round(Math.max(0, Math.min(1, b.remainingFraction)) * 100),
        resetTimeMs: b.resetTimeMs || null
      };
    };
    var fiveH = toItem(findExactBucket(targetGroup, "5h"), "5h");
    var weekly = toItem(findExactBucket(targetGroup, "weekly"), "weekly");
    if (!fiveH && !weekly) {
      var fallback = findBucketByWindow(targetGroup, "5h");
      if (!fallback || fallback.remainingFraction == null) return null;
      fiveH = toItem(fallback, fallback.window || "5h");
    }
    return {
      groupName: shortGroupName(targetGroup.displayName),
      fiveH: fiveH,
      weekly: weekly,
      dual: Boolean(fiveH && weekly)
    };
  }

  function resolveQuotaForEffects(windowMode, modelHint) {
    var groups = activeGroups();
    if (!groups.length) return null;
    var hint = String(modelHint || "");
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
    var b5 = findBucketByWindow(targetGroup, "5h");
    var bw = findBucketByWindow(targetGroup, "weekly");
    var chosen = null;
    if (windowMode === "5h") chosen = b5;
    else if (windowMode === "weekly") chosen = bw;
    else {
      if (b5 && b5.remainingFraction != null && bw && bw.remainingFraction != null) {
        chosen = b5.remainingFraction <= bw.remainingFraction ? b5 : bw;
      } else {
        chosen = (b5 && b5.remainingFraction != null) ? b5 : bw;
      }
    }
    if (!chosen || chosen.remainingFraction == null) return null;
    return { fraction: chosen.remainingFraction, window: chosen.window || "5h" };
  }

  if (window.__agyPowertoolsEffects && typeof window.__agyPowertoolsEffects.setQuotaResolver === "function") {
    window.__agyPowertoolsEffects.setQuotaResolver(resolveQuotaForEffects);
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
    var running = !!props.running;
    var lastStep = usage && usage.lastStepIndex != null ? usage.lastStepIndex : -1;
    var estTokens = usage && usage.estimatedTokensUsed != null ? Number(usage.estimatedTokensUsed) : 0;

    var tickSt = R.useState(0);
    var setTick = tickSt[1];
    var ctxSt = R.useState(function () {
      return (convId && contextCache[convId]) ? contextCache[convId].data : null;
    });
    var ptCtx = ctxSt[0], setPtCtx = ctxSt[1];
    var ctxTabSt = R.useState("context");
    var ctxTab = ctxTabSt[0], setCtxTab = ctxTabSt[1];
    var ctxLoadingSt = R.useState(false);
    var ctxLoading = ctxLoadingSt[0], setCtxLoading = ctxLoadingSt[1];
    var popSt = R.useState(null);
    var popover = popSt[0], setPopover = popSt[1];
    var wrapRef = R.useRef(null);

    R.useEffect(function () {
      if (window.__agyPowertoolsEffects && typeof window.__agyPowertoolsEffects.setComposerState === "function") {
        window.__agyPowertoolsEffects.setComposerState(convId, running, wrapRef.current);
      }
      return function () {
        if (window.__agyPowertoolsEffects && typeof window.__agyPowertoolsEffects.setComposerState === "function") {
          window.__agyPowertoolsEffects.setComposerState("", false, null);
        }
      };
    }, [convId, running]);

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
      var lastNetCtxAt = 0;
      var runFetch = function (fresh) {
        fetchContext(convId, fresh).then(function (d) {
          if (alive && d && d.available) setPtCtx(d);
        });
      };
      var onNetCtx = function () {
        if (!alive || document.hidden) return;
        var now = Date.now();
        if (now - lastNetCtxAt < 400) return;
        lastNetCtxAt = now;
        runFetch(true);
      };
      window.addEventListener("online", onNetCtx);
      window.addEventListener("agy-network-recovered", onNetCtx);
      var t1 = setTimeout(function () { runFetch(lastStep >= 0); }, lastStep >= 0 ? 250 : 0);
      var t2 = lastStep >= 0 ? setTimeout(function () { runFetch(true); }, 1500) : null;
      return function () {
        alive = false;
        window.removeEventListener("online", onNetCtx);
        window.removeEventListener("agy-network-recovered", onNetCtx);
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
        setCtxLoading(true);
        fetchContext(convId, true).then(function (d) {
          if (d && d.available) setPtCtx(d);
          setCtxLoading(false);
        });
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

    var qp = resolveActiveQuotaPair(ptCtx && ptCtx.modelName);
    var qSingle = qp ? (qp.fiveH || qp.weekly) : null;
    var q5Color = qp && qp.fiveH ? pctColor(qp.fiveH.fraction) : undefined;
    var qWColor = qp && qp.weekly ? pctColor(qp.weekly.fraction) : undefined;
    var qSingleColor = qSingle ? pctColor(qSingle.fraction) : undefined;
    var outerCirc = 46.5; // 2 * pi * 7.4
    var innerCirc = 25.76; // 2 * pi * 4.1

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
      var cachePctNum = stepIn > 0 ? (Number(cw.cacheReadTokens || 0) / stepIn) * 100 : null;
      var cachePct = cachePctNum != null ? cachePctNum.toFixed(1) : null;
      var newInPct = cachePctNum != null ? Math.max(0, 100 - cachePctNum).toFixed(1) : null;
      var deltaStr = (cw.preCompactPercent != null && cwPct != null)
        ? (" (" + cw.preCompactPercent + "% → ~" + cwPct + "%)")
        : "";
      var footerNote = cw.compactedPending
        ? t("ctxNoteCompacted", { delta: deltaStr })
        : (cw.source === "provider-usage" ? t("ctxNoteExact") : t("ctxNoteEstimate"));

      var tel = (ptCtx && ptCtx.telemetry) || null;
      var subs = (ptCtx && Array.isArray(ptCtx.subagents)) ? ptCtx.subagents : [];
      var subTot = (ptCtx && ptCtx.subagentTotals) || null;

      var statRow = function (label, val, key) {
        if (val == null || val === "" || val === "-") return null;
        return h("div", { key: key, className: "agy-pt-stat-row" },
          h("span", { className: "agy-pt-stat-k" }, label),
          h("span", { className: "agy-pt-stat-v" }, val)
        );
      };

      var speedTriple = tel && (tel.tps || tel.peakTps || tel.latestTps)
        ? [fmtSpeedVal(tel.tps), fmtSpeedVal(tel.peakTps), fmtSpeedVal(tel.latestTps)].join(" / ") + " tok/s"
        : "";
      var modelToolTime = tel && (tel.modelTimeMs > 0 || tel.toolTimeMs > 0)
        ? fmtDurationMs(tel.modelTimeMs) + " / " + fmtDurationMs(tel.toolTimeMs)
        : "";

      return h("div", {
        "data-testid": "agy-pt-context-popover",
        role: "dialog",
        "aria-label": ctxTab === "stats" ? t("ctxTabStats") : t("ctxTitle"),
        className: "agy-pt-popover agy-overlay surface-glass bg-card text-foreground border border-border text-xs",
        style: { left: popover.left + "px", width: popover.width + "px" }
      },
        // Header with Context / Session Stats segmented tabs + Refresh button
        h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px", marginBottom: "9px" } },
          h("div", { className: "agy-pt-seg-tabs", role: "tablist", "data-testid": "agy-pt-ctx-tabs" },
            h("button", {
              type: "button",
              role: "tab",
              "aria-selected": ctxTab === "context" ? "true" : "false",
              "data-testid": "agy-pt-tab-context",
              className: "agy-pt-seg-tab" + (ctxTab === "context" ? " active" : ""),
              onClick: function () { setCtxTab("context"); }
            }, t("ctxTabContext")),
            h("button", {
              type: "button",
              role: "tab",
              "aria-selected": ctxTab === "stats" ? "true" : "false",
              "data-testid": "agy-pt-tab-stats",
              className: "agy-pt-seg-tab" + (ctxTab === "stats" ? " active" : ""),
              onClick: function () { setCtxTab("stats"); }
            }, t("ctxTabStats"))
          ),
          h("button", {
            type: "button",
            disabled: ctxLoading || !convId,
            onClick: function () {
              if (!convId) return;
              setCtxLoading(true);
              fetchContext(convId, true).then(function (d) {
                if (d && d.available) setPtCtx(d);
                setCtxLoading(false);
              });
            },
            style: { fontSize: "11px", padding: "2px 7px", borderRadius: "6px", border: "1px solid rgba(128,128,128,0.28)", background: "transparent", color: "inherit", cursor: "pointer", opacity: ctxLoading ? 0.5 : 0.88 }
          }, ctxLoading ? t("refreshing") : t("refresh"))
        ),

        ctxTab === "context"
          ? h(R.Fragment, null,
              h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px", marginBottom: "8px", fontVariantNumeric: "tabular-nums" } },
                h("span", { style: { display: "inline-flex", alignItems: "center", gap: "6px", minWidth: 0 } },
                  h("span", { style: { fontSize: "14px", fontWeight: 600 } }, headline),
                  cw.compactedPending
                    ? h("span", { style: { fontSize: "10.5px", padding: "1px 6px", borderRadius: "9999px", background: "rgba(59,130,246,0.16)", color: "#60a5fa", whiteSpace: "nowrap" } }, t("ctxCompactedEst"))
                    : (cw.compactions > 0
                        ? h("span", { style: { fontSize: "10.5px", padding: "1px 6px", borderRadius: "9999px", background: "rgba(128,128,128,0.18)", opacity: 0.88, whiteSpace: "nowrap" } }, t("ctxCompactedCount", { n: cw.compactions }))
                        : null)
                ),
                h("span", { className: "text-muted-foreground", style: { whiteSpace: "nowrap", fontSize: "11.5px" } }, capacity)
              ),
              h("div", {
                style: { display: "flex", height: "7px", gap: "1px", borderRadius: "9999px", overflow: "hidden", background: "rgba(128,128,128,0.18)", marginBottom: "9px" }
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
                style: { paddingTop: "8px", borderTop: "1px solid rgba(128,128,128,0.18)", marginBottom: "7px", fontVariantNumeric: "tabular-nums" }
              },
                h("div", { style: { display: "flex", height: "5px", borderRadius: "9999px", overflow: "hidden", background: "rgba(128,128,128,0.18)", marginBottom: "6px" } },
                  h("span", { style: { width: Math.max(0, Math.min(100, cachePctNum)) + "%", background: "#2563eb", height: "100%" } }),
                  h("span", { style: { width: Math.max(0, Math.min(100, 100 - cachePctNum)) + "%", background: "#ea580c", height: "100%" } })
                ),
                h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px", fontSize: "11px", marginBottom: "2px" } },
                  h("span", { style: { display: "inline-flex", alignItems: "center", gap: "5px" } },
                    h("span", { style: { width: "6px", height: "6px", borderRadius: "50%", background: "#2563eb" } }),
                    t("ctxCacheReuse")
                  ),
                  h("span", { style: { display: "inline-flex", alignItems: "center", gap: "6px" } },
                    h("span", { className: "text-muted-foreground" }, fmtTokens(cw.cacheReadTokens)),
                    h("span", { style: { fontWeight: 600, minWidth: "36px", textAlign: "right" } }, cachePct + "%")
                  )
                ),
                h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px", fontSize: "11px" } },
                  h("span", { style: { display: "inline-flex", alignItems: "center", gap: "5px" } },
                    h("span", { style: { width: "6px", height: "6px", borderRadius: "50%", background: "#ea580c" } }),
                    t("ctxStepNewInput")
                  ),
                  h("span", { style: { display: "inline-flex", alignItems: "center", gap: "6px" } },
                    h("span", { className: "text-muted-foreground" }, fmtTokens(cw.inputTokens)),
                    h("span", { style: { fontWeight: 600, minWidth: "36px", textAlign: "right" } }, newInPct + "%")
                  )
                )
              ),
              subs.length > 0 && h("div", {
                "data-testid": "agy-pt-ctx-subagents",
                style: { paddingTop: "8px", borderTop: "1px solid rgba(128,128,128,0.18)", marginBottom: "7px", display: "flex", flexDirection: "column", gap: "7px", fontVariantNumeric: "tabular-nums" }
              },
                h("div", { style: { display: "flex", alignItems: "center", gap: "6px", fontSize: "11.5px", fontWeight: 600 } },
                  h("span", null, t("ctxSubagentsTitle")),
                  h("span", { className: "agy-pt-sub-badge" }, String(subs.length))
                ),
                subs.slice(0, 6).map(function (s, si) {
                  var sPct = s.usedPercent != null ? Math.round(Math.max(0, Math.min(100, Number(s.usedPercent)))) : 0;
                  var metaParts = [];
                  if (s.totalTokens > 0) metaParts.push(t("statsSubTotalShort") + " " + fmtTokens(s.totalTokens));
                  if (s.cacheHitPercent != null) metaParts.push(t("statsSubCacheShort") + " " + s.cacheHitPercent + "%");
                  if (s.tps != null && s.tps > 0) metaParts.push(fmtSpeedVal(s.tps) + " tok/s");
                  if (s.costUsd != null) metaParts.push(fmtMoney(s.costUsd));
                  return h("div", {
                    key: s.id || ("sub-" + si),
                    role: s.id ? "button" : undefined,
                    tabIndex: s.id ? 0 : undefined,
                    onClick: s.id ? function (ev) {
                      ev.stopPropagation();
                      setPopover(null);
                      try {
                        var nodes = document.querySelectorAll('[data-testid="subagent-node"][data-cascade-id]');
                        for (var ni = 0; ni < nodes.length; ni++) {
                          if (nodes[ni].getAttribute("data-cascade-id") === s.id) {
                            nodes[ni].click();
                            return;
                          }
                        }
                        var rtr = window.__agyFiber && typeof window.__agyFiber.router === "function" ? window.__agyFiber.router() : window.__agyRouter;
                        if (rtr && typeof rtr.navigate === "function") {
                          rtr.navigate({ to: "/c/" + s.id });
                          return;
                        }
                      } catch (_) {}
                      window.location.href = "/c/" + encodeURIComponent(s.id);
                    } : undefined,
                    style: { display: "flex", flexDirection: "column", gap: "3px", cursor: s.id ? "pointer" : "default", padding: "3px 4px", margin: "0 -4px", borderRadius: "6px" }
                  },
                    h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "6px" } },
                      h("span", { style: { display: "inline-flex", alignItems: "center", gap: "5px", minWidth: 0 } },
                        h("span", { style: { width: "6px", height: "6px", borderRadius: "50%", background: s.status === "running" ? "#3b82f6" : "#22c55e", flexShrink: 0 } }),
                        h("span", { style: { fontWeight: 500, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, s.title || s.id.slice(0, 8))
                      ),
                      h("span", { style: { display: "inline-flex", alignItems: "center", gap: "5px", flexShrink: 0 } },
                        s.shortModel ? h("span", { className: "agy-pt-model-chip" }, s.shortModel) : null,
                        s.usedPercent != null ? h("span", { style: { fontWeight: 600, minWidth: "36px", textAlign: "right" } }, Number(s.usedPercent).toFixed(1) + "%") : null
                      )
                    ),
                    s.usedPercent != null && h("div", { style: { height: "3.5px", borderRadius: "9999px", background: "rgba(128,128,128,0.18)", overflow: "hidden" } },
                      h("div", { style: { width: sPct + "%", height: "100%", borderRadius: "9999px", background: "#2563eb" } })
                    ),
                    metaParts.length > 0 && h("div", { className: "text-muted-foreground", style: { fontSize: "10.5px", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, metaParts.join(" · "))
                  );
                })
              ),
              h("div", { className: "text-muted-foreground", style: { fontSize: "10.5px", lineHeight: 1.45 } }, footerNote)
            )
          : h("div", { "data-testid": "agy-pt-session-stats", style: { display: "flex", flexDirection: "column", gap: "2px" } },
              tel && (tel.turnCount > 0 || tel.stepCount > 0 || tel.totalTokens > 0)
                ? h(R.Fragment, null,
                    statRow(t("statsTurnsSteps"), String(tel.turnCount || 0) + " / " + String(tel.stepCount || 0), "st-turns"),
                    statRow(t("statsActualModel"), tel.actualModel || (ptCtx && ptCtx.modelName) || "", "st-model"),
                    statRow(t("statsTotalTokens"), fmtTokens(tel.totalTokens), "st-tokens"),
                    tel.costUsd != null && statRow(t("statsApiCost"), fmtMoney(tel.costUsd), "st-cost"),
                    speedTriple && statRow(t("statsSpeedTriple"), speedTriple, "st-speed"),
                    tel.cacheHitPercent != null && statRow(t("statsCacheHit"), Number(tel.cacheHitPercent).toFixed(1) + "%", "st-cache"),
                    modelToolTime && statRow(t("statsModelToolTime"), modelToolTime, "st-time"),
                    tel.avgTtftMs != null && tel.avgTtftMs > 0 && statRow(t("statsTtft"), fmtDurationMs(tel.avgTtftMs), "st-ttft"),
                    subTot && subTot.count > 0 && h("div", {
                      "data-testid": "agy-pt-stats-subagents",
                      style: { marginTop: "7px", paddingTop: "7px", borderTop: "1px solid rgba(128,128,128,0.18)", display: "flex", flexDirection: "column", gap: "2px" }
                    },
                      h("div", { style: { display: "flex", alignItems: "center", gap: "6px", fontSize: "11.5px", fontWeight: 600, marginBottom: "2px" } },
                        h("span", null, t("statsSubSummary")),
                        h("span", { className: "agy-pt-sub-badge" }, String(subTot.count))
                      ),
                      statRow(t("statsSubTokens"), fmtTokens(subTot.totalTokens) + " / " + fmtTokens((tel.totalTokens || 0) + (subTot.totalTokens || 0)), "st-sub-tok"),
                      statRow(t("statsSubReqTools"), String(subTot.requestCount || 0) + " / " + String(subTot.toolCount || 0), "st-sub-req"),
                      subTot.cacheHitPercent != null && statRow(t("statsSubCacheHit"), Number(subTot.cacheHitPercent).toFixed(1) + "%", "st-sub-cache"),
                      subTot.costUsd != null && statRow(
                        t("statsSubCost"),
                        tel.costUsd != null ? (fmtMoney(subTot.costUsd) + " / " + fmtMoney(Number(tel.costUsd) + Number(subTot.costUsd))) : fmtMoney(subTot.costUsd),
                        "st-sub-cost"
                      )
                    )
                  )
                : h("div", { className: "text-muted-foreground", style: { padding: "12px 0", textAlign: "center" } }, ctxLoading ? t("refreshing") : t("statsEmpty"))
            )
      );
    };

    var resolvePlanBadgeInfo = function (shortLabel, fullLabel, style) {
      var rawShort = String(shortLabel || "").trim();
      var rawFull = String(fullLabel || "").trim();
      var rawStyle = String(style || "").trim();
      if (!rawShort && !rawFull) return null;
      var combined = (rawShort + " " + rawFull).trim();
      if (!rawStyle) {
        if (/ultra/i.test(combined)) {
          var m = combined.match(/(?:\bultra[\s_-]*|\b)(\d+)\s*[x×](?:$|[\W_])/i);
          rawStyle = m ? ("ultra" + m[1]) : "ultra";
        } else if (/\bpro\b/i.test(combined)) rawStyle = "pro";
        else if (/plus/i.test(combined)) rawStyle = "plus";
        else if (/team|business|enterprise/i.test(combined)) rawStyle = "team";
        else if (/free|standard|default/i.test(combined)) rawStyle = "free";
        else rawStyle = "unknown";
      }
      if (!rawShort) {
        if (rawStyle.indexOf("ultra") === 0) {
          var mult = rawStyle.slice(5);
          rawShort = mult ? ("Ultra " + mult + "x") : "Ultra";
        } else if (rawStyle === "pro") rawShort = "Pro";
        else if (rawStyle === "plus") rawShort = "Plus";
        else if (rawStyle === "team") rawShort = "Team";
        else if (rawStyle === "free") rawShort = "Free";
        else rawShort = rawFull;
      }
      return { label: rawShort, full: rawFull || rawShort, style: rawStyle };
    };

    var renderQuotaPopover = function () {
      var groups = activeGroups();
      var curEmail = (overviewData && overviewData.currentEmail) || "";
      var curPlan = (overviewData && overviewData.currentPlan) || "";
      var curPlanBadge = resolvePlanBadgeInfo(
        overviewData && overviewData.currentPlanShort,
        curPlan,
        overviewData && overviewData.currentPlanStyle
      );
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
        (curEmail || curPlanBadge) && h("div", { className: "text-muted-foreground", style: { display: "flex", alignItems: "center", gap: "6px", fontSize: "11px", marginBottom: "8px", minWidth: 0 } },
          curEmail ? h("span", { style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", minWidth: 0 } }, curEmail) : null,
          curPlanBadge ? h("span", { className: "agy-pt-plan-mini", "data-plan": curPlanBadge.style, "data-testid": "agy-pt-plan-badge", title: curPlanBadge.full }, curPlanBadge.label) : null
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
                var pace = b.window === "weekly" ? computeWeeklyPace(b, Date.now()) : null;
                var activePace = pace && pace.status !== "untouched" ? pace : null;
                var expectedLeftPct = activePace ? Math.max(0, Math.min(100, activePace.expectedRemainingFraction * 100)) : null;
                var deltaPct = activePace ? Math.round(Math.abs(activePace.deltaFraction) * 100) : 0;
                var paceStatusTxt = !activePace
                  ? ""
                  : activePace.status === "early"
                    ? t("paceStarted")
                    : activePace.status === "surplus"
                      ? t("paceSurplus", { p: deltaPct })
                      : activePace.status === "fast"
                        ? t("paceAhead", { p: deltaPct })
                        : t("paceSteady");
                var paceStatusCol = !activePace
                  ? "inherit"
                  : activePace.status === "surplus"
                    ? "#22c55e"
                    : activePace.status === "fast"
                      ? "#f59e0b"
                      : "var(--muted-foreground,#9ca3af)";
                var showPaceRow2 = Boolean(activePace && activePace.status !== "early");
                var budgetTxt = showPaceRow2
                  ? (activePace.isFinalDay
                      ? t("paceFinalDay", { p: pct })
                      : t("paceDailyAvg", { p: fmtDailyPct(activePace.dailyBudgetFraction) }))
                  : "";
                var projTxt = showPaceRow2 && activePace.projectedDaysLeft != null
                  ? (activePace.willLastUntilReset
                      ? t("paceLastsReset")
                      : t("paceEstDays", { d: activePace.projectedDaysLeft.toFixed(1) }))
                  : "";
                return h("div", { key: "qb-" + gi + "-" + bi, style: { display: "flex", flexDirection: "column", gap: "3px", fontVariantNumeric: "tabular-nums" } },
                  h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "6px" } },
                    h("span", { className: "text-muted-foreground" }, b.window === "weekly" ? t("winWeekly") : t("win5h")),
                    h("span", { style: { display: "inline-flex", alignItems: "center", gap: "6px" } },
                      resetTxt ? h("span", { className: "text-muted-foreground", style: { fontSize: "10.5px" } }, resetTxt) : null,
                      h("span", { style: { fontWeight: 600, color: col, minWidth: "32px", textAlign: "right" } }, fmtPct(b.remainingFraction))
                    )
                  ),
                  h("div", { style: { position: "relative", height: "5px", borderRadius: "9999px", background: "rgba(128,128,128,0.18)" } },
                    h("div", { style: { width: pct + "%", height: "100%", borderRadius: "9999px", background: col } }),
                    expectedLeftPct != null && h("div", {
                      "aria-hidden": "true",
                      style: {
                        position: "absolute",
                        top: "-2px",
                        bottom: "-2px",
                        left: expectedLeftPct.toFixed(1) + "%",
                        width: "1.5px",
                        borderRadius: "1px",
                        background: "var(--foreground,#e4e4e7)",
                        opacity: 0.55,
                        transform: "translateX(-50%)",
                        pointerEvents: "none"
                      }
                    })
                  ),
                  activePace && h("div", {
                    "data-testid": "agy-pt-quota-pace",
                    style: { display: "flex", flexDirection: "column", gap: "1.5px", paddingTop: "2px", fontSize: "10.5px", lineHeight: 1.35 }
                  },
                    h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "6px" } },
                      h("span", { className: "text-muted-foreground" }, t("paceDayOf", { d: activePace.dayIndex, t: activePace.totalCycleDays })),
                      h("span", { style: { color: paceStatusCol, fontWeight: 600, whiteSpace: "nowrap" } }, paceStatusTxt)
                    ),
                    showPaceRow2 && h("div", { className: "text-muted-foreground", style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "6px" } },
                      h("span", { style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, budgetTxt),
                      projTxt ? h("span", { style: { whiteSpace: "nowrap", flexShrink: 0 } }, projTxt) : null
                    )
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

      // 2. Concentric Dual Quota Ring (outer = 5h, inner = weekly; falls back to single ring if only 1 bucket exists)
      qp && (qp.dual ? h("button", {
        type: "button",
        "data-testid": "agy-pt-quota-trigger",
        "data-window": "both",
        "data-percent": qp.fiveH.percent + "/" + qp.weekly.percent,
        "aria-label": qp.groupName + " " + t("win5h") + " " + qp.fiveH.percent + "%, " + t("winWeekly") + " " + qp.weekly.percent + "%",
        "aria-expanded": popover && popover.kind === "quota" ? "true" : "false",
        title: qp.groupName + " · " + t("win5h") + " " + qp.fiveH.percent + "% / " + t("winWeekly") + " " + qp.weekly.percent + "%",
        className: "agy-pt-icon-btn text-muted-foreground",
        style: { gap: "4px" },
        onClick: function () { togglePopover("quota", 276); }
      },
        h("svg", { width: 17, height: 17, viewBox: "0 0 18 18", "data-testid": "agy-dual-quota-ring", "aria-hidden": "true", style: { flexShrink: 0 } },
          h("circle", { cx: 9, cy: 9, r: 7.4, fill: "none", stroke: q5Color || "currentColor", strokeOpacity: 0.2, strokeWidth: 2 }),
          qp.fiveH.percent > 0 && h("circle", {
            cx: 9, cy: 9, r: 7.4, fill: "none", stroke: q5Color || "currentColor", strokeWidth: 2,
            strokeLinecap: "round",
            strokeDasharray: outerCirc,
            strokeDashoffset: outerCirc * (1 - Math.min(100, Math.max(0, qp.fiveH.percent)) / 100),
            transform: "rotate(-90 9 9)",
            "data-ring": "5h"
          }),
          h("circle", { cx: 9, cy: 9, r: 4.1, fill: "none", stroke: qWColor || "currentColor", strokeOpacity: 0.22, strokeWidth: 2 }),
          qp.weekly.percent > 0 && h("circle", {
            cx: 9, cy: 9, r: 4.1, fill: "none", stroke: qWColor || "currentColor", strokeWidth: 2,
            strokeLinecap: "round",
            strokeDasharray: innerCirc,
            strokeDashoffset: innerCirc * (1 - Math.min(100, Math.max(0, qp.weekly.percent)) / 100),
            transform: "rotate(-90 9 9)",
            "data-ring": "weekly"
          })
        ),
        h("span", { style: { display: "inline-flex", alignItems: "center", gap: "3px", fontVariantNumeric: "tabular-nums" } },
          h("span", { style: q5Color ? { color: q5Color } : undefined, "data-testid": "agy-pt-quota-5h-label" }, qp.fiveH.percent + "%"),
          h("span", { style: { opacity: 0.45, fontSize: "0.85em" }, "aria-hidden": "true" }, "/"),
          h("span", { style: qWColor ? { color: qWColor } : undefined, "data-testid": "agy-pt-quota-weekly-label" }, qp.weekly.percent + "%")
        )
      ) : (qSingle && h("button", {
        type: "button",
        "data-testid": "agy-pt-quota-trigger",
        "data-window": qSingle.window,
        "aria-label": t("quotaTip", { g: qp.groupName }) + " " + qSingle.percent + "%",
        "aria-expanded": popover && popover.kind === "quota" ? "true" : "false",
        title: t("quotaTip", { g: qp.groupName }),
        className: "agy-pt-icon-btn text-muted-foreground",
        style: { color: qSingleColor },
        onClick: function () { togglePopover("quota", 276); }
      },
        h("svg", { width: 15, height: 15, viewBox: "0 0 18 18", "aria-hidden": "true", style: { flexShrink: 0 } },
          h("circle", { cx: 9, cy: 9, r: 6.5, fill: "none", stroke: "currentColor", strokeOpacity: 0.22, strokeWidth: 1.9 }),
          h("circle", {
            cx: 9, cy: 9, r: 6.5, fill: "none", stroke: "currentColor", strokeWidth: 1.9,
            strokeLinecap: "round",
            strokeDasharray: ringCirc,
            strokeDashoffset: ringCirc * (1 - Math.min(100, Math.max(0, qSingle.percent)) / 100),
            transform: "rotate(-90 9 9)"
          }),
          h("path", { d: "M9.6 5.5L7.1 9.4H9.1L8.4 12.5L10.9 8.6H8.9Z", fill: "currentColor" })
        ),
        h("span", null, qSingle.percent + "%")
      ))),

      popover && popover.kind === "context" ? renderContextPopover() : null,
      popover && popover.kind === "quota" ? renderQuotaPopover() : null
    );
  }

  window.__agyPowertoolsComposerSlot = PowertoolsComposerSlot;

  // 5b. Runtime Composer Slot Mount (2.38+ zero-regex mount beside native context indicator / send button)
  var runtimeComposerHosts = new Set();

  var SAFE_CONVERSATION_ID_RE = /^[a-zA-Z0-9][a-zA-Z0-9_~-]{0,127}$/;

  function extractConversationIdFromPath(raw, allowComposite) {
    if (typeof raw !== "string" || !raw) return "";
    var match = /^\/c\/([^/?#]+)(?:[/?#]|$)/.exec(raw);
    if (!match) return "";
    var parts = allowComposite === false ? [match[1]] : match[1].split("+");
    var first = "";
    for (var i = 0; i < parts.length; i++) {
      if (!parts[i]) return "";
      var decoded = "";
      try { decoded = decodeURIComponent(parts[i]); } catch (_) { return ""; }
      if (!SAFE_CONVERSATION_ID_RE.test(decoded)) return "";
      if (i === 0) first = decoded;
    }
    return first;
  }

  function currentRouteConversationId() {
    return extractConversationIdFromPath(window.location.pathname || "", true);
  }

  function extractComposerAgentMetrics(inputBox, convId) {
    var ev = evaluateComposerRunning(convId, inputBox);
    var snap = ev.snap;
    var usage = snap ? (snap.contextWindowUsage || null) : null;
    var compacted = false;
    if (snap && usage) {
      var steps = (snap.trajectorySlice && snap.trajectorySlice.stepsInSlice) || [];
      for (var i = steps.length - 1; i >= 0; i--) {
        var f = steps[i];
        var n = f && f.metadata && f.metadata.sourceTrajectoryStepInfo && f.metadata.sourceTrajectoryStepInfo.stepIndex != null
          ? f.metadata.sourceTrajectoryStepInfo.stepIndex
          : -1;
        if (n >= 0 && n < usage.lastStepIndex) break;
        if (n >= 0 && f.type === 23 && f.status === 3 && (!f.step || f.step.case !== "checkpoint" || !(f.step.value && f.step.value.intentOnly))) {
          compacted = true;
          break;
        }
      }
    }
    return { provider: ev.provider || null, usage: usage, compacted: compacted, running: Boolean(ev.running) };
  }

  function findNativeContextIndicator(inputBox) {
    if (!inputBox) return null;
    var nodes = inputBox.querySelectorAll('[data-testid="context-usage-indicator"]');
    for (var i = 0; i < nodes.length; i++) {
      if (!nodes[i].closest(".agy-pt-runtime-host, .agy-pt-composer-group")) {
        return nodes[i];
      }
    }
    return null;
  }

  function findComposerToolbarAnchor(inputBox) {
    if (!inputBox) return null;
    // 1. Best anchor on 2.38+: native context-usage-indicator button right beside Send/Mic.
    var nativeCtx = findNativeContextIndicator(inputBox);
    if (nativeCtx && nativeCtx.parentElement) {
      return { parent: nativeCtx.parentElement, before: nativeCtx };
    }
    // 2. Semantic 2.38+ footer right-side action group (.agy-composer-footer > last div: [permissions, context, mic/send]).
    var footer = inputBox.querySelector(".agy-composer-footer");
    if (footer && footer.children.length >= 2) {
      var rightGroup = footer.lastElementChild;
      if (rightGroup && rightGroup.tagName === "DIV") {
        var rightChildren = rightGroup.children;
        var beforeNode = null;
        for (var r = 0; r < rightChildren.length; r++) {
          var ch = rightChildren[r];
          if (ch.classList && ch.classList.contains("agy-pt-runtime-host")) continue;
          var btn = ch.tagName === "BUTTON" ? ch : (ch.querySelector && ch.querySelector("button"));
          var lbl = btn ? ((btn.getAttribute("aria-label") || "") + " " + (btn.getAttribute("title") || "") + " " + (btn.getAttribute("data-testid") || "")).toLowerCase() : "";
          if ((btn && btn.type === "submit") || /\b(send|stop|cancel|submit|mic|voice|record|dictat|audio|live)\b|发送|停止|取消|语音|麦克风/.test(lbl)) {
            beforeNode = ch;
            break;
          }
        }
        if (!beforeNode) {
          for (var f = 0; f < rightChildren.length; f++) {
            if (!(rightChildren[f].classList && rightChildren[f].classList.contains("agy-pt-runtime-host"))) {
              beforeNode = rightChildren[f];
              break;
            }
          }
        }
        return { parent: rightGroup, before: beforeNode };
      }
    }
    // 3. Fallback (older bundles without .agy-composer-footer): right before Send / Stop / Mic button.
    var btns = inputBox.querySelectorAll("button");
    for (var i = btns.length - 1; i >= 0; i--) {
      var b = btns[i];
      if (b.closest('.agy-pt-runtime-host, .agy-pt-composer-group, [role="menu"], [role="dialog"]')) continue;
      var bl = ((b.getAttribute("aria-label") || "") + " " + (b.getAttribute("title") || "") + " " + (b.getAttribute("data-testid") || "")).toLowerCase();
      if (b.type === "submit" || /\b(send|stop|cancel|submit|mic|voice|record|dictat|live)\b|发送|停止|取消|语音|麦克风/.test(bl)) {
        if (b.parentElement) return { parent: b.parentElement, before: b };
      }
    }
    return null;
  }

  function RuntimeComposerSlotBridge(props) {
    var R = props.React;
    var inputBox = props.inputBox;
    var statePair = R.useState(function () {
      var cid = currentRouteConversationId();
      var m = extractComposerAgentMetrics(inputBox, cid);
      return { convId: cid, usage: m.usage, compacted: m.compacted, running: m.running };
    });
    var snap = statePair[0], setSnap = statePair[1];

    R.useEffect(function () {
      var unsub = null;
      var subscribedProvider = null;
      var unsubStore = null;
      var subscribedStore = null;
      var sync = function () {
        var cid = currentRouteConversationId();
        var m = extractComposerAgentMetrics(inputBox, cid);
        if (m.provider && m.provider !== subscribedProvider && typeof m.provider.subscribe === "function") {
          if (unsub) { try { unsub(); } catch (_) {} unsub = null; }
          subscribedProvider = m.provider;
          try { unsub = m.provider.subscribe(sync); } catch (_) { unsub = null; }
        }
        var reduxStore = window.__agyFiber && typeof window.__agyFiber.store === "function" ? window.__agyFiber.store(inputBox) : null;
        if (reduxStore && reduxStore !== subscribedStore && typeof reduxStore.subscribe === "function") {
          if (unsubStore) { try { unsubStore(); } catch (_) {} unsubStore = null; }
          subscribedStore = reduxStore;
          try { unsubStore = reduxStore.subscribe(sync); } catch (_) { unsubStore = null; }
        }
        setSnap(function (prev) {
          if (prev.convId === cid && prev.usage === m.usage && prev.compacted === m.compacted && prev.running === m.running) {
            return prev;
          }
          return { convId: cid, usage: m.usage, compacted: m.compacted, running: m.running };
        });
      };
      sync();
      var timer = setInterval(sync, 1000);
      window.addEventListener("popstate", sync);
      return function () {
        clearInterval(timer);
        window.removeEventListener("popstate", sync);
        if (unsub) { try { unsub(); } catch (_) {} }
        if (unsubStore) { try { unsubStore(); } catch (_) {} }
      };
    }, [inputBox]);

    // Hide duplicate native 2.38+ context indicator while our upgraded Powertools context ring is showing.
    R.useEffect(function () {
      var nativeCtx = findNativeContextIndicator(inputBox);
      if (!nativeCtx) return;
      var ptCtx = snap.convId && contextCache[snap.convId] ? contextCache[snap.convId].data : null;
      var hasPowertoolsCtx = Boolean(
        (ptCtx && ptCtx.contextWindow && Number(ptCtx.contextWindow.usedTokens) > 0) ||
        (snap.usage && Number(snap.usage.estimatedTokensUsed || 0) > 0 && Number(snap.usage.maxContextTokens || 0) > 0)
      );
      if (hasPowertoolsCtx) {
        nativeCtx.setAttribute("data-agy-pt-hidden-native", "1");
      } else {
        nativeCtx.removeAttribute("data-agy-pt-hidden-native");
      }
      return function () {
        if (nativeCtx && nativeCtx.isConnected) {
          nativeCtx.removeAttribute("data-agy-pt-hidden-native");
        }
      };
    }, [inputBox, snap.convId, snap.usage]);

    return R.createElement(PowertoolsComposerSlot, {
      React: R,
      conversationId: snap.convId,
      usage: snap.usage,
      compacted: snap.compacted,
      running: snap.running
    });
  }

  function ensureRuntimeComposerSlot() {
    if (location.pathname.indexOf("/__agy/") === 0) return;
    // Prune detached hosts first.
    runtimeComposerHosts.forEach(function (host) {
      if (!host.isConnected) {
        if (host.__agyPtRoot) {
          try { host.__agyPtRoot.unmount(); } catch (_) {}
          host.__agyPtRoot = null;
        }
        runtimeComposerHosts.delete(host);
      }
    });

    var hostReact = window.__agyReact || window.React;
    var hostCreateRoot = (typeof window.__agyCreateRoot === "function" && window.__agyCreateRoot) ||
      (window.ReactDOM && typeof window.ReactDOM.createRoot === "function" && window.ReactDOM.createRoot) || null;
    if (!hostReact || !hostCreateRoot) return;
    var boxes = document.querySelectorAll('[data-testid="agent-input-box"]');
    for (var i = 0; i < boxes.length; i++) {
      var box = boxes[i];
      // If legacy <=2.36 patched PowertoolsComposerSlot is already mounted inside this composer, skip.
      var groups = box.querySelectorAll(".agy-pt-composer-group");
      var hasLegacy = false;
      for (var g = 0; g < groups.length; g++) {
        if (!groups[g].closest(".agy-pt-runtime-host")) {
          hasLegacy = true;
          break;
        }
      }
      if (hasLegacy) {
        var oldHost = box.querySelector(".agy-pt-runtime-host");
        if (oldHost) {
          if (oldHost.__agyPtRoot) {
            try { oldHost.__agyPtRoot.unmount(); } catch (_) {}
            oldHost.__agyPtRoot = null;
          }
          if (oldHost.parentNode) oldHost.parentNode.removeChild(oldHost);
          runtimeComposerHosts.delete(oldHost);
        }
        continue;
      }

      var existingHost = box.querySelector(".agy-pt-runtime-host");
      var anchor = findComposerToolbarAnchor(box);
      if (!anchor || !anchor.parent) continue;
      if (existingHost && existingHost.isConnected) {
        // Keep our host aligned in the right-side toolbar group right before nativeCtx / mic / send.
        if (existingHost.parentElement !== anchor.parent || (anchor.before && existingHost.nextElementSibling !== anchor.before)) {
          if (anchor.before && anchor.before.parentElement === anchor.parent) {
            anchor.parent.insertBefore(existingHost, anchor.before);
          } else {
            anchor.parent.appendChild(existingHost);
          }
        }
        continue;
      }

      var host = document.createElement("span");
      host.className = "agy-pt-runtime-host";
      host.setAttribute("data-agy-pt-runtime", "1");
      host.setAttribute("data-agy-no-translate", "1");
      if (anchor.before && anchor.before.parentElement === anchor.parent) {
        anchor.parent.insertBefore(host, anchor.before);
      } else {
        anchor.parent.appendChild(host);
      }
      try {
        var root = hostCreateRoot(host);
        host.__agyPtRoot = root;
        runtimeComposerHosts.add(host);
        root.render(hostReact.createElement(RuntimeComposerSlotBridge, { React: hostReact, inputBox: box }));
      } catch (err) {
        if (host.parentNode) host.parentNode.removeChild(host);
        console.error("[agy] runtime composer mount failed:", err);
      }
    }
  }

  // 6. Native-Matching Top-Right Header Entry Button (accessible on every screen)
  function updateHeaderButtonBadge() {
    var btn = document.getElementById("agy-pt-header-btn");
    if (!btn) return;
    btn.title = t("headerHubLabel");
    btn.setAttribute("aria-label", t("headerHubLabel"));
    var ps = window.__agyWebPush && window.__agyWebPush.getState ? window.__agyWebPush.getState() : null;
    btn.setAttribute("data-push-on", ps && ps.status === "on" ? "1" : "0");
  }

  function isTopRightVisibleButton(b) {
    if (!b || b.id === "agy-pt-header-btn") return false;
    if (b.closest('[role="dialog"], [role="menu"], #agy-pt-backdrop, [data-testid="agy-pt-context-popover"], [data-testid="agy-pt-quota-popover"]')) return false;
    var rect = b.getBoundingClientRect ? b.getBoundingClientRect() : null;
    return Boolean(rect && rect.width >= 18 && rect.height >= 18 && rect.top >= -4 && rect.top <= 84 && rect.right >= window.innerWidth * 0.45);
  }

  function findHeaderSettingsButton() {
    var buttons = document.querySelectorAll("button");
    var fallbackSearch = null;
    for (var i = 0; i < buttons.length; i++) {
      var b = buttons[i];
      if (!isTopRightVisibleButton(b)) continue;
      var label = ((b.getAttribute("aria-label") || "") + " " + (b.getAttribute("title") || "") + " " + (b.getAttribute("data-testid") || "")).trim();
      if (/\bsettings\b|设置|設定/i.test(label)) return b;
      if (/\bsearch\b|搜索|搜尋/i.test(label)) fallbackSearch = b;
    }
    if (fallbackSearch && fallbackSearch.nextElementSibling && fallbackSearch.nextElementSibling.tagName === "BUTTON") {
      return fallbackSearch.nextElementSibling;
    }
    if (fallbackSearch) return fallbackSearch;

    // Mobile portrait conversation view (2.38+): mobile-title-bar right side.
    var mobileTitleBar = document.querySelector('[data-testid="mobile-title-bar"]');
    if (mobileTitleBar) {
      var mobileAux = mobileTitleBar.querySelector('[data-testid="mobile-toggle-aux-sidebar"]');
      if (isTopRightVisibleButton(mobileAux)) return mobileAux;
      var tbBtns = mobileTitleBar.querySelectorAll("button");
      for (var j = tbBtns.length - 1; j >= 0; j--) {
        var tid = tbBtns[j].getAttribute("data-testid") || "";
        if (tid === "mobile-back-to-home" || tid === "titlebar-custom-back-button") continue;
        if (isTopRightVisibleButton(tbBtns[j])) return tbBtns[j];
      }
    }

    // Desktop / tablet / mobile landscape titlebar right cluster (2.38+: toggle-maximize-pane / toggle-aux-sidebar).
    var desktopAnchor =
      document.querySelector('[data-testid="toggle-maximize-pane"]') ||
      document.querySelector('[data-testid="toggle-aux-sidebar"]');
    if (isTopRightVisibleButton(desktopAnchor)) return desktopAnchor;

    // Generic fallback: any visible top-right action button (e.g. More / Review Changes in landscape/desktop).
    var rightmost = null;
    var rightmostLeft = -1;
    for (var k = 0; k < buttons.length; k++) {
      var cand = buttons[k];
      if (!isTopRightVisibleButton(cand)) continue;
      if (cand.closest('[data-testid="agent-input-box"], [role="navigation"]')) continue;
      var ctid = cand.getAttribute("data-testid") || "";
      if (ctid === "mobile-back-to-home" || ctid === "titlebar-custom-back-button") continue;
      var cr = cand.getBoundingClientRect();
      if (cr.top <= 64 && cr.right >= window.innerWidth * 0.65 && cr.left > rightmostLeft) {
        rightmostLeft = cr.left;
        rightmost = cand;
      }
    }
    return rightmost;
  }

  function createHeaderButtonEl() {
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
    return btn;
  }

  function ensureHeaderButton() {
    if (location.pathname.indexOf("/__agy/") === 0) return;
    var anchor = findHeaderSettingsButton();
    var existing = document.getElementById("agy-pt-header-btn");
    if (anchor && anchor.parentElement) {
      if (existing && existing.isConnected && existing.getAttribute("data-agy-floating") !== "1" && existing.parentElement === anchor.parentElement) {
        var er = existing.getBoundingClientRect ? existing.getBoundingClientRect() : null;
        if (er && er.width > 0 && er.height > 0 && er.top >= -4 && er.top <= 96) {
          updateHeaderButtonBadge();
          return;
        }
      }
      if (existing && existing.parentNode) existing.parentNode.removeChild(existing);
      var btn = createHeaderButtonEl();
      anchor.parentElement.insertBefore(btn, anchor);
      updateHeaderButtonBadge();
      return;
    }
    // No native top-right header buttons (e.g. Desktop/Landscape New Conversation): keep a subtle top-right entry.
    if (existing && existing.isConnected && existing.getAttribute("data-agy-floating") === "1") {
      updateHeaderButtonBadge();
      return;
    }
    if (existing && existing.parentNode) existing.parentNode.removeChild(existing);
    if (!document.body) return;
    var floatingBtn = createHeaderButtonEl();
    floatingBtn.setAttribute("data-agy-floating", "1");
    floatingBtn.style.cssText = "position:fixed;top:max(8px,env(safe-area-inset-top,8px));right:max(10px,env(safe-area-inset-right,10px));z-index:60;";
    document.body.appendChild(floatingBtn);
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
    if (tab === "accounts" || tab === "motion" || tab === "settings") activeTab = tab;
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
    html += '<div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0">';
    html += '<button type="button" class="agy-pt-btn sm' + (hideClaudeQuota ? " gemini-on" : "") + '" id="agy-pt-toggle-gemini-only" aria-pressed="' + (hideClaudeQuota ? "true" : "false") + '">'
      + '<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2l2.4 7.2L22 12l-7.6 2.8L12 22l-2.4-7.2L2 12l7.6-2.8L12 2z"/></svg>'
      + "<span>" + esc(geminiOnlyLabel()) + "</span></button>";
    html += '<button type="button" class="agy-pt-btn sm" id="agy-pt-refresh"' + (loadingOverview || switchingId ? " disabled" : "") + ">"
      + '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><polyline points="21 3 21 9 15 9"/></svg>'
      + "<span>" + esc(loadingOverview ? t("refreshing") : t("refreshAll")) + "</span></button>";
    html += "</div></div>";

    if (!accts.length) {
      html += '<div class="agy-pt-card" style="text-align:center;padding:24px 16px"><div class="agy-pt-sub">'
        + esc(loadingOverview ? t("noAccountsLoading") : t("noAccountsEmpty")) + "</div></div>";
      return html;
    }

    function groupSortRank(g) {
      var s = String((g && g.displayName) || "").toLowerCase();
      var bs = (g && g.buckets) || [];
      for (var k = 0; k < bs.length; k++) s += " " + String((bs[k] && bs[k].bucketId) || "").toLowerCase();
      if (s.indexOf("gemini") !== -1) return 0;
      if (/claude|gpt|\b3p\b/.test(s)) return 1;
      if (s.indexOf("argon") !== -1) return 2;
      return 3;
    }

    var sorted = accts.slice().sort(function (a, b) {
      if (a.active !== b.active) return a.active ? -1 : 1;
      return String(a.email || "").toLowerCase().localeCompare(String(b.email || "").toLowerCase());
    });

    function renderPlanBadgeHTML(shortLabel, fullLabel, style) {
      var rawShort = String(shortLabel || "").trim();
      var rawFull = String(fullLabel || "").trim();
      var rawStyle = String(style || "").trim();
      if (!rawShort && !rawFull) return "";
      var combined = (rawShort + " " + rawFull).trim();
      if (!rawStyle) {
        if (/ultra/i.test(combined)) {
          var m = combined.match(/(?:\bultra[\s_-]*|\b)(\d+)\s*[x×](?:$|[\W_])/i);
          rawStyle = m ? ("ultra" + m[1]) : "ultra";
        } else if (/\bpro\b/i.test(combined)) rawStyle = "pro";
        else if (/plus/i.test(combined)) rawStyle = "plus";
        else if (/team|business|enterprise/i.test(combined)) rawStyle = "team";
        else if (/free|standard|default/i.test(combined)) rawStyle = "free";
        else rawStyle = "unknown";
      }
      if (!rawShort) {
        if (rawStyle.indexOf("ultra") === 0) {
          var mult = rawStyle.slice(5);
          rawShort = mult ? ("Ultra " + mult + "x") : "Ultra";
        } else if (rawStyle === "pro") rawShort = "Pro";
        else if (rawStyle === "plus") rawShort = "Plus";
        else if (rawStyle === "team") rawShort = "Team";
        else if (rawStyle === "free") rawShort = "Free";
        else rawShort = rawFull;
      }
      return '<span class="agy-pt-plan-mini" data-plan="' + esc(rawStyle) + '" title="' + esc(rawFull || rawShort) + '">' + esc(rawShort) + "</span>";
    }

    for (var i = 0; i < sorted.length; i++) {
      var a = sorted[i];
      var display = a.alias ? a.alias : a.email;
      var planBadgeHTML = renderPlanBadgeHTML(a.tierShort, a.tierName, a.tierStyle);
      var subLine = a.alias
        ? [a.email, !planBadgeHTML ? a.tierName : ""].filter(Boolean).join(" · ")
        : [!planBadgeHTML ? a.tierName : "", a.name].filter(Boolean).join(" · ");
      var initial = (display || "A").trim().charAt(0).toUpperCase();

      html += '<div class="agy-pt-card' + (a.active ? " active" : "") + '">';
      html += '<div class="agy-pt-card-head">';
      html += '<div class="agy-pt-card-title-row">';
      html += '<div class="agy-pt-avatar">' + esc(initial) + "</div>";
      html += '<div style="min-width:0"><div class="agy-pt-email-row"><span class="agy-pt-email">' + esc(display) + "</span>" + planBadgeHTML + "</div>";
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

      var groups = filterQuotaGroups((a.groups || []).slice()).sort(function (x, y) {
        var rx = groupSortRank(x), ry = groupSortRank(y);
        if (rx !== ry) return rx - ry;
        return String(x.displayName || "").toLowerCase().localeCompare(String(y.displayName || "").toLowerCase());
      });
      if (!groups.length) {
        html += '<div class="agy-pt-sub">' + esc(t("noQuotaCache")) + "</div>";
      } else {
        for (var gIdx = 0; gIdx < groups.length; gIdx++) {
          var g = groups[gIdx];
          var bs = (g.buckets || []).slice().sort(function (x, y) {
            return (x.window === "5h" ? 0 : 1) - (y.window === "5h" ? 0 : 1);
          });
          html += '<div class="agy-pt-group"><div class="agy-pt-gname"><span>' + esc(shortGroupName(g.displayName)) + "</span></div>";
          if (hideClaudeQuota && groups.length === 1 && bs.length >= 2) {
            html += '<div class="agy-pt-gemini-dual">';
            for (var dIdx = 0; dIdx < bs.length; dIdx++) {
              var db = bs[dIdx];
              var dpct = db.remainingFraction != null ? Math.round(Math.max(0, Math.min(1, db.remainingFraction)) * 100) : 0;
              var dcol = pctColor(db.remainingFraction);
              var dWin = db.window === "weekly" ? t("winWeekly") : t("win5h");
              var dReset = fmtReset(db.resetTimeMs);
              html += '<div class="agy-pt-gemini-cell">'
                + '<div class="agy-pt-qtop">'
                + '<span style="color:var(--muted-foreground,#9ca3af)">' + esc(dWin) + "</span>"
                + '<span style="font-weight:600;color:' + dcol + '">' + fmtPct(db.remainingFraction) + "</span>"
                + "</div>"
                + '<div class="agy-pt-bar-bg"><div class="agy-pt-bar-fg" style="width:' + dpct + "%;background:" + dcol + '"></div></div>'
                + (dReset ? '<div class="agy-pt-gemini-reset">' + esc(dReset) + "</div>" : "")
                + "</div>";
            }
            html += "</div>";
          } else {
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

    // Card 1: Push Notifications (Native iOS APNs when running inside iOS companion app)
    var nativeApp = window.__agyNativeApp;
    html += '<div class="agy-pt-card">';
    if (nativeApp && nativeApp.isNative) {
      var nState = (typeof nativeApp.getState === "function" ? nativeApp.getState() : null) || {};
      var nEnabled = nState.apnsEnabled !== false;
      var nBadgeClass = !nEnabled ? "muted" : (nState.apnsReady ? "green" : "amber");
      var nBadgeText = !nEnabled
        ? esc(t("pushOff"))
        : (nState.apnsReady
          ? (currentLang.indexOf("zh") === 0 ? "原生推送已就绪" : "Native Push Ready")
          : (currentLang.indexOf("zh") === 0 ? "待配置或授权" : "Setup Needed"));
      html += '<div class="agy-pt-card-head" style="margin-bottom:6px">';
      html += '<div class="agy-pt-card-title-row">';
      html += '<div class="agy-pt-sec-icon ' + (nEnabled && nState.apnsReady ? "green" : "blue") + '">'
        + '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'
        + '<path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/>'
        + '<path d="M13.73 21a2 2 0 0 1-3.46 0"/>'
        + "</svg></div>";
      html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(t("pushTitle")) + "</div></div>";
      html += "</div>";
      html += '<span class="agy-pt-pill-badge ' + nBadgeClass + '">' + nBadgeText + "</span>";
      html += "</div>";
      html += '<div class="agy-pt-sub" style="margin-top:0;margin-bottom:8px">'
        + esc(currentLang.indexOf("zh") === 0
          ? "已接入 iPhone 系统原生推送，无论连公网域名还是局域网直连，任务完成或等待确认都会第一时间震动提醒。"
          : "Connected to native iOS push notifications across both LAN and public routes.")
        + "</div>";
      if (nEnabled && nState.apnsHint) {
        html += '<div class="agy-pt-callout" style="margin-bottom:8px">' + esc(nState.apnsHint) + "</div>";
      }
      html += '<div class="agy-pt-actions">';
      if (nEnabled) {
        html += '<button type="button" class="agy-pt-btn primary" id="agy-pt-apns-test">' + esc(t("pushTestBtn")) + "</button>"
          + '<button type="button" class="agy-pt-btn ghost-danger" id="agy-pt-apns-disable">' + esc(t("pushDisableBtn")) + "</button>";
      } else {
        html += '<button type="button" class="agy-pt-btn primary" id="agy-pt-apns-enable">' + esc(t("pushEnableBtn")) + "</button>";
      }
      html += '<button type="button" class="agy-pt-btn" id="agy-pt-native-settings">' + esc(currentLang.indexOf("zh") === 0 ? "App 设置" : "App Settings") + "</button>"
        + "</div>";
    } else {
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

    // Language Selector (all 12 languages from agy-powertools)
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(t("langLabel")) + '</div><div class="agy-pt-sub">' + esc(t("langDesc")) + "</div></div>";
    html += '<div class="agy-pt-select-wrap"><select id="agy-pt-lang-select" class="agy-pt-select" aria-label="' + esc(t("langLabel")) + '">';
    for (var li = 0; li < SUPPORTED_LANGS.length; li++) {
      var lcode = SUPPORTED_LANGS[li];
      html += '<option value="' + esc(lcode) + '"' + (currentLang === lcode ? " selected" : "") + ">" + esc(LANGUAGE_LABELS[lcode]) + "</option>";
    }
    html += "</select>";
    html += '<span class="agy-pt-select-chevron" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg></span>';
    html += "</div></div>";

    // Compact Layout Toggle Switch
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(t("compactLabel")) + '</div><div class="agy-pt-sub">' + esc(t("compactDesc")) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-switch-compact" class="agy-pt-switch" aria-checked="' + (compactEnabled ? "true" : "false") + '" aria-label="' + esc(t("compactLabel")) + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";

    // Sidebar Per-Project Visible Conversation Limit (ported from agy-powertools)
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(sidebarLimitTitle()) + '</div><div class="agy-pt-sub">' + esc(sidebarLimitDesc()) + "</div></div>";
    html += '<div class="agy-pt-select-wrap"><select id="agy-pt-sidebar-limit-select" class="agy-pt-select" aria-label="' + esc(sidebarLimitTitle()) + '">';
    for (var si = 0; si < SIDEBAR_LIMIT_OPTIONS.length; si++) {
      var sval = SIDEBAR_LIMIT_OPTIONS[si];
      html += '<option value="' + sval + '"' + (sidebarProjectLimit === sval ? " selected" : "") + ">" + esc(sidebarLimitOptionLabel(sval)) + "</option>";
    }
    html += "</select>";
    html += '<span class="agy-pt-select-chevron" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg></span>';
    html += "</div></div>";

    // Hide Local "This computer" Label Toggle Switch
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(hideLocalMachineTitle()) + '</div><div class="agy-pt-sub">' + esc(hideLocalMachineDesc()) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-switch-hide-local" class="agy-pt-switch" aria-checked="' + (hideLocalMachine ? "true" : "false") + '" aria-label="' + esc(hideLocalMachineTitle()) + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";

    // Confirm Before Archiving Toggle Switch
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(confirmArchiveTitle()) + '</div><div class="agy-pt-sub">' + esc(confirmArchiveDesc()) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-switch-confirm-archive" class="agy-pt-switch" aria-checked="' + (confirmArchive ? "true" : "false") + '" aria-label="' + esc(confirmArchiveTitle()) + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";

    // Show Project Name on Pinned Chats Toggle Switch
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(pinnedProjectTitle()) + '</div><div class="agy-pt-sub">' + esc(pinnedProjectDesc()) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-switch-pinned-project" class="agy-pt-switch" aria-checked="' + (sidebarPinnedProject ? "true" : "false") + '" aria-label="' + esc(pinnedProjectTitle()) + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";

    // Center Conversation When Right Overview Panel Is Open Toggle Switch
    html += '<div class="agy-pt-setting-row" style="padding-bottom:2px">';
    html += '<div style="min-width:0"><div style="font-size:13px;font-weight:550">' + esc(centerConversationTitle()) + '</div><div class="agy-pt-sub">' + esc(centerConversationDesc()) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-switch-center-conv" class="agy-pt-switch" aria-checked="' + (centerConversation ? "true" : "false") + '" aria-label="' + esc(centerConversationTitle()) + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";
    html += "</div>";

    // Card 3: Network Route Switcher (Domain <-> Wi-Fi / Ethernet LAN IP)
    html += renderNetworkCard();

    html += '<div class="agy-pt-footer">Antigravity Server Enhanced</div>';
    return html;
  }

  // Motion & Glow i18n across all 12 supported languages
  var MOTION_STRINGS = {
    "zh-CN": {
      tabMotion: "流光与动效",
      beamTitle: "工作时输入框流光",
      beamDesc: "Agent 工作时沿输入框边框旋转流光，空闲自动淡出，与额度光环无缝切换。",
      paletteLabel: "流光配色",
      speedLabel: "流光速度",
      previewStart: "试用预览",
      previewStop: "停止预览",
      previewDesc: "空闲时也可临时点亮输入框流光，方便挑色板与调速。",
      haloTitle: "输入框额度光环",
      haloDesc: "沿输入框外框显示当前模型剩余额度光环（≥50% 青绿、20%–49% 琥珀、<20% 红色）。",
      haloWinLabel: "光环额度周期",
      haloWinAuto: "自动（较低项）",
      haloWin5h: "5 小时限额",
      haloWinWeekly: "周限额",
      haloToneLabel: "光环配色",
      haloToneSemantic: "语义彩色",
      haloToneMono: "静谧单色",
      sbTitle: "侧栏运行中会话流光",
      sbDesc: "围绕侧栏运行中会话显示渐变流光边框，等待确认时自动切换琥珀色提示。",
      sbStyleLabel: "流光样式",
      sbStyleSweep: "底部扫光",
      sbStyleInner: "内发光脉冲",
      sbStyleOutside: "外光晕脉冲",
      sbPaletteLabel: "侧栏流光配色",
      sbSpeedLabel: "侧栏流光速度",
      sbPreviewRow: "预览：进行中的会话",
      sbPreviewBadge: "进行中",
      sbHideSpinner: "隐藏原生四圆点旋转动画",
      sbHideSpinnerDesc: "隐藏运行中会话右侧原生旋转图标，保留操作按钮。",
      palSync: "跟随输入框",
      palGemini: "Gemini",
      palAurora: "极光",
      palColorful: "炫彩",
      palNeon: "霓虹",
      palAccent: "主题色",
      palQuota: "额度色"
    },
    "zh-TW": {
      tabMotion: "流光與動效",
      beamTitle: "工作時輸入框流光",
      beamDesc: "Agent 工作時沿輸入框邊框旋轉流光，閒置自動淡出，與額度光環無縫切換。",
      paletteLabel: "流光配色",
      speedLabel: "流光速度",
      previewStart: "試用預覽",
      previewStop: "停止預覽",
      previewDesc: "閒置時也可暫時點亮輸入框流光，方便挑色板與調速。",
      haloTitle: "輸入框額度光環",
      haloDesc: "沿輸入框外框顯示目前模型剩餘額度光環（≥50% 青綠、20%–49% 琥珀、<20% 紅色）。",
      haloWinLabel: "光環額度週期",
      haloWinAuto: "自動（較低項）",
      haloWin5h: "5 小時限額",
      haloWinWeekly: "每週限額",
      haloToneLabel: "光環配色",
      haloToneSemantic: "語意彩色",
      haloToneMono: "靜謐單色",
      sbTitle: "側欄執行中會話流光",
      sbDesc: "圍繞側欄執行中會話顯示漸層流光邊框，等待確認時自動切換琥珀色提示。",
      sbStyleLabel: "流光樣式",
      sbStyleSweep: "底部掃光",
      sbStyleInner: "內發光脈衝",
      sbStyleOutside: "外光暈脈衝",
      sbPaletteLabel: "側欄流光配色",
      sbSpeedLabel: "側欄流光速度",
      sbPreviewRow: "預覽：進行中的會話",
      sbPreviewBadge: "進行中",
      sbHideSpinner: "隱藏原生四圓點旋轉動畫",
      sbHideSpinnerDesc: "隱藏執行中會話右側原生旋轉圖示，保留操作按鈕。",
      palSync: "跟隨輸入框",
      palGemini: "Gemini",
      palAurora: "極光",
      palColorful: "炫彩",
      palNeon: "霓虹",
      palAccent: "主題色",
      palQuota: "額度色"
    },
    "en": {
      tabMotion: "Glow & Motion",
      beamTitle: "Composer Working Glow",
      beamDesc: "Animated glow orbiting the input box while the agent works; fades out smoothly into the quota halo when idle.",
      paletteLabel: "Glow Palette",
      speedLabel: "Glow Speed",
      previewStart: "Preview",
      previewStop: "Stop Preview",
      previewDesc: "Temporarily light up the input glow while idle to test palettes and speed.",
      haloTitle: "Composer Quota Halo",
      haloDesc: "Perimeter halo around the input showing remaining model quota (≥50% teal, 20–49% amber, <20% red).",
      haloWinLabel: "Quota Cycle",
      haloWinAuto: "Auto (Lower)",
      haloWin5h: "5-Hour Limit",
      haloWinWeekly: "Weekly Limit",
      haloToneLabel: "Halo Tone",
      haloToneSemantic: "Semantic Color",
      haloToneMono: "Muted Mono",
      sbTitle: "Sidebar Running Glow",
      sbDesc: "Animated gradient border on running sidebar chats; switches to amber automatically when waiting for approval.",
      sbStyleLabel: "Glow Style",
      sbStyleSweep: "Bottom Sweep",
      sbStyleInner: "Inner Pulse",
      sbStyleOutside: "Outer Halo Pulse",
      sbPaletteLabel: "Sidebar Palette",
      sbSpeedLabel: "Sidebar Speed",
      sbPreviewRow: "Preview: Running conversation",
      sbPreviewBadge: "Running",
      sbHideSpinner: "Hide native 4-dot spinner",
      sbHideSpinnerDesc: "Hides the default spinning dots on glowing rows while keeping action buttons.",
      palSync: "Follow Input",
      palGemini: "Gemini",
      palAurora: "Aurora",
      palColorful: "Colorful",
      palNeon: "Neon",
      palAccent: "Theme",
      palQuota: "Quota"
    },
    "ja": {
      tabMotion: "発光・モーション",
      beamTitle: "作業中の入力枠グロウ",
      beamDesc: "応答中に入力枠を回転発光し、待機時は残量リングへ滑らかに切り替わります。",
      paletteLabel: "カラーパレット",
      speedLabel: "アニメーション速度",
      previewStart: "プレビュー",
      previewStop: "プレビュー停止",
      previewDesc: "待機中でも一時的に発光させて色と速度を確認できます。",
      haloTitle: "入力枠の残量ハロー",
      haloDesc: "入力枠の外周にモデルの残量を表示（50%以上 緑、20〜49% 黄、20%未満 赤）。",
      haloWinLabel: "対象の残量枠",
      haloWinAuto: "自動（低い方）",
      haloWin5h: "5時間上限",
      haloWinWeekly: "週間上限",
      haloToneLabel: "ハロー配色",
      haloToneSemantic: "セマンティック",
      haloToneMono: "モノクロ",
      sbTitle: "サイドバー実行中グロウ",
      sbDesc: "実行中の会話行を発光表示し、確認待ち時はアンバー色に自動切替します。",
      sbStyleLabel: "発光スタイル",
      sbStyleSweep: "ボトムスイープ",
      sbStyleInner: "内発光パルス",
      sbStyleOutside: "外光暈パルス",
      sbPaletteLabel: "サイドバー配色",
      sbSpeedLabel: "サイドバー速度",
      sbPreviewRow: "プレビュー：実行中の会話",
      sbPreviewBadge: "実行中",
      sbHideSpinner: "標準の4点スピナーを隠す",
      sbHideSpinnerDesc: "発光中の行にある標準の回転アイコンを非表示にします。",
      palSync: "入力枠に連動",
      palGemini: "Gemini",
      palAurora: "オーロラ",
      palColorful: "カラフル",
      palNeon: "ネオン",
      palAccent: "テーマ色",
      palQuota: "残量色"
    },
    "ko": {
      tabMotion: "글로우 및 모션",
      beamTitle: "작업 중 입력창 글로우",
      beamDesc: "작업 중 입력창 테두리를 따라 빛이 회전하며, 대기 시 할당량 링으로 부드럽게 전환됩니다.",
      paletteLabel: "글로우 색상",
      speedLabel: "속도",
      previewStart: "미리보기",
      previewStop: "미리보기 중지",
      previewDesc: "대기 중에도 입력창 글로우를 켜서 색상과 속도를 바로 확인할 수 있습니다.",
      haloTitle: "입력창 할당량 링",
      haloDesc: "입력창 외곽에 남은 할당량을 표시합니다 (≥50% 청록, 20–49% 호박, <20% 빨강).",
      haloWinLabel: "할당량 기준",
      haloWinAuto: "자동 (낮은 항목)",
      haloWin5h: "5시간 한도",
      haloWinWeekly: "주간 한도",
      haloToneLabel: "링 색상",
      haloToneSemantic: "시맨틱 컬러",
      haloToneMono: "단색 모노",
      sbTitle: "사이드바 실행 중 글로우",
      sbDesc: "실행 중인 대화 항목에 그라데이션 빛을 표시하고, 확인 대기 시 호박색으로 전환됩니다.",
      sbStyleLabel: "글로우 스타일",
      sbStyleSweep: "하단 스윕",
      sbStyleInner: "내부 펄스",
      sbStyleOutside: "외부 후광 펄스",
      sbPaletteLabel: "사이드바 색상",
      sbSpeedLabel: "사이드바 속도",
      sbPreviewRow: "미리보기: 진행 중인 대화",
      sbPreviewBadge: "진행 중",
      sbHideSpinner: "기본 4점 스피너 숨기기",
      sbHideSpinnerDesc: "글로우가 켜진 행의 기본 회전 아이콘을 숨깁니다.",
      palSync: "입력창과 동일",
      palGemini: "Gemini",
      palAurora: "오로라",
      palColorful: "컬러풀",
      palNeon: "네온",
      palAccent: "테마색",
      palQuota: "할당량색"
    },
    "fr": {
      tabMotion: "Lueur & Motion",
      beamTitle: "Lueur de saisie active",
      beamDesc: "Lueur animée autour du champ pendant le travail, avec fondu fluide vers le halo de quota.",
      paletteLabel: "Palette",
      speedLabel: "Vitesse",
      previewStart: "Aperçu",
      previewStop: "Arrêter l'aperçu",
      previewDesc: "Allumer temporairement la lueur pour tester les palettes et la vitesse.",
      haloTitle: "Halo de quota",
      haloDesc: "Affiche le quota restant autour du champ (≥50% vert, 20–49% ambre, <20% rouge).",
      haloWinLabel: "Cycle de quota",
      haloWinAuto: "Auto (le plus bas)",
      haloWin5h: "Limite 5 h",
      haloWinWeekly: "Limite hebdo",
      haloToneLabel: "Style de couleur",
      haloToneSemantic: "Sémantique",
      haloToneMono: "Monochrome",
      sbTitle: "Lueur de la barre latérale",
      sbDesc: "Bordure lumineuse sur les chats en cours ; passe en ambre en attente d'approbation.",
      sbStyleLabel: "Style",
      sbStyleSweep: "Balayage bas",
      sbStyleInner: "Impulsion interne",
      sbStyleOutside: "Halo externe",
      sbPaletteLabel: "Palette latérale",
      sbSpeedLabel: "Vitesse latérale",
      sbPreviewRow: "Aperçu : conversation en cours",
      sbPreviewBadge: "En cours",
      sbHideSpinner: "Masquer le spinner natif",
      sbHideSpinnerDesc: "Masque les 4 points rotatifs sur les lignes illuminées.",
      palSync: "Suivre la saisie",
      palGemini: "Gemini",
      palAurora: "Aurore",
      palColorful: "Coloré",
      palNeon: "Néon",
      palAccent: "Thème",
      palQuota: "Quota"
    },
    "de": {
      tabMotion: "Leuchten & Motion",
      beamTitle: "Eingabefeld-Leuchten",
      beamDesc: "Rotierender Lichteffekt während der Arbeit; wechselt im Leerlauf weich zum Kontingent-Halo.",
      paletteLabel: "Farbpalette",
      speedLabel: "Geschwindigkeit",
      previewStart: "Vorschau",
      previewStop: "Vorschau stoppen",
      previewDesc: "Leuchten kurzzeitig aktivieren, um Farben und Tempo zu testen.",
      haloTitle: "Kontingent-Halo",
      haloDesc: "Zeigt das verbleibende Kontingent am Rahmen (≥50% Türkis, 20–49% Bernstein, <20% Rot).",
      haloWinLabel: "Kontingent-Zyklus",
      haloWinAuto: "Auto (niedriger)",
      haloWin5h: "5-Std.-Limit",
      haloWinWeekly: "Wochenlimit",
      haloToneLabel: "Halo-Farbe",
      haloToneSemantic: "Semantisch",
      haloToneMono: "Dezent Mono",
      sbTitle: "Seitenleisten-Leuchten",
      sbDesc: "Leuchtender Rahmen für laufende Chats; wechselt bei Wartestatus auf Bernstein.",
      sbStyleLabel: "Stil",
      sbStyleSweep: "Unterer Sweep",
      sbStyleInner: "Innerer Puls",
      sbStyleOutside: "Äußerer Halo-Puls",
      sbPaletteLabel: "Seitenleisten-Palette",
      sbSpeedLabel: "Seitenleisten-Tempo",
      sbPreviewRow: "Vorschau: Laufender Chat",
      sbPreviewBadge: "Aktiv",
      sbHideSpinner: "Standard-Spinner ausblenden",
      sbHideSpinnerDesc: "Blendet die 4 Punkte bei leuchtenden Einträgen aus.",
      palSync: "Wie Eingabefeld",
      palGemini: "Gemini",
      palAurora: "Aurora",
      palColorful: "Bunt",
      palNeon: "Neon",
      palAccent: "Theme",
      palQuota: "Kontingent"
    },
    "es": {
      tabMotion: "Brillo y Motion",
      beamTitle: "Brillo al trabajar",
      beamDesc: "Borde luminoso animado mientras trabaja el agente; cambia suavemente al halo de cuota.",
      paletteLabel: "Paleta",
      speedLabel: "Velocidad",
      previewStart: "Vista previa",
      previewStop: "Detener vista previa",
      previewDesc: "Ilumina temporalmente el cuadro para probar colores y velocidad.",
      haloTitle: "Halo de cuota",
      haloDesc: "Muestra la cuota restante alrededor del cuadro (≥50% verde, 20–49% ámbar, <20% rojo).",
      haloWinLabel: "Ciclo de cuota",
      haloWinAuto: "Auto (menor)",
      haloWin5h: "Límite 5 h",
      haloWinWeekly: "Límite semanal",
      haloToneLabel: "Tono del halo",
      haloToneSemantic: "Color semántico",
      haloToneMono: "Monocromo",
      sbTitle: "Brillo en barra lateral",
      sbDesc: "Borde animado en chats activos; cambia a ámbar cuando espera confirmación.",
      sbStyleLabel: "Estilo",
      sbStyleSweep: "Barrido inferior",
      sbStyleInner: "Pulso interior",
      sbStyleOutside: "Halo exterior",
      sbPaletteLabel: "Paleta lateral",
      sbSpeedLabel: "Velocidad lateral",
      sbPreviewRow: "Vista previa: chat en curso",
      sbPreviewBadge: "Activo",
      sbHideSpinner: "Ocultar spinner nativo",
      sbHideSpinnerDesc: "Oculta los 4 puntos giratorios en filas iluminadas.",
      palSync: "Seguir entrada",
      palGemini: "Gemini",
      palAurora: "Aurora",
      palColorful: "Colorido",
      palNeon: "Neón",
      palAccent: "Tema",
      palQuota: "Cuota"
    },
    "pt-BR": {
      tabMotion: "Brilho e Motion",
      beamTitle: "Brilho ao trabalhar",
      beamDesc: "Brilho giratório na caixa de entrada enquanto o agente trabalha; alterna suavemente com o halo de cota.",
      paletteLabel: "Paleta",
      speedLabel: "Velocidade",
      previewStart: "Pré-visualizar",
      previewStop: "Parar prévia",
      previewDesc: "Ative temporariamente o brilho para testar cores e velocidade.",
      haloTitle: "Halo de cota",
      haloDesc: "Mostra a cota restante ao redor da entrada (≥50% verde, 20–49% âmbar, <20% vermelho).",
      haloWinLabel: "Ciclo da cota",
      haloWinAuto: "Auto (menor)",
      haloWin5h: "Limite 5 h",
      haloWinWeekly: "Limite semanal",
      haloToneLabel: "Cor do halo",
      haloToneSemantic: "Cor semântica",
      haloToneMono: "Monocromático",
      sbTitle: "Brilho na barra lateral",
      sbDesc: "Borda animada em conversas ativas; muda para âmbar quando aguarda confirmação.",
      sbStyleLabel: "Estilo",
      sbStyleSweep: "Varredura inferior",
      sbStyleInner: "Pulso interno",
      sbStyleOutside: "Halo externo",
      sbPaletteLabel: "Paleta lateral",
      sbSpeedLabel: "Velocidade lateral",
      sbPreviewRow: "Prévia: conversa em andamento",
      sbPreviewBadge: "Ativo",
      sbHideSpinner: "Ocultar spinner nativo",
      sbHideSpinnerDesc: "Oculta os 4 pontos giratórios nas linhas iluminadas.",
      palSync: "Seguir entrada",
      palGemini: "Gemini",
      palAurora: "Aurora",
      palColorful: "Colorido",
      palNeon: "Neon",
      palAccent: "Tema",
      palQuota: "Cota"
    },
    "ru": {
      tabMotion: "Свечение и эффекты",
      beamTitle: "Свечение поля ввода",
      beamDesc: "Анимированное свечение рамки во время работы агента; плавно сменяется кольцом квоты.",
      paletteLabel: "Палитра",
      speedLabel: "Скорость",
      previewStart: "Предпросмотр",
      previewStop: "Остановить",
      previewDesc: "Временно подсветить поле ввода для выбора палитры и скорости.",
      haloTitle: "Ореол квоты",
      haloDesc: "Показывает остаток квоты по контуру (≥50% зелёный, 20–49% янтарный, <20% красный).",
      haloWinLabel: "Период квоты",
      haloWinAuto: "Авто (меньшее)",
      haloWin5h: "Лимит 5 ч",
      haloWinWeekly: "Недельный лимит",
      haloToneLabel: "Цвет ореола",
      haloToneSemantic: "Цветной",
      haloToneMono: "Монохром",
      sbTitle: "Свечение в боковой панели",
      sbDesc: "Светящаяся рамка у активных чатов; становится янтарной при ожидании подтверждения.",
      sbStyleLabel: "Стиль",
      sbStyleSweep: "Нижний проход",
      sbStyleInner: "Внутренний пульс",
      sbStyleOutside: "Внешний ореол",
      sbPaletteLabel: "Палитра панели",
      sbSpeedLabel: "Скорость панели",
      sbPreviewRow: "Превью: активный чат",
      sbPreviewBadge: "В работе",
      sbHideSpinner: "Скрыть штатный спиннер",
      sbHideSpinnerDesc: "Скрывает вращающиеся точки у подсвеченных строк.",
      palSync: "Как у поля ввода",
      palGemini: "Gemini",
      palAurora: "Аврора",
      palColorful: "Яркая",
      palNeon: "Неон",
      palAccent: "Тема",
      palQuota: "Квота"
    },
    "vi": {
      tabMotion: "Ánh sáng & Hiệu ứng",
      beamTitle: "Viền sáng khi làm việc",
      beamDesc: "Viền phát sáng xoay quanh khung nhập khi AI làm việc, tự mờ dần khi rảnh.",
      paletteLabel: "Bảng màu",
      speedLabel: "Tốc độ",
      previewStart: "Xem thử",
      previewStop: "Dừng xem thử",
      previewDesc: "Bật sáng tạm thời để chọn màu và tốc độ ngay cả khi rảnh.",
      haloTitle: "Vòng hạn mức khung nhập",
      haloDesc: "Hiển thị hạn mức còn lại quanh khung nhập (≥50% xanh, 20–49% vàng, <20% đỏ).",
      haloWinLabel: "Chu kỳ hạn mức",
      haloWinAuto: "Tự động (thấp hơn)",
      haloWin5h: "Giới hạn 5 giờ",
      haloWinWeekly: "Giới hạn tuần",
      haloToneLabel: "Tông màu vòng",
      haloToneSemantic: "Màu ngữ nghĩa",
      haloToneMono: "Đơn sắc dịu",
      sbTitle: "Viền sáng thanh bên",
      sbDesc: "Hiển thị viền sáng cho cuộc trò chuyện đang chạy; tự chuyển màu hổ phách khi chờ xác nhận.",
      sbStyleLabel: "Kiểu ánh sáng",
      sbStyleSweep: "Quét đáy",
      sbStyleInner: "Nhịp sáng trong",
      sbStyleOutside: "Hào quang ngoài",
      sbPaletteLabel: "Màu thanh bên",
      sbSpeedLabel: "Tốc độ thanh bên",
      sbPreviewRow: "Xem thử: Cuộc trò chuyện đang chạy",
      sbPreviewBadge: "Đang chạy",
      sbHideSpinner: "Ẩn biểu tượng xoay 4 chấm",
      sbHideSpinnerDesc: "Ẩn biểu tượng xoay mặc định trên các dòng đang phát sáng.",
      palSync: "Theo khung nhập",
      palGemini: "Gemini",
      palAurora: "Cực quang",
      palColorful: "Rực rỡ",
      palNeon: "Neon",
      palAccent: "Màu chủ đề",
      palQuota: "Màu hạn mức"
    },
    "tr": {
      tabMotion: "Işık ve Hareket",
      beamTitle: "Çalışırken Giriş Parıltısı",
      beamDesc: "Ajan çalışırken giriş çerçevesinde dönen ışık; boştayken kota halkasına yumuşakça geçer.",
      paletteLabel: "Renk paleti",
      speedLabel: "Hız",
      previewStart: "Önizle",
      previewStop: "Önizlemeyi durdur",
      previewDesc: "Renk ve hızı test etmek için parıltıyı geçici olarak açın.",
      haloTitle: "Giriş Kota Halkası",
      haloDesc: "Kalan kotayı giriş çevresinde gösterir (≥%50 yeşil, %20–49 kehribar, <%20 kırmızı).",
      haloWinLabel: "Kota dönemi",
      haloWinAuto: "Otomatik (düşük)",
      haloWin5h: "5 saatlik sınır",
      haloWinWeekly: "Haftalık sınır",
      haloToneLabel: "Halka tonu",
      haloToneSemantic: "Anlamsal renk",
      haloToneMono: "Tek renk",
      sbTitle: "Kenar Çubuğu Çalışma Parıltısı",
      sbDesc: "Çalışan sohbetlerde animasyonlu kenarlık; onay beklerken kehribara döner.",
      sbStyleLabel: "Parıltı stili",
      sbStyleSweep: "Alt tarama",
      sbStyleInner: "İç nabız",
      sbStyleOutside: "Dış hale nabzı",
      sbPaletteLabel: "Kenar çubuğu paleti",
      sbSpeedLabel: "Kenar çubuğu hızı",
      sbPreviewRow: "Önizleme: Çalışan sohbet",
      sbPreviewBadge: "Çalışıyor",
      sbHideSpinner: "Varsayılan 4 nokta animasyonunu gizle",
      sbHideSpinnerDesc: "Parlayan satırlardaki varsayılan dönen simgeyi gizler.",
      palSync: "Girişle eşle",
      palGemini: "Gemini",
      palAurora: "Aurora",
      palColorful: "Renkli",
      palNeon: "Neon",
      palAccent: "Tema",
      palQuota: "Kota"
    },
    "th": {
      tabMotion: "แสงและการเคลื่อนไหว",
      beamTitle: "แสงวิ่งรอบช่องพิมพ์ขณะทำงาน",
      beamDesc: "แสดงแสงไล่ระดับหมุนรอบช่องพิมพ์ขณะเอเจนต์ทำงาน และค่อยๆ สลับเป็นวงแหวนโควตาเมื่อว่าง",
      paletteLabel: "ชุดสีแสง",
      speedLabel: "ความเร็วแสง",
      previewStart: "ทดลองดู",
      previewStop: "หยุดตัวอย่าง",
      previewDesc: "เปิดดูตัวอย่างแสงขณะว่างเพื่อเลือกสีและความเร็วได้สะดวก",
      haloTitle: "วงแหวนโควตารอบช่องพิมพ์",
      haloDesc: "แสดงโควตาคงเหลือรอบขอบช่องพิมพ์ (≥50% เขียว, 20–49% เหลือง, <20% แดง)",
      haloWinLabel: "รอบโควตา",
      haloWinAuto: "อัตโนมัติ (ค่าต่ำกว่า)",
      haloWin5h: "รอบ 5 ชม.",
      haloWinWeekly: "รายสัปดาห์",
      haloToneLabel: "โทนสีวงแหวน",
      haloToneSemantic: "สีตามสถานะ",
      haloToneMono: "สีเดียวเรียบง่าย",
      sbTitle: "แสงแถบข้างเมื่อกำลังทำงาน",
      sbDesc: "แสดงขอบแสงบนแชทที่กำลังทำงานในแถบข้าง และเปลี่ยนเป็นสีเหลืองเมื่อรอการยืนยัน",
      sbStyleLabel: "รูปแบบแสง",
      sbStyleSweep: "แสงกวาดด้านล่าง",
      sbStyleInner: "ชีพจรแสงด้านใน",
      sbStyleOutside: "ชีพจรแสงด้านนอก",
      sbPaletteLabel: "ชุดสีแถบข้าง",
      sbSpeedLabel: "ความเร็วแถบข้าง",
      sbPreviewRow: "ตัวอย่าง: การสนทนาที่กำลังทำงาน",
      sbPreviewBadge: "กำลังทำงาน",
      sbHideSpinner: "ซ่อนไอคอนหมุน 4 จุดเดิม",
      sbHideSpinnerDesc: "ซ่อนไอคอนหมุนเดิมในแถวที่มีแสง โดยยังคงปุ่มควบคุมไว้",
      palSync: "ตามช่องพิมพ์",
      palGemini: "Gemini",
      palAurora: "ออโรรา",
      palColorful: "หลากสี",
      palNeon: "นีออน",
      palAccent: "สีธีม",
      palQuota: "สีโควตา"
    }
  };

  function tm(key) {
    var d = MOTION_STRINGS[currentLang] || MOTION_STRINGS["zh-CN"];
    return d[key] || MOTION_STRINGS["en"][key] || key;
  }

  var PALETTE_SWATCHES = {
    sync: "conic-gradient(#4285F4,#9B72CB,#EB4335,#FABC05,#34A853,#4285F4)",
    gemini: "conic-gradient(#4285F4,#9B72CB,#EB4335,#FA8C33,#FABC05,#34A853,#4285F4)",
    aurora: "linear-gradient(135deg,#29E09E,#26BDFA,#7561FA,#DB70FA)",
    colorful: "linear-gradient(135deg,#33D170,#2E94F2,#AD57F2,#FA57A3,#FA9E38)",
    neon: "linear-gradient(135deg,#00D6FA,#4766FF,#D133FA,#FA3394)",
    accent: "var(--primary,#3b82f6)",
    quota: "linear-gradient(135deg,#10B981,#F59E0B,#EF4444)"
  };

  function renderPalettePills(attrName, keys, activeKey) {
    var labelKey = { sync: "palSync", gemini: "palGemini", aurora: "palAurora", colorful: "palColorful", neon: "palNeon", accent: "palAccent", quota: "palQuota" };
    var out = '<div class="agy-pt-palettes">';
    for (var i = 0; i < keys.length; i++) {
      var k = keys[i];
      out += '<button type="button" class="agy-pt-pal-btn' + (activeKey === k ? " active" : "") + '" data-' + attrName + '="' + k + '">'
        + '<span class="agy-pt-swatch" style="background:' + PALETTE_SWATCHES[k] + '"></span>'
        + "<span>" + esc(tm(labelKey[k])) + "</span></button>";
    }
    out += "</div>";
    return out;
  }

  function renderMotionTab() {
    var fx = window.__agyPowertoolsEffects ? window.__agyPowertoolsEffects.getState() : {
      composerWorkingBeam: true, composerWorkingBeamPalette: "gemini", composerWorkingBeamSpeed: 100,
      composerQuotaHalo: true, composerQuotaHaloWindow: "auto", composerQuotaHaloTone: "semantic",
      sidebarRunningBeam: true, sidebarRunningBeamStyle: "sweep", sidebarRunningBeamPalette: "sync",
      sidebarRunningBeamSpeed: 100, sidebarHideNativeSpinner: true, beamPreview: false, sidebarPreview: false
    };
    var chevronSvg = '<span class="agy-pt-select-chevron" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg></span>';
    var beamSpeedFmt = (Math.max(25, Math.min(200, Number(fx.composerWorkingBeamSpeed) || 100)) / 100).toFixed(2).replace(/0$/, "");
    var sbSpeedFmt = (Math.max(25, Math.min(200, Number(fx.sidebarRunningBeamSpeed) || 100)) / 100).toFixed(2).replace(/0$/, "");
    var sbBeamMarkup = (window.__agyPowertoolsEffects && window.__agyPowertoolsEffects.buildSidebarBeamMarkup) ? window.__agyPowertoolsEffects.buildSidebarBeamMarkup() : "";

    var html = "";

    // Card 1: Composer Working Glow
    html += '<div class="agy-pt-card">';
    html += '<div class="agy-pt-setting-row" style="padding-top:0">';
    html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(tm("beamTitle")) + '</div><div class="agy-pt-sub">' + esc(tm("beamDesc")) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-fx-beam" class="agy-pt-switch" aria-checked="' + (fx.composerWorkingBeam ? "true" : "false") + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";
    html += '<div style="padding-top:8px;border-top:1px solid var(--border,rgba(128,128,128,0.14))">';
    html += '<div style="font-size:12px;font-weight:550;color:var(--muted-foreground,#a1a1aa)">' + esc(tm("paletteLabel")) + "</div>";
    html += renderPalettePills("fx-beam-pal", ["gemini", "aurora", "colorful", "neon", "accent", "quota"], fx.composerWorkingBeamPalette);
    html += '<div class="agy-pt-slider-row"><span style="font-size:12px;color:var(--muted-foreground,#a1a1aa);white-space:nowrap">' + esc(tm("speedLabel")) + "</span>"
      + '<input type="range" id="agy-pt-fx-beam-speed" class="agy-pt-slider" min="25" max="200" step="5" value="' + (Number(fx.composerWorkingBeamSpeed) || 100) + '">'
      + '<span class="agy-pt-slider-val" id="agy-pt-fx-beam-speed-val">' + beamSpeedFmt + "x</span></div>";
    html += '<div class="agy-pt-setting-row" style="padding-bottom:0;margin-top:8px;border-top:1px solid var(--border,rgba(128,128,128,0.14))">';
    html += '<div class="agy-pt-sub" style="margin-top:0">' + esc(tm("previewDesc")) + "</div>";
    html += '<button type="button" class="agy-pt-btn sm' + (fx.beamPreview ? " primary" : "") + '" id="agy-pt-fx-beam-preview" style="flex-shrink:0">' + esc(fx.beamPreview ? "■ " + tm("previewStop") : "▷ " + tm("previewStart")) + "</button>";
    html += "</div></div></div>";

    // Card 2: Composer Quota Halo
    html += '<div class="agy-pt-card">';
    html += '<div class="agy-pt-setting-row" style="padding-top:0">';
    html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(tm("haloTitle")) + '</div><div class="agy-pt-sub">' + esc(tm("haloDesc")) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-fx-halo" class="agy-pt-switch" aria-checked="' + (fx.composerQuotaHalo ? "true" : "false") + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="font-size:12.5px;font-weight:500">' + esc(tm("haloWinLabel")) + "</div>";
    html += '<div class="agy-pt-select-wrap"><select id="agy-pt-fx-halo-win" class="agy-pt-select">'
      + '<option value="auto"' + (fx.composerQuotaHaloWindow === "auto" ? " selected" : "") + ">" + esc(tm("haloWinAuto")) + "</option>"
      + '<option value="5h"' + (fx.composerQuotaHaloWindow === "5h" ? " selected" : "") + ">" + esc(tm("haloWin5h")) + "</option>"
      + '<option value="weekly"' + (fx.composerQuotaHaloWindow === "weekly" ? " selected" : "") + ">" + esc(tm("haloWinWeekly")) + "</option>"
      + "</select>" + chevronSvg + "</div></div>";
    html += '<div class="agy-pt-setting-row" style="padding-bottom:0">';
    html += '<div style="font-size:12.5px;font-weight:500">' + esc(tm("haloToneLabel")) + "</div>";
    html += '<div class="agy-pt-select-wrap"><select id="agy-pt-fx-halo-tone" class="agy-pt-select">'
      + '<option value="semantic"' + (fx.composerQuotaHaloTone === "semantic" ? " selected" : "") + ">" + esc(tm("haloToneSemantic")) + "</option>"
      + '<option value="monochrome"' + (fx.composerQuotaHaloTone === "monochrome" ? " selected" : "") + ">" + esc(tm("haloToneMono")) + "</option>"
      + "</select>" + chevronSvg + "</div></div>";
    html += "</div>";

    // Card 3: Sidebar Running Glow + Live Preview + Hide Native Spinner
    html += '<div class="agy-pt-card">';
    html += '<div class="agy-pt-setting-row" style="padding-top:0">';
    html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(tm("sbTitle")) + '</div><div class="agy-pt-sub">' + esc(tm("sbDesc")) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-fx-sb" class="agy-pt-switch" aria-checked="' + (fx.sidebarRunningBeam ? "true" : "false") + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";
    html += '<div class="agy-pt-setting-row">';
    html += '<div style="font-size:12.5px;font-weight:500">' + esc(tm("sbStyleLabel")) + "</div>";
    html += '<div class="agy-pt-select-wrap"><select id="agy-pt-fx-sb-style" class="agy-pt-select">'
      + '<option value="sweep"' + (fx.sidebarRunningBeamStyle === "sweep" ? " selected" : "") + ">" + esc(tm("sbStyleSweep")) + "</option>"
      + '<option value="pulse-inner"' + (fx.sidebarRunningBeamStyle === "pulse-inner" ? " selected" : "") + ">" + esc(tm("sbStyleInner")) + "</option>"
      + '<option value="pulse-outside"' + (fx.sidebarRunningBeamStyle === "pulse-outside" ? " selected" : "") + ">" + esc(tm("sbStyleOutside")) + "</option>"
      + "</select>" + chevronSvg + "</div></div>";
    html += '<div style="padding-top:8px;border-top:1px solid var(--border,rgba(128,128,128,0.14))">';
    html += '<div style="font-size:12px;font-weight:550;color:var(--muted-foreground,#a1a1aa)">' + esc(tm("sbPaletteLabel")) + "</div>";
    html += renderPalettePills("fx-sb-pal", ["sync", "gemini", "aurora", "colorful", "neon", "accent"], fx.sidebarRunningBeamPalette);
    html += '<div class="agy-pt-slider-row"><span style="font-size:12px;color:var(--muted-foreground,#a1a1aa);white-space:nowrap">' + esc(tm("sbSpeedLabel")) + "</span>"
      + '<input type="range" id="agy-pt-fx-sb-speed" class="agy-pt-slider" min="25" max="200" step="5" value="' + (Number(fx.sidebarRunningBeamSpeed) || 100) + '">'
      + '<span class="agy-pt-slider-val" id="agy-pt-fx-sb-speed-val">' + sbSpeedFmt + "x</span></div>";
    // Live inline sidebar beam preview bar
    html += '<div class="agy-pt-sb-preview" data-agy-sb-running="' + (fx.sidebarRunningBeam ? "true" : "false") + '" data-agy-sb-state="running">'
      + (fx.sidebarRunningBeam ? sbBeamMarkup : "")
      + '<span style="font-size:12.5px;font-weight:500;position:relative;z-index:2">' + esc(tm("sbPreviewRow")) + "</span>"
      + '<span class="agy-pt-pill-badge" style="background:rgba(59,130,246,0.16);color:#60a5fa;position:relative;z-index:2">' + esc(tm("sbPreviewBadge")) + "</span>"
      + "</div>";
    html += '<div class="agy-pt-setting-row" style="margin-top:8px;border-top:1px solid var(--border,rgba(128,128,128,0.14))">';
    html += '<div style="min-width:0"><div style="font-size:12.5px;font-weight:500">' + esc(tm("sbHideSpinner")) + '</div><div class="agy-pt-sub">' + esc(tm("sbHideSpinnerDesc")) + "</div></div>";
    html += '<button type="button" role="switch" id="agy-pt-fx-sb-hide-sp" class="agy-pt-switch" aria-checked="' + (fx.sidebarHideNativeSpinner ? "true" : "false") + '"><span class="agy-pt-switch-knob"></span></button>';
    html += "</div>";
    html += '<div class="agy-pt-setting-row" style="padding-bottom:0">';
    html += '<div class="agy-pt-sub" style="margin-top:0">' + esc(tm("previewDesc")) + "</div>";
    html += '<button type="button" class="agy-pt-btn sm' + (fx.sidebarPreview ? " primary" : "") + '" id="agy-pt-fx-sb-preview" style="flex-shrink:0">' + esc(fx.sidebarPreview ? "■ " + tm("previewStop") : "▷ " + tm("previewStart")) + "</button>";
    html += "</div></div></div>";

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
    html += '<button type="button" role="tab" aria-selected="' + (activeTab === "motion" ? "true" : "false") + '" class="agy-pt-tab' + (activeTab === "motion" ? " active" : "") + '" data-pt-tab="motion">' + esc(tm("tabMotion")) + "</button>";
    html += '<button type="button" role="tab" aria-selected="' + (activeTab === "settings" ? "true" : "false") + '" class="agy-pt-tab' + (activeTab === "settings" ? " active" : "") + '" data-pt-tab="settings">' + esc(t("tabSettings")) + pushDot + "</button>";
    html += "</div></div>";

    html += '<div class="agy-pt-body">';
    html += activeTab === "settings" ? renderSettingsTab() : (activeTab === "motion" ? renderMotionTab() : renderAccountsTab());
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
          if (activeTab === "settings") {
            if (window.__agyWebPush) window.__agyWebPush.refresh();
            refreshNetworkRoutes(true);
          }
        }
      };
    });

    var refBtn = document.getElementById("agy-pt-refresh");
    if (refBtn) refBtn.onclick = refreshAllQuotas;
    var geminiOnlyBtn = document.getElementById("agy-pt-toggle-gemini-only");
    if (geminiOnlyBtn) geminiOnlyBtn.onclick = toggleHideClaudeQuota;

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
    var apnsTestBtn = document.getElementById("agy-pt-apns-test");
    if (apnsTestBtn && window.__agyNativeApp && typeof window.__agyNativeApp.sendTestPush === "function") {
      apnsTestBtn.onclick = function () { window.__agyNativeApp.sendTestPush(); };
    }
    var apnsEnableBtn = document.getElementById("agy-pt-apns-enable");
    if (apnsEnableBtn && window.__agyNativeApp && typeof window.__agyNativeApp.setPushEnabled === "function") {
      apnsEnableBtn.onclick = function () { window.__agyNativeApp.setPushEnabled(true); };
    }
    var apnsDisableBtn = document.getElementById("agy-pt-apns-disable");
    if (apnsDisableBtn && window.__agyNativeApp && typeof window.__agyNativeApp.setPushEnabled === "function") {
      apnsDisableBtn.onclick = function () { window.__agyNativeApp.setPushEnabled(false); };
    }
    var nativeSettingsBtn = document.getElementById("agy-pt-native-settings");
    if (nativeSettingsBtn && window.__agyNativeApp && typeof window.__agyNativeApp.openSettings === "function") {
      nativeSettingsBtn.onclick = function () { closeSheet(); window.__agyNativeApp.openSettings(); };
    }
    var nativeSettingsNetBtn = document.getElementById("agy-pt-native-settings-net");
    if (nativeSettingsNetBtn && window.__agyNativeApp && typeof window.__agyNativeApp.openSettings === "function") {
      nativeSettingsNetBtn.onclick = function () { closeSheet(); window.__agyNativeApp.openSettings(); };
    }

    var langSel = document.getElementById("agy-pt-lang-select");
    if (langSel) langSel.onchange = function () { applyLang(langSel.value); };
    var compactSwitch = document.getElementById("agy-pt-switch-compact");
    if (compactSwitch) compactSwitch.onclick = function () { applyCompact(!compactEnabled); };
    var limitSel = document.getElementById("agy-pt-sidebar-limit-select");
    if (limitSel) limitSel.onchange = function () { applySidebarProjectLimit(Number(limitSel.value), true); };
    var hideLocalSwitch = document.getElementById("agy-pt-switch-hide-local");
    if (hideLocalSwitch) hideLocalSwitch.onclick = function () { applyHideLocalMachine(!hideLocalMachine); };
    var confirmArchiveSwitch = document.getElementById("agy-pt-switch-confirm-archive");
    if (confirmArchiveSwitch) confirmArchiveSwitch.onclick = function () { applyConfirmArchive(!confirmArchive); };
    var pinnedProjectSwitch = document.getElementById("agy-pt-switch-pinned-project");
    if (pinnedProjectSwitch) pinnedProjectSwitch.onclick = function () { applyPinnedProject(!sidebarPinnedProject); };
    var centerConvSwitch = document.getElementById("agy-pt-switch-center-conv");
    if (centerConvSwitch) centerConvSwitch.onclick = function () { applyCenterConversation(!centerConversation); };

    // Network Switcher Card bindings
    var netProbeBtn = document.getElementById("agy-pt-net-probe");
    if (netProbeBtn) netProbeBtn.onclick = function () { refreshNetworkRoutes(true); };
    backdropEl.querySelectorAll("[data-net-switch]").forEach(function (b) {
      b.onclick = function () { switchNetworkRoute(b.getAttribute("data-net-switch")); };
    });
    backdropEl.querySelectorAll("[data-net-del]").forEach(function (b) {
      b.onclick = function () { removeCustomRoute(b.getAttribute("data-net-del")); };
    });
    var netAddBtn = document.getElementById("agy-pt-net-add-btn");
    var netAddInput = document.getElementById("agy-pt-net-add-input");
    if (netAddBtn && netAddInput) {
      var doAdd = function () {
        if (addCustomRoute(netAddInput.value)) netAddInput.value = "";
      };
      netAddBtn.onclick = doAdd;
      netAddInput.onkeydown = function (ev) { if (ev.key === "Enter") { ev.preventDefault(); doAdd(); } };
    }

    // Motion & Glow tab controls
    var fxApi = window.__agyPowertoolsEffects;
    if (fxApi && activeTab === "motion") {
      var fxCur = fxApi.getState();
      var elBeam = document.getElementById("agy-pt-fx-beam");
      if (elBeam) elBeam.onclick = function () { fxApi.setOptions({ composerWorkingBeam: !fxCur.composerWorkingBeam }); renderSheet(); };
      var elBeamPrev = document.getElementById("agy-pt-fx-beam-preview");
      if (elBeamPrev) elBeamPrev.onclick = function () { fxApi.setBeamPreview(!fxCur.beamPreview); renderSheet(); };
      var elBeamSpd = document.getElementById("agy-pt-fx-beam-speed");
      if (elBeamSpd) elBeamSpd.oninput = function () {
        var v = Number(elBeamSpd.value) || 100;
        fxApi.setOptions({ composerWorkingBeamSpeed: v });
        var lbl = document.getElementById("agy-pt-fx-beam-speed-val");
        if (lbl) lbl.textContent = (v / 100).toFixed(2).replace(/0$/, "") + "x";
      };
      backdropEl.querySelectorAll("[data-fx-beam-pal]").forEach(function (b) {
        b.onclick = function () { fxApi.setOptions({ composerWorkingBeamPalette: b.getAttribute("data-fx-beam-pal") }); renderSheet(); };
      });

      var elHalo = document.getElementById("agy-pt-fx-halo");
      if (elHalo) elHalo.onclick = function () { fxApi.setOptions({ composerQuotaHalo: !fxCur.composerQuotaHalo }); renderSheet(); };
      var elHaloWin = document.getElementById("agy-pt-fx-halo-win");
      if (elHaloWin) elHaloWin.onchange = function () { fxApi.setOptions({ composerQuotaHaloWindow: elHaloWin.value }); renderSheet(); };
      var elHaloTone = document.getElementById("agy-pt-fx-halo-tone");
      if (elHaloTone) elHaloTone.onchange = function () { fxApi.setOptions({ composerQuotaHaloTone: elHaloTone.value }); renderSheet(); };

      var elSb = document.getElementById("agy-pt-fx-sb");
      if (elSb) elSb.onclick = function () { fxApi.setOptions({ sidebarRunningBeam: !fxCur.sidebarRunningBeam }); renderSheet(); };
      var elSbStyle = document.getElementById("agy-pt-fx-sb-style");
      if (elSbStyle) elSbStyle.onchange = function () { fxApi.setOptions({ sidebarRunningBeamStyle: elSbStyle.value }); renderSheet(); };
      var elSbSpd = document.getElementById("agy-pt-fx-sb-speed");
      if (elSbSpd) elSbSpd.oninput = function () {
        var v = Number(elSbSpd.value) || 100;
        fxApi.setOptions({ sidebarRunningBeamSpeed: v });
        var lbl = document.getElementById("agy-pt-fx-sb-speed-val");
        if (lbl) lbl.textContent = (v / 100).toFixed(2).replace(/0$/, "") + "x";
      };
      backdropEl.querySelectorAll("[data-fx-sb-pal]").forEach(function (b) {
        b.onclick = function () { fxApi.setOptions({ sidebarRunningBeamPalette: b.getAttribute("data-fx-sb-pal") }); renderSheet(); };
      });
      var elSbHide = document.getElementById("agy-pt-fx-sb-hide-sp");
      if (elSbHide) elSbHide.onclick = function () { fxApi.setOptions({ sidebarHideNativeSpinner: !fxCur.sidebarHideNativeSpinner }); renderSheet(); };
      var elSbPrev = document.getElementById("agy-pt-fx-sb-preview");
      if (elSbPrev) elSbPrev.onclick = function () { fxApi.setSidebarPreview(!fxCur.sidebarPreview); renderSheet(); };
    }
  }

  // 8. Project (⋮) Menu "Copy Project Path" (ported from agy-powertools fork, mobile + desktop)
  var PPM_LABELS = {
    "zh-CN": { item: "复制项目路径", copied: "已复制项目路径" },
    "zh-TW": { item: "複製專案路徑", copied: "已複製專案路徑" },
    "en": { item: "Copy Project Path", copied: "Project path copied" },
    "ja": { item: "プロジェクトのパスをコピー", copied: "パスをコピーしました" },
    "ko": { item: "프로젝트 경로 복사", copied: "프로젝트 경로가 복사됨" },
    "fr": { item: "Copier le chemin du projet", copied: "Chemin du projet copié" },
    "de": { item: "Projektpfad kopieren", copied: "Projektpfad kopiert" },
    "es": { item: "Copiar ruta del proyecto", copied: "Ruta del proyecto copiada" },
    "pt-BR": { item: "Copiar caminho do projeto", copied: "Caminho do projeto copiado" },
    "ru": { item: "Копировать путь к проекту", copied: "Путь к проекту скопирован" },
    "vi": { item: "Sao chép đường dẫn dự án", copied: "Đã sao chép đường dẫn dự án" },
    "tr": { item: "Proje Yolunu Kopyala", copied: "Proje yolu kopyalandı" },
    "th": { item: "คัดลอกเส้นทางโปรเจกต์", copied: "คัดลอกเส้นทางโปรเจกต์แล้ว" }
  };

  var PPM_COPY_NAME_SET = {
    "copy project name": 1, "复制项目名称": 1, "複製專案名稱": 1,
    "プロジェクト名をコピー": 1, "프로젝트 이름 복사": 1, "copier le nom du projet": 1,
    "projektname kopieren": 1, "projektnamen kopieren": 1, "copiar nombre del proyecto": 1,
    "copiar nome do projeto": 1, "копировать название проекта": 1, "sao chép tên dự án": 1,
    "proje adını kopyala": 1
  };
  var PPM_SIBLING_SET = {
    "project settings": 1, "项目设置": 1, "專案設定": 1, "プロジェクト設定": 1, "프로젝트 설정": 1,
    "paramètres du projet": 1, "projekteinstellungen": 1, "configuración del proyecto": 1,
    "configurações do projeto": 1, "настройки проекта": 1, "cài đặt dự án": 1, "proje ayarları": 1,
    "reveal in finder": 1, "在访达中显示": 1, "在 finder 中顯示": 1, "finder で表示": 1, "finder에서 보기": 1,
    "afficher dans le finder": 1, "im finder anzeigen": 1, "mostrar en finder": 1, "mostrar no finder": 1,
    "показать в finder": 1, "hiển thị trong finder": 1, "finder'da göster": 1,
    "show in file explorer": 1, "在文件资源管理器中显示": 1, "show in file manager": 1, "在文件管理器中显示": 1,
    "delete project": 1, "删除项目": 1, "刪除專案": 1, "プロジェクトを削除": 1, "프로젝트 삭제": 1,
    "supprimer le projet": 1, "projekt löschen": 1, "eliminar proyecto": 1, "excluir projeto": 1,
    "удалить проект": 1, "xóa dự án": 1, "projeyi sil": 1
  };

  var cachedProjects = [];
  var projectsFetching = false;
  var lastProjectTrigger = null;
  var toastTimer = null;

  function fetchProjects(fresh) {
    if (projectsFetching) return Promise.resolve(cachedProjects);
    projectsFetching = true;
    return api("/__agy/api/powertools/projects" + (fresh ? "?fresh=1" : "")).then(function (d) {
      if (d && Array.isArray(d.projects)) cachedProjects = d.projects;
      return cachedProjects;
    }).catch(function () {
      return cachedProjects;
    }).then(function (list) {
      projectsFetching = false;
      return list;
    });
  }

  function ppmFiberOf(el) {
    if (!el || typeof el !== "object") return null;
    try {
      var keys = Object.keys(el);
      for (var i = 0; i < keys.length; i++) {
        if (keys[i].indexOf("__reactFiber$") === 0 || keys[i].indexOf("__reactInternalInstance$") === 0) {
          return el[keys[i]];
        }
      }
    } catch (e) {}
    return null;
  }

  function ppmFileUriToPath(rawUri) {
    var input = String(rawUri || "").trim();
    if (!input) return "";
    var clean = input.split("#")[0].split("?")[0];
    if (!/^file:\/\//i.test(clean)) return clean;
    try {
      var u = new URL(clean);
      var decoded = u.pathname || "/";
      try { decoded = decodeURIComponent(decoded); } catch (e) {}
      var winMatch = /^\/([A-Za-z]):(\/.*)?$/.exec(decoded);
      if (winMatch) return winMatch[1].toUpperCase() + ":" + (winMatch[2] || "/");
      var host = (u.hostname || "").trim();
      if (host && host.toLowerCase() !== "localhost") return "//" + host + decoded;
      return decoded || "/";
    } catch (e) {
      return "";
    }
  }

  function ppmExtractFolderPath(entry) {
    var project = (entry && entry.project && typeof entry.project === "object") ? entry.project : entry;
    if (!project || typeof project !== "object") return "";
    var cands = [];
    var resources = (project.projectResources && Array.isArray(project.projectResources.resources))
      ? project.projectResources.resources
      : (Array.isArray(project.resources) ? project.resources : []);
    for (var i = 0; i < resources.length; i++) {
      var res = resources[i];
      if (!res || typeof res !== "object") continue;
      if (res.type && res.type.value) {
        if (typeof res.type.value === "string") cands.push(res.type.value);
        else {
          if (res.type.value.folderUri) cands.push(res.type.value.folderUri);
          if (res.type.value.uri) cands.push(res.type.value.uri);
        }
      }
      if (res.gitFolder && res.gitFolder.folderUri) cands.push(res.gitFolder.folderUri);
      if (res.folderUri) cands.push(res.folderUri);
      if (res.uri) cands.push(res.uri);
      if (res.path) cands.push(res.path);
    }
    var fields = [project.folderUri, project.workspaceFolderAbsoluteUri, project.rootUri, project.rootPath, project.path];
    for (var j = 0; j < fields.length; j++) {
      if (typeof fields[j] === "string" && fields[j].trim()) cands.push(fields[j].trim());
    }
    for (var k = 0; k < cands.length; k++) {
      var p = ppmFileUriToPath(cands[k]);
      if (p) return p;
    }
    return "";
  }

  function ppmExtractFiberHint(el) {
    var node = ppmFiberOf(el);
    if (!node) return null;
    var projectId = "", projectName = "", projectObj = null;
    for (var hop = 0; node && hop < 18; hop++, node = node.return) {
      var props = node.memoizedProps;
      if (!props || typeof props !== "object") continue;
      if (!projectObj && props.project && typeof props.project === "object" && (props.project.id || props.project.projectResources)) {
        projectObj = props.project;
      }
      if (!projectObj && props.item && props.item.project && typeof props.item.project === "object") {
        projectObj = props.item.project;
      }
      if (!projectId) {
        var id = props.projectId || props.brandedProjectId || (props.project && props.project.id) || (props.item && props.item.project && props.item.project.id) || (props.item && props.item.id) || "";
        if (typeof id === "string" && id.trim()) projectId = id.trim();
      }
      if (!projectName) {
        var nm = props.projectName || (props.project && props.project.name) || (props.item && props.item.project && props.item.project.name) || (props.item && props.item.name) || "";
        if (typeof nm === "string" && nm.trim()) projectName = nm.trim();
      }
      if (projectId && projectObj) break;
    }
    if (!projectId && !projectName && !projectObj) return null;
    return { projectId: projectId, projectName: projectName, projectObj: projectObj };
  }

  function ppmFindHintFromTarget(target) {
    if (!target || !target.closest) return null;
    if (target.closest('a[href^="/c/"]')) return null;
    var container = target.closest('[data-testid="project-header-container"]')
      || (target.closest('[data-testid="project-header"]') && target.closest('[data-testid="project-header"]').parentElement)
      || null;
    var headerBtn = (container && container.querySelector('[data-testid="project-header"]'))
      || target.closest('[data-testid="project-header"]')
      || null;
    var fiberHint = ppmExtractFiberHint(target)
      || (headerBtn ? ppmExtractFiberHint(headerBtn) : null)
      || (container ? ppmExtractFiberHint(container) : null);
    var domName = "";
    if (headerBtn) {
      domName = String(
        headerBtn.getAttribute("data-project-label")
        || (headerBtn.dataset && headerBtn.dataset.projectLabel)
        || headerBtn.textContent
        || ""
      ).trim();
    }
    if (!container && !headerBtn && !fiberHint) return null;
    return {
      projectId: (fiberHint && fiberHint.projectId) || "",
      projectName: (fiberHint && fiberHint.projectName) || domName,
      projectObj: (fiberHint && fiberHint.projectObj) || null
    };
  }

  function ppmResolvePath(menuEl) {
    var menuHint = ppmExtractFiberHint(menuEl);
    var recentHint = lastProjectTrigger && (Date.now() - lastProjectTrigger.atMs) <= 6000 ? lastProjectTrigger : null;
    var hint = menuHint || recentHint;
    if (!hint) return "";
    if (hint.projectObj) {
      var fromObj = ppmExtractFolderPath(hint.projectObj);
      if (fromObj) return fromObj;
    }
    if (hint.projectId && cachedProjects.length) {
      for (var i = 0; i < cachedProjects.length; i++) {
        if (cachedProjects[i].id === hint.projectId && cachedProjects[i].path) return cachedProjects[i].path;
      }
    }
    if (hint.projectName && cachedProjects.length) {
      var target = hint.projectName.trim().toLowerCase();
      for (var j = 0; j < cachedProjects.length; j++) {
        if (String(cachedProjects[j].name || "").trim().toLowerCase() === target && cachedProjects[j].path) {
          return cachedProjects[j].path;
        }
      }
    }
    return "";
  }

  function ppmVisibleText(node) {
    if (!node) return "";
    if (node.nodeType === 3) return String(node.nodeValue || "");
    if (node.nodeType !== 1) return "";
    var tag = String(node.tagName || "").toLowerCase();
    if (tag === "svg" || tag === "img") return "";
    var cls = String(node.className || "");
    if (cls.indexOf("google-symbols") >= 0 || cls.indexOf("material-symbols") >= 0) return "";
    if (node.getAttribute && node.getAttribute("aria-hidden") === "true") return "";
    var out = "";
    for (var i = 0; i < node.childNodes.length; i++) out += ppmVisibleText(node.childNodes[i]);
    return out;
  }

  function ppmReadLabels(el) {
    var labels = [];
    if (!el) return labels;
    var norm = function (v) { return String(v || "").trim().replace(/\s+/g, " ").toLowerCase(); };
    var v1 = norm(ppmVisibleText(el));
    if (v1) labels.push(v1);
    var v2 = norm(el.textContent);
    if (v2 && v2 !== v1) labels.push(v2);
    var a1 = norm(el.getAttribute && el.getAttribute("aria-label"));
    if (a1) labels.push(a1);
    var a2 = norm(el.getAttribute && el.getAttribute("data-agy-original-aria-label"));
    if (a2) labels.push(a2);
    return labels;
  }

  function ppmCreateFolderArrowSvg() {
    var ns = "http://www.w3.org/2000/svg";
    var svg = document.createElementNS(ns, "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("width", "16");
    svg.setAttribute("height", "16");
    svg.setAttribute("aria-hidden", "true");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "1.8");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    svg.setAttribute("style", "width:16px;height:16px;flex-shrink:0;display:inline-block;fill:none;stroke:currentColor;");
    ["M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z", "M9 13h6", "M12.5 10.5L15 13l-2.5 2.5"].forEach(function (d) {
      var p = document.createElementNS(ns, "path");
      p.setAttribute("d", d);
      svg.appendChild(p);
    });
    return svg;
  }

  function ppmUpdateClonedLabel(cloneEl, labelText) {
    var isIcon = function (el) {
      if (!el || el.nodeType !== 1) return false;
      var tag = String(el.tagName || "").toLowerCase();
      if (tag === "svg" || tag === "img" || tag === "i") return true;
      if (el.getAttribute && el.getAttribute("aria-hidden") === "true") return true;
      var cls = typeof el.className === "string" ? el.className : "";
      return cls.indexOf("google-symbols") >= 0 || cls.indexOf("material-symbols") >= 0 || cls.indexOf("material-icons") >= 0;
    };
    function walk(node) {
      if (!node) return false;
      if (node.nodeType === 3) {
        if (String(node.nodeValue || "").trim()) { node.nodeValue = labelText; return true; }
        return false;
      }
      if (node.nodeType !== 1 || isIcon(node)) return false;
      for (var i = node.childNodes.length - 1; i >= 0; i--) {
        if (walk(node.childNodes[i])) return true;
      }
      return false;
    }
    if (!walk(cloneEl)) cloneEl.textContent = labelText;
  }

  function ppmUpdateClonedIcon(cloneEl) {
    var existingSvg = cloneEl.querySelector && cloneEl.querySelector("svg");
    var freshSvg = ppmCreateFolderArrowSvg();
    if (existingSvg && existingSvg.parentNode) {
      existingSvg.parentNode.insertBefore(freshSvg, existingSvg);
      existingSvg.parentNode.removeChild(existingSvg);
      return;
    }
    var symbolSpan = cloneEl.querySelector && cloneEl.querySelector('.google-symbols, .material-symbols, .material-icons, [class*="google-symbols"]');
    if (symbolSpan && symbolSpan.parentNode) {
      symbolSpan.parentNode.insertBefore(freshSvg, symbolSpan);
      symbolSpan.parentNode.removeChild(symbolSpan);
      return;
    }
    cloneEl.insertBefore(freshSvg, cloneEl.firstChild || null);
  }

  function showToast(titleText, detailText) {
    if (!document.body) return;
    var el = document.getElementById("agy-pt-toast");
    if (!el) {
      el = document.createElement("div");
      el.id = "agy-pt-toast";
      el.setAttribute("data-agy-no-translate", "1");
      el.style.cssText = "position:fixed;left:50%;bottom:calc(env(safe-area-inset-bottom,0px) + 74px);transform:translateX(-50%);z-index:10000;max-width:min(92vw,420px);padding:9px 14px;border-radius:12px;background:rgba(20,20,25,0.94);color:#f4f4f5;border:1px solid rgba(255,255,255,0.14);box-shadow:0 8px 26px rgba(0,0,0,0.42);backdrop-filter:blur(8px);-webkit-backdrop-filter:blur(8px);font:500 12.5px/1.4 -apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;pointer-events:none;transition:opacity .18s ease";
      document.body.appendChild(el);
    }
    el.innerHTML = '<div style="display:flex;align-items:center;gap:6px"><span style="color:#4ade80;font-weight:700">✓</span><span>' + esc(titleText) + "</span></div>"
      + (detailText ? '<div style="font-size:11px;color:#a1a1aa;margin-top:2px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">' + esc(detailText) + "</div>" : "");
    el.style.opacity = "1";
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () {
      el.style.opacity = "0";
      setTimeout(function () { if (el.style.opacity === "0" && el.parentNode) el.parentNode.removeChild(el); }, 200);
    }, 2200);
  }

  function copyTextMobileSafe(str) {
    if (window.__agyNativeApp && typeof window.__agyNativeApp.copyText === "function") {
      try {
        window.__agyNativeApp.copyText(String(str));
        return Promise.resolve();
      } catch (e) {}
    }
    if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
      return navigator.clipboard.writeText(str).catch(function () {
        return fallbackCopyText(str);
      });
    }
    return fallbackCopyText(str);
  }

  function fallbackCopyText(str) {
    try {
      var ta = document.createElement("textarea");
      ta.value = str;
      ta.setAttribute("readonly", "");
      ta.style.cssText = "position:fixed;top:-9999px;left:-9999px;opacity:0";
      document.body.appendChild(ta);
      ta.focus();
      ta.select();
      try { ta.setSelectionRange(0, str.length); } catch (e) {}
      document.execCommand("copy");
      document.body.removeChild(ta);
    } catch (e) {}
    return Promise.resolve();
  }

  function tryEnhanceProjectMenu(menuEl) {
    if (!menuEl || menuEl.nodeType !== 1) return false;
    if (menuEl.closest && menuEl.closest("#agy-pt-backdrop")) return false;
    if (menuEl.querySelector && menuEl.querySelector('[data-testid="agy-copy-project-path-item"]')) return false;

    var rawItems = menuEl.querySelectorAll ? menuEl.querySelectorAll('[role="menuitem"], button') : [];
    var candidates = [];
    for (var i = 0; i < rawItems.length; i++) {
      if (!rawItems[i].closest || !rawItems[i].closest("[data-agy-powertools-root]")) candidates.push(rawItems[i]);
    }
    if (candidates.length < 2) return false;

    var copyNameItem = null;
    var siblingHits = 0;
    for (var j = 0; j < candidates.length; j++) {
      var labels = ppmReadLabels(candidates[j]);
      for (var k = 0; k < labels.length; k++) {
        if (!copyNameItem && PPM_COPY_NAME_SET[labels[k]]) copyNameItem = candidates[j];
        if (PPM_SIBLING_SET[labels[k]]) { siblingHits++; break; }
      }
    }
    if (!copyNameItem && siblingHits < 2) return false;

    var folderPath = ppmResolvePath(menuEl);
    if (!folderPath) return false;

    var anchor = copyNameItem || candidates[0];
    var cloned = anchor.cloneNode(true);
    cloned.removeAttribute("id");
    cloned.removeAttribute("data-highlighted");
    cloned.removeAttribute("data-active");
    cloned.setAttribute("data-testid", "agy-copy-project-path-item");
    cloned.setAttribute("data-agy-powertools-root", "project-path-menu");
    cloned.setAttribute("data-agy-no-translate", "1");
    cloned.setAttribute("title", folderPath);
    var dict = PPM_LABELS[currentLang] || PPM_LABELS["zh-CN"];
    var labelText = dict.item;
    if (cloned.hasAttribute("aria-label")) cloned.setAttribute("aria-label", labelText);
    cloned.removeAttribute("data-agy-original-aria-label");
    cloned.removeAttribute("data-agy-original-title");

    ppmUpdateClonedLabel(cloned, labelText);
    ppmUpdateClonedIcon(cloned);

    var onTrigger = function (ev) {
      if (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        if (ev.stopImmediatePropagation) ev.stopImmediatePropagation();
      }
      copyTextMobileSafe(folderPath).then(function () {
        var d2 = PPM_LABELS[currentLang] || PPM_LABELS["zh-CN"];
        showToast(d2.copied, folderPath);
      });
      try {
        var escEv = new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true });
        menuEl.dispatchEvent(escEv);
        document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
      } catch (e) {}
    };

    cloned.addEventListener("click", onTrigger);
    cloned.addEventListener("keydown", function (ev) {
      if (ev.key === "Enter" || ev.key === " ") onTrigger(ev);
    });

    if (typeof anchor.insertAdjacentElement === "function") {
      anchor.insertAdjacentElement("afterend", cloned);
    } else if (anchor.parentNode) {
      anchor.parentNode.insertBefore(cloned, anchor.nextSibling || null);
    }
    return true;
  }

  function scanProjectMenus(root) {
    if (!root || root.nodeType !== 1) return;
    if (root.matches && root.matches('[role="menu"], [data-radix-menu-content], [role="dialog"], [data-vaul-drawer]')) {
      if (tryEnhanceProjectMenu(root)) return;
    }
    var menus = root.querySelectorAll ? root.querySelectorAll('[role="menu"], [data-radix-menu-content], [role="dialog"], [data-vaul-drawer]') : [];
    for (var i = 0; i < menus.length; i++) tryEnhanceProjectMenu(menus[i]);
    if (!menus.length && root.querySelector && root.querySelector('[role="menuitem"], button')) {
      tryEnhanceProjectMenu(root);
    }
  }

  function installProjectPathMenuFeature() {
    var record = function (ev) {
      var hint = ppmFindHintFromTarget(ev && ev.target);
      if (hint) {
        lastProjectTrigger = { projectId: hint.projectId, projectName: hint.projectName, projectObj: hint.projectObj, atMs: Date.now() };
        if (!cachedProjects.length) fetchProjects(false);
      }
    };
    document.addEventListener("pointerdown", record, true);
    document.addEventListener("touchstart", record, true);
    document.addEventListener("mousedown", record, true);
    document.addEventListener("click", record, true);
    document.addEventListener("keydown", function (ev) {
      if (ev.key === "Enter" || ev.key === " ") record(ev);
    }, true);

    if (typeof MutationObserver === "function" && document.body) {
      var mo = new MutationObserver(function (records) {
        for (var i = 0; i < records.length; i++) {
          var added = records[i].addedNodes || [];
          for (var j = 0; j < added.length; j++) {
            var node = added[j];
            if (!node || node.nodeType !== 1) continue;
            if (node.getAttribute && node.getAttribute("data-agy-powertools-root") === "project-path-menu") continue;
            scanProjectMenus(node);
          }
        }
      });
      mo.observe(document.body, { childList: true, subtree: true });
    }
  }

  // 9. Network Route Switcher (Domain <-> Wi-Fi / Ethernet LAN IP, auto-probe & 1-tap handoff)
  var KEY_CUSTOM_ROUTES = "agy_pt_custom_routes_v1";
  var NET_STRINGS = {
    "zh-CN": {
      title: "网络线路切换",
      desc: "外出用域名、在家或公司用局域网 IP；切换自动免密直达当前会话。仅在测通可用时才主动提示。",
      probeBtn: "检测连通",
      probing: "检测中…",
      kindPublic: "外网域名",
      kindLan: "局域网直连",
      kindVpn: "组网 IP",
      kindCustom: "自定义",
      statusCurrent: "当前使用",
      statusOnline: "已连通 · {ms}ms",
      statusOffline: "未连通",
      statusManual: "需手动直连",
      statusChecking: "检测中…",
      switchBtn: "切换",
      directBtn: "直连",
      switching: "切换中…",
      addPlaceholder: "添加备用地址，如 http://192.168.1.10:8765",
      addBtn: "添加",
      httpsHint: "当前为安全域名访问，Safari 不允许静默探测局域网 HTTP IP；回到家或公司 Wi-Fi 后可直接点上方「直连」。",
      bannerOnline: "{kind}已连通 ({ms}ms)",
      bannerSwitch: "切换"
    },
    "zh-TW": {
      title: "網路線路切換",
      desc: "外出用網域、在家或公司用區域網路 IP；切換自動免密直達目前會話，僅在測通時主動提示。",
      probeBtn: "檢測連通",
      probing: "檢測中…",
      kindPublic: "外網網域",
      kindLan: "區網直連",
      kindVpn: "組網 IP",
      kindCustom: "自訂",
      statusCurrent: "目前使用",
      statusOnline: "已連通 · {ms}ms",
      statusOffline: "未連通",
      statusManual: "需手動直連",
      statusChecking: "檢測中…",
      switchBtn: "切換",
      directBtn: "直連",
      switching: "切換中…",
      addPlaceholder: "新增備用網址，如 http://192.168.1.10:8765",
      addBtn: "新增",
      httpsHint: "目前為安全網域存取，Safari 不允許靜默探測區網 HTTP IP；回到家或公司 Wi-Fi 後可直接點上方「直連」。",
      bannerOnline: "{kind}已連通 ({ms}ms)",
      bannerSwitch: "切換"
    },
    "en": {
      title: "Network Switcher",
      desc: "Use your public domain outside and LAN IP on home/office Wi-Fi. Switching keeps your login & current chat; alerts only show when verified reachable.",
      probeBtn: "Check",
      probing: "Checking…",
      kindPublic: "Public Domain",
      kindLan: "LAN Direct",
      kindVpn: "VPN IP",
      kindCustom: "Custom",
      statusCurrent: "Current",
      statusOnline: "Online · {ms}ms",
      statusOffline: "Unreachable",
      statusManual: "Manual direct",
      statusChecking: "Checking…",
      switchBtn: "Switch",
      directBtn: "Open",
      switching: "Switching…",
      addPlaceholder: "Add URL, e.g. http://192.168.1.10:8765",
      addBtn: "Add",
      httpsHint: "While on HTTPS, Safari blocks silent probing of HTTP LAN IPs. Tap Open above once connected to home/office Wi-Fi.",
      bannerOnline: "{kind} reachable ({ms}ms)",
      bannerSwitch: "Switch"
    },
    "ja": {
      title: "ネットワーク切替",
      desc: "外出時はドメイン、自宅・社内では LAN IP へパスワード不要で切替。接続確認できた場合のみ通知します。",
      probeBtn: "接続確認",
      probing: "確認中…",
      kindPublic: "外部ドメイン",
      kindLan: "LAN 直結",
      kindVpn: "VPN IP",
      kindCustom: "カスタム",
      statusCurrent: "使用中",
      statusOnline: "接続可 · {ms}ms",
      statusOffline: "未接続",
      statusManual: "手動接続",
      statusChecking: "確認中…",
      switchBtn: "切替",
      directBtn: "開く",
      switching: "切替中…",
      addPlaceholder: "予備URLを追加 (例 http://192.168.1.10:8765)",
      addBtn: "追加",
      httpsHint: "HTTPS 閲覧中は Safari の制限で HTTP LAN を自動検出できません。同じ Wi-Fi 接続後に上の「開く」を押してください。",
      bannerOnline: "{kind} 接続可能 ({ms}ms)",
      bannerSwitch: "切替"
    },
    "ko": {
      title: "네트워크 전환",
      desc: "외출 시 도메인, 집/회사 Wi-Fi에서는 LAN IP로 재로그인 없이 전환합니다. 연결이 확인될 때만 안내합니다.",
      probeBtn: "연결 확인",
      probing: "확인 중…",
      kindPublic: "외부 도메인",
      kindLan: "LAN 직결",
      kindVpn: "VPN IP",
      kindCustom: "사용자 지정",
      statusCurrent: "사용 중",
      statusOnline: "연결됨 · {ms}ms",
      statusOffline: "연결 불가",
      statusManual: "수동 연결",
      statusChecking: "확인 중…",
      switchBtn: "전환",
      directBtn: "열기",
      switching: "전환 중…",
      addPlaceholder: "예비 주소 추가 (예: http://192.168.1.10:8765)",
      addBtn: "추가",
      httpsHint: "HTTPS 페이지에서는 Safari 보안 정책상 HTTP LAN 자동 탐지가 제한됩니다. 같은 Wi-Fi 연결 후 '열기'를 눌러 주세요.",
      bannerOnline: "{kind} 연결 가능 ({ms}ms)",
      bannerSwitch: "전환"
    },
    "fr": {
      title: "Changement de réseau",
      desc: "Domaine public à l'extérieur, IP locale au bureau ou à la maison. Bascule sans ressaisir le mot de passe ; alerte uniquement si joignable.",
      probeBtn: "Tester",
      probing: "Test…",
      kindPublic: "Domaine public",
      kindLan: "LAN direct",
      kindVpn: "IP VPN",
      kindCustom: "Personnalisé",
      statusCurrent: "Actuel",
      statusOnline: "En ligne · {ms}ms",
      statusOffline: "Hors ligne",
      statusManual: "Accès manuel",
      statusChecking: "Test…",
      switchBtn: "Basculer",
      directBtn: "Ouvrir",
      switching: "Bascule…",
      addPlaceholder: "Ajouter une URL, ex. http://192.168.1.10:8765",
      addBtn: "Ajouter",
      httpsHint: "En HTTPS, Safari bloque le test silencieux des IP LAN HTTP. Appuyez sur Ouvrir une fois sur le Wi-Fi local.",
      bannerOnline: "{kind} joignable ({ms}ms)",
      bannerSwitch: "Basculer"
    },
    "de": {
      title: "Netzwerkwechsel",
      desc: "Unterwegs per Domain, im WLAN per LAN-IP — nahtloser Wechsel im selben Chat. Hinweis nur bei bestätigter Erreichbarkeit.",
      probeBtn: "Prüfen",
      probing: "Prüfe…",
      kindPublic: "Domain",
      kindLan: "LAN direkt",
      kindVpn: "VPN-IP",
      kindCustom: "Benutzerdef.",
      statusCurrent: "Aktiv",
      statusOnline: "Online · {ms}ms",
      statusOffline: "Nicht erreichbar",
      statusManual: "Manuell öffnen",
      statusChecking: "Prüfe…",
      switchBtn: "Wechseln",
      directBtn: "Öffnen",
      switching: "Wechsle…",
      addPlaceholder: "URL hinzufügen, z. B. http://192.168.1.10:8765",
      addBtn: "Hinzuf.",
      httpsHint: "Auf HTTPS blockiert Safari stille Prüfungen von HTTP-LAN-IPs. Im lokalen WLAN einfach oben auf Öffnen tippen.",
      bannerOnline: "{kind} erreichbar ({ms}ms)",
      bannerSwitch: "Wechseln"
    },
    "es": {
      title: "Cambio de red",
      desc: "Usa tu dominio fuera y la IP local en casa u oficina sin volver a iniciar sesión. Solo avisa cuando está accesible.",
      probeBtn: "Comprobar",
      probing: "Probando…",
      kindPublic: "Dominio público",
      kindLan: "LAN directa",
      kindVpn: "IP VPN",
      kindCustom: "Personalizada",
      statusCurrent: "Actual",
      statusOnline: "En línea · {ms}ms",
      statusOffline: "Sin conexión",
      statusManual: "Acceso manual",
      statusChecking: "Probando…",
      switchBtn: "Cambiar",
      directBtn: "Abrir",
      switching: "Cambiando…",
      addPlaceholder: "Añadir URL, ej. http://192.168.1.10:8765",
      addBtn: "Añadir",
      httpsHint: "En HTTPS, Safari bloquea la detección automática de IP LAN HTTP. Toca Abrir al conectarte al Wi-Fi local.",
      bannerOnline: "{kind} disponible ({ms}ms)",
      bannerSwitch: "Cambiar"
    },
    "pt-BR": {
      title: "Troca de rede",
      desc: "Use o domínio fora e o IP local no Wi-Fi de casa ou trabalho sem redigitar senha. Avisa somente quando acessível.",
      probeBtn: "Testar",
      probing: "Testando…",
      kindPublic: "Domínio público",
      kindLan: "LAN direta",
      kindVpn: "IP VPN",
      kindCustom: "Personalizado",
      statusCurrent: "Atual",
      statusOnline: "Online · {ms}ms",
      statusOffline: "Indisponível",
      statusManual: "Acesso manual",
      statusChecking: "Testando…",
      switchBtn: "Trocar",
      directBtn: "Abrir",
      switching: "Trocando…",
      addPlaceholder: "Adicionar URL, ex. http://192.168.1.10:8765",
      addBtn: "Add",
      httpsHint: "Em HTTPS, o Safari bloqueia o teste silencioso de IPs LAN HTTP. Toque em Abrir quando estiver no Wi-Fi local.",
      bannerOnline: "{kind} disponível ({ms}ms)",
      bannerSwitch: "Trocar"
    },
    "ru": {
      title: "Переключение сети",
      desc: "Домен вне дома и локальный IP в Wi-Fi без повторного входа. Подсказка появляется только если адрес реально доступен.",
      probeBtn: "Проверить",
      probing: "Проверка…",
      kindPublic: "Внешний домен",
      kindLan: "Локальная сеть",
      kindVpn: "VPN IP",
      kindCustom: "Свой адрес",
      statusCurrent: "Текущий",
      statusOnline: "Доступен · {ms}мс",
      statusOffline: "Недоступен",
      statusManual: "Вручную",
      statusChecking: "Проверка…",
      switchBtn: "Перейти",
      directBtn: "Открыть",
      switching: "Переход…",
      addPlaceholder: "Добавить URL, напр. http://192.168.1.10:8765",
      addBtn: "Добавить",
      httpsHint: "С HTTPS Safari блокирует фоновую проверку HTTP LAN IP. В локальном Wi-Fi просто нажмите «Открыть».",
      bannerOnline: "{kind} доступен ({ms}мс)",
      bannerSwitch: "Перейти"
    },
    "vi": {
      title: "Chuyển mạng",
      desc: "Dùng tên miền khi ra ngoài, IP nội bộ khi ở nhà/công ty mà không cần đăng nhập lại. Chỉ gợi ý khi kiểm tra thông.",
      probeBtn: "Kiểm tra",
      probing: "Đang kiểm tra…",
      kindPublic: "Tên miền",
      kindLan: "LAN nội bộ",
      kindVpn: "IP VPN",
      kindCustom: "Tùy chỉnh",
      statusCurrent: "Hiện tại",
      statusOnline: "Thông · {ms}ms",
      statusOffline: "Không thông",
      statusManual: "Mở thủ công",
      statusChecking: "Đang kiểm tra…",
      switchBtn: "Chuyển",
      directBtn: "Mở",
      switching: "Đang chuyển…",
      addPlaceholder: "Thêm địa chỉ, VD http://192.168.1.10:8765",
      addBtn: "Thêm",
      httpsHint: "Khi đang ở HTTPS, Safari chặn dò ngầm IP LAN HTTP. Hãy nhấn Mở khi đã kết nối Wi-Fi nội bộ.",
      bannerOnline: "{kind} đã thông ({ms}ms)",
      bannerSwitch: "Chuyển"
    },
    "tr": {
      title: "Ağ Değiştirici",
      desc: "Dışarıda alan adı, evde/ofiste yerel IP ile şifresiz geçiş. Yalnızca erişilebilir olduğu doğrulandığında bildirir.",
      probeBtn: "Kontrol et",
      probing: "Kontrol…",
      kindPublic: "Genel Alan Adı",
      kindLan: "Yerel Ağ (LAN)",
      kindVpn: "VPN IP",
      kindCustom: "Özel",
      statusCurrent: "Mevcut",
      statusOnline: "Erişilebilir · {ms}ms",
      statusOffline: "Erişilemiyor",
      statusManual: "Elle aç",
      statusChecking: "Kontrol…",
      switchBtn: "Geç",
      directBtn: "Aç",
      switching: "Geçiliyor…",
      addPlaceholder: "URL ekle, ör. http://192.168.1.10:8765",
      addBtn: "Ekle",
      httpsHint: "HTTPS üzerinden Safari, HTTP LAN IP kontrolünü engeller. Yerel Wi-Fi'a bağlanınca yukarıdan Aç'a dokunun.",
      bannerOnline: "{kind} erişilebilir ({ms}ms)",
      bannerSwitch: "Geç"
    },
    "th": {
      title: "สลับเส้นทางเครือข่าย",
      desc: "ใช้โดเมนสาธารณะเมื่ออยู่นอกบ้าน และสลับเป็น IP วงแลนเมื่ออยู่ที่บ้าน/ออฟฟิศโดยไม่ต้องใส่รหัสใหม่",
      probeBtn: "ตรวจสอบ",
      probing: "กำลังตรวจ…",
      kindPublic: "โดเมนสาธารณะ",
      kindLan: "วงแลน (LAN)",
      kindVpn: "VPN IP",
      kindCustom: "กำหนดเอง",
      statusCurrent: "ปัจจุบัน",
      statusOnline: "ใช้งานได้ · {ms}ms",
      statusOffline: "ไม่ตอบสนอง",
      statusManual: "เปิดเอง",
      statusChecking: "กำลังตรวจ…",
      switchBtn: "สลับ",
      directBtn: "เปิด",
      switching: "กำลังสลับ…",
      addPlaceholder: "เพิ่ม URL เช่น http://192.168.1.10:8765",
      addBtn: "เพิ่ม",
      httpsHint: "เมื่อเปิดผ่าน HTTPS เบราว์เซอร์ Safari จะบล็อกการตรวจ IP วงแลนแบบ HTTP แตะ「เปิด」เมื่อเชื่อมต่อ Wi-Fi ภายในแล้ว",
      bannerOnline: "{kind} พร้อมใช้งาน ({ms}ms)",
      bannerSwitch: "สลับ"
    }
  };

  function tn(key, vars) {
    var d = NET_STRINGS[currentLang] || NET_STRINGS["zh-CN"];
    var out = d[key] || NET_STRINGS["en"][key] || key;
    if (vars) {
      for (var k in vars) {
        if (Object.prototype.hasOwnProperty.call(vars, k)) {
          out = out.split("{" + k + "}").join(String(vars[k]));
        }
      }
    }
    return out;
  }

  var networkState = {
    routes: [], // { url, origin, kind, iface, custom, status: 'current'|'checking'|'online'|'offline'|'manual', latencyMs }
    probing: false,
    switchingUrl: "",
    dismissedBannerOrigin: ""
  };
  try { networkState.dismissedBannerOrigin = sessionStorage.getItem("agy_pt_net_dismissed") || ""; } catch (e) {}

  function normalizeOrigin(raw) {
    var s = String(raw || "").trim();
    if (!s) return "";
    if (!/^https?:\/\//i.test(s)) s = "http://" + s;
    try {
      var u = new URL(s);
      if (u.protocol !== "http:" && u.protocol !== "https:") return "";
      return u.origin;
    } catch (e) {
      return "";
    }
  }

  function isLoopbackOrigin(origin) {
    return /^https?:\/\/(?:127\.0\.0\.1|localhost)(?::\d+)?$/i.test(String(origin || ""));
  }

  function getEffectiveOrigin() {
    var nativeApp = window.__agyNativeApp;
    if (nativeApp && nativeApp.isNative && typeof nativeApp.getState === "function") {
      try {
        var st = nativeApp.getState();
        var active = st && normalizeOrigin(st.activeOrigin);
        if (active) return active;
      } catch (e) {}
    }
    return location.origin;
  }

  var switchResetTimer = null;

  function loadCustomRoutes() {
    try {
      var raw = localStorage.getItem(KEY_CUSTOM_ROUTES);
      var arr = raw ? JSON.parse(raw) : [];
      if (!Array.isArray(arr)) return [];
      return arr.map(normalizeOrigin).filter(Boolean);
    } catch (e) { return []; }
  }

  function saveCustomRoutes(list) {
    try { localStorage.setItem(KEY_CUSTOM_ROUTES, JSON.stringify(list)); } catch (e) {}
  }

  function addCustomRoute(raw) {
    var origin = normalizeOrigin(raw);
    if (!origin) return false;
    var list = loadCustomRoutes();
    if (list.indexOf(origin) === -1) {
      list.push(origin);
      saveCustomRoutes(list);
    }
    refreshNetworkRoutes(true);
    return true;
  }

  function removeCustomRoute(origin) {
    var list = loadCustomRoutes().filter(function (x) { return x !== origin; });
    saveCustomRoutes(list);
    refreshNetworkRoutes(false);
  }

  function routeKindLabel(kind) {
    if (kind === "public") return tn("kindPublic");
    if (kind === "lan") return tn("kindLan");
    if (kind === "vpn") return tn("kindVpn");
    return tn("kindCustom");
  }

  function probeSingleRoute(route) {
    var curOrigin = getEffectiveOrigin();
    if (route.origin === curOrigin) {
      route.status = "current";
      route.latencyMs = 0;
      return Promise.resolve(route);
    }
    var isMixedBlock = location.protocol === "https:" && route.origin.indexOf("http://") === 0;
    route.status = "checking";
    var ctrl = typeof AbortController === "function" ? new AbortController() : null;
    var timer = setTimeout(function () { if (ctrl) ctrl.abort(); }, 1500);
    var t0 = Date.now();
    return fetch(route.origin + "/__agy/api/powertools/ping", {
      method: "GET",
      mode: "cors",
      cache: "no-store",
      signal: ctrl ? ctrl.signal : undefined
    }).then(function (r) {
      clearTimeout(timer);
      if (r && r.ok) {
        route.status = "online";
        route.latencyMs = Math.max(1, Date.now() - t0);
      } else {
        route.status = isMixedBlock ? "manual" : "offline";
        route.latencyMs = null;
      }
      return route;
    }).catch(function () {
      clearTimeout(timer);
      route.status = isMixedBlock ? "manual" : "offline";
      route.latencyMs = null;
      return route;
    });
  }

  function renderNetworkBanner() {
    var old = document.getElementById("agy-pt-net-banner");
    if (sheetOpen || location.pathname.indexOf("/__agy/") === 0) {
      if (old && old.parentNode) old.parentNode.removeChild(old);
      return;
    }
    // Only suggest an alternate route that is ACTUALLY verified online right now!
    var curRoute = networkState.routes.find(function (x) { return x.origin === location.origin; });
    var curIsLan = (curRoute && curRoute.kind === "lan") || /^https?:\/\/(?:10\.|192\.168\.|172\.(?:1[6-9]|2\d|3[01])\.|100\.)/.test(location.origin);
    var curIsHttps = location.protocol === "https:";
    var best = null;
    for (var i = 0; i < networkState.routes.length; i++) {
      var r = networkState.routes[i];
      if (r.status !== "online" || r.origin === location.origin) continue;
      if (r.origin === networkState.dismissedBannerOrigin) continue;
      // On public domain -> prefer any reachable LAN/VPN/custom route (preferring HTTPS LAN over HTTP LAN)
      // On HTTP LAN -> suggest HTTPS LAN if reachable; already on HTTPS LAN -> stay put
      if (!curIsLan && (r.kind === "lan" || r.kind === "vpn" || r.custom)) {
        var rHttps = r.origin.indexOf("https://") === 0;
        var bHttps = best && best.origin.indexOf("https://") === 0;
        if (!best || (rHttps && !bHttps) || (rHttps === bHttps && (r.latencyMs || 9999) < (best.latencyMs || 9999))) best = r;
      } else if (curIsLan && !curIsHttps && r.kind === "lan" && r.origin.indexOf("https://") === 0) {
        if (!best || (r.latencyMs || 9999) < (best.latencyMs || 9999)) best = r;
      }
    }
    if (window.__agyNativeApp && window.__agyNativeApp.isNative) {
      if (old && old.parentNode) old.parentNode.removeChild(old);
      return;
    }
    if (!best) {
      if (old && old.parentNode) old.parentNode.removeChild(old);
      return;
    }
    if (!document.body) return;
    var el = old || document.createElement("div");
    el.id = "agy-pt-net-banner";
    el.setAttribute("data-agy-no-translate", "1");
    el.innerHTML =
      '<span style="width:7px;height:7px;border-radius:50%;background:#34d399;flex-shrink:0"></span>'
      + '<span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">' + esc(tn("bannerOnline", { kind: routeKindLabel(best.kind), ms: best.latencyMs || 1 })) + "</span>"
      + '<button type="button" class="agy-pt-btn sm primary" id="agy-pt-net-banner-go" style="padding:4px 10px;border-radius:999px;flex-shrink:0">' + esc(tn("bannerSwitch")) + "</button>"
      + '<button type="button" id="agy-pt-net-banner-x" aria-label="' + esc(t("close")) + '" style="border:none;background:transparent;color:#a1a1aa;cursor:pointer;padding:2px 4px;font-size:14px;line-height:1">×</button>';
    if (!el.isConnected) document.body.appendChild(el);
    var goBtn = document.getElementById("agy-pt-net-banner-go");
    if (goBtn) goBtn.onclick = function () { switchNetworkRoute(best.origin); };
    var xBtn = document.getElementById("agy-pt-net-banner-x");
    if (xBtn) xBtn.onclick = function () {
      networkState.dismissedBannerOrigin = best.origin;
      try { sessionStorage.setItem("agy_pt_net_dismissed", best.origin); } catch (e) {}
      renderNetworkBanner();
    };
  }

  function refreshNetworkRoutes(runProbe) {
    return api("/__agy/api/powertools/network").then(function (d) {
      var curOrig = getEffectiveOrigin();
      var isNativeApp = Boolean(window.__agyNativeApp && window.__agyNativeApp.isNative);
      var list = [];
      var seen = {};
      var serverRoutes = (d && Array.isArray(d.endpoints)) ? d.endpoints : [];
      for (var i = 0; i < serverRoutes.length; i++) {
        var orig = normalizeOrigin(serverRoutes[i].url);
        if (!orig || seen[orig]) continue;
        seen[orig] = true;
        list.push({
          url: orig,
          origin: orig,
          kind: serverRoutes[i].kind || "lan",
          iface: serverRoutes[i].iface || "",
          custom: false,
          status: orig === curOrig ? "current" : "checking",
          latencyMs: null
        });
      }
      var custom = loadCustomRoutes();
      for (var j = 0; j < custom.length; j++) {
        if (seen[custom[j]]) continue;
        seen[custom[j]] = true;
        list.push({
          url: custom[j],
          origin: custom[j],
          kind: "custom",
          iface: "",
          custom: true,
          status: custom[j] === curOrig ? "current" : "checking",
          latencyMs: null
        });
      }
      if (curOrig && !seen[curOrig] && !(isNativeApp && isLoopbackOrigin(curOrig))) {
        list.unshift({
          url: curOrig,
          origin: curOrig,
          kind: curOrig.indexOf("https://") === 0 ? "public" : "lan",
          iface: "",
          custom: false,
          status: "current",
          latencyMs: 0
        });
      }
      networkState.routes = list;
      if (!runProbe) {
        if (sheetOpen) renderSheet();
        return list;
      }
      networkState.probing = true;
      if (sheetOpen) renderSheet();
      return Promise.all(list.map(probeSingleRoute)).then(function () {
        networkState.probing = false;
        renderNetworkBanner();
        if (sheetOpen) renderSheet();
        return networkState.routes;
      });
    }).catch(function () {
      networkState.probing = false;
      return networkState.routes;
    });
  }

  function switchNetworkRoute(targetOrigin) {
    var curOrig = getEffectiveOrigin();
    if (!targetOrigin || targetOrigin === curOrig) return;
    networkState.switchingUrl = targetOrigin;
    if (sheetOpen) renderSheet();
    var nativeApp = window.__agyNativeApp;
    if (nativeApp && nativeApp.isNative && typeof nativeApp.switchRoute === "function") {
      nativeApp.switchRoute(targetOrigin);
      if (switchResetTimer) clearTimeout(switchResetTimer);
      switchResetTimer = setTimeout(function () {
        switchResetTimer = null;
        if (networkState.switchingUrl === targetOrigin) {
          networkState.switchingUrl = "";
          if (sheetOpen && activeTab === "settings") renderSheet();
        }
      }, 2500);
      return;
    }
    var nextPath = (location.pathname || "/") + (location.search || "");
    api("/__agy/api/powertools/handoff", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ next: nextPath })
    }).then(function (d) {
      if (d && d.token) {
        window.location.href = targetOrigin + "/__agy/handoff?t=" + encodeURIComponent(d.token) + "&next=" + encodeURIComponent(nextPath);
      } else {
        window.location.href = targetOrigin + nextPath;
      }
    }).catch(function () {
      window.location.href = targetOrigin + nextPath;
    });
  }

  function renderNetworkCard() {
    var routes = networkState.routes || [];
    var hasManualHttp = routes.some(function (r) { return r.status === "manual"; });
    var html = '<div class="agy-pt-card">';
    html += '<div class="agy-pt-card-head" style="margin-bottom:4px">';
    html += '<div class="agy-pt-card-title-row">';
    html += '<div class="agy-pt-sec-icon green">'
      + '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'
      + '<path d="M5 12.55a11 11 0 0 1 14.08 0"/><path d="M1.42 9a16 16 0 0 1 21.16 0"/><path d="M8.53 16.11a6 6 0 0 1 6.95 0"/><line x1="12" y1="20" x2="12.01" y2="20"/>'
      + "</svg></div>";
    html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(tn("title")) + "</div></div>";
    html += "</div>";
    html += '<div style="display:flex;align-items:center;gap:6px">';
    if (window.__agyNativeApp && window.__agyNativeApp.isNative) {
      html += '<button type="button" class="agy-pt-btn sm" id="agy-pt-native-settings-net">' + esc(currentLang.indexOf("zh") === 0 ? "App 路由设置" : "App Routes") + "</button>";
    }
    html += '<button type="button" class="agy-pt-btn sm" id="agy-pt-net-probe"' + (networkState.probing ? " disabled" : "") + ">" + esc(networkState.probing ? tn("probing") : tn("probeBtn")) + "</button>";
    html += "</div>";
    html += "</div>";
    html += '<div class="agy-pt-sub" style="margin-top:0;margin-bottom:8px">' + esc(tn("desc")) + "</div>";

    for (var i = 0; i < routes.length; i++) {
      var r = routes[i];
      var displayHost = r.origin.replace(/^https?:\/\//i, "");
      var kindLbl = routeKindLabel(r.kind) + (r.iface ? " (" + r.iface + ")" : "");
      var statusBadge = "";
      var actionBtn = "";
      if (r.status === "current") {
        statusBadge = '<span class="agy-pt-pill-badge green">' + esc(tn("statusCurrent")) + "</span>";
      } else if (r.status === "online") {
        statusBadge = '<span style="color:#4ade80;font-weight:600">' + esc(tn("statusOnline", { ms: r.latencyMs || 1 })) + "</span>";
        actionBtn = '<button type="button" class="agy-pt-btn sm primary" data-net-switch="' + esc(r.origin) + '"' + (networkState.switchingUrl ? " disabled" : "") + ">" + esc(networkState.switchingUrl === r.origin ? tn("switching") : tn("switchBtn")) + "</button>";
      } else if (r.status === "manual") {
        statusBadge = '<span>' + esc(tn("statusManual")) + "</span>";
        actionBtn = '<button type="button" class="agy-pt-btn sm" data-net-switch="' + esc(r.origin) + '"' + (networkState.switchingUrl ? " disabled" : "") + ">" + esc(networkState.switchingUrl === r.origin ? tn("switching") : tn("directBtn")) + "</button>";
      } else if (r.status === "checking") {
        statusBadge = '<span>' + esc(tn("statusChecking")) + "</span>";
      } else {
        statusBadge = '<span>' + esc(tn("statusOffline")) + "</span>";
      }
      html += '<div class="agy-pt-net-item">';
      html += '<div style="min-width:0;flex:1"><div class="agy-pt-net-url">' + esc(displayHost) + '</div><div class="agy-pt-net-meta"><span>' + esc(kindLbl) + "</span>" + (r.status !== "current" ? "<span>·</span>" + statusBadge : "") + "</div></div>";
      html += '<div style="display:flex;align-items:center;gap:6px;flex-shrink:0">';
      if (r.status === "current") html += statusBadge;
      else if (actionBtn) html += actionBtn;
      if (r.custom && r.status !== "current") {
        html += '<button type="button" class="agy-pt-btn sm" data-net-del="' + esc(r.origin) + '" style="padding:4px 7px;opacity:.7" aria-label="Remove">×</button>';
      }
      html += "</div></div>";
    }

    if (hasManualHttp) {
      html += '<div class="agy-pt-callout" style="margin-top:8px">' + esc(tn("httpsHint")) + "</div>";
    }

    html += '<div class="agy-pt-net-add">'
      + '<input type="url" id="agy-pt-net-add-input" class="agy-pt-input" placeholder="' + esc(tn("addPlaceholder")) + '">'
      + '<button type="button" id="agy-pt-net-add-btn" class="agy-pt-btn sm">' + esc(tn("addBtn")) + "</button>"
      + "</div>";
    html += "</div>";
    return html;
  }

  // Escape key closes sheet
  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape" && sheetOpen) closeSheet();
  });
  window.addEventListener("agy-native-state-change", function () {
    if (switchResetTimer) {
      clearTimeout(switchResetTimer);
      switchResetTimer = null;
    }
    networkState.switchingUrl = "";
    var curOrig = getEffectiveOrigin();
    if (Array.isArray(networkState.routes)) {
      for (var i = 0; i < networkState.routes.length; i++) {
        var r = networkState.routes[i];
        if (r.origin === curOrig) {
          r.status = "current";
          r.latencyMs = 0;
        } else if (r.status === "current") {
          r.status = "online";
          r.latencyMs = null;
        }
      }
    }
    if (sheetOpen && activeTab === "settings") renderSheet();
  });

  // Expose helper to open hub programmatically
  window.__agyOpenEnhanceHub = openSheet;

  // Boot & Header / Runtime Composer Observer
  var uiSyncRaf = 0;
  function scheduleUiMounts() {
    if (uiSyncRaf) return;
    uiSyncRaf = requestAnimationFrame(function () {
      uiSyncRaf = 0;
      ensureHeaderButton();
      ensureRuntimeComposerSlot();
      fixSingleTildeInScope(document);
      syncPinnedProjects();
      syncOverviewGutterReserves();
    });
  }

  function boot() {
    bindPushController();
    fetchOverview();
    fetchProjects(false);
    refreshNetworkRoutes(true);
    installProjectPathMenuFeature();
    ensureHeaderButton();
    ensureRuntimeComposerSlot();
    fixSingleTildeInScope(document);
    syncPinnedProjects();
    syncOverviewGutterReserves();
    if (typeof MutationObserver === "function" && document.body) {
      var uiObs = new MutationObserver(scheduleUiMounts);
      uiObs.observe(document.body, { childList: true, subtree: true });
    }
    window.addEventListener("popstate", scheduleUiMounts);
    window.addEventListener("resize", scheduleUiMounts);
    window.addEventListener("orientationchange", function () {
      scheduleUiMounts();
      setTimeout(scheduleUiMounts, 250);
    });
    setTimeout(scheduleUiMounts, 600);
    setTimeout(scheduleUiMounts, 1800);
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot, { once: true });
  } else {
    boot();
  }
  var lastNetRecoverAt = 0;
  function refreshAfterNetworkRecovery() {
    if (document.hidden || switchingId) return;
    var now = Date.now();
    if (now - lastNetRecoverAt < 400) return;
    lastNetRecoverAt = now;
    fetchOverview();
    refreshNetworkRoutes(true);
    scheduleUiMounts();
  }
  window.__agyPowertoolsRefresh = refreshAfterNetworkRecovery;
  window.addEventListener("online", refreshAfterNetworkRecovery);
  window.addEventListener("agy-network-recovered", refreshAfterNetworkRecovery);

  setInterval(function () {
    if (!document.hidden && !switchingId) fetchOverview();
  }, 120000);
  document.addEventListener("visibilitychange", function () {
    if (!document.hidden && !switchingId) {
      fetchOverview();
      refreshNetworkRoutes(true);
    }
  });
})();
