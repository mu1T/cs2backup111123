import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import KeybindsAndScriptsTab from './KeybindsAndScriptsTab.vue'
import KeybindEditorPanel from './KeybindEditorPanel.vue'
import ScriptEditorDrawer from './ScriptEditorDrawer.vue'
import type {
  ConfigProfile,
  ManagedKeybindsState,
  ManagedScriptsState,
} from '../types'
import { resetEscapeStackForTesting } from '../utils/modalStack'
import { resetHibernationLocks } from '../utils/hibernation'

function createProfile(overrides: Partial<ConfigProfile> = {}): ConfigProfile {
  return {
    convars: {
      cl_crosshairsize: {
        name: 'cl_crosshairsize',
        value: '2.5',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      volume: {
        name: 'volume',
        value: '0.4',
        version: -1,
        source: 'machine_convars',
        overridden_by_cfg: false,
      },
    },
    bindings: {
      w: {
        key: 'w',
        raw_key: 'w',
        action: '+forward',
        is_unbound: false,
        source: 'user_keys',
        overridden_by_cfg: false,
      },
      scancode225: {
        key: 'scancode225',
        raw_key: 'scancode225',
        action: '+sprint',
        is_unbound: false,
        source: 'user_keys',
        overridden_by_cfg: false,
      },
      f: {
        key: 'f',
        raw_key: 'f',
        action: '+cs2b_smoke_xhair',
        is_unbound: false,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_action: '+lookatweapon',
        overridden_source: 'user_keys',
        overridden_by_cfg: true,
        vcfg_action: '+lookatweapon',
        vcfg_source: 'user_keys',
        logic: {
          kind: 'hold_release',
          summary: '按住烟雾准星，松开还原',
          hold_alias: '+cs2b_smoke_xhair',
          release_alias: '-cs2b_smoke_xhair',
          is_cyclic: false,
          steps: [
            {
              label: '按下',
              alias_name: '+cs2b_smoke_xhair',
              commands: ['cl_crosshairsize 1000'],
            },
            {
              label: '松开',
              alias_name: '-cs2b_smoke_xhair',
              commands: ['cl_crosshairsize 2.5'],
            },
          ],
          involved_aliases: ['+cs2b_smoke_xhair', '-cs2b_smoke_xhair'],
        },
      },
      v: {
        key: 'v',
        raw_key: 'v',
        action: 'toggle cl_radar_scale 0.4 0.8',
        is_unbound: false,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_by_cfg: false,
        logic: {
          kind: 'toggle',
          summary: '切换雷达缩放',
          convar: 'cl_radar_scale',
          values: ['0.4', '0.8'],
          is_cyclic: true,
          steps: [],
        },
      },
      k: {
        key: 'k',
        raw_key: 'k',
        action: 'my_jump_talk',
        is_unbound: false,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_by_cfg: false,
      },
      j: {
        key: 'j',
        raw_key: 'j',
        action: '<unbound>',
        is_unbound: true,
        source: 'user_keys',
        overridden_by_cfg: false,
      },
    },
    analog_bindings: {
      x_axis: {
        key: 'x_axis',
        raw_key: 'X_AXIS',
        action: 'rightleft',
        source: 'user_keys',
      },
    },
    aliases: {
      '+cs2b_smoke_xhair': {
        name: '+cs2b_smoke_xhair',
        body: 'cl_crosshairsize 1000',
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        line: 3,
      },
      '-cs2b_smoke_xhair': {
        name: '-cs2b_smoke_xhair',
        body: 'cl_crosshairsize 2.5',
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        line: 4,
      },
      my_jump_talk: {
        name: 'my_jump_talk',
        body: '+voicerecord; say_team pushing',
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        line: 18,
      },
      unused_helper: {
        name: 'unused_helper',
        body: 'r_cleardecals',
        source: 'practice.cfg',
        source_file: 'practice.cfg',
        line: 9,
      },
    },
    launch_options: {
      raw: '+exec autoexec.cfg',
      flags: [],
      execs: [{ target: 'autoexec.cfg' }],
      convars: [],
      has_autoexec: true,
    },
    files_loaded: ['cs2_user_keys_0_slot0.vcfg', 'autoexec.cfg'],
    scanned_cfg_files: [],
    exec_issues: [],
    autoexec_exists: true,
    autoexec_in_launch_options: true,
    autoexec_missing_launch: false,
    autoexec_has_bom: false,
    extra_slot_files: [],
    ignored_files: [],
    unbind_all_seen: false,
    ...overrides,
  }
}

function createManagedKeybindsState(
  overrides: Partial<ManagedKeybindsState> = {},
): ManagedKeybindsState {
  return {
    autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
    autoexec_exists: true,
    has_managed_block: true,
    malformed_block: false,
    autoexec_in_launch_options: true,
    entries: [
      {
        key: 'f',
        raw_key: 'f',
        action: '+cs2b_smoke_xhair',
        is_unbound: false,
        line: 25,
      },
    ],
    conflicts: [
      {
        key: 'f',
        raw_key: 'f',
        kind: 'bind',
        action: '+lookatweapon',
        source_file: 'autoexec.cfg',
        line: 7,
        raw: 'bind "f" "+lookatweapon"',
        position: 'before_block',
        overrides: false,
      },
    ],
    handwritten_binds: [],
    ...overrides,
  }
}

function createManagedScriptsState(
  overrides: Partial<ManagedScriptsState> = {},
): ManagedScriptsState {
  return {
    autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
    autoexec_exists: true,
    has_managed_block: true,
    malformed_block: false,
    autoexec_in_launch_options: true,
    scripts: [
      {
        id: 'cs2b_smoke_xhair',
        title: '烟雾对齐准星',
        kind: 'hold_release',
        press_commands: ['cl_crosshairsize 1000'],
        release_commands: ['cl_crosshairsize 2.5'],
        entry_action: '+cs2b_smoke_xhair',
        generated_aliases: ['+cs2b_smoke_xhair', '-cs2b_smoke_xhair'],
        line: 10,
      },
      {
        id: 'cs2b_vol_step',
        title: '音量循环增减',
        kind: 'incrementvar',
        convar: 'volume',
        min: '0.1',
        max: '0.8',
        step: '0.1',
        entry_action: 'cs2b_vol_step',
        generated_aliases: ['cs2b_vol_step'],
        line: 14,
      },
      {
        id: 'cs2b_quick_buy',
        title: '全甲步枪宏',
        kind: 'macro',
        commands: ['buy ak47', 'buy vesthelm'],
        entry_action: 'cs2b_quick_buy',
        generated_aliases: ['cs2b_quick_buy'],
        line: 18,
      },
      {
        id: 'cs2b_modes',
        title: '模式轮换',
        kind: 'state_machine',
        states: [
          { label: '静音', commands: ['volume 0.1'] },
          { label: '正常', commands: ['volume 0.5'] },
        ],
        entry_action: 'cs2b_modes',
        generated_aliases: ['cs2b_modes', 'cs2b_modes_s0', 'cs2b_modes_s1'],
        line: 22,
      },
    ],
    conflicts: [
      {
        alias_name: 'cs2b_quick_buy',
        body: 'buy m4a1',
        source_file: 'autoexec.cfg',
        line: 40,
        raw: 'alias "cs2b_quick_buy" "buy m4a1"',
        position: 'after_block',
        overrides: true,
      },
    ],
    handwritten_aliases: [],
    ...overrides,
  }
}

describe('KeybindsAndScriptsTab.vue', () => {
  const writeTextMock = vi.fn().mockResolvedValue(undefined)

  beforeEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
    writeTextMock.mockReset().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })
  })

  afterEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
  })

  it('renders loading, error, and empty states for both binds and scripts views', async () => {
    const loadingWrapper = mount(KeybindsAndScriptsTab, {
      props: { profile: null, loading: true, error: '' },
    })
    expect(loadingWrapper.text()).toContain('正在读取按键与脚本')
    loadingWrapper.unmount()

    const errorWrapper = mount(KeybindsAndScriptsTab, {
      props: { profile: null, loading: false, error: '无法读取 vcfg' },
    })
    expect(errorWrapper.text()).toContain('读取按键配置失败：无法读取 vcfg')
    errorWrapper.unmount()

    const emptyProfile = createProfile({
      bindings: {},
      analog_bindings: {},
      aliases: {},
    })
    const emptyBindsWrapper = mount(KeybindsAndScriptsTab, {
      props: { profile: emptyProfile, loading: false, error: '', activeSubView: 'binds' },
    })
    expect(emptyBindsWrapper.text()).toContain('未找到匹配的按键绑定')
    expect(emptyBindsWrapper.find('[data-testid="toggle-unbound"]').exists()).toBe(false)
    expect(emptyBindsWrapper.find('[data-testid="toggle-analog"]').exists()).toBe(false)
    emptyBindsWrapper.unmount()

    const emptyScriptsWrapper = mount(KeybindsAndScriptsTab, {
      props: { profile: emptyProfile, loading: false, error: '', activeSubView: 'scripts' },
    })
    expect(emptyScriptsWrapper.get('[data-testid="scripts-empty-state"]').text()).toContain(
      '还没有自定义脚本或 alias',
    )
    emptyScriptsWrapper.unmount()
  })

  it('renders keybinds, scancodes, overrides, collapsed unbound/analog lists, search and category filters', async () => {
    const wrapper = mount(KeybindsAndScriptsTab, {
      props: {
        activeSubView: 'binds',
        profile: createProfile(),
        loading: false,
        error: '',
        managedState: createManagedKeybindsState(),
      },
    })

    // 5 active bindings (j is unbound so excluded from main list)
    expect(wrapper.findAll('.clean-bind-row')).toHaveLength(5)
    expect(wrapper.text()).toContain('scancode225')
    expect(wrapper.text()).toContain('左 Shift')
    expect(wrapper.text()).toContain('原账号: +lookatweapon')
    expect(wrapper.text()).toContain('工具改键')

    // Filter by category: 移动 -> w (+forward) & scancode225 (+sprint)
    const moveChip = wrapper.findAll('.filter-chip').find((b) => b.text().trim() === '移动')
    expect(moveChip).toBeDefined()
    await moveChip!.trigger('click')
    expect(wrapper.findAll('.clean-bind-row')).toHaveLength(2)

    // Filter by managed bindings chip
    await wrapper.get('[data-testid="filter-managed-bindings"]').trigger('click')
    expect(wrapper.findAll('.clean-bind-row')).toHaveLength(1)
    expect(wrapper.get('.clean-bind-row').text()).toContain('+cs2b_smoke_xhair')
    // Secondary folded lists hide while viewing managed-only filter
    expect(wrapper.find('[data-testid="toggle-unbound"]').exists()).toBe(false)

    // Clearing managed entries while on managed filter auto-resets to all
    await wrapper.setProps({
      managedState: createManagedKeybindsState({ entries: [], has_managed_block: false }),
    })
    expect(wrapper.findAll('.clean-bind-row')).toHaveLength(5)

    // Search filters rows & empty state when unmatched
    await wrapper.get('[data-testid="binding-search"]').setValue('cl_radar_scale')
    expect(wrapper.findAll('.clean-bind-row')).toHaveLength(1)
    expect(wrapper.get('.clean-bind-row').text()).toContain('toggle cl_radar_scale 0.4 0.8')

    await wrapper.get('[data-testid="binding-search"]').setValue('nonexistent_cmd_xyz')
    expect(wrapper.findAll('.clean-bind-row')).toHaveLength(0)
    expect(wrapper.text()).toContain('未找到匹配的按键绑定')

    await wrapper.get('[data-testid="binding-search"]').setValue('')

    // Copy console command on `w` row
    const wRow = wrapper.findAll('.clean-bind-row').find((r) => r.text().includes('+forward'))
    expect(wRow).toBeDefined()
    const copyBtn = wRow!.findAll('button').find((b) => (b.attributes('title') || '').startsWith('复制指令'))
    await copyBtn!.trigger('click')
    expect(writeTextMock).toHaveBeenCalledWith('bind "w" "+forward"')

    // Expand unbound and analog lists
    await wrapper.get('[data-testid="toggle-unbound"]').trigger('click')
    expect(wrapper.get('[data-testid="unbound-list"]').text()).toContain('已解绑')
    expect(wrapper.get('[data-testid="unbound-list"]').text()).toContain('j')

    await wrapper.get('[data-testid="toggle-analog"]').trigger('click')
    expect(wrapper.get('[data-testid="analog-list"]').text()).toContain('X_AXIS')
    expect(wrapper.get('[data-testid="analog-list"]').text()).toContain('rightleft')

    wrapper.unmount()
  })

  it('handles keybind conflicts, unbind/remove/clear actions, jump-to-script, and KeybindEditorPanel drawer flow', async () => {
    const wrapper = mount(KeybindsAndScriptsTab, {
      props: {
        activeSubView: 'binds',
        profile: createProfile(),
        loading: false,
        error: '',
        managedState: createManagedKeybindsState(),
        managedScriptsState: createManagedScriptsState(),
        keybindSaveSeq: 0,
      },
    })

    // Toggle handwritten conflicts drawer and open autoexec.cfg link
    expect(wrapper.find('[data-testid="managed-conflicts-banner"]').exists()).toBe(false)
    await wrapper.get('[data-testid="toggle-managed-conflicts"]').trigger('click')
    const conflictBanner = wrapper.get('[data-testid="managed-conflicts-banner"]')
    expect(conflictBanner.text()).toContain('autoexec.cfg:7')
    expect(conflictBanner.text()).toContain('bind "f" "+lookatweapon"')
    await conflictBanner.get('.btn-inline-link').trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[0]).toEqual(['autoexec.cfg'])

    // Emit unbind-keybind on non-managed key `w`
    await wrapper.get('[data-testid="unbind-bind-w"]').trigger('click')
    expect(wrapper.emitted('unbind-keybind')?.[0]).toEqual(['w'])

    // Emit remove-managed-keybind on managed key `f`
    await wrapper.get('[data-testid="remove-managed-f"]').trigger('click')
    expect(wrapper.emitted('remove-managed-keybind')?.[0]).toEqual(['f'])

    // Emit clear-managed-keybinds
    await wrapper.get('[data-testid="btn-clear-managed-keybinds"]').trigger('click')
    expect(wrapper.emitted('clear-managed-keybinds')).toHaveLength(1)

    // Jump from logic binding row `v` to scripts subview
    await wrapper.get('[data-testid="jump-logic-v"]').trigger('click')
    expect(wrapper.emitted('update:activeSubView')?.[0]).toEqual(['scripts'])

    // Open add keybind drawer, submit via drawer, and verify keybindSaveSeq closes drawer
    const editor = wrapper.findComponent(KeybindEditorPanel)
    expect(editor.props('visible')).toBe(false)

    await wrapper.get('[data-testid="btn-add-keybind"]').trigger('click')
    expect(editor.props('visible')).toBe(true)
    expect(editor.props('mode')).toBe('add')

    const mutation = {
      mode: 'upsert',
      key: 'c',
      action: 'slot8',
      previous_key: '',
      unbind_previous_key: false,
    }
    editor.vm.$emit('submit', mutation)
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('save-keybind')?.[0]).toEqual([mutation])

    await wrapper.setProps({ keybindSaveSeq: 1 })
    expect(editor.props('visible')).toBe(false)

    // Open edit keybind drawer for `w` and verify prefilled props
    await wrapper.get('[data-testid="edit-bind-w"]').trigger('click')
    expect(editor.props('visible')).toBe(true)
    expect(editor.props('mode')).toBe('edit')
    expect(editor.props('initialKey')).toBe('w')
    expect(editor.props('initialAction')).toBe('+forward')
    expect(editor.props('previousKey')).toBe('w')

    // Forward focus-launch-options and open-script-editor handoff
    editor.vm.$emit('focus-launch-options')
    expect(wrapper.emitted('focus-launch-options')).toHaveLength(1)

    editor.vm.$emit('open-script-editor', 'alt')
    await wrapper.vm.$nextTick()
    expect(editor.props('visible')).toBe(false)
    const scriptDrawer = wrapper.findComponent(ScriptEditorDrawer)
    expect(scriptDrawer.props('visible')).toBe(true)
    expect(scriptDrawer.props('mode')).toBe('add')
    expect(scriptDrawer.props('initialBindKey')).toBe('alt')

    wrapper.unmount()
  })

  it('disables keybind mutating controls when managed keybind block is malformed', () => {
    const wrapper = mount(KeybindsAndScriptsTab, {
      props: {
        activeSubView: 'binds',
        profile: createProfile(),
        loading: false,
        error: '',
        managedState: createManagedKeybindsState({ malformed_block: true }),
      },
    })

    expect(wrapper.get('[data-testid="btn-add-keybind"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="edit-bind-w"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="unbind-bind-w"]').attributes('disabled')).toBeDefined()
    // Removing/clearing existing managed block remains enabled so user can recover
    expect(wrapper.get('[data-testid="remove-managed-f"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-testid="btn-clear-managed-keybinds"]').attributes('disabled')).toBeUndefined()

    wrapper.unmount()
  })

  it('renders managed scripts, logic scripts, and plain aliases with filters, search, conflicts, and drawer workflows', async () => {
    const wrapper = mount(KeybindsAndScriptsTab, {
      props: {
        activeSubView: 'scripts',
        profile: createProfile(),
        loading: false,
        error: '',
        managedState: createManagedKeybindsState(),
        managedScriptsState: createManagedScriptsState(),
        scriptSaveSeq: 0,
      },
    })

    // All three groups rendered
    const managedGroup = wrapper.get('[data-testid="managed-scripts-group"]')
    expect(managedGroup.findAll('.managed-script-card')).toHaveLength(4)
    expect(managedGroup.text()).toContain('烟雾对齐准星')
    expect(managedGroup.text()).toContain('incrementvar volume 0.1 0.8 0.1')
    expect(managedGroup.text()).toContain('buy ak47; buy vesthelm')
    expect(managedGroup.text()).toContain('静音 → 正常 → ↺')

    // Logic scripts group shows bound logic cards (f + v)
    expect(wrapper.get('[data-testid="logic-scripts-group"]').findAll('.script-host-card')).toHaveLength(2)

    // Plain aliases group excludes aliases owned by managed scripts (+cs2b_smoke_xhair / -cs2b_smoke_xhair)
    const plainGroup = wrapper.get('[data-testid="plain-aliases-group"]')
    expect(plainGroup.findAll('.alias-card')).toHaveLength(2)
    expect(plainGroup.text()).toContain('my_jump_talk')
    expect(plainGroup.text()).toContain('unused_helper')
    expect(plainGroup.text()).not.toContain('+cs2b_smoke_xhair')

    // Filter by kind: toggle -> shows only logic toggle (`v`), hides managed & plain
    await wrapper.get('[data-testid="script-filter-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="managed-scripts-group"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="logic-scripts-group"]').findAll('.script-host-card')).toHaveLength(1)
    expect(wrapper.find('[data-testid="plain-aliases-group"]').exists()).toBe(false)

    // Filter by managed -> shows only managed scripts
    await wrapper.get('[data-testid="script-filter-managed"]').trigger('click')
    expect(wrapper.get('[data-testid="managed-scripts-group"]').findAll('.managed-script-card')).toHaveLength(4)
    expect(wrapper.find('[data-testid="logic-scripts-group"]').exists()).toBe(false)

    // Filter by alias -> shows macro managed script + plain aliases
    await wrapper.get('[data-testid="script-filter-alias"]').trigger('click')
    expect(wrapper.get('[data-testid="managed-scripts-group"]').findAll('.managed-script-card')).toHaveLength(1)
    expect(wrapper.get('[data-testid="plain-aliases-group"]').findAll('.alias-card')).toHaveLength(2)

    // Search with unmatched keyword -> shows filtered empty state
    await wrapper.get('[data-testid="script-search"]').setValue('totally_unknown_script_999')
    expect(wrapper.get('[data-testid="scripts-empty-state"]').text()).toContain('没有匹配的脚本或别名')
    await wrapper.get('[data-testid="script-search"]').setValue('')
    await wrapper.get('[data-testid="script-filter-all"]').trigger('click')

    // Script conflicts banner + open-cfg-file
    await wrapper.get('[data-testid="toggle-script-conflicts"]').trigger('click')
    const conflictBox = wrapper.get('[data-testid="script-conflicts-banner"]')
    expect(conflictBox.text()).toContain('autoexec.cfg:40')
    await conflictBox.get('.btn-inline-link').trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[0]).toEqual(['autoexec.cfg'])

    // Delete bound managed script -> remove_bound_keybinds: true
    await wrapper.get('[data-testid="delete-managed-script-cs2b_smoke_xhair"]').trigger('click')
    expect(wrapper.emitted('delete-script')?.[0]).toEqual([
      { id: 'cs2b_smoke_xhair', remove_bound_keybinds: true },
    ])

    // Delete unbound managed script -> remove_bound_keybinds: false
    await wrapper.get('[data-testid="delete-managed-script-cs2b_quick_buy"]').trigger('click')
    expect(wrapper.emitted('delete-script')?.[1]).toEqual([
      { id: 'cs2b_quick_buy', remove_bound_keybinds: false },
    ])

    // Clear all managed scripts
    await wrapper.get('[data-testid="btn-clear-managed-scripts"]').trigger('click')
    expect(wrapper.emitted('clear-managed-scripts')).toHaveLength(1)

    // Bind button on managed script opens KeybindEditorPanel prefilled with entry_action
    await wrapper.get('[data-testid="bind-managed-script-cs2b_vol_step"]').trigger('click')
    const keybindDrawer = wrapper.findComponent(KeybindEditorPanel)
    expect(keybindDrawer.props('visible')).toBe(true)
    expect(keybindDrawer.props('mode')).toBe('add')
    expect(keybindDrawer.props('initialAction')).toBe('cs2b_vol_step')

    // Edit managed script opens ScriptEditorDrawer in edit mode and closes keybind drawer
    await wrapper.get('[data-testid="edit-managed-script-cs2b_vol_step"]').trigger('click')
    const scriptDrawer = wrapper.findComponent(ScriptEditorDrawer)
    expect(keybindDrawer.props('visible')).toBe(false)
    expect(scriptDrawer.props('visible')).toBe(true)
    expect(scriptDrawer.props('mode')).toBe('edit')
    expect(scriptDrawer.props('initialScript')?.id).toBe('cs2b_vol_step')

    // Submit script mutation emits save-script; incrementing scriptSaveSeq closes drawer
    const scriptMutation = {
      script: createManagedScriptsState().scripts[1],
      previous_id: 'cs2b_vol_step',
    }
    scriptDrawer.vm.$emit('submit', scriptMutation)
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('save-script')?.[0]).toEqual([scriptMutation])

    await wrapper.setProps({ scriptSaveSeq: 1 })
    expect(scriptDrawer.props('visible')).toBe(false)

    // Convert plain handwritten alias to managed script prefills ScriptEditorDrawer as macro
    await wrapper.get('[data-testid="copy-alias-to-script-my_jump_talk"]').trigger('click')
    expect(scriptDrawer.props('visible')).toBe(true)
    expect(scriptDrawer.props('mode')).toBe('add')
    expect(scriptDrawer.props('initialScript')).toMatchObject({
      id: 'cs2b_my_jump_talk',
      title: 'my_jump_talk',
      kind: 'macro',
      commands: ['+voicerecord', 'say_team pushing'],
    })

    // Clicking "新建脚本" opens a blank ScriptEditorDrawer in add mode
    await wrapper.get('[data-testid="btn-add-script"]').trigger('click')
    expect(scriptDrawer.props('visible')).toBe(true)
    expect(scriptDrawer.props('mode')).toBe('add')
    expect(scriptDrawer.props('initialScript')).toBeNull()

    // Forward drawer focus-launch-options & open-cfg-file events
    scriptDrawer.vm.$emit('focus-launch-options')
    scriptDrawer.vm.$emit('open-cfg-file', 'autoexec.cfg')
    expect(wrapper.emitted('focus-launch-options')).toHaveLength(1)
    expect(wrapper.emitted('open-cfg-file')?.[1]).toEqual(['autoexec.cfg'])

    // Dropping managed scripts to empty while on 'managed' filter auto-resets filter
    await wrapper.get('[data-testid="script-filter-managed"]').trigger('click')
    expect(wrapper.find('[data-testid="plain-aliases-group"]').exists()).toBe(false)
    await wrapper.setProps({
      managedScriptsState: createManagedScriptsState({ scripts: [], has_managed_block: false }),
    })
    expect(wrapper.find('[data-testid="plain-aliases-group"]').exists()).toBe(true)

    wrapper.unmount()
  })
})
