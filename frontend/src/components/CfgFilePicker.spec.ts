import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import CfgFilePicker from './CfgFilePicker.vue'
import type { GameCFGFile } from '../types'

const file = (name: string, source: GameCFGFile['source'], size = 100): GameCFGFile => ({
  name,
  size,
  modified: new Date().toISOString(),
  ext: name.slice(name.lastIndexOf('.')),
  source,
  read_only: false,
})

const FILES: GameCFGFile[] = [
  file('autoexec.cfg', 'player', 9232),
  file('pwa.cfg', 'pwa', 53),
  file('f5eautoexec.cfg', 'fivee', 657),
  file('5e_bind.cfg', 'fivee', 412),
  file('gamemode_casual.cfg', 'valve', 4545),
]

const mountPicker = (props: Record<string, unknown> = {}) =>
  mount(CfgFilePicker, {
    props: { files: [], selected: [], ...props },
  })

describe('CfgFilePicker 来源统计', () => {
  it('按五个来源分类计数，5E 与第三方平台各自独立', () => {
    const wrapper = mountPicker({ files: FILES })
    const chips = wrapper.findAll('.source-chip').map((c) => c.text().replace(/\s+/g, ' '))
    expect(chips).toEqual([
      '自定义 1',
      '完美平台 1',
      '5E 平台 2',
      '第三方平台 0',
      '官方 1',
    ])
  })

  it('5E 文件的行内徽标显示为「5E 平台」而不是「第三方平台」', () => {
    const wrapper = mountPicker({ files: FILES })
    const row = wrapper.findAll('.picker-row').find((r) => r.text().includes('f5eautoexec.cfg'))
    expect(row).toBeTruthy()
    expect(row!.find('.row-source').text()).toBe('5E 平台')
  })
})

describe('CfgFilePicker 空状态', () => {
  it('未配置路径时提示去路径设置，而不是让用户检查路径', () => {
    const wrapper = mountPicker({ pathMissing: true })
    expect(wrapper.find('.picker-empty').text()).toContain('未检测到 CS2 安装目录，请先在路径设置中配置')
  })

  it('路径已配置但没有文件时提示检查安装路径', () => {
    const wrapper = mountPicker({ pathMissing: false })
    expect(wrapper.find('.picker-empty').text()).toContain('未扫描到配置文件')
  })
})

describe('CfgFilePicker 交互与禁用态', () => {
  it('没有勾选时「备份选中」不可点', () => {
    const wrapper = mountPicker({ files: FILES, selected: [] })
    expect(wrapper.find('.picker-submit').attributes('disabled')).toBeDefined()
  })

  it('勾选后「备份选中」可点，并显示已选数量', () => {
    const wrapper = mountPicker({ files: FILES, selected: ['autoexec.cfg'] })
    expect(wrapper.find('.picker-submit').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('.toggle-meta').text()).toContain('1')
  })

  it('点击行复选框抛出 toggle 事件并带上文件名', async () => {
    const wrapper = mountPicker({ files: FILES })
    await wrapper.findAll('.row-check')[0].trigger('change')
    expect(wrapper.emitted('toggle')?.[0]).toEqual(['autoexec.cfg'])
  })

  it('扫描中禁用批量操作按钮', () => {
    const wrapper = mountPicker({ files: FILES, scanning: true })
    const tools = wrapper.findAll('.tool-btn')
    expect(tools[0].attributes('disabled')).toBeDefined()
    expect(wrapper.find('.scanning-hint').exists()).toBe(true)
  })
})

describe('CfgFilePicker 递归子目录路径展示与勾选', () => {
  const NESTED_FILES: GameCFGFile[] = [
    file('autoexec.cfg', 'player', 9232),
    file('mycfg/nades.cfg', 'player', 640),
    file('a/b/c/deep.txt', 'player', 320),
    file('sub/pwa_userconfig123.cfg', 'pwa', 4500),
  ]

  it('子目录文件区分目录前缀与文件名，同时保持完整 POSIX 相对路径与 title', () => {
    const wrapper = mountPicker({ files: NESTED_FILES, selected: ['autoexec.cfg', 'mycfg/nades.cfg'] })
    const rows = wrapper.findAll('.picker-row')

    // 根目录平铺文件不渲染目录前缀
    expect(rows[0].find('.row-dir').exists()).toBe(false)
    expect(rows[0].find('.row-name').text()).toBe('autoexec.cfg')

    // 一级与三级子目录文件展示柔和目录前缀 + 完整 POSIX 相对路径
    expect(rows[1].find('.row-dir').text()).toBe('mycfg/')
    expect(rows[1].find('.row-base').text()).toBe('nades.cfg')
    expect(rows[1].find('.row-name').text()).toBe('mycfg/nades.cfg')
    expect(rows[1].find('.row-name').attributes('title')).toBe('mycfg/nades.cfg')

    expect(rows[2].find('.row-dir').text()).toBe('a/b/c/')
    expect(rows[2].find('.row-base').text()).toBe('deep.txt')
    expect(rows[2].find('.row-name').text()).toBe('a/b/c/deep.txt')
  })

  it('勾选子目录文件时抛出完整 POSIX 相对路径，来源统计同步计入子目录文件', async () => {
    const wrapper = mountPicker({ files: NESTED_FILES, selected: [] })
    const chips = wrapper.findAll('.source-chip').map((c) => c.text().replace(/\s+/g, ' '))
    expect(chips[0]).toBe('自定义 3')
    expect(chips[1]).toBe('完美平台 1')

    await wrapper.findAll('.row-check')[1].trigger('change')
    expect(wrapper.emitted('toggle')?.[0]).toEqual(['mycfg/nades.cfg'])
  })
})
