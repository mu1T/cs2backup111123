import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { resetEscapeStackForTesting } from '../../utils/modalStack'
import type { SnapshotInfo, UserCardInfo } from '../../types'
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

  it('LocalCommandBar disables user-scoped buttons without selected user and emits portable ZIP + command actions', async () => {
    const wrapper = mount(LocalCommandBar, {
      props: { hasSelectedUser: false, snapshotCount: 3 },
    })

    const buttons = wrapper.findAll('.command-bar-btn')
    expect(buttons).toHaveLength(4)
    expect(buttons[0].attributes('disabled')).toBeDefined()
    expect(buttons[1].attributes('disabled')).toBeDefined()
    expect(buttons[2].attributes('disabled')).toBeUndefined()
    expect(buttons[3].attributes('disabled')).toBeUndefined()
    expect(wrapper.find('.command-badge').text()).toBe('3')

    await wrapper.setProps({ hasSelectedUser: true })
    await buttons[0].trigger('click')
    await buttons[1].trigger('click')
    await wrapper.get('[data-testid="cmd-export-portable"]').trigger('click')
    await wrapper.get('[data-testid="cmd-import-portable"]').trigger('click')

    expect(wrapper.emitted('open-text-editor')).toHaveLength(1)
    expect(wrapper.emitted('open-snapshots')).toHaveLength(1)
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
})
