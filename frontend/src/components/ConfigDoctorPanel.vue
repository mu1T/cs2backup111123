<script setup lang="ts">
import { computed } from 'vue'
import SvgIcon from './SvgIcon.vue'
import type { DoctorFinding, DoctorReport } from '../types'

const props = withDefaults(
  defineProps<{
    accountId: string
    report?: DoctorReport | null
    loading?: boolean
    error?: string
  }>(),
  {
    report: null,
    loading: false,
    error: '',
  },
)

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'open-cfg-file', filename: string): void
  (e: 'focus-launch-options'): void
}>()

const findings = computed<DoctorFinding[]>(() => props.report?.findings ?? [])
const warnings = computed(() => findings.value.filter((f) => f.severity === 'warning'))
const suggestions = computed(() => findings.value.filter((f) => f.severity === 'suggestion'))

const severityGroups = computed(() =>
  [
    {
      severity: 'warning' as const,
      testId: 'doctor-warnings-group',
      icon: 'alert-triangle',
      heading: '警告',
      subtitle: '可能导致配置失效、读取滞后或对局合规风险',
      items: warnings.value,
    },
    {
      severity: 'suggestion' as const,
      testId: 'doctor-suggestions-group',
      icon: 'info',
      heading: '建议',
      subtitle: '清理 CS:GO 遗留参数与跨设备迁移提示',
      items: suggestions.value,
    },
  ].filter((group) => group.items.length > 0),
)

function handleAction(finding: DoctorFinding) {
  if (finding.action_kind === 'open_cfg' && finding.action_target) {
    emit('open-cfg-file', finding.action_target)
  } else if (finding.action_kind === 'launch_options') {
    emit('focus-launch-options')
  }
}

function actionLabel(finding: DoctorFinding): string {
  if (finding.action_kind === 'open_cfg' && finding.action_target) {
    return `在编辑器中查看 ${finding.action_target}`
  }
  if (finding.action_kind === 'launch_options') {
    return '前往查看启动项'
  }
  return ''
}

function hasAction(finding: DoctorFinding): boolean {
  return (
    (finding.action_kind === 'open_cfg' && Boolean(finding.action_target)) ||
    finding.action_kind === 'launch_options'
  )
}
</script>

<template>
  <div class="doctor-panel" data-testid="config-doctor-panel">
    <!-- Top summary & read-only bar -->
    <div class="doctor-toolbar">
      <div class="doctor-toolbar-left">
        <span class="doctor-readonly-chip">
          <SvgIcon name="shield" size="12" />
          <span>纯只读静态体检 · 绝不自动修改文件</span>
        </span>
        <template v-if="report && !loading">
          <span v-if="report.warning_count > 0" class="doctor-count-pill warning">
            <SvgIcon name="alert-triangle" size="11" />
            <span>{{ report.warning_count }} 项警告</span>
          </span>
          <span v-if="report.suggestion_count > 0" class="doctor-count-pill suggestion">
            <SvgIcon name="info" size="11" />
            <span>{{ report.suggestion_count }} 项建议</span>
          </span>
          <span v-if="report.healthy" class="doctor-count-pill healthy">
            <SvgIcon name="check" size="11" />
            <span>配置健康</span>
          </span>
        </template>
      </div>
      <button
        type="button"
        class="btn-doctor-refresh"
        data-testid="doctor-refresh-btn"
        :disabled="loading || !accountId"
        title="重新扫描账号配置、Game CFG、启动项与 CS2 进程状态"
        @click="emit('refresh')"
      >
        <SvgIcon name="refresh" size="12" />
        <span>{{ loading ? '扫描中…' : '重新体检' }}</span>
      </button>
    </div>

    <!-- Loading state -->
    <div v-if="loading && !report" class="doctor-state-box">
      <span>正在扫描 Userdata、Game CFG、启动项与进程状态…</span>
    </div>

    <!-- Error state -->
    <div v-else-if="error" class="doctor-state-box error">
      <SvgIcon name="alert-triangle" size="16" />
      <span>配置体检执行失败：{{ error }}</span>
    </div>

    <!-- Healthy empty state -->
    <div
      v-else-if="report && report.healthy"
      class="doctor-healthy-card"
      data-testid="doctor-healthy"
    >
      <div class="healthy-icon-circle">
        <SvgIcon name="check" size="22" />
      </div>
      <div class="healthy-body">
        <h4>配置健康</h4>
        <p>
          未检测到双扩展名 <code>.cfg.txt</code>、UTF-8 BOM、缺少 <code>+exec autoexec.cfg</code>、受限多输入/SOCD 链、过时 CS:GO 启动项/指令或硬件音频 GUID 风险。
        </p>
      </div>
    </div>

    <!-- Findings grouped by severity -->
    <template v-else-if="report">
      <section
        v-for="group in severityGroups"
        :key="group.severity"
        class="doctor-group"
        :data-testid="group.testId"
      >
        <div class="doctor-group-header" :class="group.severity">
          <SvgIcon :name="group.icon" size="14" />
          <h4>{{ group.heading }}（{{ group.items.length }}）</h4>
          <span class="group-subtitle">{{ group.subtitle }}</span>
        </div>

        <div class="doctor-cards-stack">
          <article
            v-for="item in group.items"
            :key="item.id"
            class="doctor-finding-card"
            :class="group.severity"
          >
            <div class="finding-main">
              <div class="finding-title-row">
                <span class="finding-severity-dot" :class="group.severity"></span>
                <h5 class="finding-title">{{ item.title }}</h5>
              </div>
              <p class="finding-detail">{{ item.detail }}</p>
            </div>
            <div v-if="hasAction(item)" class="finding-actions">
              <button
                type="button"
                class="btn-finding-nav"
                :data-testid="`doctor-action-${item.id}`"
                @click="handleAction(item)"
              >
                <SvgIcon :name="item.action_kind === 'open_cfg' ? 'file-text' : 'terminal'" size="12" />
                <span>{{ actionLabel(item) }}</span>
                <SvgIcon name="chevron-right" size="11" />
              </button>
            </div>
          </article>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.doctor-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.doctor-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 8px 12px;
  border-radius: 6px;
  background: var(--bg-surface-alt);
  border: 1px solid var(--divider);
}

.doctor-toolbar-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.doctor-readonly-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--color-text-secondary);
}

.doctor-count-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  font-weight: 600;
}

.doctor-count-pill.warning {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.doctor-count-pill.suggestion {
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
}

.doctor-count-pill.healthy {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.btn-doctor-refresh {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-doctor-refresh:hover:not(:disabled) {
  background: var(--bg-control-hover);
  border-color: var(--accent);
  color: var(--accent-light);
}

.btn-doctor-refresh:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.doctor-state-box {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 16px;
  border-radius: var(--radius-card);
  background: var(--bg-surface-alt);
  border: 1px solid var(--divider);
  color: var(--color-text-secondary);
  font-size: 13px;
}

.doctor-state-box.error {
  color: var(--level-error);
  border-color: var(--status-error-stroke);
  background: var(--status-error-fill);
}

.doctor-healthy-card {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 20px 18px;
  border-radius: var(--radius-card);
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
}

.healthy-icon-circle {
  width: 42px;
  height: 42px;
  border-radius: var(--radius-pill);
  background: var(--tone-success-weak);
  color: var(--level-success);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.healthy-body h4 {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
  color: var(--level-success);
}

.healthy-body p {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--color-text-secondary);
}

.healthy-body code {
  font-family: var(--font-mono);
  font-size: 11.5px;
  padding: 1px 4px;
  border-radius: var(--radius-control);
  background: var(--surface-3);
  color: var(--color-text);
}

.doctor-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.doctor-group-header {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 2px 2px;
}

.doctor-group-header h4 {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
}

.doctor-group-header.warning {
  color: var(--level-warning);
}

.doctor-group-header.suggestion {
  color: var(--accent-light);
}

.group-subtitle {
  font-size: 11.5px;
  color: var(--color-text-muted);
  margin-left: 4px;
}

.doctor-cards-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.doctor-finding-card {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  padding: 12px 14px;
  border-radius: var(--radius-card);
  background: var(--bg-surface-alt);
  border: 1px solid var(--divider);
  border-left-width: 3px;
}

.doctor-finding-card.warning {
  border-left-color: var(--level-warning);
  background: var(--status-warning-fill);
}

.doctor-finding-card.suggestion {
  border-left-color: var(--level-info);
  background: var(--tone-info-weak);
}

.finding-main {
  flex: 1;
  min-width: 0;
}

.finding-title-row {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 4px;
}

.finding-severity-dot {
  width: 7px;
  height: 7px;
  border-radius: var(--radius-pill);
  flex-shrink: 0;
}

.finding-severity-dot.warning {
  background: var(--level-warning);
}

.finding-severity-dot.suggestion {
  background: var(--level-info);
}

.finding-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  line-height: 1.4;
}

.finding-detail {
  margin: 0;
  font-size: 12px;
  line-height: 1.55;
  color: var(--color-text-secondary);
  word-break: break-word;
}

.finding-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
}

.btn-finding-nav {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 10px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: var(--transition-fast);
}

.btn-finding-nav:hover {
  border-color: var(--accent);
  color: var(--accent-light);
  background: var(--accent-subtle);
}
</style>
