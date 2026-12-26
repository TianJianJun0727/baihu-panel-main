<script setup lang="ts">
import { ref, watch } from 'vue'
import BaihuDialog from '@/components/ui/BaihuDialog.vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Loader2 } from 'lucide-vue-next'
import type { Task } from '@/api'
import { TASK_TYPE } from '@/constants'

const props = defineProps<{
  openDelete: boolean
  openBatchDelete: boolean
  targetTask?: Task | null
  batchCount?: number
  loading?: boolean
}>()

const emit = defineEmits<{
  'update:openDelete': [value: boolean]
  'update:openBatchDelete': [value: boolean]
  'confirmDelete': [deleteFiles: boolean, cleanEnvs: boolean]
  'confirmBatchDelete': []
}>()

const deleteFiles = ref(false)

watch(() => props.openDelete, (open) => {
  if (!open) {
    deleteFiles.value = false
  }
})

function handleDeleteSingle() {
  if (props.loading) return
    emit('confirmDelete', deleteFiles.value, false)
}
</script>

<template>
  <!-- 删除单个任务 -->
  <BaihuDialog :open="openDelete" title="确认删除任务" @update:open="!loading && $emit('update:openDelete', $event)">
    <div class="space-y-3 py-1">
      <div class="text-xs text-muted-foreground leading-relaxed">
        确定要删除任务 <b class="text-foreground font-semibold">{{ targetTask?.name }}</b> 吗？
      </div>

      <div class="text-xs text-destructive font-medium">
        ⚠️ 此操作无法撤销。
      </div>
    </div>
    <template #footer>
      <div class="flex items-center justify-between w-full gap-4">
        <div v-if="targetTask?.type === TASK_TYPE.REPO" class="flex items-center gap-2 mr-auto">
          <Checkbox id="delete-files" v-model:checked="deleteFiles" :disabled="loading" />
          <Label for="delete-files" class="text-sm font-medium text-destructive cursor-pointer select-none">
            同时物理删除仓库文件夹
          </Label>
        </div>
        <div class="flex justify-end gap-2 ml-auto">
          <Button variant="ghost" size="sm" :disabled="loading" @click="$emit('update:openDelete', false)">取消</Button>
          <Button variant="destructive" size="sm" :disabled="loading" @click="handleDeleteSingle">
            <Loader2 v-if="loading" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
            <span>{{ loading ? '正在删除...' : '确定删除' }}</span>
          </Button>
        </div>
      </div>
    </template>
  </BaihuDialog>

  <!-- 批量删除确认 -->
  <BaihuDialog :open="openBatchDelete" title="确认批量删除" @update:open="!loading && $emit('update:openBatchDelete', $event)">
    <div class="text-xs text-muted-foreground leading-relaxed py-2 space-y-2">
      <div v-if="batchCount && batchCount > 0">
        确定要批量删除已选中的 <strong class="text-destructive font-bold text-sm">{{ batchCount }}</strong> 个任务吗？
      </div>
      <div v-else>
        确定要批量删除当前筛选出来的所有任务吗？
      </div>
      <div class="p-2.5 rounded-lg bg-destructive/10 border border-destructive/20 text-destructive text-xs">
        ⚠️ 操作不可撤销，被删除的任务将停止调度并移除记录。
      </div>
    </div>
    <template #footer>
      <Button variant="ghost" size="sm" :disabled="loading" @click="$emit('update:openBatchDelete', false)">取消</Button>
      <Button variant="destructive" size="sm" class="shadow-lg shadow-destructive/20 font-semibold" :disabled="loading" @click="$emit('confirmBatchDelete')">
        <Loader2 v-if="loading" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
        <span>{{ loading ? '正在删除...' : (batchCount && batchCount > 0 ? `确认删除 (${batchCount})` : '确认全量删除') }}</span>
      </Button>
    </template>
  </BaihuDialog>
</template>
