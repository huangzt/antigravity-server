(function () {
  "use strict";
  if (window.__agyPowertoolsOrchestratorLoaded) return;
  window.__agyPowertoolsOrchestratorLoaded = true;

  var EFFORT_ORDER = ["none", "low", "medium", "high", "xhigh", "max"];
  var EFFORT_SUFFIX_RE = /-(none|low|medium|high|xhigh|max)(?:-effort)?$/i;
  var PAREN_EFFORT_RE = /\s*\((off|none|low|medium|high|xhigh|extra\s+high|max)\)\s*$/i;
  var TRAIL_EFFORT_RE = /\s+(extra\s+high|xhigh|high|medium|low|max|none|off)$/i;
  var DEFAULT_EFFORT_LABELS = {
    none: "Off",
    low: "Low",
    medium: "Medium",
    high: "High",
    xhigh: "Extra High",
    max: "Max"
  };
  var MENU_LABELS = {
    "zh-CN": {
      plannerHeader: "规划模型 (当前会话)",
      executorHeader: "执行模型 (全局)"
    },
    "zh-TW": {
      plannerHeader: "規劃模型 (目前對話)",
      executorHeader: "執行模型 (全域)"
    },
    en: {
      plannerHeader: "Planning Model (This chat)",
      executorHeader: "Execution Model (Global)"
    }
  };

  function normalizeEffortToken(raw) {
    var s = String(raw || "").trim().toLowerCase().replace(/\s+/g, " ");
    if (!s) return "";
    if (s === "extra high" || s === "xhigh") return "xhigh";
    if (s === "off" || s === "none") return "none";
    if (s === "low" || s === "medium" || s === "high" || s === "max") return s;
    return "";
  }

  function stripBrandPrefix(name) {
    return String(name || "").trim().replace(/^(?:gemini|claude)\s+/i, "").trim();
  }

  function stripTrailingEffort(label) {
    return String(label || "").trim().replace(PAREN_EFFORT_RE, "").trim();
  }

  function parseEffortSuffix(modelId, label) {
    var idMatch = String(modelId || "").trim().match(EFFORT_SUFFIX_RE);
    if (idMatch && idMatch[1]) return idMatch[1].toLowerCase();
    var parenMatch = String(label || "").trim().match(PAREN_EFFORT_RE);
    if (parenMatch && parenMatch[1]) return normalizeEffortToken(parenMatch[1]);
    var trailMatch = String(label || "").trim().match(TRAIL_EFFORT_RE);
    if (trailMatch && trailMatch[1]) return normalizeEffortToken(trailMatch[1]);
    return "";
  }

  function formatEffortShort(effort) {
    var norm = normalizeEffortToken(effort);
    if (norm === "xhigh") return "XH";
    if (norm === "high") return "H";
    if (norm === "medium") return "M";
    if (norm === "low") return "L";
    if (norm === "max") return "Max";
    return "";
  }

  function groupExecutorFamilies(executors, groupedModels) {
    var list = Array.isArray(executors) ? executors : [];
    var groups = groupedModels && typeof groupedModels === "object" ? groupedModels : {};
    var byKey = {};
    var orderedKeys = [];

    for (var i = 0; i < list.length; i++) {
      var opt = list[i];
      if (!opt || typeof opt !== "object" || opt.disabled) continue;
      var rawId = typeof opt.modelId === "string" ? opt.modelId.trim() : "";
      var rawLabel = typeof opt.label === "string" ? opt.label.trim() : "";
      var baseKey = rawId
        ? rawId.replace(EFFORT_SUFFIX_RE, "")
        : stripTrailingEffort(rawLabel).toLowerCase().replace(/\s+/g, "-");
      if (!baseKey) continue;

      var entry = byKey[baseKey];
      if (!entry) {
        var meta = groups[baseKey];
        var displayName = (meta && typeof meta.displayName === "string" && meta.displayName.trim())
          ? meta.displayName.trim()
          : (stripTrailingEffort(rawLabel) || baseKey);
        entry = {
          key: baseKey,
          displayName: displayName,
          iconUri: "",
          rawEfforts: [],
          metaLevels: meta && Array.isArray(meta.supportedThinkingLevels) ? meta.supportedThinkingLevels : []
        };
        byKey[baseKey] = entry;
        orderedKeys.push(baseKey);
      }

      if (!entry.iconUri && opt.iconDetails && typeof opt.iconDetails.uri === "string" && opt.iconDetails.uri.trim()) {
        entry.iconUri = opt.iconDetails.uri.trim();
      }

      var suffix = parseEffortSuffix(rawId, rawLabel);
      var metaLevel = null;
      for (var m = 0; m < entry.metaLevels.length; m++) {
        if (normalizeEffortToken(entry.metaLevels[m] && entry.metaLevels[m].thinkingSuffix) === suffix) {
          metaLevel = entry.metaLevels[m];
          break;
        }
      }
      var effDisplay = (metaLevel && typeof metaLevel.thinkingDisplayName === "string" && metaLevel.thinkingDisplayName.trim())
        ? metaLevel.thinkingDisplayName.trim()
        : (DEFAULT_EFFORT_LABELS[suffix] || (suffix ? suffix.charAt(0).toUpperCase() + suffix.slice(1) : "Default"));

      var dup = false;
      for (var e = 0; e < entry.rawEfforts.length; e++) {
        if (entry.rawEfforts[e].option && entry.rawEfforts[e].option.value === opt.value) {
          dup = true;
          break;
        }
      }
      if (!dup) entry.rawEfforts.push({ suffix: suffix, displayName: effDisplay, option: opt });
    }

    return orderedKeys.map(function (key) {
      var entry = byKey[key];
      var metaOrder = {};
      for (var idx = 0; idx < entry.metaLevels.length; idx++) {
        var s = normalizeEffortToken(entry.metaLevels[idx] && entry.metaLevels[idx].thinkingSuffix);
        if (s && !(s in metaOrder)) metaOrder[s] = idx;
      }

      var efforts = entry.rawEfforts.slice().sort(function (a, b) {
        var ma = a.suffix in metaOrder ? metaOrder[a.suffix] : -1;
        var mb = b.suffix in metaOrder ? metaOrder[b.suffix] : -1;
        if (ma >= 0 && mb >= 0) return ma - mb;
        if (ma >= 0) return -1;
        if (mb >= 0) return 1;
        var oa = EFFORT_ORDER.indexOf(a.suffix);
        var ob = EFFORT_ORDER.indexOf(b.suffix);
        if (oa >= 0 && ob >= 0) return oa - ob;
        if (oa >= 0) return -1;
        if (ob >= 0) return 1;
        return 0;
      });

      var defaultEffort = null;
      for (var j = 0; j < efforts.length; j++) {
        if (efforts[j].suffix === "high") { defaultEffort = efforts[j]; break; }
      }
      if (!defaultEffort) {
        for (var k = 0; k < efforts.length; k++) {
          if (efforts[k].suffix === "medium") { defaultEffort = efforts[k]; break; }
        }
      }
      if (!defaultEffort && efforts.length) defaultEffort = efforts[efforts.length - 1];

      return {
        key: entry.key,
        displayName: entry.displayName,
        iconUri: entry.iconUri,
        efforts: efforts,
        defaultEffort: defaultEffort
      };
    });
  }

  function resolveActiveExecutor(executors, prefValue, groupedModels) {
    var list = (Array.isArray(executors) ? executors : []).filter(function (e) {
      return e && typeof e === "object" && !e.disabled;
    });
    if (!list.length) return null;

    var numPref = Number(prefValue);
    if (isFinite(numPref) && numPref !== 0) {
      for (var i = 0; i < list.length; i++) {
        if (list[i].value === numPref) return list[i];
      }
    }

    var families = groupExecutorFamilies(list, groupedModels);
    var first = families[0];
    if (first && first.efforts.length) {
      for (var j = 0; j < first.efforts.length; j++) {
        if (first.efforts[j].suffix === "high") return first.efforts[j].option;
      }
      var sorted = first.efforts.slice().sort(function (a, b) {
        return EFFORT_ORDER.indexOf(b.suffix) - EFFORT_ORDER.indexOf(a.suffix);
      });
      if (sorted[0] && sorted[0].option) return sorted[0].option;
    }
    return list[0];
  }

  function formatModelShortName(optionOrLabel, groupedModels) {
    var groups = groupedModels && typeof groupedModels === "object" ? groupedModels : {};
    var baseName = "";
    var effortShort = "";

    if (optionOrLabel && typeof optionOrLabel === "object") {
      var rawId = typeof optionOrLabel.modelId === "string" ? optionOrLabel.modelId.trim() : "";
      var rawLabel = typeof optionOrLabel.label === "string" ? optionOrLabel.label.trim() : "";
      var baseKey = rawId ? rawId.replace(EFFORT_SUFFIX_RE, "") : "";
      var meta = baseKey ? groups[baseKey] : null;
      effortShort = formatEffortShort(parseEffortSuffix(rawId, rawLabel));
      baseName = (meta && typeof meta.displayName === "string" && meta.displayName.trim())
        ? meta.displayName.trim()
        : stripTrailingEffort(rawLabel);
    } else {
      var text = String(optionOrLabel || "").trim().replace(/^orchestrator\s+/i, "").trim();
      if (!text) return "";
      if (/^default\b/i.test(text)) return "Default";
      var pm = text.match(PAREN_EFFORT_RE);
      if (pm && pm[1]) {
        effortShort = formatEffortShort(pm[1]);
        baseName = text.replace(PAREN_EFFORT_RE, "").trim();
      } else {
        var tm = text.match(TRAIL_EFFORT_RE);
        if (tm && tm[1]) {
          effortShort = formatEffortShort(tm[1]);
          baseName = text.replace(TRAIL_EFFORT_RE, "").trim();
        } else {
          baseName = text;
        }
      }
    }

    var shortBase = stripBrandPrefix(baseName);
    if (!shortBase) return "";
    return effortShort ? shortBase + " " + effortShort : shortBase;
  }

  function buildOrchestratorTriggerParts(plannerLabel, plannerOption, executorOption, groupedModels) {
    var cleaned = String(plannerLabel || "").trim().replace(/^orchestrator\s+/i, "").trim();
    var pShort = cleaned
      ? formatModelShortName(cleaned, groupedModels)
      : (plannerOption ? formatModelShortName(plannerOption, groupedModels) : "");
    var eShort = executorOption ? formatModelShortName(executorOption, groupedModels) : "";
    var prefix = pShort || eShort;
    var summary = pShort && eShort ? "/ " + eShort : "";
    var fullP = cleaned || (plannerOption && plannerOption.label) || "";
    var fullE = (executorOption && executorOption.label) || "";
    var tooltip = fullP && fullE
      ? "Orchestrator: " + fullP + " / " + fullE
      : "Orchestrator: " + (fullP || fullE);
    return { prefix: prefix, summary: summary, tooltip: tooltip };
  }

  function createSvg(size, paths) {
    var svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("width", String(size));
    svg.setAttribute("height", String(size));
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "2");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    svg.setAttribute("aria-hidden", "true");
    svg.style.display = "block";
    svg.style.flexShrink = "0";
    for (var i = 0; i < paths.length; i++) {
      var p = document.createElementNS("http://www.w3.org/2000/svg", "path");
      p.setAttribute("d", paths[i]);
      svg.appendChild(p);
    }
    return svg;
  }

  function markExt(el) {
    el.setAttribute("data-agy-powertools-root", "orchestrator-executor");
    el.setAttribute("data-agy-ext-root", "orchestrator-executor");
    return el;
  }

  function fiberOf(el) {
    if (!el || typeof el !== "object") return null;
    try {
      if (window.__agyFiber && typeof window.__agyFiber.fiber === "function") {
        var f = window.__agyFiber.fiber(el);
        if (f) return f;
      }
    } catch (e) {}
    var keys = Object.keys(el);
    for (var i = 0; i < keys.length; i++) {
      if (keys[i].indexOf("__reactFiber$") === 0 || keys[i].indexOf("__reactInternalInstance$") === 0) {
        return el[keys[i]];
      }
    }
    return null;
  }

  function resolveLanguage(menuEl) {
    try {
      var ptLang = window.__agyPowertools && window.__agyPowertools.lang;
      if (ptLang === "zh-TW") return "zh-TW";
      if (typeof ptLang === "string" && ptLang.indexOf("zh") === 0) return "zh-CN";
      if (typeof ptLang === "string" && ptLang.indexOf("en") === 0) return "en";
    } catch (e) {}
    try {
      var htmlLang = String((document.documentElement && document.documentElement.lang) || "").trim();
      if (htmlLang === "zh-TW" || htmlLang === "zh-Hant") return "zh-TW";
      if (htmlLang.indexOf("zh") === 0) return "zh-CN";
    } catch (e) {}
    var sample = String((menuEl && menuEl.textContent) || (document.body && document.body.textContent && document.body.textContent.slice(0, 600)) || "");
    if (/[\u4e00-\u9fff]/.test(sample)) return "zh-CN";
    return "en";
  }

  function boot() {
    if (!document.body) return;

    var syncTimer = null;
    var submenuCloseTimer = null;
    var floatingSubmenu = null;
    var activeMenuContainer = null;
    var mobileExpandedKey = "";
    var unsubSettings = null;
    var unsubRedux = null;
    var boundSettingsCtx = null;
    var boundReduxStore = null;

    function ensureStyle() {
      if (!document.head || document.getElementById("agy-fork-orch-style")) return;
      var style = document.createElement("style");
      style.id = "agy-fork-orch-style";
      markExt(style);
      style.textContent = [
        '[data-agy-fork-orch-hidden="true"]{display:none!important}',
        ".agy-orch-section-header{font-size:11px;font-weight:500;line-height:16px;padding:6px 8px 3px;color:var(--muted-foreground);user-select:none;pointer-events:none;letter-spacing:0.01em}",
        ".agy-orch-divider{height:1px;margin:4px 0;background:var(--border);border:0;flex-shrink:0}",
        ".agy-orch-exec-section{display:flex;flex-direction:column;width:100%}",
        ".agy-orch-exec-row{display:flex;align-items:center;gap:6px;width:100%;min-height:28px;padding:5px 8px;border:0;border-radius:6px;background:transparent;color:var(--foreground);font:inherit;font-size:13px;line-height:18px;text-align:left;cursor:pointer;outline:none;user-select:none;box-sizing:border-box;transition:background-color 100ms ease,color 100ms ease}",
        '.agy-orch-exec-row[data-mobile="true"]{min-height:44px;padding:8px 10px;border-radius:8px;font-size:14px}',
        '.agy-orch-exec-row:hover,.agy-orch-exec-row:focus-visible,.agy-orch-exec-row[data-highlighted="true"]{background:var(--secondary);color:var(--foreground)}',
        ".agy-orch-exec-icon{width:14px;height:14px;object-fit:contain;flex-shrink:0;display:block}",
        ".agy-orch-exec-icon-slot{width:14px;height:14px;flex-shrink:0;display:inline-block}",
        ".agy-orch-exec-name{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;text-align:left}",
        ".agy-orch-exec-effort{flex-shrink:0;opacity:0.7;font-size:12px;white-space:nowrap}",
        ".agy-orch-exec-right{margin-left:auto;display:inline-flex;align-items:center;gap:4px;flex-shrink:0;color:var(--muted-foreground)}",
        ".agy-orch-exec-check{color:var(--foreground);display:inline-flex;align-items:center}",
        ".agy-orch-exec-chevron{opacity:0.55;display:inline-flex;align-items:center}",
        ".agy-orch-submenu{position:fixed;min-width:152px;max-width:240px;padding:4px;border-radius:10px;background:var(--popover,var(--card,#1f2023));color:var(--popover-foreground,var(--foreground));border:1px solid var(--border);box-shadow:0 10px 28px rgba(0,0,0,.22),0 2px 6px rgba(0,0,0,.12);display:flex;flex-direction:column;gap:1px;box-sizing:border-box}",
        '.agy-orch-submenu[data-side="right"]::before{content:"";position:absolute;top:0;bottom:0;left:-8px;width:8px}',
        '.agy-orch-submenu[data-side="left"]::before{content:"";position:absolute;top:0;bottom:0;right:-8px;width:8px}',
        ".agy-orch-effort-opt{display:flex;align-items:center;justify-content:space-between;gap:12px;width:100%;min-height:28px;padding:5px 8px;border:0;border-radius:6px;background:transparent;color:var(--foreground);font:inherit;font-size:13px;line-height:18px;text-align:left;cursor:pointer;outline:none;user-select:none;box-sizing:border-box}",
        ".agy-orch-effort-opt:hover,.agy-orch-effort-opt:focus-visible{background:var(--secondary);color:var(--foreground)}",
        ".agy-orch-mobile-efforts{display:flex;flex-direction:column;gap:2px;margin:2px 0 6px 20px;padding:4px 0 4px 8px;border-left:2px solid var(--border)}",
        ".agy-orch-mobile-effort-btn{display:flex;align-items:center;justify-content:space-between;gap:8px;width:100%;min-height:40px;padding:6px 10px;border:0;border-radius:8px;background:transparent;color:var(--foreground);font:inherit;font-size:13px;text-align:left;cursor:pointer;outline:none;box-sizing:border-box}",
        '.agy-orch-mobile-effort-btn:hover,.agy-orch-mobile-effort-btn:active,.agy-orch-mobile-effort-btn[aria-checked="true"]{background:var(--secondary)}',
        ".agy-orch-trigger-label{min-width:0;overflow-x:clip;text-overflow:ellipsis;white-space:nowrap}"
      ].join("\n");
      document.head.appendChild(style);
    }

    function findContexts(startEl) {
      var settingsCtx = null;
      var reduxStore = null;
      var modelCtx = null;

      var domCursor = startEl;
      var startFiber = null;
      var domSteps = 0;
      while (domCursor && domSteps < 12) {
        startFiber = fiberOf(domCursor);
        if (startFiber) break;
        domCursor = domCursor.parentElement;
        domSteps++;
      }

      var cur = startFiber;
      var steps = 0;
      while (cur && steps < 400) {
        var v = cur.memoizedProps && cur.memoizedProps.value;
        if (v && typeof v === "object") {
          if (!settingsCtx && typeof v.getState === "function") {
            var st = v.getState();
            if (st && typeof st.setPrefValue === "function") settingsCtx = v;
          }
          if (!reduxStore) {
            if (v.store && typeof v.store.getState === "function" && v.store.getState() && v.store.getState().userStatus) {
              reduxStore = v.store;
            } else if (typeof v.getState === "function" && v.getState() && v.getState().userStatus) {
              reduxStore = v;
            }
          }
          if (!modelCtx && Array.isArray(v.orchestratorExecutors)) {
            modelCtx = v;
          }
        }
        if (settingsCtx && reduxStore && modelCtx) break;
        cur = cur.return;
        steps++;
      }

      if (settingsCtx && settingsCtx !== boundSettingsCtx && typeof settingsCtx.onDidChange === "function") {
        try { if (unsubSettings) unsubSettings(); } catch (e) {}
        boundSettingsCtx = settingsCtx;
        var sub = settingsCtx.onDidChange(scheduleSync);
        unsubSettings = typeof sub === "function" ? sub : (sub && typeof sub.dispose === "function" ? function () { sub.dispose(); } : null);
      }

      if (reduxStore && reduxStore !== boundReduxStore && typeof reduxStore.subscribe === "function") {
        try { if (unsubRedux) unsubRedux(); } catch (e) {}
        boundReduxStore = reduxStore;
        var unsub = reduxStore.subscribe(scheduleSync);
        unsubRedux = typeof unsub === "function" ? unsub : null;
      }

      return { settingsCtx: settingsCtx, reduxStore: reduxStore, modelCtx: modelCtx };
    }

    function clearCloseTimer() {
      if (submenuCloseTimer) {
        clearTimeout(submenuCloseTimer);
        submenuCloseTimer = null;
      }
    }

    function clearRowHighlights(container) {
      if (!container) return;
      var rows = container.querySelectorAll('.agy-orch-exec-row[data-highlighted="true"]');
      for (var i = 0; i < rows.length; i++) rows[i].removeAttribute("data-highlighted");
    }

    function closeFloatingSubmenu() {
      clearCloseTimer();
      if (floatingSubmenu) {
        floatingSubmenu.remove();
        floatingSubmenu = null;
      }
      if (activeMenuContainer) clearRowHighlights(activeMenuContainer);
    }

    function scheduleCloseFloatingSubmenu() {
      clearCloseTimer();
      submenuCloseTimer = setTimeout(function () {
        submenuCloseTimer = null;
        closeFloatingSubmenu();
      }, 160);
    }

    function resolvePopupZIndex(el) {
      var maxZ = 50;
      var cur = el;
      var steps = 0;
      while (cur && cur !== document.body && steps < 10) {
        try {
          var z = parseInt((window.getComputedStyle(cur) && window.getComputedStyle(cur).zIndex) || "", 10);
          if (isFinite(z) && z > maxZ) maxZ = z;
        } catch (e) {}
        cur = cur.parentElement;
        steps++;
      }
      return Math.max(10000, maxZ + 10);
    }

    function closeMenu(modelCtx) {
      closeFloatingSubmenu();
      mobileExpandedKey = "";
      if (modelCtx && typeof modelCtx.setIsOpen === "function") {
        modelCtx.setIsOpen(false);
        return;
      }
      var target = document.activeElement || document.body;
      if (target && typeof target.dispatchEvent === "function" && typeof KeyboardEvent === "function") {
        target.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
      }
    }

    function selectExecutorOption(option, ctxs) {
      if (!option || option.value === undefined) return false;
      var prefs = ctxs.settingsCtx && typeof ctxs.settingsCtx.getState === "function" ? ctxs.settingsCtx.getState() : null;
      if (!prefs || typeof prefs.setPrefValue !== "function") return false;

      var plannerPref = typeof prefs.getPrefValue === "function" ? prefs.getPrefValue("orchestratorModel") : 0;
      var defaultPlannerVal = ctxs.modelCtx && ctxs.modelCtx.orchestratorDefaultPlanner && ctxs.modelCtx.orchestratorDefaultPlanner.value;
      if ((!plannerPref || plannerPref === 0) && typeof prefs.setPrefValues === "function" && defaultPlannerVal) {
        prefs.setPrefValues({
          orchestratorModel: defaultPlannerVal,
          orchestratorExecutorModel: option.value
        });
      } else {
        prefs.setPrefValue("orchestratorExecutorModel", option.value);
      }

      var curSel = ctxs.modelCtx && ctxs.modelCtx.selectedModel;
      var isOnOrch = /orchestrator/i.test(String((curSel && (curSel.modelId || curSel.label)) || ""));
      if (!isOnOrch && ctxs.modelCtx && Array.isArray(ctxs.modelCtx.modelOptions) && typeof ctxs.modelCtx.setSelectedModel === "function") {
        for (var i = 0; i < ctxs.modelCtx.modelOptions.length; i++) {
          var m = ctxs.modelCtx.modelOptions[i];
          if (m && !m.disabled && /orchestrator/i.test(String(m.modelId || m.label || ""))) {
            ctxs.modelCtx.setSelectedModel(m);
            break;
          }
        }
      }

      closeMenu(ctxs.modelCtx);
      syncTriggerLabels();
      return true;
    }

    function resolveSubmenuMountHost(menuContainer) {
      var parent = menuContainer && menuContainer.parentElement;
      if (parent && parent !== document.body && (
        (parent.getAttribute && parent.getAttribute("role") === "presentation")
        || (parent.hasAttribute && parent.hasAttribute("data-nested"))
        || (parent.hasAttribute && parent.hasAttribute("data-side"))
      )) {
        return parent;
      }
      return document.body;
    }

    function openFloatingSubmenu(menuContainer, rowEl, family, activeOption, ctxs) {
      clearCloseTimer();
      clearRowHighlights(menuContainer);
      rowEl.setAttribute("data-highlighted", "true");
      activeMenuContainer = menuContainer;

      var mountHost = resolveSubmenuMountHost(menuContainer);
      if (!floatingSubmenu) {
        floatingSubmenu = document.createElement("div");
        floatingSubmenu.className = "agy-orch-submenu";
        floatingSubmenu.setAttribute("role", "menu");
        floatingSubmenu.setAttribute("data-testid", "agy-orch-executor-submenu");
        markExt(floatingSubmenu);
        floatingSubmenu.addEventListener("pointerenter", clearCloseTimer);
        floatingSubmenu.addEventListener("mouseenter", clearCloseTimer);
        floatingSubmenu.addEventListener("pointerleave", scheduleCloseFloatingSubmenu);
        floatingSubmenu.addEventListener("mouseleave", scheduleCloseFloatingSubmenu);
      }
      if (floatingSubmenu.parentNode !== mountHost) {
        mountHost.appendChild(floatingSubmenu);
      }

      if (mountHost !== document.body) {
        floatingSubmenu.style.position = "absolute";
        floatingSubmenu.style.zIndex = "20";
      } else {
        floatingSubmenu.style.position = "fixed";
        floatingSubmenu.style.zIndex = String(resolvePopupZIndex(menuContainer));
      }
      floatingSubmenu.textContent = "";

      for (var i = 0; i < family.efforts.length; i++) {
        (function (eff) {
          var isSelected = Boolean(activeOption && activeOption.value === eff.option.value);
          var optBtn = document.createElement("button");
          optBtn.type = "button";
          optBtn.className = "agy-orch-effort-opt";
          optBtn.setAttribute("role", "menuitemradio");
          optBtn.setAttribute("aria-checked", isSelected ? "true" : "false");
          optBtn.setAttribute("data-testid", "agy-orch-executor-effort");
          optBtn.setAttribute("data-effort", eff.suffix);

          var labelSpan = document.createElement("span");
          labelSpan.textContent = eff.displayName;
          optBtn.appendChild(labelSpan);

          if (isSelected) {
            var ck = document.createElement("span");
            ck.className = "agy-orch-exec-check";
            ck.appendChild(createSvg(14, ["M20 6 9 17l-5-5"]));
            optBtn.appendChild(ck);
          }

          optBtn.addEventListener("mousedown", function (ev) { ev.preventDefault(); });
          optBtn.addEventListener("click", function (ev) {
            ev.preventDefault();
            ev.stopPropagation();
            selectExecutorOption(eff.option, ctxs);
          });
          floatingSubmenu.appendChild(optBtn);
        })(family.efforts[i]);
      }

      var menuRect = menuContainer.getBoundingClientRect ? menuContainer.getBoundingClientRect() : { left: 0, right: 200, top: 0, bottom: 200 };
      var rowRect = rowEl.getBoundingClientRect ? rowEl.getBoundingClientRect() : { top: menuRect.top };
      var vw = window.innerWidth || 1280;
      var vh = window.innerHeight || 800;
      var subRect = floatingSubmenu.getBoundingClientRect ? floatingSubmenu.getBoundingClientRect() : { width: 160, height: family.efforts.length * 30 + 10 };
      var subW = subRect.width || 160;
      var subH = subRect.height || (family.efforts.length * 30 + 10);

      var targetLeft = menuRect.right + 2;
      var side = "right";
      if (targetLeft + subW > vw - 8 && menuRect.left - 2 - subW >= 8) {
        targetLeft = menuRect.left - 2 - subW;
        side = "left";
      }
      targetLeft = Math.max(8, Math.min(targetLeft, vw - subW - 8));
      var targetTop = Math.max(8, Math.min(rowRect.top - 4, vh - subH - 8));
      floatingSubmenu.setAttribute("data-side", side);

      if (mountHost !== document.body) {
        var hostRect = mountHost.getBoundingClientRect ? mountHost.getBoundingClientRect() : { left: 0, top: 0 };
        floatingSubmenu.style.left = Math.round(targetLeft - hostRect.left) + "px";
        floatingSubmenu.style.top = Math.round(targetTop - hostRect.top) + "px";
      } else {
        floatingSubmenu.style.left = Math.round(targetLeft) + "px";
        floatingSubmenu.style.top = Math.round(targetTop) + "px";
      }
    }

    function findMenuContainer(row) {
      var roleMenu = row.closest ? row.closest('[role="menu"]') : null;
      if (roleMenu) return roleMenu;
      var cur = row.parentElement;
      while (cur && cur !== document.body) {
        var rows = cur.querySelectorAll ? cur.querySelectorAll('[data-testid="orchestrator-picker-row"]') : [];
        if (rows.length > 1) return cur;
        if ((cur.classList && cur.classList.contains("agy-overlay-panel")) || (cur.getAttribute && cur.getAttribute("role") === "dialog")) return cur;
        cur = cur.parentElement;
      }
      return row.parentElement || null;
    }

    function findDirectChildContaining(container, node) {
      var cur = node;
      while (cur && cur.parentElement && cur.parentElement !== container) cur = cur.parentElement;
      return cur && cur.parentElement === container ? cur : node;
    }

    function enhanceOrchestratorMenu(menuContainer, firstRow) {
      if (!menuContainer || !firstRow) return;
      if (menuContainer.closest && menuContainer.closest('[data-agy-powertools-root="orchestrator-executor"]')) return;

      var ctxs = findContexts(firstRow);
      var modelCtx = ctxs.modelCtx;
      // Guard: Settings Bvd dropdowns render orchestrator-picker-row without ModelSelectorProvider
      if (!modelCtx || !Array.isArray(modelCtx.orchestratorExecutors) || !modelCtx.orchestratorExecutors.length) {
        return;
      }

      ensureStyle();

      var isRoleMenu = menuContainer.matches && menuContainer.matches('[role="menu"]');
      var isMobile = (
        (firstRow.tagName === "BUTTON" && firstRow.classList && firstRow.classList.contains("agy-overlay-item") && !isRoleMenu)
        || ((window.innerWidth || 1280) < 640 && !isRoleMenu)
      );

      var lang = resolveLanguage(menuContainer);
      var L = MENU_LABELS[lang] || MENU_LABELS.en;
      var us = ctxs.reduxStore && ctxs.reduxStore.getState && ctxs.reduxStore.getState().userStatus;
      var groupedModels = (us && us.cascadeModelConfigData && us.cascadeModelConfigData.groupedModels) || {};
      var executors = modelCtx.orchestratorExecutors;
      var prefs = ctxs.settingsCtx && ctxs.settingsCtx.getState ? ctxs.settingsCtx.getState() : null;
      var executorPref = prefs && typeof prefs.getPrefValue === "function" ? prefs.getPrefValue("orchestratorExecutorModel") : 0;
      var activeOption = resolveActiveExecutor(executors, executorPref, groupedModels);
      var families = groupExecutorFamilies(executors, groupedModels);
      if (!families.length) return;

      var hasAnyIcon = families.some(function (f) { return Boolean(f.iconUri); });

      var plannerRows = menuContainer.querySelectorAll('[data-testid="orchestrator-picker-row"]');
      for (var p = 0; p < plannerRows.length; p++) {
        if (plannerRows[p].__agyForkOrchBound) continue;
        plannerRows[p].__agyForkOrchBound = true;
        plannerRows[p].addEventListener("pointerenter", closeFloatingSubmenu);
        plannerRows[p].addEventListener("mouseenter", closeFloatingSubmenu);
      }

      var plannerHeader = menuContainer.querySelector('[data-testid="agy-orch-planner-header"]');
      if (!plannerHeader) {
        plannerHeader = document.createElement("div");
        plannerHeader.className = "agy-orch-section-header";
        plannerHeader.setAttribute("data-testid", "agy-orch-planner-header");
        markExt(plannerHeader);
        var anchor = findDirectChildContaining(menuContainer, firstRow);
        if (anchor && anchor.parentNode) anchor.parentNode.insertBefore(plannerHeader, anchor);
      }
      if (plannerHeader.textContent !== L.plannerHeader) plannerHeader.textContent = L.plannerHeader;

      var section = menuContainer.querySelector('[data-testid="agy-orch-executor-section"]');
      var sig = JSON.stringify({
        lang: lang,
        isMobile: isMobile,
        activeVal: activeOption ? activeOption.value : null,
        mobileExpandedKey: mobileExpandedKey,
        families: families.map(function (f) {
          return [f.key, f.displayName, f.iconUri, f.efforts.map(function (e) { return [e.suffix, e.displayName, e.option.value]; })];
        })
      });
      if (section && section.getAttribute("data-agy-orch-sig") === sig) return;

      if (!section) {
        section = document.createElement("div");
        section.className = "agy-orch-exec-section";
        section.setAttribute("data-testid", "agy-orch-executor-section");
        markExt(section);
        menuContainer.appendChild(section);
      }
      section.setAttribute("data-agy-orch-sig", sig);
      section.textContent = "";

      var divider = document.createElement("div");
      divider.className = "agy-orch-divider";
      divider.setAttribute("role", "separator");
      section.appendChild(divider);

      var execHeader = document.createElement("div");
      execHeader.className = "agy-orch-section-header";
      execHeader.setAttribute("data-testid", "agy-orch-executor-header");
      execHeader.textContent = L.executorHeader;
      section.appendChild(execHeader);

      for (var i = 0; i < families.length; i++) {
        (function (family) {
          var activeInFamily = null;
          if (activeOption) {
            for (var j = 0; j < family.efforts.length; j++) {
              if (family.efforts[j].option.value === activeOption.value) {
                activeInFamily = family.efforts[j];
                break;
              }
            }
          }
          var isFamilyActive = Boolean(activeInFamily);
          var displayEffort = activeInFamily || family.defaultEffort;

          var row = document.createElement("button");
          row.type = "button";
          row.className = "agy-orch-exec-row";
          row.setAttribute("data-testid", "agy-orch-executor-row");
          row.setAttribute("data-model-base", family.displayName);
          if (isMobile) {
            row.setAttribute("data-mobile", "true");
            row.setAttribute("aria-expanded", mobileExpandedKey === family.key ? "true" : "false");
          } else {
            row.setAttribute("role", "menuitem");
            row.setAttribute("aria-haspopup", "menu");
          }
          if (isFamilyActive) row.setAttribute("data-selected", "true");

          if (family.iconUri) {
            var img = document.createElement("img");
            img.className = "agy-orch-exec-icon";
            img.src = family.iconUri;
            img.alt = "";
            img.setAttribute("aria-hidden", "true");
            row.appendChild(img);
          } else if (hasAnyIcon) {
            var slot = document.createElement("span");
            slot.className = "agy-orch-exec-icon-slot";
            slot.setAttribute("aria-hidden", "true");
            row.appendChild(slot);
          }

          var nameSpan = document.createElement("span");
          nameSpan.className = "agy-orch-exec-name";
          nameSpan.textContent = family.displayName;
          row.appendChild(nameSpan);

          if (displayEffort && displayEffort.displayName) {
            var effSpan = document.createElement("span");
            effSpan.className = "agy-orch-exec-effort";
            effSpan.textContent = displayEffort.displayName;
            row.appendChild(effSpan);
          }

          var right = document.createElement("span");
          right.className = "agy-orch-exec-right";
          if (isFamilyActive) {
            var ck = document.createElement("span");
            ck.className = "agy-orch-exec-check";
            ck.appendChild(createSvg(isMobile ? 16 : 14, ["M20 6 9 17l-5-5"]));
            right.appendChild(ck);
          }
          var chev = document.createElement("span");
          chev.className = "agy-orch-exec-chevron";
          chev.appendChild(createSvg(isMobile ? 16 : 14, ["m9 18 6-6-6-6"]));
          if (isMobile && mobileExpandedKey === family.key) chev.style.transform = "rotate(90deg)";
          right.appendChild(chev);
          row.appendChild(right);

          if (isMobile) {
            row.addEventListener("click", function (ev) {
              ev.preventDefault();
              ev.stopPropagation();
              mobileExpandedKey = mobileExpandedKey === family.key ? "" : family.key;
              enhanceOrchestratorMenu(menuContainer, firstRow);
            });
            section.appendChild(row);

            if (mobileExpandedKey === family.key) {
              var panel = document.createElement("div");
              panel.className = "agy-orch-mobile-efforts";
              panel.setAttribute("data-testid", "agy-orch-executor-mobile-efforts");
              for (var k = 0; k < family.efforts.length; k++) {
                (function (eff) {
                  var isSel = Boolean(activeOption && activeOption.value === eff.option.value);
                  var btn = document.createElement("button");
                  btn.type = "button";
                  btn.className = "agy-orch-mobile-effort-btn";
                  btn.setAttribute("role", "radio");
                  btn.setAttribute("aria-checked", isSel ? "true" : "false");
                  btn.setAttribute("data-testid", "agy-orch-executor-effort");
                  btn.setAttribute("data-effort", eff.suffix);

                  var txt = document.createElement("span");
                  txt.textContent = eff.displayName;
                  btn.appendChild(txt);
                  if (isSel) {
                    var effCk = document.createElement("span");
                    effCk.className = "agy-orch-exec-check";
                    effCk.appendChild(createSvg(15, ["M20 6 9 17l-5-5"]));
                    btn.appendChild(effCk);
                  }
                  btn.addEventListener("click", function (ev) {
                    ev.preventDefault();
                    ev.stopPropagation();
                    selectExecutorOption(eff.option, ctxs);
                  });
                  panel.appendChild(btn);
                })(family.efforts[k]);
              }
              section.appendChild(panel);
            }
          } else {
            var handleEnter = function () { openFloatingSubmenu(menuContainer, row, family, activeOption, ctxs); };
            row.addEventListener("pointerenter", handleEnter);
            row.addEventListener("mouseenter", handleEnter);
            row.addEventListener("focus", handleEnter);
            row.addEventListener("pointerleave", scheduleCloseFloatingSubmenu);
            row.addEventListener("mouseleave", scheduleCloseFloatingSubmenu);
            row.addEventListener("mousedown", function (ev) { ev.preventDefault(); });
            row.addEventListener("click", function (ev) {
              ev.preventDefault();
              ev.stopPropagation();
              var chosen = (activeInFamily && activeInFamily.option) || (family.defaultEffort && family.defaultEffort.option);
              if (chosen) selectExecutorOption(chosen, ctxs);
            });
            section.appendChild(row);
          }
        })(families[i]);
      }
    }

    function restoreTriggerLabel(btn) {
      var nativeLabel = btn.querySelector ? btn.querySelector('[data-testid="model-selector-trigger-label"]') : null;
      if (nativeLabel) nativeLabel.removeAttribute("data-agy-fork-orch-hidden");
      var sibs = btn.querySelectorAll ? btn.querySelectorAll('[data-testid="agy-orch-trigger-label"]') : [];
      for (var i = 0; i < sibs.length; i++) sibs[i].remove();
    }

    function syncTriggerLabels() {
      var triggers = document.querySelectorAll('[data-testid="model-selector-trigger"]');
      for (var i = 0; i < triggers.length; i++) {
        var btn = triggers[i];
        var nativeLabel = btn.querySelector ? btn.querySelector('[data-testid="model-selector-trigger-label"]') : null;
        if (!nativeLabel) continue;

        var ctxs = findContexts(btn);
        var modelCtx = ctxs.modelCtx;
        var rawAttr = String(btn.getAttribute("data-model-label") || "").trim();
        var rawText = String(nativeLabel.textContent || "").trim();
        var sel = modelCtx && modelCtx.selectedModel;
        var isOrch = /^orchestrator\b/i.test(rawAttr || rawText) || /orchestrator/i.test(String((sel && (sel.modelId || sel.label)) || ""));
        var executors = modelCtx && modelCtx.orchestratorExecutors;

        if (!isOrch || !Array.isArray(executors) || !executors.length) {
          restoreTriggerLabel(btn);
          continue;
        }

        var us = ctxs.reduxStore && ctxs.reduxStore.getState && ctxs.reduxStore.getState().userStatus;
        var groupedModels = (us && us.cascadeModelConfigData && us.cascadeModelConfigData.groupedModels) || {};
        var prefs = ctxs.settingsCtx && ctxs.settingsCtx.getState ? ctxs.settingsCtx.getState() : null;
        var execPref = prefs && typeof prefs.getPrefValue === "function" ? prefs.getPrefValue("orchestratorExecutorModel") : 0;
        var activeExec = resolveActiveExecutor(executors, execPref, groupedModels);
        if (!activeExec) {
          restoreTriggerLabel(btn);
          continue;
        }

        ensureStyle();
        var planPref = prefs && typeof prefs.getPrefValue === "function" ? prefs.getPrefValue("orchestratorModel") : 0;
        var planOpt = null;
        if (modelCtx && Array.isArray(modelCtx.orchestratorPlanners)) {
          for (var j = 0; j < modelCtx.orchestratorPlanners.length; j++) {
            if (modelCtx.orchestratorPlanners[j] && modelCtx.orchestratorPlanners[j].value === planPref) {
              planOpt = modelCtx.orchestratorPlanners[j];
              break;
            }
          }
        }
        if (!planOpt && modelCtx) planOpt = modelCtx.orchestratorDefaultPlanner || null;

        var parts = buildOrchestratorTriggerParts(rawAttr || rawText, planOpt, activeExec, groupedModels);
        nativeLabel.setAttribute("data-agy-fork-orch-hidden", "true");
        var forkLabel = btn.querySelector('[data-testid="agy-orch-trigger-label"]');
        if (!forkLabel) {
          forkLabel = document.createElement("span");
          forkLabel.className = "agy-orch-trigger-label";
          forkLabel.setAttribute("data-testid", "agy-orch-trigger-label");
          markExt(forkLabel);
          nativeLabel.insertAdjacentElement("afterend", forkLabel);
        }
        var sig = parts.prefix + "|" + parts.summary + "|" + parts.tooltip;
        if (forkLabel.getAttribute("data-agy-orch-sig") !== sig) {
          forkLabel.setAttribute("data-agy-orch-sig", sig);
          forkLabel.setAttribute("title", parts.tooltip);
          forkLabel.textContent = "";
          forkLabel.appendChild(document.createTextNode(parts.prefix));
          if (parts.summary) {
            var sumSpan = document.createElement("span");
            sumSpan.className = "opacity-70";
            sumSpan.textContent = " " + parts.summary;
            forkLabel.appendChild(sumSpan);
          }
        }
      }
    }

    function sync() {
      if (activeMenuContainer && !activeMenuContainer.isConnected) {
        closeFloatingSubmenu();
      }
      var seen = [];
      var rows = document.querySelectorAll('[data-testid="orchestrator-picker-row"]');
      for (var i = 0; i < rows.length; i++) {
        var container = findMenuContainer(rows[i]);
        if (!container || seen.indexOf(container) !== -1) continue;
        seen.push(container);
        enhanceOrchestratorMenu(container, rows[i]);
      }
      syncTriggerLabels();
    }

    function scheduleSync() {
      if (syncTimer) return;
      syncTimer = setTimeout(function () {
        syncTimer = null;
        sync();
      }, 20);
    }

    if (typeof MutationObserver === "function") {
      var observer = new MutationObserver(function (records) {
        for (var i = 0; i < records.length; i++) {
          var target = records[i].target;
          if (target && target.closest && target.closest('[data-agy-powertools-root="orchestrator-executor"]')) continue;
          scheduleSync();
          return;
        }
      });
      observer.observe(document.body, { childList: true, subtree: true });
    }

    sync();
  }

  if (document.body) {
    boot();
  } else {
    document.addEventListener("DOMContentLoaded", boot, { once: true });
  }
})();
