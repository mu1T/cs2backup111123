import { describe, it, expect, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import KeybindEditorPanel from './KeybindEditorPanel.vue'
import type { ConfigProfile, ManagedKeybindsState } from '../types'
import { resetEscapeStackForTesting } from '../utils/modalStack'
import { isHibernationBlocked, resetHibernationLocks } from '../utils/hibernation'

function createProfile(): ConfigProfile {
  return {
    convars: {},
    bindings: {
      v: {
        key: 'v',
        raw_key: 'v',
        action: '+voicerecord',
        is_unbound: false,
        source: 'user_keys',
        overridden_by_cfg: false,
      },
      mouse5: {
        key: 'mouse5',
        raw_key: 'MOUSE5',
        action: 'slot8',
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
    },
    analog_bindings: {},
    aliases: {},
    launch_options: { raw: '-freq 240', flags: [], execs: [], convars: [], has_autoexec: false },
    files_loaded: [],
    scanned_cfg_files: [],
    exec_issues: [],
    autoexec_exists: true,
    autoexec_in_launch_options: false,
    autoexec_missing_launch: true,
    autoexec_has_bom: false,
    extra_slot_files: [],
    ignored_files: [],
    unbind_all_seen: false,
  }
}

function createManagedState(overrides: Partial<ManagedKeybindsState> = {}): ManagedKeybindsState {
  return {
    autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
    autoexec_exists: true,
    has_managed_block: false,
    malformed_block: false,
    autoexec_in_launch_options: false,
    entries: [],
    conflicts: [],
    handwritten_binds: [
      {
        key: 'mouse5',
        raw_key: 'mouse5',
        kind: 'bind',
        action: 'slot8',
        source_file: 'autoexec.cfg',
        line: 12,
        raw: 'bind "mouse5" "slot8"',
        position: 'outside_block',
        overrides: false,
      },
    ],
    ...overrides,
  }
}

describe('KeybindEditorPanel.vue', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
  })

  afterEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
  })

  it('shows key-conflict warning, handwritten conflict warning, missing +exec alert, and optional unbind-previous preview', async () => {
    const wrapper = mount(KeybindEditorPanel, {
      props: {
        visible: true,
        mode: 'edit',
        initialKey: 'v',
        initialAction: '+voicerecord',
        previousKey: 'v',
        profile: createProfile(),
        managedState: createManagedState(),
      },
    })

    expect(isHibernationBlocked.value).toBe(true)
    expect(wrapper.find('[data-testid="editor-missing-launch-alert"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="unbind-previous-option"]').exists()).toBe(false)

    // Change target key from v -> mouse5 (collides with both profile.bindings and handwritten_binds)
    await wrapper.get('[data-testid="keybind-key-input"]').setValue('mouse5')

    expect(wrapper.find('[data-testid="keybind-conflict-warning"]').text()).toContain('slot8')
    expect(wrapper.find('[data-testid="handwritten-conflict-warning"]').text()).toContain('autoexec.cfg:12')
    expect(wrapper.find('[data-testid="unbind-previous-option"]').exists()).toBe(true)

    // Enable optional unbind of previous key v
    await wrapper.get('[data-testid="unbind-previous-checkbox"]').setValue(true)
    const preview = wrapper.get('[data-testid="keybind-cfg-preview"]').text()
    expect(preview).toContain('unbind "v"')
    expect(preview).toContain('bind "mouse5" "+voicerecord"')

    await wrapper.get('[data-testid="keybind-submit-btn"]').trigger('click')
    expect(wrapper.emitted('submit')?.[0]).toEqual([
      {
        mode: 'upsert',
        key: 'mouse5',
        action: '+voicerecord',
        previous_key: 'v',
        unbind_previous_key: true,
      },
    ])

    // Jump to launch options button
    await wrapper.get('[data-testid="editor-jump-launch-options"]').trigger('click')
    expect(wrapper.emitted('focus-launch-options')).toHaveLength(1)

    wrapper.unmount()
    expect(isHibernationBlocked.value).toBe(false)
  })

  it('supports keyboard capture, Escape cancellation during capture, and blocks save on malformed block', async () => {
    const wrapper = mount(KeybindEditorPanel, {
      props: {
        visible: true,
        mode: 'add',
        profile: createProfile(),
        managedState: createManagedState({ malformed_block: true }),
      },
    })

    expect(wrapper.find('[data-testid="editor-malformed-alert"]').exists()).toBe(true)

    // Capture a key via window keydown
    await wrapper.get('[data-testid="keybind-capture-btn"]').trigger('click')
    window.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyX', key: 'x' }))
    await wrapper.vm.$nextTick()
    expect((wrapper.get('[data-testid="keybind-key-input"]').element as HTMLInputElement).value).toBe('x')

    await wrapper.get('[data-testid="keybind-action-input"]').setValue('slot10')
    // Submit remains disabled while malformed_block is true
    expect(wrapper.get('[data-testid="keybind-submit-btn"]').attributes('disabled')).toBeDefined()

    // Escape closes editor cleanly via modalStack
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('matches scancode* conflicts across logical keys, avoids false key-change on same physical key, and previews managed-key move removal', async () => {
    // 1. Adding `shift` detects conflict against `.vcfg` `scancode225`
    const addWrapper = mount(KeybindEditorPanel, {
      props: {
        visible: true,
        mode: 'add',
        profile: createProfile(),
        managedState: createManagedState(),
      },
    })
    await addWrapper.get('[data-testid="keybind-key-input"]').setValue('shift')
    expect(addWrapper.find('[data-testid="keybind-conflict-warning"]').text()).toContain('+sprint')
    addWrapper.unmount()

    // 2. Editing `scancode225` and typing/capturing `shift` does NOT falsely trigger `isChangingKey`
    const samePhysWrapper = mount(KeybindEditorPanel, {
      props: {
        visible: true,
        mode: 'edit',
        initialKey: 'scancode225',
        initialAction: '+sprint',
        previousKey: 'scancode225',
        profile: createProfile(),
        managedState: createManagedState({
          has_managed_block: true,
          entries: [{ key: 'scancode225', raw_key: 'scancode225', action: '+sprint', is_unbound: false, line: 2 }],
        }),
      },
    })
    await samePhysWrapper.get('[data-testid="keybind-key-input"]').setValue('shift')
    expect(samePhysWrapper.find('[data-testid="unbind-previous-option"]').exists()).toBe(false)
    expect(samePhysWrapper.find('[data-testid="keybind-conflict-warning"]').exists()).toBe(false)

    // 3. Moving managed `scancode225` to `alt` without checking unbind previews managed removal transparently
    await samePhysWrapper.get('[data-testid="keybind-key-input"]').setValue('alt')
    expect(samePhysWrapper.find('[data-testid="unbind-previous-option"]').exists()).toBe(true)
    expect(samePhysWrapper.get('[data-testid="keybind-cfg-preview"]').text()).toContain(
      '同时移出原按键 "scancode225"',
    )
    samePhysWrapper.unmount()

    // 4. Pre-block `unbindall` (overrides: false) must NOT trigger a handwritten conflict warning on unrelated keys
    const unbindAllWrapper = mount(KeybindEditorPanel, {
      props: {
        visible: true,
        mode: 'add',
        profile: createProfile(),
        managedState: createManagedState({
          handwritten_binds: [
            {
              key: 'unbindall',
              raw_key: 'unbindall',
              kind: 'unbindall',
              action: 'unbindall',
              source_file: 'autoexec.cfg',
              line: 1,
              raw: 'unbindall',
              position: 'before_block',
              overrides: false,
            },
          ],
        }),
      },
    })
    await unbindAllWrapper.get('[data-testid="keybind-key-input"]').setValue('alt')
    expect(unbindAllWrapper.find('[data-testid="handwritten-conflict-warning"]').exists()).toBe(false)
    unbindAllWrapper.unmount()
  })

  it('provides inline action autocomplete with keyboard navigation and searchable command browser', async () => {
    const profile = createProfile()
    profile.aliases = {
      '+big_radar': {
        name: '+big_radar',
        body: 'cl_radar_scale 0.85',
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        line: 3,
      },
    }

    const wrapper = mount(KeybindEditorPanel, {
      props: {
        visible: true,
        mode: 'add',
        profile,
        managedState: createManagedState(),
      },
    })

    const actionInput = wrapper.get('[data-testid="keybind-action-input"]')

    // 1. Typing custom alias prefix opens inline autocomplete; Escape closes dropdown without closing drawer
    await actionInput.trigger('focus')
    await actionInput.setValue('+big')
    expect(wrapper.find('[data-testid="action-autocomplete-menu"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="ac-item-0"]').text()).toContain('+big_radar')

    await actionInput.trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('[data-testid="action-autocomplete-menu"]').exists()).toBe(false)
    expect(wrapper.emitted('close')).toBeUndefined()

    // 2. Re-open with ArrowDown and accept completion with Tab
    await actionInput.trigger('keydown', { key: 'ArrowDown' })
    expect(wrapper.find('[data-testid="action-autocomplete-menu"]').exists()).toBe(true)
    await actionInput.trigger('keydown', { key: 'Tab' })
    expect((actionInput.element as HTMLInputElement).value).toBe('+big_radar')

    // 3. Toggle searchable command browser, search Chinese keyword, fill / append / toggle
    await wrapper.get('[data-testid="toggle-command-browser"]').trigger('click')
    expect(wrapper.find('[data-testid="command-browser-panel"]').exists()).toBe(true)

    await wrapper.get('[data-testid="command-browser-search"]').setValue('雷达')
    expect(wrapper.find('[data-testid="command-browser-results"]').exists()).toBe(true)
    await wrapper.get('[data-testid="browser-act-fill"]').trigger('click')
    const afterFill = (actionInput.element as HTMLInputElement).value
    expect(afterFill.length).toBeGreaterThan(0)

    await wrapper.get('[data-testid="browser-act-append"]').trigger('click')
    expect((actionInput.element as HTMLInputElement).value).toContain('; ')

    await wrapper.get('[data-testid="browser-scope-command"]').trigger('click')
    await wrapper.get('[data-testid="command-browser-search"]').setValue('cl_showfps')
    await wrapper.get('[data-testid="browser-act-toggle"]').trigger('click')
    expect((actionInput.element as HTMLInputElement).value).toBe('toggle cl_showfps 0 1')

    // 4. LIFO Escape closes command browser first, then second Escape closes drawer
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="command-browser-panel"]').exists()).toBe(false)
    expect(wrapper.emitted('close')).toBeUndefined()

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    wrapper.unmount()
  })

  it('pins managed scripts in autocomplete, warns on compound +alias binds, and offers open-script-editor link', async () => {
    const wrapper = mount(KeybindEditorPanel, {
      props: {
        visible: true,
        mode: 'add',
        profile: createProfile(),
        managedState: createManagedState(),
        managedScripts: [
          {
            id: 'cs2b_radar',
            title: '按住放大雷达',
            kind: 'hold_release',
            press_commands: ['cl_radar_scale 0.35'],
            release_commands: ['cl_radar_scale 0.7'],
            entry_action: '+cs2b_radar',
            generated_aliases: ['+cs2b_radar', '-cs2b_radar'],
            line: 5,
          },
        ],
      },
    })

    const actionInput = wrapper.get('[data-testid="keybind-action-input"]')
    await actionInput.trigger('focus')
    await actionInput.setValue('cs2b_rad')
    expect(wrapper.get('[data-testid="ac-item-0"]').text()).toContain('+cs2b_radar')
    expect(wrapper.get('[data-testid="ac-item-0"]').text()).toContain('自定义脚本')

    // Compound statement mixing +cs2b_radar triggers release-loss warning
    await actionInput.setValue('slot1; +cs2b_radar')
    expect(wrapper.find('[data-testid="compound-hold-alias-warning"]').text()).toContain('-cs2b_radar')

    // Clicking 「新建脚本」 emits open-script-editor with current key draft
    await wrapper.get('[data-testid="keybind-key-input"]').setValue('alt')
    await wrapper.get('[data-testid="btn-open-script-from-keybind"]').trigger('click')
    expect(wrapper.emitted('open-script-editor')?.[0]).toEqual(['alt'])

    wrapper.unmount()
  })
})
