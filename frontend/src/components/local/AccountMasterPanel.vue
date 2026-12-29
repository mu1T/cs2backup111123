<script setup lang="ts">
import type { UserCardInfo } from '../../types'
import type { AccountFilterMode } from '../../composables/useAccounts'
import SvgIcon from '../SvgIcon.vue'
import SteamEnvHeader from './SteamEnvHeader.vue'
import defaultAvatar from '../../assets/default_avatar.jpg'

defineProps<{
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
          placeholder="搜索玩家、SteamID、备注..."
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
          未在当前 Steam 目录下找到有效的 userdata 数据。请确认上方路径是否正确，或点击下方按钮自动侦测。
        </p>
        <button class="btn btn-primary btn-sm btn-auto-detect-empty" @click="emit('auto-detect')">
          <SvgIcon name="zap" size="13" />
          <span>自动侦测 Steam 目录</span>
        </button>
      </div>

      <!-- No Filter Results -->
      <div v-else-if="filteredUsers.length === 0" class="master-no-results-card">
        <SvgIcon name="search" size="20" class="no-res-icon" />
        <div class="no-res-text">
          {{ filterMode === 'remembered' ? '当前没有记住密码的账号' : filterMode === 'backed_up' ? '当前没有已备份的账号' : `无匹配「${searchQuery}」的账号` }}
        </div>
        <button class="btn-clear-link" @click="emit('reset-filters')">重置筛选条件</button>
      </div>

      <!-- Accounts List -->
      <div v-else class="account-items-list">
        <div
          v-for="u in filteredUsers"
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
                  title="本地已记住密码，支持免密切换"
                />
                <SvgIcon
                  v-if="backedUpAccounts.includes(u.account_id)"
                  name="check"
                  size="12"
                  class="status-icon status-icon-ok"
                  title="本地已建立配置备份"
                />
              </span>
              <button
                v-if="!u.is_recent"
                class="btn-switch-account"
                :class="{ 'btn-switch-quick': u.remember_password }"
                :title="u.remember_password ? '本地已记住密码，点击直接免密切换并启动 Steam' : '切换至此账号（Steam 将以该账号启动）'"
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
