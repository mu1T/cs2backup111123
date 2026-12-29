<script setup lang="ts">
import { formatSize } from '../../utils/format'
import type { LANPackageInfo, UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'

interface Props {
  availableUsers: UserCardInfo[]
  sharedAccountIds: string[]
  packages: LANPackageInfo[]
  sharedZipPaths: string[]
}

defineProps<Props>()

const emit = defineEmits<{
  (e: 'toggle-account-share', accountId: string): void
  (e: 'toggle-zip-share', zipPath: string): void
  (e: 'open-create-package'): void
  (e: 'delete-package', pkg: LANPackageInfo): void
}>()
</script>

<template>
  <!-- 3. 本地备份与 ZIP 压缩包共享管理 -->
  <div class="management-grid">
    <!-- 本地账号备份共享 -->
    <div class="mgmt-card">
      <div class="mgmt-header">
        <div class="header-title">
          <SvgIcon name="folder" :size="18" class="card-icon" />
          <h3>本地账号备份共享 (实时打包)</h3>
        </div>
        <span class="count-badge">{{ sharedAccountIds.length }} 个勾选</span>
      </div>

      <div class="mgmt-body">
        <p class="section-hint">勾选本地已备份账号，外部访问端可直接下载对应的独立安装包：</p>

        <div v-if="availableUsers.length === 0" class="empty-list">
          未发现本地账号备份
        </div>

        <div v-else class="account-share-list">
          <div
            v-for="user in availableUsers"
            :key="user.account_id"
            class="account-share-item"
            :class="{ active: sharedAccountIds.includes(user.account_id) }"
            @click="emit('toggle-account-share', user.account_id)"
          >
            <div class="checkbox-box">
              <input
                type="checkbox"
                :checked="sharedAccountIds.includes(user.account_id)"
                :title="sharedAccountIds.includes(user.account_id) ? '取消共享后，外部访问端将看不到这个账号' : '勾选后把该账号的配置实时打包共享出去'"
                @click.stop
                @change="emit('toggle-account-share', user.account_id)"
              />
            </div>
            <div class="item-avatar">
              <SvgIcon name="user" :size="18" />
            </div>
            <div class="item-info">
              <div class="item-name">{{ user.username }}</div>
              <div class="item-sub">ID: {{ user.account_id }}</div>
            </div>
            <div class="item-status">
              <span class="badge" :class="sharedAccountIds.includes(user.account_id) ? 'badge-shared' : 'badge-idle'">
                {{ sharedAccountIds.includes(user.account_id) ? '已共享' : '未共享' }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 标准 LAN Package ZIP 管理 -->
    <div class="mgmt-card">
      <div class="mgmt-header">
        <div class="header-title">
          <SvgIcon name="archive" :size="18" class="card-icon" />
          <h3>ZIP 备份包 (含 restore.bat)</h3>
        </div>
        <button
          class="btn btn-primary btn-sm"
          title="把选中账号的配置打包成带 restore.bat 的 ZIP，接收方无需安装本工具即可还原"
          @click="emit('open-create-package')"
        >
          <SvgIcon name="plus" :size="12" />
          <span>创建新备份包</span>
        </button>
      </div>

      <div class="mgmt-body">
        <p class="section-hint">已生成的标准 ZIP 分发包列表，可直接提供局域网一键下载：</p>

        <div v-if="packages.length === 0" class="empty-list">
          暂无已生成的 LAN Package，点击右上角快速创建
        </div>

        <div v-else class="package-list">
          <div
            v-for="pkg in packages"
            :key="pkg.path"
            class="package-item"
            :class="{ active: sharedZipPaths.includes(pkg.path) }"
            @click="emit('toggle-zip-share', pkg.path)"
          >
            <div class="checkbox-box">
              <input
                type="checkbox"
                :checked="sharedZipPaths.includes(pkg.path)"
                :title="sharedZipPaths.includes(pkg.path) ? '取消共享后，该压缩包会从下载列表里消失' : '勾选后该 ZIP 包会出现在其他设备的下载列表里'"
                @click.stop
                @change="emit('toggle-zip-share', pkg.path)"
              />
            </div>
            <div class="item-icon">
              <SvgIcon name="archive" :size="18" />
            </div>
            <div class="item-info">
              <div class="item-name">{{ pkg.filename }}</div>
              <div class="item-sub font-mono">{{ formatSize(pkg.size) }}</div>
            </div>
            <div class="item-status">
              <span class="badge" :class="sharedZipPaths.includes(pkg.path) ? 'badge-shared' : 'badge-idle'">
                {{ sharedZipPaths.includes(pkg.path) ? '已共享' : '未共享' }}
              </span>
              <button
                class="btn btn-icon-danger btn-sm"
                data-testid="delete-lan-package"
                title="删除该 ZIP 备份包并移出共享"
                aria-label="删除备份包"
                @click.stop="emit('delete-package', pkg)"
              >
                <SvgIcon name="trash" :size="13" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.management-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(360px, 1fr));
  gap: 16px;
}

.mgmt-card {
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  padding: 20px;
  display: flex;
  flex-direction: column;
}

.mgmt-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border-color);
}

.header-title {
  display: flex;
  align-items: center;
  gap: 10px;
}

.card-icon {
  font-size: 20px;
}

.mgmt-header h3 {
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.count-badge {
  font-size: 12px;
  background: var(--bg-surface);
  color: var(--color-text-secondary);
  padding: 2px 8px;
  border-radius: 12px;
}

.section-hint {
  font-size: 12px;
  color: var(--color-text-muted);
  margin-bottom: 12px;
}

.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: var(--control-height);
  padding: 0 14px;
  border-radius: var(--radius-control);
  font-family: var(--font-sans);
  font-size: 13px;
  font-weight: 500;
  line-height: 1;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard);
  border: 1px solid transparent;
}

.btn-primary {
  background: var(--accent);
  color: #fff;
}

.btn-primary:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-sm {
  height: var(--control-height-sm);
  padding: 0 10px;
  font-size: 12px;
}

.btn-icon-danger {
  background: transparent;
  color: var(--color-text-muted);
  border: 1px solid var(--border-color);
  padding: 0 8px;
}

.btn-icon-danger:hover:not(:disabled) {
  background: var(--status-error-fill);
  border-color: var(--status-error-stroke);
  color: var(--level-error);
}

.account-share-list,
.package-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 280px;
  overflow-y: auto;
}

.account-share-item,
.package-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 14px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  cursor: pointer;
  transition: all 0.15s ease;
}

.account-share-item:hover,
.package-item:hover {
  background: var(--bg-control-hover);
}

.account-share-item.active,
.package-item.active {
  border-color: var(--accent);
  background: var(--tone-accent-weak);
}

.item-avatar,
.item-icon {
  font-size: 18px;
}

.item-info {
  flex: 1;
  overflow: hidden;
}

.item-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.item-sub {
  font-size: 12px;
  color: var(--color-text-muted);
}

.item-status {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.badge {
  font-size: 12px;
  padding: 2px 6px;
  border-radius: 4px;
  font-weight: 600;
}

.badge-shared {
  background: var(--status-success-fill);
  color: var(--level-success);
}

.badge-idle {
  background: rgba(148, 163, 184, 0.15);
  color: var(--color-text-secondary);
}

.empty-list {
  text-align: center;
  padding: 30px;
  color: var(--color-text-muted);
  font-size: 12px;
  background: var(--bg-surface);
  border-radius: 6px;
}
</style>
