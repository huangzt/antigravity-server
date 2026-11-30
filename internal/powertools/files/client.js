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

  function notify() {
    listeners.forEach(function (fn) { try { fn(); } catch (e) {} });
    renderPill();
    if (sheetOpen) renderSheet();
  }

  // 1. Compact Layout CSS (adapted from agy-powertools native-ui.js)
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
    '#agy-pt-pill{position:fixed;top:calc(env(safe-area-inset-top,0px) + 8px);right:88px;z-index:45;display:inline-flex;align-items:center;gap:6px;height:28px;padding:0 10px;border-radius:999px;border:1px solid rgba(255,255,255,0.12);background:rgba(24,24,28,0.82);backdrop-filter:blur(10px);-webkit-backdrop-filter:blur(10px);color:#e4e4e7;font:500 11.5px/1 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;cursor:pointer;user-select:none;-webkit-tap-highlight-color:transparent;touch-action:manipulation;box-shadow:0 1px 4px rgba(0,0,0,0.25);transition:opacity .15s,border-color .15s}',
    '#agy-pt-pill:active{transform:scale(0.97)}',
    '#agy-pt-pill .dot{width:6px;height:6px;border-radius:50%;display:inline-block;flex-shrink:0}',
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

  // 3. Quota & Accounts API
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
      // Poll until the switched email comes online (up to 45s).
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

  // Formatting helpers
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
  function fmtReset(ms) {
    if (!ms || ms <= Date.now()) return "";
    var diffMin = Math.round((ms - Date.now()) / 60000);
    if (diffMin < 1) return "即将重置";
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
    return name;
  }
  function pickBucket(groups, re, win) {
    if (!Array.isArray(groups)) return null;
    for (var i = 0; i < groups.length; i++) {
      if (!re.test(groups[i].displayName || "")) continue;
      var bs = groups[i].buckets || [];
      for (var j = 0; j < bs.length; j++) {
        if (bs[j].window === win) return bs[j];
      }
      if (bs.length) return bs[0];
    }
    return null;
  }

  // 4. Compact Top-Bar Quota Pill
  var pillEl = null;
  function ensurePill() {
    if (pillEl && pillEl.isConnected) return pillEl;
    if (!document.body) return null;
    pillEl = document.createElement("button");
    pillEl.id = "agy-pt-pill";
    pillEl.type = "button";
    pillEl.title = "查看账号与剩余额度";
    pillEl.setAttribute("data-agy-no-translate", "1");
    pillEl.onclick = function () { openSheet(); };
    document.body.appendChild(pillEl);
    return pillEl;
  }

  function renderPill() {
    var el = ensurePill();
    if (!el) return;
    // Hide on login/signin/push helper pages
    if (location.pathname.indexOf("/__agy/") === 0) {
      el.style.display = "none";
      return;
    }
    el.style.display = "inline-flex";
    var groups = (overviewData && overviewData.liveGroups) || [];
    if (!groups.length && overviewData && overviewData.accounts) {
      for (var i = 0; i < overviewData.accounts.length; i++) {
        if (overviewData.accounts[i].active) { groups = overviewData.accounts[i].groups || []; break; }
      }
    }
    var g5 = pickBucket(groups, /gemini/i, "5h");
    var c5 = pickBucket(groups, /claude|gpt/i, "5h");
    if (!g5 && !c5) {
      el.innerHTML = '<span class="dot" style="background:#3b82f6"></span><span>额度</span>';
      return;
    }
    var parts = [];
    if (g5) {
      parts.push('<span class="dot" style="background:' + pctColor(g5.remainingFraction) + '"></span><span>G ' + fmtPct(g5.remainingFraction) + "</span>");
    }
    if (c5) {
      parts.push('<span class="dot" style="background:' + pctColor(c5.remainingFraction) + '"></span><span>C ' + fmtPct(c5.remainingFraction) + "</span>");
    }
    el.innerHTML = parts.join('<span style="opacity:.35">·</span>');
  }

  // 5. Bottom Sheet / Modal for Accounts, Quotas & Quick Toggles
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
    html += '<div class="agy-pt-title">账号与额度</div>';
    html += '<div style="display:flex;gap:6px">';
    html += '<button type="button" class="agy-pt-btn" id="agy-pt-refresh"' + (loadingOverview || switchingId ? " disabled" : "") + '>' + (loadingOverview ? "刷新中…" : "刷新全部额度") + '</button>';
    html += '<button type="button" class="agy-pt-btn" id="agy-pt-close">关闭</button>';
    html += '</div></div>';

    if (statusBanner && statusBanner.text) {
      html += '<div class="agy-pt-banner ' + esc(statusBanner.kind) + '">' + esc(statusBanner.text) + '</div>';
    }

    // Quick toggles: 汉化 + 紧凑排版
    html += '<div class="agy-pt-toggles">';
    html += '<div class="agy-pt-chip ' + (zhEnabled ? "on" : "") + '" id="agy-pt-toggle-zh"><span>简体中文界面</span><span>' + (zhEnabled ? "已开" : "已关") + '</span></div>';
    html += '<div class="agy-pt-chip ' + (compactEnabled ? "on" : "") + '" id="agy-pt-toggle-compact"><span>紧凑排版</span><span>' + (compactEnabled ? "已开" : "已关") + '</span></div>';
    html += '</div>';

    if (!accts.length) {
      html += '<div class="agy-pt-card" style="text-align:center;color:#a1a1aa;font-size:13px">' + (loadingOverview ? "正在读取账号与额度…" : "暂未获取到额度信息，请点右上角刷新") + '</div>';
    } else {
      // Sort active account first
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

  // 6. Settings > Appearance quick card (integrates cleanly alongside Push & Custom Plugins)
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

  function installSectionHook() {
    var orig = window.__agyCustomPluginsSection;
    if (orig && orig.__agyPowertoolsWrapped) return;
    var wrapped = function (props) {
      var React = props.React;
      return React.createElement(
        React.Fragment,
        null,
        React.createElement(PowertoolsSection, { React: React }),
        orig ? React.createElement(orig, props) : null
      );
    };
    wrapped.__agyPowertoolsWrapped = true;
    window.__agyCustomPluginsSection = wrapped;
  }

  installSectionHook();
  var tries = 0;
  var hookTimer = setInterval(function () {
    installSectionHook();
    if (++tries >= 25) clearInterval(hookTimer);
  }, 150);

  // Boot pill & periodic quota sync
  function boot() {
    renderPill();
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
