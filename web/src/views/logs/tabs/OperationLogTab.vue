<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RefreshCw } from 'lucide-vue-next'
import { toast } from 'vue-sonner'
import { request } from '@/api'
import type { Member } from '@/access'
import { Button } from '@/components/ui/button'
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from '@/components/ui/select'
import Pagination from '@/components/Pagination.vue'

interface Operation { id: string; username: string; method: string; route: string; target: string; status: number; created_at: string }
const actions: Record<string, string> = {
  'POST /accounts': '新建账号', 'PUT /accounts/:id': '更新账号', 'POST /settings/password': '修改登录凭据',
  'POST /tasks': '新建任务', 'PUT /tasks/:id': '修改任务', 'PATCH /tasks/:id': '修改任务状态', 'DELETE /tasks/:id': '删除任务',
  'POST /execute/task/:id': '运行任务', 'POST /tasks/stop/:logID': '停止任务',
  'POST /tasks/:id/webhook-secret': '重置 Webhook 密钥', 'POST /files/content': '保存脚本',
  'POST /env': '新建变量', 'PUT /env/:id': '修改变量', 'DELETE /env/:id': '删除变量',
  'PUT /settings/site': '修改站点设置', 'PUT /settings/scheduler': '修改调度设置',
  'POST /settings/site/trim-cache': '回收缓存', 'POST /settings/site/openapi-token/generate': '生成接口令牌',
  'POST /settings/backup': '创建备份', 'POST /settings/restore': '恢复备份',
  'POST /auth/logout': '退出登录', 'GET /terminal/ws': '打开终端',
  'POST /tags': '新建标签', 'PUT /tags/:id': '修改标签', 'DELETE /tags/:id': '删除标签',
  'POST /tasks/batch-update': '批量修改任务', 'POST /tasks/batch-delete': '批量删除任务',
  'POST /system/import': '导入数据', 'POST /system/export': '导出数据', 'GET /settings/backup/download': '下载备份',
  'POST /execute/command': '执行命令', 'PUT /settings/:section': '修改设置',
  'POST /files/create': '新建文件', 'POST /files/delete': '删除文件', 'POST /mise/sync': '同步运行环境',
}
const members = ref<Member[]>([])
const names = computed(() => new Map(members.value.map(m => [m.id, m.username])))
const logs = ref<Operation[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const member = ref('all')
const result = ref('all')
const loading = ref(false)
let latest = 0
async function load(next = 1) {
  const current = ++latest
  loading.value = true
  const query = new URLSearchParams({ page: String(next), page_size: String(pageSize.value) })
  if (member.value !== 'all') query.set('user_id', member.value)
  if (result.value !== 'all') query.set('result', result.value)
  try {
    const rows = await request<{ data: Operation[]; total: number }>('/accounts/operations?' + query)
    if (current !== latest) return
    logs.value = rows.data
    page.value = next
    total.value = rows.total
  } catch (e) {
    if (current !== latest) return
    logs.value = []
    total.value = 0
    toast.error((e as Error).message)
  } finally { if (current === latest) loading.value = false }
}
onMounted(async () => {
  try { members.value = await request<Member[]>('/accounts') }
  catch (e) { toast.error((e as Error).message) }
})
watch([member, result, pageSize], () => load(), { immediate: true })
</script>

<template>
  <section class="space-y-5">
    <div class="flex">
      <div class="flex gap-2 w-full sm:w-auto">
        <Select v-model="member">
          <SelectTrigger aria-label="按成员筛选" class="flex-1 min-w-0 sm:w-44 sm:flex-none"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="all">全部成员</SelectItem>
            <SelectItem v-for="m in members" :key="m.id" :value="m.id">{{ m.username }}</SelectItem>
          </SelectContent>
        </Select>
        <Select v-model="result">
          <SelectTrigger aria-label="按结果筛选" class="w-28"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="all">全部结果</SelectItem>
            <SelectItem value="success">成功</SelectItem>
            <SelectItem value="failure">失败</SelectItem>
          </SelectContent>
        </Select>
        <Button size="icon" variant="outline" aria-label="刷新操作日志" :disabled="loading" @click="load(page)"><RefreshCw :class="{ 'animate-spin': loading }" /></Button>
      </div>
    </div>
    <div class="panel-table divide-y" :aria-busy="loading">
      <div class="hidden md:grid grid-cols-[11rem_minmax(0,1fr)_minmax(0,2fr)_minmax(0,1fr)_6rem] panel-table-head gap-4">
        <span>操作时间</span><span>成员</span><span>操作 / 接口</span><span>目标</span><span>结果</span>
      </div>
      <div v-if="!logs.length" class="panel-table-empty">
        {{ loading ? '正在加载…' : member !== 'all' || result !== 'all' ? '没有匹配的操作日志' : '暂无操作日志' }}
      </div>
      <div v-for="row in logs" :key="row.id" class="grid grid-cols-[minmax(0,1fr)_auto] md:grid-cols-[11rem_minmax(0,1fr)_minmax(0,2fr)_minmax(0,1fr)_6rem] gap-2 md:gap-4 panel-table-row">
        <time class="text-xs text-muted-foreground tabular-nums col-start-2 row-start-1 md:col-auto md:row-auto">{{ row.created_at }}</time>
        <span class="truncate font-medium" :title="row.username">{{ row.username }}</span>
        <div class="min-w-0">
          <p>{{ actions[row.method + ' ' + row.route] || '接口调用' }}</p>
          <p class="text-xs mt-1 font-mono text-muted-foreground break-all">{{ row.method }} {{ row.route }}</p>
        </div>
        <span class="break-all text-xs text-muted-foreground col-span-2 md:col-auto" :class="{ 'hidden md:block': !row.target }">
          <span class="md:hidden">目标 · </span>{{ (row.route.startsWith('/accounts') && names.get(row.target)) || row.target || '—' }}
        </span>
        <span class="col-start-2 row-start-2 justify-self-end md:justify-self-start md:col-auto md:row-auto text-xs font-medium px-2 py-1 rounded-md" :class="row.status >= 400 ? 'bg-destructive/10 text-destructive' : 'text-emerald-700 dark:text-emerald-400 bg-emerald-500/10'">{{ row.status >= 400 ? '失败' : '成功' }} · {{ row.status }}</span>
      </div>
      <Pagination v-if="total" :total="total" :page="page" :page-size="pageSize" @update:page="load" @update:page-size="pageSize = $event" />
    </div>
  </section>
</template>
