<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import BindingLogicCard from './BindingLogicCard.vue'
import KeybindEditorPanel from './KeybindEditorPanel.vue'
import ScriptEditorDrawer from './ScriptEditorDrawer.vue'
import type {
  AliasEntry,
  BindingEntry,
  BindingLogic,
  ConfigProfile,
  ManagedKeybindEntry,
  ManagedKeybindMutation,
  ManagedKeybindsState,
  ManagedScript,
  ManagedScriptDeleteRequest,
  ManagedScriptMutation,
  ManagedScriptsState,
} from '../types'
import {
  BINDING_CATEGORIES,
  categorizeBinding,
  describeConfigSource,
  formatBindKeyLabel,
  formatBindingConsoleCommand,
  translateBindAction,
  type BindingCategory,
} from '../utils/configOverview'
import {
  canonicalBindKey,
  describeHandwrittenConflictPosition,
} from '../utils/keyCapture'

export type KeybindsSubView = 'binds' | 'scripts'

const props = withDefaults(
  defineProps<{
    activeSubView?: KeybindsSubView
    profile: ConfigProfile | null
    loading: boolean
    error: string
    managedState?: ManagedKeybindsState | null
    managedScriptsState?: ManagedScriptsState | null
    savingKeybind?: boolean
    savingScript?: boolean
    keybindSaveSeq?: number
    scriptSaveSeq?: number
  }>(),
  {
    activeSubView: 'binds',
    managedState: null,
    managedScriptsState: null,
    savingKeybind: false,
    savingScript: false,
    keybindSaveSeq: 0,
    scriptSaveSeq: 0,
  },
)

const emit = defineEmits<{
  (e: 'update:activeSubView', view: KeybindsSubView): void
  (e: 'save-keybind', req: ManagedKeybindMutation): void
  (e: 'unbind-keybind', key: string): void
  (e: 'remove-managed-keybind', key: string): void
  (e: 'clear-managed-keybinds'): void
  (e: 'save-script', req: ManagedScriptMutation): void
  (e: 'delete-script', req: ManagedScriptDeleteRequest): void
  (e: 'clear-managed-scripts'): void
  (e: 'open-cfg-file', filename: string): void
  (e: 'focus-launch-options'): void
}>()

// 视图切换由左侧 WinUI 导航栏驱动，子组件也可直接触发跳转（如「查看逻辑」）
const currentView = computed<KeybindsSubView>(() => props.activeSubView)

// 按键绑定筛选与折叠状态
const bindingCategory = ref<'all' | 'managed' | BindingCategory>('all')
const bindingSearch = ref('')
const showUnbound = ref(false)
const showAnalog = ref(false)
const showConflictsDrawer = ref(false)

// 自定义脚本筛选状态
type ScriptKindFilter =
  | 'all'
  | 'managed'
  | 'toggle'
  | 'incrementvar'
  | 'multvar'
  | 'hold_release'
  | 'state_machine'
  | 'alias'
const scriptKindFilter = ref<ScriptKindFilter>('all')
const scriptSearch = ref('')
const showScriptConflictsDrawer = ref(false)

// 右侧改键抽屉状态
const drawerVisible = ref(false)
const drawerMode = ref<'add' | 'edit'>('add')
const drawerInitialKey = ref('')
const drawerInitialAction = ref('')
const drawerPreviousKey = ref('')

// 右侧自定义脚本抽屉状态
const scriptDrawerVisible = ref(false)
const scriptDrawerMode = ref<'add' | 'edit'>('add')
const scriptDrawerInitial = ref<ManagedScript | null>(null)
const scriptDrawerBindKey = ref('')

// 复制反馈
const copiedId = ref('')
let copiedTimer: number | undefined

onUnmounted(() => {
  if (copiedTimer) window.clearTimeout(copiedTimer)
})

watch(
  () => props.keybindSaveSeq,
  () => {
    drawerVisible.value = false
  },
)

watch(
  () => props.scriptSaveSeq,
  () => {
    scriptDrawerVisible.value = false
  },
)

watch(
  () => props.managedScriptsState?.scripts.length ?? 0,
  (len) => {
    if (len === 0 && scriptKindFilter.value === 'managed') {
      scriptKindFilter.value = 'all'
    }
  },
)

watch(
  () => props.managedState?.entries.length ?? 0,
  (len) => {
    if (len === 0 && bindingCategory.value === 'managed') {
      bindingCategory.value = 'all'
    }
  },
)

async function copyCommand(id: string, cmd: string) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(cmd)
    }
    copiedId.value = id
    if (copiedTimer) window.clearTimeout(copiedTimer)
    copiedTimer = window.setTimeout(() => {
      if (copiedId.value === id) copiedId.value = ''
    }, 1800)
  } catch {
    // 剪贴板受限时静默忽略
  }
}

function openAddDrawer(prefillAction = '') {
  drawerMode.value = 'add'
  drawerInitialKey.value = ''
  drawerInitialAction.value = prefillAction
  drawerPreviousKey.value = ''
  drawerVisible.value = true
}

function openEditDrawer(rawKey: string, action: string) {
  drawerMode.value = 'edit'
  drawerInitialKey.value = rawKey
  drawerInitialAction.value = action
  drawerPreviousKey.value = rawKey
  drawerVisible.value = true
}

function handleDrawerSubmit(req: ManagedKeybindMutation) {
  emit('save-keybind', req)
}

function openAddScriptDrawer(prefillBindKey = '') {
  drawerVisible.value = false
  scriptDrawerMode.value = 'add'
  scriptDrawerInitial.value = null
  scriptDrawerBindKey.value = prefillBindKey
  scriptDrawerVisible.value = true
}

function openEditScriptDrawer(script: ManagedScript) {
  drawerVisible.value = false
  scriptDrawerMode.value = 'edit'
  scriptDrawerInitial.value = script
  scriptDrawerBindKey.value = ''
  scriptDrawerVisible.value = true
}

function openCopyAliasToScriptDrawer(alias: AliasEntry) {
  drawerVisible.value = false
  scriptDrawerMode.value = 'add'
  const cleanBase = alias.name.replace(/^[+-]+/, '').replace(/[^a-zA-Z0-9_]/g, '_') || 'macro'
  scriptDrawerInitial.value = {
    id: `cs2b_${cleanBase}`.slice(0, 32),
    title: alias.name,
    kind: 'macro',
    commands: alias.body
      .split(';')
      .map((s) => s.trim())
      .filter(Boolean),
    entry_action: `cs2b_${cleanBase}`.slice(0, 32),
    generated_aliases: [],
    line: 0,
  }
  scriptDrawerBindKey.value = ''
  scriptDrawerVisible.value = true
}

function handleScriptDrawerSubmit(req: ManagedScriptMutation) {
  emit('save-script', req)
}

// ---- 脚本索引 ----
const managedScripts = computed(() => props.managedScriptsState?.scripts ?? [])
const scriptConflictsList = computed(() => props.managedScriptsState?.conflicts ?? [])

const managedScriptByEntryAction = computed(() => {
  const map = new Map<string, ManagedScript>()
  for (const s of managedScripts.value) {
    map.set(s.entry_action.toLowerCase(), s)
  }
  return map
})

const managedGeneratedAliasSet = computed(() => {
  const set = new Set<string>()
  for (const s of managedScripts.value) {
    set.add(s.id.toLowerCase())
    set.add(s.entry_action.toLowerCase())
    for (const a of s.generated_aliases ?? []) {
      set.add(a.toLowerCase())
    }
  }
  return set
})

function findBoundKeysForAction(actionName: string): ReturnType<typeof formatBindKeyLabel>[] {
  const lower = actionName.trim().toLowerCase()
  if (!lower) return []
  return activeBindings.value
    .filter((row) => {
      const act = row.entry.action.trim().toLowerCase()
      return act === lower || act.split(';').some((seg) => seg.trim().split(/\s+/)[0] === lower)
    })
    .map((row) => row.keyDisplay)
}

function scriptKindDisplayLabel(kind: string): string {
  switch (kind) {
    case 'macro':
      return '快捷宏'
    case 'hold_release':
      return '按住 / 松开'
    case 'toggle':
      return '循环切换'
    case 'incrementvar':
      return '逐档增减'
    case 'multvar':
      return '按倍率缩放'
    case 'state_machine':
      return '多模式循环'
    default:
      return '自定义脚本'
  }
}

function summarizeManagedScript(script: ManagedScript): string {
  switch (script.kind) {
    case 'macro':
      return (script.commands ?? []).join('; ')
    case 'hold_release':
      return `按下: ${(script.press_commands ?? []).join('; ')}  |  松开: ${(script.release_commands ?? []).join('; ')}`
    case 'toggle':
      return `toggle ${script.convar || ''} ${(script.values ?? ['0', '1']).join(' ')}`
    case 'incrementvar':
      return `incrementvar ${script.convar || ''} ${script.min || ''} ${script.max || ''} ${script.step || ''}`
    case 'multvar':
      return `multvar ${script.convar || ''} ${script.min || ''} ${script.max || ''} ${script.step || ''}`
    case 'state_machine':
      return (script.states ?? []).map((s) => s.label).join(' → ') + ' → ↺'
    default:
      return script.entry_action
  }
}

// ---- 工具改键索引 ----
const managedEntries = computed(() => props.managedState?.entries ?? [])

const managedByCanonKey = computed(() => {
  const map = new Map<string, ManagedKeybindEntry>()
  for (const item of managedEntries.value) {
    map.set(canonicalBindKey(item.key), item)
  }
  return map
})

function findManagedEntry(rawOrNormKey: string): ManagedKeybindEntry | undefined {
  return managedByCanonKey.value.get(canonicalBindKey(rawOrNormKey))
}

const conflictsList = computed(() => props.managedState?.conflicts ?? [])

// ---- 按键绑定行 ----
interface ResolvedBindingRow {
  entry: BindingEntry
  keyDisplay: ReturnType<typeof formatBindKeyLabel>
  translation: ReturnType<typeof translateBindAction>
  category: BindingCategory
  badge: ReturnType<typeof describeConfigSource>
  command: string
  managedEntry?: ManagedKeybindEntry
}

const allBindingRows = computed<ResolvedBindingRow[]>(() => {
  const aliases = props.profile?.aliases ?? {}
  return Object.values(props.profile?.bindings ?? {})
    .map((entry) => ({
      entry,
      keyDisplay: formatBindKeyLabel(entry.raw_key || entry.key),
      translation: translateBindAction(entry.action, aliases),
      category: categorizeBinding(entry, aliases),
      badge: describeConfigSource(entry.source, entry.source_file),
      command: formatBindingConsoleCommand(entry.raw_key || entry.key, entry.action, entry.is_unbound),
      managedEntry: findManagedEntry(entry.key),
    }))
    .sort((a, b) => a.keyDisplay.label.localeCompare(b.keyDisplay.label, 'zh-CN'))
})

const activeBindings = computed(() => allBindingRows.value.filter((r) => !r.entry.is_unbound))
const unboundBindings = computed(() => allBindingRows.value.filter((r) => r.entry.is_unbound))
const analogBindingRows = computed(() =>
  Object.values(props.profile?.analog_bindings ?? {}).sort((a, b) => a.raw_key.localeCompare(b.raw_key)),
)

const managedDisplayRows = computed<ResolvedBindingRow[]>(() => {
  const aliases = props.profile?.aliases ?? {}
  const profileRowByCanon = new Map<string, ResolvedBindingRow>()
  for (const row of allBindingRows.value) {
    profileRowByCanon.set(canonicalBindKey(row.entry.key), row)
  }

  return managedEntries.value.map((m) => {
    const existing = profileRowByCanon.get(canonicalBindKey(m.key))
    if (existing) {
      return existing
    }
    const syntheticEntry: BindingEntry = {
      key: m.key,
      raw_key: m.raw_key,
      action: m.action,
      is_unbound: m.is_unbound,
      source: 'autoexec',
      source_file: 'autoexec.cfg',
      overridden_by_cfg: false,
    }
    return {
      entry: syntheticEntry,
      keyDisplay: formatBindKeyLabel(m.raw_key || m.key),
      translation: translateBindAction(m.action, aliases),
      category: categorizeBinding(syntheticEntry, aliases),
      badge: describeConfigSource('autoexec', 'autoexec.cfg'),
      command: formatBindingConsoleCommand(m.raw_key || m.key, m.action, m.is_unbound),
      managedEntry: m,
    }
  })
})

const filteredVisibleBindings = computed(() => {
  const q = bindingSearch.value.trim().toLowerCase()
  const baseRows =
    bindingCategory.value === 'managed'
      ? managedDisplayRows.value
      : activeBindings.value

  return baseRows.filter((row) => {
    if (
      bindingCategory.value !== 'all' &&
      bindingCategory.value !== 'managed' &&
      row.category !== bindingCategory.value
    ) {
      return false
    }
    if (!q) return true
    return (
      row.entry.raw_key.toLowerCase().includes(q) ||
      row.keyDisplay.label.toLowerCase().includes(q) ||
      row.entry.action.toLowerCase().includes(q) ||
      row.translation.label.toLowerCase().includes(q)
    )
  })
})

function logicKindShortLabel(kind: string): string {
  switch (kind) {
    case 'toggle':
      return '切换'
    case 'incrementvar':
      return '逐档增减'
    case 'multvar':
      return '按倍率缩放'
    case 'hold_release':
      return '按住/松开'
    case 'state_machine':
      return '多模式'
    default:
      return '脚本'
  }
}

function jumpToScriptView(searchTerm: string, kind: ScriptKindFilter = 'all') {
  scriptKindFilter.value = kind
  scriptSearch.value = searchTerm
  emit('update:activeSubView', 'scripts')
}

// ---- 脚本与逻辑 ----
interface LogicScriptCardItem {
  row: ResolvedBindingRow
  logic: BindingLogic
}

const logicScriptItems = computed<LogicScriptCardItem[]>(() =>
  activeBindings.value
    .filter((row): row is ResolvedBindingRow & { entry: BindingEntry & { logic: BindingLogic } } =>
      Boolean(row.entry.logic),
    )
    .map((row) => ({ row, logic: row.entry.logic })),
)

const aliasesCoveredByLogic = computed(() => {
  const covered = new Set<string>(managedGeneratedAliasSet.value)
  for (const item of logicScriptItems.value) {
    const l = item.logic
    if (l.hold_alias) covered.add(l.hold_alias.toLowerCase())
    if (l.release_alias) covered.add(l.release_alias.toLowerCase())
    if (l.dispatcher_name && !l.dispatcher_name.startsWith('bind ')) {
      covered.add(l.dispatcher_name.toLowerCase())
    }
    for (const inv of l.involved_aliases ?? []) {
      covered.add(inv.toLowerCase())
    }
    for (const step of l.steps ?? []) {
      if (step.alias_name) covered.add(step.alias_name.toLowerCase())
    }
  }
  return covered
})

interface PlainAliasItem {
  alias: AliasEntry
  boundKeys: ReturnType<typeof formatBindKeyLabel>[]
  hint: string
}

const plainAliasItems = computed<PlainAliasItem[]>(() => {
  const aliases = props.profile?.aliases ?? {}
  const bindings = activeBindings.value
  return Object.values(aliases)
    .filter((a) => !aliasesCoveredByLogic.value.has(a.name.toLowerCase()))
    .map((alias) => {
      const lowerName = alias.name.toLowerCase()
      const boundKeys = bindings
        .filter((row) => {
          const act = row.entry.action.trim().toLowerCase()
          return act === lowerName || act.split(';').some((seg) => seg.trim().split(/\s+/)[0] === lowerName)
        })
        .map((row) => row.keyDisplay)
      const hint = translateBindAction(alias.body, aliases).label
      return { alias, boundKeys, hint }
    })
    .sort((a, b) => a.alias.name.localeCompare(b.alias.name))
})

const totalScriptsCount = computed(
  () => managedScripts.value.length + logicScriptItems.value.length + plainAliasItems.value.length,
)

const filteredManagedScripts = computed(() => {
  const q = scriptSearch.value.trim().toLowerCase()
  return managedScripts.value.filter((sc) => {
    if (scriptKindFilter.value === 'alias' && sc.kind !== 'macro') return false
    if (
      scriptKindFilter.value !== 'all' &&
      scriptKindFilter.value !== 'managed' &&
      scriptKindFilter.value !== 'alias' &&
      sc.kind !== scriptKindFilter.value
    ) {
      return false
    }
    if (!q) return true
    return (
      sc.id.toLowerCase().includes(q) ||
      sc.title.toLowerCase().includes(q) ||
      sc.entry_action.toLowerCase().includes(q) ||
      summarizeManagedScript(sc).toLowerCase().includes(q)
    )
  })
})

const filteredLogicScripts = computed(() => {
  if (scriptKindFilter.value === 'alias' || scriptKindFilter.value === 'managed') return []
  const q = scriptSearch.value.trim().toLowerCase()
  return logicScriptItems.value.filter(({ row, logic }) => {
    if (scriptKindFilter.value !== 'all' && logic.kind !== scriptKindFilter.value) return false
    if (!q) return true
    return (
      row.entry.raw_key.toLowerCase().includes(q) ||
      row.keyDisplay.label.toLowerCase().includes(q) ||
      row.entry.action.toLowerCase().includes(q) ||
      logic.summary.toLowerCase().includes(q) ||
      (logic.convar?.toLowerCase().includes(q) ?? false) ||
      logic.steps.some(
        (s) =>
          (s.alias_name?.toLowerCase().includes(q) ?? false) ||
          s.commands.some((c) => c.toLowerCase().includes(q)),
      )
    )
  })
})

const filteredPlainAliases = computed(() => {
  if (scriptKindFilter.value !== 'all' && scriptKindFilter.value !== 'alias') return []
  const q = scriptSearch.value.trim().toLowerCase()
  return plainAliasItems.value.filter(({ alias, boundKeys, hint }) => {
    if (!q) return true
    return (
      alias.name.toLowerCase().includes(q) ||
      alias.body.toLowerCase().includes(q) ||
      hint.toLowerCase().includes(q) ||
      boundKeys.some((k) => k.label.toLowerCase().includes(q) || k.rawKey.toLowerCase().includes(q))
    )
  })
})

const SCRIPT_FILTERS: { id: ScriptKindFilter; label: string }[] = [
  { id: 'all', label: '全部' },
  { id: 'toggle', label: '循环切换' },
  { id: 'incrementvar', label: '逐档增减' },
  { id: 'multvar', label: '按倍率缩放' },
  { id: 'hold_release', label: '按住 / 松开' },
  { id: 'state_machine', label: '多模式循环' },
  { id: 'alias', label: '手写别名' },
]

function primaryRowBadge(row: ResolvedBindingRow): { label: string; tone: string; tooltip: string } {
  if (row.managedEntry) {
    return {
      label: '工具改键',
      tone: 'managed',
      tooltip: `由工具写入 autoexec.cfg 第 ${row.managedEntry.line} 行`,
    }
  }
  return {
    label: row.badge.shortLabel,
    tone: row.badge.tone,
    tooltip: row.badge.tooltip,
  }
}
</script>

<template>
  <div class="keybinds-tab-pane" data-testid="keybinds-scripts-tab">
    <div v-if="loading && !profile" class="state-card">
      <span>正在读取按键与脚本…</span>
    </div>

    <div v-else-if="error" class="state-card error">
      <SvgIcon name="alert-triangle" :size="16" />
      <span>读取按键配置失败：{{ error }}</span>
    </div>

    <template v-else-if="profile">
      <!-- ================================================================
           View 1: 按键绑定（单层清爽 WinUI 3 页面头 + 过滤栏 + 设置行列表）
         ================================================================ -->
      <div v-if="currentView === 'binds'" class="subview-body" data-testid="section-bindings">
        <div class="pane-header">
          <div class="pane-title-group">
            <div class="pane-title-line">
              <h4 class="pane-title">按键绑定</h4>
              <span class="pane-count mono-font">{{ activeBindings.length }}</span>
            </div>
            <span class="pane-sub">改键只写 autoexec.cfg，不改游戏原配置</span>
          </div>

          <div class="pane-actions">
            <button
              v-if="conflictsList.length > 0"
              type="button"
              class="btn btn-secondary btn-sm btn-warn"
              data-testid="toggle-managed-conflicts"
              @click="showConflictsDrawer = !showConflictsDrawer"
            >
              <SvgIcon name="alert-triangle" :size="12" />
              <span>手写冲突 ({{ conflictsList.length }})</span>
              <SvgIcon :name="showConflictsDrawer ? 'chevron-up' : 'chevron-down'" :size="11" />
            </button>
            <button
              v-if="managedState?.has_managed_block"
              type="button"
              class="btn btn-secondary btn-sm btn-danger-subtle"
              :disabled="savingKeybind"
              data-testid="btn-clear-managed-keybinds"
              @click="emit('clear-managed-keybinds')"
            >
              <SvgIcon name="trash" :size="12" />
              <span>撤销全部改键 ({{ managedEntries.length }})</span>
            </button>
            <button
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="savingKeybind || Boolean(managedState?.malformed_block)"
              data-testid="btn-add-keybind"
              @click="openAddDrawer()"
            >
              <SvgIcon name="plus" :size="13" />
              <span>新增绑定</span>
            </button>
          </div>
        </div>

        <!-- Expandable Handwritten Conflicts Box (shown only when clicked) -->
        <div
          v-if="showConflictsDrawer && conflictsList.length > 0"
          class="conflicts-collapse-box"
          data-testid="managed-conflicts-banner"
        >
          <div class="conflicts-box-head">
            <span>有 {{ conflictsList.length }} 处手写绑定和这里的改键重叠（不会改动你手写的行）</span>
            <button
              type="button"
              class="btn-inline-link"
              @click="emit('open-cfg-file', 'autoexec.cfg')"
            >
              打开 autoexec.cfg 清理
            </button>
          </div>
          <div class="conflicts-box-rows">
            <div
              v-for="(c, idx) in conflictsList"
              :key="`${c.source_file}-${c.line}-${idx}`"
              class="conflict-item"
            >
              <code class="loc-chip mono-font">{{ c.source_file }}:{{ c.line }}</code>
              <code class="cmd-chip mono-font">{{ c.raw }}</code>
              <span class="pos-text">{{ describeHandwrittenConflictPosition(c.position, c.overrides) }}</span>
            </div>
          </div>
        </div>

        <!-- Single Compact Filter & Search Toolbar -->
        <div class="filter-toolbar">
          <div class="chip-row">
            <button
              v-for="cat in BINDING_CATEGORIES"
              :key="cat.id"
              type="button"
              class="filter-chip"
              :class="{ active: bindingCategory === cat.id }"
              @click="bindingCategory = cat.id"
            >
              {{ cat.label }}
            </button>
            <button
              v-if="managedEntries.length > 0"
              type="button"
              class="filter-chip managed-chip"
              :class="{ active: bindingCategory === 'managed' }"
              data-testid="filter-managed-bindings"
              @click="bindingCategory = bindingCategory === 'managed' ? 'all' : 'managed'"
            >
              工具改键 ({{ managedEntries.length }})
            </button>
          </div>
          <div class="search-wrap">
            <SvgIcon name="search" :size="13" class="search-icon" />
            <input
              v-model="bindingSearch"
              type="text"
              class="input-control search-input"
              placeholder="搜索按键或功能…"
              data-testid="binding-search"
            />
          </div>
        </div>

        <div v-if="filteredVisibleBindings.length === 0" class="empty-card">
          <span>未找到匹配的按键绑定</span>
        </div>

        <div v-else class="clean-bind-list">
          <div
            v-for="row in filteredVisibleBindings"
            :key="row.entry.key"
            class="clean-bind-row"
            :class="{
              overridden: row.entry.overridden_by_cfg,
              'is-managed': Boolean(row.managedEntry),
            }"
          >
            <div class="col-key">
              <span
                class="key-cap"
                :class="{ scancode: row.keyDisplay.isScancode }"
                :title="`原始键名: ${row.keyDisplay.rawKey}`"
              >
                {{ row.keyDisplay.label }}
              </span>
              <span v-if="row.keyDisplay.changed || row.keyDisplay.isScancode" class="key-raw mono-font">
                {{ row.keyDisplay.rawKey }}
              </span>
            </div>

            <div class="col-action">
              <div class="action-top-line">
                <span class="action-zh">
                  {{ row.entry.is_unbound ? '已解绑' : row.translation.label }}
                </span>
                <button
                  v-if="row.entry.logic"
                  type="button"
                  class="logic-jump-link"
                  :data-testid="`jump-logic-${row.entry.key}`"
                  @click="jumpToScriptView(row.entry.raw_key, row.entry.logic.kind as ScriptKindFilter)"
                >
                  <SvgIcon name="zap" :size="11" />
                  <span>{{ logicKindShortLabel(row.entry.logic.kind) }} · 查看逻辑</span>
                  <SvgIcon name="chevron-right" :size="11" />
                </button>
                <button
                  v-else-if="!row.entry.is_unbound && row.translation.tier === 'alias' && row.translation.aliasName"
                  type="button"
                  class="logic-jump-link"
                  @click="jumpToScriptView(row.translation.aliasName, 'alias')"
                >
                  <span>alias · 查看定义</span>
                  <SvgIcon name="chevron-right" :size="11" />
                </button>
              </div>
              <div class="action-raw-line">
                <code class="raw-cmd mono-font">
                  {{ row.entry.is_unbound ? `unbind "${row.entry.raw_key}"` : row.entry.action }}
                </code>
                <span v-if="row.entry.overridden_by_cfg && row.entry.vcfg_action" class="vcfg-override-hint mono-font">
                  · 原账号: {{ row.entry.vcfg_action }}
                </span>
              </div>
            </div>

            <div class="col-meta">
              <span
                class="source-label"
                :class="`tone-${primaryRowBadge(row).tone}`"
                :title="primaryRowBadge(row).tooltip"
              >
                {{ primaryRowBadge(row).label }}
              </span>
              <div class="row-actions">
                <button
                  type="button"
                  class="btn btn-secondary btn-sm btn-row-compact"
                  :data-testid="`edit-bind-${row.entry.key}`"
                  :disabled="savingKeybind || Boolean(managedState?.malformed_block)"
                  @click="openEditDrawer(row.entry.raw_key || row.entry.key, row.entry.is_unbound ? '' : row.entry.action)"
                >
                  {{ row.entry.is_unbound ? '重绑' : '改键' }}
                </button>
                <button
                  v-if="row.managedEntry"
                  type="button"
                  class="btn btn-secondary btn-sm btn-row-compact btn-danger-subtle"
                  :data-testid="`remove-managed-${row.entry.key}`"
                  :disabled="savingKeybind"
                  title="从 autoexec.cfg 移出，恢复原来的按键设置"
                  @click="emit('remove-managed-keybind', row.managedEntry.raw_key)"
                >
                  还原
                </button>
                <button
                  v-else
                  type="button"
                  class="btn-icon-quiet"
                  :title="`在 autoexec.cfg 中解绑 ${row.entry.raw_key}`"
                  :data-testid="`unbind-bind-${row.entry.key}`"
                  :disabled="savingKeybind || Boolean(managedState?.malformed_block)"
                  @click="emit('unbind-keybind', row.entry.raw_key || row.entry.key)"
                >
                  <SvgIcon name="x" :size="12" />
                </button>
                <button
                  type="button"
                  class="btn-icon-quiet"
                  :title="`复制指令：${row.command}`"
                  @click="copyCommand(`bind:${row.entry.key}`, row.command)"
                >
                  <SvgIcon :name="copiedId === `bind:${row.entry.key}` ? 'check' : 'copy'" :size="12" />
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Collapsed secondary lists -->
        <div
          v-if="bindingCategory !== 'managed' && (unboundBindings.length > 0 || analogBindingRows.length > 0)"
          class="folded-toggles-row"
        >
          <button
            v-if="unboundBindings.length > 0"
            type="button"
            class="btn btn-secondary btn-sm"
            data-testid="toggle-unbound"
            @click="showUnbound = !showUnbound"
          >
            <SvgIcon :name="showUnbound ? 'chevron-up' : 'chevron-down'" :size="12" />
            <span>{{ showUnbound ? '收起' : '展开' }}已解绑的按键 ({{ unboundBindings.length }})</span>
          </button>
          <button
            v-if="analogBindingRows.length > 0"
            type="button"
            class="btn btn-secondary btn-sm"
            data-testid="toggle-analog"
            @click="showAnalog = !showAnalog"
          >
            <SvgIcon :name="showAnalog ? 'chevron-up' : 'chevron-down'" :size="12" />
            <span>{{ showAnalog ? '收起' : '展开' }}手柄摇杆绑定 ({{ analogBindingRows.length }})</span>
          </button>
        </div>

        <div
          v-if="bindingCategory !== 'managed' && showUnbound && unboundBindings.length > 0"
          class="folded-sublist"
          data-testid="unbound-list"
        >
          <div v-for="row in unboundBindings" :key="row.entry.key" class="folded-item mono-font">
            <span class="key-cap small">{{ row.keyDisplay.label }}</span>
            <span class="folded-raw">{{ row.entry.raw_key }}</span>
            <span class="folded-action">已解绑</span>
            <button
              type="button"
              class="btn-icon-quiet"
              :title="`重新绑定 ${row.entry.raw_key}`"
              :disabled="savingKeybind || Boolean(managedState?.malformed_block)"
              @click="openEditDrawer(row.entry.raw_key || row.entry.key, '')"
            >
              <SvgIcon name="edit" :size="12" />
            </button>
            <button
              v-if="row.managedEntry"
              type="button"
              class="btn btn-secondary btn-sm btn-row-compact btn-danger-subtle"
              :disabled="savingKeybind"
              @click="emit('remove-managed-keybind', row.managedEntry.raw_key)"
            >
              还原
            </button>
            <button
              type="button"
              class="btn-icon-quiet"
              :title="`复制指令：${row.command}`"
              @click="copyCommand(`unbind:${row.entry.key}`, row.command)"
            >
              <SvgIcon :name="copiedId === `unbind:${row.entry.key}` ? 'check' : 'copy'" :size="12" />
            </button>
          </div>
        </div>

        <div
          v-if="bindingCategory !== 'managed' && showAnalog && analogBindingRows.length > 0"
          class="folded-sublist"
          data-testid="analog-list"
        >
          <div v-for="item in analogBindingRows" :key="item.key" class="folded-item mono-font">
            <span class="key-cap small">{{ item.raw_key }}</span>
            <span class="folded-action">{{ item.action }}</span>
          </div>
        </div>
      </div>

      <!-- ================================================================
           View 2: 自定义脚本（自定义脚本 + 按键逻辑 + 手写别名）
         ================================================================ -->
      <div v-else-if="currentView === 'scripts'" class="subview-body" data-testid="section-scripts">
        <div class="pane-header" data-testid="managed-scripts-bar">
          <div class="pane-title-group">
            <div class="pane-title-line">
              <h4 class="pane-title">自定义脚本</h4>
              <span class="pane-count mono-font">{{ totalScriptsCount }}</span>
            </div>
            <span class="pane-sub">自定义脚本写在 autoexec.cfg 里，会在按键绑定之前生效</span>
          </div>

          <div class="pane-actions">
            <button
              v-if="scriptConflictsList.length > 0"
              type="button"
              class="btn btn-secondary btn-sm btn-warn"
              data-testid="toggle-script-conflicts"
              @click="showScriptConflictsDrawer = !showScriptConflictsDrawer"
            >
              <SvgIcon name="alert-triangle" :size="12" />
              <span>手写别名冲突 ({{ scriptConflictsList.length }})</span>
              <SvgIcon :name="showScriptConflictsDrawer ? 'chevron-up' : 'chevron-down'" :size="11" />
            </button>
            <button
              v-if="managedScriptsState?.has_managed_block"
              type="button"
              class="btn btn-secondary btn-sm btn-danger-subtle"
              :disabled="savingScript"
              data-testid="btn-clear-managed-scripts"
              @click="emit('clear-managed-scripts')"
            >
              <SvgIcon name="trash" :size="12" />
              <span>清空自定义脚本 ({{ managedScripts.length }})</span>
            </button>
            <button
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="savingScript || Boolean(managedScriptsState?.malformed_block)"
              data-testid="btn-add-script"
              @click="openAddScriptDrawer()"
            >
              <SvgIcon name="plus" :size="13" />
              <span>新建脚本</span>
            </button>
          </div>
        </div>

        <div
          v-if="showScriptConflictsDrawer && scriptConflictsList.length > 0"
          class="conflicts-collapse-box"
          data-testid="script-conflicts-banner"
        >
          <div class="conflicts-box-head">
            <span>有 {{ scriptConflictsList.length }} 处手写别名和这里的脚本重名（不会改动你手写的行）</span>
            <button type="button" class="btn-inline-link" @click="emit('open-cfg-file', 'autoexec.cfg')">
              打开 autoexec.cfg 检查
            </button>
          </div>
          <div class="conflicts-box-rows">
            <div
              v-for="(c, idx) in scriptConflictsList"
              :key="`${c.source_file}-${c.line}-${idx}`"
              class="conflict-item"
            >
              <code class="loc-chip mono-font">{{ c.source_file }}:{{ c.line }}</code>
              <code class="cmd-chip mono-font">{{ c.raw }}</code>
              <span class="pos-text">{{ describeHandwrittenConflictPosition(c.position, c.overrides) }}</span>
            </div>
          </div>
        </div>

        <div class="filter-toolbar">
          <div class="chip-row">
            <button
              v-for="f in SCRIPT_FILTERS"
              :key="f.id"
              type="button"
              class="filter-chip"
              :class="{ active: scriptKindFilter === f.id }"
              :data-testid="`script-filter-${f.id}`"
              @click="scriptKindFilter = f.id"
            >
              {{ f.label }}
            </button>
            <button
              v-if="managedScripts.length > 0"
              type="button"
              class="filter-chip managed-chip"
              :class="{ active: scriptKindFilter === 'managed' }"
              data-testid="script-filter-managed"
              @click="scriptKindFilter = scriptKindFilter === 'managed' ? 'all' : 'managed'"
            >
              自定义 ({{ managedScripts.length }})
            </button>
          </div>
          <div class="search-wrap">
            <SvgIcon name="search" :size="13" class="search-icon" />
            <input
              v-model="scriptSearch"
              type="text"
              class="input-control search-input"
              placeholder="搜索脚本、指令、别名或按键…"
              data-testid="script-search"
            />
          </div>
        </div>

        <div
          v-if="filteredManagedScripts.length === 0 && filteredLogicScripts.length === 0 && filteredPlainAliases.length === 0"
          class="empty-card"
          data-testid="scripts-empty-state"
        >
          <SvgIcon name="zap" :size="18" class="empty-icon" />
          <p v-if="scriptSearch.trim() || scriptKindFilter !== 'all'">
            没有匹配的脚本或别名。
          </p>
          <p v-else>
            还没有自定义脚本或 <code>alias</code>，点右上角「新建脚本」就能快速做一个。
          </p>
        </div>

        <!-- Group 0: Managed Custom Scripts -->
        <section v-if="filteredManagedScripts.length > 0" class="scripts-group" data-testid="managed-scripts-group">
          <div class="group-label">自定义脚本（{{ filteredManagedScripts.length }}）</div>
          <div class="script-cards-stack">
            <article
              v-for="sc in filteredManagedScripts"
              :key="sc.id"
              class="script-host-card managed-script-card"
              :data-testid="`managed-script-card-${sc.id}`"
            >
              <div class="script-card-top">
                <div class="script-key-group">
                  <strong class="managed-script-title">{{ sc.title }}</strong>
                  <code class="script-raw-action mono-font">{{ sc.entry_action }}</code>
                  <span class="meta-chip" :title="`autoexec.cfg 第 ${sc.line} 行`">
                    {{ scriptKindDisplayLabel(sc.kind) }}
                  </span>
                </div>
                <div class="script-card-actions">
                  <span
                    v-for="k in findBoundKeysForAction(sc.entry_action)"
                    :key="k.rawKey"
                    class="key-cap small"
                  >
                    {{ k.label }}
                  </span>
                  <span v-if="findBoundKeysForAction(sc.entry_action).length === 0" class="unbound-text">
                    未绑键
                  </span>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm btn-row-compact"
                    :disabled="savingScript || Boolean(managedScriptsState?.malformed_block)"
                    :data-testid="`edit-managed-script-${sc.id}`"
                    @click="openEditScriptDrawer(sc)"
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm btn-row-compact"
                    :disabled="savingKeybind || Boolean(managedState?.malformed_block)"
                    :data-testid="`bind-managed-script-${sc.id}`"
                    @click="openAddDrawer(sc.entry_action)"
                  >
                    绑键
                  </button>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm btn-row-compact btn-danger-subtle"
                    :disabled="savingScript"
                    :data-testid="`delete-managed-script-${sc.id}`"
                    @click="emit('delete-script', { id: sc.id, remove_bound_keybinds: findBoundKeysForAction(sc.entry_action).length > 0 })"
                  >
                    删除
                  </button>
                </div>
              </div>
              <code class="alias-body-code mono-font">{{ summarizeManagedScript(sc) }}</code>
            </article>
          </div>
        </section>

        <!-- Group A: Structured Interactive Logic Scripts -->
        <section v-if="filteredLogicScripts.length > 0" class="scripts-group" data-testid="logic-scripts-group">
          <div class="group-label">按键逻辑（{{ filteredLogicScripts.length }}）</div>
          <div class="script-cards-stack">
            <article
              v-for="item in filteredLogicScripts"
              :key="item.row.entry.key"
              class="script-host-card"
            >
              <div class="script-card-top">
                <div class="script-key-group">
                  <span class="key-cap small" :class="{ scancode: item.row.keyDisplay.isScancode }">
                    {{ item.row.keyDisplay.label }}
                  </span>
                  <code class="script-raw-action mono-font">{{ item.row.entry.action }}</code>
                </div>
                <div class="script-card-actions">
                  <span
                    class="source-label"
                    :class="`tone-${primaryRowBadge(item.row).tone}`"
                  >
                    {{ primaryRowBadge(item.row).label }}
                  </span>
                  <button
                    v-if="managedScriptByEntryAction.get(item.row.entry.action.trim().toLowerCase())"
                    type="button"
                    class="btn btn-secondary btn-sm btn-row-compact"
                    :disabled="savingScript || Boolean(managedScriptsState?.malformed_block)"
                    @click="openEditScriptDrawer(managedScriptByEntryAction.get(item.row.entry.action.trim().toLowerCase())!)"
                  >
                    编辑脚本
                  </button>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm btn-row-compact"
                    :disabled="savingKeybind || Boolean(managedState?.malformed_block)"
                    @click="openEditDrawer(item.row.entry.raw_key || item.row.entry.key, item.row.entry.action)"
                  >
                    改键
                  </button>
                  <button
                    type="button"
                    class="btn-icon-quiet"
                    :title="`复制指令：${item.row.command}`"
                    @click="copyCommand(`script:${item.row.entry.key}`, item.row.command)"
                  >
                    <SvgIcon :name="copiedId === `script:${item.row.entry.key}` ? 'check' : 'copy'" :size="12" />
                  </button>
                </div>
              </div>
              <BindingLogicCard :logic="item.logic" />
            </article>
          </div>
        </section>

        <!-- Group B: Standalone / Plain Handwritten Aliases -->
        <section v-if="filteredPlainAliases.length > 0" class="scripts-group" data-testid="plain-aliases-group">
          <div class="group-label">手写别名（{{ filteredPlainAliases.length }}）</div>
          <div class="alias-cards-grid">
            <article
              v-for="item in filteredPlainAliases"
              :key="item.alias.name"
              class="alias-card"
            >
              <div class="alias-card-head">
                <code class="alias-name mono-font">{{ item.alias.name }}</code>
                <div class="alias-bound-keys">
                  <span
                    v-for="k in item.boundKeys"
                    :key="k.rawKey"
                    class="key-cap small"
                  >
                    {{ k.label }}
                  </span>
                  <span v-if="item.boundKeys.length === 0" class="unbound-text">未绑键</span>
                </div>
              </div>
              <p v-if="item.hint" class="alias-hint">{{ item.hint }}</p>
              <code class="alias-body-code mono-font">{{ item.alias.body || '(空定义)' }}</code>
              <div class="alias-card-foot">
                <span class="alias-loc mono-font">
                  {{ item.alias.source_file || 'autoexec.cfg' }}<template v-if="item.alias.line">:{{ item.alias.line }}</template>
                </span>
                <div class="alias-foot-actions">
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm btn-row-compact"
                    :disabled="savingScript || Boolean(managedScriptsState?.malformed_block)"
                    :data-testid="`copy-alias-to-script-${item.alias.name}`"
                    title="复制到脚本编辑器里修改"
                    @click="openCopyAliasToScriptDrawer(item.alias)"
                  >
                    转为自定义脚本
                  </button>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm btn-row-compact"
                    :disabled="savingKeybind || Boolean(managedState?.malformed_block)"
                    @click="openAddDrawer(item.alias.name)"
                  >
                    绑键
                  </button>
                </div>
              </div>
            </article>
          </div>
        </section>
      </div>

      <!-- Right Slide-Over Keybind Drawer -->
      <KeybindEditorPanel
        :visible="drawerVisible"
        :mode="drawerMode"
        :initial-key="drawerInitialKey"
        :initial-action="drawerInitialAction"
        :previous-key="drawerPreviousKey"
        :profile="profile"
        :managed-state="managedState"
        :managed-scripts="managedScripts"
        :saving="savingKeybind"
        @close="drawerVisible = false"
        @submit="handleDrawerSubmit"
        @open-script-editor="(key) => openAddScriptDrawer(key)"
        @focus-launch-options="emit('focus-launch-options')"
        @open-cfg-file="(file) => emit('open-cfg-file', file)"
      />

      <!-- Right Slide-Over Custom Script Drawer -->
      <ScriptEditorDrawer
        :visible="scriptDrawerVisible"
        :mode="scriptDrawerMode"
        :initial-script="scriptDrawerInitial"
        :initial-bind-key="scriptDrawerBindKey"
        :profile="profile"
        :managed-scripts-state="managedScriptsState"
        :saving="savingScript"
        @close="scriptDrawerVisible = false"
        @submit="handleScriptDrawerSubmit"
        @focus-launch-options="emit('focus-launch-options')"
        @open-cfg-file="(file) => emit('open-cfg-file', file)"
      />
    </template>
  </div>
</template>

<style scoped>
.keybinds-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.state-card {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 40px 20px;
  border-radius: var(--radius-card);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  color: var(--color-text-secondary);
  font-size: 13px;
}

.state-card.error {
  color: var(--level-error);
  background: var(--status-error-fill);
  border-color: var(--status-error-stroke);
}

.subview-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

/* ---- Single Clean WinUI 3 Page Header ---- */
.pane-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.pane-title-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.pane-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
}

.pane-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--color-text);
}

.pane-count {
  font-size: 11.5px;
  color: var(--color-text-muted);
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
}

.pane-sub {
  font-size: 12px;
  color: var(--color-text-muted);
}

.pane-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.btn-warn {
  color: var(--level-warning);
  border-color: var(--status-warning-stroke);
  background: var(--status-warning-fill);
}

.btn-warn:hover:not(:disabled) {
  background: var(--status-warning-fill);
  border-color: var(--level-warning);
}

.btn-danger-subtle {
  color: var(--level-error);
}

.btn-danger-subtle:hover:not(:disabled) {
  background: var(--tone-error-weak);
  border-color: var(--tone-error-strong);
  color: var(--level-error);
}

/* ---- Conflicts Drawer ---- */
.conflicts-collapse-box {
  border-radius: var(--radius-control);
  border: 1px solid var(--status-warning-stroke);
  background: var(--status-warning-fill);
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.conflicts-box-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  font-weight: 500;
  color: var(--level-warning);
}

.btn-inline-link {
  border: none;
  background: transparent;
  color: var(--accent-light);
  font-size: 12px;
  padding: 0;
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.conflicts-box-rows {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.conflict-item {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 11.5px;
}

.loc-chip,
.cmd-chip {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--stroke-2);
  color: var(--color-text);
}

.pos-text {
  color: var(--color-text-secondary);
}

/* ---- Single-Row Filter & Search Bar ---- */
.filter-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.chip-row {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.filter-chip {
  height: 26px;
  padding: 0 10px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.filter-chip:hover {
  background: var(--bg-control);
  color: var(--color-text);
}

.filter-chip.active {
  background: var(--bg-control-hover);
  border-color: var(--border-active);
  color: var(--color-text);
  font-weight: 500;
}

.filter-chip.managed-chip.active {
  background: var(--accent-subtle);
  border-color: var(--border-active);
  color: var(--accent-light);
}

.search-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  width: 220px;
  max-width: 100%;
}

.search-icon {
  position: absolute;
  left: 9px;
  color: var(--color-text-muted);
  pointer-events: none;
}

.search-input {
  width: 100%;
  height: var(--control-height-sm);
  padding-left: 28px;
  font-size: 12px;
}

/* ---- Clean WinUI 3 Keybind Rows ---- */
.clean-bind-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.clean-bind-row {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 46px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  transition: var(--transition-fast);
}

.clean-bind-row:hover {
  background: var(--bg-card-hover);
  border-color: var(--border-control-hover);
}

.clean-bind-row.overridden {
  border-left: 2px solid var(--level-success);
}

.clean-bind-row.is-managed {
  border-left: 2px solid var(--accent-light);
}

.col-key {
  width: 112px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
}

.key-cap {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 32px;
  max-width: 100%;
  height: 24px;
  padding: 0 8px;
  border-radius: var(--radius-control);
  background: var(--bg-control);
  border: 1px solid var(--border-control-hover);
  color: var(--color-text);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.key-cap.small {
  height: 22px;
  padding: 0 7px;
  font-size: 11px;
}

.key-raw {
  font-size: 10.5px;
  color: var(--color-text-muted);
}

.col-action {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.action-top-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.action-zh {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text);
}

.logic-jump-link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 0 6px;
  height: 20px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: transparent;
  color: var(--accent-light);
  font-size: 11px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.logic-jump-link:hover {
  background: var(--accent-subtle);
  border-color: var(--tone-accent-mid);
}

.action-raw-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex-wrap: wrap;
}

.raw-cmd {
  font-size: 11.5px;
  color: var(--color-text-muted);
  word-break: break-all;
}

.vcfg-override-hint {
  font-size: 11px;
  color: var(--color-text-muted);
}

.col-meta {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}

/* Calm monochrome source label */
.source-label {
  font-size: 11px;
  color: var(--color-text-muted);
  white-space: nowrap;
}

.source-label.tone-managed {
  color: var(--accent-light);
  font-weight: 500;
}

.source-label.tone-autoexec {
  color: var(--level-success);
}

.source-label.tone-launch {
  color: var(--accent-light);
}

.row-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.btn-row-compact {
  height: 26px;
  padding: 0 9px;
  font-size: 11.5px;
}

.btn-icon-quiet {
  width: 26px;
  height: 26px;
  border-radius: var(--radius-control);
  border: 1px solid transparent;
  background: transparent;
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-icon-quiet:hover:not(:disabled) {
  background: var(--surface-4);
  color: var(--color-text);
}

.btn-icon-quiet:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

/* ---- Folded secondary lists ---- */
.folded-toggles-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding-top: 4px;
}

.folded-sublist {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.folded-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 12px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  font-size: 12px;
}

.folded-raw {
  color: var(--color-text-muted);
}

.folded-action {
  flex: 1;
  color: var(--color-text-secondary);
}

/* ---- Scripts Groups ---- */
.empty-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 20px;
  border-radius: var(--radius-card);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  color: var(--color-text-secondary);
  font-size: 12.5px;
  text-align: center;
}

.empty-icon {
  color: var(--color-text-muted);
}

.empty-card p {
  margin: 0;
}

.empty-card code {
  font-family: var(--font-mono);
  padding: 0 4px;
  border-radius: var(--radius-xs);
  background: var(--surface-3);
}

.scripts-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.group-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-muted);
  letter-spacing: 0.3px;
}

.script-cards-stack {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.script-host-card {
  padding: 10px 14px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  gap: 8px;
  transition: var(--transition-fast);
}

.script-host-card:hover {
  border-color: var(--border-control-hover);
}

.managed-script-card {
  border-left: 2px solid var(--accent-light);
}

.script-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.script-key-group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.managed-script-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.script-raw-action {
  font-size: 11.5px;
  color: var(--accent-light);
  background: var(--surface-2);
  padding: 1px 6px;
  border-radius: var(--radius-xs);
}

.meta-chip {
  font-size: 11px;
  color: var(--color-text-secondary);
  background: var(--surface-2);
  border: 1px solid var(--border-color);
  padding: 1px 7px;
  border-radius: var(--radius-control);
}

.script-card-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.unbound-text {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.alias-cards-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.alias-card {
  padding: 10px 12px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.alias-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.alias-name {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--accent-light);
}

.alias-bound-keys {
  display: flex;
  align-items: center;
  gap: 4px;
}

.alias-hint {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-secondary);
}

.alias-body-code {
  display: block;
  padding: 6px 8px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--stroke-1);
  color: var(--color-text-secondary);
  font-size: 11.5px;
  word-break: break-all;
}

.alias-card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: auto;
  padding-top: 2px;
}

.alias-loc {
  font-size: 11px;
  color: var(--color-text-muted);
}

.alias-foot-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

@media (min-width: 1520px) {
  .alias-cards-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 820px) {
  .alias-cards-grid {
    grid-template-columns: 1fr;
  }
  .col-key {
    width: 84px;
  }
}
</style>
