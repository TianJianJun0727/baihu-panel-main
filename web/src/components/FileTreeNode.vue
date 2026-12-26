<script setup lang="ts">
import { computed, ref } from 'vue'
import { Ellipsis, Folder, File, ChevronRight, ChevronDown, Trash2, Copy as CopyIcon, Download, Loader2 } from 'lucide-vue-next'
import type { FileNode } from '@/api'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip'

import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuItem } from '@/components/ui/dropdown-menu'

defineOptions({
  name: 'FileTreeNode'
})

const props = defineProps<{
  node: FileNode
  expandedDirs: Set<string>
  selectedPath: string | null
  depth?: number
}>()

const emit = defineEmits<{
  select: [node: FileNode]
  delete: [path: string]
  create: [parentDir: string]
  move: [oldPath: string, newPath: string]
  rename: [path: string]
  downloadFile: [path: string]
  downloadZip: [path: string]
  duplicate: [path: string]
}>()

const depth = computed(() => props.depth ?? 0)
const isExpanded = computed(() => props.expandedDirs.has(props.node.path))
const isSelected = computed(() => props.selectedPath === props.node.path)
const isDragOver = ref(false)

function handleSelect() {
  emit('select', props.node)
}



function handleDragStart(e: DragEvent) {
  e.dataTransfer?.setData('text/plain', props.node.path)
  e.dataTransfer!.effectAllowed = 'move'
}

function handleDragOver(e: DragEvent) {
  if (!props.node.isDir) return
  e.preventDefault()
  e.dataTransfer!.dropEffect = 'move'
  isDragOver.value = true
}

function handleDragLeave() {
  isDragOver.value = false
}

function handleDrop(e: DragEvent) {
  e.preventDefault()
  isDragOver.value = false
  if (!props.node.isDir) return

  const sourcePath = e.dataTransfer?.getData('text/plain')
  if (!sourcePath || sourcePath === props.node.path) return

  // 不能移动到自己的子目录
  if (props.node.path.startsWith(sourcePath + '/')) return

  const fileName = sourcePath.split('/').pop()
  const newPath = props.node.path ? `${props.node.path}/${fileName}` : fileName

  if (newPath !== sourcePath) {
    emit('move', sourcePath, newPath!)
  }
}
</script>

<template>
  <div>
    <div :class="[
      'flex items-center gap-1.5 min-h-10 px-1 rounded-md cursor-pointer text-base hover:bg-muted w-full',
      isSelected && 'bg-accent',
      isDragOver && 'bg-blue-500/20 ring-1 ring-blue-500'
    ]" :style="{ paddingLeft: depth * 12 + 4 + 'px' }" draggable="true" @click="handleSelect"
      @dragstart="handleDragStart" @dragover="handleDragOver" @dragleave="handleDragLeave" @drop="handleDrop">
      <template v-if="node.isDir">
        <Loader2 v-if="node.loading" class="size-4 flex-shrink-0 animate-spin text-muted-foreground" />
        <ChevronDown v-else-if="isExpanded" class="size-4 flex-shrink-0" />
        <ChevronRight v-else class="size-4 flex-shrink-0" :class="{ 'opacity-40': node.hasChildren === false }" />
      </template>
      <span v-else class="w-4 flex-shrink-0" />
      <Folder v-if="node.isDir" class="size-[18px] text-yellow-500 flex-shrink-0" />
      <File v-else class="size-[18px] text-blue-500 flex-shrink-0" />
      <TooltipProvider :delay-duration="400">
        <Tooltip>
          <TooltipTrigger as-child>
            <button class="truncate flex-1 text-left">{{ node.name }}</button>
          </TooltipTrigger>
          <TooltipContent side="top" :side-offset="5" class="max-w-[300px] break-all px-2 py-1">
            <p class="text-sm">{{ node.name }}</p>
          </TooltipContent>
        </Tooltip>
      </TooltipProvider>
      <DropdownMenu>
        <DropdownMenuTrigger as-child>
          <button class="grid size-8 shrink-0 place-items-center rounded-md text-muted-foreground hover:bg-background hover:text-foreground"
            :aria-label="'更多操作 ' + node.name" title="更多操作" @click.stop>
            <Ellipsis class="size-[18px]" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" @click.stop>
          <DropdownMenuItem v-if="node.isDir" @select="$emit('create', node.path)">新建文件或目录</DropdownMenuItem>
          <DropdownMenuItem v-if="node.isDir" @select="$emit('downloadZip', node.path)"><Download />下载压缩包</DropdownMenuItem>
          <DropdownMenuItem v-else @select="$emit('duplicate', node.path)"><CopyIcon />复制文件</DropdownMenuItem>
          <DropdownMenuItem class="text-destructive" @select="$emit('delete', node.path)"><Trash2 />删除</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
    <template v-if="node.isDir && isExpanded">
      <template v-if="node.children?.length && !node.loading">
        <FileTreeNode v-for="child in node.children" :key="child.path" :node="child" :expanded-dirs="expandedDirs"
          :selected-path="selectedPath" :depth="depth + 1" @select="$emit('select', $event)"
          @create="$emit('create', $event)" @move="(oldPath, newPath) => $emit('move', oldPath, newPath)"
          @rename="$emit('rename', $event)" @delete="$emit('delete', $event)"
          @download-file="$emit('downloadFile', $event)" @download-zip="$emit('downloadZip', $event)"
          @duplicate="$emit('duplicate', $event)" />
      </template>
      <div v-else-if="node.loading || node.loaded || node.hasChildren === false"
        :style="{ paddingLeft: depth * 12 + 4 + 'px' }"
        class="flex items-center gap-1.5 min-h-9 text-sm text-muted-foreground">
        <span class="w-4 shrink-0" />
        <Loader2 v-if="node.loading" class="size-[18px] animate-spin" />
        <span v-else class="w-[18px] shrink-0" />
        {{ node.loading ? '加载中…' : '空目录' }}
      </div>
    </template>
  </div>
</template>
