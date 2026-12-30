import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { ElButton, ElIcon } from 'element-plus'
import 'element-plus/dist/index.css'
import './theme.css'
import App from './App.vue'
import router from './router'

const app = createApp(App)
app.use(createPinia())
app.use(router)
app.use(ElButton)
app.use(ElIcon)
app.mount('#app')
