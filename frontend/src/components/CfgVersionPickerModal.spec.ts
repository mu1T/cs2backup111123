import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import CfgVersionPickerModal from './CfgVersionPickerModal.vue'
import { resetEscapeStackForTesting } from '../utils/modalStack'
import type { UserCardInfo } from '../types'

const sampleRemoteBackups: UserCardInfo[] = [
  {
    account_id: 'remote_20261224_183000',
    steam64: '',
    username: 'ProPlayer (队友电脑)',
    is_recent: false,
    avatar_url: '',
    notes: '来源设备: 队友电脑 (下载时间: 2026-12-24 18:30:00)',
  },
  {
    account_id: 'remote_20261220_090000',
    steam64: '',
    username: '导入配置包',
    is_recent: false,
    avatar_url: '',
    notes: '',
  },
]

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

  it('remote_* 版本展示友好来源标签而非原始 ID，并可选择提交', async () => {
    const wrapper = mount(CfgVersionPickerModal, {
      props: {
        visible: true,
        versions: ['20261225_120000', 'remote_20261224_183000'],
        remoteBackups: sampleRemoteBackups,
      },
      global: { stubs: { Teleport: true } },
    })

    const text = wrapper.text()
    expect(text).toContain('20261225_120000')
    expect(text).toContain('ProPlayer (队友电脑)')
    expect(text).toContain('来源设备: 队友电脑 (下载时间: 2026-12-24 18:30:00)')
    expect(text).not.toContain('remote_20261224_183000')

    const remoteRadio = wrapper.find('input[type="radio"][value="remote_20261224_183000"]')
    await remoteRadio.setValue(true)
    await wrapper.find('.picker-btn-primary').trigger('click')

    expect(wrapper.emitted('confirm')?.[0]).toEqual(['remote_20261224_183000'])
    wrapper.unmount()
  })

  it('未匹配到 remoteBackups 元数据时对 remote_* 版本使用可读时间兜底标签', async () => {
    const wrapper = mount(CfgVersionPickerModal, {
      props: {
        visible: true,
        versions: ['remote_20261224_183000'],
        remoteBackups: [],
      },
      global: { stubs: { Teleport: true } },
    })

    const text = wrapper.text()
    expect(text).toContain('远程备份 2026/12/24 18:30')
    expect(text).not.toContain('remote_20261224_183000')
    wrapper.unmount()
  })

  it('仅存在 remote_* 版本时默认选中 versions[0]、启用确认按钮且不显示无意义的「最新一次备份」', async () => {
    const wrapper = mount(CfgVersionPickerModal, {
      props: {
        visible: true,
        versions: ['remote_20261224_183000', 'remote_20261220_090000'],
        remoteBackups: sampleRemoteBackups,
      },
      global: { stubs: { Teleport: true } },
    })

    expect(wrapper.find('input[type="radio"][value=""]').exists()).toBe(false)
    const firstRemote = wrapper.find('input[type="radio"][value="remote_20261224_183000"]')
    expect((firstRemote.element as HTMLInputElement).checked).toBe(true)

    const confirmBtn = wrapper.find('.picker-btn-primary')
    expect(confirmBtn.attributes('disabled')).toBeUndefined()

    await confirmBtn.trigger('click')
    expect(wrapper.emitted('confirm')?.[0]).toEqual(['remote_20261224_183000'])
    wrapper.unmount()
  })

  it('在仅远程版本与含本地版本之间重新打开时正确重置默认选项', async () => {
    const wrapper = mount(CfgVersionPickerModal, {
      props: {
        visible: false,
        versions: ['remote_20261224_183000'],
        remoteBackups: sampleRemoteBackups,
      },
      global: { stubs: { Teleport: true } },
    })

    await wrapper.setProps({ visible: true })
    await wrapper.find('.picker-btn-primary').trigger('click')
    expect(wrapper.emitted('confirm')?.[0]).toEqual(['remote_20261224_183000'])

    await wrapper.setProps({ visible: false })
    await wrapper.setProps({
      visible: true,
      versions: ['20261225_120000', 'remote_20261224_183000'],
    })
    await wrapper.find('.picker-btn-primary').trigger('click')
    expect(wrapper.emitted('confirm')?.[1]).toEqual([''])

    wrapper.unmount()
  })
})
