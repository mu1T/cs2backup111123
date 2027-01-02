<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type {
  EnterNetcafeRequest,
  NetcafeSessionStatus,
  NetcafeSourceType,
  UserCardInfo,
} from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { useEscapeHandler } from '../../utils/modalStack'
import { useFocusTrap } from '../../utils/a11y'
import { formatDate } from '../../utils/format'

const props = withDefaults(
  defineProps<{
    visible: boolean
    status: NetcafeSessionStatus | null
    users: UserCardInfo[]
    backedUpAccounts: string[]
    remoteBackups?: UserCardInfo[]
    selectedAccountId: string
    busy: boolean
    errorMsg?: string
    pickZip: () => Promise<string>
  }>(),
  {
    remoteBackups: () => [],
    errorMsg: '',
  }
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'enter', req: EnterNetcafeRequest): void
  (e: 'exit', opts: { deleteTempImport: boolean; skipLaunchOptions: boolean }): void
}>()

const dialogRef = ref<HTMLElement | null>(null)
const isOpen = computed(() => props.visible)
useEscapeHandler(isOpen, () => {
  if (!props.busy) emit('close')
})
useFocusTrap(isOpen, dialogRef)

const targetAccountId = ref('')
const sourceType = ref<NetcafeSourceType>('zip')
const zipPath = ref('')
const sourceBackupId = ref('')
const applyUserdata730 = ref(true)
const applyGameCfg = ref(true)
const applyLaunchOptions = ref(false)
const pickingZip = ref(false)

// 退出阶段选项
const deleteTempImport = ref(true)
const skipLaunchOptions = ref(false)

const isActive = computed(() => Boolean(props.status?.active))

const backupSources = computed(() => {
  const seen = new Set<string>()
  const list: Array<{ id: string; label: string }> = []

  for (const id of props.backedUpAccounts) {
    if (!id || seen.has(id)) continue
    seen.add(id)
    const user = props.users.find((u) => u.account_id === id)
    const remote = props.remoteBackups.find((r) => r.account_id === id)
    const label = user
      ? `${user.username || id} (${id})`
      : remote
        ? `${remote.username || '便携/远程备份'} (${id})`
        : id
    list.push({ id, label })
  }
  for (const r of props.remoteBackups) {
    if (!r.account_id || seen.has(r.account_id)) continue
    seen.add(r.account_id)
    list.push({ id: r.account_id, label: `${r.username || '便携/远程备份'} (${r.account_id})` })
  }
  return list
})

const initForm = () => {
  const preferred =
    props.selectedAccountId &&
    props.selectedAccountId !== 'game_cfg' &&
    props.users.some((u) => u.account_id === props.selectedAccountId)
      ? props.selectedAccountId
      : props.users[0]?.account_id || ''
  targetAccountId.value = preferred
  sourceType.value = 'zip'
  zipPath.value = ''
  sourceBackupId.value = backupSources.value[0]?.id || ''
  applyUserdata730.value = true
  applyGameCfg.value = true
  applyLaunchOptions.value = false
  deleteTempImport.value = true
  skipLaunchOptions.value = false
}

watch(
  () => props.visible,
  (vis) => {
    if (vis) initForm()
  },
  { immediate: true }
)

const handlePickZip = async () => {
  if (pickingZip.value || props.busy) return
  pickingZip.value = true
  try {
    const picked = await props.pickZip()
    if (picked) {
      zipPath.value = picked
    }
  } finally {
    pickingZip.value = false
  }
}

const zipFilename = computed(() => {
  if (!zipPath.value) return ''
  const parts = zipPath.value.split(/[\\/]/)
  return parts[parts.length - 1] || zipPath.value
})

const canEnter = computed(() => {
  if (props.busy || isActive.value) return false
  if (!targetAccountId.value) return false
  if (!applyUserdata730.value && !applyGameCfg.value && !applyLaunchOptions.value) return false
  if (sourceType.value === 'zip') return Boolean(zipPath.value.trim())
  return Boolean(sourceBackupId.value.trim())
})

const handleEnter = () => {
  if (!canEnter.value) return
  emit('enter', {
    target_account_id: targetAccountId.value,
    source_type: sourceType.value,
    zip_path: sourceType.value === 'zip' ? zipPath.value.trim() : undefined,
    source_backup_id: sourceType.value === 'backup' ? sourceBackupId.value.trim() : undefined,
    apply_userdata_730: applyUserdata730.value,
    apply_game_cfg: applyGameCfg.value,
    apply_launch_options: applyLaunchOptions.value,
  })
}

const handleExit = () => {
  if (props.busy || !isActive.value) return
  emit('exit', {
    deleteTempImport: deleteTempImport.value,
    skipLaunchOptions: skipLaunchOptions.value,
  })
}

const accountLabel = (accountId?: string): string => {
  if (!accountId) return '未知账号'
  const u = props.users.find((x) => x.account_id === accountId)
  return u ? `${u.username || accountId} (${accountId})` : accountId
}
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="netcafe-overlay" @click.self="!busy && emit('close')">
      <div
        ref="dialogRef"
        class="netcafe-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="netcafe-modal-title"
        tabindex="-1"
        data-testid="netcafe-session-modal"
      >
        <header class="modal-header">
          <div class="header-left">
            <SvgIcon name="laptop" :size="16" />
            <div>
              <h3 id="netcafe-modal-title" class="modal-title">网吧临时模式</h3>
              <p class="header-sub">临时借用这台电脑打游戏，走之前一键无痕还原</p>
            </div>
          </div>
          <button
            type="button"
            class="btn-icon-close"
            :disabled="busy"
            title="关闭 (Esc)"
            @click="emit('close')"
          >
            <SvgIcon name="close" :size="14" />
          </button>
        </header>

        <div class="modal-body">
          <!-- 3 步流程简述 -->
          <ol class="flow-steps" data-testid="netcafe-flow-explain">
            <li><strong>先给这台电脑留底</strong>：自动保存原机账号配置、CFG 清单和启动项。</li>
            <li><strong>套用你的配置</strong>：从便携 ZIP 或已有备份写入你的个人设置。</li>
            <li><strong>走之前一键还原</strong>：恢复原机配置，只清掉你新增的临时文件，不留痕迹。</li>
          </ol>

          <div v-if="errorMsg" class="error-box" role="alert" data-testid="netcafe-error-banner">
            <SvgIcon name="alert-triangle" :size="14" />
            <span>{{ errorMsg }}</span>
          </div>

          <!-- 场景 A：已有进行中的网吧会话 -->
          <template v-if="isActive && status">
            <div class="active-card" data-testid="netcafe-active-detail">
              <div class="active-head">
                <SvgIcon name="shield-alert" :size="16" />
                <span>网吧临时模式进行中（重开软件状态也会保留）</span>
              </div>
              <div class="meta-grid">
                <span class="meta-k">目标账号</span>
                <span class="meta-v">{{ accountLabel(status.target_account_id) }}</span>
                <span class="meta-k">配置来源</span>
                <span class="meta-v">{{ status.source_label || status.source_id || '便携包' }}</span>
                <span class="meta-k">开始时间</span>
                <span class="meta-v">{{ formatDate(status.started_at || '') || status.started_at }}</span>
                <span class="meta-k">原机留底</span>
                <span class="meta-v">
                  {{ status.baseline_had_730 ? '已留底 730' : '原机无 730' }} ·
                  {{ status.baseline_had_cfg ? `已留底 ${status.baseline_cfg_inventory.length} 个 CFG` : '原机无 CFG' }}
                </span>
                <span v-if="status.added_cfg_files.length > 0" class="meta-k">新增临时 CFG</span>
                <span v-if="status.added_cfg_files.length > 0" class="meta-v mono-font">
                  {{ status.added_cfg_files.slice(0, 4).join('、') }}
                  <template v-if="status.added_cfg_files.length > 4">
                    等 {{ status.added_cfg_files.length }} 个
                  </template>
                </span>
              </div>
            </div>

            <div class="exit-options">
              <label v-if="status.temp_imported_source_id" class="check-row">
                <input
                  v-model="deleteTempImport"
                  type="checkbox"
                  :disabled="busy"
                  data-testid="netcafe-delete-temp-import"
                />
                <span>同时删除本次临时导入的便携包备份记录</span>
              </label>

              <label v-if="status.launch_options_modified" class="check-row">
                <input
                  v-model="skipLaunchOptions"
                  type="checkbox"
                  :disabled="busy"
                  data-testid="netcafe-skip-launch-options"
                />
                <span>跳过启动项还原（如果此刻不便关闭 Steam 时勾选）</span>
              </label>
            </div>
          </template>

          <!-- 场景 B：准备进入网吧模式 -->
          <template v-else>
            <div class="field-group">
              <label for="netcafe-target-account" class="field-label">应用到本机哪个 Steam 账号</label>
              <select
                id="netcafe-target-account"
                v-model="targetAccountId"
                class="select-control"
                :disabled="busy || users.length === 0"
                data-testid="netcafe-target-select"
              >
                <option v-if="users.length === 0" value="">未检测到 Steam 账号</option>
                <option v-for="u in users" :key="u.account_id" :value="u.account_id">
                  {{ u.username || u.account_id }} ({{ u.account_id }})
                </option>
              </select>
            </div>

            <div class="field-group">
              <span class="field-label">你的配置来源</span>
              <div class="source-tabs">
                <button
                  type="button"
                  class="source-tab"
                  :class="{ active: sourceType === 'zip' }"
                  :disabled="busy"
                  data-testid="netcafe-source-zip"
                  @click="sourceType = 'zip'"
                >
                  <SvgIcon name="archive" :size="14" />
                  <span>便携配置包 (ZIP)</span>
                </button>
                <button
                  type="button"
                  class="source-tab"
                  :class="{ active: sourceType === 'backup' }"
                  :disabled="busy"
                  data-testid="netcafe-source-backup"
                  @click="sourceType = 'backup'"
                >
                  <SvgIcon name="hard-drive" :size="14" />
                  <span>已有账号备份</span>
                </button>
              </div>

              <div v-if="sourceType === 'zip'" class="source-box">
                <div class="zip-row">
                  <div class="zip-path mono-font" :title="zipPath" data-testid="netcafe-zip-path">
                    {{ zipFilename || '尚未选择便携配置包 (.zip)' }}
                  </div>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    :disabled="busy || pickingZip"
                    data-testid="netcafe-pick-zip-btn"
                    @click="handlePickZip"
                  >
                    <SvgIcon name="folder" :size="13" />
                    <span>{{ pickingZip ? '选择中...' : '选择 ZIP' }}</span>
                  </button>
                </div>
              </div>

              <div v-else class="source-box">
                <select
                  v-if="backupSources.length > 0"
                  v-model="sourceBackupId"
                  class="select-control"
                  :disabled="busy"
                  data-testid="netcafe-backup-select"
                >
                  <option v-for="item in backupSources" :key="item.id" :value="item.id">
                    {{ item.label }}
                  </option>
                </select>
                <p v-else class="empty-source" data-testid="netcafe-no-backups">
                  本地暂无可用备份，请切换到「便携配置包 (ZIP)」选择你的配置包。
                </p>
              </div>
            </div>

            <div class="field-group">
              <span class="field-label">本次套用内容</span>
              <div class="apply-checks">
                <label class="check-row">
                  <input
                    v-model="applyUserdata730"
                    type="checkbox"
                    :disabled="busy"
                    data-testid="netcafe-apply-730"
                  />
                  <span>账号配置（键位、灵敏度、画质等 730）</span>
                </label>
                <label class="check-row">
                  <input
                    v-model="applyGameCfg"
                    type="checkbox"
                    :disabled="busy"
                    data-testid="netcafe-apply-cfg"
                  />
                  <span>游戏通用 CFG（退出时会自动删掉你新增的文件）</span>
                </label>
                <label class="check-row">
                  <input
                    v-model="applyLaunchOptions"
                    type="checkbox"
                    :disabled="busy"
                    data-testid="netcafe-apply-lo"
                  />
                  <span>Steam 启动项（需先关闭 Steam）</span>
                </label>
              </div>
            </div>
          </template>
        </div>

        <footer class="modal-footer">
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="busy"
            @click="emit('close')"
          >
            {{ isActive ? '关闭' : '取消' }}
          </button>

          <button
            v-if="isActive"
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="busy"
            data-testid="netcafe-modal-exit-btn"
            @click="handleExit"
          >
            <SvgIcon name="restore" :size="13" />
            <span>{{ busy ? '正在还原...' : '还原这台电脑并退出' }}</span>
          </button>

          <button
            v-else
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="!canEnter"
            data-testid="netcafe-enter-btn"
            @click="handleEnter"
          >
            <SvgIcon name="laptop" :size="13" />
            <span>{{ busy ? '正在留底并套用...' : '留底并进入网吧模式' }}</span>
          </button>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.netcafe-overlay {
  position: fixed;
  inset: 0;
  z-index: 1250;
  background: color-mix(in srgb, var(--bg-app) 62%, transparent);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.netcafe-dialog {
  width: min(560px, calc(100vw - 32px));
  max-height: calc(100vh - 40px);
  background: var(--bg-surface);
  border: 1px solid var(--stroke-2);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  outline: none;
}

.modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--stroke-1);
}

.header-left {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--accent-light);
}

.header-sub {
  margin-top: 2px;
  font-size: 12px;
  color: var(--color-text-muted);
}

.btn-icon-close {
  width: 28px;
  height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.btn-icon-close:hover:not(:disabled) {
  background: var(--surface-3);
  color: var(--color-text);
}

.modal-body {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  overflow-y: auto;
  flex: 1;
}

.flow-steps {
  list-style: decimal;
  padding: 10px 12px 10px 28px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-card);
  font-size: 12px;
  color: var(--color-text-secondary);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.flow-steps strong {
  color: var(--color-text);
}

.error-box {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  font-size: 12px;
}

.active-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  border-radius: var(--radius-card);
}

.active-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--level-warning);
}

.meta-grid {
  display: grid;
  grid-template-columns: 88px 1fr;
  gap: 6px 10px;
  font-size: 12px;
}

.meta-k {
  color: var(--color-text-muted);
}

.meta-v {
  color: var(--color-text);
  word-break: break-all;
}

.exit-options,
.apply-checks {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

.source-tabs {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}

.source-tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: var(--control-height);
  border-radius: var(--radius-control);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  color: var(--color-text-secondary);
  font-size: 12.5px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.source-tab:hover:not(:disabled) {
  background: var(--surface-3);
  color: var(--color-text);
}

.source-tab.active {
  background: var(--tone-accent-weak);
  border-color: var(--border-active);
  color: var(--color-text);
  font-weight: 600;
}

.source-box {
  padding: 10px;
  background: var(--surface-1);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-control);
}

.source-box .select-control {
  width: 100%;
}

.zip-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.zip-path {
  font-size: 12px;
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 1;
}

.empty-source {
  font-size: 12px;
  color: var(--color-text-muted);
}

.check-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-text);
  cursor: pointer;
}

.modal-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 10px 16px;
  border-top: 1px solid var(--stroke-1);
}
</style>
