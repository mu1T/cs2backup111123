<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import type {
  ConfigProfile,
  ManagedScript,
  ManagedScriptKind,
  ManagedScriptMutation,
  ManagedScriptsState,
} from '../types'
import { buildScriptPresets, suggestScriptId, type ScriptPreset } from '../utils/scriptPresets'
import {
  createScriptSimulation,
  stepScriptSimulation,
  validateScriptDraft,
  type ScriptSimulationState,
} from '../utils/scriptSimulator'
import {
  applyActionCompletion,
  getActionCompletions,
  type ActionSuggestion,
} from '../utils/actionAutocomplete'
import {
  mapKeyboardEventToCS2Key,
  mapMouseButtonToCS2Key,
  mapWheelDeltaToCS2Key,
  validateKeybindDraft,
} from '../utils/keyCapture'
import { formatBindKeyLabel } from '../utils/configOverview'
import { useEscapeHandler } from '../utils/modalStack'
import { useHibernationGuard } from '../utils/hibernation'

type EditorModeGroup = 'macro' | 'hold_release' | 'cvar_cycle' | 'state_machine'

const props = withDefaults(
  defineProps<{
    visible: boolean
    mode: 'add' | 'edit'
    initialScript?: ManagedScript | null
    initialBindKey?: string
    profile: ConfigProfile | null
    managedScriptsState: ManagedScriptsState | null
    saving?: boolean
  }>(),
  {
    initialScript: null,
    initialBindKey: '',
    saving: false,
  },
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', req: ManagedScriptMutation): void
  (e: 'focus-launch-options'): void
  (e: 'open-cfg-file', filename: string): void
}>()

const modeGroup = ref<EditorModeGroup>('hold_release')
const cvarSubKind = ref<'toggle' | 'incrementvar' | 'multvar'>('toggle')

const titleInput = ref('')
const idInput = ref('')
const idCustomEdited = ref(false)
const previousId = ref('')

// Mode payloads
const macroCommands = ref<string[]>([''])
const pressCommands = ref<string[]>([''])
const releaseCommands = ref<string[]>([''])
const cvarInput = ref('')
const toggleValuesText = ref('0 1')
const minInput = ref('0.3')
const maxInput = ref('0.9')
const stepInput = ref('0.2')
const stateSteps = ref<{ label: string; commands: string[] }[]>([
  { label: '模式 1', commands: [''] },
  { label: '模式 2', commands: [''] },
])

// Optional same-transaction bind key
const bindKeyInput = ref('')
const capturingKey = ref(false)
const allowOfflineRestricted = ref(false)
const showPreview = ref(true)

// Active inline autocomplete slot (`macro:0`, `press:0`, `release:0`, `cvar`, `state:0:0`)
const activeAcSlot = ref<string>('')
const activeAcQuery = ref<string>('')
const acIndex = ref(0)

// Interactive dry-run simulation state
const simState = ref<ScriptSimulationState | null>(null)

const isVisible = computed(() => props.visible)
useHibernationGuard(isVisible)
useEscapeHandler(isVisible, () => {
  if (capturingKey.value) {
    stopKeyCapture()
    return
  }
  if (activeAcSlot.value && acItems.value.length > 0) {
    activeAcSlot.value = ''
    return
  }
  emit('close')
})

const effectiveKind = computed<ManagedScriptKind>(() => {
  if (modeGroup.value === 'cvar_cycle') return cvarSubKind.value
  return modeGroup.value
})

const presets = computed<ScriptPreset[]>(() => buildScriptPresets(props.profile))
const existingManaged = computed(() => props.managedScriptsState?.scripts ?? [])
const existingIds = computed(() => existingManaged.value.map((s) => s.id))

function resetToFresh(kind: ManagedScriptKind = 'hold_release', prefillKey = '') {
  previousId.value = ''
  idCustomEdited.value = false
  allowOfflineRestricted.value = false
  bindKeyInput.value = prefillKey
  activeAcSlot.value = ''
  if (kind === 'toggle' || kind === 'incrementvar' || kind === 'multvar') {
    modeGroup.value = 'cvar_cycle'
    cvarSubKind.value = kind
  } else {
    modeGroup.value = kind
  }
  idInput.value = suggestScriptId(kind, existingIds.value)
  titleInput.value = ''
  macroCommands.value = ['']
  pressCommands.value = ['']
  releaseCommands.value = ['']
  cvarInput.value = ''
  toggleValuesText.value = '0 1'
  minInput.value = '0.3'
  maxInput.value = '0.9'
  stepInput.value = '0.2'
  stateSteps.value = [
    { label: '模式 1', commands: [''] },
    { label: '模式 2', commands: [''] },
  ]
}

function hydrateFromScript(sc: ManagedScript, isEdit: boolean) {
  previousId.value = isEdit ? sc.id : ''
  idCustomEdited.value = true
  allowOfflineRestricted.value = false
  activeAcSlot.value = ''
  titleInput.value = sc.title || sc.id
  idInput.value = isEdit ? sc.id : suggestScriptId((sc.kind as ManagedScriptKind) || 'macro', existingIds.value)

  if (sc.kind === 'toggle' || sc.kind === 'incrementvar' || sc.kind === 'multvar') {
    modeGroup.value = 'cvar_cycle'
    cvarSubKind.value = sc.kind
    cvarInput.value = sc.convar || ''
    toggleValuesText.value = (sc.values && sc.values.length > 0 ? sc.values : ['0', '1']).join(' ')
    minInput.value = sc.min || '0.3'
    maxInput.value = sc.max || '0.9'
    stepInput.value = sc.step || (sc.kind === 'multvar' ? '2' : '0.2')
  } else if (sc.kind === 'hold_release') {
    modeGroup.value = 'hold_release'
    pressCommands.value = sc.press_commands && sc.press_commands.length > 0 ? [...sc.press_commands] : ['']
    releaseCommands.value = sc.release_commands && sc.release_commands.length > 0 ? [...sc.release_commands] : ['']
  } else if (sc.kind === 'state_machine') {
    modeGroup.value = 'state_machine'
    stateSteps.value =
      sc.states && sc.states.length >= 2
        ? sc.states.map((s, idx) => ({
            label: s.label || `模式 ${idx + 1}`,
            commands: s.commands.length > 0 ? [...s.commands] : [''],
          }))
        : [
            { label: '模式 1', commands: [''] },
            { label: '模式 2', commands: [''] },
          ]
  } else {
    modeGroup.value = 'macro'
    macroCommands.value = sc.commands && sc.commands.length > 0 ? [...sc.commands] : ['']
  }
}

const currentDraft = computed<ManagedScript>(() => {
  const id = idInput.value.trim()
  const kind = effectiveKind.value
  const base: ManagedScript = {
    id,
    title: titleInput.value.trim() || id,
    kind,
    entry_action: kind === 'hold_release' ? `+${id}` : id,
    generated_aliases: [],
    line: 0,
  }
  if (kind === 'macro') {
    base.commands = macroCommands.value.map((s) => s.trim()).filter(Boolean)
  } else if (kind === 'hold_release') {
    base.press_commands = pressCommands.value.map((s) => s.trim()).filter(Boolean)
    base.release_commands = releaseCommands.value.map((s) => s.trim()).filter(Boolean)
  } else if (kind === 'toggle') {
    base.convar = cvarInput.value.trim()
    base.values = toggleValuesText.value.trim().split(/\s+/).filter(Boolean)
  } else if (kind === 'incrementvar' || kind === 'multvar') {
    base.convar = cvarInput.value.trim()
    base.min = minInput.value.trim()
    base.max = maxInput.value.trim()
    base.step = stepInput.value.trim()
  } else if (kind === 'state_machine') {
    base.states = stateSteps.value.map((st, idx) => ({
      label: st.label.trim() || `模式 ${idx + 1}`,
      commands: st.commands.map((c) => c.trim()).filter(Boolean),
    }))
  }
  return base
})

watch(
  () => [props.visible, props.mode, props.initialScript, props.initialBindKey] as const,
  ([vis]) => {
    stopKeyCapture()
    if (!vis) return
    if (props.initialScript) {
      hydrateFromScript(props.initialScript, props.mode === 'edit')
      bindKeyInput.value = props.initialBindKey || ''
    } else {
      resetToFresh('hold_release', props.initialBindKey || '')
    }
    resetSimulation()
  },
  { immediate: true },
)

watch(effectiveKind, (nextKind) => {
  if (!idCustomEdited.value && props.mode === 'add') {
    idInput.value = suggestScriptId(nextKind, existingIds.value)
  }
  if (nextKind === 'multvar' && stepInput.value === '0.2') {
    minInput.value = '0.5'
    maxInput.value = '2'
    stepInput.value = '2'
  }
})

const validation = computed(() =>
  validateScriptDraft(currentDraft.value, {
    existingManaged: existingManaged.value,
    previousId: previousId.value,
    handwrittenAliases: props.managedScriptsState?.handwritten_aliases ?? [],
    profileAliases: props.profile?.aliases ?? {},
    allowOfflineRestricted: allowOfflineRestricted.value,
    bindKey: bindKeyInput.value.trim(),
  }),
)

const bindKeyError = computed(() => {
  if (!bindKeyInput.value.trim()) return ''
  return validateKeybindDraft(bindKeyInput.value, validation.value.entryAction || 'placeholder', 'upsert')
})

const bindKeyDisplay = computed(() =>
  bindKeyInput.value.trim() ? formatBindKeyLabel(bindKeyInput.value.trim()) : null,
)

const autoexecMissingLaunch = computed(() => {
  if (props.managedScriptsState) return !props.managedScriptsState.autoexec_in_launch_options
  if (props.profile) return !props.profile.autoexec_in_launch_options
  return false
})

const canSubmit = computed(
  () =>
    !props.saving &&
    !props.managedScriptsState?.malformed_block &&
    validation.value.errors.length === 0 &&
    bindKeyError.value === '',
)

// Inline command autocomplete for command & ConVar fields
const acItems = computed<ActionSuggestion[]>(() => {
  if (!activeAcSlot.value || !activeAcQuery.value.trim()) return []
  const items = getActionCompletions(
    activeAcQuery.value,
    props.profile?.aliases ?? {},
    8,
    existingManaged.value,
  )
  if (activeAcSlot.value === 'cvar') {
    return items.filter((i) => i.isConvar)
  }
  return items
})

function openSlotAc(slot: string, value: string) {
  activeAcSlot.value = slot
  activeAcQuery.value = value
  acIndex.value = 0
}

function closeSlotAc() {
  activeAcSlot.value = ''
}

function pickAcSuggestion(item: ActionSuggestion, applyFn: (val: string) => void, currentVal: string) {
  if (activeAcSlot.value === 'cvar') {
    applyFn(item.label.trim())
  } else {
    applyFn(applyActionCompletion(currentVal, item).trimEnd())
  }
  activeAcSlot.value = ''
}

function handleAcKeydown(e: KeyboardEvent, applyFn: (val: string) => void, currentVal: string) {
  if (!activeAcSlot.value || acItems.value.length === 0) return
  const len = acItems.value.length
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    acIndex.value = (acIndex.value + 1) % len
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    acIndex.value = (acIndex.value - 1 + len) % len
  } else if (e.key === 'Tab' || e.key === 'Enter') {
    e.preventDefault()
    const picked = acItems.value[acIndex.value]
    if (picked) pickAcSuggestion(picked, applyFn, currentVal)
  } else if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    activeAcSlot.value = ''
  }
}

function applyPreset(preset: ScriptPreset) {
  hydrateFromScript(preset.draft, false)
  // Keep user-friendly default preset ID if unused, else append suffix
  const used = new Set(existingIds.value.map((s) => s.toLowerCase()))
  let nextId = preset.draft.id
  if (used.has(nextId.toLowerCase())) {
    nextId = suggestScriptId(preset.draft.kind as ManagedScriptKind, existingIds.value)
  }
  idInput.value = nextId
  idCustomEdited.value = true
  resetSimulation()
}

/** Auto-populates release_commands in hold_release using the account's live ConVar values. */
function fillReleaseFromCurrentConvars() {
  const convars = props.profile?.convars ?? {}
  const next: string[] = []
  for (const raw of pressCommands.value) {
    const trimmed = raw.trim()
    if (!trimmed) continue
    const head = trimmed.split(/\s+/)[0]?.toLowerCase()
    if (head && convars[head]?.value !== undefined) {
      next.push(`${head} ${convars[head].value}`)
    }
  }
  if (next.length > 0) {
    releaseCommands.value = next
    resetSimulation()
  }
}

// Simulation helpers
function resetSimulation() {
  simState.value = createScriptSimulation(currentDraft.value, props.profile)
}

watch(
  () => JSON.stringify(currentDraft.value),
  () => {
    resetSimulation()
  },
)

function triggerSim(event: 'press' | 'hold' | 'release') {
  if (!simState.value) resetSimulation()
  if (!simState.value) return
  simState.value = stepScriptSimulation(simState.value, currentDraft.value, event)
}

// Key capture for optional bind_key field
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
    bindKeyInput.value = mapped
    stopKeyCapture()
  }
}

function handleCapturedMouseDown(e: MouseEvent) {
  if (!capturingKey.value) return
  const target = e.target as HTMLElement | null
  if (target?.closest('[data-script-capture-toggle]')) return
  e.preventDefault()
  e.stopPropagation()
  const mapped = mapMouseButtonToCS2Key(e.button)
  if (mapped) {
    bindKeyInput.value = mapped
    stopKeyCapture()
  }
}

function handleCapturedWheel(e: WheelEvent) {
  if (!capturingKey.value) return
  e.preventDefault()
  e.stopPropagation()
  const mapped = mapWheelDeltaToCS2Key(e.deltaY)
  if (mapped) {
    bindKeyInput.value = mapped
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

function addStateStep() {
  if (stateSteps.value.length >= 16) return
  stateSteps.value.push({ label: `模式 ${stateSteps.value.length + 1}`, commands: [''] })
}

function removeStateStep(idx: number) {
  if (stateSteps.value.length <= 2) return
  stateSteps.value.splice(idx, 1)
}

function handleSubmit() {
  if (!canSubmit.value) return
  emit('submit', {
    script: currentDraft.value,
    previous_id: previousId.value || undefined,
    bind_key: bindKeyInput.value.trim() || undefined,
    allow_offline_restricted: allowOfflineRestricted.value || undefined,
  })
}
</script>

<template>
  <div
    v-if="visible"
    class="drawer-backdrop"
    data-testid="script-editor-backdrop"
    @click.self="emit('close')"
  >
    <aside
      class="script-drawer"
      role="dialog"
      aria-modal="true"
      :aria-label="mode === 'edit' ? '编辑自定义脚本' : '新建自定义脚本'"
      data-testid="script-editor-panel"
    >
      <!-- Header -->
      <header class="drawer-header">
        <div class="drawer-title-group">
          <div class="drawer-title-row">
            <SvgIcon name="zap" :size="14" class="text-accent" />
            <h4>{{ mode === 'edit' ? `编辑脚本：${previousId || idInput}` : '新建自定义脚本' }}</h4>
          </div>
          <span class="scope-subtitle">
            保存到 <code>autoexec.cfg</code>，不改游戏原文件
          </span>
        </div>
        <button
          type="button"
          class="btn-drawer-close"
          title="关闭 (Esc)"
          data-testid="script-editor-close"
          @click="emit('close')"
        >
          <SvgIcon name="close" :size="14" />
        </button>
      </header>

      <!-- Scrollable Body -->
      <div class="drawer-body">
        <div v-if="managedScriptsState?.malformed_block" class="drawer-alert error" data-testid="script-malformed-alert">
          <SvgIcon name="alert-triangle" :size="14" />
          <div class="alert-text">
            <span><code>autoexec.cfg</code> 里的工具脚本注释不完整或重复，先修好再保存以免弄乱文件。</span>
            <button type="button" class="btn-inline-link" @click="emit('open-cfg-file', 'autoexec.cfg')">
              打开 autoexec.cfg 检查
            </button>
          </div>
        </div>

        <div v-if="autoexecMissingLaunch" class="drawer-alert warning" data-testid="script-missing-launch-alert">
          <SvgIcon name="alert-triangle" :size="14" />
          <div class="alert-text">
            <span>退出 CS2 后自定义别名会清空，启动项里要加上 <code>+exec autoexec.cfg</code> 才能每次自动生效。</span>
            <button type="button" class="btn-inline-link" @click="emit('focus-launch-options')">
              去配启动项
            </button>
          </div>
        </div>

        <!-- 6 Curated Legal Presets -->
        <div v-if="mode === 'add'" class="preset-section">
          <div class="section-mini-head">
            <span>常用模板（点一下直接填好，松开值会自动读你当前设置）</span>
          </div>
          <div class="preset-chips-grid">
            <button
              v-for="p in presets"
              :key="p.id"
              type="button"
              class="preset-card-btn"
              :data-testid="`script-preset-${p.id}`"
              :title="p.summary"
              @click="applyPreset(p)"
            >
              <div class="preset-card-top">
                <span class="preset-name">{{ p.name }}</span>
                <span class="preset-badge">{{ p.badge }}</span>
              </div>
              <span class="preset-desc">{{ p.summary }}</span>
            </button>
          </div>
        </div>

        <!-- Mode Selector -->
        <div class="mode-tabs" role="tablist" aria-label="脚本类型">
          <button
            type="button"
            class="mode-tab"
            :class="{ active: modeGroup === 'hold_release' }"
            data-testid="script-mode-hold_release"
            @click="modeGroup = 'hold_release'"
          >
            按住 / 松开
          </button>
          <button
            type="button"
            class="mode-tab"
            :class="{ active: modeGroup === 'cvar_cycle' }"
            data-testid="script-mode-cvar_cycle"
            @click="modeGroup = 'cvar_cycle'"
          >
            参数切换 / 增减
          </button>
          <button
            type="button"
            class="mode-tab"
            :class="{ active: modeGroup === 'state_machine' }"
            data-testid="script-mode-state_machine"
            @click="modeGroup = 'state_machine'"
          >
            多模式循环
          </button>
          <button
            type="button"
            class="mode-tab"
            :class="{ active: modeGroup === 'macro' }"
            data-testid="script-mode-macro"
            @click="modeGroup = 'macro'"
          >
            快捷宏
          </button>
        </div>

        <!-- Script Title + Identifier -->
        <div class="meta-two-col">
          <div class="drawer-field">
            <label class="field-label" for="script-title-input">脚本名字</label>
            <input
              id="script-title-input"
              v-model="titleInput"
              type="text"
              class="drawer-input"
              placeholder="如：按住烟雾弹大准星"
              data-testid="script-title-input"
            />
          </div>
          <div class="drawer-field">
            <label class="field-label" for="script-id-input">
              指令名 <span class="label-hint">（默认 cs2b_，可改）</span>
            </label>
            <input
              id="script-id-input"
              v-model="idInput"
              type="text"
              class="drawer-input mono-font"
              placeholder="cs2b_radar"
              data-testid="script-id-input"
              @input="idCustomEdited = true"
            />
          </div>
        </div>
        <div class="entry-preview-line">
          <span>绑键时填：</span>
          <code class="entry-code mono-font">{{ validation.entryAction || '—' }}</code>
          <span v-if="effectiveKind === 'hold_release'" class="entry-note">
            （按住走 <code>+{{ idInput.trim() || 'id' }}</code>，松手自动走 <code>-{{ idInput.trim() || 'id' }}</code>）
          </span>
        </div>

        <!-- ================================================================
             Mode 1: Macro (Ordered Command List)
           ================================================================ -->
        <div v-if="modeGroup === 'macro'" class="logic-editor-box">
          <div class="box-head">
            <span class="box-title">依次执行的指令</span>
            <button
              type="button"
              class="btn-mini-add"
              data-testid="script-cmd-add"
              @click="macroCommands.push('')"
            >
              <SvgIcon name="plus" :size="11" />
              <span>加一行</span>
            </button>
          </div>
          <div v-for="(_, idx) in macroCommands" :key="`macro-${idx}`" class="cmd-row-anchor">
            <div class="cmd-row">
              <input
                v-model="macroCommands[idx]"
                type="text"
                class="drawer-input mono-font"
                placeholder="如：buy ak47 或 cl_showfps 1"
                :data-testid="`script-cmd-input-${idx}`"
                @focus="openSlotAc(`macro:${idx}`, macroCommands[idx])"
                @input="openSlotAc(`macro:${idx}`, macroCommands[idx])"
                @blur="closeSlotAc"
                @keydown="(e) => handleAcKeydown(e, (v) => (macroCommands[idx] = v), macroCommands[idx])"
              />
              <button
                v-if="macroCommands.length > 1"
                type="button"
                class="btn-icon-remove"
                :data-testid="`script-cmd-remove-${idx}`"
                title="移除此行"
                @click="macroCommands.splice(idx, 1)"
              >
                <SvgIcon name="x" :size="12" />
              </button>
            </div>
            <div v-if="activeAcSlot === `macro:${idx}` && acItems.length > 0" class="inline-ac-menu">
              <button
                v-for="(item, aIdx) in acItems"
                :key="item.id"
                type="button"
                class="inline-ac-item"
                :class="{ active: aIdx === acIndex }"
                @mousedown.prevent="pickAcSuggestion(item, (v) => (macroCommands[idx] = v), macroCommands[idx])"
                @mouseenter="acIndex = aIdx"
              >
                <code class="mono-font">{{ item.label }}</code>
                <span class="ac-desc">{{ item.desc }}</span>
              </button>
            </div>
          </div>
        </div>

        <!-- ================================================================
             Mode 2: Hold / Release (+/-)
           ================================================================ -->
        <div v-else-if="modeGroup === 'hold_release'" class="logic-editor-box">
          <div class="box-head">
            <span class="box-title phase-hold-label">按下按键时执行 (+{{ idInput.trim() || 'id' }})</span>
            <button
              type="button"
              class="btn-mini-add"
              data-testid="script-press-add"
              @click="pressCommands.push('')"
            >
              <SvgIcon name="plus" :size="11" />
              <span>加一行</span>
            </button>
          </div>
          <div v-for="(_, idx) in pressCommands" :key="`press-${idx}`" class="cmd-row-anchor">
            <div class="cmd-row">
              <input
                v-model="pressCommands[idx]"
                type="text"
                class="drawer-input mono-font"
                placeholder="如：cl_crosshairsize 1000"
                :data-testid="`script-press-input-${idx}`"
                @focus="openSlotAc(`press:${idx}`, pressCommands[idx])"
                @input="openSlotAc(`press:${idx}`, pressCommands[idx])"
                @blur="closeSlotAc"
                @keydown="(e) => handleAcKeydown(e, (v) => (pressCommands[idx] = v), pressCommands[idx])"
              />
              <button
                v-if="pressCommands.length > 1"
                type="button"
                class="btn-icon-remove"
                @click="pressCommands.splice(idx, 1)"
              >
                <SvgIcon name="x" :size="12" />
              </button>
            </div>
            <div v-if="activeAcSlot === `press:${idx}` && acItems.length > 0" class="inline-ac-menu">
              <button
                v-for="(item, aIdx) in acItems"
                :key="item.id"
                type="button"
                class="inline-ac-item"
                :class="{ active: aIdx === acIndex }"
                @mousedown.prevent="pickAcSuggestion(item, (v) => (pressCommands[idx] = v), pressCommands[idx])"
                @mouseenter="acIndex = aIdx"
              >
                <code class="mono-font">{{ item.label }}</code>
                <span class="ac-desc">{{ item.desc }}</span>
              </button>
            </div>
          </div>

          <div class="box-head release-head">
            <span class="box-title phase-release-label">松开按键时恢复 (-{{ idInput.trim() || 'id' }})</span>
            <div class="box-head-actions">
              <button
                type="button"
                class="btn-mini-subtle"
                data-testid="script-fill-current-convars"
                title="读取当前账号里这些参数的数值填进来"
                @click="fillReleaseFromCurrentConvars"
              >
                <SvgIcon name="refresh" :size="10" />
                <span>读取当前游戏参数</span>
              </button>
              <button
                type="button"
                class="btn-mini-add"
                data-testid="script-release-add"
                @click="releaseCommands.push('')"
              >
                <SvgIcon name="plus" :size="11" />
                <span>加一行</span>
              </button>
            </div>
          </div>
          <div v-for="(_, idx) in releaseCommands" :key="`release-${idx}`" class="cmd-row-anchor">
            <div class="cmd-row">
              <input
                v-model="releaseCommands[idx]"
                type="text"
                class="drawer-input mono-font"
                placeholder="如：cl_crosshairsize 2.5"
                :data-testid="`script-release-input-${idx}`"
                @focus="openSlotAc(`release:${idx}`, releaseCommands[idx])"
                @input="openSlotAc(`release:${idx}`, releaseCommands[idx])"
                @blur="closeSlotAc"
                @keydown="(e) => handleAcKeydown(e, (v) => (releaseCommands[idx] = v), releaseCommands[idx])"
              />
              <button
                v-if="releaseCommands.length > 1"
                type="button"
                class="btn-icon-remove"
                @click="releaseCommands.splice(idx, 1)"
              >
                <SvgIcon name="x" :size="12" />
              </button>
            </div>
            <div v-if="activeAcSlot === `release:${idx}` && acItems.length > 0" class="inline-ac-menu">
              <button
                v-for="(item, aIdx) in acItems"
                :key="item.id"
                type="button"
                class="inline-ac-item"
                :class="{ active: aIdx === acIndex }"
                @mousedown.prevent="pickAcSuggestion(item, (v) => (releaseCommands[idx] = v), releaseCommands[idx])"
                @mouseenter="acIndex = aIdx"
              >
                <code class="mono-font">{{ item.label }}</code>
                <span class="ac-desc">{{ item.desc }}</span>
              </button>
            </div>
          </div>
        </div>

        <!-- ================================================================
             Mode 3: Single-ConVar Cycle / Step / Multiply
           ================================================================ -->
        <div v-else-if="modeGroup === 'cvar_cycle'" class="logic-editor-box">
          <div class="subkind-row">
            <button
              type="button"
              class="subkind-pill"
              :class="{ active: cvarSubKind === 'toggle' }"
              data-testid="script-cvar-subkind-toggle"
              @click="cvarSubKind = 'toggle'"
            >
              循环切换 (toggle)
            </button>
            <button
              type="button"
              class="subkind-pill"
              :class="{ active: cvarSubKind === 'incrementvar' }"
              data-testid="script-cvar-subkind-incrementvar"
              @click="cvarSubKind = 'incrementvar'"
            >
              逐档增减 (incrementvar)
            </button>
            <button
              type="button"
              class="subkind-pill"
              :class="{ active: cvarSubKind === 'multvar' }"
              data-testid="script-cvar-subkind-multvar"
              @click="cvarSubKind = 'multvar'"
            >
              按倍率缩放 (multvar)
            </button>
          </div>

          <div class="drawer-field cmd-row-anchor">
            <label class="field-label" for="script-cvar-input">要切换的参数</label>
            <input
              id="script-cvar-input"
              v-model="cvarInput"
              type="text"
              class="drawer-input mono-font"
              placeholder="如：cl_radar_scale、volume、sensitivity"
              data-testid="script-cvar-input"
              @focus="openSlotAc('cvar', cvarInput)"
              @input="openSlotAc('cvar', cvarInput)"
              @blur="closeSlotAc"
              @keydown="(e) => handleAcKeydown(e, (v) => (cvarInput = v), cvarInput)"
            />
            <div v-if="activeAcSlot === 'cvar' && acItems.length > 0" class="inline-ac-menu">
              <button
                v-for="(item, aIdx) in acItems"
                :key="item.id"
                type="button"
                class="inline-ac-item"
                :class="{ active: aIdx === acIndex }"
                @mousedown.prevent="pickAcSuggestion(item, (v) => (cvarInput = v), cvarInput)"
                @mouseenter="acIndex = aIdx"
              >
                <code class="mono-font">{{ item.label }}</code>
                <span class="ac-desc">{{ item.desc }}</span>
              </button>
            </div>
          </div>

          <div v-if="cvarSubKind === 'toggle'" class="drawer-field">
            <label class="field-label" for="script-toggle-values">
              要切换的值 <span class="label-hint">（空格隔开，如 0.15 0.4 0.7；留空默认 0 和 1）</span>
            </label>
            <input
              id="script-toggle-values"
              v-model="toggleValuesText"
              type="text"
              class="drawer-input mono-font"
              placeholder="0 1"
              data-testid="script-toggle-values"
            />
          </div>

          <div v-else class="range-three-col">
            <div class="drawer-field">
              <label class="field-label" for="script-min-input">最小值</label>
              <input
                id="script-min-input"
                v-model="minInput"
                type="text"
                class="drawer-input mono-font"
                data-testid="script-min-input"
              />
            </div>
            <div class="drawer-field">
              <label class="field-label" for="script-max-input">最大值</label>
              <input
                id="script-max-input"
                v-model="maxInput"
                type="text"
                class="drawer-input mono-font"
                data-testid="script-max-input"
              />
            </div>
            <div class="drawer-field">
              <label class="field-label" for="script-step-input">
                {{ cvarSubKind === 'multvar' ? '每次倍率' : '每次增减' }}
              </label>
              <input
                id="script-step-input"
                v-model="stepInput"
                type="text"
                class="drawer-input mono-font"
                data-testid="script-step-input"
              />
            </div>
          </div>
        </div>

        <!-- ================================================================
             Mode 4: Multi-Command Cyclic State Machine
           ================================================================ -->
        <div v-else class="logic-editor-box">
          <div class="box-head">
            <span class="box-title">按顺序轮流切换的模式（到底后自动回第 1 个）</span>
            <button
              type="button"
              class="btn-mini-add"
              :disabled="stateSteps.length >= 16"
              data-testid="script-state-add"
              @click="addStateStep"
            >
              <SvgIcon name="plus" :size="11" />
              <span>加个模式</span>
            </button>
          </div>
          <div
            v-for="(st, sIdx) in stateSteps"
            :key="`state-${sIdx}`"
            class="state-step-card"
          >
            <div class="state-step-head">
              <span class="state-num-pill">模式 {{ sIdx + 1 }}</span>
              <input
                v-model="st.label"
                type="text"
                class="state-label-input"
                placeholder="模式名字（如 残局静音）"
                :data-testid="`script-state-label-${sIdx}`"
              />
              <button
                type="button"
                class="btn-mini-subtle"
                @click="st.commands.push('')"
              >
                +指令
              </button>
              <button
                v-if="stateSteps.length > 2"
                type="button"
                class="btn-icon-remove"
                title="删除此模式"
                @click="removeStateStep(sIdx)"
              >
                <SvgIcon name="trash" :size="11" />
              </button>
            </div>
            <div
              v-for="(_, cIdx) in st.commands"
              :key="`st-${sIdx}-${cIdx}`"
              class="cmd-row-anchor"
            >
              <div class="cmd-row">
                <input
                  v-model="st.commands[cIdx]"
                  type="text"
                  class="drawer-input mono-font"
                  placeholder="该模式下执行的指令，如 snd_voipvolume 0"
                  :data-testid="`script-state-cmd-${sIdx}-${cIdx}`"
                  @focus="openSlotAc(`state:${sIdx}:${cIdx}`, st.commands[cIdx])"
                  @input="openSlotAc(`state:${sIdx}:${cIdx}`, st.commands[cIdx])"
                  @blur="closeSlotAc"
                  @keydown="(e) => handleAcKeydown(e, (v) => (st.commands[cIdx] = v), st.commands[cIdx])"
                />
                <button
                  v-if="st.commands.length > 1"
                  type="button"
                  class="btn-icon-remove"
                  @click="st.commands.splice(cIdx, 1)"
                >
                  <SvgIcon name="x" :size="12" />
                </button>
              </div>
              <div v-if="activeAcSlot === `state:${sIdx}:${cIdx}` && acItems.length > 0" class="inline-ac-menu">
                <button
                  v-for="(item, aIdx) in acItems"
                  :key="item.id"
                  type="button"
                  class="inline-ac-item"
                  :class="{ active: aIdx === acIndex }"
                  @mousedown.prevent="pickAcSuggestion(item, (v) => (st.commands[cIdx] = v), st.commands[cIdx])"
                  @mouseenter="acIndex = aIdx"
                >
                  <code class="mono-font">{{ item.label }}</code>
                  <span class="ac-desc">{{ item.desc }}</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Optional Atomic Bind Key -->
        <div class="bind-optional-box">
          <div class="box-head">
            <span class="box-title">顺便绑到一个键上（可选）</span>
          </div>
          <div class="key-input-row">
            <input
              v-model="bindKeyInput"
              type="text"
              class="drawer-input mono-font"
              placeholder="留空只保存脚本；或填 alt、mouse4、p"
              data-testid="script-bind-key-input"
            />
            <button
              type="button"
              class="btn-capture"
              :class="{ capturing: capturingKey }"
              data-script-capture-toggle
              data-testid="script-bind-capture-btn"
              @click="startKeyCapture"
            >
              <SvgIcon name="key" :size="12" />
              <span>{{ capturingKey ? '请按键 (Esc)' : '点击录入' }}</span>
            </button>
          </div>
          <span v-if="bindKeyDisplay" class="field-hint">
            将写入：<code>bind "{{ bindKeyInput.trim() }}" "{{ validation.entryAction }}"</code>（{{ bindKeyDisplay.label }}）
          </span>
          <span v-if="bindKeyError" class="field-error">{{ bindKeyError }}</span>
        </div>

        <!-- Real-Time Static Analysis & Valve Compliance Diagnostics -->
        <div
          v-if="validation.diagnostics.length > 0"
          class="diagnostics-stack"
          data-testid="script-diagnostics-box"
        >
          <div
            v-for="(d, idx) in validation.diagnostics"
            :key="`${d.code}-${idx}`"
            class="drawer-alert"
            :class="d.severity === 'error' ? 'error' : 'warning'"
          >
            <SvgIcon name="alert-triangle" :size="13" />
            <div class="alert-text">
              <span>{{ d.message }}</span>
            </div>
          </div>
        </div>

        <!-- Valve Compliance Explicit Offline Override Checkbox -->
        <label
          v-if="validation.requiresOfflineAck"
          class="offline-ack-box"
          data-testid="script-offline-ack-box"
        >
          <input
            v-model="allowOfflineRestricted"
            type="checkbox"
            data-testid="script-offline-ack-checkbox"
          />
          <span>我只在本地跑图 / 自定义服（<code>sv_cheats 1</code>）里用，继续保存</span>
        </label>

        <!-- Interactive Dry-Run Step Simulator -->
        <div class="sim-box" data-testid="script-sim-box">
          <div class="sim-head">
            <div class="sim-title">
              <SvgIcon name="play" :size="12" class="text-accent" />
              <span>试按预览</span>
            </div>
            <div class="sim-controls">
              <template v-if="effectiveKind === 'hold_release'">
                <button
                  type="button"
                  class="btn-sim primary"
                  :disabled="validation.previewLines.length === 0"
                  data-testid="script-sim-hold"
                  @click="triggerSim('hold')"
                >
                  按住测试
                </button>
                <button
                  type="button"
                  class="btn-sim"
                  :disabled="validation.previewLines.length === 0"
                  data-testid="script-sim-release"
                  @click="triggerSim('release')"
                >
                  松开测试
                </button>
              </template>
              <button
                v-else
                type="button"
                class="btn-sim primary"
                :disabled="validation.previewLines.length === 0"
                data-testid="script-sim-press"
                @click="triggerSim('press')"
              >
                按一下试试
              </button>
              <button
                type="button"
                class="btn-sim"
                data-testid="script-sim-reset"
                @click="resetSimulation"
              >
                重置
              </button>
            </div>
          </div>

          <div v-if="simState && Object.keys(simState.convars).length > 0" class="sim-convars-bar">
            <span
              v-for="(val, key) in simState.convars"
              :key="key"
              class="sim-cvar-chip mono-font"
            >
              {{ key }} = <strong>{{ val }}</strong>
            </span>
          </div>

          <div v-if="simState && simState.history.length > 0" class="sim-history" data-testid="script-sim-history">
            <div v-for="rec in simState.history.slice(0, 3)" :key="rec.stepNumber" class="sim-rec-row">
              <span class="sim-rec-label">{{ rec.eventLabel }}</span>
              <code class="sim-rec-cmds mono-font">{{ rec.executedCommands.join('; ') }}</code>
              <span v-for="(ch, ci) in rec.changes" :key="`${ch.convar}-${ci}`" class="sim-delta mono-font">
                {{ ch.convar }}: {{ ch.before }} → {{ ch.after }}
              </span>
            </div>
          </div>
          <div v-else class="sim-placeholder">
            点上面按钮，看看每次按键后参数怎么变。
          </div>
        </div>

        <!-- Generated CFG Preview -->
        <div v-if="validation.previewLines.length > 0" class="preview-box">
          <button
            type="button"
            class="preview-toggle-btn"
            @click="showPreview = !showPreview"
          >
            <SvgIcon name="terminal" :size="12" />
            <span>将写入 autoexec.cfg 的指令（{{ validation.previewLines.length }} 行）</span>
            <SvgIcon :name="showPreview ? 'chevron-up' : 'chevron-down'" :size="11" />
          </button>
          <pre
            v-if="showPreview"
            class="preview-code mono-font"
            data-testid="script-cfg-preview"
          >{{ validation.previewLines.join('\n') }}</pre>
        </div>
      </div>

      <!-- Footer -->
      <footer class="drawer-footer">
        <button type="button" class="btn-footer-cancel" @click="emit('close')">取消</button>
        <button
          type="button"
          class="btn-footer-primary"
          :disabled="!canSubmit"
          data-testid="script-submit-btn"
          @click="handleSubmit"
        >
          <SvgIcon name="check" :size="13" />
          <span>{{ saving ? '保存中…' : bindKeyInput.trim() ? '保存并绑键' : '保存到 autoexec.cfg' }}</span>
        </button>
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

.script-drawer {
  width: clamp(520px, 42vw, 700px);
  max-width: 94vw;
  height: 100%;
  background: var(--bg-surface);
  border-left: 1px solid var(--stroke-2);
  display: flex;
  flex-direction: column;
  box-shadow: var(--shadow-dialog);
}

.drawer-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  padding: 14px 20px;
  border-bottom: 1px solid var(--border-color);
  background: var(--surface-1);
}

.drawer-title-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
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
  color: var(--accent-light);
}

.btn-drawer-close {
  width: 32px;
  height: 32px;
  border: none;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-drawer-close:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.drawer-body {
  flex: 1;
  overflow-y: auto;
  padding: 16px 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.drawer-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 6px;
  font-size: 12px;
  line-height: 1.45;
}

.drawer-alert.warning {
  background: rgba(252, 225, 0, 0.08);
  border: 1px solid rgba(252, 225, 0, 0.28);
  color: var(--level-warning);
}

.drawer-alert.error {
  background: var(--tone-error-weak);
  border: 1px solid var(--tone-error-strong);
  color: var(--level-error);
}

.alert-text {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.btn-inline-link {
  align-self: flex-start;
  border: none;
  background: transparent;
  color: var(--accent-light);
  font-size: 11px;
  padding: 0;
  text-decoration: underline;
  cursor: pointer;
}

.preset-section {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.section-mini-head {
  font-size: 11px;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.preset-chips-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
}

.preset-card-btn {
  text-align: left;
  padding: 7px 9px;
  border-radius: 6px;
  border: 1px solid var(--stroke-1);
  background: var(--surface-2);
  color: var(--color-text);
  display: flex;
  flex-direction: column;
  gap: 3px;
  cursor: pointer;
}

.preset-card-btn:hover {
  background: var(--surface-4);
  border-color: var(--border-active);
}

.preset-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
}

.preset-name {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text);
}

.preset-badge {
  font-size: 10px;
  padding: 1px 5px;
  border-radius: 3px;
  background: var(--accent-subtle);
  color: var(--accent-light);
  white-space: nowrap;
}

.preset-desc {
  font-size: 11px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mode-tabs {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 4px;
  padding: 3px;
  border-radius: 6px;
  background: var(--surface-1);
  border: 1px solid var(--stroke-1);
}

.mode-tab {
  padding: 6px 4px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
}

.mode-tab:hover {
  color: var(--color-text);
  background: var(--surface-3);
}

.mode-tab.active {
  background: var(--accent-subtle);
  border-color: var(--tone-accent-mid);
  color: var(--accent-light);
  font-weight: 600;
}

.meta-two-col {
  display: grid;
  grid-template-columns: 1.15fr 1fr;
  gap: 8px;
}

.drawer-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.field-label {
  font-size: 11px;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.label-hint {
  font-weight: 400;
  color: var(--color-text-muted);
}

.drawer-input {
  width: 100%;
  height: 30px;
  padding: 0 9px;
  border-radius: 4px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12px;
  box-sizing: border-box;
}

.drawer-input:focus {
  outline: none;
  border-color: var(--border-active);
  background: var(--bg-control-hover);
}

.entry-preview-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 11px;
  color: var(--color-text-muted);
}

.entry-code {
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--tone-accent-weak);
  border: 1px solid var(--tone-accent-mid);
  color: var(--accent-light);
  font-weight: 600;
}

.entry-note code {
  color: var(--color-text-secondary);
}

.logic-editor-box,
.bind-optional-box,
.sim-box {
  padding: 10px;
  border-radius: 6px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.box-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.release-head {
  margin-top: 4px;
  padding-top: 8px;
  border-top: 1px dashed var(--divider);
}

.box-head-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.box-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text);
}

.phase-hold-label {
  color: var(--accent-light);
}

.phase-release-label {
  color: var(--level-success);
}

.btn-mini-add,
.btn-mini-subtle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px;
  border-radius: 4px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
}

.btn-mini-add:hover,
.btn-mini-subtle:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.cmd-row-anchor {
  position: relative;
}

.cmd-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.btn-icon-remove {
  width: 26px;
  height: 26px;
  flex-shrink: 0;
  border-radius: 4px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.btn-icon-remove:hover {
  color: var(--level-error);
  border-color: var(--tone-error-strong);
}

.inline-ac-menu {
  position: absolute;
  top: calc(100% + 2px);
  left: 0;
  right: 0;
  z-index: 25;
  max-height: 170px;
  overflow-y: auto;
  background: var(--bg-card-solid);
  border: 1px solid var(--stroke-3);
  border-radius: 6px;
  padding: 4px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  box-shadow: 0 8px 20px rgba(0, 0, 0, 0.45);
}

.inline-ac-item {
  width: 100%;
  text-align: left;
  padding: 5px 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--color-text);
  display: flex;
  flex-direction: column;
  gap: 2px;
  cursor: pointer;
}

.inline-ac-item.active,
.inline-ac-item:hover {
  background: var(--accent-subtle);
}

.inline-ac-item code {
  font-size: 12px;
  color: var(--accent-light);
}

.ac-desc {
  font-size: 11px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.subkind-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.subkind-pill {
  padding: 4px 9px;
  border-radius: 4px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
}

.subkind-pill.active {
  background: var(--accent-subtle);
  border-color: var(--tone-accent-mid);
  color: var(--accent-light);
  font-weight: 600;
}

.range-three-col {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.state-step-card {
  padding: 8px;
  border-radius: 6px;
  background: var(--surface-1);
  border: 1px solid var(--stroke-1);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.state-step-head {
  display: flex;
  align-items: center;
  gap: 6px;
}

.state-num-pill {
  font-size: 10px;
  font-weight: 600;
  padding: 2px 6px;
  border-radius: 3px;
  background: var(--accent-subtle);
  color: var(--accent-light);
  white-space: nowrap;
}

.state-label-input {
  flex: 1;
  height: 26px;
  padding: 0 7px;
  border-radius: 4px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12px;
}

.key-input-row {
  display: flex;
  gap: 6px;
}

.btn-capture {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 0 10px;
  height: 30px;
  border-radius: 4px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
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

.field-error {
  font-size: 11px;
  color: var(--level-error);
}

.diagnostics-stack {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.offline-ack-box {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 6px;
  background: rgba(252, 225, 0, 0.08);
  border: 1px solid rgba(252, 225, 0, 0.3);
  font-size: 11px;
  color: var(--color-text);
  cursor: pointer;
}

.sim-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.sim-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text);
}

.sim-controls {
  display: flex;
  gap: 5px;
}

.btn-sim {
  padding: 3px 9px;
  border-radius: 4px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
}

.btn-sim.primary {
  background: var(--accent-subtle);
  border-color: var(--tone-accent-mid);
  color: var(--accent-light);
}

.btn-sim:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.sim-convars-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.sim-cvar-chip {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 4px;
  background: var(--surface-3);
  color: var(--color-text-secondary);
}

.sim-cvar-chip strong {
  color: var(--level-success);
}

.sim-history {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.sim-rec-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 11px;
  padding: 4px 6px;
  border-radius: 4px;
  background: var(--surface-1);
}

.sim-rec-label {
  color: var(--accent-light);
  font-weight: 600;
}

.sim-rec-cmds {
  color: var(--color-text-secondary);
}

.sim-delta {
  color: var(--level-success);
}

.sim-placeholder {
  font-size: 11px;
  color: var(--color-text-muted);
}

.preview-box {
  border-radius: 6px;
  border: 1px solid var(--stroke-1);
  background: var(--bg-app-alt);
  overflow: hidden;
}

.preview-toggle-btn {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 10px;
  border: none;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
}

.preview-toggle-btn span {
  flex: 1;
  text-align: left;
}

.preview-code {
  margin: 0;
  padding: 8px 10px;
  border-top: 1px solid var(--divider);
  font-size: 11px;
  line-height: 1.5;
  color: var(--accent-light);
  overflow-x: auto;
  white-space: pre;
}

.drawer-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-color);
  background: var(--surface-1);
}

.btn-footer-cancel {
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

.btn-footer-cancel:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

.btn-footer-primary {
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

.btn-footer-primary:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-footer-primary:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.text-accent {
  color: var(--accent-light);
}
</style>
