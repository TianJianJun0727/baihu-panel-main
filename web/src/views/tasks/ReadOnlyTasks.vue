<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { api, type Task } from '@/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import Pagination from '@/components/Pagination.vue'
const rows = ref<Task[]>([])
const page = ref(1)
const total = ref(0)
const name = ref('')
async function load(next = 1) {
  try {
    const result = await api.tasks.list({ page: next, page_size: 20, name: name.value })
    rows.value = result.data
    page.value = next
    total.value = result.total
  } catch (e) { toast.error((e as Error).message) }
}
onMounted(load)
</script>

<template>
  <div class="space-y-5">
    <h2 class="text-xl font-bold">任务管理</h2>
    <form class="flex gap-2" @submit.prevent="load()">
      <Input v-model="name" class="max-w-sm" placeholder="搜索任务名称" /><Button type="submit" variant="outline">查询</Button>
    </form>
    <div class="divide-y border rounded-xl bg-card">
      <p v-if="!rows.length" class="p-6 text-sm text-muted-foreground">暂无任务</p>
      <div v-for="task in rows" :key="task.id" class="flex items-center gap-3 p-4 text-sm">
        <div class="flex-1 min-w-0">
          <div class="font-medium truncate">{{ task.name }}</div>
          <p class="text-muted-foreground text-xs mt-1">{{ task.trigger_type === 'webhook' ? 'Webhook · 延迟 ' + (task.webhook_delay || 0) + ' 秒' : task.trigger_type === 'baihu_startup' ? '服务启动' : task.schedule || '手动执行' }}</p>
        </div>
        <span class="hidden md:inline text-muted-foreground">上次执行 {{ task.last_run || '—' }}</span>
        <span :class="task.enabled ? 'text-emerald-600' : 'text-muted-foreground'">{{ task.enabled ? '已启用' : '已禁用' }}</span>
        <RouterLink class="text-primary hover:underline" :to="{path:'/history',query:{task_id:task.id}}">执行日志</RouterLink>
      </div>
    </div>
    <Pagination :total="total" :page="page" :page-size="20" :show-size-changer="false" @update:page="load" />
  </div>
</template>
