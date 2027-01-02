import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import type {
  ApplySceneResult,
  ExitNetcafeResult,
  NetcafeSessionStatus,
  ScenePresetSuggestion,
  SceneProfile,
  SmurfCloneResult,
} from '../types'
import { isHibernationBlocked, resetHibernationLocks } from '../utils/hibernation'

const wailsMocks = vi.hoisted(() => ({
  getScenePresetSuggestions: vi.fn(),
  listSceneProfiles: vi.fn(),
  saveSceneProfile: vi.fn(),
  applySceneProfile: vi.fn(),
  deleteSceneProfile: vi.fn(),
  cloneAccountConfig: vi.fn(),
  getNetcafeSessionStatus: vi.fn(),
  pickNetcafePortablePackage: vi.fn(),
  enterNetcafeSession: vi.fn(),
  exitNetcafeSession: vi.fn(),
  isCS2Running: vi.fn(),
}))

vi.mock('../utils/wails', () => wailsMocks)

import { formatProfileError, useSceneProfiles } from './useSceneProfiles'

const SAMPLE_PRESETS: ScenePresetSuggestion[] = [
  { key: 'competitive', name: '天梯实战', description: '高帧率实战画面', icon: 'trophy' },
  { key: 'practice', name: '练枪跑图', description: '跑图练枪指令', icon: 'target' },
  { key: 'recording', name: '录集锦', description: '高画质录制', icon: 'video' },
]

const SAMPLE_PROFILE: SceneProfile = {
  id: 'scene_1',
  name: '天梯实战',
  description: '高帧率实战配置',
  icon: 'trophy',
  source_account_id: '123456',
  created_at: '2027-01-01T10:00:00Z',
  updated_at: '2027-01-02T10:00:00Z',
  has_autoexec: true,
  has_video: true,
  video_read_only: true,
  has_launch_options: true,
  launch_options: '-freq 240',
  has_userdata_730: false,
  userdata_730_files: [],
  included_components: ['autoexec', 'video', 'launch_options'],
}

const ACTIVE_NETCAFE: NetcafeSessionStatus = {
  active: true,
  session_id: 'netcafe_20270102_120000',
  target_account_id: '123456',
  source_type: 'zip',
  source_label: 'my_cfg.zip',
  source_id: 'remote_tmp',
  temp_imported_source_id: 'remote_tmp',
  started_at: '2027-01-02T12:00:00Z',
  baseline_had_730: true,
  baseline_had_cfg: true,
  baseline_video_read_only: false,
  baseline_cfg_inventory: ['autoexec.cfg'],
  added_cfg_files: ['my_practice.cfg'],
  applied_userdata_730: true,
  applied_cfg_count: 2,
  launch_options_modified: true,
  baseline_launch_options: '',
  applied_launch_options: '-freq 240',
}

const mountedWrappers: VueWrapper[] = []

function setup() {
  const showMessage = vi.fn()
  const logAction = vi.fn()
  const confirm = vi.fn()
  const reloadAfterMutation = vi.fn(async () => undefined)
  let api!: ReturnType<typeof useSceneProfiles>
  const wrapper = mount(
    defineComponent({
      setup() {
        api = useSceneProfiles({
          showMessage,
          logAction,
          confirm,
          selectedAccountId: () => '123456',
          reloadAfterMutation,
        })
        return () => h('div')
      },
    })
  )
  mountedWrappers.push(wrapper)
  return { api, wrapper, showMessage, logAction, confirm, reloadAfterMutation }
}

describe('useSceneProfiles', () => {
  beforeEach(() => {
    resetHibernationLocks()
    Object.values(wailsMocks).forEach((fn) => fn.mockReset())
    wailsMocks.isCS2Running.mockResolvedValue(false)
  })

  afterEach(() => {
    while (mountedWrappers.length > 0) {
      mountedWrappers.pop()?.unmount()
    }
    resetHibernationLocks()
  })

  describe('scene profiles lifecycle', () => {
    it('loads presets and profiles on open and holds hibernation lock while open', async () => {
      wailsMocks.getScenePresetSuggestions.mockResolvedValue(SAMPLE_PRESETS)
      wailsMocks.listSceneProfiles.mockResolvedValue([SAMPLE_PROFILE])
      const { api } = setup()

      expect(isHibernationBlocked.value).toBe(false)
      await api.openSceneModal()

      expect(api.sceneModalVisible.value).toBe(true)
      expect(api.scenePresets.value).toHaveLength(3)
      expect(api.sceneProfiles.value).toEqual([SAMPLE_PROFILE])
      expect(isHibernationBlocked.value).toBe(true)

      api.closeSceneModal()
      expect(api.sceneModalVisible.value).toBe(false)
    })

    it('saves a scene profile, increments saveSeq, and reloads the list', async () => {
      wailsMocks.saveSceneProfile.mockResolvedValue(SAMPLE_PROFILE)
      wailsMocks.listSceneProfiles.mockResolvedValue([SAMPLE_PROFILE])
      const { api, showMessage } = setup()

      const saved = await api.saveScene({
        name: '天梯实战',
        description: '高帧率',
        icon: 'trophy',
        account_id: '123456',
        include_autoexec: true,
        include_video: true,
        include_launch_options: false,
        include_userdata_730: false,
      })

      expect(saved).toEqual(SAMPLE_PROFILE)
      expect(api.sceneSaveSeq.value).toBe(1)
      expect(wailsMocks.listSceneProfiles).toHaveBeenCalledTimes(1)
      expect(showMessage).toHaveBeenCalledWith('已保存场景方案「天梯实战」')
    })

    it('applies scene through confirmIfCS2Running and stops when user cancels CS2 warning', async () => {
      wailsMocks.isCS2Running.mockResolvedValue(true)
      const { api, confirm } = setup()
      confirm.mockImplementation((opts) => opts.onCancel?.())

      const res = await api.applyScene({
        profile_id: 'scene_1',
        account_id: '123456',
        apply_autoexec: true,
        apply_video: true,
        apply_launch_options: false,
        apply_userdata_730: false,
      })

      expect(confirm).toHaveBeenCalledTimes(1)
      expect(wailsMocks.applySceneProfile).not.toHaveBeenCalled()
      expect(res).toBeNull()
    })

    it('applies scene when CS2 is not running, stores result, and triggers workbench reload', async () => {
      const applyRes: ApplySceneResult = {
        profile_id: 'scene_1',
        profile_name: '天梯实战',
        account_id: '123456',
        rollback_snapshot_id: 'snap_pre_01',
        autoexec_applied: true,
        video_applied: true,
        video_read_only_kept: true,
        launch_options_applied: false,
        userdata_730_applied: false,
        userdata_730_files: [],
        applied_components: ['autoexec', 'video'],
      }
      wailsMocks.applySceneProfile.mockResolvedValue(applyRes)
      const { api, reloadAfterMutation, showMessage } = setup()

      const res = await api.applyScene({
        profile_id: 'scene_1',
        account_id: '123456',
        apply_autoexec: true,
        apply_video: true,
        apply_launch_options: false,
        apply_userdata_730: false,
      })

      expect(res).toEqual(applyRes)
      expect(api.lastApplyResult.value).toEqual(applyRes)
      expect(reloadAfterMutation).toHaveBeenCalledWith(['123456'])
      expect(showMessage).toHaveBeenCalledWith(expect.stringContaining('snap_pre_01'))
    })

    it('formats Steam-running backend error in plain Chinese when launch options fail', async () => {
      wailsMocks.applySceneProfile.mockRejectedValue(
        new Error('steam is currently running: 检测到 Steam 正在运行，修改启动项会与 Steam 冲突')
      )
      const { api, showMessage } = setup()

      const res = await api.applyScene({
        profile_id: 'scene_1',
        account_id: '123456',
        apply_autoexec: true,
        apply_video: false,
        apply_launch_options: true,
        apply_userdata_730: false,
      })

      expect(res).toBeNull()
      expect(api.sceneError.value).toContain('Steam 正在运行')
      expect(api.sceneError.value).toContain('取消勾选')
      expect(showMessage).toHaveBeenCalledWith(expect.stringContaining('Steam 正在运行'), true)
    })

    it('confirms before deleting a scene profile and refreshes list on confirm', async () => {
      wailsMocks.deleteSceneProfile.mockResolvedValue(undefined)
      wailsMocks.listSceneProfiles.mockResolvedValue([])
      const { api, confirm } = setup()

      confirm.mockImplementationOnce((opts) => opts.onCancel?.())
      const cancelled = await api.deleteScene(SAMPLE_PROFILE)
      expect(cancelled).toBe(false)
      expect(wailsMocks.deleteSceneProfile).not.toHaveBeenCalled()

      confirm.mockImplementationOnce((opts) => opts.onConfirm?.())
      const deleted = await api.deleteScene(SAMPLE_PROFILE)
      expect(deleted).toBe(true)
      expect(wailsMocks.deleteSceneProfile).toHaveBeenCalledWith('scene_1')
      expect(wailsMocks.listSceneProfiles).toHaveBeenCalledTimes(1)
    })
  })

  describe('smurf clone', () => {
    it('guards smurf clone with confirmIfCS2Running and stores per-target results', async () => {
      const cloneRes: SmurfCloneResult = {
        source_account_id: '123456',
        source_snapshot_id: 'src_snap_1',
        categories: ['keys', 'convars'],
        preserve_target_video: true,
        total_targets: 2,
        success_count: 1,
        failed_count: 1,
        results: [
          {
            target_account_id: '222222',
            success: true,
            rollback_snapshot_id: 'rb_222',
            copied_count: 3,
            restored_files: ['local/cfg/cs2_user_keys_0_slot0.vcfg'],
            launch_options_restored: false,
            launch_options_skipped: true,
          },
          {
            target_account_id: '333333',
            success: false,
            copied_count: 0,
            restored_files: [],
            launch_options_restored: false,
            launch_options_skipped: false,
            error: '目录不可写',
          },
        ],
      }
      wailsMocks.cloneAccountConfig.mockResolvedValue(cloneRes)
      const { api, reloadAfterMutation, showMessage } = setup()

      const res = await api.executeSmurfClone({
        source_account_id: '123456',
        target_account_ids: ['222222', '333333'],
        categories: ['keys', 'convars'],
        preserve_target_video: true,
      })

      expect(res).toEqual(cloneRes)
      expect(api.lastCloneResult.value).toEqual(cloneRes)
      expect(reloadAfterMutation).toHaveBeenCalledWith(['123456', '222222', '333333'])
      expect(showMessage).toHaveBeenCalledWith(expect.stringContaining('失败 1 个'), true)
    })

    it('aborts smurf clone when CS2 is running and user cancels confirmation', async () => {
      wailsMocks.isCS2Running.mockResolvedValue(true)
      const { api, confirm } = setup()
      confirm.mockImplementation((opts) => opts.onCancel?.())

      const res = await api.executeSmurfClone({
        source_account_id: '123456',
        target_account_ids: ['222222'],
        categories: ['keys'],
        preserve_target_video: true,
      })

      expect(res).toBeNull()
      expect(wailsMocks.cloneAccountConfig).not.toHaveBeenCalled()
    })
  })

  describe('netcafe temporary session', () => {
    it('loads persisted status, picks ZIP, enters session, and closes modal', async () => {
      wailsMocks.getNetcafeSessionStatus.mockResolvedValue({ ...ACTIVE_NETCAFE, active: false })
      wailsMocks.pickNetcafePortablePackage.mockResolvedValue('D:\\my_cfg.zip')
      wailsMocks.enterNetcafeSession.mockResolvedValue(ACTIVE_NETCAFE)
      const { api, reloadAfterMutation } = setup()

      await api.openNetcafeModal()
      expect(api.netcafeModalVisible.value).toBe(true)

      const picked = await api.pickPortableZip()
      expect(picked).toBe('D:\\my_cfg.zip')

      const st = await api.enterNetcafe({
        target_account_id: '123456',
        source_type: 'zip',
        zip_path: picked,
        apply_userdata_730: true,
        apply_game_cfg: true,
        apply_launch_options: false,
      })

      expect(st).toEqual(ACTIVE_NETCAFE)
      expect(api.isNetcafeActive.value).toBe(true)
      expect(api.netcafeModalVisible.value).toBe(false)
      expect(reloadAfterMutation).toHaveBeenCalledWith(['123456'])
    })

    it('confirms exit, runs CS2 guard, stores ExitNetcafeResult, and reloads inactive status', async () => {
      const exitRes: ExitNetcafeResult = {
        session_id: 'netcafe_20270102_120000',
        target_account_id: '123456',
        restored_userdata_730: true,
        restored_cfg_files: ['autoexec.cfg'],
        deleted_cfg_files: ['my_practice.cfg'],
        restored_launch_options: true,
        deleted_temp_import_id: 'remote_tmp',
        warnings: [],
      }
      wailsMocks.getNetcafeSessionStatus
        .mockResolvedValueOnce(ACTIVE_NETCAFE)
        .mockResolvedValueOnce({ ...ACTIVE_NETCAFE, active: false })
      wailsMocks.exitNetcafeSession.mockResolvedValue(exitRes)
      const { api, confirm, reloadAfterMutation } = setup()

      await api.loadNetcafeStatus()
      expect(api.isNetcafeActive.value).toBe(true)

      confirm.mockImplementationOnce((opts) => opts.onConfirm?.())
      const res = await api.requestExitNetcafe({ deleteTempImport: true, skipLaunchOptions: false })

      expect(wailsMocks.exitNetcafeSession).toHaveBeenCalledWith({
        delete_temp_import: true,
        skip_launch_options: false,
      })
      expect(res).toEqual(exitRes)
      expect(api.lastExitResult.value).toEqual(exitRes)
      expect(api.isNetcafeActive.value).toBe(false)
      expect(reloadAfterMutation).toHaveBeenCalledWith(['123456'])
    })

    it('formats Steam-running exit error clearly', () => {
      const msg = formatProfileError(new Error('steam is currently running'), 'netcafe-exit')
      expect(msg).toContain('Steam 正在运行')
      expect(msg).toContain('跳过启动项')
    })
  })
})
