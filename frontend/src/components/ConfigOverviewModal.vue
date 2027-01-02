<script setup lang="ts">
import { computed, ref, toRef, watch } from 'vue'
import ConfirmModal from './ConfirmModal.vue'
import ConfigOverviewTabView from './ConfigOverviewTab.vue'
import ConfigCardModal from './ConfigCardModal.vue'
import KeybindsAndScriptsTab, { type KeybindsSubView } from './KeybindsAndScriptsTab.vue'
import ConfigDoctorPanel from './ConfigDoctorPanel.vue'
import ConfigOverviewHeader from './config-overview/ConfigOverviewHeader.vue'
import ConfigOverviewNavRail from './config-overview/ConfigOverviewNavRail.vue'
import ConfigOverviewComparePane from './config-overview/ConfigOverviewComparePane.vue'
import { useConfigOverviewData } from './config-overview/useConfigOverviewData'
import { useConfigOverviewActions } from './config-overview/useConfigOverviewActions'
import { useConfigOverviewCompare } from './config-overview/useConfigOverviewCompare'
import type { ConfigOverviewTab } from './config-overview/types'
import type { ConfigProfile, DoctorReport, UserCardInfo } from '../types'
import { readSavedMouseDpi } from '../utils/configOverview'
import { useEscapeHandler } from '../utils/modalStack'
import { useFocusTrap } from '../utils/a11y'
import { useConfirm, type ConfirmOptions } from '../composables/useConfirm'

export type { ConfigOverviewTab } from './config-overview/types'

const props = withDefaults(
  defineProps<{
    visible: boolean
    accountId: string
    username?: string
    /** 可选的外部预加载配置；打开弹窗时仍支持刷新。 */
    initialProfile?: ConfigProfile | null
    /** 可选的外部预加载配置检查报告；打开弹窗时仍支持刷新。 */
    initialDoctorReport?: DoctorReport | null
    /** 供账号卡健康状态徽标或入口直接跳转至指定页面。 */
    initialTab?: ConfigOverviewTab
    /** 来自主工作台准星摘要的可选展示文案。 */
    crosshairSummaryText?: string
    /** 来自主工作台的准星分享码（供配置名片展示）。 */
    crosshairShareCode?: string
    /** 来自主工作台的分辨率文本（供配置名片展示）。 */
    videoResolutionText?: string
    /** 来自主工作台的刷新率文本（供配置名片展示）。 */
    videoRefreshRateText?: string
    /** 已扫描的本地 Steam 账号列表，供「跨账号对比」选择右侧对比目标。 */
    accounts?: UserCardInfo[]
  }>(),
  {
    username: '',
    initialProfile: null,
    initialDoctorReport: null,
    initialTab: 'overview',
    crosshairSummaryText: '',
    crosshairShareCode: '',
    videoResolutionText: '',
    videoRefreshRateText: '',
    accounts: () => [],
  },
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'open-viewmodel'): void
  (e: 'open-crosshair'): void
  (e: 'open-cfg-file', filename: string): void
  (e: 'focus-launch-options'): void
  (e: 'keybinds-changed'): void
}>()

const {
  confirmState,
  showConfirm,
  onConfirmModalConfirm,
  onConfirmModalSecondary,
  onConfirmModalCancel,
} = useConfirm()

function guardedShowConfirm(opts: ConfirmOptions) {
  if (!props.visible) {
    opts.onCancel?.()
    return
  }
  showConfirm(opts)
}

const modalContainerRef = ref<HTMLElement | null>(null)
const isOpen = computed(() => props.visible)
useEscapeHandler(isOpen, () => emit('close'))
useFocusTrap(isOpen, modalContainerRef)

// 左侧平铺 WinUI 3 导航：参数总览 / 按键绑定 / 自定义脚本 / 配置检查 / 跨账号对比
const activeTab = ref<ConfigOverviewTab>(props.initialTab)
const keybindsSubView = ref<KeybindsSubView>('binds')

function selectNav(tab: ConfigOverviewTab, subView?: KeybindsSubView) {
  activeTab.value = tab
  if (subView) {
    keybindsSubView.value = subView
  }
}

const configCardVisible = ref(false)
const configCardDpi = ref(readSavedMouseDpi())

function handleOpenConfigCard(dpi: number) {
  configCardDpi.value = dpi
  configCardVisible.value = true
}

const accountIdRef = toRef(props, 'accountId')

const {
  loading,
  loadError,
  profile,
  doctorLoading,
  doctorError,
  doctorReport,
  managedKeybindsState,
  managedScriptsState,
  managedConvarsState,
  activeBindingsCount,
  totalScriptsNavCount,
  autoexecMissingLaunch,
  autoexecExists,
  hasMalformedAutoexecBlock,
  fetchDoctorReport,
  fetchManagedKeybinds,
  fetchManagedScripts,
  fetchManagedConvars,
  refreshAll,
} = useConfigOverviewData({
  accountId: accountIdRef,
  initialProfile: toRef(props, 'initialProfile'),
  initialDoctorReport: toRef(props, 'initialDoctorReport'),
})

const {
  savingKeybind,
  savingScript,
  savingConvars,
  fixingDoctorId,
  keybindSaveSeq,
  scriptSaveSeq,
  convarSaveSeq,
  keybindFeedback,
  keybindFeedbackType,
  resetConfirmPending,
  handleSaveManagedConvars,
  handleClearManagedConvars,
  handleApplyDoctorFix,
  handleSaveKeybind,
  handleUnbindKeybind,
  handleRemoveManagedKeybind,
  handleClearManagedKeybinds,
  handleSaveScript,
  handleDeleteScript,
  handleClearManagedScripts,
} = useConfigOverviewActions({
  accountId: accountIdRef,
  showConfirm,
  guardedShowConfirm,
  refreshAll,
  managedKeybindsState,
  managedScriptsState,
  managedConvarsState,
  onKeybindsChanged: () => emit('keybinds-changed'),
})

const {
  compareTargetId,
  compareLoading,
  compareError,
  compareReport,
  otherAccounts,
  compareLeftTitle,
  compareRightTitle,
  fetchCrossAccountDiff,
} = useConfigOverviewCompare({
  visible: isOpen,
  activeTab,
  accountId: accountIdRef,
  username: toRef(props, 'username'),
  accounts: toRef(props, 'accounts'),
})

function handleRefreshActiveTab() {
  if (activeTab.value === 'compare') {
    void fetchCrossAccountDiff()
    return
  }
  void refreshAll()
}

watch(
  () => [props.visible, props.accountId] as const,
  ([vis], prev) => {
    const accountChanged = prev && prev[1] !== props.accountId
    if (!vis || accountChanged) {
      resetConfirmPending()
      configCardVisible.value = false
      if (confirmState.value.visible) {
        onConfirmModalCancel()
      }
    }
    if (vis) {
      activeTab.value = props.initialTab
      keybindsSubView.value = 'binds'
      if (props.initialProfile) {
        profile.value = props.initialProfile
      }
      if (props.initialDoctorReport) {
        doctorReport.value = props.initialDoctorReport
      }
      void refreshAll()
    }
  },
  { immediate: true },
)

watch(
  () => props.initialProfile,
  (next) => {
    if (next && !loading.value) {
      profile.value = next
      if (props.visible) {
        void fetchManagedKeybinds()
        void fetchManagedScripts()
        void fetchManagedConvars()
      }
    }
  },
)

watch(
  () => props.initialDoctorReport,
  (next) => {
    if (next && !doctorLoading.value) {
      doctorReport.value = next
    }
  },
)
</script>

<template>
  <div v-if="visible" class="modal-backdrop" @click.self="emit('close')">
    <div
      ref="modalContainerRef"
      class="winui-dialog overview-dialog"
      role="dialog"
      aria-modal="true"
      aria-labelledby="config-overview-title"
      tabindex="-1"
    >
      <ConfigOverviewHeader
        :username="username"
        :account-id="accountId"
        :refresh-disabled="activeTab === 'compare' ? compareLoading : (loading || doctorLoading)"
        :refresh-title="activeTab === 'compare' ? '重新对比两个账号的配置' : '重新读取配置并检查'"
        :feedback="keybindFeedback"
        :feedback-type="keybindFeedbackType"
        @refresh="handleRefreshActiveTab"
        @close="emit('close')"
      />

      <!-- Main WinUI 3 NavigationView Split: Left Flat Rail + Right Focused Pane -->
      <div class="overview-workspace">
        <ConfigOverviewNavRail
          :active-tab="activeTab"
          :keybinds-sub-view="keybindsSubView"
          :active-bindings-count="activeBindingsCount"
          :managed-keybinds-count="managedKeybindsState?.entries.length ?? 0"
          :total-scripts-nav-count="totalScriptsNavCount"
          :doctor-report="doctorReport"
          :autoexec-missing-launch="autoexecMissingLaunch"
          :autoexec-exists="autoexecExists"
          :has-malformed-autoexec-block="hasMalformedAutoexecBlock"
          @select-nav="selectNav"
          @focus-launch-options="emit('focus-launch-options')"
          @open-cfg-file="(file) => emit('open-cfg-file', file)"
        />

        <!-- Focused Right Content Pane -->
        <main class="overview-content">
          <ConfigOverviewTabView
            v-if="activeTab === 'overview'"
            :profile="profile"
            :loading="loading"
            :error="loadError"
            :crosshair-summary-text="crosshairSummaryText"
            :managed-state="managedKeybindsState"
            :managed-convars-state="managedConvarsState"
            :saving-convars="savingConvars"
            :convar-save-seq="convarSaveSeq"
            @open-viewmodel="emit('open-viewmodel')"
            @open-crosshair="emit('open-crosshair')"
            @open-keybinds="selectNav('keybinds', 'binds')"
            @focus-launch-options="emit('focus-launch-options')"
            @save-managed-convars="handleSaveManagedConvars"
            @clear-managed-convars="handleClearManagedConvars"
            @open-config-card="handleOpenConfigCard"
            @open-cfg-file="(file) => emit('open-cfg-file', file)"
          />

          <KeybindsAndScriptsTab
            v-else-if="activeTab === 'keybinds'"
            :active-sub-view="keybindsSubView"
            :profile="profile"
            :loading="loading"
            :error="loadError"
            :managed-state="managedKeybindsState"
            :managed-scripts-state="managedScriptsState"
            :saving-keybind="savingKeybind"
            :saving-script="savingScript"
            :keybind-save-seq="keybindSaveSeq"
            :script-save-seq="scriptSaveSeq"
            @update:active-sub-view="(v) => (keybindsSubView = v)"
            @save-keybind="handleSaveKeybind"
            @unbind-keybind="handleUnbindKeybind"
            @remove-managed-keybind="handleRemoveManagedKeybind"
            @clear-managed-keybinds="handleClearManagedKeybinds"
            @save-script="handleSaveScript"
            @delete-script="handleDeleteScript"
            @clear-managed-scripts="handleClearManagedScripts"
            @open-cfg-file="(file) => emit('open-cfg-file', file)"
            @focus-launch-options="emit('focus-launch-options')"
          />

          <ConfigOverviewComparePane
            v-else-if="activeTab === 'compare'"
            v-model="compareTargetId"
            :other-accounts="otherAccounts"
            :compare-left-title="compareLeftTitle"
            :compare-right-title="compareRightTitle"
            :compare-report="compareReport"
            :compare-loading="compareLoading"
            :compare-error="compareError"
          />

          <ConfigDoctorPanel
            v-else-if="activeTab === 'doctor'"
            :account-id="accountId"
            :report="doctorReport"
            :loading="doctorLoading"
            :error="doctorError"
            :fixing-id="fixingDoctorId"
            @refresh="fetchDoctorReport"
            @open-cfg-file="(file) => emit('open-cfg-file', file)"
            @focus-launch-options="emit('focus-launch-options')"
            @open-keybinds="selectNav('keybinds', 'binds')"
            @apply-fix="handleApplyDoctorFix"
          />
        </main>
      </div>
    </div>

    <ConfigCardModal
      :visible="configCardVisible"
      :player-name="username || accountId"
      :account-id="accountId"
      :dpi="configCardDpi"
      :profile="profile"
      :video-resolution-text="videoResolutionText"
      :video-refresh-rate-text="videoRefreshRateText"
      :crosshair-share-code="crosshairShareCode"
      :crosshair-summary-text="crosshairSummaryText"
      :script-count="managedScriptsState?.scripts.length ?? 0"
      @close="configCardVisible = false"
    />

    <ConfirmModal
      :visible="confirmState.visible"
      :title="confirmState.title"
      :message="confirmState.message"
      :detail="confirmState.detail"
      :icon="confirmState.icon"
      :confirm-text="confirmState.confirmText"
      :secondary-text="confirmState.secondaryText"
      :cancel-text="confirmState.cancelText"
      :is-danger="confirmState.isDanger"
      :show-cancel="confirmState.showCancel"
      :prompt="confirmState.prompt"
      :prompt-placeholder="confirmState.promptPlaceholder"
      :prompt-default="confirmState.promptDefault"
      @confirm="onConfirmModalConfirm"
      @secondary="onConfirmModalSecondary"
      @cancel="onConfirmModalCancel"
    />
  </div>
</template>

<style scoped>
.modal-backdrop {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: rgba(0, 0, 0, 0.56);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.winui-dialog.overview-dialog {
  width: clamp(960px, 90vw, 1680px);
  max-width: calc(100vw - 32px);
  height: clamp(600px, 90vh, 1180px);
  max-height: calc(100vh - 32px);
  background-color: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  outline: none;
  animation: dialog-pop 0.16s var(--ease-standard);
}

@keyframes dialog-pop {
  from {
    opacity: 0;
    transform: scale(0.98);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}

/* ---- WinUI 3 Master-Detail Workspace ---- */
.overview-workspace {
  flex: 1;
  min-height: 0;
  display: flex;
  overflow: hidden;
}

/* ---- Right Focused Content Area ---- */
.overview-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow-y: auto;
  padding: 18px 24px 24px;
  display: flex;
  flex-direction: column;
}

@media (max-width: 820px) {
  .overview-content {
    padding: 14px 16px 20px;
  }
}
</style>
