<script setup lang="ts">
import { computed } from 'vue'
import type { ExitNetcafeResult, NetcafeSessionStatus, UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { formatDate } from '../../utils/format'

const props = withDefaults(
  defineProps<{
    status: NetcafeSessionStatus | null
    exitResult?: ExitNetcafeResult | null
    users?: UserCardInfo[]
    busy?: boolean
    errorMsg?: string
  }>(),
  {
    exitResult: null,
    users: () => [],
    busy: false,
    errorMsg: '',
  }
)

const emit = defineEmits<{
  (e: 'exit'): void
  (e: 'exit-skip-launch-options'): void
  (e: 'open-detail'): void
  (e: 'dismiss-summary'): void
}>()

const isActive = computed(() => Boolean(props.status?.active))
const showSummary = computed(() => !isActive.value && Boolean(props.exitResult))

const targetLabel = computed(() => {
  const id = props.status?.target_account_id
  if (!id) return ''
  const u = props.users.find((x) => x.account_id === id)
  return u ? u.username || id : id
})

const showSkipLaunchOptionsHint = computed(
  () =>
    Boolean(props.status?.launch_options_modified) &&
    Boolean(props.errorMsg) &&
    props.errorMsg.includes('Steam')
)

const exitSummaryParts = computed(() => {
  const res = props.exitResult
  if (!res) return []
  const parts: string[] = []
  if (res.restored_userdata_730) parts.push('原机账号配置已还原')
  if (res.restored_cfg_files.length > 0) parts.push(`恢复 ${res.restored_cfg_files.length} 个原机 CFG`)
  if (res.deleted_cfg_files.length > 0) parts.push(`清理 ${res.deleted_cfg_files.length} 个新增临时文件`)
  if (res.restored_launch_options) parts.push('原机启动项已恢复')
  if (res.deleted_temp_import_id) parts.push('已删临时导入记录')
  return parts
})
</script>

<template>
  <!-- 活跃态：吸顶提示条 -->
  <div
    v-if="isActive && status"
    class="netcafe-banner active"
    role="status"
    data-testid="netcafe-session-banner"
  >
    <div class="banner-main">
      <div class="banner-left">
        <span class="banner-icon">
          <SvgIcon name="laptop" :size="15" />
        </span>
        <div class="banner-text">
          <div class="banner-title-row">
            <strong class="banner-title">网吧临时模式进行中</strong>
            <span class="baseline-pill">原机已留底</span>
          </div>
          <div class="banner-meta">
            <span v-if="targetLabel">账号：{{ targetLabel }}</span>
            <span v-if="status.source_label || status.source_id">
              来源：{{ status.source_label || status.source_id }}
            </span>
            <span v-if="status.started_at">{{ formatDate(status.started_at) || status.started_at }}</span>
            <span v-if="status.added_cfg_files.length > 0">
              新增 {{ status.added_cfg_files.length }} 个临时 CFG
            </span>
          </div>
        </div>
      </div>

      <div class="banner-actions">
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="busy"
          data-testid="netcafe-banner-detail-btn"
          @click="emit('open-detail')"
        >
          详情
        </button>
        <button
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="busy"
          data-testid="netcafe-banner-exit-btn"
          @click="emit('exit')"
        >
          <SvgIcon name="restore" :size="13" />
          <span>{{ busy ? '正在还原...' : '还原这台电脑并退出' }}</span>
        </button>
      </div>
    </div>

    <div v-if="errorMsg" class="banner-error" role="alert" data-testid="netcafe-banner-error">
      <div class="banner-error-text">
        <SvgIcon name="alert-triangle" :size="13" />
        <span>{{ errorMsg }}</span>
      </div>
      <button
        v-if="showSkipLaunchOptionsHint"
        type="button"
        class="btn btn-secondary btn-sm"
        :disabled="busy"
        data-testid="netcafe-banner-skip-lo-exit-btn"
        @click="emit('exit-skip-launch-options')"
      >
        跳过启动项并退出
      </button>
    </div>
  </div>

  <!-- 退出完成态：还原与清理结果摘要 -->
  <div
    v-else-if="showSummary && exitResult"
    class="netcafe-banner summary"
    role="status"
    data-testid="netcafe-exit-summary"
  >
    <div class="banner-main">
      <div class="banner-left">
        <span class="banner-icon ok">
          <SvgIcon name="shield-check" :size="15" />
        </span>
        <div class="banner-text">
          <strong class="banner-title">已还原这台电脑并退出网吧模式</strong>
          <div class="banner-meta">
            <span>{{ exitSummaryParts.join(' · ') || '已清理临时会话状态' }}</span>
          </div>
          <div v-if="exitResult.warnings.length > 0" class="banner-warnings">
            <span v-for="(w, idx) in exitResult.warnings" :key="idx">{{ w }}</span>
          </div>
        </div>
      </div>

      <button
        type="button"
        class="btn btn-secondary btn-sm"
        data-testid="netcafe-summary-dismiss-btn"
        @click="emit('dismiss-summary')"
      >
        知道了
      </button>
    </div>
  </div>
</template>

<style scoped>
.netcafe-banner {
  position: sticky;
  top: 0;
  z-index: 20;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-card);
  flex-shrink: 0;
  box-shadow: var(--shadow-card);
}

.netcafe-banner.active {
  background: linear-gradient(var(--status-warning-fill), var(--status-warning-fill)),
    var(--bg-surface-alt);
  border: 1px solid var(--status-warning-stroke);
}

.netcafe-banner.summary {
  background: linear-gradient(var(--status-success-fill), var(--status-success-fill)),
    var(--bg-surface-alt);
  border: 1px solid var(--status-success-stroke);
}

.banner-main {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.banner-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex: 1;
}

.banner-icon {
  width: 30px;
  height: 30px;
  border-radius: var(--radius-control);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.banner-icon.ok {
  background: var(--status-success-fill);
  border-color: var(--status-success-stroke);
  color: var(--level-success);
}

.banner-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.banner-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.banner-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.baseline-pill {
  font-size: 11px;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.banner-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 12px;
  color: var(--color-text-secondary);
}

.banner-warnings {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 11.5px;
  color: var(--level-warning);
}

.banner-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.banner-error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 8px;
  border-radius: var(--radius-control);
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  font-size: 12px;
}

.banner-error-text {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
