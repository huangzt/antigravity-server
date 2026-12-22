package patches

// runtimeUIAdapterScript injects a resilient, zero-regex runtime UI layer modeled on
// agy-powertools: it traverses React Fiber Context providers from stable semantic DOM
// anchors (data-testid / aria-label) instead of patching minified bundle internals.
//
// It provides:
//  1. window.__agyFiber — shared React Fiber Context helper (providers, wrap, store, router,
//     projectService, appConfig, agentState) reused by both runtime fixes and powertools client.js.
//  2. Question modal write-in focus & single-select radio click guard (replaces
//     question-modal-write-in-focus and question-modal-write-in-radio on 2.38+).
//  3. Mobile back-to-home project/section clearing + project-scoped back button on mobile home
//     (replaces mobile-back-clears-section on 2.38+).
//  4. Mobile Settings Projects & Not in Project sections + deep-link navigation mounted via
//     host React/createRoot + Context provider wrapping (replaces mobile-settings-projects on 2.38+).
//  5. Resilient sidebar/history conversation row "..." action adapter (reveals native kebab
//     even when upstream hides .agy-row-actions via .hidden or renames wrapper classes, and
//     falls back to a contextmenu-backed "..." button if a future release stops rendering it).
//  6. Native-feeling touch pinch-to-zoom, single-finger pan, and double-tap zoom for image
//     previews (media-modal-stage lightbox + media-viewport-stage side panel), synced live
//     with React Fiber state and falling back cleanly to CSS transforms if hooks change.
const runtimeUIAdapterScript = `<script id="agy-runtime-ui">
(function () {
  if (window.__agyRuntimeUI) return;
  window.__agyRuntimeUI = 1;

  function isMobileViewport() {
    return window.innerWidth <= 768 || Boolean(window.matchMedia && window.matchMedia("(pointer: coarse)").matches);
  }

  // ── 1. Shared React Fiber Context Helper (agy-powertools pattern) ──
  var cachedFiberKey = "";
  function fiberOf(el) {
    if (!el || typeof el !== "object") return null;
    try {
      if (cachedFiberKey && Object.prototype.hasOwnProperty.call(el, cachedFiberKey)) {
        return el[cachedFiberKey] || null;
      }
      var keys = Object.keys(el);
      for (var i = 0; i < keys.length; i++) {
        if (keys[i].indexOf("__reactFiber$") === 0) {
          cachedFiberKey = keys[i];
          return el[keys[i]] || null;
        }
      }
    } catch (_) {}
    return null;
  }

  function providers(el) {
    var result = [];
    var node = fiberOf(el || pageSource());
    var guard = 0;
    while (node && guard++ < 500) {
      if (node.tag === 10 && node.memoizedProps && node.memoizedProps.value !== undefined) {
        result.push({ type: node.type, value: node.memoizedProps.value });
      }
      node = node.return;
    }
    return result;
  }

  function pageSource() {
    var root = document.getElementById("root");
    return (
      document.querySelector('[data-testid="agent-input-box"]') ||
      document.querySelector('[aria-label="Message input"],[data-agy-original-aria-label="Message input"]') ||
      document.querySelector('[data-testid="mobile-title-bar"]') ||
      document.querySelector('[data-testid="settings-nav-item-General"]') ||
      (root && root.firstElementChild) ||
      (document.body && document.body.firstElementChild) ||
      null
    );
  }

  function hostReact() {
    return window.__agyReact || window.React || null;
  }

  function hostCreateRoot() {
    if (typeof window.__agyCreateRoot === "function") return window.__agyCreateRoot;
    if (window.ReactDOM && typeof window.ReactDOM.createRoot === "function") return window.ReactDOM.createRoot;
    return null;
  }

  function wrapWithProviders(el, child) {
    var R = hostReact();
    if (!R || typeof R.createElement !== "function") return child;
    var list = providers(el);
    var tree = child;
    for (var i = 0; i < list.length; i++) {
      tree = R.createElement(list[i].type, { value: list[i].value }, tree);
    }
    return tree;
  }

  var cachedStoreFiber = null;
  var cachedStoreRef = null;
  function findStore(el) {
    if (!el) {
      var src = pageSource();
      var srcFiber = fiberOf(src);
      if (srcFiber && srcFiber === cachedStoreFiber && cachedStoreRef) return cachedStoreRef;
      var srcList = providers(src);
      for (var si = 0; si < srcList.length; si++) {
        var sv = srcList[si].value;
        var ss = sv && sv.store ? sv.store : sv;
        if (ss && typeof ss.getState === "function" && typeof ss.dispatch === "function") {
          if (srcFiber) {
            cachedStoreFiber = srcFiber;
            cachedStoreRef = ss;
          }
          return ss;
        }
      }
      return null;
    }
    var list = providers(el);
    for (var i = 0; i < list.length; i++) {
      var v = list[i].value;
      var s = v && v.store ? v.store : v;
      if (s && typeof s.getState === "function" && typeof s.dispatch === "function") return s;
    }
    return null;
  }

  function findRouter(el) {
    var list = providers(el);
    for (var i = 0; i < list.length; i++) {
      var v = list[i].value;
      if (v && typeof v.navigate === "function" && typeof v.buildRouteTree === "function") return v;
    }
    return window.__agyRouter || null;
  }

  function findProjectService(el) {
    var list = providers(el);
    for (var i = 0; i < list.length; i++) {
      var v = list[i].value;
      if (v && v.core && v.core.projectManagementService) return v.core.projectManagementService;
      if (v && v.projectManagementFeature && v.projectManagementFeature.projectsStateProvider) return v.projectManagementFeature;
      if (v && v.projectsStateProvider && typeof v.projectsStateProvider.getState === "function") return v;
    }
    return null;
  }

  function findAppConfig(el) {
    var list = providers(el);
    for (var i = 0; i < list.length; i++) {
      var v = list[i].value;
      if (v && typeof v.get === "function" && (v.runtimeEnvironment !== undefined || v.settings !== undefined)) return v;
    }
    return null;
  }

  function readProviderState(cand) {
    if (!cand || typeof cand !== "object") return null;
    try {
      if (typeof cand.getState === "function") return cand.getState();
      if (typeof cand.peek === "function") return cand.peek();
      if (typeof cand.value === "object" && cand.value !== null) return cand.value;
    } catch (_) {}
    return null;
  }

  function findAgentState(el, convId) {
    var list = providers(el);
    for (var i = 0; i < list.length; i++) {
      var v = list[i].value;
      if (!v || typeof v !== "object") continue;
      var cands = [];
      if (v.cascadeContext && v.cascadeContext.state && v.cascadeContext.state.agentStateProvider) {
        cands.push(v.cascadeContext.state.agentStateProvider);
      }
      if (v.agentStateProvider) cands.push(v.agentStateProvider);
      if (convId && typeof v.getAgentStateProvider === "function") {
        try {
          var p1 = v.getAgentStateProvider(convId);
          if (p1) cands.push(p1);
        } catch (_) {}
      }
      if (convId && typeof v.peek === "function" && typeof v.getAgentStates === "function") {
        try {
          var p2 = v.peek(convId);
          if (p2) cands.push(p2);
        } catch (_) {}
      }
      for (var j = 0; j < cands.length; j++) {
        var cand = cands[j];
        var snap = readProviderState(cand) || (cand && typeof cand === "object" && ("status" in cand || "contextWindowUsage" in cand) ? cand : null);
        if (!snap || typeof snap !== "object") continue;
        if (convId && typeof snap.conversationId === "string" && snap.conversationId && snap.conversationId !== convId) continue;
        return { provider: cand, state: snap };
      }
    }
    return null;
  }

  var F = {
    fiber: fiberOf,
    providers: providers,
    pageSource: pageSource,
    react: hostReact,
    createRoot: hostCreateRoot,
    wrap: wrapWithProviders,
    store: findStore,
    router: findRouter,
    projectService: findProjectService,
    appConfig: findAppConfig,
    agentState: findAgentState
  };
  window.__agyFiber = F;

  // ── 2. Question Modal Write-in Focus & Single-Select Radio Guard ──
  document.addEventListener("focusin", function (ev) {
    var target = ev.target;
    var ta = target && target.closest ? target.closest('[data-testid="ask-question-writein"]') : null;
    if (!ta || ta.disabled) return;
    var fb = fiberOf(ta);
    var onClick = fb && fb.memoizedProps && fb.memoizedProps.onClick;
    if (typeof onClick === "function") {
      try { onClick(); } catch (_) {}
    }
  }, true);

  document.addEventListener("click", function (ev) {
    var target = ev.target;
    if (!target || !target.closest) return;
    if (target.closest('[data-testid="ask-question-writein"]')) return;
    var radio = null;
    if (target.matches && target.matches('input[type="radio"][value="__write_in__"]')) {
      radio = target;
    } else {
      var label = target.closest("label");
      if (label) {
        if (label.control && label.control.type === "radio" && label.control.value === "__write_in__") {
          radio = label.control;
        } else {
          radio = label.querySelector('input[type="radio"][value="__write_in__"]');
        }
      }
    }
    if (!radio || !radio.checked || radio.disabled) return;
    ev.preventDefault();
    ev.stopPropagation();
    var container = radio.closest("label") || radio.parentElement;
    var ta = (container && container.querySelector('[data-testid="ask-question-writein"]')) ||
      (container && container.parentElement && container.parentElement.querySelector('[data-testid="ask-question-writein"]')) ||
      document.querySelector('[data-testid="ask-question-writein"]');
    if (ta && !ta.disabled && typeof ta.focus === "function") {
      try { ta.focus(); } catch (_) {}
    }
  }, true);

  // ── 3. Mobile Back-to-Home Clears Section & Project + Project-Home Back Button ──
  function navigateHomeClean() {
    var r = findRouter();
    if (r && typeof r.navigate === "function") {
      try {
        r.navigate({
          to: "/",
          search: function (prev) {
            var next = Object.assign({}, prev || {});
            delete next.project;
            delete next.section;
            delete next.cascadeId;
            return next;
          }
        });
        return true;
      } catch (_) {}
    }
    if (window.location.pathname !== "/" || /[?&](project|section)=/.test(window.location.search)) {
      window.location.assign("/");
      return true;
    }
    return false;
  }

  document.addEventListener("click", function (ev) {
    var target = ev.target;
    var btn = target && target.closest ? target.closest('[data-testid="mobile-back-to-home"]') : null;
    if (!btn) return;
    if (!isMobileViewport()) return;
    ev.preventDefault();
    ev.stopPropagation();
    navigateHomeClean();
  }, true);

  function syncMobileProjectBackButton() {
    var tb = document.querySelector('[data-testid="mobile-title-bar"]');
    if (!tb) return;
    var sp = new URLSearchParams(window.location.search);
    var onProjectHome = window.location.pathname === "/" && (sp.has("project") || sp.has("section")) && isMobileViewport();
    var injected = tb.querySelector('[data-agy-runtime-back="1"]');
    if (!onProjectHome) {
      if (injected && injected.parentNode) injected.parentNode.removeChild(injected);
      return;
    }
    // If native mobile-back-to-home (e.g. <=2.36 patched titlebar) or custom back button already exists, don't duplicate.
    var existingBack = tb.querySelector('[data-testid="mobile-back-to-home"]:not([data-agy-runtime-back="1"]), [data-testid="titlebar-custom-back-button"]');
    if (existingBack) {
      if (injected && injected.parentNode) injected.parentNode.removeChild(injected);
      return;
    }
    if (injected && injected.isConnected) return;
    var btn = document.createElement("button");
    btn.type = "button";
    btn.setAttribute("data-testid", "mobile-back-to-home");
    btn.setAttribute("data-agy-runtime-back", "1");
    btn.setAttribute("aria-label", "Back to home");
    btn.className = "inline-flex items-center justify-center rounded-md text-foreground hover:bg-muted shrink-0 cursor-pointer border-none bg-transparent";
    btn.style.cssText = "width:36px;height:36px;padding:0;margin-right:2px;flex-shrink:0;";
    btn.innerHTML = '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 12H5"/><path d="M12 19l-7-7 7-7"/></svg>';
    btn.onclick = function (e) {
      e.preventDefault();
      e.stopPropagation();
      navigateHomeClean();
    };
    var leftGroup = tb.firstElementChild;
    if (leftGroup && leftGroup.tagName === "DIV") {
      leftGroup.insertBefore(btn, leftGroup.firstChild);
    } else {
      tb.insertBefore(btn, tb.firstChild);
    }
  }

  // ── 4. Mobile Settings: Projects & Not in Project + Deep Links ──
  var activeProjectRoot = null;
  var activeProjectPanel = null;

  function closeMobileProjectPanel() {
    if (activeProjectRoot) {
      try { activeProjectRoot.unmount(); } catch (_) {}
      activeProjectRoot = null;
    }
    if (activeProjectPanel && activeProjectPanel.parentNode) {
      activeProjectPanel.parentNode.removeChild(activeProjectPanel);
    }
    activeProjectPanel = null;
    window.__agyProjectSettingsHost = false;
    window.__agyProjectSettingsBack = null;
  }

  function openMobileProjectPanel(host, projectId) {
    if (!host || !host.isConnected) return;
    var st = findStore(host);
    if (st) {
      try {
        st.dispatch({ type: "settingsScreen/setContextProjectId", payload: projectId });
        st.dispatch({ type: "settingsScreen/navigateToProjectScreen", payload: { projectId: projectId } });
      } catch (_) {}
    }
    var R = hostReact();
    var createRootFn = hostCreateRoot();
    if (!window.__agyProjectSettings || !R || !createRootFn) return;
    closeMobileProjectPanel();
    window.__agyProjectSettingsHost = true;

    var panel = document.createElement("div");
    panel.setAttribute("data-agy-project-panel", "1");
    panel.className = "absolute inset-0 z-30 flex flex-col bg-background text-foreground overflow-hidden";

    var hdr = document.createElement("div");
    hdr.className = "flex items-center px-2 py-2 border-b border-border shrink-0";
    var backBtn = document.createElement("button");
    backBtn.type = "button";
    backBtn.className = "inline-flex items-center gap-1 px-2 py-1.5 rounded-lg text-sm font-medium text-foreground hover:bg-sidebar-muted border-none bg-transparent cursor-pointer";
    backBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 18l-6-6 6-6"/></svg><span>Back</span>';
    backBtn.onclick = function (e) {
      e.preventDefault();
      e.stopPropagation();
      if (typeof window.__agyProjectSettingsBack === "function") {
        try {
          if (window.__agyProjectSettingsBack()) return;
        } catch (_) {}
      }
      closeMobileProjectPanel();
    };
    hdr.appendChild(backBtn);

    var body = document.createElement("div");
    body.className = "flex-1 min-h-0 overflow-y-auto";
    panel.appendChild(hdr);
    panel.appendChild(body);
    host.appendChild(panel);
    activeProjectPanel = panel;

    try {
      var root = createRootFn(body);
      activeProjectRoot = root;
      var el = R.createElement(window.__agyProjectSettings, null);
      root.render(wrapWithProviders(host, el));
    } catch (err) {
      console.error("[agy] failed to mount mobile project settings:", err);
      closeMobileProjectPanel();
    }
  }

  function cloneSectionHeader(templateHdr, text) {
    if (templateHdr) {
      var h = templateHdr.cloneNode(true);
      h.textContent = text;
      return h;
    }
    var d = document.createElement("div");
    d.className = "px-4 pt-4 pb-1 text-xs font-medium text-muted-foreground select-none";
    d.textContent = text;
    return d;
  }

  function cloneNavItem(templateBtn, testId, labelText, onClick) {
    var b = templateBtn.cloneNode(true);
    b.setAttribute("data-testid", testId);
    b.setAttribute("data-agy-mobile-project-item", "1");
    var span = b.querySelector("span");
    if (span) {
      span.textContent = labelText;
    } else {
      b.textContent = labelText;
    }
    b.onclick = function (e) {
      e.preventDefault();
      e.stopPropagation();
      onClick();
    };
    return b;
  }

  function syncMobileSettingsProjects() {
    if (activeProjectPanel && !activeProjectPanel.isConnected) {
      closeMobileProjectPanel();
    }
    var genBtn = document.querySelector('[data-testid="settings-nav-item-General"]');
    if (!genBtn) return;
    // Desktop sidebar wraps buttons inside div.group/nav-item; mobile settings puts buttons directly inside fRb.
    if (genBtn.parentElement && /\bgroup\/nav-item\b/.test(genBtn.parentElement.className || "")) return;
    var host = genBtn.closest("div.relative.h-full.w-full.overflow-hidden");
    if (!host) return;
    var list = genBtn.parentElement;
    if (!list) return;

    // Skip if legacy patched mobile-settings-projects already rendered native Not in Project section.
    var children = list.children;
    for (var i = 0; i < children.length; i++) {
      var ch = children[i];
      if (ch.getAttribute && ch.getAttribute("data-agy-mobile-projects") === "1") continue;
      if ((ch.textContent || "").trim() === "Not in Project") return;
    }

    var pms = findProjectService(host);
    if (!pms || !pms.projectsStateProvider) return;
    var cfg = findAppConfig(host);
    var hideProjects = Boolean(cfg && typeof cfg.get === "function" && cfg.get("settings") && cfg.get("settings").hideProjects);
    var rawProjects = [];
    try {
      rawProjects = pms.projectsStateProvider.getState ? (pms.projectsStateProvider.getState() || []) : [];
    } catch (_) {}
    var projects = [];
    for (var j = 0; j < rawProjects.length; j++) {
      var item = rawProjects[j];
      if (item && item.project && !item.project.isWorkspaceOnly && !item.project.archived) {
        projects.push(item.project);
      }
    }

    var sig = (hideProjects ? "H:" : "S:") + projects.map(function (p) { return (p.id || "") + "=" + (p.name || ""); }).join("|");
    var container = list.querySelector('[data-agy-mobile-projects="1"]');
    if (!container || list.dataset.agyProjectsSig !== sig) {
      list.dataset.agyProjectsSig = sig;
      if (!container) {
        container = document.createElement("div");
        container.setAttribute("data-agy-mobile-projects", "1");
        container.style.display = "contents";
        list.appendChild(container);
      } else {
        container.textContent = "";
      }
      var templateHdr = genBtn.previousElementSibling;
      if (templateHdr && (templateHdr.textContent || "").trim() !== "Settings") {
        templateHdr = null;
      }
      if (!hideProjects && projects.length > 0) {
        container.appendChild(cloneSectionHeader(templateHdr, "Projects"));
        for (var k = 0; k < projects.length; k++) {
          (function (proj) {
            container.appendChild(
              cloneNavItem(genBtn, "settings-nav-item-project-" + proj.id, proj.name || "Project", function () {
                openMobileProjectPanel(host, proj.id);
              })
            );
          })(projects[k]);
        }
      }
      container.appendChild(cloneSectionHeader(templateHdr, "Not in Project"));
      container.appendChild(
        cloneNavItem(genBtn, "settings-nav-item-outside-of-project", "Conversations", function () {
          openMobileProjectPanel(host, "outside-of-project");
        })
      );
    }

    // Handle deep links (?settingsProjectId=...&settingsScreen=...) once per mobile settings mount.
    if (!host.dataset.agyDeepLinkDone) {
      host.dataset.agyDeepLinkDone = "1";
      try {
        var sp = new URLSearchParams(window.location.search);
        var clean = function (v) { return v ? v.replace(/^"|"$/g, "") : ""; };
        var pid = clean(sp.get("settingsProjectId"));
        var scr = clean(sp.get("settingsScreen"));
        if (pid) {
          openMobileProjectPanel(host, pid);
        } else if (scr && scr !== "General") {
          var targetBtn = list.querySelector('[data-testid="settings-nav-item-' + scr.replace(/"/g, '\\"') + '"]');
          if (targetBtn) targetBtn.click();
        }
      } catch (_) {}
    }
  }

  // ── 5. Resilient Conversation Row "..." Action Button Adapter (2.39+ future-proof) ──
  function isTouchOrNarrow() {
    if (isMobileViewport()) return true;
    try {
      if (window.matchMedia && window.matchMedia("(hover: none)").matches) return true;
    } catch (_) {}
    return false;
  }

  function findConversationRows() {
    var rows = document.querySelectorAll('[data-testid^="conversation-row-"], .agy-sidebar-row[data-cascade-id]');
    if (rows.length > 0) return rows;
    return document.querySelectorAll('[role="navigation"] [data-cascade-id], aside [data-cascade-id]');
  }

  function triggerRowContextMenu(row, anchorEl) {
    var rect = anchorEl.getBoundingClientRect ? anchorEl.getBoundingClientRect() : { left: 0, bottom: 0, width: 0 };
    var cx = Math.round((rect.left || 0) + (rect.width || 0) / 2);
    var cy = Math.round((rect.bottom || 0) + 4);
    try {
      var ev = new MouseEvent("contextmenu", {
        bubbles: true,
        cancelable: true,
        view: window,
        button: 2,
        buttons: 2,
        clientX: cx,
        clientY: cy
      });
      row.dispatchEvent(ev);
    } catch (_) {}
  }

  function ensureFallbackKebab(row) {
    var existing = row.querySelector('[data-agy-runtime-kebab="1"]');
    if (existing && existing.isConnected) return;
    var btn = document.createElement("button");
    btn.type = "button";
    btn.setAttribute("data-agy-runtime-kebab", "1");
    btn.setAttribute("aria-label", "More options");
    btn.className = "inline-flex items-center justify-center rounded-md text-muted-foreground hover:bg-foreground/10 hover:text-foreground shrink-0 cursor-pointer border-none bg-transparent";
    btn.style.cssText = "width:28px;height:28px;padding:0;margin-left:2px;margin-right:-4px;position:relative;z-index:10;pointer-events:auto;flex-shrink:0;";
    btn.innerHTML = '<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="12" cy="5" r="2"/><circle cx="12" cy="12" r="2"/><circle cx="12" cy="19" r="2"/></svg>';
    btn.addEventListener("pointerdown", function (e) {
      e.stopPropagation();
    });
    btn.addEventListener("click", function (e) {
      e.preventDefault();
      e.stopPropagation();
      triggerRowContextMenu(row, btn);
    });
    var trailing = row.lastElementChild;
    if (trailing && trailing.tagName === "DIV" && trailing.querySelector && trailing.querySelector(".agy-row-status")) {
      var inner = trailing.firstElementChild;
      if (inner && inner.tagName === "DIV") {
        inner.appendChild(btn);
        return;
      }
    }
    row.appendChild(btn);
  }

  function clearRowActionMarks(row) {
    var marked = row.querySelectorAll('[data-agy-row-actions="1"], [data-agy-row-reveal="1"]');
    for (var i = 0; i < marked.length; i++) {
      marked[i].removeAttribute("data-agy-row-actions");
      marked[i].removeAttribute("data-agy-kebab-only");
      marked[i].removeAttribute("data-agy-row-reveal");
    }
  }

  function syncConversationRowActions() {
    var active = isTouchOrNarrow();
    var rows = findConversationRows();
    for (var i = 0; i < rows.length; i++) {
      var row = rows[i];
      if (!row || row.nodeType !== 1) continue;
      var fallback = row.querySelector('[data-agy-runtime-kebab="1"]');
      var isOffline = Boolean(row.querySelector('[aria-disabled="true"]'));
      var isEditing = Boolean(row.querySelector("input, textarea"));

      if (!active || isOffline || isEditing) {
        if (fallback && fallback.parentNode) fallback.parentNode.removeChild(fallback);
        clearRowActionMarks(row);
        continue;
      }

      var kebab = row.querySelector('[data-testid="conversation-kebab"], button[aria-label="More options"], button[aria-label^="More options"]');
      var archiveActions = !kebab && row.querySelector('[data-testid="conversation-delete-button"], [data-testid="conversation-restore-button"]');
      var nativeTarget = kebab || archiveActions;

      if (nativeTarget) {
        if (fallback && fallback.parentNode) fallback.parentNode.removeChild(fallback);
        var host = (nativeTarget.closest && nativeTarget.closest(".agy-row-actions")) || nativeTarget.parentElement;
        if (host && host !== row && row.contains(host)) {
          if (host.getAttribute("data-agy-row-actions") !== "1") {
            host.setAttribute("data-agy-row-actions", "1");
          }
          if (kebab) {
            if (host.getAttribute("data-agy-kebab-only") !== "1") {
              host.setAttribute("data-agy-kebab-only", "1");
            }
          } else {
            host.removeAttribute("data-agy-kebab-only");
          }
          var cur = host.parentElement;
          for (var depth = 0; depth < 3 && cur && cur !== row; depth++) {
            try {
              var cs = window.getComputedStyle && window.getComputedStyle(cur);
              if (cs && (cs.display === "none" || cs.visibility === "hidden" || cs.opacity === "0")) {
                cur.setAttribute("data-agy-row-reveal", "1");
              }
            } catch (_) {}
            cur = cur.parentElement;
          }
        }
        continue;
      }

      clearRowActionMarks(row);
      ensureFallbackKebab(row);
    }
  }
  window.__agySyncConversationRowActions = syncConversationRowActions;

  // ── 6. Touch Pinch-to-Zoom, Pan & Double-Tap for Image Previews ──
  function findMediaModalHooks(stageEl) {
    var node = fiberOf(stageEl);
    var guard = 0;
    while (node && guard++ < 15) {
      var st = node.memoizedState;
      var hGuard = 0;
      while (st && hGuard++ < 25) {
        var val = st.memoizedState;
        if (
          val &&
          typeof val === "object" &&
          typeof val.zoom === "number" &&
          val.pan &&
          typeof val.pan.x === "number" &&
          typeof val.pan.y === "number" &&
          st.queue &&
          typeof st.queue.dispatch === "function"
        ) {
          var dragDispatch = null;
          var next = st.next;
          if (next && typeof next.memoizedState === "boolean" && next.queue && typeof next.queue.dispatch === "function") {
            dragDispatch = next.queue.dispatch;
          }
          return {
            kind: "modal",
            minZoom: 0.5,
            maxZoom: 4,
            getState: function () {
              var cur = st.memoizedState;
              return {
                zoom: cur && typeof cur.zoom === "number" ? cur.zoom : 1,
                pan: cur && cur.pan ? { x: cur.pan.x || 0, y: cur.pan.y || 0 } : { x: 0, y: 0 }
              };
            },
            setState: function (zoom, pan) {
              st.queue.dispatch({ zoom: zoom, pan: zoom <= 1 ? { x: 0, y: 0 } : pan });
            },
            setDragging: function (v) {
              if (dragDispatch) {
                try { dragDispatch(Boolean(v)); } catch (_) {}
              }
            }
          };
        }
        st = st.next;
      }
      node = node.return;
    }
    return null;
  }

  function findViewportStageHooks(stageEl) {
    var node = fiberOf(stageEl);
    var guard = 0;
    while (node && guard++ < 15) {
      var st = node.memoizedState;
      var zoomHook = null;
      var panHook = null;
      var hGuard = 0;
      while (st && hGuard++ < 30) {
        var val = st.memoizedState;
        if (!zoomHook && typeof val === "number" && val >= 0.1 && val <= 10 && st.queue && typeof st.queue.dispatch === "function") {
          zoomHook = st;
        } else if (
          zoomHook &&
          !panHook &&
          val &&
          typeof val === "object" &&
          typeof val.x === "number" &&
          typeof val.y === "number" &&
          st.queue &&
          typeof st.queue.dispatch === "function"
        ) {
          panHook = st;
          break;
        }
        st = st.next;
      }
      if (zoomHook && panHook) {
        return {
          kind: "viewport",
          minZoom: 0.25,
          maxZoom: 8,
          getState: function () {
            var z = typeof zoomHook.memoizedState === "number" ? zoomHook.memoizedState : 1;
            var p = panHook.memoizedState || { x: 0, y: 0 };
            return { zoom: z, pan: { x: p.x || 0, y: p.y || 0 } };
          },
          setState: function (zoom, pan) {
            zoomHook.queue.dispatch(zoom);
            panHook.queue.dispatch(zoom <= 1 ? { x: 0, y: 0 } : pan);
          },
          setDragging: function () {}
        };
      }
      node = node.return;
    }
    return null;
  }

  function createFallbackMediaAdapter(stageEl) {
    var state = { zoom: 1, pan: { x: 0, y: 0 } };
    var dragging = false;
    function targetEl() {
      return (
        stageEl.querySelector('[data-testid="media-modal-image"]') ||
        stageEl.querySelector('[data-testid="media-transform-layer"]') ||
        stageEl.querySelector("img")
      );
    }
    function paint() {
      var el = targetEl();
      if (!el) return;
      el.style.transition = dragging ? "none" : "transform 150ms ease-out";
      el.style.transformOrigin = "center center";
      el.style.transform = "scale(" + state.zoom + ") translate(" + state.pan.x + "px, " + state.pan.y + "px)";
    }
    return {
      kind: "modal",
      minZoom: 0.5,
      maxZoom: 4,
      getState: function () {
        return { zoom: state.zoom, pan: { x: state.pan.x, y: state.pan.y } };
      },
      setState: function (zoom, pan) {
        state.zoom = zoom;
        state.pan = zoom <= 1 ? { x: 0, y: 0 } : { x: pan.x, y: pan.y };
        paint();
      },
      setDragging: function (v) {
        dragging = Boolean(v);
        paint();
      }
    };
  }

  function attachMediaGestureController(stageEl) {
    if (!stageEl || stageEl.__agyMediaGesturesBound) return;
    stageEl.__agyMediaGesturesBound = true;

    var isViewport = stageEl.getAttribute("data-testid") === "media-viewport-stage";
    var fallback = null;
    function getAdapter() {
      var found = isViewport ? findViewportStageHooks(stageEl) : findMediaModalHooks(stageEl);
      if (found) return found;
      if (!fallback) fallback = createFallbackMediaAdapter(stageEl);
      return fallback;
    }

    function clampNum(v, lo, hi) {
      return Math.min(hi, Math.max(lo, v));
    }

    function clampPan(adapter, zoom, pan) {
      if (zoom <= 1) return { x: 0, y: 0 };
      var rect = stageEl.getBoundingClientRect ? stageEl.getBoundingClientRect() : { width: 390, height: 600 };
      var img = stageEl.querySelector('[data-testid="media-modal-image"], img');
      var baseW = (img && img.offsetWidth) || rect.width || 390;
      var baseH = (img && img.offsetHeight) || rect.height || 600;
      if (adapter.kind === "viewport") {
        var maxVX = Math.max(rect.width * 0.5, (baseW * zoom) / 2);
        var maxVY = Math.max(rect.height * 0.5, (baseH * zoom) / 2);
        return { x: clampNum(pan.x, -maxVX, maxVX), y: clampNum(pan.y, -maxVY, maxVY) };
      }
      var maxX = Math.max(rect.width * 0.35, (baseW * (zoom - 1)) / (2 * zoom) + rect.width * 0.2 / zoom);
      var maxY = Math.max(rect.height * 0.35, (baseH * (zoom - 1)) / (2 * zoom) + rect.height * 0.2 / zoom);
      return { x: clampNum(pan.x, -maxX, maxX), y: clampNum(pan.y, -maxY, maxY) };
    }

    function touchDist(t0, t1) {
      var dx = t1.clientX - t0.clientX;
      var dy = t1.clientY - t0.clientY;
      return Math.sqrt(dx * dx + dy * dy);
    }

    function touchMid(t0, t1) {
      return { x: (t0.clientX + t1.clientX) / 2, y: (t0.clientY + t1.clientY) / 2 };
    }

    function stageCenter() {
      var r = stageEl.getBoundingClientRect ? stageEl.getBoundingClientRect() : { left: 0, top: 0, width: 390, height: 600 };
      return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    }

    function isToolbarTarget(target) {
      return Boolean(target && target.closest && target.closest('button, [role="toolbar"], [data-testid="media-modal-zoom-controls"], [data-testid="media-viewport-toolbar"]'));
    }

    var mode = "idle"; // "idle" | "pinch" | "pan" | "tap"
    var gesture = null;
    var lastTap = null;
    var lastApplied = null;
    var suppressClickUntil = 0;

    function readState(adapter) {
      if (lastApplied && gesture && gesture.moved) {
        return { zoom: lastApplied.zoom, pan: { x: lastApplied.pan.x, y: lastApplied.pan.y } };
      }
      return adapter.getState();
    }

    function applyState(adapter, zoom, pan) {
      var clampedPan = zoom <= 1 ? { x: 0, y: 0 } : clampPan(adapter, zoom, pan);
      lastApplied = { zoom: zoom, pan: clampedPan };
      adapter.setState(zoom, clampedPan);
    }

    function startPinch(touches, adapter) {
      var s = readState(adapter);
      var dist = touchDist(touches[0], touches[1]);
      var mid = touchMid(touches[0], touches[1]);
      mode = "pinch";
      gesture = {
        startDist: Math.max(dist, 10),
        startMid: mid,
        startZoom: s.zoom,
        startPan: { x: s.pan.x, y: s.pan.y },
        moved: false
      };
      adapter.setDragging(true);
    }

    function startSingle(touch, adapter) {
      var s = readState(adapter);
      mode = s.zoom > 1.01 ? "pan" : "tap";
      gesture = {
        startX: touch.clientX,
        startY: touch.clientY,
        startZoom: s.zoom,
        startPan: { x: s.pan.x, y: s.pan.y },
        moved: false
      };
      if (mode === "pan") adapter.setDragging(true);
    }

    // Prevent Jsb's single-pointer pan handler from fighting active multi-touch gestures.
    stageEl.addEventListener("pointerdown", function (ev) {
      if (ev.pointerType === "touch" && (mode === "pinch" || mode === "pan")) {
        ev.stopPropagation();
      }
    }, true);

    stageEl.addEventListener("click", function (ev) {
      if (Date.now() < suppressClickUntil && !isToolbarTarget(ev.target)) {
        ev.preventDefault();
        ev.stopPropagation();
      }
    }, true);

    stageEl.addEventListener("touchstart", function (ev) {
      if (isToolbarTarget(ev.target)) return;
      var touches = ev.touches;
      if (!touches || touches.length === 0) return;
      var adapter = getAdapter();
      if (touches.length >= 2) {
        ev.preventDefault();
        ev.stopPropagation();
        startPinch(touches, adapter);
      } else if (touches.length === 1) {
        lastApplied = null;
        startSingle(touches[0], adapter);
        if (mode === "pan") {
          ev.stopPropagation();
        }
      }
    }, { capture: true, passive: false });

    stageEl.addEventListener("touchmove", function (ev) {
      if (mode === "idle" || !gesture) return;
      var touches = ev.touches;
      if (!touches || touches.length === 0) return;
      var adapter = getAdapter();

      if (touches.length >= 2) {
        ev.preventDefault();
        ev.stopPropagation();
        if (mode !== "pinch") {
          startPinch(touches, adapter);
          return;
        }
        var dist = touchDist(touches[0], touches[1]);
        var mid = touchMid(touches[0], touches[1]);
        var ratio = dist / gesture.startDist;
        var nextZoom = clampNum(gesture.startZoom * ratio, adapter.minZoom, adapter.maxZoom);
        var c = stageCenter();
        var nextPan;
        if (nextZoom <= 1) {
          nextPan = { x: 0, y: 0 };
        } else if (adapter.kind === "viewport") {
          var scaleRatio = nextZoom / gesture.startZoom;
          nextPan = {
            x: (mid.x - c.x) - scaleRatio * (gesture.startMid.x - c.x - gesture.startPan.x),
            y: (mid.y - c.y) - scaleRatio * (gesture.startMid.y - c.y - gesture.startPan.y)
          };
        } else {
          // scale(z) translate(px, py) focal-point preservation
          nextPan = {
            x: (mid.x - c.x) / nextZoom - (gesture.startMid.x - c.x) / gesture.startZoom + gesture.startPan.x,
            y: (mid.y - c.y) / nextZoom - (gesture.startMid.y - c.y) / gesture.startZoom + gesture.startPan.y
          };
        }
        gesture.moved = true;
        applyState(adapter, nextZoom, nextPan);
        return;
      }

      if (touches.length === 1) {
        var t = touches[0];
        var dx = t.clientX - gesture.startX;
        var dy = t.clientY - gesture.startY;
        if (Math.abs(dx) > 6 || Math.abs(dy) > 6) {
          gesture.moved = true;
        }
        if (mode === "pan") {
          ev.preventDefault();
          ev.stopPropagation();
          var z = gesture.startZoom > 1 ? gesture.startZoom : adapter.getState().zoom;
          var p = adapter.kind === "viewport"
            ? { x: gesture.startPan.x + dx, y: gesture.startPan.y + dy }
            : { x: gesture.startPan.x + dx / z, y: gesture.startPan.y + dy / z };
          applyState(adapter, z, p);
        }
      }
    }, { capture: true, passive: false });

    function finishGesture(ev) {
      if (mode === "idle") return;
      var touches = ev.touches;
      var adapter = getAdapter();

      // Seamless 2-finger -> 1-finger transition without jumping
      if (touches && touches.length === 1 && mode === "pinch") {
        suppressClickUntil = Date.now() + 350;
        startSingle(touches[0], adapter);
        return;
      }
      if (touches && touches.length >= 2) {
        startPinch(touches, adapter);
        return;
      }

      var wasMode = mode;
      var wasMoved = Boolean(gesture && gesture.moved);
      var finalState = readState(adapter);
      mode = "idle";
      gesture = null;
      lastApplied = null;
      adapter.setDragging(false);

      if (wasMode === "pinch") {
        suppressClickUntil = Date.now() + 350;
        // Gently snap near-100% pinch back to exact 100% fit
        if (finalState.zoom > 0.94 && finalState.zoom < 1.06) {
          adapter.setState(1, { x: 0, y: 0 });
        }
        lastTap = null;
        return;
      }

      if (wasMode === "pan" && wasMoved) {
        suppressClickUntil = Date.now() + 350;
        lastTap = null;
        return;
      }

      // Double-tap zoom toggle on image / stage (outside toolbar buttons)
      var changed = ev.changedTouches && ev.changedTouches[0];
      if (!wasMoved && changed && !isToolbarTarget(ev.target)) {
        var now = Date.now();
        var tx = changed.clientX;
        var ty = changed.clientY;
        var isOnImage = Boolean(ev.target && ev.target.closest && ev.target.closest('img, [data-testid="media-transform-layer"]'));
        if (
          lastTap &&
          now - lastTap.time < 300 &&
          Math.abs(tx - lastTap.x) <= 32 &&
          Math.abs(ty - lastTap.y) <= 32
        ) {
          lastTap = null;
          suppressClickUntil = now + 350;
          if (ev.cancelable) ev.preventDefault();
          var curState = adapter.getState();
          if (curState.zoom > 1.05 || curState.zoom < 0.95) {
            adapter.setState(1, { x: 0, y: 0 });
          } else {
            var targetZoom = 2.5;
            var c = stageCenter();
            var targetPan = adapter.kind === "viewport"
              ? { x: (tx - c.x) * (1 - targetZoom), y: (ty - c.y) * (1 - targetZoom) }
              : { x: (c.x - tx) * (1 - 1 / targetZoom), y: (c.y - ty) * (1 - 1 / targetZoom) };
            applyState(adapter, targetZoom, targetPan);
            lastApplied = null;
          }
        } else if (isOnImage || adapter.getState().zoom > 1.05) {
          lastTap = { time: now, x: tx, y: ty };
        } else {
          lastTap = null;
        }
      }
    }

    stageEl.addEventListener("touchend", finishGesture, { capture: true, passive: false });
    stageEl.addEventListener("touchcancel", finishGesture, { capture: true, passive: false });
  }

  function syncMediaPreviewGestures() {
    var stages = document.querySelectorAll('[data-testid="media-modal-stage"], [data-testid="media-viewport-stage"]');
    for (var i = 0; i < stages.length; i++) {
      attachMediaGestureController(stages[i]);
    }
  }
  window.__agySyncMediaPreviewGestures = syncMediaPreviewGestures;

  // ── 7. Scheduler (MutationObserver + History Hooks) ──
  var rafId = 0;
  function scheduleSync() {
    if (rafId) return;
    rafId = requestAnimationFrame(function () {
      rafId = 0;
      try { syncMobileProjectBackButton(); } catch (_) {}
      try { syncMobileSettingsProjects(); } catch (_) {}
      try { syncConversationRowActions(); } catch (_) {}
      try { syncMediaPreviewGestures(); } catch (_) {}
    });
  }

  function wrapHistory(name) {
    var orig = history[name];
    if (typeof orig !== "function") return;
    history[name] = function () {
      var r = orig.apply(this, arguments);
      scheduleSync();
      return r;
    };
  }
  wrapHistory("pushState");
  wrapHistory("replaceState");
  window.addEventListener("popstate", scheduleSync);
  window.addEventListener("resize", scheduleSync);
  window.addEventListener("orientationchange", scheduleSync);

  function boot() {
    scheduleSync();
    if (typeof MutationObserver === "function" && document.body) {
      var obs = new MutationObserver(scheduleSync);
      obs.observe(document.body, { childList: true, subtree: true });
    }
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot, { once: true });
  } else {
    boot();
  }
})();
</script>`
