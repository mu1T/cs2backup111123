import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { resetEscapeStackForTesting } from '../../utils/modalStack'
import type { SnapshotInfo, SwitchLaunchConflict, UserCardInfo } from '../../types'

const wailsMocks = vi.hoisted(() => ({
  checkSwitchLaunchConflict: vi.fn(async (accountID: string, serverMode: string): Promise<SwitchLaunchConflict> => ({
    account_id: accountID,
    requested_mode: serverMode,
    existing_flag: '',
    existing_mode: '',
    has_conflict: false,
    launch_options: '',
    message: '',
  })),
  verifySnapshotIntegrity: vi.fn(),
}))

vi.mock('../../utils/wails', () => ({
  checkSwitchLaunchConflict: wailsMocks.checkSwitchLaunchConflict,
  verifySnapshotIntegrity: wailsMocks.verifySnapshotIntegrity,
}))

import LocalToastStack from './LocalToastStack.vue'
import AccountMasterPanel from './AccountMasterPanel.vue'
import LocalCommandBar from './LocalCommandBar.vue'
import SnapshotsModal from './SnapshotsModal.vue'
import LaunchOptionsModal from './LaunchOptionsModal.vue'
import SwitchAccountModal from './SwitchAccountModal.vue'

const sampleUser: UserCardInfo = {
  account_id: '123456',
  steam64: '76561197960389184',
  username: 'PlayerOne',
  account_name: 'player_one',
  avatar_url: '',
  is_recent: false,
  remember_password: true,
  notes: 'Main smurf',
}

const sampleSnapshots: SnapshotInfo[] = [
  {
    id: '20260401_120000',
    account_id: '123456',
    created_at: '2026-04-01T12:00:00Z',
    note: 'Before major',
    total_files: 5,
    total_bytes: 2048,
    pinned: false,
    file_hashes: {},
  },
  {
    id: '20260330_080000',
    account_id: '123456',
    created_at: '2026-03-30T08:00:00Z',
    note: '',
    total_files: 3,
    total_bytes: 1024,
    pinned: true,
    file_hashes: {},
  },
]

function pressEscape() {
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
}

describe('LocalBackupView extracted components', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    wailsMocks.checkSwitchLaunchConflict.mockReset()
    wailsMocks.checkSwitchLaunchConflict.mockImplementation(
      async (accountID: string, serverMode: string): Promise<SwitchLaunchConflict> => ({
        account_id: accountID,
        requested_mode: serverMode,
        existing_flag: '',
        existing_mode: '',
        has_conflict: false,
        launch_options: '',
        message: '',
      })
    )
    wailsMocks.verifySnapshotIntegrity.mockReset()
  })

  it('LocalToastStack renders messages and emits dismiss events', async () => {
    const wrapper = mount(LocalToastStack, {
      props: {
        successMsg: 'Saved OK',
        errorMsg: 'Warn msg',
        infoTitle: 'Steam 云同步提醒',
        infoMsg: '如遇云冲突请选择「上传本地文件」',
      },
    })

    expect(wrapper.text()).toContain('Saved OK')
    expect(wrapper.text()).toContain('Warn msg')
    expect(wrapper.get('[data-testid="info-toast"]').text()).toContain('Steam 云同步提醒')
    expect(wrapper.get('[data-testid="info-toast"]').text()).toContain('上传本地文件')

    const closeBtns = wrapper.findAll('.toast-close-btn')
    await closeBtns[0].trigger('click')
    await closeBtns[1].trigger('click')
    await closeBtns[2].trigger('click')

    expect(wrapper.emitted('dismiss-success')).toHaveLength(1)
    expect(wrapper.emitted('dismiss-info')).toHaveLength(1)
    expect(wrapper.emitted('dismiss-error')).toHaveLength(1)
    wrapper.unmount()
  })

  it('SnapshotsModal cancels inline note edit on first Escape and closes on second Escape', async () => {
    const saveNote = vi.fn().mockResolvedValue(true)
    const wrapper = mount(SnapshotsModal, {
      props: {
        visible: true,
        selectedUser: sampleUser,
        selectedAccountId: '123456',
        snapshots: sampleSnapshots,
        snapshotsLoading: false,
        actionLoading: false,
        diffLoading: false,
        newSnapshotNote: '',
        compareBaseId: '',
        saveNote,
      },
    })

    // Enter inline note edit mode on first snapshot
    await wrapper.find('.snap-note-edit-btn').trigger('click')
    expect(wrapper.find('.snap-inline-note-input').exists()).toBe(true)

    // First Escape cancels note editing, must NOT emit close
    pressEscape()
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.snap-inline-note-input').exists()).toBe(false)
    expect(wrapper.emitted('close')).toBeUndefined()

    // Second Escape closes the modal
    pressEscape()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    // Inline save calls saveNote and exits edit mode on success
    await wrapper.find('.snap-note-edit-btn').trigger('click')
    await wrapper.find('.snap-inline-note-input').setValue('Updated note')
    await wrapper.find('.snap-note-edit-row .btn-winui-primary').trigger('click')
    await flushPromises()
    expect(saveNote).toHaveBeenCalledWith(sampleSnapshots[0], 'Updated note')
    expect(wrapper.find('.snap-inline-note-input').exists()).toBe(false)

    wrapper.unmount()
  })

  it('LaunchOptionsModal respects LIFO Escape stack between editor and Steam exit prompt', async () => {
    const wrapper = mount(LaunchOptionsModal, {
      props: {
        visible: true,
        steamPromptVisible: false,
        modelValue: '-freq 240 +fps_max 0',
        selectedUser: sampleUser,
        selectedAccountId: '123456',
        actionLoading: false,
      },
    })

    const activeChips = wrapper.findAll('.preset-chip.active')
    expect(activeChips).toHaveLength(2)

    // Open Steam exit confirmation on top of LaunchOptions editor
    await wrapper.setProps({ steamPromptVisible: true })
    pressEscape()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('confirm-steam-exit')).toEqual([[false]])
    expect(wrapper.emitted('close')).toBeUndefined()

    // Once Steam prompt closes, Escape dismisses LaunchOptions editor
    await wrapper.setProps({ steamPromptVisible: false })
    pressEscape()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    wrapper.unmount()
  })

  it('LaunchOptionsModal supports collapsible multi-select sync to other accounts with diff preview', async () => {
    const otherUser1: UserCardInfo = {
      ...sampleUser,
      account_id: '222222',
      username: 'SmurfAcc',
    }
    const otherUser2: UserCardInfo = {
      ...sampleUser,
      account_id: '333333',
      username: 'AlreadySyncedAcc',
    }

    const wrapper = mount(LaunchOptionsModal, {
      props: {
        visible: true,
        steamPromptVisible: false,
        modelValue: '-freq 240 +exec autoexec.cfg',
        selectedUser: sampleUser,
        selectedAccountId: '123456',
        actionLoading: false,
        users: [sampleUser, otherUser1, otherUser2],
        accountLaunchOptions: {
          '222222': '-novid -freq 144',
          '333333': '-freq 240 +exec autoexec.cfg',
        },
        syncOptionsLoading: false,
      },
    })

    // Collapsed by default
    const toggleBtn = wrapper.find('[data-testid="sync-accounts-toggle"]')
    expect(toggleBtn.exists()).toBe(true)
    expect(wrapper.find('[data-testid="sync-accounts-panel"]').exists()).toBe(false)

    // Expand sync panel -> emits load-sync-options and renders nicknames + diff preview
    await toggleBtn.trigger('click')
    expect(wrapper.emitted('load-sync-options')).toHaveLength(1)
    const panel = wrapper.find('[data-testid="sync-accounts-panel"]')
    expect(panel.exists()).toBe(true)
    expect(panel.text()).toContain('SmurfAcc')
    expect(panel.text()).toContain('AlreadySyncedAcc')
    expect(panel.text()).toContain('已一致')
    expect(panel.text()).toContain('+exec autoexec.cfg')
    expect(panel.text()).toContain('-novid')

    // Select SmurfAcc and click Save -> emits save with ['222222']
    await wrapper.find('[data-testid="sync-account-222222"]').setValue(true)
    await wrapper.find('.launch-modal-footer .btn-primary').trigger('click')
    expect(wrapper.emitted('save')?.[0]).toEqual([['222222']])

    wrapper.unmount()
  })

  it('SwitchAccountModal renders account info and closes on Escape', async () => {
    const wrapper = mount(SwitchAccountModal, {
      props: {
        visible: true,
        targetUser: sampleUser,
        loading: false,
      },
    })

    expect(wrapper.text()).toContain('PlayerOne')
    expect(wrapper.text()).toContain('player_one')

    await wrapper.find('.btn-primary').trigger('click')
    expect(wrapper.emitted('confirm')).toHaveLength(1)

    pressEscape()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    wrapper.unmount()
  })

  it('AccountMasterPanel isolates action clicks from row selection and forwards sidebar events', async () => {
    const wrapper = mount(AccountMasterPanel, {
      props: {
        isSteamActive: true,
        steamCheckLoading: false,
        steamActionLoading: false,
        steamPath: 'C:\\Steam',
        backupPath: 'D:\\Backups',
        users: [sampleUser],
        filteredUsers: [sampleUser],
        loading: false,
        selectedAccountId: '',
        backedUpAccounts: ['123456'],
        searchQuery: '',
        filterMode: 'all',
        rememberedCount: 1,
        backedUpCount: 1,
        editingAccountId: null,
        editingNoteText: '',
        copySuccessId: null,
      },
    })

    await wrapper.find('.btn-copy-id').trigger('click')
    expect(wrapper.emitted('copy-account-id')?.[0]?.[0]).toBe('123456')
    expect(wrapper.emitted('select-user')).toBeUndefined()

    await wrapper.find('.btn-switch-account').trigger('click')
    expect(wrapper.emitted('switch-account')?.[0]?.[0]).toEqual(sampleUser)
    expect(wrapper.emitted('select-user')).toBeUndefined()

    await wrapper.find('.account-card').trigger('click')
    expect(wrapper.emitted('select-user')?.[0]?.[0]).toEqual(sampleUser)

    await wrapper.find('.btn-shutdown').trigger('click')
    expect(wrapper.emitted('shutdown-steam')).toHaveLength(1)

    wrapper.unmount()
  })

  it('LocalCommandBar disables user-scoped buttons without selected user and emits portable ZIP + profile + command actions', async () => {
    const wrapper = mount(LocalCommandBar, {
      props: { hasSelectedUser: false, snapshotCount: 3, netcafeActive: false },
    })

    const buttons = wrapper.findAll('.command-bar-btn')
    expect(buttons).toHaveLength(7)
    expect(buttons[0].attributes('disabled')).toBeDefined()
    expect(buttons[1].attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="cmd-scene-profiles"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-testid="cmd-smurf-clone"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-testid="cmd-netcafe-mode"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-testid="cmd-export-portable"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-testid="cmd-import-portable"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('.command-badge').text()).toBe('3')
    expect(wrapper.get('[data-testid="cmd-netcafe-mode"]').classes()).not.toContain('is-netcafe-active')

    await wrapper.setProps({ hasSelectedUser: true, netcafeActive: true })
    expect(wrapper.get('[data-testid="cmd-netcafe-mode"]').classes()).toContain('is-netcafe-active')

    await buttons[0].trigger('click')
    await buttons[1].trigger('click')
    await wrapper.get('[data-testid="cmd-scene-profiles"]').trigger('click')
    await wrapper.get('[data-testid="cmd-smurf-clone"]').trigger('click')
    await wrapper.get('[data-testid="cmd-netcafe-mode"]').trigger('click')
    await wrapper.get('[data-testid="cmd-export-portable"]').trigger('click')
    await wrapper.get('[data-testid="cmd-import-portable"]').trigger('click')

    expect(wrapper.emitted('open-text-editor')).toHaveLength(1)
    expect(wrapper.emitted('open-snapshots')).toHaveLength(1)
    expect(wrapper.emitted('open-scene-profiles')).toHaveLength(1)
    expect(wrapper.emitted('open-smurf-clone')).toHaveLength(1)
    expect(wrapper.emitted('open-netcafe-mode')).toHaveLength(1)
    expect(wrapper.emitted('export-portable')).toHaveLength(1)
    expect(wrapper.emitted('import-portable')).toHaveLength(1)
    wrapper.unmount()
  })

  it('SwitchAccountModal supports optional launch CS2 with PerfectWorld / Worldwide server choice', async () => {
    const wrapper = mount(SwitchAccountModal, {
      props: {
        visible: true,
        targetUser: sampleUser,
        loading: false,
        defaultLaunchCS2: true,
        defaultLaunchServer: 'perfectworld',
      },
    })

    expect(wrapper.find('[data-testid="switch-server-picker"]').exists()).toBe(true)
    await wrapper.get('[data-testid="switch-server-worldwide"]').trigger('click')
    await wrapper.get('[data-testid="switch-confirm-btn"]').trigger('click')

    expect(wrapper.emitted('confirm')?.[0]).toEqual([
      { launchCS2: true, serverMode: 'worldwide' },
    ])

    // Unchecking launch CS2 hides server picker and emits launchCS2: false
    await wrapper.get('[data-testid="switch-launch-cs2-checkbox"]').setValue(false)
    expect(wrapper.find('[data-testid="switch-server-picker"]').exists()).toBe(false)
    await wrapper.get('[data-testid="switch-confirm-btn"]').trigger('click')
    expect(wrapper.emitted('confirm')?.[1]).toEqual([
      { launchCS2: false, serverMode: '' },
    ])

    wrapper.unmount()
  })

  it('SwitchAccountModal warns non-blockingly on launch server conflict and clears on toggle or default mode', async () => {
    wailsMocks.checkSwitchLaunchConflict.mockResolvedValueOnce({
      account_id: '123456',
      requested_mode: 'perfectworld',
      existing_flag: '-worldwide',
      existing_mode: 'worldwide',
      has_conflict: true,
      launch_options: '-worldwide -freq 240',
      message: 'conflict',
    })

    const wrapper = mount(SwitchAccountModal, {
      props: {
        visible: true,
        targetUser: sampleUser,
        loading: false,
        defaultLaunchCS2: true,
        defaultLaunchServer: 'perfectworld',
      },
    })
    await flushPromises()

    expect(wailsMocks.checkSwitchLaunchConflict).toHaveBeenCalledWith('123456', 'perfectworld')
    const banner = wrapper.get('[data-testid="switch-launch-conflict-banner"]')
    expect(banner.text()).toContain('localconfig.vdf')
    expect(banner.text()).toContain('-worldwide')
    expect(banner.text()).toContain('-perfectworld')

    // Warning is strictly non-blocking: confirm button stays enabled and emits confirm
    const confirmBtn = wrapper.get('[data-testid="switch-confirm-btn"]')
    expect(confirmBtn.attributes('disabled')).toBeUndefined()
    await confirmBtn.trigger('click')
    expect(wrapper.emitted('confirm')?.[0]).toEqual([
      { launchCS2: true, serverMode: 'perfectworld' },
    ])

    // Switching to serverMode === '' clears banner without extra backend call
    wailsMocks.checkSwitchLaunchConflict.mockClear()
    await wrapper.get('[data-testid="switch-server-default"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="switch-launch-conflict-banner"]').exists()).toBe(false)
    expect(wailsMocks.checkSwitchLaunchConflict).not.toHaveBeenCalled()

    // Switching back to worldwide with conflict shows banner again, then unchecking launchCS2 clears it
    wailsMocks.checkSwitchLaunchConflict.mockResolvedValueOnce({
      account_id: '123456',
      requested_mode: 'worldwide',
      existing_flag: '-perfectworld',
      existing_mode: 'perfectworld',
      has_conflict: true,
      launch_options: '-perfectworld',
      message: 'conflict',
    })
    await wrapper.get('[data-testid="switch-server-worldwide"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="switch-launch-conflict-banner"]').text()).toContain('-perfectworld')
    expect(wrapper.get('[data-testid="switch-launch-conflict-banner"]').text()).toContain('-worldwide')

    await wrapper.get('[data-testid="switch-launch-cs2-checkbox"]').setValue(false)
    await flushPromises()
    expect(wrapper.find('[data-testid="switch-launch-conflict-banner"]').exists()).toBe(false)

    wrapper.unmount()
  })

  it('SwitchAccountModal ignores stale async conflict responses after server mode changes or launch toggle turns off', async () => {
    let resolveSlowPW!: (val: SwitchLaunchConflict) => void
    let resolveFastWW!: (val: SwitchLaunchConflict) => void

    wailsMocks.checkSwitchLaunchConflict
      .mockImplementationOnce(
        () =>
          new Promise<SwitchLaunchConflict>((resolve) => {
            resolveSlowPW = resolve
          })
      )
      .mockImplementationOnce(
        () =>
          new Promise<SwitchLaunchConflict>((resolve) => {
            resolveFastWW = resolve
          })
      )

    const wrapper = mount(SwitchAccountModal, {
      props: {
        visible: true,
        targetUser: sampleUser,
        loading: false,
        defaultLaunchCS2: true,
        defaultLaunchServer: 'perfectworld',
      },
    })

    // User switches to worldwide before perfectworld request resolves
    await wrapper.get('[data-testid="switch-server-worldwide"]').trigger('click')

    // Fast worldwide response settles cleanly with no conflict
    resolveFastWW({
      account_id: '123456',
      requested_mode: 'worldwide',
      existing_flag: '-worldwide',
      existing_mode: 'worldwide',
      has_conflict: false,
      launch_options: '-worldwide',
      message: '',
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="switch-launch-conflict-banner"]').exists()).toBe(false)

    // Stale perfectworld response arrives late with has_conflict: true -> MUST be ignored
    resolveSlowPW({
      account_id: '123456',
      requested_mode: 'perfectworld',
      existing_flag: '-worldwide',
      existing_mode: 'worldwide',
      has_conflict: true,
      launch_options: '-worldwide',
      message: 'stale conflict',
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="switch-launch-conflict-banner"]').exists()).toBe(false)

    // Also guard late resolution after launchCS2 is unchecked
    let resolveLateOff!: (val: SwitchLaunchConflict) => void
    wailsMocks.checkSwitchLaunchConflict.mockImplementationOnce(
      () =>
        new Promise<SwitchLaunchConflict>((resolve) => {
          resolveLateOff = resolve
        })
    )
    await wrapper.get('[data-testid="switch-server-perfectworld"]').trigger('click')
    await wrapper.get('[data-testid="switch-launch-cs2-checkbox"]').setValue(false)
    resolveLateOff({
      account_id: '123456',
      requested_mode: 'perfectworld',
      existing_flag: '-worldwide',
      existing_mode: 'worldwide',
      has_conflict: true,
      launch_options: '-worldwide',
      message: 'stale after off',
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="switch-launch-conflict-banner"]').exists()).toBe(false)

    wrapper.unmount()
  })
})
