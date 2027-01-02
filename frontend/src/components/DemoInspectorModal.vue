<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import ConfirmModal from './ConfirmModal.vue'
import type { DemoDeleteResult, DemoFileInfo, DemoScanReport } from '../types'
import { formatLocalDateTime, formatSize } from '../utils/format'
import { useEscapeHandler } from '../utils/modalStack'
import { useFocusTrap } from '../utils/a11y'
import { useHibernationGuard } from '../utils/hibernation'
import { useConfirm } from '../composables/useConfirm'
import { confirmIfCS2Running } from '../utils/cs2Guard'
import { deleteDemoFiles, openDemoFolder, scanDemoFiles } from '../utils/wails'

type DemoSortField = 'size' | 'date'
type DemoSortDir = 'desc' | 'asc'

const props = defineProps<{
  visible: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const dialogRef = ref<HTMLElement | null>(null)
const report = ref<DemoScanReport | null>(null)
const scanning = ref(false)
const deleting = ref(false)
const openingFolder = ref(false)
const errorMsg = ref('')
const lastDeleteResult = ref<DemoDeleteResult | null>(null)

const sortField = ref<DemoSortField>('size')
const sortDir = ref<DemoSortDir>('desc')
const selectedPaths = ref<string[]>([])
const {
  confirmState,
  showConfirm,
  onConfirmModalConfirm,
  onConfirmModalSecondary,
  onConfirmModalCancel,
} = useConfirm()

let scanSeq = 0

useFocusTrap(
  computed(() => props.visible),
  dialogRef,
)

useHibernationGuard(
  computed(() => props.visible && (scanning.value || deleting.value || confirmState.value.visible)),
)

const itemTotalBytes = (item: DemoFileInfo): number =>
  (item.size_bytes || 0) + (item.has_info_sidecar ? item.info_size_bytes || 0 : 0)

const parseModTime = (raw: string): number => {
  const ts = Date.parse(raw || '')
  return Number.isNaN(ts) ? 0 : ts
}

const sortedItems = computed<DemoFileInfo[]>(() => {
  const list = [...(report.value?.items || [])]
  const dir = sortDir.value === 'desc' ? -1 : 1
  list.sort((a, b) => {
    if (sortField.value === 'size') {
      const diff = itemTotalBytes(a) - itemTotalBytes(b)
      if (diff !== 0) return diff * dir
      const timeDiff = parseModTime(a.mod_time) - parseModTime(b.mod_time)
      if (timeDiff !== 0) return timeDiff * dir
      return a.rel_path.localeCompare(b.rel_path)
    }
    const timeDiff = parseModTime(a.mod_time) - parseModTime(b.mod_time)
    if (timeDiff !== 0) return timeDiff * dir
    const sizeDiff = itemTotalBytes(a) - itemTotalBytes(b)
    if (sizeDiff !== 0) return sizeDiff * dir
    return a.rel_path.localeCompare(b.rel_path)
  })
  return list
})

const selectedSet = computed(() => new Set(selectedPaths.value))

const selectedItems = computed(() => {
  const set = selectedSet.value
  return (report.value?.items || []).filter((item) => set.has(item.rel_path))
})

const selectedCount = computed(() => selectedItems.value.length)

const selectedBytes = computed(() =>
  selectedItems.value.reduce((sum, item) => sum + itemTotalBytes(item), 0),
)

const allSelected = computed(() => {
  const total = report.value?.items.length || 0
  return total > 0 && selectedCount.value === total
})

const isMissingCS2PathError = computed(() => {
  const msg = errorMsg.value
  if (!msg) return false
  return /CS2|未配置|未找到|路径|目录/i.test(msg)
})

const folderDisplayPath = computed(() => {
  if (!report.value) return ''
  return report.value.replays_dir || report.value.csgo_dir || ''
})

const folderTooltip = computed(() => {
  if (!report.value) return ''
  const parts: string[] = []
  if (report.value.replays_dir) parts.push(`replays: ${report.value.replays_dir}`)
  if (report.value.csgo_dir) parts.push(`csgo: ${report.value.csgo_dir}`)
  return parts.join('\n')
})

const deleteResultSummary = computed(() => {
  const res = lastDeleteResult.value
  if (!res) return ''
  const parts: string[] = []
  if (res.deleted_count > 0) {
    const sidecarNote = res.sidecars_deleted > 0 ? `（含 ${res.sidecars_deleted} 个 .info）` : ''
    parts.push(`已删除 ${res.deleted_count} 个录像${sidecarNote}，释放 ${formatSize(res.freed_bytes)}`)
  }
  if (res.failed_rel_paths.length > 0) {
    parts.push(`${res.failed_rel_paths.length} 个删除失败`)
  }
  if (res.skipped_symlinks > 0) {
    parts.push(`跳过 ${res.skipped_symlinks} 个符号链接`)
  }
  if (parts.length === 0) {
    return '没有可删除的录像文件'
  }
  return parts.join('；')
})

const confirmMessage = computed(
  () =>
    `确定永久删除选中的 ${selectedCount.value} 个录像文件吗？预计可释放 ${formatSize(selectedBytes.value)} 空间。`,
)

const formatShortDate = (iso: string): string => {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleDateString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' })
}

const formatAgeLabel = (days: number): string => {
  if (!Number.isFinite(days) || days <= 0) return '今天'
  return `${days} 天前`
}

const formatFolderLabel = (folder: string): string => {
  if (folder === 'replays') return 'replays'
  if (folder === 'csgo') return 'csgo'
  return folder || 'replays'
}

const loadDemos = async (options: { preserveResult?: boolean } = {}) => {
  const seq = ++scanSeq
  scanning.value = true
  errorMsg.value = ''
  if (!options.preserveResult) {
    lastDeleteResult.value = null
  }
  try {
    const res = await scanDemoFiles()
    if (seq !== scanSeq || !props.visible) return
    report.value = res
    const valid = new Set((res.items || []).map((item) => item.rel_path))
    selectedPaths.value = selectedPaths.value.filter((p) => valid.has(p))
  } catch (err: unknown) {
    if (seq !== scanSeq || !props.visible) return
    report.value = null
    selectedPaths.value = []
    errorMsg.value = (err as Error)?.message || String(err)
  } finally {
    if (seq === scanSeq) {
      scanning.value = false
    }
  }
}

const setSort = (field: DemoSortField) => {
  if (sortField.value === field) {
    sortDir.value = sortDir.value === 'desc' ? 'asc' : 'desc'
  } else {
    sortField.value = field
    sortDir.value = 'desc'
  }
}

const toggleSelect = (relPath: string) => {
  if (deleting.value) return
  if (selectedSet.value.has(relPath)) {
    selectedPaths.value = selectedPaths.value.filter((p) => p !== relPath)
  } else {
    selectedPaths.value = [...selectedPaths.value, relPath]
  }
}

const quickSelectOlderThan = (minDays: number) => {
  if (deleting.value) return
  const items = report.value?.items || []
  selectedPaths.value = items.filter((item) => item.age_days >= minDays).map((item) => item.rel_path)
}

const quickSelectLargest = (limit: number) => {
  if (deleting.value) return
  const items = [...(report.value?.items || [])]
  items.sort((a, b) => itemTotalBytes(b) - itemTotalBytes(a))
  selectedPaths.value = items.slice(0, limit).map((item) => item.rel_path)
}

const toggleSelectAll = () => {
  if (deleting.value) return
  const items = report.value?.items || []
  if (items.length === 0) return
  if (allSelected.value) {
    selectedPaths.value = []
  } else {
    selectedPaths.value = items.map((item) => item.rel_path)
  }
}

const clearSelection = () => {
  if (deleting.value) return
  selectedPaths.value = []
}

const handleOpenFolder = async () => {
  if (openingFolder.value || deleting.value) return
  openingFolder.value = true
  errorMsg.value = ''
  try {
    await openDemoFolder()
  } catch (err: unknown) {
    errorMsg.value = `打开录像文件夹失败：${(err as Error)?.message || String(err)}`
  } finally {
    openingFolder.value = false
  }
}

const requestDelete = () => {
  if (selectedCount.value === 0 || scanning.value || deleting.value) return
  showConfirm({
    title: '确认删除选中的录像',
    message: confirmMessage.value,
    detail: '配对的 .dem.info 文件也会一起删除。删除操作不会进入回收站，请确认不需要这些录像。',
    icon: 'danger',
    confirmText: '确认删除',
    cancelText: '取消',
    isDanger: true,
    onConfirm: () => {
      void executeDelete()
    },
  })
}

const executeDelete = async () => {
  const targets = [...selectedPaths.value]
  if (targets.length === 0 || deleting.value) return

  const ok = await confirmIfCS2Running({
    confirm: showConfirm,
    actionLabel: '删除录像文件',
    detail:
      'CS2 正在运行，删除录像目录中的 .dem 文件可能因文件占用而失败或影响正在回放的录像。建议先退出 CS2 后再删除。',
    isDanger: true,
  })
  if (!ok) return

  deleting.value = true
  errorMsg.value = ''
  try {
    const res = await deleteDemoFiles(targets)
    lastDeleteResult.value = res
    selectedPaths.value = []
    await loadDemos({ preserveResult: true })
  } catch (err: unknown) {
    errorMsg.value = `删除录像失败：${(err as Error)?.message || String(err)}`
  } finally {
    deleting.value = false
  }
}

const handleClose = () => {
  if (deleting.value) return
  if (confirmState.value.visible) {
    onConfirmModalCancel()
  }
  emit('close')
}

useEscapeHandler(
  computed(() => props.visible),
  handleClose,
)

watch(
  () => props.visible,
  (isOpen) => {
    if (isOpen) {
      if (confirmState.value.visible) {
        onConfirmModalCancel()
      }
      selectedPaths.value = []
      lastDeleteResult.value = null
      errorMsg.value = ''
      sortField.value = 'size'
      sortDir.value = 'desc'
      void loadDemos()
    } else {
      scanSeq++
      if (confirmState.value.visible) {
        onConfirmModalCancel()
      }
      scanning.value = false
    }
  },
  { immediate: true },
)
</script>

<template>
  <Teleport to="body">
    <div
      v-if="visible"
      class="demo-modal-overlay"
      data-testid="demo-inspector-overlay"
      @click.self="handleClose"
    >
      <div
        ref="dialogRef"
        class="demo-modal-box"
        role="dialog"
        aria-modal="true"
        aria-labelledby="demo-modal-title"
        tabindex="-1"
      >
        <!-- Header -->
        <div class="demo-modal-header">
          <div class="demo-modal-title-group">
            <SvgIcon name="film" size="16" class="text-accent" />
            <h3 id="demo-modal-title" class="modal-title">录像清理</h3>
            <span class="demo-subtitle">扫描 CS2 的 replays 与 csgo 目录中的 .dem 文件</span>
          </div>
          <div class="demo-header-actions">
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              data-testid="btn-open-demo-folder"
              :disabled="openingFolder || deleting"
              title="在资源管理器中打开录像文件夹"
              @click="handleOpenFolder"
            >
              <SvgIcon name="folder" size="13" />
              <span>打开录像文件夹</span>
            </button>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              data-testid="btn-rescan-demos"
              :disabled="scanning || deleting"
              title="重新扫描录像文件"
              @click="loadDemos()"
            >
              <SvgIcon name="refresh" size="13" :class="{ spinning: scanning }" />
              <span>重新扫描</span>
            </button>
            <button
              type="button"
              class="demo-close-btn"
              data-testid="btn-close-demo-modal"
              :disabled="deleting"
              title="关闭"
              aria-label="关闭"
              @click="handleClose"
            >
              <SvgIcon name="close" size="14" />
            </button>
          </div>
        </div>

        <!-- Summary bar -->
        <div v-if="report" class="demo-summary-bar" data-testid="demo-summary-bar">
          <div class="demo-summary-stats">
            <span class="summary-stat">
              <SvgIcon name="hard-drive" size="13" class="text-accent" />
              <span>共 <strong>{{ report.total_count }}</strong> 个录像</span>
            </span>
            <span class="summary-dot">·</span>
            <span class="summary-stat mono-font">
              共占用 <strong>{{ formatSize(report.total_bytes) }}</strong>
            </span>
            <span
              v-if="report.skipped_symlinks > 0"
              class="summary-symlink-badge"
              data-testid="demo-skipped-symlinks"
              title="出于安全考虑，不会扫描或删除符号链接文件或目录"
            >
              <SvgIcon name="shield-alert" size="12" />
              <span>已跳过 {{ report.skipped_symlinks }} 个符号链接</span>
            </span>
          </div>
          <div v-if="folderDisplayPath" class="demo-folder-path mono-font" :title="folderTooltip">
            <SvgIcon name="folder" size="12" />
            <span class="folder-path-text">{{ folderDisplayPath }}</span>
          </div>
        </div>

        <!-- Delete result feedback banner -->
        <div
          v-if="lastDeleteResult"
          class="demo-banner"
          :class="lastDeleteResult.failed_rel_paths.length > 0 ? 'banner-warning' : 'banner-success'"
          data-testid="demo-delete-result"
        >
          <div class="banner-main">
            <SvgIcon
              :name="lastDeleteResult.failed_rel_paths.length > 0 ? 'alert-triangle' : 'check'"
              size="14"
            />
            <div class="banner-text">
              <div>{{ deleteResultSummary }}</div>
              <div
                v-if="lastDeleteResult.failed_rel_paths.length > 0"
                class="banner-failed-list mono-font"
              >
                失败项：{{ lastDeleteResult.failed_rel_paths.join('；') }}
              </div>
            </div>
          </div>
          <button
            type="button"
            class="banner-dismiss-btn"
            title="收起提示"
            aria-label="收起提示"
            @click="lastDeleteResult = null"
          >
            <SvgIcon name="close" size="12" />
          </button>
        </div>

        <!-- Error banner (inline when report still present, e.g. open folder or delete error) -->
        <div
          v-if="errorMsg && report"
          class="demo-banner banner-error"
          data-testid="demo-error-banner"
        >
          <div class="banner-main">
            <SvgIcon name="alert-triangle" size="14" />
            <span>{{ errorMsg }}</span>
          </div>
          <button
            type="button"
            class="banner-dismiss-btn"
            title="关闭提示"
            aria-label="关闭提示"
            @click="errorMsg = ''"
          >
            <SvgIcon name="close" size="12" />
          </button>
        </div>

        <!-- Toolbar: Quick select + Sort -->
        <div v-if="report && report.items.length > 0" class="demo-toolbar">
          <div class="quick-select-group" role="group" aria-label="快捷勾选">
            <span class="toolbar-label">快捷勾选</span>
            <button
              type="button"
              class="demo-chip"
              data-testid="quick-select-30d"
              :disabled="deleting"
              @click="quickSelectOlderThan(30)"
            >
              超过 30 天
            </button>
            <button
              type="button"
              class="demo-chip"
              data-testid="quick-select-90d"
              :disabled="deleting"
              @click="quickSelectOlderThan(90)"
            >
              超过 90 天
            </button>
            <button
              type="button"
              class="demo-chip"
              data-testid="quick-select-top5"
              :disabled="deleting"
              @click="quickSelectLargest(5)"
            >
              最大的 5 个
            </button>
            <button
              type="button"
              class="demo-chip"
              :class="{ active: allSelected }"
              data-testid="quick-select-all"
              :disabled="deleting"
              @click="toggleSelectAll"
            >
              {{ allSelected ? '取消全选' : '全选' }}
            </button>
            <button
              v-if="selectedCount > 0 && !allSelected"
              type="button"
              class="demo-chip-link"
              data-testid="quick-select-clear"
              :disabled="deleting"
              @click="clearSelection"
            >
              清空
            </button>
          </div>

          <div class="sort-group" role="group" aria-label="排序方式">
            <button
              type="button"
              class="demo-sort-btn"
              :class="{ active: sortField === 'size' }"
              data-testid="sort-by-size"
              @click="setSort('size')"
            >
              <span>按大小</span>
              <SvgIcon
                v-if="sortField === 'size'"
                :name="sortDir === 'desc' ? 'chevron-down' : 'chevron-up'"
                size="12"
              />
            </button>
            <button
              type="button"
              class="demo-sort-btn"
              :class="{ active: sortField === 'date' }"
              data-testid="sort-by-date"
              @click="setSort('date')"
            >
              <span>按时间</span>
              <SvgIcon
                v-if="sortField === 'date'"
                :name="sortDir === 'desc' ? 'chevron-down' : 'chevron-up'"
                size="12"
              />
            </button>
          </div>
        </div>

        <!-- Body -->
        <div class="demo-modal-body">
          <!-- Loading -->
          <div v-if="scanning && !report" class="demo-state-box" data-testid="demo-loading-state">
            <div class="spinner-small"></div>
            <span>正在扫描 CS2 录像文件...</span>
          </div>

          <!-- Scan Error / Missing CS2 path -->
          <div v-else-if="errorMsg && !report" class="demo-state-box" data-testid="demo-error-state">
            <div class="state-icon-circle state-icon-warn">
              <SvgIcon name="alert-triangle" size="22" />
            </div>
            <div class="state-title">
              {{ isMissingCS2PathError ? '未找到 CS2 录像目录' : '扫描录像失败' }}
            </div>
            <p class="state-desc">{{ errorMsg }}</p>
            <p v-if="isMissingCS2PathError" class="state-hint">
              请先在右上角「设置 → 路径设置」里指定 CS2 目录，再回来重新扫描。
            </p>
            <button type="button" class="btn btn-primary btn-sm" @click="loadDemos()">
              <SvgIcon name="refresh" size="13" />
              <span>重新扫描</span>
            </button>
          </div>

          <!-- Empty State -->
          <div
            v-else-if="report && report.items.length === 0"
            class="demo-state-box"
            data-testid="demo-empty-state"
          >
            <div class="state-icon-circle">
              <SvgIcon name="film" size="22" />
            </div>
            <div class="state-title">没有找到 .dem 录像文件</div>
            <p class="state-desc">
              replays 和 csgo 目录下暂时没有录像文件，不需要清理。
            </p>
          </div>

          <!-- Demo File Table / List -->
          <div v-else-if="sortedItems.length > 0" class="demo-list" data-testid="demo-list">
            <div
              v-for="item in sortedItems"
              :key="item.rel_path"
              class="demo-row"
              :class="{ selected: selectedSet.has(item.rel_path) }"
              data-testid="demo-item-row"
              @click="toggleSelect(item.rel_path)"
            >
              <input
                type="checkbox"
                class="demo-checkbox"
                :checked="selectedSet.has(item.rel_path)"
                :disabled="deleting"
                :aria-label="`选择 ${item.name}`"
                @click.stop
                @change="toggleSelect(item.rel_path)"
              />
              <div class="demo-name-col">
                <div class="demo-name-line">
                  <span class="demo-name mono-font" :title="item.rel_path">{{ item.name }}</span>
                  <span
                    v-if="item.has_info_sidecar"
                    class="demo-sidecar-pill"
                    :title="`含配对 .dem.info (${formatSize(item.info_size_bytes)})，删除时会一起清理`"
                  >
                    +.info
                  </span>
                </div>
              </div>
              <span
                class="demo-folder-pill"
                :class="item.folder === 'csgo' ? 'folder-csgo' : 'folder-replays'"
              >
                {{ formatFolderLabel(item.folder) }}
              </span>
              <span
                class="demo-size mono-font"
                :title="
                  item.has_info_sidecar
                    ? `录像 ${formatSize(item.size_bytes)} + .info ${formatSize(item.info_size_bytes)}`
                    : formatSize(item.size_bytes)
                "
              >
                {{ formatSize(itemTotalBytes(item)) }}
              </span>
              <span class="demo-date mono-font" :title="formatLocalDateTime(item.mod_time)">
                {{ formatShortDate(item.mod_time) }}
              </span>
              <span
                class="demo-age"
                :class="{ 'age-old': item.age_days >= 90 }"
              >
                {{ formatAgeLabel(item.age_days) }}
              </span>
            </div>
          </div>
        </div>

        <!-- Footer -->
        <div class="demo-modal-footer">
          <div class="demo-footer-selection" data-testid="demo-selection-summary">
            <template v-if="selectedCount > 0">
              已选 <strong>{{ selectedCount }}</strong> 个录像，预计释放
              <strong class="mono-font">{{ formatSize(selectedBytes) }}</strong>
            </template>
            <template v-else>
              勾选不需要的录像后即可一键清理
            </template>
          </div>
          <div class="demo-footer-actions">
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="deleting"
              @click="handleClose"
            >
              关闭
            </button>
            <button
              type="button"
              class="btn-winui-danger-subtle demo-delete-btn"
              data-testid="btn-delete-selected-demos"
              :disabled="selectedCount === 0 || scanning || deleting"
              @click="requestDelete"
            >
              <span v-if="deleting" class="spinner-small"></span>
              <SvgIcon v-else name="trash" size="13" />
              <span>
                {{ deleting ? '正在删除...' : selectedCount > 0 ? `删除选中 (${selectedCount})` : '删除选中' }}
              </span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </Teleport>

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
    @confirm="onConfirmModalConfirm"
    @secondary="onConfirmModalSecondary"
    @cancel="onConfirmModalCancel"
  />
</template>

<style scoped>
.demo-modal-overlay {
  position: fixed;
  inset: 0;
  z-index: 2000;
  padding: 20px;
  background-color: rgba(0, 0, 0, 0.52);
  backdrop-filter: blur(2px);
  display: flex;
  align-items: center;
  justify-content: center;
}

.demo-modal-box {
  width: min(820px, calc(100vw - 32px));
  max-height: min(620px, calc(100vh - 36px));
  background: var(--bg-card-solid);
  border: 1px solid var(--stroke-2);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  outline: none;
}

.demo-modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--divider);
  flex-shrink: 0;
}

.demo-modal-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.demo-subtitle {
  font-size: 12px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.demo-header-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.demo-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: var(--transition-fast);
}

.demo-close-btn:hover:not(:disabled) {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.demo-close-btn:disabled {
  opacity: 0.4;
  cursor: default;
}

.demo-summary-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 16px;
  background: var(--surface-1);
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
  flex-wrap: wrap;
}

.demo-summary-stats {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--color-text-secondary);
}

.summary-stat {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.summary-stat strong {
  color: var(--color-text);
  font-weight: 600;
}

.summary-dot {
  color: var(--color-text-disabled);
}

.summary-symlink-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  color: var(--level-warning);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
}

.demo-folder-path {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 340px;
  min-width: 0;
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.folder-path-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.demo-banner {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 16px;
  font-size: 12px;
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.banner-main {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
}

.banner-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.banner-failed-list {
  font-size: 11px;
  opacity: 0.9;
  word-break: break-all;
}

.banner-success {
  background: var(--status-success-fill);
  color: var(--level-success);
}

.banner-warning {
  background: var(--status-warning-fill);
  color: var(--level-warning);
}

.banner-error {
  background: var(--status-error-fill);
  color: var(--level-error);
}

.banner-dismiss-btn {
  background: transparent;
  border: none;
  color: inherit;
  cursor: pointer;
  padding: 2px;
  opacity: 0.75;
  flex-shrink: 0;
}

.banner-dismiss-btn:hover {
  opacity: 1;
}

.demo-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 16px;
  border-bottom: 1px solid var(--border-color);
  background: var(--surface-2);
  flex-shrink: 0;
  flex-wrap: wrap;
}

.quick-select-group {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.toolbar-label {
  font-size: 11.5px;
  color: var(--color-text-muted);
  margin-right: 2px;
}

.demo-chip {
  height: 24px;
  padding: 0 9px;
  border-radius: var(--radius-pill);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 11.5px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.demo-chip:hover:not(:disabled) {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
  color: var(--color-text);
}

.demo-chip.active {
  background: var(--accent-subtle);
  border-color: var(--accent);
  color: var(--accent-light);
}

.demo-chip:disabled {
  opacity: 0.45;
  cursor: default;
}

.demo-chip-link {
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  font-size: 11.5px;
  cursor: pointer;
  padding: 2px 4px;
}

.demo-chip-link:hover:not(:disabled) {
  color: var(--color-text);
}

.sort-group {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.demo-sort-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: 24px;
  padding: 0 8px;
  border-radius: var(--radius-control);
  background: transparent;
  border: 1px solid transparent;
  color: var(--color-text-muted);
  font-family: var(--font-sans);
  font-size: 11.5px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.demo-sort-btn:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.demo-sort-btn.active {
  background: var(--bg-control);
  border-color: var(--border-control);
  color: var(--color-text);
}

.demo-modal-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 10px 16px;
  display: flex;
  flex-direction: column;
}

.demo-state-box {
  flex: 1;
  min-height: 200px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  text-align: center;
  color: var(--color-text-secondary);
  padding: 20px;
}

.state-icon-circle {
  width: 44px;
  height: 44px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  color: var(--accent-light);
  display: flex;
  align-items: center;
  justify-content: center;
}

.state-icon-warn {
  background: var(--status-warning-fill);
  color: var(--level-warning);
}

.state-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.state-desc {
  font-size: 12px;
  color: var(--color-text-secondary);
  max-width: 460px;
  word-break: break-word;
}

.state-hint {
  font-size: 12px;
  color: var(--color-text-muted);
}

.demo-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.demo-row {
  display: grid;
  grid-template-columns: 18px minmax(0, 1fr) 68px 82px 86px 64px;
  align-items: center;
  gap: 10px;
  padding: 7px 10px;
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-control);
  cursor: pointer;
  transition: var(--transition-fast);
}

.demo-row:hover {
  background: var(--bg-card-hover);
  border-color: var(--stroke-2);
}

.demo-row.selected {
  background: var(--tone-accent-weak);
  border-color: var(--tone-accent-mid);
}

.demo-checkbox {
  width: 15px;
  height: 15px;
  accent-color: var(--accent);
  cursor: pointer;
  margin: 0;
}

.demo-name-col {
  min-width: 0;
}

.demo-name-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.demo-name {
  font-size: 12px;
  color: var(--color-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.demo-sidecar-pill {
  flex-shrink: 0;
  font-size: 10.5px;
  padding: 0 5px;
  height: 17px;
  line-height: 17px;
  border-radius: var(--radius-xs);
  color: var(--color-text-muted);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
}

.demo-folder-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 20px;
  padding: 0 6px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  font-family: var(--font-mono);
}

.folder-replays {
  color: var(--accent-light);
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
}

.folder-csgo {
  color: var(--color-text-secondary);
  background: var(--surface-3);
  border: 1px solid var(--stroke-2);
}

.demo-size {
  font-size: 12px;
  color: var(--color-text);
  text-align: right;
  white-space: nowrap;
}

.demo-date {
  font-size: 11.5px;
  color: var(--color-text-muted);
  text-align: right;
  white-space: nowrap;
}

.demo-age {
  font-size: 11.5px;
  color: var(--color-text-secondary);
  text-align: right;
  white-space: nowrap;
}

.demo-age.age-old {
  color: var(--level-warning);
}

.demo-modal-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 16px;
  border-top: 1px solid var(--divider);
  background: var(--surface-1);
  flex-shrink: 0;
}

.demo-footer-selection {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.demo-footer-selection strong {
  color: var(--color-text);
}

.demo-footer-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.demo-delete-btn {
  height: var(--control-height-sm);
  padding: 0 12px;
  font-size: 12px;
}
</style>
