<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted, defineAsyncComponent } from 'vue'
import SvgIcon from './SvgIcon.vue'
import ConfirmModal from './ConfirmModal.vue'
import TextEditorHeader from './text-editor/TextEditorHeader.vue'
import TextEditorToolbar from './text-editor/TextEditorToolbar.vue'
import TextEditorFooter from './text-editor/TextEditorFooter.vue'
import { useTextEditorSession } from './text-editor/useTextEditorSession'
import { useTextEditorFileActions } from './text-editor/useTextEditorFileActions'
// 异步加载：CodeMirror 约 400 KB，编辑器只在用户点开时才用到，
// 不该拖慢首屏。拆成独立 chunk，第一次打开编辑器时再拉。
const CfgCodeEditor = defineAsyncComponent(() => import('./CfgCodeEditor.vue'))
import { useFocusTrap } from '../utils/a11y'
import { useEscapeHandler } from '../utils/modalStack'
import { useConfirm } from '../composables/useConfirm'

const props = withDefaults(
  defineProps<{
    visible: boolean
    accountId: string
    initialFile?: string
    initialScope?: 'user' | 'game'
  }>(),
  {
    initialFile: '',
    initialScope: 'user',
  }
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved', filename: string): void
}>()

const dialogRef = ref<HTMLElement | null>(null)

useFocusTrap(
  computed(() => props.visible),
  dialogRef
)

const {
  confirmState,
  showConfirm,
  onConfirmModalConfirm,
  onConfirmModalCancel,
} = useConfirm()

const {
  currentScope,
  selectedPresetPath,
  availableFiles,
  filesLoading,
  filesError,
  effectiveAccountId,
  currentRelPath,
  canManageCurrentFile,
  fileContent,
  originalContent,
  currentFileReadOnly,
  restoreReadOnly,
  loading,
  saving,
  isDirty,
  lineCount,
  charCount,
  toastMessage,
  toastType,
  showToast,
  clearToast,
  disposeToast,
  askConfirmDiscard,
  loadAvailableFiles,
  loadFile,
  handleSave,
  switchScope,
  handlePresetChange,
  handleRefreshFiles,
  handleClose,
  initialize,
  isSaveConfirmPending,
} = useTextEditorSession({
  props,
  showConfirm,
  onClose: () => emit('close'),
  onSaved: (filename) => emit('saved', filename),
})

const {
  managingFile,
  newFileOpen,
  newFileName,
  newFileError,
  creatingFile,
  newFileHint,
  newFilePreview,
  openNewFile,
  closeNewFile,
  submitNewFile,
  handleCreatePracticeTemplate,
  handleRenameCurrentFile,
  handleDeleteCurrentFile,
} = useTextEditorFileActions({
  currentScope,
  selectedPresetPath,
  availableFiles,
  effectiveAccountId,
  currentRelPath,
  canManageCurrentFile,
  fileContent,
  originalContent,
  loadAvailableFiles,
  loadFile,
  askConfirmDiscard,
  showConfirm,
  showToast,
  onSaved: (filename) => emit('saved', filename),
})

// Watch visible state
watch(
  () => props.visible,
  (val) => {
    if (val) {
      initialize()
    } else {
      if (confirmState.value.visible) {
        onConfirmModalCancel()
      }
      clearToast()
    }
  },
  { immediate: true }
)

// Watch initialFile updates
watch(
  () => props.initialFile,
  (newFile) => {
    if (props.visible && newFile) {
      initialize()
    }
  }
)

useEscapeHandler(
  computed(() => props.visible),
  () => {
    if (newFileOpen.value) {
      closeNewFile()
      return
    }
    handleClose()
  }
)

const handleKeydown = (e: KeyboardEvent) => {
  // Ctrl+S or Cmd+S shortcut to save
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's' && props.visible) {
    e.preventDefault()
    if (!saving.value && !loading.value && !confirmState.value.visible && !isSaveConfirmPending()) {
      handleSave()
    }
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
  disposeToast()
})
</script>

<template>
  <div v-if="visible" class="modal-backdrop" @click.self="handleClose">
    <div ref="dialogRef" class="text-editor-dialog" role="dialog" aria-modal="true" aria-labelledby="editor-dialog-title" tabindex="-1">
      <TextEditorHeader
        :account-id="accountId"
        :current-scope="currentScope"
        :current-rel-path="currentRelPath"
        :current-file-read-only="currentFileReadOnly"
        :is-dirty="isDirty"
        @close="handleClose"
      />

      <!-- Toast Alert Banner -->
      <transition name="toast-fade">
        <div v-if="toastMessage" class="toast-banner" :class="toastType">
          <SvgIcon
            :name="toastType === 'success' ? 'check' : 'alert-triangle'"
            :size="15"
            class="toast-icon"
          />
          <span class="toast-text">{{ toastMessage }}</span>
        </div>
      </transition>

      <TextEditorToolbar
        :current-scope="currentScope"
        :selected-preset-path="selectedPresetPath"
        :available-files="availableFiles"
        :files-loading="filesLoading"
        :files-error="filesError"
        :creating-file="creatingFile"
        :managing-file="managingFile"
        :can-manage-current-file="canManageCurrentFile"
        :new-file-open="newFileOpen"
        :new-file-name="newFileName"
        :new-file-error="newFileError"
        :new-file-hint="newFileHint"
        :new-file-preview="newFilePreview"
        @switch-scope="switchScope"
        @preset-change="handlePresetChange"
        @refresh-files="handleRefreshFiles"
        @open-new-file="openNewFile"
        @create-practice-template="handleCreatePracticeTemplate"
        @rename-current-file="handleRenameCurrentFile"
        @delete-current-file="handleDeleteCurrentFile"
        @update:new-file-name="newFileName = $event"
        @close-new-file="closeNewFile"
        @submit-new-file="submitNewFile"
      />

      <!-- Editor Core Workspace -->
      <div class="editor-workspace">
        <div v-if="loading" class="editor-loading-overlay">
          <div class="loading-spinner"></div>
          <span>正在读取配置文本...</span>
        </div>

        <div class="code-editor-container">
          <!-- CodeMirror：高亮 + 结构校验 + 补全。行号、滚动同步、Tab 缩进
               都由它自己处理，原来那套自绘 gutter 一并删掉了。 -->
          <CfgCodeEditor v-model="fileContent" />
        </div>
      </div>

      <TextEditorFooter
        :line-count="lineCount"
        :char-count="charCount"
        :is-dirty="isDirty"
        :current-file-read-only="currentFileReadOnly"
        :restore-read-only="restoreReadOnly"
        :loading="loading"
        :saving="saving"
        @update:restore-read-only="restoreReadOnly = $event"
        @reload="() => loadFile(true)"
        @close="handleClose"
        @save="handleSave"
      />
    </div>
    <!-- WinUI 3 Confirmation Modal (unsaved changes & CS2 running save guard) -->
    <ConfirmModal
      :visible="confirmState.visible"
      :title="confirmState.title"
      :message="confirmState.message"
      :detail="confirmState.detail"
      :icon="confirmState.icon"
      :confirm-text="confirmState.confirmText"
      :cancel-text="confirmState.cancelText"
      :is-danger="confirmState.isDanger"
      :show-cancel="confirmState.showCancel"
      @confirm="onConfirmModalConfirm"
      @cancel="onConfirmModalCancel"
    />
  </div>
</template>

<style scoped>
.modal-backdrop {
  position: fixed;
  inset: 0;
  background-color: rgba(10, 12, 16, 0.85);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1600;
  padding: 24px;
}

.text-editor-dialog {
  display: flex;
  flex-direction: column;
  width: clamp(920px, 90vw, 1680px);
  max-width: calc(100vw - 32px);
  height: clamp(580px, 90vh, 1200px);
  max-height: calc(100vh - 32px);
  background-color: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-dialog);
  overflow: hidden;
  animation: dialogFadeIn 0.15s ease-out;
}

@keyframes dialogFadeIn {
  from {
    opacity: 0;
    transform: scale(0.98);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}

/* Toast Alert Banner */
.toast-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 16px;
  font-size: 12px;
  border-bottom: 1px solid transparent;
}

.toast-banner.success {
  background-color: var(--tone-success-weak);
  color: var(--level-success);
  border-bottom-color: rgba(108, 203, 95, 0.3);
}

.toast-banner.error {
  background-color: var(--tone-error-weak);
  color: var(--level-error);
  border-bottom-color: var(--tone-error-strong);
}

.toast-icon {
  flex-shrink: 0;
}

.toast-fade-enter-active,
.toast-fade-leave-active {
  transition: all 0.2s ease;
}

.toast-fade-enter-from,
.toast-fade-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}

/* Editor Core Workspace */
.editor-workspace {
  flex: 1;
  position: relative;
  overflow: hidden;
  background-color: #1a1a1a;
  display: flex;
}

.editor-loading-overlay {
  position: absolute;
  inset: 0;
  background-color: rgba(26, 26, 26, 0.85);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  z-index: 10;
  color: var(--color-text-secondary);
  font-size: 13px;
}

.loading-spinner {
  width: 24px;
  height: 24px;
  border: 2px solid var(--stroke-3);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.code-editor-container {
  display: flex;
  width: 100%;
  height: 100%;
  overflow: hidden;
}
</style>
