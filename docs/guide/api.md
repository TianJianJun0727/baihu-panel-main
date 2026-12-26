---
layout: false
---

<script setup>
import { onMounted, ref } from 'vue'
import { withBase } from 'vitepress'
import 'swagger-ui-dist/swagger-ui.css'
import bundle from 'swagger-ui-dist/swagger-ui-bundle.js?url'

const target = ref(null)
const error = ref('')
let ui
onMounted(async () => {
  try {
    if (!window.SwaggerUIBundle) {
      await new Promise((resolve, reject) => {
        const script = document.createElement('script')
        script.src = bundle
        script.onload = resolve
        script.onerror = reject
        document.head.appendChild(script)
      })
    }
    const response = await fetch(withBase('/swagger.json'))
    const spec = await response.json()
    if (!target.value) return
    spec.host = 'localhost:8052'
    spec.basePath = '/open2api/v1'
    spec.schemes = ['http', 'https']
    ui = window.SwaggerUIBundle({ domNode: target.value, spec, validatorUrl: null })
  } catch {
    error.value = '无法加载 API 文档，请检查构建时是否已生成 swagger.json。'
  }
})
</script>

<div class="vp-raw" style="background:white;color:#222">
  <label>面板地址 <input value="localhost:8052" @change="event => ui?.specActions.updateJsonSpec({ ...ui.specSelectors.specJson().toJS(), host: event.target.value })" /></label>
  <p v-if="error">{{ error }}</p>
  <div ref="target"></div>
</div>
