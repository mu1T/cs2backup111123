<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'

defineProps<{
  lineCount: number
  charCount: number
  isDirty: boolean
  currentFileReadOnly: boolean
  restoreReadOnly: boolean
  loading: boolean
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'update:restoreReadOnly', value: boolean): void
  (e: 'reload'): void
  (e: 'close'): void
  (e: 'save'): void
}>()
</script>

<template>
  <!-- Editor Footer & Actions -->
  <div class="editor-footer">
    <div class="footer-status-bar">
      <span class="status-item">
        <SvgIcon name="file-text" :size="13" />
        <span>共 {{ lineCount }} 行</span>
      </span>
      <span class="status-separator">|</span>
      <span class="status-item">
        <span>{{ charCount.toLocaleString() }} 字符</span>
      </span>
      <span class="status-separator">|</span>
      <span class="status-item font-mono text-muted">UTF-8</span>
      <span v-if="isDirty" class="status-dirty-pill">
        未保存修改 (Ctrl+S)
      </span>
    </div>

    <div class="footer-actions">
      <label
        v-if="currentFileReadOnly"
        class="readonly-restore-toggle"
        data-testid="readonly-restore-toggle"
        title="保存后自动恢复只读，防止游戏重置这个文件"
      >
        <input
          :checked="restoreReadOnly"
          type="checkbox"
          class="readonly-restore-checkbox"
          data-testid="readonly-restore-checkbox"
          @change="emit('update:restoreReadOnly', ($event.target as HTMLInputElement).checked)"
        />
        <SvgIcon :name="restoreReadOnly ? 'lock' : 'unlock'" :size="12" />
        <span>保存后恢复只读</span>
      </label>

      <button
        class="btn btn-secondary"
        :disabled="loading || saving || !isDirty"
        title="重新读取文件，放弃当前改动"
        @click="emit('reload')"
      >
        <SvgIcon name="refresh" :size="13" />
        <span>重新载入 / 放弃修改</span>
      </button>

      <button
        class="btn btn-secondary"
        @click="emit('close')"
      >
        关闭
      </button>

      <button
        class="btn btn-primary"
        :disabled="loading || saving || !isDirty"
        title="保存修改 (Ctrl+S)"
        @click="emit('save')"
      >
        <SvgIcon v-if="!saving" name="check" :size="14" />
        <span v-if="saving" class="spinner-small"></span>
        <span>{{ saving ? '正在保存...' : '保存修改' }}</span>
      </button>
    </div>
  </div>
</template>

<style scoped>
/* Footer */
.editor-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 16px;
  background-color: var(--bg-surface-alt);
  border-top: 1px solid var(--border-color);
  gap: 12px 16px;
  flex-wrap: wrap;
}

.footer-status-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--color-text-secondary);
}

.status-item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.status-separator {
  color: var(--border-color);
}

.status-dirty-pill {
  font-size: 12px;
  font-weight: 600;
  color: var(--level-warning);
  background: rgba(252, 225, 0, 0.12);
  border: 1px solid rgba(252, 225, 0, 0.25);
  padding: 1px 8px;
  border-radius: var(--radius-sm);
}

.footer-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.readonly-restore-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 10px;
  font-size: 12px;
  color: var(--color-text);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-sm);
  cursor: pointer;
  user-select: none;
  white-space: nowrap;
  transition: background-color 0.15s ease, border-color 0.15s ease;
}

.readonly-restore-toggle:hover {
  background: var(--bg-control-hover);
  border-color: var(--tone-accent-mid);
}

.readonly-restore-checkbox {
  margin: 0;
  width: 14px;
  height: 14px;
  accent-color: var(--accent);
  cursor: pointer;
}

.spinner-small {
  --spinner-size: 13px;
  --spinner-border: rgba(255, 255, 255, 0.3);
}
</style>
