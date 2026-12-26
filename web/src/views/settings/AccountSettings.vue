<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { Plus, Users, History } from 'lucide-vue-next'
import { request } from '@/api'
import { currentMember, roles, type Member, type Role } from '@/access'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import Pagination from '@/components/Pagination.vue'

interface Account extends Member { disabled: boolean; otp_enabled: boolean }
interface Operation { id: string; username: string; method: string; route: string; target: string; status: number; created_at: string }
const actions: Record<string, string> = {
  'POST /accounts': '新建账号', 'PUT /accounts/:id': '更新账号', 'POST /settings/password': '修改登录凭据',
  'POST /tasks': '新建任务', 'PUT /tasks/:id': '修改任务', 'DELETE /tasks/:id': '删除任务',
  'POST /execute/task/:id': '运行任务', 'POST /tasks/stop/:logID': '停止任务',
  'POST /tasks/:id/webhook-secret': '重置 Webhook 密钥', 'POST /files/content': '保存脚本',
  'POST /env': '新建变量', 'PUT /env/:id': '修改变量', 'DELETE /env/:id': '删除变量',
  'POST /settings/backup': '创建备份', 'POST /settings/restore': '恢复备份',
  'POST /auth/logout': '退出登录', 'GET /terminal/ws': '打开终端',
}
const members = ref<Account[]>([])
const logs = ref<Operation[]>([])
const total = ref(0)
const page = ref(1)
const filter = ref('')
const showLogs = ref(false)
const open = ref(false)
const busy = ref(false)
const initial = () => ({ id: '', username: '', role: 'viewer' as Role, disabled: false, password: '' })
const form = ref(initial())

async function loadMembers() {
  try { members.value = await request<Account[]>('/accounts') }
  catch (e) { toast.error((e as Error).message) }
}
async function loadLogs(next = 1) {
  showLogs.value = true
  try {
    const query = new URLSearchParams({ user_id: filter.value, page: String(next), page_size: '20' })
    const result = await request<{ data: Operation[]; total: number }>('/accounts/operations?' + query)
    logs.value = result.data
    page.value = next
    total.value = result.total
  } catch (e) { toast.error((e as Error).message) }
}
function edit(member?: Account) {
  form.value = { ...initial(), ...member }
  open.value = true
}
async function save() {
  if (busy.value) return
  busy.value = true
  const { id, username, role, disabled, password } = form.value
  try {
    await request(id ? '/accounts/' + id : '/accounts', {
      method: id ? 'PUT' : 'POST', body: JSON.stringify({ username, role, disabled, password })
    })
    open.value = false
    form.value = initial()
    toast.success(id ? '账号已更新，原会话已失效' : '账号已创建')
    await loadMembers()
  } catch (e) { toast.error((e as Error).message) }
  finally { busy.value = false }
}
onMounted(loadMembers)
</script>

<template>
  <section class="rounded-xl border bg-card p-4 sm:p-6 space-y-4">
    <div class="flex flex-wrap gap-2 items-center">
      <h3 class="font-semibold mr-auto">{{ showLogs ? '操作日志' : '共享成员' }}</h3>
      <Button v-if="showLogs" variant="outline" @click="showLogs = false"><Users class="size-4" />成员列表</Button>
      <template v-else>
        <Button variant="outline" @click="loadLogs()"><History class="size-4" />操作日志</Button>
        <Button @click="edit()"><Plus class="size-4" />新建账号</Button>
      </template>
    </div>
    <template v-if="!showLogs">
      <p class="text-sm text-muted-foreground">所有成员共享任务和执行日志。仅向可信成员授予操作员或管理员权限。</p>
      <div v-for="member in members" :key="member.id" class="flex gap-3 items-center border-t pt-4 text-sm">
        <div class="min-w-0 flex-1">
          <div class="truncate font-medium">{{ member.username }} {{ member.id === currentMember?.id ? '（我）' : '' }}</div>
          <div class="text-xs text-muted-foreground mt-1">{{ roles[member.role] || member.role }} · {{ member.otp_enabled ? '已开启两步验证' : '未开启两步验证' }}</div>
        </div>
        <span :class="member.disabled ? 'text-muted-foreground' : 'text-emerald-600'">{{ member.disabled ? '已停用' : '正常' }}</span>
        <Button variant="outline" size="sm" :disabled="member.id === currentMember?.id" @click="edit(member)">编辑</Button>
      </div>
    </template>
    <template v-else>
      <select v-model="filter" class="border bg-background rounded-md p-2 text-sm" aria-label="按成员筛选" @change="loadLogs()">
        <option value="">全部成员</option>
        <option v-for="m in members" :key="m.id" :value="m.id">{{ m.username }}</option>
      </select>
      <p v-if="!logs.length" class="text-sm text-muted-foreground">暂无操作记录</p>
      <div v-for="row in logs" :key="row.id" class="border-t pt-3 text-sm space-y-1">
        <div class="flex justify-between gap-2"><strong class="truncate">{{ row.username }} · {{ actions[row.method + ' ' + row.route] || row.route }}</strong><time class="text-muted-foreground text-xs">{{ row.created_at }}</time></div>
        <p class="break-all font-mono text-xs"><span :class="row.status >= 400 ? 'text-destructive' : 'text-emerald-600'">{{ row.status }}</span> {{ row.method }} {{ row.route }} {{ row.target }}</p>
      </div>
      <Pagination :total="total" :page="page" :page-size="20" :show-size-changer="false" @update:page="loadLogs" />
    </template>
    <Dialog v-model:open="open" @update:open="value => { if (!value) form.password = '' }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader><DialogTitle>{{ form.id ? '编辑账号' : '新建账号' }}</DialogTitle></DialogHeader>
        <form class="space-y-4 text-sm" @submit.prevent="save">
          <label class="grid gap-2">用户名<Input v-model.trim="form.username" :disabled="!!form.id" required maxlength="100" autocomplete="off" /></label>
          <label class="grid gap-2">角色
            <select v-model="form.role" class="border rounded-md p-2 bg-background" required>
              <option v-for="(label, key) in roles" :key="key" :value="key">{{ label }}</option>
            </select>
          </label>
          <p class="text-muted-foreground text-xs leading-5">{{ form.role === 'operator' ? '可管理任务、脚本、标签和环境变量。脚本具有面板进程的系统权限，可访问本机文件和密钥。' : form.role === 'admin' ? '拥有全部权限，包括管理其他账号和系统配置。' : '可查看任务和执行日志。日志可能包含脚本输出的敏感信息。' }}</p>
          <label class="grid gap-2">{{ form.id ? '重置密码（留空保持原密码）' : '初始密码' }}
            <Input v-model="form.password" type="password" autocomplete="new-password" :required="!form.id" placeholder="8 到 72 字节" />
          </label>
          <label v-if="form.id" class="flex items-center gap-2"><input v-model="form.disabled" type="checkbox" />停用账号</label>
          <div class="flex justify-end gap-2"><Button type="button" variant="outline" @click="open = false">取消</Button><Button type="submit" :disabled="busy">保存</Button></div>
        </form>
      </DialogContent>
    </Dialog>
  </section>
</template>
