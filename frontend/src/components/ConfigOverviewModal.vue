<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import ConfigDoctorPanel from './ConfigDoctorPanel.vue'
import SemanticDiffPanel from './SemanticDiffPanel.vue'
import type { BindingEntry, ConfigProfile, ConvarEntry, DoctorReport, SemanticDiffReport, UserCardInfo } from '../types'
import { compareAccountProfiles, diagnoseAccountConfig, getAccountConfigProfile } from '../utils/wails'
import { findCommand } from '../utils/cfgCommands'
import { useEscapeHandler } from '../utils/modalStack'
import { useFocusTrap } from '../utils/a11y'
import {
  AUDIO_VISUAL_SECTION_FIELDS,
  BINDING_CATEGORIES,
  MOUSE_DPI_PRESETS,
  MOUSE_SECTION_FIELDS,
  NETWORK_TELEMETRY_SECTION_FIELDS,
  RADAR_HUD_SECTION_FIELDS,
  calculateMouseMetrics,
  categorizeBinding,
  describeConfigSource,
  formatBindKeyLabel,
  formatBindingConsoleCommand,
  formatConvarConsoleCommand,
  formatNumericDisplay,
  readSavedMouseDpi,
  saveMouseDpi,
  translateBindAction,
  type BindingCategory,
  type OverviewFieldSpec,
} from '../utils/configOverview'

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
    /** 供账号卡健康状态徽标或后续 Tab 直接跳转（Ticket 04 / 05）。 */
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

// Tab 壳：总览为默认页；预留 compare / doctor 扩展位给 Ticket 04 & 05 接入。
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

// 鼠标 DPI（仅存 localStorage，不写任何 CS2/后端文件）
const mouseDpi = ref<number>(readSavedMouseDpi())
const customDpiInput = ref<string>(String(mouseDpi.value))

// 按键绑定筛选与折叠状态（<unbound> 与 analogbindings 默认折叠）
const bindingCategory = ref<'all' | BindingCategory>('all')
const bindingSearch = ref('')
const showUnbound = ref(false)
const showAnalog = ref(false)
const expandedAliases = ref<Record<string, boolean>>({})

// 全量 ConVars 检索表（默认折叠）
const showAllConvars = ref(false)
const convarSearch = ref('')
const convarSourceFilter = ref<'all' | 'cfg_override' | 'non_default'>('all')

// 复制反馈
const copiedId = ref('')
let copiedTimer: number | undefined

function selectDpiPreset(preset: number) {
  mouseDpi.value = preset
  customDpiInput.value = String(preset)
  saveMouseDpi(preset)
}

function onCustomDpiInput(e: Event) {
  const raw = (e.target as HTMLInputElement).value
  customDpiInput.value = raw
  const parsed = Number(raw)
  if (Number.isFinite(parsed) && parsed >= 50 && parsed <= 50000) {
    mouseDpi.value = Math.round(parsed)
    saveMouseDpi(mouseDpi.value)
  }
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

onUnmounted(() => {
  if (copiedTimer) window.clearTimeout(copiedTimer)
})

async function copyCommand(id: string, cmd: string) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(cmd)
    }
    copiedId.value = id
    if (copiedTimer) window.clearTimeout(copiedTimer)
    copiedTimer = window.setTimeout(() => {
      if (copiedId.value === id) copiedId.value = ''
    }, 1800)
  } catch {
    // 剪贴板受限时静默忽略，不打断只读预览
  }
}

function getConvar(key: string): ConvarEntry {
  const found = profile.value?.convars?.[key]
  if (found) return found
  return {
    name: key,
    value: '',
    version: -1,
    source: 'default',
    overridden_by_cfg: false,
  }
}

interface ResolvedOverviewRow {
  spec: OverviewFieldSpec
  entry: ConvarEntry
  displayValue: string
  badge: ReturnType<typeof describeConfigSource>
  command: string
}

function buildSectionRows(specs: OverviewFieldSpec[]): ResolvedOverviewRow[] {
  return specs.map((spec) => {
    const entry = getConvar(spec.key)
    const displayValue = entry.value !== ''
      ? (spec.format ? spec.format(entry.value) : entry.value)
      : (spec.format ? spec.format('') : '—')
    return {
      spec,
      entry,
      displayValue,
      badge: describeConfigSource(entry.source, entry.source_file),
      command: formatConvarConsoleCommand(spec.key, entry.value),
    }
  })
}

const mouseMetrics = computed(() => calculateMouseMetrics(profile.value, mouseDpi.value))
const mouseRows = computed(() => buildSectionRows(MOUSE_SECTION_FIELDS))
const radarHudRows = computed(() => buildSectionRows(RADAR_HUD_SECTION_FIELDS))
const networkRows = computed(() => buildSectionRows(NETWORK_TELEMETRY_SECTION_FIELDS))
const audioVisualRows = computed(() => buildSectionRows(AUDIO_VISUAL_SECTION_FIELDS))

// 持枪视角与准星摘要
const viewmodelSummaryInfo = computed(() => {
  const fov = formatNumericDisplay(getConvar('viewmodel_fov').value || '60', 1)
  const ox = formatNumericDisplay(getConvar('viewmodel_offset_x').value || '1', 2)
  const oy = formatNumericDisplay(getConvar('viewmodel_offset_y').value || '1', 2)
  const oz = formatNumericDisplay(getConvar('viewmodel_offset_z').value || '-1.5', 2)
  const leftRaw = (getConvar('cl_prefer_lefthanded').value || 'false').toLowerCase()
  const hand = leftRaw === 'true' || leftRaw === '1' ? '左手' : '右手'
  const sources = [
    getConvar('viewmodel_fov'),
    getConvar('viewmodel_offset_x'),
    getConvar('viewmodel_offset_y'),
    getConvar('viewmodel_offset_z'),
    getConvar('cl_prefer_lefthanded'),
  ]
  const highest =
    sources.find((e) => e.source === 'autoexec' || e.source === 'launch_exec' || e.source === 'launch_cvar') ??
    sources.find((e) => e.source === 'user_convars') ??
    sources.find((e) => e.source === 'machine_convars') ??
    sources[0]
  return {
    text: `FOV ${fov} · X ${ox} Y ${oy} Z ${oz} · ${hand}`,
    badge: describeConfigSource(highest.source, highest.source_file),
    overriddenByCfg: sources.some((e) => e.overridden_by_cfg),
  }
})

const crosshairSummaryInfo = computed(() => {
  const convars = profile.value?.convars ?? {}
  const chEntries = Object.values(convars).filter((e) => e.name.startsWith('cl_crosshair'))
  const highest =
    chEntries.find((e) => e.source === 'autoexec' || e.source === 'launch_exec' || e.source === 'launch_cvar') ??
    chEntries.find((e) => e.source === 'user_convars') ??
    chEntries.find((e) => e.source === 'machine_convars')
  const badge = describeConfigSource(highest?.source ?? 'default', highest?.source_file)

  let detail = props.crosshairSummaryText
  if (!detail) {
    const style = convars.cl_crosshairstyle?.value
    const size = convars.cl_crosshair_length?.value ?? convars.cl_crosshairsize?.value
    const thick = convars.cl_crosshair_thickness?.value ?? convars.cl_crosshairthickness?.value
    const gap = convars.cl_crosshair_gap?.value ?? convars.cl_crosshairgap?.value
    const parts: string[] = []
    if (style !== undefined) parts.push(`样式 ${style}`)
    if (size !== undefined) parts.push(`长 ${formatNumericDisplay(size, 1)}`)
    if (thick !== undefined) parts.push(`粗 ${formatNumericDisplay(thick, 1)}`)
    if (gap !== undefined) parts.push(`距 ${formatNumericDisplay(gap, 1)}`)
    detail = parts.length > 0 ? parts.join(' · ') : '使用 CS2 默认或游戏内准星'
  }
  return {
    text: detail,
    badge,
    overriddenByCfg: chEntries.some((e) => e.overridden_by_cfg),
  }
})

// 按键绑定解析
interface ResolvedBindingRow {
  entry: BindingEntry
  keyDisplay: ReturnType<typeof formatBindKeyLabel>
  translation: ReturnType<typeof translateBindAction>
  category: BindingCategory
  badge: ReturnType<typeof describeConfigSource>
  command: string
}

const allBindingRows = computed<ResolvedBindingRow[]>(() => {
  const aliases = profile.value?.aliases ?? {}
  return Object.values(profile.value?.bindings ?? {})
    .map((entry) => ({
      entry,
      keyDisplay: formatBindKeyLabel(entry.raw_key || entry.key),
      translation: translateBindAction(entry.action, aliases),
      category: categorizeBinding(entry, aliases),
      badge: describeConfigSource(entry.source, entry.source_file),
      command: formatBindingConsoleCommand(entry.raw_key || entry.key, entry.action, entry.is_unbound),
    }))
    .sort((a, b) => a.keyDisplay.label.localeCompare(b.keyDisplay.label, 'zh-CN'))
})

const activeBindings = computed(() => allBindingRows.value.filter((r) => !r.entry.is_unbound))
const unboundBindings = computed(() => allBindingRows.value.filter((r) => r.entry.is_unbound))
const analogBindingRows = computed(() =>
  Object.values(profile.value?.analog_bindings ?? {}).sort((a, b) => a.raw_key.localeCompare(b.raw_key)),
)

const filteredActiveBindings = computed(() => {
  const q = bindingSearch.value.trim().toLowerCase()
  return activeBindings.value.filter((row) => {
    if (bindingCategory.value !== 'all' && row.category !== bindingCategory.value) return false
    if (!q) return true
    return (
      row.entry.raw_key.toLowerCase().includes(q) ||
      row.keyDisplay.label.toLowerCase().includes(q) ||
      row.entry.action.toLowerCase().includes(q) ||
      row.translation.label.toLowerCase().includes(q) ||
      (row.translation.aliasBody?.toLowerCase().includes(q) ?? false)
    )
  })
})

function toggleAliasExpand(key: string) {
  expandedAliases.value = {
    ...expandedAliases.value,
    [key]: !expandedAliases.value[key],
  }
}

// 全量 ConVars 检索表
interface FullConvarRow {
  entry: ConvarEntry
  desc: string
  badge: ReturnType<typeof describeConfigSource>
  command: string
}

const allConvarRows = computed<FullConvarRow[]>(() => {
  const entries = Object.values(profile.value?.convars ?? {})
  return entries
    .map((entry) => {
      const dict = findCommand(entry.name)
      return {
        entry,
        desc: dict?.desc || '',
        badge: describeConfigSource(entry.source, entry.source_file),
        command: formatConvarConsoleCommand(entry.name, entry.value),
      }
    })
    .sort((a, b) => a.entry.name.localeCompare(b.entry.name))
})

const filteredAllConvars = computed(() => {
  const q = convarSearch.value.trim().toLowerCase()
  return allConvarRows.value.filter((row) => {
    if (convarSourceFilter.value === 'cfg_override' && !row.entry.overridden_by_cfg) return false
    if (convarSourceFilter.value === 'non_default' && row.entry.source === 'default') return false
    if (!q) return true
    return (
      row.entry.name.toLowerCase().includes(q) ||
      row.entry.value.toLowerCase().includes(q) ||
      row.badge.label.toLowerCase().includes(q) ||
      row.desc.toLowerCase().includes(q)
    )
  })
})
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

      <!-- Pivot Tabs (extensible shell for Tickets 04 & 05) -->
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
        <slot name="extra-tabs" :active-tab="activeTab" :set-tab="(t: ConfigOverviewTab) => (activeTab = t)" />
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
        <div v-if="activeTab === 'overview' && loading && !profile" class="overview-state-box">
          <span class="state-text">正在聚合读取四层配置（默认 &lt; 本机 &lt; 账号 &lt; autoexec / 启动项）…</span>
        </div>

        <div v-else-if="activeTab === 'overview' && loadError" class="overview-state-box error">
          <SvgIcon name="alert-triangle" size="16" />
          <span>读取配置总览失败：{{ loadError }}</span>
        </div>

        <template v-else-if="activeTab === 'overview' && profile">
          <!-- Missing +exec autoexec.cfg warning -->
          <div v-if="profile.autoexec_missing_launch" class="alert-banner warning autoexec-missing-banner">
            <SvgIcon name="alert-triangle" size="15" />
            <div class="alert-body">
              <strong>检测到 autoexec.cfg，但当前账号启动项缺少 <code>+exec autoexec.cfg</code></strong>
              <p>下方已为你预览 <code>autoexec.cfg</code> 中的覆盖值；若希望进游戏自动生效，请在启动项中添加 <code>+exec autoexec.cfg</code>。</p>
            </div>
          </div>

          <!-- Exec expansion issues (cycles / outside dir / max depth / missing) -->
          <div v-if="profile.exec_issues.length > 0" class="alert-banner info">
            <SvgIcon name="info" size="15" />
            <div class="alert-body">
              <strong>exec 展开提示（{{ profile.exec_issues.length }} 项）</strong>
              <p>{{ profile.exec_issues.map((i) => `${i.target} (${i.kind})`).join(' · ') }}</p>
            </div>
          </div>

          <!-- Section 1: Mouse & Sensitivity -->
          <section class="overview-section" data-testid="section-mouse">
            <div class="section-header">
              <div class="section-title-group">
                <SvgIcon name="sliders" size="14" class="text-accent" />
                <h4>1. 鼠标与灵敏度</h4>
              </div>
              <div class="dpi-control-bar">
                <span class="dpi-label">鼠标 DPI（仅存本地浏览器）</span>
                <div class="dpi-presets">
                  <button
                    v-for="preset in MOUSE_DPI_PRESETS"
                    :key="preset"
                    class="dpi-chip mono-font"
                    :class="{ active: mouseDpi === preset }"
                    :data-testid="`dpi-preset-${preset}`"
                    @click="selectDpiPreset(preset)"
                  >
                    {{ preset }}
                  </button>
                </div>
                <input
                  type="number"
                  min="50"
                  max="50000"
                  step="50"
                  class="dpi-custom-input mono-font"
                  :value="customDpiInput"
                  aria-label="自定义鼠标 DPI"
                  data-testid="dpi-custom-input"
                  @input="onCustomDpiInput"
                />
              </div>
            </div>

            <div class="mouse-kpi-row">
              <div class="kpi-card">
                <span class="kpi-label">等效灵敏度 (eDPI)</span>
                <span class="kpi-value mono-font" data-testid="edpi-value">
                  {{ formatNumericDisplay(mouseMetrics.edpi, 1) }}
                </span>
                <span class="kpi-sub mono-font">{{ mouseMetrics.dpi }} DPI × {{ formatNumericDisplay(mouseMetrics.sensitivity, 4) }}</span>
              </div>
              <div class="kpi-card">
                <span class="kpi-label">360° 移动距离</span>
                <span class="kpi-value mono-font" data-testid="cm360-value">
                  {{ formatNumericDisplay(mouseMetrics.cmPer360, 2) }} cm
                </span>
                <span class="kpi-sub mono-font">按 m_yaw = {{ formatNumericDisplay(mouseMetrics.mYaw, 5) }} 计算</span>
              </div>
            </div>

            <div v-if="mouseMetrics.isCustomMYaw" class="myaw-alert">
              <SvgIcon name="alert-triangle" size="14" />
              <span>
                检测到非默认 <code>m_yaw = {{ formatNumericDisplay(mouseMetrics.mYaw, 5) }}</code>（默认 <code>0.022</code>）。4:3 拉伸修改 <code>m_yaw</code> 会改变水平实际转向速度与 cm/360° 比例，请留意手感差异。
              </span>
            </div>

            <div class="convar-grid">
              <div
                v-for="row in mouseRows"
                :key="row.spec.key"
                class="convar-card"
                :class="{ overridden: row.entry.overridden_by_cfg }"
              >
                <div class="convar-card-top">
                  <div class="convar-label-col">
                    <span class="convar-label">{{ row.spec.label }}</span>
                    <span class="convar-key mono-font">{{ row.entry.raw_key || row.spec.key }}</span>
                  </div>
                  <div class="convar-actions">
                    <span class="source-badge" :class="`tone-${row.badge.tone}`" :title="row.badge.tooltip">
                      {{ row.badge.shortLabel }}
                    </span>
                    <button
                      class="btn-copy-cmd"
                      :data-testid="`copy-convar-${row.spec.key}`"
                      :title="`复制指令：${row.command}`"
                      @click="copyCommand(`cv:${row.spec.key}`, row.command)"
                    >
                      <SvgIcon :name="copiedId === `cv:${row.spec.key}` ? 'check' : 'copy'" size="11" />
                    </button>
                  </div>
                </div>
                <div class="convar-value-row">
                  <span class="convar-value mono-font">{{ row.displayValue }}</span>
                  <span v-if="row.entry.overridden_by_cfg && row.entry.vcfg_value" class="override-pill mono-font">
                    覆盖 .vcfg: {{ formatNumericDisplay(row.entry.vcfg_value, 4) }}
                  </span>
                </div>
              </div>
            </div>
          </section>

          <!-- Section 2: Radar & HUD -->
          <section class="overview-section" data-testid="section-radar-hud">
            <div class="section-header">
              <div class="section-title-group">
                <SvgIcon name="radio" size="14" class="text-accent" />
                <h4>2. 雷达与 HUD</h4>
              </div>
            </div>
            <div class="convar-grid three-col">
              <div
                v-for="row in radarHudRows"
                :key="row.spec.key"
                class="convar-card"
                :class="{ overridden: row.entry.overridden_by_cfg }"
              >
                <div class="convar-card-top">
                  <div class="convar-label-col">
                    <span class="convar-label">{{ row.spec.label }}</span>
                    <span class="convar-key mono-font">{{ row.entry.raw_key || row.spec.key }}</span>
                  </div>
                  <div class="convar-actions">
                    <span class="source-badge" :class="`tone-${row.badge.tone}`" :title="row.badge.tooltip">
                      {{ row.badge.shortLabel }}
                    </span>
                    <button
                      class="btn-copy-cmd"
                      :title="`复制指令：${row.command}`"
                      @click="copyCommand(`cv:${row.spec.key}`, row.command)"
                    >
                      <SvgIcon :name="copiedId === `cv:${row.spec.key}` ? 'check' : 'copy'" size="11" />
                    </button>
                  </div>
                </div>
                <div class="convar-value-row">
                  <span class="convar-value mono-font">{{ row.displayValue }}</span>
                  <span v-if="row.entry.overridden_by_cfg && row.entry.vcfg_value" class="override-pill mono-font">
                    覆盖 .vcfg: {{ row.entry.vcfg_value }}
                  </span>
                </div>
              </div>
            </div>
          </section>

          <!-- Section 3: 2024-2026 Network & Telemetry -->
          <section class="overview-section" data-testid="section-network">
            <div class="section-header">
              <div class="section-title-group">
                <SvgIcon name="wifi" size="14" class="text-accent" />
                <h4>3. 网络与遥测（2024–2026）</h4>
              </div>
            </div>
            <div class="convar-grid three-col">
              <div
                v-for="row in networkRows"
                :key="row.spec.key"
                class="convar-card"
                :class="{ overridden: row.entry.overridden_by_cfg }"
              >
                <div class="convar-card-top">
                  <div class="convar-label-col">
                    <span class="convar-label">{{ row.spec.label }}</span>
                    <span class="convar-key mono-font">{{ row.entry.raw_key || row.spec.key }}</span>
                  </div>
                  <div class="convar-actions">
                    <span class="source-badge" :class="`tone-${row.badge.tone}`" :title="row.badge.tooltip">
                      {{ row.badge.shortLabel }}
                    </span>
                    <button
                      class="btn-copy-cmd"
                      :title="`复制指令：${row.command}`"
                      @click="copyCommand(`cv:${row.spec.key}`, row.command)"
                    >
                      <SvgIcon :name="copiedId === `cv:${row.spec.key}` ? 'check' : 'copy'" size="11" />
                    </button>
                  </div>
                </div>
                <div class="convar-value-row">
                  <span class="convar-value mono-font">{{ row.displayValue }}</span>
                  <span v-if="row.entry.overridden_by_cfg && row.entry.vcfg_value" class="override-pill mono-font">
                    覆盖 .vcfg: {{ row.entry.vcfg_value }}
                  </span>
                </div>
              </div>
            </div>
          </section>

          <!-- Section 4: Audio & Visuals -->
          <section class="overview-section" data-testid="section-audio-visual">
            <div class="section-header">
              <div class="section-title-group">
                <SvgIcon name="monitor" size="14" class="text-accent" />
                <h4>4. 音频与视觉</h4>
              </div>
            </div>
            <div class="convar-grid three-col">
              <div
                v-for="row in audioVisualRows"
                :key="row.spec.key"
                class="convar-card"
                :class="{ overridden: row.entry.overridden_by_cfg }"
              >
                <div class="convar-card-top">
                  <div class="convar-label-col">
                    <span class="convar-label">{{ row.spec.label }}</span>
                    <span class="convar-key mono-font">{{ row.entry.raw_key || row.spec.key }}</span>
                  </div>
                  <div class="convar-actions">
                    <span class="source-badge" :class="`tone-${row.badge.tone}`" :title="row.badge.tooltip">
                      {{ row.badge.shortLabel }}
                    </span>
                    <button
                      class="btn-copy-cmd"
                      :title="`复制指令：${row.command}`"
                      @click="copyCommand(`cv:${row.spec.key}`, row.command)"
                    >
                      <SvgIcon :name="copiedId === `cv:${row.spec.key}` ? 'check' : 'copy'" size="11" />
                    </button>
                  </div>
                </div>
                <div class="convar-value-row">
                  <span class="convar-value mono-font" :title="row.displayValue">{{ row.displayValue }}</span>
                  <span v-if="row.entry.overridden_by_cfg && row.entry.vcfg_value" class="override-pill mono-font">
                    覆盖 .vcfg: {{ row.entry.vcfg_value }}
                  </span>
                </div>
              </div>
            </div>
          </section>

          <!-- Section 5: Viewmodel & Crosshair Summary with Quick-Jump -->
          <section class="overview-section" data-testid="section-vm-ch">
            <div class="section-header">
              <div class="section-title-group">
                <SvgIcon name="eye" size="14" class="text-accent" />
                <h4>5. 持枪视角与准星摘要</h4>
              </div>
            </div>
            <div class="summary-jump-grid">
              <div class="summary-jump-card">
                <div class="jump-card-meta">
                  <div class="jump-card-title-row">
                    <span class="jump-card-title">持枪视角 (Viewmodel)</span>
                    <span class="source-badge" :class="`tone-${viewmodelSummaryInfo.badge.tone}`">
                      {{ viewmodelSummaryInfo.badge.shortLabel }}
                    </span>
                  </div>
                  <span class="jump-card-value mono-font">{{ viewmodelSummaryInfo.text }}</span>
                </div>
                <button
                  class="btn-winui-subtle"
                  data-testid="jump-viewmodel"
                  @click="emit('open-viewmodel')"
                >
                  <SvgIcon name="eye" size="12" />
                  <span>打开持枪视角工坊</span>
                </button>
              </div>

              <div class="summary-jump-card">
                <div class="jump-card-meta">
                  <div class="jump-card-title-row">
                    <span class="jump-card-title">准星 (Crosshair)</span>
                    <span class="source-badge" :class="`tone-${crosshairSummaryInfo.badge.tone}`">
                      {{ crosshairSummaryInfo.badge.shortLabel }}
                    </span>
                  </div>
                  <span class="jump-card-value">{{ crosshairSummaryInfo.text }}</span>
                </div>
                <button
                  class="btn-winui-subtle"
                  data-testid="jump-crosshair"
                  @click="emit('open-crosshair')"
                >
                  <SvgIcon name="sliders" size="12" />
                  <span>打开准星编辑器</span>
                </button>
              </div>
            </div>
          </section>

          <!-- Section 6: Key Bindings -->
          <section class="overview-section" data-testid="section-bindings">
            <div class="section-header">
              <div class="section-title-group">
                <SvgIcon name="key" size="14" class="text-accent" />
                <h4>6. 按键绑定（已生效 {{ activeBindings.length }} 项）</h4>
              </div>
              <div class="binding-search-wrap">
                <SvgIcon name="search" size="12" class="search-icon" />
                <input
                  v-model="bindingSearch"
                  type="text"
                  class="overview-search-input"
                  placeholder="搜索键名、scancode、动作或 alias…"
                  data-testid="binding-search"
                />
              </div>
            </div>

            <div class="category-chip-row">
              <button
                v-for="cat in BINDING_CATEGORIES"
                :key="cat.id"
                class="category-chip"
                :class="{ active: bindingCategory === cat.id }"
                @click="bindingCategory = cat.id"
              >
                {{ cat.label }}
              </button>
            </div>

            <div v-if="filteredActiveBindings.length === 0" class="empty-inline">
              未找到匹配的按键绑定
            </div>

            <div v-else class="bindings-list">
              <div
                v-for="row in filteredActiveBindings"
                :key="row.entry.key"
                class="binding-row"
                :class="{ overridden: row.entry.overridden_by_cfg }"
              >
                <div class="binding-key-col">
                  <span
                    class="key-cap"
                    :class="{ scancode: row.keyDisplay.isScancode }"
                    :title="`原始键名: ${row.keyDisplay.rawKey}`"
                  >
                    {{ row.keyDisplay.label }}
                  </span>
                  <span v-if="row.keyDisplay.changed || row.keyDisplay.isScancode" class="key-raw mono-font">
                    {{ row.keyDisplay.rawKey }}
                  </span>
                </div>

                <div class="binding-action-col">
                  <div class="binding-translation-line">
                    <span class="binding-zh">{{ row.translation.label }}</span>
                    <button
                      v-if="row.translation.tier === 'alias'"
                      class="btn-alias-expand"
                      @click="toggleAliasExpand(row.entry.key)"
                    >
                      {{ expandedAliases[row.entry.key] ? '收起 alias' : '展开 alias' }}
                    </button>
                  </div>
                  <div class="binding-raw-line">
                    <code class="binding-raw-cmd mono-font">{{ row.entry.action }}</code>
                    <span v-if="row.entry.overridden_by_cfg && row.entry.vcfg_action" class="override-pill mono-font">
                      覆盖 .vcfg: {{ row.entry.vcfg_action }}
                    </span>
                  </div>
                  <div
                    v-if="row.translation.tier === 'alias' && expandedAliases[row.entry.key]"
                    class="alias-body-box mono-font"
                  >
                    alias {{ row.translation.aliasName }} "{{ row.translation.aliasBody }}"
                  </div>
                </div>

                <div class="binding-meta-col">
                  <span class="source-badge" :class="`tone-${row.badge.tone}`" :title="row.badge.tooltip">
                    {{ row.badge.shortLabel }}
                  </span>
                  <button
                    class="btn-copy-cmd"
                    :title="`复制指令：${row.command}`"
                    @click="copyCommand(`bind:${row.entry.key}`, row.command)"
                  >
                    <SvgIcon :name="copiedId === `bind:${row.entry.key}` ? 'check' : 'copy'" size="11" />
                  </button>
                </div>
              </div>
            </div>

            <!-- Default-collapsed toggles for <unbound> and analogbindings -->
            <div class="folded-toggles-row">
              <button
                v-if="unboundBindings.length > 0"
                class="btn-fold-toggle"
                data-testid="toggle-unbound"
                @click="showUnbound = !showUnbound"
              >
                <SvgIcon :name="showUnbound ? 'chevron-up' : 'chevron-down'" size="12" />
                <span>{{ showUnbound ? '收起' : '显示' }}已解绑按键 &lt;unbound&gt; ({{ unboundBindings.length }})</span>
              </button>
              <button
                v-if="analogBindingRows.length > 0"
                class="btn-fold-toggle"
                data-testid="toggle-analog"
                @click="showAnalog = !showAnalog"
              >
                <SvgIcon :name="showAnalog ? 'chevron-up' : 'chevron-down'" size="12" />
                <span>{{ showAnalog ? '收起' : '显示' }}手柄摇杆绑定 analogbindings ({{ analogBindingRows.length }})</span>
              </button>
            </div>

            <div v-if="showUnbound && unboundBindings.length > 0" class="folded-sublist" data-testid="unbound-list">
              <div v-for="row in unboundBindings" :key="row.entry.key" class="folded-item mono-font">
                <span class="key-cap">{{ row.keyDisplay.label }}</span>
                <span class="folded-raw">{{ row.entry.raw_key }}</span>
                <span class="folded-action">&lt;unbound&gt;</span>
                <button
                  class="btn-copy-cmd"
                  :title="`复制指令：${row.command}`"
                  @click="copyCommand(`unbind:${row.entry.key}`, row.command)"
                >
                  <SvgIcon :name="copiedId === `unbind:${row.entry.key}` ? 'check' : 'copy'" size="11" />
                </button>
              </div>
            </div>

            <div v-if="showAnalog && analogBindingRows.length > 0" class="folded-sublist" data-testid="analog-list">
              <div v-for="item in analogBindingRows" :key="item.key" class="folded-item mono-font">
                <span class="key-cap">{{ item.raw_key }}</span>
                <span class="folded-action">{{ item.action }}</span>
              </div>
            </div>
          </section>

          <!-- Collapsible Full ConVars Search Table -->
          <section class="overview-section" data-testid="section-all-convars">
            <div class="section-header">
              <button
                class="btn-fold-toggle primary"
                data-testid="toggle-all-convars"
                @click="showAllConvars = !showAllConvars"
              >
                <SvgIcon :name="showAllConvars ? 'chevron-up' : 'chevron-down'" size="13" />
                <span>{{ showAllConvars ? '收起' : '展开' }}全部 ConVars 检索表 ({{ allConvarRows.length }})</span>
              </button>
            </div>

            <div v-if="showAllConvars" class="all-convars-panel" data-testid="all-convars-table">
              <div class="all-convars-toolbar">
                <div class="binding-search-wrap wide">
                  <SvgIcon name="search" size="12" class="search-icon" />
                  <input
                    v-model="convarSearch"
                    type="text"
                    class="overview-search-input"
                    placeholder="按变量名、数值、来源或中文说明搜索…"
                    data-testid="all-convars-search"
                  />
                </div>
                <div class="source-filter-group">
                  <button
                    class="category-chip"
                    :class="{ active: convarSourceFilter === 'all' }"
                    @click="convarSourceFilter = 'all'"
                  >
                    全部 ({{ allConvarRows.length }})
                  </button>
                  <button
                    class="category-chip"
                    :class="{ active: convarSourceFilter === 'non_default' }"
                    @click="convarSourceFilter = 'non_default'"
                  >
                    非默认
                  </button>
                  <button
                    class="category-chip"
                    :class="{ active: convarSourceFilter === 'cfg_override' }"
                    @click="convarSourceFilter = 'cfg_override'"
                  >
                    CFG 覆盖
                  </button>
                </div>
              </div>

              <div class="convars-table-scroll">
                <table class="convars-table">
                  <thead>
                    <tr>
                      <th>ConVar</th>
                      <th>生效值</th>
                      <th>来源</th>
                      <th>说明</th>
                      <th class="col-copy">复制</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr
                      v-for="row in filteredAllConvars.slice(0, 300)"
                      :key="row.entry.name"
                      :class="{ overridden: row.entry.overridden_by_cfg }"
                    >
                      <td class="mono-font cell-name" :title="row.entry.raw_key || row.entry.name">
                        {{ row.entry.name }}
                      </td>
                      <td class="mono-font cell-val">
                        <span>{{ row.entry.value }}</span>
                        <span v-if="row.entry.overridden_by_cfg && row.entry.vcfg_value" class="override-inline">
                          (.vcfg: {{ row.entry.vcfg_value }})
                        </span>
                      </td>
                      <td>
                        <span class="source-badge" :class="`tone-${row.badge.tone}`">
                          {{ row.badge.shortLabel }}
                        </span>
                      </td>
                      <td class="cell-desc">{{ row.desc || '—' }}</td>
                      <td class="col-copy">
                        <button
                          class="btn-copy-cmd"
                          :title="`复制指令：${row.command}`"
                          @click="copyCommand(`all:${row.entry.name}`, row.command)"
                        >
                          <SvgIcon :name="copiedId === `all:${row.entry.name}` ? 'check' : 'copy'" size="11" />
                        </button>
                      </td>
                    </tr>
                  </tbody>
                </table>
                <div v-if="filteredAllConvars.length > 300" class="table-truncate-hint">
                  已显示前 300 项（共 {{ filteredAllConvars.length }} 项），请输入关键词进一步筛选。
                </div>
              </div>
            </div>
          </section>
        </template>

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

        <slot
          v-else-if="activeTab === 'doctor'"
          name="tab-doctor"
          :profile="profile"
          :account-id="accountId"
          :report="doctorReport"
          :loading="doctorLoading"
        >
          <ConfigDoctorPanel
            :account-id="accountId"
            :report="doctorReport"
            :loading="doctorLoading"
            :error="doctorError"
            @refresh="fetchDoctorReport"
            @open-cfg-file="(file) => emit('open-cfg-file', file)"
            @focus-launch-options="emit('focus-launch-options')"
          />
        </slot>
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

.overview-state-box.error {
  color: var(--level-error);
}

.alert-banner {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-control);
  font-size: 12px;
}

.alert-banner.warning {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.alert-banner.info {
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
}

.alert-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.alert-body p {
  color: var(--color-text-secondary);
  margin: 0;
}

.alert-body code,
.myaw-alert code {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 0 4px;
  border-radius: 3px;
  background: rgba(0, 0, 0, 0.25);
}

.overview-section {
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-card);
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.section-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.section-title-group {
  display: flex;
  align-items: center;
  gap: 7px;
}

.section-title-group h4 {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.dpi-control-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.dpi-label {
  font-size: 11px;
  color: var(--color-text-muted);
}

.dpi-presets {
  display: inline-flex;
  gap: 4px;
}

.dpi-chip {
  height: 24px;
  padding: 0 8px;
  border-radius: var(--radius-control);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
}

.dpi-chip.active {
  background: var(--accent-subtle);
  border-color: var(--accent);
  color: var(--accent-light);
}

.dpi-custom-input {
  width: 74px;
  height: 24px;
  padding: 0 6px;
  border-radius: var(--radius-control);
  background: rgba(0, 0, 0, 0.28);
  border: 1px solid var(--stroke-2);
  color: var(--color-text);
  font-size: 12px;
}

.mouse-kpi-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.kpi-card {
  padding: 10px 12px;
  border-radius: var(--radius-control);
  background: rgba(0, 0, 0, 0.22);
  border: 1px solid var(--stroke-1);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.kpi-label {
  font-size: 11px;
  color: var(--color-text-muted);
}

.kpi-value {
  font-size: 18px;
  font-weight: 700;
  color: var(--accent-light);
  line-height: 1.3;
}

.kpi-sub {
  font-size: 11px;
  color: var(--color-text-secondary);
}

.myaw-alert {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
  font-size: 12px;
}

.convar-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.convar-grid.three-col {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.convar-card {
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: rgba(0, 0, 0, 0.18);
  border: 1px solid var(--stroke-1);
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}

.convar-card.overridden {
  border-color: rgba(108, 203, 95, 0.4);
  background: rgba(108, 203, 95, 0.06);
}

.convar-card-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 6px;
}

.convar-label-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.convar-label {
  font-size: 12px;
  color: var(--color-text);
  font-weight: 500;
}

.convar-key {
  font-size: 10.5px;
  color: var(--color-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.convar-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.convar-value-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  flex-wrap: wrap;
}

.convar-value {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}

.source-badge {
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 6px;
  border-radius: var(--radius-pill);
  font-size: 10.5px;
  white-space: nowrap;
}

.source-badge.tone-autoexec {
  color: #b6e8af;
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
}

.source-badge.tone-launch {
  color: #60cdff;
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
}

.source-badge.tone-user {
  color: #d4d4ff;
  background: rgba(139, 92, 246, 0.14);
  border: 1px solid rgba(139, 92, 246, 0.3);
}

.source-badge.tone-machine {
  color: #fcd34d;
  background: rgba(251, 191, 36, 0.12);
  border: 1px solid rgba(251, 191, 36, 0.28);
}

.source-badge.tone-default {
  color: var(--color-text-muted);
  background: rgba(255, 255, 255, 0.05);
  border: 1px solid var(--stroke-1);
}

.override-pill {
  font-size: 10.5px;
  color: #b6e8af;
  background: rgba(108, 203, 95, 0.14);
  border-radius: 3px;
  padding: 1px 5px;
}

.btn-copy-cmd {
  width: 22px;
  height: 22px;
  border-radius: var(--radius-control);
  background: transparent;
  border: 1px solid transparent;
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.btn-copy-cmd:hover {
  background: var(--surface-4);
  border-color: var(--stroke-2);
  color: var(--color-text);
}

.summary-jump-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.summary-jump-card {
  padding: 10px 12px;
  border-radius: var(--radius-control);
  background: rgba(0, 0, 0, 0.18);
  border: 1px solid var(--stroke-1);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.jump-card-meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.jump-card-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.jump-card-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text);
}

.jump-card-value {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.binding-search-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  width: 240px;
}

.binding-search-wrap.wide {
  flex: 1;
  min-width: 220px;
}

.search-icon {
  position: absolute;
  left: 8px;
  color: var(--color-text-muted);
  pointer-events: none;
}

.overview-search-input {
  width: 100%;
  height: 28px;
  padding: 0 10px 0 26px;
  border-radius: var(--radius-control);
  background: rgba(0, 0, 0, 0.25);
  border: 1px solid var(--stroke-2);
  color: var(--color-text);
  font-size: 12px;
}

.overview-search-input:focus {
  outline: none;
  border-color: var(--accent);
}

.category-chip-row,
.source-filter-group {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.category-chip {
  height: 24px;
  padding: 0 9px;
  border-radius: var(--radius-pill);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  font-size: 11.5px;
  cursor: pointer;
}

.category-chip.active {
  background: var(--accent-subtle);
  border-color: var(--accent);
  color: var(--accent-light);
}

.empty-inline {
  padding: 16px;
  text-align: center;
  font-size: 12px;
  color: var(--color-text-muted);
}

.bindings-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.binding-row {
  display: grid;
  grid-template-columns: 140px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 7px 10px;
  border-radius: var(--radius-control);
  background: rgba(0, 0, 0, 0.18);
  border: 1px solid var(--stroke-1);
}

.binding-row.overridden {
  border-color: rgba(108, 203, 95, 0.4);
  background: rgba(108, 203, 95, 0.06);
}

.binding-key-col {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
}

.key-cap {
  display: inline-flex;
  align-items: center;
  padding: 2px 7px;
  border-radius: 4px;
  background: var(--surface-4);
  border: 1px solid var(--stroke-3);
  color: var(--color-text);
  font-size: 11.5px;
  font-weight: 600;
}

.key-cap.scancode {
  border-color: var(--tone-info-stroke);
  color: var(--accent-light);
}

.key-raw {
  font-size: 10.5px;
  color: var(--color-text-muted);
}

.binding-action-col {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.binding-translation-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.binding-zh {
  font-size: 12.5px;
  color: var(--color-text);
}

.btn-alias-expand {
  border: none;
  background: var(--tone-info-weak);
  color: var(--accent-light);
  border-radius: 3px;
  padding: 1px 6px;
  font-size: 11px;
  cursor: pointer;
}

.binding-raw-line {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.binding-raw-cmd {
  font-size: 11px;
  color: var(--color-text-muted);
}

.alias-body-box {
  margin-top: 3px;
  padding: 5px 8px;
  border-radius: 4px;
  background: rgba(0, 0, 0, 0.35);
  border: 1px solid var(--stroke-1);
  font-size: 11px;
  color: #93c5fd;
  word-break: break-all;
}

.binding-meta-col {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.folded-toggles-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding-top: 4px;
}

.btn-fold-toggle {
  height: 26px;
  padding: 0 10px;
  border-radius: var(--radius-control);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  font-size: 12px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
}

.btn-fold-toggle.primary {
  color: var(--color-text);
}

.btn-fold-toggle:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.folded-sublist {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  padding-top: 4px;
}

.folded-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 8px;
  border-radius: 4px;
  background: rgba(0, 0, 0, 0.22);
  border: 1px solid var(--stroke-1);
  font-size: 11.5px;
}

.folded-raw {
  color: var(--color-text-muted);
}

.folded-action {
  color: var(--color-text-secondary);
  flex: 1;
}

.all-convars-panel {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.all-convars-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.convars-table-scroll {
  max-height: 260px;
  overflow-y: auto;
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-control);
}

.convars-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

.convars-table th,
.convars-table td {
  text-align: left;
  padding: 6px 8px;
  border-bottom: 1px solid var(--stroke-1);
}

.convars-table th {
  position: sticky;
  top: 0;
  background: var(--bg-surface-alt);
  color: var(--color-text-secondary);
  font-weight: 600;
  z-index: 1;
}

.convars-table tr.overridden td {
  background: rgba(108, 203, 95, 0.05);
}

.cell-name {
  color: var(--accent-light);
}

.cell-val {
  color: var(--color-text);
  word-break: break-all;
}

.override-inline {
  margin-left: 4px;
  font-size: 10.5px;
  color: #b6e8af;
}

.cell-desc {
  color: var(--color-text-secondary);
  max-width: 280px;
}

.col-copy {
  width: 44px;
  text-align: center;
}

.table-truncate-hint {
  padding: 8px;
  text-align: center;
  font-size: 11px;
  color: var(--color-text-muted);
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
  border: 1px solid var(--border-subtle, #2f3542);
  background: var(--bg-surface, #1d2129);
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
  color: var(--color-text-primary);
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
  border: 1px solid var(--border-subtle, #343b48);
  background: var(--bg-input, #161920);
  color: var(--color-text-primary, #f3f4f6);
  font-size: 12px;
  outline: none;
}

.compare-target-select:focus {
  border-color: rgba(96, 205, 255, 0.6);
}

@media (max-width: 860px) {
  .convar-grid.three-col {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .summary-jump-grid,
  .folded-sublist {
    grid-template-columns: 1fr;
  }
}
</style>
