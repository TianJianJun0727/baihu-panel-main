<script setup lang="ts">
import { ref, onMounted, computed, onUnmounted } from 'vue'
import { Button } from '@/components/ui/button'
import { RefreshCw, BookOpen, Eraser, Copy, Check } from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import XTerminal from '@/components/XTerminal.vue'
import { copyToClipboard } from '@/utils/clipboard'
import { api } from '@/api'

const terminalRef = ref<InstanceType<typeof XTerminal> | null>(null)
const loading = ref(true)
const cmds = ref<{ name: string, description: string }[]>([])
const windowWidth = ref(window.innerWidth)
const updateWidth = () => { windowWidth.value = window.innerWidth }

onMounted(async () => {
  window.addEventListener('resize', updateWidth)
  try {
    const res = await api.terminal.cmds()
    cmds.value = res
  } catch (error) {
    console.error('Failed to load terminal commands', error)
  } finally {
    loading.value = false
  }
})

onUnmounted(() => {
  window.removeEventListener('resize', updateWidth)
})

const terminalFontSize = computed(() => {
  if (windowWidth.value < 1024) return 13
  return 14
})

const isReconnecting = ref(false)

function reconnect() {
  isReconnecting.value = true
  terminalRef.value?.reconnect()
  // Add a slight delay to the animation so it's visible even for fast reconnections
  setTimeout(() => {
    isReconnecting.value = false
  }, 1000)
}

const statusState = ref<{ text: string; type: 'success' | 'error' | 'info' } | null>(null)

const copiedCommand = ref<string | null>(null)
const handleCopy = async (text: string) => {
  const success = await copyToClipboard(text)
  if (success) {
    copiedCommand.value = text
    setTimeout(() => {
      if (copiedCommand.value === text) {
        copiedCommand.value = null
      }
    }, 2000)
  }
}
</script>

<template>
  <div class="flex flex-col flex-1 min-h-[320px] gap-5">
    <div class="panel-list-heading">
      <div>
        <h1 class="text-xl sm:text-2xl font-bold tracking-tight text-foreground">在线终端</h1>
        <p class="text-muted-foreground text-sm mt-1">在本机执行命令，查看实时输出。</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Popover>
          <PopoverTrigger as-child>
            <Button variant="outline" class="px-2 sm:px-3 gap-1.5">
              <BookOpen class="size-[18px]" />内置命令
            </Button>
          </PopoverTrigger>
          <PopoverContent align="end" :collision-padding="16" :side-offset="8" class="w-[min(400px,calc(100vw-2rem))] p-2">
            <div class="flex items-center justify-between px-2 py-2 border-b">
              <h4 class="text-sm font-medium">内置命令（{{ cmds.length }}）</h4>
              <span class="text-xs text-muted-foreground">点击复制</span>
            </div>
            <div v-if="!cmds.length" class="text-sm text-muted-foreground p-3">
              {{ loading ? '加载中…' : '暂无可用命令' }}
            </div>
            <div v-else class="max-h-72 overflow-y-auto mt-1">
              <button v-for="cmd in cmds" :key="cmd.name" type="button"
                class="flex items-center gap-3 w-full rounded-md px-2 py-2 text-left hover:bg-muted focus-visible:bg-muted"
                @click="handleCopy(`baihu ${cmd.name}`)">
                <span class="flex-1 min-w-0 break-words">
                  <code class="text-sm font-medium">baihu {{ cmd.name }}</code>
                  <span class="block text-xs text-muted-foreground mt-0.5">{{ cmd.description }}</span>
                </span>
                <Check v-if="copiedCommand === `baihu ${cmd.name}`" class="size-4 text-green-500" aria-label="已复制" />
                <Copy v-else class="size-4 text-muted-foreground" />
              </button>
            </div>
          </PopoverContent>
        </Popover>
        <Button variant="outline" class="px-2 sm:px-3 gap-1.5" @click="terminalRef?.clear()">
          <Eraser class="size-[18px]" />清屏
        </Button>
        <Button variant="outline" class="px-2 sm:px-3 gap-1.5" @click="reconnect" :disabled="isReconnecting">
          <RefreshCw class="size-[18px]" :class="{ 'animate-spin': isReconnecting }" />重新连接
        </Button>
      </div>
    </div>
    <div class="flex-1 min-h-0 flex flex-col rounded-xl overflow-hidden border border-[#3c3c3c] bg-[#1e1e1e]">
      <div v-if="statusState" role="status" class="flex items-center gap-2 h-10 shrink-0 px-3 sm:px-4 bg-[#252526] text-gray-200 text-sm border-b border-[#3c3c3c]">
        <span class="size-2 rounded-full" :class="{
          'bg-green-400': statusState.type === 'success',
          'bg-red-400': statusState.type === 'error',
          'bg-blue-400': statusState.type === 'info',
        }" />
        {{ statusState.text }}
      </div>
      <div class="flex-1 min-h-0 overflow-hidden px-3 py-3 sm:px-4">
        <XTerminal ref="terminalRef" :font-size="terminalFontSize" @status-change="statusState = $event" />
      </div>
    </div>
  </div>
</template>
