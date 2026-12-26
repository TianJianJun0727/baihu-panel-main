<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { Ellipsis, Eye, EyeOff, Plus, Search, KeyRound, UserRound, UserRoundCheck, UserRoundMinus } from 'lucide-vue-next'
import { request } from '@/api'
import { currentMember, roles, type Member, type Role } from '@/access'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'

interface Account extends Member { disabled: boolean; otp_enabled: boolean }
const descriptions: Record<Role, string> = {
  viewer: '查看任务和执行日志，无法修改或运行任务。日志可能包含敏感信息。',
  operator: '可运行脚本，管理任务、环境变量和标签。脚本能访问本机文件和密钥。',
  admin: '拥有全部权限，包括管理账号、系统配置和在线终端。'
}
const titles = { create: '新建账号', role: '修改角色', password: '重置密码', disable: '停用账号', enable: '启用账号' }
type Action = keyof typeof titles
const members = ref<Account[]>([])
const loading = ref(true)
const query = ref('')
const filtered = computed(() => members.value.filter(m => m.username.toLowerCase().includes(query.value.trim().toLowerCase())))
const open = ref(false)
const busy = ref(false)
const action = ref<Action>('create')
const selected = ref<Account>()
const username = ref('')
const role = ref<Role>('viewer')
const password = ref('')
const visible = ref(false)
const needsPassword = computed(() => action.value === 'create' || action.value === 'password')
const passwordError = computed(() => {
  if (!needsPassword.value || !password.value) return ''
  const size = new TextEncoder().encode(password.value).length
  return !password.value.trim() || size < 8 || size > 72 ? '密码须为 8 到 72 字节，不能全为空格' : ''
})
const canSubmit = computed(() => {
  if (busy.value || !username.value.trim()) return false
  if (needsPassword.value) return !!password.value && !passwordError.value
  return action.value !== 'role' || role.value !== selected.value?.role
})

async function loadMembers() {
  try { members.value = await request<Account[]>('/accounts') }
  catch (e) { toast.error((e as Error).message) }
  finally { loading.value = false }
}
function edit(type: Action, member?: Account) {
  action.value = type
  selected.value = member
  username.value = member?.username ?? ''
  role.value = member?.role ?? 'viewer'
  password.value = ''
  visible.value = false
  open.value = true
}
function close() {
  if (busy.value) return
  password.value = ''
  open.value = false
}
async function save() {
  if (!canSubmit.value) return
  const member = selected.value
  const disabled = action.value === 'disable' || (action.value !== 'enable' && !!member?.disabled)
  busy.value = true
  try {
    await request(member ? '/accounts/' + member.id : '/accounts', {
      method: member ? 'PUT' : 'POST',
      body: JSON.stringify({ username: username.value.trim(), role: role.value, disabled, password: password.value })
    })
    password.value = ''
    open.value = false
    if (!member) query.value = ''
    toast.success(titles[action.value] + '成功')
    await loadMembers()
  } catch (e) { toast.error((e as Error).message) }
  finally { busy.value = false }
}
onMounted(loadMembers)
</script>

<template>
  <section class="space-y-5">
    <div class="panel-list-heading">
      <div>
        <h1 class="text-xl sm:text-2xl font-bold tracking-tight text-foreground">账号管理</h1>
        <p class="text-sm text-muted-foreground mt-1">所有成员共享任务、脚本和执行日志。请仅向可信成员授予操作权限。</p>
      </div>
      <div class="flex w-full sm:w-auto gap-2">
        <div class="relative flex-1 min-w-0 sm:w-48">
          <Search class="absolute left-3 top-2.5 size-4 text-muted-foreground" />
          <Input v-model="query" type="search" class="pl-9" placeholder="搜索用户名" aria-label="搜索用户名" />
        </div>
        <Button @click="edit('create')"><Plus />新建账号</Button>
      </div>
    </div>
    <div class="panel-table divide-y">
      <div class="hidden md:grid grid-cols-[minmax(0,1.6fr)_1fr_1fr_1fr_9rem] panel-table-head">
        <span>用户名</span><span>角色</span><span>两步验证</span><span>状态</span><span class="text-right">操作</span>
      </div>
      <p v-if="!filtered.length" class="panel-table-empty">{{ loading ? '正在加载账号…' : query.trim() ? '没有匹配的账号' : '暂无账号' }}</p>
      <div v-for="member in filtered" :key="member.id" class="grid grid-cols-[minmax(0,1fr)_auto] md:grid-cols-[minmax(0,1.6fr)_1fr_1fr_1fr_9rem] panel-table-row gap-y-2">
        <div class="flex items-center gap-2 min-w-0 pr-3">
          <UserRound class="size-8 p-2 rounded-full bg-muted shrink-0 hidden sm:block" />
          <span class="font-medium truncate" :title="member.username">{{ member.username }}</span>
          <span v-if="member.id === currentMember?.id" class="rounded bg-muted px-1.5 py-0.5 text-xs shrink-0">我</span>
        </div>
        <span class="row-start-2 md:row-auto text-xs md:text-sm">{{ roles[member.role] || member.role }}</span>
        <span class="row-start-3 md:row-auto text-muted-foreground text-xs md:text-sm"><span class="md:hidden">两步验证 · </span>{{ member.otp_enabled ? '已开启' : '未开启' }}</span>
        <span class="flex items-center gap-1.5 justify-self-end md:justify-self-start text-xs" :class="member.disabled ? 'text-muted-foreground' : 'text-emerald-600 dark:text-emerald-400'">
          <span class="size-1.5 rounded-full bg-current" />{{ member.disabled ? '已停用' : '正常' }}
        </span>
        <div class="flex items-center justify-end col-start-2 row-start-2 row-span-2 md:col-auto md:row-auto">
          <Button v-if="member.id === currentMember?.id" size="sm" variant="link" class="px-0" as-child>
            <RouterLink to="/settings">安全设置</RouterLink>
          </Button>
          <template v-else>
            <Button size="sm" variant="ghost" @click="edit('role', member)">修改角色</Button>
            <DropdownMenu>
              <DropdownMenuTrigger as-child><Button size="icon-sm" variant="ghost" :aria-label="member.username + ' 的更多操作'"><Ellipsis /></Button></DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem @select="edit('password', member)"><KeyRound />重置密码</DropdownMenuItem>
                <DropdownMenuItem v-if="member.disabled" @select="edit('enable', member)"><UserRoundCheck />启用账号</DropdownMenuItem>
                <DropdownMenuItem v-else class="text-destructive" @select="edit('disable', member)"><UserRoundMinus />停用账号</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </template>
        </div>
      </div>
      <div v-if="!loading" class="px-4 py-3 text-xs text-muted-foreground">
        共 {{ members.length }} 个账号<span v-if="query.trim()">，匹配 {{ filtered.length }} 个</span>
      </div>
    </div>
    <Dialog :open="open" @update:open="value => { if (!value) close() }">
      <DialogContent class="sm:max-w-md max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{{ titles[action] }}</DialogTitle>
          <DialogDescription class="break-all">{{ selected ? selected.username : '创建本地登录账号，默认仅可查看任务和日志。' }}</DialogDescription>
        </DialogHeader>
        <form class="space-y-4 text-sm" @submit.prevent="save">
          <label v-if="!selected" class="grid gap-2">用户名<Input v-model="username" required maxlength="100" autocomplete="off" placeholder="输入登录用户名" /></label>
          <div v-if="needsPassword" class="space-y-2">
            <label for="member-password">{{ selected ? '新密码' : '初始密码' }}</label>
            <div class="relative">
              <Input id="member-password" v-model="password" class="pr-10" :type="visible ? 'text' : 'password'" autocomplete="new-password" required placeholder="8 到 72 字节" />
              <Button type="button" variant="ghost" size="icon-sm" class="absolute top-0.5 right-1" :aria-label="visible ? '隐藏密码' : '显示密码'" @click="visible = !visible"><EyeOff v-if="visible" /><Eye v-else /></Button>
            </div>
            <p v-if="passwordError" class="text-xs text-destructive">{{ passwordError }}</p>
          </div>
          <fieldset v-if="!selected || action === 'role'" class="space-y-2">
            <legend>账号角色</legend>
            <div class="grid grid-cols-3 gap-2">
              <label v-for="key in (['viewer','operator','admin'] as const)" :key="key" class="cursor-pointer">
                <input v-model="role" class="peer sr-only" type="radio" name="role" :value="key" />
                <span class="block text-center rounded-lg border py-2 text-sm peer-checked:border-primary peer-checked:bg-muted peer-checked:font-semibold peer-focus-visible:ring-2">{{ roles[key] }}</span>
              </label>
            </div>
            <p class="text-muted-foreground text-xs leading-5">{{ descriptions[role] }}</p>
          </fieldset>
          <p v-if="selected" class="text-sm leading-6">{{ action === 'disable' ? '停用后，该成员将退出登录且无法再次登录。已配置的任务会继续运行。' : action === 'enable' ? '启用后，该成员可以使用原有凭据和角色登录。' : '保存后，该成员需要重新登录。' }}</p>
          <div class="flex justify-end gap-2">
            <Button type="button" variant="outline" :disabled="busy" @click="close">取消</Button>
            <Button type="submit" :variant="action === 'disable' ? 'destructive' : 'default'" :disabled="!canSubmit">{{ busy ? '提交中…' : action === 'role' ? '保存角色' : titles[action] }}</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  </section>
</template>
