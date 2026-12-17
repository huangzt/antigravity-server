# 安卓原生推送（FCM HTTP v1）

`agy-server` 用纯 Go（没有新增依赖）实现了 Firebase Cloud Messaging HTTP v1 发送。凡是给 iOS 发 APNs 的地方（等待批准、任务完成或出错、测试推送），都会同时发给已注册的安卓设备；iOS 实时活动的状态也会同步一份给安卓的常驻状态通知。

没有配置 FCM 时，安卓推送静默关闭，不影响 Web Push 和 APNs。设备注册接口照常可用，token 会先存起来。

## 服务端配置

1. 在 Firebase 控制台打开「项目设置 → 服务账号 → 生成新的私钥」，下载服务账号 JSON。**切勿提交到 Git。**
2. 二选一：
   - 把下载的 JSON 直接保存为 `~/.agy-remote/fcm.json`；或者
   - 新建 `~/.agy-remote/fcm.json`，指向服务账号文件：

     ```json
     {
       "serviceAccountPath": "~/.agy-remote/fcm-service-account.json",
       "projectId": "your-firebase-project"
     }
     ```

     `projectId` 可以不写，默认取服务账号里的 `project_id`。
3. 也可以用环境变量（优先级高于文件）：

   | 变量 | 作用 |
   | --- | --- |
   | `AGY_FCM_SERVICE_ACCOUNT_PATH`（别名 `AGY_FCM_CREDENTIALS`） | 服务账号 JSON 的路径 |
   | `AGY_FCM_PROJECT_ID` | 覆盖 Firebase 项目 ID |
   | `AGY_FCM_DISABLED=1` | 强制关闭安卓推送 |

4. 重启 `agy-server`。如果凭据有问题，启动日志会打印 `native Android FCM push disabled: ...`，APNs 不受影响。

已注册的设备存放在 `~/.agy-remote/fcm-devices.json`。FCM 返回 `UNREGISTERED`、`NOT_FOUND`（404）、`SENDER_ID_MISMATCH`，或者提示 registration token 无效时，对应 token 会被自动删除。OAuth2 access token 会缓存，到期前 2 分钟刷新；收到 401 时清掉缓存，重试一次。

## 接口（安卓 App 调用）

鉴权方式和 iOS 一样：需要 `agy_session` 会话 cookie，并经过同源校验（不要带 `Origin`/`Referer`，或者 `Origin` 必须等于服务器 origin）。请求体是 JSON，不超过 4 KB。

| 方法和路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /__agy/api/push/fcm/register` | `{"token":"…","label":"Pixel 8","platform":"android"}` | `{"ok":true,"fcmConfigured":true,"deviceCount":1}` |
| `POST /__agy/api/push/fcm/unregister` | `{"token":"…"}` | `{"ok":true,"deviceCount":0}` |
| `POST /__agy/api/push/fcm/test` | `{"token":"…(可选)","url":"/c/<id>(可选)"}` | `{"ok":true,"sent":1}`，失败时返回 502 `{"error":"…"}` |
| `GET /__agy/api/push/config` | — | 新增 `fcmConfigured`、`fcmDeviceCount` 两个字段 |

现有的 `/__agy/api/push/apns/register`、`/apns/unregister`、`/apns/test` 在请求体里带上 `"platform":"android"` 时会转给 FCM 处理。`POST /__agy/api/push/test` 不带 `endpoint` 时群发所有设备，包括安卓。

## Data 消息格式

只发送 data 消息（不带 `notification` 块），所有值都是字符串。

通用字段：

| 字段 | 含义 |
| --- | --- |
| `type` | `alert`（要弹出的通知）或 `status`（常驻状态通知的更新） |
| `conversationId` | 对话 ID，可能为空 |
| `url` | 点击通知后打开的路径：`/c/<conversationId>`，没有对话时是 `/` |
| `sentAt` | 服务端发送时间，unix 毫秒 |

`type=alert` 还带：`title`、`body`、`tag`（同一个 tag 的新通知替换旧通知）、`interruptionLevel`（`time-sensitive` 表示等待批准或出错，`active` 或空表示普通通知），以及可选的 `status`（`WAITING_APPROVAL`、`COMPLETED`、`FAILED`）。

`type=status` 还带：

- `conversationTitle`
- `status`：`RUNNING`、`WAITING_APPROVAL`、`COMPLETED`、`FAILED`、`CANCELLED`，后三个是结束状态
- `stepCount`
- `latestAction`
- `hasPendingAction`：`true` 或 `false`

投递参数：

- alert：`priority=HIGH`，`collapse_key=cascade-<id>`，`ttl=86400s`。
- status：`WAITING_APPROVAL` 和结束状态用 `HIGH`，`RUNNING` 用 `NORMAL`；`collapse_key=status-<id>`，`ttl=600s`。
- status 的节流规则：同一个对话里，状态变化时立即发送；状态不变时最多每 15 秒发一次；同一个结束状态只发一次。
