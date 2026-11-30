(function () {
  "use strict";
  if (window.__agyPowertoolsMobileLoaded) return;
  window.__agyPowertoolsMobileLoaded = true;

  var KEY_ZH = "agy_pt_zh";
  var KEY_COMPACT = "agy_pt_compact";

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

  var zhEnabled = readFlag(KEY_ZH, true);
  var compactEnabled = readFlag(KEY_COMPACT, true);
  var overviewData = null;
  var loadingOverview = false;
  var sheetOpen = false;
  var confirmSwitchId = "";
  var switchingId = "";
  var statusBanner = null; // { kind: 'ok'|'err'|'info', text: string }
  var listeners = [];
  var contextCache = {}; // conversationId -> { data, fetchedAt }

  function notify() {
    listeners.forEach(function (fn) { try { fn(); } catch (e) {} });
    if (sheetOpen) renderSheet();
  }

  // 1. Compact Layout & Powertools Mobile UI CSS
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
    '.agy-pt-composer-group{position:relative;display:inline-flex;align-items:center;gap:2px;flex-shrink:0}',
    '.agy-pt-icon-btn{display:inline-flex;align-items:center;justify-content:center;gap:3px;height:28px;padding:0 6px;border-radius:7px;border:none;background:transparent;color:inherit;font-size:12px;line-height:1;font-variant-numeric:tabular-nums;cursor:pointer;white-space:nowrap;touch-action:manipulation;-webkit-tap-highlight-color:transparent;transition:background-color .15s,color .15s}',
    '.agy-pt-icon-btn:hover,.agy-pt-icon-btn[aria-expanded="true"]{background:rgba(128,128,128,0.16)}',
    '.agy-pt-icon-btn.icon-only{width:28px;padding:0}',
    '@media(max-width:365px){.agy-pt-icon-btn{padding:0 4px;font-size:11px;gap:2px}.agy-pt-icon-btn.icon-only{width:26px}}',
    '.agy-pt-popover{position:absolute;bottom:100%;margin-bottom:8px;z-index:80;border-radius:12px;padding:12px;box-shadow:0 10px 30px rgba(0,0,0,0.38);max-height:72vh;overflow-y:auto;-webkit-overflow-scrolling:touch}',
    '#agy-pt-backdrop{position:fixed;inset:0;z-index:9998;background:rgba(0,0,0,0.58);backdrop-filter:blur(3px);-webkit-backdrop-filter:blur(3px);display:flex;align-items:flex-end;justify-content:center;padding:0}',
    '@media(min-width:640px){#agy-pt-backdrop{align-items:center;padding:20px}}',
    '#agy-pt-sheet{width:100%;max-width:460px;max-height:84vh;overflow-y:auto;-webkit-overflow-scrolling:touch;background:#16161a;color:#f4f4f5;border:1px solid rgba(255,255,255,0.12);border-radius:18px 18px 0 0;padding:16px 16px calc(env(safe-area-inset-bottom,0px) + 18px);font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;box-shadow:0 -8px 32px rgba(0,0,0,0.5)}',
    '@media(min-width:640px){#agy-pt-sheet{border-radius:16px;padding-bottom:18px}}',
    '.agy-pt-head{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:12px}',
    '.agy-pt-title{font-size:16px;font-weight:600}',
    '.agy-pt-btn{font-size:12.5px;padding:6px 11px;border-radius:8px;border:1px solid rgba(255,255,255,0.16);background:rgba(255,255,255,0.05);color:#f4f4f5;cursor:pointer;touch-action:manipulation}',
    '.agy-pt-btn.primary{background:#3b82f6;border-color:#3b82f6;color:#fff;font-weight:500}',
    '.agy-pt-btn.danger{background:rgba(239,68,68,0.16);border-color:rgba(239,68,68,0.4);color:#fca5a5}',
    '.agy-pt-btn:disabled{opacity:.55;cursor:wait}',
    '.agy-pt-toggles{display:flex;gap:8px;margin-bottom:14px}',
    '.agy-pt-chip{flex:1;display:flex;align-items:center;justify-content:space-between;padding:9px 12px;border-radius:10px;border:1px solid rgba(255,255,255,0.1);background:rgba(255,255,255,0.03);font-size:13px;cursor:pointer;touch-action:manipulation}',
    '.agy-pt-chip.on{border-color:rgba(59,130,246,0.55);background:rgba(59,130,246,0.12)}',
    '.agy-pt-card{padding:12px 13px;border-radius:12px;border:1px solid rgba(255,255,255,0.1);background:rgba(255,255,255,0.03);margin-bottom:10px}',
    '.agy-pt-card.active{border-color:rgba(34,197,94,0.45);background:rgba(34,197,94,0.06)}',
    '.agy-pt-acct-top{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:8px}',
    '.agy-pt-email{font-size:13.5px;font-weight:600;word-break:break-all}',
    '.agy-pt-sub{font-size:11.5px;color:#a1a1aa;margin-top:2px}',
    '.agy-pt-tag{font-size:11px;padding:2px 7px;border-radius:999px;background:rgba(34,197,94,0.18);color:#4ade80;white-space:nowrap;flex-shrink:0}',
    '.agy-pt-group{margin-top:8px}',
    '.agy-pt-gname{font-size:12px;color:#d4d4d8;margin-bottom:4px;display:flex;justify-content:space-between}',
    '.agy-pt-row{display:flex;align-items:center;gap:8px;margin-top:4px;font-size:12px}',
    '.agy-pt-win{width:34px;color:#a1a1aa;flex-shrink:0}',
    '.agy-pt-bar-bg{flex:1;height:6px;border-radius:999px;background:rgba(255,255,255,0.1);overflow:hidden}',
    '.agy-pt-bar-fg{height:100%;border-radius:999px;transition:width .25s}',
    '.agy-pt-pct{width:38px;text-align:right;font-variant-numeric:tabular-nums;font-weight:500;flex-shrink:0}',
    '.agy-pt-reset{font-size:11px;color:#a1a1aa;margin-left:42px;margin-top:1px}',
    '.agy-pt-banner{padding:9px 11px;border-radius:10px;font-size:12.5px;margin-bottom:12px;line-height:1.5}',
    '.agy-pt-banner.ok{background:rgba(34,197,94,0.14);color:#86efac}',
    '.agy-pt-banner.err{background:rgba(239,68,68,0.14);color:#fca5a5}',
    '.agy-pt-banner.info{background:rgba(59,130,246,0.16);color:#93c5fd}'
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

  // 2. Chinese Localization (reusing installed agy-powertools/lib/native-i18n.js)
  var i18nLoaded = false;
  function loadI18nScript() {
    if (i18nLoaded) return;
    i18nLoaded = true;
    window.__agyInitialSettings = { enabled: true, language: zhEnabled ? "zh-CN" : "en" };
    try { localStorage.setItem("agy-powertools-language", zhEnabled ? "zh-CN" : "en"); } catch (e) {}
    var s = document.createElement("script");
    s.id = "agy-pt-i18n";
    s.src = "/__agy/powertools/i18n.js";
    s.async = true;
    s.onload = function () {
      if (window.__agyLocalization && typeof window.__agyLocalization.apply === "function") {
        window.__agyLocalization.apply(zhEnabled ? "zh-CN" : "en", true, true);
      }
    };
    (document.head || document.documentElement).appendChild(s);
  }
  loadI18nScript();

  function applyZh(on) {
    zhEnabled = !!on;
    saveFlag(KEY_ZH, zhEnabled);
    try { localStorage.setItem("agy-powertools-language", zhEnabled ? "zh-CN" : "en"); } catch (e) {}
    if (window.__agyLocalization && typeof window.__agyLocalization.apply === "function") {
      window.__agyLocalization.apply(zhEnabled ? "zh-CN" : "en", true, true);
    } else if (zhEnabled) {
      loadI18nScript();
    }
    notify();
  }

  // 3. API Helpers
  function api(path, opts) {
    return fetch(path, Object.assign({ credentials: "same-origin", cache: "no-store" }, opts || {})).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || ("请求失败 (" + r.status + ")"));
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
    statusBanner = { kind: "info", text: "正在刷新全部账号额度，请稍候…" };
    notify();
    api("/__agy/api/powertools/refresh-quotas", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}"
    }).then(function (d) {
      overviewData = d;
      statusBanner = { kind: "ok", text: "已刷新最新额度数据" };
    }).catch(function (e) {
      statusBanner = { kind: "err", text: (e && e.message) || "刷新失败，请稍后重试" };
    }).then(function () {
      loadingOverview = false;
      notify();
    });
  }

  function performSwitchAccount(acctId, email) {
    switchingId = acctId;
    confirmSwitchId = "";
    statusBanner = { kind: "info", text: "正在切换到 " + email + "，Mac 桌面端重启后约 5～10 秒自动重连…" };
    notify();
    api("/__agy/api/powertools/switch-account", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ accountId: acctId })
    }).then(function (res) {
      if (res && res.unchanged) {
        switchingId = "";
        statusBanner = { kind: "ok", text: "当前已经是该账号" };
        notify();
        return;
      }
      statusBanner = { kind: "info", text: (res && res.message) || "已触发切号，正在等待桌面端重连…" };
      notify();
      var tries = 0;
      var poll = setInterval(function () {
        tries++;
        api("/__agy/api/powertools/overview").then(function (d) {
          if (d && d.currentEmail && d.currentEmail.toLowerCase() === email.toLowerCase()) {
            clearInterval(poll);
            overviewData = d;
            switchingId = "";
            statusBanner = { kind: "ok", text: "已成功切换到 " + email + "！即将刷新页面…" };
            notify();
            setTimeout(function () { window.location.reload(); }, 900);
          } else if (tries >= 22) {
            clearInterval(poll);
            switchingId = "";
            if (d) overviewData = d;
            statusBanner = { kind: "info", text: "切号指令已发送，请稍后手动刷新页面确认。" };
            notify();
          }
        }).catch(function () {
          if (tries >= 22) {
            clearInterval(poll);
            switchingId = "";
            statusBanner = { kind: "info", text: "正在等待桌面端恢复，请稍后刷新页面。" };
            notify();
          }
        });
      }, 2000);
    }).catch(function (e) {
      switchingId = "";
      statusBanner = { kind: "err", text: (e && e.message) || "切换账号失败" };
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
    if (diffMin < 60) return diffMin + " 分钟后重置";
    var hours = Math.floor(diffMin / 60);
    var mins = diffMin % 60;
    if (hours < 24) return hours + " 小时" + (mins ? " " + mins + " 分" : "") + "后重置";
    var days = Math.floor(hours / 24);
    var remH = hours % 24;
    return days + " 天" + (remH ? " " + remH + " 小时" : "") + "后重置";
  }
  function shortGroupName(name) {
    if (/gemini/i.test(name)) return "Gemini";
    if (/claude|gpt/i.test(name)) return "Claude / GPT";
    return name || "模型额度";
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
    // Also inspect model selector text in the composer if hint is empty.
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

  // Context Breakdown Palette & Labels (aligned with agy-powertools/lib/native-ui.js)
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
  var CATEGORY_ZH = {
    "System Prompt": "系统提示词",
    "Tools": "工具定义",
    "Chat Messages": "对话消息",
    "Skills": "技能",
    "Rules": "规则",
    "Mcp Tools": "MCP 工具",
    "Subagents": "子代理",
    "Plugins": "插件",
    "Free": "剩余空间",
    "剩余空间": "剩余空间"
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
    return (zhEnabled && CATEGORY_ZH[label]) ? CATEGORY_ZH[label] : (label || "其他");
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
        label: groups[i].name || "其他",
        tokens: tok,
        percent: Number(((tok / max) * 100).toFixed(1)),
        tone: "active"
      });
    }
    var freeTok = Math.max(0, max - used);
    cats.push({
      key: "free",
      label: "剩余空间",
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

  // 4. Powertools-Style Inline Composer Slot
  // Mounted inside Antigravity's native composer toolbar right next to the Send button:
  //   [Context Ring %]  [5h Quota Ring %]  [Account Switcher & UI]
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
    var popSt = R.useState(null); // null | { kind: 'context'|'quota', left: number, width: number }
    var popover = popSt[0], setPopover = popSt[1];
    var wrapRef = R.useRef(null);

    // Subscribe to overview / quota / toggle updates.
    R.useEffect(function () {
      var fn = function () { setTick(function (x) { return x + 1; }); };
      listeners.push(fn);
      return function () {
        var idx = listeners.indexOf(fn);
        if (idx >= 0) listeners.splice(idx, 1);
      };
    }, []);

    // Fetch accurate Powertools context data when conversationId or step changes.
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
      // Secondary refresh after 1.5s to catch SQLite/transcript flush after a reply finishes.
      var t2 = lastStep >= 0 ? setTimeout(function () { runFetch(true); }, 1500) : null;
      return function () {
        alive = false;
        clearTimeout(t1);
        if (t2) clearTimeout(t2);
      };
    }, [convId, lastStep, estTokens, compacted]);

    // Dismiss popover on outside pointerdown or Escape.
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

    // Resolve Context Window (Powertools accurate values first, Redux fallback second)
    var cw = (ptCtx && ptCtx.contextWindow && Number(ptCtx.contextWindow.usedTokens) > 0)
      ? ptCtx.contextWindow
      : buildFallbackContext(usage, compacted);
    var showContext = Boolean(cw && Number(cw.usedTokens) > 0);
    var cwPct = cw && cw.usedPercent != null ? Number(cw.usedPercent) : null;
    var cwColor = cwPct != null && cwPct >= 95 ? "#ef4444" : (cwPct != null && cwPct >= 80 ? "#f59e0b" : undefined);
    var cwPrefix = cw && cw.compactedPending ? "≈" : "";
    var cwLabel = cwPct != null ? (cwPrefix + cwPct + "%") : (cw ? cwPrefix + fmtTokens(cw.usedTokens) : "");
    var ringCirc = 40.84; // 2 * PI * 6.5 (matches agy-powertools Ring)

    // Resolve 5-Hour Quota for active model family
    var q5 = resolveActive5hQuota(ptCtx && ptCtx.modelName);
    var q5Color = q5 ? pctColor(q5.fraction) : undefined;

    // Context Breakdown Popover (mirrors agy-powertools ContextDetails)
    var renderContextPopover = function () {
      if (!cw) return null;
      var cats = (cw.categories || []).slice().sort(function (a, b) {
        var ra = categoryRank(a.label), rb = categoryRank(b.label);
        if (ra !== rb) return ra - rb;
        return (b.tokens || 0) - (a.tokens || 0);
      });
      var headline = cwPct == null
        ? (cwPrefix + fmtTokens(cw.usedTokens))
        : ((cw.compactedPending ? "约已使用 " : "已使用 ") + cwPct + "%");
      var capacity = cw.maxTokens == null
        ? (cwPrefix + fmtTokens(cw.usedTokens))
        : (cwPrefix + fmtTokens(cw.usedTokens) + " / " + fmtTokens(cw.maxTokens));
      var stepIn = Number(cw.inputTokens || 0) + Number(cw.cacheReadTokens || 0);
      var cachePct = stepIn > 0 ? ((Number(cw.cacheReadTokens || 0) / stepIn) * 100).toFixed(1) : null;
      var footerNote = cw.compactedPending
        ? ("刚完成上下文压缩" + (cw.preCompactPercent != null && cwPct != null ? "（原 " + cw.preCompactPercent + "% → 约 " + cwPct + "%）" : "") + "，下次发消息后自动更新精确值。")
        : (cw.source === "provider-usage"
            ? "总用量来自最近一次模型真实请求，各分类占比按估算折算。"
            : "当前为客户端估算值，对话生成后将自动同步精确值。");

      return h("div", {
        "data-testid": "agy-pt-context-popover",
        role: "dialog",
        "aria-label": "上下文窗口",
        className: "agy-pt-popover agy-overlay surface-glass bg-card text-foreground border border-border text-xs",
        style: { left: popover.left + "px", width: popover.width + "px" }
      },
        h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px", marginBottom: "6px" } },
          h("span", { className: "text-muted-foreground", style: { fontWeight: 500 } }, "上下文窗口"),
          cw.compactedPending
            ? h("span", { style: { fontSize: "11px", padding: "1px 6px", borderRadius: "9999px", background: "rgba(59,130,246,0.16)", color: "#60a5fa" } }, "刚完成压缩（估）")
            : (cw.compactions > 0
                ? h("span", { style: { fontSize: "11px", padding: "1px 6px", borderRadius: "9999px", background: "rgba(128,128,128,0.18)", opacity: 0.85 } }, "已压缩 " + cw.compactions + " 次")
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
        }, "最近请求缓存命中 " + cachePct + "%（缓存 " + fmtTokens(cw.cacheReadTokens) + " · 新输入 " + fmtTokens(cw.inputTokens) + "）"),
        h("div", { className: "text-muted-foreground", style: { fontSize: "11px", lineHeight: 1.45 } }, footerNote)
      );
    };

    // Quota Popover (mirrors agy-powertools ComposerQuotaDetails)
    var renderQuotaPopover = function () {
      var groups = activeGroups();
      var curEmail = (overviewData && overviewData.currentEmail) || "";
      var curPlan = (overviewData && overviewData.currentPlan) || "";
      return h("div", {
        "data-testid": "agy-pt-quota-popover",
        role: "dialog",
        "aria-label": "当前账号额度",
        className: "agy-pt-popover agy-overlay surface-glass bg-card text-foreground border border-border text-xs",
        style: { left: popover.left + "px", width: popover.width + "px" }
      },
        h("div", { style: { display: "flex", alignItems: "center", justifyContent: "space-between", gap: "8px", marginBottom: "4px" } },
          h("span", { style: { fontSize: "13px", fontWeight: 600 } }, "当前账号额度"),
          h("button", {
            type: "button",
            disabled: loadingOverview,
            onClick: function () { fetchOverview(); },
            style: { fontSize: "11px", padding: "2px 7px", borderRadius: "6px", border: "1px solid rgba(128,128,128,0.28)", background: "transparent", color: "inherit", cursor: "pointer", opacity: loadingOverview ? 0.5 : 0.88 }
          }, loadingOverview ? "刷新中…" : "刷新")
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
                    h("span", { className: "text-muted-foreground" }, b.window === "weekly" ? "周限额" : "5 小时限额"),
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
        ) : h("div", { className: "text-muted-foreground", style: { padding: "8px 0 10px" } }, loadingOverview ? "正在获取额度…" : "暂无可用额度数据"),
        h("button", {
          type: "button",
          onClick: function () { setPopover(null); openSheet(); },
          style: { width: "100%", padding: "7px 10px", borderRadius: "8px", border: "none", background: "#3b82f6", color: "#fff", fontSize: "12px", fontWeight: 500, cursor: "pointer" }
        }, "切换账号与界面设置")
      );
    };

    return h("span", { ref: wrapRef, className: "agy-pt-composer-group", "data-agy-no-translate": "1" },
      // 1. Context Window Ring (exact Powertools numbers & Ring SVG)
      showContext && h("button", {
        type: "button",
        "data-testid": "context-usage-indicator",
        "aria-label": "上下文窗口 " + cwLabel,
        "aria-expanded": popover && popover.kind === "context" ? "true" : "false",
        title: "上下文窗口（点击查看详情）",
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

      // 2. 5-Hour Quota Ring (right next to Context Ring, Powertools QuotaRing SVG)
      q5 && h("button", {
        type: "button",
        "data-testid": "agy-pt-quota-trigger",
        "aria-label": q5.groupName + " 5 小时剩余额度 " + q5.percent + "%",
        "aria-expanded": popover && popover.kind === "quota" ? "true" : "false",
        title: q5.groupName + " 5 小时剩余额度（点击查看详情）",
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

      // 3. Account Switcher & UI Settings Trigger (to the right of Context & Quota)
      h("button", {
        type: "button",
        "data-testid": "agy-pt-account-trigger",
        "aria-label": "切换账号与界面设置",
        title: "切换账号与界面设置",
        className: "agy-pt-icon-btn icon-only text-muted-foreground",
        onClick: function () { setPopover(null); openSheet(); }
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

  // 5. Bottom Sheet / Modal for Account Switcher, Multi-Account Quotas & Quick UI Toggles
  var backdropEl = null;
  function esc(s) {
    return String(s || "").replace(/[&<>"']/g, function (ch) {
      return ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[ch];
    });
  }

  function openSheet() {
    sheetOpen = true;
    confirmSwitchId = "";
    renderSheet();
    fetchOverview();
  }
  function closeSheet() {
    sheetOpen = false;
    confirmSwitchId = "";
    if (backdropEl && backdropEl.parentNode) backdropEl.parentNode.removeChild(backdropEl);
    backdropEl = null;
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

    var accts = (overviewData && overviewData.accounts) || [];
    var canSwitch = Boolean(overviewData && overviewData.canSwitch);

    var html = '<div id="agy-pt-sheet">';
    html += '<div class="agy-pt-head">';
    html += '<div class="agy-pt-title">账号与界面设置</div>';
    html += '<div style="display:flex;gap:6px">';
    html += '<button type="button" class="agy-pt-btn" id="agy-pt-refresh"' + (loadingOverview || switchingId ? " disabled" : "") + '>' + (loadingOverview ? "刷新中…" : "刷新全部额度") + '</button>';
    html += '<button type="button" class="agy-pt-btn" id="agy-pt-close">关闭</button>';
    html += '</div></div>';

    if (statusBanner && statusBanner.text) {
      html += '<div class="agy-pt-banner ' + esc(statusBanner.kind) + '">' + esc(statusBanner.text) + '</div>';
    }

    // Quick toggles: 简体中文 + 紧凑排版
    html += '<div class="agy-pt-toggles">';
    html += '<div class="agy-pt-chip ' + (zhEnabled ? "on" : "") + '" id="agy-pt-toggle-zh"><span>简体中文界面</span><span>' + (zhEnabled ? "已开" : "已关") + '</span></div>';
    html += '<div class="agy-pt-chip ' + (compactEnabled ? "on" : "") + '" id="agy-pt-toggle-compact"><span>紧凑排版</span><span>' + (compactEnabled ? "已开" : "已关") + '</span></div>';
    html += '</div>';

    if (!accts.length) {
      html += '<div class="agy-pt-card" style="text-align:center;color:#a1a1aa;font-size:13px">' + (loadingOverview ? "正在读取账号与额度…" : "暂未获取到额度信息，请点右上角刷新") + '</div>';
    } else {
      var sorted = accts.slice().sort(function (a, b) {
        if (a.active !== b.active) return a.active ? -1 : 1;
        return 0;
      });
      for (var i = 0; i < sorted.length; i++) {
        var a = sorted[i];
        var label = a.alias ? (a.alias + " (" + a.email + ")") : a.email;
        html += '<div class="agy-pt-card' + (a.active ? " active" : "") + '">';
        html += '<div class="agy-pt-acct-top">';
        html += '<div style="min-width:0"><div class="agy-pt-email">' + esc(label) + '</div>';
        if (a.tierName || a.name) {
          html += '<div class="agy-pt-sub">' + esc([a.tierName, a.name].filter(Boolean).join(" · ")) + '</div>';
        }
        html += '</div>';
        if (a.active) {
          html += '<span class="agy-pt-tag">当前使用</span>';
        } else if (canSwitch && a.id !== "current" && !a.disabled && a.hasCredential && !a.quarantined) {
          if (confirmSwitchId === a.id) {
            html += '<div style="display:flex;gap:6px;flex-shrink:0">'
              + '<button type="button" class="agy-pt-btn primary" data-confirm-switch="' + esc(a.id) + '" data-email="' + esc(a.email) + '"' + (switchingId ? " disabled" : "") + '>确认切换</button>'
              + '<button type="button" class="agy-pt-btn" data-cancel-switch="1">取消</button>'
              + '</div>';
          } else {
            html += '<button type="button" class="agy-pt-btn primary" style="flex-shrink:0" data-ask-switch="' + esc(a.id) + '"' + (switchingId ? " disabled" : "") + '>切换账号</button>';
          }
        } else if (!a.hasCredential || a.quarantined) {
          html += '<span style="font-size:11px;color:#f59e0b;flex-shrink:0">需在桌面重登</span>';
        }
        html += '</div>';

        if (confirmSwitchId === a.id) {
          html += '<div style="font-size:12px;color:#fbbf24;margin-bottom:8px;line-height:1.5">切换账号会重启 Mac 上的 Antigravity 桌面端（约 5～10 秒自动重连），请确认当前没有正在执行的长任务。</div>';
        }

        var groups = a.groups || [];
        if (!groups.length) {
          html += '<div style="font-size:12px;color:#a1a1aa">暂无额度缓存，点右上角「刷新全部额度」获取</div>';
        } else {
          for (var gIdx = 0; gIdx < groups.length; gIdx++) {
            var g = groups[gIdx];
            html += '<div class="agy-pt-group"><div class="agy-pt-gname"><span>' + esc(shortGroupName(g.displayName)) + '</span></div>';
            var bs = (g.buckets || []).slice().sort(function (x, y) {
              return (x.window === "5h" ? 0 : 1) - (y.window === "5h" ? 0 : 1);
            });
            for (var bIdx = 0; bIdx < bs.length; bIdx++) {
              var b = bs[bIdx];
              var pct = b.remainingFraction != null ? Math.round(Math.max(0, Math.min(1, b.remainingFraction)) * 100) : 0;
              var col = pctColor(b.remainingFraction);
              var winLabel = b.window === "weekly" ? "周限" : "5小时";
              html += '<div class="agy-pt-row">'
                + '<span class="agy-pt-win">' + winLabel + '</span>'
                + '<div class="agy-pt-bar-bg"><div class="agy-pt-bar-fg" style="width:' + pct + '%;background:' + col + '"></div></div>'
                + '<span class="agy-pt-pct" style="color:' + col + '">' + fmtPct(b.remainingFraction) + '</span>'
                + '</div>';
              var resetTxt = fmtReset(b.resetTimeMs);
              if (resetTxt) {
                html += '<div class="agy-pt-reset">' + esc(resetTxt) + '</div>';
              }
            }
            html += '</div>';
          }
        }
        html += '</div>';
      }
    }
    html += '</div>';
    backdropEl.innerHTML = html;

    var closeBtn = document.getElementById("agy-pt-close");
    if (closeBtn) closeBtn.onclick = closeSheet;
    var refBtn = document.getElementById("agy-pt-refresh");
    if (refBtn) refBtn.onclick = refreshAllQuotas;
    var zhBtn = document.getElementById("agy-pt-toggle-zh");
    if (zhBtn) zhBtn.onclick = function () { applyZh(!zhEnabled); };
    var cmpBtn = document.getElementById("agy-pt-toggle-compact");
    if (cmpBtn) cmpBtn.onclick = function () { applyCompact(!compactEnabled); };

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
  }

  // 6. Settings > Appearance quick card (registered once via shared idempotent registry)
  function PowertoolsSection(props) {
    var React = props.React;
    var h = React.createElement;
    var tickSt = React.useState(0);
    var setTick = tickSt[1];

    React.useEffect(function () {
      var fn = function () { setTick(function (x) { return x + 1; }); };
      listeners.push(fn);
      return function () {
        var idx = listeners.indexOf(fn);
        if (idx >= 0) listeners.splice(idx, 1);
      };
    }, []);

    var btnStyle = function (active) {
      return {
        fontSize: "13px",
        padding: "6px 12px",
        borderRadius: "8px",
        border: "1px solid " + (active ? "#3b82f6" : "rgba(128,128,128,0.3)"),
        background: active ? "rgba(59,130,246,0.16)" : "transparent",
        color: active ? "#60a5fa" : "inherit",
        cursor: "pointer"
      };
    };

    return h("div", {
      style: {
        marginTop: "16px",
        marginBottom: "16px",
        padding: "14px 16px",
        borderRadius: "12px",
        border: "1px solid rgba(128,128,128,0.22)",
        background: "rgba(128,128,128,0.06)"
      }
    },
      h("div", { style: { fontSize: "14px", fontWeight: 600, marginBottom: "4px" } }, "界面增强与账号额度"),
      h("div", { style: { fontSize: "12px", opacity: 0.72, marginBottom: "12px", lineHeight: 1.5 } }, "控制简体中文汉化、紧凑聊天排版，并查看各账号 5 小时/周剩余额度或快捷切号。"),
      h("div", { style: { display: "flex", flexWrap: "wrap", gap: "8px" } },
        h("button", { type: "button", onClick: function () { applyZh(!zhEnabled); }, style: btnStyle(zhEnabled) }, "简体中文：" + (zhEnabled ? "开" : "关")),
        h("button", { type: "button", onClick: function () { applyCompact(!compactEnabled); }, style: btnStyle(compactEnabled) }, "紧凑排版：" + (compactEnabled ? "开" : "关")),
        h("button", {
          type: "button",
          onClick: openSheet,
          style: { fontSize: "13px", padding: "6px 12px", borderRadius: "8px", border: "1px solid #3b82f6", background: "#3b82f6", color: "#fff", fontWeight: 500, cursor: "pointer" }
        }, "查看全部账号与额度")
      )
    );
  }

  function registerAppearanceSection(id, Component) {
    var reg = window.__agyAppearanceRegistry;
    if (!reg) {
      reg = { order: [], items: {}, base: null, master: null };
      reg.master = function AgyAppearanceExtras(props) {
        var React = props.React;
        var children = [];
        for (var i = 0; i < reg.order.length; i++) {
          var key = reg.order[i];
          var Comp = reg.items[key];
          if (Comp) children.push(React.createElement(Comp, { key: "agy-extra-" + key, React: React }));
        }
        if (reg.base) {
          children.push(React.createElement(reg.base, Object.assign({ key: "agy-extra-base" }, props)));
        }
        return React.createElement(React.Fragment, null, children);
      };
      reg.master.__agyAppearanceMaster = true;
      window.__agyAppearanceRegistry = reg;
    }
    if (id && Component) {
      if (reg.order.indexOf(id) === -1) reg.order.push(id);
      reg.items[id] = Component;
    }
    var cur = window.__agyCustomPluginsSection;
    if (cur && cur !== reg.master && !cur.__agyAppearanceMaster) {
      reg.base = cur;
    }
    window.__agyCustomPluginsSection = reg.master;
  }

  function installSectionHook() {
    registerAppearanceSection("powertools", PowertoolsSection);
  }

  installSectionHook();
  var tries = 0;
  var hookTimer = setInterval(function () {
    installSectionHook();
    if (++tries >= 25) clearInterval(hookTimer);
  }, 150);

  // Boot & periodic quota sync
  function boot() {
    fetchOverview();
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
