<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'

defineProps<{
  hasSelectedUser: boolean
  snapshotCount: number
}>()

const emit = defineEmits<{
  (e: 'open-video'): void
  (e: 'open-launch-options'): void
  (e: 'open-text-editor'): void
  (e: 'open-snapshots'): void
}>()
</script>

<template>
  <!-- Top WinUI 3 CommandBar -->
  <div class="winui-command-bar">
    <button
      class="command-bar-btn"
      :disabled="!hasSelectedUser"
      title="打开 CS2 画质精细调校与 4:3 比例控制"
      @click="emit('open-video')"
    >
      <SvgIcon name="monitor" size="14" />
      <span>画质设置</span>
    </button>

    <button
      class="command-bar-btn"
      :disabled="!hasSelectedUser"
      title="修改 CS2 命令行启动项参数"
      @click="emit('open-launch-options')"
    >
      <SvgIcon name="terminal" size="14" />
      <span>修改启动项</span>
    </button>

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
      title="查看历史备份快照时间线与差异比对"
      @click="emit('open-snapshots')"
    >
      <SvgIcon name="clock" size="14" />
      <span>历史备份与对比</span>
      <span v-if="snapshotCount > 0" class="command-badge">{{ snapshotCount }}</span>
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
  border-radius: 8px;
  flex-shrink: 0;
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
  color: #ffffff;
  background: var(--surface-3);
  border: 1px solid var(--surface-4);
  border-radius: 6px;
  cursor: pointer;
  transition: all 0.15s ease;
  user-select: none;
}

.command-bar-btn:hover:not(:disabled) {
  background: var(--stroke-2);
  border-color: rgba(255, 255, 255, 0.16);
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
  border-radius: 10px;
  font-size: 12px;
  font-weight: 600;
  line-height: 1;
  background: rgba(0, 103, 192, 0.3);
  color: #60a5fa;
  border: 1px solid rgba(0, 103, 192, 0.4);
}
</style>
