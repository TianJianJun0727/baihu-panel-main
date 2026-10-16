<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Copy, RefreshCw, Webhook, AlertCircle } from 'lucide-vue-next'
import { toast } from 'vue-sonner'
import { webhookAPI, type WebhookSettings, type WebhookConfig, type WebhookDelivery } from '@/api/webhook'

const props = defineProps<{
  modelValue: WebhookSettings
  taskId?: string
  open: boolean
  onceUrl?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [WebhookSettings]; 'credential': [string] }>()
const config = ref<WebhookConfig>()
const rows = ref<WebhookDelivery[]>([])
const busy = ref(false)
const localURL = ref('')
const body = ref<string | null>(null)
const offset = ref(0)
const loading = ref(false)
let requestGeneration = 0
const visibleURL = computed(() => localURL.value || props.onceUrl || config.value?.url || '')
const isSecretVisible = computed(() => Boolean(localURL.value || props.onceUrl))
function patch(values: Partial<WebhookSettings>) { emit('update:modelValue', { ...props.modelValue, ...values }) }
const headers = computed({ get: () => (props.modelValue.header_allowlist ?? []).join(', '), set: (v: string) => patch({ header_allowlist: v.split(',').map(x => x.trim()).filter(Boolean) }) })
const query = computed({ get: () => (props.modelValue.query_allowlist ?? []).join(', '), set: (v: string) => patch({ query_allowlist: v.split(',').map(x => x.trim()).filter(Boolean) }) })
const labels: Record<string, string> = { pending: '等待派发', queued: '已排队', running: '执行中', succeeded: '成功', failed: '失败', timed_out: '超时', cancelled: '已取消', interrupted: '执行中断，需核查' }
function date(v: number) { return v ? new Date(v).toLocaleString('zh-CN') : '—' }
async function load() {
  const gen = ++requestGeneration
  if (!props.taskId || !props.open) return
  loading.value = true
  try {
    const value = await webhookAPI.get(props.taskId)
    if (gen !== requestGeneration || !props.open) return
    config.value = value
    emit('update:modelValue', { enabled: value.enabled, credential_version: value.credential_version, max_body_bytes: value.max_body_bytes, idempotency_mode: value.idempotency_mode, header_allowlist: value.header_allowlist ?? [], query_allowlist: value.query_allowlist ?? [] })
    await refresh()
  } catch (e) { if (gen === requestGeneration && (e as { code?: number }).code !== 404) toast.error(e instanceof Error ? e.message : '加载 Webhook 配置失败') }
  finally { if (gen === requestGeneration) loading.value = false }
}
watch(() => [props.taskId, props.open] as const, () => {
  ++requestGeneration
  config.value = undefined; rows.value = []; body.value = null; localURL.value = ''; offset.value = 0
  if (props.open && props.taskId) void load()
}, { immediate: true })
async function refresh() {
  const taskId = props.taskId
  if (!taskId) return
  const gen = requestGeneration
  const result = await webhookAPI.list(taskId, offset.value)
  if (gen === requestGeneration && taskId === props.taskId && props.open) rows.value = result
}
async function copy() {
  if (!isSecretVisible.value) { toast.error('完整地址仅展示一次，请重新生成'); return }
  try { await navigator.clipboard.writeText(visibleURL.value); toast.success('Webhook 地址已复制') }
  catch { toast.error('剪贴板不可用，请选中地址手动复制') }
}
async function rotate() {
  if (!props.taskId || !window.confirm('旧地址将立即失效。已接受的请求不取消。是否重新生成？')) return
  busy.value = true
  try {
    const value = await webhookAPI.rotate(props.taskId, props.modelValue)
    config.value = value; localURL.value = value.url_once || ''; emit('credential', localURL.value)
    patch({ credential_version: value.credential_version })
    toast.success('新地址已生成，请在关闭窗口前复制')
  } catch (e) { toast.error(e instanceof Error ? e.message : '轮换失败') }
  finally { busy.value = false }
}
async function replay(row: WebhookDelivery) {
  if (!window.confirm('重放可能再次产生业务操作，并使用当前脚本。确认已核实副作用？')) return
  busy.value = true
  try { await webhookAPI.replay(row.id); await refresh(); toast.success('已创建新的接收记录') }
  catch (e) { toast.error(e instanceof Error ? e.message : '重放失败') }
  finally { busy.value = false }
}
async function showBody(row: WebhookDelivery) {
  try { const result = await webhookAPI.detail(row.id); body.value = result.body }
  catch (e) { toast.error(e instanceof Error ? e.message : '读取请求失败') }
}
async function page(delta: number) {
  offset.value = Math.max(0, offset.value + delta)
  try { await refresh() } catch (e) { toast.error(e instanceof Error ? e.message : '加载失败') }
}
</script>

<template>
  <section class="space-y-4 rounded-xl border border-primary/20 bg-primary/5 p-4" aria-label="Webhook 配置" :aria-busy="loading || busy">
    <div class="flex items-center gap-2 font-semibold"><Webhook class="h-4 w-4" /><h3>Webhook 触发</h3></div>
    <p class="text-xs leading-6 text-muted-foreground">仅支持本地普通任务。POST JSON 持久化成功后返回 202；任务异步执行。V1 不自动重试。</p>
    <div class="flex items-center gap-3"><Switch id="webhook-enabled" :model-value="modelValue.enabled" @update:model-value="patch({ enabled: $event })" /><Label for="webhook-enabled">允许接收入站请求</Label></div>
    <div v-if="visibleURL" class="space-y-2">
      <Label for="webhook-url">触发地址</Label>
      <div class="flex gap-2"><Input id="webhook-url" :model-value="visibleURL" readonly class="font-mono text-xs" /><Button type="button" variant="outline" :disabled="!isSecretVisible" aria-label="复制完整 Webhook 地址" @click="copy"><Copy class="h-4 w-4" /></Button></div>
      <p class="flex items-start gap-2 text-xs text-amber-700 dark:text-amber-400"><AlertCircle class="mt-0.5 h-4 w-4 shrink-0" /><span>{{ isSecretVisible ? '完整地址仅展示一次，关闭后无法恢复。请立即复制并妥善保管。' : '此处为脱敏地址，不能直接调用。需要完整地址请重新生成。' }}</span></p>
      <pre v-if="isSecretVisible" class="overflow-x-auto rounded-lg bg-muted p-3 text-xs">curl -X POST '{{ visibleURL }}' \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: example-event-001' \
  -d '{"orderId":"123456"}'</pre>
      <Button v-if="taskId" type="button" variant="outline" size="sm" :disabled="busy || loading" @click="rotate">重新生成 URL</Button>
    </div>
    <p v-else class="text-xs text-muted-foreground">保存任务后生成专属 URL。</p>
    <div class="grid gap-4 sm:grid-cols-2">
      <div class="space-y-2"><Label for="webhook-limit">Body 上限（字节）</Label><Input id="webhook-limit" type="number" :min="1" :max="1048576" :model-value="modelValue.max_body_bytes" @update:model-value="patch({ max_body_bytes: Number($event) })" /></div>
      <div class="space-y-2"><Label for="webhook-idempotency">幂等键</Label><select id="webhook-idempotency" :value="modelValue.idempotency_mode" class="h-9 w-full rounded-md border bg-background px-3 text-sm" @change="patch({ idempotency_mode: ($event.target as HTMLSelectElement).value as 'optional' | 'required' })"><option value="optional">可选</option><option value="required">必须提供 Idempotency-Key</option></select></div>
      <div class="space-y-2"><Label for="webhook-headers">Header 白名单（逗号分隔）</Label><Input id="webhook-headers" v-model="headers" placeholder="X-Event-Type" /></div>
      <div class="space-y-2"><Label for="webhook-query">Query 白名单（逗号分隔）</Label><Input id="webhook-query" v-model="query" placeholder="shop, event" /></div>
    </div>
    <div v-if="taskId" class="space-y-3 border-t pt-4">
      <div class="flex items-center justify-between"><h4 class="text-sm font-medium">接收与执行记录</h4><Button type="button" variant="ghost" size="sm" aria-label="刷新请求记录" @click="page(0)"><RefreshCw class="h-4 w-4" /></Button></div>
      <p v-if="!rows.length" class="py-3 text-sm text-muted-foreground">暂无请求记录</p>
      <div v-for="row in rows" :key="row.id" class="space-y-2 rounded-lg border bg-background p-3 text-xs">
        <div class="flex flex-wrap justify-between gap-2"><strong>{{ labels[row.status] || row.status }}</strong><span>{{ date(row.received_at) }}</span></div>
        <div class="break-all font-mono">{{ row.id }}</div>
        <div v-if="row.log_id">执行日志 ID：<code class="select-all">{{ row.log_id }}</code>（在执行历史中查看）</div>
        <div v-if="row.error_code" class="text-destructive">{{ row.error_code }}</div>
        <div v-if="row.replay_of" class="break-all text-muted-foreground">重放自 {{ row.replay_of }}</div>
        <div class="flex gap-2"><Button type="button" variant="outline" size="sm" :disabled="!row.payload_available" @click="showBody(row)">查看 Body</Button><Button type="button" variant="outline" size="sm" :disabled="busy || !row.payload_available || ['pending', 'queued', 'running'].includes(row.status)" @click="replay(row)">重放</Button></div>
      </div>
      <div class="flex justify-between"><Button type="button" variant="outline" size="sm" :disabled="offset === 0" @click="page(-50)">上一页</Button><Button type="button" variant="outline" size="sm" :disabled="rows.length < 50" @click="page(50)">下一页</Button></div>
      <div v-if="body !== null"><Button type="button" variant="ghost" size="sm" @click="body = null">关闭 Body</Button><pre class="max-h-60 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-muted p-3 text-xs">{{ body }}</pre></div>
    </div>
  </section>
</template>
