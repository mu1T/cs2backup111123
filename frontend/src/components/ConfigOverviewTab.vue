<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import SvgIcon from './SvgIcon.vue'
import ConvarSectionGrid, { type ResolvedOverviewRow } from './ConvarSectionGrid.vue'
import type { ConfigProfile, ConvarEntry, ManagedKeybindsState } from '../types'
import { findCommand } from '../utils/cfgCommands'
import { matchesFuzzyQuery } from '../utils/commandFuzzySearch'
import {
  AUDIO_VISUAL_SECTION_FIELDS,
  MOUSE_DPI_PRESETS,
  MOUSE_SECTION_FIELDS,
  NETWORK_TELEMETRY_SECTION_FIELDS,
  RADAR_HUD_SECTION_FIELDS,
  calculateMouseMetrics,
  describeConfigSource,
  formatConvarConsoleCommand,
  formatNumericDisplay,
  readSavedMouseDpi,
  resolveOverviewViewmodel,
  saveMouseDpi,
  type OverviewFieldSpec,
} from '../utils/configOverview'

const props = withDefaults(
  defineProps<{
    profile: ConfigProfile | null
    loading: boolean
    error: string
    crosshairSummaryText?: string
    managedState?: ManagedKeybindsState | null
  }>(),
  {
    crosshairSummaryText: '',
    managedState: null,
  },
)

const emit = defineEmits<{
  (e: 'open-viewmodel'): void
  (e: 'open-crosshair'): void
  (e: 'open-keybinds'): void
  (e: 'focus-launch-options'): void
}>()

// 鼠标 DPI（仅存 localStorage，不写任何 CS2/后端文件）
const mouseDpi = ref<number>(readSavedMouseDpi())
const customDpiInput = ref<string>(String(mouseDpi.value))

// 全量参数列表（默认折叠，顶部按钮一键展开，省去翻底找按钮）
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
    // 剪贴板受限时静默忽略
  }
}

function getConvar(key: string): ConvarEntry {
  const found = props.profile?.convars?.[key]
  if (found) return found
  return {
    name: key,
    value: '',
    version: -1,
    source: 'default',
    overridden_by_cfg: false,
  }
}

function buildSectionRows(specs: OverviewFieldSpec[]): ResolvedOverviewRow[] {
  return specs.map((spec) => {
    const entry = getConvar(spec.key)
    const displayValue =
      entry.value !== ''
        ? spec.format
          ? spec.format(entry.value)
          : entry.value
        : spec.format
          ? spec.format('')
          : '—'
    return {
      spec,
      entry,
      displayValue,
      badge: describeConfigSource(entry.source, entry.source_file),
      command: formatConvarConsoleCommand(spec.key, entry.value),
    }
  })
}

const mouseMetrics = computed(() => calculateMouseMetrics(props.profile, mouseDpi.value))
const mouseRows = computed(() => buildSectionRows(MOUSE_SECTION_FIELDS))
const radarHudRows = computed(() => buildSectionRows(RADAR_HUD_SECTION_FIELDS))
const networkRows = computed(() => buildSectionRows(NETWORK_TELEMETRY_SECTION_FIELDS))
const audioVisualRows = computed(() => buildSectionRows(AUDIO_VISUAL_SECTION_FIELDS))

// 持枪视角与准星摘要
const viewmodelSummaryInfo = computed(() => {
  const vm = resolveOverviewViewmodel(props.profile)
  const fov = formatNumericDisplay(vm.fov, 1)
  const ox = formatNumericDisplay(vm.offsetX, 2)
  const oy = formatNumericDisplay(vm.offsetY, 2)
  const oz = formatNumericDisplay(vm.offsetZ, 2)
  const hand = vm.leftHanded ? '左手' : '右手'
  return {
    text: `FOV ${fov} · X ${ox} Y ${oy} Z ${oz} · ${hand}`,
    badge: describeConfigSource(vm.highestEntry.source, vm.highestEntry.source_file),
  }
})

const crosshairSummaryInfo = computed(() => {
  const convars = props.profile?.convars ?? {}
  const chEntries = Object.values(convars).filter((e) => e.name.startsWith('cl_crosshair'))
  const highest =
    chEntries.find(
      (e) => e.source === 'autoexec' || e.source === 'launch_exec' || e.source === 'launch_cvar',
    ) ??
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
  }
})

const keybindSummary = computed(() => {
  const bindings = Object.values(props.profile?.bindings ?? {}).filter((b) => !b.is_unbound)
  const logicCount = bindings.filter((b) => Boolean(b.logic)).length
  const aliasCount = Object.keys(props.profile?.aliases ?? {}).length
  const managedCount = props.managedState?.entries.length ?? 0
  return {
    boundCount: bindings.length,
    logicCount,
    aliasCount,
    managedCount,
  }
})

const EXEC_ISSUE_KIND_LABEL: Record<string, string> = {
  missing: '找不到文件',
  cycle: '循环引用',
  depth_limit: '嵌套层数过多',
  read_error: '读取失败',
}

function formatExecIssue(issue: { target: string; kind: string; message?: string }): string {
  if (issue.message) return issue.message
  const kindLabel = EXEC_ISSUE_KIND_LABEL[issue.kind]
  return kindLabel ? `${issue.target}（${kindLabel}）` : issue.target
}

// 全量 ConVars 检索表
interface FullConvarRow {
  entry: ConvarEntry
  desc: string
  badge: ReturnType<typeof describeConfigSource>
  command: string
}

const allConvarRows = computed<FullConvarRow[]>(() => {
  const entries = Object.values(props.profile?.convars ?? {})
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
  const q = convarSearch.value.trim()
  return allConvarRows.value.filter((row) => {
    if (convarSourceFilter.value === 'cfg_override' && !row.entry.overridden_by_cfg) return false
    if (convarSourceFilter.value === 'non_default' && row.entry.source === 'default') return false
    if (!q) return true
    return matchesFuzzyQuery(
      q,
      [row.entry.name, row.desc, row.entry.value, row.badge.label],
      [row.entry.name],
    )
  })
})
</script>

<template>
  <div class="overview-tab-pane">
    <div v-if="loading && !profile" class="state-card">
      <span>正在读取配置…</span>
    </div>

    <div v-else-if="error" class="state-card error">
      <SvgIcon name="alert-triangle" :size="16" />
      <span>读取配置总览失败：{{ error }}</span>
    </div>

    <template v-else-if="profile">
      <!-- Clean WinUI 3 Page Header -->
      <div class="pane-header">
        <div class="pane-title-group">
          <h4 class="pane-title">参数总览</h4>
          <span class="pane-sub">当前生效的鼠标、雷达、网络与音画参数，点右侧复制控制台指令</span>
        </div>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          data-testid="toggle-all-convars"
          @click="showAllConvars = !showAllConvars"
        >
          <SvgIcon :name="showAllConvars ? 'chevron-up' : 'search'" :size="13" />
          <span>{{ showAllConvars ? '返回概览' : `全部参数 (${allConvarRows.length})` }}</span>
        </button>
      </div>

      <!-- Contextual Alerts (only shown when genuinely relevant) -->
      <div
        v-if="profile.autoexec_missing_launch"
        class="inline-notice warning autoexec-missing-banner"
      >
        <SvgIcon name="alert-triangle" :size="14" class="notice-icon" />
        <div class="notice-body">
          <strong>有 autoexec.cfg，但启动项没加 <code>+exec autoexec.cfg</code></strong>
          <span>下面已先预览 autoexec.cfg 的值；想进游戏自动生效，把启动项加上就行。</span>
        </div>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          @click="emit('focus-launch-options')"
        >
          去配启动项
        </button>
      </div>

      <div v-if="profile.exec_issues.length > 0" class="inline-notice info">
        <SvgIcon name="info" :size="14" class="notice-icon" />
        <div class="notice-body">
          <strong>子配置文件加载提醒（{{ profile.exec_issues.length }} 项）</strong>
          <span>{{ profile.exec_issues.map(formatExecIssue).join(' · ') }}</span>
        </div>
      </div>

      <div
        v-if="profile.extra_slot_files && profile.extra_slot_files.length > 0"
        class="inline-notice info extra-slot-banner"
        data-testid="extra-slot-files-banner"
      >
        <SvgIcon name="info" :size="14" class="notice-icon" />
        <div class="notice-body">
          <strong>发现额外的分屏配置文件（仅读取主文件 <code>slot0</code>）</strong>
          <span>
            未合并显示：
            <code
              v-for="file in profile.extra_slot_files"
              :key="file"
              class="extra-slot-file-chip"
            >{{ file }}</code>
          </span>
        </div>
      </div>

      <!-- Expanded All-Parameters Search View (top-placed for instant lookup) -->
      <section v-if="showAllConvars" class="all-convars-panel" data-testid="all-convars-table">
        <div class="all-convars-toolbar">
          <div class="search-wrap">
            <SvgIcon name="search" :size="13" class="search-icon" />
            <input
              v-model="convarSearch"
              type="text"
              class="input-control search-input"
              placeholder="搜参数、数值或说明…"
              data-testid="all-convars-search"
            />
          </div>
          <div class="segmented-group" role="group" aria-label="参数来源筛选">
            <button
              type="button"
              class="seg-btn"
              :class="{ active: convarSourceFilter === 'all' }"
              @click="convarSourceFilter = 'all'"
            >
              全部 ({{ allConvarRows.length }})
            </button>
            <button
              type="button"
              class="seg-btn"
              :class="{ active: convarSourceFilter === 'non_default' }"
              @click="convarSourceFilter = 'non_default'"
            >
              改过的
            </button>
            <button
              type="button"
              class="seg-btn"
              :class="{ active: convarSourceFilter === 'cfg_override' }"
              @click="convarSourceFilter = 'cfg_override'"
            >
              被 CFG 覆盖
            </button>
          </div>
        </div>

        <div class="convars-table-scroll">
          <table class="convars-table">
            <thead>
              <tr>
                <th>参数名</th>
                <th>当前值</th>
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
                  <span
                    v-if="row.entry.overridden_by_cfg && row.entry.vcfg_value"
                    class="override-inline"
                  >
                    (原账号: {{ row.entry.vcfg_value }})
                  </span>
                </td>
                <td>
                  <span
                    class="source-text"
                    :class="`tone-${row.badge.tone}`"
                    :title="row.badge.tooltip"
                  >
                    {{ row.badge.shortLabel }}
                  </span>
                </td>
                <td class="cell-desc">{{ row.desc || '—' }}</td>
                <td class="col-copy">
                  <button
                    type="button"
                    class="btn-copy-cmd"
                    :title="`复制指令：${row.command}`"
                    @click="copyCommand(`all:${row.entry.name}`, row.command)"
                  >
                    <SvgIcon :name="copiedId === `all:${row.entry.name}` ? 'check' : 'copy'" :size="12" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
          <div v-if="filteredAllConvars.length > 300" class="table-truncate-hint">
            先显示前 300 条（共 {{ filteredAllConvars.length }} 条），输入关键词缩小范围。
          </div>
        </div>
      </section>

      <!-- Core Overview Settings Lists (WinUI 3 flat group-label + calm rows, zero card-in-card!) -->
      <template v-else>
        <!-- Group: Mouse & Sensitivity -->
        <section class="settings-group" data-testid="section-mouse">
          <div class="group-label">鼠标与灵敏度</div>

          <!-- Unified Mouse eDPI + 360° + DPI Calculator Strip -->
          <div class="mouse-hero-card">
            <div class="hero-metrics">
              <div class="hero-metric">
                <span class="hero-label">等效灵敏度 (eDPI)</span>
                <div class="hero-value-line">
                  <span class="hero-value mono-font" data-testid="edpi-value">
                    {{ formatNumericDisplay(mouseMetrics.edpi, 1) }}
                  </span>
                  <span class="hero-sub mono-font">
                    {{ mouseMetrics.dpi }} × {{ formatNumericDisplay(mouseMetrics.sensitivity, 4) }}
                  </span>
                </div>
              </div>
              <div class="hero-divider"></div>
              <div class="hero-metric">
                <span class="hero-label">360° 移动距离</span>
                <div class="hero-value-line">
                  <span class="hero-value mono-font" data-testid="cm360-value">
                    {{ formatNumericDisplay(mouseMetrics.cmPer360, 2) }} cm
                  </span>
                  <span class="hero-sub mono-font">
                    m_yaw {{ formatNumericDisplay(mouseMetrics.mYaw, 5) }}
                  </span>
                </div>
              </div>
            </div>

            <div class="dpi-control-bar">
              <span class="dpi-label">DPI</span>
              <div class="segmented-group">
                <button
                  v-for="preset in MOUSE_DPI_PRESETS"
                  :key="preset"
                  type="button"
                  class="seg-btn mono-font"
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
                class="input-control dpi-custom-input mono-font"
                :value="customDpiInput"
                aria-label="自定义鼠标 DPI"
                data-testid="dpi-custom-input"
                @input="onCustomDpiInput"
              />
            </div>
          </div>

          <div v-if="mouseMetrics.isCustomMYaw" class="inline-notice warning myaw-alert">
            <SvgIcon name="alert-triangle" :size="14" class="notice-icon" />
            <span>
              当前改了 <code>m_yaw = {{ formatNumericDisplay(mouseMetrics.mYaw, 5) }}</code>（默认 <code>0.022</code>），左右和上下拉枪速度会不一致，留意手感。
            </span>
          </div>

          <ConvarSectionGrid
            :rows="mouseRows"
            :columns="2"
            :copied-id="copiedId"
            format-override-numeric
            @copy="copyCommand"
          />
        </section>

        <!-- Group: Radar & HUD -->
        <section class="settings-group" data-testid="section-radar-hud">
          <div class="group-label">雷达与 HUD</div>
          <ConvarSectionGrid
            :rows="radarHudRows"
            :columns="2"
            :copied-id="copiedId"
            @copy="copyCommand"
          />
        </section>

        <!-- Group: Network & Telemetry -->
        <section class="settings-group" data-testid="section-network">
          <div class="group-label">网络与帧率显示</div>
          <ConvarSectionGrid
            :rows="networkRows"
            :columns="2"
            :copied-id="copiedId"
            @copy="copyCommand"
          />
        </section>

        <!-- Group: Audio & Visuals -->
        <section class="settings-group" data-testid="section-audio-visual">
          <div class="group-label">音频与视觉</div>
          <ConvarSectionGrid
            :rows="audioVisualRows"
            :columns="2"
            :copied-id="copiedId"
            @copy="copyCommand"
          />
        </section>

        <!-- Group: Quick-Jump Settings Cards (same row language as VideoSettingsModal) -->
        <section class="settings-group" data-testid="section-vm-ch">
          <div class="group-label">持枪视角、准星与按键摘要</div>
          <div class="jump-rows-stack">
            <div class="winui-settings-card">
              <div class="jump-left">
                <div class="jump-title-line">
                  <span class="jump-title">持枪视角 (Viewmodel)</span>
                  <span
                    class="source-text"
                    :class="`tone-${viewmodelSummaryInfo.badge.tone}`"
                  >
                    {{ viewmodelSummaryInfo.badge.shortLabel }}
                  </span>
                </div>
                <span class="jump-val mono-font">{{ viewmodelSummaryInfo.text }}</span>
              </div>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                data-testid="jump-viewmodel"
                @click="emit('open-viewmodel')"
              >
                <SvgIcon name="eye" :size="13" />
                <span>调持枪视角</span>
              </button>
            </div>

            <div class="winui-settings-card">
              <div class="jump-left">
                <div class="jump-title-line">
                  <span class="jump-title">准星 (Crosshair)</span>
                  <span
                    class="source-text"
                    :class="`tone-${crosshairSummaryInfo.badge.tone}`"
                  >
                    {{ crosshairSummaryInfo.badge.shortLabel }}
                  </span>
                </div>
                <span class="jump-val">{{ crosshairSummaryInfo.text }}</span>
              </div>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                data-testid="jump-crosshair"
                @click="emit('open-crosshair')"
              >
                <SvgIcon name="sliders" :size="13" />
                <span>调准星</span>
              </button>
            </div>

            <div class="winui-settings-card">
              <div class="jump-left">
                <div class="jump-title-line">
                  <span class="jump-title">按键与脚本</span>
                  <span v-if="keybindSummary.managedCount > 0" class="source-text tone-launch">
                    已改键 {{ keybindSummary.managedCount }} 项
                  </span>
                </div>
                <span class="jump-val mono-font">
                  已绑 {{ keybindSummary.boundCount }} 键 · 切换/按住脚本 {{ keybindSummary.logicCount }} 项 · 别名 {{ keybindSummary.aliasCount }} 项
                </span>
              </div>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                data-testid="jump-keybinds-tab"
                @click="emit('open-keybinds')"
              >
                <SvgIcon name="key" :size="13" />
                <span>管理按键与脚本</span>
                <SvgIcon name="chevron-right" :size="12" />
              </button>
            </div>
          </div>
        </section>
      </template>
    </template>
  </div>
</template>

<style scoped>
.overview-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.state-card {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 40px 20px;
  border-radius: var(--radius-card);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  color: var(--color-text-secondary);
  font-size: 13px;
}

.state-card.error {
  color: var(--level-error);
  background: var(--status-error-fill);
  border-color: var(--status-error-stroke);
}

/* ---- Page Header ---- */
.pane-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.pane-title-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.pane-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--color-text);
}

.pane-sub {
  font-size: 12px;
  color: var(--color-text-muted);
}

/* ---- Calm Inline Notice Banners ---- */
.inline-notice {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-radius: var(--radius-control);
  font-size: 12px;
  line-height: 1.45;
}

.inline-notice.warning {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.inline-notice.info {
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
}

.notice-icon {
  flex-shrink: 0;
}

.notice-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.notice-body span {
  color: var(--color-text-secondary);
}

.inline-notice code {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 0 4px;
  border-radius: var(--radius-xs);
  background: var(--surface-3);
  color: var(--color-text);
}

.extra-slot-file-chip {
  margin-right: 4px;
}

/* ---- Settings Groups (mirrors VideoSettingsModal .group-label + cards) ---- */
.settings-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.group-label {
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.3px;
  color: var(--color-text-muted);
}

/* ---- Unified Mouse Hero Card ---- */
.mouse-hero-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding: 12px 16px;
  border-radius: var(--radius-card);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
}

.hero-metrics {
  display: flex;
  align-items: center;
  gap: 18px;
  flex-wrap: wrap;
}

.hero-metric {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.hero-label {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.hero-value-line {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.hero-value {
  font-size: 18px;
  font-weight: 600;
  color: var(--accent-light);
  line-height: 1.25;
}

.hero-sub {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.hero-divider {
  width: 1px;
  height: 30px;
  background: var(--divider);
}

.dpi-control-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.dpi-label {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.segmented-group {
  display: inline-flex;
  padding: 2px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--border-control);
  gap: 2px;
}

.seg-btn {
  height: 24px;
  padding: 0 9px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 11.5px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.seg-btn:hover {
  color: var(--color-text);
}

.seg-btn.active {
  background: var(--bg-control-hover);
  color: var(--color-text);
  font-weight: 600;
}

.dpi-custom-input {
  width: 74px;
  height: 28px;
  font-size: 12px;
  padding: 0 8px;
}

/* ---- Quick-Jump WinUI Settings Rows ---- */
.jump-rows-stack {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.winui-settings-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 14px;
  min-height: 48px;
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-control);
  transition: var(--transition-fast);
}

.winui-settings-card:hover {
  background: var(--bg-card-hover);
  border-color: var(--border-control-hover);
}

.jump-left {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.jump-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
}

.jump-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text);
}

.jump-val {
  font-size: 12px;
  color: var(--color-text-secondary);
}

/* Calm monochrome source labels (only subtle color for autoexec/launch) */
.source-text {
  font-size: 11px;
  color: var(--color-text-muted);
  white-space: nowrap;
}

.source-text.tone-autoexec {
  color: var(--level-success);
}

.source-text.tone-launch {
  color: var(--accent-light);
}

/* ---- All ConVars Table ---- */
.all-convars-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.all-convars-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.search-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  flex: 1;
  min-width: 220px;
}

.search-icon {
  position: absolute;
  left: 9px;
  color: var(--color-text-muted);
  pointer-events: none;
}

.search-input {
  width: 100%;
  height: var(--control-height-sm);
  padding-left: 28px;
  font-size: 12px;
}

.convars-table-scroll {
  min-height: 300px;
  max-height: calc(100vh - 280px);
  overflow-y: auto;
  border: 1px solid var(--border-color);
  border-radius: var(--radius-card);
  background: var(--bg-card);
}

.convars-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

.convars-table th,
.convars-table td {
  text-align: left;
  padding: 7px 10px;
  border-bottom: 1px solid var(--stroke-1);
}

.convars-table th {
  position: sticky;
  top: 0;
  background: var(--bg-surface-alt);
  color: var(--color-text-muted);
  font-weight: 600;
  font-size: 11.5px;
  z-index: 1;
}

.convars-table tbody tr:hover td {
  background: var(--bg-card-hover);
}

.convars-table tr.overridden td {
  background: var(--status-success-fill);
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
  font-size: 11px;
  color: var(--level-success);
}

.cell-desc {
  color: var(--color-text-secondary);
  max-width: 280px;
}

.col-copy {
  width: 44px;
  text-align: center;
}

.btn-copy-cmd {
  width: 24px;
  height: 24px;
  border-radius: var(--radius-control);
  background: transparent;
  border: 1px solid transparent;
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-copy-cmd:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.table-truncate-hint {
  padding: 10px;
  text-align: center;
  font-size: 11.5px;
  color: var(--color-text-muted);
}
</style>
