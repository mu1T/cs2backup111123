<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import type {
  CfgImportCategory,
  CfgImportStripCategory,
  ExternalCFGApplyResult,
  ExternalCFGCategorySummary,
  ExternalCFGImportItem,
  ExternalCFGImportPreview,
  ExternalCFGStrippedItem,
} from '../types'
import {
  applyExternalCFGImport,
  pickExternalCFGFile,
  previewExternalCFGImport,
} from '../utils/wails'
import { useEscapeHandler } from '../utils/modalStack'
import { useFocusTrap } from '../utils/a11y'
import { useHibernationGuard } from '../utils/hibernation'

const PREVIEW_DEBOUNCE_MS = 220
const STRIPPED_AUTO_COLLAPSE_THRESHOLD = 4

const CATEGORY_ORDER: CfgImportCategory[] = [
  'crosshair',
  'viewmodel',
  'radar',
  'sensitivity',
  'keybinds',
  'scripts',
  'other_convars',
]

const CATEGORY_FALLBACK_LABELS: Record<string, string> = {
  crosshair: '准星',
  viewmodel: '持枪视角',
  radar: '雷达',
  sensitivity: '灵敏度',
  keybinds: '按键绑定',
  scripts: '脚本',
  other_convars: '其他参数',
}

const STRIP_CATEGORY_ORDER: CfgImportStripCategory[] = [
  'destructive',
  'cheat',
  'automation',
  'hardware',
  'removed_csgo',
  'unsupported',
]

const STRIP_CATEGORY_FALLBACK_LABELS: Record<string, string> = {
  destructive: '高风险/外部调用',
  cheat: '作弊/服务端参数',
  automation: '违规自动化/宏',
  hardware: '硬件/驱动/显示参数',
  removed_csgo: 'CS2 已移除旧指令',
  unsupported: '无法识别的指令',
}

interface CategoryGroup {
  category: string
  label: string
  totalCount: number
  selectedCount: number
  items: ExternalCFGImportItem[]
  allSelected: boolean
  indeterminate: boolean
}

interface StrippedGroup {
  category: string
  label: string
  items: ExternalCFGStrippedItem[]
}

interface RenderedDiffRow {
  key: string
  type: 'same' | 'add' | 'del'
  oldLine: number | ''
  newLine: number | ''
  sign: ' ' | '+' | '-'
  content: string
}

const props = defineProps<{
  visible: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'imported', result: ExternalCFGApplyResult): void
}>()

const dialogRef = ref<HTMLElement | null>(null)
const isVisible = computed(() => props.visible)

const rawText = ref('')
const sourceFileName = ref('')
const preview = ref<ExternalCFGImportPreview | null>(null)
const selectedIDs = ref<string[]>([])
const previewLoading = ref(false)
const selectionPending = ref(false)
const pickingFile = ref(false)
const applying = ref(false)
const errorMsg = ref('')
const applyResult = ref<ExternalCFGApplyResult | null>(null)

const strippedExpanded = ref(false)
const strippedManualToggle = ref(false)
const collapsedCategories = ref<Set<string>>(new Set())
const onlyChanges = ref(false)

let debounceTimer: ReturnType<typeof setTimeout> | null = null
let previewSeq = 0

const isBusy = computed(() => pickingFile.value || applying.value)

const handleClose = () => {
  if (isBusy.value) return
  emit('close')
}

useEscapeHandler(isVisible, handleClose)
useFocusTrap(isVisible, dialogRef)
useHibernationGuard(
  computed(() => props.visible && (pickingFile.value || applying.value || Boolean(rawText.value.trim())))
)

const clearDebounceTimer = () => {
  if (debounceTimer !== null) {
    clearTimeout(debounceTimer)
    debounceTimer = null
  }
}

const formatError = (err: unknown, fallback: string): string => {
  if (err instanceof Error && err.message.trim()) return err.message.trim()
  if (typeof err === 'string' && err.trim()) return err.trim()
  return fallback
}

const resetState = () => {
  clearDebounceTimer()
  previewSeq++
  rawText.value = ''
  sourceFileName.value = ''
  preview.value = null
  selectedIDs.value = []
  previewLoading.value = false
  selectionPending.value = false
  pickingFile.value = false
  applying.value = false
  errorMsg.value = ''
  applyResult.value = null
  strippedExpanded.value = false
  strippedManualToggle.value = false
  collapsedCategories.value = new Set()
  onlyChanges.value = false
}

watch(
  () => props.visible,
  (vis) => {
    if (vis) {
      resetState()
    } else {
      clearDebounceTimer()
      previewSeq++
    }
  },
  { immediate: true }
)

onUnmounted(() => {
  clearDebounceTimer()
  previewSeq++
})

const safeItems = computed<ExternalCFGImportItem[]>(() =>
  Array.isArray(preview.value?.items) ? preview.value.items : []
)

const strippedItems = computed<ExternalCFGStrippedItem[]>(() =>
  Array.isArray(preview.value?.stripped_items) ? preview.value.stripped_items : []
)

const categorySummaries = computed<ExternalCFGCategorySummary[]>(() =>
  Array.isArray(preview.value?.categories) ? preview.value.categories : []
)

const selectedSet = computed(() => new Set(selectedIDs.value))

const categoryGroups = computed<CategoryGroup[]>(() => {
  const itemsByCat = new Map<string, ExternalCFGImportItem[]>()
  for (const item of safeItems.value) {
    const list = itemsByCat.get(item.category) ?? []
    list.push(item)
    itemsByCat.set(item.category, list)
  }

  const summaryByCat = new Map<string, ExternalCFGCategorySummary>()
  for (const sum of categorySummaries.value) {
    summaryByCat.set(sum.category, sum)
  }

  const orderedCats: string[] = []
  const seen = new Set<string>()
  for (const cat of CATEGORY_ORDER) {
    if (itemsByCat.has(cat) || (summaryByCat.get(cat)?.total_count ?? 0) > 0) {
      orderedCats.push(cat)
      seen.add(cat)
    }
  }
  for (const sum of categorySummaries.value) {
    if (!seen.has(sum.category) && sum.total_count > 0) {
      orderedCats.push(sum.category)
      seen.add(sum.category)
    }
  }
  for (const cat of itemsByCat.keys()) {
    if (!seen.has(cat)) {
      orderedCats.push(cat)
      seen.add(cat)
    }
  }

  return orderedCats.map((cat) => {
    const groupItems = itemsByCat.get(cat) ?? []
    const summary = summaryByCat.get(cat)
    const localSelectedCount = groupItems.filter((it) => selectedSet.value.has(it.id)).length
    const totalCount =
      summary && summary.total_count > 0 ? summary.total_count : groupItems.length
    const selectedCount =
      !selectionPending.value && summary ? summary.selected_count : localSelectedCount
    const label =
      summary?.label ||
      groupItems[0]?.category_label ||
      CATEGORY_FALLBACK_LABELS[cat] ||
      cat
    return {
      category: cat,
      label,
      totalCount,
      selectedCount,
      items: groupItems,
      allSelected: totalCount > 0 && selectedCount >= totalCount,
      indeterminate: selectedCount > 0 && selectedCount < totalCount,
    }
  })
})

const strippedGroups = computed<StrippedGroup[]>(() => {
  const map = new Map<string, ExternalCFGStrippedItem[]>()
  for (const item of strippedItems.value) {
    const list = map.get(item.category) ?? []
    list.push(item)
    map.set(item.category, list)
  }

  const orderedCats: string[] = []
  const seen = new Set<string>()
  for (const cat of STRIP_CATEGORY_ORDER) {
    if (map.has(cat)) {
      orderedCats.push(cat)
      seen.add(cat)
    }
  }
  for (const cat of map.keys()) {
    if (!seen.has(cat)) {
      orderedCats.push(cat)
      seen.add(cat)
    }
  }

  return orderedCats.map((cat) => {
    const items = map.get(cat) ?? []
    return {
      category: cat,
      label: items[0]?.category_label || STRIP_CATEGORY_FALLBACK_LABELS[cat] || cat,
      items,
    }
  })
})

const totalSafeCount = computed(() => preview.value?.total_safe_count ?? safeItems.value.length)
const activeSelectedCount = computed(() => {
  if (selectionPending.value) return selectedIDs.value.length
  return preview.value?.selected_count ?? selectedIDs.value.length
})
const strippedCount = computed(() => preview.value?.stripped_count ?? strippedItems.value.length)

const extraWarnings = computed<string[]>(() => {
  const rawList = applyResult.value
    ? (Array.isArray(applyResult.value.warnings) ? applyResult.value.warnings : [])
    : (Array.isArray(preview.value?.warnings) ? preview.value.warnings : [])
  const hasDedicatedCS2Hint = Boolean(applyResult.value?.cs2_running || preview.value?.cs2_running)
  return rawList.filter((w) => {
    if (!w || !w.trim()) return false
    if (hasDedicatedCS2Hint && w.includes('exec autoexec')) return false
    return true
  })
})

const allDiffRows = computed<RenderedDiffRow[]>(() => {
  const p = preview.value
  if (!p) return []
  const lines = Array.isArray(p.diff?.lines) ? p.diff.lines : []
  if (lines.length > 0) {
    const rows: RenderedDiffRow[] = []
    lines.forEach((line, idx) => {
      if (line.type === 'mod') {
        rows.push({
          key: `mod-del-${idx}`,
          type: 'del',
          oldLine: line.old_line_num > 0 ? line.old_line_num : '',
          newLine: '',
          sign: '-',
          content: line.old_content ?? '',
        })
        rows.push({
          key: `mod-add-${idx}`,
          type: 'add',
          oldLine: '',
          newLine: line.new_line_num > 0 ? line.new_line_num : '',
          sign: '+',
          content: line.content,
        })
      } else if (line.type === 'add') {
        rows.push({
          key: `add-${idx}`,
          type: 'add',
          oldLine: '',
          newLine: line.new_line_num > 0 ? line.new_line_num : '',
          sign: '+',
          content: line.content,
        })
      } else if (line.type === 'del') {
        rows.push({
          key: `del-${idx}`,
          type: 'del',
          oldLine: line.old_line_num > 0 ? line.old_line_num : '',
          newLine: '',
          sign: '-',
          content: line.content,
        })
      } else {
        rows.push({
          key: `same-${idx}`,
          type: 'same',
          oldLine: line.old_line_num > 0 ? line.old_line_num : '',
          newLine: line.new_line_num > 0 ? line.new_line_num : '',
          sign: ' ',
          content: line.content,
        })
      }
    })
    return rows
  }

  // Fallback when backend/mock omits diff.lines but provides before_text / after_text
  if (p.before_text !== p.after_text) {
    const beforeLines = p.before_text ? p.before_text.replace(/\r\n/g, '\n').split('\n') : []
    const afterLines = p.after_text ? p.after_text.replace(/\r\n/g, '\n').split('\n') : []
    const rows: RenderedDiffRow[] = []
    let prefix = 0
    while (
      prefix < beforeLines.length &&
      prefix < afterLines.length &&
      beforeLines[prefix] === afterLines[prefix]
    ) {
      rows.push({
        key: `fb-same-${prefix}`,
        type: 'same',
        oldLine: prefix + 1,
        newLine: prefix + 1,
        sign: ' ',
        content: beforeLines[prefix],
      })
      prefix++
    }
    for (let i = prefix; i < beforeLines.length; i++) {
      rows.push({
        key: `fb-del-${i}`,
        type: 'del',
        oldLine: i + 1,
        newLine: '',
        sign: '-',
        content: beforeLines[i],
      })
    }
    for (let i = prefix; i < afterLines.length; i++) {
      rows.push({
        key: `fb-add-${i}`,
        type: 'add',
        oldLine: '',
        newLine: i + 1,
        sign: '+',
        content: afterLines[i],
      })
    }
    return rows
  }

  return []
})

const visibleDiffRows = computed<RenderedDiffRow[]>(() => {
  if (!onlyChanges.value) return allDiffRows.value
  return allDiffRows.value.filter((row) => row.type !== 'same')
})

const diffStats = computed(() => {
  const d = preview.value?.diff
  if (d) {
    return {
      add: d.add_count ?? 0,
      del: d.del_count ?? 0,
      mod: d.mod_count ?? 0,
    }
  }
  let add = 0
  let del = 0
  for (const r of allDiffRows.value) {
    if (r.type === 'add') add++
    else if (r.type === 'del') del++
  }
  return { add, del, mod: 0 }
})

const hasDiffChanges = computed(() => {
  if (!preview.value) return false
  if (preview.value.has_changes) return true
  return diffStats.value.add > 0 || diffStats.value.del > 0 || diffStats.value.mod > 0
})

const canApply = computed(() => {
  if (isBusy.value || previewLoading.value || selectionPending.value) return false
  if (!rawText.value.trim() || !preview.value) return false
  if (activeSelectedCount.value <= 0) return false
  return true
})

const runPreview = async (
  text: string,
  ids: string[],
  useSelection: boolean,
  isSelectionUpdate = false
) => {
  const trimmed = text.trim()
  if (!trimmed) {
    previewSeq++
    preview.value = null
    selectedIDs.value = []
    previewLoading.value = false
    selectionPending.value = false
    errorMsg.value = ''
    return
  }

  const reqSeq = ++previewSeq
  previewLoading.value = true
  if (isSelectionUpdate) {
    selectionPending.value = true
  }
  errorMsg.value = ''

  try {
    const res = await previewExternalCFGImport(text, ids, useSelection)
    if (reqSeq !== previewSeq) return
    preview.value = res
    const nextItems = Array.isArray(res.items) ? res.items : []
    selectedIDs.value = nextItems.filter((it) => it.selected).map((it) => it.id)
    if (!isSelectionUpdate && !strippedManualToggle.value) {
      const strippedLen = Array.isArray(res.stripped_items) ? res.stripped_items.length : 0
      strippedExpanded.value = strippedLen > 0 && strippedLen <= STRIPPED_AUTO_COLLAPSE_THRESHOLD
    }
  } catch (err) {
    if (reqSeq !== previewSeq) return
    errorMsg.value = formatError(err, '解析配置失败，请检查内容格式')
  } finally {
    if (reqSeq === previewSeq) {
      previewLoading.value = false
      selectionPending.value = false
    }
  }
}

const scheduleTextPreview = () => {
  clearDebounceTimer()
  applyResult.value = null
  strippedManualToggle.value = false

  if (!rawText.value.trim()) {
    sourceFileName.value = ''
    void runPreview('', [], false)
    return
  }

  debounceTimer = setTimeout(() => {
    debounceTimer = null
    void runPreview(rawText.value, [], false)
  }, PREVIEW_DEBOUNCE_MS)
}

const handleTextareaInput = () => {
  scheduleTextPreview()
}

const handleClearInput = () => {
  clearDebounceTimer()
  previewSeq++
  rawText.value = ''
  sourceFileName.value = ''
  preview.value = null
  selectedIDs.value = []
  applyResult.value = null
  errorMsg.value = ''
  previewLoading.value = false
  selectionPending.value = false
  strippedExpanded.value = false
  strippedManualToggle.value = false
}

const handlePickFile = async () => {
  if (isBusy.value) return
  pickingFile.value = true
  errorMsg.value = ''
  try {
    const res = await pickExternalCFGFile()
    if (!res || res.cancelled) return
    clearDebounceTimer()
    applyResult.value = null
    strippedManualToggle.value = false
    sourceFileName.value = res.file_name || ''
    rawText.value = res.content || ''
    await runPreview(rawText.value, [], false)
  } catch (err) {
    errorMsg.value = formatError(err, '读取外部 .cfg 文件失败')
  } finally {
    pickingFile.value = false
  }
}

const updateSelectionAndPreview = (nextIDs: string[]) => {
  clearDebounceTimer()
  applyResult.value = null
  selectedIDs.value = nextIDs
  void runPreview(rawText.value, nextIDs, true, true)
}

const toggleCategory = (group: CategoryGroup) => {
  if (applying.value) return
  const groupItemIDs = group.items.map((it) => it.id)
  if (groupItemIDs.length === 0) return

  const next = new Set(selectedIDs.value)
  if (group.allSelected) {
    for (const id of groupItemIDs) next.delete(id)
  } else {
    for (const id of groupItemIDs) next.add(id)
  }
  updateSelectionAndPreview(Array.from(next))
}

const toggleItem = (id: string) => {
  if (applying.value) return
  const next = new Set(selectedIDs.value)
  if (next.has(id)) {
    next.delete(id)
  } else {
    next.add(id)
  }
  updateSelectionAndPreview(Array.from(next))
}

const selectAllSafeItems = () => {
  if (applying.value || safeItems.value.length === 0) return
  updateSelectionAndPreview(safeItems.value.map((it) => it.id))
}

const deselectAllSafeItems = () => {
  if (applying.value || safeItems.value.length === 0) return
  updateSelectionAndPreview([])
}

const toggleCategoryCollapse = (category: string) => {
  const next = new Set(collapsedCategories.value)
  if (next.has(category)) {
    next.delete(category)
  } else {
    next.add(category)
  }
  collapsedCategories.value = next
}

const toggleStrippedExpanded = () => {
  strippedManualToggle.value = true
  strippedExpanded.value = !strippedExpanded.value
}

const handleApply = async () => {
  if (!canApply.value) return
  clearDebounceTimer()
  applying.value = true
  errorMsg.value = ''
  try {
    const res = await applyExternalCFGImport({
      raw_text: rawText.value,
      selected_ids: [...selectedIDs.value],
      use_selection: true,
      source_name: sourceFileName.value || '',
    })
    applyResult.value = res
    emit('imported', res)
  } catch (err) {
    errorMsg.value = formatError(err, '写入 autoexec.cfg 失败')
  } finally {
    applying.value = false
  }
}

const footerSummaryText = computed(() => {
  if (applyResult.value) {
    return `已写入 ${applyResult.value.applied_count} 项到 autoexec.cfg`
  }
  if (!rawText.value.trim()) {
    return '粘贴片段或选择 .cfg 文件开始预览'
  }
  if (previewLoading.value && !preview.value) {
    return '正在解析指令…'
  }
  if (!preview.value) {
    return '等待解析结果'
  }
  const parts = [`已选 ${activeSelectedCount.value} / ${totalSafeCount.value} 项`]
  if (strippedCount.value > 0) {
    parts.push(`已去掉 ${strippedCount.value} 条不安全/无效项`)
  }
  return parts.join(' · ')
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="visible"
      class="cfg-import-overlay"
      data-testid="cfg-import-overlay"
      @click.self="handleClose"
    >
      <div
        ref="dialogRef"
        class="cfg-import-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="cfg-import-title"
        tabindex="-1"
        data-testid="cfg-import-modal"
      >
        <header class="modal-header">
          <div class="header-left">
            <SvgIcon name="file-up" :size="16" class="header-icon" />
            <h3 id="cfg-import-title" class="modal-title">导入 CFG / 片段</h3>
            <span class="scope-pill">仅写入 autoexec.cfg</span>
          </div>
          <button
            type="button"
            class="btn-close"
            :disabled="isBusy"
            title="关闭 (Esc)"
            aria-label="关闭"
            data-testid="cfg-import-close"
            @click="handleClose"
          >
            <SvgIcon name="close" :size="14" />
          </button>
        </header>

        <div class="modal-body">
          <!-- Step 1: 粘贴内容或选择文件 -->
          <section class="input-section">
            <div class="section-bar">
              <div class="section-heading">
                <span class="step-badge">1</span>
                <label for="cfg-import-textarea" class="section-title">粘贴内容或选择文件</label>
                <span
                  v-if="sourceFileName"
                  class="file-badge mono-font"
                  :title="sourceFileName"
                  data-testid="cfg-import-filename"
                >
                  <SvgIcon name="file-text" :size="12" />
                  <span>{{ sourceFileName }}</span>
                </span>
              </div>
              <div class="section-actions">
                <button
                  v-if="rawText"
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :disabled="isBusy"
                  data-testid="cfg-import-clear"
                  @click="handleClearInput"
                >
                  <SvgIcon name="trash" :size="12" />
                  <span>清空</span>
                </button>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :disabled="isBusy"
                  data-testid="cfg-import-pick-file"
                  @click="handlePickFile"
                >
                  <span v-if="pickingFile" class="spinner-small" />
                  <SvgIcon v-else name="file-up" :size="13" />
                  <span>{{ pickingFile ? '读取中…' : '选择 .cfg 文件' }}</span>
                </button>
              </div>
            </div>

            <textarea
              id="cfg-import-textarea"
              v-model="rawText"
              class="cfg-textarea mono-font"
              rows="4"
              :disabled="applying"
              data-autofocus
              data-testid="cfg-import-textarea"
              placeholder="粘贴 .cfg 文件内容、分号拼接的控制台指令，或直接贴一条准星代码（CS... / CSGO-...）"
              @input="handleTextareaInput"
            />
          </section>

          <!-- 错误提示 -->
          <div
            v-if="errorMsg"
            class="status-banner is-error"
            role="alert"
            data-testid="cfg-import-error"
          >
            <SvgIcon name="alert-triangle" :size="15" class="banner-icon" />
            <div class="banner-content">{{ errorMsg }}</div>
          </div>

          <!-- 写入结果 -->
          <div
            v-if="applyResult"
            class="status-banner is-success"
            data-testid="cfg-import-result"
          >
            <SvgIcon name="shield-check" :size="16" class="banner-icon" />
            <div class="banner-content">
              <div class="banner-title">
                {{
                  applyResult.created
                    ? `已新建 autoexec.cfg 并写入 ${applyResult.applied_count} 项`
                    : `已写入 ${applyResult.applied_count} 项到 autoexec.cfg`
                }}
              </div>
              <div class="banner-meta">
                <span v-if="applyResult.skipped_count > 0">
                  跳过未选 {{ applyResult.skipped_count }} 项
                </span>
                <span v-if="applyResult.stripped_count > 0">
                  已拦截 {{ applyResult.stripped_count }} 条不安全/无效项
                </span>
              </div>
              <div v-if="applyResult.autoexec_path" class="banner-path mono-font" data-testid="cfg-import-target-path">
                写入文件：{{ applyResult.autoexec_path }}
              </div>
              <div v-if="applyResult.backup_path" class="banner-path mono-font" data-testid="cfg-import-backup-path">
                原文件备份：{{ applyResult.backup_path }}
              </div>
              <div v-if="applyResult.cs2_running" class="cs2-inline-hint" data-testid="cfg-import-cs2-hint">
                <SvgIcon name="terminal" :size="13" />
                <span>
                  CS2 正在运行，切回游戏控制台输入
                  <code class="mono-font">exec autoexec</code>
                  即可生效
                </span>
              </div>
            </div>
          </div>

          <!-- 预览阶段 CS2 运行非阻塞提示 -->
          <div
            v-else-if="preview?.cs2_running"
            class="status-banner is-info"
            data-testid="cfg-import-preview-cs2-hint"
          >
            <SvgIcon name="terminal" :size="14" class="banner-icon" />
            <div class="banner-content">
              CS2 正在运行，写入后在游戏控制台输入
              <code class="mono-font">exec autoexec</code>
              即可生效，无需关闭游戏。
            </div>
          </div>

          <!-- 其余后端提示 -->
          <div
            v-for="(warn, idx) in extraWarnings"
            :key="`warn-${idx}`"
            class="status-banner is-warning"
          >
            <SvgIcon name="info" :size="14" class="banner-icon" />
            <div class="banner-content">{{ warn }}</div>
          </div>

          <!-- 已拦截指令横幅（不可勾选，长列表可折叠） -->
          <section
            v-if="strippedItems.length > 0"
            class="stripped-banner"
            data-testid="cfg-import-stripped-banner"
          >
            <button
              type="button"
              class="stripped-header"
              :aria-expanded="strippedExpanded"
              data-testid="cfg-import-stripped-toggle"
              @click="toggleStrippedExpanded"
            >
              <div class="stripped-header-left">
                <SvgIcon name="shield-alert" :size="15" class="stripped-icon" />
                <span class="stripped-title">
                  已帮你去掉 {{ strippedItems.length }} 条不安全或无效的指令
                </span>
                <span class="stripped-group-pills">
                  <span
                    v-for="sg in strippedGroups"
                    :key="sg.category"
                    class="stripped-pill"
                  >
                    {{ sg.label }} {{ sg.items.length }}
                  </span>
                </span>
              </div>
              <span class="stripped-toggle-label">
                <span>{{ strippedExpanded ? '收起' : '查看原因' }}</span>
                <SvgIcon :name="strippedExpanded ? 'chevron-up' : 'chevron-down'" :size="14" />
              </span>
            </button>

            <div
              v-if="strippedExpanded"
              class="stripped-body"
              data-testid="cfg-import-stripped-list"
            >
              <div
                v-for="sg in strippedGroups"
                :key="sg.category"
                class="stripped-group"
                :data-strip-category="sg.category"
              >
                <div class="stripped-group-title">
                  <span>{{ sg.label }}</span>
                  <span class="count-chip">{{ sg.items.length }}</span>
                </div>
                <ul class="stripped-list">
                  <li
                    v-for="(item, idx) in sg.items"
                    :key="`${sg.category}-${item.line}-${idx}`"
                    class="stripped-row"
                  >
                    <span v-if="item.line > 0" class="line-tag mono-font">L{{ item.line }}</span>
                    <code class="stripped-cmd mono-font">{{ item.raw_line || item.command }}</code>
                    <span class="stripped-reason">{{ item.reason }}</span>
                  </li>
                </ul>
              </div>
            </div>
          </section>

          <!-- Step 2 & Diff 双栏工作区 -->
          <div class="import-workspace">
            <!-- 左栏：分类勾选 -->
            <section class="workspace-pane picker-pane" data-testid="cfg-import-picker">
              <div class="pane-header">
                <div class="section-heading">
                  <span class="step-badge">2</span>
                  <span class="section-title">勾选要导入的项目</span>
                </div>
                <div v-if="safeItems.length > 0" class="pane-tools">
                  <button
                    type="button"
                    class="link-btn"
                    :disabled="applying"
                    data-testid="cfg-import-select-all"
                    @click="selectAllSafeItems"
                  >
                    全选
                  </button>
                  <span class="tool-sep">/</span>
                  <button
                    type="button"
                    class="link-btn"
                    :disabled="applying"
                    data-testid="cfg-import-select-none"
                    @click="deselectAllSafeItems"
                  >
                    全不选
                  </button>
                </div>
              </div>

              <!-- 识别到的准星分享码 -->
              <div
                v-if="preview?.detected_share_code"
                class="sharecode-bar"
                data-testid="cfg-import-sharecode"
              >
                <SvgIcon name="target" :size="13" class="sharecode-icon" />
                <span class="sharecode-label">已识别准星代码</span>
                <code class="sharecode-value mono-font">{{ preview.detected_share_code }}</code>
              </div>

              <div class="pane-body">
                <div v-if="!rawText.trim()" class="empty-state">
                  <SvgIcon name="file-text" :size="22" class="empty-icon" />
                  <p>贴一段 CFG 或控制台命令进来，马上按分类列出来。</p>
                </div>

                <div v-else-if="previewLoading && !preview" class="empty-state">
                  <span class="spinner-small" />
                  <p>正在分析配置内容…</p>
                </div>

                <div v-else-if="categoryGroups.length === 0" class="empty-state">
                  <SvgIcon name="shield-alert" :size="22" class="empty-icon" />
                  <p>
                    {{
                      strippedItems.length > 0
                        ? '没有可安全导入的项目，上面的指令都已拦截。'
                        : '没有识别到可导入的指令，请检查内容格式。'
                    }}
                  </p>
                </div>

                <div v-else class="category-list">
                  <div
                    v-for="group in categoryGroups"
                    :key="group.category"
                    class="category-card"
                    :data-testid="`cfg-category-${group.category}`"
                  >
                    <div class="category-header">
                      <label class="category-check">
                        <input
                          type="checkbox"
                          :checked="group.allSelected"
                          :indeterminate.prop="group.indeterminate"
                          :disabled="applying"
                          :data-testid="`cfg-category-toggle-${group.category}`"
                          @change="toggleCategory(group)"
                        />
                        <span class="category-name">{{ group.label }}</span>
                      </label>
                      <div class="category-right">
                        <span
                          class="category-count mono-font"
                          :data-testid="`cfg-category-count-${group.category}`"
                        >
                          {{ group.selectedCount }}/{{ group.totalCount }}
                        </span>
                        <button
                          type="button"
                          class="icon-toggle"
                          :title="collapsedCategories.has(group.category) ? '展开' : '收起'"
                          :aria-expanded="!collapsedCategories.has(group.category)"
                          @click="toggleCategoryCollapse(group.category)"
                        >
                          <SvgIcon
                            :name="collapsedCategories.has(group.category) ? 'chevron-right' : 'chevron-down'"
                            :size="13"
                          />
                        </button>
                      </div>
                    </div>

                    <ul
                      v-if="!collapsedCategories.has(group.category)"
                      class="item-list"
                    >
                      <li
                        v-for="item in group.items"
                        :key="item.id"
                        class="item-row"
                      >
                        <label class="item-check">
                          <input
                            type="checkbox"
                            :checked="selectedSet.has(item.id)"
                            :disabled="applying"
                            :data-testid="`cfg-item-toggle-${item.id}`"
                            @change="toggleItem(item.id)"
                          />
                          <div class="item-info">
                            <div class="item-main">
                              <span class="item-label">{{ item.label || item.key }}</span>
                              <span v-if="item.value" class="item-value mono-font">{{ item.value }}</span>
                              <span v-if="item.line > 0" class="line-tag mono-font">L{{ item.line }}</span>
                            </div>
                            <code
                              v-if="item.command"
                              class="item-cmd mono-font"
                              :title="item.command"
                            >
                              {{ item.command }}
                            </code>
                          </div>
                        </label>
                      </li>
                    </ul>
                  </div>
                </div>
              </div>
            </section>

            <!-- 右栏：autoexec.cfg 改动预览 -->
            <section class="workspace-pane diff-pane" data-testid="cfg-import-diff">
              <div class="pane-header">
                <div class="section-heading">
                  <SvgIcon name="git-commit" :size="14" class="pane-icon" />
                  <span class="section-title">autoexec.cfg 改动预览</span>
                  <span v-if="preview && !preview.autoexec_exists" class="new-file-pill">将新建</span>
                  <span v-if="previewLoading && preview" class="updating-hint">更新中…</span>
                </div>
                <div v-if="preview && allDiffRows.length > 0" class="pane-tools">
                  <span class="stat-pill pill-add mono-font">+{{ diffStats.add }}</span>
                  <span v-if="diffStats.del > 0" class="stat-pill pill-del mono-font">-{{ diffStats.del }}</span>
                  <span v-if="diffStats.mod > 0" class="stat-pill pill-mod mono-font">~{{ diffStats.mod }}</span>
                  <button
                    type="button"
                    class="filter-chip"
                    :class="{ active: onlyChanges }"
                    data-testid="cfg-import-diff-filter"
                    @click="onlyChanges = !onlyChanges"
                  >
                    仅看改动
                  </button>
                </div>
              </div>

              <div class="pane-body diff-scroll">
                <div v-if="!preview" class="empty-state">
                  <SvgIcon name="git-commit" :size="22" class="empty-icon" />
                  <p>勾选左侧项目后，这里会实时显示 autoexec.cfg 的改动。</p>
                </div>

                <div v-else-if="!hasDiffChanges" class="empty-state">
                  <SvgIcon name="check" :size="20" class="empty-icon is-ok" />
                  <p>
                    {{
                      activeSelectedCount === 0
                        ? '当前未勾选任何项目，不会改动 autoexec.cfg。'
                        : '和现有 autoexec.cfg 一致，没有文本变动。'
                    }}
                  </p>
                </div>

                <table v-else class="diff-table mono-font" data-testid="cfg-import-diff-table">
                  <tbody>
                    <tr
                      v-for="row in visibleDiffRows"
                      :key="row.key"
                      class="diff-row"
                      :class="`row-${row.type}`"
                    >
                      <td class="diff-num">{{ row.oldLine }}</td>
                      <td class="diff-num">{{ row.newLine }}</td>
                      <td class="diff-sign">{{ row.sign }}</td>
                      <td class="diff-code">{{ row.content }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </section>
          </div>
        </div>

        <footer class="modal-footer">
          <span class="footer-summary" data-testid="cfg-import-summary">
            {{ footerSummaryText }}
          </span>
          <div class="footer-actions">
            <template v-if="applyResult">
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                data-testid="cfg-import-reset"
                @click="handleClearInput"
              >
                继续导入
              </button>
              <button
                type="button"
                class="btn btn-primary btn-sm"
                data-testid="cfg-import-done"
                @click="handleClose"
              >
                完成
              </button>
            </template>
            <template v-else>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="isBusy"
                @click="handleClose"
              >
                取消
              </button>
              <button
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="!canApply"
                data-testid="cfg-import-apply"
                @click="handleApply"
              >
                <span v-if="applying" class="spinner-small" />
                <SvgIcon v-else name="check" :size="13" />
                <span>{{ applying ? '写入中…' : '写入 autoexec.cfg' }}</span>
              </button>
            </template>
          </div>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.cfg-import-overlay {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: rgba(0, 0, 0, 0.58);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--space-4);
}

.cfg-import-dialog {
  width: min(960px, calc(100vw - 32px));
  height: min(628px, calc(100vh - 32px));
  max-height: calc(100vh - 32px);
  background: var(--bg-surface);
  border: 1px solid var(--stroke-2);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--divider);
  flex-shrink: 0;
}

.header-left {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.header-icon {
  color: var(--accent-light);
}

.scope-pill {
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  color: var(--accent-light);
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  white-space: nowrap;
}

.btn-close {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-control);
  border: none;
  background: transparent;
  color: var(--color-text-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-close:hover:not(:disabled) {
  background: var(--surface-4);
  color: var(--color-text);
}

.btn-close:disabled {
  opacity: 0.4;
  cursor: default;
}

.modal-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: var(--space-3) var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

/* ---- Step 1: 输入区 ---- */
.input-section {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  flex-shrink: 0;
}

.section-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.section-heading {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.step-badge {
  width: 18px;
  height: 18px;
  border-radius: var(--radius-full);
  background: var(--accent-subtle);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
  font-size: 11px;
  font-weight: 600;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.section-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.file-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 240px;
  padding: 2px 8px;
  border-radius: var(--radius-control);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  color: var(--color-text-secondary);
  font-size: 11.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.section-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.cfg-textarea {
  width: 100%;
  min-height: 78px;
  max-height: 150px;
  resize: vertical;
  padding: var(--space-2) 10px;
  background: var(--bg-app-alt);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-control);
  color: var(--color-text);
  font-size: 12px;
  line-height: 1.55;
  transition: var(--transition-fast);
}

.cfg-textarea::placeholder {
  color: var(--color-text-muted);
  font-family: var(--font-sans);
}

.cfg-textarea:hover:not(:disabled) {
  border-color: var(--border-control-hover);
}

.cfg-textarea:focus {
  outline: none;
  border-color: var(--border-active);
}

.cfg-textarea:disabled {
  opacity: 0.6;
}

/* ---- 状态横幅 ---- */
.status-banner {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  font-size: 12.5px;
  line-height: 1.5;
  flex-shrink: 0;
}

.status-banner.is-error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.status-banner.is-success {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--color-text);
}

.status-banner.is-success .banner-icon {
  color: var(--level-success);
}

.status-banner.is-info {
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--color-text-secondary);
}

.status-banner.is-info .banner-icon {
  color: var(--level-info);
}

.status-banner.is-warning {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--color-text-secondary);
}

.status-banner.is-warning .banner-icon {
  color: var(--level-warning);
}

.banner-icon {
  margin-top: 2px;
  flex-shrink: 0;
}

.banner-content {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.banner-content code {
  padding: 1px 5px;
  border-radius: var(--radius-xs);
  background: var(--surface-4);
  color: var(--color-text);
  font-size: 11.5px;
}

.banner-title {
  font-weight: 600;
  color: var(--color-text);
}

.banner-meta {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  font-size: 12px;
  color: var(--color-text-secondary);
}

.banner-path {
  font-size: 11.5px;
  color: var(--color-text-secondary);
  word-break: break-all;
}

.cs2-inline-hint {
  margin-top: var(--space-1);
  padding: 5px 8px;
  border-radius: var(--radius-control);
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--color-text);
  font-size: 12px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

/* ---- 已拦截指令横幅 ---- */
.stripped-banner {
  border-radius: var(--radius-md);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  overflow: hidden;
  flex-shrink: 0;
}

.stripped-header {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  background: transparent;
  border: none;
  color: var(--color-text);
  font-family: var(--font-sans);
  font-size: 12.5px;
  cursor: pointer;
  text-align: left;
  transition: var(--transition-fast);
}

.stripped-header:hover {
  background: var(--surface-2);
}

.stripped-header-left {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  min-width: 0;
}

.stripped-icon {
  color: var(--level-warning);
  flex-shrink: 0;
}

.stripped-title {
  font-weight: 600;
  color: var(--color-text);
}

.stripped-group-pills {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 4px;
}

.stripped-pill {
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  font-size: 11px;
  color: var(--color-text-secondary);
}

.stripped-toggle-label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.stripped-body {
  border-top: 1px solid var(--divider);
  padding: var(--space-2) var(--space-3);
  max-height: 156px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  background: var(--bg-app-alt);
}

.stripped-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.stripped-group-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--level-warning);
}

.count-chip {
  padding: 0 5px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  color: var(--color-text-secondary);
  font-size: 11px;
  font-weight: 500;
}

.stripped-list {
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.stripped-row {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
  line-height: 1.45;
  padding: 3px 6px;
  border-radius: var(--radius-control);
  background: var(--surface-1);
}

.stripped-cmd {
  color: var(--level-error);
  text-decoration: line-through;
  word-break: break-all;
}

.stripped-reason {
  color: var(--color-text-secondary);
}

/* ---- Step 2 + Diff 双栏工作区 ---- */
.import-workspace {
  flex: 1;
  min-height: 260px;
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 0.95fr);
  gap: var(--space-3);
}

.workspace-pane {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-card);
  overflow: hidden;
}

.pane-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  background: var(--bg-surface-alt);
  border-bottom: 1px solid var(--divider);
  flex-shrink: 0;
}

.pane-icon {
  color: var(--color-text-secondary);
}

.pane-tools {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.link-btn {
  background: transparent;
  border: none;
  color: var(--accent-light);
  font-family: var(--font-sans);
  font-size: 12px;
  cursor: pointer;
  padding: 2px 4px;
  border-radius: var(--radius-xs);
  transition: var(--transition-fast);
}

.link-btn:hover:not(:disabled) {
  background: var(--accent-subtle);
}

.link-btn:disabled {
  opacity: 0.45;
  cursor: default;
}

.tool-sep {
  color: var(--color-text-disabled);
  font-size: 11px;
}

.sharecode-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px var(--space-3);
  background: var(--tone-info-weak);
  border-bottom: 1px solid var(--divider);
  font-size: 12px;
  flex-shrink: 0;
}

.sharecode-icon {
  color: var(--accent-light);
}

.sharecode-label {
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.sharecode-value {
  color: var(--accent-light);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pane-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: var(--space-2);
}

.diff-scroll {
  padding: 0;
  background: var(--bg-app-alt);
}

.empty-state {
  height: 100%;
  min-height: 140px;
  padding: var(--space-4);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  color: var(--color-text-muted);
  font-size: 12.5px;
  text-align: center;
}

.empty-icon {
  color: var(--color-text-disabled);
}

.empty-icon.is-ok {
  color: var(--level-success);
}

/* ---- 分类与勾选条目 ---- */
.category-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.category-card {
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-md);
  background: var(--surface-1);
  overflow: hidden;
}

.category-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: 6px 10px;
  background: var(--surface-2);
}

.category-check {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  cursor: pointer;
  min-width: 0;
}

.category-check input,
.item-check input {
  accent-color: var(--accent);
  cursor: pointer;
  flex-shrink: 0;
}

.category-name {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--color-text);
}

.category-right {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.category-count {
  font-size: 11.5px;
  color: var(--color-text-secondary);
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
}

.icon-toggle {
  width: 22px;
  height: 22px;
  border: none;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.icon-toggle:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.item-list {
  list-style: none;
  border-top: 1px solid var(--divider);
}

.item-row {
  border-bottom: 1px solid var(--divider);
}

.item-row:last-child {
  border-bottom: none;
}

.item-check {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  padding: 6px 10px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.item-check:hover {
  background: var(--surface-2);
}

.item-check input {
  margin-top: 3px;
}

.item-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.item-main {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.item-label {
  font-size: 12.5px;
  color: var(--color-text);
  font-weight: 500;
}

.item-value {
  font-size: 11.5px;
  padding: 0 5px;
  border-radius: var(--radius-xs);
  background: var(--surface-3);
  color: var(--accent-light);
}

.line-tag {
  font-size: 11px;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.item-cmd {
  font-size: 11.5px;
  color: var(--color-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* ---- Diff 视图 ---- */
.new-file-pill {
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  background: var(--tone-success-weak);
  color: var(--level-success);
}

.updating-hint {
  font-size: 11px;
  color: var(--color-text-muted);
}

.stat-pill {
  font-size: 11.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--radius-sm);
}

.pill-add {
  background: var(--tone-success-weak);
  color: var(--level-success);
}

.pill-del {
  background: var(--tone-error-weak);
  color: var(--level-error);
}

.pill-mod {
  background: var(--status-warning-fill);
  color: var(--level-warning);
}

.filter-chip {
  height: 22px;
  padding: 0 8px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 11.5px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.filter-chip:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.filter-chip.active {
  background: var(--accent-subtle);
  border-color: var(--tone-info-stroke);
  color: var(--accent-light);
}

.diff-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 11.5px;
  line-height: 1.55;
}

.diff-row {
  border-bottom: 1px solid var(--surface-1);
}

.diff-num {
  width: 34px;
  text-align: right;
  padding: 1px 6px;
  color: var(--color-text-muted);
  background: var(--surface-1);
  user-select: none;
  vertical-align: top;
}

.diff-sign {
  width: 18px;
  text-align: center;
  font-weight: 600;
  user-select: none;
  vertical-align: top;
}

.diff-code {
  padding: 1px 8px 1px 2px;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  word-break: break-all;
}

.row-add {
  background: var(--status-success-fill);
}

.row-add .diff-sign,
.row-add .diff-code {
  color: var(--level-success);
}

.row-del {
  background: var(--status-error-fill);
}

.row-del .diff-sign,
.row-del .diff-code {
  color: var(--level-error);
}

/* ---- 页脚 ---- */
.modal-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: 10px var(--space-4);
  background: var(--bg-surface-alt);
  border-top: 1px solid var(--divider);
  flex-shrink: 0;
}

.footer-summary {
  font-size: 12px;
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.footer-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

@media (max-width: 760px) {
  .import-workspace {
    grid-template-columns: 1fr;
  }
}
</style>
