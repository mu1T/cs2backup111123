<script setup lang="ts">
import SvgIcon from './SvgIcon.vue'
import type { ConvarEntry } from '../types'
import {
  formatNumericDisplay,
  normalizeBoolConvarValue,
  type OverviewFieldEditor,
  type OverviewFieldSpec,
  type SourceBadgeMeta,
} from '../utils/configOverview'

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
    editMode?: boolean
    draftValues?: Record<string, string>
    managedValues?: Record<string, string>
    dirtyKeys?: Record<string, boolean>
    pendingRemoveKeys?: Record<string, boolean>
    disabled?: boolean
  }>(),
  {
    columns: 2,
    formatOverrideNumeric: false,
    editMode: false,
    draftValues: () => ({}),
    managedValues: () => ({}),
    dirtyKeys: () => ({}),
    pendingRemoveKeys: () => ({}),
    disabled: false,
  },
)

const emit = defineEmits<{
  (e: 'copy', id: string, command: string): void
  (e: 'update-draft', key: string, value: string): void
  (e: 'remove-managed', key: string): void
  (e: 'undo-draft', key: string): void
}>()

function formatOverrideValue(raw: string): string {
  return props.formatOverrideNumeric ? formatNumericDisplay(raw, 4) : raw
}

function isManaged(key: string): boolean {
  return Object.prototype.hasOwnProperty.call(props.managedValues, key)
}

function isDirty(key: string): boolean {
  return Boolean(props.dirtyKeys[key])
}

function isPendingRemove(key: string): boolean {
  return Boolean(props.pendingRemoveKeys[key])
}

function currentEditRaw(row: ResolvedOverviewRow): string {
  const key = row.spec.key
  if (Object.prototype.hasOwnProperty.call(props.draftValues, key)) {
    return props.draftValues[key]
  }
  if (isManaged(key)) {
    return props.managedValues[key]
  }
  return row.entry.value ?? ''
}

function currentNumericValue(row: ResolvedOverviewRow, editor: Extract<OverviewFieldEditor, { kind: 'range' }>): number {
  const raw = currentEditRaw(row)
  const parsed = Number(String(raw).trim())
  if (Number.isFinite(parsed)) return parsed
  return editor.min
}

function clampedSliderValue(row: ResolvedOverviewRow, editor: Extract<OverviewFieldEditor, { kind: 'range' }>): number {
  const val = currentNumericValue(row, editor)
  if (val < editor.min) return editor.min
  if (val > editor.max) return editor.max
  return val
}

function numberInputMax(key: string, editor: Extract<OverviewFieldEditor, { kind: 'range' }>): number {
  if (key === 'sensitivity') return 100
  if (key === 'zoom_sensitivity_ratio' || key === 'sensitivity_y_scale') return 10
  if (key === 'm_yaw') return 1
  return editor.max
}

function numberInputMin(key: string, editor: Extract<OverviewFieldEditor, { kind: 'range' }>): number {
  if (key === 'sensitivity' || key === 'zoom_sensitivity_ratio') return 0.01
  if (key === 'm_yaw') return 0.0001
  if (key === 'sensitivity_y_scale') return 0.1
  return editor.min
}

function onRangeInput(key: string, editor: Extract<OverviewFieldEditor, { kind: 'range' }>, e: Event) {
  const raw = (e.target as HTMLInputElement).value
  const parsed = Number(raw)
  if (!Number.isFinite(parsed)) return
  const formatted = formatNumericDisplay(parsed, editor.decimals ?? 2)
  emit('update-draft', key, formatted)
}

function onNumberInput(key: string, e: Event) {
  const raw = (e.target as HTMLInputElement).value.trim()
  if (raw === '') return
  const parsed = Number(raw)
  if (!Number.isFinite(parsed)) return
  emit('update-draft', key, raw)
}

function onBoolToggle(row: ResolvedOverviewRow) {
  const next = normalizeBoolConvarValue(currentEditRaw(row)) === '1' ? '0' : '1'
  emit('update-draft', row.spec.key, next)
}

function onEnumChange(key: string, e: Event) {
  const val = (e.target as HTMLSelectElement).value
  emit('update-draft', key, val)
}
</script>

<template>
  <div class="convar-grid" :class="{ 'three-col': columns === 3, 'is-editing-grid': editMode }">
    <div
      v-for="row in rows"
      :key="row.spec.key"
      class="convar-row"
      :class="{
        overridden: !editMode && row.entry.overridden_by_cfg,
        'editing-row': editMode,
        'is-dirty': editMode && isDirty(row.spec.key),
        'is-removing': editMode && isPendingRemove(row.spec.key),
        'is-readonly': editMode && row.spec.editor?.kind === 'readonly',
      }"
      :data-testid="`convar-row-${row.spec.key}`"
    >
      <!-- Read-only Calm WinUI 3 Row -->
      <template v-if="!editMode">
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
                v-if="isManaged(row.spec.key)"
                class="managed-pill"
                title="此参数由本工具写入 autoexec.cfg 常用参数区"
              >
                工具已写
              </span>
              <span
                v-else-if="row.entry.overridden_by_cfg && row.entry.vcfg_value"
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
      </template>

      <!-- Visual Edit Mode Row -->
      <template v-else>
        <div class="edit-row-top">
          <div class="convar-left">
            <div class="edit-label-line">
              <span class="convar-label">{{ row.spec.label }}</span>
              <span v-if="isPendingRemove(row.spec.key)" class="edit-status-tag removing">将移出</span>
              <span v-else-if="isDirty(row.spec.key)" class="edit-status-tag dirty">已修改</span>
              <span v-else-if="isManaged(row.spec.key)" class="managed-pill">工具已写</span>
            </div>
            <span class="convar-key mono-font">{{ row.spec.key }}</span>
          </div>

          <div class="edit-row-actions">
            <button
              v-if="isDirty(row.spec.key) || isPendingRemove(row.spec.key)"
              type="button"
              class="btn-row-action"
              :disabled="disabled"
              :data-testid="`undo-convar-${row.spec.key}`"
              @click="emit('undo-draft', row.spec.key)"
            >
              {{ isPendingRemove(row.spec.key) ? '取消移出' : '撤销' }}
            </button>
            <button
              v-else-if="isManaged(row.spec.key) && row.spec.editor?.kind !== 'readonly'"
              type="button"
              class="btn-row-action danger"
              :disabled="disabled"
              :data-testid="`remove-managed-convar-${row.spec.key}`"
              title="保存时把这项从 autoexec.cfg 移出，恢复游戏原有值"
              @click="emit('remove-managed', row.spec.key)"
            >
              还原默认
            </button>
          </div>
        </div>

        <div class="edit-row-control">
          <!-- Pending removal placeholder -->
          <div v-if="isPendingRemove(row.spec.key)" class="readonly-hint">
            保存后将从 autoexec.cfg 移出此参数，恢复账号原设置
          </div>

          <!-- Range slider + numeric input -->
          <div
            v-else-if="row.spec.editor?.kind === 'range'"
            class="range-control-wrap"
          >
            <input
              type="range"
              class="convar-slider"
              :min="row.spec.editor.min"
              :max="row.spec.editor.max"
              :step="row.spec.editor.step"
              :value="clampedSliderValue(row, row.spec.editor)"
              :disabled="disabled"
              :aria-label="row.spec.label"
              :data-testid="`slider-convar-${row.spec.key}`"
              @input="onRangeInput(row.spec.key, row.spec.editor, $event)"
            />
            <div class="range-num-box">
              <input
                type="number"
                class="input-control convar-num-input mono-font"
                :min="numberInputMin(row.spec.key, row.spec.editor)"
                :max="numberInputMax(row.spec.key, row.spec.editor)"
                :step="row.spec.editor.step"
                :value="currentEditRaw(row)"
                :disabled="disabled"
                :aria-label="`${row.spec.label} 数值`"
                :data-testid="`input-convar-${row.spec.key}`"
                @input="onNumberInput(row.spec.key, $event)"
              />
              <span
                v-if="row.spec.editor.zeroLabel && Number(currentEditRaw(row)) === 0"
                class="range-unit-hint"
              >
                {{ row.spec.editor.zeroLabel }}
              </span>
              <span v-else-if="row.spec.editor.unit" class="range-unit-hint">
                {{ row.spec.editor.unit }}
              </span>
            </div>
          </div>

          <!-- Boolean switch -->
          <div v-else-if="row.spec.editor?.kind === 'bool'" class="bool-control-wrap">
            <button
              type="button"
              role="switch"
              class="winui-switch"
              :class="{ checked: normalizeBoolConvarValue(currentEditRaw(row)) === '1' }"
              :aria-checked="normalizeBoolConvarValue(currentEditRaw(row)) === '1'"
              :aria-label="row.spec.label"
              :disabled="disabled"
              :data-testid="`switch-convar-${row.spec.key}`"
              @click="onBoolToggle(row)"
            >
              <span class="winui-switch-thumb"></span>
            </button>
            <span class="bool-state-label">
              {{ normalizeBoolConvarValue(currentEditRaw(row)) === '1' ? '开启' : '关闭' }}
            </span>
          </div>

          <!-- Enum select -->
          <select
            v-else-if="row.spec.editor?.kind === 'enum'"
            class="select-control convar-enum-select"
            :value="String(currentEditRaw(row)).trim()"
            :disabled="disabled"
            :aria-label="row.spec.label"
            :data-testid="`select-convar-${row.spec.key}`"
            @change="onEnumChange(row.spec.key, $event)"
          >
            <option
              v-for="opt in row.spec.editor.options"
              :key="opt.value"
              :value="opt.value"
            >
              {{ opt.label }}
            </option>
          </select>

          <!-- Readonly field (e.g. sound_device_override) -->
          <div v-else class="readonly-hint">
            <span class="readonly-val mono-font">{{ row.displayValue }}</span>
            <span v-if="row.spec.editor?.kind === 'readonly'" class="readonly-reason">
              · {{ row.spec.editor.reason }}
            </span>
          </div>
        </div>
      </template>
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

.convar-row.editing-row {
  flex-direction: column;
  align-items: stretch;
  gap: 8px;
  padding: 10px 12px;
}

.convar-row.is-dirty {
  border-left: 2px solid var(--accent-light);
  background: var(--bg-card-hover);
}

.convar-row.is-removing {
  border-left: 2px solid var(--level-warning);
  opacity: 0.85;
}

.convar-row.is-readonly {
  opacity: 0.78;
}

.convar-left {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  flex: 1;
}

.edit-label-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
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
  max-width: 56%;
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
  gap: 4px;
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

.managed-pill {
  font-size: 10px;
  line-height: 1.3;
  padding: 1px 5px;
  border-radius: var(--radius-xs);
  background: var(--tone-info-weak);
  color: var(--accent-light);
  white-space: nowrap;
  flex-shrink: 0;
}

.edit-status-tag {
  font-size: 10px;
  line-height: 1.3;
  padding: 1px 5px;
  border-radius: var(--radius-xs);
  white-space: nowrap;
  flex-shrink: 0;
}

.edit-status-tag.dirty {
  background: var(--tone-info-weak);
  color: var(--accent-light);
  font-weight: 600;
}

.edit-status-tag.removing {
  background: var(--status-warning-fill);
  color: var(--level-warning);
  font-weight: 600;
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

/* ---- Visual Editor Controls ---- */
.edit-row-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}

.edit-row-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.btn-row-action {
  height: 22px;
  padding: 0 7px;
  border-radius: var(--radius-xs);
  border: 1px solid var(--border-control);
  background: var(--bg-app);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-row-action:hover:not(:disabled) {
  color: var(--color-text);
  border-color: var(--border-control-hover);
}

.btn-row-action.danger:hover:not(:disabled) {
  color: var(--level-warning);
  border-color: var(--status-warning-stroke);
}

.btn-row-action:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.edit-row-control {
  display: flex;
  align-items: center;
  min-height: 28px;
}

.range-control-wrap {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
}

.convar-slider {
  flex: 1;
  min-width: 80px;
  height: 4px;
  accent-color: var(--accent);
  cursor: pointer;
}

.range-num-box {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
}

.convar-num-input {
  width: 78px;
  height: 26px;
  font-size: 12px;
  padding: 0 6px;
  text-align: right;
}

.range-unit-hint {
  font-size: 11px;
  color: var(--color-text-muted);
  white-space: nowrap;
}

.bool-control-wrap {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.winui-switch {
  position: relative;
  width: 36px;
  height: 18px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border-control-hover);
  background: var(--bg-app);
  cursor: pointer;
  padding: 0;
  transition: var(--transition-fast);
}

.winui-switch.checked {
  background: var(--accent);
  border-color: var(--accent);
}

.winui-switch-thumb {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 12px;
  height: 12px;
  border-radius: var(--radius-full);
  background: var(--color-text-secondary);
  transition: transform 0.14s ease, background 0.14s ease;
}

.winui-switch.checked .winui-switch-thumb {
  transform: translateX(18px);
  background: var(--accent-text);
}

.bool-state-label {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.convar-enum-select {
  width: 100%;
  height: 28px;
  font-size: 12px;
}

.readonly-hint {
  font-size: 11.5px;
  color: var(--color-text-muted);
  line-height: 1.4;
}

.readonly-val {
  color: var(--color-text-secondary);
}

.readonly-reason {
  color: var(--color-text-muted);
}

@media (min-width: 1440px) {
  .convar-grid:not(.is-editing-grid) {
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
