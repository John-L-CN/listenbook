import { reactive } from 'vue'
import api from '../services/api'

// 访问控制状态：后端可关闭访问密码（本机/桌面端自用），前端据此决定
// 是否跳登录页、是否显示默认密码提示。只请求一次，改动后由调用方 applyAccessStatus 刷新。
export const accessState = reactive({
  loaded: false,
  required: true,
  isDefault: false,
  defaultPassword: ''
})

let inflight = null

export function applyAccessStatus(data = {}) {
  accessState.required = data.password_required !== false
  accessState.isDefault = !!data.password_is_default
  accessState.defaultPassword = data.default_password || ''
  accessState.loaded = true
}

export async function ensureAccessStatus() {
  if (accessState.loaded) return accessState
  if (!inflight) {
    inflight = api
      .getAccessStatus()
      .then((res) => applyAccessStatus(res.data))
      // 接口异常时按「需要登录」处理，避免误放行后台
      .catch(() => {
        accessState.loaded = true
      })
      .finally(() => {
        inflight = null
      })
  }
  await inflight
  return accessState
}

// 是否具备后台管理权限：关闭访问密码时本机直接可用，否则要求已登录
export function canManage() {
  if (!accessState.required) return true
  try {
    return !!localStorage.getItem('auth_token')
  } catch (e) {
    return false
  }
}
