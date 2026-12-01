// Separate Vite development entry. Never bypasses authentication in the app.
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import i18n, { loadLocaleMessages } from '@/i18n'
import Preview from './ChannelMonitorPreview.vue'
import '@/style.css'

if (import.meta.env.DEV) {
  await loadLocaleMessages('zh')
  i18n.global.locale.value = 'zh'
  const router = createRouter({ history: createWebHistory(), routes: [{ path: '/:pathMatch(.*)*', component: { template: '<span />' } }] })
  const app = createApp(Preview).use(createPinia()).use(i18n).use(router)
  await router.isReady()
  app.mount('#app')
}
