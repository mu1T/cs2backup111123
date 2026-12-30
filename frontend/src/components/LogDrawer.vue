<script setup lang="ts">
import { ref, computed, watch, nextTick } from 'vue'
import type { LogChange, LogEntry } from '../types'
import SvgIcon from './SvgIcon.vue'

const props = defineProps<{
  logs: LogEntry[]
}>()

const emit = defineEmits<{
  (e: 'clear'): void
  (e: 'export-diagnostics'): void
}>()

const EXPAND_KEY = 'cs2_log_drawer_expanded'
const TALL_KEY = 'cs2_log_drawer_tall'

// 默认收起：日志抽屉固定占位会挤压主工作台，首屏应优先保证卡片完整可见
const isExpanded = ref(localStorage.getItem(EXPAND_KEY) === '1')
const isTall = ref(localStorage.getItem(TALL_KEY) === '1')
const logContainerRef = ref<HTMLElement | null>(null)

const filterMode = ref<'all' | 'changes' | 'issues'>('all')
const searchText = ref('')
const expandedRows = ref<Record<number, boolean>>({})

const CATEGORY_LABELS: Record<string, string> = {
  crosshair: '准星',
  viewmodel: '持枪',
  video: '画质',
  launch_options: '启动项',
  config_editor: '编辑器',
  backup: '备份',
  restore: '还原',
  steam: '账号',
  lan: '局域网',
  keybind: '改键',
  script: '脚本',
  convar: '常用参数',
  doctor_fix: '配置修复',
}

const ACTION_LABELS: Record<string, string> = {
  replace: '替换',
  add: '新增',
  remove: '移除',
  comment: '注释',
  restore: '还原',
  skip: '跳过',
  set: '设置',
}

const categoryLabel = (category?: string): string => {
  if (!category) return ''
  return CATEGORY_LABELS[category] || category
}

const actionLabel = (action: string): string => {
  return ACTION_LABELS[action] || action
}

const shortTarget = (target?: string): string => {
  if (!target) return ''
  const norm = target.replace(/\\/g, '/')
  const parts = norm.split('/')
  if (parts.length <= 2) return norm
  return `.../${parts.slice(-2).join('/')}`
}

const toggleExpand = () => {
  isExpanded.value = !isExpanded.value
  localStorage.setItem(EXPAND_KEY, isExpanded.value ? '1' : '0')
  if (isExpanded.value) {
    scrollToBottom()
  }
}

const toggleTall = () => {
  if (!isExpanded.value) {
    isExpanded.value = true
    localStorage.setItem(EXPAND_KEY, '1')
  }
  isTall.value = !isTall.value
  localStorage.setItem(TALL_KEY, isTall.value ? '1' : '0')
  scrollToBottom()
}

const isRowExpanded = (id: number): boolean => {
  return Boolean(expandedRows.value[id])
}

const toggleRowDetails = (id: number) => {
  expandedRows.value = {
    ...expandedRows.value,
    [id]: !expandedRows.value[id],
  }
}

const scrollToBottom = () => {
  nextTick(() => {
    if (logContainerRef.value) {
      logContainerRef.value.scrollTop = logContainerRef.value.scrollHeight
    }
  })
}

const filteredLogs = computed(() => {
  const kw = searchText.value.trim().toLowerCase()
  return props.logs.filter((entry) => {
    if (filterMode.value === 'changes' && (!entry.changes || entry.changes.length === 0)) {
      return false
    }
    if (filterMode.value === 'issues' && entry.level !== 'warning' && entry.level !== 'error') {
      return false
    }
    if (!kw) return true

    if (
      entry.message.toLowerCase().includes(kw) ||
      (entry.target && entry.target.toLowerCase().includes(kw)) ||
      (entry.category && categoryLabel(entry.category).toLowerCase().includes(kw))
    ) {
      return true
    }
    if (entry.changes && entry.changes.length > 0) {
      return entry.changes.some(
        (c) =>
          c.key.toLowerCase().includes(kw) ||
          (c.old_value && c.old_value.toLowerCase().includes(kw)) ||
          (c.new_value && c.new_value.toLowerCase().includes(kw)) ||
          (c.note && c.note.toLowerCase().includes(kw))
      )
    }
    return false
  })
})

const formatChangeLine = (c: LogChange): string => {
  const act = actionLabel(c.action)
  let valPart = ''
  if (c.old_value !== undefined && c.old_value !== '' && c.new_value !== undefined && c.new_value !== '') {
    valPart = `: ${c.old_value} -> ${c.new_value}`
  } else if (c.new_value !== undefined && c.new_value !== '') {
    valPart = `: ${c.new_value}`
  } else if (c.old_value !== undefined && c.old_value !== '') {
    valPart = `: ${c.old_value}`
  }
  const notePart = c.note ? ` (${c.note})` : ''
  return `  - [${act}] ${c.key}${valPart}${notePart}`
}

const isCopied = ref(false)

const handleCopyAllLogs = async () => {
  const source = filteredLogs.value
  if (source.length === 0) return
  const fullText = source
    .map((e) => {
      const cat = e.category ? ` [${categoryLabel(e.category)}]` : ''
      const tgt = e.target ? ` (${e.target})` : ''
      const head = `[${e.timestamp}] [${e.level.toUpperCase()}]${cat}${tgt} ${e.message}`
      if (!e.changes || e.changes.length === 0) return head
      const detailLines = e.changes.map(formatChangeLine)
      if (e.truncated_count && e.truncated_count > 0) {
        detailLines.push(`  ... 另有 ${e.truncated_count} 项未展示`)
      }
      return [head, ...detailLines].join('\n')
    })
    .join('\n')
  try {
    await navigator.clipboard.writeText(fullText)
    isCopied.value = true
    setTimeout(() => {
      isCopied.value = false
    }, 1800)
  } catch (err) {
    console.warn('Failed to copy logs to clipboard:', err)
  }
}

watch(
  () => props.logs.length,
  (newLen, oldLen) => {
    if (newLen > (oldLen || 0) && newLen > 0) {
      const latest = props.logs[newLen - 1]
      if (latest?.changes && latest.changes.length > 0 && latest.changes.length <= 12) {
        expandedRows.value = {
          ...expandedRows.value,
          [latest.id]: true,
        }
      }
    }
    if (isExpanded.value) {
      scrollToBottom()
    }
  }
)
</script>

<template>
  <aside class="log-drawer" :class="{ collapsed: !isExpanded, tall: isExpanded && isTall }">
    <!-- Drawer Header -->
    <div class="drawer-header" @click.self="toggleExpand">
      <div class="header-left" @click="toggleExpand">
        <SvgIcon name="terminal" :size="14" class="drawer-icon" />
        <h3 class="drawer-title">运行日志</h3>
        <span class="log-count-pill">
          <template v-if="filteredLogs.length !== logs.length">
            {{ filteredLogs.length }} / {{ logs.length }} 条
          </template>
          <template v-else>{{ logs.length }} 条</template>
        </span>
      </div>

      <div v-if="isExpanded" class="header-filters" @click.stop>
        <div class="filter-tabs" role="tablist" aria-label="日志筛选">
          <button
            class="filter-tab"
            :class="{ active: filterMode === 'all' }"
            @click="filterMode = 'all'"
          >
            全部
          </button>
          <button
            class="filter-tab"
            :class="{ active: filterMode === 'changes' }"
            @click="filterMode = 'changes'"
          >
            配置变更
          </button>
          <button
            class="filter-tab"
            :class="{ active: filterMode === 'issues' }"
            @click="filterMode = 'issues'"
          >
            警告/错误
          </button>
        </div>

        <div class="search-box">
          <SvgIcon name="search" :size="12" class="search-icon" />
          <input
            v-model="searchText"
            type="text"
            class="search-input"
            placeholder="搜日志或文件…"
            aria-label="过滤运行日志"
          />
          <button
            v-if="searchText"
            class="search-clear"
            title="清除过滤"
            @click="searchText = ''"
          >
            <SvgIcon name="x" :size="11" />
          </button>
        </div>
      </div>

      <div class="header-actions">
        <button
          v-if="isExpanded"
          class="action-btn height-btn"
          :title="isTall ? '恢复标准高度' : '加高日志面板'"
          @click.stop="toggleTall"
        >
          <SvgIcon :name="isTall ? 'chevron-down' : 'chevron-up'" :size="12" />
          <span>{{ isTall ? '标准' : '加高' }}</span>
        </button>

        <button
          class="action-btn copy-btn"
          :title="isCopied ? '已复制！' : '复制当前筛选日志（含参数变更明细）'"
          :disabled="filteredLogs.length === 0"
          @click.stop="handleCopyAllLogs"
        >
          <SvgIcon :name="isCopied ? 'check' : 'copy'" :size="13" />
          <span>{{ isCopied ? '已复制' : '复制' }}</span>
        </button>

        <button
          class="action-btn"
          title="导出脱敏诊断包（含滚动落盘日志与脱敏配置清单）"
          data-testid="log-export-diagnostics"
          @click.stop="emit('export-diagnostics')"
        >
          <SvgIcon name="archive" :size="13" />
          <span>诊断包</span>
        </button>

        <button
          class="action-btn clear-btn"
          title="清空运行日志"
          @click.stop="emit('clear')"
        >
          <SvgIcon name="trash" :size="13" />
          <span>清空</span>
        </button>

        <button
          class="action-btn toggle-btn"
          :title="isExpanded ? '收起日志' : '展开日志'"
          @click.stop="toggleExpand"
        >
          <span class="toggle-text">{{ isExpanded ? '收起' : '展开' }}</span>
          <SvgIcon :name="isExpanded ? 'chevron-down' : 'chevron-up'" :size="12" />
        </button>
      </div>
    </div>

    <!-- Drawer Body -->
    <div v-show="isExpanded" ref="logContainerRef" class="drawer-body">
      <div v-if="logs.length === 0" class="empty-logs">
        <span>暂无日志输出</span>
      </div>
      <div v-else-if="filteredLogs.length === 0" class="empty-logs">
        <span>没有符合当前过滤条件的日志</span>
      </div>

      <div v-else class="log-list">
        <div
          v-for="entry in filteredLogs"
          :key="entry.id"
          class="log-entry-block"
          :class="`level-${entry.level}`"
        >
          <div class="log-row">
            <span class="log-time font-mono">[{{ entry.timestamp }}]</span>
            <span class="log-level" :class="`badge-${entry.level}`">
              {{ entry.level.toUpperCase() }}
            </span>
            <span v-if="entry.category" class="log-category">
              {{ categoryLabel(entry.category) }}
            </span>
            <span v-if="entry.target" class="log-target font-mono" :title="entry.target">
              {{ shortTarget(entry.target) }}
            </span>
            <span class="log-message">{{ entry.message }}</span>
            <button
              v-if="entry.changes && entry.changes.length > 0"
              class="detail-toggle-btn"
              :title="isRowExpanded(entry.id) ? '收起变更明细' : '展开参数变更明细'"
              @click="toggleRowDetails(entry.id)"
            >
              <SvgIcon :name="isRowExpanded(entry.id) ? 'chevron-down' : 'chevron-right'" :size="11" />
              <span>明细 {{ entry.changes.length }} 项</span>
            </button>
          </div>

          <div
            v-if="entry.changes && entry.changes.length > 0 && isRowExpanded(entry.id)"
            class="log-details"
          >
            <div
              v-for="(c, idx) in entry.changes"
              :key="`${entry.id}-${idx}`"
              class="change-row"
            >
              <span class="change-action" :class="`act-${c.action}`">
                {{ actionLabel(c.action) }}
              </span>
              <span class="change-key font-mono">{{ c.key }}</span>
              <span
                v-if="c.old_value !== undefined && c.old_value !== '' && c.new_value !== undefined && c.new_value !== ''"
                class="change-values font-mono"
              >
                <span class="val-old">{{ c.old_value }}</span>
                <span class="val-arrow">-&gt;</span>
                <span class="val-new">{{ c.new_value }}</span>
              </span>
              <span
                v-else-if="c.new_value !== undefined && c.new_value !== ''"
                class="change-values font-mono"
              >
                <span class="val-new">{{ c.new_value }}</span>
              </span>
              <span
                v-else-if="c.old_value !== undefined && c.old_value !== ''"
                class="change-values font-mono"
              >
                <span class="val-old">{{ c.old_value }}</span>
              </span>
              <span v-if="c.note" class="change-note">{{ c.note }}</span>
            </div>
            <div v-if="entry.truncated_count && entry.truncated_count > 0" class="change-truncated">
              另有 {{ entry.truncated_count }} 项变更未在此展示，可在差异对比中查看完整内容。
            </div>
          </div>
        </div>
      </div>
    </div>
  </aside>
</template>

<style scoped>
.log-drawer {
  display: flex;
  flex-direction: column;
  background-color: var(--bg-app-alt);
  border-top: 1px solid var(--border-color);
  transition: height var(--duration-normal) var(--ease-standard);
  height: 184px;
  flex-shrink: 0;
  z-index: 20;
}

.log-drawer.tall {
  height: 320px;
}

.log-drawer.collapsed {
  height: 34px;
}

.drawer-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  height: 34px;
  padding: 0 16px;
  background-color: transparent;
  border-bottom: 1px solid var(--border-color);
  user-select: none;
  cursor: pointer;
  flex-shrink: 0;
}

.log-drawer.collapsed .drawer-header {
  border-bottom-color: transparent;
}

.drawer-header:hover {
  background-color: var(--bg-card-hover);
}

.header-left {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  flex-shrink: 0;
}

.drawer-icon {
  color: var(--accent);
}

.drawer-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  letter-spacing: 0.3px;
}

.log-count-pill {
  font-size: 12px;
  color: var(--color-text-muted);
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  padding: 1px 7px;
  border-radius: var(--radius-sm);
  font-family: var(--font-mono);
}

.header-filters {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  max-width: 520px;
}

.filter-tabs {
  display: inline-flex;
  align-items: center;
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-sm);
  padding: 1px;
  flex-shrink: 0;
}

.filter-tab {
  height: 22px;
  padding: 0 8px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
  transition: all 0.12s ease;
}

.filter-tab:hover {
  color: var(--color-text);
}

.filter-tab.active {
  background-color: var(--accent-subtle);
  color: var(--accent);
  font-weight: 600;
}

.search-box {
  position: relative;
  display: flex;
  align-items: center;
  flex: 1;
  min-width: 140px;
}

.search-icon {
  position: absolute;
  left: 7px;
  color: var(--color-text-muted);
}

.search-input {
  width: 100%;
  height: 24px;
  padding: 0 22px 0 24px;
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-sm);
  color: var(--color-text);
  font-size: 12px;
  outline: none;
}

.search-input:focus {
  border-color: var(--accent);
}

.search-clear {
  position: absolute;
  right: 4px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border: none;
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.search-clear:hover {
  color: var(--color-text);
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.action-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 26px;
  padding: 0 8px;
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: all 0.15s ease;
}

.action-btn:hover:not(:disabled) {
  background-color: var(--bg-control-hover);
  color: var(--color-text);
  border-color: var(--border-control-hover);
}

.action-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.clear-btn:hover {
  color: var(--level-error);
  border-color: rgba(255, 153, 164, 0.4);
  background-color: rgba(255, 153, 164, 0.08);
}

.toggle-btn {
  font-weight: 500;
  color: var(--accent);
}

.toggle-btn:hover {
  border-color: rgba(0, 120, 212, 0.4);
  background-color: var(--accent-subtle);
}

.drawer-body {
  flex: 1;
  overflow-y: auto;
  padding: 8px 16px;
  background-color: var(--bg-app-alt);
  font-family: var(--font-mono);
  font-size: 12px;
  user-select: text !important;
  -webkit-user-select: text !important;
}

.log-entry-block,
.log-row,
.log-message,
.log-details {
  user-select: text !important;
  -webkit-user-select: text !important;
}

.empty-logs {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  color: var(--color-text-muted);
  font-size: 12px;
}

.log-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.log-entry-block {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.log-row {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 6px;
  line-height: 1.55;
  word-break: break-word;
}

.log-time {
  color: var(--color-text-muted);
  flex-shrink: 0;
  font-size: 12px;
}

.log-level {
  display: inline-block;
  padding: 0 4px;
  border-radius: var(--radius-xs);
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.5px;
  flex-shrink: 0;
  text-align: center;
  min-width: 52px;
}

.log-category {
  display: inline-block;
  padding: 0 6px;
  border-radius: var(--radius-xs);
  font-size: 11px;
  color: var(--accent);
  background-color: var(--accent-subtle);
  border: 1px solid rgba(96, 205, 255, 0.25);
  flex-shrink: 0;
}

.log-target {
  display: inline-block;
  padding: 0 6px;
  border-radius: var(--radius-xs);
  font-size: 11px;
  color: var(--color-text-secondary);
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  max-width: 240px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex-shrink: 0;
}

.badge-info {
  background-color: var(--tone-info-weak);
  color: var(--level-info);
  border: 1px solid rgba(96, 205, 255, 0.25);
}

.badge-success {
  background-color: rgba(108, 203, 95, 0.12);
  color: var(--level-success);
  border: 1px solid rgba(108, 203, 95, 0.25);
}

.badge-warning {
  background-color: rgba(252, 225, 0, 0.12);
  color: var(--level-warning);
  border: 1px solid rgba(252, 225, 0, 0.25);
}

.badge-error {
  background-color: rgba(255, 153, 164, 0.12);
  color: var(--level-error);
  border: 1px solid rgba(255, 153, 164, 0.25);
}

.log-message {
  color: var(--color-text);
  flex: 1;
  min-width: 180px;
}

.level-error .log-message {
  color: #ff99a4;
}

.level-warning .log-message {
  color: #fce100;
}

.level-success .log-message {
  color: #b6e8af;
}

.detail-toggle-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: 20px;
  padding: 0 7px;
  border-radius: var(--radius-xs);
  border: 1px solid var(--border-control);
  background-color: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
  flex-shrink: 0;
}

.detail-toggle-btn:hover {
  color: var(--color-text);
  border-color: var(--border-control-hover);
  background-color: var(--bg-control-hover);
}

.log-details {
  margin-left: 64px;
  padding: 6px 10px;
  border-left: 2px solid var(--border-control-hover);
  background-color: rgba(255, 255, 255, 0.02);
  border-radius: 0 var(--radius-xs) var(--radius-xs) 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.change-row {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 11.5px;
  line-height: 1.5;
}

.change-action {
  display: inline-block;
  padding: 0 5px;
  border-radius: var(--radius-xs);
  font-size: 10.5px;
  font-weight: 600;
  min-width: 34px;
  text-align: center;
  background-color: var(--bg-control);
  color: var(--color-text-secondary);
  border: 1px solid var(--border-control);
  flex-shrink: 0;
}

.act-replace,
.act-set {
  color: #60cdff;
  border-color: rgba(96, 205, 255, 0.25);
  background-color: rgba(96, 205, 255, 0.08);
}

.act-add,
.act-restore {
  color: #6ccb5f;
  border-color: rgba(108, 203, 95, 0.25);
  background-color: rgba(108, 203, 95, 0.08);
}

.act-remove {
  color: #ff99a4;
  border-color: rgba(255, 153, 164, 0.25);
  background-color: rgba(255, 153, 164, 0.08);
}

.act-comment,
.act-skip {
  color: #fce100;
  border-color: rgba(252, 225, 0, 0.25);
  background-color: rgba(252, 225, 0, 0.08);
}

.change-key {
  color: var(--color-text);
  font-weight: 600;
}

.change-values {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
  word-break: break-all;
}

.val-old {
  color: #ff99a4;
  background-color: rgba(255, 153, 164, 0.08);
  padding: 0 4px;
  border-radius: 2px;
}

.val-arrow {
  color: var(--color-text-muted);
}

.val-new {
  color: #b6e8af;
  background-color: rgba(108, 203, 95, 0.08);
  padding: 0 4px;
  border-radius: 2px;
}

.change-note {
  color: var(--color-text-muted);
  font-size: 11px;
}

.change-truncated {
  margin-top: 2px;
  color: var(--color-text-muted);
  font-size: 11px;
}
</style>
