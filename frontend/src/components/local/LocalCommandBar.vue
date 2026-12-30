<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'

withDefaults(
  defineProps<{
    hasSelectedUser: boolean
    snapshotCount: number
    portableBusy?: boolean
  }>(),
  {
    portableBusy: false,
  }
)

const emit = defineEmits<{
  (e: 'open-text-editor'): void
  (e: 'open-snapshots'): void
  (e: 'export-portable'): void
  (e: 'import-portable'): void
}>()
</script>

<template>
  <!-- Top WinUI 3 CommandBar -->
  <div class="winui-command-bar">
    <button
      class="command-bar-btn"
      :disabled="!hasSelectedUser"
      title="在软件内查看与修改当前账号的配置文件"
      @click="emit('open-text-editor')"
    >
      <SvgIcon name="file-text" size="14" />
      <span>编辑配置文件</span>
    </button>

    <button
      class="command-bar-btn"
      :disabled="!hasSelectedUser"
      title="查看历史快照与配置对比"
      @click="emit('open-snapshots')"
    >
      <SvgIcon name="clock" size="14" />
      <span>历史备份与对比</span>
      <span v-if="snapshotCount > 0" class="command-badge">{{ snapshotCount }}</span>
    </button>

    <div class="command-bar-spacer"></div>

    <button
      class="command-bar-btn"
      :disabled="portableBusy"
      data-testid="cmd-export-portable"
      title="把当前账号配置或通用 CFG 打包成 ZIP，方便发群或拷 U 盘"
      @click="emit('export-portable')"
    >
      <SvgIcon name="download" size="14" />
      <span>导出便携包</span>
    </button>

    <button
      class="command-bar-btn"
      :disabled="portableBusy"
      data-testid="cmd-import-portable"
      title="导入其他电脑导出的便携 ZIP 配置包"
      @click="emit('import-portable')"
    >
      <SvgIcon name="upload" size="14" />
      <span>导入便携包</span>
    </button>
  </div>
</template>

<style scoped>
.winui-command-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  padding: 8px 12px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-card);
  flex-shrink: 0;
}

.command-bar-spacer {
  flex: 1;
  min-width: 8px;
}

.command-bar-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  white-space: nowrap;
  flex-shrink: 0;
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text);
  background: var(--surface-3);
  border: 1px solid var(--surface-4);
  border-radius: var(--radius-control);
  cursor: pointer;
  transition: var(--transition-fast);
  user-select: none;
}

.command-bar-btn:hover:not(:disabled) {
  background: var(--stroke-2);
  border-color: var(--stroke-3);
}

.command-bar-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.command-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 20px;
  height: 19px;
  padding: 0 4px;
  border-radius: var(--radius-pill);
  font-size: 12px;
  font-weight: 600;
  line-height: 1;
  background: var(--tone-accent-strong);
  color: var(--accent-light);
  border: 1px solid var(--tone-info-stroke);
}
</style>
