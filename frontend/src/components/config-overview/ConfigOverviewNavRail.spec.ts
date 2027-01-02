import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ConfigOverviewNavRail from './ConfigOverviewNavRail.vue'
import type { DoctorReport } from '../../types'
import type { KeybindsSubView } from '../KeybindsAndScriptsTab.vue'
import type { ConfigOverviewTab } from './types'

interface NavRailProps {
  activeTab: ConfigOverviewTab
  keybindsSubView: KeybindsSubView
  activeBindingsCount: number
  managedKeybindsCount: number
  totalScriptsNavCount: number
  doctorReport: DoctorReport | null
  autoexecMissingLaunch: boolean
  autoexecExists: boolean
  hasMalformedAutoexecBlock: boolean
}

function mountNavRail(overrides: Partial<NavRailProps> = {}) {
  return mount(ConfigOverviewNavRail, {
    props: {
      activeTab: 'overview',
      keybindsSubView: 'binds',
      activeBindingsCount: 24,
      managedKeybindsCount: 2,
      totalScriptsNavCount: 5,
      doctorReport: null,
      autoexecMissingLaunch: false,
      autoexecExists: true,
      hasMalformedAutoexecBlock: false,
      ...overrides,
    },
  })
}

describe('ConfigOverviewNavRail.vue', () => {
  it('reflects active tab / subview aria-selected states and emits select-nav for every item', async () => {
    const wrapper = mountNavRail({ activeTab: 'overview', keybindsSubView: 'binds' })

    expect(wrapper.get('[data-testid="tab-btn-overview"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="tab-btn-keybinds"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.get('[data-testid="subtab-scripts"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.get('[data-testid="tab-btn-doctor"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.get('[data-testid="tab-compare"]').attributes('aria-selected')).toBe('false')

    await wrapper.get('[data-testid="tab-btn-overview"]').trigger('click')
    await wrapper.get('[data-testid="tab-btn-keybinds"]').trigger('click')
    await wrapper.get('[data-testid="subtab-scripts"]').trigger('click')
    await wrapper.get('[data-testid="tab-btn-doctor"]').trigger('click')
    await wrapper.get('[data-testid="tab-compare"]').trigger('click')

    expect(wrapper.emitted('select-nav')).toEqual([
      ['overview'],
      ['keybinds', 'binds'],
      ['keybinds', 'scripts'],
      ['doctor'],
      ['compare'],
    ])

    await wrapper.setProps({ activeTab: 'keybinds', keybindsSubView: 'scripts' })
    expect(wrapper.get('[data-testid="tab-btn-keybinds"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.get('[data-testid="subtab-scripts"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="subtab-scripts"]').classes()).toContain('active')

    wrapper.unmount()
  })

  it('renders binding/script counters and doctor status badge precedence (warning > suggestion > healthy)', async () => {
    const wrapper = mountNavRail({
      activeBindingsCount: 18,
      managedKeybindsCount: 3,
      totalScriptsNavCount: 4,
      doctorReport: {
        warning_count: 2,
        suggestion_count: 5,
        healthy: false,
        findings: [],
      },
    })

    const bindCount = wrapper.get('[data-testid="tab-btn-keybinds"] .nav-count')
    expect(bindCount.text()).toBe('18')
    expect(bindCount.classes()).toContain('accent')
    expect(bindCount.attributes('title')).toContain('含 3 条工具改键')

    expect(wrapper.get('[data-testid="subtab-scripts"] .nav-count').text()).toBe('4')

    // Warning takes precedence over suggestion
    expect(wrapper.get('[data-testid="tab-btn-doctor"] .nav-badge.warning').text()).toBe('2')
    expect(wrapper.find('[data-testid="tab-btn-doctor"] .nav-badge.suggestion').exists()).toBe(false)

    // Suggestion badge when warnings = 0
    await wrapper.setProps({
      doctorReport: {
        warning_count: 0,
        suggestion_count: 3,
        healthy: false,
        findings: [],
      },
    })
    expect(wrapper.get('[data-testid="tab-btn-doctor"] .nav-badge.suggestion').text()).toBe('3')
    expect(wrapper.find('[data-testid="tab-btn-doctor"] .nav-status-dot.healthy').exists()).toBe(false)

    // Healthy dot when no warnings/suggestions
    await wrapper.setProps({
      doctorReport: {
        warning_count: 0,
        suggestion_count: 0,
        healthy: true,
        findings: [],
      },
    })
    expect(wrapper.find('[data-testid="tab-btn-doctor"] .nav-status-dot.healthy').exists()).toBe(true)

    // Zero counts hide counters and accent class
    await wrapper.setProps({
      activeBindingsCount: 0,
      managedKeybindsCount: 0,
      totalScriptsNavCount: 0,
      doctorReport: null,
    })
    expect(wrapper.find('[data-testid="tab-btn-keybinds"] .nav-count').exists()).toBe(false)
    expect(wrapper.find('[data-testid="subtab-scripts"] .nav-count').exists()).toBe(false)
    expect(wrapper.find('[data-testid="tab-btn-doctor"] .nav-status-dot').exists()).toBe(false)

    wrapper.unmount()
  })

  it('renders autoexec footer status states and emits focus-launch-options / open-cfg-file', async () => {
    const wrapper = mountNavRail({
      autoexecMissingLaunch: false,
      autoexecExists: true,
      hasMalformedAutoexecBlock: false,
    })

    expect(wrapper.get('[data-testid="managed-bind-bar"]').text()).toContain('+exec 正常')
    expect(wrapper.find('[data-testid="managed-jump-launch"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="managed-malformed-banner"]').exists()).toBe(false)

    await wrapper.get('[data-testid="btn-open-autoexec-cfg"]').trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[0]).toEqual(['autoexec.cfg'])

    // Missing +exec launch flag and malformed autoexec block
    await wrapper.setProps({
      autoexecMissingLaunch: true,
      hasMalformedAutoexecBlock: true,
      autoexecExists: false,
    })

    await wrapper.get('[data-testid="managed-jump-launch"]').trigger('click')
    expect(wrapper.emitted('focus-launch-options')).toHaveLength(1)

    await wrapper.get('[data-testid="managed-malformed-banner"]').trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[1]).toEqual(['autoexec.cfg'])

    expect(wrapper.find('[data-testid="btn-open-autoexec-cfg"]').exists()).toBe(false)

    wrapper.unmount()
  })
})
