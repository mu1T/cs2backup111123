<script setup lang="ts">
import { computed, ref } from 'vue'
import SvgIcon from './SvgIcon.vue'
import type { BindingLogic } from '../types'
import { findCommand } from '../utils/cfgCommands'
import { translateBindAction } from '../utils/configOverview'

const props = withDefaults(
  defineProps<{
    logic: BindingLogic
    compact?: boolean
  }>(),
  {
    compact: false,
  },
)

const showRawBodies = ref(false)

const kindMeta = computed(() => {
  switch (props.logic.kind) {
    case 'toggle':
      return {
        label: props.logic.values && props.logic.values.length > 2 ? '循环切换' : '开关切换',
        icon: 'refresh',
        tone: 'toggle',
      }
    case 'incrementvar':
      return {
        label: '逐档增减',
        icon: 'sliders',
        tone: 'incrementvar',
      }
    case 'multvar':
      return {
        label: '按倍率缩放',
        icon: 'sliders',
        tone: 'incrementvar',
      }
    case 'hold_release':
      return {
        label: '按住 / 松开',
        icon: 'zap',
        tone: 'hold',
      }
    case 'state_machine':
      return {
        label: props.logic.is_cyclic ? '多模式循环' : '多模式切换',
        icon: 'git-commit',
        tone: 'state',
      }
    default:
      return {
        label: '脚本',
        icon: 'terminal',
        tone: 'toggle',
      }
  }
})

const convarDesc = computed(() => {
  if (!props.logic.convar) return ''
  return findCommand(props.logic.convar)?.desc ?? ''
})

const hasRawBodies = computed(() =>
  (props.logic.steps ?? []).some((s) => Boolean(s.raw_body && s.raw_body.trim())),
)

function commandHint(cmd: string): string {
  const res = translateBindAction(cmd)
  if (res.tier === 'raw' || res.label.toLowerCase() === cmd.trim().toLowerCase()) {
    return ''
  }
  return res.label
}
</script>

<template>
  <div
    class="logic-card"
    :class="[`tone-${kindMeta.tone}`, { compact }]"
    :data-testid="`binding-logic-card-${logic.kind}`"
  >
    <div class="logic-card-header">
      <span class="logic-kind-tag" :class="`tone-${kindMeta.tone}`">
        <SvgIcon :name="kindMeta.icon" :size="11" />
        <span>{{ kindMeta.label }}</span>
      </span>
      <span class="logic-summary">{{ logic.summary }}</span>
      <span v-if="logic.is_cyclic" class="logic-cycle-tag" title="循环执行">
        <SvgIcon name="refresh" :size="10" />
        <span>循环</span>
      </span>
      <button
        v-if="!compact && hasRawBodies"
        type="button"
        class="btn-logic-raw"
        data-testid="toggle-logic-raw"
        @click="showRawBodies = !showRawBodies"
      >
        {{ showRawBodies ? '收起原指令' : '看原指令' }}
      </button>
    </div>

    <!-- Toggle: convar + value cycle flow -->
    <div v-if="logic.kind === 'toggle'" class="logic-body">
      <div class="logic-target-line">
        <code class="logic-cvar mono-font">{{ logic.convar }}</code>
        <span v-if="convarDesc" class="logic-cvar-desc">{{ convarDesc }}</span>
      </div>
      <div v-if="logic.values && logic.values.length > 0" class="logic-value-flow">
        <template v-for="(val, idx) in logic.values" :key="`${val}-${idx}`">
          <span class="logic-val-chip mono-font">{{ val }}</span>
          <SvgIcon
            v-if="idx < logic.values.length - 1"
            name="chevron-right"
            :size="11"
            class="flow-arrow"
          />
        </template>
      </div>
    </div>

    <!-- IncrementVar / MultVar -->
    <div v-else-if="logic.kind === 'incrementvar' || logic.kind === 'multvar'" class="logic-body">
      <div class="logic-target-line">
        <code class="logic-cvar mono-font">{{ logic.convar }}</code>
        <span v-if="convarDesc" class="logic-cvar-desc">{{ convarDesc }}</span>
      </div>
      <div class="logic-meta-chips">
        <span class="logic-meta-chip mono-font">范围 {{ logic.min }} ~ {{ logic.max }}</span>
        <span v-if="logic.kind === 'multvar'" class="logic-meta-chip mono-font">每次 ×{{ logic.factor }}</span>
        <span v-else class="logic-meta-chip mono-font">每次 {{ logic.delta }}</span>
      </div>
      <div v-if="logic.values && logic.values.length > 0" class="logic-value-flow">
        <template v-for="(val, idx) in logic.values" :key="`${val}-${idx}`">
          <span class="logic-val-chip mono-font">{{ val }}</span>
          <SvgIcon
            v-if="idx < logic.values.length - 1"
            name="chevron-right"
            :size="11"
            class="flow-arrow"
          />
        </template>
      </div>
    </div>

    <!-- Hold / Release -->
    <div v-else-if="logic.kind === 'hold_release'" class="logic-steps-list">
      <div
        v-for="(step, idx) in logic.steps"
        :key="`${step.alias_name || step.label}-${idx}`"
        class="logic-phase-row"
      >
        <span class="phase-tag" :class="idx === 0 ? 'phase-hold' : 'phase-release'">
          {{ idx === 0 ? '按下' : '松开' }}
        </span>
        <code v-if="step.alias_name" class="phase-alias mono-font">{{ step.alias_name }}</code>
        <div class="step-commands">
          <span v-if="step.commands.length === 0" class="step-empty">无动作</span>
          <div
            v-for="(cmd, cIdx) in step.commands"
            :key="`${cmd}-${cIdx}`"
            class="step-cmd-item"
          >
            <code class="step-cmd-code mono-font">{{ cmd }}</code>
            <span v-if="!compact && commandHint(cmd)" class="step-cmd-hint">
              {{ commandHint(cmd) }}
            </span>
          </div>
        </div>
      </div>
    </div>

    <!-- Cyclic State Machine -->
    <div v-else-if="logic.kind === 'state_machine'" class="logic-steps-list">
      <div
        v-for="(step, idx) in logic.steps"
        :key="`${step.alias_name || step.label}-${idx}`"
        class="logic-state-row"
      >
        <div class="state-badge-col">
          <span class="state-index-pill">{{ step.label }}</span>
          <code v-if="step.alias_name" class="phase-alias mono-font">{{ step.alias_name }}</code>
        </div>
        <div class="step-commands">
          <span v-if="step.commands.length === 0" class="step-empty">仅切换状态</span>
          <div
            v-for="(cmd, cIdx) in step.commands"
            :key="`${cmd}-${cIdx}`"
            class="step-cmd-item"
          >
            <code class="step-cmd-code mono-font">{{ cmd }}</code>
            <span v-if="!compact && commandHint(cmd)" class="step-cmd-hint">
              {{ commandHint(cmd) }}
            </span>
          </div>
        </div>
        <div v-if="step.next_target" class="state-next-col mono-font">
          <SvgIcon name="chevron-right" :size="11" class="flow-arrow" />
          <span>{{ step.next_target }}</span>
        </div>
      </div>
    </div>

    <!-- Expandable raw alias bodies -->
    <div v-if="!compact && showRawBodies" class="logic-raw-box mono-font" data-testid="logic-raw-bodies">
      <div
        v-for="(step, idx) in logic.steps"
        :key="`raw-${step.alias_name || idx}`"
        class="logic-raw-line"
      >
        <template v-if="step.alias_name && step.raw_body !== undefined">
          alias {{ step.alias_name }} "{{ step.raw_body }}"
        </template>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Calm neutral WinUI 3 surface — zero full-card rainbow tinting */
.logic-card {
  padding: 9px 11px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-color);
  border-left: 2px solid var(--accent-light);
  background: var(--bg-app);
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.logic-card.compact {
  padding: 7px 9px;
  gap: 5px;
}

.logic-card.tone-hold {
  border-left-color: var(--level-success);
}

.logic-card-header {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.logic-kind-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 6px;
  border-radius: var(--radius-control);
  font-size: 11px;
  font-weight: 500;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--accent-light);
  flex-shrink: 0;
}

.logic-kind-tag.tone-hold {
  color: var(--level-success);
}

.logic-summary {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text);
  line-height: 1.4;
}

.logic-cycle-tag {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 10.5px;
  color: var(--color-text-muted);
}

.btn-logic-raw {
  margin-left: auto;
  padding: 2px 7px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.btn-logic-raw:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.logic-body {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.logic-target-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.logic-cvar {
  font-size: 11.5px;
  color: var(--accent-light);
  background: var(--surface-2);
  padding: 1px 6px;
  border-radius: var(--radius-xs);
}

.logic-cvar-desc {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.logic-meta-chips {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.logic-meta-chip {
  font-size: 11px;
  color: var(--color-text-secondary);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-control);
  padding: 1px 6px;
}

.logic-value-flow {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
}

.logic-val-chip {
  font-size: 11.5px;
  padding: 1px 7px;
  border-radius: var(--radius-control);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text);
}

.flow-arrow {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.logic-steps-list {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.logic-phase-row,
.logic-state-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 5px 8px;
  border-radius: var(--radius-control);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
}

.phase-tag {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--radius-control);
  flex-shrink: 0;
}

.phase-tag.phase-hold {
  color: var(--accent-light);
  background: var(--accent-subtle);
}

.phase-tag.phase-release {
  color: var(--color-text-secondary);
  background: var(--surface-3);
}

.state-badge-col {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
}

.state-index-pill {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--radius-control);
  background: var(--surface-3);
  color: var(--color-text);
}

.phase-alias {
  font-size: 11px;
  color: var(--color-text-muted);
}

.step-commands {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.step-empty {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.step-cmd-item {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.step-cmd-code {
  font-size: 11.5px;
  color: var(--color-text);
}

.step-cmd-hint {
  font-size: 11px;
  color: var(--color-text-muted);
}

.state-next-col {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11px;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.logic-raw-box {
  padding: 7px 9px;
  border-radius: var(--radius-control);
  background: var(--bg-app-alt);
  border: 1px solid var(--stroke-1);
  font-size: 11px;
  color: var(--color-text-secondary);
  display: flex;
  flex-direction: column;
  gap: 3px;
  overflow-x: auto;
}
</style>
