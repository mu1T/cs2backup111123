import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import LogDrawer from './LogDrawer.vue'
import type { LogEntry } from '../types'

const SAMPLE_LOGS: LogEntry[] = [
  {
    id: 1,
    timestamp: '20:30:00.000',
    level: 'info',
    message: '系统初始化完成',
  },
  {
    id: 2,
    timestamp: '20:31:05.120',
    level: 'success',
    category: 'crosshair',
    target: 'C:/cs2/game/csgo/cfg/autoexec.cfg',
    message: '已更新 autoexec.cfg：原位替换 1 项，追加 0 项，注释旧键 1 项',
    changes: [
      {
        kind: 'convar',
        action: 'replace',
        key: 'cl_crosshair_gap',
        old_value: '-3',
        new_value: '-1',
      },
      {
        kind: 'convar',
        action: 'comment',
        key: 'cl_crosshairscale',
        old_value: '1200',
        note: '已废弃（CS2 2026-09 删除）',
      },
    ],
  },
]

describe('LogDrawer', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('展开后展示结构化指令/键值明细并支持按指令过滤', async () => {
    localStorage.setItem('cs2_log_drawer_expanded', '1')
    const wrapper = mount(LogDrawer, {
      props: { logs: SAMPLE_LOGS },
    })

    expect(wrapper.text()).toContain('准星')
    expect(wrapper.text()).toContain('明细 2 项')

    // 点击展开明细
    await wrapper.find('.detail-toggle-btn').trigger('click')
    expect(wrapper.text()).toContain('cl_crosshair_gap')
    expect(wrapper.text()).toContain('-3')
    expect(wrapper.text()).toContain('-1')
    expect(wrapper.text()).toContain('cl_crosshairscale')

    // 切换到「配置变更」筛选并搜索具体指令
    const filterButtons = wrapper.findAll('.filter-tab')
    await filterButtons[1].trigger('click')
    expect(wrapper.findAll('.log-entry-block')).toHaveLength(1)

    await wrapper.find('.search-input').setValue('cl_crosshair_gap')
    expect(wrapper.findAll('.log-entry-block')).toHaveLength(1)

    await wrapper.find('.search-input').setValue('nonexistent_cvar')
    expect(wrapper.findAll('.log-entry-block')).toHaveLength(0)
  })

  it('新到达带明细的实时日志自动展开且复制包含指令前后值', async () => {
    localStorage.setItem('cs2_log_drawer_expanded', '1')
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, {
      clipboard: { writeText },
    })

    const wrapper = mount(LogDrawer, {
      props: { logs: [SAMPLE_LOGS[0]] },
    })

    await wrapper.setProps({ logs: [...SAMPLE_LOGS] })
    await nextTick()

    // 新进入的小规模明细自动展开
    expect(wrapper.text()).toContain('cl_crosshair_gap')

    await wrapper.find('.copy-btn').trigger('click')
    expect(writeText).toHaveBeenCalledTimes(1)
    const copied = writeText.mock.calls[0][0] as string
    expect(copied).toContain('[替换] cl_crosshair_gap: -3 -> -1')
    expect(copied).toContain('[注释] cl_crosshairscale: 1200')
  })

  it('筛选结果为 0 时禁用复制按钮且不会误复制全部未筛选日志', async () => {
    localStorage.setItem('cs2_log_drawer_expanded', '1')
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, {
      clipboard: { writeText },
    })

    const wrapper = mount(LogDrawer, {
      props: { logs: SAMPLE_LOGS },
    })

    await wrapper.find('.search-input').setValue('definitely_no_match_xyz')
    expect(wrapper.findAll('.log-entry-block')).toHaveLength(0)

    const copyBtn = wrapper.find('.copy-btn')
    expect(copyBtn.attributes('disabled')).toBeDefined()
    await copyBtn.trigger('click')
    expect(writeText).not.toHaveBeenCalled()
  })
})
