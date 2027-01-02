<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import type {
  DoctorCategory,
  DoctorCheckItem,
  DoctorFinding,
  DoctorFixKind,
  DoctorReport,
} from '../types'

export interface DoctorFixRequest {
  fixKind: DoctorFixKind
  target: string
  title: string
  message: string
  detail: string
}

const props = withDefaults(
  defineProps<{
    accountId: string
    report?: DoctorReport | null
    loading?: boolean
    error?: string
    fixingId?: string
  }>(),
  {
    report: null,
    loading: false,
    error: '',
    fixingId: '',
  },
)

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'open-cfg-file', filename: string): void
  (e: 'focus-launch-options'): void
  (e: 'open-keybinds'): void
  (e: 'apply-fix', payload: DoctorFixRequest): void
}>()

interface CategoryMeta {
  id: DoctorCategory
  title: string
  icon: string
}

const CATEGORY_ORDER: CategoryMeta[] = [
  { id: 'files', title: '文件与编码', icon: 'file-text' },
  { id: 'launch', title: '启动项', icon: 'terminal' },
  { id: 'compliance', title: '规则与旧指令', icon: 'shield' },
  { id: 'environment', title: '运行环境', icon: 'monitor' },
]

type FilterMode = 'abnormal' | 'all'
const filterMode = ref<FilterMode>('all')

function inferCategoryFromFinding(f: DoctorFinding): DoctorCategory {
  if (f.category === 'files' || f.category === 'launch' || f.category === 'compliance' || f.category === 'environment') {
    return f.category
  }
  if (f.id.startsWith('double_ext_cfg') || f.id.startsWith('utf8_bom')) return 'files'
  if (f.id.includes('launch') || f.id.includes('autoexec')) return 'launch'
  if (f.id.includes('restricted') || f.id.includes('removed_csgo')) return 'compliance'
  if (f.id === 'display_mode_compat' || f.id === 'windows_mouse_settings') return 'environment'
  return 'environment'
}

/**
 * Polishes raw backend evidence chips into natural Chinese for environment checks
 * while keeping CLI flags / CFG filenames verbatim.
 */
function formatEvidenceChip(item: DoctorCheckItem, raw: string): string {
  const text = raw.trim()
  if (item.id === 'windows_mouse_settings') {
    if (text === 'EPP: 已开启') return '提高指针精确度：已开启'
    if (text === 'EPP: 关闭') return '提高指针精确度：已关闭'
    if (text.startsWith('指针速度:')) return text.replace(/^指针速度:\s*/, '指针速度：')
  }
  if (item.id === 'display_mode_compat') {
    if (/^\d+x\d+(?:\s*@\s*\d+Hz)?$/i.test(text)) return `配置模式：${text}`
    if (/^最高\s*\d+Hz$/i.test(text)) return `显示器${text}`
  }
  return raw
}

/**
 * Normalizes backend checks; if a test/caller supplies a legacy report with only `findings`,
 * gracefully synthesizes checklist items so rendering stays consistent.
 */
const allChecks = computed<DoctorCheckItem[]>(() => {
  const rep = props.report
  if (!rep) return []
  if (rep.checks && rep.checks.length > 0) {
    return rep.checks
  }
  return (rep.findings ?? []).map((f) => ({
    id: f.id,
    category: inferCategoryFromFinding(f),
    name: f.title,
    status: f.severity === 'warning' ? 'warning' : 'suggestion',
    summary: f.detail,
    evidence: f.evidence ?? [],
    action_kind: f.action_kind,
    action_target: f.action_target,
  }))
})

function isAbnormalStatus(status: string): boolean {
  return status === 'warning' || status === 'suggestion'
}

const abnormalCount = computed(
  () => allChecks.value.filter((c) => isAbnormalStatus(c.status)).length,
)

const passedCount = computed(() => {
  if (props.report?.passed_count !== undefined && (props.report.checks?.length ?? 0) > 0) {
    return props.report.passed_count
  }
  return allChecks.value.filter((c) => c.status === 'pass').length
})

const warningCount = computed(() => props.report?.warning_count ?? 0)
const suggestionCount = computed(() => props.report?.suggestion_count ?? 0)

watch(
  () => props.report,
  (rep) => {
    if (!rep) return
    const hasIssues = rep.warning_count > 0 || rep.suggestion_count > 0
    filterMode.value = hasIssues ? 'abnormal' : 'all'
  },
  { immediate: true },
)

const visibleCategories = computed(() =>
  CATEGORY_ORDER.map((cat) => {
    const allInCat = allChecks.value.filter((c) => c.category === cat.id)
    const filtered =
      filterMode.value === 'abnormal'
        ? allInCat.filter((c) => isAbnormalStatus(c.status))
        : allInCat
    const catWarnings = allInCat.filter((c) => c.status === 'warning').length
    const catSuggestions = allInCat.filter((c) => c.status === 'suggestion').length
    const catPassed = allInCat.filter((c) => c.status === 'pass').length
    const catInfo = allInCat.filter((c) => c.status === 'info').length
    const checkableTotal = allInCat.length - catInfo
    return {
      ...cat,
      total: allInCat.length,
      checkableTotal,
      passed: catPassed,
      info: catInfo,
      warnings: catWarnings,
      suggestions: catSuggestions,
      items: filtered,
    }
  }).filter((group) => group.items.length > 0),
)

function handleAction(item: DoctorCheckItem) {
  if (item.action_kind === 'open_cfg' && item.action_target) {
    emit('open-cfg-file', item.action_target)
  } else if (item.action_kind === 'launch_options') {
    emit('focus-launch-options')
  } else if (item.action_kind === 'open_keybinds') {
    emit('open-keybinds')
  }
}

function hasAction(item: DoctorCheckItem): boolean {
  return (
    (item.action_kind === 'open_cfg' && Boolean(item.action_target)) ||
    item.action_kind === 'launch_options' ||
    item.action_kind === 'open_keybinds'
  )
}

function actionLabel(item: DoctorCheckItem): string {
  if (item.action_kind === 'open_cfg' && item.action_target) {
    return `查看 ${item.action_target}`
  }
  if (item.action_kind === 'launch_options') {
    return '配置启动项'
  }
  if (item.action_kind === 'open_keybinds') {
    return '查看按键与脚本'
  }
  return ''
}

function actionIcon(item: DoctorCheckItem): string {
  if (item.action_kind === 'open_cfg') return 'file-text'
  if (item.action_kind === 'open_keybinds') return 'key'
  return 'terminal'
}

function statusLabel(status: string): string {
  if (status === 'warning') return '警告'
  if (status === 'suggestion') return '建议'
  if (status === 'info') return '信息'
  return '通过'
}

function resolveFixKind(item: DoctorCheckItem): DoctorFixKind | null {
  if (!isAbnormalStatus(item.status)) return null
  if (item.id === 'double_ext_cfg' || item.id.startsWith('double_ext_cfg:')) return 'double_ext_cfg'
  if (item.id === 'utf8_bom' || item.id.startsWith('utf8_bom:')) return 'utf8_bom'
  if (item.id === 'missing_autoexec_launch') return 'missing_autoexec_launch'
  if (item.id === 'deprecated_launch_flags') return 'deprecated_launch_flags'
  return null
}

function handleApplyFix(item: DoctorCheckItem) {
  const fixKind = resolveFixKind(item)
  if (!fixKind) return
  const evText = item.evidence?.length ? item.evidence.join('、') : item.action_target || ''

  if (fixKind === 'double_ext_cfg') {
    emit('apply-fix', {
      fixKind,
      target: '',
      title: '修复 .cfg.txt 双后缀文件',
      message: `确定去掉多余的 .txt 后缀吗？（${evText || '检测到的 .cfg.txt 文件'}）`,
      detail: '修复前会自动保留 .bak 备份；若同名 .cfg 已存在则拒绝覆盖，防止丢配置。',
    })
    return
  }
  if (fixKind === 'utf8_bom') {
    emit('apply-fix', {
      fixKind,
      target: '',
      title: '移除 UTF-8 BOM 文件头',
      message: `确定移除以下 CFG 文件的 UTF-8 BOM 头吗？（${evText || 'autoexec.cfg'}）`,
      detail: '仅去掉文件开头 3 个隐藏字节，保留原有指令和换行符，写入前自动留底 .bak 备份。',
    })
    return
  }
  if (fixKind === 'missing_autoexec_launch') {
    emit('apply-fix', {
      fixKind,
      target: '',
      title: '补充 +exec autoexec.cfg 启动项',
      message: '确定往当前账号的 CS2 启动项末尾追加 +exec autoexec.cfg 吗？',
      detail: '保留你现有的其他启动项并自动留底 .bak 备份；如检测到 Steam 正在运行，会先提示安全退出 Steam 再写入。',
    })
    return
  }
  emit('apply-fix', {
    fixKind,
    target: '',
    title: '清理废弃 CS:GO 启动参数',
    message: `确定从当前账号启动项移除这些旧参数吗？（${evText || '-tickrate / -threads / -high / -novid'}）`,
    detail: '只移除已失效或容易引发卡顿的 CS:GO 老参数并自动留底 .bak 备份；如 Steam 正在运行会先提示安全退出。',
  })
}

function statusIcon(status: string): string {
  if (status === 'warning') return 'alert-triangle'
  if (status === 'suggestion' || status === 'info') return 'info'
  return 'check'
}
</script>

<template>
  <div class="doctor-panel" data-testid="config-doctor-panel">
    <!-- Clean WinUI 3 Page Header -->
    <div class="pane-header">
      <div class="pane-title-group">
        <div class="pane-title-line">
          <h4 class="pane-title">配置检查</h4>
          <template v-if="report && !loading">
            <span v-if="warningCount > 0" class="metric-tag warning">
              警告 {{ warningCount }}
            </span>
            <span v-if="suggestionCount > 0" class="metric-tag suggestion">
              建议 {{ suggestionCount }}
            </span>
            <span v-if="warningCount === 0 && suggestionCount === 0 && passedCount > 0" class="metric-tag pass">
              通过 {{ passedCount }}
            </span>
          </template>
        </div>
        <span class="pane-sub">默认只读检查；机械小问题支持二次确认后留底一键修复</span>
      </div>

      <div class="doctor-toolbar-right">
        <div
          v-if="report && allChecks.length > 0"
          class="segmented-filter"
          role="group"
          aria-label="检查结果筛选"
        >
          <button
            type="button"
            class="seg-btn"
            :class="{ active: filterMode === 'abnormal' }"
            :disabled="abnormalCount === 0"
            data-testid="doctor-filter-abnormal"
            @click="filterMode = 'abnormal'"
          >
            只看问题 ({{ abnormalCount }})
          </button>
          <button
            type="button"
            class="seg-btn"
            :class="{ active: filterMode === 'all' }"
            data-testid="doctor-filter-all"
            @click="filterMode = 'all'"
          >
            全部 ({{ allChecks.length }})
          </button>
        </div>

        <button
          type="button"
          class="btn btn-secondary btn-sm"
          data-testid="doctor-refresh-btn"
          :disabled="loading || !accountId"
          title="重新检查账号配置、启动项和游戏运行状态"
          @click="emit('refresh')"
        >
          <SvgIcon name="refresh" :size="12" />
          <span>{{ loading ? '检查中…' : '重新检查' }}</span>
        </button>
      </div>
    </div>

    <!-- Loading state -->
    <div v-if="loading && !report" class="doctor-state-box">
      <span>正在检查配置…</span>
    </div>

    <!-- Error state -->
    <div v-else-if="error" class="doctor-state-box error">
      <SvgIcon name="alert-triangle" :size="16" />
      <span>配置检查失败：{{ error }}</span>
    </div>

    <!-- Report Content -->
    <template v-else-if="report">
      <!-- Compact Healthy Banner -->
      <div
        v-if="report.healthy"
        class="doctor-healthy-strip"
        data-testid="doctor-healthy"
      >
        <SvgIcon name="check" :size="16" class="healthy-icon" />
        <div class="healthy-copy">
          <strong>配置健康</strong>
          <span>
            <template v-if="passedCount > 0">
              全部 {{ passedCount }} 项检查都通过了，没发现编码、启动项或规则问题。
            </template>
            <template v-else>
              没发现编码、启动项或规则问题。
            </template>
          </span>
        </div>
      </div>

      <!-- Flat WinUI 3 Category Groups (matches VideoSettingsModal) -->
      <div v-if="visibleCategories.length > 0" class="checklist-categories">
        <section
          v-for="group in visibleCategories"
          :key="group.id"
          class="category-group"
          :data-testid="`doctor-category-${group.id}`"
        >
          <div class="category-group-head">
            <span class="group-label">{{ group.title }}</span>
            <div class="cat-stats">
              <span v-if="group.warnings > 0" class="cat-stat warning">{{ group.warnings }} 警告</span>
              <span v-if="group.suggestions > 0" class="cat-stat suggestion">{{ group.suggestions }} 建议</span>
              <span v-if="group.warnings === 0 && group.suggestions === 0 && group.checkableTotal > 0" class="cat-stat pass">{{ group.passed }}/{{ group.checkableTotal }} 通过</span>
            </div>
          </div>

          <div class="check-rows">
            <article
              v-for="item in group.items"
              :key="item.id"
              class="check-row"
              :class="`status-${item.status}`"
              :data-testid="`doctor-check-${item.id}`"
            >
              <div class="check-icon-col" :class="`status-${item.status}`">
                <SvgIcon :name="statusIcon(item.status)" :size="13" />
              </div>

              <div class="check-body">
                <div class="check-title-line">
                  <span class="check-name">{{ item.name }}</span>
                  <span v-if="item.status !== 'pass'" class="check-status-tag" :class="`status-${item.status}`">
                    {{ statusLabel(item.status) }}
                  </span>
                </div>
                <p class="check-summary">{{ item.summary }}</p>

                <div
                  v-if="item.evidence && item.evidence.length > 0"
                  class="evidence-chips"
                  :data-testid="`doctor-evidence-${item.id}`"
                >
                  <code
                    v-for="(ev, idx) in item.evidence"
                    :key="`${item.id}-ev-${idx}`"
                    class="evidence-chip mono-font"
                  >
                    {{ formatEvidenceChip(item, ev) }}
                  </code>
                </div>
              </div>

              <div v-if="hasAction(item) || resolveFixKind(item)" class="check-action-col">
                <button
                  v-if="resolveFixKind(item)"
                  type="button"
                  class="btn btn-primary btn-sm"
                  :disabled="Boolean(fixingId)"
                  :data-testid="`doctor-fix-${item.id}`"
                  @click="handleApplyFix(item)"
                >
                  <SvgIcon name="zap" :size="12" />
                  <span>{{ fixingId === resolveFixKind(item) ? '修复中…' : '一键修复' }}</span>
                </button>
                <button
                  v-if="hasAction(item)"
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :data-testid="`doctor-action-${item.id}`"
                  @click="handleAction(item)"
                >
                  <SvgIcon :name="actionIcon(item)" :size="12" />
                  <span>{{ actionLabel(item) }}</span>
                  <SvgIcon name="chevron-right" :size="11" />
                </button>
              </div>
            </article>
          </div>
        </section>
      </div>
    </template>
  </div>
</template>

<style scoped>
.doctor-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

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

.pane-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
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

.metric-tag {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
}

.metric-tag.pass {
  color: var(--level-success);
  background: var(--status-success-fill);
}

.metric-tag.warning {
  color: var(--level-warning);
  background: var(--status-warning-fill);
}

.metric-tag.suggestion {
  color: var(--accent-light);
  background: var(--tone-info-weak);
}

.doctor-toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.segmented-filter {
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

.seg-btn:hover:not(:disabled) {
  color: var(--color-text);
}

.seg-btn.active {
  background: var(--bg-control-hover);
  color: var(--color-text);
  font-weight: 600;
}

.seg-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.doctor-state-box {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 16px;
  border-radius: var(--radius-card);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  color: var(--color-text-secondary);
  font-size: 13px;
}

.doctor-state-box.error {
  color: var(--level-error);
  border-color: var(--status-error-stroke);
  background: var(--status-error-fill);
}

.doctor-healthy-strip {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-radius: var(--radius-control);
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
}

.healthy-icon {
  color: var(--level-success);
  flex-shrink: 0;
}

.healthy-copy {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12.5px;
}

.healthy-copy strong {
  color: var(--level-success);
  font-weight: 600;
}

.healthy-copy span {
  color: var(--color-text-secondary);
}

.checklist-categories {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.category-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.category-group-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.group-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-muted);
  letter-spacing: 0.3px;
}

.cat-stats {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.cat-stat {
  font-size: 11px;
  color: var(--color-text-muted);
}

.cat-stat.warning {
  color: var(--level-warning);
}

.cat-stat.suggestion {
  color: var(--accent-light);
}

.cat-stat.pass {
  color: var(--color-text-muted);
}

.check-rows {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.check-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 9px 14px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  transition: var(--transition-fast);
}

.check-row:hover {
  background: var(--bg-card-hover);
}

.check-row.status-warning {
  border-left: 2px solid var(--level-warning);
}

.check-row.status-suggestion {
  border-left: 2px solid var(--accent-light);
}

.check-icon-col {
  width: 22px;
  height: 22px;
  border-radius: var(--radius-pill);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.check-icon-col.status-pass {
  color: var(--level-success);
  background: var(--status-success-fill);
}

.check-icon-col.status-warning {
  color: var(--level-warning);
  background: var(--status-warning-fill);
}

.check-icon-col.status-suggestion {
  color: var(--accent-light);
  background: var(--tone-info-weak);
}

.check-icon-col.status-info {
  color: var(--level-info);
  background: var(--tone-info-weak);
}

.check-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.check-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.check-name {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text);
}

.check-status-tag {
  font-size: 10.5px;
  font-weight: 600;
  padding: 0 6px;
  border-radius: var(--radius-control);
}

.check-status-tag.status-warning {
  color: var(--level-warning);
  background: var(--status-warning-fill);
}

.check-status-tag.status-suggestion {
  color: var(--accent-light);
  background: var(--tone-info-weak);
}

.check-status-tag.status-info {
  color: var(--level-info);
  background: var(--tone-info-weak);
}

.check-summary {
  margin: 0;
  font-size: 12px;
  line-height: 1.45;
  color: var(--color-text-secondary);
}

.evidence-chips {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
  margin-top: 4px;
}

.evidence-chip {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--stroke-2);
  color: var(--color-text);
  max-width: 100%;
  word-break: break-all;
}

.check-action-col {
  flex-shrink: 0;
}
</style>
