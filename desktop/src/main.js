'use strict'

// ListenBook 桌面端主进程：
// 1) 选一个本机回环端口，拉起内置的 Go 后端（静态前端也由后端同源托管）
// 2) 等 /health 就绪后创建窗口加载 http://127.0.0.1:<port>
// 3) 退出时优雅关闭后端；数据落在系统用户目录，和宿主机上的 NAS 部署互不影响

const { app, BrowserWindow, Menu, dialog, shell, ipcMain } = require('electron')
const path = require('node:path')
const fs = require('node:fs')
const net = require('node:net')
const http = require('node:http')
const crypto = require('node:crypto')
const { spawn } = require('node:child_process')

// 允许把用户数据放到自定义目录（便携版/自动化测试用），必须在 app ready 前设置
if (process.env.LISTENBOOK_USER_DATA) {
  app.setPath('userData', path.resolve(process.env.LISTENBOOK_USER_DATA))
}

const SELFTEST = process.argv.includes('--selftest')
const isDev = !app.isPackaged
const PREFERRED_PORT = 34110
const PORT_TRIES = 20

let mainWindow = null
let backend = null
let backendPort = 0
let backendExited = null
let quitting = false

// ---------- 路径 ----------

const appRoot = () => app.getPath('userData')
const dataDir = () => path.join(appRoot(), 'data')
const logsDir = () => path.join(appRoot(), 'logs')
const passwordFile = () => path.join(appRoot(), 'admin-password.txt')

// 打包后资源在 process.resourcesPath；开发态用 scripts/build.mjs 生成的 .stage
function resourceRoot() {
  return app.isPackaged ? process.resourcesPath : path.join(__dirname, '..', '.stage')
}
function backendBinary() {
  const exe = process.platform === 'win32' ? 'listenbook-backend.exe' : 'listenbook-backend'
  return path.join(resourceRoot(), 'backend', exe)
}
function webDir() {
  return path.join(resourceRoot(), 'web')
}
function bundledBinDir() {
  return path.join(resourceRoot(), 'bin')
}

// ---------- 密码 ----------

function ensureAdminPassword() {
  try {
    const saved = fs.readFileSync(passwordFile(), 'utf8').trim()
    if (saved) return saved
  } catch { /* 首次启动 */ }
  const pwd = crypto.randomBytes(15).toString('base64url')
  fs.writeFileSync(passwordFile(), pwd + '\n', { mode: 0o600 })
  return pwd
}

// ---------- 端口 ----------

function portFree(port) {
  return new Promise((resolve) => {
    const srv = net.createServer()
    srv.unref()
    srv.once('error', () => resolve(false))
    srv.listen(port, '127.0.0.1', () => srv.close(() => resolve(true)))
  })
}

// 端口尽量稳定：localStorage（登录令牌）是按 origin 隔离的，端口一变就要重新登录
async function pickPort() {
  for (let i = 0; i < PORT_TRIES; i++) {
    const port = PREFERRED_PORT + i
    if (await portFree(port)) return port
  }
  return new Promise((resolve, reject) => {
    const srv = net.createServer()
    srv.once('error', reject)
    srv.listen(0, '127.0.0.1', () => {
      const port = srv.address().port
      srv.close(() => resolve(port))
    })
  })
}

function healthOnce(port, timeout = 1200) {
  return new Promise((resolve) => {
    const req = http.get({ host: '127.0.0.1', port, path: '/health', timeout }, (res) => {
      let body = ''
      res.on('data', (c) => (body += c))
      res.on('end', () => {
        try { resolve({ ok: res.statusCode === 200, json: JSON.parse(body) }) }
        catch { resolve({ ok: res.statusCode === 200, json: null }) }
      })
    })
    req.on('timeout', () => req.destroy())
    req.on('error', () => resolve({ ok: false }))
  })
}

async function waitForBackend(port, deadlineMs = 45000) {
  const start = Date.now()
  while (Date.now() - start < deadlineMs) {
    if (backendExited) throw new Error(`后端已退出：${backendExited}`)
    const res = await healthOnce(port)
    if (res.ok && res.json && res.json.database !== false) return res.json
    await new Promise((r) => setTimeout(r, 350))
  }
  throw new Error(`后端在 ${Math.round(deadlineMs / 1000)}s 内未就绪`)
}

function tailLog(file, lines = 20) {
  try {
    return fs.readFileSync(file, 'utf8').trim().split('\n').slice(-lines).join('\n')
  } catch { return '(无日志)' }
}

// ---------- 后端进程 ----------

async function startBackend() {
  const bin = backendBinary()
  if (!fs.existsSync(bin)) {
    throw new Error(`未找到后端可执行文件：${bin}\n请先运行 npm run build（或 npm run dev）生成 .stage 目录`)
  }

  fs.mkdirSync(dataDir(), { recursive: true })
  fs.mkdirSync(logsDir(), { recursive: true })

  backendPort = await pickPort()
  const logPath = path.join(logsDir(), 'backend.log')
  const logStream = fs.createWriteStream(logPath, { flags: 'a' })

  const env = {
    ...process.env,
    PORT: String(backendPort),
    LISTEN_ADDR: '127.0.0.1',
    DATA_DIR: dataDir(),
    STATIC_DIR: webDir(),
    ADMIN_PASSWORD: ensureAdminPassword(),
    GIN_MODE: 'release',
    // 桌面端不跑 Playwright sidecar：扫码入口隐藏，改用页面内 HTTP 扫码/手动粘贴
    BROWSER_QR_URL: '',
    TTS_MAX_TASKS: process.env.TTS_MAX_TASKS || '2'
  }

  // 内置 poppler 等二进制（若打包时带了 bin/ 目录）：优先于系统 PATH
  const binDir = bundledBinDir()
  if (fs.existsSync(binDir)) {
    env.PATH = binDir + path.delimiter + (env.PATH || '')
  }

  const child = spawn(bin, [], {
    cwd: dataDir(),
    env,
    stdio: ['ignore', 'pipe', 'pipe'],
    windowsHide: true
  })
  backend = child
  backendExited = null

  child.stdout.on('data', (c) => logStream.write(c))
  child.stderr.on('data', (c) => logStream.write(c))
  child.on('exit', (code, signal) => {
    backendExited = signal ? `signal=${signal}` : `code=${code}`
    logStream.end()
    if (!quitting && mainWindow) {
      dialog.showMessageBox(mainWindow, {
        type: 'error',
        title: 'ListenBook 后端已退出',
        message: `后台服务意外退出（${backendExited}）`,
        detail: `日志：${logPath}\n\n最近输出：\n${tailLog(logPath)}`,
        buttons: ['退出']
      }).finally(() => quitApp())
    }
  })

  const health = await waitForBackend(backendPort)
  return health
}

function stopBackend() {
  if (!backend || backend.killed) return Promise.resolve()
  return new Promise((resolve) => {
    const child = backend
    const timer = setTimeout(() => {
      try { child.kill('SIGKILL') } catch { /* 已退出 */ }
      resolve()
    }, 6000)
    child.once('exit', () => {
      clearTimeout(timer)
      resolve()
    })
    try { child.kill('SIGTERM') } catch { clearTimeout(timer); resolve() }
  })
}

// ---------- 窗口 ----------

function appUrl() {
  return `http://127.0.0.1:${backendPort}/`
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1360,
    height: 900,
    minWidth: 980,
    minHeight: 640,
    show: false,
    backgroundColor: '#0f0b18',
    title: 'ListenBook 有声书',
    icon: app.isPackaged ? undefined : path.join(__dirname, '..', 'build', 'icon.png'),
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      spellcheck: false
    }
  })

  mainWindow.once('ready-to-show', () => mainWindow.show())

  // 站外链接（MiMo 控制台等）交给系统浏览器，不在应用内开新窗口
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (/^https?:/i.test(url) && !url.startsWith(`http://127.0.0.1:${backendPort}`)) {
      shell.openExternal(url)
      return { action: 'deny' }
    }
    return { action: 'allow' }
  })
  mainWindow.webContents.on('will-navigate', (event, url) => {
    if (!url.startsWith(`http://127.0.0.1:${backendPort}`)) {
      event.preventDefault()
      if (/^https?:/i.test(url)) shell.openExternal(url)
    }
  })

  mainWindow.loadURL(appUrl())
  mainWindow.on('closed', () => { mainWindow = null })
  return mainWindow
}

function buildMenu() {
  const template = [
    {
      label: '文件',
      submenu: [
        {
          label: '打开数据目录',
          click: () => shell.openPath(dataDir())
        },
        {
          label: '查看后端日志',
          click: () => shell.openPath(path.join(logsDir(), 'backend.log'))
        },
        { type: 'separator' },
        { role: 'quit', label: '退出' }
      ]
    },
    {
      label: '编辑',
      submenu: [
        { role: 'undo', label: '撤销' },
        { role: 'redo', label: '重做' },
        { type: 'separator' },
        { role: 'cut', label: '剪切' },
        { role: 'copy', label: '复制' },
        { role: 'paste', label: '粘贴' },
        { role: 'selectAll', label: '全选' }
      ]
    },
    {
      label: '视图',
      submenu: [
        { role: 'reload', label: '刷新' },
        { role: 'togglefullscreen', label: '全屏' },
        ...(isDev ? [{ role: 'toggleDevTools', label: '开发者工具' }] : [])
      ]
    },
    {
      label: '帮助',
      submenu: [
        {
          label: '管理密码在哪里？',
          click: () => dialog.showMessageBox(mainWindow, {
            type: 'info',
            title: '管理密码',
            message: '首次启动时已自动生成管理密码并保存在本机。',
            detail: `${passwordFile()}\n\n登录后台时使用该密码；想自己设定密码，可直接编辑这个文件后重启应用。`,
            buttons: ['好']
          })
        },
        {
          label: `关于 ListenBook ${app.getVersion()}`,
          click: () => dialog.showMessageBox(mainWindow, {
            type: 'info',
            title: '关于',
            message: `ListenBook ${app.getVersion()}`,
            detail: `内置后端端口：${backendPort}\n数据目录：${dataDir()}\nElectron ${process.versions.electron}`,
            buttons: ['好']
          })
        }
      ]
    }
  ]
  Menu.setApplicationMenu(Menu.buildFromTemplate(template))
}

// ---------- 启动 / 退出 ----------

function quitApp() {
  if (quitting) return
  quitting = true
  stopBackend().finally(() => app.quit())
}

app.on('before-quit', (event) => {
  if (quitting) return
  event.preventDefault()
  quitApp()
})

async function boot() {
  try {
    const health = await startBackend()
    if (SELFTEST) {
      console.log('SELFTEST_HEALTH ' + JSON.stringify(health))
    }
    buildMenu()
    const win = createWindow()
    const shotArg = process.argv.find((a) => a.startsWith('--screenshot='))
    if (shotArg) {
      const shotPath = path.resolve(shotArg.split('=')[1])
      win.webContents.once('did-finish-load', async () => {
        await new Promise((r) => setTimeout(r, 1500))
        const image = await win.webContents.capturePage()
        fs.writeFileSync(shotPath, image.toPNG())
        console.log('SCREENSHOT ' + shotPath)
      })
    }
    if (SELFTEST) {
      win.webContents.once('did-finish-load', async () => {
        let code = 0
        try {
          const info = await win.webContents.executeJavaScript(`(async () => {
            const health = await fetch('/health').then(r => r.json())
            const api = await fetch('/api/').then(r => r.json())
            const site = await fetch('/api/site').then(r => r.json())
            return {
              url: location.href,
              title: document.title,
              mounted: !!(document.querySelector('#app') && document.querySelector('#app').children.length),
              health, api, site
            }
          })()`)
          console.log('SELFTEST_RESULT ' + JSON.stringify(info))
        } catch (e) {
          code = 1
          console.error('SELFTEST_FAIL ' + (e && e.stack || e))
        }
        quitting = true
        await stopBackend()
        app.exit(code)
      })
    }
  } catch (e) {
    console.error('启动失败：', e)
    if (SELFTEST) {
      app.exit(1)
      return
    }
    dialog.showErrorBox('ListenBook 启动失败', String(e && e.message || e))
    quitting = true
    await stopBackend()
    app.exit(1)
  }
}

if (!app.requestSingleInstanceLock()) {
  app.quit()
} else {
  app.on('second-instance', () => {
    if (mainWindow) {
      if (mainWindow.isMinimized()) mainWindow.restore()
      mainWindow.focus()
    }
  })
  app.whenReady().then(boot)
  app.on('window-all-closed', () => quitApp())
  app.on('activate', () => {
    if (!mainWindow) boot().catch((e) => console.error(e))
  })
}

ipcMain.handle('listenbook:info', () => ({
  version: app.getVersion(),
  port: backendPort,
  dataDir: dataDir(),
  logsDir: logsDir()
}))

ipcMain.handle('listenbook:open-path', (_e, target) => {
  const map = { data: dataDir(), logs: logsDir(), password: passwordFile() }
  const resolved = map[target]
  if (!resolved) return false
  shell.openPath(resolved)
  return true
})
