<script setup lang="ts">
import { ref, watch, nextTick } from 'vue'
import { formatSize } from '../../utils/format'
import type { GameCFGFile } from '../../types'
import SvgIcon from '../SvgIcon.vue'

const props = defineProps<{
  currentScope: 'user' | 'game'
  selectedPresetPath: string
  availableFiles: GameCFGFile[]
  filesLoading: boolean
  filesError: string
  creatingFile: boolean
  managingFile: boolean
  canManageCurrentFile: boolean
  newFileOpen: boolean
  newFileName: string
  newFileError: string
  newFileHint: string
  newFilePreview: string
}>()

const emit = defineEmits<{
  (e: 'switchScope', scope: 'user' | 'game'): void
  (e: 'presetChange', event: Event): void
  (e: 'refreshFiles'): void
  (e: 'openNewFile'): void
  (e: 'createPracticeTemplate'): void
  (e: 'renameCurrentFile'): void
  (e: 'deleteCurrentFile'): void
  (e: 'update:newFileName', value: string): void
  (e: 'closeNewFile'): void
  (e: 'submitNewFile'): void
}>()

const newFileInput = ref<HTMLInputElement | null>(null)

watch(
  () => props.newFileOpen,
  (open) => {
    if (open) {
      nextTick(() => newFileInput.value?.focus())
    }
  }
)
</script>

<template>
  <!-- Scope & File Selector Toolbar -->
  <div class="editor-toolbar">
    <!-- Scope Segmented Control -->
    <div class="scope-selector">
      <button
        type="button"
        class="scope-btn"
        :class="{ active: currentScope === 'user' }"
        title="查看或修改当前账号配置 (730/local/cfg)"
        @click="emit('switchScope', 'user')"
      >
        <SvgIcon name="user" :size="13" />
        <span>当前账号配置 (730/local/cfg)</span>
      </button>
      <button
        type="button"
        class="scope-btn"
        :class="{ active: currentScope === 'game' }"
        title="查看或修改游戏通用配置 (game/csgo/cfg)"
        @click="emit('switchScope', 'game')"
      >
        <SvgIcon name="gamepad" :size="13" />
        <span>游戏通用配置 (game/csgo/cfg)</span>
      </button>
    </div>

    <!-- 文件选择：由后端扫描目录，用户直接挑，无需手输文件名 -->
    <div class="file-select-group">
      <label class="toolbar-label">选择文件:</label>
      <select
        :value="selectedPresetPath"
        class="select-control preset-select font-mono"
        :title="selectedPresetPath"
        :disabled="filesLoading || availableFiles.length === 0"
        @change="emit('presetChange', $event)"
      >
        <option v-if="availableFiles.length === 0" value="">
          {{ filesLoading ? '正在扫描...' : '未扫描到配置文件' }}
        </option>
        <option v-for="f in availableFiles" :key="f.name" :value="f.name">
          {{ f.name }}{{ f.size ? `  ·  ${formatSize(f.size)}` : '' }}{{ f.read_only ? '  [只读]' : '' }}
        </option>
      </select>
      <button
        type="button"
        class="btn btn-secondary btn-sm file-refresh-btn"
        :disabled="filesLoading"
        title="重新扫描目录"
        aria-label="重新扫描目录"
        @click="emit('refreshFiles')"
      >
        <SvgIcon name="refresh" :size="13" :class="{ spinning: filesLoading }" />
      </button>
      <button
        type="button"
        class="btn btn-secondary btn-sm file-new-btn"
        :disabled="filesLoading || creatingFile || managingFile"
        :title="`在 ${currentScope === 'game' ? 'game/csgo/cfg' : '730/local/cfg'} 下新建一个 .cfg 文件`"
        @click="emit('openNewFile')"
      >
        <SvgIcon name="plus" :size="13" />
        <span>新建</span>
      </button>
      <button
        type="button"
        class="btn btn-secondary btn-sm file-action-btn"
        :disabled="filesLoading || creatingFile || managingFile"
        data-testid="btn-create-practice-cfg"
        title="在 game/csgo/cfg 下新建一套开箱即用的离线跑图练习模板 practice.cfg"
        @click="emit('createPracticeTemplate')"
      >
        <SvgIcon name="zap" :size="13" />
        <span>跑图模板</span>
      </button>
      <button
        v-if="canManageCurrentFile"
        type="button"
        class="btn btn-secondary btn-sm file-action-btn"
        :disabled="filesLoading || managingFile"
        data-testid="btn-rename-cfg"
        title="重命名当前自定义配置文件"
        @click="emit('renameCurrentFile')"
      >
        <SvgIcon name="edit" :size="12" />
        <span>重命名</span>
      </button>
      <button
        v-if="canManageCurrentFile"
        type="button"
        class="btn btn-secondary btn-sm file-action-btn danger-action"
        :disabled="filesLoading || managingFile"
        data-testid="btn-delete-cfg"
        title="删除当前自定义配置文件（删除前自动留底备份）"
        @click="emit('deleteCurrentFile')"
      >
        <SvgIcon name="trash" :size="12" />
        <span>删除</span>
      </button>
      <span class="file-count">{{ availableFiles.length }} 个文件</span>

      <!-- 新建弹层：只问名字，建完直接打开 -->
      <div v-if="newFileOpen" class="new-file-pop" @keydown.esc.stop="emit('closeNewFile')">
        <p class="new-file-title">
          新建到 {{ currentScope === 'game' ? 'game/csgo/cfg' : '730/local/cfg' }}
        </p>
        <input
          ref="newFileInput"
          :value="newFileName"
          class="new-file-input font-mono"
          type="text"
          placeholder="例如 practice"
          @input="emit('update:newFileName', ($event.target as HTMLInputElement).value)"
          @keydown.enter.prevent="emit('submitNewFile')"
        />
        <p v-if="newFileError || newFileHint" class="new-file-error">
          {{ newFileError || newFileHint }}
        </p>
        <p v-else class="new-file-tip">
          将创建 <strong>{{ newFilePreview || 'xxx.cfg' }}</strong>（后缀自动补全）
        </p>
        <div class="new-file-actions">
          <button type="button" class="btn btn-secondary btn-sm" @click="emit('closeNewFile')">取消</button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="creatingFile || !newFileName.trim() || !!newFileHint"
            @click="emit('submitNewFile')"
          >
            {{ creatingFile ? '创建中…' : '创建' }}
          </button>
        </div>
      </div>
    </div>
  </div>

  <div v-if="filesError" class="files-error-bar">
    <SvgIcon name="alert-triangle" :size="14" />
    <span>{{ filesError }}</span>
  </div>
</template>

<style scoped>
/* Toolbar */
.editor-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 16px;
  background-color: #232323;
  border-bottom: 1px solid var(--border-color);
  gap: 16px;
  flex-wrap: wrap;
}

/* Scope Selector Segmented Button */
.scope-selector {
  display: flex;
  background-color: var(--bg-control);
  padding: 2px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border-control);
}

.scope-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 12px;
  font-size: 12px;
  font-weight: 500;
  background: transparent;
  color: var(--color-text-secondary);
  border: none;
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: all 0.15s ease;
  white-space: nowrap;
}

.scope-btn:hover:not(.active) {
  background-color: var(--bg-control-hover);
  color: var(--color-text);
}

.scope-btn.active {
  background-color: var(--accent);
  color: #ffffff;
  font-weight: 600;
}

/* Preset & Custom Select Group */
.new-file-pop {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  width: 300px;
  padding: 10px 12px;
  background: var(--bg-card-solid);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  box-shadow: 0 16px 40px rgba(0, 0, 0, 0.5);
  z-index: 30;
}

.new-file-title {
  margin: 0 0 8px;
  color: var(--color-text-muted);
  font-size: 11.5px;
}

.new-file-input {
  width: 100%;
  height: 32px;
  padding: 0 8px;
  box-sizing: border-box;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  color: var(--color-text);
  font-size: 12.5px;
  outline: none;
}

.new-file-input:focus {
  border-color: var(--accent);
}

.new-file-tip,
.new-file-error {
  margin: 6px 0 0;
  font-size: 11px;
  line-height: 1.5;
}

.new-file-tip {
  color: var(--color-text-muted);
}

.new-file-error {
  color: var(--level-warning);
}

.new-file-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 10px;
}

.file-select-group {
  position: relative; /* 新建弹层挂在它下面 */
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  justify-content: flex-end;
}

.toolbar-label {
  font-size: 12px;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.file-refresh-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  flex-shrink: 0;
}

.file-count {
  font-size: 12px;
  color: var(--color-text-muted);
  white-space: nowrap;
  font-family: var(--font-mono);
}

.files-error-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 16px 8px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  font-size: 12px;
}

.preset-select {
  min-width: 280px;
  max-width: 360px;
}

.custom-path-wrap {
  display: flex;
  align-items: center;
  gap: 6px;
}

.custom-path-input {
  width: 220px;
}
</style>
