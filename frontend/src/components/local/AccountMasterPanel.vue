<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { UserCardInfo } from '../../types'
import type { AccountFilterMode } from '../../composables/useAccounts'
import SvgIcon from '../SvgIcon.vue'
import SteamEnvHeader from './SteamEnvHeader.vue'
import defaultAvatar from '../../assets/default_avatar.jpg'
import {
  countTagChars,
  describeBackupAge,
  MAX_TAG_LENGTH,
  MAX_TAGS_PER_ACCOUNT,
  PRESET_ACCOUNT_TAGS,
} from '../../utils/accountSummary'

const props = defineProps<{
  isSteamActive: boolean
  steamCheckLoading: boolean
  steamActionLoading: boolean
  steamPath: string
  backupPath: string
  users: UserCardInfo[]
  filteredUsers: UserCardInfo[]
  loading: boolean
  selectedAccountId: string
  backedUpAccounts: string[]
  searchQuery: string
  filterMode: AccountFilterMode
  rememberedCount: number
  backedUpCount: number
  editingAccountId: string | null
  editingNoteText: string
  copySuccessId: string | null
}>()

const emit = defineEmits<{
  (e: 'shutdown-steam'): void
  (e: 'start-steam'): void
  (e: 'check-steam-status'): void
  (e: 'open-steam-explorer'): void
  (e: 'open-backup-explorer'): void
  (e: 'update:searchQuery', value: string): void
  (e: 'set-filter', mode: AccountFilterMode): void
  (e: 'reload-users'): void
  (e: 'auto-detect'): void
  (e: 'reset-filters'): void
  (e: 'select-user', user: UserCardInfo): void
  (e: 'switch-account', user: UserCardInfo): void
  (e: 'copy-account-id', accountId: string, event: Event): void
  (e: 'update:editingNoteText', value: string): void
  (e: 'start-edit-note', user: UserCardInfo, event: Event): void
  (e: 'save-note', user: UserCardInfo, event: Event): void
  (e: 'cancel-edit-note', event: Event): void
}>()

const selectedTag = ref('')
const localTagsByAccount = ref<Record<string, string[]>>({})

const editingTagsAccountId = ref<string | null>(null)
const draftTags = ref<string[]>([])
const customTagInput = ref('')
const tagEditorError = ref('')
const savingTags = ref(false)

watch(
  () => props.users,
  () => {
    localTagsByAccount.value = {}
  },
)

const getTagsForUser = (u: UserCardInfo): string[] => {
  if (Object.prototype.hasOwnProperty.call(localTagsByAccount.value, u.account_id)) {
    return localTagsByAccount.value[u.account_id]
  }
  return u.tags || []
}

const availableTags = computed<string[]>(() => {
  const seen = new Set<string>()
  const result: string[] = []
  for (const u of props.users) {
    for (const tag of getTagsForUser(u)) {
      const trimmed = tag.trim()
      if (!trimmed || seen.has(trimmed)) continue
      seen.add(trimmed)
      result.push(trimmed)
    }
  }
  return result
})

watch(availableTags, (tags) => {
  if (selectedTag.value && !tags.includes(selectedTag.value)) {
    selectedTag.value = ''
  }
})

const displayedUsers = computed(() => {
  const tag = selectedTag.value
  if (!tag) return props.filteredUsers
  return props.filteredUsers.filter((u) => getTagsForUser(u).includes(tag))
})

const noResultsText = computed(() => {
  if (selectedTag.value) {
    return `没有带「${selectedTag.value}」标签的匹配账号`
  }
  if (props.filterMode === 'remembered') return '当前没有记住密码的账号'
  if (props.filterMode === 'backed_up') return '当前没有已备份的账号'
  return `无匹配「${props.searchQuery}」的账号`
})

const toggleTagFilter = (tag: string) => {
  selectedTag.value = selectedTag.value === tag ? '' : tag
}

const handleResetFilters = () => {
  selectedTag.value = ''
  emit('reset-filters')
}

const getBackupAge = (u: UserCardInfo) => {
  const info = describeBackupAge(u.last_backup_at, props.backedUpAccounts.includes(u.account_id))
  const snapshotSuffix =
    info.hasTimestamp && u.snapshot_count && u.snapshot_count > 0
      ? `（共 ${u.snapshot_count} 个快照）`
      : ''
  return {
    ...info,
    title: `${info.exactTimeTitle}${snapshotSuffix}`,
  }
}

const hasTagCaseInsensitive = (list: string[], candidate: string) =>
  list.some((item) => item.toLowerCase() === candidate.toLowerCase())

const openTagEditor = (u: UserCardInfo) => {
  if (savingTags.value) return
  if (editingTagsAccountId.value === u.account_id) {
    closeTagEditor()
    return
  }
  editingTagsAccountId.value = u.account_id
  draftTags.value = [...getTagsForUser(u)]
  customTagInput.value = ''
  tagEditorError.value = ''
}

const closeTagEditor = () => {
  if (savingTags.value) return
  editingTagsAccountId.value = null
  draftTags.value = []
  customTagInput.value = ''
  tagEditorError.value = ''
}

const togglePresetTag = (preset: string) => {
  if (savingTags.value) return
  const existingIdx = draftTags.value.findIndex((t) => t.toLowerCase() === preset.toLowerCase())
  if (existingIdx !== -1) {
    draftTags.value = draftTags.value.filter((_, idx) => idx !== existingIdx)
    tagEditorError.value = ''
    return
  }
  if (draftTags.value.length >= MAX_TAGS_PER_ACCOUNT) {
    tagEditorError.value = `最多只能添加 ${MAX_TAGS_PER_ACCOUNT} 个标签`
    return
  }
  draftTags.value = [...draftTags.value, preset]
  tagEditorError.value = ''
}

const removeDraftTag = (tag: string) => {
  if (savingTags.value) return
  draftTags.value = draftTags.value.filter((t) => t !== tag)
  tagEditorError.value = ''
}

const addCustomTag = (): boolean => {
  const trimmed = customTagInput.value.trim()
  if (!trimmed) return true
  if (countTagChars(trimmed) > MAX_TAG_LENGTH) {
    tagEditorError.value = `单个标签最多 ${MAX_TAG_LENGTH} 个字`
    return false
  }
  if (hasTagCaseInsensitive(draftTags.value, trimmed)) {
    tagEditorError.value = '这个标签已经有了'
    return false
  }
  if (draftTags.value.length >= MAX_TAGS_PER_ACCOUNT) {
    tagEditorError.value = `最多只能添加 ${MAX_TAGS_PER_ACCOUNT} 个标签`
    return false
  }
  draftTags.value = [...draftTags.value, trimmed]
  customTagInput.value = ''
  tagEditorError.value = ''
  return true
}

const customInputCharCount = computed(() => countTagChars(customTagInput.value.trim()))

const handleSaveTags = async (u: UserCardInfo) => {
  if (savingTags.value) return
  if (customTagInput.value.trim() && !addCustomTag()) {
    return
  }
  savingTags.value = true
  tagEditorError.value = ''
  try {
    const { saveUserTags } = await import('../../utils/wails')
    const saved = await saveUserTags(u.account_id, [...draftTags.value])
    const finalTags = Array.isArray(saved) ? saved : []
    localTagsByAccount.value = {
      ...localTagsByAccount.value,
      [u.account_id]: finalTags,
    }
    // 同步更新响应式账号对象，右侧详情卡直接拿到最新标签
    u.tags = finalTags
    const matched = props.users.find((item) => item.account_id === u.account_id)
    if (matched && matched !== u) {
      matched.tags = finalTags
    }
    editingTagsAccountId.value = null
    draftTags.value = []
    customTagInput.value = ''
  } catch (err: unknown) {
    tagEditorError.value = `保存标签失败：${(err as Error)?.message || String(err)}`
  } finally {
    savingTags.value = false
  }
}
</script>

<template>
  <!-- Master Panel (Left, fixed ~360px) -->
  <aside class="workbench-master">
    <SteamEnvHeader
      :is-steam-active="isSteamActive"
      :steam-check-loading="steamCheckLoading"
      :steam-action-loading="steamActionLoading"
      :steam-path="steamPath"
      :backup-path="backupPath"
      @shutdown-steam="emit('shutdown-steam')"
      @start-steam="emit('start-steam')"
      @check-steam-status="emit('check-steam-status')"
      @open-steam-explorer="emit('open-steam-explorer')"
      @open-backup-explorer="emit('open-backup-explorer')"
    />

    <!-- Section 2: Account Search & Filter Bar -->
    <div class="master-search-bar master-header-panel">
      <div class="search-input-box">
        <SvgIcon name="search" size="14" class="search-box-icon" />
        <input
          :value="searchQuery"
          type="text"
          class="search-text-input"
          placeholder="搜索玩家、SteamID、备注、标签..."
          @input="emit('update:searchQuery', ($event.target as HTMLInputElement).value)"
        />
        <button
          v-if="searchQuery"
          class="btn-clear-search"
          title="清空搜索"
          @click="emit('update:searchQuery', '')"
        >
          <SvgIcon name="close" size="11" />
        </button>
      </div>

      <div class="filter-segments" role="group" aria-label="账号筛选">
        <button
          class="filter-seg"
          :class="{ active: filterMode === 'all' }"
          @click="emit('set-filter', 'all')"
        >
          全部 <span class="seg-count">{{ users.length }}</span>
        </button>
        <button
          class="filter-seg"
          :class="{ active: filterMode === 'remembered' }"
          title="仅显示已记住密码、可免密切换的账号"
          @click="emit('set-filter', 'remembered')"
        >
          可登录 <span class="seg-count">{{ rememberedCount }}</span>
        </button>
        <button
          class="filter-seg"
          :class="{ active: filterMode === 'backed_up' }"
          title="仅显示本地已建立备份的账号"
          @click="emit('set-filter', 'backed_up')"
        >
          已备份 <span class="seg-count">{{ backedUpCount }}</span>
        </button>
        <button
          class="btn-refresh-users"
          :disabled="loading"
          title="重新扫描 Steam 账号"
          @click="emit('reload-users')"
        >
          <SvgIcon name="refresh" size="12" :class="{ spinning: loading }" />
        </button>
      </div>

      <!-- 标签筛选条：有标签在用时展示 -->
      <div
        v-if="availableTags.length > 0"
        class="tag-filter-row"
        role="group"
        aria-label="按标签筛选"
        data-testid="tag-filter-row"
      >
        <SvgIcon name="tag" size="11" class="tag-filter-icon" />
        <button
          type="button"
          class="tag-filter-chip"
          :class="{ active: selectedTag === '' }"
          data-testid="tag-filter-all"
          @click="selectedTag = ''"
        >
          全部
        </button>
        <button
          v-for="tag in availableTags"
          :key="tag"
          type="button"
          class="tag-filter-chip"
          :class="{ active: selectedTag === tag }"
          :data-testid="`tag-filter-${tag}`"
          :title="`只看带「${tag}」标签的账号`"
          @click="toggleTagFilter(tag)"
        >
          {{ tag }}
        </button>
      </div>
    </div>

    <!-- Section 3: Master Accounts List (Scrollable) -->
    <div class="master-accounts-scroll">
      <!-- Loading State -->
      <div v-if="loading && users.length === 0" class="master-loading-card">
        <div class="spinner-small"></div>
        <span>正在扫描本地 Steam 账号...</span>
      </div>

      <!-- Empty State (No accounts or missing steam path) -->
      <div v-else-if="users.length === 0" class="master-empty-card">
        <div class="empty-icon-circle">
          <SvgIcon name="folder" size="24" />
        </div>
        <div class="empty-title">未检测到 Steam 账号</div>
        <p class="empty-desc">
          当前 Steam 目录下还没找到账号数据，确认上面的路径是否正确，或点下面按钮自动查找。
        </p>
        <button class="btn btn-primary btn-sm btn-auto-detect-empty" @click="emit('auto-detect')">
          <SvgIcon name="zap" size="13" />
          <span>自动查找 Steam 目录</span>
        </button>
      </div>

      <!-- No Filter Results -->
      <div v-else-if="displayedUsers.length === 0" class="master-no-results-card">
        <SvgIcon name="search" size="20" class="no-res-icon" />
        <div class="no-res-text">
          {{ noResultsText }}
        </div>
        <button class="btn-clear-link" @click="handleResetFilters">重置筛选条件</button>
      </div>

      <!-- Accounts List -->
      <div v-else class="account-items-list">
        <div
          v-for="u in displayedUsers"
          :key="u.account_id"
          class="account-card"
          :class="{
            'selected-account': selectedAccountId === u.account_id,
            'recent-account': u.is_recent,
          }"
          @click="emit('select-user', u)"
        >
          <!-- Avatar -->
          <div class="account-card-left">
            <div class="avatar-container">
              <!-- 没有头像时用内置默认头像兜底，避免列表里出现一排字母方块 -->
              <img
                :src="u.avatar_url || defaultAvatar"
                :alt="u.username"
                class="user-avatar-img"
              />
              <span v-if="u.is_recent" class="avatar-active-dot" title="当前登录账号"></span>
            </div>
          </div>

          <!-- Card Body -->
          <div class="account-card-body">
            <div class="account-header-line">
              <span class="account-nickname" :title="u.username">
                {{ u.username || '未知玩家' }}
              </span>
              <span v-if="u.is_recent" class="badge-active-recent" title="当前登录玩家 (loginusers.vdf)">
                <span class="dot-pulse"></span>
                <span>当前登录</span>
              </span>
              <span class="account-status-icons">
                <SvgIcon
                  v-if="u.remember_password"
                  name="key"
                  size="12"
                  class="status-icon"
                  title="Steam 已记住密码，可直接切换"
                />
                <SvgIcon
                  v-if="backedUpAccounts.includes(u.account_id)"
                  name="check"
                  size="12"
                  class="status-icon status-icon-ok"
                  title="本地已有备份"
                />
              </span>
              <button
                v-if="!u.is_recent"
                class="btn-switch-account"
                :class="{ 'btn-switch-quick': u.remember_password }"
                :title="u.remember_password ? 'Steam 已记住密码，点一下直接切换登录' : '切换 Steam 登录此账号'"
                @click.stop="emit('switch-account', u)"
              >
                <SvgIcon :name="u.remember_password ? 'zap' : 'user'" size="11" />
                <span>{{ u.remember_password ? '免密登录' : '登录此号' }}</span>
              </button>
            </div>

            <div class="account-ids-line">
              <span class="id-tag mono-font" :title="`AccountID: ${u.account_id}`">
                <span class="id-tag-label">ID:</span>{{ u.account_id }}
              </span>
              <button
                class="btn-copy-id"
                :title="copySuccessId === u.account_id ? '已复制！' : '复制 Account ID'"
                @click.stop="emit('copy-account-id', u.account_id, $event)"
              >
                <SvgIcon :name="copySuccessId === u.account_id ? 'check' : 'copy'" size="11" />
              </button>
              <span class="steam64-tag mono-font" :title="`SteamID64: ${u.steam64}`">
                {{ u.steam64 }}
              </span>
            </div>

            <!-- 备注区不再拦截整行点击：点卡片任意位置都能选中账号，编辑走独立按钮 -->
            <div class="account-note-line">
              <div v-if="editingAccountId === u.account_id" class="note-edit-box" @click.stop>
                <input
                  :value="editingNoteText"
                  type="text"
                  class="note-edit-input"
                  placeholder="备注..."
                  autofocus
                  @input="emit('update:editingNoteText', ($event.target as HTMLInputElement).value)"
                  @keyup.enter="emit('save-note', u, $event)"
                  @keyup.esc="emit('cancel-edit-note', $event)"
                />
                <button class="btn-note-ok" title="保存备注" @click="emit('save-note', u, $event)">
                  <SvgIcon name="check" size="11" />
                </button>
                <button class="btn-note-cancel" title="取消编辑" @click="emit('cancel-edit-note', $event)">
                  <SvgIcon name="close" size="11" />
                </button>
              </div>
              <div v-else class="note-view-box">
                <span v-if="u.notes" class="note-content" :title="u.notes">
                  <SvgIcon name="file-text" size="11" class="note-icon" />
                  <span class="note-str">{{ u.notes }}</span>
                </span>
                <span v-else class="note-empty-action">未添加备注</span>
                <button
                  class="btn-note-edit"
                  :title="u.notes ? '编辑备注' : '添加备注'"
                  :aria-label="u.notes ? '编辑备注' : '添加备注'"
                  @click.stop="emit('start-edit-note', u, $event)"
                >
                  <SvgIcon name="edit" size="10" />
                </button>
              </div>
            </div>

            <!-- 上次备份时间 + 账号标签 -->
            <div class="account-meta-line">
              <span
                class="backup-age-badge"
                :class="{ 'is-stale': getBackupAge(u).stale }"
                :title="getBackupAge(u).title"
                :data-testid="`backup-age-${u.account_id}`"
              >
                <SvgIcon :name="getBackupAge(u).stale ? 'alert-triangle' : 'clock'" size="10" />
                <span>{{ getBackupAge(u).listText }}</span>
              </span>

              <div class="account-tags-group">
                <span
                  v-for="tag in getTagsForUser(u)"
                  :key="tag"
                  class="account-tag-chip"
                  :title="tag"
                  :data-testid="`account-tag-${u.account_id}`"
                >
                  {{ tag }}
                </span>
                <button
                  type="button"
                  class="btn-tag-edit"
                  :class="{ 'has-tags': getTagsForUser(u).length > 0 }"
                  :data-testid="`btn-edit-tags-${u.account_id}`"
                  :title="getTagsForUser(u).length > 0 ? '编辑账号标签' : '给账号加标签'"
                  @click.stop="openTagEditor(u)"
                >
                  <SvgIcon name="tag" size="10" />
                  <span v-if="getTagsForUser(u).length === 0">标签</span>
                </button>
              </div>
            </div>

            <!-- 行内标签编辑器 -->
            <div
              v-if="editingTagsAccountId === u.account_id"
              class="tag-editor-popover"
              :data-testid="`tag-editor-${u.account_id}`"
              @click.stop
            >
              <div class="tag-editor-header">
                <span class="tag-editor-title">编辑标签</span>
                <span class="tag-editor-count mono-font">
                  {{ draftTags.length }}/{{ MAX_TAGS_PER_ACCOUNT }}
                </span>
              </div>

              <div v-if="draftTags.length > 0" class="tag-draft-list">
                <span
                  v-for="tag in draftTags"
                  :key="tag"
                  class="tag-draft-chip"
                  data-testid="tag-draft-chip"
                >
                  <span class="tag-draft-text" :title="tag">{{ tag }}</span>
                  <button
                    type="button"
                    class="tag-draft-remove"
                    :disabled="savingTags"
                    :title="`移除「${tag}」`"
                    :aria-label="`移除 ${tag}`"
                    @click="removeDraftTag(tag)"
                  >
                    <SvgIcon name="close" size="9" />
                  </button>
                </span>
              </div>

              <div class="tag-presets-row" role="group" aria-label="快捷预设标签">
                <button
                  v-for="preset in PRESET_ACCOUNT_TAGS"
                  :key="preset"
                  type="button"
                  class="tag-preset-chip"
                  :class="{ active: hasTagCaseInsensitive(draftTags, preset) }"
                  :data-testid="`tag-preset-${preset}`"
                  :disabled="
                    savingTags ||
                    (!hasTagCaseInsensitive(draftTags, preset) && draftTags.length >= MAX_TAGS_PER_ACCOUNT)
                  "
                  @click="togglePresetTag(preset)"
                >
                  {{ preset }}
                </button>
              </div>

              <div class="tag-custom-row">
                <input
                  v-model="customTagInput"
                  type="text"
                  class="tag-custom-input"
                  data-testid="tag-custom-input"
                  placeholder="自定义标签（回车添加）"
                  :disabled="savingTags"
                  @keydown.enter.prevent="addCustomTag"
                  @keydown.esc.stop="closeTagEditor"
                />
                <button
                  type="button"
                  class="btn-tag-add"
                  data-testid="btn-tag-add"
                  :disabled="savingTags || !customTagInput.trim()"
                  @click="addCustomTag"
                >
                  添加
                </button>
              </div>

              <div v-if="tagEditorError" class="tag-editor-error" data-testid="tag-editor-error">
                {{ tagEditorError }}
              </div>
              <div v-else-if="customInputCharCount > MAX_TAG_LENGTH" class="tag-editor-warn">
                已输入 {{ customInputCharCount }}/{{ MAX_TAG_LENGTH }} 字，超出上限
              </div>

              <div class="tag-editor-actions">
                <button
                  type="button"
                  class="btn-tag-cancel"
                  data-testid="btn-tag-cancel"
                  :disabled="savingTags"
                  @click="closeTagEditor"
                >
                  取消
                </button>
                <button
                  type="button"
                  class="btn-tag-save"
                  data-testid="btn-tag-save"
                  :disabled="savingTags"
                  @click="handleSaveTags(u)"
                >
                  {{ savingTags ? '保存中...' : '保存' }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </aside>
</template>

<style scoped>
/* ============================================================
   Master Panel (Left, fixed ~380px)
   ============================================================ */
.workbench-master {
  width: 344px;
  min-width: 320px;
  max-width: 380px;
  flex-shrink: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  background-color: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  padding: 14px;
  box-sizing: border-box;
  overflow: hidden;
  box-shadow: var(--shadow-card);
}

/* Master Section 2: 搜索与筛选 */
.master-search-bar {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 0 8px;
  flex-shrink: 0;
}

.filter-segments {
  display: flex;
  align-items: center;
  gap: 4px;
}

.filter-seg {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 10px;
  background: transparent;
  border: 1px solid var(--border-control);
  border-radius: var(--radius-pill);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 12px;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.filter-seg:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.filter-seg.active {
  background: var(--accent-subtle);
  border-color: rgba(0, 120, 212, 0.45);
  color: var(--accent-light);
}

.seg-count {
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--color-text-muted);
}

.filter-seg.active .seg-count {
  color: var(--accent-light);
}

.filter-segments .btn-refresh-users {
  margin-left: auto;
}

.search-input-box {
  display: flex;
  align-items: center;
  flex: 1;
  height: var(--control-height);
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-md);
  padding: 0 8px;
  transition: border-color 0.15s ease, background-color 0.15s ease;
}

.search-input-box:focus-within {
  border-color: var(--accent);
  background-color: var(--bg-control-active);
}

.search-box-icon {
  color: var(--color-text-muted);
  margin-right: 6px;
  flex-shrink: 0;
}

.search-text-input {
  flex: 1;
  background: transparent;
  border: none;
  outline: none;
  font-size: 12px;
  font-family: var(--font-sans);
  color: var(--color-text);
  padding: 0;
}

.search-text-input::placeholder {
  color: var(--color-text-muted);
}

.btn-clear-search {
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 2px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-xs);
  transition: color 0.15s ease;
}

.btn-clear-search:hover {
  color: var(--color-text);
}

.btn-refresh-users {
  height: 26px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  border-radius: var(--radius-sm);
  padding: 0 7px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: all 0.15s ease;
}

.btn-refresh-users:hover:not(:disabled) {
  color: #ffffff;
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

/* Master Section 3: Master Accounts List (Scrollable) */
.master-accounts-scroll {
  flex: 1;
  overflow-y: auto;
  scroll-behavior: smooth;
  min-height: 0;
  padding-right: 2px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.master-accounts-scroll::-webkit-scrollbar {
  width: 5px;
}

.master-accounts-scroll::-webkit-scrollbar-track {
  background: transparent;
}

.master-accounts-scroll::-webkit-scrollbar-thumb {
  background: var(--stroke-3);
  border-radius: 4px;
}

.master-accounts-scroll::-webkit-scrollbar-thumb:hover {
  background: rgba(255, 255, 255, 0.3);
}

.account-items-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.account-card {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 11px;
  background-color: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-md);
  cursor: pointer;
  transition: all 0.15s ease;
  position: relative;
}

.account-card:hover {
  background-color: var(--bg-card-hover);
  border-color: rgba(255, 255, 255, 0.14);
}

.account-card.selected-account {
  background-color: var(--bg-card-hover);
  border-color: var(--accent);
  box-shadow: 0 0 0 1px var(--accent);
}

.account-card.recent-account.selected-account {
  border-color: var(--accent);
  box-shadow: 0 0 0 1px var(--accent);
}

.account-card-left {
  flex-shrink: 0;
}

.avatar-container {
  position: relative;
  width: 38px;
  height: 38px;
  border-radius: var(--radius-md);
  overflow: visible;
}

.user-avatar-img {
  width: 100%;
  height: 100%;
  border-radius: var(--radius-md);
  object-fit: cover;
  background-color: var(--bg-control);
}

.avatar-active-dot {
  position: absolute;
  top: -2px;
  right: -2px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background-color: var(--level-success);
  border: 2px solid var(--bg-surface);
}

.account-card-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.account-header-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.account-nickname {
  flex: 1 1 auto;
  min-width: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.account-status-icons {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.status-icon {
  flex-shrink: 0;
}

.status-icon-ok {
  color: var(--level-success);
}

.badge-active-recent {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 19px;
  padding: 0 5px;
  font-size: 12px;
  font-weight: 500;
  line-height: 1;
  color: #b6e8af;
  background-color: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  border-radius: var(--radius-pill);
  white-space: nowrap;
  flex-shrink: 0;
}

.dot-pulse {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background-color: var(--level-success);
}

.btn-switch-account {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 7px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent-light);
  background-color: transparent;
  border: 1px solid var(--tone-info-stroke);
  border-radius: var(--radius-pill);
  white-space: nowrap;
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.btn-switch-account:hover {
  background-color: var(--accent);
  color: #ffffff;
  border-color: var(--accent);
}

.btn-switch-account.btn-switch-quick {
  border-color: rgba(96, 205, 255, 0.45);
  color: var(--accent-light);
  font-weight: 600;
}

.btn-switch-account.btn-switch-quick:hover {
  background-color: var(--accent);
  border-color: var(--accent);
  color: #ffffff;
}

.account-ids-line {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}

.id-tag {
  color: #e2e8f0;
}

.id-tag-label {
  color: var(--color-text-muted);
  margin-right: 2px;
}

.btn-copy-id {
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 1px 3px;
  display: inline-flex;
  align-items: center;
  border-radius: 3px;
  transition: all 0.15s ease;
}

.btn-copy-id:hover {
  color: #ffffff;
  background-color: var(--stroke-2);
}

.steam64-tag {
  color: var(--color-text-muted);
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 130px;
}

.account-note-line {
  margin-top: 2px;
}

.note-view-box {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 12px;
  color: var(--color-text-muted);
}

.note-content {
  flex: 1;
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--color-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.btn-note-edit {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  flex-shrink: 0;
  padding: 0;
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  color: var(--color-text-muted);
  cursor: pointer;
  opacity: 0.45;
  transition: opacity var(--duration-fast) var(--ease-standard),
    background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.account-card:hover .btn-note-edit,
.selected-account .btn-note-edit {
  opacity: 1;
}

.btn-note-edit:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control);
  color: var(--color-text);
}

.note-icon {
  flex-shrink: 0;
  color: #3b82f6;
}

.note-str {
  overflow: hidden;
  text-overflow: ellipsis;
}

.note-empty-action {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  color: var(--color-text-disabled);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.note-edit-box {
  display: flex;
  align-items: center;
  gap: 4px;
}

.note-edit-input {
  flex: 1;
  background-color: #0b0c10;
  border: 1px solid #3b82f6;
  border-radius: 4px;
  color: #ffffff;
  font-size: 12px;
  padding: 2px 6px;
  outline: none;
}

.btn-note-ok,
.btn-note-cancel {
  background: transparent;
  border: 1px solid var(--stroke-3);
  color: var(--color-text-secondary);
  border-radius: 4px;
  padding: 2px 5px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
}

.btn-note-ok:hover {
  color: #10b981;
  border-color: #10b981;
}

.btn-note-cancel:hover {
  color: #ef4444;
  border-color: #ef4444;
}

/* 标签筛选条 */
.tag-filter-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  max-height: 54px;
  overflow-y: auto;
}

.tag-filter-icon {
  color: var(--color-text-muted);
  flex-shrink: 0;
  margin-right: 1px;
}

.tag-filter-chip {
  height: 21px;
  max-width: 112px;
  padding: 0 7px;
  border-radius: var(--radius-pill);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 11px;
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: var(--transition-fast);
}

.tag-filter-chip:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.tag-filter-chip.active {
  background: var(--accent-subtle);
  border-color: var(--accent);
  color: var(--accent-light);
}

/* 账号卡：上次备份时间 + 标签展示 */
.account-meta-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 6px;
  margin-top: 2px;
  min-width: 0;
}

.backup-age-badge {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11px;
  line-height: 16px;
  color: var(--color-text-muted);
  white-space: nowrap;
}

.backup-age-badge.is-stale {
  padding: 0 5px;
  border-radius: var(--radius-pill);
  color: var(--level-warning);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
}

.account-tags-group {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 0;
}

.account-tag-chip {
  display: inline-flex;
  align-items: center;
  height: 18px;
  max-width: 96px;
  padding: 0 6px;
  border-radius: var(--radius-pill);
  font-size: 10.5px;
  color: var(--accent-light);
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.btn-tag-edit {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: 18px;
  padding: 0 5px;
  border-radius: var(--radius-pill);
  background: transparent;
  border: 1px dashed var(--stroke-2);
  color: var(--color-text-muted);
  font-family: var(--font-sans);
  font-size: 10.5px;
  cursor: pointer;
  opacity: 0.72;
  transition: var(--transition-fast);
}

.btn-tag-edit.has-tags {
  border-style: solid;
  border-color: transparent;
  opacity: 0.5;
}

.account-card:hover .btn-tag-edit,
.selected-account .btn-tag-edit {
  opacity: 1;
}

.btn-tag-edit:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
  color: var(--color-text);
}

/* 行内标签编辑器 */
.tag-editor-popover {
  margin-top: 6px;
  padding: 8px;
  background: var(--bg-surface-alt);
  border: 1px solid var(--stroke-2);
  border-radius: var(--radius-md);
  display: flex;
  flex-direction: column;
  gap: 6px;
  box-shadow: var(--shadow-card);
  cursor: default;
}

.tag-editor-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 11px;
}

.tag-editor-title {
  color: var(--color-text-secondary);
  font-weight: 600;
}

.tag-editor-count {
  color: var(--color-text-muted);
}

.tag-draft-list {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.tag-draft-chip {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: 100%;
  height: 20px;
  padding: 0 5px 0 7px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  color: var(--accent-light);
  background: var(--accent-subtle);
  border: 1px solid var(--tone-accent-mid);
}

.tag-draft-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 130px;
}

.tag-draft-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  border: none;
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
  padding: 0;
}

.tag-draft-remove:hover:not(:disabled) {
  background: var(--surface-4);
  color: var(--color-text);
}

.tag-presets-row {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.tag-preset-chip {
  height: 21px;
  padding: 0 7px;
  border-radius: var(--radius-pill);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 11px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.tag-preset-chip:hover:not(:disabled) {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.tag-preset-chip.active {
  background: var(--accent-subtle);
  border-color: var(--accent);
  color: var(--accent-light);
}

.tag-preset-chip:disabled {
  opacity: 0.4;
  cursor: default;
}

.tag-custom-row {
  display: flex;
  align-items: center;
  gap: 4px;
}

.tag-custom-input {
  flex: 1;
  min-width: 0;
  height: 25px;
  padding: 0 7px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--border-control);
  color: var(--color-text);
  font-family: var(--font-sans);
  font-size: 11.5px;
  outline: none;
}

.tag-custom-input:focus {
  border-color: var(--accent);
}

.btn-tag-add {
  height: 25px;
  padding: 0 8px;
  border-radius: var(--radius-control);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text);
  font-family: var(--font-sans);
  font-size: 11px;
  cursor: pointer;
  flex-shrink: 0;
}

.btn-tag-add:hover:not(:disabled) {
  background: var(--bg-control-hover);
}

.btn-tag-add:disabled {
  opacity: 0.45;
  cursor: default;
}

.tag-editor-warn {
  font-size: 11px;
  color: var(--level-warning);
}

.tag-editor-error {
  font-size: 11px;
  color: var(--level-error);
}

.tag-editor-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
}

.btn-tag-cancel,
.btn-tag-save {
  height: 24px;
  padding: 0 10px;
  border-radius: var(--radius-control);
  font-family: var(--font-sans);
  font-size: 11.5px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-tag-cancel {
  background: transparent;
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
}

.btn-tag-cancel:hover:not(:disabled) {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.btn-tag-save {
  background: var(--accent);
  border: 1px solid var(--stroke-3);
  color: var(--accent-text);
  font-weight: 500;
}

.btn-tag-save:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-tag-cancel:disabled,
.btn-tag-save:disabled {
  opacity: 0.45;
  cursor: default;
}

/* Master State Placeholders */
.master-loading-card,
.master-empty-card,
.master-no-results-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 24px 16px;
  background-color: #151820;
  border: 1px dashed var(--stroke-2);
  border-radius: 8px;
  gap: 8px;
}

.empty-icon-circle {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background-color: rgba(255, 255, 255, 0.05);
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--accent-cs2);
}

.empty-title {
  font-size: 13px;
  font-weight: 600;
  color: #ffffff;
  margin: 0;
}

.empty-desc {
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.4;
  margin: 0;
}

.btn-auto-detect-empty {
  margin-top: 6px;
}

.no-res-icon {
  color: var(--color-text-muted);
}

.no-res-text {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.btn-clear-link {
  background: transparent;
  border: none;
  color: #3b82f6;
  font-size: 12px;
  cursor: pointer;
  text-decoration: underline;
  padding: 0;
}

.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.15s ease;
  border: 1px solid transparent;
}

.btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-primary {
  background: var(--accent);
  color: #ffffff;
}

.btn-primary:hover:not(:disabled) {
  opacity: 0.9;
  transform: translateY(-1px);
}

.btn-sm {
  height: 30px;
  padding: 0 10px;
  font-size: 12px;
}

.mono-font {
  font-family: var(--font-mono);
}

.spinning {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.spinner-small {
  --spinner-border: rgba(255, 255, 255, 0.2);
  --spinner-top: var(--accent-cs2);
}

@media (max-width: 980px) {
  .workbench-master {
    width: 100%;
    max-width: 100%;
    min-width: 0;
    height: auto;
    max-height: 420px;
  }

  .master-header-panel {
    position: sticky;
    top: 0;
    z-index: 20;
    background-color: #12141c;
  }
}
</style>
