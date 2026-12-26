<script setup lang="ts">
import { currentMember, roles, isAdmin, canVisit } from '@/access'
import { ref, onMounted } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { resetAuthCache } from '@/router'
import { LayoutDashboard, ListTodo, FileCode, Settings, LogOut, ScrollText, Terminal, Variable, Tags, NotebookText, Menu, X, Globe, Bell, Activity, Users } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import ThemeToggle from '@/components/ThemeToggle.vue'
import SystemNotice from '@/components/SystemNotice.vue'
import { api } from '@/api'
import { useSiteSettings } from '@/composables/useSiteSettings'

const route = useRoute()
const { siteSettings, loadSettings } = useSiteSettings()
const mobileMenuOpen = ref(false)
const navItems: Array<{ to: string; icon: any; label: string; exact: boolean; badge?: string }> = [
  { to: '/', icon: LayoutDashboard, label: '概览', exact: true },
  { to: '/tasks', icon: ListTodo, label: '任务管理', exact: true },
  { to: '/editor', icon: FileCode, label: '脚本编辑', exact: false },
  { to: '/history', icon: ScrollText, label: '执行日志', exact: true },
  { to: '/environments', icon: Variable, label: '环境变量', exact: true },
  { to: '/tags', icon: Tags, label: '标签管理', exact: true },
  { to: '/languages', icon: Globe, label: '依赖管理', exact: true },
  { to: '/terminal', icon: Terminal, label: '在线终端', exact: true },
  { to: '/notify', icon: Bell, label: '通知管理', exact: true },
  { to: '/logs', icon: NotebookText, label: '系统日志', exact: true },
  { to: '/monitor', icon: Activity, label: '系统监控', exact: true },
  { to: '/accounts', icon: Users, label: '账号管理', exact: true },
  { to: '/settings', icon: Settings, label: '系统设置', exact: true },
]

function isItemActive(item: (typeof navItems)[0]) {
  if (item.to === '/languages' && route.path === '/dependencies') return true
  if (item.exact) {
    return route.path === item.to
  }
  return route.path.startsWith(item.to)
}

function handleNavClick(navigate: () => void) {
  navigate()
  mobileMenuOpen.value = false
}

async function logout() {
  try {
    await api.auth.logout()
  } catch {
    // 忽略错误
  }
  resetAuthCache()
  window.location.href = ((window as any).__BASE_URL__ || '') + '/login'
}

onMounted(() => {
  loadSettings()
})
</script>

<template>
  <!-- Root Container: Handles the background and centering on 2K+ screens -->
  <div class="h-dvh w-full bg-slate-50/50 dark:bg-zinc-950 flex items-center justify-center 3xl:p-8 transition-all duration-500 overflow-hidden">
    
    <!-- Application Card: The main floating surface -->
    <div
      class="flex h-full w-full bg-background relative transition-all duration-500 overflow-hidden
             3xl:max-w-[2000px] 3xl:max-h-[92vh] 3xl:rounded-[1.75rem] 
             3xl:shadow-[0_50px_100px_-20px_rgba(0,0,0,0.25),0_0_0_1px_rgba(255,255,255,0.05)]
             3xl:ring-1 3xl:ring-slate-900/5 dark:3xl:ring-white/10
             3xl:border 3xl:border-slate-200/60 dark:3xl:border-white/5">
      
      <!-- Mobile Menu Overlay -->
      <div v-if="mobileMenuOpen" class="fixed inset-0 bg-black/40 backdrop-blur-[2px] z-40 lg:hidden" @click="mobileMenuOpen = false" />
  
      <!-- Sidebar -->
      <aside :class="[
        'fixed lg:static inset-y-0 z-50 w-52 lg:w-48 border-r bg-background flex flex-col transition-all duration-300 ease-in-out',
        mobileMenuOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0'
      ]">
        <div class="h-14 shrink-0 flex items-center justify-start pl-6 pr-10 font-semibold text-lg border-b border-slate-200/60 dark:border-white/10 relative">
          <span class="truncate" :title="siteSettings.title">{{ siteSettings.title }}</span>
          <Button variant="ghost" size="icon" class="h-8 w-8 lg:hidden absolute right-2" aria-label="关闭菜单" @click="mobileMenuOpen = false">
            <X class="h-4 w-4" />
          </Button>
        </div>
        <nav class="flex-1 px-3 py-3 gap-1 flex flex-col items-center overflow-y-auto">
          <RouterLink v-for="item in navItems.filter(item => canVisit(item.to))" :key="item.to" :to="item.to" custom v-slot="{ navigate }">
            <div v-if="isAdmin && ['/environments', '/logs'].includes(item.to)" class="my-1 h-px bg-border/70 w-full shrink-0" />
            <Button variant="ghost" :aria-current="isItemActive(item) ? 'page' : undefined"
              :class="[
                'grid grid-cols-[1rem_1fr] text-left gap-3 h-9 px-4 w-full transition-colors menu-item relative',
                isItemActive(item) 
                  ? 'bg-primary/10 text-primary font-semibold'
                  : 'text-foreground/80 hover:text-foreground hover:bg-secondary/50'
              ]"
              @click="handleNavClick(navigate)">
              <component :is="item.icon" class="size-4 shrink-0" />
              <span>{{ item.to === '/settings' && !isAdmin ? '账号安全' : item.label }}</span>
              <span
                v-if="item.badge"
                class="absolute top-0.5 right-1 px-1 py-[0.5px] rounded text-[8px] font-bold tracking-tighter uppercase scale-75 origin-top-right border border-amber-500/50 bg-amber-500/15 text-amber-500 shadow-sm leading-none pointer-events-none"
              >
                {{ item.badge }}
              </span>
            </Button>
          </RouterLink>
        </nav>
        <div class="px-3 py-4 3xl:pb-12 border-t border-slate-200/60 dark:border-white/10 flex justify-center">
          <Button variant="ghost" 
            class="justify-start gap-3 h-9 px-4 w-full text-muted-foreground hover:text-foreground transition-all whitespace-nowrap"
            @click="logout">
            <LogOut class="h-4 w-4 shrink-0" />
            <span class="truncate">退出登录</span>
          </Button>
        </div>
      </aside>
  
      <!-- Main Content Area -->
      <main class="flex-1 flex flex-col min-w-0 relative">
        <!-- Top Navigation Bar -->
        <header class="h-14 border-b border-slate-200/60 dark:border-white/10 bg-background flex items-center justify-between px-4 lg:px-6 shrink-0 sticky top-0 z-30">
          <div class="flex items-center gap-2 sm:gap-3 flex-1 min-w-0 mr-4">
            <Button variant="ghost" size="icon" class="h-9 w-9 lg:hidden shrink-0" aria-label="打开菜单" @click="mobileMenuOpen = true">
              <Menu class="h-5 w-5 text-muted-foreground" />
            </Button>
            <div class="flex flex-col sm:flex-row sm:items-baseline sm:gap-2 truncate min-w-0 flex-1">
              <span class="text-sm font-medium truncate">{{ route.path === '/settings' && !isAdmin ? '账号安全' : navItems.find(isItemActive)?.label }}</span>
            </div>
          </div>
          <div class="flex items-center gap-1 sm:gap-2.5 shrink-0">
            <span v-if="currentMember" class="text-xs text-muted-foreground max-w-24 sm:max-w-40 truncate">{{ currentMember.username }} · {{ roles[currentMember.role] }}</span>
            <SystemNotice v-if="isAdmin" />
            <ThemeToggle />
          </div>
        </header>
  
        <!-- Page View Container -->
        <div class="flex-1 relative bg-background/50 flex flex-col overflow-hidden">
          <div :key="route.path" class="flex-1 p-4 lg:p-6 mx-auto w-full overflow-y-auto custom-scrollbar flex flex-col">
            <RouterView />
          </div>
        </div>
      </main>
    </div>
  </div>
</template>

<style scoped>
.custom-scrollbar::-webkit-scrollbar {
  width: 5px;
  height: 5px;
}
.custom-scrollbar::-webkit-scrollbar-track {
  background: transparent;
}
.custom-scrollbar::-webkit-scrollbar-thumb {
  background: rgba(0, 0, 0, 0.05);
  border-radius: 10px;
}
.dark .custom-scrollbar::-webkit-scrollbar-thumb {
  background: rgba(255, 255, 255, 0.05);
}
.custom-scrollbar::-webkit-scrollbar-thumb:hover {
  background: rgba(0, 0, 0, 0.1);
}

@media (min-width: 1200px) {
  .menu-item {
    cursor: pointer;
  }
}
  
  
</style>
