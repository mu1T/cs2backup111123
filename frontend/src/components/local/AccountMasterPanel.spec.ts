import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import type { UserCardInfo } from '../../types'

const wailsMocks = vi.hoisted(() => ({
  saveUserTags: vi.fn<(accountID: string, tags: string[]) => Promise<string[]>>(),
}))

vi.mock('../../utils/wails', () => wailsMocks)

import AccountMasterPanel from './AccountMasterPanel.vue'

function makeUser(over: Partial<UserCardInfo> = {}): UserCardInfo {
  return {
    account_id: '1001',
    steam64: '76561198000001001',
    username: 'MainPlayer',
    account_name: 'main_player',
    remember_password: true,
    is_recent: false,
    avatar_url: '',
    notes: '',
    tags: [],
    last_backup_at: '',
    snapshot_count: 0,
    ...over,
  }
}

function mountPanel(users: UserCardInfo[], over: Record<string, unknown> = {}) {
  return mount(AccountMasterPanel, {
    props: {
      isSteamActive: false,
      steamCheckLoading: false,
      steamActionLoading: false,
      steamPath: 'C:\\Steam',
      backupPath: 'D:\\Backups',
      users,
      filteredUsers: users,
      loading: false,
      selectedAccountId: users[0]?.account_id || '',
      backedUpAccounts: [],
      searchQuery: '',
      filterMode: 'all',
      rememberedCount: users.filter((u) => u.remember_password).length,
      backedUpCount: 0,
      editingAccountId: null,
      editingNoteText: '',
      copySuccessId: null,
      ...over,
    },
  })
}

describe('AccountMasterPanel 备份时间与标签管理', () => {
  beforeEach(() => {
    wailsMocks.saveUserTags.mockReset()
  })

  it('账号卡片展示上次备份相对时间，超过 14 天或从未备份带警告态', () => {
    const twoDaysAgo = new Date(Date.now() - 2 * 86_400_000).toISOString()
    const twentyDaysAgo = new Date(Date.now() - 20 * 86_400_000).toISOString()
    const users = [
      makeUser({ account_id: '1001', username: 'Fresh', last_backup_at: twoDaysAgo, snapshot_count: 3 }),
      makeUser({ account_id: '1002', username: 'Stale', last_backup_at: twentyDaysAgo, snapshot_count: 1 }),
      makeUser({ account_id: '1003', username: 'Never', last_backup_at: '' }),
    ]

    const wrapper = mountPanel(users, { backedUpAccounts: ['1001', '1002'] })

    const freshBadge = wrapper.get('[data-testid="backup-age-1001"]')
    expect(freshBadge.text()).toContain('上次备份 · 2 天前')
    expect(freshBadge.classes()).not.toContain('is-stale')
    expect(freshBadge.attributes('title')).toContain('共 3 个快照')

    const staleBadge = wrapper.get('[data-testid="backup-age-1002"]')
    expect(staleBadge.text()).toContain('上次备份 · 20 天前')
    expect(staleBadge.classes()).toContain('is-stale')

    const neverBadge = wrapper.get('[data-testid="backup-age-1003"]')
    expect(neverBadge.text()).toContain('还没备份过')
    expect(neverBadge.classes()).toContain('is-stale')

    wrapper.unmount()
  })

  it('标签筛选条展示所有已用标签和「全部」，点击按标签过滤并支持重置', async () => {
    const users = [
      makeUser({ account_id: '1001', username: 'Alpha', tags: ['大号', '5E'] }),
      makeUser({ account_id: '1002', username: 'Beta', tags: ['小号', '5E'] }),
      makeUser({ account_id: '1003', username: 'Gamma', tags: ['国服'] }),
    ]
    const wrapper = mountPanel(users)

    const filterRow = wrapper.get('[data-testid="tag-filter-row"]')
    expect(filterRow.text()).toContain('全部')
    expect(filterRow.text()).toContain('大号')
    expect(filterRow.text()).toContain('5E')
    expect(filterRow.text()).toContain('小号')
    expect(filterRow.text()).toContain('国服')

    // 点「5E」筛选出 Alpha 和 Beta
    await wrapper.get('[data-testid="tag-filter-5E"]').trigger('click')
    expect(wrapper.findAll('.account-card')).toHaveLength(2)
    expect(wrapper.text()).toContain('Alpha')
    expect(wrapper.text()).toContain('Beta')
    expect(wrapper.text()).not.toContain('Gamma')

    // 叠加外部搜索过滤结果（filteredUsers 只剩 Gamma）→ 显示空匹配态，点击重置恢复
    await wrapper.setProps({ filteredUsers: [users[2]], searchQuery: 'Gamma' })
    expect(wrapper.find('.master-no-results-card').exists()).toBe(true)
    expect(wrapper.find('.no-res-text').text()).toContain('5E')

    await wrapper.find('.btn-clear-link').trigger('click')
    expect(wrapper.emitted('reset-filters')).toHaveLength(1)
    expect(wrapper.findAll('.account-card')).toHaveLength(1)

    // 恢复全部 filteredUsers 后应展示全部 3 个账号
    await wrapper.setProps({ filteredUsers: users, searchQuery: '' })
    expect(wrapper.findAll('.account-card')).toHaveLength(3)

    wrapper.unmount()
  })

  it('行内标签编辑器支持预设、自定义输入、16字与6标签限制，并反映后端返回列表', async () => {
    const user = makeUser({ account_id: '1001', username: 'Alpha', tags: ['大号'] })
    wailsMocks.saveUserTags.mockResolvedValue(['大号', '5E', '练枪'])

    const wrapper = mountPanel([user])

    // 打开编辑器不应冒泡选中账号
    await wrapper.get('[data-testid="btn-edit-tags-1001"]').trigger('click')
    expect(wrapper.emitted('select-user')).toBeUndefined()
    expect(wrapper.find('[data-testid="tag-editor-1001"]').exists()).toBe(true)

    // 6 个预设芯片都在
    for (const preset of ['大号', '小号', '国服', '国际服', '5E', '完美']) {
      expect(wrapper.find(`[data-testid="tag-preset-${preset}"]`).exists()).toBe(true)
    }

    // 超过 16 字的自定义标签被前端拦截
    await wrapper.get('[data-testid="tag-custom-input"]').setValue('一二三四五六七八九十一二三四五六七')
    await wrapper.get('[data-testid="btn-tag-add"]').trigger('click')
    expect(wrapper.get('[data-testid="tag-editor-error"]').text()).toContain('最多 16 个字')

    // 添加 5 个新标签达到 6 个上限后再点第 7 个应被拦截
    await wrapper.get('[data-testid="tag-preset-5E"]').trigger('click')
    await wrapper.get('[data-testid="tag-preset-国服"]').trigger('click')
    await wrapper.get('[data-testid="tag-preset-完美"]').trigger('click')
    await wrapper.get('[data-testid="tag-preset-小号"]').trigger('click')
    await wrapper.get('[data-testid="tag-preset-国际服"]').trigger('click')
    expect(wrapper.findAll('[data-testid="tag-draft-chip"]')).toHaveLength(6)

    await wrapper.get('[data-testid="tag-custom-input"]').setValue('第七个')
    await wrapper.get('[data-testid="btn-tag-add"]').trigger('click')
    expect(wrapper.get('[data-testid="tag-editor-error"]').text()).toContain('最多只能添加 6 个标签')

    // 清空输入框，删掉多余草稿只保留 大号、5E 并添加 练枪 后保存
    await wrapper.get('[data-testid="tag-custom-input"]').setValue('')
    await wrapper.get('[data-testid="tag-preset-国服"]').trigger('click')
    await wrapper.get('[data-testid="tag-preset-完美"]').trigger('click')
    await wrapper.get('[data-testid="tag-preset-小号"]').trigger('click')
    await wrapper.get('[data-testid="tag-preset-国际服"]').trigger('click')
    await wrapper.get('[data-testid="tag-custom-input"]').setValue('练枪')
    await wrapper.get('[data-testid="btn-tag-add"]').trigger('click')

    await wrapper.get('[data-testid="btn-tag-save"]').trigger('click')
    await flushPromises()

    expect(wailsMocks.saveUserTags).toHaveBeenCalledWith('1001', ['大号', '5E', '练枪'])
    expect(wrapper.find('[data-testid="tag-editor-1001"]').exists()).toBe(false)

    // 展示与筛选条同步更新为后端返回列表，通过 tags-saved 通知父组件而不直接变更 props
    const chips = wrapper.findAll('[data-testid="account-tag-1001"]').map((el) => el.text())
    expect(chips).toEqual(['大号', '5E', '练枪'])
    expect(wrapper.emitted('tags-saved')).toEqual([['1001', ['大号', '5E', '练枪']]])
    expect(user.tags).toEqual(['大号'])
    expect(wrapper.find('[data-testid="tag-filter-练枪"]').exists()).toBe(true)

    wrapper.unmount()
  })

  it('保存标签失败时保留编辑器并展示错误提示', async () => {
    const user = makeUser({ account_id: '1001', username: 'Alpha', tags: ['大号'] })
    wailsMocks.saveUserTags.mockRejectedValue(new Error('写入失败'))

    const wrapper = mountPanel([user])
    await wrapper.get('[data-testid="btn-edit-tags-1001"]').trigger('click')
    await wrapper.get('[data-testid="tag-preset-5E"]').trigger('click')
    await wrapper.get('[data-testid="btn-tag-save"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="tag-editor-1001"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="tag-editor-error"]').text()).toContain('写入失败')
    expect(user.tags).toEqual(['大号'])

    wrapper.unmount()
  })
})
