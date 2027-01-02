<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'

defineProps<{
  accountId: string
  currentScope: 'user' | 'game'
  currentRelPath: string
  currentFileReadOnly: boolean
  isDirty: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()
</script>

<template>
  <!-- Modal Header -->
  <div class="editor-header">
    <div class="header-left">
      <div class="header-icon-box">
        <SvgIcon name="file-text" :size="18" class="text-accent" />
      </div>
      <div class="header-title-box">
        <div class="title-row">
          <h3 id="editor-dialog-title" class="modal-title">配置文件编辑器</h3>
          <span
            v-if="currentFileReadOnly"
            class="readonly-badge"
            data-testid="readonly-badge"
            title="当前文件具有系统只读属性"
          >
            <SvgIcon name="lock" :size="11" />
            <span>只读</span>
          </span>
          <span v-if="isDirty" class="dirty-badge" title="当前内容与磁盘文件不一致">
            * 未保存修改
          </span>
        </div>
        <div class="header-meta">
          <span class="scope-indicator">
            {{ currentScope === 'game' ? '游戏通用配置' : `账号配置 (${accountId})` }}
          </span>
          <span class="file-path-badge font-mono" :title="currentRelPath">{{ currentRelPath }}</span>
        </div>
      </div>
    </div>

    <div class="header-right">
      <button class="btn-close" title="关闭 (Esc)" @click="emit('close')">
        <SvgIcon name="close" :size="16" />
      </button>
    </div>
  </div>
</template>

<style scoped>
/* Header */
.editor-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 20px;
  background-color: var(--bg-surface-alt);
  border-bottom: 1px solid var(--border-color);
}

.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.header-icon-box {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  background: var(--accent-subtle);
  border-radius: var(--radius-md);
  border: 1px solid var(--tone-accent-mid);
}

.title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.readonly-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  font-weight: 600;
  color: var(--accent);
  background: var(--accent-subtle);
  border: 1px solid var(--tone-accent-mid);
  padding: 1px 7px;
  border-radius: var(--radius-sm);
}

.dirty-badge {
  font-size: 12px;
  font-weight: 600;
  color: var(--level-warning);
  background: rgba(252, 225, 0, 0.12);
  border: 1px solid rgba(252, 225, 0, 0.3);
  padding: 1px 6px;
  border-radius: var(--radius-sm);
}

.header-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 2px;
  font-size: 12px;
}

.scope-indicator {
  color: var(--color-text-secondary);
}

.file-path-badge {
  color: var(--accent);
  background: var(--bg-control);
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  border: 1px solid var(--border-control);
  font-size: 12px;
}

.header-right {
  display: flex;
  align-items: center;
}

.btn-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  background: transparent;
  border: none;
  color: var(--color-text-secondary);
  cursor: pointer;
  border-radius: var(--radius-md);
  transition: all 0.15s ease;
}

.btn-close:hover {
  background-color: var(--bg-control-hover);
  color: #ffffff;
}
</style>
