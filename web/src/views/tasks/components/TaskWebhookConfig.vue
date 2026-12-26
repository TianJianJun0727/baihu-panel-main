<script setup lang="ts">
import { computed, ref } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { copyToClipboard } from '@/utils/clipboard'

const props = defineProps<{ taskId?: string }>()
const delay = defineModel<number>({ default: 0 })
const url = computed(() => props.taskId ? api.tasks.webhookUrl(props.taskId) : '')
const secret = ref('')
const busy = ref(false)

async function rotate() {
  if (!props.taskId || busy.value || !window.confirm('立即生成新密钥？旧密钥和使用它的待执行请求将失效，关闭窗口也无法撤销。')) return
  busy.value = true
  try {
    secret.value = (await api.tasks.rotateWebhookSecret(props.taskId)).secret
  } catch (error) {
    toast.error(error instanceof Error ? error.message : '生成密钥失败')
  } finally {
    busy.value = false
  }
}

async function copy(value: string) {
  if (await copyToClipboard(value)) toast.success('已复制')
  else toast.error('复制失败，请手动复制')
}
</script>

<template>
  <div class="space-y-3 rounded-xl border p-3 text-xs">
    <div class="flex items-center justify-between gap-3">
      <Label for="webhook-delay">触发延迟（秒）</Label>
      <Input id="webhook-delay" type="number" min="0" max="86400" step="1" class="w-28"
        :model-value="delay" @update:model-value="value => delay = Number(value)" />
    </div>
    <p class="text-muted-foreground">0 秒立即调度，最长 24 小时。每次请求独立计时，按接收顺序串行执行。重启会清空队列。</p>
    <template v-if="url">
      <Label>POST 请求地址</Label>
      <div class="flex gap-2">
        <Input readonly :model-value="url" aria-label="Webhook 地址" />
        <Button type="button" variant="outline" size="sm" @click="copy(url)">复制地址</Button>
      </div>
      <p class="text-muted-foreground">将任务密钥填入 GitLab Secret token，或用 X-Webhook-Token 请求头传递。</p>
      <Button type="button" variant="outline" size="sm" :disabled="busy" @click="rotate">生成或重置密钥</Button>
      <template v-if="secret">
        <p>新密钥仅本次可见，请立即保存。</p>
        <div class="flex gap-2">
          <Input readonly :model-value="secret" aria-label="Webhook 密钥" />
          <Button type="button" size="sm" @click="copy(secret)">复制密钥</Button>
        </div>
      </template>
    </template>
    <p v-else>保存后重新编辑任务，即可复制请求地址并生成专属密钥。</p>
  </div>
</template>
