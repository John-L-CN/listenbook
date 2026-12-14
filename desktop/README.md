# ListenBook 桌面端（Electron）

![桌面端运行界面](docs/desktop-app.png)

给没有 NAS 的用户一个「下载即用」的 ListenBook：不需要 Docker、不需要命令行，
双击安装包就能管理/播放有声书，并把 TTS 有声书做在同一台电脑上。

## 架构

```
┌──────────────────── Electron 主进程 (Node) ────────────────────┐
│ 1. 选一个本机回环端口（34110 起，优先固定）                     │
│ 2. spawn 内置的 Go 后端：PORT / LISTEN_ADDR=127.0.0.1           │
│    DATA_DIR=<用户数据目录>/data  STATIC_DIR=<resources>/web     │
│ 3. 轮询 /health 就绪后开窗口，加载 http://127.0.0.1:<port>      │
│ 4. 退出时 SIGTERM 优雅关闭后端                                  │
└───────────────┬─────────────────────────────────────────────────┘
                │ 同源（无 CORS、无 nginx、只有一个进程对外）
        ┌───────▼────────┐
        │ Go + Gin + SQLite │  前端 Vue dist 由同一个进程托管
        └────────────────┘
```

关键点：**前端和后端同源**。所以桌面版不需要额外静态服务器，Cookie、localStorage、
Service Worker 的作用域稳定；音频 Range 请求由 Go 的 `http.ServeFile` 原生支持。

## 数据放在哪

| 平台 | 数据目录（`DATA_DIR`） | 访问密码 |
|---|---|---|
| Windows | `%APPDATA%\ListenBook\data` | 默认 `listenbook`，登录后在「系统设置 → 访问控制」修改/关闭 |
| macOS | `~/Library/Application Support/ListenBook/data` | 同上 |
| Linux | `~/.config/ListenBook/data` | 同上 |

- 首次启动的默认访问密码是 `listenbook`；登录后可在「系统设置 → 访问控制」里改密码，
  也可以直接关闭访问密码——桌面端只监听 `127.0.0.1`，本机自用可以免登录进后台。
- 忘记密码：退出应用，在终端用环境变量 `ACCESS_PASSWORD_RESET=1` 启动一次，密码即重置为默认值。
- 备份 = 复制整个 `data/` 目录（SQLite、音频、封面、品牌图、豆包 Cookie 都在里面）。
- 迁移到 NAS：把 `data/` 拷到 NAS 上挂载目录，Docker 版直接复用（schema 相同）。
- 可用环境变量 `LISTENBOOK_USER_DATA` 覆盖用户数据根目录（便携版/U 盘运行/自动化测试）。

## 开发

```bash
cd desktop
npm install                 # 首次：装 electron + electron-builder
npm run dev                 # 构建前端 dist + Go 后端到 .stage/，然后启动 Electron
```

`npm run dev` 每次都重新跑 `vite build` 与 `go build`，改完代码重启这条命令即可
（Electron 主进程改动需要重启，渲染层可在窗口里 Ctrl+R）。

调试自检（无显示器环境也能跑，用来验证「后端起来 + 页面挂载 + 接口同源」）：

```bash
xvfb-run -a node_modules/.bin/electron . --no-sandbox --selftest
# 输出 SELFTEST_HEALTH {...} / SELFTEST_RESULT {"title":...,"mounted":true,...}
```

## 打包

```bash
# 只准备 .stage，不打安装包
node scripts/build.mjs --dev

# 本机平台
npm run build            # 完整产物（Linux: AppImage + deb）
npm run build:dir        # 免安装目录，最快验证

# 指定平台（Go 后端纯 Go，可交叉编译）
npm run build:linux      # AppImage + deb
npm run build:win        # Windows：本机打 NSIS 安装包；Linux 交叉打 zip 绿色版
npm run build:mac        # 仅在 macOS 上可打 dmg
```

产物在 `desktop/release/`，命名 `ListenBook-<version>-<os>-<arch>.<ext>`。

三平台正式发版走 GitHub Actions（`.github/workflows/desktop-build.yml`）：
打 `desktop-v*` 标签或手动触发，`ubuntu-latest / windows-latest / macos-latest` 各自出安装包。

构建环境变量（可选）：

| 变量 | 作用 |
|---|---|
| `GO_BIN` | 指定 Go 可执行文件（默认依次找 `go`、常见安装路径） |
| `ELECTRON_MIRROR` | Electron 二进制镜像，如 `https://npmmirror.com/mirrors/electron/` |
| `ELECTRON_BUILDER_BINARIES_MIRROR` | electron-builder 工具镜像 |
| `CSC_IDENTITY_AUTO_DISCOVERY=false` | 不签名（CI 默认带上；正式分发再配证书） |

## 与 NAS/Docker 版的差异

| 能力 | Docker 版 | 桌面版 |
|---|---|---|
| 多设备访问同一库 | ✔ 局域网/公网 | ✘ 单机库（可用 `data/` 目录拷贝迁移） |
| 上传/播放/进度/TTS | ✔ | ✔ |
| 绘本 PDF 讲读 | ✔ 镜像内置 poppler | 需系统有 `pdftotext`/`pdftoppm`；或把 poppler 放到 `desktop/vendor/<platform>-<arch>/bin/`，构建时自动并入 `resources/bin` 并注入 PATH |
| 浏览器扫码登录（Playwright sidecar） | ✔ 可选 | ✘ 用页面内「HTTP 扫码」或「手动粘贴 Cookie」（后端已明确提示 2046 场景） |
| 端口暴露 | 容器映射 | 只绑 `127.0.0.1`，不监听局域网 |
| 后台访问 | 浏览器 `/admin` | 同一窗口（选「后台管理」），或系统浏览器打开 `http://127.0.0.1:34110/admin` |

## 代码签名与自动更新

- 当前未签名：Windows SmartScreen / macOS Gatekeeper 会提示「未知开发者」，用户需手动允许。
  正式分发需要 Windows 代码签名证书与 Apple Developer ID（`mac.notarize` 配置后即可）。
- 自动更新尚未接入；后续可用 `electron-updater` + GitHub Releases（`publish` 配置已预留 artifact 命名）。
