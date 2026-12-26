import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent } from 'vue'

const h = vi.hoisted(() => ({
  getUserCFGFiles: vi.fn(async () => [
    { name: 'autoexec.cfg', size: 120, source: 'custom' },
    { name: 'cs2_video.txt', size: 512, source: 'valve' },
  ]),
  getGameCFGFiles: vi.fn(async () => []),
  readConfigFile: vi.fn(async (_accountId: string, relPath: string) => {
    if (relPath === 'autoexec.cfg') return 'echo old-autoexec\n'
    if (relPath === 'cs2_video.txt') return '"video.cfg"\n{\n}\n'
    return ''
  }),
  saveConfigFileText: vi.fn(async () => undefined),
  createConfigFile: vi.fn(async () => undefined),
}))

vi.mock('../utils/wails', () => ({
  getUserCFGFiles: h.getUserCFGFiles,
  getGameCFGFiles: h.getGameCFGFiles,
  readConfigFile: h.readConfigFile,
  saveConfigFileText: h.saveConfigFileText,
  createConfigFile: h.createConfigFile,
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

describe('TextEditorModal 文件切换未保存修改保护', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockClear())
  })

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
      'echo edited-autoexec\n'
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
