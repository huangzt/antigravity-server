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
const runtimeUIAdapterScript = `<script id="agy-runtime-ui">
(function () {
  if (window.__agyRuntimeUI) return;
  window.__agyRuntimeUI = 1;

  function isMobileViewport() {
    return window.innerWidth <= 768 || Boolean(window.matchMedia && window.matchMedia("(pointer: coarse)").matches);
  }

  // ── 1. Shared React Fiber Context Helper (agy-powertools pattern) ──
  function fiberOf(el) {
    if (!el || typeof el !== "object") return null;
    try {
      var keys = Object.keys(el);
      for (var i = 0; i < keys.length; i++) {
        if (keys[i].indexOf("__reactFiber$") === 0) return el[keys[i]];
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

  function wrapWithProviders(el, child) {
    var R = window.__agyReact;
    if (!R || typeof R.createElement !== "function") return child;
    var list = providers(el);
    var tree = child;
    for (var i = 0; i < list.length; i++) {
      tree = R.createElement(list[i].type, { value: list[i].value }, tree);
    }
    return tree;
  }

  function findStore(el) {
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
    if (!window.__agyProjectSettings || !window.__agyReact || !window.__agyCreateRoot) return;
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
      var root = window.__agyCreateRoot(body);
      activeProjectRoot = root;
      var el = window.__agyReact.createElement(window.__agyProjectSettings, null);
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

  // ── 5. Scheduler (MutationObserver + History Hooks) ──
  var rafId = 0;
  function scheduleSync() {
    if (rafId) return;
    rafId = requestAnimationFrame(function () {
      rafId = 0;
      try { syncMobileProjectBackButton(); } catch (_) {}
      try { syncMobileSettingsProjects(); } catch (_) {}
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
