import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import TextEditorToolbar from './TextEditorToolbar.vue'
import type { GameCFGFile } from '../../types'

const sampleFiles: GameCFGFile[] = [
  {
    name: 'autoexec.cfg',
    size: 512,
    modified: '2026-04-01T10:00:00Z',
    ext: '.cfg',
    source: 'player',
    read_only: false,
  },
  {
    name: 'cs2_video.txt',
    size: 2048,
    modified: '2026-04-01T11:00:00Z',
    ext: '.txt',
    source: 'valve',
    read_only: true,
  },
]

interface ToolbarProps {
  currentScope: 'user' | 'game'
  selectedPresetPath: string
  availableFiles: GameCFGFile[]
  filesLoading: boolean
  filesError: string
  creatingFile: boolean
  managingFile: boolean
  canManageCurrentFile: boolean
  newFileOpen: boolean
  newFileName: string
  newFileError: string
  newFileHint: string
  newFilePreview: string
}

function mountToolbar(overrides: Partial<ToolbarProps> = {}) {
  return mount(TextEditorToolbar, {
    props: {
      currentScope: 'user',
      selectedPresetPath: 'autoexec.cfg',
      availableFiles: sampleFiles,
      filesLoading: false,
      filesError: '',
      creatingFile: false,
      managingFile: false,
      canManageCurrentFile: false,
      newFileOpen: false,
      newFileName: '',
      newFileError: '',
      newFileHint: '',
      newFilePreview: '',
      ...overrides,
    },
  })
}

describe('TextEditorToolbar.vue', () => {
  it('renders scope segmented control and emits switchScope for user and game scopes', async () => {
    const wrapper = mountToolbar({ currentScope: 'user' })
    const scopeBtns = wrapper.findAll('.scope-btn')
    expect(scopeBtns).toHaveLength(2)
    expect(scopeBtns[0].classes()).toContain('active')
    expect(scopeBtns[1].classes()).not.toContain('active')
    expect(wrapper.get('.file-new-btn').attributes('title')).toContain('730/local/cfg')

    await scopeBtns[1].trigger('click')
    expect(wrapper.emitted('switchScope')?.[0]).toEqual(['game'])

    await wrapper.setProps({ currentScope: 'game' })
    expect(scopeBtns[1].classes()).toContain('active')
    expect(wrapper.get('.file-new-btn').attributes('title')).toContain('game/csgo/cfg')

    await scopeBtns[0].trigger('click')
    expect(wrapper.emitted('switchScope')?.[1]).toEqual(['user'])

    wrapper.unmount()
  })

  it('renders available files with sizes and readonly tags, loading/empty/error states, and presetChange', async () => {
    const wrapper = mountToolbar()

    const options = wrapper.findAll('select.preset-select option')
    expect(options).toHaveLength(2)
    expect(options[0].text()).toContain('autoexec.cfg')
    expect(options[0].text()).toContain('512 B')
    expect(options[0].text()).not.toContain('[只读]')

    expect(options[1].text()).toContain('cs2_video.txt')
    expect(options[1].text()).toContain('2 KB')
    expect(options[1].text()).toContain('[只读]')
    expect(wrapper.get('.file-count').text()).toBe('2 个文件')

    await wrapper.get('select.preset-select').setValue('cs2_video.txt')
    expect(wrapper.emitted('presetChange')).toHaveLength(1)

    // Loading empty state
    await wrapper.setProps({ availableFiles: [], filesLoading: true, filesError: '读取目录失败' })
    expect(wrapper.get('select.preset-select').attributes('disabled')).toBeDefined()
    expect(wrapper.get('select.preset-select option').text()).toBe('正在扫描...')
    expect(wrapper.get('.file-refresh-btn').attributes('disabled')).toBeDefined()
    expect(wrapper.get('.files-error-bar').text()).toContain('读取目录失败')

    // Idle empty state
    await wrapper.setProps({ filesLoading: false, filesError: '' })
    expect(wrapper.get('select.preset-select option').text()).toBe('未扫描到配置文件')
    expect(wrapper.get('.file-count').text()).toBe('0 个文件')
    expect(wrapper.find('.files-error-bar').exists()).toBe(false)

    wrapper.unmount()
  })

  it('emits refresh, openNewFile, createPracticeTemplate, and conditional rename/delete actions', async () => {
    const wrapper = mountToolbar({ canManageCurrentFile: false })

    expect(wrapper.find('[data-testid="btn-rename-cfg"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="btn-delete-cfg"]').exists()).toBe(false)

    await wrapper.get('.file-refresh-btn').trigger('click')
    expect(wrapper.emitted('refreshFiles')).toHaveLength(1)

    await wrapper.get('.file-new-btn').trigger('click')
    expect(wrapper.emitted('openNewFile')).toHaveLength(1)

    await wrapper.get('[data-testid="btn-create-practice-cfg"]').trigger('click')
    expect(wrapper.emitted('createPracticeTemplate')).toHaveLength(1)

    // Enable file management actions
    await wrapper.setProps({ canManageCurrentFile: true })
    await wrapper.get('[data-testid="btn-rename-cfg"]').trigger('click')
    expect(wrapper.emitted('renameCurrentFile')).toHaveLength(1)

    await wrapper.get('[data-testid="btn-delete-cfg"]').trigger('click')
    expect(wrapper.emitted('deleteCurrentFile')).toHaveLength(1)

    // Busy managingFile disables file management & creation controls
    await wrapper.setProps({ managingFile: true })
    expect(wrapper.get('[data-testid="btn-rename-cfg"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="btn-delete-cfg"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('.file-new-btn').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="btn-create-practice-cfg"]').attributes('disabled')).toBeDefined()

    wrapper.unmount()
  })

  it('handles new-file popover focus, preview, validation hints/errors, keyboard shortcuts, and submission', async () => {
    const wrapper = mount(TextEditorToolbar, {
      attachTo: document.body,
      props: {
        currentScope: 'game',
        selectedPresetPath: 'autoexec.cfg',
        availableFiles: sampleFiles,
        filesLoading: false,
        filesError: '',
        creatingFile: false,
        managingFile: false,
        canManageCurrentFile: false,
        newFileOpen: false,
        newFileName: '',
        newFileError: '',
        newFileHint: '',
        newFilePreview: '',
      },
    })

    expect(wrapper.find('.new-file-pop').exists()).toBe(false)

    // Opening popover focuses input and displays scope target directory
    await wrapper.setProps({ newFileOpen: true })
    await nextTick()
    const input = wrapper.get('.new-file-input')
    expect(document.activeElement).toBe(input.element)
    expect(wrapper.get('.new-file-title').text()).toContain('game/csgo/cfg')

    // Submit disabled when filename is empty
    const submitBtn = wrapper.get('.new-file-actions .btn-primary')
    expect(submitBtn.attributes('disabled')).toBeDefined()

    // Typing emits update:newFileName
    await input.setValue('warmup')
    expect(wrapper.emitted('update:newFileName')?.[0]).toEqual(['warmup'])

    // Preview shown and submit enabled when valid
    await wrapper.setProps({ newFileName: 'warmup', newFilePreview: 'warmup.cfg' })
    expect(wrapper.get('.new-file-tip').text()).toContain('将创建 warmup.cfg')
    expect(submitBtn.attributes('disabled')).toBeUndefined()

    // Enter and click submit
    await input.trigger('keydown.enter')
    await submitBtn.trigger('click')
    expect(wrapper.emitted('submitNewFile')).toHaveLength(2)

    // Validation hint disables submit; error takes precedence in message display
    await wrapper.setProps({ newFileHint: '文件名不能包含路径分隔符' })
    expect(wrapper.get('.new-file-error').text()).toBe('文件名不能包含路径分隔符')
    expect(submitBtn.attributes('disabled')).toBeDefined()

    await wrapper.setProps({ newFileError: '同名文件已存在', newFileHint: '' })
    expect(wrapper.get('.new-file-error').text()).toBe('同名文件已存在')

    // Creating state disables submit and shows progress text
    await wrapper.setProps({ newFileError: '', creatingFile: true })
    expect(submitBtn.attributes('disabled')).toBeDefined()
    expect(submitBtn.text()).toBe('创建中…')

    // Escape and Cancel emit closeNewFile
    await wrapper.get('.new-file-pop').trigger('keydown.esc')
    await wrapper.get('.new-file-actions .btn-secondary').trigger('click')
    expect(wrapper.emitted('closeNewFile')).toHaveLength(2)

    wrapper.unmount()
  })
})
