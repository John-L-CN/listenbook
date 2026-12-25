# ListenBook · 家庭有声绘本与故事播放器

> 把家里买来的纸质绘本，几分钟变成带感情、有情境、随时随地都能听的专属有声书库。

---

## 为什么做这个项目（初衷）

孩子慢慢长大，每天都要缠着讲好多本绘本，从早讲到晚真是讲得口干舌燥。后来发现孩子平时特别喜欢和豆包聊天，我就在想：**干脆让豆包来给她讲绘本吧！**

试着把绘本拍成 PDF 整理成讲读稿，再合成声音放给孩子听，结果**效果出奇地好，孩子非常喜欢**，甚至比我自己念得还入戏。为了让全家人随时能听、能管理书库，还能导出给点读笔或接上小智 AI，就顺手写了这个自托管有声绘本系统 **ListenBook**。

整套流程里，**唯一需要人动手操作的，基本只有「用夸克把绘本扫描成 PDF，上传到软件」**，剩下的交给模型和程序自己跑完。

---

## 整体流程一览

```text
  纸质绘本
     │
     ▼  (唯一人工步骤：手机拍照扫一扫)
  夸克扫描成 PDF ──▶ 上传到 ListenBook（或直接粘贴讲读稿）
     │
     ├── 路线 A【全自动 · 超低成本】
     │   软件内置大模型读图 + 抽字（实测 DeepSeek v4.1flash 闲时约 4 分钱/本）
     │
     └── 路线 B【0 元白嫖 · 一分钱不花】
         把 PDF + 提示词发给豆包，把豆包回复粘贴回软件
     │
     ▼  (自动补全「XX 说：……」对话归属)
  TTS 语音合成（自动智能分段 + 并发合成 + 合并生成专辑章节）
     │
     ├── 豆包 TTS（逆向直连 · 强烈推荐）：自带感情和情境，孩子超爱听
     └── MiMo TTS 2.5（免费 / 官方 API）：免 Cookie 维护，支持音色设计
     │
     ▼
  三种日常听书方式
     ├── ① 手机打开浏览器访问 NAS 直接播放（支持进度续播）
     ├── ② 一键打包下载音频，做成点读贴让孩子自己点读
     └── ③ 对接小智 AI 的 MCP，直接语音唤醒小智来播放
```

---

## 快速开始：两种运行方式

你可以按自己的设备情况任选一种，数据格式完全一致，日后随时迁移。

### 方式一：单文件本机运行（无需 NAS / Docker）

适合想先在电脑上尝鲜、或者家里没有 NAS 的同学：

1. 直接运行对应平台的单文件便携版 / 桌面客户端（Windows 便携 `.exe` 或安装包、Linux `AppImage` / `.deb`、macOS `.dmg`），双击即可启动，内置 Go 后端与前端页面，数据全存在本地：
   - **Windows**：`%APPDATA%\ListenBook\data`
   - **macOS**：`~/Library/Application Support/ListenBook/data`
   - **Linux**：`~/.config/ListenBook/data`
2. 首次启动的默认访问密码是 `listenbook`，登录后可在「系统设置 → 访问控制」里改成自己的密码；桌面端只在本机运行，也可以直接关闭访问密码，之后打开即进后台（忘记密码时用环境变量 `ACCESS_PASSWORD_RESET=1` 启动一次即可重置）。
3. **跨设备迁移**：以后买了 NAS，只要把本地的 `data/` 文件夹完整拷贝到 NAS 挂载目录，Docker 版立刻无缝接管所有专辑、章节和进度。
4. **从源码打包桌面端**：执行 `cd desktop && npm install && npm run build`（或通过 `.github/workflows/desktop-build.yml` 三平台构建），详细说明见 [desktop/README.md](desktop/README.md)。

> **小提示**：如果在纯本机环境直接使用软件内置的「PDF 自动讲读」，系统需可用 `poppler` 工具（`pdftotext` / `pdftoppm`）；如果走下面介绍的「**0 元白嫖方案**」直接把豆包的讲读稿粘贴进来，则无需任何额外系统依赖。

### 方式二：Docker Compose 部署到 NAS（推荐，多设备共享）

部署在飞牛 fnOS / 群晖 / 威联通或任意 Linux 服务器上，手机、平板、电脑、点读制作与小智 AI 全部共用同一个书库：

```bash
git clone https://github.com/John-L-CN/listenbook.git
cd listenbook
cp .env.example .env        # 可选：用 ADMIN_PASSWORD 指定首次初始化的访问密码
docker compose up -d --build
```

部署完成后在浏览器打开：

- **前台听书页**：`http://<你的NAS_IP>:8080`
- **后台管理入口**：`http://<你的NAS_IP>:8080/admin`（初始密码为 `.env` 的 `ADMIN_PASSWORD`，未设置则是默认密码 `listenbook`；登录后可在「系统设置 → 访问控制」修改或关闭）
- **后端 API**：`http://<你的NAS_IP>:3002/api`

> **说明**：`backend/Dockerfile` 已内置 `poppler-utils`，部署后即可直接使用 PDF 上传解析；若需要使用豆包「浏览器扫码登录」功能，可在 `.env` 启用 `BROWSER_QR_URL=http://browser-login:8099` 并用下方命令带上 Playwright sidecar 启动：
>
> ```bash
> docker compose --profile browser up -d --build
> ```

---

## 保姆级使用教程：把一本绘本变成有声书

### 第 1 步：用夸克把绘本扫成 PDF（唯一需要动手的环节）

1. 打开手机上的**夸克 App**（扫描王 / 文档扫描功能）。
2. 把绘本摊平，一页一页拍下来（尽量把页面边框和画面文字都拍清楚，歪斜会自动矫正）。
3. 导出为 **PDF 文件**，发送到电脑或直接在手机浏览器打开 ListenBook 后台准备上传。

### 第 2 步：PDF 转成讲读稿（两条路线任选）

绘本里很多对话气泡没有写明是谁在说话，直接拿普通 OCR 文字去朗读会念得很干瘪混乱。ListenBook 会让大模型同时“看图 + 读字”，把故事重新组织成带「**XX 说：……**」且口语生动、适合给孩子听的讲读稿。

#### 路线 A：软件内置自动解析（省事 · 实测极低成本）

1. 登录后台 → 点击「**系统设置**」→ 找到「**绘本 PDF 讲读大模型**」卡片，选择「**模型渠道**」：
   - **OpenAI 兼容 API（默认）**：
     - **端点（Base URL）**：任意兼容 OpenAI `/chat/completions` 的接口地址（例如小米 MiMo、DeepSeek 或其他多模态平台）。
     - **模型名称** & **API Key**：填好你使用的模型与 Key（如果端点复用 MiMo，API Key 留空即可自动复用 MiMo Key）。
     - **使用页面图片理解**：建议开启（绘本一半故事都在画面上），页面图片上限默认 20 页（1~60 可调）。
   - **豆包网页版（逆向，`doubao_web`）**：免 API Key，用豆包登录 Cookie 调用网页对话：
     - **模型档位**：`doubao-fast`（默认极速）/ `doubao-turbo` / `doubao-pro` / `doubao-lite` / `doubao-auto` / `doubao-think`（深度思考）。
     - **Cookie**：留空自动复用「豆包 TTS」已保存的登录 Cookie；也可单独粘贴含 `sessionid` 的 Cookie（保存时自动清洗校验）。
     - **PDF 直传读图**：讲读时会通过 ImageX 五步链路把 PDF 作为附件直接上传给豆包（桌面身份免 `a_bogus`），由豆包服务端同时解析文字与页面图画——**无文字层的纯图画 PDF 绘本也能讲**；不依赖本地抽字或页面渲染。注意每次会在豆包网页侧栏新建一条会话。
   - **DeepSeek 网页版（逆向，`deepseek_web`）**：免 API Key，用网页登录的 `userToken` 调用：
     - 在 <https://chat.deepseek.com> 登录后 F12 Console 执行 `copy(localStorage.userToken)`，粘贴整段 JSON 或 value 均可（自动提取规范化）。
     - 可单独开关「深度思考」与「联网搜索」（讲读绘本默认关闭联网搜索）。同样仅传纯文本。
   - 点「**保存讲读配置**」→ 点「**测试连接**」确认返回正常。
2. **实测成本参考**：作者实测接入 **DeepSeek v4.1flash**，在**闲时时段**完整解析一本绘本，费用大约只要 **4 分钱左右**，几乎可以忽略不计。
3. 回到顶部导航「**TTS 制作**」，在「**绘本 PDF 智能讲读**」里选中夸克扫出来的 PDF，点击「**解析并生成讲读稿**」：
   - 后端会自动抽取 PDF 文字并用 `pdftoppm` 渲染页面图一起发给大模型（几十页绘本通常 1~3 分钟完成）。
   - 生成的讲读稿会自动填入下方「**故事文本**」框，你可以直接合成，也可以顺手微调几句语气。

#### 路线 B：0 元白嫖方案（一分钱也不花）

如果你不想配置任何大模型 API，也不想花那 4 分钱：

1. 直接打开 **豆包 App 或网页版**（<https://www.doubao.com>）。
2. 把夸克扫出来的 **PDF 文件** 发给豆包，并附上下面这段提示词（软件内置同款默认提示词）：

```text
完整的讲一下这个绘本，讲给孩子听，绘本里好多话没有写是谁说的，要加上xx说：。
```

3. 等豆包输出完整故事后，一键复制，粘贴到 ListenBook「**TTS 制作**」页面的「**故事文本**」输入框里即可。

### 第 3 步：选择 TTS 引擎合成有声书

在「**TTS 制作**」页面填好 **章节标题** 与 **目标专辑**（支持选已有专辑 / 新建专辑 / 按章节标题自动创建专辑），然后选择下面任意一种 TTS 引擎：

#### 1. 豆包 TTS（逆向直连）—— 🌟 强烈推荐！

- **为什么强烈推荐**：免费，内置 **29 个中文音色**（默认「温柔桃子（升级版）」，还有磁性俊宇、阳光甜妹、邻家女孩/男孩等），**合成出来的声音自带感情、语调起伏和情境感**，讲角色对话时就像真人在绘声绘色地哄娃，孩子接受度极高！
- **长文本处理**：单次直连合成约 800 字安全上限，ListenBook 会自动按段落与句子智能分段、并发合成并无缝拼接成一整章音频，还支持调节语速（`0.5x ~ 2.0x`）。
- **如何获取豆包 Cookie**（三选一，有效期约 30 天）：
  1. **浏览器扫码（最稳，需启用 `browser-login` sidecar）**：点页面上的「**浏览器扫码**」，服务器后台真实 Chromium 打开登录二维码，手机抖音/豆包扫一下自动回写 Cookie，可绕过纯 HTTP 客户端的 `2046` 风控。
  2. **扫码获取**：直接点「**扫码获取**」用手机扫描二维码（部分网络环境若遇 `2046` 安全验证提示，可改用方式 1 或方式 3）。
  3. **手动设置**：电脑浏览器打开 <https://www.doubao.com> 登录 → 按 `F12` 打开开发者工具 → Network → 刷新后点击任意请求 → 复制请求头里的完整 `Cookie` 值 → 粘贴进面板保存，点「**验证**」确认显示有效即可。

> 更多协议细节与扫码排障见 [docs/豆包TTS与扫码登录.md](docs/豆包TTS与扫码登录.md)。

#### 2. MiMo TTS 2.5（官方 API / 免费额度）

- **特点**：走官方接口，**免维护 Cookie 过期问题**，单次最长支持 5000 字。
- **两种模式**：
  - **MiMo TTS 2.5（预置音色）**：内置 冰糖、茉莉、苏打、白桦 等中英文音色，支持自然语言风格指令（如“用温柔轻柔的声音，语速缓慢”）。
  - **MiMo TTS 2.5（音色设计）**：直接用自然语言描述你想要的音色（年龄、性别、嗓音质感、语气节奏），定制专属讲故事声线。
- **使用方式**：TTS 页面自带 MiMo 开放平台入口链接，申请 API Key 后直接粘贴保存并点「验证」即可使用（与「系统设置」共享同一份持久化配置）。

选好引擎与音色后点击「**开始生成语音**」，任务会在后台异步跑，你可以放心离开页面，随时在下方「**历史任务**」里查看分段进度与详细日志。

### 第 4 步：整理书库与个性化站点

- **专辑与章节管理**：进入「**后台管理 → 专辑管理**」可新建专辑、上传封面图、批量上传已有音频文件，还能在「章节管理」里按住左侧手柄拖拽调整章节顺序。
- **自定义站点品牌**：在「**后台管理 → 系统设置**」里可以修改网站名称、副标题和站点 Logo（支持上传 png/jpg/webp/gif/svg），打造专属的家庭有声书站。

---

## 三大日常使用场景

做好绘本音频之后，我家平时主要通过以下三种方式给孩子听：

### 场景一：手机访问 NAS 直接播放

- 前端采用极简自适应设计（支持浅色/深色模式切换，手机端与桌面端体验一致）。
- 孩子或者家长用手机打开 NAS 地址（局域网直连或配合反向代理外网访问），支持关键词搜索、点击播放整本专辑。
- **自动续播**：内置播放器会自动把播放进度持久化到数据库，首页还会展示「**继续收听**」卡片，客厅平板听到一半，卧室手机打开接着听。

### 场景二：导出音频做成点读贴，让孩子自己点读

不想让娃一直盯着手机/平板屏幕？把生成好的绘本做成物理点读贴最省心：

1. 在「**首页**」登录后台管理后进入任意绘本专辑详情页。
2. 支持 **单章下载**、**批量选择下载**，或直接点击「**下载全部**」把整本有声书一键打包导出为 ZIP 压缩包。
3. 解压后按编号拷入点读笔音频目录，把点读笔贴纸贴在对应纸质绘本封面上——**孩子自己拿点读笔一戳就能听，护眼又彻底解放家长嗓子**。

### 场景三：接入小智 AI 的 MCP，直接语音唤醒播放

如果你家里也有在玩 **小智 AI**，可以把部署在 NAS 上的 ListenBook 接入小智 AI 的 **MCP 服务**。孩子不用拿手机、也不用找点读笔，直接喊一声：

> “小智，帮我讲一下《小猪佩奇下雪了》绘本！”

即可通过 MCP 搜索书库并播放对应的绘本音频。ListenBook 现已**内置完整 MCP 服务与精简播放接口**，支持三种接入方式：

1. **方式一：小智官方云端 WSS 直连（推荐，零额外脚本）**
   - 登录「**后台管理 → 系统设置**」→ 找到「**小智 AI / MCP 接入**」卡片。
   - 从小智控制台（`xiaozhi.me`）对应智能体「配置角色 → MCP 接入点」复制 `wss://api.xiaozhi.me/mcp/?token=...` 并保存。
   - 建议同步填写「**对外访问地址（Public Base URL）**」（如 `http://192.168.1.15:8080` 或反代域名 `https://book.example.com`），确保生成的音频直链完整可用。
   - 后端会直接与小智云端维护 WSS 长连接（自动心跳与断线重连），无需额外启动 `mcp_pipe.py`。
2. **方式二：Streamable HTTP MCP（`POST /mcp`）**
   - 适用于自建 `xiaozhi-esp32-server` 或其他支持 Streamable HTTP 的 MCP 客户端与网关。
   - 同时支持标准 `resource_link`（`resource://read_from_http`）+ `resources/read` 分页流式读取本地音频，也支持直接返回音频直链。
3. **方式三：精简公开播放 HTTP API（`/api/open/*`）**
   - 适合自建桥接脚本、Home Assistant 或自动化流程直接调用：

| 接口 | 方法 | 用途 |
|---|---|---|
| `/api/open/books` | `GET` | 获取全部绘本专辑列表（支持 `?q=` 与 `?limit=`） |
| `/api/open/books/:id` | `GET` | 获取指定专辑详情与全部章节目录 |
| `/api/open/search?q=<关键词>` | `GET` | 按绘本名或故事名智能检索专辑与章节 |
| `/api/open/play?q=<关键词>` | `GET` | 一站式解析播放目标（支持 `q`、`album_id`、`chapter_id`、`album`、`chapter`、`index`、`random=1`、`resume=1`） |
| `/api/open/chapters/:id` | `GET` | 获取单个章节详情与上下集信息 |
| `/api/open/chapters/:id/stream` | `GET` / `HEAD` | 绘本音频流式直链（支持 HTTP `Range` 断点续传） |
| `/api/open/chapters/:id/progress` | `POST` | 上报当前章节播放进度秒数（`{"progress": 120}`） |

**内置 6 个 MCP 工具**：
- `list_books`：列出书库中的全部绘本专辑
- `search_books`：按绘本名称、故事标题或组合词搜索
- `get_book_chapters`：获取指定专辑下的全部章节列表
- `play_book`：检索并准备播放绘本（支持「专辑+章节」连读、按集数、续播、随机）
- `next_chapter`：切换到同一绘本的下一集或上一集
- `update_play_progress`：保存当前章节播放秒数进度

> **可选鉴权与安全**：在「系统设置 → MCP 专用 Token」可一键生成或清空访问令牌（也可通过环境变量 `MCP_TOKEN` 兜底）。留空时 `/mcp` 与 `/api/open/*` 免鉴权只读；配置后须携带 `Authorization: Bearer <token>`、`X-MCP-Token: <token>` 或 `?token=<token>`，且与后台访问密码严格隔离。`resources/read` 仅读取本地已入库绘本音频，拒绝外链与路径穿越。

---

## 进阶参考：配置、备份与排障

### 环境变量与运行时配置

启动参数通过环境变量配置（完整模板见 [.env.example](.env.example)）；而站点品牌、MiMo Key、讲读大模型端点/模型/Key/提示词等业务配置统一在「**后台管理 → 系统设置**」修改，保存在 SQLite 的 `settings` 表中，改完立即生效无需重启。

| 变量 | 必填 | 说明 |
|---|---|---|
| `ADMIN_PASSWORD` | 否 | 后台访问密码的「首次初始化」值；留空则初始密码为默认的 `listenbook`。之后请在「系统设置 → 访问控制」修改或关闭，环境变量不会覆盖后台已保存的密码 |
| `ACCESS_PASSWORD_RESET` | 否 | 设为 `1` 启动一次，把访问密码重置为默认密码 `listenbook`（忘记密码时用） |
| `MIMO_API_KEY` | 否 | MiMo TTS API Key 的环境变量兜底；推荐直接在页面里填写 |
| `DOUBAO_COOKIE` | 否 | 豆包网页登录 Cookie 兜底；页面扫码或粘贴后会持久化到 `data/doubao_cookie.txt` |
| `CORS_ORIGINS` | 否 | 允许的跨域来源（逗号分隔），配置公网反向代理域名时建议显式填写 |
| `BROWSER_QR_URL` | 否 | 浏览器扫码 sidecar 地址（如 `http://browser-login:8099`），配置后才显示「浏览器扫码」按钮 |
| `TTS_MAX_TASKS` | 否 | 同时执行的 TTS 任务并发数，默认 `2`（范围 `1~8`） |
| `MCP_TOKEN` | 否 | MCP 与 `/api/open/*` 的专用访问令牌兜底（留空免鉴权，也可在系统设置页生成） |
| `PUBLIC_BASE_URL` | 否 | 对外访问根地址（用于生成音频直链，如 `https://book.example.com`） |
| `XIAOZHI_MCP_ENDPOINT` | 否 | 小智官方控制台 WSS MCP 接入点兜底（也可在系统设置页填写） |
| `TRUSTED_PROXIES` | 否 | 受信反代网段，默认 `127.0.0.1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16` |
| `SQL_LOG_LEVEL` | 否 | GORM 日志级别：`info` / `warn` / `error` / `silent` |
| `DOUBAO_DEBUG` | 否 | 设为 `1` 打印豆包 WebSocket 逐帧日志（排障用，平时保持 `0`） |
| `PORT` / `GIN_MODE` | 否 | 后端端口（默认 `3000`）与 Gin 运行模式（默认 `release`） |

### 数据目录与备份

所有运行时数据默认保存在 `./data`（容器内挂载为 `/app/data`）：

| 路径 | 内容 |
|---|---|
| `data/listenbook.db` | SQLite 数据库（专辑、章节、播放进度、TTS 任务、系统设置） |
| `data/covers/` | 专辑封面图 |
| `data/audio/` | 音频文件 |
| `data/branding/` | 自定义站点 Logo |
| `data/doubao_cookie.txt` | 豆包网页 Cookie（使用豆包引擎时自动生成） |

一键备份命令：

```bash
tar -czf listenbook-data-$(date +%Y%m%d).tar.gz ./data
```

### 访问密码（后台登录）

后台管理页（`/admin`）的登录口令保存在 SQLite 的 `settings` 表中（bcrypt 哈希，不落明文），
可以在「**系统设置 → 访问控制**」里随时修改或关闭，不需要改 `.env`，也不用重启容器。

**首次登录**

- 数据库里还没有访问密码时，优先用环境变量 `ADMIN_PASSWORD` 作为初始密码；没有设置则用内置默认密码 `listenbook`。
- 只要还在用默认密码，登录页会直接提示默认密码，设置页的状态栏也会标红提醒尽快修改。
- 环境变量只负责「第一次初始化」：之后以设置页保存的密码为准，重启容器不会把密码覆盖回去。

**修改 / 关闭**

1. 登录后台，进入「系统设置 → 访问控制」。
2. **改密码**：输入当前密码 + 新密码（至少 4 位，需二次确认）。保存后其它设备上的旧登录立即失效，当前页面自动换发新登录，不会掉线。
3. **关闭访问密码**：把开关拨到「已关闭」并输入当前密码确认。关闭后后台接口不再要求登录，适合 Electron 桌面端、只在局域网自用、或前面已有反向代理鉴权的场景。
4. **重新开启**：把开关拨回「已开启」，必须同时设置一个新密码。

> 关闭访问密码 = 任何能访问到本站端口的人都能直接进入后台。公网暴露时请保持开启。

**桌面端（Electron）**

桌面端只监听 `127.0.0.1`，默认密码同样是 `listenbook`，且不再生成随机密码文件。本机自用可以直接在「访问控制」里关闭密码，之后打开应用就是后台；菜单「帮助 → 访问密码在哪里设置？」也能看到说明。

**忘记密码**

任选一种方式重置为默认密码 `listenbook`，然后登录设置页改成自己的密码：

```bash
# 方式 A：让服务用「重置」模式启动一次（改完记得删掉这行再启动）
#   在 docker-compose.yml 的 backend.environment 里临时加：
#   - ACCESS_PASSWORD_RESET=1
docker compose up -d backend
# 然后删掉该环境变量，再次 docker compose up -d backend

# 方式 B：先停服务，清掉数据库里的访问密码记录（宿主机需装 sqlite3）
docker compose stop backend
sqlite3 data/listenbook.db "delete from settings where key like 'access_password_%';"
docker compose up -d backend   # 重启后按「ADMIN_PASSWORD > listenbook」重新初始化
```

桌面端 / 单文件版：以 `ACCESS_PASSWORD_RESET=1` 作为环境变量启动一次应用即可（Windows 可在启动前 `set ACCESS_PASSWORD_RESET=1`）。

**升级说明**

从旧版本升级时，如果数据库里还没有访问密码，会用现有的 `ADMIN_PASSWORD` 初始化，密码保持不变；从没设置过环境变量的实例，升级后第一次登录密码就是 `listenbook`。

**接口速查**

| 接口 | 方法 | 鉴权 | 说明 |
|---|---|---|---|
| `/api/auth` | `POST` | 无 | 用访问密码换取 30 天会话令牌；访问密码已关闭时直接返回令牌 |
| `/api/auth/status` | `GET` | 无 | 返回 `password_required` / `password_is_default` / `default_password`，前端据此决定是否弹登录页 |
| `/api/auth/access-password` | `POST` | 需要 | 修改密码或开关访问密码；关闭状态下本机可直接调用，重新开启必须带 `new_password` |
| `/api/auth/renew` | `POST` | 需要 | 续期会话令牌 |

### 鉴权与安全机制

- **访问密码**：存于 SQLite `settings` 表（bcrypt 哈希，不落明文），可在「系统设置 → 访问控制」修改或关闭，详见上一节 [访问密码（后台登录）](#访问密码后台登录)。
- **会话令牌**：`POST /api/auth` 用访问密码换取 30 天有效的 HMAC 会话令牌（改密码、开关访问密码都会让旧令牌全量失效），支持 `POST /api/auth/renew` 续期；`GET /api/auth/status` 公开返回是否需要登录，供前端决定是否弹登录页。
- **防护策略**：同一 IP 1 分钟登录失败 5 次锁定 5 分钟；上传接口校验扩展名白名单 + 文件头魔数 + 大小上限（封面 10MB / 音频 500MB / PDF 60MB）；SQLite 开启 WAL 与 `busy_timeout`。
- **公网部署建议**：建议在反向代理层开启 HTTPS，并按需限制 `/admin` 来源访问。

### 常见问题（FAQ）

- **豆包 TTS 报错 `710012001 登录已过期`**：Cookie 约 30 天有效期，过期后在页面重新扫码或粘贴新 Cookie 即可。
- **豆包「扫码获取」报错 `2046 为保证账号安全，暂不支持此操作`**：纯 HTTP 客户端无浏览器指纹触发风控所致，可改用「浏览器扫码」（需启动 `browser-login` sidecar）或浏览器登录 `www.doubao.com` 后手动粘贴 Cookie。
- **豆包直连报错 `710020202`**：多为 Cookie 与当前出口 IP 不匹配或 WebSocket 协议参数更新，可在部署网络环境下重新获取 Cookie 或对照 [docs/豆包TTS与扫码登录.md](docs/豆包TTS与扫码登录.md) 排查。
- **本地开发或更新代码后页面还是旧版本**：Docker 镜像是构建产物快照，需重建镜像并重启，可执行 `./deploy.sh build` 再用 `./deploy.sh verify` 验证磁盘产物、镜像和运行容器三方一致。
- **容器内代理环境变量干扰出网**：若宿主机给 Docker 注入了指向 `127.0.0.1` 的 `HTTP_PROXY`，会导致容器内连不上外网，请在 compose 中显式清空 `HTTP_PROXY` / `HTTPS_PROXY`。
- **如何查看服务健康状态**：请求 `GET /health`，正常返回 `status: "ok"` 以及 `database`、`doubao_ready`、`browser_qr`、`xiaozhi_mcp` 状态。

### 技术栈与本地开发

| 模块 | 技术栈 |
|---|---|
| 前端 | Vue 3、Vite、Vue Router、Tailwind CSS、Axios、Howler.js |
| 后端 | Go、Gin、GORM + SQLite、gorilla/websocket（豆包直连）、poppler-utils（PDF 解析） |
| 可选 sidecar | Node.js + Playwright（真实 Chromium 扫码登录） |

```bash
# 本地启动后端（默认 3000 端口）
cd backend && go mod download && go run .

# 本地启动前端（默认 5173 端口，代理到 3000）
cd frontend && npm install && npm run dev
```

<details>
<summary>点击展开：仓库目录结构</summary>

```text
listenbook/
├── backend/                 # Go 后端（路由、TTS 调度、PDF 讲读、设置中心）
│   ├── doubao/              # 豆包 TTS WebSocket 直连与扫码登录
│   ├── models/              # GORM 数据模型
│   └── Dockerfile
├── frontend/                # Vue 3 前端与 Nginx 容器配置
├── desktop/                 # Electron 桌面端：内置 Go 后端 + 前端产物（无需 NAS）
├── browser-login/           # 可选：Playwright 真实浏览器扫码 sidecar
├── docs/                    # 技术细节文档
├── THIRD_PARTY_NOTICES.md   # 第三方代码与出处说明
├── .github/workflows/       # GitHub Actions 桌面端三平台构建流水线
├── deploy.sh                # 一键构建部署与三方版本一致性校验脚本
├── .env.example             # 环境变量模板
└── docker-compose.yml
```

</details>

## 第三方代码与出处说明

- **当前豆包 TTS 直连**：`backend/doubao/tts.go` 的 WebSocket 协议实现参考并改写自 [callmerio/doubao-tts](https://github.com/callmerio/doubao-tts)（commit `a525dd283ca52f4ab92685c9641dd24e6eec7ec2`，Python）。该仓库未提供 LICENSE 文件，未声明许可证。扫码登录（`backend/doubao/qrLogin.go`）与浏览器扫码 sidecar（`browser-login/`）是本项目针对当前豆包接口自行实现的逻辑。
- **豆包 / DeepSeek 网页版逆向 LLM**：`backend/llmreverse/` 移植改写自私有协议手册仓库 `John-L-CN/llm-web-reverse`（commit `c08f4f44`，MIT License）中的 Python 标准库示例（豆包 `/chat/completion` 桌面客户端身份参数与 SSE 解析、DeepSeek `DeepSeekHashV1` PoW 与 JSON-Patch SSE 解析），上游实现来自同作者的 `xiaozhi-speaker`（MIT，commit `8d42b575`）。
- **早期桥接方案（已弃用）**：项目早期通过 HTTP 桥接 **DoBao-TTS-Win v1.0.6** 调用豆包 TTS；该 Windows 工具来自 B 站 UP 主「夜雨扰心弦」，上游仓库为 [2532316972/DoBao-TTS](https://github.com/2532316972/DoBao-TTS)（ISC License）。后来改用上面的 GitHub 项目重写为 Go 直连，不再使用该桥接方案；旧副本及反混淆分析产物已从版本库移除。
- 完整出处、版本范围与许可证文本见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## License

MIT，详见 [LICENSE](LICENSE)。
