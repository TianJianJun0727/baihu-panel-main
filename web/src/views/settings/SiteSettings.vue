<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Button } from '@/components/ui/button'
import { api, type SiteSettings } from '@/api'
import { toast } from 'vue-sonner'
import { useSiteSettings } from '@/composables/useSiteSettings'
import { copyToClipboard as copyTextToClipboard } from '@/utils/clipboard'
import { Switch } from '@/components/ui/switch'
import { RefreshCw, Copy, AlertTriangle, ExternalLink, Globe, Database, Code2, Cpu, Eye, EyeOff, ChevronDown } from 'lucide-vue-next'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { useRegisterSettingSection, useFieldDiff } from './composables/useSettingsTracker'
import ModifiedBadge from './components/ModifiedBadge.vue'

const { refreshSettings } = useSiteSettings()


const initialForm = ref<SiteSettings | null>(null)

const form = ref<SiteSettings>({
  title: '',
  subtitle: '',
  icon: '',
  page_size: '10',
  cookie_days: '7',
  openapi_enabled: false,
  openapi_token: '',
  openapi_token_expire: '',
  system_notice_days: '30',
  system_notice_max_count: '500',
  push_log_days: '15',
  push_log_max_count: '5000',
  login_log_days: '30',
  login_log_max_count: '1000',
  scheduler_log_days: '30',
  scheduler_log_max_count: '10000',
  cache_trim_enabled: true,
  mem_watermark_rate: '80',
  cache_max_mb: '60',
  cache_trim_spec: '@every 5m',
  task_finished_trim: true
})
const loading = ref(false)
const trimming = ref(false)
const showOpenapiConfirmDialog = ref(false)

const loadFailed = ref(false)
const cacheSwitches = [['cache_trim_enabled', '自动回收缓存'], ['task_finished_trim', '任务结束后回收']] as const
const cacheLimits = [['mem_watermark_rate', '内存使用率 (%)', 10, 99], ['cache_max_mb', '缓存阈值 (MB)', 10, undefined]] as const
const showToken = ref(false)
const iconPreview = computed(() => form.value.icon?.trim().startsWith('<svg')
  ? 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(form.value.icon.trim()) : '')
const retention = [
  ['系统通知', 'system_notice_days', 'system_notice_max_count'],
  ['推送日志', 'push_log_days', 'push_log_max_count'],
  ['登录日志', 'login_log_days', 'login_log_max_count'],
  ['调度日志', 'scheduler_log_days', 'scheduler_log_max_count'],
  ['过滤日志', 'filter_log_days', 'filter_log_max_count']
] as const
const brandingFields = [
  ['title', '站点标题', '白虎面板'],
  ['subtitle', '站点标语', '显示在登录页的说明']
] as const

async function loadSettings() {
  try {
    const res = await api.settings.getSite()
    form.value = {
      ...res,
      page_size: res.page_size || '10',
      cookie_days: res.cookie_days || '7',
      system_notice_days: res.system_notice_days || '30',
      system_notice_max_count: res.system_notice_max_count || '500',
      push_log_days: res.push_log_days || '15',
      push_log_max_count: res.push_log_max_count || '5000',
      login_log_days: res.login_log_days || '30',
      login_log_max_count: res.login_log_max_count || '1000',
      filter_log_days: res.filter_log_days || '15',
      filter_log_max_count: res.filter_log_max_count || '2000',
      scheduler_log_days: res.scheduler_log_days || '30',
      scheduler_log_max_count: res.scheduler_log_max_count || '10000',
      cache_trim_enabled: res.cache_trim_enabled === undefined ? true : (res.cache_trim_enabled === true || (res as any).cache_trim_enabled === 'true'),
      mem_watermark_rate: res.mem_watermark_rate || '80',
      cache_max_mb: res.cache_max_mb || '60',
      cache_trim_spec: res.cache_trim_spec || '@every 5m',
      task_finished_trim: res.task_finished_trim === undefined ? true : (res.task_finished_trim === true || (res as any).task_finished_trim === 'true'),
      openapi_enabled: res.openapi_enabled === true || (res as any).openapi_enabled === 'true',
    }
    initialForm.value = JSON.parse(JSON.stringify(form.value))
  } catch { loadFailed.value = true; toast.error('加载站点设置失败') }
}

// 变动项比对与单字段追踪
const { isDiff, getOriginal, resetField, changedFields, diffClass } = useFieldDiff(form, initialForm)
const isDirty = computed(() => changedFields.value.length > 0)
const dirtyCount = computed(() => changedFields.value.length)

function resetForm() {
  if (!initialForm.value) return
  form.value = JSON.parse(JSON.stringify(initialForm.value))
  toast.info('已还原站点配置')
}

// 注册至全局设置变动追踪器
useRegisterSettingSection({
  id: 'site',
  tab: 'site',
  title: '站点与系统配置',
  isDirty,
  dirtyCount,
  saving: loading,
  save: saveSettings,
  reset: resetForm
})

async function saveSettings() {
  if (loading.value || !initialForm.value) return
  const valid = (value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER) =>
    /^\d+$/.test(String(value)) && Number(value) >= min && Number(value) <= max
  if (!valid(form.value.cookie_days, 1)) return void toast.error('登录有效期至少为 1 天')
  if (retention.some(([, days, count]) => !valid(form.value[days]) || !valid(form.value[count]))) {
    return void toast.error('日志保留天数和条数需填写非负整数')
  }
  if (form.value.cache_trim_enabled && (!valid(form.value.mem_watermark_rate, 10, 99) || !valid(form.value.cache_max_mb, 10))) {
    return void toast.error('内存使用率需为 10 到 99，缓存阈值至少为 10 MB')
  }
  loading.value = true
  try {
    await api.settings.updateSite({
      ...form.value,
      page_size: String(form.value.page_size),
      cookie_days: String(form.value.cookie_days),
      ...Object.fromEntries(retention.flatMap(([, days, count]) => [
        [days, String(form.value[days])], [count, String(form.value[count])]
      ])),
      cache_trim_enabled: form.value.cache_trim_enabled,
      mem_watermark_rate: String(form.value.mem_watermark_rate || '80'),
      cache_max_mb: String(form.value.cache_max_mb || '60'),
      cache_trim_spec: String(form.value.cache_trim_spec || '@every 5m'),
      task_finished_trim: form.value.task_finished_trim
    })
    await refreshSettings()
    await loadSettings()
    toast.success('保存成功')
  } catch {
    toast.error('保存失败')
  } finally {
    loading.value = false
  }
}

const generateOpenapiToken = async () => {
  try {
    const res = await api.settings.generateOpenapiToken()
    form.value.openapi_token = res.token

    if (!form.value.openapi_token_expire) {
      const d = new Date()
      d.setFullYear(d.getFullYear() + 1)
      form.value.openapi_token_expire = d.toISOString().split('T')[0]
    }
  } catch {
    toast.error('生成 Token 失败')
  }
}

const copyOpenapiToken = async () => {
  if (!form.value.openapi_token) return
  const success = await copyTextToClipboard(form.value.openapi_token)
  if (success) {
    toast.success('Token 已复制到剪贴板')
  } else {
    toast.error('复制失败，请手动复制')
  }
}

function openSwaggerDocs() {
  window.open('https://engigu.github.io/baihu-panel/guide/api.html', '_blank', 'noopener,noreferrer')
}


const handleTrimCache = async () => {
  trimming.value = true
  try {
    const res = await api.settings.trimCache()
    toast.success(res.message || '内存与文件缓存回收成功')
  } catch (err: any) {
    toast.error(err?.message || '触发缓存回收失败')
  } finally {
    trimming.value = false
  }
}

onMounted(loadSettings)
</script>

<template>
  <div v-if="initialForm" class="grid gap-5 pb-20 items-start xl:grid-cols-2">
    <section class="rounded-xl bg-card border p-4 sm:p-5 space-y-4">
      <h3 class="flex items-center gap-2 font-semibold"><Globe class="size-4" />站点信息</h3>
      <div class="flex items-center gap-3 bg-muted/40 border rounded-lg p-3">
        <div class="size-11 shrink-0 grid place-items-center rounded-lg bg-background border">
          <img v-if="iconPreview" :src="iconPreview" alt="站点图标预览" class="size-7" />
          <Globe v-else class="size-6 text-muted-foreground" />
        </div>
        <div class="min-w-0">
          <p class="font-semibold truncate">{{ form.title || '白虎面板' }}</p>
          <p class="text-xs text-muted-foreground truncate mt-1">{{ form.subtitle }}</p>
        </div>
      </div>
      <div v-for="[field, label, hint] in brandingFields" :key="field" class="space-y-2">
        <div class="flex gap-2 items-center">
          <Label :for="field">{{ label }}</Label>
          <ModifiedBadge v-if="isDiff(field)" :original-value="getOriginal(field)" @reset="resetField(field)" />
        </div>
        <Input :id="field" v-model="form[field]" :placeholder="hint" :class="diffClass(field)" />
      </div>
      <details class="group rounded-lg border">
        <summary class="flex items-center gap-2 px-3 py-2.5 cursor-pointer text-sm">
          <ChevronDown class="size-4 group-open:rotate-180" />编辑站点图标
          <span class="ml-auto text-xs text-muted-foreground">{{ isDiff('icon') ? '已修改' : 'SVG' }}</span>
        </summary>
        <div class="px-3 pb-3 space-y-2">
          <textarea v-model="form.icon" rows="4" aria-label="站点图标 SVG 代码" placeholder="粘贴 SVG 代码" class="block border rounded-md p-2 w-full text-xs font-mono bg-background" />
          <Button v-if="isDiff('icon')" variant="outline" size="sm" @click="resetField('icon')">还原图标</Button>
        </div>
      </details>
      <div class="flex items-center gap-3 pt-3 border-t">
        <Label for="cookie-days">登录有效期</Label>
        <ModifiedBadge v-if="isDiff('cookie_days')" :original-value="getOriginal('cookie_days')" @reset="resetField('cookie_days')" />
        <Input id="cookie-days" v-model="form.cookie_days" type="number" min="1" class="w-20 ml-auto" :class="diffClass('cookie_days')" />
        <span class="text-sm text-muted-foreground">天</span>
      </div>
    </section>

    <section class="rounded-xl border bg-card p-4 sm:p-5 space-y-4">
      <h3 class="flex items-center gap-2 font-semibold"><Database class="size-4" />日志保留策略</h3>
      <p class="text-sm text-muted-foreground">超过任一上限时，系统会清理最早的记录。填 0 可关闭对应限制。</p>
      <div class="rounded-lg border divide-y text-sm">
        <div class="grid grid-cols-[1fr_28%_32%] items-center gap-2 bg-muted/40 text-xs text-muted-foreground px-3 py-3">
          <span>日志类型</span><span>天数上限</span><span>条数上限</span>
        </div>
        <div v-for="[label, days, count] in retention" :key="days" class="grid grid-cols-[1fr_28%_32%] items-center gap-2 p-2.5 sm:px-3">
          <span class="text-xs sm:text-sm">{{ label }}</span>
          <div v-for="key in [days, count]" :key="key" class="min-w-0 space-y-1">
            <Input v-model="form[key]" :aria-label="label + (key === days ? '天数上限' : '条数上限')" type="number" min="0" class="h-8 px-2 tabular-nums" :class="diffClass(key)" />
            <button v-if="isDiff(key)" class="text-xs text-muted-foreground hover:underline" @click="resetField(key)">还原</button>
          </div>
        </div>
      </div>
    </section>

    <section class="rounded-xl border bg-card p-4 sm:p-5 space-y-4">
      <div class="flex items-center gap-2">
        <h3 class="flex gap-2 items-center font-semibold"><Code2 class="size-4" />OpenAPI</h3>
        <ModifiedBadge v-if="isDiff('openapi_enabled')" :original-value="getOriginal('openapi_enabled')" @reset="resetField('openapi_enabled')" />
        <Switch class="ml-auto" v-model="form.openapi_enabled" aria-label="启用 OpenAPI" />
      </div>
      <div class="text-sm text-muted-foreground flex flex-wrap gap-2 items-center">
        <span>允许外部服务通过令牌调用接口。</span>
        <button class="inline-flex items-center gap-1 hover:underline text-foreground" @click="openSwaggerDocs">接口文档<ExternalLink class="size-3" /></button>
      </div>
      <template v-if="form.openapi_enabled">
        <div class="flex items-center gap-2">
          <Label for="api-token">访问令牌</Label>
          <ModifiedBadge v-if="isDiff('openapi_token')" @reset="resetField('openapi_token')" />
          <Button size="sm" variant="outline" class="ml-auto" @click="form.openapi_token ? showOpenapiConfirmDialog = true : generateOpenapiToken()">{{ form.openapi_token ? '重新生成' : '生成令牌' }}</Button>
        </div>
        <div class="flex gap-2">
          <Input id="api-token" v-model="form.openapi_token" autocomplete="new-password" :type="showToken ? 'text' : 'password'" placeholder="输入或生成访问令牌" class="min-w-0 font-mono" />
          <Button variant="outline" size="icon" :aria-label="showToken ? '隐藏令牌' : '显示令牌'" @click="showToken = !showToken"><EyeOff v-if="showToken" /><Eye v-else /></Button>
          <Button variant="outline" size="icon" aria-label="复制令牌" :disabled="!form.openapi_token" @click="copyOpenapiToken"><Copy /></Button>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Label for="token-expire">到期日期</Label>
          <ModifiedBadge v-if="isDiff('openapi_token_expire')" @reset="resetField('openapi_token_expire')" />
          <Input id="token-expire" type="date" v-model="form.openapi_token_expire" class="w-auto ml-auto" />
        </div>
        <p class="text-xs text-muted-foreground">日期留空则长期有效。请求头使用 Authorization: Bearer &lt;令牌&gt;。</p>
      </template>
    </section>

    <section class="rounded-xl border bg-card p-4 sm:p-5 space-y-4">
      <div class="flex items-center gap-2">
        <h3 class="flex gap-2 items-center font-semibold"><Cpu class="size-4" />内存与缓存</h3>
        <Button variant="outline" size="sm" class="ml-auto" @click="handleTrimCache" :disabled="trimming"><RefreshCw :class="{ 'animate-spin': trimming }" />立即回收</Button>
      </div>
      <details class="group">
        <summary class="flex gap-2 items-center cursor-pointer text-sm text-muted-foreground">
          <ChevronDown class="size-4 group-open:rotate-180" />Docker 容器自动回收设置
        </summary>
        <div class="space-y-4 mt-4">
          <div v-for="[field, label] in cacheSwitches" :key="field" class="flex items-center gap-2">
            <Label :for="field">{{ label }}</Label>
            <ModifiedBadge v-if="isDiff(field)" @reset="resetField(field)" />
            <Switch :id="field" v-model="form[field]" class="ml-auto" :disabled="field === 'task_finished_trim' && !form.cache_trim_enabled" />
          </div>
          <div v-for="[key, label, min, max] in cacheLimits" :key="key" class="flex items-center gap-2">
            <Label :for="key">{{ label }}</Label>
            <ModifiedBadge v-if="isDiff(key)" @reset="resetField(key)" />
            <Input :id="key" v-model="form[key]" type="number" :min="min" :max="max" class="w-24 ml-auto" :disabled="!form.cache_trim_enabled" />
          </div>
        </div>
      </details>
    </section>
    <AlertDialog v-model:open="showOpenapiConfirmDialog">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle class="flex items-center gap-2"><AlertTriangle class="size-5 text-amber-500" />重新生成访问令牌？</AlertDialogTitle>
          <AlertDialogDescription>保存设置后旧令牌将失效，请同步更新外部服务中的令牌。</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>取消</AlertDialogCancel>
          <AlertDialogAction @click="generateOpenapiToken">重新生成</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
  <p v-else class="py-10 text-center text-sm text-muted-foreground">{{ loadFailed ? '无法读取站点设置' : '正在加载站点设置…' }}</p>
</template>
