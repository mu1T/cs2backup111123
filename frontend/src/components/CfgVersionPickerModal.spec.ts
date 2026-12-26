import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import CfgVersionPickerModal from './CfgVersionPickerModal.vue'
import { resetEscapeStackForTesting } from '../utils/modalStack'

describe('CfgVersionPickerModal', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
  })

  it('无历史版本时禁用「确认还原」按钮并支持按 Esc 关闭', async () => {
    const wrapper = mount(CfgVersionPickerModal, {
      props: { visible: true, versions: [] },
      global: { stubs: { Teleport: true } },
    })

    const confirmBtn = wrapper.find('.picker-btn-primary')
    expect(confirmBtn.attributes('disabled')).toBeDefined()

    await confirmBtn.trigger('click')
    expect(wrapper.emitted('confirm')).toBeFalsy()

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toHaveLength(1)

    wrapper.unmount()
  })

  it('有历史版本时允许提交所选版本', async () => {
    const wrapper = mount(CfgVersionPickerModal, {
      props: { visible: true, versions: ['20261225_120000'] },
      global: { stubs: { Teleport: true } },
    })

    const confirmBtn = wrapper.find('.picker-btn-primary')
    expect(confirmBtn.attributes('disabled')).toBeUndefined()

    await confirmBtn.trigger('click')
    expect(wrapper.emitted('confirm')?.[0]).toEqual([''])

    wrapper.unmount()
  })
})
