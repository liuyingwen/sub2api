<template>
  <AppLayout>
    <div class="egress-layout">
      <div class="card flex-1 min-h-0 overflow-hidden">
        <div v-if="loading" class="flex h-full items-center justify-center">
          <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"></div>
        </div>
        <div v-else-if="!enabled" class="flex h-full items-center justify-center p-10 text-center">
          <div class="max-w-md">
            <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('admin.egressPanel.notConfiguredTitle') }}
            </h3>
            <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
              {{ errorMessage || t('admin.egressPanel.notConfiguredDesc') }}
            </p>
          </div>
        </div>
        <iframe
          v-else
          :src="pageUrl"
          class="egress-frame"
          :title="t('admin.egressPanel.title')"
          allow="clipboard-write"
        ></iframe>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { egressPanelPageUrl, getEgressPanelStatus } from '@/api/admin/egressPanel'
import { refreshAuthTokens } from '@/api/tokenRefresh'

const { t } = useI18n()

const loading = ref(true)
const enabled = ref(false)
const errorMessage = ref('')
const pageUrl = egressPanelPageUrl()

/**
 * 面板页面（同源 iframe）用父页面存的管理员 JWT 调接口；令牌过期得到 401 时，
 * 经这里刷新后重试一次（见 backend/internal/egresspanel 注入的脚本）。
 */
type EgressWindow = Window & {
  __SUB2API_EGRESS__?: { refreshToken: (failedToken: string | null) => Promise<string | null> }
}

onMounted(async () => {
  const egressWindow = window as EgressWindow
  egressWindow.__SUB2API_EGRESS__ = {
    refreshToken: async (failedToken) => {
      try {
        const tokens = await refreshAuthTokens({ failedAccessToken: failedToken })
        return tokens.access_token
      } catch {
        return null
      }
    }
  }
  try {
    enabled.value = (await getEgressPanelStatus()).enabled
  } catch (error) {
    enabled.value = false
    errorMessage.value = (error as { message?: string })?.message || ''
  } finally {
    loading.value = false
  }
})

onBeforeUnmount(() => {
  delete (window as EgressWindow).__SUB2API_EGRESS__
})
</script>

<style scoped>
.egress-layout {
  @apply flex flex-col;
  height: calc(100vh - 64px - 2rem);
}

@media (min-width: 768px) {
  .egress-layout {
    height: calc(100vh - 64px - 3rem);
  }
}

.egress-frame {
  @apply block h-full w-full border-0;
}
</style>
