<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'
import SemanticDiffPanel from '../SemanticDiffPanel.vue'
import type { SemanticDiffReport, UserCardInfo } from '../../types'

const props = defineProps<{
  modelValue: string
  otherAccounts: UserCardInfo[]
  compareLeftTitle: string
  compareRightTitle: string
  compareReport: SemanticDiffReport | null
  compareLoading: boolean
  compareError: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
}>()

function onSelectChange(event: Event) {
  emit('update:modelValue', (event.target as HTMLSelectElement).value)
}
</script>

<template>
  <div class="compare-tab-pane" data-testid="compare-tab-pane">
    <div class="pane-header">
      <div class="pane-title-group">
        <h4 class="pane-title">跨账号对比</h4>
        <span class="pane-sub">对比当前账号与本机其他 Steam 账号的生效配置</span>
      </div>
      <div class="compare-picker-inline">
        <span class="compare-side-text mono-font">{{ compareLeftTitle }}</span>
        <span class="compare-vs">VS</span>
        <select
          id="compare-target-account"
          :value="props.modelValue"
          aria-label="选择对比账号"
          data-testid="compare-target-select"
          class="select-control compare-select"
          :disabled="otherAccounts.length === 0"
          @change="onSelectChange"
        >
          <option v-if="otherAccounts.length === 0" value="">暂无其他本地账号</option>
          <option
            v-for="acct in otherAccounts"
            :key="acct.account_id"
            :value="acct.account_id"
          >
            {{ acct.username ? `${acct.username} (${acct.account_id})` : acct.account_id }}
          </option>
        </select>
      </div>
    </div>

    <div v-if="otherAccounts.length === 0" class="empty-state-card">
      <SvgIcon name="info" :size="16" />
      <span>目前只有一个本地 Steam 账号，登录其他账号后就能在这里对比配置。</span>
    </div>

    <SemanticDiffPanel
      v-else
      :report="compareReport"
      :loading="compareLoading"
      :error="compareError"
      :left-title="compareLeftTitle"
      :right-title="compareRightTitle"
    />
  </div>
</template>

<style scoped>
/* ---- Cross-Account Compare Pane Header ---- */
.compare-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.pane-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.pane-title-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.pane-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--color-text);
}

.pane-sub {
  font-size: 12px;
  color: var(--color-text-muted);
}

.compare-picker-inline {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.compare-side-text {
  font-size: 12px;
  color: var(--color-text-secondary);
  padding: 4px 8px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
}

.compare-vs {
  font-size: 11px;
  font-weight: 600;
  color: var(--color-text-muted);
}

.compare-select {
  height: var(--control-height-sm);
  min-width: 190px;
  max-width: 280px;
  font-size: 12px;
}

.empty-state-card {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 20px;
  border-radius: var(--radius-card);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  color: var(--color-text-secondary);
  font-size: 13px;
}
</style>
