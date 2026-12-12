import { reactive } from 'vue'
import api from '../services/api'

// 站点品牌：名称/副标题/Logo 由后台设置页维护，存在后端 settings 表里。
// 前端启动时拉一次，全站共用（Layout、首页、浏览器标题、favicon）。
const DEFAULT_NAME = '芽芽的专属有声书'
const DEFAULT_SUBTITLE = '芽芽爸讲故事'

export const site = reactive({
  name: DEFAULT_NAME,
  subtitle: DEFAULT_SUBTITLE,
  logo: '',
  loaded: false
})

export const siteDefaults = {
  name: DEFAULT_NAME,
  subtitle: DEFAULT_SUBTITLE
}

// applySite 把品牌信息落到浏览器标题与 favicon 上
export function applySite() {
  document.title = site.subtitle ? `${site.name} · ${site.subtitle}` : site.name

  let link = document.querySelector("link[rel~='icon']")
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }
  if (site.logo) {
    link.removeAttribute('type')
    if (site.logo.toLowerCase().endsWith('.svg')) {
      link.type = 'image/svg+xml'
    }
    link.href = site.logo
  } else {
    link.type = 'image/svg+xml'
    link.href = '/favicon.svg'
  }
}

// loadSite 拉取站点配置；失败时静默回落到默认品牌，不阻塞页面渲染
export async function loadSite(force = false) {
  if (site.loaded && !force) return site
  try {
    const { data } = await api.getSite()
    const name = (data?.site_name || '').trim()
    const subtitle = (data?.site_subtitle || '').trim()
    site.name = name || DEFAULT_NAME
    site.subtitle = subtitle
    site.logo = data?.site_logo || ''
  } catch (e) {
    // 后端不可用时保持默认品牌
  }
  site.loaded = true
  applySite()
  return site
}

// setSite 设置页保存成功后立即刷新全站品牌，无需刷新页面
export function setSite({ name, subtitle, logo }) {
  site.name = (name || '').trim() || DEFAULT_NAME
  site.subtitle = (subtitle || '').trim()
  site.logo = logo || ''
  site.loaded = true
  applySite()
}
