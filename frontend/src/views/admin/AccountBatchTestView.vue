<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- Clean Top Bar: Workspace Mode Tabs + Primary Action -->
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div
          class="inline-flex rounded-xl border border-gray-200 bg-white p-1 shadow-sm dark:border-dark-700 dark:bg-dark-800"
        >
          <button
            type="button"
            :class="[
              'inline-flex items-center gap-2 rounded-lg px-4 py-2 text-sm font-medium transition-all',
              activeTab === 'setup'
                ? 'bg-primary-600 text-white shadow-sm'
                : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
            ]"
            @click="activeTab = 'setup'"
          >
            <Icon name="filter" size="sm" :stroke-width="2" />
            <span>{{ t('admin.accountBatchTest.tabs.setup') }}</span>
            <span
              v-if="selectedCount > 0"
              :class="[
                'rounded-full px-1.5 py-0.5 text-[11px] font-semibold leading-none',
                activeTab === 'setup'
                  ? 'bg-white/20 text-white'
                  : 'bg-primary-50 text-primary-700 dark:bg-primary-500/20 dark:text-primary-300'
              ]"
            >
              {{ selectedCount }}
            </span>
          </button>

          <button
            type="button"
            :class="[
              'inline-flex items-center gap-2 rounded-lg px-4 py-2 text-sm font-medium transition-all',
              activeTab === 'gallery'
                ? 'bg-primary-600 text-white shadow-sm'
                : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
            ]"
            @click="openGalleryTab"
          >
            <Icon name="grid" size="sm" :stroke-width="2" />
            <span>{{ t('admin.accountBatchTest.tabs.gallery') }}</span>
            <span
              v-if="isRunning"
              class="h-2 w-2 animate-pulse rounded-full bg-emerald-400"
            ></span>
            <span
              v-else-if="galleryBadgeCount > 0"
              :class="[
                'rounded-full px-1.5 py-0.5 text-[11px] font-semibold leading-none',
                activeTab === 'gallery'
                  ? 'bg-white/20 text-white'
                  : 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-300'
              ]"
            >
              {{ galleryBadgeCount }}
            </span>
          </button>
        </div>

        <div class="flex items-center gap-3">
          <span class="hidden items-center gap-1.5 text-xs text-gray-500 sm:inline-flex dark:text-dark-400">
            <Icon name="shield" size="xs" class="text-emerald-500" :stroke-width="2" />
            <span>{{ t('admin.accountBatchTest.readOnlyHint') }}</span>
          </span>

          <button
            v-if="isRunning"
            type="button"
            class="btn btn-danger btn-md"
            @click="stopBatchRun"
          >
            <Icon name="x" size="sm" :stroke-width="2" />
            <span>{{ t('admin.accountBatchTest.selection.stopTest') }}</span>
          </button>
          <button
            v-else-if="activeTab === 'setup'"
            type="button"
            class="btn btn-primary btn-md"
            :disabled="selectedCount === 0 || !promptText.trim()"
            @click="startBatchRun"
          >
            <Icon name="play" size="sm" :stroke-width="2" />
            <span>{{ t('admin.accountBatchTest.selection.startTest', { count: selectedCount }) }}</span>
          </button>
          <button
            v-else
            type="button"
            class="btn btn-secondary btn-md"
            @click="activeTab = 'setup'"
          >
            <Icon name="plus" size="sm" :stroke-width="2" />
            <span>{{ t('admin.accountBatchTest.history.newRun') }}</span>
          </button>
        </div>
      </div>

      <!-- ==================== TAB 1: SETUP & ACCOUNT SELECTION ==================== -->
      <div v-if="activeTab === 'setup'" class="space-y-6">
        <!-- Compact Test Configuration Card -->
        <div class="card p-5">
          <div class="grid grid-cols-1 items-end gap-4 md:grid-cols-12">
            <div class="md:col-span-4">
              <label class="mb-1.5 block text-xs font-medium text-gray-600 dark:text-dark-300">
                {{ t('admin.accountBatchTest.testCase') }}
              </label>
              <Select
                :model-value="selectedPresetId"
                :options="presetOptions"
                :disabled="isRunning"
                @update:model-value="handlePresetChange"
              />
            </div>

            <div class="md:col-span-3">
              <label class="mb-1.5 block text-xs font-medium text-gray-600 dark:text-dark-300">
                {{ t('admin.accountBatchTest.reasoningEffort') }}
              </label>
              <Select
                :model-value="reasoningEffort"
                :options="reasoningEffortOptions"
                :disabled="isRunning"
                @update:model-value="handleReasoningEffortChange"
              />
            </div>

            <div class="md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-gray-600 dark:text-dark-300">
                {{ t('admin.accountBatchTest.concurrency') }}
              </label>
              <Select
                :model-value="concurrency"
                :options="concurrencyOptions"
                :disabled="isRunning"
                @update:model-value="(val) => (concurrency = Number(val) || 3)"
              />
            </div>

            <div class="flex items-center justify-end gap-2 md:col-span-3">
              <button
                type="button"
                class="btn btn-secondary btn-md w-full md:w-auto"
                @click="promptExpanded = !promptExpanded"
              >
                <Icon name="edit" size="sm" :stroke-width="2" />
                <span>
                  {{
                    promptExpanded
                      ? t('admin.accountBatchTest.hidePrompt')
                      : t('admin.accountBatchTest.editPrompt')
                  }}
                </span>
              </button>
            </div>
          </div>

          <!-- Collapsible Prompt Editor (Collapsed by default so screen stays calm) -->
          <div
            v-if="promptExpanded"
            class="mt-4 border-t border-gray-100 pt-4 dark:border-dark-700"
          >
            <div class="mb-1.5 flex items-center justify-between">
              <label class="text-xs font-medium text-gray-600 dark:text-dark-300">
                {{ t('admin.accountBatchTest.prompt') }}
              </label>
              <button
                type="button"
                class="text-xs font-medium text-primary-600 hover:text-primary-700 disabled:opacity-50 dark:text-primary-400"
                :disabled="isRunning"
                @click="resetPromptToDefault"
              >
                {{ t('admin.accountBatchTest.resetPrompt') }}
              </button>
            </div>
            <textarea
              v-model="promptText"
              rows="3"
              :disabled="isRunning"
              :placeholder="t('admin.accountBatchTest.promptPlaceholder')"
              class="input resize-y text-sm"
            ></textarea>
          </div>
        </div>

        <!-- Account Filter & Per-Account Model Assignment Card -->
        <div class="card overflow-hidden">
          <!-- Filter Bar -->
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 p-4 sm:px-5 dark:border-dark-700">
            <AccountTableFilters
              v-model:searchQuery="accountParams.search"
              :filters="accountParams"
              :groups="groups"
              @update:filters="(newFilters) => Object.assign(accountParams, newFilters)"
              @change="handleFilterChange"
              @update:searchQuery="debouncedFilterChange"
            />
            <div class="flex items-center gap-2">
              <span class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('admin.accountBatchTest.selection.totalMatched', { total: accountPagination.total }) }}
              </span>
              <button
                type="button"
                class="icon-action-btn"
                :disabled="loadingAccounts"
                :title="t('common.refresh')"
                @click="loadAccounts"
              >
                <Icon name="refresh" size="sm" :class="{ 'animate-spin': loadingAccounts }" :stroke-width="2" />
              </button>
            </div>
          </div>

          <!-- Contextual Selection & Batch Model Fill Bar (Appears only when accounts are selected) -->
          <div
            v-if="selectedCount > 0"
            class="flex flex-wrap items-center justify-between gap-3 border-b border-primary-100 bg-primary-50/50 px-5 py-3 dark:border-primary-900/40 dark:bg-primary-950/20"
          >
            <div class="flex items-center gap-3 text-sm">
              <span class="font-medium text-primary-700 dark:text-primary-300">
                {{ t('admin.accountBatchTest.selection.selectedCount', { count: selectedCount }) }}
              </span>
              <button
                type="button"
                class="text-xs font-medium text-gray-500 hover:text-gray-800 dark:text-dark-300 dark:hover:text-white"
                @click="clearSelection"
              >
                {{ t('admin.accountBatchTest.selection.clearSelection') }}
              </button>
            </div>

            <div class="flex flex-wrap items-center gap-2">
              <select v-model="batchFillPlatform" class="compact-select w-36">
                <option value="">{{ t('admin.accountBatchTest.selection.batchPlatformAll') }}</option>
                <option v-for="p in selectedPlatforms" :key="p" :value="p">{{ p }}</option>
              </select>
              <input
                v-model="batchFillModel"
                type="text"
                list="batch-fill-model-options"
                class="compact-input w-56"
                :placeholder="t('admin.accountBatchTest.selection.batchModelPlaceholder')"
              />
              <datalist id="batch-fill-model-options">
                <option v-for="modelId in batchFillModelOptions" :key="modelId" :value="modelId" />
              </datalist>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                @click="applyModelToSelected"
              >
                {{ t('admin.accountBatchTest.selection.applyModelToSelected') }}
              </button>
            </div>
          </div>

          <!-- Spacious Account Table -->
          <div class="overflow-x-auto">
            <div v-if="loadingAccounts" class="flex items-center justify-center py-16 text-sm text-gray-500">
              <Icon name="refresh" size="md" class="mr-2 animate-spin" :stroke-width="2" />
              {{ t('common.loading') }}
            </div>
            <div
              v-else-if="accounts.length === 0"
              class="py-16 text-center text-sm text-gray-500 dark:text-dark-400"
            >
              {{ t('admin.accountBatchTest.selection.noAccountsMatched') }}
            </div>
            <table v-else class="w-full text-left">
              <thead class="bg-gray-50/80 text-xs font-medium text-gray-500 dark:bg-dark-800/80 dark:text-dark-300">
                <tr class="border-b border-gray-100 dark:border-dark-700">
                  <th class="w-12 px-5 py-3.5">
                    <input
                      type="checkbox"
                      :checked="allCurrentPageSelected"
                      class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                      @change="toggleCurrentPage"
                    />
                  </th>
                  <th class="px-4 py-3.5">{{ t('admin.accounts.account') }}</th>
                  <th class="w-32 px-4 py-3.5">{{ t('common.status') }}</th>
                  <th class="w-[340px] px-5 py-3.5">{{ t('admin.accounts.testModel') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 text-sm dark:divide-dark-700/60">
                <tr
                  v-for="acc in accounts"
                  :key="acc.id"
                  :class="[
                    'transition-colors hover:bg-gray-50/70 dark:hover:bg-dark-800/40',
                    selectedAccountMap[acc.id] ? 'bg-primary-50/30 dark:bg-primary-900/10' : ''
                  ]"
                >
                  <td class="px-5 py-3.5">
                    <input
                      type="checkbox"
                      :checked="Boolean(selectedAccountMap[acc.id])"
                      :disabled="isRunning"
                      class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                      @change="toggleAccountSelection(acc)"
                    />
                  </td>
                  <td class="px-4 py-3.5">
                    <div class="font-medium text-gray-900 dark:text-gray-100">{{ acc.name }}</div>
                    <div class="mt-0.5 text-xs text-gray-400 dark:text-dark-400">
                      #{{ acc.id }} · {{ acc.platform }} · {{ acc.type }}
                    </div>
                  </td>
                  <td class="px-4 py-3.5">
                    <span class="inline-flex items-center gap-1.5 text-xs font-medium text-gray-700 dark:text-gray-300">
                      <span :class="['h-2 w-2 rounded-full', accountStatusDotClass(acc.status)]"></span>
                      <span>{{ acc.status }}</span>
                    </span>
                  </td>
                  <td class="px-5 py-3.5">
                    <div class="flex items-center gap-2">
                      <div
                        v-if="loadingModelMap[acc.id] && !availableModelsCache[acc.id]?.length"
                        class="flex h-9 flex-1 items-center gap-2 rounded-lg border border-gray-200 bg-gray-50 px-3 text-xs text-gray-400 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-400"
                      >
                        <Icon name="refresh" size="xs" class="animate-spin" :stroke-width="2" />
                        <span>{{ t('admin.accountBatchTest.selection.loadingModels') }}</span>
                      </div>
                      <select
                        v-else-if="availableModelsCache[acc.id]?.length && !customModelInputMap[acc.id]"
                        :value="accountModels[acc.id] || ''"
                        :disabled="isRunning"
                        class="compact-select h-9 flex-1"
                        @change="setAccountModel(acc.id, ($event.target as HTMLSelectElement).value)"
                      >
                        <option
                          v-if="accountModels[acc.id] && !hasModelInCache(acc.id, accountModels[acc.id])"
                          :value="accountModels[acc.id]"
                        >
                          {{ accountModels[acc.id] }}
                        </option>
                        <option
                          v-for="m in availableModelsCache[acc.id]"
                          :key="m.id"
                          :value="m.id"
                        >
                          {{ m.display_name && m.display_name !== m.id ? `${m.display_name} (${m.id})` : m.id }}
                        </option>
                      </select>
                      <input
                        v-else
                        :value="accountModels[acc.id] || ''"
                        :disabled="isRunning"
                        :placeholder="t('admin.accountBatchTest.selection.modelInputPlaceholder')"
                        class="compact-input h-9 flex-1"
                        @input="setAccountModel(acc.id, ($event.target as HTMLInputElement).value)"
                      />
                      <button
                        v-if="availableModelsCache[acc.id]?.length"
                        type="button"
                        class="icon-action-btn shrink-0"
                        :disabled="isRunning"
                        :title="
                          customModelInputMap[acc.id]
                            ? t('admin.accountBatchTest.selection.switchToModelSelect')
                            : t('admin.accountBatchTest.selection.switchToCustomModel')
                        "
                        @click="customModelInputMap[acc.id] = !customModelInputMap[acc.id]"
                      >
                        <Icon
                          :name="customModelInputMap[acc.id] ? 'chevronDown' : 'edit'"
                          size="xs"
                          :stroke-width="2"
                        />
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- Pagination Footer -->
          <div
            v-if="accountPagination.pages > 1"
            class="flex items-center justify-between border-t border-gray-100 px-5 py-3 text-xs text-gray-500 dark:border-dark-700 dark:text-dark-400"
          >
            <span>{{ accountPagination.page }} / {{ accountPagination.pages }}</span>
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="icon-action-btn"
                :disabled="accountPagination.page <= 1 || loadingAccounts"
                @click="changeAccountPage(accountPagination.page - 1)"
              >
                <Icon name="chevronLeft" size="xs" :stroke-width="2" />
              </button>
              <button
                type="button"
                class="icon-action-btn"
                :disabled="accountPagination.page >= accountPagination.pages || loadingAccounts"
                @click="changeAccountPage(accountPagination.page + 1)"
              >
                <Icon name="chevronRight" size="xs" :stroke-width="2" />
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- ==================== TAB 2: COMPARISON GALLERY & HISTORY ==================== -->
      <div v-else class="space-y-5">
        <!-- Single-Row Gallery Toolbar: Run/History Switcher + Filters + Columns -->
        <div class="card p-4">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <!-- Left: Active Run / Last 5 History Selector -->
            <div class="flex flex-wrap items-center gap-2.5">
              <Icon name="clock" size="sm" class="text-gray-400" :stroke-width="2" />
              <select
                :value="viewingHistoryId || '__live__'"
                class="compact-select min-w-[230px]"
                @change="handleHistorySelectChange(($event.target as HTMLSelectElement).value)"
              >
                <option v-if="liveItems.length > 0" value="__live__">
                  {{ t('admin.accountBatchTest.history.currentRun') }} ({{ liveItems.length }})
                </option>
                <option v-else-if="historyRuns.length === 0" value="__live__">
                  {{ t('admin.accountBatchTest.history.emptyShort') }}
                </option>
                <option v-for="run in historyRuns" :key="run.id" :value="run.id">
                  {{ formatRunTime(run.created_at) }} · {{ run.summary.with_html }}/{{ run.summary.total }} HTML
                  <template v-if="run.summary.failed > 0"> · {{ run.summary.failed }} ERR</template>
                </option>
              </select>

              <button
                v-if="viewingHistoryRun"
                type="button"
                class="icon-action-btn text-gray-400 hover:border-red-200 hover:bg-red-50 hover:text-red-600 dark:hover:border-red-900 dark:hover:bg-red-950/40 dark:hover:text-red-400"
                :title="t('common.delete')"
                @click="confirmDeleteHistory(viewingHistoryRun)"
              >
                <Icon name="trash" size="xs" :stroke-width="2" />
              </button>

              <button
                v-if="retryableFailedItems.length > 0"
                type="button"
                class="btn btn-secondary btn-sm"
                @click="retryFailedItems"
              >
                <Icon name="refresh" size="xs" :stroke-width="2" />
                <span>{{ t('admin.accountBatchTest.gallery.retryFailed', { count: retryableFailedItems.length }) }}</span>
              </button>

              <span v-if="savingHistory" class="text-xs text-primary-600 dark:text-primary-400">
                {{ t('admin.accountBatchTest.history.saving') }}
              </span>
              <span v-else-if="historyNotice" class="text-xs text-emerald-600 dark:text-emerald-400">
                {{ historyNotice }}
              </span>
            </div>

            <!-- Right: Gallery Result Filters & Grid Columns -->
            <div v-if="displayItems.length > 0" class="flex flex-wrap items-center gap-2">
              <div class="inline-flex rounded-lg border border-gray-200 bg-gray-50 p-0.5 text-xs dark:border-dark-600 dark:bg-dark-900">
                <button
                  v-for="tab in visibleStatusTabs"
                  :key="tab.value"
                  type="button"
                  :class="[
                    'rounded-md px-2.5 py-1 font-medium transition-colors',
                    galleryFilter.status === tab.value
                      ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                      : 'text-gray-500 hover:text-gray-800 dark:text-dark-400 dark:hover:text-gray-200'
                  ]"
                  @click="galleryFilter.status = tab.value"
                >
                  {{ tab.label }}
                  <span class="ml-1 opacity-70">{{ tab.count }}</span>
                </button>
              </div>

              <select
                v-if="galleryPlatforms.length > 1"
                v-model="galleryFilter.platform"
                class="compact-select w-32"
              >
                <option value="">{{ t('admin.accountBatchTest.gallery.allPlatforms') }}</option>
                <option v-for="p in galleryPlatforms" :key="p" :value="p">{{ p }}</option>
              </select>

              <input
                v-model="galleryFilter.search"
                type="text"
                class="compact-input w-44"
                :placeholder="t('admin.accountBatchTest.gallery.searchPlaceholder')"
              />

              <div class="hidden rounded-lg border border-gray-200 bg-gray-50 p-0.5 text-xs md:inline-flex dark:border-dark-600 dark:bg-dark-900">
                <button
                  v-for="cols in [2, 3, 4]"
                  :key="cols"
                  type="button"
                  :class="[
                    'rounded-md px-2 py-1 font-medium transition-colors',
                    galleryCols === cols
                      ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                      : 'text-gray-500 hover:text-gray-800 dark:text-dark-400 dark:hover:text-gray-200'
                  ]"
                  @click="galleryCols = cols"
                >
                  {{ cols }}
                </button>
              </div>
            </div>
          </div>

          <!-- Slim Progress Bar while running -->
          <div v-if="isRunning && liveItems.length > 0" class="mt-3 flex items-center gap-3">
            <div class="h-1.5 flex-1 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
              <div
                class="h-full rounded-full bg-primary-500 transition-all duration-300"
                :style="{ width: `${runProgressPercent}%` }"
              ></div>
            </div>
            <span class="shrink-0 font-mono text-xs text-gray-500 dark:text-dark-300">
              {{ completedLiveCount }} / {{ liveItems.length }}
            </span>
          </div>
        </div>

        <!-- Empty Gallery State -->
        <div
          v-if="displayItems.length === 0"
          class="card flex flex-col items-center justify-center py-20 text-center"
        >
          <Icon name="beaker" size="xl" class="mb-3 text-gray-300 dark:text-dark-500" :stroke-width="1.5" />
          <p class="max-w-md text-sm text-gray-500 dark:text-dark-400">
            {{ t('admin.accountBatchTest.gallery.empty') }}
          </p>
          <button
            type="button"
            class="btn btn-primary btn-md mt-5"
            @click="activeTab = 'setup'"
          >
            {{ t('admin.accountBatchTest.gallery.goSetup') }}
          </button>
        </div>

        <!-- Filtered Empty State -->
        <div
          v-else-if="filteredGalleryItems.length === 0"
          class="card py-14 text-center text-sm text-gray-500 dark:text-dark-400"
        >
          {{ t('admin.accountBatchTest.gallery.noMatchedResults') }}
        </div>

        <!-- Spacious Side-by-Side Comparison Gallery -->
        <div v-else :class="['grid gap-5', galleryGridClass]">
          <div
            v-for="item in filteredGalleryItems"
            :key="item.accountId"
            class="group flex flex-col overflow-hidden rounded-2xl border border-gray-200/80 bg-white shadow-sm transition-all duration-200 hover:border-gray-300 hover:shadow-md dark:border-dark-700 dark:bg-dark-800 dark:hover:border-dark-600"
          >
            <!-- Canvas First: Desktop-Scaled Offline Sandbox Preview -->
            <div class="relative aspect-[16/10] w-full overflow-hidden bg-white dark:bg-gray-950">
              <ScaledSandboxFrame
                v-if="item.hasHtml && item.html"
                :srcdoc="buildSandboxPreviewSrcdoc(item.html)"
                :title="`preview-${item.accountName}`"
              />

              <div
                v-else-if="item.hasHtml && item.loadingHtml"
                class="flex h-full flex-col items-center justify-center gap-2 bg-gray-50 p-4 text-xs text-gray-500 dark:bg-dark-900 dark:text-dark-300"
              >
                <Icon name="refresh" size="md" class="animate-spin text-primary-500" :stroke-width="2" />
                <span>{{ t('admin.accountBatchTest.history.loadingHtml') }}</span>
              </div>

              <div
                v-else-if="item.status === 'running'"
                class="flex h-full flex-col justify-between bg-gray-950 p-4 font-mono text-xs text-emerald-300"
              >
                <div class="flex items-center justify-between gap-2">
                  <div class="flex items-center gap-2 text-amber-300">
                    <Icon name="refresh" size="sm" class="animate-spin" :stroke-width="2" />
                    <span v-if="item.rawOutput.length > 0">
                      {{ t('admin.accountBatchTest.gallery.streaming', { chars: item.rawOutput.length }) }}
                    </span>
                    <span v-else-if="item.thinkingText.length > 0">
                      {{ t('admin.accountBatchTest.gallery.thinking', { chars: item.thinkingText.length }) }}
                    </span>
                    <span v-else>
                      {{ t('admin.accountBatchTest.gallery.waitingResponse') }}
                    </span>
                  </div>
                  <span v-if="item.durationMs > 0" class="shrink-0 text-[11px] text-gray-400">
                    {{ formatDurationMs(item.durationMs) }}
                  </span>
                </div>
                <pre
                  v-if="item.rawOutput.length > 0"
                  class="mt-2 flex-1 overflow-hidden whitespace-pre-wrap break-all text-[11px] text-emerald-200/90"
                >{{ item.rawOutput.slice(-450) }}</pre>
                <pre
                  v-else-if="item.thinkingText.length > 0"
                  class="mt-2 flex-1 overflow-hidden whitespace-pre-wrap break-all text-[11px] text-gray-400"
                >{{ item.thinkingText.slice(-450) }}</pre>
                <div v-else class="flex flex-1 items-center justify-center text-[11px] text-gray-500">
                  {{ t('admin.accountBatchTest.gallery.waitingResponseHint') }}
                </div>
              </div>

              <div
                v-else-if="item.status === 'pending'"
                class="flex h-full flex-col items-center justify-center gap-2 bg-gray-50 text-xs text-gray-400 dark:bg-dark-900"
              >
                <Icon name="clock" size="lg" :stroke-width="1.5" />
                <span>{{ t('admin.accountBatchTest.gallery.waiting') }}</span>
              </div>

              <div
                v-else-if="item.status === 'cancelled'"
                class="flex h-full flex-col items-center justify-center gap-2.5 bg-gray-50/90 p-5 text-center dark:bg-dark-900"
              >
                <Icon name="clock" size="lg" class="text-gray-400 dark:text-dark-400" :stroke-width="1.5" />
                <p class="text-xs text-gray-500 dark:text-dark-300">
                  {{ t('admin.accountBatchTest.gallery.cancelledHint') }}
                </p>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  @click="retrySingleItem(item)"
                >
                  <Icon name="refresh" size="xs" :stroke-width="2" />
                  <span>{{ t('admin.accountBatchTest.gallery.retry') }}</span>
                </button>
              </div>

              <div
                v-else-if="item.status === 'error'"
                class="flex h-full flex-col items-center justify-center gap-2.5 bg-red-50/70 p-5 text-center dark:bg-red-950/30"
              >
                <Icon name="exclamationCircle" size="lg" class="text-red-500" :stroke-width="1.5" />
                <p class="line-clamp-4 break-all text-xs text-red-700 dark:text-red-300">
                  {{ item.error || t('admin.accountBatchTest.gallery.status.error') }}
                </p>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  @click="retrySingleItem(item)"
                >
                  <Icon name="refresh" size="xs" :stroke-width="2" />
                  <span>{{ t('admin.accountBatchTest.gallery.retry') }}</span>
                </button>
              </div>

              <div
                v-else
                class="flex h-full flex-col items-center justify-center bg-amber-50/60 p-5 text-center dark:bg-amber-950/20"
              >
                <Icon name="document" size="lg" class="mb-2 text-amber-500" :stroke-width="1.5" />
                <p class="text-xs text-amber-700 dark:text-amber-300">
                  {{
                    item.hasHtml
                      ? t('admin.accountBatchTest.gallery.htmlNotLoaded')
                      : t('admin.accountBatchTest.gallery.noHtmlHint')
                  }}
                </p>
              </div>

              <!-- Subtle Status Overlay Pill -->
              <span
                :class="[
                  'pointer-events-none absolute right-2.5 top-2.5 rounded-full px-2 py-0.5 text-[11px] font-medium backdrop-blur-sm',
                  resultStatusBadgeClass(item.status)
                ]"
              >
                {{ t(`admin.accountBatchTest.gallery.status.${item.status}`) }}
              </span>
            </div>

            <!-- Clean Card Footer: Metadata + Icon Actions -->
            <div class="flex items-center justify-between gap-3 border-t border-gray-100 px-4 py-3 dark:border-dark-700">
              <div class="min-w-0 flex-1">
                <div class="truncate text-sm font-semibold text-gray-900 dark:text-white" :title="item.accountName">
                  {{ item.accountName }}
                </div>
                <div
                  class="mt-0.5 truncate text-xs text-gray-500 dark:text-dark-400"
                  :title="`${item.platform} · ${item.actualModel || item.requestedModel || 'default'}`"
                >
                  <span>{{ item.platform }}</span>
                  <span class="mx-1">·</span>
                  <span class="font-mono">{{ item.actualModel || item.requestedModel || 'default' }}</span>
                  <span v-if="item.durationMs > 0" class="mx-1">·</span>
                  <span v-if="item.durationMs > 0" class="font-mono">{{ formatDurationMs(item.durationMs) }}</span>
                </div>
              </div>

              <div class="flex shrink-0 items-center gap-1">
                <button
                  v-if="item.hasHtml && item.html"
                  type="button"
                  class="icon-action-btn"
                  :title="t('admin.accountBatchTest.gallery.enlarge')"
                  @click="openLightbox(item)"
                >
                  <Icon name="eye" size="xs" :stroke-width="2" />
                </button>
                <button
                  type="button"
                  class="icon-action-btn"
                  :disabled="!item.html && !item.rawOutput"
                  :title="t('admin.accountBatchTest.gallery.viewCode')"
                  @click="openSourceModal(item)"
                >
                  <Icon name="document" size="xs" :stroke-width="2" />
                </button>
                <button
                  v-if="item.hasHtml && item.html"
                  type="button"
                  class="icon-action-btn"
                  :title="t('admin.accountBatchTest.gallery.downloadHtml')"
                  @click="downloadItemHtml(item)"
                >
                  <Icon name="download" size="xs" :stroke-width="2" />
                </button>
                <button
                  type="button"
                  class="icon-action-btn"
                  :disabled="item.status === 'running'"
                  :title="t('admin.accountBatchTest.gallery.retry')"
                  @click="retrySingleItem(item)"
                >
                  <Icon name="refresh" size="xs" :class="{ 'animate-spin': item.status === 'running' }" :stroke-width="2" />
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Fullscreen Static Comparison Lightbox -->
    <Teleport to="body">
      <div
        v-if="lightboxItem"
        class="fixed inset-0 z-[100] flex flex-col bg-black/85 p-4 sm:p-6"
        @click.self="lightboxAccountId = null"
      >
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2 text-white">
          <div class="flex flex-wrap items-center gap-2.5">
            <span class="text-base font-semibold">{{ lightboxItem.accountName }}</span>
            <span class="text-xs text-gray-300">
              {{ lightboxItem.platform }} · {{ lightboxItem.actualModel || lightboxItem.requestedModel || 'default' }}
            </span>
            <span v-if="lightboxItem.durationMs > 0" class="font-mono text-xs text-gray-400">
              {{ formatDurationMs(lightboxItem.durationMs) }}
            </span>
            <span class="text-xs text-gray-400">
              ({{ lightboxIndex + 1 }} / {{ htmlLightboxList.length }})
            </span>
          </div>
          <div class="flex items-center gap-2">
            <button
              type="button"
              class="rounded-lg bg-white/15 px-3 py-1.5 text-xs font-medium hover:bg-white/25 disabled:opacity-40"
              :disabled="htmlLightboxList.length <= 1"
              @click="stepLightbox(-1)"
            >
              {{ t('admin.accountBatchTest.gallery.prevCard') }}
            </button>
            <button
              type="button"
              class="rounded-lg bg-white/15 px-3 py-1.5 text-xs font-medium hover:bg-white/25 disabled:opacity-40"
              :disabled="htmlLightboxList.length <= 1"
              @click="stepLightbox(1)"
            >
              {{ t('admin.accountBatchTest.gallery.nextCard') }}
            </button>
            <button
              type="button"
              class="rounded-lg bg-white/15 px-3 py-1.5 text-xs font-medium hover:bg-white/25"
              @click="downloadItemHtml(lightboxItem)"
            >
              {{ t('admin.accountBatchTest.gallery.downloadHtml') }}
            </button>
            <button
              type="button"
              class="rounded-lg bg-white/15 p-1.5 hover:bg-white/25"
              @click="lightboxAccountId = null"
            >
              <Icon name="x" size="md" :stroke-width="2" />
            </button>
          </div>
        </div>
        <div class="min-h-0 flex-1 overflow-hidden rounded-2xl bg-white shadow-2xl">
          <iframe
            sandbox="allow-scripts"
            referrerpolicy="no-referrer"
            :srcdoc="buildSandboxPreviewSrcdoc(lightboxItem.html)"
            :title="`lightbox-${lightboxItem.accountName}`"
            class="h-full w-full border-0 bg-white"
          ></iframe>
        </div>
      </div>
    </Teleport>

    <!-- Source / Raw Output Dialog -->
    <BaseDialog
      :show="Boolean(sourceModalItem)"
      :title="
        sourceModalItem
          ? `${sourceModalItem.accountName} - ${t('admin.accountBatchTest.gallery.sourceTitle')}`
          : ''
      "
      width="wide"
      @close="sourceModalItem = null"
    >
      <div v-if="sourceModalItem" class="space-y-3">
        <div class="flex items-center justify-between gap-2">
          <div class="inline-flex rounded-lg border border-gray-200 bg-gray-50 p-0.5 text-xs dark:border-dark-600 dark:bg-dark-900">
            <button
              type="button"
              :class="[
                'rounded-md px-3 py-1.5 font-medium transition-colors',
                sourceModalTab === 'html'
                  ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                  : 'text-gray-600 dark:text-dark-300'
              ]"
              @click="sourceModalTab = 'html'"
            >
              {{ t('admin.accountBatchTest.gallery.tabHtml') }}
            </button>
            <button
              type="button"
              :class="[
                'rounded-md px-3 py-1.5 font-medium transition-colors',
                sourceModalTab === 'raw'
                  ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                  : 'text-gray-600 dark:text-dark-300'
              ]"
              @click="sourceModalTab = 'raw'"
            >
              {{ t('admin.accountBatchTest.gallery.tabRaw') }}
            </button>
          </div>
          <button type="button" class="btn btn-secondary btn-sm" @click="copySourceModalContent">
            <Icon name="copy" size="xs" :stroke-width="2" />
            <span>{{ t('admin.accountBatchTest.gallery.copyCode') }}</span>
          </button>
        </div>

        <pre
          class="max-h-[60vh] overflow-auto whitespace-pre-wrap break-all rounded-xl border border-gray-800 bg-gray-950 p-4 font-mono text-xs text-gray-100"
        >{{ sourceModalTab === 'html' ? sourceModalItem.html || '-' : sourceModalItem.rawOutput || '-' }}</pre>
      </div>
    </BaseDialog>
  </AppLayout>
</template>

<script lang="ts">
import { ref as moduleRef } from 'vue'
import type { AccountBatchTestItemStatus as ModuleBatchStatus } from '@/api/admin/accounts'

interface GalleryCardItem {
  accountId: number
  accountName: string
  platform: string
  accountType: string
  requestedModel: string
  actualModel: string
  status: ModuleBatchStatus
  durationMs: number
  error: string
  hasHtml: boolean
  html: string
  rawOutput: string
  thinkingText: string
  loadingHtml?: boolean
}

// Module-level live run state survives switching admin sidebar tabs without aborting active probes.
const isRunning = moduleRef(false)
const activeRunId = moduleRef('')
const liveItems = moduleRef<GalleryCardItem[]>([])
const activeControllers = new Map<number, AbortController>()
let runAborted = false
let saveChain: Promise<void> = Promise.resolve()
</script>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import AccountTableFilters from '@/components/admin/account/AccountTableFilters.vue'
import Select from '@/components/common/Select.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { Icon } from '@/components/icons'
import { adminAPI } from '@/api/admin'
import type {
  AccountBatchTestHistoryItem,
  AccountBatchTestHistoryRun,
  AccountBatchTestItemStatus
} from '@/api/admin/accounts'
import { buildApiUrl } from '@/api/client'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores'
import type { AccountListItem, AdminGroup, ClaudeModel } from '@/types'
import {
  BATCH_TEST_PRESETS,
  DEFAULT_REASONING_EFFORT,
  REASONING_EFFORT_OPTIONS,
  buildSandboxPreviewSrcdoc,
  createBatchRunId,
  extractHtmlDocument,
  filterGalleryItems,
  formatDurationMs,
  type GalleryStatusFilter,
  type ReasoningEffortValue
} from './accountBatchTestUtils'
import ScaledSandboxFrame from './ScaledSandboxFrame.vue'

const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

// Workspace tab ('setup' vs 'gallery')
const activeTab = ref<'setup' | 'gallery'>(isRunning.value ? 'gallery' : 'setup')
const promptExpanded = ref(false)

// Test configuration
const selectedPresetId = ref(BATCH_TEST_PRESETS[0].id)
const activePreset = computed(
  () => BATCH_TEST_PRESETS.find((p) => p.id === selectedPresetId.value) || BATCH_TEST_PRESETS[0]
)
const presetOptions = computed(() =>
  BATCH_TEST_PRESETS.map((p) => ({ value: p.id, label: t(p.nameKey) }))
)
const promptText = ref(BATCH_TEST_PRESETS[0].prompt)
const reasoningEffort = ref<ReasoningEffortValue>(DEFAULT_REASONING_EFFORT)
const reasoningEffortOptions = computed(() =>
  REASONING_EFFORT_OPTIONS.map((opt) => ({ value: opt.value, label: t(opt.labelKey) }))
)
const concurrency = ref(3)
const concurrencyOptions = [1, 2, 3, 5, 8].map((n) => ({ value: n, label: String(n) }))

function handleReasoningEffortChange(value: string | number | boolean | null) {
  reasoningEffort.value = String(value ?? '') as ReasoningEffortValue
}

function handlePresetChange(value: string | number | boolean | null) {
  const next = BATCH_TEST_PRESETS.find((p) => p.id === String(value))
  if (!next) return
  selectedPresetId.value = next.id
  promptText.value = next.prompt
}

function resetPromptToDefault() {
  promptText.value = activePreset.value.prompt
}

// Account list & filtering
const loadingAccounts = ref(false)
const accounts = ref<AccountListItem[]>([])
const groups = ref<AdminGroup[]>([])
const accountParams = reactive({
  platform: '',
  type: '',
  status: 'active',
  privacy_mode: '',
  group: '',
  search: ''
})
const accountPagination = reactive({
  page: 1,
  pageSize: 100,
  total: 0,
  pages: 1
})

// Selection & per-account model assignment
const selectedAccountMap = reactive<Record<number, AccountListItem>>({})
const accountModels = reactive<Record<number, string>>({})
const availableModelsCache = reactive<Record<number, ClaudeModel[]>>({})
const loadingModelMap = reactive<Record<number, boolean>>({})
const customModelInputMap = reactive<Record<number, boolean>>({})
const batchFillPlatform = ref('')
const batchFillModel = ref('')
let modelPrefetchVersion = 0

const selectedAccounts = computed(() => Object.values(selectedAccountMap))
const selectedCount = computed(() => selectedAccounts.value.length)
const selectedPlatforms = computed(() => {
  const set = new Set<string>()
  for (const acc of selectedAccounts.value) set.add(acc.platform)
  return Array.from(set).sort()
})
const batchFillModelOptions = computed(() => {
  const set = new Set<string>()
  for (const acc of accounts.value) {
    if (batchFillPlatform.value && acc.platform !== batchFillPlatform.value) continue
    for (const m of availableModelsCache[acc.id] || []) set.add(m.id)
  }
  return Array.from(set)
})
const allCurrentPageSelected = computed(
  () => accounts.value.length > 0 && accounts.value.every((acc) => Boolean(selectedAccountMap[acc.id]))
)

let filterDebounceTimer: ReturnType<typeof setTimeout> | null = null

function debouncedFilterChange() {
  if (filterDebounceTimer) clearTimeout(filterDebounceTimer)
  filterDebounceTimer = setTimeout(() => {
    accountPagination.page = 1
    void loadAccounts()
  }, 300)
}

function handleFilterChange() {
  accountPagination.page = 1
  void loadAccounts()
}

function changeAccountPage(nextPage: number) {
  accountPagination.page = nextPage
  void loadAccounts()
}

async function loadGroups() {
  try {
    groups.value = await adminAPI.groups.getAll()
  } catch (err) {
    console.error('Failed to load groups:', err)
  }
}

async function loadAccounts() {
  loadingAccounts.value = true
  try {
    const res = await adminAPI.accounts.list(accountPagination.page, accountPagination.pageSize, {
      platform: accountParams.platform || undefined,
      type: accountParams.type || undefined,
      status: accountParams.status || undefined,
      privacy_mode: accountParams.privacy_mode || undefined,
      group: accountParams.group || undefined,
      search: accountParams.search.trim() || undefined,
      lite: '1'
    })
    accounts.value = res.items || []
    accountPagination.total = res.total || 0
    accountPagination.pages = Math.max(1, res.pages || 1)
    void prefetchModelsForAccounts(accounts.value)
  } catch (err) {
    console.error('Failed to load accounts:', err)
    appStore.showError(t('common.error'))
  } finally {
    loadingAccounts.value = false
  }
}

function toggleAccountSelection(acc: AccountListItem) {
  if (selectedAccountMap[acc.id]) {
    delete selectedAccountMap[acc.id]
  } else {
    selectedAccountMap[acc.id] = acc
  }
}

function toggleCurrentPage() {
  if (allCurrentPageSelected.value) {
    for (const acc of accounts.value) delete selectedAccountMap[acc.id]
  } else {
    for (const acc of accounts.value) selectedAccountMap[acc.id] = acc
  }
}

function clearSelection() {
  for (const key of Object.keys(selectedAccountMap)) {
    delete selectedAccountMap[Number(key)]
  }
}

function setAccountModel(accountId: number, modelId: string) {
  accountModels[accountId] = modelId
}

function hasModelInCache(accountId: number, modelId: string): boolean {
  return (availableModelsCache[accountId] || []).some((m) => m.id === modelId)
}

async function loadAccountModels(accountId: number, force = false) {
  if (!force && (availableModelsCache[accountId] || loadingModelMap[accountId])) return
  loadingModelMap[accountId] = true
  try {
    const models = await adminAPI.accounts.getAvailableModels(accountId)
    availableModelsCache[accountId] = models || []
    if (!accountModels[accountId] && models.length > 0) {
      const preferred = models.find((m) => m.id.includes('sonnet')) || models[0]
      accountModels[accountId] = preferred.id
    }
  } catch (err) {
    console.error(`Failed to load models for account ${accountId}:`, err)
  } finally {
    loadingModelMap[accountId] = false
  }
}

async function prefetchModelsForAccounts(list: AccountListItem[]) {
  const version = ++modelPrefetchVersion
  const pendingIds = list
    .map((acc) => acc.id)
    .filter((id) => !availableModelsCache[id] && !loadingModelMap[id])
  if (pendingIds.length === 0) return

  let cursor = 0
  const workerCount = Math.min(5, pendingIds.length)
  const workers = Array.from({ length: workerCount }, async () => {
    while (version === modelPrefetchVersion && cursor < pendingIds.length) {
      const id = pendingIds[cursor++]
      await loadAccountModels(id, false)
    }
  })
  await Promise.all(workers)
}

function applyModelToSelected() {
  const targetModel = batchFillModel.value.trim()
  for (const acc of selectedAccounts.value) {
    if (batchFillPlatform.value && acc.platform !== batchFillPlatform.value) continue
    accountModels[acc.id] = targetModel
  }
}

// History UI state (live run refs live at module scope above)
const historyRuns = ref<AccountBatchTestHistoryRun[]>([])
const viewingHistoryId = ref<string | null>(null)
const historyItems = ref<GalleryCardItem[]>([])
const savingHistory = ref(false)
const historyNotice = ref('')

const viewingHistoryRun = computed(
  () => historyRuns.value.find((r) => r.id === viewingHistoryId.value) || null
)
const displayItems = computed(() => (viewingHistoryId.value ? historyItems.value : liveItems.value))
const retryableFailedItems = computed(() =>
  displayItems.value.filter((i) => i.status === 'error' || i.status === 'cancelled')
)
const galleryBadgeCount = computed(() => {
  if (displayItems.value.length > 0) return displayItems.value.length
  return historyRuns.value[0]?.summary.total || 0
})
const completedLiveCount = computed(
  () => liveItems.value.filter((i) => i.status !== 'pending' && i.status !== 'running').length
)
const runProgressPercent = computed(() => {
  if (liveItems.value.length === 0) return 0
  return Math.round((completedLiveCount.value / liveItems.value.length) * 100)
})

// Gallery filters & layout
const galleryCols = ref(3)
const galleryFilter = reactive<{ status: GalleryStatusFilter; platform: string; search: string }>({
  status: 'all',
  platform: '',
  search: ''
})

const galleryCounts = computed(() => {
  let withHtml = 0
  let noHtml = 0
  let error = 0
  let running = 0
  for (const item of displayItems.value) {
    if (item.hasHtml) withHtml++
    if (item.status === 'no_html') noHtml++
    if (item.status === 'error' || item.status === 'cancelled') error++
    if (item.status === 'running' || item.status === 'pending') running++
  }
  return { total: displayItems.value.length, withHtml, noHtml, error, running }
})

const visibleStatusTabs = computed(() => {
  const tabs: Array<{ value: GalleryStatusFilter; label: string; count: number }> = [
    { value: 'all', label: t('admin.accountBatchTest.gallery.filterAll'), count: galleryCounts.value.total },
    { value: 'with_html', label: t('admin.accountBatchTest.gallery.filterWithHtml'), count: galleryCounts.value.withHtml }
  ]
  if (galleryCounts.value.noHtml > 0) {
    tabs.push({ value: 'no_html', label: t('admin.accountBatchTest.gallery.filterNoHtml'), count: galleryCounts.value.noHtml })
  }
  if (galleryCounts.value.error > 0) {
    tabs.push({ value: 'error', label: t('admin.accountBatchTest.gallery.filterError'), count: galleryCounts.value.error })
  }
  if (galleryCounts.value.running > 0) {
    tabs.push({ value: 'running', label: t('admin.accountBatchTest.gallery.filterRunning'), count: galleryCounts.value.running })
  }
  return tabs
})

const galleryPlatforms = computed(() => {
  const set = new Set<string>()
  for (const item of displayItems.value) set.add(item.platform)
  return Array.from(set).sort()
})

const filteredGalleryItems = computed(() => filterGalleryItems(displayItems.value, galleryFilter))

const galleryGridClass = computed(() => {
  if (galleryCols.value === 2) return 'grid-cols-1 md:grid-cols-2'
  if (galleryCols.value === 4) return 'grid-cols-1 md:grid-cols-2 xl:grid-cols-4'
  return 'grid-cols-1 md:grid-cols-2 xl:grid-cols-3'
})

async function openGalleryTab() {
  activeTab.value = 'gallery'
  if (historyRuns.value.length === 0) {
    await loadHistoryList()
  }
  if (liveItems.value.length === 0 && !viewingHistoryId.value && historyRuns.value.length > 0) {
    void selectHistoryRun(historyRuns.value[0])
  }
}

function handleHistorySelectChange(val: string) {
  if (val === '__live__') {
    viewingHistoryId.value = null
    historyItems.value = []
    return
  }
  const found = historyRuns.value.find((r) => r.id === val)
  if (found) void selectHistoryRun(found)
}

async function loadHistoryList() {
  try {
    historyRuns.value = await adminAPI.accounts.listBatchTestHistory()
  } catch (err) {
    console.error('Failed to load batch test history:', err)
  }
}

async function selectHistoryRun(run: AccountBatchTestHistoryRun) {
  viewingHistoryId.value = run.id
  galleryFilter.status = 'all'
  galleryFilter.platform = ''
  galleryFilter.search = ''

  const cards: GalleryCardItem[] = (run.items || []).map((item) => ({
    accountId: item.account_id,
    accountName: item.account_name,
    platform: item.platform,
    accountType: item.account_type,
    requestedModel: item.requested_model || '',
    actualModel: item.actual_model || '',
    status: item.status,
    durationMs: item.duration_ms || 0,
    error: item.error || '',
    hasHtml: Boolean(item.has_html),
    html: '',
    rawOutput: item.raw_output || '',
    thinkingText: '',
    loadingHtml: Boolean(item.has_html)
  }))
  historyItems.value = cards

  const htmlTargets = historyItems.value.filter((c) => c.hasHtml)
  let cursor = 0
  const workers = Array.from({ length: Math.min(4, htmlTargets.length) }, async () => {
    while (cursor < htmlTargets.length) {
      const card = htmlTargets[cursor++]
      try {
        const html = await adminAPI.accounts.getBatchTestHistoryItemHtml(run.id, card.accountId)
        if (viewingHistoryId.value !== run.id) return
        card.html = html
      } catch (err) {
        console.error(`Failed to load HTML for account ${card.accountId}:`, err)
      } finally {
        card.loadingHtml = false
      }
    }
  })
  await Promise.all(workers)
}

async function confirmDeleteHistory(run: AccountBatchTestHistoryRun) {
  if (!window.confirm(t('admin.accountBatchTest.history.deleteConfirm'))) return
  try {
    await adminAPI.accounts.deleteBatchTestHistory(run.id)
    await loadHistoryList()
    if (viewingHistoryId.value === run.id) {
      viewingHistoryId.value = null
      historyItems.value = []
      if (liveItems.value.length === 0 && historyRuns.value.length > 0) {
        void selectHistoryRun(historyRuns.value[0])
      }
    }
    appStore.showSuccess(t('admin.accountBatchTest.history.deleted'))
  } catch (err) {
    console.error('Failed to delete history:', err)
    appStore.showError(t('common.error'))
  }
}

function serializeItemsForSave(items: GalleryCardItem[]): AccountBatchTestHistoryItem[] {
  return items.map((item) => ({
    account_id: item.accountId,
    account_name: item.accountName,
    platform: item.platform,
    account_type: item.accountType,
    requested_model: item.requestedModel,
    actual_model: item.actualModel,
    status: item.status,
    duration_ms: item.durationMs,
    error: item.error || undefined,
    has_html: item.hasHtml,
    raw_output: item.rawOutput || undefined,
    html: item.html || undefined
  }))
}

function queuePersistRun(
  runId: string,
  testType: string,
  testName: string,
  prompt: string,
  effort: string,
  items: GalleryCardItem[]
) {
  saveChain = saveChain.then(async () => {
    savingHistory.value = true
    try {
      await adminAPI.accounts.saveBatchTestHistory(runId, {
        test_type: testType,
        test_name: testName,
        prompt,
        reasoning_effort: effort || undefined,
        items: serializeItemsForSave(items)
      })
      historyNotice.value = t('admin.accountBatchTest.history.saved')
      await loadHistoryList()
    } catch (err) {
      console.error('Failed to save batch test history:', err)
      historyNotice.value = t('admin.accountBatchTest.history.saveFailed')
    } finally {
      savingHistory.value = false
    }
  })
  return saveChain
}

// Single account read-only SSE execution
async function executeAccountProbe(
  item: GalleryCardItem,
  prompt: string,
  maxTokens: number,
  effort: string
) {
  const controller = new AbortController()
  activeControllers.set(item.accountId, controller)
  const startedAt = performance.now()

  item.status = 'running'
  item.error = ''
  item.rawOutput = ''
  item.thinkingText = ''
  item.html = ''
  item.hasHtml = false
  item.actualModel = ''
  item.durationMs = 0

  const elapsedTimer = setInterval(() => {
    item.durationMs = Math.round(performance.now() - startedAt)
  }, 500)

  let completedSuccess = false
  let streamError = ''

  try {
    const url = buildApiUrl(`/admin/accounts/${item.accountId}/test`)
    const response = await fetch(url, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${localStorage.getItem('auth_token') || ''}`,
        'Content-Type': 'application/json'
      },
      body: JSON.stringify({
        model_id: item.requestedModel.trim(),
        prompt,
        mode: 'default',
        read_only: true,
        max_tokens: maxTokens,
        reasoning_effort: effort
      }),
      signal: controller.signal
    })

    if (!response.ok) {
      const errText = await response.text().catch(() => '')
      throw new Error(errText ? `HTTP ${response.status}: ${errText.slice(0, 300)}` : `HTTP ${response.status}`)
    }

    const reader = response.body?.getReader()
    if (!reader) {
      throw new Error('No response body')
    }

    const decoder = new TextDecoder()
    let buffer = ''

    const handleLine = (line: string) => {
      const trimmed = line.trim()
      if (!trimmed.startsWith('data:')) return
      const jsonStr = trimmed.slice(5).trim()
      if (!jsonStr || jsonStr === '[DONE]') return
      try {
        const event = JSON.parse(jsonStr) as {
          type?: string
          text?: string
          model?: string
          success?: boolean
          error?: string
        }
        switch (event.type) {
          case 'test_start':
            if (event.model) item.actualModel = event.model
            break
          case 'thinking':
            if (event.text) item.thinkingText += event.text
            break
          case 'content':
            if (event.text) item.rawOutput += event.text
            break
          case 'test_complete':
            if (event.success) {
              completedSuccess = true
            } else {
              streamError = event.error || 'Test failed'
            }
            break
          case 'error':
            streamError = event.error || 'Unknown error'
            break
        }
      } catch {
        // Ignore malformed intermediate SSE frames
      }
    }

    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split('\n')
      buffer = lines.pop() || ''
      for (const line of lines) handleLine(line)
    }
    if (buffer.trim()) handleLine(buffer)

    item.durationMs = Math.round(performance.now() - startedAt)
    if (streamError) {
      item.status = 'error'
      item.error = streamError
      return
    }
    if (!completedSuccess && !item.rawOutput.trim()) {
      item.status = 'error'
      item.error = 'Empty stream response'
      return
    }

    const extracted = extractHtmlDocument(item.rawOutput)
    if (extracted) {
      item.html = extracted
      item.hasHtml = true
      item.status = 'success'
    } else {
      item.hasHtml = false
      item.status = 'no_html'
    }
  } catch (err: unknown) {
    item.durationMs = Math.round(performance.now() - startedAt)
    if (err instanceof DOMException && err.name === 'AbortError') {
      item.status = 'cancelled'
      item.error = ''
    } else {
      item.status = 'error'
      item.error = err instanceof Error ? err.message : String(err)
    }
  } finally {
    clearInterval(elapsedTimer)
    activeControllers.delete(item.accountId)
  }
}

async function startBatchRun() {
  if (selectedAccounts.value.length === 0) {
    appStore.showError(t('admin.accountBatchTest.selection.selectAtLeastOne'))
    return
  }
  const prompt = promptText.value.trim()
  if (!prompt) {
    appStore.showError(t('admin.accountBatchTest.selection.promptRequired'))
    return
  }

  viewingHistoryId.value = null
  historyItems.value = []
  historyNotice.value = ''
  galleryFilter.status = 'all'
  galleryFilter.platform = ''
  galleryFilter.search = ''
  activeTab.value = 'gallery'

  const runId = createBatchRunId()
  activeRunId.value = runId
  const testType = activePreset.value.id
  const testName = t(activePreset.value.nameKey)
  const maxTokens = activePreset.value.maxTokens
  const effort = reasoningEffort.value

  liveItems.value = selectedAccounts.value.map((acc) => ({
    accountId: acc.id,
    accountName: acc.name,
    platform: acc.platform,
    accountType: acc.type,
    requestedModel: (accountModels[acc.id] || '').trim(),
    actualModel: '',
    status: 'pending',
    durationMs: 0,
    error: '',
    hasHtml: false,
    html: '',
    rawOutput: '',
    thinkingText: ''
  }))

  isRunning.value = true
  runAborted = false

  let cursor = 0
  const itemsRef = liveItems.value
  const workerCount = Math.min(Math.max(1, concurrency.value), itemsRef.length)

  try {
    const workers = Array.from({ length: workerCount }, async () => {
      while (!runAborted && cursor < itemsRef.length) {
        const current = itemsRef[cursor++]
        if (!current) break
        await executeAccountProbe(current, prompt, maxTokens, effort)
      }
    })
    await Promise.all(workers)

    if (runAborted) {
      for (const item of itemsRef) {
        if (item.status === 'pending') item.status = 'cancelled'
      }
    }
  } finally {
    isRunning.value = false
    await queuePersistRun(runId, testType, testName, prompt, effort, itemsRef)
  }
}

function stopBatchRun() {
  runAborted = true
  for (const controller of activeControllers.values()) {
    controller.abort()
  }
  activeControllers.clear()
}

async function retryFailedItems() {
  const targets = displayItems.value.filter((i) => i.status === 'error' || i.status === 'cancelled')
  if (targets.length === 0) return

  const currentRun = viewingHistoryRun.value
  const prompt = (currentRun?.prompt || promptText.value).trim()
  if (!prompt) {
    appStore.showError(t('admin.accountBatchTest.selection.promptRequired'))
    return
  }
  const effort = currentRun?.reasoning_effort ?? reasoningEffort.value

  const ownsRunFlag = !isRunning.value
  if (ownsRunFlag) {
    isRunning.value = true
    runAborted = false
  }
  let cursor = 0
  const workerCount = Math.min(Math.max(1, concurrency.value), targets.length)

  try {
    const workers = Array.from({ length: workerCount }, async () => {
      while (!runAborted && cursor < targets.length) {
        const current = targets[cursor++]
        if (!current || current.status === 'running') continue
        await executeAccountProbe(current, prompt, activePreset.value.maxTokens, effort)
      }
    })
    await Promise.all(workers)
  } finally {
    if (ownsRunFlag) isRunning.value = false
    const targetRunId = currentRun?.id || activeRunId.value || createBatchRunId()
    if (!currentRun && !activeRunId.value) activeRunId.value = targetRunId
    const testType = currentRun?.test_type || activePreset.value.id
    const testName = currentRun?.test_name || t(activePreset.value.nameKey)
    await queuePersistRun(targetRunId, testType, testName, prompt, effort, displayItems.value)
  }
}

async function retrySingleItem(item: GalleryCardItem) {
  if (item.status === 'running') return
  const currentRun = viewingHistoryRun.value
  const prompt = (currentRun?.prompt || promptText.value).trim()
  if (!prompt) {
    appStore.showError(t('admin.accountBatchTest.selection.promptRequired'))
    return
  }
  const effort = currentRun?.reasoning_effort ?? reasoningEffort.value

  await executeAccountProbe(item, prompt, activePreset.value.maxTokens, effort)

  const targetRunId = currentRun?.id || activeRunId.value || createBatchRunId()
  if (!currentRun && !activeRunId.value) activeRunId.value = targetRunId
  const testType = currentRun?.test_type || activePreset.value.id
  const testName = currentRun?.test_name || t(activePreset.value.nameKey)
  await queuePersistRun(targetRunId, testType, testName, prompt, effort, displayItems.value)
}

// Lightbox & Source Modal
const lightboxAccountId = ref<number | null>(null)
const htmlLightboxList = computed(() =>
  filteredGalleryItems.value.filter((item) => item.hasHtml && Boolean(item.html))
)
const lightboxIndex = computed(() =>
  htmlLightboxList.value.findIndex((item) => item.accountId === lightboxAccountId.value)
)
const lightboxItem = computed(() =>
  lightboxIndex.value >= 0 ? htmlLightboxList.value[lightboxIndex.value] : null
)

function openLightbox(item: GalleryCardItem) {
  lightboxAccountId.value = item.accountId
}

function stepLightbox(delta: number) {
  const list = htmlLightboxList.value
  if (list.length <= 1 || lightboxIndex.value < 0) return
  const nextIdx = (lightboxIndex.value + delta + list.length) % list.length
  lightboxAccountId.value = list[nextIdx].accountId
}

function handleKeydown(event: KeyboardEvent) {
  if (!lightboxItem.value) return
  if (event.key === 'Escape') {
    lightboxAccountId.value = null
  } else if (event.key === 'ArrowLeft') {
    stepLightbox(-1)
  } else if (event.key === 'ArrowRight') {
    stepLightbox(1)
  }
}

const sourceModalItem = ref<GalleryCardItem | null>(null)
const sourceModalTab = ref<'html' | 'raw'>('html')

function openSourceModal(item: GalleryCardItem) {
  sourceModalItem.value = item
  sourceModalTab.value = item.html ? 'html' : 'raw'
}

function copySourceModalContent() {
  if (!sourceModalItem.value) return
  const content =
    sourceModalTab.value === 'html' ? sourceModalItem.value.html : sourceModalItem.value.rawOutput
  if (!content) return
  copyToClipboard(content, t('admin.accountBatchTest.gallery.copied'))
}

function downloadItemHtml(item: GalleryCardItem) {
  if (!item.html) return
  const safeName = item.accountName.replace(/[^a-zA-Z0-9._-\u4e00-\u9fa5]/g, '_')
  const blob = new Blob([item.html], { type: 'text/html;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `${safeName}-${item.accountId}.html`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

function formatRunTime(iso: string): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function accountStatusDotClass(status: string): string {
  switch (status) {
    case 'active':
      return 'bg-emerald-500'
    case 'error':
      return 'bg-red-500'
    case 'rate_limited':
    case 'temp_unschedulable':
      return 'bg-amber-500'
    default:
      return 'bg-gray-400'
  }
}

function resultStatusBadgeClass(status: AccountBatchTestItemStatus): string {
  switch (status) {
    case 'success':
      return 'bg-emerald-500/15 text-emerald-700 dark:bg-emerald-500/25 dark:text-emerald-300'
    case 'running':
      return 'bg-blue-500/15 text-blue-700 dark:bg-blue-500/25 dark:text-blue-300'
    case 'no_html':
      return 'bg-amber-500/15 text-amber-700 dark:bg-amber-500/25 dark:text-amber-300'
    case 'error':
      return 'bg-red-500/15 text-red-700 dark:bg-red-500/25 dark:text-red-300'
    default:
      return 'bg-gray-500/15 text-gray-700 dark:bg-gray-500/25 dark:text-gray-300'
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
  void Promise.all([loadGroups(), loadAccounts(), loadHistoryList()])
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
  if (filterDebounceTimer) clearTimeout(filterDebounceTimer)
})
</script>

<style scoped>
.compact-select,
.compact-input {
  @apply h-8 rounded-lg border border-gray-200 bg-white px-2.5 text-xs text-gray-900;
  @apply transition-colors focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/25;
  @apply disabled:cursor-not-allowed disabled:bg-gray-100 disabled:opacity-60;
  @apply dark:border-dark-600 dark:bg-dark-800 dark:text-gray-100 dark:disabled:bg-dark-900;
}

.icon-action-btn {
  @apply inline-flex h-8 w-8 items-center justify-center rounded-lg border border-gray-200 bg-white text-gray-600;
  @apply transition-colors hover:border-gray-300 hover:bg-gray-50 hover:text-gray-900;
  @apply disabled:cursor-not-allowed disabled:opacity-40;
  @apply dark:border-dark-600 dark:bg-dark-800 dark:text-dark-300 dark:hover:border-dark-500 dark:hover:bg-dark-700 dark:hover:text-white;
}
</style>
