import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import type {
  ExternalCFGApplyRequest,
  ExternalCFGApplyResult,
  ExternalCFGFileLoadResult,
  ExternalCFGImportItem,
  ExternalCFGImportPreview,
  ExternalCFGStrippedItem,
} from '../types'
import { resetEscapeStackForTesting } from '../utils/modalStack'
import { resetFocusTrapStackForTesting } from '../utils/a11y'
import { isHibernationBlocked, resetHibernationLocks } from '../utils/hibernation'

const h = vi.hoisted(() => ({
  pickExternalCFGFile: vi.fn<() => Promise<ExternalCFGFileLoadResult>>(),
  previewExternalCFGImport: vi.fn<
    (rawText: string, selectedIDs?: string[], useSelection?: boolean) => Promise<ExternalCFGImportPreview>
  >(),
  applyExternalCFGImport: vi.fn<(req: ExternalCFGApplyRequest) => Promise<ExternalCFGApplyResult>>(),
}))

vi.mock('../utils/wails', () => ({
  pickExternalCFGFile: () => h.pickExternalCFGFile(),
  previewExternalCFGImport: (rawText: string, selectedIDs?: string[], useSelection?: boolean) =>
    h.previewExternalCFGImport(rawText, selectedIDs, useSelection),
  applyExternalCFGImport: (req: ExternalCFGApplyRequest) => h.applyExternalCFGImport(req),
}))

import CfgImportModal from './CfgImportModal.vue'

const SAMPLE_ITEMS: ExternalCFGImportItem[] = [
  {
    id: 'crosshair:crosshair_code:1',
    category: 'crosshair',
    category_label: '准星',
    kind: 'sharecode',
    key: 'crosshair_code',
    label: '准星分享码',
    value: 'CSGO-aBcDe-fGhIj-kLmNo-pQrSt-uVwXy',
    command: 'apply_crosshair_code CSGO-aBcDe-fGhIj-kLmNo-pQrSt-uVwXy',
    raw_line: 'apply_crosshair_code CSGO-aBcDe-fGhIj-kLmNo-pQrSt-uVwXy',
    line: 1,
    selected: true,
    share_code: 'CSGO-aBcDe-fGhIj-kLmNo-pQrSt-uVwXy',
  },
  {
    id: 'viewmodel:viewmodel_fov:2',
    category: 'viewmodel',
    category_label: '持枪视角',
    kind: 'convar',
    key: 'viewmodel_fov',
    label: '持枪视野',
    value: '68',
    command: 'viewmodel_fov 68',
    raw_line: 'viewmodel_fov 68',
    line: 2,
    selected: true,
  },
  {
    id: 'sensitivity:sensitivity:3',
    category: 'sensitivity',
    category_label: '灵敏度',
    kind: 'convar',
    key: 'sensitivity',
    label: '鼠标灵敏度',
    value: '1.25',
    command: 'sensitivity 1.25',
    raw_line: 'sensitivity 1.25',
    line: 3,
    selected: true,
  },
  {
    id: 'keybinds:mwheeldown:4',
    category: 'keybinds',
    category_label: '按键绑定',
    kind: 'keybind',
    key: 'mwheeldown',
    label: '滚轮下跳',
    value: '+jump',
    command: 'bind "mwheeldown" "+jump"',
    raw_line: 'bind "mwheeldown" "+jump"',
    line: 4,
    selected: true,
  },
]

const SAMPLE_STRIPPED: ExternalCFGStrippedItem[] = [
  {
    category: 'destructive',
    category_label: '破坏性/会话/外部调用',
    command: 'unbindall',
    raw_line: 'unbindall',
    line: 5,
    reason: '会清空全部现有按键绑定，已拦截',
  },
  {
    category: 'cheat',
    category_label: '作弊/服务端参数',
    command: 'sv_cheats',
    raw_line: 'sv_cheats 1',
    line: 6,
    reason: '作弊或服务端指令，不支持导入',
  },
  {
    category: 'removed_csgo',
    category_label: 'CS2 已移除旧指令',
    command: 'cl_righthand',
    raw_line: 'cl_righthand 0',
    line: 7,
    reason: 'CS2 已移除，请改用 cl_prefer_lefthanded',
  },
]

function buildPreview(
  opts: {
    selectedIDs?: string[]
    useSelection?: boolean
    items?: ExternalCFGImportItem[]
    stripped?: ExternalCFGStrippedItem[]
    cs2Running?: boolean
    detectedShareCode?: string
    autoexecExists?: boolean
  } = {}
): ExternalCFGImportPreview {
  const baseItems = opts.items ?? SAMPLE_ITEMS
  const useSelection = opts.useSelection ?? false
  const selSet = new Set(opts.selectedIDs ?? [])
  const items = baseItems.map((it) => ({
    ...it,
    selected: useSelection ? selSet.has(it.id) : true,
  }))
  const stripped = opts.stripped ?? SAMPLE_STRIPPED

  const catOrder = ['crosshair', 'viewmodel', 'radar', 'sensitivity', 'keybinds', 'scripts', 'other_convars']
  const categories = catOrder
    .map((cat) => {
      const group = items.filter((it) => it.category === cat)
      if (group.length === 0) return null
      return {
        category: cat,
        label: group[0].category_label,
        total_count: group.length,
        selected_count: group.filter((it) => it.selected).length,
      }
    })
    .filter((c): c is NonNullable<typeof c> => c !== null)

  const selectedItems = items.filter((it) => it.selected)
  const beforeText = '// existing user line'
  const afterText =
    selectedItems.length > 0
      ? `${beforeText}\n${selectedItems.map((it) => it.command).join('\n')}`
      : beforeText

  return {
    items,
    stripped_items: stripped,
    categories,
    detected_share_code:
      opts.detectedShareCode !== undefined
        ? opts.detectedShareCode
        : 'CSGO-aBcDe-fGhIj-kLmNo-pQrSt-uVwXy',
    autoexec_path: 'C:\\Steam\\game\\csgo\\cfg\\autoexec.cfg',
    autoexec_exists: opts.autoexecExists ?? true,
    before_text: beforeText,
    after_text: afterText,
    diff: {
      lines: [
        { type: 'same', old_line_num: 1, new_line_num: 1, content: '// existing user line' },
        ...selectedItems.map((it, i) => ({
          type: 'add' as const,
          old_line_num: 0,
          new_line_num: i + 2,
          content: it.command,
        })),
      ],
      add_count: selectedItems.length,
      del_count: 0,
      mod_count: 0,
    },
    selected_count: selectedItems.length,
    total_safe_count: items.length,
    stripped_count: stripped.length,
    has_changes: selectedItems.length > 0,
    cs2_running: opts.cs2Running ?? false,
    warnings: [],
  }
}

const mountModal = (visible = true) =>
  mount(CfgImportModal, {
    props: { visible },
    global: { stubs: { Teleport: true } },
  })

describe('CfgImportModal', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    resetEscapeStackForTesting()
    resetFocusTrapStackForTesting()
    resetHibernationLocks()
    h.previewExternalCFGImport.mockImplementation(async (_raw, ids = [], useSel = false) =>
      buildPreview({ selectedIDs: ids, useSelection: useSel })
    )
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('粘贴片段后防抖触发预览，展示分类计数、准星分享码与 autoexec diff', async () => {
    vi.useFakeTimers()
    const wrapper = mountModal()

    const snippet = 'viewmodel_fov 68; sensitivity 1.25; bind mwheeldown +jump'
    await wrapper.find('[data-testid="cfg-import-textarea"]').setValue(snippet)

    expect(h.previewExternalCFGImport).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(h.previewExternalCFGImport).toHaveBeenCalledTimes(1)
    expect(h.previewExternalCFGImport).toHaveBeenCalledWith(snippet, [], false)

    // 准星分享码横条
    expect(wrapper.find('[data-testid="cfg-import-sharecode"]').text()).toContain(
      'CSGO-aBcDe-fGhIj-kLmNo-pQrSt-uVwXy'
    )

    // 分类计数来自 categories
    expect(wrapper.find('[data-testid="cfg-category-count-crosshair"]').text()).toBe('1/1')
    expect(wrapper.find('[data-testid="cfg-category-count-viewmodel"]').text()).toBe('1/1')
    expect(wrapper.find('[data-testid="cfg-category-count-sensitivity"]').text()).toBe('1/1')
    expect(wrapper.find('[data-testid="cfg-category-count-keybinds"]').text()).toBe('1/1')

    // Diff 预览渲染 + 行
    const diffTable = wrapper.find('[data-testid="cfg-import-diff-table"]')
    expect(diffTable.exists()).toBe(true)
    expect(diffTable.text()).toContain('viewmodel_fov 68')
    expect(diffTable.text()).toContain('sensitivity 1.25')

    wrapper.unmount()
  })

  it('切换分类勾选时立即以 useSelection=true 和剩余 IDs 重新预览并更新 diff', async () => {
    vi.useFakeTimers()
    const wrapper = mountModal()

    const raw = 'viewmodel_fov 68\nsensitivity 1.25'
    await wrapper.find('[data-testid="cfg-import-textarea"]').setValue(raw)
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    // 取消勾选「灵敏度」分类
    await wrapper.find('[data-testid="cfg-category-toggle-sensitivity"]').trigger('change')
    await flushPromises()

    expect(h.previewExternalCFGImport).toHaveBeenCalledTimes(2)
    const [calledRaw, calledIDs, calledUseSelection] = h.previewExternalCFGImport.mock.calls[1]
    expect(calledRaw).toBe(raw)
    expect(calledUseSelection).toBe(true)
    expect(calledIDs).toEqual([
      'crosshair:crosshair_code:1',
      'viewmodel:viewmodel_fov:2',
      'keybinds:mwheeldown:4',
    ])

    expect(wrapper.find('[data-testid="cfg-category-count-sensitivity"]').text()).toBe('0/1')
    expect(wrapper.find('[data-testid="cfg-import-diff-table"]').text()).not.toContain('sensitivity 1.25')

    // 点「全不选」后禁用写入按钮
    await wrapper.find('[data-testid="cfg-import-select-none"]').trigger('click')
    await flushPromises()
    expect(h.previewExternalCFGImport).toHaveBeenLastCalledWith(raw, [], true)
    expect(wrapper.find('[data-testid="cfg-import-apply"]').attributes('disabled')).toBeDefined()

    wrapper.unmount()
  })

  it('展示被拦截指令横幅（按拦截类别分组、含原因、不可勾选），长列表默认折叠且可展开', async () => {
    vi.useFakeTimers()
    const wrapper = mountModal()

    await wrapper.find('[data-testid="cfg-import-textarea"]').setValue('unbindall\nsv_cheats 1\ncl_righthand 0')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    const banner = wrapper.find('[data-testid="cfg-import-stripped-banner"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('已帮你去掉 3 条不安全或无效的指令')
    // 3 条 <= 4 条，默认展开
    const list = wrapper.find('[data-testid="cfg-import-stripped-list"]')
    expect(list.exists()).toBe(true)
    expect(list.text()).toContain('会清空全部现有按键绑定，已拦截')
    expect(list.text()).toContain('CS2 已移除，请改用 cl_prefer_lefthanded')
    // 拦截项不可勾选
    expect(banner.findAll('input[type="checkbox"]')).toHaveLength(0)

    // 长列表（5 条）默认折叠，点击展开后显示原因
    const longStripped: ExternalCFGStrippedItem[] = [
      ...SAMPLE_STRIPPED,
      {
        category: 'hardware',
        category_label: '硬件/驱动/视频参数',
        command: 'sound_device_override',
        raw_line: 'sound_device_override "dev1"',
        line: 8,
        reason: '本机音频设备参数，不导入',
      },
      {
        category: 'automation',
        category_label: '违规自动化/宏',
        command: 'alias',
        raw_line: 'alias +jt "+jump;-attack"',
        line: 9,
        reason: '疑似一键跳投/自动化宏，已拦截',
      },
    ]
    h.previewExternalCFGImport.mockResolvedValueOnce(
      buildPreview({ stripped: longStripped })
    )

    await wrapper.find('[data-testid="cfg-import-textarea"]').setValue('long cfg content')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.find('[data-testid="cfg-import-stripped-banner"]').text()).toContain(
      '已帮你去掉 5 条不安全或无效的指令'
    )
    expect(wrapper.find('[data-testid="cfg-import-stripped-list"]').exists()).toBe(false)

    await wrapper.find('[data-testid="cfg-import-stripped-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="cfg-import-stripped-list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="cfg-import-stripped-list"]').text()).toContain(
      '疑似一键跳投/自动化宏，已拦截'
    )

    wrapper.unmount()
  })

  it('选择 .cfg 文件：取消时不覆盖输入且不报错；成功时显示文件名并立即预览', async () => {
    const wrapper = mountModal()

    // 取消选择
    h.pickExternalCFGFile.mockResolvedValueOnce({
      cancelled: true,
      file_path: '',
      file_name: '',
      content: '',
      size_bytes: 0,
      has_bom: false,
    })

    await wrapper.find('[data-testid="cfg-import-pick-file"]').trigger('click')
    await flushPromises()

    expect(h.pickExternalCFGFile).toHaveBeenCalledTimes(1)
    expect(h.previewExternalCFGImport).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="cfg-import-filename"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="cfg-import-error"]').exists()).toBe(false)

    // 成功加载文件
    const fileContent = 'viewmodel_fov 68\nsensitivity 1.25'
    h.pickExternalCFGFile.mockResolvedValueOnce({
      cancelled: false,
      file_path: 'C:\\Downloads\\donk.cfg',
      file_name: 'donk.cfg',
      content: fileContent,
      size_bytes: fileContent.length,
      has_bom: false,
    })

    await wrapper.find('[data-testid="cfg-import-pick-file"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="cfg-import-filename"]').text()).toContain('donk.cfg')
    expect((wrapper.find('[data-testid="cfg-import-textarea"]').element as HTMLTextAreaElement).value).toBe(
      fileContent
    )
    expect(h.previewExternalCFGImport).toHaveBeenCalledWith(fileContent, [], false)

    wrapper.unmount()
  })

  it('写入成功：传递勾选 IDs 与来源文件名，显示备份路径与非阻塞 CS2 exec autoexec 提示，并触发 imported 事件', async () => {
    const fileContent = 'viewmodel_fov 68\nsensitivity 1.25'
    h.pickExternalCFGFile.mockResolvedValueOnce({
      cancelled: false,
      file_path: 'C:\\Downloads\\zywoo.cfg',
      file_name: 'zywoo.cfg',
      content: fileContent,
      size_bytes: fileContent.length,
      has_bom: false,
    })

    const applyResult: ExternalCFGApplyResult = {
      autoexec_path: 'C:\\Steam\\game\\csgo\\cfg\\autoexec.cfg',
      backup_path: 'C:\\Steam\\game\\csgo\\cfg\\autoexec.cfg.bak.20270102_150000',
      created: false,
      applied_count: 4,
      skipped_count: 0,
      stripped_count: 3,
      applied_categories: ['crosshair', 'viewmodel', 'sensitivity', 'keybinds'],
      applied_items: SAMPLE_ITEMS,
      cs2_running: true,
      changes: [],
      warnings: ['检测到 CS2 正在运行：请在游戏控制台执行 exec autoexec 使新导入的配置生效'],
    }

    let resolveApply!: (res: ExternalCFGApplyResult) => void
    h.applyExternalCFGImport.mockImplementationOnce(
      () =>
        new Promise<ExternalCFGApplyResult>((resolve) => {
          resolveApply = resolve
        })
    )

    const wrapper = mountModal()
    await wrapper.find('[data-testid="cfg-import-pick-file"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="cfg-import-apply"]').trigger('click')
    // 写入期间托盘休眠锁应激活，且按 Escape 不会关闭弹窗
    expect(isHibernationBlocked.value).toBe(true)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toBeFalsy()

    resolveApply(applyResult)
    await flushPromises()

    expect(h.applyExternalCFGImport).toHaveBeenCalledWith({
      raw_text: fileContent,
      selected_ids: SAMPLE_ITEMS.map((it) => it.id),
      use_selection: true,
      source_name: 'zywoo.cfg',
    })

    const resultBanner = wrapper.find('[data-testid="cfg-import-result"]')
    expect(resultBanner.exists()).toBe(true)
    expect(resultBanner.text()).toContain('已写入 4 项到 autoexec.cfg')
    expect(wrapper.find('[data-testid="cfg-import-backup-path"]').text()).toContain(
      'autoexec.cfg.bak.20270102_150000'
    )

    const cs2Hint = wrapper.find('[data-testid="cfg-import-cs2-hint"]')
    expect(cs2Hint.exists()).toBe(true)
    expect(cs2Hint.text()).toContain('exec autoexec')

    expect(wrapper.emitted('imported')).toHaveLength(1)
    expect(wrapper.emitted('imported')?.[0]?.[0]).toEqual(applyResult)

    wrapper.unmount()
  })

  it('预览、选文件或写入失败时展示错误提示，且不抛出 imported 事件', async () => {
    vi.useFakeTimers()
    const wrapper = mountModal()

    // 预览失败
    h.previewExternalCFGImport.mockRejectedValueOnce(new Error('文件体积超过 1 MB 上限'))
    await wrapper.find('[data-testid="cfg-import-textarea"]').setValue('cl_crosshair_gap -2')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.find('[data-testid="cfg-import-error"]').text()).toContain('文件体积超过 1 MB 上限')

    // 恢复正常预览后模拟写入失败
    h.previewExternalCFGImport.mockResolvedValueOnce(buildPreview())
    await wrapper.find('[data-testid="cfg-import-textarea"]').setValue('viewmodel_fov 68')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    h.applyExternalCFGImport.mockRejectedValueOnce(new Error('autoexec.cfg 为只读，写入失败'))
    await wrapper.find('[data-testid="cfg-import-apply"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="cfg-import-error"]').text()).toContain('autoexec.cfg 为只读，写入失败')
    expect(wrapper.emitted('imported')).toBeFalsy()

    wrapper.unmount()
  })

  it('按 Escape 关闭弹窗并在关闭后释放休眠锁', async () => {
    const wrapper = mountModal(true)

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toHaveLength(1)

    await wrapper.setProps({ visible: false })
    expect(isHibernationBlocked.value).toBe(false)

    wrapper.unmount()
  })

  it('单条勾选支持半选态与 diff 仅看改动/mod 行展示，且重新打开弹窗会重置状态', async () => {
    vi.useFakeTimers()
    const multiCrosshairItems: ExternalCFGImportItem[] = [
      SAMPLE_ITEMS[0],
      {
        id: 'crosshair:cl_crosshair_gap:2',
        category: 'crosshair',
        category_label: '准星',
        kind: 'convar',
        key: 'cl_crosshair_gap',
        label: '准星间隙',
        value: '-2',
        command: 'cl_crosshair_gap -2',
        raw_line: 'cl_crosshair_gap -2',
        line: 2,
        selected: true,
      },
    ]

    h.previewExternalCFGImport.mockImplementation(async (_raw, ids = [], useSel = false) => {
      const base = buildPreview({
        items: multiCrosshairItems,
        stripped: [],
        selectedIDs: ids,
        useSelection: useSel,
        cs2Running: true,
      })
      base.diff = {
        lines: [
          { type: 'same', old_line_num: 1, new_line_num: 1, content: '// keep me' },
          {
            type: 'mod',
            old_line_num: 2,
            new_line_num: 2,
            old_content: 'cl_crosshair_gap 0',
            content: 'cl_crosshair_gap -2',
          },
        ],
        add_count: 0,
        del_count: 0,
        mod_count: 1,
      }
      base.warnings = [
        '检测到 CS2 正在运行：写入 autoexec.cfg 后请在游戏控制台执行 exec autoexec 使其生效',
      ]
      return base
    })

    const wrapper = mountModal(true)
    await wrapper.find('[data-testid="cfg-import-textarea"]').setValue('cl_crosshair_gap -2')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    // 预览期非阻塞 CS2 提示，且不重复渲染同类 warning
    expect(wrapper.find('[data-testid="cfg-import-preview-cs2-hint"]').text()).toContain('exec autoexec')
    expect(wrapper.findAll('.status-banner.is-warning')).toHaveLength(0)

    // 仅看改动过滤掉 same 行，保留 mod 拆出的 -/+ 两行
    expect(wrapper.find('[data-testid="cfg-import-diff-table"]').text()).toContain('// keep me')
    await wrapper.find('[data-testid="cfg-import-diff-filter"]').trigger('click')
    const filteredText = wrapper.find('[data-testid="cfg-import-diff-table"]').text()
    expect(filteredText).not.toContain('// keep me')
    expect(filteredText).toContain('cl_crosshair_gap 0')
    expect(filteredText).toContain('cl_crosshair_gap -2')

    // 取消勾选单条 -> 分类进入半选态 1/2
    await wrapper.find('[data-testid="cfg-item-toggle-crosshair:cl_crosshair_gap:2"]').trigger('change')
    await flushPromises()
    expect(wrapper.find('[data-testid="cfg-category-count-crosshair"]').text()).toBe('1/2')
    const catCheckbox = wrapper.find('[data-testid="cfg-category-toggle-crosshair"]')
      .element as HTMLInputElement
    expect(catCheckbox.checked).toBe(false)
    expect(catCheckbox.indeterminate).toBe(true)

    // 关闭再重新打开后重置所有状态
    await wrapper.setProps({ visible: false })
    await wrapper.setProps({ visible: true })
    expect((wrapper.find('[data-testid="cfg-import-textarea"]').element as HTMLTextAreaElement).value).toBe('')
    expect(wrapper.find('[data-testid="cfg-import-diff-table"]').exists()).toBe(false)

    wrapper.unmount()
  })

  it('读取外部文件失败时展示错误并在加载期间持有休眠锁', async () => {
    let rejectPick!: (err: Error) => void
    h.pickExternalCFGFile.mockImplementationOnce(
      () =>
        new Promise<ExternalCFGFileLoadResult>((_resolve, reject) => {
          rejectPick = reject
        })
    )

    const wrapper = mountModal(true)
    await wrapper.find('[data-testid="cfg-import-pick-file"]').trigger('click')
    expect(isHibernationBlocked.value).toBe(true)

    rejectPick(new Error('文件包含二进制数据，不是有效的 CS2 文本配置文件'))
    await flushPromises()

    expect(isHibernationBlocked.value).toBe(false)
    expect(wrapper.find('[data-testid="cfg-import-error"]').text()).toContain('文件包含二进制数据')
    wrapper.unmount()
  })
})
