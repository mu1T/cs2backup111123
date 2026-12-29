<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import SvgIcon from './SvgIcon.vue'
import BindingLogicCard from './BindingLogicCard.vue'
import type { SemanticDiffReport } from '../types'
import {
  describeConfigSource,
  formatBindKeyLabel,
  translateBindAction,
} from '../utils/configOverview'
import {
  buildRightDiffConsoleCommandList,
  describeConvarChinese,
  formatSemanticStatusBadge,
  shouldIncludeBindingRow,
  shouldIncludeConvarRow,
  shouldIncludeLaunchRow,
} from '../utils/semanticDiff'

const props = withDefaults(
  defineProps<{
    report: SemanticDiffReport | null
    loading?: boolean
    error?: string
    leftTitle?: string
    rightTitle?: string
    emptyHint?: string
  }>(),
  {
    loading: false,
    error: '',
    leftTitle: '',
    rightTitle: '',
    emptyHint: '暂无对比数据',
  },
)

// 默认仅看差异，可一键切换显示全部
const onlyChanged = ref(true)
const searchQuery = ref('')
const copiedCount = ref(0)
let copiedTimer: number | undefined

onUnmounted(() => {
  if (copiedTimer) window.clearTimeout(copiedTimer)
})

const isCrossAccount = computed(() => props.report?.mode === 'cross_account')
const isSnapshotMode = computed(
  () => props.report?.mode === 'snapshot_live' || props.report?.mode === 'snapshot_pair',
)

const resolvedLeftTitle = computed(() => props.leftTitle || props.report?.left_label || '左侧')
const resolvedRightTitle = computed(() => props.rightTitle || props.report?.right_label || '右侧')

const rightCommands = computed(() => buildRightDiffConsoleCommandList(props.report))

const copyRightCommands = async () => {
  if (rightCommands.value.length === 0) return
  const payload = rightCommands.value.join('\n')
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(payload)
    }
    copiedCount.value = rightCommands.value.length
    if (copiedTimer) window.clearTimeout(copiedTimer)
    copiedTimer = window.setTimeout(() => {
      copiedCount.value = 0
    }, 2000)
  } catch {
    // 剪贴板受限时静默降级
  }
}

const filteredLaunchOptions = computed(() => {
  if (!isCrossAccount.value || !props.report) return []
  const q = searchQuery.value.trim().toLowerCase()
  return (props.report.launch_options ?? []).filter((item) => {
    if (!shouldIncludeLaunchRow(item, onlyChanged.value)) return false
    if (!q) return true
    return (
      item.key.toLowerCase().includes(q) ||
      item.left_value.toLowerCase().includes(q) ||
      item.right_value.toLowerCase().includes(q)
    )
  })
})

const filteredConvars = computed(() => {
  if (!props.report) return []
  const q = searchQuery.value.trim().toLowerCase()
  return (props.report.convars ?? [])
    .filter((item) => shouldIncludeConvarRow(item, onlyChanged.value))
    .map((item) => {
      const desc = describeConvarChinese(item.name)
      const leftBadge = item.left_source
        ? describeConfigSource(item.left_source, item.left_source_file)
        : null
      const rightBadge = item.right_source
        ? describeConfigSource(item.right_source, item.right_source_file)
        : null
      const statusMeta = formatSemanticStatusBadge(item.status, item.underlying_vcfg_differs)
      return { item, desc, leftBadge, rightBadge, statusMeta }
    })
    .filter(({ item, desc }) => {
      if (!q) return true
      return (
        item.name.toLowerCase().includes(q) ||
        desc.toLowerCase().includes(q) ||
        item.left_value.toLowerCase().includes(q) ||
        item.right_value.toLowerCase().includes(q)
      )
    })
})

const filteredBindings = computed(() => {
  if (!props.report) return []
  const q = searchQuery.value.trim().toLowerCase()
  const leftAliases = props.report.left_aliases ?? {}
  const rightAliases = props.report.right_aliases ?? {}

  return (props.report.bindings ?? [])
    .filter((item) => shouldIncludeBindingRow(item, onlyChanged.value))
    .map((item) => {
      const keyDisplay = formatBindKeyLabel(item.raw_key || item.key)
      const leftTrans = item.left_action
        ? translateBindAction(item.left_action, leftAliases)
        : null
      const rightTrans = item.right_action
        ? translateBindAction(item.right_action, rightAliases)
        : null
      const leftBadge = item.left_source
        ? describeConfigSource(item.left_source, item.left_source_file)
        : null
      const rightBadge = item.right_source
        ? describeConfigSource(item.right_source, item.right_source_file)
        : null
      const statusMeta = formatSemanticStatusBadge(item.status, item.underlying_vcfg_differs)
      return { item, keyDisplay, leftTrans, rightTrans, leftBadge, rightBadge, statusMeta }
    })
    .filter(({ item, keyDisplay, leftTrans, rightTrans }) => {
      if (!q) return true
      return (
        item.key.toLowerCase().includes(q) ||
        item.raw_key.toLowerCase().includes(q) ||
        keyDisplay.label.toLowerCase().includes(q) ||
        item.left_action.toLowerCase().includes(q) ||
        item.right_action.toLowerCase().includes(q) ||
        (leftTrans?.label.toLowerCase().includes(q) ?? false) ||
        (rightTrans?.label.toLowerCase().includes(q) ?? false) ||
        (item.left_logic?.summary.toLowerCase().includes(q) ?? false) ||
        (item.right_logic?.summary.toLowerCase().includes(q) ?? false) ||
        (item.left_logic?.convar?.toLowerCase().includes(q) ?? false) ||
        (item.right_logic?.convar?.toLowerCase().includes(q) ?? false)
      )
    })
})

const hasAnyVisibleRow = computed(
  () =>
    filteredLaunchOptions.value.length > 0 ||
    filteredConvars.value.length > 0 ||
    filteredBindings.value.length > 0,
)

function formatLaunchValue(value: string, present: boolean): string {
  if (!present) return '—'
  return value || '已启用'
}
</script>

<template>
  <div class="semantic-diff-panel">
    <div v-if="loading" class="semantic-state-box">
      <span class="state-text">正在比对两份配置…</span>
    </div>

    <div v-else-if="error" class="semantic-state-box error">
      <SvgIcon name="alert-triangle" :size="15" />
      <span>配置对比失败：{{ error }}</span>
    </div>

    <div v-else-if="!report" class="semantic-state-box">
      <span class="state-text">{{ emptyHint }}</span>
    </div>

    <template v-else>
      <!-- Snapshot autoexec.cfg reminder banner -->
      <div
        v-if="isSnapshotMode && report.autoexec_notice"
        data-testid="snapshot-autoexec-notice"
        class="semantic-banner"
        :class="report.live_autoexec_exists ? 'banner-warning' : 'banner-info'"
      >
        <SvgIcon :name="report.live_autoexec_exists ? 'alert-triangle' : 'info'" :size="14" />
        <span>{{ report.autoexec_notice }}</span>
      </div>

      <!-- Cross-account shared autoexec.cfg summary banner -->
      <div
        v-if="isCrossAccount && report.summary.shared_autoexec_overrides > 0"
        data-testid="shared-autoexec-banner"
        class="semantic-banner banner-info"
      >
        <SvgIcon name="info" :size="14" />
        <span>
          两号共用 <code>autoexec.cfg</code>，已把
          <strong>{{ report.summary.shared_autoexec_overrides }}</strong> 项盖成了一样的值
          <template v-if="report.summary.underlying_vcfg_diff_count > 0">
            （其中 <strong>{{ report.summary.underlying_vcfg_diff_count }}</strong> 项原账号配置其实不同，已在下面标出）
          </template>
        </span>
      </div>

      <!-- Toolbar: filter toggle, search, summary stats, copy right-side console commands -->
      <div class="semantic-toolbar">
        <div class="toolbar-left">
          <button
            type="button"
            data-testid="toggle-only-changed"
            class="btn-filter-toggle"
            :class="{ active: onlyChanged }"
            @click="onlyChanged = !onlyChanged"
          >
            <SvgIcon :name="onlyChanged ? 'eye' : 'list'" :size="13" />
            <span>{{ onlyChanged ? '仅看差异' : '显示全部' }}</span>
          </button>

          <div class="semantic-search-wrap">
            <SvgIcon name="search" :size="12" class="search-icon" />
            <input
              v-model="searchQuery"
              type="text"
              class="semantic-search-input"
              placeholder="搜索参数、中文说明或按键…"
            />
          </div>

          <div class="summary-pills">
            <span class="summary-pill">参数差异 {{ report.summary.convar_changed }}</span>
            <span class="summary-pill">按键差异 {{ report.summary.binding_changed }}</span>
            <span v-if="isCrossAccount" class="summary-pill">
              启动项差异 {{ report.summary.launch_option_changed }}
            </span>
          </div>
        </div>

        <button
          type="button"
          data-testid="btn-copy-right-commands"
          class="btn-copy-all"
          :disabled="rightCommands.length === 0"
          :title="rightCommands.length > 0 ? `把右侧的 ${rightCommands.length} 条差异复制为控制台指令` : '右侧没有可复制的差异'"
          @click="copyRightCommands"
        >
          <SvgIcon :name="copiedCount > 0 ? 'check' : 'copy'" :size="13" />
          <span v-if="copiedCount > 0">已复制 {{ copiedCount }} 条指令</span>
          <span v-else>复制右侧差异指令</span>
        </button>
      </div>

      <!-- Empty / Identical notice -->
      <div v-if="!hasAnyVisibleRow" class="semantic-empty-box">
        <SvgIcon name="check" :size="24" class="empty-check-icon" />
        <p v-if="searchQuery.trim()">没找到匹配「{{ searchQuery.trim() }}」的项目。</p>
        <template v-else-if="onlyChanged">
          <p>两边配置完全一样，没有差异。</p>
          <button type="button" class="btn-show-all-inline" @click="onlyChanged = false">
            查看全部 {{ report.summary.convar_total + report.summary.binding_total }} 项
          </button>
        </template>
        <p v-else>{{ emptyHint }}</p>
      </div>

      <div v-else class="semantic-groups">
        <!-- Group 1: Launch Options (Cross-Account only) -->
        <section v-if="isCrossAccount && filteredLaunchOptions.length > 0" class="semantic-group" data-testid="group-launch-options">
          <header class="group-header">
            <div class="group-title-wrap">
              <SvgIcon name="terminal" :size="13" />
              <h4>启动项</h4>
              <span class="group-count">{{ filteredLaunchOptions.length }}</span>
            </div>
          </header>
          <div class="semantic-table-wrap">
            <table class="semantic-table">
              <thead>
                <tr>
                  <th class="col-name">启动项</th>
                  <th class="col-side">{{ resolvedLeftTitle }}</th>
                  <th class="col-side">{{ resolvedRightTitle }}</th>
                  <th class="col-status">状态</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in filteredLaunchOptions"
                  :key="item.key"
                  :class="`row-${item.status}`"
                >
                  <td class="col-name mono-font">
                    <span class="param-name">{{ item.key }}</span>
                  </td>
                  <td class="col-side mono-font">
                    {{ formatLaunchValue(item.left_value, item.status !== 'added') }}
                  </td>
                  <td class="col-side mono-font">
                    {{ formatLaunchValue(item.right_value, item.status !== 'removed') }}
                  </td>
                  <td class="col-status">
                    <span class="status-badge" :class="`status-${formatSemanticStatusBadge(item.status).tone}`">
                      {{ formatSemanticStatusBadge(item.status).label }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Group 2: ConVars -->
        <section v-if="filteredConvars.length > 0" class="semantic-group" data-testid="group-convars">
          <header class="group-header">
            <div class="group-title-wrap">
              <SvgIcon name="sliders" :size="13" />
              <h4>游戏参数</h4>
              <span class="group-count">{{ filteredConvars.length }}</span>
            </div>
          </header>
          <div class="semantic-table-wrap">
            <table class="semantic-table">
              <thead>
                <tr>
                  <th class="col-name">参数 / 说明</th>
                  <th class="col-side">{{ resolvedLeftTitle }}</th>
                  <th class="col-side">{{ resolvedRightTitle }}</th>
                  <th class="col-status">状态</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="row in filteredConvars"
                  :key="row.item.name"
                  :class="[
                    `row-${row.item.status}`,
                    { 'row-shared-override': row.item.shared_autoexec_override },
                  ]"
                >
                  <td class="col-name">
                    <div class="name-line">
                      <span class="param-name mono-font">{{ row.item.name }}</span>
                      <span
                        v-if="row.item.shared_autoexec_override"
                        class="shared-autoexec-pill"
                        title="两个账号都被 autoexec.cfg 覆盖成了相同的值"
                      >
                        共用 autoexec 覆盖
                      </span>
                    </div>
                    <div v-if="row.desc" class="param-desc">{{ row.desc }}</div>
                  </td>
                  <td class="col-side">
                    <div class="val-line">
                      <span class="val-text mono-font">
                        {{ row.item.status === 'added' ? '—' : (row.item.left_value || '""') }}
                      </span>
                      <span
                        v-if="row.leftBadge"
                        class="source-badge"
                        :class="`tone-${row.leftBadge.tone}`"
                        :title="row.leftBadge.tooltip"
                      >
                        {{ row.leftBadge.shortLabel }}
                      </span>
                    </div>
                    <div
                      v-if="row.item.shared_autoexec_override && row.item.underlying_vcfg_differs"
                      class="underlying-vcfg-note mono-font"
                    >
                      账号原值: {{ row.item.left_vcfg_value || '未设置' }}
                    </div>
                  </td>
                  <td class="col-side">
                    <div class="val-line">
                      <span class="val-text mono-font">
                        {{ row.item.status === 'removed' ? '—' : (row.item.right_value || '""') }}
                      </span>
                      <span
                        v-if="row.rightBadge"
                        class="source-badge"
                        :class="`tone-${row.rightBadge.tone}`"
                        :title="row.rightBadge.tooltip"
                      >
                        {{ row.rightBadge.shortLabel }}
                      </span>
                    </div>
                    <div
                      v-if="row.item.shared_autoexec_override && row.item.underlying_vcfg_differs"
                      class="underlying-vcfg-note mono-font"
                    >
                      账号原值: {{ row.item.right_vcfg_value || '未设置' }}
                    </div>
                  </td>
                  <td class="col-status">
                    <span class="status-badge" :class="`status-${row.statusMeta.tone}`">
                      {{ row.statusMeta.label }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Group 3: Key Bindings -->
        <section v-if="filteredBindings.length > 0" class="semantic-group" data-testid="group-bindings">
          <header class="group-header">
            <div class="group-title-wrap">
              <SvgIcon name="key" :size="13" />
              <h4>按键绑定</h4>
              <span class="group-count">{{ filteredBindings.length }}</span>
            </div>
          </header>
          <div class="semantic-table-wrap">
            <table class="semantic-table">
              <thead>
                <tr>
                  <th class="col-name">按键</th>
                  <th class="col-side">{{ resolvedLeftTitle }}</th>
                  <th class="col-side">{{ resolvedRightTitle }}</th>
                  <th class="col-status">状态</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="row in filteredBindings"
                  :key="row.item.key"
                  :class="[
                    `row-${row.item.status}`,
                    { 'row-shared-override': row.item.shared_autoexec_override },
                  ]"
                >
                  <td class="col-name">
                    <div class="name-line">
                      <kbd class="keycap">{{ row.keyDisplay.label }}</kbd>
                      <span v-if="row.keyDisplay.changed" class="raw-key-hint mono-font">
                        {{ row.keyDisplay.rawKey }}
                      </span>
                      <span
                        v-if="row.item.shared_autoexec_override"
                        class="shared-autoexec-pill"
                        title="两个账号都被 autoexec.cfg 覆盖成了相同绑定"
                      >
                        共用 autoexec 覆盖
                      </span>
                    </div>
                  </td>
                  <td class="col-side">
                    <template v-if="row.item.status === 'added'">
                      <span class="val-muted">—</span>
                    </template>
                    <template v-else>
                      <div class="val-line">
                        <span class="val-text mono-font" :class="{ 'is-unbound': row.item.left_is_unbound }">
                          {{ row.item.left_is_unbound ? '已解绑' : row.item.left_action }}
                        </span>
                        <span
                          v-if="row.leftBadge"
                          class="source-badge"
                          :class="`tone-${row.leftBadge.tone}`"
                          :title="row.leftBadge.tooltip"
                        >
                          {{ row.leftBadge.shortLabel }}
                        </span>
                      </div>
                      <div v-if="row.leftTrans?.label" class="param-desc">
                        {{ row.leftTrans.label }}
                      </div>
                      <BindingLogicCard
                        v-if="row.item.left_logic"
                        :logic="row.item.left_logic"
                        compact
                      />
                      <div
                        v-if="row.item.shared_autoexec_override && row.item.underlying_vcfg_differs"
                        class="underlying-vcfg-note mono-font"
                      >
                        账号原值: {{ row.item.left_vcfg_action || '未绑定' }}
                      </div>
                    </template>
                  </td>
                  <td class="col-side">
                    <template v-if="row.item.status === 'removed'">
                      <span class="val-muted">—</span>
                    </template>
                    <template v-else>
                      <div class="val-line">
                        <span class="val-text mono-font" :class="{ 'is-unbound': row.item.right_is_unbound }">
                          {{ row.item.right_is_unbound ? '已解绑' : row.item.right_action }}
                        </span>
                        <span
                          v-if="row.rightBadge"
                          class="source-badge"
                          :class="`tone-${row.rightBadge.tone}`"
                          :title="row.rightBadge.tooltip"
                        >
                          {{ row.rightBadge.shortLabel }}
                        </span>
                      </div>
                      <div v-if="row.rightTrans?.label" class="param-desc">
                        {{ row.rightTrans.label }}
                      </div>
                      <BindingLogicCard
                        v-if="row.item.right_logic"
                        :logic="row.item.right_logic"
                        compact
                      />
                      <div
                        v-if="row.item.shared_autoexec_override && row.item.underlying_vcfg_differs"
                        class="underlying-vcfg-note mono-font"
                      >
                        账号原值: {{ row.item.right_vcfg_action || '未绑定' }}
                      </div>
                    </template>
                  </td>
                  <td class="col-status">
                    <span class="status-badge" :class="`status-${row.statusMeta.tone}`">
                      {{ row.statusMeta.label }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </template>
  </div>
</template>

<style scoped>
.semantic-diff-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
}

.semantic-state-box {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 28px 16px;
  border-radius: var(--radius-card);
  border: 1px solid var(--border-color);
  background: var(--bg-surface-alt);
  color: var(--color-text-secondary);
  font-size: 13px;
}

.semantic-state-box.error {
  color: var(--level-error);
  border-color: var(--status-error-stroke);
  background: var(--status-error-fill);
}

.semantic-banner {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  font-size: 12px;
  line-height: 1.45;
}

.semantic-banner code {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 1px 4px;
  border-radius: var(--radius-control);
  background: var(--surface-4);
}

.banner-warning {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.banner-info {
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
}

.semantic-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.toolbar-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  flex: 1;
  min-width: 0;
}

.btn-filter-toggle {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: var(--control-height-sm);
  padding: 0 10px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-filter-toggle:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
  color: var(--color-text);
}

.btn-filter-toggle.active {
  background: var(--accent-subtle);
  border-color: var(--tone-info-stroke);
  color: var(--accent-light);
}

.semantic-search-wrap {
  position: relative;
  display: flex;
  align-items: center;
  width: 210px;
}

.search-icon {
  position: absolute;
  left: 8px;
  color: var(--color-text-muted);
  pointer-events: none;
}

.semantic-search-input {
  width: 100%;
  height: var(--control-height-sm);
  padding: 0 8px 0 26px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12px;
  outline: none;
}

.semantic-search-input:focus {
  border-color: var(--border-active);
}

.summary-pills {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.summary-pill {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  color: var(--color-text-secondary);
}

.btn-copy-all {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: var(--control-height-sm);
  padding: 0 11px;
  border-radius: var(--radius-control);
  border: 1px solid var(--tone-info-stroke);
  background: var(--accent-subtle);
  color: var(--accent-light);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
  white-space: nowrap;
}

.btn-copy-all:hover:not(:disabled) {
  background: var(--accent-subtle-hover);
  border-color: var(--border-active);
}

.btn-copy-all:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.semantic-empty-box {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 16px;
  border-radius: var(--radius-card);
  border: 1px solid var(--border-color);
  background: var(--bg-surface-alt);
  color: var(--color-text-secondary);
  font-size: 13px;
}

.empty-check-icon {
  color: var(--level-success);
}

.btn-show-all-inline {
  padding: 4px 12px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12px;
  cursor: pointer;
}

.btn-show-all-inline:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

.semantic-groups {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.semantic-group {
  border: 1px solid var(--border-color);
  border-radius: var(--radius-card);
  background: var(--bg-card);
  overflow: hidden;
}

.group-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 7px 12px;
  background: var(--surface-2);
  border-bottom: 1px solid var(--divider);
}

.group-title-wrap {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--color-text);
}

.group-title-wrap h4 {
  margin: 0;
  font-size: 12.5px;
  font-weight: 600;
}

.group-count {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--surface-4);
  color: var(--color-text-secondary);
}

.semantic-table-wrap {
  overflow-x: auto;
}

.semantic-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
  table-layout: fixed;
}

.semantic-table th {
  text-align: left;
  padding: 6px 10px;
  font-weight: 500;
  font-size: 11.5px;
  color: var(--color-text-muted);
  border-bottom: 1px solid var(--divider);
  background: var(--surface-1);
}

.semantic-table td {
  padding: 7px 10px;
  vertical-align: top;
  border-bottom: 1px solid var(--stroke-1);
  word-break: break-word;
}

.semantic-table tbody tr:last-child td {
  border-bottom: none;
}

.col-name {
  width: 28%;
}

.col-side {
  width: 30%;
}

.col-status {
  width: 12%;
  text-align: right;
}

.semantic-table th.col-status {
  text-align: right;
}

.row-added {
  background: var(--status-success-fill);
}

.row-removed {
  background: var(--status-error-fill);
}

.row-modified {
  background: var(--status-warning-fill);
}

.row-shared-override {
  background: var(--tone-info-weak);
}

.name-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
}

.param-name {
  color: var(--color-text);
  font-weight: 500;
}

.param-desc {
  margin-top: 2px;
  font-size: 11px;
  color: var(--color-text-muted);
  line-height: 1.35;
}

.val-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
}

.val-text {
  color: var(--color-text);
}

.val-text.is-unbound {
  color: var(--level-error);
  font-style: italic;
}

.val-muted {
  color: var(--color-text-muted);
}

.underlying-vcfg-note {
  margin-top: 3px;
  font-size: 11px;
  color: var(--level-warning);
}

.shared-autoexec-pill {
  display: inline-flex;
  align-items: center;
  padding: 1px 5px;
  border-radius: var(--radius-control);
  font-size: 10.5px;
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
}

.keycap {
  display: inline-block;
  padding: 1px 6px;
  border-radius: var(--radius-control);
  border: 1px solid var(--stroke-3);
  background: var(--surface-3);
  color: var(--color-text);
  font-family: inherit;
  font-size: 11.5px;
  font-weight: 600;
}

.raw-key-hint {
  font-size: 11px;
  color: var(--color-text-muted);
}

.source-badge {
  display: inline-flex;
  align-items: center;
  padding: 1px 5px;
  border-radius: var(--radius-control);
  font-size: 10.5px;
  line-height: 1.3;
  white-space: nowrap;
  background: var(--surface-2);
  color: var(--color-text-muted);
  border: 1px solid var(--stroke-1);
}

.source-badge.tone-autoexec {
  background: var(--status-success-fill);
  color: var(--level-success);
  border-color: var(--status-success-stroke);
}

.source-badge.tone-launch {
  background: var(--tone-info-weak);
  color: var(--accent-light);
  border-color: var(--tone-info-stroke);
}

.source-badge.tone-user,
.source-badge.tone-machine,
.source-badge.tone-default {
  background: var(--surface-2);
  color: var(--color-text-muted);
  border-color: var(--stroke-1);
}

.status-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 6px;
  border-radius: var(--radius-control);
  font-size: 10.5px;
  font-weight: 500;
  white-space: nowrap;
}

.status-badge.status-added {
  background: var(--status-success-fill);
  color: var(--level-success);
  border: 1px solid var(--status-success-stroke);
}

.status-badge.status-removed {
  background: var(--status-error-fill);
  color: var(--level-error);
  border: 1px solid var(--status-error-stroke);
}

.status-badge.status-modified {
  background: var(--status-warning-fill);
  color: var(--level-warning);
  border: 1px solid var(--status-warning-stroke);
}

.status-badge.status-masked {
  background: var(--tone-info-weak);
  color: var(--accent-light);
  border: 1px solid var(--tone-info-stroke);
}

.status-badge.status-same {
  background: var(--surface-3);
  color: var(--color-text-muted);
  border: 1px solid var(--stroke-1);
}

.mono-font {
  font-family: var(--font-mono);
}
</style>
