<template>
  <AppLayout hide-header-on-desktop>
    <div class="creator-layout">
      <!-- 顶部：功能切换 + API Key 选择 -->
      <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="creator-tab"
            :class="{ 'creator-tab-active': activeTool === 'image' }"
            @click="activeTool = 'image'"
          >
            <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5">
              <path stroke-linecap="round" stroke-linejoin="round" d="M2.25 15.75l5.159-5.159a2.25 2.25 0 013.182 0l5.159 5.159m-1.5-1.5l1.409-1.409a2.25 2.25 0 013.182 0l2.909 2.909M3.75 21h16.5A1.5 1.5 0 0021.75 19.5V4.5A1.5 1.5 0 0020.25 3H3.75A1.5 1.5 0 002.25 4.5v15A1.5 1.5 0 003.75 21zm10.5-11.25h.008v.008h-.008V9.75zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0z" />
            </svg>
            {{ t('creator.tools.image') }}
          </button>
          <button
            type="button"
            class="creator-tab"
            :class="{ 'creator-tab-active': activeTool === 'video' }"
            @click="activeTool = 'video'"
          >
            <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5">
              <path stroke-linecap="round" d="M15.75 10.5l4.72-4.72a.75.75 0 011.28.53v11.38a.75.75 0 01-1.28.53l-4.72-4.72M4.5 18.75h9a2.25 2.25 0 002.25-2.25v-9a2.25 2.25 0 00-2.25-2.25h-9A2.25 2.25 0 002.25 7.5v9a2.25 2.25 0 002.25 2.25z" />
            </svg>
            {{ t('creator.tools.video') }}
            <span class="creator-soon-badge">{{ t('creator.comingSoon') }}</span>
          </button>
        </div>

        <div v-if="activeTool === 'image'" class="flex flex-wrap items-center gap-2">
          <span class="text-sm text-gray-500 dark:text-dark-400">{{ t('creator.apiKey') }}</span>
          <div class="w-64">
            <Select
              v-model="selectedKeyId"
              :options="keyOptions"
              :loading="loadingKeys"
              :placeholder="t('creator.selectApiKey')"
              :empty-text="t('creator.noImageKeys')"
            />
          </div>
          <span class="text-sm text-gray-500 dark:text-dark-400">{{ t('creator.agentKey') }}</span>
          <div class="w-56">
            <Select
              v-model="agentKeyId"
              :options="agentKeyOptions"
              :loading="loadingKeys"
            />
          </div>
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="loadingKeys"
            :title="t('common.refresh')"
            @click="loadKeys"
          >
            <Icon name="refresh" size="md" :class="loadingKeys ? 'animate-spin' : ''" />
          </button>
          <router-link to="/keys" class="btn btn-secondary">
            <Icon name="key" size="md" class="mr-1" />
            {{ t('creator.manageKeys') }}
          </router-link>
        </div>
      </div>

      <!-- 生图：嵌入 GPT Image Playground -->
      <div v-if="activeTool === 'image'" class="card mt-4 flex-1 min-h-0 overflow-hidden">
        <div v-if="loadingKeys && !selectedKey" class="flex h-full items-center justify-center">
          <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"></div>
        </div>
        <div v-else-if="!selectedKey" class="flex h-full items-center justify-center p-10 text-center">
          <div class="max-w-md">
            <div class="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-gray-100 dark:bg-dark-700">
              <Icon name="key" size="lg" class="text-gray-400" />
            </div>
            <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('creator.noKeyTitle') }}
            </h3>
            <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
              {{ t('creator.noKeyDesc') }}
            </p>
            <router-link to="/keys" class="btn btn-primary mt-4 inline-flex">
              <Icon name="plus" size="md" class="mr-1" />
              {{ t('creator.createKey') }}
            </router-link>
          </div>
        </div>
        <div v-else-if="!configReady" class="flex h-full items-center justify-center">
          <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"></div>
        </div>
        <iframe
          v-else
          :key="frameKey"
          :src="PLAYGROUND_URL"
          class="creator-frame"
          :title="t('creator.tools.image')"
          allow="clipboard-read; clipboard-write; fullscreen"
        ></iframe>
      </div>

      <!-- 生视频：暂未开放 -->
      <div v-else class="card mt-4 flex flex-1 items-center justify-center p-10 text-center">
        <div class="max-w-md">
          <div class="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-primary-50 text-primary-500 dark:bg-primary-900/20">
            <svg class="h-7 w-7" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5">
              <path stroke-linecap="round" d="M15.75 10.5l4.72-4.72a.75.75 0 011.28.53v11.38a.75.75 0 01-1.28.53l-4.72-4.72M4.5 18.75h9a2.25 2.25 0 002.25-2.25v-9a2.25 2.25 0 00-2.25-2.25h-9A2.25 2.25 0 002.25 7.5v9a2.25 2.25 0 002.25 2.25z" />
            </svg>
          </div>
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('creator.videoTitle') }}
          </h3>
          <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
            {{ t('creator.videoDesc') }}
          </p>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import Select from '@/components/common/Select.vue'
import { keysAPI, userGroupsAPI } from '@/api'
import { useAppStore } from '@/stores'
import type { ApiKey } from '@/types'
import {
  CREATOR_AGENT_KEY_STORAGE,
  CREATOR_AUTO_KEY_NAME,
  CREATOR_KEY_STORAGE,
  buildCreatorConfig,
  creatorApiUrl,
  fetchKeyModels,
  type KeyModels,
  isImageCapableKey,
  pickImageGroup,
  pickInitialKey,
  type CreatorWindow
} from './creatorBridge'

const PLAYGROUND_URL = '/creator/image/'

const { t } = useI18n()
const appStore = useAppStore()

const activeTool = ref<'image' | 'video'>('image')
const apiKeys = ref<ApiKey[]>([])
const loadingKeys = ref(false)
const selectedKeyId = ref<number | null>(null)
const frameKey = ref(0)
// 工作台配置（含分组的生图模型）准备好后才加载 iframe
const configReady = ref(false)

const imageKeys = computed(() => apiKeys.value.filter(isImageCapableKey))
const selectedKey = computed(() => imageKeys.value.find((key) => key.id === selectedKeyId.value) || null)
const keyOptions = computed(() =>
  imageKeys.value.map((key) => ({
    value: key.id,
    label: key.group?.name ? `${key.name} · ${key.group.name}` : key.name
  }))
)

// Agent 的文本模型从哪个 Key 的分组取：0 为自动（第一个分组里有文本模型的 Key）
const AUTO_AGENT_KEY = 0
const agentKeyId = ref<number>(Number(localStorage.getItem(CREATOR_AGENT_KEY_STORAGE) || AUTO_AGENT_KEY))
const agentKeyOptions = computed(() => [
  { value: AUTO_AGENT_KEY, label: t('creator.agentKeyAuto') },
  ...apiKeys.value.map((key) => ({
    value: key.id,
    label: key.group?.name ? `${key.name} · ${key.group.name}` : key.name
  }))
])

const apiUrl = () => creatorApiUrl(window.location.origin)
// 每个 Key 的分组模型，本次打开页面内缓存
const modelCache = new Map<number, Promise<KeyModels>>()
function keyModels(key: ApiKey): Promise<KeyModels> {
  let models = modelCache.get(key.id)
  if (!models) {
    models = fetchKeyModels(apiUrl(), key.key)
    modelCache.set(key.id, models)
  }
  return models
}

// 自动时依次试生图 Key 和其他 Key（最多 10 个），取第一个有文本模型的
async function resolveAgent(imageKey: ApiKey): Promise<{ key: ApiKey; models: string[] } | null> {
  const chosen = apiKeys.value.find((key) => key.id === agentKeyId.value)
  const candidates = chosen ? [chosen] : [imageKey, ...apiKeys.value.filter((key) => key.id !== imageKey.id)].slice(0, 10)
  for (const key of candidates) {
    const { text } = await keyModels(key)
    if (text.length) return { key, models: text }
  }
  return null
}

// 父窗口暴露当前配置，iframe 内的生图工作台同源读取（不经过地址栏）
function clearConfig() {
  delete (window as CreatorWindow).__SUB2API_CREATOR__
}

let refreshSeq = 0
async function refreshConfig() {
  const seq = ++refreshSeq
  configReady.value = false
  clearConfig()
  const key = selectedKey.value
  if (!key) return
  // 先查分组能用的生图模型和 Agent 文本模型，再加载（或重新加载）工作台
  const [{ image }, agent] = await Promise.all([keyModels(key), resolveAgent(key)])
  if (seq !== refreshSeq) return
  ;(window as CreatorWindow).__SUB2API_CREATOR__ = buildCreatorConfig(key, window.location.origin, image, agent)
  frameKey.value += 1
  configReady.value = true
}

watch(selectedKey, (key, previous) => {
  if (key?.id === previous?.id) return
  if (key) localStorage.setItem(CREATOR_KEY_STORAGE, String(key.id))
  void refreshConfig()
})

watch(agentKeyId, (id) => {
  localStorage.setItem(CREATOR_AGENT_KEY_STORAGE, String(id))
  if (selectedKey.value) void refreshConfig()
})

// 用户还没有可生图的 Key 时，在允许生图的分组里自动建一个，本次打开页面只尝试一次
let autoKeyTried = false
async function ensureImageKey() {
  if (imageKeys.value.length > 0 || autoKeyTried) return
  autoKeyTried = true
  const group = pickImageGroup(await userGroupsAPI.getAvailable())
  if (!group) return
  const key = await keysAPI.create(CREATOR_AUTO_KEY_NAME, group.id)
  // 新建接口返回的 Key 可能不带分组详情，补上以便按分组过滤
  apiKeys.value = [{ ...key, group: key.group ?? group }, ...apiKeys.value]
  appStore.showSuccess(t('creator.autoKeyCreated', { group: group.name }))
}

async function loadKeys() {
  loadingKeys.value = true
  modelCache.clear()
  try {
    const response = await keysAPI.list(1, 100, { status: 'active', sort_by: 'created_at', sort_order: 'desc' })
    apiKeys.value = response.items || []
    try {
      await ensureImageKey()
    } catch (error: unknown) {
      appStore.showError(error instanceof Error ? error.message : t('creator.autoKeyFailed'))
    }
    const stored = Number(localStorage.getItem(CREATOR_KEY_STORAGE) || 0)
    const current = imageKeys.value.some((key) => key.id === selectedKeyId.value) ? selectedKeyId.value : null
    selectedKeyId.value = current ?? pickInitialKey(imageKeys.value, stored)?.id ?? null
    if (agentKeyId.value !== AUTO_AGENT_KEY && !apiKeys.value.some((key) => key.id === agentKeyId.value)) {
      agentKeyId.value = AUTO_AGENT_KEY
    }
    // 刷新时 Key 没变也重新读取分组模型
    if (current !== null) void refreshConfig()
  } catch (error: unknown) {
    appStore.showError(error instanceof Error ? error.message : t('creator.loadKeysFailed'))
  } finally {
    loadingKeys.value = false
  }
}

onMounted(loadKeys)
onBeforeUnmount(() => {
  refreshSeq += 1
  clearConfig()
})
</script>

<style scoped>
.creator-layout {
  @apply flex flex-col;
  height: calc(100vh - 64px - 2rem);
}

@media (min-width: 768px) {
  .creator-layout {
    height: calc(100vh - 64px - 3rem);
  }
}

/* 桌面端不显示顶栏，只扣除 main 的上下内边距 */
@media (min-width: 1024px) {
  .creator-layout {
    height: calc(100vh - 4rem);
  }
}

.creator-tab {
  @apply inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-700;
}

.creator-tab-active {
  @apply bg-primary-50 text-primary-600 hover:bg-primary-50 dark:bg-primary-900/20 dark:text-primary-400 dark:hover:bg-primary-900/20;
}

.creator-soon-badge {
  @apply rounded-full bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-700 dark:text-dark-400;
}

.creator-frame {
  @apply block h-full w-full border-0;
}
</style>
