<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'
import type { KeybindsSubView } from '../KeybindsAndScriptsTab.vue'
import type { DoctorReport } from '../../types'
import type { ConfigOverviewTab } from './types'

defineProps<{
  activeTab: ConfigOverviewTab
  keybindsSubView: KeybindsSubView
  activeBindingsCount: number
  managedKeybindsCount: number
  totalScriptsNavCount: number
  doctorReport: DoctorReport | null
  autoexecMissingLaunch: boolean
  autoexecExists: boolean
  hasMalformedAutoexecBlock: boolean
}>()

const emit = defineEmits<{
  (e: 'select-nav', tab: ConfigOverviewTab, subView?: KeybindsSubView): void
  (e: 'focus-launch-options'): void
  (e: 'open-cfg-file', filename: string): void
}>()
</script>

<template>
  <aside class="nav-rail" aria-label="配置总览导航">
    <nav class="nav-list" role="tablist" aria-orientation="vertical">
      <div class="nav-group-label">账号配置</div>

      <button
        type="button"
        role="tab"
        :aria-selected="activeTab === 'overview'"
        class="nav-item"
        :class="{ active: activeTab === 'overview' }"
        data-testid="tab-btn-overview"
        @click="emit('select-nav', 'overview')"
      >
        <SvgIcon name="list" :size="15" class="nav-icon" />
        <span class="nav-label">参数总览</span>
      </button>

      <button
        type="button"
        role="tab"
        :aria-selected="activeTab === 'keybinds' && keybindsSubView === 'binds'"
        class="nav-item"
        :class="{ active: activeTab === 'keybinds' && keybindsSubView === 'binds' }"
        data-testid="tab-btn-keybinds"
        @click="emit('select-nav', 'keybinds', 'binds')"
      >
        <SvgIcon name="key" :size="15" class="nav-icon" />
        <span class="nav-label">按键绑定</span>
        <span
          v-if="activeBindingsCount > 0"
          class="nav-count mono-font"
          :class="{ accent: managedKeybindsCount > 0 }"
          :title="managedKeybindsCount > 0 ? `含 ${managedKeybindsCount} 条工具改键` : undefined"
        >
          {{ activeBindingsCount }}
        </span>
      </button>

      <button
        type="button"
        role="tab"
        :aria-selected="activeTab === 'keybinds' && keybindsSubView === 'scripts'"
        class="nav-item"
        :class="{ active: activeTab === 'keybinds' && keybindsSubView === 'scripts' }"
        data-testid="subtab-scripts"
        @click="emit('select-nav', 'keybinds', 'scripts')"
      >
        <SvgIcon name="zap" :size="15" class="nav-icon" />
        <span class="nav-label">自定义脚本</span>
        <span v-if="totalScriptsNavCount > 0" class="nav-count mono-font">
          {{ totalScriptsNavCount }}
        </span>
      </button>

      <div class="nav-divider"></div>
      <div class="nav-group-label">检查与对比</div>

      <button
        type="button"
        role="tab"
        :aria-selected="activeTab === 'doctor'"
        class="nav-item"
        :class="{ active: activeTab === 'doctor' }"
        data-testid="tab-btn-doctor"
        @click="emit('select-nav', 'doctor')"
      >
        <SvgIcon name="shield" :size="15" class="nav-icon" />
        <span class="nav-label">配置检查</span>
        <span
          v-if="doctorReport && doctorReport.warning_count > 0"
          class="nav-badge warning"
        >
          {{ doctorReport.warning_count }}
        </span>
        <span
          v-else-if="doctorReport && doctorReport.suggestion_count > 0"
          class="nav-badge suggestion"
        >
          {{ doctorReport.suggestion_count }}
        </span>
        <span
          v-else-if="doctorReport && doctorReport.healthy"
          class="nav-status-dot healthy"
          title="配置健康"
        ></span>
      </button>

      <button
        type="button"
        role="tab"
        :aria-selected="activeTab === 'compare'"
        class="nav-item"
        :class="{ active: activeTab === 'compare' }"
        data-testid="tab-compare"
        @click="emit('select-nav', 'compare')"
      >
        <SvgIcon name="columns" :size="15" class="nav-icon" />
        <span class="nav-label">跨账号对比</span>
      </button>
    </nav>

    <!-- Pinned Quiet autoexec.cfg Status Card -->
    <div class="nav-footer" data-testid="managed-bind-bar">
      <div class="autoexec-foot-head">
        <span class="autoexec-foot-title mono-font">autoexec.cfg</span>
        <span
          v-if="!autoexecMissingLaunch"
          class="autoexec-foot-state ok"
          title="当前账号启动项已包含 +exec autoexec.cfg"
        >
          <span class="foot-dot ok"></span>
          <span>+exec 正常</span>
        </span>
        <button
          v-else
          type="button"
          class="autoexec-foot-state warn clickable"
          data-testid="managed-jump-launch"
          title="点击前往启动项设置添加 +exec autoexec.cfg"
          @click="emit('focus-launch-options')"
        >
          <span class="foot-dot warn"></span>
          <span>缺 +exec</span>
        </button>
      </div>

      <button
        v-if="hasMalformedAutoexecBlock"
        type="button"
        class="autoexec-foot-error"
        data-testid="managed-malformed-banner"
        @click="emit('open-cfg-file', 'autoexec.cfg')"
      >
        <SvgIcon name="alert-triangle" :size="12" />
        <span>格式异常 · 去检查</span>
      </button>

      <button
        v-if="autoexecExists"
        type="button"
        class="btn btn-secondary btn-sm nav-foot-btn"
        data-testid="btn-open-autoexec-cfg"
        @click="emit('open-cfg-file', 'autoexec.cfg')"
      >
        <SvgIcon name="file-text" :size="12" />
        <span>打开 autoexec.cfg</span>
      </button>
    </div>
  </aside>
</template>

<style scoped>
.nav-rail {
  width: 196px;
  flex-shrink: 0;
  background: var(--bg-app-alt);
  border-right: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  padding: 12px 8px;
  gap: 12px;
}

.nav-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.nav-group-label {
  padding: 6px 10px 4px;
  font-size: 11px;
  font-weight: 600;
  color: var(--color-text-muted);
  letter-spacing: 0.3px;
}

.nav-divider {
  height: 1px;
  background: var(--divider);
  margin: 8px 10px 4px;
}

.nav-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 10px 0 12px;
  border: none;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 13px;
  font-weight: 400;
  text-align: left;
  cursor: pointer;
  transition: var(--transition-fast);
}

.nav-item:hover {
  background: var(--bg-control);
  color: var(--color-text);
}

.nav-item.active {
  background: var(--bg-control-hover);
  color: var(--color-text);
  font-weight: 600;
}

/* Iconic Windows 11 3px Fluent vertical indicator pill */
.nav-item.active::before {
  content: '';
  position: absolute;
  left: 2px;
  top: 9px;
  bottom: 9px;
  width: 3px;
  border-radius: var(--radius-pill);
  background: var(--accent-light);
}

.nav-icon {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.nav-item.active .nav-icon {
  color: var(--accent-light);
}

.nav-label {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.nav-count {
  font-size: 11px;
  color: var(--color-text-muted);
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--surface-2);
}

.nav-count.accent {
  color: var(--accent-light);
  background: var(--accent-subtle);
}

.nav-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: var(--radius-pill);
  font-size: 10.5px;
  font-weight: 600;
}

.nav-badge.warning {
  color: var(--level-warning);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
}

.nav-badge.suggestion {
  color: var(--accent-light);
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
}

.nav-status-dot.healthy {
  width: 7px;
  height: 7px;
  border-radius: var(--radius-pill);
  background: var(--level-success);
  flex-shrink: 0;
}

/* Pinned quiet autoexec status footer in left rail */
.nav-footer {
  padding: 10px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.autoexec-foot-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.autoexec-foot-title {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.autoexec-foot-state {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  border: none;
  background: transparent;
  padding: 0;
}

.autoexec-foot-state.ok {
  color: var(--level-success);
}

.autoexec-foot-state.warn {
  color: var(--level-warning);
}

.autoexec-foot-state.clickable {
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.foot-dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-pill);
  flex-shrink: 0;
}

.foot-dot.ok {
  background: var(--level-success);
}

.foot-dot.warn {
  background: var(--level-warning);
}

.autoexec-foot-error {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 8px;
  border-radius: var(--radius-control);
  border: 1px solid var(--status-error-stroke);
  background: var(--status-error-fill);
  color: var(--level-error);
  font-size: 11px;
  cursor: pointer;
  text-align: left;
}

.nav-foot-btn {
  width: 100%;
  justify-content: center;
  font-size: 11.5px;
}

@media (max-width: 820px) {
  .nav-rail {
    width: 168px;
  }
}
</style>
