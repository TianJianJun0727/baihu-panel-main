<script setup lang="ts">
import { isAdmin } from '@/access'
import { ref, computed, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { ScrollArea } from '@/components/ui/scroll-area'
import DirTreeSelect from '@/components/DirTreeSelect.vue'
import { Plus, X, ChevronDown, Search, Zap, Lock, Variable } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import { api, type Task, type EnvVar } from '@/api'
import { PATHS, TRIGGER_TYPE, normalizeScriptPath, resolveScriptPath } from '@/constants'
import { toast } from 'vue-sonner'


import TaskNotificationConfig from './components/TaskNotificationConfig.vue'
import TaskAdvancedConfig from './components/TaskAdvancedConfig.vue'
import TaskWebhookConfig from './components/TaskWebhookConfig.vue'
import TaskCronConfig from './components/TaskCronConfig.vue'
import TaskLangConfig from './components/TaskLangConfig.vue'
import TaskTagsConfig from './components/TaskTagsConfig.vue'

const props = defineProps<{
  open: boolean
  task?: Partial<Task>
  isEdit: boolean
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': []
}>()

const form = ref<Partial<Task>>({})
const allEnvVars = ref<EnvVar[]>([])
const selectedEnvIds = ref<string[]>([])
const selectedTriggerType = ref<string>('cron')
const isWebhook = computed(() => selectedTriggerType.value === TRIGGER_TYPE.WEBHOOK)
const envSearchQuery = ref('')
const commentToTaskEnabled = ref(false)
const saving = ref(false)
const initializing = ref(false)
const triggers = [
  { value: TRIGGER_TYPE.CRON, label: '定时' },
  { value: TRIGGER_TYPE.WEBHOOK, label: 'Webhook' },
  { value: TRIGGER_TYPE.BAIHU_STARTUP, label: '服务启动' },
  { value: 'manual', label: '仅手动' },
]
const allEnvsEnabled = ref(false)
const scriptsDir = ref<string>(PATHS.SCRIPTS_DIR)

function onAllEnvsChange(val: boolean) {
  allEnvsEnabled.value = val
}



const currentWorkDir = ref('')


const filteredEnvVars = computed(() => {
  return allEnvVars.value.filter((env: EnvVar) => {
    const q = envSearchQuery.value.toLowerCase()
    const matchSearch = !q || 
      env.name.toLowerCase().includes(q) || 
      (env.remark && env.remark.toLowerCase().includes(q)) ||
      (env.tags && env.tags.toLowerCase().includes(q))
    const notSelected = !selectedEnvIds.value.includes(env.id)
    return matchSearch && notSelected
  })
})

const selectedEnvs = computed(() => {
  return selectedEnvIds.value
    .map((id: string) => allEnvVars.value.find((e: EnvVar) => e.id === id))
    .filter((e): e is EnvVar => e !== undefined)
})




const selectedLangs = ref<{ name: string; version: string; availableVersions: string[] }[]>([])

const notificationConfigRef = ref<InstanceType<typeof TaskNotificationConfig> | null>(null)

watch(() => props.open, async (val: boolean) => {
  if (val) {
    initializing.value = true
    allEnvsEnabled.value = false
    commentToTaskEnabled.value = false
    form.value = {
      webhook_delay: 0,
      retry_count: props.task?.retry_count ?? 0,
      retry_interval: props.task?.retry_interval ?? 0,
      random_range: props.task?.random_range ?? 0,
      timeout: props.task?.timeout ?? 30,
      pin_type: props.task?.pin_type ?? 'none',
      pre_command: props.task?.pre_command ?? '',
      post_command: props.task?.post_command ?? '',
      ...props.task
    }
    // 解析任务配置
    try {
      const configStr = props.task?.unified_config || '{}'
      const parsed = JSON.parse(configStr)
      if (parsed && typeof parsed === 'object' && parsed.common) {
        allEnvsEnabled.value = !!parsed.common.task_all_envs
        commentToTaskEnabled.value = !!parsed.common.task_comment_to_task
      } else {
        allEnvsEnabled.value = false
        commentToTaskEnabled.value = false
      }
    } catch {
      // ignore
    }
    // 解析环境变量
    if (props.task?.envs) {
      selectedEnvIds.value = props.task.envs.split(',').map((s: string) => s.trim()).filter(Boolean)
    } else {
      selectedEnvIds.value = []
    }
    // 解析语言环境
    selectedLangs.value = []
    if (props.task?.languages && Array.isArray(props.task.languages)) {
      selectedLangs.value = props.task.languages.map((l: any) => ({
        name: l.name || '',
        version: l.version || '',
        availableVersions: []
      }))
    }

    // 解析触发类型
    selectedTriggerType.value = props.task?.trigger_type || TRIGGER_TYPE.CRON
    if (selectedTriggerType.value === TRIGGER_TYPE.CRON && !form.value.schedule) selectedTriggerType.value = 'manual'
    currentWorkDir.value = props.task?.work_dir || ''
    envSearchQuery.value = ''
    await loadData()
    if (!props.open) return
    currentWorkDir.value = normalizeLocalWorkDirForDisplay(props.task?.work_dir)

    initializing.value = false
  }
})

async function loadData() {
  try {
    const [envs, paths] = await Promise.all([
      api.env.all(),
      api.settings.getPaths().catch(() => ({ scripts_dir: PATHS.SCRIPTS_DIR })),
    ])
    allEnvVars.value = envs
    scriptsDir.value = paths?.scripts_dir || PATHS.SCRIPTS_DIR
  } catch {
    allEnvVars.value = []
    toast.error('环境变量加载失败')
  }
}

function addEnv(id: string) {
  if (!selectedEnvIds.value.includes(id)) {
    selectedEnvIds.value.push(id)
  }
}

function removeEnv(id: string) {
  selectedEnvIds.value = selectedEnvIds.value.filter((envId: string) => envId !== id)
}

function normalizeLocalWorkDirForDisplay(workDir?: string | null): string {
  if (!workDir) return ''
  const resolved = resolveScriptPath(workDir, scriptsDir.value)
  const base = (scriptsDir.value || PATHS.SCRIPTS_DIR).replace(/\\/g, '/').replace(/\/$/, '')
  if (resolved === base) return ''
  if (resolved.startsWith(`${base}/`)) {
    return resolved.slice(base.length + 1)
  }
  return workDir
}


function encodeLocalWorkDir(workDir?: string | null): string {
  if (!workDir || !workDir.trim()) return PATHS.SCRIPTS_DIR_PLACEHOLDER
  return normalizeScriptPath(workDir, scriptsDir.value)
}

async function save() {
  if (saving.value || initializing.value) return
  if (!form.value.name?.trim()) return toast.error('请输入任务名称')
  if (!form.value.command?.trim()) return toast.error('请输入执行命令')
  if (selectedTriggerType.value === TRIGGER_TYPE.CRON && !form.value.schedule?.trim()) return toast.error('请输入定时规则，或选择仅手动')
  const delay = form.value.webhook_delay ?? 0
  if (isWebhook.value && (!Number.isInteger(delay) || delay < 0 || delay > 86400)) return toast.error('延迟必须是 0 到 86400 之间的整数秒')
  for (const value of [form.value.timeout, form.value.retry_count, form.value.retry_interval, form.value.random_range]) {
    if (value != null && (!Number.isSafeInteger(value) || value < 0)) return toast.error('超时、重试和随机延迟必须为非负整数')
  }
  saving.value = true
  try {
    form.value.envs = selectedEnvIds.value.join(',')
    form.value.type = 'task'
    form.value.trigger_type = selectedTriggerType.value === 'manual' ? TRIGGER_TYPE.CRON : selectedTriggerType.value

    // 保存语言环境配置
    form.value.languages = selectedLangs.value.map((l: { name: string; version: string }) => ({
      name: l.name,
      version: l.version
    }))

    // 保存配置
    let config: Record<string, any> = {}
    const configStr = form.value.unified_config
    if (configStr) {
      try {
        const parsed = JSON.parse(configStr)
        if (parsed && typeof parsed === 'object') {
          config = parsed
        }
      } catch {}
    }

    config.common = config.common || {}
    config.common.task_all_envs = !!allEnvsEnabled.value
    config.common.task_comment_to_task = !!commentToTaskEnabled.value

    form.value.unified_config = JSON.stringify(config)

    form.value.work_dir = encodeLocalWorkDir(currentWorkDir.value)

    const data = {
      ...form.value,
      schedule: selectedTriggerType.value === TRIGGER_TYPE.CRON ? form.value.schedule?.trim() : '',
      webhook_delay: isWebhook.value ? delay : 0,
    }
    const task = props.isEdit && form.value.id
      ? await api.tasks.update(form.value.id, data, props.task)
      : await api.tasks.create(data)
    const notified = await notificationConfigRef.value?.saveConfig(task.id)
    if (notified === false) toast.warning('任务已保存，通知配置未保存')
    else if (!props.isEdit && isWebhook.value) toast.success('任务已创建，请在编辑中生成 Webhook 密钥')
    else toast.success(props.isEdit ? '任务已更新' : '任务已创建')
    emit('update:open', false)
    emit('saved')
  } catch (error: any) {
    toast.error('保存失败', {
      description: error.message || '未知错误'
    })
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Dialog :open="open" @update:open="!saving && emit('update:open', $event)">
    <DialogContent class="max-w-[95vw] sm:max-w-[600px] xl:max-w-[850px] p-0 overflow-hidden border-none bg-background shadow-2xl" style="text-rendering: optimizeLegibility;" @openAutoFocus.prevent @pointerDownOutside.prevent @interactOutside.prevent>
      <div class="flex flex-col max-h-[85vh]">
        <DialogHeader class="px-6 pr-12 pt-6 pb-2 shrink-0 border-b border-muted/50">
          <DialogTitle class="text-xl font-bold py-2">
            {{ isEdit ? '编辑任务' : '新建任务' }}
          </DialogTitle>
          <DialogDescription class="sr-only">
            配置与管理普通脚本任务参数与调度策略
          </DialogDescription>
        </DialogHeader>

        <ScrollArea class="flex-1 min-h-0 px-4 sm:px-6">
          <div class="space-y-5 py-5" :inert="saving || initializing">
            <!-- 基本信息 Section -->
            <section class="space-y-4">
              <div class="flex items-center gap-2 mb-2">
                <div class="h-4 w-1 bg-primary rounded-full shadow-sm shadow-primary/20" />
                <h3 class="text-sm font-bold text-foreground/90">基本信息</h3>
              </div>
              <div class="grid gap-4">
                  <div class="grid grid-cols-1 sm:grid-cols-4 items-center gap-3">
                    <Label class="sm:text-right text-sm font-medium">任务名称</Label>
                    <Input v-model="form.name" placeholder="输入任务描述性名称" :class="cn('sm:col-span-3 h-9 bg-muted/20 border-muted-foreground/15 transition-all focus:bg-background/50', form.name ? 'text-sm font-medium' : 'text-sm font-normal')" />
                  </div>
                  <div class="grid grid-cols-1 sm:grid-cols-4 items-center gap-3">
                    <Label class="sm:text-right text-sm font-medium">任务备注</Label>
                    <Input v-model="form.remark" placeholder="输入任务备注信息 (可选)" :class="cn('sm:col-span-3 h-9 bg-muted/20 border-muted-foreground/15 transition-all focus:bg-background/50', form.remark ? 'text-sm font-medium' : 'text-sm font-normal')" />
                  </div>
                <div class="grid grid-cols-1 sm:grid-cols-4 sm:items-center gap-3">
                  <Label for="command" class="sm:text-right text-sm">执行命令</Label>
                  <Input id="command" v-model="form.command" placeholder="例如: python main.py --args" class="sm:col-span-3 font-mono" />
                </div>
                <TaskTagsConfig v-model="form.tags" />
                <div class="grid grid-cols-1 sm:grid-cols-4 sm:items-center gap-3">
                  <Label class="sm:text-right text-sm">触发方式</Label>
                  <div class="sm:col-span-3 grid grid-cols-2 sm:grid-cols-4 gap-1 rounded-lg bg-muted p-1">
                    <Button v-for="trigger in triggers" :key="trigger.value" type="button" variant="ghost"
                      class="px-1 text-sm aria-pressed:bg-background aria-pressed:shadow-sm"
                      :aria-pressed="selectedTriggerType === trigger.value" @click="selectedTriggerType = trigger.value">
                      {{ trigger.label }}
                    </Button>
                  </div>
                </div>
                <TaskCronConfig v-if="selectedTriggerType === TRIGGER_TYPE.CRON" v-model="form.schedule" />
                <TaskWebhookConfig v-if="open && isWebhook" v-model="form.webhook_delay"
                  :task-id="isEdit && task?.trigger_type === TRIGGER_TYPE.WEBHOOK ? task.id : undefined" />
              </div>
            </section>

            <details class="rounded-xl border p-4">
              <summary class="cursor-pointer text-sm font-semibold">运行环境与前后置命令</summary>
              <div class="mt-4 grid gap-4">
                  <div class="grid grid-cols-1 sm:grid-cols-4 items-start gap-3 mt-2">
                    <Label class="sm:text-right text-sm font-medium pt-2.5">语言环境</Label>
                    <div class="sm:col-span-3 space-y-2">
                      <TaskLangConfig v-model="selectedLangs" />
                    </div>
                  </div>
                <div class="grid grid-cols-1 sm:grid-cols-4 items-center gap-3">
                  <Label class="sm:text-right text-sm font-medium">前置指令</Label>
                  <div class="sm:col-span-3 relative"><Input v-model="form.pre_command" placeholder="执行主命令前运行的指令 (可选)" :class="cn('h-9 bg-muted/20 border-muted-foreground/15 transition-all focus:bg-background/50 pr-10', form.pre_command ? 'font-mono text-sm tracking-tight font-medium' : 'text-sm font-normal')" /><Zap class="absolute right-3 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground opacity-40 pointer-events-none" /></div>
                </div>
                <div class="grid grid-cols-1 sm:grid-cols-4 items-center gap-3">
                  <Label class="sm:text-right text-sm font-medium">后置指令</Label>
                  <div class="sm:col-span-3 relative"><Input v-model="form.post_command" placeholder="主命令执行后运行的指令 (可选)" :class="cn('h-9 bg-muted/20 border-muted-foreground/15 transition-all focus:bg-background/50 pr-10', form.post_command ? 'font-mono text-sm tracking-tight font-medium' : 'text-sm font-normal')" /><Zap class="absolute right-3 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground opacity-40 pointer-events-none" /></div>
                </div>
                <div class="grid grid-cols-1 sm:grid-cols-4 items-center gap-3">
                  <Label class="sm:text-right text-sm font-medium">工作目录</Label>
                  <div class="sm:col-span-3"><DirTreeSelect v-model="currentWorkDir" class="h-9" /></div>
                </div>
                <div class="grid grid-cols-1 sm:grid-cols-4 items-center gap-3 pb-1">
                  <Label class="sm:text-right text-sm font-medium">变量注入</Label>
                  <div class="sm:col-span-3"><div class="flex items-center space-x-2 bg-muted/10 px-3 py-1.5 rounded-full border border-muted-foreground/10 w-fit"><Switch :model-value="allEnvsEnabled" @update:model-value="onAllEnvsChange" id="all-envs" class="scale-90" /><Label for="all-envs" class="text-[11px] font-medium cursor-pointer">全量注入</Label></div></div>
                </div>
                <div v-if="!allEnvsEnabled" class="grid grid-cols-1 sm:grid-cols-4 items-start gap-3">
                  <Label class="sm:text-right text-sm font-medium pt-2.5">按需包含</Label>
                  <div class="sm:col-span-3 space-y-2">
                    <Popover>
                      <PopoverTrigger as-child>
                        <Button variant="outline" class="w-full justify-between h-9 bg-muted/10 border-muted-foreground/15 text-xs rounded-xl">
                          <span class="text-muted-foreground">选择关联的环境变量...</span>
                          <ChevronDown class="h-4 w-4 opacity-30" />
                        </Button>
                      </PopoverTrigger>
                      <PopoverContent class="p-0 w-[calc(100vw-32px)] sm:w-[480px] md:w-[540px] max-h-[480px] overflow-hidden rounded-2xl shadow-2xl border-primary/10 transition-all duration-300" 
                        align="center" :align-offset="0" :side-offset="12">
                        <div class="px-4 py-3.5 border-b bg-muted/20 backdrop-blur-md sticky top-0 z-10">
                          <div class="relative group">
                            <Search class="absolute left-3 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground group-focus-within:text-primary transition-colors duration-300" />
                            <Input v-model="envSearchQuery" placeholder="输入关键字搜索变量名、备注或标签..." 
                              class="pl-9 h-9 bg-background/50 border-primary/10 focus:border-primary/30 transition-all rounded-lg text-[13px]" />
                          </div>
                        </div>
                        <ScrollArea class="h-[320px] px-2 py-1.5 overflow-x-hidden">
                          <div v-if="filteredEnvVars.length === 0" class="py-16 text-center text-xs text-muted-foreground flex flex-col items-center gap-3 animate-in fade-in duration-500">
                            <div class="h-10 w-10 rounded-full bg-muted/30 flex items-center justify-center mb-1">
                               <Search class="h-5 w-5 opacity-20" />
                            </div>
                            未找到符合条件的变量
                          </div>
                          <div v-for="env in filteredEnvVars" :key="env.id" @click.stop="addEnv(env.id)"
                            class="flex flex-col p-2.5 rounded-lg hover:bg-primary/5 cursor-pointer transition-all duration-300 border border-transparent hover:border-primary/10 mb-0.5 group relative">
                            <div class="flex items-center justify-between mb-1">
                              <div class="flex items-center gap-2 min-w-0">
                                <component :is="env.type === 'secret' ? Lock : Variable" 
                                  :class="cn('h-3.5 w-3.5 shrink-0', env.type === 'secret' ? 'text-amber-500' : 'text-blue-500/60')" />
                                <code class="text-[11px] font-mono font-bold bg-muted/60 px-1.5 py-0.5 rounded text-foreground/80 group-hover:bg-primary/10 group-hover:text-primary transition-all truncate border border-transparent group-hover:border-primary/20">
                                  {{ env.name }}
                                </code>
                                <Badge v-if="env.type === 'secret'" variant="outline" class="h-4 px-1.5 text-[9px] border-amber-500/20 bg-amber-500/5 text-amber-600 font-bold uppercase tracking-tight scale-90">
                                  加密变量
                                </Badge>
                                <div v-if="env.tags" class="flex items-center gap-1 overflow-hidden ml-1">
                                  <span v-for="tag in env.tags.split(',').filter(Boolean).slice(0, 3)" :key="tag" class="truncate text-[9px] leading-none px-1 py-0.5 bg-secondary text-secondary-foreground rounded border">{{ tag }}</span>
                                </div>
                              </div>
                              <div class="flex items-center gap-2 scale-75 opacity-0 group-hover:opacity-100 group-hover:translate-x-0 translate-x-2 transition-all duration-300 shrink-0">
                                <Plus class="h-4 w-4 text-primary" />
                              </div>
                            </div>
                            <div class="text-[10px] text-muted-foreground/50 line-clamp-1 leading-relaxed group-hover:text-muted-foreground transition-colors ml-6 pl-1.5 border-l-2 border-transparent group-hover:border-primary/5 italic truncate">
                              {{ env.remark || "暂无备注" }}
                            </div>
                            <div class="absolute left-0 top-1/2 -translate-y-1/2 w-0.5 h-0 bg-primary/40 rounded-full group-hover:h-6 transition-all duration-300" />
                          </div>
                        </ScrollArea>
                      </PopoverContent>
                    </Popover>
                    <div v-if="selectedEnvs.length > 0" class="flex flex-wrap gap-2 p-3 rounded-xl bg-muted/10 border border-muted-foreground/10 min-h-12"><div v-for="env in selectedEnvs" :key="env?.id" :title="env?.remark" class="flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-background border border-muted-foreground/15 text-[11px] font-mono font-medium">{{ env?.name }}<X class="h-2.5 w-2.5 cursor-pointer" @click="removeEnv(env!.id)" /></div></div>
                  </div>
                </div>
              </div>
            </details>
            <details class="rounded-xl border p-4">
              <summary class="cursor-pointer text-sm font-semibold">执行策略与日志清理</summary>
              <TaskAdvancedConfig class="mt-4" v-model="form" :show-random="selectedTriggerType === TRIGGER_TYPE.CRON" :show-retry="!isWebhook" />
            </details>
            <details v-if="isAdmin" class="rounded-xl border p-4">
              <summary class="cursor-pointer text-sm font-semibold">运行通知</summary>
              <TaskNotificationConfig class="mt-4" ref="notificationConfigRef" :task-id="isEdit ? task?.id : undefined" />
            </details>
          </div>
        </ScrollArea>
        <div class="flex items-center justify-between px-4 sm:px-6 py-4 bg-muted/20 border-t shrink-0 backdrop-blur-sm">
          <div class="flex gap-2 items-center">
            <Switch id="task-enabled" :model-value="form.enabled !== false" @update:model-value="form.enabled = $event" />
            <Label for="task-enabled">{{ form.enabled === false ? '停用' : '启用' }}</Label>
          </div>
          <div class="flex gap-2">
            <Button :disabled="saving" variant="outline" size="sm" class="hover:bg-muted font-medium text-xs px-6" @click="emit('update:open', false)">取消</Button>
            <Button size="sm" class="px-5" :disabled="saving || initializing" @click="save">{{ saving ? '保存中…' : '确定保存' }}</Button>
          </div>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
:deep(*) {
  text-rendering: optimizeLegibility;
}
:deep(label) {
  text-rendering: optimizeLegibility;
  letter-spacing: 0.01em;
}
</style>

