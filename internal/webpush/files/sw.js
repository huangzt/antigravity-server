self.addEventListener("install", function () {
  self.skipWaiting();
});

self.addEventListener("activate", function (event) {
  event.waitUntil(self.clients.claim());
});

self.addEventListener("push", function (event) {
  var data = { title: "Antigravity", body: "Agent finished", url: "/", cascadeId: "" };
  if (event.data) {
    try {
      var parsed = event.data.json();
      if (parsed && typeof parsed === "object") {
        if (parsed.title) data.title = String(parsed.title);
        if (parsed.body) data.body = String(parsed.body);
        if (parsed.url) data.url = String(parsed.url);
        if (parsed.cascadeId) data.cascadeId = String(parsed.cascadeId);
        if (parsed.tag) data.tag = String(parsed.tag);
      }
    } catch (e) {
      var text = event.data.text();
      if (text) data.body = text;
    }
  }
  if ((!data.url || data.url === "/") && data.cascadeId) {
    data.url = "/c/" + data.cascadeId;
  }
  var opts = {
    body: data.body,
    icon: "/icon-192.png",
    badge: "/icon-192.png",
    renotify: true,
    data: { url: data.url || "/", cascadeId: data.cascadeId || "" }
  };
  if (data.tag) opts.tag = data.tag;
  event.waitUntil(self.registration.showNotification(data.title, opts));
});

self.addEventListener("notificationclick", function (event) {
  event.notification.close();
  var payload = (event.notification && event.notification.data) || {};
  var targetPath = payload.url || payload.path || (payload.cascadeId ? "/c/" + payload.cascadeId : "/");
  if (typeof targetPath !== "string" || targetPath.charAt(0) !== "/") {
    targetPath = "/";
  }
  var fullUrl = new URL(targetPath, self.location.origin).href;

  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then(function (clientList) {
      for (var i = 0; i < clientList.length; i++) {
        var client = clientList[i];
        if (client.url && client.url.indexOf(self.location.origin) === 0) {
          var alreadyThere = false;
          try {
            var cur = new URL(client.url);
            alreadyThere = (cur.pathname + cur.search) === targetPath;
          } catch (e) {}

          // Ask the open SPA window to jump cleanly via its router (works smoothly on iOS PWA).
          if (!alreadyThere) {
            try {
              client.postMessage({
                type: "agy-push-navigate",
                url: targetPath,
                cascadeId: payload.cascadeId || ""
              });
            } catch (e) {}
          }
          if ("focus" in client) {
            return client.focus().then(function (focused) {
              if (!alreadyThere && focused && typeof focused.navigate === "function") {
                // Keep SPA message as primary; only hard-navigate if the page is on a non-app route like /__agy/push.
                try {
                  var p = new URL(focused.url).pathname;
                  if (p.indexOf("/__agy/") === 0) {
                    return focused.navigate(fullUrl).catch(function () {});
                  }
                } catch (e) {}
              }
              return focused;
            }).catch(function () {
              if (self.clients.openWindow) return self.clients.openWindow(fullUrl);
            });
          }
        }
      }
      if (self.clients.openWindow) {
        return self.clients.openWindow(fullUrl);
      }
    })
  );
});
