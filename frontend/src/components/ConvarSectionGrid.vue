<script setup lang="ts">
import SvgIcon from './SvgIcon.vue'
import type { ConvarEntry } from '../types'
import { formatNumericDisplay, type OverviewFieldSpec, type SourceBadgeMeta } from '../utils/configOverview'

export interface ResolvedOverviewRow {
  spec: OverviewFieldSpec
  entry: ConvarEntry
  displayValue: string
  badge: SourceBadgeMeta
  command: string
}

const props = withDefaults(
  defineProps<{
    rows: ResolvedOverviewRow[]
    columns?: 2 | 3
    copiedId: string
    formatOverrideNumeric?: boolean
  }>(),
  {
    columns: 3,
    formatOverrideNumeric: false,
  },
)

const emit = defineEmits<{
  (e: 'copy', id: string, command: string): void
}>()

function formatOverrideValue(raw: string): string {
  return props.formatOverrideNumeric ? formatNumericDisplay(raw, 4) : raw
}
</script>

<template>
  <div class="convar-grid" :class="{ 'three-col': columns === 3 }">
    <div
      v-for="row in rows"
      :key="row.spec.key"
      class="convar-card"
      :class="{ overridden: row.entry.overridden_by_cfg }"
    >
      <div class="convar-card-top">
        <div class="convar-label-col">
          <span class="convar-label">{{ row.spec.label }}</span>
          <span class="convar-key mono-font">{{ row.entry.raw_key || row.spec.key }}</span>
        </div>
        <div class="convar-actions">
          <span class="source-badge" :class="`tone-${row.badge.tone}`" :title="row.badge.tooltip">
            {{ row.badge.shortLabel }}
          </span>
          <button
            class="btn-copy-cmd"
            :data-testid="`copy-convar-${row.spec.key}`"
            :title="`复制指令：${row.command}`"
            @click="emit('copy', `cv:${row.spec.key}`, row.command)"
          >
            <SvgIcon :name="copiedId === `cv:${row.spec.key}` ? 'check' : 'copy'" size="11" />
          </button>
        </div>
      </div>
      <div class="convar-value-row">
        <span class="convar-value mono-font" :title="row.displayValue">{{ row.displayValue }}</span>
        <span v-if="row.entry.overridden_by_cfg && row.entry.vcfg_value" class="override-pill mono-font">
          覆盖 .vcfg: {{ formatOverrideValue(row.entry.vcfg_value) }}
        </span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.convar-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.convar-grid.three-col {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.convar-card {
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: rgba(0, 0, 0, 0.18);
  border: 1px solid var(--stroke-1);
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}

.convar-card.overridden {
  border-color: rgba(108, 203, 95, 0.4);
  background: rgba(108, 203, 95, 0.06);
}

.convar-card-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 6px;
}

.convar-label-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.convar-label {
  font-size: 12px;
  color: var(--color-text);
  font-weight: 500;
}

.convar-key {
  font-size: 10.5px;
  color: var(--color-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.convar-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.convar-value-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  flex-wrap: wrap;
}

.convar-value {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}

.source-badge {
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 6px;
  border-radius: var(--radius-pill);
  font-size: 10.5px;
  white-space: nowrap;
}

.source-badge.tone-autoexec {
  color: #b6e8af;
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
}

.source-badge.tone-launch {
  color: #60cdff;
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
}

.source-badge.tone-user {
  color: #d4d4ff;
  background: rgba(139, 92, 246, 0.14);
  border: 1px solid rgba(139, 92, 246, 0.3);
}

.source-badge.tone-machine {
  color: #fcd34d;
  background: rgba(251, 191, 36, 0.12);
  border: 1px solid rgba(251, 191, 36, 0.28);
}

.source-badge.tone-default {
  color: var(--color-text-muted);
  background: rgba(255, 255, 255, 0.05);
  border: 1px solid var(--stroke-1);
}

.override-pill {
  font-size: 10.5px;
  color: #b6e8af;
  background: rgba(108, 203, 95, 0.14);
  border-radius: 3px;
  padding: 1px 5px;
}

.btn-copy-cmd {
  width: 22px;
  height: 22px;
  border-radius: var(--radius-control);
  background: transparent;
  border: 1px solid transparent;
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.btn-copy-cmd:hover {
  background: var(--surface-4);
  border-color: var(--stroke-2);
  color: var(--color-text);
}

.mono-font {
  font-family: var(--font-mono);
}

@media (max-width: 860px) {
  .convar-grid.three-col {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
