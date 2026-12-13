# ListenBook · 有声书播放器

一个自托管的有声书管理与播放应用：专辑/章节管理、在线播放与进度记录、TTS 有声书自动制作，前后端可一键 Docker 部署。

> 前端 Vue 3 + Vite，后端 Go + Gin + SQLite，TTS 支持豆包直连与 MiMo 两种引擎，并可用大模型把绘本 PDF 讲成故事。

## 功能特性

- **专辑浏览**：专辑列表、封面、搜索
- **音频播放**：内置播放器、播放进度持久化、移动端布局适配
- **后台管理**：专辑增删改、封面上传、章节上传/排序/删除、整专辑 ZIP 下载
- **TTS 有声书制作**：长文本智能分段 → 并发合成 → 自动生成章节
  - 豆包 TTS 直连（WebSocket，需豆包网页登录 Cookie）
  - MiMo TTS 2.5（官方 API，API Key 可在页面内填写，附控制台引导链接）
- **绘本 PDF 自动讲读**：上传绘本 PDF → 抽文字 + 渲染页面图 → 大模型生成带「XX 说：」的讲读稿 → 直接作为 TTS 文本
- **后台设置中心**：网站名称、副标题、Logo 自定义；MiMo Key；讲读大模型的端点/模型/Key/提示词（默认提示词可一键恢复）
- **登录与鉴权**：管理接口 Bearer Token，未设置密码时每次启动随机生成
- **可选：浏览器扫码登录**：用真实 Chromium 完成豆包扫码登录并回写 Cookie（见下文）

## 技术栈

| 层 | 技术 |
|---|---|
| 前端 | Vue 3、Vite、Vue Router、Tailwind CSS、Axios、Howler.js |
| 后端 | Go、Gin、GORM + SQLite、gorilla/websocket（豆包 TTS 直连） |
| 可选 sidecar | Node.js + Playwright（真实 Chromium，用于豆包扫码登录） |

## 快速开始

### Docker Compose（推荐）

```bash
git clone <this-repo> listenbook
cd listenbook
cp .env.example .env        # 至少填 ADMIN_PASSWORD
docker compose up -d --build
```

- 前端：<http://localhost:8080>
- 后端 API：<http://localhost:3002/api>
- 后台管理：<http://localhost:8080/admin>

首次访问后台使用 `.env` 中的 `ADMIN_PASSWORD` 登录。

### 本地开发

```bash
# 后端（默认 3000 端口）
cd backend && go mod download && go run .

# 前端（默认 5173 端口，代理到 3000）
cd frontend && npm install && npm run dev
```

## 配置

启动类配置通过环境变量提供（示例见 [.env.example](.env.example)），**运行时业务配置**（站点名称/副标题/Logo、MiMo Key、绘本讲读大模型的端点/模型/Key/提示词）在「后台 → 设置」里维护，存进 SQLite 的 `settings` 表，改完立即生效，不需要重启容器。

| 变量 | 必填 | 说明 |
|---|---|---|
| `ADMIN_PASSWORD` | 建议 | 后台管理密码。未设置时每次启动生成随机密码并打印到日志 |
| `MIMO_API_KEY` | 否 | MiMo TTS API Key 的**兜底来源**；推荐直接在页面/设置页填写（会存进数据库并可被页面覆盖） |
| `DOUBAO_COOKIE` | 否 | 豆包网页登录 Cookie；也可在页面扫码/手动粘贴后持久化到 `data/doubao_cookie.txt` |
| `CORS_ORIGINS` | 否 | 允许的跨域来源，逗号分隔；反向代理部署时建议显式设置 |
| `BROWSER_QR_URL` | 否 | 浏览器扫码 sidecar 地址，如 `http://browser-login:8099`；设置后才出现「浏览器扫码」入口 |
| `TTS_MAX_TASKS` | 否 | 同时执行的 TTS 任务数，默认 `2`（1~8）；超出时接口返回 429 让前端等待 |
| `TRUSTED_PROXIES` | 否 | 受信反代网段（逗号分隔，如 `172.16.0.0/12`）。只有受信来源的 `X-Forwarded-For` 才会被采信，默认 `127.0.0.1/::1/10/8/172.16/12/192.168/16` |
| `SQL_LOG_LEVEL` | 否 | GORM 日志级别 `info/warn/error/silent`；默认 release 下 `warn`，debug 下 `info` |
| `DOUBAO_DEBUG` | 否 | 置 `1` 打印豆包 WebSocket 逐帧事件日志（排障用，正常关闭） |
| `PORT` | 否 | 后端监听端口，默认 `3000` |
| `GIN_MODE` | 否 | 默认为 `release` |

## TTS 引擎

| 引擎 | 说明 | 前置条件 |
|---|---|---|
| 豆包 TTS（直连） | WebSocket 直连 `wss://ws-samantha.doubao.com/samantha/audio/tts`，单次约 800 字，自动分段 | 豆包网页登录 Cookie |
| MiMo TTS 2.5 | 官方 API，支持预置音色与音色设计 | MiMo API Key（TTS 页面或后台设置填写） |

> 本地 TTS 引擎（`/api/tts`）已下线：模型列表里不再出现「本地 TTS」，旧的 `local` 任务会被明确拒绝。

### 绘本 PDF → 讲读稿

TTS 页面新增「绘本 PDF 自动讲读」：上传 PDF 后后端用 poppler 抽取文字（`pdftotext -layout`）并把前 N 页渲染成 JPEG（`pdftoppm`），一起发给后台配置的 OpenAI 兼容 `/chat/completions` 端点，返回的讲读稿直接填进「故事文本」。

- 默认提示词：`完整的讲一下这个绘本，讲给 5 岁儿童芽芽听，绘本里好多话没有写是谁说的，要加上xx说：。`（设置页可改、可一键恢复默认）
- 端点 / 模型 / API Key / 提示词 / 是否带页面图片 / 页面图片上限 都在「后台 → 设置」里配置；大模型 Key 留空时自动复用 MiMo Key
- 运行镜像需带 `poppler-utils`（`backend/Dockerfile` 已安装）；缺失时接口会返回明确提示
- 扫描版 PDF 没有文字层时，会依赖页面图片理解，生成速度取决于模型视觉能力与页数

### 豆包 Cookie 的三种来源

1. **浏览器扫码登录（推荐）**：启用 `browser-login` sidecar 后，在 TTS 页面点「浏览器扫码」，服务器上的真实 Chromium 会打开豆包登录页并展示二维码，手机确认后 Cookie 自动写入后端
2. **HTTP 扫码**：点「扫码获取」，由后端直接调用 passport 接口。注意豆包对无浏览器指纹的客户端会返回 `2046 为保证账号安全，暂不支持此操作`，该路径在部分网络环境下不可用
3. **手动粘贴**：浏览器登录 www.doubao.com 后，F12 → Network → 任意请求 → 复制 `Cookie` 头，粘贴到页面输入框

Cookie 过期特征：直连报 `710012001 登录已过期`。技术细节见 [docs/豆包TTS与扫码登录.md](docs/豆包TTS与扫码登录.md)。

### 浏览器扫码 sidecar（可选）

```bash
# .env 中指定：
#   BROWSER_QR_URL=http://browser-login:8099
# 启动带 sidecar 的完整栈：
docker compose --profile browser up -d --build
```

sidecar 基于 `mcr.microsoft.com/playwright` 镜像（自带 Chromium），会话是单实例的，同时只服务一次登录流程。侧车 API 仅对内网开放，不对外暴露端口。

## 项目结构

```
listenbook/
├── backend/                 # Go 后端
│   ├── main.go              # 路由、专辑/章节、TTS 任务编排
│   ├── settings.go          # 运行时配置（站点品牌/密钥/讲读大模型）与后台设置接口
│   ├── pdfstory.go           # 绘本 PDF → 讲读稿（poppler + OpenAI 兼容端点）
│   ├── auth.go              # 登录、HMAC 会话令牌、限流、CORS 鉴权
│   ├── browserqr.go         # 浏览器扫码 sidecar 代理（可选功能）
│   ├── doubao/
│   │   ├── tts.go           # 豆包 TTS 直连（WebSocket）
│   │   └── qrLogin.go       # 豆包 passport 扫码登录
│   ├── models/              # GORM 数据模型
│   └── Dockerfile
├── frontend/                # Vue 前端
│   ├── src/views/           # 页面（含 TTSGenerate.vue / Settings.vue）
│   ├── src/stores/site.js   # 站点品牌（名称/副标题/Logo）响应式状态
│   ├── src/services/api.js  # API 封装
│   ├── nginx.conf           # 容器内 Nginx 配置
│   └── Dockerfile
├── browser-login/           # 可选：Playwright 扫码登录 sidecar
│   ├── server.js
│   └── Dockerfile
├── docs/                    # 技术文档
├── data/                    # 运行时数据（默认挂载 ./data，已被 .gitignore 忽略）
└── docker-compose.yml
```

## 数据持久化

数据默认保存在 `./data`（容器内 `/app/data`）：

| 路径 | 内容 |
|---|---|
| `data/listenbook.db` | SQLite 数据库（专辑、章节、播放进度、TTS 任务） |
| `data/covers/` | 封面图片 |
| `data/audio/` | 音频文件 |
| `data/doubao_cookie.txt` | 豆包 Cookie（仅当使用豆包引擎时存在） |

备份示例：

```bash
tar -czf listenbook-data-$(date +%Y%m%d).tar.gz ./data
```

## 使用说明

### 后台管理

1. 打开 <http://localhost:8080/admin>，输入 `ADMIN_PASSWORD`
2. 「专辑管理」→ 新建专辑（可上传封面）
3. 进入专辑「章节」→ 上传音频或使用 TTS 生成
4. 「TTS 制作」→ 选择引擎与音色 → 输入文本 → 生成章节

### 播放器

首页选专辑 → 点章节播放，进度自动保存，支持跨设备续播。

### 下载

专辑详情页可打包下载整本音频（ZIP）。

## 鉴权与安全

### 登录凭证

`POST /api/auth` 用管理密码换取 **HMAC 会话令牌**（`<exp>.<sig>`，默认 30 天有效），前端只在 `localStorage` 里保存该令牌，不再保存管理密码本身。

- 令牌签名密钥由 `ADMIN_PASSWORD` 派生：改密码 = 所有旧令牌立即失效
- `POST /api/auth/renew`（需带令牌）可在到期前换发新令牌
- 兼容旧调用方（browser-login sidecar、curl 脚本）：仍接受把管理密码直接当 Bearer Token，比较使用常量时间算法

### 其他防护

- 登录限流：同一 IP 1 分钟内失败 5 次锁定 5 分钟，返回 `Retry-After`
- `X-Forwarded-For` 仅在 `TRUSTED_PROXIES` 网段内被采信，避免伪造来源绕过限流
- 上传校验：扩展名白名单 + 文件头魔数 + 大小上限（封面 10MB / 音频 500MB）
- 搜索关键词做 LIKE 通配符转义并限制返回条数
- SQLite 使用 WAL + busy_timeout；章节/进度删除在事务内完成，避免孤儿数据
- 数据库/音频/Cookie 等运行时数据默认不纳入版本控制（见 `.gitignore`）
- MiMo API Key 只从环境变量读取，不会写入日志
- 建议在反向代理层启用 HTTPS，并限制 `/admin` 的来源 IP

## 常见问题

**部署后页面还是旧版本**：`listenbook-frontend/backend:latest` 是构建结果的快照，磁盘产物更新后必须重建镜像，只 `docker compose restart` 或面板里“重新部署”会继续用旧镜像。用 `./deploy.sh build` 重新编译并重建，再用 `./deploy.sh verify` 做三方比对（磁盘产物 / 镜像 / 运行容器）。

**前端 403 Forbidden**：镜像构建时 `COPY dist` 后权限不足，Dockerfile 中已包含 `chmod -R a+rX /usr/share/nginx/html`。

**豆包直连报 710020202 / 710012001**：前者多为 WebSocket 参数与豆包当前协议不一致，后者是 Cookie 过期，重新扫码即可。

**容器内代理变量干扰出网**：若宿主机 Docker daemon 注入了 `HTTP_PROXY`，容器内 `127.0.0.1` 代理不可达，可在 compose 中显式把 `HTTP_PROXY/HTTPS_PROXY` 置空。

**如何确认服务健康**：`GET /health` 返回 `{status, database, doubao_ready, browser_qr}`，数据库不可用时 `status` 变为 `degraded`。

## License

MIT，详见 [LICENSE](LICENSE)。
