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

const tabs = {
  security: '安全设置',
  accounts: '账号管理',
  site: '站点设置',
  scheduler: '调度设置',
  backup: '备份恢复',
  about: '关于',
}
const activeTab = ref('security')
provideSettingsTracker(activeTab)
</script>

<template>
  <div class="space-y-6 max-w-5xl xl:max-w-6xl mx-auto w-full relative">
    <div>
      <h2 class="text-xl sm:text-2xl font-bold tracking-tight">{{ isAdmin ? '系统设置' : '账号安全' }}</h2>
      <p class="text-muted-foreground text-sm">{{ isAdmin ? '管理系统配置和账号安全' : '管理个人密码和两步验证' }}</p>
    </div>

    <Tabs v-model="activeTab" class="w-full">
      <TabsList v-if="isAdmin" class="grid w-full h-auto grid-cols-3 sm:grid-cols-6 gap-1 p-1 bg-muted/50">
        <TabsTrigger v-for="(label, key) in tabs" :key="key" :value="key" class="h-9 px-1 text-xs sm:text-sm">
          {{ label }}
        </TabsTrigger>
      </TabsList>

      <!-- 安全设置：多卡片并排与流式呈现 -->
      <TabsContent value="security" class="mt-4">
        <div class="space-y-6">
          <div class="grid grid-cols-1 lg:grid-cols-2 gap-6 items-stretch">
            <PasswordSettings />
            <OtpSettings />
          </div>
          <OidcSettings v-if="isAdmin" />
          <SSOBindingsCard v-else />
        </div>
      </TabsContent>

      <TabsContent v-if="isAdmin" value="accounts" class="mt-4"><AccountSettings @security="activeTab = 'security'" /></TabsContent>
      <TabsContent v-if="isAdmin" value="site" class="mt-4">
        <SiteSettings />
      </TabsContent>


      <TabsContent v-if="isAdmin" value="scheduler" class="mt-4">
        <SchedulerSettings />
      </TabsContent>

      <TabsContent v-if="isAdmin" value="backup" class="mt-4">
        <BackupSettings />
      </TabsContent>

      <TabsContent v-if="isAdmin" value="about" class="mt-4">
        <AboutSettings />
      </TabsContent>
    </Tabs>

    <!-- 底部悬浮批量编辑样式保存栏（有变动时浮现） -->
    <FloatingSaveBar />
  </div>
</template>
