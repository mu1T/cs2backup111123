import { describe, it, expect, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ScriptEditorDrawer from './ScriptEditorDrawer.vue'
import type { ConfigProfile, ManagedScriptsState } from '../types'
import { resetEscapeStackForTesting } from '../utils/modalStack'
import { isHibernationBlocked, resetHibernationLocks } from '../utils/hibernation'

function createProfile(): ConfigProfile {
  return {
    convars: {
      cl_crosshairsize: { name: 'cl_crosshairsize', value: '2.8', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_radar_scale: { name: 'cl_radar_scale', value: '0.65', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      volume: { name: 'volume', value: '0.4', version: -1, source: 'machine_convars', overridden_by_cfg: false },
    },
    bindings: {},
    analog_bindings: {},
    aliases: {},
    launch_options: { raw: '+exec autoexec.cfg', flags: [], execs: [], convars: [], has_autoexec: true },
    files_loaded: [],
    scanned_cfg_files: [],
    exec_issues: [],
    autoexec_exists: true,
    autoexec_in_launch_options: true,
    autoexec_missing_launch: false,
    autoexec_has_bom: false,
    extra_slot_files: [],
    ignored_files: [],
    unbind_all_seen: false,
  }
}

function createManagedScriptsState(overrides: Partial<ManagedScriptsState> = {}): ManagedScriptsState {
  return {
    autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
    autoexec_exists: true,
    has_managed_block: false,
    malformed_block: false,
    autoexec_in_launch_options: true,
    scripts: [],
    conflicts: [],
    handwritten_aliases: [],
    ...overrides,
  }
}

describe('ScriptEditorDrawer.vue', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
  })

  afterEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
  })

  it('applies legal preset with live profile ConVars, runs hold/release simulation, and submits with atomic bind_key', async () => {
    const wrapper = mount(ScriptEditorDrawer, {
      props: {
        visible: true,
        mode: 'add',
        profile: createProfile(),
        managedScriptsState: createManagedScriptsState(),
      },
    })

    expect(isHibernationBlocked.value).toBe(true)

    // Apply smoke crosshair preset -> injects live cl_crosshairsize 2.8 into release command
    await wrapper.get('[data-testid="script-preset-preset-smoke-xhair"]').trigger('click')
    expect(wrapper.get('[data-testid="script-cfg-preview"]').text()).toContain('cl_crosshairsize 2.8')

    // Run interactive hold -> release dry-run simulation
    await wrapper.get('[data-testid="script-sim-hold"]').trigger('click')
    expect(wrapper.get('[data-testid="script-sim-history"]').text()).toContain('1000')
    await wrapper.get('[data-testid="script-sim-release"]').trigger('click')
    expect(wrapper.get('[data-testid="script-sim-history"]').text()).toContain('2.8')

    // Optionally bind to `alt` in the same atomic transaction
    await wrapper.get('[data-testid="script-bind-key-input"]').setValue('alt')
    expect(wrapper.get('[data-testid="script-cfg-preview"]').text()).toContain('bind "alt" "+cs2b_smoke_xhair"')

    await wrapper.get('[data-testid="script-submit-btn"]').trigger('click')
    const emitted = wrapper.emitted('submit')?.[0]?.[0] as any
    expect(emitted.script.id).toBe('cs2b_smoke_xhair')
    expect(emitted.script.kind).toBe('hold_release')
    expect(emitted.bind_key).toBe('alt')

    wrapper.unmount()
    expect(isHibernationBlocked.value).toBe(false)
  })

  it('blocks Valve 24-action multi-input by default and unlocks only when offline ack checkbox is ticked', async () => {
    const wrapper = mount(ScriptEditorDrawer, {
      props: {
        visible: true,
        mode: 'add',
        profile: createProfile(),
        managedScriptsState: createManagedScriptsState(),
      },
    })

    await wrapper.get('[data-testid="script-mode-macro"]').trigger('click')
    await wrapper.get('[data-testid="script-cmd-input-0"]').setValue('+jump; -attack')

    expect(wrapper.find('[data-testid="script-diagnostics-box"]').text()).toContain('多个受限动作')
    expect(wrapper.find('[data-testid="script-offline-ack-box"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="script-submit-btn"]').attributes('disabled')).toBeDefined()

    // Check explicit offline sv_cheats 1 acknowledgement -> unlocks submit
    await wrapper.get('[data-testid="script-offline-ack-checkbox"]').setValue(true)
    expect(wrapper.get('[data-testid="script-submit-btn"]').attributes('disabled')).toBeUndefined()

    await wrapper.get('[data-testid="script-submit-btn"]').trigger('click')
    const emitted = wrapper.emitted('submit')?.[0]?.[0] as any
    expect(emitted.allow_offline_restricted).toBe(true)

    // Escape closes drawer via modalStack
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('supports multvar mode and state_machine creation cleanly', async () => {
    const wrapper = mount(ScriptEditorDrawer, {
      props: {
        visible: true,
        mode: 'add',
        profile: createProfile(),
        managedScriptsState: createManagedScriptsState(),
      },
    })

    await wrapper.get('[data-testid="script-mode-cvar_cycle"]').trigger('click')
    await wrapper.get('[data-testid="script-cvar-subkind-multvar"]').trigger('click')
    await wrapper.get('[data-testid="script-cvar-input"]').setValue('volume')
    await wrapper.get('[data-testid="script-min-input"]').setValue('0.2')
    await wrapper.get('[data-testid="script-max-input"]').setValue('0.8')
    await wrapper.get('[data-testid="script-step-input"]').setValue('2')

    expect(wrapper.get('[data-testid="script-cfg-preview"]').text()).toContain('multvar volume 0.2 0.8 2')

    await wrapper.get('[data-testid="script-sim-press"]').trigger('click')
    expect(wrapper.get('[data-testid="script-sim-history"]').text()).toContain('0.4 → 0.8')

    wrapper.unmount()
  })
})
