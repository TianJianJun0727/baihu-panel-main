<script setup lang="ts">
// 消息日志总览入口控制器
import { ref, watch } from 'vue'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Search, RefreshCw, Trash2 } from 'lucide-vue-next'
import LoginLogTab from './tabs/LoginLogTab.vue'
import SystemEventTab from './tabs/SystemEventTab.vue'
import PushLogTab from './tabs/PushLogTab.vue'
import SchedulerLogTab from './tabs/SchedulerLogTab.vue'
import FilterLogTab from './tabs/FilterLogTab.vue'
import { LOG_LEVEL, LOG_STATUS } from '@/api'
import OperationLogTab from './tabs/OperationLogTab.vue'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

const categories = {
  system: '系统事件', operations: '操作日志', login: '登录日志',
  scheduler: '调度日志', push: '推送日志', filter: '过滤日志'
}

const savedTab = localStorage.getItem('baihu_active_log_tab') || ''
const activeTab = ref(Object.keys(categories).includes(savedTab) ? savedTab : 'system')
const systemTabRef = ref()
const pushLogRef = ref()
const loginTabRef = ref()
const schedulerTabRef = ref()
const filterTabRef = ref()

const filters = ref({
  system: { keyword: '', level: 'all' },
  push: { keyword: '', status: 'all' },
  login: { username: '' },
  scheduler: { keyword: '', level: 'all' },
  filter: { keyword: '', level: 'all' }
})

let searchTimer: ReturnType<typeof setTimeout> | null = null

function handleSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    handleRefresh()
  }, 300)
}

const isRefreshing = ref(false)

async function handleRefresh() {
  if (isRefreshing.value) return
  isRefreshing.value = true
  try {
    if (activeTab.value === 'system') await systemTabRef.value?.fetchLogs()
    else if (activeTab.value === 'push') await pushLogRef.value?.fetchLogs()
    else if (activeTab.value === 'login') await loginTabRef.value?.loadLogs()
    else if (activeTab.value === 'scheduler') await schedulerTabRef.value?.fetchLogs()
    else if (activeTab.value === 'filter') await filterTabRef.value?.fetchLogs()
  } finally {
    setTimeout(() => {
      isRefreshing.value = false
    }, 400)
  }
}

function handleClear() {
  if (activeTab.value === 'system' && systemTabRef.value) systemTabRef.value.showClearConfirm = true
  else if (activeTab.value === 'push' && pushLogRef.value) pushLogRef.value.showClearConfirm = true
  else if (activeTab.value === 'scheduler' && schedulerTabRef.value) schedulerTabRef.value.showClearConfirm = true
  else if (activeTab.value === 'filter' && filterTabRef.value) filterTabRef.value.showClearConfirm = true
}

// 切换标签时保存到 localStorage
watch(activeTab, (newTab) => {
  localStorage.setItem('baihu_active_log_tab', newTab)
})

</script>

<template>
  <div class="flex flex-col gap-4 h-full">
    <h2 class="text-xl sm:text-2xl font-bold tracking-tight">系统日志</h2>
    <Tabs v-model="activeTab" class="shrink-0">
      <TabsList class="grid grid-cols-3 sm:grid-cols-6 gap-1 h-auto w-full sm:max-w-3xl">
        <TabsTrigger v-for="(label, key) in categories" :key="key" :value="key" class="text-xs sm:text-sm py-1.5">{{ label }}</TabsTrigger>
      </TabsList>
    </Tabs>
    <OperationLogTab v-if="activeTab === 'operations'" />
    <div v-else class="flex flex-wrap items-center gap-2">

          <div v-if="activeTab !== 'login'" class="relative min-w-32 flex-1 sm:max-w-72 group">
            <Search class="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground group-focus-within:text-primary transition-colors" />
            <Input 
              v-if="activeTab === 'system'"
              v-model="filters.system.keyword" 
              placeholder="搜索系统事件..." 
              class="h-9 pl-9 w-full bg-muted/20 border-muted-foreground/10 focus:bg-background text-sm"
              @input="handleSearch" 
            />
            <Input 
              v-else-if="activeTab === 'push'"
              v-model="filters.push.keyword" 
              placeholder="搜索推送日志..." 
              class="h-9 pl-9 w-full bg-muted/20 border-muted-foreground/10 focus:bg-background text-sm"
              @input="handleSearch" 
            />
            <Input 
              v-else-if="activeTab === 'scheduler'"
              v-model="filters.scheduler.keyword" 
              placeholder="搜索调度日志..." 
              class="h-9 pl-9 w-full bg-muted/20 border-muted-foreground/10 focus:bg-background text-sm"
              @input="handleSearch" 
            />
            <Input 
              v-else-if="activeTab === 'filter'"
              v-model="filters.filter.keyword" 
              placeholder="搜索过滤日志..." 
              class="h-9 pl-9 w-full bg-muted/20 border-muted-foreground/10 focus:bg-background text-sm"
              @input="handleSearch" 
            />
          </div>
          <div v-else class="relative flex-1 sm:w-48 group">
            <Search class="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground group-focus-within:text-primary transition-colors" />
            <Input 
              v-model="filters.login.username" 
              placeholder="搜索用户..." 
              class="h-9 pl-9 w-full bg-muted/20 border-muted-foreground/10 focus:bg-background text-sm"
              @input="handleSearch" 
            />
          </div>

          <!-- 系统事件 级别筛选 -->
          <div v-if="activeTab === 'system' || activeTab === 'scheduler'" class="relative w-[112px] sm:w-28 shrink-0">
            <Select v-model="filters[activeTab].level" @update:model-value="handleRefresh">
              <SelectTrigger class="h-9 w-full text-xs sm:text-sm bg-muted/20 border-muted-foreground/10">
                <SelectValue placeholder="级别" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">所有级别</SelectItem>
                <SelectItem :value="LOG_LEVEL.INFO">信息</SelectItem>
                <SelectItem :value="LOG_LEVEL.WARNING">警告</SelectItem>
                <SelectItem :value="LOG_LEVEL.ERROR">错误</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <!-- 过滤日志 级别筛选 -->
          <div v-if="activeTab === 'filter'" class="relative w-[112px] sm:w-28 shrink-0">
            <Select v-model="filters.filter.level" @update:model-value="handleRefresh">
              <SelectTrigger class="h-9 w-full text-xs sm:text-sm bg-muted/20 border-muted-foreground/10">
                <SelectValue placeholder="级别" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">所有级别</SelectItem>
                <SelectItem :value="LOG_LEVEL.INFO">信息</SelectItem>
                <SelectItem :value="LOG_LEVEL.WARNING">警告</SelectItem>
                <SelectItem :value="LOG_LEVEL.ERROR">错误</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <!-- 推送日志 状态筛选 -->
          <div v-if="activeTab === 'push'" class="relative w-[112px] sm:w-28 shrink-0">
            <Select v-model="filters.push.status" @update:model-value="handleRefresh">
              <SelectTrigger class="h-9 w-full text-xs sm:text-sm bg-muted/20 border-muted-foreground/10">
                <SelectValue placeholder="状态" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">所有状态</SelectItem>
                <SelectItem :value="LOG_STATUS.SUCCESS">发送成功</SelectItem>
                <SelectItem :value="LOG_STATUS.FAILED">发送失败</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <!-- 功能按钮组合：保持 h-9 w-9 纯正方图标按钮，精致利落 -->
          <div class="flex items-center gap-2 shrink-0">
            <button type="button" class="inline-flex items-center justify-center h-9 w-9 rounded-md border border-border bg-background hover:bg-accent hover:text-accent-foreground shadow-sm transition-all cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed" :disabled="isRefreshing" @click="handleRefresh" title="刷新数据">
              <RefreshCw class="h-4 w-4 block" :class="{ 'animate-spin': isRefreshing }" />
            </button>

            <button v-if="activeTab !== 'login'" type="button" class="inline-flex items-center justify-center h-9 w-9 rounded-md border border-destructive/20 bg-background text-destructive hover:bg-destructive/10 shadow-sm transition-colors cursor-pointer" @click="handleClear" title="清空记录">
              <Trash2 class="h-4 w-4 block" />
            </button>
          </div>
    </div>

    <div v-if="activeTab !== 'operations'" class="flex-1 min-h-0">
      <div v-if="activeTab === 'system'" class="h-full">
        <SystemEventTab ref="systemTabRef" :filters="filters.system" />
      </div>

      <div v-if="activeTab === 'scheduler'" class="h-full">
        <SchedulerLogTab ref="schedulerTabRef" :filters="filters.scheduler" />
      </div>

      <div v-if="activeTab === 'push'" class="h-full">
        <PushLogTab ref="pushLogRef" :filters="filters.push" />
      </div>

      <div v-if="activeTab === 'filter'" class="h-full">
        <FilterLogTab ref="filterTabRef" :filters="filters.filter" />
      </div>

      <div v-if="activeTab === 'login'" class="h-full">
        <LoginLogTab ref="loginTabRef" :username="filters.login.username" />
      </div>
    </div>
  </div>
</template>
