<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import type {
  ConfigProfile,
  HandwrittenBindConflict,
  ManagedKeybindMutation,
  ManagedKeybindsState,
  ManagedScript,
} from '../types'
import {
  describeConfigSource,
  formatBindKeyLabel,
  translateBindAction,
} from '../utils/configOverview'
import {
  QUICK_KEYBIND_ACTIONS,
  areBindKeysEquivalent,
  describeHandwrittenConflictPosition,
  mapKeyboardEventToCS2Key,
  mapMouseButtonToCS2Key,
  mapWheelDeltaToCS2Key,
  previewManagedBindLines,
  validateKeybindDraft,
} from '../utils/keyCapture'
import {
  appendActionCommand,
  applyActionCompletion,
  getActionCompletions,
  searchActionCatalog,
  type ActionCatalogScope,
  type ActionSuggestion,
} from '../utils/actionAutocomplete'
import { detectCompoundHoldAliasWarning } from '../utils/scriptSimulator'
import { useEscapeHandler } from '../utils/modalStack'
import { useHibernationGuard } from '../utils/hibernation'

const props = withDefaults(
  defineProps<{
    visible: boolean
    mode: 'add' | 'edit'
    initialKey?: string
    initialAction?: string
    previousKey?: string
    profile: ConfigProfile | null
    managedState: ManagedKeybindsState | null
    managedScripts?: ManagedScript[]
    saving?: boolean
  }>(),
  {
    initialKey: '',
    initialAction: '',
    previousKey: '',
    managedScripts: () => [],
    saving: false,
  },
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', req: ManagedKeybindMutation): void
  (e: 'focus-launch-options'): void
  (e: 'open-cfg-file', filename: string): void
  (e: 'open-script-editor', prefillKey: string): void
}>()

const keyInput = ref('')
const actionInput = ref('')
const unbindPreviousKey = ref(false)
const capturingKey = ref(false)

// 行内补全状态
const actionInputRef = ref<HTMLInputElement | null>(null)
const autocompleteOpen = ref(false)
const autocompleteIndex = ref(0)

// 指令库搜索面板状态
const browserOpen = ref(false)
const browserQuery = ref('')
const browserScope = ref<ActionCatalogScope>('all')

const BROWSER_SCOPES: { id: ActionCatalogScope; label: string }[] = [
  { id: 'all', label: '全部' },
  { id: 'competitive', label: '常用动作' },
  { id: 'alias', label: '自定义别名' },
  { id: 'template', label: '切换模板' },
  { id: 'command', label: '全部指令' },
]

const isVisible = computed(() => props.visible)
useHibernationGuard(isVisible)
useEscapeHandler(isVisible, () => {
  if (capturingKey.value) {
    stopKeyCapture()
    return
  }
  if (autocompleteOpen.value) {
    autocompleteOpen.value = false
    return
  }
  if (browserOpen.value) {
    browserOpen.value = false
    return
  }
  emit('close')
})

watch(
  () => [props.visible, props.mode, props.initialKey, props.initialAction, props.previousKey] as const,
  ([vis]) => {
    stopKeyCapture()
    autocompleteOpen.value = false
    browserOpen.value = false
    browserQuery.value = ''
    browserScope.value = 'all'
    if (vis) {
      keyInput.value = props.initialKey || ''
      actionInput.value = props.initialAction === '<unbound>' ? '' : (props.initialAction || '')
      unbindPreviousKey.value = false
    }
  },
  { immediate: true },
)

const aliasesMap = computed(() => props.profile?.aliases ?? {})

const autocompleteItems = computed<ActionSuggestion[]>(() =>
  getActionCompletions(actionInput.value, aliasesMap.value, 10, props.managedScripts),
)

watch(autocompleteItems, (items) => {
  if (autocompleteIndex.value >= items.length) {
    autocompleteIndex.value = 0
  }
})

const browserItems = computed<ActionSuggestion[]>(() =>
  searchActionCatalog(browserQuery.value, aliasesMap.value, browserScope.value, 40, props.managedScripts),
)

const compoundHoldWarning = computed(() =>
  detectCompoundHoldAliasWarning(actionInput.value, aliasesMap.value, props.managedScripts),
)

function onActionInputFocus() {
  if (autocompleteItems.value.length > 0) {
    autocompleteOpen.value = true
  }
}

function onActionInputChange() {
  autocompleteIndex.value = 0
  autocompleteOpen.value = autocompleteItems.value.length > 0
}

function onActionInputBlur() {
  autocompleteOpen.value = false
}

function selectCompletion(item: ActionSuggestion) {
  actionInput.value = applyActionCompletion(actionInput.value, item)
  autocompleteIndex.value = 0
  // 如果补全后以空格结尾（如 ConVar 待填值或 `toggle `），继续保持候选刷新；否则收起菜单
  autocompleteOpen.value = /\s$/.test(actionInput.value) && autocompleteItems.value.length > 0
  actionInputRef.value?.focus()
}

function onActionKeydown(e: KeyboardEvent) {
  if (!autocompleteOpen.value || autocompleteItems.value.length === 0) {
    if (e.key === 'ArrowDown' && autocompleteItems.value.length > 0) {
      e.preventDefault()
      autocompleteOpen.value = true
      autocompleteIndex.value = 0
    }
    return
  }

  const len = autocompleteItems.value.length
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    autocompleteIndex.value = (autocompleteIndex.value + 1) % len
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    autocompleteIndex.value = (autocompleteIndex.value - 1 + len) % len
  } else if (e.key === 'Tab' || e.key === 'Enter') {
    e.preventDefault()
    const picked = autocompleteItems.value[autocompleteIndex.value]
    if (picked) selectCompletion(picked)
  } else if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    autocompleteOpen.value = false
  }
}

function applyFromBrowser(item: ActionSuggestion, mode: 'replace' | 'append' | 'toggle') {
  if (mode === 'toggle') {
    const cvar = item.label.trim()
    actionInput.value = `toggle ${cvar} 0 1`
  } else if (mode === 'append') {
    actionInput.value = appendActionCommand(actionInput.value, item.insertText.trim())
  } else {
    actionInput.value = item.insertText
  }
  autocompleteOpen.value = false
  actionInputRef.value?.focus()
}

function sourceTagLabel(source: ActionSuggestion['source']): string {
  switch (source) {
    case 'script':
      return '自定义脚本'
    case 'alias':
      return '别名'
    case 'competitive':
      return '常用动作'
    case 'template':
      return '切换模板'
    case 'value':
      return '推荐值'
    default:
      return '指令'
  }
}

const normKey = computed(() => keyInput.value.trim().toLowerCase())
const normPrevKey = computed(() => (props.previousKey || '').trim().toLowerCase())

const isChangingKey = computed(
  () =>
    props.mode === 'edit' &&
    Boolean(normPrevKey.value) &&
    Boolean(normKey.value) &&
    !areBindKeysEquivalent(normPrevKey.value, normKey.value),
)

const previousKeyIsManaged = computed(() => {
  if (!normPrevKey.value) return false
  return (props.managedState?.entries ?? []).some((e) =>
    areBindKeysEquivalent(e.key, normPrevKey.value),
  )
})

const keyDisplay = computed(() =>
  keyInput.value.trim() ? formatBindKeyLabel(keyInput.value.trim()) : null,
)

const actionTranslation = computed(() => {
  const act = actionInput.value.trim()
  if (!act) return null
  return translateBindAction(act, aliasesMap.value)
})

/** Existing active binding on the target key (scancode-aware key-conflict warning). */
const existingKeyConflict = computed(() => {
  if (!normKey.value || !props.profile?.bindings) return null
  if (props.mode === 'edit' && normPrevKey.value && areBindKeysEquivalent(normPrevKey.value, normKey.value)) {
    return null
  }
  const found = Object.values(props.profile.bindings).find(
    (b) => !b.is_unbound && areBindKeysEquivalent(b.raw_key || b.key, normKey.value),
  )
  if (!found) return null
  return {
    entry: found,
    keyLabel: formatBindKeyLabel(found.raw_key || found.key).label,
    translation: translateBindAction(found.action, aliasesMap.value),
    badge: describeConfigSource(found.source, found.source_file),
  }
})

/** Handwritten bind/unbind/unbindall lines outside our managed block matching target or previous key. */
const matchingHandwrittenConflicts = computed<HandwrittenBindConflict[]>(() => {
  const all = props.managedState?.handwritten_binds ?? []
  if (all.length === 0) return []
  const targets: string[] = []
  if (normKey.value) targets.push(normKey.value)
  if (isChangingKey.value && unbindPreviousKey.value && normPrevKey.value) {
    targets.push(normPrevKey.value)
  }
  if (targets.length === 0) return []
  return all.filter(
    (c) =>
      (c.kind === 'unbindall' && c.overrides) ||
      targets.some((t) => areBindKeysEquivalent(c.key, t)),
  )
})

const autoexecMissingLaunch = computed(() => {
  if (props.managedState) return !props.managedState.autoexec_in_launch_options
  if (props.profile) return !props.profile.autoexec_in_launch_options
  return false
})

const validationError = computed(() =>
  validateKeybindDraft(keyInput.value, actionInput.value, 'upsert'),
)

const previewLines = computed(() =>
  previewManagedBindLines({
    mode: 'upsert',
    key: keyInput.value,
    action: actionInput.value,
    previousKey: props.mode === 'edit' ? props.previousKey : '',
    unbindPreviousKey: isChangingKey.value && unbindPreviousKey.value,
    previousKeyIsManaged: previousKeyIsManaged.value,
  }),
)

const canSubmit = computed(
  () => !props.saving && !props.managedState?.malformed_block && validationError.value === '',
)

function handleCapturedKeyDown(e: KeyboardEvent) {
  if (!capturingKey.value) return
  e.preventDefault()
  e.stopPropagation()
  if (e.code === 'Escape' || e.key === 'Escape') {
    stopKeyCapture()
    return
  }
  const mapped = mapKeyboardEventToCS2Key(e)
  if (mapped) {
    keyInput.value = mapped
    stopKeyCapture()
  }
}

function handleCapturedMouseDown(e: MouseEvent) {
  if (!capturingKey.value) return
  const target = e.target as HTMLElement | null
  if (target?.closest('[data-capture-toggle]')) return
  e.preventDefault()
  e.stopPropagation()
  const mapped = mapMouseButtonToCS2Key(e.button)
  if (mapped) {
    keyInput.value = mapped
    stopKeyCapture()
  }
}

function handleCapturedWheel(e: WheelEvent) {
  if (!capturingKey.value) return
  e.preventDefault()
  e.stopPropagation()
  const mapped = mapWheelDeltaToCS2Key(e.deltaY)
  if (mapped) {
    keyInput.value = mapped
    stopKeyCapture()
  }
}

function startKeyCapture() {
  if (capturingKey.value) {
    stopKeyCapture()
    return
  }
  capturingKey.value = true
  window.addEventListener('keydown', handleCapturedKeyDown, true)
  window.addEventListener('mousedown', handleCapturedMouseDown, true)
  window.addEventListener('wheel', handleCapturedWheel, { capture: true, passive: false })
}

function stopKeyCapture() {
  if (!capturingKey.value) return
  capturingKey.value = false
  window.removeEventListener('keydown', handleCapturedKeyDown, true)
  window.removeEventListener('mousedown', handleCapturedMouseDown, true)
  window.removeEventListener('wheel', handleCapturedWheel, true)
}

onUnmounted(() => {
  stopKeyCapture()
})

function handleSubmit() {
  if (!canSubmit.value) return
  emit('submit', {
    mode: 'upsert',
    key: keyInput.value.trim(),
    action: actionInput.value.trim(),
    previous_key: props.mode === 'edit' ? (props.previousKey || '').trim() : '',
    unbind_previous_key: isChangingKey.value && unbindPreviousKey.value,
  })
}
</script>

<template>
  <div
    v-if="visible"
    class="drawer-backdrop"
    data-testid="keybind-editor-backdrop"
    @click.self="emit('close')"
  >
    <aside
      class="keybind-drawer"
      role="dialog"
      aria-modal="true"
      :aria-label="mode === 'edit' ? '编辑按键绑定' : '新增按键绑定'"
      data-testid="keybind-editor-panel"
    >
      <!-- Drawer Header -->
      <header class="drawer-header">
        <div class="drawer-title-group">
          <div class="drawer-title-row">
            <SvgIcon name="edit" :size="14" class="text-accent" />
            <h4>{{ mode === 'edit' ? `改键：${previousKey || initialKey}` : '新增按键绑定' }}</h4>
          </div>
          <span class="scope-subtitle">
            改键保存到 <code>autoexec.cfg</code>，不改游戏原文件
          </span>
        </div>
        <button
          type="button"
          class="btn-drawer-close"
          title="关闭 (Esc)"
          data-testid="keybind-editor-close"
          @click="emit('close')"
        >
          <SvgIcon name="close" :size="14" />
        </button>
      </header>

      <!-- Scrollable Drawer Body -->
      <div class="drawer-body">
        <!-- Malformed block refusal -->
        <div v-if="managedState?.malformed_block" class="drawer-alert error" data-testid="editor-malformed-alert">
          <SvgIcon name="alert-triangle" :size="14" />
          <div class="alert-text">
            <span><code>autoexec.cfg</code> 里的工具改键注释不完整或重复，先修好再保存以免弄乱文件。</span>
            <button
              type="button"
              class="btn-inline-link"
              @click="emit('open-cfg-file', 'autoexec.cfg')"
            >
              打开 autoexec.cfg 检查
            </button>
          </div>
        </div>

        <!-- Missing +exec autoexec.cfg launch check -->
        <div v-if="autoexecMissingLaunch" class="drawer-alert warning" data-testid="editor-missing-launch-alert">
          <SvgIcon name="alert-triangle" :size="14" />
          <div class="alert-text">
            <span>启动项里还没加 <code>+exec autoexec.cfg</code>，进游戏后改键不会自动生效。</span>
            <button
              type="button"
              class="btn-inline-link"
              data-testid="editor-jump-launch-options"
              @click="emit('focus-launch-options')"
            >
              去配启动项
            </button>
          </div>
        </div>

        <!-- Target Key Field -->
        <div class="drawer-field">
          <label class="field-label" for="kb-key-input">目标按键</label>
          <div class="key-input-row">
            <input
              id="kb-key-input"
              v-model="keyInput"
              type="text"
              class="drawer-input mono-font"
              placeholder="如 mouse4、v、mwheeldown"
              data-testid="keybind-key-input"
            />
            <button
              type="button"
              class="btn-capture"
              :class="{ capturing: capturingKey }"
              data-capture-toggle
              data-testid="keybind-capture-btn"
              @click="startKeyCapture"
            >
              <SvgIcon name="key" :size="12" />
              <span>{{ capturingKey ? '请按键 (Esc 取消)' : '点击录入' }}</span>
            </button>
          </div>
          <span v-if="keyDisplay" class="field-hint">
            识别为：<strong>{{ keyDisplay.label }}</strong>
            <code v-if="keyDisplay.changed" class="mono-font">({{ keyDisplay.rawKey }})</code>
          </span>
        </div>

        <!-- Action / Command Field with Inline Autocomplete + Searchable Command Library -->
        <div class="drawer-field">
          <div class="field-label-row">
            <label class="field-label" for="kb-action-input">绑定动作 / 指令</label>
            <div class="field-label-actions">
              <button
                type="button"
                class="btn-browser-toggle"
                data-testid="btn-open-script-from-keybind"
                title="新建按住/松开、多模式循环等自定义脚本"
                @click="emit('open-script-editor', keyInput.trim())"
              >
                <SvgIcon name="zap" :size="11" />
                <span>新建脚本</span>
              </button>
              <button
                type="button"
                class="btn-browser-toggle"
                :class="{ active: browserOpen }"
                data-testid="toggle-command-browser"
                @click="browserOpen = !browserOpen"
              >
                <SvgIcon name="search" :size="11" />
                <span>{{ browserOpen ? '收起指令库' : '搜指令库' }}</span>
              </button>
            </div>
          </div>

          <div class="autocomplete-anchor">
            <input
              id="kb-action-input"
              ref="actionInputRef"
              v-model="actionInput"
              type="text"
              autocomplete="off"
              class="drawer-input mono-font"
              placeholder="输入指令或中文自动补全（↑↓ 选，Tab 确认）"
              data-testid="keybind-action-input"
              @focus="onActionInputFocus"
              @input="onActionInputChange"
              @blur="onActionInputBlur"
              @keydown="onActionKeydown"
            />

            <!-- Inline Autocomplete Dropdown -->
            <div
              v-if="autocompleteOpen && autocompleteItems.length > 0"
              class="autocomplete-menu"
              role="listbox"
              aria-label="指令补全候选"
              data-testid="action-autocomplete-menu"
            >
              <button
                v-for="(item, idx) in autocompleteItems"
                :key="item.id"
                type="button"
                role="option"
                :aria-selected="idx === autocompleteIndex"
                class="ac-item"
                :class="{ active: idx === autocompleteIndex }"
                :data-testid="`ac-item-${idx}`"
                @mousedown.prevent="selectCompletion(item)"
                @mouseenter="autocompleteIndex = idx"
              >
                <div class="ac-item-top">
                  <code class="ac-label mono-font">{{ item.label }}</code>
                  <div class="ac-tags">
                    <span v-if="item.cheats" class="ac-tag cheat">需作弊</span>
                    <span class="ac-tag" :class="`src-${item.source}`">
                      {{ sourceTagLabel(item.source) }}
                    </span>
                  </div>
                </div>
                <span class="ac-desc">{{ item.desc }}</span>
              </button>
            </div>
          </div>

          <span v-if="actionTranslation && actionTranslation.label" class="field-hint">
            中文说明：{{ actionTranslation.label }}
          </span>
          <div
            v-if="compoundHoldWarning"
            class="drawer-alert warning"
            data-testid="compound-hold-alias-warning"
          >
            <SvgIcon name="alert-triangle" :size="13" />
            <div class="alert-text">
              <span>{{ compoundHoldWarning }}</span>
            </div>
          </div>
        </div>

        <!-- Expandable Searchable CS2 Command Browser -->
        <div
          v-if="browserOpen"
          class="command-browser-panel"
          data-testid="command-browser-panel"
        >
          <div class="browser-search-bar">
            <SvgIcon name="search" :size="12" class="browser-search-icon" />
            <input
              v-model="browserQuery"
              type="text"
              class="browser-search-input"
              placeholder="搜中文效果或英文指令，如：雷达、语音、准星、cl_showfps…"
              data-testid="command-browser-search"
            />
          </div>

          <div class="browser-scope-row">
            <button
              v-for="sc in BROWSER_SCOPES"
              :key="sc.id"
              type="button"
              class="scope-pill"
              :class="{ active: browserScope === sc.id }"
              :data-testid="`browser-scope-${sc.id}`"
              @click="browserScope = sc.id"
            >
              {{ sc.label }}
            </button>
          </div>

          <div v-if="browserItems.length === 0" class="browser-empty">
            未找到匹配「{{ browserQuery.trim() }}」的指令
          </div>
          <div v-else class="browser-results" data-testid="command-browser-results">
            <div
              v-for="item in browserItems"
              :key="item.id"
              class="browser-row"
            >
              <div class="browser-row-main">
                <div class="browser-row-head">
                  <code class="browser-cmd mono-font">{{ item.label }}</code>
                  <span v-if="item.cheats" class="ac-tag cheat">需作弊</span>
                  <span v-if="item.def" class="browser-def mono-font">默认 {{ item.def }}</span>
                </div>
                <span class="browser-desc">{{ item.desc }}</span>
              </div>
              <div class="browser-row-actions">
                <button
                  type="button"
                  class="btn-browser-act primary"
                  data-testid="browser-act-fill"
                  @click="applyFromBrowser(item, 'replace')"
                >
                  填入
                </button>
                <button
                  v-if="actionInput.trim()"
                  type="button"
                  class="btn-browser-act"
                  title="以分号 ; 追加到当前动作末尾"
                  data-testid="browser-act-append"
                  @click="applyFromBrowser(item, 'append')"
                >
                  +追加
                </button>
                <button
                  v-if="item.isConvar"
                  type="button"
                  class="btn-browser-act"
                  title="填入 toggle <参数> 0 1 切换模板"
                  data-testid="browser-act-toggle"
                  @click="applyFromBrowser(item, 'toggle')"
                >
                  toggle
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Quick Action Chips (hidden while browser open to stay clean) -->
        <div v-if="!browserOpen" class="quick-actions-block">
          <span class="field-label">常用动作</span>
          <div class="quick-chips">
            <button
              v-for="preset in QUICK_KEYBIND_ACTIONS"
              :key="preset.action"
              type="button"
              class="quick-chip"
              @click="actionInput = preset.action"
            >
              {{ preset.label }}
            </button>
          </div>
        </div>

        <!-- Optional unbind of previous key when changing key -->
        <label
          v-if="isChangingKey"
          class="unbind-prev-option"
          data-testid="unbind-previous-option"
        >
          <input
            v-model="unbindPreviousKey"
            type="checkbox"
            data-testid="unbind-previous-checkbox"
          />
          <span>
            顺便解绑原来的 <code class="mono-font">{{ previousKey }}</code> 键
          </span>
        </label>

        <!-- Live Key-Conflict Warning -->
        <div
          v-if="existingKeyConflict"
          class="drawer-alert warning"
          data-testid="keybind-conflict-warning"
        >
          <SvgIcon name="alert-triangle" :size="14" />
          <div class="alert-text">
            <span>
              <strong>{{ existingKeyConflict.keyLabel }}</strong> 已经绑了
              <code class="mono-font">{{ existingKeyConflict.entry.action }}</code>（{{ existingKeyConflict.translation.label }}），保存后会覆盖它。
            </span>
          </div>
        </div>

        <!-- Live Handwritten Block Conflict Warning -->
        <div
          v-if="matchingHandwrittenConflicts.length > 0"
          class="drawer-alert info"
          data-testid="handwritten-conflict-warning"
        >
          <SvgIcon name="info" :size="14" />
          <div class="alert-text">
            <strong>你有 {{ matchingHandwrittenConflicts.length }} 处手写绑键撞键了：</strong>
            <ul class="conflict-mini-list">
              <li
                v-for="(c, idx) in matchingHandwrittenConflicts"
                :key="`${c.source_file}-${c.line}-${idx}`"
              >
                <code class="mono-font">{{ c.source_file }}:{{ c.line }}</code>
                <code class="mono-font">{{ c.raw }}</code>
                <span class="conflict-pos">· {{ describeHandwrittenConflictPosition(c.position, c.overrides) }}</span>
              </li>
            </ul>
            <button
              type="button"
              class="btn-inline-link"
              @click="emit('open-cfg-file', 'autoexec.cfg')"
            >
              打开 autoexec.cfg 查看
            </button>
          </div>
        </div>

        <!-- Exact CFG Preview -->
        <div v-if="previewLines.length > 0" class="cfg-preview-box" data-testid="keybind-cfg-preview">
          <span class="preview-label">将写入 autoexec.cfg：</span>
          <pre class="preview-code mono-font">{{ previewLines.join('\n') }}</pre>
        </div>
      </div>

      <!-- Sticky Drawer Footer -->
      <footer class="drawer-footer">
        <span
          v-if="validationError && (keyInput || actionInput)"
          class="validation-error"
          data-testid="keybind-validation-error"
        >
          {{ validationError }}
        </span>
        <span v-else class="footer-note">保存前会自动备份 autoexec.cfg</span>
        <div class="footer-btns">
          <button type="button" class="btn-drawer-cancel" @click="emit('close')">
            取消
          </button>
          <button
            type="button"
            class="btn-drawer-submit"
            :disabled="!canSubmit"
            data-testid="keybind-submit-btn"
            @click="handleSubmit"
          >
            <SvgIcon name="check" :size="12" />
            <span>{{ saving ? '保存中…' : '保存到 autoexec.cfg' }}</span>
          </button>
        </div>
      </footer>
    </aside>
  </div>
</template>

<style scoped>
.drawer-backdrop {
  position: fixed;
  inset: 0;
  z-index: 1300;
  background: rgba(0, 0, 0, 0.45);
  display: flex;
  justify-content: flex-end;
}

.keybind-drawer {
  width: clamp(460px, 38vw, 620px);
  max-width: 94vw;
  height: 100%;
  background: var(--bg-surface);
  border-left: 1px solid var(--stroke-2);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.drawer-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  padding: 14px 20px;
  background: var(--surface-1);
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.drawer-title-group {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.drawer-title-row {
  display: flex;
  align-items: center;
  gap: 7px;
}

.drawer-title-row h4 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.scope-subtitle {
  font-size: 11px;
  color: var(--color-text-muted);
}

.scope-subtitle code {
  font-family: var(--font-mono);
  color: var(--color-text-secondary);
}

.btn-drawer-close {
  width: 32px;
  height: 32px;
  border-radius: var(--radius-control);
  border: none;
  background: transparent;
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  transition: var(--transition-fast);
}

.btn-drawer-close:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.drawer-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 16px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.drawer-field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.field-label-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.field-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

.btn-browser-toggle {
  height: 22px;
  padding: 0 8px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 11px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-browser-toggle:hover,
.btn-browser-toggle.active {
  background: var(--accent-subtle);
  border-color: var(--tone-info-stroke);
  color: var(--accent-light);
}

.key-input-row {
  display: flex;
  gap: 6px;
}

.drawer-input {
  width: 100%;
  flex: 1;
  min-width: 0;
  height: var(--control-height);
  padding: 0 10px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12.5px;
  outline: none;
}

.drawer-input:focus {
  border-color: var(--border-active);
}

.autocomplete-anchor {
  position: relative;
}

.autocomplete-menu {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  right: 0;
  z-index: 20;
  max-height: 240px;
  overflow-y: auto;
  border-radius: var(--radius-card);
  border: 1px solid var(--stroke-2);
  background: var(--bg-surface-alt);
  box-shadow: var(--shadow-flyout);
  padding: 4px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.ac-item {
  width: 100%;
  text-align: left;
  padding: 6px 8px;
  border: none;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text);
  display: flex;
  flex-direction: column;
  gap: 2px;
  cursor: pointer;
}

.ac-item.active,
.ac-item:hover {
  background: var(--accent-subtle);
}

.ac-item-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.ac-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--accent-light);
}

.ac-tags {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.ac-tag {
  font-size: 10px;
  padding: 0 5px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  color: var(--color-text-secondary);
}

.field-label-actions {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.ac-tag.src-script {
  color: var(--accent-light);
  background: var(--accent-subtle);
  border-color: var(--tone-accent-mid);
}

.ac-tag.src-alias {
  color: var(--level-success);
  background: var(--status-success-fill);
  border-color: var(--status-success-stroke);
}

.ac-tag.src-template {
  color: var(--accent-light);
  background: var(--tone-info-weak);
  border-color: var(--tone-info-stroke);
}

.ac-tag.cheat {
  color: var(--level-warning);
  background: var(--status-warning-fill);
  border-color: var(--status-warning-stroke);
}

.ac-desc {
  font-size: 11px;
  color: var(--color-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* Command Browser Panel */
.command-browser-panel {
  padding: 10px;
  border-radius: var(--radius-card);
  border: 1px solid var(--tone-info-stroke);
  background: var(--bg-surface-alt);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.browser-search-bar {
  position: relative;
  display: flex;
  align-items: center;
}

.browser-search-icon {
  position: absolute;
  left: 8px;
  color: var(--color-text-muted);
  pointer-events: none;
}

.browser-search-input {
  width: 100%;
  height: var(--control-height-sm);
  padding: 0 9px 0 26px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-app);
  color: var(--color-text);
  font-size: 12px;
  outline: none;
}

.browser-search-input:focus {
  border-color: var(--border-active);
}

.browser-scope-row {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.scope-pill {
  height: 22px;
  padding: 0 8px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--stroke-1);
  background: var(--surface-3);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
}

.scope-pill.active {
  background: var(--accent-subtle);
  border-color: var(--border-active);
  color: var(--accent-light);
}

.browser-empty {
  padding: 14px;
  text-align: center;
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.browser-results {
  max-height: 210px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.browser-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 8px;
  border-radius: var(--radius-control);
  background: var(--surface-1);
  border: 1px solid var(--stroke-1);
}

.browser-row-main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.browser-row-head {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
}

.browser-cmd {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--accent-light);
}

.browser-def {
  font-size: 10px;
  color: var(--color-text-muted);
}

.browser-desc {
  font-size: 11px;
  color: var(--color-text-secondary);
  line-height: 1.35;
}

.browser-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.btn-browser-act {
  height: 22px;
  padding: 0 7px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 10.5px;
  cursor: pointer;
}

.btn-browser-act:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.btn-browser-act.primary {
  background: var(--accent-subtle);
  border-color: var(--tone-info-stroke);
  color: var(--accent-light);
}

.btn-capture {
  height: var(--control-height);
  padding: 0 10px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 11.5px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
  white-space: nowrap;
  transition: var(--transition-fast);
}

.btn-capture:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

.btn-capture.capturing {
  background: var(--accent-subtle);
  border-color: var(--border-active);
  color: var(--accent-light);
}

.field-hint {
  font-size: 11px;
  color: var(--color-text-muted);
}

.quick-actions-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.quick-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.quick-chip {
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--stroke-1);
  background: var(--surface-3);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.quick-chip:hover {
  background: var(--surface-4);
  color: var(--color-text);
  border-color: var(--stroke-2);
}

.unbind-prev-option {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 12px;
  color: var(--color-text-secondary);
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  cursor: pointer;
  line-height: 1.45;
}

.unbind-prev-option input {
  margin-top: 3px;
}

.unbind-prev-option code {
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--color-text);
}

.drawer-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 9px 10px;
  border-radius: var(--radius-control);
  font-size: 11.5px;
  line-height: 1.45;
}

.drawer-alert.warning {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.drawer-alert.error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.drawer-alert.info {
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
}

.drawer-alert code {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 0 4px;
  border-radius: var(--radius-control);
  background: var(--surface-4);
}

.alert-text {
  display: flex;
  flex-direction: column;
  gap: 5px;
  flex: 1;
  min-width: 0;
}

.conflict-mini-list {
  margin: 0;
  padding-left: 16px;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.conflict-pos {
  color: var(--color-text-secondary);
}

.btn-inline-link {
  align-self: flex-start;
  padding: 2px 8px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 11px;
  cursor: pointer;
}

.btn-inline-link:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

.cfg-preview-box {
  padding: 9px 10px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--stroke-1);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.preview-label {
  font-size: 11px;
  color: var(--color-text-muted);
}

.preview-code {
  margin: 0;
  font-size: 11.5px;
  color: var(--level-success);
  white-space: pre-wrap;
  word-break: break-all;
}

.drawer-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 20px;
  background: var(--surface-1);
  border-top: 1px solid var(--border-color);
  flex-shrink: 0;
}

.footer-note {
  font-size: 11px;
  color: var(--color-text-muted);
}

.validation-error {
  font-size: 11.5px;
  color: var(--level-error);
}

.footer-btns {
  display: flex;
  align-items: center;
  gap: 8px;
}

.btn-drawer-cancel {
  height: var(--control-height);
  padding: 0 14px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-drawer-cancel:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

.btn-drawer-submit {
  height: var(--control-height);
  padding: 0 14px;
  border-radius: var(--radius-control);
  border: 1px solid rgba(255, 255, 255, 0.08);
  background: var(--accent);
  color: var(--accent-text);
  font-size: 13px;
  font-weight: 500;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-drawer-submit:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-drawer-submit:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.mono-font {
  font-family: var(--font-mono);
}

.text-accent {
  color: var(--accent-light);
}
</style>
