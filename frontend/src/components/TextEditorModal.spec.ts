import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { resetEscapeStackForTesting } from '../utils/modalStack'

const h = vi.hoisted(() => ({
  getUserCFGFiles: vi.fn(async (): Promise<Array<{ name: string; size: number; source: string; read_only: boolean }>> => [
    { name: 'autoexec.cfg', size: 120, source: 'custom', read_only: false },
    { name: 'cs2_video.txt', size: 512, source: 'valve', read_only: false },
  ]),
  getGameCFGFiles: vi.fn(async (): Promise<Array<{ name: string; size: number; source: string; read_only: boolean }>> => []),
  readConfigFile: vi.fn(async (_accountId: string, relPath: string): Promise<string> => {
    if (relPath === 'autoexec.cfg') return 'echo old-autoexec\n'
    if (relPath === 'cs2_video.txt') return '"video.cfg"\n{\n}\n'
    if (relPath === 'external_diff.cfg') return 'echo external\n'
    return ''
  }),
  getConfigFileReadOnly: vi.fn(async (_accountId: string, _relPath: string) => false),
  saveConfigFileText: vi.fn(async () => undefined),
  createConfigFile: vi.fn(async () => undefined),
  createPracticeCFG: vi.fn(async () => 'practice.cfg'),
  deleteConfigFile: vi.fn(async () => undefined),
  renameConfigFile: vi.fn(async () => 'renamed.cfg'),
  isCS2Running: vi.fn(async () => false),
}))

vi.mock('../utils/wails', () => ({
  getUserCFGFiles: h.getUserCFGFiles,
  getGameCFGFiles: h.getGameCFGFiles,
  readConfigFile: h.readConfigFile,
  getConfigFileReadOnly: h.getConfigFileReadOnly,
  saveConfigFileText: h.saveConfigFileText,
  createConfigFile: h.createConfigFile,
  createPracticeCFG: h.createPracticeCFG,
  deleteConfigFile: h.deleteConfigFile,
  renameConfigFile: h.renameConfigFile,
  isCS2Running: h.isCS2Running,
}))

import TextEditorModal from './TextEditorModal.vue'
import ConfirmModal from './ConfirmModal.vue'

const CfgCodeEditorStub = defineComponent({
  name: 'CfgCodeEditor',
  props: { modelValue: { type: String, default: '' } },
  emits: ['update:modelValue'],
  template:
    '<textarea class="mock-cfg-editor" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
})

const mountEditor = (props: Record<string, unknown> = {}) =>
  mount(TextEditorModal, {
    props: {
      visible: true,
      accountId: '123456',
      initialFile: 'autoexec.cfg',
      initialScope: 'user',
      ...props,
    },
    global: {
      stubs: {
        Teleport: true,
        CfgCodeEditor: CfgCodeEditorStub,
      },
    },
  })

describe('TextEditorModal', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    Object.values(h).forEach((fn) => fn.mockReset())
    h.getUserCFGFiles.mockResolvedValue([
      { name: 'autoexec.cfg', size: 120, source: 'custom', read_only: false },
      { name: 'cs2_video.txt', size: 512, source: 'valve', read_only: false },
    ])
    h.getGameCFGFiles.mockResolvedValue([])
    h.readConfigFile.mockImplementation(async (_accountId: string, relPath: string) => {
      if (relPath === 'autoexec.cfg') return 'echo old-autoexec\n'
      if (relPath === 'cs2_video.txt') return '"video.cfg"\n{\n}\n'
      if (relPath === 'external_diff.cfg') return 'echo external\n'
      return ''
    })
    h.getConfigFileReadOnly.mockResolvedValue(false)
    h.saveConfigFileText.mockResolvedValue(undefined)
    h.createConfigFile.mockResolvedValue(undefined)
    h.createPracticeCFG.mockResolvedValue('practice.cfg')
    h.deleteConfigFile.mockResolvedValue(undefined)
    h.renameConfigFile.mockResolvedValue('renamed.cfg')
    h.isCS2Running.mockResolvedValue(false)
  })

  describe('文件切换未保存修改保护', () => {
    it('有未保存修改时切换文件再点取消，不应改写当前目标文件，保存仍写回原文件', async () => {
      const wrapper = mountEditor()
      await flushPromises()

      expect(h.readConfigFile).toHaveBeenCalledWith('123456', 'autoexec.cfg')
      h.readConfigFile.mockClear()

      // Modify autoexec.cfg so editor becomes dirty
      const textarea = wrapper.find('.mock-cfg-editor')
      await textarea.setValue('echo edited-autoexec\n')

      // Attempt to switch file dropdown to cs2_video.txt
      const select = wrapper.find('select.preset-select')
      await select.setValue('cs2_video.txt')
      await flushPromises()

      // Unsaved changes confirmation modal should appear
      const confirmModal = wrapper.findComponent(ConfirmModal)
      expect(confirmModal.props('visible')).toBe(true)

      // User clicks Cancel ("继续编辑")
      confirmModal.vm.$emit('cancel')
      await flushPromises()

      expect(confirmModal.props('visible')).toBe(false)
      expect((select.element as HTMLSelectElement).value).toBe('autoexec.cfg')
      expect((textarea.element as HTMLTextAreaElement).value).toBe('echo edited-autoexec\n')
      expect(h.readConfigFile).not.toHaveBeenCalled()

      // User clicks Save ("保存修改") — MUST write to autoexec.cfg, never cs2_video.txt
      const saveBtn = wrapper.find('.footer-actions .btn-primary')
      await saveBtn.trigger('click')
      await flushPromises()

      expect(h.saveConfigFileText).toHaveBeenCalledTimes(1)
      expect(h.saveConfigFileText).toHaveBeenCalledWith(
        '123456',
        'autoexec.cfg',
        'echo edited-autoexec\n',
        false
      )

      wrapper.unmount()
    })

    it('有未保存修改时切换文件并确认放弃修改，正确切换到目标文件并载入内容', async () => {
      const wrapper = mountEditor()
      await flushPromises()
      h.readConfigFile.mockClear()

      const textarea = wrapper.find('.mock-cfg-editor')
      await textarea.setValue('echo dirty-draft\n')

      const select = wrapper.find('select.preset-select')
      await select.setValue('cs2_video.txt')
      await flushPromises()

      const confirmModal = wrapper.findComponent(ConfirmModal)
      expect(confirmModal.props('visible')).toBe(true)

      // User confirms discard ("放弃修改")
      confirmModal.vm.$emit('confirm')
      await flushPromises()

      expect(confirmModal.props('visible')).toBe(false)
      expect((select.element as HTMLSelectElement).value).toBe('cs2_video.txt')
      expect(h.readConfigFile).toHaveBeenCalledWith('123456', 'cs2_video.txt')
      expect((textarea.element as HTMLTextAreaElement).value).toBe('"video.cfg"\n{\n}\n')

      wrapper.unmount()
    })

    it('无未保存修改时切换文件，不弹确认框直接载入目标文件', async () => {
      const wrapper = mountEditor()
      await flushPromises()
      h.readConfigFile.mockClear()

      const select = wrapper.find('select.preset-select')
      await select.setValue('cs2_video.txt')
      await flushPromises()

      const confirmModal = wrapper.findComponent(ConfirmModal)
      expect(confirmModal.props('visible')).toBe(false)
      expect(h.readConfigFile).toHaveBeenCalledWith('123456', 'cs2_video.txt')
      expect((select.element as HTMLSelectElement).value).toBe('cs2_video.txt')

      wrapper.unmount()
    })
  })

  describe('只读检测与保存后恢复只读锁定 (#6-UI)', () => {
    it('加载外部/Diff 打开的只读文件时应查询 getConfigFileReadOnly 并默认勾选恢复只读锁定', async () => {
      h.getConfigFileReadOnly.mockResolvedValue(true)

      const wrapper = mountEditor({ initialFile: '730/local/cfg/external_diff.cfg' })
      await flushPromises()

      expect(h.getConfigFileReadOnly).toHaveBeenCalledWith('123456', 'external_diff.cfg')
      expect(wrapper.find('[data-testid="readonly-badge"]').exists()).toBe(true)
      const checkbox = wrapper.find('[data-testid="readonly-restore-checkbox"]')
      expect(checkbox.exists()).toBe(true)
      expect((checkbox.element as HTMLInputElement).checked).toBe(true)
      expect(wrapper.text()).toContain('保存后恢复只读')

      wrapper.unmount()
    })

    it('保持勾选恢复只读锁定时保存应传 restoreReadOnly=true，保留只读状态并提示已恢复只读锁定', async () => {
      h.getConfigFileReadOnly.mockResolvedValue(true)

      const wrapper = mountEditor({ initialFile: 'cs2_video.txt' })
      await flushPromises()

      await wrapper.find('.mock-cfg-editor').setValue('"video.cfg"\n{\n  "setting.defaultres" "1280"\n}\n')
      await wrapper.find('.footer-actions .btn-primary').trigger('click')
      await flushPromises()

      expect(h.saveConfigFileText).toHaveBeenCalledWith(
        '123456',
        'cs2_video.txt',
        '"video.cfg"\n{\n  "setting.defaultres" "1280"\n}\n',
        true
      )
      expect(wrapper.find('.toast-banner').text()).toContain('恢复只读锁定')
      expect(wrapper.find('[data-testid="readonly-badge"]').exists()).toBe(true)
      const checkbox = wrapper.find('[data-testid="readonly-restore-checkbox"]')
      expect(checkbox.exists()).toBe(true)
      expect((checkbox.element as HTMLInputElement).checked).toBe(true)
      expect(wrapper.emitted('saved')).toEqual([['cs2_video.txt']])

      wrapper.unmount()
    })

    it('取消勾选恢复只读锁定时保存应传 restoreReadOnly=false，清除本地只读状态并提示已解除只读锁定', async () => {
      h.getUserCFGFiles.mockResolvedValue([
        { name: 'autoexec.cfg', size: 120, source: 'custom', read_only: false },
        { name: 'cs2_video.txt', size: 512, source: 'valve', read_only: true },
      ])
      h.getConfigFileReadOnly.mockResolvedValue(true)

      const wrapper = mountEditor({ initialFile: 'cs2_video.txt' })
      await flushPromises()

      const checkbox = wrapper.find('[data-testid="readonly-restore-checkbox"]')
      await checkbox.setValue(false)
      await wrapper.find('.mock-cfg-editor').setValue('"video.cfg"\n{\n  "setting.defaultres" "1920"\n}\n')
      await wrapper.find('.footer-actions .btn-primary').trigger('click')
      await flushPromises()

      expect(h.saveConfigFileText).toHaveBeenCalledWith(
        '123456',
        'cs2_video.txt',
        '"video.cfg"\n{\n  "setting.defaultres" "1920"\n}\n',
        false
      )
      expect(wrapper.find('.toast-banner').text()).toContain('解除只读锁定')
      expect(wrapper.find('[data-testid="readonly-badge"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="readonly-restore-checkbox"]').exists()).toBe(false)

      // 确认 availableFiles 内该条目的 read_only 也已更新为 false
      const videoOption = wrapper.find('select.preset-select option[value="cs2_video.txt"]')
      expect(videoOption.text()).not.toContain('只读')

      wrapper.unmount()
    })

    it('非只读文件不显示恢复只读勾选框，保存时传 restoreReadOnly=false', async () => {
      h.getConfigFileReadOnly.mockResolvedValue(false)

      const wrapper = mountEditor({ initialFile: 'autoexec.cfg' })
      await flushPromises()

      expect(wrapper.find('[data-testid="readonly-badge"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="readonly-restore-checkbox"]').exists()).toBe(false)

      await wrapper.find('.mock-cfg-editor').setValue('echo updated\n')
      await wrapper.find('.footer-actions .btn-primary').trigger('click')
      await flushPromises()

      expect(h.saveConfigFileText).toHaveBeenCalledWith('123456', 'autoexec.cfg', 'echo updated\n', false)

      wrapper.unmount()
    })

    it('getConfigFileReadOnly 调用失败时降级回退到 fileEntry.read_only ?? false', async () => {
      h.getUserCFGFiles.mockResolvedValue([
        { name: 'autoexec.cfg', size: 120, source: 'custom', read_only: false },
        { name: 'cs2_video.txt', size: 512, source: 'valve', read_only: true },
      ])
      h.getConfigFileReadOnly.mockRejectedValue(new Error('backend unavailable'))

      const wrapper = mountEditor({ initialFile: 'cs2_video.txt' })
      await flushPromises()

      const checkbox = wrapper.find('[data-testid="readonly-restore-checkbox"]')
      expect(checkbox.exists()).toBe(true)
      expect((checkbox.element as HTMLInputElement).checked).toBe(true)

      // 切到 read_only=false 的 autoexec.cfg，同样失败时回退 false
      await wrapper.find('select.preset-select').setValue('autoexec.cfg')
      await flushPromises()

      expect(wrapper.find('[data-testid="readonly-restore-checkbox"]').exists()).toBe(false)

      wrapper.unmount()
    })

    it('切换文件时重新查询只读状态并将只读文件的复选框重置为默认勾选', async () => {
      h.getConfigFileReadOnly.mockImplementation(async (_acc, relPath) => relPath === 'cs2_video.txt')

      const wrapper = mountEditor({ initialFile: 'cs2_video.txt' })
      await flushPromises()

      const checkbox = wrapper.find('[data-testid="readonly-restore-checkbox"]')
      expect((checkbox.element as HTMLInputElement).checked).toBe(true)
      await checkbox.setValue(false)
      expect((checkbox.element as HTMLInputElement).checked).toBe(false)

      // 切到可写文件 autoexec.cfg
      const select = wrapper.find('select.preset-select')
      await select.setValue('autoexec.cfg')
      await flushPromises()
      expect(wrapper.find('[data-testid="readonly-restore-checkbox"]').exists()).toBe(false)

      // 再切回只读文件 cs2_video.txt，应重新默认勾选
      await select.setValue('cs2_video.txt')
      await flushPromises()
      const checkboxAgain = wrapper.find('[data-testid="readonly-restore-checkbox"]')
      expect(checkboxAgain.exists()).toBe(true)
      expect((checkboxAgain.element as HTMLInputElement).checked).toBe(true)

      wrapper.unmount()
    })
  })

  describe('CS2 运行中非阻塞保存守卫 (#2-editor)', () => {
    it('CS2 正在运行时点击保存弹警告确认框：取消中止写入，确认后执行保存', async () => {
      h.isCS2Running.mockResolvedValue(true)

      const wrapper = mountEditor({ initialFile: 'autoexec.cfg' })
      await flushPromises()

      await wrapper.find('.mock-cfg-editor').setValue('echo while-playing\n')

      // 第一次保存 -> 弹警告框 -> 点取消
      await wrapper.find('.footer-actions .btn-primary').trigger('click')
      await flushPromises()

      const confirmModal = wrapper.findComponent(ConfirmModal)
      expect(confirmModal.props('visible')).toBe(true)
      expect(confirmModal.props('title')).toContain('CS2 正在运行')
      expect(confirmModal.props('detail')).toContain('覆盖')
      expect(h.saveConfigFileText).not.toHaveBeenCalled()

      await wrapper.find('.confirm-modal-box .btn-cancel').trigger('click')
      await flushPromises()

      expect(confirmModal.props('visible')).toBe(false)
      expect(h.saveConfigFileText).not.toHaveBeenCalled()
      expect(wrapper.find('.dirty-badge').exists()).toBe(true)

      // 第二次保存 -> 弹警告框 -> 点确认继续
      await wrapper.find('.footer-actions .btn-primary').trigger('click')
      await flushPromises()
      expect(confirmModal.props('visible')).toBe(true)

      await wrapper.find('.confirm-modal-box .btn-primary').trigger('click')
      await flushPromises()

      expect(confirmModal.props('visible')).toBe(false)
      expect(h.saveConfigFileText).toHaveBeenCalledTimes(1)
      expect(h.saveConfigFileText).toHaveBeenCalledWith('123456', 'autoexec.cfg', 'echo while-playing\n', false)
      expect(wrapper.emitted('saved')).toEqual([['autoexec.cfg']])

      wrapper.unmount()
    })

    it('CS2 运行警告确认框打开时按 Escape 仅关闭确认框（LIFO），不关闭编辑器且不写入', async () => {
      h.isCS2Running.mockResolvedValue(true)

      const wrapper = mountEditor({ initialFile: 'autoexec.cfg' })
      await flushPromises()

      await wrapper.find('.mock-cfg-editor').setValue('echo esc-test\n')
      await wrapper.find('.footer-actions .btn-primary').trigger('click')
      await flushPromises()

      const confirmModal = wrapper.findComponent(ConfirmModal)
      expect(confirmModal.props('visible')).toBe(true)

      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()

      expect(confirmModal.props('visible')).toBe(false)
      expect(wrapper.emitted('close')).toBeFalsy()
      expect(h.saveConfigFileText).not.toHaveBeenCalled()

      wrapper.unmount()
    })

    it('CS2 未运行时保存不弹确认框直接写入', async () => {
      h.isCS2Running.mockResolvedValue(false)

      const wrapper = mountEditor({ initialFile: 'autoexec.cfg' })
      await flushPromises()

      await wrapper.find('.mock-cfg-editor').setValue('echo normal-save\n')
      await wrapper.find('.footer-actions .btn-primary').trigger('click')
      await flushPromises()

      const confirmModal = wrapper.findComponent(ConfirmModal)
      expect(confirmModal.props('visible')).toBe(false)
      expect(h.saveConfigFileText).toHaveBeenCalledTimes(1)
      expect(h.saveConfigFileText).toHaveBeenCalledWith('123456', 'autoexec.cfg', 'echo normal-save\n', false)

      wrapper.unmount()
    })
  })

  describe('Game CFG 子目录文件打开、切换与保存', () => {
    it('支持在 game 作用域打开与保存子目录 .cfg 文件并完整显示 POSIX 相对路径', async () => {
      h.getGameCFGFiles.mockResolvedValue([
        { name: 'autoexec.cfg', size: 120, source: 'player', read_only: false },
        { name: 'mycfg/nades.cfg', size: 256, source: 'player', read_only: false },
        { name: 'a/b/c/deep.cfg', size: 64, source: 'player', read_only: false },
      ])
      h.readConfigFile.mockImplementation(async (_accountId: string, relPath: string) => {
        if (relPath === 'mycfg/nades.cfg') return 'sv_cheats 1\n'
        if (relPath === 'a/b/c/deep.cfg') return 'echo deep\n'
        if (relPath === 'autoexec.cfg') return 'echo root\n'
        return ''
      })

      const wrapper = mountEditor({
        accountId: '123456',
        initialScope: 'game',
        initialFile: 'game/csgo/cfg/mycfg/nades.cfg',
      })
      await flushPromises()

      expect(h.readConfigFile).toHaveBeenCalledWith('game_cfg', 'mycfg/nades.cfg')
      const pathBadge = wrapper.find('.file-path-badge')
      expect(pathBadge.text()).toBe('mycfg/nades.cfg')
      expect(pathBadge.attributes('title')).toBe('mycfg/nades.cfg')

      const select = wrapper.find('select.preset-select')
      expect((select.element as HTMLSelectElement).value).toBe('mycfg/nades.cfg')
      expect(select.attributes('title')).toBe('mycfg/nades.cfg')

      // 编辑并保存子目录文件
      await wrapper.find('.mock-cfg-editor').setValue('sv_cheats 1\nsv_infinite_ammo 1\n')
      await wrapper.find('.footer-actions .btn-primary').trigger('click')
      await flushPromises()

      expect(h.saveConfigFileText).toHaveBeenCalledWith(
        'game_cfg',
        'mycfg/nades.cfg',
        'sv_cheats 1\nsv_infinite_ammo 1\n',
        false
      )
      expect(wrapper.emitted('saved')).toEqual([['mycfg/nades.cfg']])

      // 切换到三级子目录文件与根目录平铺文件
      await select.setValue('a/b/c/deep.cfg')
      await flushPromises()
      expect(h.readConfigFile).toHaveBeenCalledWith('game_cfg', 'a/b/c/deep.cfg')
      expect((wrapper.find('.mock-cfg-editor').element as HTMLTextAreaElement).value).toBe('echo deep\n')

      await select.setValue('autoexec.cfg')
      await flushPromises()
      expect(h.readConfigFile).toHaveBeenCalledWith('game_cfg', 'autoexec.cfg')
      expect((wrapper.find('.mock-cfg-editor').element as HTMLTextAreaElement).value).toBe('echo root\n')

      wrapper.unmount()
    })

    it('支持一键生成跑图模板 practice.cfg，以及对自定义 CFG 重命名和留底删除（核心文件隐藏删除/重命名）', async () => {
      h.getGameCFGFiles.mockResolvedValue([
        { name: 'practice.cfg', size: 320, source: 'player', read_only: false },
        { name: 'gamemode_competitive.cfg', size: 800, source: 'valve', read_only: false },
      ])
      h.readConfigFile.mockImplementation(async (_acc: string, rel: string) => {
        if (rel === 'practice.cfg') return 'sv_cheats 1\n'
        if (rel === 'my_prac.cfg') return 'sv_cheats 1\n'
        return '// official\n'
      })
      h.renameConfigFile.mockResolvedValue('my_prac.cfg')

      // 1. User core file cs2_video.txt hides rename/delete buttons
      const wrapper = mountEditor({ initialFile: 'cs2_video.txt', initialScope: 'user' })
      await flushPromises()
      expect(wrapper.find('[data-testid="btn-rename-cfg"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="btn-delete-cfg"]').exists()).toBe(false)

      // 2. Click 「跑图模板」 creates practice.cfg in game_cfg scope and opens it
      await wrapper.get('[data-testid="btn-create-practice-cfg"]').trigger('click')
      await flushPromises()
      expect(h.createPracticeCFG).toHaveBeenCalledWith('game_cfg')
      expect(wrapper.find('[data-testid="btn-rename-cfg"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="btn-delete-cfg"]').exists()).toBe(true)

      // 3. Rename custom file via ConfirmModal prompt
      await wrapper.get('[data-testid="btn-rename-cfg"]').trigger('click')
      await flushPromises()
      const confirmModal = wrapper.findComponent(ConfirmModal)
      expect(confirmModal.props('visible')).toBe(true)
      confirmModal.vm.$emit('confirm', 'my_prac')
      await flushPromises()
      expect(h.renameConfigFile).toHaveBeenCalledWith('game_cfg', 'practice.cfg', 'my_prac')

      // 4. Delete custom file via ConfirmModal danger confirm
      await wrapper.get('[data-testid="btn-delete-cfg"]').trigger('click')
      await flushPromises()
      confirmModal.vm.$emit('confirm')
      await flushPromises()
      expect(h.deleteConfigFile).toHaveBeenCalledWith('game_cfg', 'my_prac.cfg')

      wrapper.unmount()
    })
  })
})
