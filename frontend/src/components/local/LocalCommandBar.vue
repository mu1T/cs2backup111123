<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'

withDefaults(
  defineProps<{
    hasSelectedUser: boolean
    snapshotCount: number
    portableBusy?: boolean
    netcafeActive?: boolean
  }>(),
  {
    portableBusy: false,
    netcafeActive: false,
  }
)

const emit = defineEmits<{
  (e: 'open-text-editor'): void
  (e: 'open-snapshots'): void
  (e: 'open-scene-profiles'): void
  (e: 'open-smurf-clone'): void
  (e: 'open-netcafe-mode'): void
  (e: 'export-portable'): void
  (e: 'import-portable'): void
}>()
</script>

<template>
  <!-- Top WinUI 3 CommandBar (single row at 1080px) -->
  <div class="winui-command-bar">
    <button
      class="command-bar-btn"
      :disabled="!hasSelectedUser"
      title="在软件内查看与修改当前账号的配置文件"
      @click="emit('open-text-editor')"
    >
      <SvgIcon name="file-text" size="13" />
      <span>编辑配置</span>
    </button>

    <button
      class="command-bar-btn"
      :disabled="!hasSelectedUser"
      title="查看历史快照与配置对比"
      @click="emit('open-snapshots')"
    >
      <SvgIcon name="clock" size="13" />
      <span>历史快照</span>
      <span v-if="snapshotCount > 0" class="command-badge">{{ snapshotCount }}</span>
    </button>

    <span class="command-bar-divider" aria-hidden="true"></span>

    <button
      class="command-bar-btn"
      data-testid="cmd-scene-profiles"
      title="保存和一键切换天梯、练枪、录集锦等场景方案"
      @click="emit('open-scene-profiles')"
    >
      <SvgIcon name="layers" size="13" />
      <span>场景方案</span>
    </button>

    <button
      class="command-bar-btn"
      data-testid="cmd-smurf-clone"
      title="把主力号键位和参数一键克隆到其他小号"
      @click="emit('open-smurf-clone')"
    >
      <SvgIcon name="users" size="13" />
      <span>克隆到小号</span>
    </button>

    <button
      class="command-bar-btn"
      :class="{ 'is-netcafe-active': netcafeActive }"
      data-testid="cmd-netcafe-mode"
      :title="netcafeActive ? '网吧临时模式进行中，点击查看或退出还原' : '先给当前电脑留底，套用你的配置，走之前一键无痕还原'"
      @click="emit('open-netcafe-mode')"
    >
      <SvgIcon name="laptop" size="13" />
      <span>网吧模式</span>
      <span v-if="netcafeActive" class="netcafe-dot" aria-hidden="true"></span>
    </button>

    <div class="command-bar-spacer"></div>

    <button
      class="command-bar-btn"
      :disabled="portableBusy"
      data-testid="cmd-export-portable"
      title="导出便携包：把当前账号配置或通用 CFG 打包成 ZIP，方便发群或拷 U 盘"
      @click="emit('export-portable')"
    >
      <SvgIcon name="download" size="13" />
      <span>导出</span>
    </button>

    <button
      class="command-bar-btn"
      :disabled="portableBusy"
      data-testid="cmd-import-portable"
      title="导入便携包：导入其他电脑导出的便携 ZIP 配置包"
      @click="emit('import-portable')"
    >
      <SvgIcon name="upload" size="13" />
      <span>导入</span>
    </button>
  </div>
</template>

<style scoped>
.winui-command-bar {
  display: flex;
  align-items: center;
  flex-wrap: nowrap;
  gap: 5px;
  padding: 6px 8px;
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-card);
  flex-shrink: 0;
  overflow-x: auto;
  scrollbar-width: none;
}

.winui-command-bar::-webkit-scrollbar {
  display: none;
}

.command-bar-divider {
  width: 1px;
  height: 16px;
  background: var(--stroke-2);
  flex-shrink: 0;
  margin: 0 1px;
}

.command-bar-spacer {
  flex: 1;
  min-width: 4px;
}

.command-bar-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 30px;
  padding: 0 8px;
  white-space: nowrap;
  flex-shrink: 0;
  font-size: 12px;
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

.command-bar-btn.is-netcafe-active {
  background: var(--status-warning-fill);
  border-color: var(--status-warning-stroke);
  color: var(--level-warning);
}

.netcafe-dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-pill);
  background: var(--level-warning);
  flex-shrink: 0;
}

.command-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 17px;
  padding: 0 4px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  background: var(--tone-accent-strong);
  color: var(--accent-light);
  border: 1px solid var(--tone-info-stroke);
}
</style>
