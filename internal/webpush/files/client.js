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
          window.__agyRouter.navigate({ to: target });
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
    return fetch(path, Object.assign({ credentials: "same-origin" }, opts || {})).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || "操作失败，请稍后重试");
        return d;
      });
    });
  }

  function PushSection(props) {
    var React = props.React;
    var h = React.createElement;
    var useState = React.useState;
    var useEffect = React.useEffect;

    var st = useState("checking"); // checking | unsupported | ios-browser | off | on | denied
    var status = st[0], setStatus = st[1];
    var busySt = useState(false);
    var busy = busySt[0], setBusy = busySt[1];
    var msgSt = useState("");
    var msg = msgSt[0], setMsg = msgSt[1];
    var errSt = useState("");
    var err = errSt[0], setErr = errSt[1];
    var epSt = useState("");
    var endpoint = epSt[0], setEndpoint = epSt[1];
    var cntSt = useState(0);
    var count = cntSt[0], setCount = cntSt[1];

    function refresh() {
      if (!window.isSecureContext) {
        setStatus("insecure");
        return;
      }
      if (isIOS() && !isStandalone()) {
        setStatus("ios-browser");
        return;
      }
      if (!("serviceWorker" in navigator) || !("PushManager" in window) || !("Notification" in window)) {
        setStatus("unsupported");
        return;
      }
      if (Notification.permission === "denied") {
        setStatus("denied");
        return;
      }
      Promise.all([
        getRegistration(),
        api("/__agy/api/push/config").catch(function () { return {}; })
      ]).then(function (res) {
        var reg = res[0];
        var cfg = res[1] || {};
        if (typeof cfg.subscribedCount === "number") setCount(cfg.subscribedCount);
        if (!reg || !reg.pushManager) {
          setStatus("unsupported");
          return;
        }
        return reg.pushManager.getSubscription().then(function (sub) {
          if (sub && sub.endpoint) {
            setEndpoint(sub.endpoint);
            setStatus("on");
          } else {
            setEndpoint("");
            setStatus("off");
          }
        });
      }).catch(function () {
        setStatus("off");
      });
    }

    useEffect(function () { refresh(); }, []);

    function enablePush() {
      setBusy(true);
      setErr("");
      setMsg("");
      Notification.requestPermission().then(function (perm) {
        if (perm !== "granted") {
          setStatus(perm === "denied" ? "denied" : "off");
          setErr(perm === "denied" ? "通知权限已被关闭，请在系统设置中重新允许通知" : "未开启通知权限");
          setBusy(false);
          return;
        }
        return Promise.all([getRegistration(), api("/__agy/api/push/config")]).then(function (res) {
          var reg = res[0];
          var cfg = res[1];
          if (!reg || !reg.pushManager || !cfg || !cfg.publicKey) {
            throw new Error("当前浏览器暂不支持消息推送");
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
            setEndpoint(sub.endpoint);
            setStatus("on");
            if (typeof d.subscribedCount === "number") setCount(d.subscribedCount);
            setMsg("已开启！AI 回复完成或需要确认时，锁屏也会收到提醒");
          });
        }).catch(function (e) {
          setErr((e && e.message) || "开启推送失败，请稍后重试");
        }).then(function () {
          setBusy(false);
        });
      });
    }

    function sendTest() {
      setBusy(true);
      setErr("");
      setMsg("");
      api("/__agy/api/push/test", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ endpoint: endpoint, url: window.location.pathname || "/" })
      }).then(function () {
        setMsg("已发送测试通知，请查看手机通知栏或锁屏提醒");
      }).catch(function (e) {
        setErr((e && e.message) || "测试通知发送失败");
      }).then(function () {
        setBusy(false);
      });
    }

    function disablePush() {
      setBusy(true);
      setErr("");
      setMsg("");
      getRegistration().then(function (reg) {
        if (!reg || !reg.pushManager) return null;
        return reg.pushManager.getSubscription();
      }).then(function (sub) {
        var ep = (sub && sub.endpoint) || endpoint;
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
        setEndpoint("");
        setStatus("off");
        if (d && typeof d.subscribedCount === "number") setCount(d.subscribedCount);
        setMsg("已关闭本机推送提醒");
      }).catch(function (e) {
        setErr((e && e.message) || "关闭推送失败");
      }).then(function () {
        setBusy(false);
      });
    }

    var btnBase = {
      fontSize: "13px",
      padding: "6px 12px",
      borderRadius: "8px",
      border: "1px solid rgba(128,128,128,0.3)",
      cursor: busy ? "wait" : "pointer",
      opacity: busy ? 0.65 : 1,
      background: "transparent",
      color: "inherit"
    };
    var primaryBtn = Object.assign({}, btnBase, {
      background: "#3b82f6",
      borderColor: "#3b82f6",
      color: "#ffffff",
      fontWeight: 500
    });

    var body = null;
    if (status === "checking") {
      body = h("div", { style: { fontSize: "13px", opacity: 0.7 } }, "正在检查推送状态…");
    } else if (status === "insecure") {
      body = h("div", { style: { fontSize: "13px", opacity: 0.8, lineHeight: 1.5 } }, "消息推送需要通过 HTTPS 地址访问才能开启。");
    } else if (status === "ios-browser") {
      body = h("div", { style: { fontSize: "13px", opacity: 0.85, lineHeight: 1.6 } }, "请先点击 Safari 底部分享按钮，选择「添加到主屏幕」，再从主屏幕图标打开本应用即可开启锁屏推送。");
    } else if (status === "unsupported") {
      body = h("div", { style: { fontSize: "13px", opacity: 0.8 } }, "当前浏览器不支持后台消息推送（iPhone 需 iOS 16.4 以上并从主屏幕图标打开）。");
    } else if (status === "denied") {
      body = h("div", { style: { fontSize: "13px", color: "#f59e0b", lineHeight: 1.6 } }, "本应用通知权限已被关闭。请前往手机「设置 → 通知 → Antigravity」重新开启允许通知后，再回到这里打开。");
    } else if (status === "on") {
      body = h("div", { style: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: "8px" } },
        h("span", { style: { fontSize: "12px", padding: "3px 8px", borderRadius: "999px", background: "rgba(34,197,94,0.16)", color: "#22c55e", fontWeight: 500 } }, "已开启本机推送" + (count > 1 ? "（共 " + count + " 台设备）" : "")),
        h("button", { type: "button", disabled: busy, onClick: sendTest, style: primaryBtn }, "发一条测试通知"),
        h("button", { type: "button", disabled: busy, onClick: disablePush, style: btnBase }, "关闭推送")
      );
    } else {
      body = h("div", { style: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: "8px" } },
        h("button", { type: "button", disabled: busy, onClick: enablePush, style: primaryBtn }, "开启推送提醒")
      );
    }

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
      h("div", { style: { fontSize: "14px", fontWeight: 600, marginBottom: "4px" } }, "消息推送提醒"),
      h("div", { style: { fontSize: "12px", opacity: 0.72, marginBottom: "12px", lineHeight: 1.5 } }, "AI 回复完成或有操作需要你确认时，锁屏也能收到手机推送通知。"),
      body,
      msg ? h("div", { style: { marginTop: "8px", fontSize: "12px", color: "#22c55e" } }, msg) : null,
      err ? h("div", { style: { marginTop: "8px", fontSize: "12px", color: "#ef4444" } }, err) : null
    );
  }

  // Register into a shared idempotent Appearance section registry so multiple
  // extensions (webpush, powertools, customplugins) never double-wrap each other.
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
    registerAppearanceSection("webpush", PushSection);
  }

  installSectionHook();
  // Re-check briefly in case loader.js defines __agyCustomPluginsSection asynchronously.
  var tries = 0;
  var timer = setInterval(function () {
    installSectionHook();
    if (++tries >= 20) clearInterval(timer);
  }, 150);
})();
