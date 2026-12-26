<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Check, Layers, SlidersHorizontal } from 'lucide-vue-next'
import { toast } from 'vue-sonner'
import { api, type SchedulerSettings } from '@/api'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent,
  AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle
} from '@/components/ui/alert-dialog'
import { useFieldDiff, useRegisterSettingSection } from './composables/useSettingsTracker'
import ModifiedBadge from './components/ModifiedBadge.vue'

const fields = [
  { key: 'worker_count', label: '并发数', unit: '个', max: 1000, hint: '同时处理队列任务的数量，范围为 1–1000。' },
  { key: 'queue_size', label: '队列容量', unit: '个', max: 50000, hint: '最多可排队等待的任务数，范围为 1–50000。' },
  // 后端以纳秒存储 time.Duration，输入单位为毫秒。
  { key: 'rate_interval', label: '启动间隔', unit: '毫秒', max: 9_223_372_036_854, hint: '控制队列任务的启动频率，至少为 1 毫秒。' },
] as const

const presets = [
  { name: '轻量', values: { worker_count: '6', queue_size: '100', rate_interval: '150' } },
  { name: '均衡', values: { worker_count: '12', queue_size: '200', rate_interval: '100' } },
  { name: '高并发', values: { worker_count: '24', queue_size: '500', rate_interval: '50' } },
]

const form = ref<SchedulerSettings>({ worker_count: '', queue_size: '', rate_interval: '' })
const initialForm = ref<SchedulerSettings | null>(null)
const invalidField = computed(() => fields.find(({ key, max }) => {
  const value = form.value[key]
  return !/^[1-9]\d*$/.test(value) || Number(value) > max
}))
const loadFailed = ref(false)
const saving = ref(false)
const showConfirm = ref(false)
const { isDiff, getOriginal, resetField, changedFields, diffClass } = useFieldDiff(form, initialForm)
const activePreset = computed(() => presets.find(p => fields.every(({ key }) => p.values[key] === form.value[key])))

onMounted(async () => {
  try {
    initialForm.value = await api.settings.getScheduler()
    form.value = { ...initialForm.value }
  } catch {
    loadFailed.value = true
  }
})

useRegisterSettingSection({
  id: 'scheduler',
  tab: 'scheduler',
  title: '调度参数',
  isDirty: computed(() => changedFields.value.length > 0),
  dirtyCount: computed(() => changedFields.value.length),
  saving,
  save() {
    if (invalidField.value) {
      document.getElementById(invalidField.value.key)?.focus()
      return
    }
    showConfirm.value = true
  },
  reset() {
    if (initialForm.value) form.value = { ...initialForm.value }
  }
})

async function saveSettings() {
  saving.value = true
  const values = { ...form.value }
  try {
    await api.settings.updateScheduler(values)
    initialForm.value = values
    toast.success('调度设置已生效')
  } catch {
    toast.error('保存调度设置失败')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div v-if="initialForm" class="grid gap-5 pb-20 items-start xl:grid-cols-2">
    <section class="rounded-xl border bg-card p-4 sm:p-5 space-y-4">
      <h3 class="flex items-center gap-2 font-semibold"><SlidersHorizontal class="size-4" />调度参数</h3>
      <div class="space-y-4">
        <div v-for="{ key, label, unit, hint } in fields" :key="key" class="space-y-2">
          <div class="flex items-center gap-2">
            <Label :for="key">{{ label }}</Label>
            <ModifiedBadge v-if="isDiff(key)" :original-value="getOriginal(key)" @reset="resetField(key)" />
          </div>
          <div class="relative">
            <Input :id="key" v-model="form[key]" inputmode="numeric" :disabled="saving"
              :aria-invalid="invalidField?.key === key"
              :aria-describedby="key + '-hint'" class="pr-14 tabular-nums" :class="diffClass(key)" />
            <span class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-sm text-muted-foreground">{{ unit }}</span>
          </div>
          <p :id="key + '-hint'" class="text-xs" :class="invalidField?.key === key ? 'text-destructive' : 'text-muted-foreground'">
            {{ invalidField?.key === key ? '请输入有效的正整数。' : '' }}{{ hint }}
          </p>
        </div>
      </div>
    </section>

    <section class="rounded-xl border bg-card p-4 sm:p-5 space-y-4">
      <h3 class="flex items-center gap-2 font-semibold"><Layers class="size-4" />预设方案</h3>
      <p class="text-sm text-muted-foreground">选择方案填入参数，可继续调整，保存后生效。</p>
      <div class="rounded-lg border overflow-hidden text-sm">
        <div class="grid grid-cols-[1.25fr_1fr_1fr_1.2fr] bg-muted/40 px-2 sm:px-3 py-3 text-xs text-muted-foreground text-right">
          <span class="text-left">方案</span><span>并发数</span><span>队列容量</span><span>启动间隔</span>
        </div>
        <button v-for="preset in presets" :key="preset.name" type="button" :disabled="saving"
          class="w-full grid grid-cols-[1.25fr_1fr_1fr_1.2fr] items-center px-2 sm:px-3 py-3 border-t text-right tabular-nums hover:bg-muted/50 focus-visible:outline-offset-[-2px] aria-pressed:bg-primary/5 aria-pressed:text-primary"
          :aria-pressed="activePreset === preset" @click="form = { ...preset.values }">
          <span class="flex items-center gap-1 font-medium">{{ preset.name }}<Check v-if="activePreset === preset" class="size-4" /></span>
          <span>{{ preset.values.worker_count }}</span>
          <span>{{ preset.values.queue_size }}</span>
          <span>{{ preset.values.rate_interval }} ms</span>
        </button>
      </div>
      <p class="rounded-lg bg-muted/40 p-3 text-sm text-muted-foreground leading-relaxed">
        队列已满时，新任务可能直接执行。如果多个脚本同时启动导致负载过高，可降低并发数或延长启动间隔。
      </p>
    </section>

    <AlertDialog v-model:open="showConfirm">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>保存调度设置？</AlertDialogTitle>
          <AlertDialogDescription>保存后会重新加载调度器。为避免排队中的任务丢失，建议在队列为空时保存。</AlertDialogDescription>
        </AlertDialogHeader>
        <dl class="rounded-lg border text-sm">
          <template v-for="{ key, label, unit } in fields" :key="key">
            <div v-if="isDiff(key)" class="flex justify-between gap-3 p-3">
              <dt>{{ label }}</dt>
              <dd class="tabular-nums"><span class="text-muted-foreground">{{ initialForm[key] }} → </span>{{ form[key] }} {{ unit }}</dd>
            </div>
          </template>
        </dl>
        <AlertDialogFooter>
          <AlertDialogCancel>取消</AlertDialogCancel>
          <AlertDialogAction @click="saveSettings">确认保存</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
  <p v-else class="py-10 text-center text-sm text-muted-foreground">{{ loadFailed ? '无法读取调度设置' : '正在加载调度设置…' }}</p>
</template>
