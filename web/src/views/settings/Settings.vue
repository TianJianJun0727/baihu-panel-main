<script setup lang="ts">
import { isAdmin } from '@/access'
import { ref } from 'vue'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import AccountSettings from './AccountSettings.vue'
import PasswordSettings from './PasswordSettings.vue'
import OtpSettings from './OtpSettings.vue'
import SiteSettings from './SiteSettings.vue'
import SSOBindingsCard from './SSOBindingsCard.vue'
import OidcSettings from './OidcSettings.vue'
import SchedulerSettings from './SchedulerSettings.vue'
import BackupSettings from './BackupSettings.vue'
import AboutSettings from './AboutSettings.vue'
import { provideSettingsTracker } from './composables/useSettingsTracker'
import FloatingSaveBar from './components/FloatingSaveBar.vue'

const activeTab = ref('security')
provideSettingsTracker(activeTab)
</script>

<template>
  <div class="space-y-6 max-w-5xl xl:max-w-6xl mx-auto w-full relative">
    <div>
      <h2 class="text-xl sm:text-2xl font-bold tracking-tight">{{ isAdmin ? '系统设置' : '账号安全' }}</h2>
      <p class="text-muted-foreground text-sm">{{ isAdmin ? '管理系统配置和账户安全' : '管理个人密码和两步验证' }}</p>
    </div>

    <Tabs v-model="activeTab" class="w-full">
      <TabsList v-if="isAdmin" class="w-full sm:w-auto inline-flex flex-wrap gap-y-1 sm:gap-y-0 h-auto p-1 bg-muted/50 rounded-lg">
        <TabsTrigger value="security" class="text-xs sm:text-sm px-1 sm:px-3 py-1.5 whitespace-nowrap">安全设置</TabsTrigger>
        <TabsTrigger value="accounts" class="text-xs sm:text-sm">账号管理</TabsTrigger>
        <TabsTrigger value="site" class="text-xs sm:text-sm px-1 sm:px-3 py-1.5 whitespace-nowrap">站点设置</TabsTrigger>
        <TabsTrigger value="scheduler" class="text-xs sm:text-sm px-1 sm:px-3 py-1.5 whitespace-nowrap">调度设置</TabsTrigger>
        <TabsTrigger value="backup" class="text-xs sm:text-sm px-1 sm:px-3 py-1.5 whitespace-nowrap">备份恢复</TabsTrigger>
        <TabsTrigger value="about" class="text-xs sm:text-sm px-1 sm:px-3 py-1.5 whitespace-nowrap">关于</TabsTrigger>
      </TabsList>

      <!-- 安全设置：多卡片并排与流式呈现 -->
      <TabsContent value="security" class="mt-6">
        <div class="space-y-6">
          <div class="grid grid-cols-1 lg:grid-cols-2 gap-6 items-stretch">
            <PasswordSettings />
            <OtpSettings />
          </div>
          <OidcSettings v-if="isAdmin" />
          <SSOBindingsCard v-else />
        </div>
      </TabsContent>

      <TabsContent v-if="isAdmin" value="accounts" class="mt-6"><AccountSettings /></TabsContent>
      <TabsContent v-if="isAdmin" value="site" class="mt-6">
        <SiteSettings />
      </TabsContent>


      <TabsContent v-if="isAdmin" value="scheduler" class="mt-6">
        <SchedulerSettings />
      </TabsContent>

      <TabsContent v-if="isAdmin" value="backup" class="mt-6">
        <BackupSettings />
      </TabsContent>

      <TabsContent v-if="isAdmin" value="about" class="mt-6">
        <AboutSettings />
      </TabsContent>
    </Tabs>

    <!-- 底部悬浮批量编辑样式保存栏（有变动时浮现） -->
    <FloatingSaveBar />
  </div>
</template>
