<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type {
  RestoreCategory,
  SmurfCloneRequest,
  SmurfCloneResult,
  UserCardInfo,
} from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { useEscapeHandler } from '../../utils/modalStack'
import { useFocusTrap } from '../../utils/a11y'

interface CloneCategoryOption {
  id: RestoreCategory
  label: string
  hint: string
}

const CLONE_CATEGORY_OPTIONS: CloneCategoryOption[] = [
  { id: 'keys', label: '按键', hint: '键位绑定 (cs2_user_keys)' },
  { id: 'convars', label: '游戏参数', hint: '灵敏度、准星、HUD (cs2_user_convars)' },
  { id: 'video', label: '画质', hint: '分辨率与画面设置 (cs2_video.txt)' },
  { id: 'machine', label: '机器参数', hint: '设备相关参数 (cs2_machine_convars)' },
  { id: 'other', label: '其他', hint: '730 目录其余文件' },
  { id: 'launch_options', label: '启动项', hint: 'Steam 启动参数（需先关闭 Steam）' },
]

const props = withDefaults(
  defineProps<{
    visible: boolean
    users: UserCardInfo[]
    backedUpAccounts?: string[]
    selectedAccountId: string
    busy: boolean
    errorMsg?: string
    result?: SmurfCloneResult | null
  }>(),
  {
    backedUpAccounts: () => [],
    errorMsg: '',
    result: null,
  }
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'execute', req: SmurfCloneRequest): void
  (e: 'reset-result'): void
}>()

const dialogRef = ref<HTMLElement | null>(null)
const isOpen = computed(() => props.visible)
useEscapeHandler(isOpen, () => {
  if (!props.busy) emit('close')
})
useFocusTrap(isOpen, dialogRef)

const step = ref<1 | 2 | 3 | 4>(1)
const sourceAccountId = ref('')
const targetAccountIds = ref<string[]>([])
const preserveTargetVideo = ref(true)
const selectedCategories = ref<RestoreCategory[]>(['keys', 'convars', 'machine', 'other'])

const initWizard = () => {
  step.value = 1
  const preferred =
    props.selectedAccountId &&
    props.selectedAccountId !== 'game_cfg' &&
    props.users.some((u) => u.account_id === props.selectedAccountId)
      ? props.selectedAccountId
      : props.users[0]?.account_id || ''
  sourceAccountId.value = preferred
  targetAccountIds.value = []
  preserveTargetVideo.value = true
  selectedCategories.value = ['keys', 'convars', 'machine', 'other']
}

watch(
  () => props.visible,
  (vis) => {
    if (vis) initWizard()
  },
  { immediate: true }
)

// 切换源账号时自动把它从目标小号里踢出去，避免自克隆
watch(sourceAccountId, (src) => {
  if (src && targetAccountIds.value.includes(src)) {
    targetAccountIds.value = targetAccountIds.value.filter((id) => id !== src)
  }
})

// 取消「保留小号画质」时自动勾选画质，重新开启时取消画质勾选保持视觉一致
watch(preserveTargetVideo, (preserve) => {
  if (preserve) {
    selectedCategories.value = selectedCategories.value.filter((c) => c !== 'video')
  } else if (!selectedCategories.value.includes('video')) {
    selectedCategories.value = [...selectedCategories.value, 'video']
  }
})

const targetCandidates = computed(() =>
  props.users.filter((u) => u.account_id !== sourceAccountId.value)
)

const effectiveCategories = computed<RestoreCategory[]>(() =>
  selectedCategories.value.filter((c) => !(preserveTargetVideo.value && c === 'video'))
)

const includesLaunchOptions = computed(() =>
  effectiveCategories.value.includes('launch_options')
)

const canProceedStep1 = computed(() => Boolean(sourceAccountId.value) && targetCandidates.value.length > 0)
const canProceedStep2 = computed(() => targetAccountIds.value.length > 0)
const canProceedStep3 = computed(() => effectiveCategories.value.length > 0)

const toggleTarget = (accountId: string) => {
  if (accountId === sourceAccountId.value) return
  if (targetAccountIds.value.includes(accountId)) {
    targetAccountIds.value = targetAccountIds.value.filter((id) => id !== accountId)
  } else {
    targetAccountIds.value = [...targetAccountIds.value, accountId]
  }
}

const selectAllTargets = () => {
  targetAccountIds.value = targetCandidates.value.map((u) => u.account_id)
}

const clearTargets = () => {
  targetAccountIds.value = []
}

const toggleCategory = (cat: RestoreCategory) => {
  if (cat === 'video' && preserveTargetVideo.value) return
  if (selectedCategories.value.includes(cat)) {
    selectedCategories.value = selectedCategories.value.filter((c) => c !== cat)
  } else {
    selectedCategories.value = [...selectedCategories.value, cat]
  }
}

const goNext = () => {
  if (step.value === 1 && canProceedStep1.value) {
    step.value = 2
  } else if (step.value === 2 && canProceedStep2.value) {
    step.value = 3
  } else if (step.value === 3 && canProceedStep3.value) {
    step.value = 4
  }
}

const goBack = () => {
  if (props.busy) return
  if (step.value > 1) {
    if (props.result) emit('reset-result')
    step.value = (step.value - 1) as 1 | 2 | 3 | 4
  }
}

const handleExecute = () => {
  if (props.busy || !canProceedStep1.value || !canProceedStep2.value || !canProceedStep3.value) return
  emit('execute', {
    source_account_id: sourceAccountId.value,
    target_account_ids: [...targetAccountIds.value],
    categories: [...effectiveCategories.value],
    preserve_target_video: preserveTargetVideo.value,
  })
}

const startAnother = () => {
  emit('reset-result')
  initWizard()
}

const accountName = (accountId: string): string => {
  const u = props.users.find((x) => x.account_id === accountId)
  return u ? u.username || u.account_id : accountId
}

const categoryLabel = (cat: string): string =>
  CLONE_CATEGORY_OPTIONS.find((o) => o.id === cat)?.label || cat

const STEPS = [
  { num: 1 as const, label: '选源账号' },
  { num: 2 as const, label: '选目标小号' },
  { num: 3 as const, label: '选克隆内容' },
  { num: 4 as const, label: '确认与结果' },
]
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="smurf-overlay" @click.self="!busy && emit('close')">
      <div
        ref="dialogRef"
        class="smurf-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="smurf-clone-title"
        tabindex="-1"
        data-testid="smurf-clone-modal"
      >
        <header class="modal-header">
          <div class="header-left">
            <SvgIcon name="users" :size="16" />
            <div>
              <h3 id="smurf-clone-title" class="modal-title">克隆配置到小号</h3>
              <p class="header-sub">把大号配置一键复制到小号，写入前为每个小号自动留底</p>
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

        <!-- 步骤指示条 -->
        <nav class="step-bar" aria-label="克隆向导步骤">
          <div
            v-for="s in STEPS"
            :key="s.num"
            class="step-pill"
            :class="{ active: step === s.num, done: step > s.num }"
          >
            <span class="step-num">{{ s.num }}</span>
            <span>{{ s.label }}</span>
          </div>
        </nav>

        <div class="wizard-body">
          <!-- Step 1: 源账号 -->
          <div v-if="step === 1" class="step-pane" data-testid="smurf-step-1">
            <p class="step-desc">选择要从哪个账号复制配置（默认当前选中账号）：</p>
            <div v-if="users.length < 2" class="warn-box" data-testid="smurf-need-two-accounts">
              <SvgIcon name="alert-triangle" :size="14" />
              <span>当前只检测到 {{ users.length }} 个账号，克隆到小号至少需要 2 个本地 Steam 账号。</span>
            </div>
            <div class="account-grid">
              <label
                v-for="u in users"
                :key="u.account_id"
                class="account-option"
                :class="{ selected: sourceAccountId === u.account_id }"
                :data-testid="`smurf-source-${u.account_id}`"
              >
                <input
                  v-model="sourceAccountId"
                  type="radio"
                  name="smurf-source"
                  :value="u.account_id"
                />
                <div class="acc-info">
                  <div class="acc-name-row">
                    <span class="acc-name">{{ u.username || u.account_id }}</span>
                    <span v-if="backedUpAccounts.includes(u.account_id)" class="badge-backed">已备份</span>
                  </div>
                  <div class="acc-sub mono-font">
                    ID: {{ u.account_id }}
                    <span v-if="u.notes"> · {{ u.notes }}</span>
                  </div>
                </div>
              </label>
            </div>
          </div>

          <!-- Step 2: 目标小号 -->
          <div v-else-if="step === 2" class="step-pane" data-testid="smurf-step-2">
            <div class="step-toolbar">
              <p class="step-desc">
                选择要接收配置的目标小号（已自动排除源账号 <strong>{{ accountName(sourceAccountId) }}</strong>）：
              </p>
              <div class="toolbar-actions">
                <button type="button" class="btn btn-secondary btn-sm" @click="selectAllTargets">全选</button>
                <button type="button" class="btn btn-secondary btn-sm" @click="clearTargets">清空</button>
              </div>
            </div>

            <div class="account-grid">
              <label
                v-for="u in targetCandidates"
                :key="u.account_id"
                class="account-option"
                :class="{ selected: targetAccountIds.includes(u.account_id) }"
                :data-testid="`smurf-target-label-${u.account_id}`"
              >
                <input
                  type="checkbox"
                  :checked="targetAccountIds.includes(u.account_id)"
                  :data-testid="`smurf-target-${u.account_id}`"
                  @change="toggleTarget(u.account_id)"
                />
                <div class="acc-info">
                  <div class="acc-name-row">
                    <span class="acc-name">{{ u.username || u.account_id }}</span>
                    <span v-if="backedUpAccounts.includes(u.account_id)" class="badge-backed">已备份</span>
                  </div>
                  <div class="acc-sub mono-font">
                    ID: {{ u.account_id }}
                    <span v-if="u.notes"> · {{ u.notes }}</span>
                  </div>
                </div>
              </label>
            </div>
            <p v-if="targetAccountIds.length === 0" class="inline-hint">请至少勾选一个目标小号。</p>
          </div>

          <!-- Step 3: 分类 + 保留小号画质 -->
          <div v-else-if="step === 3" class="step-pane" data-testid="smurf-step-3">
            <label class="preserve-video-card">
              <input
                v-model="preserveTargetVideo"
                type="checkbox"
                data-testid="smurf-preserve-video"
              />
              <div>
                <div class="preserve-title">保留小号自己的分辨率和画质</div>
                <div class="preserve-hint">
                  开启后不覆盖小号原有的 cs2_video.txt，防止改乱分辨率与刷新率。
                </div>
              </div>
            </label>

            <div class="category-grid">
              <label
                v-for="cat in CLONE_CATEGORY_OPTIONS"
                :key="cat.id"
                class="category-card"
                :class="{
                  checked: effectiveCategories.includes(cat.id),
                  disabled: cat.id === 'video' && preserveTargetVideo,
                }"
              >
                <input
                  type="checkbox"
                  :checked="effectiveCategories.includes(cat.id)"
                  :disabled="cat.id === 'video' && preserveTargetVideo"
                  :data-testid="`smurf-cat-${cat.id}`"
                  @change="toggleCategory(cat.id)"
                />
                <div class="cat-text">
                  <div class="cat-title">
                    <span>{{ cat.label }}</span>
                    <span v-if="cat.id === 'video' && preserveTargetVideo" class="kept-tag">已保留原画质</span>
                  </div>
                  <div class="cat-hint">{{ cat.hint }}</div>
                </div>
              </label>
            </div>

            <div v-if="includesLaunchOptions" class="warn-box">
              <SvgIcon name="alert-triangle" :size="14" />
              <span>已勾选「启动项」，克隆前请先关闭 Steam，否则写入会被阻止。</span>
            </div>

            <p v-if="effectiveCategories.length === 0" class="inline-error" data-testid="smurf-cat-empty-error">
              请至少勾选一项要克隆的配置内容。
            </p>
          </div>

          <!-- Step 4: 确认与执行结果 -->
          <div v-else class="step-pane" data-testid="smurf-step-4">
            <template v-if="!result">
              <div class="summary-card">
                <div class="summary-row">
                  <span class="summary-label">源账号</span>
                  <span class="summary-val">
                    {{ accountName(sourceAccountId) }}
                    <span class="mono-font text-muted">({{ sourceAccountId }})</span>
                  </span>
                </div>
                <div class="summary-row">
                  <span class="summary-label">目标小号 ({{ targetAccountIds.length }})</span>
                  <div class="chip-list">
                    <span v-for="tid in targetAccountIds" :key="tid" class="summary-chip">
                      {{ accountName(tid) }} ({{ tid }})
                    </span>
                  </div>
                </div>
                <div class="summary-row">
                  <span class="summary-label">克隆内容</span>
                  <div class="chip-list">
                    <span v-for="cat in effectiveCategories" :key="cat" class="summary-chip">
                      {{ categoryLabel(cat) }}
                    </span>
                    <span v-if="preserveTargetVideo" class="summary-chip accent">
                      保留小号原画质
                    </span>
                  </div>
                </div>
              </div>

              <div class="safe-note">
                <SvgIcon name="shield-check" :size="15" />
                <span>开始前会先为源账号刷新备份，并为每个目标小号自动创建回滚快照。</span>
              </div>

              <div v-if="errorMsg" class="error-box" role="alert" data-testid="smurf-error-banner">
                <SvgIcon name="alert-triangle" :size="14" />
                <span>{{ errorMsg }}</span>
              </div>
            </template>

            <template v-else>
              <div
                class="result-banner"
                :class="result.failed_count > 0 ? 'partial' : 'success'"
                data-testid="smurf-result-summary"
              >
                <SvgIcon :name="result.failed_count > 0 ? 'alert-triangle' : 'shield-check'" :size="16" />
                <div>
                  <div class="result-title">
                    克隆完成：成功 {{ result.success_count }} / {{ result.total_targets }} 个小号
                  </div>
                  <div v-if="result.source_snapshot_id" class="result-sub mono-font">
                    源账号快照：{{ result.source_snapshot_id }}
                  </div>
                </div>
              </div>

              <div class="result-list" data-testid="smurf-result-list">
                <div
                  v-for="item in result.results"
                  :key="item.target_account_id"
                  class="result-row"
                  :class="item.success ? 'ok' : 'fail'"
                  data-testid="smurf-result-item"
                >
                  <div class="result-row-top">
                    <div class="result-acc">
                      <SvgIcon :name="item.success ? 'check' : 'alert-triangle'" :size="14" />
                      <span>{{ accountName(item.target_account_id) }}</span>
                      <span class="mono-font text-muted">({{ item.target_account_id }})</span>
                    </div>
                    <span class="status-pill" :class="item.success ? 'ok' : 'fail'">
                      {{ item.success ? '成功' : '失败' }}
                    </span>
                  </div>

                  <div v-if="item.success" class="result-row-meta">
                    <span>写入 {{ item.copied_count }} 个文件</span>
                    <span v-if="item.rollback_snapshot_id" class="mono-font snap-id">
                      回滚快照：{{ item.rollback_snapshot_id }}
                    </span>
                    <span v-if="item.launch_options_restored">启动项已同步</span>
                  </div>
                  <div v-else class="result-row-err">
                    {{ item.error || '写入失败' }}
                  </div>
                </div>
              </div>
            </template>
          </div>
        </div>

        <footer class="modal-footer">
          <div class="footer-left">
            <button
              v-if="step > 1 && !result"
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="busy"
              data-testid="smurf-prev-btn"
              @click="goBack"
            >
              上一步
            </button>
          </div>

          <div class="footer-right">
            <template v-if="result">
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                @click="startAnother"
              >
                继续克隆
              </button>
              <button
                type="button"
                class="btn btn-primary btn-sm"
                data-testid="smurf-done-btn"
                @click="emit('close')"
              >
                完成
              </button>
            </template>

            <template v-else>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="busy"
                @click="emit('close')"
              >
                取消
              </button>
              <button
                v-if="step < 4"
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="
                  (step === 1 && !canProceedStep1) ||
                  (step === 2 && !canProceedStep2) ||
                  (step === 3 && !canProceedStep3)
                "
                data-testid="smurf-next-btn"
                @click="goNext"
              >
                下一步
              </button>
              <button
                v-else
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="busy"
                data-testid="smurf-execute-btn"
                @click="handleExecute"
              >
                <SvgIcon name="users" :size="13" />
                <span>{{ busy ? '正在克隆...' : '开始克隆' }}</span>
              </button>
            </template>
          </div>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.smurf-overlay {
  position: fixed;
  inset: 0;
  z-index: 1250;
  background: color-mix(in srgb, var(--bg-app) 62%, transparent);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.smurf-dialog {
  width: min(640px, calc(100vw - 32px));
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

.step-bar {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 6px;
  padding: 10px 16px;
  background: var(--surface-1);
  border-bottom: 1px solid var(--stroke-1);
}

.step-pill {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 8px;
  border-radius: var(--radius-control);
  font-size: 12px;
  color: var(--color-text-muted);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
}

.step-pill.active {
  color: var(--color-text);
  background: var(--tone-accent-weak);
  border-color: var(--border-active);
  font-weight: 600;
}

.step-pill.done {
  color: var(--level-success);
  border-color: var(--status-success-stroke);
}

.step-num {
  width: 18px;
  height: 18px;
  border-radius: var(--radius-pill);
  background: var(--surface-4);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  flex-shrink: 0;
}

.step-pill.active .step-num {
  background: var(--accent);
  color: var(--accent-text);
}

.wizard-body {
  padding: 14px 16px;
  overflow-y: auto;
  min-height: 260px;
  flex: 1;
}

.step-pane {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.step-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.toolbar-actions {
  display: flex;
  gap: 6px;
  flex-shrink: 0;
}

.step-desc {
  font-size: 12.5px;
  color: var(--color-text-secondary);
}

.account-grid {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 280px;
  overflow-y: auto;
}

.account-option {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 11px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-control);
  cursor: pointer;
  transition: var(--transition-fast);
}

.account-option:hover {
  background: var(--surface-3);
}

.account-option.selected {
  background: var(--tone-accent-weak);
  border-color: var(--border-active);
}

.acc-info {
  min-width: 0;
  flex: 1;
}

.acc-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.acc-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.badge-backed {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.acc-sub {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.preserve-video-card {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  background: var(--tone-accent-weak);
  border: 1px solid var(--tone-info-stroke);
  border-radius: var(--radius-card);
  cursor: pointer;
}

.preserve-video-card input {
  margin-top: 2px;
}

.preserve-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.preserve-hint {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.category-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}

.category-card {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-control);
  cursor: pointer;
}

.category-card.checked {
  border-color: var(--stroke-3);
  background: var(--surface-3);
}

.category-card.disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.category-card input {
  margin-top: 2px;
}

.cat-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--color-text);
}

.kept-tag {
  font-size: 10.5px;
  font-weight: 500;
  padding: 1px 5px;
  border-radius: var(--radius-pill);
  background: var(--tone-info-weak);
  color: var(--accent-light);
}

.cat-hint {
  font-size: 11px;
  color: var(--color-text-muted);
}

.warn-box,
.error-box,
.safe-note {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  font-size: 12px;
}

.warn-box {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.error-box {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.safe-note {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.safe-note span {
  color: var(--color-text-secondary);
}

.inline-hint {
  font-size: 12px;
  color: var(--color-text-muted);
}

.inline-error {
  font-size: 12px;
  color: var(--level-error);
}

.summary-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-card);
}

.summary-row {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.summary-label {
  width: 92px;
  flex-shrink: 0;
  font-size: 12px;
  color: var(--color-text-muted);
}

.summary-val {
  font-size: 13px;
  color: var(--color-text);
  font-weight: 500;
}

.chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.summary-chip {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  color: var(--color-text);
}

.summary-chip.accent {
  background: var(--tone-accent-weak);
  border-color: var(--tone-info-stroke);
  color: var(--accent-light);
}

.result-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-card);
}

.result-banner.success {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.result-banner.partial {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.result-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.result-sub {
  font-size: 11.5px;
  color: var(--color-text-secondary);
}

.result-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 220px;
  overflow-y: auto;
}

.result-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 10px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-control);
}

.result-row.fail {
  border-color: var(--status-error-stroke);
}

.result-row-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.result-acc {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--color-text);
}

.result-row.ok .result-acc {
  color: var(--color-text);
}

.status-pill {
  font-size: 11px;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
}

.status-pill.ok {
  background: var(--status-success-fill);
  color: var(--level-success);
}

.status-pill.fail {
  background: var(--status-error-fill);
  color: var(--level-error);
}

.result-row-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  font-size: 11.5px;
  color: var(--color-text-secondary);
}

.snap-id {
  color: var(--accent-light);
}

.result-row-err {
  font-size: 12px;
  color: var(--level-error);
}

.modal-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 10px 16px;
  border-top: 1px solid var(--stroke-1);
}

.footer-left,
.footer-right {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
