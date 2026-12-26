<script setup lang="ts">

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import TagInput from '@/components/TagInput.vue'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Search, Tag, ChevronDown, RefreshCw, Plus, GitBranch, Terminal,
  Layers
} from 'lucide-vue-next'
import { TASK_TYPE, TASK_TYPE_CONFIG } from '@/constants'

defineProps<{
  filterName: string
  filterTags: string
  filterType: string
  loading: boolean
}>()

defineEmits<{
  'update:filterName': [value: string]
  'update:filterTags': [value: string]
  'update:filterType': [value: string]
  'search': []
  'typeChange': []
  'refresh': []
  'openCreateTask': []
  'openCreateRepo': []
}>()


function blurActive() {
  if (typeof document !== 'undefined' && document.activeElement instanceof HTMLElement) {
    document.activeElement.blur()
  }
}
</script>

<template>
  <div class="panel-list-heading">
    <div class="shrink-0">
      <h2 class="text-xl sm:text-2xl font-bold tracking-tight">{{ filterType === TASK_TYPE.REPO ? '脚本订阅' : '任务管理' }}</h2>
      <p class="text-muted-foreground text-sm mt-1">{{ filterType === TASK_TYPE.REPO ? '管理脚本来源和同步计划' : '管理定时、Webhook 和服务启动任务' }}</p>
    </div>

    <!-- 右侧操作与筛选 -->
    <div class="flex flex-row items-center flex-wrap gap-2 w-full xl:w-auto xl:ml-auto xl:justify-end">
      <!-- 搜索与标签 -->
      <div class="flex flex-row items-center gap-2 w-full sm:flex-1 xl:flex-none xl:w-auto text-sm">
        <div class="relative flex-1 xl:flex-none xl:w-[240px] group">
          <Search class="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground group-focus-within:text-primary transition-colors" />
          <Input
            :model-value="filterName"
            placeholder="搜索任务..."
            type="search"
            autocomplete="off"
            name="filter_name_input"
            class="h-9 pl-9 w-full bg-muted/20 border-muted-foreground/10 focus:bg-background text-sm"
            @update:model-value="$emit('update:filterName', String($event)); $emit('search')"
          />
        </div>
        <TagInput
          :model-value="filterTags"
          placeholder="搜索标签..."
          :icon="Tag"
          multiple
          class="h-9 flex-1 xl:flex-none xl:w-[180px] bg-muted/20 border-muted-foreground/10 focus:bg-background text-sm"
          @enter="$emit('search')"
          @update:model-value="$emit('update:filterTags', $event); $emit('search')"
        />
      </div>

      <div class="flex items-center gap-1.5 w-full sm:gap-2 sm:w-auto sm:justify-end">

        <!-- 刷新按钮 -->
        <Button variant="outline" size="icon" class="order-1 h-9 w-9 shrink-0" :disabled="loading" title="刷新" @click="$emit('refresh')">
          <RefreshCw class="h-4 w-4" :class="{ 'animate-spin': loading }" />
        </Button>



        <!-- 统一新建下拉菜单按钮 -->
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button class="order-last shrink-0 px-2.5 xl:px-3.5 h-9 shadow-sm font-medium gap-1 text-sm bg-primary text-primary-foreground hover:bg-primary/90">
              <Plus class="h-4 w-4" />
              <span>新建</span>
              <ChevronDown class="h-3.5 w-3.5 opacity-75" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="w-60 p-1">
            <DropdownMenuItem class="cursor-pointer gap-2.5 py-2" @select="(e: Event) => { e.preventDefault(); blurActive(); $emit('openCreateTask'); }">
              <Terminal class="h-4 w-4 shrink-0" :class="TASK_TYPE_CONFIG[TASK_TYPE.NORMAL]?.color" />
              <div class="flex flex-col min-w-0">
                <span class="font-medium text-sm leading-none mb-1 whitespace-nowrap">新建脚本任务</span>
                <span class="text-[11px] text-muted-foreground leading-none whitespace-nowrap">定时、Webhook 或服务启动</span>
              </div>
            </DropdownMenuItem>
            <DropdownMenuItem class="cursor-pointer gap-2.5 py-2" @select="(e: Event) => { e.preventDefault(); blurActive(); $emit('openCreateRepo'); }">
              <GitBranch class="h-4 w-4 shrink-0" :class="TASK_TYPE_CONFIG[TASK_TYPE.REPO]?.color" />
              <div class="flex flex-col min-w-0">
                <span class="font-medium text-sm leading-none mb-1 whitespace-nowrap">新建订阅</span>
                <span class="text-[11px] text-muted-foreground leading-none whitespace-nowrap">从 Git 仓库或文件链接更新脚本</span>
              </div>
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>

        <!-- 任务类型切换下拉框 -->
        <Select :model-value="filterType" @update:model-value="$emit('update:filterType', String($event)); $emit('typeChange')">
          <SelectTrigger class="h-9 flex-1 sm:flex-none sm:w-[132px] px-2.5 text-sm font-medium bg-muted/20 border-muted-foreground/20 shadow-xs gap-1.5 justify-between">
            <SelectValue placeholder="全部类型">
              <div class="flex items-center gap-2 min-w-0 text-sm">
                <Layers v-if="filterType === 'all'" class="w-4 h-4 shrink-0" :class="TASK_TYPE_CONFIG['all']?.color" />
                <Terminal v-else-if="filterType === TASK_TYPE.NORMAL" class="w-4 h-4 shrink-0" :class="TASK_TYPE_CONFIG[TASK_TYPE.NORMAL]?.color" />
                <GitBranch v-else-if="filterType === TASK_TYPE.REPO" class="w-4 h-4 shrink-0" :class="TASK_TYPE_CONFIG[TASK_TYPE.REPO]?.color" />
                <span class="truncate whitespace-nowrap">{{ filterType === 'all' ? '全部类型' : filterType === TASK_TYPE.REPO ? '脚本订阅' : '脚本任务' }}</span>
              </div>
            </SelectValue>
          </SelectTrigger>
          <SelectContent align="end" class="w-[152px] min-w-[152px] p-1 text-sm font-medium">
            <SelectItem value="all" class="py-1.5 pl-2.5 pr-8 text-sm">
              <div class="flex items-center gap-2 whitespace-nowrap">
                <Layers class="w-4 h-4 shrink-0" :class="TASK_TYPE_CONFIG['all']?.color" />
                <span>全部类型</span>
              </div>
            </SelectItem>
            <SelectItem :value="TASK_TYPE.NORMAL" class="py-1.5 pl-2.5 pr-8 text-sm">
              <div class="flex items-center gap-2 whitespace-nowrap">
                <Terminal class="w-4 h-4 shrink-0" :class="TASK_TYPE_CONFIG[TASK_TYPE.NORMAL]?.color" />
                <span>脚本任务</span>
              </div>
            </SelectItem>
            <SelectItem :value="TASK_TYPE.REPO" class="py-1.5 pl-2.5 pr-8 text-sm">
              <div class="flex items-center gap-2 whitespace-nowrap">
                <GitBranch class="w-4 h-4 shrink-0" :class="TASK_TYPE_CONFIG[TASK_TYPE.REPO]?.color" />
                <span>脚本订阅</span>
              </div>
            </SelectItem>
          </SelectContent>
        </Select>
      </div>
    </div>
  </div>
</template>
