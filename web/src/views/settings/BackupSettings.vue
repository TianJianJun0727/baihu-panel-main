<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@/api'
import { Button } from '@/components/ui/button'
import { formatDateTime } from '@/utils/date'

const busy = ref(false)
const picker = ref<HTMLInputElement>()
const available = ref(false)
const time = ref('')
async function status() {
  try {
    const result = await api.settings.getBackupStatus()
    available.value = result.has_backup
    time.value = result.backup_time
  } catch (e) { toast.error((e as Error).message) }
}
function download() { window.location.assign(api.settings.downloadBackup()) }
async function backup() {
  busy.value = true
  try {
    await api.settings.createBackup()
    await status()
    toast.success('备份已生成')
  } catch (e) { toast.error((e as Error).message) }
  finally { busy.value = false }
}
async function restore() {
  const file = picker.value?.files?.[0]
  if (!file || !picker.value) return
  picker.value.value = ''
  if (!file.name.toLowerCase().endsWith('.zip')) return toast.error('请选择 ZIP 备份文件')
  if (!window.confirm('恢复「' + file.name + '」将覆盖当前账号、任务、配置和脚本，无法撤销。确定恢复吗？')) return
  busy.value = true
  try {
    await api.settings.restoreBackup(file)
    window.location.reload()
  } catch (e) { toast.error((e as Error).message) }
  finally { busy.value = false }
}
onMounted(status)
</script>

<template>
  <section class="rounded-xl border bg-card p-6 divide-y space-y-5 text-sm">
    <div class="space-y-3">
      <h3 class="font-semibold text-base">数据备份</h3>
      <p class="text-muted-foreground">{{ available ? '可下载备份 · ' + formatDateTime(time) : '暂无可下载的备份' }}</p>
      <div class="flex gap-2">
        <Button :disabled="busy" @click="backup">创建备份</Button>
        <Button v-if="available" variant="outline" :disabled="busy" @click="download">下载 ZIP</Button>
      </div>
      <p class="text-xs text-muted-foreground">下载后服务器会清理备份。请妥善保管文件，并另行保存加密密钥。</p>
    </div>
    <div class="pt-5 space-y-3">
      <h3 class="font-semibold text-base">恢复数据</h3>
      <p class="text-muted-foreground">仅使用可信备份。恢复将覆盖现有数据，请先下载当前备份。恢复后需重新生成 Webhook 密钥。</p>
      <input ref="picker" type="file" class="hidden" accept=".zip" @change="restore" />
      <Button variant="outline" :disabled="busy" @click="picker?.click()">选择备份文件</Button>
    </div>
  </section>
</template>
