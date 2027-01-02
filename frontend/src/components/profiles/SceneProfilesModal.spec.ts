import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { resetEscapeStackForTesting } from '../../utils/modalStack'
import { resetFocusTrapStackForTesting } from '../../utils/a11y'
import type {
  ApplySceneResult,
  ScenePresetSuggestion,
  SceneProfile,
  UserCardInfo,
} from '../../types'
import SceneProfilesModal from './SceneProfilesModal.vue'

const USERS: UserCardInfo[] = [
  {
    account_id: '123456',
    steam64: '76561197960389184',
    username: 'MainAcc',
    account_name: 'main_acc',
    avatar_url: '',
    is_recent: true,
    remember_password: true,
    notes: '',
  },
]

const PRESETS: ScenePresetSuggestion[] = [
  { key: 'competitive', name: '天梯实战', description: '高帧率实战画面与常规竞技配置', icon: 'trophy' },
  { key: 'practice', name: '练枪跑图', description: '跑图/练枪专用指令', icon: 'target' },
  { key: 'recording', name: '录集锦', description: '高画质录制参数', icon: 'video' },
]

const PROFILES: SceneProfile[] = [
  {
    id: 'scene_comp',
    name: '天梯实战',
    description: '4:3 1280x960 竞技配置',
    icon: 'trophy',
    source_account_id: '123456',
    created_at: '2027-01-01T08:00:00Z',
    updated_at: '2027-01-02T08:00:00Z',
    has_autoexec: true,
    has_video: true,
    video_read_only: true,
    has_launch_options: true,
    launch_options: '-freq 240 +exec autoexec.cfg',
    has_userdata_730: false,
    userdata_730_files: [],
    included_components: ['autoexec', 'video', 'launch_options'],
  },
  {
    id: 'scene_prac',
    name: '练枪跑图',
    description: '无限子弹与抛物线',
    icon: 'target',
    source_account_id: '123456',
    created_at: '2027-01-01T09:00:00Z',
    updated_at: '2027-01-01T09:00:00Z',
    has_autoexec: true,
    has_video: false,
    video_read_only: false,
    has_launch_options: false,
    has_userdata_730: false,
    userdata_730_files: [],
    included_components: ['autoexec'],
  },
]

function mountModal(extraProps: Record<string, unknown> = {}) {
  return mount(SceneProfilesModal, {
    props: {
      visible: true,
      profiles: PROFILES,
      presets: PRESETS,
      users: USERS,
      selectedAccountId: '123456',
      loading: false,
      busy: false,
      ...extraProps,
    },
    global: { stubs: { Teleport: true } },
  })
}

describe('SceneProfilesModal', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    resetFocusTrapStackForTesting()
  })

  it('lists saved scenes with name, note, components, and emits apply/delete', async () => {
    const wrapper = mountModal()

    const cards = wrapper.findAll('[data-testid="scene-card"]')
    expect(cards).toHaveLength(2)
    expect(cards[0].text()).toContain('天梯实战')
    expect(cards[0].text()).toContain('4:3 1280x960 竞技配置')
    expect(cards[0].text()).toContain('autoexec.cfg')
    expect(cards[0].text()).toContain('画质设置')
    expect(cards[0].text()).toContain('启动项')

    // Apply with launch options checkbox unchecked skips launch options
    await wrapper.get('[data-testid="scene-apply-lo-scene_comp"]').setValue(false)
    await wrapper.get('[data-testid="scene-apply-scene_comp"]').trigger('click')
    expect(wrapper.emitted('apply')?.[0]).toEqual([
      {
        profile_id: 'scene_comp',
        account_id: '123456',
        apply_autoexec: true,
        apply_video: true,
        apply_launch_options: false,
        apply_userdata_730: false,
      },
    ])

    // Delete emits the profile
    await wrapper.get('[data-testid="scene-delete-scene_prac"]').trigger('click')
    expect(wrapper.emitted('delete')?.[0]).toEqual([PROFILES[1]])

    wrapper.unmount()
  })

  it('quick-fills from preset suggestion and saves with chosen capture options', async () => {
    const wrapper = mountModal({ profiles: [] })
    expect(wrapper.find('[data-testid="scene-empty-state"]').exists()).toBe(true)

    const saveBtn = wrapper.get('[data-testid="scene-save-btn"]')
    expect(saveBtn.attributes('disabled')).toBeDefined()

    // Click preset suggestion "练枪跑图"
    await wrapper.get('[data-testid="scene-preset-practice"]').trigger('click')
    expect((wrapper.get('[data-testid="scene-name-input"]').element as HTMLInputElement).value).toBe('练枪跑图')
    expect((wrapper.get('[data-testid="capture-autoexec"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="capture-video"]').element as HTMLInputElement).checked).toBe(false)

    // Also include 730 game settings & launch options
    await wrapper.get('[data-testid="capture-userdata-730"]').setValue(true)
    await wrapper.get('[data-testid="capture-launch-options"]').setValue(true)
    expect((wrapper.get('[data-testid="scene-account-select"]').element as HTMLSelectElement).value).toBe('123456')
    expect(wrapper.get('[data-testid="scene-save-btn"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-testid="scene-save-btn"]').trigger('click')

    expect(wrapper.emitted('save')?.[0]).toEqual([
      {
        id: undefined,
        name: '练枪跑图',
        description: '跑图/练枪专用指令',
        icon: 'target',
        account_id: '123456',
        include_autoexec: true,
        include_video: false,
        include_launch_options: true,
        include_userdata_730: true,
      },
    ])

    wrapper.unmount()
  })

  it('renders apply result summary with rollback snapshot id and plain Steam error banner', async () => {
    const result: ApplySceneResult = {
      profile_id: 'scene_comp',
      profile_name: '天梯实战',
      account_id: '123456',
      rollback_snapshot_id: '20270102_112233',
      autoexec_applied: true,
      video_applied: true,
      video_read_only_kept: true,
      launch_options_applied: false,
      userdata_730_applied: false,
      userdata_730_files: [],
      applied_components: ['autoexec', 'video'],
    }
    const wrapper = mountModal({
      lastApplyResult: result,
      errorMsg: 'Steam 正在运行，应用启动项会被 Steam 覆盖。请先关闭 Steam，或取消勾选「同时应用启动项」后再试。',
    })

    const resBox = wrapper.get('[data-testid="scene-apply-result"]')
    expect(resBox.text()).toContain('天梯实战')
    expect(resBox.text()).toContain('20270102_112233')
    expect(resBox.text()).toContain('已保留画质只读锁')

    const errBox = wrapper.get('[data-testid="scene-error-banner"]')
    expect(errBox.text()).toContain('Steam 正在运行')

    wrapper.unmount()
  })

  it('respects Escape close when idle and blocks Escape while busy', async () => {
    const wrapper = mountModal({ busy: true })
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('close')).toBeUndefined()

    await wrapper.setProps({ busy: false })
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    wrapper.unmount()
  })

  it('supports loading an existing profile for overwrite and resets form on saveSeq increment', async () => {
    const wrapper = mountModal({ saveSeq: 0 })

    await wrapper.get('[data-testid="scene-overwrite-scene_comp"]').trigger('click')
    expect((wrapper.get('[data-testid="scene-name-input"]').element as HTMLInputElement).value).toBe('天梯实战')

    await wrapper.get('[data-testid="scene-save-btn"]').trigger('click')
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({
      id: 'scene_comp',
      name: '天梯实战',
      include_autoexec: true,
      include_video: true,
      include_launch_options: true,
    })

    await wrapper.setProps({ saveSeq: 1 })
    expect((wrapper.get('[data-testid="scene-name-input"]').element as HTMLInputElement).value).toBe('')
    wrapper.unmount()
  })
})
