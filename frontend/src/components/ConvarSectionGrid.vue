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
    columns: 2,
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
      class="convar-row"
      :class="{ overridden: row.entry.overridden_by_cfg }"
    >
      <div class="convar-left">
        <span class="convar-label">{{ row.spec.label }}</span>
        <span class="convar-key mono-font">{{ row.entry.raw_key || row.spec.key }}</span>
      </div>

      <div class="convar-right">
        <div class="convar-val-col">
          <span class="convar-value mono-font" :title="row.displayValue">{{ row.displayValue }}</span>
          <div class="convar-meta-line">
            <span
              class="source-meta"
              :class="`tone-${row.badge.tone}`"
              :title="row.badge.tooltip"
            >
              {{ row.badge.shortLabel }}
            </span>
            <span
              v-if="row.entry.overridden_by_cfg && row.entry.vcfg_value"
              class="override-hint mono-font"
            >
              · 原账号: {{ formatOverrideValue(row.entry.vcfg_value) }}
            </span>
          </div>
        </div>

        <button
          type="button"
          class="btn-copy-cmd"
          :data-testid="`copy-convar-${row.spec.key}`"
          :title="`复制指令：${row.command}`"
          @click="emit('copy', `cv:${row.spec.key}`, row.command)"
        >
          <SvgIcon :name="copiedId === `cv:${row.spec.key}` ? 'check' : 'copy'" :size="12" />
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.convar-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
}

.convar-grid.three-col {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

/* Native WinUI 3 settings row — calm single-layer card, zero nested boxes */
.convar-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 46px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  min-width: 0;
  transition: var(--transition-fast);
}

.convar-row:hover {
  background: var(--bg-card-hover);
  border-color: var(--border-control-hover);
}

.convar-row.overridden {
  border-left: 2px solid var(--level-success);
}

.convar-left {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  flex: 1;
}

.convar-label {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--color-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.convar-key {
  font-size: 11px;
  color: var(--color-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.convar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
  max-width: 52%;
}

.convar-val-col {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 1px;
  min-width: 0;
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

.convar-meta-line {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: 100%;
  overflow: hidden;
}

/* Calm monochrome source label — no rainbow pill spam */
.source-meta {
  font-size: 10.5px;
  color: var(--color-text-muted);
  white-space: nowrap;
}

.source-meta.tone-autoexec {
  color: var(--level-success);
}

.source-meta.tone-launch {
  color: var(--accent-light);
}

.override-hint {
  font-size: 10.5px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.btn-copy-cmd {
  width: 24px;
  height: 24px;
  border-radius: var(--radius-control);
  background: transparent;
  border: 1px solid transparent;
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  opacity: 0.6;
  transition: var(--transition-fast);
}

.convar-row:hover .btn-copy-cmd,
.btn-copy-cmd:focus-visible {
  opacity: 1;
}

.btn-copy-cmd:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

@media (min-width: 1440px) {
  .convar-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 780px) {
  .convar-grid,
  .convar-grid.three-col {
    grid-template-columns: 1fr;
  }
}
</style>
