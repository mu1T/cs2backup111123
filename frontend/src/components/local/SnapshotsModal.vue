<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { SnapshotInfo, SnapshotIntegrityFile, SnapshotIntegrityReport, UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { useEscapeHandler } from '../../utils/modalStack'
import { useHibernationGuard } from '../../utils/hibernation'
import { verifySnapshotIntegrity } from '../../utils/wails'

const props = defineProps<{
  visible: boolean
  selectedUser: UserCardInfo | null
  selectedAccountId: string
  snapshots: SnapshotInfo[]
  snapshotsLoading: boolean
  actionLoading: boolean
  diffLoading: boolean
  newSnapshotNote: string
  compareBaseId: string
  saveNote: (snap: SnapshotInfo, note: string) => Promise<boolean>
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'update:newSnapshotNote', value: string): void
  (e: 'update:compareBaseId', value: string): void
  (e: 'create-snapshot'): void
  (e: 'toggle-pin', snap: SnapshotInfo): void
  (e: 'pair-action', snap: SnapshotInfo): void
  (e: 'open-diff', snap: SnapshotInfo): void
  (e: 'restore-snapshot', snap: SnapshotInfo): void
  (e: 'selective-restore-snapshot', snap: SnapshotInfo): void
  (e: 'delete-snapshot', snap: SnapshotInfo): void
}>()

interface SnapshotVerifyState {
  loading: boolean
  report: SnapshotIntegrityReport | null
  error: string
  expanded: boolean
}

const editingSnapId = ref('')
const editingSnapNote = ref('')
const verifyStates = ref<Record<string, SnapshotVerifyState>>({})
let verifyEpoch = 0

const anyVerifyLoading = computed(() =>
  Object.values(verifyStates.value).some((state) => state.loading)
)

useHibernationGuard(
  computed(() => props.visible && (anyVerifyLoading.value || Boolean(editingSnapId.value)))
)

const clearVerifyResults = () => {
  verifyEpoch++
  verifyStates.value = {}
}

watch(
  [() => props.visible, () => props.selectedAccountId],
  ([vis], [prevVis, prevAccount]) => {
    if (!vis || (prevVis && vis && props.selectedAccountId !== prevAccount)) {
      editingSnapId.value = ''
      editingSnapNote.value = ''
      clearVerifyResults()
    } else if (vis && !prevVis) {
      editingSnapId.value = ''
      editingSnapNote.value = ''
      clearVerifyResults()
    }
  }
)

watch(
  () => props.snapshots,
  (list) => {
    const validIds = new Set(list.map((s) => s.id))
    let changed = false
    const next: Record<string, SnapshotVerifyState> = {}
    for (const [id, st] of Object.entries(verifyStates.value)) {
      if (validIds.has(id)) {
        next[id] = st
      } else {
        changed = true
      }
    }
    if (changed) {
      verifyStates.value = next
    }
  }
)

const handleVerifySnapshot = async (snap: SnapshotInfo) => {
  if (!props.selectedAccountId || props.actionLoading) return
  if (verifyStates.value[snap.id]?.loading) return
  const epoch = verifyEpoch
  verifyStates.value = {
    ...verifyStates.value,
    [snap.id]: {
      loading: true,
      report: verifyStates.value[snap.id]?.report ?? null,
      error: '',
      expanded: verifyStates.value[snap.id]?.expanded ?? false,
    },
  }
  try {
    const report = await verifySnapshotIntegrity(props.selectedAccountId, snap.id)
    if (epoch !== verifyEpoch || !props.visible) return
    verifyStates.value = {
      ...verifyStates.value,
      [snap.id]: {
        loading: false,
        report,
        error: '',
        expanded: !report.healthy,
      },
    }
  } catch (err: any) {
    if (epoch !== verifyEpoch || !props.visible) return
    verifyStates.value = {
      ...verifyStates.value,
      [snap.id]: {
        loading: false,
        report: null,
        error: err?.message || String(err),
        expanded: false,
      },
    }
  }
}

const toggleVerifyDetails = (snapId: string) => {
  const cur = verifyStates.value[snapId]
  if (!cur) return
  verifyStates.value = {
    ...verifyStates.value,
    [snapId]: {
      ...cur,
      expanded: !cur.expanded,
    },
  }
}

const formatVerifySummary = (report: SnapshotIntegrityReport): string => {
  if (report.healthy) {
    return `校验通过，共 ${report.total_checked} 个文件`
  }
  const parts: string[] = []
  if (report.missing_count > 0) parts.push(`${report.missing_count} 项缺失`)
  if (report.tampered_count > 0) parts.push(`${report.tampered_count} 项被修改`)
  if (report.extra_count > 0) parts.push(`${report.extra_count} 项多余`)
  return parts.length > 0 ? `发现 ${parts.join('、')}` : '发现完整性异常'
}

const formatIntegrityStatusLabel = (status: string): string => {
  if (status === 'ok') return '正常'
  if (status === 'missing') return '缺失'
  if (status === 'tampered') return '被修改'
  if (status === 'extra') return '多余'
  return status
}

const formatIntegrityHashDetail = (file: SnapshotIntegrityFile): string => {
  if (file.status === 'tampered') {
    const exp = file.expected_prefix || '未知'
    const act = file.actual_prefix || '不可读'
    return `期望 ${exp} → 实际 ${act}`
  }
  if (file.status === 'missing') {
    return file.expected_prefix ? `期望 ${file.expected_prefix}` : '清单记录缺失'
  }
  if (file.status === 'extra') {
    return file.actual_prefix ? `实际 ${file.actual_prefix}` : '未在清单中登记'
  }
  return file.actual_prefix || file.expected_prefix || ''
}

const startEditSnapNote = (snap: SnapshotInfo) => {
  editingSnapId.value = snap.id
  editingSnapNote.value = snap.note || ''
}

const cancelEditSnapNote = () => {
  editingSnapId.value = ''
  editingSnapNote.value = ''
}

const saveEditSnapNote = async (snap: SnapshotInfo) => {
  const ok = await props.saveNote(snap, editingSnapNote.value)
  if (ok) {
    editingSnapId.value = ''
    editingSnapNote.value = ''
  }
}

const closeModal = () => {
  editingSnapId.value = ''
  editingSnapNote.value = ''
  clearVerifyResults()
  emit('close')
}

const formatBytes = (bytes: number) => {
  if (!bytes || bytes <= 0) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return parseFloat((bytes / Math.pow(k, i)).toFixed(1)) + ' ' + sizes[i]
}

const formatDateTime = (iso: string) => {
  if (!iso) return ''
  try {
    const d = new Date(iso)
    if (isNaN(d.getTime())) return iso
    return d.toLocaleString('zh-CN', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    })
  } catch {
    return iso
  }
}

useEscapeHandler(
  computed(() => props.visible),
  () => {
    if (editingSnapId.value) {
      cancelEditSnapNote()
    } else {
      closeModal()
    }
  }
)
</script>

<template>
  <!-- Snapshots & Diff Modal Dialog (Opened from CommandBar) -->
  <div v-if="visible" class="modal-overlay" @click.self="closeModal">
    <div class="snapshots-modal-container" role="dialog" aria-modal="true" aria-labelledby="snapshots-modal-title">
      <div class="snapshots-modal-header">
        <div class="snapshots-modal-title">
          <SvgIcon name="clock" size="16" class="text-accent" />
          <span id="snapshots-modal-title">历史备份与快照对比</span>
          <span v-if="selectedUser" class="snapshots-modal-account mono-font">({{ selectedUser.username }} - {{ selectedAccountId }})</span>
        </div>
        <button class="shield-close-btn" title="关闭" @click="closeModal">
          <SvgIcon name="close" size="14" />
        </button>
      </div>

      <div class="snapshots-modal-toolbar">
        <div class="create-snap-box">
          <input
            :value="newSnapshotNote"
            type="text"
            class="winui-input snap-note-input"
            placeholder="备注（可选）"
            @input="emit('update:newSnapshotNote', ($event.target as HTMLInputElement).value)"
            @keyup.enter="emit('create-snapshot')"
          />
          <button
            class="btn-winui-primary btn-sm"
            :disabled="actionLoading"
            @click="emit('create-snapshot')"
          >
            <SvgIcon name="plus" size="13" />
            <span>创建新快照</span>
          </button>
        </div>
        <div v-if="compareBaseId" class="snap-compare-banner">
          <span>
            已选对比基准 <strong class="mono-font">{{ compareBaseId }}</strong>，点击其他快照的「与基准对比」即可查看差异
          </span>
          <button class="btn-winui-ctrl btn-xs" @click="emit('update:compareBaseId', '')">
            取消选择
          </button>
        </div>
      </div>

      <div class="snapshots-modal-body">
        <div v-if="snapshotsLoading" class="snapshot-loading-box">
          <div class="spinner-small"></div>
          <span>正在读取历史快照...</span>
        </div>
        <div v-else-if="snapshots.length === 0" class="snapshot-empty-box">
          <SvgIcon name="clock" size="28" class="text-muted" />
          <h5>还没有历史快照</h5>
          <p>在上面填个备注，点「创建新快照」就能留存一版配置。</p>
        </div>
        <div v-else class="snapshots-list">
          <div
            v-for="(snap, index) in snapshots"
            :key="snap.id"
            class="snapshot-item-card"
            :class="{ 'is-pinned': snap.pinned, 'is-compare-base': compareBaseId === snap.id }"
          >
            <div class="snap-card-main">
            <div class="snap-info-col">
              <div class="snap-id-line">
                <span class="snap-id-badge mono-font">{{ snap.id }}</span>
                <span v-if="snap.pinned" class="snap-pinned-badge" title="置顶：自动清理时跳过这个快照">
                  <SvgIcon name="pin" size="11" />
                  置顶
                </span>
                <span v-if="index === 0" class="snap-latest-badge" title="最近一次备份，局域网共享给对方的就是这一版">最近</span>
                <span v-if="compareBaseId === snap.id" class="snap-base-badge">对比基准</span>
                <span class="snap-time">{{ formatDateTime(snap.created_at) }}</span>
                <span class="snap-meta">{{ snap.total_files }} 个文件 · {{ formatBytes(snap.total_bytes) }}</span>
              </div>
              <div v-if="editingSnapId === snap.id" class="snap-note-edit-row">
                <input
                  v-model="editingSnapNote"
                  type="text"
                  class="winui-input snap-inline-note-input"
                  placeholder="输入快照备注（留空清空备注）"
                  @keyup.enter="saveEditSnapNote(snap)"
                  @keyup.esc.stop="cancelEditSnapNote"
                />
                <button
                  class="btn-winui-primary btn-xs"
                  :disabled="actionLoading"
                  @click="saveEditSnapNote(snap)"
                >
                  保存
                </button>
                <button
                  class="btn-winui-ctrl btn-xs"
                  :disabled="actionLoading"
                  @click="cancelEditSnapNote"
                >
                  取消
                </button>
              </div>
              <div v-else class="snap-note-line">
                <SvgIcon :name="snap.note ? 'file-text' : 'backup'" size="12" class="text-muted" />
                <span class="snap-note-text">{{ snap.note || '自动备份（无备注）' }}</span>
                <button
                  class="snap-note-edit-btn"
                  :disabled="actionLoading"
                  title="修改快照备注"
                  @click="startEditSnapNote(snap)"
                >
                  <SvgIcon name="edit" size="11" />
                </button>
              </div>
              <div v-if="snap.launch_options_captured" class="snap-launch-line" :title="snap.launch_options || '（空）'">
                <SvgIcon name="terminal" size="11" class="text-muted" />
                <span class="snap-launch-label">启动项：</span>
                <span class="snap-launch-val mono-font">{{ snap.launch_options || '（空）' }}</span>
              </div>
            </div>
            <div class="snap-actions-row">
              <button
                class="btn-winui-ctrl btn-sm"
                :class="{ 'btn-pin-active': snap.pinned }"
                :disabled="actionLoading"
                :title="snap.pinned ? '取消置顶（会参与自动清理）' : '置顶（自动清理时跳过）'"
                @click="emit('toggle-pin', snap)"
              >
                <SvgIcon name="pin" size="12" />
                <span>{{ snap.pinned ? '取消置顶' : '置顶' }}</span>
              </button>
              <button
                v-if="snapshots.length >= 2"
                class="btn-winui-ctrl btn-sm"
                :class="{ 'btn-pair-active': compareBaseId && compareBaseId !== snap.id }"
                :disabled="actionLoading || diffLoading"
                :title="compareBaseId === snap.id ? '取消对比基准' : compareBaseId ? `将此快照与基准 [${compareBaseId}] 对比` : '设为双快照对比基准'"
                @click="emit('pair-action', snap)"
              >
                <SvgIcon name="columns" size="12" />
                <span>{{ compareBaseId === snap.id ? '取消基准' : compareBaseId ? '与基准对比' : '设为基准' }}</span>
              </button>
              <button
                class="btn-winui-ctrl btn-sm"
                :disabled="actionLoading || Boolean(verifyStates[snap.id]?.loading) || !selectedAccountId"
                :data-testid="`btn-verify-snapshot-${snap.id}`"
                title="重新核对快照内每个文件的 SHA-256 哈希，检查是否缺失或被修改"
                @click="handleVerifySnapshot(snap)"
              >
                <span v-if="verifyStates[snap.id]?.loading" class="spinner-small"></span>
                <SvgIcon v-else name="shield" size="12" />
                <span>{{ verifyStates[snap.id]?.loading ? '核验中…' : '核验完整性' }}</span>
              </button>
              <button
                class="btn-winui-ctrl btn-sm"
                :disabled="actionLoading || diffLoading"
                title="和当前本地配置对比"
                @click="emit('open-diff', snap)"
              >
                <SvgIcon name="columns" size="12" />
                <span>对比本地</span>
              </button>
              <button
                class="btn-winui-ctrl btn-sm"
                :disabled="actionLoading"
                title="还原此快照版本"
                @click="emit('restore-snapshot', snap)"
              >
                <SvgIcon name="restore" size="12" />
                <span>还原</span>
              </button>
              <button
                class="btn-winui-ctrl btn-sm"
                :disabled="actionLoading"
                title="按分类选择性还原此快照（可保留画质等设置）"
                @click="emit('selective-restore-snapshot', snap)"
              >
                <SvgIcon name="sliders" size="12" />
                <span>选择性还原</span>
              </button>
              <button
                class="btn-winui-ctrl btn-sm btn-danger-ctrl"
                :disabled="actionLoading"
                title="删除此快照"
                @click="emit('delete-snapshot', snap)"
              >
                <SvgIcon name="trash" size="12" />
                <span>删除</span>
              </button>
            </div>
            </div>

            <div
              v-if="verifyStates[snap.id] && (verifyStates[snap.id].error || verifyStates[snap.id].report)"
              class="snap-verify-panel"
              :data-testid="`snap-verify-panel-${snap.id}`"
            >
              <div
                v-if="verifyStates[snap.id].error"
                class="snap-verify-error"
                role="alert"
                :data-testid="`snap-verify-error-${snap.id}`"
              >
                <SvgIcon name="alert-triangle" size="12" />
                <span>完整性核验失败：{{ verifyStates[snap.id].error }}</span>
              </div>
              <template v-else-if="verifyStates[snap.id].report">
                <div class="snap-verify-summary-row">
                  <div class="snap-verify-summary-left">
                    <span
                      class="snap-verify-badge"
                      :class="verifyStates[snap.id].report!.healthy ? 'is-healthy' : 'is-unhealthy'"
                      :data-testid="`snap-verify-badge-${snap.id}`"
                    >
                      <SvgIcon
                        :name="verifyStates[snap.id].report!.healthy ? 'check' : 'alert-triangle'"
                        size="12"
                      />
                      <span>{{ formatVerifySummary(verifyStates[snap.id].report!) }}</span>
                    </span>
                    <span
                      v-if="verifyStates[snap.id].report!.skipped_count > 0"
                      class="snap-verify-skipped"
                    >
                      （含 {{ verifyStates[snap.id].report!.skipped_count }} 项受保护路径已跳过）
                    </span>
                  </div>
                  <button
                    v-if="verifyStates[snap.id].report!.files.length > 0"
                    type="button"
                    class="snap-verify-toggle"
                    :data-testid="`snap-verify-toggle-${snap.id}`"
                    @click="toggleVerifyDetails(snap.id)"
                  >
                    <span>
                      {{ verifyStates[snap.id].expanded ? '收起文件明细' : `查看明细 (${verifyStates[snap.id].report!.files.length})` }}
                    </span>
                    <SvgIcon
                      :name="verifyStates[snap.id].expanded ? 'chevron-up' : 'chevron-down'"
                      size="12"
                    />
                  </button>
                </div>

                <div
                  v-if="verifyStates[snap.id].expanded && verifyStates[snap.id].report!.files.length > 0"
                  class="snap-verify-files"
                  :data-testid="`snap-verify-files-${snap.id}`"
                >
                  <div
                    v-for="file in verifyStates[snap.id].report!.files"
                    :key="`${snap.id}-${file.status}-${file.rel_path}`"
                    class="verify-file-row"
                    :class="`status-${file.status}`"
                    :data-testid="`snap-verify-file-${file.status}`"
                  >
                    <span class="verify-status-pill" :class="`status-${file.status}`">
                      {{ formatIntegrityStatusLabel(file.status) }}
                    </span>
                    <span class="verify-file-path mono-font" :title="file.rel_path">{{ file.rel_path }}</span>
                    <span v-if="formatIntegrityHashDetail(file)" class="verify-file-hash mono-font">
                      {{ formatIntegrityHashDetail(file) }}
                    </span>
                  </div>
                </div>
              </template>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.modal-overlay {
  position: fixed;
  inset: 0;
  padding: 24px;
  background-color: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
  backdrop-filter: blur(2px);
}

.snapshots-modal-container {
  width: clamp(800px, 82vw, 1320px);
  max-width: calc(100vw - 32px);
  max-height: calc(100vh - 36px);
  background: #2c2c2c;
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: var(--radius-card);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  box-shadow: var(--shadow-dialog);
}

.snapshots-modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  border-bottom: 1px solid var(--surface-4);
}

.snapshots-modal-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 600;
  color: #ffffff;
}

.snapshots-modal-account {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.5);
  font-weight: normal;
}

.shield-close-btn {
  background: none;
  border: none;
  color: var(--color-text-secondary);
  font-size: 16px;
  cursor: pointer;
  padding: 4px;
  display: flex;
  align-items: center;
}

.shield-close-btn:hover {
  color: #ffffff;
}

.snapshots-modal-toolbar {
  padding: 12px 18px;
  border-bottom: 1px solid var(--surface-3);
  background: var(--surface-1);
}

.create-snap-box {
  display: flex;
  align-items: center;
  gap: 8px;
}

.snap-note-input {
  flex: 1;
}

.winui-input {
  flex: 1;
  min-width: 0;
  height: 32px;
  padding: 0 10px;
  font-size: 12px;
  color: #ffffff;
  background: rgba(0, 0, 0, 0.3);
  border: 1px solid var(--stroke-2);
  border-radius: 6px;
  outline: none;
  transition: all 0.15s ease;
}

.winui-input:focus {
  border-color: #0078d4;
  box-shadow: 0 0 0 1px #0078d4;
  background: rgba(0, 0, 0, 0.4);
}

.btn-winui-ctrl {
  height: 32px;
  padding: 0 10px;
  font-size: 12px;
  font-weight: 500;
  color: #ffffff;
  background: var(--surface-3);
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
  white-space: nowrap;
  flex-shrink: 0;
  transition: all 0.15s ease;
}

.btn-winui-ctrl:hover:not(:disabled) {
  background: rgba(255, 255, 255, 0.11);
  border-color: rgba(255, 255, 255, 0.16);
}

.btn-winui-ctrl:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.btn-danger-ctrl {
  color: #f87171;
}

.btn-danger-ctrl:hover:not(:disabled) {
  background: rgba(239, 68, 68, 0.15);
  border-color: rgba(239, 68, 68, 0.3);
}

.btn-sm {
  height: 30px;
  padding: 0 10px;
  font-size: 12px;
}

.btn-xs {
  height: 26px;
  padding: 0 8px;
  font-size: 11px;
}

.snapshots-modal-body {
  padding: 14px 18px;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.snapshot-loading-box,
.snapshot-empty-box {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  flex: 1;
  background-color: rgba(0, 0, 0, 0.2);
  border-radius: 6px;
  padding: 30px 10px;
  gap: 8px;
  color: rgba(255, 255, 255, 0.6);
  font-size: 13px;
  text-align: center;
}

.snapshot-empty-box h5 {
  font-size: 14px;
  font-weight: 600;
  color: #ffffff;
  margin: 0;
}

.snapshot-empty-box p {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.5);
  margin: 0;
}

.snapshots-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.snapshot-item-card {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 8px;
  padding: 10px 12px;
  background: rgba(255, 255, 255, 0.03);
  border: 1px solid var(--surface-3);
  border-radius: 6px;
  transition: all 0.15s ease;
}

.snap-card-main {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.snapshot-item-card:hover {
  background: var(--surface-3);
  border-color: var(--stroke-2);
}

.snapshot-item-card.is-pinned {
  border-color: rgba(245, 158, 11, 0.35);
  background: rgba(245, 158, 11, 0.05);
}

.snapshot-item-card.is-compare-base {
  border-color: rgba(96, 165, 250, 0.55);
  background: rgba(59, 130, 246, 0.08);
}

.snap-info-col {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.snap-id-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 8px;
  font-size: 12px;
}

.snap-id-badge {
  font-weight: 600;
  color: #60a5fa;
  background: rgba(59, 130, 246, 0.15);
  border: 1px solid rgba(59, 130, 246, 0.3);
  padding: 1px 5px;
  border-radius: 4px;
  font-size: 12px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
  flex-shrink: 0;
}

.snap-latest-badge {
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.3px;
  color: var(--accent);
  background: color-mix(in srgb, var(--accent) 14%, transparent);
  border: 1px solid color-mix(in srgb, var(--accent) 40%, transparent);
  border-radius: 999px;
  padding: 0 6px;
  line-height: 16px;
  flex-shrink: 0;
}

.snap-pinned-badge {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
  color: #fbbf24;
  background: rgba(245, 158, 11, 0.16);
  border: 1px solid rgba(245, 158, 11, 0.32);
  white-space: nowrap;
  flex-shrink: 0;
}

.snap-base-badge {
  display: inline-flex;
  align-items: center;
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
  color: #93c5fd;
  background: rgba(59, 130, 246, 0.2);
  border: 1px solid rgba(96, 165, 250, 0.4);
  white-space: nowrap;
  flex-shrink: 0;
}

.snap-time {
  color: rgba(255, 255, 255, 0.5);
  white-space: nowrap;
  flex-shrink: 0;
}

.snap-meta {
  color: rgba(255, 255, 255, 0.4);
  white-space: nowrap;
  flex-shrink: 0;
}

.snap-note-line {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: rgba(255, 255, 255, 0.7);
}

.snap-actions-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 6px;
}

.snap-compare-banner {
  margin-top: 8px;
  padding: 6px 10px;
  border-radius: 6px;
  background: rgba(59, 130, 246, 0.12);
  border: 1px solid rgba(96, 165, 250, 0.3);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  color: #bfdbfe;
}

.snap-note-edit-row {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 2px;
}

.snap-inline-note-input {
  flex: 1;
  min-width: 140px;
  height: 26px;
  padding: 2px 8px;
  font-size: 12px;
}

.snap-note-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.snap-launch-line {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  color: var(--color-text-muted);
  min-width: 0;
}

.snap-launch-label {
  flex-shrink: 0;
}

.snap-launch-val {
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.snap-note-edit-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: rgba(255, 255, 255, 0.45);
  cursor: pointer;
  transition: all 0.12s ease;
}

.snap-note-edit-btn:hover {
  color: #ffffff;
  background: rgba(255, 255, 255, 0.08);
  border-color: rgba(255, 255, 255, 0.12);
}

.btn-pin-active {
  color: #fbbf24;
  border-color: rgba(245, 158, 11, 0.4);
  background: rgba(245, 158, 11, 0.12);
}

.btn-pair-active {
  color: #93c5fd;
  border-color: rgba(96, 165, 250, 0.45);
  background: rgba(59, 130, 246, 0.14);
}

.mono-font {
  font-family: var(--font-mono);
}

.text-accent {
  color: var(--accent-cs2);
}

.spinner-small {
  --spinner-border: rgba(255, 255, 255, 0.2);
  --spinner-top: var(--accent-cs2);
}

.snap-verify-panel {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-top: 8px;
  border-top: 1px solid var(--divider);
}

.snap-verify-error {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 8px;
  border-radius: var(--radius-control);
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  font-size: 11.5px;
}

.snap-verify-summary-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.snap-verify-summary-left {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.snap-verify-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 8px;
  border-radius: var(--radius-control);
  font-size: 11.5px;
  font-weight: 500;
}

.snap-verify-badge.is-healthy {
  color: var(--level-success);
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
}

.snap-verify-badge.is-unhealthy {
  color: var(--level-warning);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
}

.snap-verify-skipped {
  font-size: 11px;
  color: var(--color-text-muted);
}

.snap-verify-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 8px;
  border-radius: var(--radius-control);
  border: 1px solid var(--stroke-1);
  background: var(--surface-2);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.snap-verify-toggle:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.snap-verify-files {
  display: flex;
  flex-direction: column;
  gap: 3px;
  max-height: 180px;
  overflow-y: auto;
  padding: 6px 8px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--border-control);
}

.verify-file-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11.5px;
  line-height: 1.45;
  padding: 2px 4px;
  border-radius: var(--radius-xs);
}

.verify-status-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 44px;
  padding: 0 5px;
  border-radius: var(--radius-xs);
  font-size: 10.5px;
  font-weight: 600;
  flex-shrink: 0;
}

.verify-status-pill.status-ok {
  color: var(--level-success);
  background: var(--status-success-fill);
}

.verify-status-pill.status-missing {
  color: var(--level-error);
  background: var(--status-error-fill);
}

.verify-status-pill.status-tampered {
  color: var(--level-warning);
  background: var(--status-warning-fill);
}

.verify-status-pill.status-extra {
  color: var(--level-info);
  background: var(--tone-info-weak);
}

.verify-file-path {
  flex: 1;
  min-width: 0;
  color: var(--color-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.verify-file-hash {
  color: var(--color-text-muted);
  font-size: 11px;
  flex-shrink: 0;
}
</style>
