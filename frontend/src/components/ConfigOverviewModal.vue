<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import ConfigOverviewTabView from './ConfigOverviewTab.vue'
import ConfigDoctorPanel from './ConfigDoctorPanel.vue'
import SemanticDiffPanel from './SemanticDiffPanel.vue'
import type { ConfigProfile, DoctorReport, SemanticDiffReport, UserCardInfo } from '../types'
import { compareAccountProfiles, diagnoseAccountConfig, getAccountConfigProfile } from '../utils/wails'
import { useEscapeHandler } from '../utils/modalStack'
import { useFocusTrap } from '../utils/a11y'

export type ConfigOverviewTab = 'overview' | 'compare' | 'doctor'

const props = withDefaults(
  defineProps<{
    visible: boolean
    accountId: string
    username?: string
    /** 可选的外部预加载配置；打开弹窗时仍支持刷新。 */
    initialProfile?: ConfigProfile | null
    /** 可选的外部预加载配置体检报告；打开弹窗时仍支持刷新。 */
    initialDoctorReport?: DoctorReport | null
    /** 供账号卡健康状态徽标或入口直接跳转至指定 Tab。 */
    initialTab?: ConfigOverviewTab
    /** 来自主工作台准星摘要的可选展示文案。 */
    crosshairSummaryText?: string
    /** 已扫描的本地 Steam 账号列表，供「跨账号对比」选择右侧对比目标。 */
    accounts?: UserCardInfo[]
  }>(),
  {
    username: '',
    initialProfile: null,
    initialDoctorReport: null,
    initialTab: 'overview',
    crosshairSummaryText: '',
    accounts: () => [],
  },
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'open-viewmodel'): void
  (e: 'open-crosshair'): void
  (e: 'open-cfg-file', filename: string): void
  (e: 'focus-launch-options'): void
}>()

const modalContainerRef = ref<HTMLElement | null>(null)
const isOpen = computed(() => props.visible)
useEscapeHandler(isOpen, () => emit('close'))
useFocusTrap(isOpen, modalContainerRef)

// 当前激活的检视 Tab（总览 / 跨账号对比 / 配置体检）
const activeTab = ref<ConfigOverviewTab>(props.initialTab)

const loading = ref(false)
const loadError = ref('')
const profile = ref<ConfigProfile | null>(props.initialProfile ?? null)

const doctorLoading = ref(false)
const doctorError = ref('')
const doctorReport = ref<DoctorReport | null>(props.initialDoctorReport ?? null)

// 跨账号语义对比状态（左侧固定为当前账号，右侧可选任意其他本地 Steam 账号）
const compareTargetId = ref('')
const compareLoading = ref(false)
const compareError = ref('')
const compareReport = ref<SemanticDiffReport | null>(null)
let compareSeq = 0

const otherAccounts = computed(() =>
  (props.accounts ?? []).filter(
    (u) => u.account_id && u.account_id !== props.accountId && u.account_id !== 'game_cfg',
  ),
)

const compareTargetAccount = computed(() =>
  otherAccounts.value.find((u) => u.account_id === compareTargetId.value) ?? null,
)

const compareLeftTitle = computed(() =>
  props.username ? `${props.username} (${props.accountId})` : props.accountId,
)

const compareRightTitle = computed(() => {
  const target = compareTargetAccount.value
  if (!target) return compareTargetId.value
  return target.username ? `${target.username} (${target.account_id})` : target.account_id
})

async function fetchCrossAccountDiff() {
  if (!props.accountId || props.accountId === 'game_cfg' || !compareTargetId.value) {
    compareReport.value = null
    compareError.value = ''
    return
  }
  const reqId = ++compareSeq
  compareLoading.value = true
  compareError.value = ''
  try {
    const res = await compareAccountProfiles(props.accountId, compareTargetId.value)
    if (reqId !== compareSeq) return
    compareReport.value = res
  } catch (err) {
    if (reqId !== compareSeq) return
    compareReport.value = null
    compareError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (reqId === compareSeq) {
      compareLoading.value = false
    }
  }
}

function handleRefreshActiveTab() {
  if (activeTab.value === 'compare') {
    void fetchCrossAccountDiff()
    return
  }
  void refreshAll()
}

async function fetchProfile() {
  if (!props.accountId || props.accountId === 'game_cfg') {
    profile.value = null
    return
  }
  loading.value = true
  loadError.value = ''
  try {
    profile.value = await getAccountConfigProfile(props.accountId)
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

async function fetchDoctorReport() {
  if (!props.accountId || props.accountId === 'game_cfg') {
    doctorReport.value = null
    return
  }
  doctorLoading.value = true
  doctorError.value = ''
  try {
    doctorReport.value = await diagnoseAccountConfig(props.accountId)
  } catch (err) {
    doctorError.value = err instanceof Error ? err.message : String(err)
  } finally {
    doctorLoading.value = false
  }
}

async function refreshAll() {
  await Promise.all([fetchProfile(), fetchDoctorReport()])
}

watch(
  () => [props.visible, props.accountId] as const,
  ([vis]) => {
    if (vis) {
      activeTab.value = props.initialTab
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

watch(
  [otherAccounts, () => props.accountId],
  ([list]) => {
    if (list.length === 0) {
      compareTargetId.value = ''
      compareReport.value = null
      return
    }
    if (!list.some((u) => u.account_id === compareTargetId.value)) {
      compareTargetId.value = list[0].account_id
    }
  },
  { immediate: true },
)

watch(
  [() => props.visible, activeTab, () => props.accountId, compareTargetId],
  ([vis, tab, leftId, rightId]) => {
    if (vis && tab === 'compare' && leftId && rightId) {
      void fetchCrossAccountDiff()
    }
  },
)
</script>

<template>
  <div v-if="visible" class="overview-modal-overlay" @click.self="emit('close')">
    <div
      ref="modalContainerRef"
      class="overview-modal-shell"
      role="dialog"
      aria-modal="true"
      aria-labelledby="config-overview-title"
      tabindex="-1"
    >
      <!-- Header -->
      <header class="overview-header">
        <div class="overview-header-left">
          <SvgIcon name="list" size="16" class="text-accent" />
          <h3 id="config-overview-title" class="overview-title">账号配置总览</h3>
          <span v-if="username || accountId" class="account-pill mono-font">
            {{ username || accountId }}
            <span v-if="username && accountId" class="account-pill-id">({{ accountId }})</span>
          </span>
          <span class="readonly-pill" title="严格只读解析，绝不修改任何 CS2 .vcfg 或 CFG 文件">
            <SvgIcon name="shield" size="11" />
            <span>只读解析</span>
          </span>
        </div>
        <div class="overview-header-right">
          <button
            class="btn-winui-subtle"
            :disabled="activeTab === 'compare' ? compareLoading : (loading || doctorLoading)"
            :title="activeTab === 'compare' ? '重新比对两个账号的语义配置差异' : '重新读取四层配置与配置体检'"
            @click="handleRefreshActiveTab"
          >
            <SvgIcon name="refresh" size="13" />
            <span>刷新</span>
          </button>
          <button class="btn-close-icon" title="关闭 (Esc)" data-autofocus @click="emit('close')">
            <SvgIcon name="close" size="14" />
          </button>
        </div>
      </header>

      <!-- Pivot Tabs -->
      <nav class="overview-tabs" role="tablist" aria-label="配置检视视图">
        <button
          role="tab"
          :aria-selected="activeTab === 'overview'"
          class="overview-tab-btn"
          :class="{ active: activeTab === 'overview' }"
          data-testid="tab-btn-overview"
          @click="activeTab = 'overview'"
        >
          <SvgIcon name="list" size="13" />
          <span>总览</span>
        </button>
        <button
          role="tab"
          :aria-selected="activeTab === 'compare'"
          class="overview-tab-btn"
          :class="{ active: activeTab === 'compare' }"
          data-testid="tab-compare"
          @click="activeTab = 'compare'"
        >
          <SvgIcon name="columns" size="13" />
          <span>跨账号对比</span>
        </button>
        <button
          role="tab"
          :aria-selected="activeTab === 'doctor'"
          class="overview-tab-btn"
          :class="{ active: activeTab === 'doctor' }"
          data-testid="tab-btn-doctor"
          @click="activeTab = 'doctor'"
        >
          <SvgIcon name="shield" size="13" />
          <span>配置体检</span>
          <span
            v-if="doctorReport && doctorReport.warning_count > 0"
            class="tab-doctor-badge warning"
          >
            {{ doctorReport.warning_count }}
          </span>
          <span
            v-else-if="doctorReport && doctorReport.suggestion_count > 0"
            class="tab-doctor-badge suggestion"
          >
            {{ doctorReport.suggestion_count }}
          </span>
          <span
            v-else-if="doctorReport && doctorReport.healthy"
            class="tab-doctor-dot healthy"
            title="配置健康"
          ></span>
        </button>
      </nav>

      <!-- Body -->
      <div class="overview-body">
        <ConfigOverviewTabView
          v-if="activeTab === 'overview'"
          :profile="profile"
          :loading="loading"
          :error="loadError"
          :crosshair-summary-text="crosshairSummaryText"
          @open-viewmodel="emit('open-viewmodel')"
          @open-crosshair="emit('open-crosshair')"
        />

        <div v-else-if="activeTab === 'compare'" class="compare-tab-pane" data-testid="compare-tab-pane">
          <div class="compare-picker-bar">
            <div class="compare-side-chip">
              <span class="compare-side-label">当前账号</span>
              <span class="compare-side-value mono-font">{{ compareLeftTitle }}</span>
            </div>
            <span class="compare-vs-badge">VS</span>
            <div class="compare-target-wrap">
              <label class="compare-side-label" for="compare-target-account">对比账号</label>
              <select
                id="compare-target-account"
                v-model="compareTargetId"
                data-testid="compare-target-select"
                class="compare-target-select"
                :disabled="otherAccounts.length === 0"
              >
                <option v-if="otherAccounts.length === 0" value="">暂无其他本地账号</option>
                <option
                  v-for="acct in otherAccounts"
                  :key="acct.account_id"
                  :value="acct.account_id"
                >
                  {{ acct.username ? `${acct.username} (${acct.account_id})` : acct.account_id }}
                </option>
              </select>
            </div>
          </div>

          <div v-if="otherAccounts.length === 0" class="overview-state-box">
            <SvgIcon name="info" size="15" />
            <span>仅检测到当前一个本地 Steam 账号，登录或扫描其他本地账号后即可在此进行跨账号语义对比。</span>
          </div>

          <SemanticDiffPanel
            v-else
            :report="compareReport"
            :loading="compareLoading"
            :error="compareError"
            :left-title="compareLeftTitle"
            :right-title="compareRightTitle"
          />
        </div>

        <ConfigDoctorPanel
          v-else-if="activeTab === 'doctor'"
          :account-id="accountId"
          :report="doctorReport"
          :loading="doctorLoading"
          :error="doctorError"
          @refresh="fetchDoctorReport"
          @open-cfg-file="(file) => emit('open-cfg-file', file)"
          @focus-launch-options="emit('focus-launch-options')"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.overview-modal-overlay {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: rgba(0, 0, 0, 0.56);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.overview-modal-shell {
  width: min(980px, 95vw);
  height: min(636px, 92vh);
  background: var(--bg-surface);
  border: 1px solid var(--stroke-2);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  outline: none;
}

.overview-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  background: var(--bg-surface-alt);
  border-bottom: 1px solid var(--divider);
  flex-shrink: 0;
}

.overview-header-left,
.overview-header-right {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.overview-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text);
}

.account-pill {
  font-size: 12px;
  color: var(--color-text-secondary);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-pill);
  padding: 2px 8px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 260px;
}

.account-pill-id {
  color: var(--color-text-muted);
}

.readonly-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: #b6e8af;
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  border-radius: var(--radius-pill);
  padding: 2px 7px;
  flex-shrink: 0;
}

.btn-winui-subtle {
  height: 28px;
  padding: 0 10px;
  border-radius: var(--radius-control);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text);
  font-size: 12px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-winui-subtle:hover:not(:disabled) {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

.btn-winui-subtle:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.btn-close-icon {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-control);
  background: transparent;
  border: 1px solid transparent;
  color: var(--color-text-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.btn-close-icon:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.overview-tabs {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 6px 16px 0;
  border-bottom: 1px solid var(--divider);
  background: var(--bg-surface);
  flex-shrink: 0;
}

.overview-tab-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px 8px;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: var(--transition-fast);
}

.overview-tab-btn:hover {
  color: var(--color-text);
}

.overview-tab-btn.active {
  color: var(--accent-light);
  border-bottom-color: var(--accent-light);
}

.tab-doctor-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 16px;
  height: 16px;
  padding: 0 5px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 700;
  line-height: 1;
}

.tab-doctor-badge.warning {
  background: rgba(245, 158, 11, 0.2);
  color: #ffd35c;
  border: 1px solid rgba(245, 158, 11, 0.45);
}

.tab-doctor-badge.suggestion {
  background: rgba(56, 189, 248, 0.2);
  color: var(--accent-light);
  border: 1px solid rgba(56, 189, 248, 0.4);
}

.tab-doctor-dot.healthy {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #34d399;
}

.overview-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px 16px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.overview-state-box {
  padding: 36px 20px;
  text-align: center;
  color: var(--color-text-secondary);
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
}

.mono-font {
  font-family: var(--font-mono);
}

.text-accent {
  color: var(--accent-light);
}

.compare-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.compare-picker-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-radius: 6px;
  border: 1px solid var(--border-color);
  background: var(--bg-surface);
}

.compare-side-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 5px;
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.08);
}

.compare-side-label {
  font-size: 11.5px;
  color: var(--color-text-secondary);
}

.compare-side-value {
  font-size: 12px;
  color: var(--color-text);
  font-weight: 500;
}

.compare-vs-badge {
  font-size: 11px;
  font-weight: 700;
  color: var(--accent-light);
  letter-spacing: 0.06em;
}

.compare-target-wrap {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 220px;
}

.compare-target-select {
  height: 28px;
  min-width: 200px;
  max-width: 340px;
  flex: 1;
  padding: 0 8px;
  border-radius: 5px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12px;
  outline: none;
}

.compare-target-select:focus {
  border-color: rgba(96, 205, 255, 0.6);
}
</style>
