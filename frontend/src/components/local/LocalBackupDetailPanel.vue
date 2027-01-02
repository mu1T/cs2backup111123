<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'
import AccountConfigCard from '../AccountConfigCard.vue'
import GameCfgCard from '../GameCfgCard.vue'
import LocalCommandBar from './LocalCommandBar.vue'
import NetcafeSessionBanner from '../profiles/NetcafeSessionBanner.vue'
import type {
  ExitNetcafeResult,
  GameCFGFile,
  NetcafeSessionStatus,
  UserCardInfo,
} from '../../types'
import type { AccountSummary } from '../../utils/accountSummary'

withDefaults(
  defineProps<{
    selectedUser: UserCardInfo | null
    isBackedUp: boolean
    launchOptions: string
    copySuccessId: string | null
    copySuccessSteam64: boolean
    copyOptionsSuccess: boolean
    actionLoading: boolean
    canRollbackUser: boolean
    accountSummary: AccountSummary
    snapshotCount: number
    portableBusy: boolean
    cs2CfgPath: string
    cfgFiles: GameCFGFile[]
    cfgSelected: string[]
    quickCfgFiles: GameCFGFile[]
    cfgScanning: boolean
    canRollbackGameCfg: boolean
    users?: UserCardInfo[]
    netcafeStatus?: NetcafeSessionStatus | null
    netcafeExitResult?: ExitNetcafeResult | null
    netcafeBusy?: boolean
    netcafeError?: string
  }>(),
  {
    users: () => [],
    netcafeStatus: null,
    netcafeExitResult: null,
    netcafeBusy: false,
    netcafeError: '',
  }
)

const emit = defineEmits<{
  (e: 'open-text-editor', filename?: string, scope?: 'user' | 'game'): void
  (e: 'open-snapshots'): void
  (e: 'open-scene-profiles'): void
  (e: 'open-smurf-clone'): void
  (e: 'open-netcafe-mode'): void
  (e: 'exit-netcafe'): void
  (e: 'exit-netcafe-skip-lo'): void
  (e: 'dismiss-netcafe-summary'): void
  (e: 'export-portable'): void
  (e: 'import-portable'): void
  (e: 'switch-account', user: UserCardInfo): void
  (e: 'copy-account-id', id: string): void
  (e: 'copy-steam64', id: string): void
  (e: 'copy-launch-options'): void
  (e: 'open-launch-options'): void
  (e: 'toggle-readonly'): void
  (e: 'apply-default-preset'): void
  (e: 'open-video'): void
  (e: 'backup'): void
  (e: 'restore'): void
  (e: 'rollback-user'): void
  (e: 'open-crosshair'): void
  (e: 'open-viewmodel'): void
  (e: 'open-overview', tab: 'overview' | 'keybinds' | 'doctor'): void
  (e: 'backup-all-cfg'): void
  (e: 'backup-custom-cfg'): void
  (e: 'restore-cfg'): void
  (e: 'rollback-cfg'): void
  (e: 'open-cfg-dir'): void
  (e: 'open-path-settings'): void
  (e: 'toggle-cfg-file', name: string): void
  (e: 'select-all-cfg', checked: boolean): void
  (e: 'select-player-cfg'): void
  (e: 'refresh-cfg'): void
  (e: 'backup-checked-cfg'): void
}>()
</script>

<template>
  <!-- Detail Panel (Right, flex: 1) -->
  <section class="workbench-detail">
    <NetcafeSessionBanner
      :status="netcafeStatus"
      :exit-result="netcafeExitResult"
      :users="users"
      :busy="netcafeBusy"
      :error-msg="netcafeError"
      @exit="emit('exit-netcafe')"
      @exit-skip-launch-options="emit('exit-netcafe-skip-lo')"
      @open-detail="emit('open-netcafe-mode')"
      @dismiss-summary="emit('dismiss-netcafe-summary')"
    />

    <LocalCommandBar
      :has-selected-user="Boolean(selectedUser)"
      :snapshot-count="snapshotCount"
      :portable-busy="portableBusy"
      :netcafe-active="Boolean(netcafeStatus?.active)"
      @open-text-editor="() => emit('open-text-editor', undefined, 'user')"
      @open-snapshots="emit('open-snapshots')"
      @open-scene-profiles="emit('open-scene-profiles')"
      @open-smurf-clone="emit('open-smurf-clone')"
      @open-netcafe-mode="emit('open-netcafe-mode')"
      @export-portable="emit('export-portable')"
      @import-portable="emit('import-portable')"
    />

    <!-- 3 Clean Section Cards Stack -->
    <div class="workbench-cards-stack">
      <!-- Card 1: 当前账号配置 -->
      <AccountConfigCard
        v-if="selectedUser"
        :user="selectedUser"
        :is-backed-up="isBackedUp"
        :launch-options="launchOptions"
        :copy-success-id="copySuccessId"
        :copy-success-steam64="copySuccessSteam64"
        :copy-options-success="copyOptionsSuccess"
        :action-loading="actionLoading"
        :can-rollback="canRollbackUser"
        :summary="accountSummary"
        @switch-account="emit('switch-account', selectedUser)"
        @copy-account-id="(id: string) => emit('copy-account-id', id)"
        @copy-steam64="(id: string) => emit('copy-steam64', id)"
        @copy-launch-options="emit('copy-launch-options')"
        @open-launch-options="emit('open-launch-options')"
        @toggle-readonly="emit('toggle-readonly')"
        @apply-default-preset="emit('apply-default-preset')"
        @open-video="emit('open-video')"
        @backup="emit('backup')"
        @restore="emit('restore')"
        @rollback="emit('rollback-user')"
        @open-crosshair="emit('open-crosshair')"
        @open-viewmodel="emit('open-viewmodel')"
        @open-overview="emit('open-overview', 'overview')"
        @open-keybinds="emit('open-overview', 'keybinds')"
        @open-doctor="emit('open-overview', 'doctor')"
      />

      <!-- Empty account placeholder if no user is selected -->
      <div v-else class="winui-card detail-empty-placeholder">
        <div class="placeholder-icon-wrap">
          <SvgIcon name="user" size="32" />
        </div>
        <h4 class="placeholder-title">未选中 Steam 账号</h4>
        <p class="placeholder-desc">请在左侧选一个 Steam 账号，或点顶部「设置」自动查找 Steam 目录。</p>
      </div>

      <!-- Card 2: 游戏通用 CFG -->
      <GameCfgCard
        :cs2-cfg-path="cs2CfgPath"
        :files="cfgFiles"
        :selected="cfgSelected"
        :quick-files="quickCfgFiles"
        :action-loading="actionLoading"
        :scanning="cfgScanning"
        :can-rollback="canRollbackGameCfg"
        @backup-all="emit('backup-all-cfg')"
        @backup-custom="emit('backup-custom-cfg')"
        @restore="emit('restore-cfg')"
        @rollback="emit('rollback-cfg')"
        @open-dir="emit('open-cfg-dir')"
        @open-path-settings="emit('open-path-settings')"
        @edit-file="(n: string) => emit('open-text-editor', n, 'game')"
        @toggle-file="(n: string) => emit('toggle-cfg-file', n)"
        @select-all="emit('select-all-cfg', true)"
        @select-none="emit('select-all-cfg', false)"
        @select-player="emit('select-player-cfg')"
        @refresh="emit('refresh-cfg')"
        @backup-checked="emit('backup-checked-cfg')"
      />
    </div>
  </section>
</template>

<style scoped>
/* 矮窗口（如 1080x680 最小尺寸）：压缩留白，保证卡片首屏完整 */
@media (max-height: 760px) {
  .winui-card {
    padding: 12px 14px;
    gap: 10px;
  }

  /* 通用配置卡片带了更高特异性的内边距，矮窗口下需要同步压缩 */
  .winui-card.card-game-cfg {
    padding: 12px 14px;
    gap: 10px;
  }

  .workbench-cards-stack {
    gap: 10px;
    padding-bottom: 0;
  }

  .workbench-detail {
    gap: 10px;
  }
}

/* ============================================================
   Detail Panel (Right, flex: 1)
   ============================================================ */
.workbench-detail {
  flex: 1;
  min-width: 0;
  height: 100%;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-right: 4px;
}

.workbench-detail::-webkit-scrollbar {
  width: 5px;
}

.workbench-detail::-webkit-scrollbar-track {
  background: transparent;
}

.workbench-detail::-webkit-scrollbar-thumb {
  background: var(--stroke-3);
  border-radius: 4px;
}

.workbench-detail::-webkit-scrollbar-thumb:hover {
  background: rgba(255, 255, 255, 0.3);
}

/* Detail Placeholder */
.detail-empty-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 100%;
  min-height: 360px;
  background-color: #12141a;
  border: 1px dashed var(--stroke-2);
  border-radius: 10px;
  text-align: center;
  padding: 40px 20px;
  gap: 12px;
}

.placeholder-icon-wrap {
  width: 64px;
  height: 64px;
  border-radius: 50%;
  background-color: rgba(255, 255, 255, 0.05);
  display: flex;
  align-items: center;
  justify-content: center;
  color: #64748b;
}

.placeholder-title {
  font-size: 16px;
  font-weight: 600;
  color: #ffffff;
  margin: 0;
}

.placeholder-desc {
  font-size: 13px;
  color: var(--color-text-secondary);
  max-width: 420px;
  line-height: 1.5;
  margin: 0;
}

/* 3 Section Cards Stack */
.workbench-cards-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-bottom: 20px;
}

.winui-card {
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: 8px;
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  box-sizing: border-box;
  transition: border-color 0.15s ease;
}

.winui-card.card-highlighted {
  border-color: rgba(0, 103, 192, 0.5);
  box-shadow: 0 0 0 1px rgba(0, 103, 192, 0.3);
}

/* 卡片主次：账号卡片（主）压住通用配置卡片（次） */
.winui-card.card-account-config {
  background: rgba(255, 255, 255, 0.066);
  border-color: rgba(255, 255, 255, 0.105);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.22);
}

.winui-card.card-game-cfg {
  background: rgba(255, 255, 255, 0.018);
  border-color: rgba(255, 255, 255, 0.045);
  padding: 14px 16px;
  gap: 12px;
}

@media (max-width: 980px) {
  .workbench-detail {
    height: auto;
    overflow-y: visible;
  }
}
</style>
