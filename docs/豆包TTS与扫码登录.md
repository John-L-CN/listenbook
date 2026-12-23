# 豆包 TTS 与扫码登录

本文说明 ListenBook 中豆包 TTS 直连与扫码登录（Cookie 刷新）的实现细节。

## 背景

- 豆包 TTS「直连」指绕过火山引擎官方 API，直接与豆包网页版同源的 WebSocket 服务通信，免费且音色全，但**依赖豆包网页登录 Cookie**。
- Cookie 有效期约 30 天，过期后直连报错 `710012001 登录已过期，请重新登录`。
- 为解决「Cookie 过期就要手动抓包粘贴」的问题，实现了**扫码登录**：在 TTS 生成页点击「扫码获取」，用手机抖音/豆包 App 扫码后自动保存新 Cookie。

## 实现位置

| 文件 | 职责 |
|---|---|
| `backend/doubao/tts.go` | 豆包 TTS 直连：WebSocket 握手、发送文本/收音频、转码、设备参数轮换 |
| `backend/main.go`（`smartSplitWithLimit`） | 智能分段：按段落→句子分段，目标约 maxRunes 字，避免硬切 |
| `backend/doubao/qrLogin.go` | 扫码登录：ttwid 注册、获取二维码、轮询状态、Cookie 提取 |
| `backend/main.go` | 路由与处理器：`/api/tts/doubao/qr-code`、`/api/tts/doubao/qr-status`、Cookie 保存 |
| `frontend/src/views/TTSGenerate.vue` | 前端扫码 UI（倒计时、轮询、成功/失败提示） |
| `frontend/src/services/api.js` | 前端 API 封装 |

## 豆包 TTS 直连（WebSocket）

### 端点

```
wss://ws-samantha.doubao.com/samantha/audio/tts
```

### 请求参数（Query）

> ⚠️ 2025+ 服务端对 WS 参数有强校验，**参数不全会返回 `710020202 系统错误`**。以下为实测可用的完整参数（TT Account SDK 4.1.x 协议）：

| 参数 | 值 | 说明 |
|---|---|---|
| `speaker` | 音色 StyleID（如 `zh_female_wenroutaozi_uranus_bigtts`） | 音色经 URL 传递，文本消息不再带 |
| `format` | `aac` | **必须 aac**（mp3 会报 710020702） |
| `speech_rate` | 整数，×100（如 -10 表示 -0.10） | 与旧版浮点格式不同 |
| `pitch` | 整数，×100（默认 0） | |
| `version_code` | `20800` | 缺失会报错 |
| `language` / `region` / `sys_region` | `zh` / `CN` / `CN` | |
| `device_platform` | `web` | |
| `aid` / `real_aid` | `497858` | 两者都要 |
| `pkg_type` | `release_version` | |
| `pc_version` | `2.46.3` | |
| `samantha_web` | `1` | |
| `use-olympus-account` | `1` | **注意是连字符**，不是下划线 |
| `device_id` / `web_id` / `tea_uuid` | 随机生成 | tea_uuid 与 web_id 相同 |
| `web_tab_id` | UUID | |

### 请求头

- `Origin: https://www.doubao.com`
- `Referer: https://www.doubao.com/`
- `Cookie: <登录 Cookie>`（关键）
- `User-Agent: Chrome` 风格

### 消息协议

发送两条文本消息（事件消息，非二进制帧）：

```json
{"event": "text", "text": "要合成的文本"}
{"event": "finish"}
```

服务端回推：`open_success` / `sentence_start` / `sentence_end` / `finish` 等 JSON 事件（文本帧）+ 二进制音频块（**ADTS AAC**，以 `FF F1` 开头）。

> 注意：后端已按 ADTS 头识别 AAC 并转码 MP3；旧实现把 ADTS 误判为 MP3 导致扩展名/格式不符。

### 文本长度限制与分段（重要）

- 服务端对**单次 WS 请求有约 60 秒合成上限**（实测：500 字约 26 秒完成；1500+ 字在 60 秒被切断，报 `710020702 系统错误`）。
- 因此**豆包直连的分段目标约为 800 字**（`DoubaoMaxTextLen = 800`，留安全余量），不能按 2500/4000 字硬分。
- 分段策略（`smartSplitWithLimit`）：优先按**段落**（空行分隔）分段，无段落则按**句子**（。！？；等）分段，尽量凑满目标字数，避免从句子中间生硬截断上下文；单个超长段落先按句子再分，仍超长才按字数硬切。
- 长文本会自动分成多个 chunk 顺序合成后拼接，前端无需关心。

### Cookie 过期特征

握手失败时 HTTP 200 但非 101 升级，响应体：

```json
{"code": 710012001, "msg": "登录已过期，请重新登录", "message": "login invalid"}
```

> 若 Cookie 有效但返回 `710020202 系统错误`，则是 **URL 参数不完整/不匹配**（见上表）；`710020702` 通常是 `format` 不是 `aac`。

此时需刷新 Cookie（见下）。

## 扫码登录（Cookie 刷新）

> ⚠️ 豆包登录接口已升级为 **TT Account SDK 4.1.x**，旧接口 `passport/web/get_qr` / `passport/web/check_qr` 已失效（返回 `error_code:16 该应用无权限`）。以下为**当前可用**流程（2025+，实测有效）。

### 完整流程

```
1. 注册 ttwid（会话前置）
   POST https://www.doubao.com/ttwid/register/
   body: {"aid":497858,"service":"www.doubao.com","host":"","unionHost":"","union":false,"needFid":false,"fid":""}
   → Set-Cookie: ttwid=...（后端缓存 6 小时复用）

2. 获取二维码
   GET https://www.doubao.com/passport/web/get_qrcode/?next=https%3A%2F%2Fwww.doubao.com
       &passport_jssdk_version=4.1.5-beta.0&passport_jssdk_type=normal&is_from_ttaccountsdk=1
       &aid=497858&language=zh&account_app_language=zh-CN&ts=<unix秒>&multi_login=1&account_sdk_source=web
   → data.qrcode（base64 PNG，需加 data:image/png;base64, 前缀显示）
     data.token（形如 xxxx_lf / xxxx_hl，已带后缀，轮询时原样使用）
     data.expire_time（约 60 秒后过期，比旧版 300 秒短很多）

3. 轮询扫码状态（前端每 3 秒一次）
   GET https://www.doubao.com/passport/web/check_qrconnect/?next=https%3A%2F%2Fwww.doubao.com
       &token=<get_qrcode返回的token>&passport_jssdk_version=4.1.5-beta.0&passport_jssdk_type=normal
       &is_from_ttaccountsdk=1&aid=497858&language=zh&account_app_language=zh-CN&ts=<unix秒>
       &p_ca=4.0.17&p_ca_real=1.0.0.874&multi_login=1&account_sdk_source=web
   → data.status: new(等待) / scanned(已扫待确认) / confirm(成功)
   每次响应 Set-Cookie 会下发 passport_csrf_token 等，全部累积；confirm 时下发会话 Cookie（sessionid/sid_tt/uid_tt 等）。
```

### 后端实现要点（qrLogin.go）

- **ttwid 缓存**：注册一次复用 6 小时，失败不阻断取码（get_qrcode 无 Cookie 也可用）。
- **Cookie 累积**：`absorbSetCookies` 把每次轮询的 Set-Cookie 并入会话 cookieJar；确认时 `buildCookieString` 合并全局 ttwid 输出完整 Cookie。
- **redirect_url 兜底**：confirm 响应若带 `redirect_url`，将其 query 参数（会话 token）并入 cookieJar，防止部分登录态仅通过 URL 下发。
- **过期处理**：以 `expire_time` 为准（约 60s），超过即删除会话返回 `expired`；前端倒计时同步用后端返回的 `expires_in`。
- **禁用代理**：容器环境可能残留 `HTTP_PROXY=127.0.0.1:7890`（不可达），QR 客户端显式 `Transport.Proxy = nil` 直连。
- **二维码图片**：`data:image/png;base64,` + qrcode，前端 `<img>` 直接显示。

### 后端接口

| 接口 | 方法 | 说明 |
|---|---|---|
| `/api/tts/doubao/qr-code` | POST | 获取二维码，返回 `session_id`、`qr_code_img`(data URI)、`expires_in` |
| `/api/tts/doubao/qr-status` | POST | 传 `session_id`，返回 `status`(pending/scanned/confirmed/expired)；confirmed 时自动保存 Cookie 到 `data/doubao_cookie.txt` |
| `/api/tts/doubao/cookie` | GET | 查看当前 Cookie 状态（预览） |
| `/api/tts/doubao/cookie/test` | POST | 测试 Cookie 是否有效（WS 握手） |
| `/api/tts/doubao/cookie` | PUT | 手动覆盖 Cookie |

> 以上接口除 `qr-code` 外均需 `Authorization: Bearer <ADMIN_PASSWORD>`（与后台管理同密码，见 `backend/main.go` 的 `AdminPassword`）。

### 前端交互（TTSGenerate.vue）

- 「扫码获取」→ 调 `qr-code` → 显示二维码 + 60 秒倒计时 → 每 3 秒轮询 `qr-status`。
- `scanned`：提示「已扫码，请在手机上确认登录」。
- `confirmed`：提示成功，自动刷新 Cookie 状态，关闭弹窗。
- `expired`：提示过期，提供「重新获取」按钮。

## Cookie 存储与加载优先级

后端启动时按以下顺序获取豆包 Cookie（`backend/main.go` 的 `initDoubaoTTS`）：

1. 环境变量 `DOUBAO_COOKIE`
2. 文件 `data/doubao_cookie.txt`（扫码登录/手动更新会写这里）
3. 代码内置兜底 Cookie（仅作示例，通常已过期）

扫码登录成功后自动：`doubaoTTS.SetCookie(cookies)` + 写入 `data/doubao_cookie.txt`，立即生效、重启不丢。

## 排障

| 现象 | 原因/处理 |
|---|---|
| 扫码接口 500，日志 `proxyconnect tcp: dial tcp 127.0.0.1:7890` | 容器代理变量残留，代码已禁用代理；若仍出现检查容器 env |
| 二维码不显示 | 后端未返回 `data:image/png;base64,` 前缀 |
| 一直 `pending` | 二维码约 60s 过期，检查前端倒计时是否用 `expires_in` |
| WS 握手 200 且 body 含 `710012001` | Cookie 过期，扫码刷新 |
| WS 握手 200 且 body 含 `710020202` | Cookie 与 IP 不匹配，需在 NAS 网络环境下重新登录 |
| 扫码后确认无 Cookie 保存 | 检查后端日志 `[QRLogin] 登录成功` 是否出现、`data/doubao_cookie.txt` 是否可写 |

## 代码来源与出处

ListenBook 的豆包 TTS 实现经历了两代来源，当前只保留第二代实现：

1. **早期桥接（已弃用）**：最初通过 HTTP 桥接单独的 **DoBao-TTS-Win v1.0.6** 服务（Windows 打包版，JS 经过混淆）。该工具来自 B 站 UP 主「夜雨扰心弦」；与之对应的上游开源仓库是 [2532316972/DoBao-TTS](https://github.com/2532316972/DoBao-TTS)（ISC License，Copyright (c) 2026 DoBao TTS Service contributors；其 `public/pages/settings.html` 署名 `@夜雨扰心弦`）。早期为排查协议保留过它的混淆副本和反混淆分析产物；后来该方案被整体替换，相关副本与反混淆产物已从版本库移除。旧版 `get_qr` / `check_qr` 扫码登录接口也已失效。
2. **当前实现（豆包 TTS 直连）**：改用 GitHub 上的 [callmerio/doubao-tts](https://github.com/callmerio/doubao-tts) 作为协议依据，用 Go 改写为 `backend/doubao/tts.go`。核对版本为 commit `a525dd283ca52f4ab92685c9641dd24e6eec7ec2`（2025-11-25）。参考范围为 `doubao_tts.py` 中的 WebSocket 地址、连接参数（`aid` / `version_code` / `pc_version` 等）以及消息与音频事件流程；Go 侧另外扩展了设备参数轮换、重试、转码和 Cookie 管理。原仓库没有 LICENSE 文件，未声明许可证；本项目没有随仓库分发其 Python 源码。
3. **扫码登录与浏览器 sidecar**：`backend/doubao/qrLogin.go` 和 `browser-login/` 是本项目针对豆包当前 TT Account SDK 4.1.x 的 `get_qrcode` / `check_qrconnect` 接口及 2046 风控自行实现的逻辑，不属于上述 TTS 项目。

完整出处说明与许可证文本见 [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md)。

## 扫码确认返回 2046（为保证账号安全，暂不支持此操作）

当客户端没有浏览器指纹时，手机扫码确认后 `check_qrconnect` 会返回：

```json
{"data":{"account_flow":"verify","biz_params":{"passport_mfa_retry_tag":"1"},
 "common_params":{"copywriting":"{\"title\":\"身份验证\",\"desc\":\"为保障账号安全，请先完成身份验证\",\"copywriting_key\":\"qr_connect\"}"},
 "description":"为保证账号安全，暂不支持此操作","error_code":2046}}
```

`account_flow=verify` 表示 passport 要求二次身份验证，纯 HTTP 客户端无法完成。此时改用手动粘贴 Cookie，或启用 **浏览器扫码 sidecar**（`browser-login/`）：它在真实 Chromium 中完成整个登录流程，从而避开该风控。

sidecar 的接口（仅内网）：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/start` | 启动浏览器、打开豆包登录页、返回二维码 PNG(base64) |
| GET | `/status?session=ID` | 返回 `{status, qr_png, note, error}`；`confirmed` 时已把 Cookie 写入后端 |
| POST | `/stop` | 关闭浏览器 |
| GET | `/health` | 健康检查 |

二维码有效期仅约 60 秒，sidecar 会在过期时点击刷新并重新截取，前端轮询即可无感换图。
