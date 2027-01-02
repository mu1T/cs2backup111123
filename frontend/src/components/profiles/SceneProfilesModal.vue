<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import type {
  ApplySceneRequest,
  ApplySceneResult,
  SaveSceneRequest,
  ScenePresetSuggestion,
  SceneProfile,
  UserCardInfo,
} from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { useEscapeHandler } from '../../utils/modalStack'
import { useFocusTrap } from '../../utils/a11y'
import { formatDate } from '../../utils/format'
import { SCENE_COMPONENT_LABELS } from '../../composables/useSceneProfiles'

const props = withDefaults(
  defineProps<{
    visible: boolean
    profiles: SceneProfile[]
    presets: ScenePresetSuggestion[]
    users: UserCardInfo[]
    selectedAccountId: string
    loading: boolean
    busy: boolean
    errorMsg?: string
    saveSeq?: number
    lastApplyResult?: ApplySceneResult | null
  }>(),
  {
    errorMsg: '',
    saveSeq: 0,
    lastApplyResult: null,
  }
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'refresh'): void
  (e: 'save', req: SaveSceneRequest): void
  (e: 'apply', req: ApplySceneRequest): void
  (e: 'delete', profile: SceneProfile): void
  (e: 'clear-result'): void
}>()

const dialogRef = ref<HTMLElement | null>(null)
const isOpen = computed(() => props.visible)
useEscapeHandler(isOpen, () => {
  if (!props.busy) emit('close')
})
useFocusTrap(isOpen, dialogRef)

// 目标/来源账号（默认跟随当前选中的账号）
const activeAccountId = ref('')

// 新建/覆盖表单状态
const editingProfileId = ref('')
const activePresetKey = ref('')
const sceneName = ref('')
const sceneNote = ref('')
const sceneIcon = ref('layers')
const includeAutoexec = ref(true)
const includeVideo = ref(true)
const includeLaunchOptions = ref(false)
const includeUserdata730 = ref(false)

// 每个含启动项的方案，是否连同启动项一起应用（默认开启，Steam 运行时后端会明确提示）
const applyLaunchOptionsMap = reactive<Record<string, boolean>>({})

const resolveDefaultAccountId = (): string => {
  if (props.selectedAccountId && props.selectedAccountId !== 'game_cfg') {
    return props.selectedAccountId
  }
  return props.users[0]?.account_id || ''
}

const resetForm = () => {
  editingProfileId.value = ''
  activePresetKey.value = ''
  sceneName.value = ''
  sceneNote.value = ''
  sceneIcon.value = 'layers'
  includeAutoexec.value = true
  includeVideo.value = true
  includeLaunchOptions.value = false
  includeUserdata730.value = false
}

watch(
  () => props.visible,
  (vis) => {
    if (!vis) return
    activeAccountId.value = resolveDefaultAccountId()
    resetForm()
  },
  { immediate: true }
)

watch(
  () => props.saveSeq,
  (seq, prev) => {
    if (seq && seq !== prev) {
      resetForm()
    }
  }
)

watch(
  () => props.profiles,
  (list) => {
    for (const p of list) {
      if (p.has_launch_options && applyLaunchOptionsMap[p.id] === undefined) {
        applyLaunchOptionsMap[p.id] = true
      }
    }
  },
  { immediate: true }
)

const displayAccount = (accountId?: string): string => {
  if (!accountId) return '未指定账号'
  const u = props.users.find((x) => x.account_id === accountId)
  return u ? `${u.username || u.account_id} (${u.account_id})` : accountId
}

const pickPreset = (preset: ScenePresetSuggestion) => {
  editingProfileId.value = ''
  activePresetKey.value = preset.key
  sceneName.value = preset.name
  sceneNote.value = preset.description
  sceneIcon.value = preset.icon || 'layers'
  if (preset.key === 'practice') {
    includeAutoexec.value = true
    includeVideo.value = false
    includeLaunchOptions.value = false
    includeUserdata730.value = false
  } else {
    includeAutoexec.value = true
    includeVideo.value = true
    includeLaunchOptions.value = false
    includeUserdata730.value = false
  }
}

const loadProfileForOverwrite = (profile: SceneProfile) => {
  editingProfileId.value = profile.id
  activePresetKey.value = ''
  sceneName.value = profile.name
  sceneNote.value = profile.description || ''
  sceneIcon.value = profile.icon || 'layers'
  includeAutoexec.value = profile.has_autoexec
  includeVideo.value = profile.has_video
  includeLaunchOptions.value = profile.has_launch_options
  includeUserdata730.value = profile.has_userdata_730
  if (profile.source_account_id) {
    activeAccountId.value = profile.source_account_id
  }
}

const formNeedsAccount = computed(
  () => includeVideo.value || includeLaunchOptions.value || includeUserdata730.value
)

const anyCaptureSelected = computed(
  () =>
    includeAutoexec.value ||
    includeVideo.value ||
    includeLaunchOptions.value ||
    includeUserdata730.value
)

const canSave = computed(() => {
  if (props.busy) return false
  if (!sceneName.value.trim()) return false
  if (!anyCaptureSelected.value) return false
  if (formNeedsAccount.value && !activeAccountId.value) return false
  return true
})

const handleSave = () => {
  if (!canSave.value) return
  emit('save', {
    id: editingProfileId.value || undefined,
    name: sceneName.value.trim(),
    description: sceneNote.value.trim(),
    icon: sceneIcon.value,
    account_id: activeAccountId.value || undefined,
    include_autoexec: includeAutoexec.value,
    include_video: includeVideo.value,
    include_launch_options: includeLaunchOptions.value,
    include_userdata_730: includeUserdata730.value,
  })
}

const profileNeedsAccount = (p: SceneProfile): boolean =>
  p.has_video || p.has_userdata_730 || (p.has_launch_options && Boolean(applyLaunchOptionsMap[p.id]))

const canApplyProfile = (p: SceneProfile): boolean => {
  if (props.busy) return false
  if (profileNeedsAccount(p) && !activeAccountId.value && !p.source_account_id) return false
  return true
}

const handleApply = (p: SceneProfile) => {
  if (!canApplyProfile(p)) return
  emit('apply', {
    profile_id: p.id,
    account_id: activeAccountId.value || p.source_account_id || undefined,
    apply_autoexec: p.has_autoexec,
    apply_video: p.has_video,
    apply_launch_options: p.has_launch_options && Boolean(applyLaunchOptionsMap[p.id]),
    apply_userdata_730: p.has_userdata_730,
  })
}

const componentLabel = (comp: string): string => SCENE_COMPONENT_LABELS[comp] || comp

const safeIcon = (icon?: string): string => {
  const allowed = new Set(['trophy', 'target', 'video', 'layers', 'sparkles'])
  return icon && allowed.has(icon) ? icon : 'layers'
}
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="profiles-overlay" @click.self="!busy && emit('close')">
      <div
        ref="dialogRef"
        class="scene-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="scene-profiles-title"
        tabindex="-1"
        data-testid="scene-profiles-modal"
      >
        <header class="modal-header">
          <div class="header-left">
            <SvgIcon name="layers" :size="16" />
            <div>
              <h3 id="scene-profiles-title" class="modal-title">场景方案</h3>
              <p class="header-sub">按场景切换配置，每次套用前自动留底快照</p>
            </div>
          </div>

          <div class="header-right">
            <label v-if="users.length > 0" class="account-picker">
              <span class="picker-label">作用于账号</span>
              <select
                v-model="activeAccountId"
                class="select-control account-select"
                :disabled="busy"
                data-testid="scene-account-select"
              >
                <option v-for="u in users" :key="u.account_id" :value="u.account_id">
                  {{ u.username || u.account_id }} ({{ u.account_id }})
                </option>
              </select>
            </label>
            <button
              type="button"
              class="btn-icon-close"
              :disabled="busy"
              title="关闭 (Esc)"
              @click="emit('close')"
            >
              <SvgIcon name="close" :size="14" />
            </button>
          </div>
        </header>

        <!-- 状态反馈区：切换结果 / 报错 -->
        <div v-if="lastApplyResult || errorMsg" class="feedback-stack">
          <div
            v-if="lastApplyResult"
            class="feedback-banner success"
            role="status"
            data-testid="scene-apply-result"
          >
            <div class="feedback-main">
              <SvgIcon name="shield-check" :size="15" />
              <div class="feedback-text">
                <strong>已切换到「{{ lastApplyResult.profile_name }}」</strong>
                <div class="feedback-meta">
                  <span>已应用：{{ lastApplyResult.applied_components.map(componentLabel).join('、') }}</span>
                  <span v-if="lastApplyResult.rollback_snapshot_id" class="mono-font snap-tag">
                    回滚快照：{{ lastApplyResult.rollback_snapshot_id }}
                  </span>
                  <span v-if="lastApplyResult.video_read_only_kept">已保留画质只读锁</span>
                </div>
              </div>
            </div>
            <button
              type="button"
              class="btn-dismiss"
              title="收起提示"
              @click="emit('clear-result')"
            >
              <SvgIcon name="close" :size="12" />
            </button>
          </div>

          <div
            v-if="errorMsg"
            class="feedback-banner error"
            role="alert"
            data-testid="scene-error-banner"
          >
            <div class="feedback-main">
              <SvgIcon name="alert-triangle" :size="15" />
              <span>{{ errorMsg }}</span>
            </div>
          </div>
        </div>

        <div class="scene-body">
          <!-- 左栏：已保存方案列表 -->
          <section class="scene-list-pane">
            <div class="pane-head">
              <span class="pane-title">已保存方案 ({{ profiles.length }})</span>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="loading || busy"
                title="刷新方案列表"
                @click="emit('refresh')"
              >
                <SvgIcon name="refresh" :size="12" :class="{ spinning: loading }" />
                <span>刷新</span>
              </button>
            </div>

            <div v-if="loading && profiles.length === 0" class="empty-box">
              <span class="spinner-small"></span>
              <span>正在读取场景方案...</span>
            </div>

            <div v-else-if="profiles.length === 0" class="empty-box" data-testid="scene-empty-state">
              <SvgIcon name="sparkles" :size="22" />
              <p>还没有保存场景方案</p>
              <span class="empty-hint">在右侧点一个推荐场景，把当前配置存下来就能一键切换。</span>
            </div>

            <div v-else class="scene-cards" data-testid="scene-list">
              <article
                v-for="p in profiles"
                :key="p.id"
                class="scene-card"
                :class="{ editing: editingProfileId === p.id }"
                data-testid="scene-card"
              >
                <div class="card-top">
                  <div class="card-title-group">
                    <span class="scene-icon-badge">
                      <SvgIcon :name="safeIcon(p.icon)" :size="14" />
                    </span>
                    <div class="card-title-text">
                      <div class="scene-name">{{ p.name }}</div>
                      <div class="scene-time">更新于 {{ formatDate(p.updated_at) || p.updated_at }}</div>
                    </div>
                  </div>
                  <div class="card-actions">
                    <button
                      type="button"
                      class="btn btn-primary btn-sm"
                      :disabled="!canApplyProfile(p)"
                      :data-testid="`scene-apply-${p.id}`"
                      @click="handleApply(p)"
                    >
                      <SvgIcon name="play" :size="12" />
                      <span>应用</span>
                    </button>
                    <button
                      type="button"
                      class="btn btn-secondary btn-sm"
                      :disabled="busy"
                      title="用当前最新配置覆盖更新此方案"
                      :data-testid="`scene-overwrite-${p.id}`"
                      @click="loadProfileForOverwrite(p)"
                    >
                      <SvgIcon name="edit" :size="12" />
                    </button>
                    <button
                      type="button"
                      class="btn btn-danger-ghost btn-sm"
                      :disabled="busy"
                      title="删除此方案"
                      :data-testid="`scene-delete-${p.id}`"
                      @click="emit('delete', p)"
                    >
                      <SvgIcon name="trash" :size="12" />
                    </button>
                  </div>
                </div>

                <p v-if="p.description" class="scene-note">{{ p.description }}</p>

                <div class="scene-chips">
                  <span
                    v-for="comp in p.included_components"
                    :key="comp"
                    class="comp-chip"
                  >
                    {{ componentLabel(comp) }}
                  </span>
                  <span v-if="p.source_account_id" class="source-tag mono-font">
                    {{ displayAccount(p.source_account_id) }}
                  </span>
                </div>

                <label v-if="p.has_launch_options" class="launch-opt-toggle">
                  <input
                    v-model="applyLaunchOptionsMap[p.id]"
                    type="checkbox"
                    :disabled="busy"
                    :data-testid="`scene-apply-lo-${p.id}`"
                  />
                  <span>同时应用启动项</span>
                  <code v-if="p.launch_options" class="lo-preview">{{ p.launch_options }}</code>
                </label>
              </article>
            </div>
          </section>

          <!-- 右栏：快速保存当前配置 -->
          <section class="scene-form-pane">
            <div class="pane-head">
              <span class="pane-title">
                {{ editingProfileId ? '覆盖更新方案' : '保存当前配置为方案' }}
              </span>
              <button
                v-if="editingProfileId"
                type="button"
                class="btn-link"
                :disabled="busy"
                @click="resetForm"
              >
                改为新建
              </button>
            </div>

            <div v-if="presets.length > 0 && !editingProfileId" class="preset-section">
              <span class="field-label">快捷推荐</span>
              <div class="preset-row">
                <button
                  v-for="preset in presets"
                  :key="preset.key"
                  type="button"
                  class="preset-chip"
                  :class="{ active: activePresetKey === preset.key }"
                  :disabled="busy"
                  :data-testid="`scene-preset-${preset.key}`"
                  @click="pickPreset(preset)"
                >
                  <SvgIcon :name="safeIcon(preset.icon)" :size="13" />
                  <span>{{ preset.name }}</span>
                </button>
              </div>
            </div>

            <div class="field-group">
              <label for="scene-name-field" class="field-label">方案名称</label>
              <input
                id="scene-name-field"
                v-model="sceneName"
                type="text"
                maxlength="64"
                class="input-control"
                data-autofocus
                data-testid="scene-name-input"
                placeholder="例如：天梯实战、练枪跑图"
                :disabled="busy"
              />
            </div>

            <div class="field-group">
              <label for="scene-note-field" class="field-label">备注（可选）</label>
              <input
                id="scene-note-field"
                v-model="sceneNote"
                type="text"
                maxlength="120"
                class="input-control"
                data-testid="scene-note-input"
                placeholder="写一句适用场景"
                :disabled="busy"
              />
            </div>

            <div class="field-group">
              <span class="field-label">要保存哪些当前配置</span>
              <div class="capture-grid">
                <label class="capture-item">
                  <input
                    v-model="includeAutoexec"
                    type="checkbox"
                    :disabled="busy"
                    data-testid="capture-autoexec"
                  />
                  <div>
                    <div class="capture-title">autoexec.cfg</div>
                    <div class="capture-hint">游戏目录自动执行脚本</div>
                  </div>
                </label>

                <label class="capture-item">
                  <input
                    v-model="includeVideo"
                    type="checkbox"
                    :disabled="busy"
                    data-testid="capture-video"
                  />
                  <div>
                    <div class="capture-title">画质</div>
                    <div class="capture-hint">分辨率与画面参数</div>
                  </div>
                </label>

                <label class="capture-item">
                  <input
                    v-model="includeLaunchOptions"
                    type="checkbox"
                    :disabled="busy"
                    data-testid="capture-launch-options"
                  />
                  <div>
                    <div class="capture-title">启动项</div>
                    <div class="capture-hint">Steam 启动参数</div>
                  </div>
                </label>

                <label class="capture-item">
                  <input
                    v-model="includeUserdata730"
                    type="checkbox"
                    :disabled="busy"
                    data-testid="capture-userdata-730"
                  />
                  <div>
                    <div class="capture-title">游戏内设置</div>
                    <div class="capture-hint">键位、灵敏度、准星 (730)</div>
                  </div>
                </label>
              </div>
              <p v-if="formNeedsAccount && !activeAccountId" class="inline-warn">
                保存画质、启动项或游戏内设置需要先选一个 Steam 账号。
              </p>
            </div>

            <div class="form-submit-row">
              <button
                type="button"
                class="btn btn-primary"
                :disabled="!canSave"
                data-testid="scene-save-btn"
                @click="handleSave"
              >
                <SvgIcon name="backup" :size="14" />
                <span>{{ busy ? '正在保存...' : editingProfileId ? '覆盖保存方案' : '保存为场景方案' }}</span>
              </button>
            </div>
          </section>
        </div>

        <footer class="modal-footer">
          <span class="footer-tip">提示：切换方案时不会触碰 Steam 云同步元数据。</span>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="busy"
            @click="emit('close')"
          >
            关闭
          </button>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.profiles-overlay {
  position: fixed;
  inset: 0;
  z-index: 1250;
  background: var(--bg-app);
  background: color-mix(in srgb, var(--bg-app) 62%, transparent);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.scene-dialog {
  width: min(820px, calc(100vw - 32px));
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
  flex-shrink: 0;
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

.header-right {
  display: flex;
  align-items: center;
  gap: 10px;
}

.account-picker {
  display: flex;
  align-items: center;
  gap: 6px;
}

.picker-label {
  font-size: 12px;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.account-select {
  height: var(--control-height-sm);
  font-size: 12px;
  max-width: 210px;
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
  transition: var(--transition-fast);
}

.btn-icon-close:hover:not(:disabled) {
  background: var(--surface-3);
  color: var(--color-text);
}

.feedback-stack {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 16px 0;
  flex-shrink: 0;
}

.feedback-banner {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  font-size: 12px;
}

.feedback-banner.success {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--color-text);
}

.feedback-banner.error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.feedback-main {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
}

.feedback-banner.success .feedback-main {
  color: var(--level-success);
}

.feedback-text {
  color: var(--color-text);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.feedback-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  color: var(--color-text-secondary);
}

.snap-tag {
  color: var(--accent-light);
}

.btn-dismiss {
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 2px;
}

.btn-dismiss:hover {
  color: var(--color-text);
}

.scene-body {
  display: grid;
  grid-template-columns: 1.15fr 0.95fr;
  gap: 14px;
  padding: 14px 16px;
  min-height: 0;
  flex: 1;
  overflow: hidden;
}

.scene-list-pane,
.scene-form-pane {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
}

.scene-form-pane {
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-card);
  padding: 12px;
  overflow-y: auto;
}

.pane-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-shrink: 0;
}

.pane-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.scene-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
  overflow-y: auto;
  padding-right: 4px;
  min-height: 0;
  flex: 1;
}

.empty-box {
  flex: 1;
  min-height: 220px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 20px;
  text-align: center;
  color: var(--color-text-secondary);
  background: var(--surface-1);
  border: 1px dashed var(--stroke-2);
  border-radius: var(--radius-card);
}

.empty-hint {
  font-size: 12px;
  color: var(--color-text-muted);
  max-width: 260px;
}

.scene-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-card);
  transition: var(--transition-fast);
}

.scene-card:hover {
  border-color: var(--stroke-2);
  background: var(--bg-card-hover);
}

.scene-card.editing {
  border-color: var(--border-active);
}

.card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.card-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.scene-icon-badge {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-control);
  background: var(--tone-accent-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.card-title-text {
  min-width: 0;
}

.scene-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.scene-time {
  font-size: 11px;
  color: var(--color-text-muted);
}

.card-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.btn-danger-ghost {
  background: var(--tone-error-weak);
  color: var(--level-error);
  border-color: var(--tone-error-strong);
}

.btn-danger-ghost:hover:not(:disabled) {
  background: var(--tone-error-strong);
  color: var(--color-text);
}

.scene-note {
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.4;
}

.scene-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.comp-chip {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  color: var(--color-text-secondary);
}

.source-tag {
  font-size: 11px;
  color: var(--color-text-muted);
}

.launch-opt-toggle {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-text-secondary);
  padding-top: 4px;
  border-top: 1px solid var(--stroke-1);
  cursor: pointer;
}

.lo-preview {
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--accent-light);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 190px;
}

.preset-section {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.preset-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.preset-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: var(--control-height-sm);
  padding: 0 9px;
  border-radius: var(--radius-control);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  color: var(--color-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.preset-chip:hover:not(:disabled) {
  background: var(--surface-4);
  color: var(--color-text);
}

.preset-chip.active {
  background: var(--tone-accent-mid);
  border-color: var(--border-active);
  color: var(--color-text);
}

.field-group {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.field-label {
  font-size: 12px;
  color: var(--color-text-secondary);
  font-weight: 500;
}

.capture-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}

.capture-item {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  padding: 7px 8px;
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-control);
  cursor: pointer;
}

.capture-item input {
  margin-top: 2px;
}

.capture-title {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text);
  line-height: 1.3;
}

.capture-hint {
  font-size: 11px;
  color: var(--color-text-muted);
  line-height: 1.3;
}

.inline-warn {
  font-size: 11.5px;
  color: var(--level-warning);
}

.form-submit-row {
  margin-top: auto;
  padding-top: 4px;
  display: flex;
}

.form-submit-row .btn {
  width: 100%;
}

.btn-link {
  background: transparent;
  border: none;
  color: var(--accent-light);
  font-size: 12px;
  cursor: pointer;
}

.modal-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 16px;
  border-top: 1px solid var(--stroke-1);
  flex-shrink: 0;
}

.footer-tip {
  font-size: 12px;
  color: var(--color-text-muted);
}
</style>
