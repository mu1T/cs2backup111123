import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import BindingLogicCard from './BindingLogicCard.vue'
import type { BindingLogic } from '../types'

describe('BindingLogicCard.vue', () => {
  it('renders toggle value flow and convar description', () => {
    const logic: BindingLogic = {
      kind: 'toggle',
      summary: '循环切换 cl_radar_scale（0.4 → 0.85）',
      convar: 'cl_radar_scale',
      values: ['0.4', '0.85'],
      is_cyclic: true,
      steps: [
        { label: '状态 1', commands: ['cl_radar_scale 0.4'], next_target: '状态 2' },
        { label: '状态 2', commands: ['cl_radar_scale 0.85'], next_target: '状态 1' },
      ],
    }

    const wrapper = mount(BindingLogicCard, { props: { logic } })
    expect(wrapper.find('[data-testid="binding-logic-card-toggle"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('cl_radar_scale')
    expect(wrapper.text()).toContain('0.4')
    expect(wrapper.text()).toContain('0.85')
    expect(wrapper.text()).toContain('循环')
  })

  it('renders incrementvar bounds, step, and preview values', () => {
    const logic: BindingLogic = {
      kind: 'incrementvar',
      summary: '步进递增 volume（范围 0.2 ~ 0.6，步长 +0.2）',
      convar: 'volume',
      min: '0.2',
      max: '0.6',
      delta: '0.2',
      values: ['0.2', '0.4', '0.6'],
      is_cyclic: true,
      steps: [
        { label: '档位 1', commands: ['volume 0.2'], next_target: '档位 2' },
        { label: '档位 2', commands: ['volume 0.4'], next_target: '档位 3' },
        { label: '档位 3', commands: ['volume 0.6'], next_target: '档位 1' },
      ],
    }

    const wrapper = mount(BindingLogicCard, { props: { logic } })
    expect(wrapper.find('[data-testid="binding-logic-card-incrementvar"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('范围 0.2 ~ 0.6')
    expect(wrapper.text()).toContain('每次 0.2')
    expect(wrapper.text()).toContain('0.4')
  })

  it('renders paired +foo/-foo hold-release card and toggles raw alias definitions', async () => {
    const logic: BindingLogic = {
      kind: 'hold_release',
      summary: '按住/松开切换：+big_radar / -big_radar',
      hold_alias: '+big_radar',
      release_alias: '-big_radar',
      hold_body: 'cl_radar_scale 0.35',
      release_body: 'cl_radar_scale 0.7',
      is_cyclic: false,
      steps: [
        {
          label: '按下 (+big_radar)',
          alias_name: '+big_radar',
          commands: ['cl_radar_scale 0.35'],
          raw_body: 'cl_radar_scale 0.35',
        },
        {
          label: '松开 (-big_radar)',
          alias_name: '-big_radar',
          commands: ['cl_radar_scale 0.7'],
          raw_body: 'cl_radar_scale 0.7',
        },
      ],
    }

    const wrapper = mount(BindingLogicCard, { props: { logic } })
    expect(wrapper.text()).toContain('按住 / 松开')
    expect(wrapper.text()).toContain('+big_radar')
    expect(wrapper.text()).toContain('-big_radar')
    expect(wrapper.find('[data-testid="logic-raw-bodies"]').exists()).toBe(false)

    await wrapper.get('[data-testid="toggle-logic-raw"]').trigger('click')
    expect(wrapper.find('[data-testid="logic-raw-bodies"]').text()).toContain(
      'alias +big_radar "cl_radar_scale 0.35"',
    )
  })

  it('renders cyclic state_machine transitions and hides raw toggle in compact mode', () => {
    const logic: BindingLogic = {
      kind: 'state_machine',
      summary: '2 状态循环切换（ch_rifle → ch_nade → ↺）',
      dispatcher_name: 'ch_cycle',
      is_cyclic: true,
      steps: [
        {
          label: '状态 1',
          alias_name: 'ch_rifle',
          commands: ['cl_crosshair_length 3'],
          next_target: 'ch_nade',
          raw_body: 'cl_crosshair_length 3; alias ch_cycle ch_nade',
        },
        {
          label: '状态 2',
          alias_name: 'ch_nade',
          commands: ['cl_crosshair_length 1000'],
          next_target: 'ch_rifle',
          raw_body: 'cl_crosshair_length 1000; alias ch_cycle ch_rifle',
        },
      ],
    }

    const wrapper = mount(BindingLogicCard, { props: { logic, compact: true } })
    expect(wrapper.find('[data-testid="binding-logic-card-state_machine"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('多模式循环')
    expect(wrapper.text()).toContain('ch_rifle')
    expect(wrapper.text()).toContain('ch_nade')
    expect(wrapper.find('[data-testid="toggle-logic-raw"]').exists()).toBe(false)
  })
})
