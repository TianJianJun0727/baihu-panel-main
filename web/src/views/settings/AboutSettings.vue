<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { api, type AboutInfo } from '@/api'
const info = ref<AboutInfo>()
onMounted(async () => {
  try { info.value = await api.settings.getAbout() }
  catch (error) { toast.error((error as Error).message) }
})
</script>

<template>
  <section class="rounded-xl border bg-card p-6 space-y-4 text-sm">
    <h3 class="font-semibold text-base">白虎面板 · 单机版</h3>
    <dl class="grid grid-cols-[6rem_1fr] gap-y-3">
      <dt class="text-muted-foreground">当前版本</dt><dd>{{ info?.version || '开发版' }}</dd>
      <dt class="text-muted-foreground">构建时间</dt><dd>{{ info?.build_time || '—' }}</dd>
    </dl>
    <p class="border-t pt-4 text-muted-foreground">基于 <a class="text-primary underline" href="https://github.com/engigu/baihu-panel" target="_blank" rel="noopener">engigu/baihu-panel</a> 修改，遵循 Apache License 2.0。</p>
  </section>
</template>
