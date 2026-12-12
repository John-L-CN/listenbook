import { createApp } from 'vue'
import './style.css'
import App from './App.vue'
import router from './router'
import { loadSite } from './stores/site'

const app = createApp(App).use(router)

// 先把站点品牌拉下来再挂载：避免标题/Logo 在首屏闪一下默认值
loadSite().finally(() => {
  app.mount('#app')
})
