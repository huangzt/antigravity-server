(function () {
  "use strict";
  if (window.__agyWebPushLoaded) return;
  window.__agyWebPushLoaded = true;

  var swPromise = null;
  function getRegistration() {
    if (!("serviceWorker" in navigator)) return Promise.resolve(null);
    if (!swPromise) {
      swPromise = navigator.serviceWorker
        .register("/sw.js", { scope: "/" })
        .then(function () { return navigator.serviceWorker.ready; })
        .catch(function () { return null; });
    }
    return swPromise;
  }

  // Silently register SW in the background and listen for notificationclick
  // navigation messages so tapping a push jumps straight into /c/<cascadeId>.
  if ("serviceWorker" in navigator) {
    getRegistration();
    navigator.serviceWorker.addEventListener("message", function (event) {
      var d = event && event.data;
      if (!d || d.type !== "agy-push-navigate" || typeof d.url !== "string" || d.url.charAt(0) !== "/") {
        return;
      }
      var target = d.url;
      if (window.location.pathname === target) return;
      try {
        if (window.__agyRouter && typeof window.__agyRouter.navigate === "function") {
          var m = target.match(/^\/c\/([^/?#]+)$/);
          var replace = (window.location.pathname || "/").indexOf("/c/") === 0;
          if (m) {
            window.__agyRouter.navigate({ to: "/c/$cascadeId", params: { cascadeId: decodeURIComponent(m[1]) }, replace: replace });
          } else {
            window.__agyRouter.navigate({ to: target, replace: replace });
          }
          return;
        }
      } catch (e) {}
      window.location.assign(target);
    });
  }

  function urlBase64ToUint8Array(base64String) {
    var padding = "=".repeat((4 - (base64String.length % 4)) % 4);
    var base64 = (base64String + padding).replace(/-/g, "+").replace(/_/g, "/");
    var raw = atob(base64);
    var out = new Uint8Array(raw.length);
    for (var i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
    return out;
  }

  function isIOS() {
    var ua = navigator.userAgent || "";
    return /iPhone|iPad|iPod/i.test(ua) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
  }

  function isStandalone() {
    return (
      window.matchMedia && window.matchMedia("(display-mode: standalone)").matches
    ) || window.navigator.standalone === true;
  }

  function api(path, opts) {
    return fetch(path, Object.assign({ credentials: "same-origin", cache: "no-store" }, opts || {})).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || "request_failed");
        return d;
      });
    });
  }

  // Reactive headless push controller consumed by the standalone Enhance Hub.
  // Keeps official Settings > Appearance 100% untouched.
  var state = {
    status: "checking", // checking | insecure | ios-browser | unsupported | denied | off | on
    busy: false,
    endpoint: "",
    count: 0,
    notice: null // null | { kind: "ok"|"err", code: string, fallback?: string }
  };
  var listeners = [];

  function emit() {
    var snap = getState();
    for (var i = 0; i < listeners.length; i++) {
      try { listeners[i](snap); } catch (e) {}
    }
  }

  function patchState(next) {
    Object.assign(state, next);
    emit();
  }

  function getState() {
    return Object.assign({}, state);
  }

  function subscribe(fn) {
    if (typeof fn !== "function") return function () {};
    listeners.push(fn);
    return function () {
      var idx = listeners.indexOf(fn);
      if (idx >= 0) listeners.splice(idx, 1);
    };
  }

  function refresh() {
    if (!window.isSecureContext) {
      patchState({ status: "insecure", busy: false });
      return Promise.resolve(getState());
    }
    if (isIOS() && !isStandalone()) {
      patchState({ status: "ios-browser", busy: false });
      return Promise.resolve(getState());
    }
    if (!("serviceWorker" in navigator) || !("PushManager" in window) || !("Notification" in window)) {
      patchState({ status: "unsupported", busy: false });
      return Promise.resolve(getState());
    }
    if (Notification.permission === "denied") {
      patchState({ status: "denied", busy: false });
      return Promise.resolve(getState());
    }
    return Promise.all([
      getRegistration(),
      api("/__agy/api/push/config").catch(function () { return {}; })
    ]).then(function (res) {
      var reg = res[0];
      var cfg = res[1] || {};
      var count = typeof cfg.subscribedCount === "number" ? cfg.subscribedCount : state.count;
      if (!reg || !reg.pushManager) {
        patchState({ status: "unsupported", count: count });
        return getState();
      }
      return reg.pushManager.getSubscription().then(function (sub) {
        if (sub && sub.endpoint) {
          patchState({ status: "on", endpoint: sub.endpoint, count: count });
        } else {
          patchState({ status: "off", endpoint: "", count: count });
        }
        return getState();
      });
    }).catch(function () {
      patchState({ status: "off" });
      return getState();
    });
  }

  function enable() {
    if (state.busy) return Promise.resolve(getState());
    patchState({ busy: true, notice: null });
    return Notification.requestPermission().then(function (perm) {
      if (perm !== "granted") {
        patchState({
          status: perm === "denied" ? "denied" : "off",
          busy: false,
          notice: { kind: "err", code: perm === "denied" ? "perm_denied" : "perm_not_granted" }
        });
        return getState();
      }
      return Promise.all([getRegistration(), api("/__agy/api/push/config")]).then(function (res) {
        var reg = res[0];
        var cfg = res[1];
        if (!reg || !reg.pushManager || !cfg || !cfg.publicKey) {
          throw new Error("unsupported");
        }
        return reg.pushManager.getSubscription().then(function (existing) {
          if (existing) return existing;
          return reg.pushManager.subscribe({
            userVisibleOnly: true,
            applicationServerKey: urlBase64ToUint8Array(cfg.publicKey)
          });
        });
      }).then(function (sub) {
        if (!sub) return;
        var json = sub.toJSON ? sub.toJSON() : {};
        return api("/__agy/api/push/subscribe", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            endpoint: sub.endpoint,
            keys: json.keys || {}
          })
        }).then(function (d) {
          patchState({
            endpoint: sub.endpoint,
            status: "on",
            count: typeof d.subscribedCount === "number" ? d.subscribedCount : state.count,
            notice: { kind: "ok", code: "enabled" }
          });
        });
      }).catch(function (e) {
        patchState({
          notice: { kind: "err", code: "enable_failed", fallback: e && e.message }
        });
      }).then(function () {
        patchState({ busy: false });
        return getState();
      });
    });
  }

  function sendTest() {
    if (state.busy) return Promise.resolve(getState());
    patchState({ busy: true, notice: null });
    return api("/__agy/api/push/test", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ endpoint: state.endpoint, url: window.location.pathname || "/" })
    }).then(function () {
      patchState({ notice: { kind: "ok", code: "test_sent" } });
    }).catch(function (e) {
      patchState({ notice: { kind: "err", code: "test_failed", fallback: e && e.message } });
    }).then(function () {
      patchState({ busy: false });
      return getState();
    });
  }

  function disable() {
    if (state.busy) return Promise.resolve(getState());
    patchState({ busy: true, notice: null });
    return getRegistration().then(function (reg) {
      if (!reg || !reg.pushManager) return null;
      return reg.pushManager.getSubscription();
    }).then(function (sub) {
      var ep = (sub && sub.endpoint) || state.endpoint;
      var unsubP = sub ? sub.unsubscribe().catch(function () {}) : Promise.resolve();
      return unsubP.then(function () {
        if (!ep) return {};
        return api("/__agy/api/push/unsubscribe", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ endpoint: ep })
        });
      });
    }).then(function (d) {
      patchState({
        endpoint: "",
        status: "off",
        count: d && typeof d.subscribedCount === "number" ? d.subscribedCount : state.count,
        notice: { kind: "ok", code: "disabled" }
      });
    }).catch(function (e) {
      patchState({ notice: { kind: "err", code: "disable_failed", fallback: e && e.message } });
    }).then(function () {
      patchState({ busy: false });
      return getState();
    });
  }

  window.__agyWebPush = {
    getState: getState,
    subscribe: subscribe,
    refresh: refresh,
    enable: enable,
    disable: disable,
    sendTest: sendTest
  };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", function () { refresh(); }, { once: true });
  } else {
    refresh();
  }
})();
