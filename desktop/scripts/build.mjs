#!/usr/bin/env node
// 构建流水线：前端 dist + Go 后端二进制 → .stage/ → electron-builder
// 用法：
//   node scripts/build.mjs --dev           只准备 .stage（供 npm run dev 直接跑 electron .）
//   node scripts/build.mjs --dir           打未压缩目录（最快验证）
//   node scripts/build.mjs --linux|--win|--mac [--arch=x64|arm64]

import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const desktopDir = path.resolve(here, '..')
const repoRoot = path.resolve(desktopDir, '..')
const stageDir = path.join(desktopDir, '.stage')
const args = process.argv.slice(2)
const has = (n) => args.includes(`--${n}`)
const argValue = (n, def) => {
  const hit = args.find((a) => a.startsWith(`--${n}=`))
  return hit ? hit.split('=')[1] : def
}

const devMode = has('dev')
const dirOnly = has('dir')
const hostPlatform = { linux: 'linux', win32: 'win', darwin: 'mac' }[process.platform]
const targetPlatform = has('win') ? 'win' : has('mac') ? 'mac' : has('linux') ? 'linux' : hostPlatform
const arch = argValue('arch', process.arch === 'arm64' ? 'arm64' : 'x64')
const goos = { linux: 'linux', win: 'windows', mac: 'darwin' }[targetPlatform]
const goarch = arch === 'arm64' ? 'arm64' : 'amd64'

function run(cmd, argv, opts = {}) {
  console.log(`\n$ ${cmd} ${argv.join(' ')}`)
  const useShell = process.platform === 'win32' && !path.basename(cmd).startsWith('go')
  const res = spawnSync(cmd, argv, { stdio: 'inherit', shell: useShell, ...opts })
  if (res.status !== 0) {
    console.error(`命令失败（${res.status}）：${cmd} ${argv.join(' ')}`)
    process.exit(res.status ?? 1)
  }
}

function hasGo() {
  for (const cand of [process.env.GO_BIN, 'go', '/usr/local/go/bin/go']) {
    if (!cand) continue
    const res = spawnSync(cand, ['version'], { encoding: 'utf8' })
    if (res.status === 0) return cand
  }
  console.error('未找到 Go 工具链：请安装 Go 1.25+ 或设置 GO_BIN 环境变量')
  process.exit(1)
}

// 1) 前端构建
const frontendDir = path.join(repoRoot, 'frontend')
if (!fs.existsSync(path.join(frontendDir, 'node_modules'))) {
  run('npm', ['install', '--no-audit', '--no-fund'], { cwd: frontendDir })
}
run('npm', ['run', 'build'], { cwd: frontendDir })

// 2) 后端编译（modernc sqlite 是纯 Go，可无 cgo 交叉编译）
const go = hasGo()
const binName = targetPlatform === 'win' ? 'listenbook-backend.exe' : 'listenbook-backend'
fs.rmSync(stageDir, { recursive: true, force: true })
fs.mkdirSync(path.join(stageDir, 'backend'), { recursive: true })
fs.mkdirSync(path.join(stageDir, 'web'), { recursive: true })

run(go, [
  'build',
  '-trimpath',
  '-ldflags', '-s -w',
  '-o', path.join(stageDir, 'backend', binName),
  '.'
], {
  cwd: path.join(repoRoot, 'backend'),
  env: {
    ...process.env,
    GOOS: goos,
    GOARCH: goarch,
    CGO_ENABLED: '0',
    GOCACHE: process.env.GOCACHE || path.join(desktopDir, '.gocache'),
    GOFLAGS: process.env.GOFLAGS || '-mod=mod'
  }
})

// 3) 前端产物放进 resources/web
fs.cpSync(path.join(frontendDir, 'dist'), path.join(stageDir, 'web'), { recursive: true })

// 3.5) 可选：desktop/vendor/<platform>-<arch>/bin 内放 poppler 等外部二进制（pdftotext/pdftoppm）
//      —— 存在则一起打进 resources/bin，桌面端启动时把它加到后端 PATH 最前面
const vendorBin = path.join(desktopDir, 'vendor', `${targetPlatform}-${arch}`, 'bin')
if (fs.existsSync(vendorBin)) {
  fs.cpSync(vendorBin, path.join(stageDir, 'bin'), { recursive: true })
  console.log(`已并入外部二进制：${vendorBin}`)
}

console.log(`\n.stage 就绪：${stageDir}（${targetPlatform}/${arch}）`)

if (devMode) process.exit(0)

// 4) electron-builder
const builderArgs = []
const crossWin = targetPlatform === 'win' && process.platform !== 'win32'
const wineAvailable = crossWin && spawnSync('wine', ['--version'], { encoding: 'utf8' }).status === 0
if (!dirOnly) {
  if (crossWin && !wineAvailable) {
    // Linux 上没 wine 时 NSIS/图标改写都跑不了，退化为绿色版 zip（解压即用）
    builderArgs.push('--win', 'zip', `--${arch}`, '--config.win.signAndEditExecutable=false')
    console.warn('[warn] 未安装 wine：Windows 产物退化为 zip 绿色版（NSIS 安装包请在 Windows runner 上构建）')
  } else {
    builderArgs.push(`--${targetPlatform}`, `--${arch}`)
  }
} else {
  builderArgs.push('--dir')
}

run(path.join(desktopDir, 'node_modules', '.bin', 'electron-builder'), builderArgs, {
  cwd: desktopDir,
  env: { ...process.env, CSC_IDENTITY_AUTO_DISCOVERY: 'false' }
})
