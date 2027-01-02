<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import type { AppSettings } from '../types'
import DiffModal from '../components/DiffModal.vue'
import VideoSettingsModal from '../components/VideoSettingsModal.vue'
import CrosshairModal from '../components/CrosshairModal.vue'
import TextEditorModal from '../components/TextEditorModal.vue'
import ConfirmModal from '../components/ConfirmModal.vue'
import RestoreSourceModal from '../components/RestoreSourceModal.vue'
import CfgVersionPickerModal from '../components/CfgVersionPickerModal.vue'
import ConfigOverviewModal from '../components/ConfigOverviewModal.vue'
import LocalToastStack from '../components/local/LocalToastStack.vue'
import AccountMasterPanel from '../components/local/AccountMasterPanel.vue'
import LocalBackupDetailPanel from '../components/local/LocalBackupDetailPanel.vue'
import SnapshotsModal from '../components/local/SnapshotsModal.vue'
import LaunchOptionsModal from '../components/local/LaunchOptionsModal.vue'
import SwitchAccountModal from '../components/local/SwitchAccountModal.vue'
import PortableExportModal from '../components/local/PortableExportModal.vue'
import SceneProfilesModal from '../components/profiles/SceneProfilesModal.vue'
import SmurfCloneModal from '../components/profiles/SmurfCloneModal.vue'
import NetcafeSessionModal from '../components/profiles/NetcafeSessionModal.vue'
import { useLocalBackupWorkbench } from '../components/local/useLocalBackupWorkbench'

const props = defineProps<{
  os?: string
  arch?: string
  rememberedAccountId?: string
  backupSyncSeq?: number
  appSettings?: AppSettings
  savedPaths?: {
    seq: number
    steamPath: string
    backupPath: string
    cs2Path: string
  } | null
}>()

const emit = defineEmits<{
  (e: 'log-action', message: string): void
  (e: 'open-settings'): void
  (e: 'select-account', accountId: string): void
}>()

// 持枪视角工坊弹窗采用异步懒加载，确保 Three.js 拆入独立 chunk 不影响首屏。
const ViewmodelModal = defineAsyncComponent(() => import('../components/ViewmodelModal.vue'))

const {
  actionLoading,
  errorMsg,
  successMsg,
  infoTitle,
  infoMsg,
  clearNotice,
  confirmState,
  onConfirmModalConfirm,
  onConfirmModalSecondary,
  onConfirmModalCancel,
  crosshairModalVisible,
  crosshairSummary,
  crosshairShareCode,
  currentCrosshair,
  openCrosshairModal,
  closeCrosshairModal,
  handleCrosshairSaved,
  viewmodelModalVisible,
  openViewmodelModal,
  closeViewmodelModal,
  handleViewmodelSaved,
  configOverviewVisible,
  configOverviewInitialTab,
  configOverviewProfile,
  configOverviewDoctorReport,
  openConfigOverview,
  closeConfigOverview,
  handleOpenCfgFromDoctor,
  handleFocusLaunchOptionsFromDoctor,
  handleKeybindsChanged,
  steamPathInput,
  backupPathInput,
  cs2CfgPath,
  handleAutoDetect,
  handleOpenSteamInExplorer,
  handleOpenBackupInExplorer,
  openUnifiedSettings,
  openCfgDir,
  isSteamActive,
  steamCheckLoading,
  steamActionLoading,
  switchModalVisible,
  switchTargetUser,
  switchActionLoading,
  checkSteamStatus,
  handleManualShutdownSteam,
  handleStartSteam,
  handleSwitchAccount,
  confirmSwitchAccount,
  closeSwitchModal,
  videoResolutionText,
  videoRefreshRateText,
  currentRawVideoSettings,
  handleToggleReadOnlyLock,
  handleApplyDefaultVideoPresetQuick,
  cfgFiles,
  cfgSelected,
  cfgScanning,
  quickCfgFiles,
  loadCfgFiles,
  selectAllCfgFiles,
  selectOnlyCustomCfg,
  toggleCfgFile,
  handleBackupAllCFG,
  handleBackupCustomCFG,
  handleBackupCheckedCFG,
  handleRollbackCFG,
  cfgVersions,
  cfgVersionPickerVisible,
  handleRestoreCFG,
  confirmRestoreCFG,
  videoModalVisible,
  videoTargetAccountId,
  videoTargetUsername,
  isTextEditorOpen,
  textEditorInitialFile,
  textEditorInitialScope,
  openVideoModal,
  closeVideoModal,
  handleVideoSettingsSaved,
  openTextEditor,
  handleOpenEditorFromDiff,
  closeTextEditorModal,
  handleTextEditorSaved,
  currentLaunchOptions,
  editLaunchOptionsVisible,
  editLaunchOptionsInput,
  launchOptionsSteamPromptVisible,
  copyOptionsSuccess,
  accountLaunchOptionsMap,
  syncLaunchOptionsLoading,
  loadOtherAccountLaunchOptions,
  handleCopyLaunchOptions,
  openLaunchOptionsModal,
  togglePresetInModal,
  handleSaveLaunchOptions,
  confirmSaveLaunchOptions,
  backedUpAccounts,
  backupLaunchOptions,
  remoteBackups,
  canRollbackUser,
  canRollbackGameCFG,
  restoreSourceModalVisible,
  restoreSourceInitialType,
  restoreSourceInitialSnapshotId,
  handleBackupSelectedUser,
  openRestoreSourceModal,
  handleCloseRestoreSourceModal,
  handleConfirmRestoreSource,
  handleRollbackUser,
  portableExportVisible,
  portableBusy,
  openPortableExportModal,
  closePortableExportModal,
  handleSubmitPortableExport,
  handleImportPortable,
  sceneModalVisible,
  scenePresets,
  sceneProfiles,
  scenesLoading,
  profilesBusy,
  sceneError,
  sceneSaveSeq,
  sceneLastApplyResult,
  loadSceneProfiles,
  openSceneModal,
  closeSceneModal,
  clearSceneResult,
  handleSaveSceneProfile,
  handleApplySceneProfile,
  handleDeleteSceneProfile,
  smurfModalVisible,
  smurfBusy,
  smurfError,
  smurfLastCloneResult,
  openSmurfModal,
  closeSmurfModal,
  handleResetSmurfResult,
  handleExecuteSmurfClone,
  netcafeModalVisible,
  netcafeStatus,
  netcafeBusy,
  netcafeError,
  netcafeLastExitResult,
  openNetcafeModal,
  closeNetcafeModal,
  handleDismissNetcafeSummary,
  handlePickNetcafeZip,
  handleEnterNetcafe,
  handleRequestExitNetcafe,
  snapshots,
  snapshotsLoading,
  newSnapshotNote,
  snapshotsModalVisible,
  diffModalVisible,
  diffModalSnapshotId,
  diffModalTargetSnapshotId,
  diffItems,
  diffLoading,
  compareBaseId,
  closeSnapshotsModal,
  openSnapshotsModal,
  handleCreateSnapshot,
  handleRestoreSnapshot,
  handleSelectiveRestoreSnapshot,
  handleDeleteSnapshot,
  handleOpenDiff,
  handleToggleSnapshotPin,
  handleSaveSnapshotNote,
  handleSnapshotPairAction,
  users,
  loading,
  selectedAccountId,
  searchQuery,
  accountFilterMode,
  editingAccountId,
  editingNoteText,
  copySuccessId,
  copySuccessSteam64,
  selectedUser,
  isSelectedUserBackedUp,
  backedUpCount,
  rememberedCount,
  filteredUsers,
  loadUsers,
  setAccountFilter,
  startEditNote,
  saveNote,
  cancelEditNote,
  handleTagsSaved,
  handleCopyAccountId,
  handleCopySteam64,
  accountSummary,
  resetFilters,
  selectUser,
} = useLocalBackupWorkbench({
  props,
  logAction: (msg) => emit('log-action', msg),
  openSettings: () => emit('open-settings'),
  selectAccount: (accountId) => emit('select-account', accountId),
})
</script>

<template>
  <div class="local-backup-view">
    <LocalToastStack
      :success-msg="successMsg"
      :info-title="infoTitle"
      :info-msg="infoMsg"
      :error-msg="errorMsg"
      @dismiss-success="successMsg = ''"
      @dismiss-info="clearNotice"
      @dismiss-error="errorMsg = ''"
    />

    <!-- Master-Detail Split Workbench Layout -->
    <div class="workbench-layout">
      <AccountMasterPanel
        :is-steam-active="isSteamActive"
        :steam-check-loading="steamCheckLoading"
        :steam-action-loading="steamActionLoading"
        :steam-path="steamPathInput"
        :backup-path="backupPathInput"
        :users="users"
        :filtered-users="filteredUsers"
        :loading="loading"
        :selected-account-id="selectedAccountId"
        :backed-up-accounts="backedUpAccounts"
        :search-query="searchQuery"
        :filter-mode="accountFilterMode"
        :remembered-count="rememberedCount"
        :backed-up-count="backedUpCount"
        :editing-account-id="editingAccountId"
        :editing-note-text="editingNoteText"
        :copy-success-id="copySuccessId"
        @shutdown-steam="handleManualShutdownSteam"
        @start-steam="() => handleStartSteam(false)"
        @check-steam-status="checkSteamStatus"
        @open-steam-explorer="handleOpenSteamInExplorer"
        @open-backup-explorer="handleOpenBackupInExplorer"
        @update:search-query="(val: string) => (searchQuery = val)"
        @set-filter="setAccountFilter"
        @reload-users="loadUsers"
        @auto-detect="handleAutoDetect"
        @reset-filters="resetFilters"
        @select-user="selectUser"
        @switch-account="handleSwitchAccount"
        @copy-account-id="(id: string, e: Event) => handleCopyAccountId(id, id, e)"
        @update:editing-note-text="(val: string) => (editingNoteText = val)"
        @start-edit-note="startEditNote"
        @save-note="saveNote"
        @cancel-edit-note="cancelEditNote"
        @tags-saved="handleTagsSaved"
      />

      <LocalBackupDetailPanel
        :selected-user="selectedUser"
        :is-backed-up="isSelectedUserBackedUp"
        :launch-options="currentLaunchOptions"
        :copy-success-id="copySuccessId"
        :copy-success-steam64="copySuccessSteam64"
        :copy-options-success="copyOptionsSuccess"
        :action-loading="actionLoading"
        :can-rollback-user="canRollbackUser"
        :account-summary="accountSummary"
        :snapshot-count="snapshots.length"
        :portable-busy="portableBusy"
        :cs2-cfg-path="cs2CfgPath"
        :cfg-files="cfgFiles"
        :cfg-selected="cfgSelected"
        :quick-cfg-files="quickCfgFiles"
        :cfg-scanning="cfgScanning"
        :can-rollback-game-cfg="canRollbackGameCFG"
        :users="users"
        :netcafe-status="netcafeStatus"
        :netcafe-exit-result="netcafeLastExitResult"
        :netcafe-busy="netcafeBusy"
        :netcafe-error="netcafeError"
        @open-text-editor="(filename, scope) => openTextEditor(filename, scope)"
        @open-snapshots="openSnapshotsModal"
        @open-scene-profiles="openSceneModal"
        @open-smurf-clone="openSmurfModal"
        @open-netcafe-mode="openNetcafeModal"
        @exit-netcafe="() => handleRequestExitNetcafe()"
        @exit-netcafe-skip-lo="() => handleRequestExitNetcafe({ skipLaunchOptions: true })"
        @dismiss-netcafe-summary="handleDismissNetcafeSummary"
        @export-portable="openPortableExportModal"
        @import-portable="handleImportPortable"
        @switch-account="handleSwitchAccount"
        @copy-account-id="(id: string) => handleCopyAccountId(id, id)"
        @copy-steam64="(id: string) => handleCopySteam64(id)"
        @copy-launch-options="handleCopyLaunchOptions"
        @open-launch-options="openLaunchOptionsModal"
        @toggle-readonly="handleToggleReadOnlyLock"
        @apply-default-preset="handleApplyDefaultVideoPresetQuick()"
        @open-video="openVideoModal"
        @backup="handleBackupSelectedUser"
        @restore="openRestoreSourceModal"
        @rollback-user="handleRollbackUser"
        @open-crosshair="openCrosshairModal"
        @open-viewmodel="openViewmodelModal"
        @open-overview="openConfigOverview"
        @backup-all-cfg="handleBackupAllCFG"
        @backup-custom-cfg="handleBackupCustomCFG"
        @restore-cfg="handleRestoreCFG"
        @rollback-cfg="handleRollbackCFG"
        @open-cfg-dir="openCfgDir"
        @open-path-settings="openUnifiedSettings"
        @toggle-cfg-file="toggleCfgFile"
        @select-all-cfg="selectAllCfgFiles"
        @select-player-cfg="selectOnlyCustomCfg"
        @refresh-cfg="loadCfgFiles"
        @backup-checked-cfg="handleBackupCheckedCFG"
      />
    </div>

    <!-- Diff Comparison Modal -->
    <DiffModal
      :visible="diffModalVisible"
      :account-id="selectedAccountId"
      :snapshot-id="diffModalSnapshotId"
      :target-snapshot-id="diffModalTargetSnapshotId"
      :diff-items="diffItems"
      @close="diffModalVisible = false"
      @open-editor="handleOpenEditorFromDiff"
    />

    <!-- Video Settings Modal (Mounted for Ticket 03/05 integration) -->
    <VideoSettingsModal
      :visible="videoModalVisible"
      :account-id="videoTargetAccountId"
      :username="videoTargetUsername"
      @close="closeVideoModal"
      @saved="handleVideoSettingsSaved"
    />

    <!-- 通用 CFG 还原：版本选择 -->
    <CfgVersionPickerModal
      :visible="cfgVersionPickerVisible"
      :versions="cfgVersions"
      :remote-backups="remoteBackups"
      @close="cfgVersionPickerVisible = false"
      @confirm="confirmRestoreCFG"
    />

    <!-- Crosshair Settings Modal -->
    <CrosshairModal
      :visible="crosshairModalVisible"
      :account-id="selectedAccountId"
      :username="selectedUser?.username || ''"
      @close="closeCrosshairModal"
      @saved="handleCrosshairSaved"
    />

    <!-- Viewmodel Workshop Modal (Async lazy chunk for Three.js) -->
    <ViewmodelModal
      v-if="viewmodelModalVisible"
      :visible="viewmodelModalVisible"
      :account-id="selectedAccountId"
      :username="selectedUser?.username || ''"
      :video-settings="currentRawVideoSettings"
      :crosshair="currentCrosshair"
      @close="closeViewmodelModal"
      @saved="handleViewmodelSaved"
    />

    <!-- Account Config Profile Overview Modal (Read-only) -->
    <ConfigOverviewModal
      :visible="configOverviewVisible"
      :account-id="selectedAccountId"
      :username="selectedUser?.username || ''"
      :accounts="users"
      :initial-profile="configOverviewProfile"
      :initial-doctor-report="configOverviewDoctorReport"
      :initial-tab="configOverviewInitialTab"
      :crosshair-summary-text="crosshairSummary"
      :crosshair-share-code="crosshairShareCode"
      :video-resolution-text="videoResolutionText"
      :video-refresh-rate-text="videoRefreshRateText"
      @close="closeConfigOverview"
      @open-viewmodel="openViewmodelModal"
      @open-crosshair="openCrosshairModal"
      @open-cfg-file="handleOpenCfgFromDoctor"
      @focus-launch-options="handleFocusLaunchOptionsFromDoctor"
      @keybinds-changed="handleKeybindsChanged"
    />

    <!-- Snapshots & Diff Modal Dialog -->
    <SnapshotsModal
      :visible="snapshotsModalVisible"
      :selected-user="selectedUser"
      :selected-account-id="selectedAccountId"
      :snapshots="snapshots"
      :snapshots-loading="snapshotsLoading"
      :action-loading="actionLoading"
      :diff-loading="diffLoading"
      :new-snapshot-note="newSnapshotNote"
      :compare-base-id="compareBaseId"
      :save-note="handleSaveSnapshotNote"
      @close="closeSnapshotsModal"
      @update:new-snapshot-note="(val: string) => (newSnapshotNote = val)"
      @update:compare-base-id="(val: string) => (compareBaseId = val)"
      @create-snapshot="handleCreateSnapshot"
      @toggle-pin="handleToggleSnapshotPin"
      @pair-action="handleSnapshotPairAction"
      @open-diff="handleOpenDiff"
      @restore-snapshot="handleRestoreSnapshot"
      @selective-restore-snapshot="handleSelectiveRestoreSnapshot"
      @delete-snapshot="handleDeleteSnapshot"
    />

    <!-- In-App Config Text Editor Modal (Ticket 05) -->
    <TextEditorModal
      :visible="isTextEditorOpen"
      :account-id="selectedAccountId"
      :initial-file="textEditorInitialFile"
      :initial-scope="textEditorInitialScope"
      @close="closeTextEditorModal"
      @saved="handleTextEditorSaved"
    />

    <!-- Edit Launch Options & Steam Exit Confirmation Modal -->
    <LaunchOptionsModal
      :visible="editLaunchOptionsVisible"
      :steam-prompt-visible="launchOptionsSteamPromptVisible"
      :model-value="editLaunchOptionsInput"
      :selected-user="selectedUser"
      :selected-account-id="selectedAccountId"
      :action-loading="actionLoading"
      :users="users"
      :account-launch-options="accountLaunchOptionsMap"
      :sync-options-loading="syncLaunchOptionsLoading"
      @update:model-value="(val: string) => (editLaunchOptionsInput = val)"
      @toggle-preset="togglePresetInModal"
      @load-sync-options="loadOtherAccountLaunchOptions"
      @save="handleSaveLaunchOptions"
      @close="editLaunchOptionsVisible = false"
      @confirm-steam-exit="confirmSaveLaunchOptions"
    />

    <!-- Switch Account WinUI 3 Confirmation Modal -->
    <SwitchAccountModal
      :visible="switchModalVisible"
      :target-user="switchTargetUser"
      :loading="switchActionLoading"
      :default-launch-cs2="Boolean(appSettings?.launch_cs2_after_switch)"
      :default-launch-server="appSettings?.cs2_launch_server || ''"
      @confirm="confirmSwitchAccount"
      @close="closeSwitchModal"
    />

    <!-- Portable ZIP Export Modal -->
    <PortableExportModal
      :visible="portableExportVisible"
      :selected-user="selectedUser"
      :exporting="portableBusy"
      @submit="handleSubmitPortableExport"
      @close="closePortableExportModal"
    />

    <!-- Wave 2 B2: Scene Profiles Modal -->
    <SceneProfilesModal
      :visible="sceneModalVisible"
      :profiles="sceneProfiles"
      :presets="scenePresets"
      :users="users"
      :selected-account-id="selectedAccountId"
      :loading="scenesLoading"
      :busy="profilesBusy"
      :error-msg="sceneError"
      :save-seq="sceneSaveSeq"
      :last-apply-result="sceneLastApplyResult"
      @close="closeSceneModal"
      @refresh="loadSceneProfiles"
      @save="handleSaveSceneProfile"
      @apply="handleApplySceneProfile"
      @delete="handleDeleteSceneProfile"
      @clear-result="clearSceneResult"
    />

    <!-- Wave 2 B2: Smurf Clone Wizard Modal -->
    <SmurfCloneModal
      :visible="smurfModalVisible"
      :users="users"
      :backed-up-accounts="backedUpAccounts"
      :selected-account-id="selectedAccountId"
      :busy="smurfBusy"
      :error-msg="smurfError"
      :result="smurfLastCloneResult"
      @close="closeSmurfModal"
      @execute="handleExecuteSmurfClone"
      @reset-result="handleResetSmurfResult"
    />

    <!-- Wave 2 B2: Netcafe Temp Session Modal -->
    <NetcafeSessionModal
      :visible="netcafeModalVisible"
      :status="netcafeStatus"
      :users="users"
      :backed-up-accounts="backedUpAccounts"
      :remote-backups="remoteBackups"
      :selected-account-id="selectedAccountId"
      :busy="netcafeBusy"
      :error-msg="netcafeError"
      :pick-zip="handlePickNetcafeZip"
      @close="closeNetcafeModal"
      @enter="handleEnterNetcafe"
      @exit="handleRequestExitNetcafe"
    />

    <!-- Restore Source Modal -->
    <RestoreSourceModal
      :visible="restoreSourceModalVisible"
      :target-account-id="selectedAccountId"
      :target-username="selectedUser?.username"
      :backed-up-accounts="backedUpAccounts"
      :snapshots="snapshots"
      :users="users"
      :remote-backups="remoteBackups"
      :backup-launch-options="backupLaunchOptions"
      :initial-type="restoreSourceInitialType"
      :initial-snapshot-id="restoreSourceInitialSnapshotId"
      @confirm="handleConfirmRestoreSource"
      @close="handleCloseRestoreSourceModal"
    />

    <!-- Global WinUI 3 Confirm Modal -->
    <ConfirmModal
      :visible="confirmState.visible"
      :title="confirmState.title"
      :message="confirmState.message"
      :detail="confirmState.detail"
      :icon="confirmState.icon"
      :confirm-text="confirmState.confirmText"
      :secondary-text="confirmState.secondaryText"
      :cancel-text="confirmState.cancelText"
      :is-danger="confirmState.isDanger"
      :show-cancel="confirmState.showCancel"
      :prompt="confirmState.prompt"
      :prompt-placeholder="confirmState.promptPlaceholder"
      :prompt-default="confirmState.promptDefault"
      @confirm="onConfirmModalConfirm"
      @secondary="onConfirmModalSecondary"
      @cancel="onConfirmModalCancel"
    />
  </div>
</template>

<style scoped>
.local-backup-view {
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: 100%;
  width: 100%;
}

/* Master-Detail Split Workbench Layout */
.workbench-layout {
  display: flex;
  gap: 18px;
  flex: 1;
  min-height: 0;
  height: 100%;
  width: 100%;
  overflow: hidden;
}

@media (max-width: 980px) {
  .workbench-layout {
    flex-direction: column;
    height: auto;
    overflow: visible;
  }
}
</style>
