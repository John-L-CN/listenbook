/**
 * ListenBook 豆包扫码登录 sidecar
 *
 * 背景：豆包 passport 的 check_qrconnect 对「裸 HTTP 客户端」扫码确认会返回
 *   2046 为保证账号安全，暂不支持此操作（account_flow=verify）
 * 即在没有浏览器指纹的客户端里扫码永远拿不到会话 Cookie。
 * 本服务用真实 Chromium（Playwright）跑完整登录流程，把浏览器里的 Cookie
 * 回写到主后端，从而绕开该风控。
 *
 * HTTP API（内部调用，仅暴露给 backend 容器）：
 *   GET  /start               启动（或复用）浏览器并返回二维码 PNG(base64)
 *   GET  /status?session=ID   返回 { status, qr_png?, note? }
 *                              status: pending | confirmed | error
 *   POST /stop                关闭浏览器会话
 *   GET  /health              健康检查
 *
 * 环境变量：
 *   PORT             监听端口，默认 8099
 *   BACKEND_URL      主后端地址，默认 http://backend:3000
 *   ADMIN_PASSWORD   主后端管理密码（用于写 Cookie 接口鉴权）
 *   CHROME_PATH      Chromium 可执行文件路径，默认 Playwright 镜像内置路径
 *   HEADLESS         是否无头，默认 1
 *   PUBLIC_QR_DIR    可选：把二维码 PNG 同时写到该目录（便于外部页面直接展示）
 */
const http = require('http');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright-core');

const PORT = Number(process.env.PORT || 8099);
const BACKEND_URL = (process.env.BACKEND_URL || 'http://backend:3000').replace(/\/+$/, '');
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD || '';
const CHROME_PATH = process.env.CHROME_PATH || '/ms-playwright/chromium-1148/chrome-linux/chrome';
const HEADLESS = process.env.HEADLESS !== '0';
const PUBLIC_QR_DIR = process.env.PUBLIC_QR_DIR || '';

const QR_SELECTOR = '[data-testid="qrcode_image"]';
const SESSION_TTL_MS = 30 * 60 * 1000;
const QR_REFRESH_MS = 40 * 1000;

const state = {
  browser: null,
  context: null,
  page: null,
  session: null,
  startedAt: 0,
  qrPng: null,
  lastShotAt: 0,
  status: 'idle',
  note: '',
  error: '',
  busy: false,
};

function log(...args) {
  console.log('[' + new Date().toISOString() + ']', ...args);
}

function json(res, code, obj) {
  const body = JSON.stringify(obj);
  res.writeHead(code, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store' });
  res.end(body);
}

function publishQR(buf) {
  if (!PUBLIC_QR_DIR) return;
  try {
    fs.mkdirSync(PUBLIC_QR_DIR, { recursive: true });
    fs.writeFileSync(path.join(PUBLIC_QR_DIR, 'qr.png'), buf);
    fs.writeFileSync(path.join(PUBLIC_QR_DIR, 'status.json'),
      JSON.stringify({ status: state.status, note: state.note, updated: new Date().toISOString() }));
  } catch (e) {
    log('publishQR failed:', String(e).slice(0, 120));
  }
}

async function shotQR(tag) {
  const page = state.page;
  if (!page) return false;
  // 元素截图会被 opacity / 遮罩影响，改为把二维码 SVG 渲染进 canvas 后导出 PNG
  const dataUrl = await page.evaluate(async () => {
    try {
      const node = document.querySelector('[data-testid="qrcode_image"]');
      const svg = node && node.querySelector('svg');
      if (!svg) return 'NO_SVG';
      const xml = new XMLSerializer().serializeToString(svg);
      const blob = new Blob([xml], { type: 'image/svg+xml;charset=utf-8' });
      const url = URL.createObjectURL(blob);
      const img = new Image();
      await new Promise((ok, err) => { img.onload = ok; img.onerror = err; img.src = url; });
      const size = 512;
      const canvas = document.createElement('canvas');
      canvas.width = size;
      canvas.height = size;
      const ctx = canvas.getContext('2d');
      ctx.fillStyle = '#ffffff';
      ctx.fillRect(0, 0, size, size);
      ctx.drawImage(img, 0, 0, size, size);
      URL.revokeObjectURL(url);
      return canvas.toDataURL('image/png');
    } catch (e) {
      return 'ERR:' + String(e).slice(0, 120);
    }
  });
  if (!dataUrl || !dataUrl.startsWith('data:image')) {
    log('shotQR failed(' + tag + '):', String(dataUrl).slice(0, 120));
    return false;
  }
  const buf = Buffer.from(dataUrl.split(',')[1], 'base64');
  state.qrPng = buf.toString('base64');
  state.lastShotAt = Date.now();
  publishQR(buf);
  log('QR updated(' + tag + ', ' + buf.length + ' bytes)');
  return true;
}

async function dismissPromo() {
  const page = state.page;
  if (!page) return;
  await page.evaluate(() => {
    const nodes = [...document.querySelectorAll('div,section')];
    const promo = nodes.find(n => (n.innerText || '').includes('下载电脑版') && (n.innerText || '').includes('立即下载') && n.querySelector('button'));
    if (promo) promo.remove();
  }).catch(() => {});
}

async function clickLoginIfNeeded() {
  const page = state.page;
  const has = await page.locator(QR_SELECTOR).count();
  if (has > 0) return;
  await page.evaluate(() => {
    const btn = [...document.querySelectorAll('button')].find(b => (b.innerText || '').trim() === '登录');
    if (btn) btn.click();
  }).catch(() => {});
  await page.waitForTimeout(2500);
}

async function startLogin() {
  if (state.busy) return;
  state.busy = true;
  try {
    state.error = '';
    state.note = '启动浏览器';
    state.status = 'pending';
    if (!state.browser) {
      state.browser = await chromium.launch({
        headless: HEADLESS,
        executablePath: CHROME_PATH,
        // --no-proxy-server：容器环境常注入不可达的 HTTP_PROXY（如 127.0.0.1:7890），
        // 会让 Chromium 直接 ERR_PROXY_CONNECTION_FAILED
        args: ['--no-sandbox', '--disable-dev-shm-usage', '--disable-blink-features=AutomationControlled', '--no-proxy-server'],
      });
      state.context = await state.browser.newContext({
        locale: 'zh-CN',
        viewport: { width: 1400, height: 900 },
        userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
      });
      state.page = await state.context.newPage();
      state.page.on('pageerror', e => log('pageerror:', String(e).slice(0, 120)));
    } else if (state.context) {
      // 复用浏览器，但清掉旧登录态，确保拿到新二维码
      await state.context.clearCookies().catch(() => {});
    }
    const page = state.page;
    await page.goto('https://www.doubao.com/login', { waitUntil: 'domcontentloaded', timeout: 60000 });
    await page.waitForTimeout(3500);
    await dismissPromo();
    await clickLoginIfNeeded();
    try {
      await page.waitForSelector(QR_SELECTOR, { state: 'visible', timeout: 30000 });
    } catch (e) {
      state.status = 'error';
      state.error = '登录二维码未出现（可能页面结构变化或被风控）';
      log(state.error);
      return;
    }
    await page.waitForTimeout(1200);
    await dismissPromo();
    const ok = await shotQR('init');
    state.session = 'sess_' + Date.now();
    state.startedAt = Date.now();
    state.status = 'pending';
    state.note = ok ? '等待扫码（豆包 App / 抖音 App）' : '二维码渲染失败，请重试';
    log('login flow started, session=' + state.session);
  } catch (e) {
    state.status = 'error';
    state.error = String(e).slice(0, 200);
    log('startLogin failed:', state.error);
  } finally {
    state.busy = false;
  }
}

async function refreshQRIfExpired() {
  const page = state.page;
  if (!page) return false;
  const expired = await page.evaluate(() => /失效|已过期/.test(document.body.innerText || '')).catch(() => false);
  if (expired) {
    await page.evaluate(() => {
      const cands = [...document.querySelectorAll('div,span,button')].filter(e => /刷新/.test((e.innerText || '').trim()));
      if (cands[0]) cands[0].click();
    }).catch(() => {});
    await page.waitForTimeout(2000);
    return shotQR('refresh');
  }
  if (Date.now() - state.lastShotAt > QR_REFRESH_MS) {
    return shotQR('tick');
  }
  return false;
}

// ---- 后端鉴权：用密码换会话令牌，避免每次请求都明文传递管理密码 ----
let authToken = '';
let authTokenAt = 0;
const TOKEN_TTL_MS = 12 * 60 * 60 * 1000;

async function getToken(force = false) {
  if (!force && authToken && Date.now() - authTokenAt < TOKEN_TTL_MS) return authToken;
  const r = await fetch(BACKEND_URL + '/api/auth', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ password: ADMIN_PASSWORD }),
    signal: AbortSignal.timeout(15000),
  });
  if (!r.ok) throw new Error('后端鉴权失败: HTTP ' + r.status);
  const data = await r.json();
  if (!data || !data.token) throw new Error('后端未返回 token');
  authToken = data.token;
  authTokenAt = Date.now();
  return authToken;
}

async function saveCookies(cookies) {
  const cookieStr = cookies.map(c => c.name + '=' + c.value).join('; ');
  const payload = JSON.stringify({ cookie: cookieStr });

  const put = async (token) => fetch(BACKEND_URL + '/api/tts/doubao/cookie', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json', 'Authorization': 'Bearer ' + token },
    body: payload,
    signal: AbortSignal.timeout(20000),
  });

  let r = await put(await getToken());
  if (r.status === 401) {
    // 令牌过期：刷新一次令牌后重试，避免长期运行的 sidecar 突然写不了 Cookie
    r = await put(await getToken(true));
  }
  const text = await r.text();
  log('cookie saved -> backend ' + r.status + ' ' + text.slice(0, 120));
  return r.ok;
}

async function checkStatus() {
  if (!state.page || state.status === 'confirmed') return state.status;
  if (Date.now() - state.startedAt > SESSION_TTL_MS) {
    state.status = 'error';
    state.error = '登录会话超时，请重新发起';
    return state.status;
  }
  try {
    const cookies = await state.context.cookies('https://www.doubao.com');
    const names = cookies.map(c => c.name);
    if (names.includes('sessionid') || names.includes('sid_tt') || names.includes('sessionid_ss')) {
      const ok = await saveCookies(cookies);
      state.status = ok ? 'confirmed' : 'error';
      state.note = ok ? '登录成功，Cookie 已写入后端' : 'Cookie 写入后端失败';
      if (!ok) state.error = '写入后端失败，请检查 ADMIN_PASSWORD / BACKEND_URL';
      log('login confirmed, cookies=' + names.length);
      return state.status;
    }
    const changed = await refreshQRIfExpired();
    if (changed) state.note = '二维码已刷新，请扫最新码';
  } catch (e) {
    state.error = String(e).slice(0, 200);
    log('checkStatus error:', state.error);
  }
  return state.status;
}

async function stopLogin() {
  if (state.browser) {
    await state.browser.close().catch(() => {});
  }
  state.browser = null;
  state.context = null;
  state.page = null;
  state.session = null;
  state.qrPng = null;
  state.status = 'idle';
  state.note = '';
  log('browser closed');
}

const server = http.createServer(async (req, res) => {
  const url = new URL(req.url, 'http://localhost');
  try {
    if (url.pathname === '/health') {
      return json(res, 200, { ok: true, status: state.status });
    }
    if (url.pathname === '/start') {
      if (state.busy) return json(res, 429, { error: '登录流程正在进行中，请稍候' });
      await startLogin();
      if (state.status === 'error') return json(res, 500, { error: state.error });
      return json(res, 200, { session: state.session, status: state.status, qr_png: state.qrPng, note: state.note });
    }
    if (url.pathname === '/status') {
      const session = url.searchParams.get('session');
      if (session && state.session && session !== state.session) {
        return json(res, 410, { error: '会话不存在或已过期', status: 'error' });
      }
      const status = await checkStatus();
      return json(res, 200, { session: state.session, status, qr_png: state.qrPng, note: state.note, error: state.error });
    }
    if (url.pathname === '/stop') {
      await stopLogin();
      return json(res, 200, { ok: true });
    }
    return json(res, 404, { error: 'not found' });
  } catch (e) {
    log('request error:', String(e).slice(0, 200));
    return json(res, 500, { error: String(e).slice(0, 200) });
  }
});

process.on('unhandledRejection', (e) => log('unhandledRejection:', String(e).slice(0, 200)));
process.on('uncaughtException', (e) => log('uncaughtException:', String(e).slice(0, 200)));

server.listen(PORT, () => log('browser-login sidecar listening on :' + PORT));
process.on('SIGTERM', async () => { await stopLogin(); process.exit(0); });
