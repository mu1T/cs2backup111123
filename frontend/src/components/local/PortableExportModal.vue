<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { useEscapeHandler } from '../../utils/modalStack'
import { useFocusTrap } from '../../utils/a11y'

const props = defineProps<{
  visible: boolean
  selectedUser: UserCardInfo | null
  exporting: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (
    e: 'submit',
    payload: {
      accountId: string
      name: string
      includeUserdata: boolean
      includeCfg: boolean
    }
  ): void
}>()

const dialogRef = ref<HTMLElement | null>(null)
const isOpen = computed(() => props.visible)
useEscapeHandler(isOpen, () => {
  if (!props.exporting) emit('close')
})
useFocusTrap(isOpen, dialogRef)

const packageName = ref('')
const includeUserdata = ref(true)
const includeCfg = ref(true)

watch(
  () => props.visible,
  (vis) => {
    if (!vis) return
    const u = props.selectedUser
    packageName.value = u ? `${u.username || u.account_id}_Backup` : 'CS2_CFG_Backup'
    includeUserdata.value = Boolean(u)
    includeCfg.value = true
  },
  { immediate: true }
)

const canSubmit = computed(() => {
  if (props.exporting) return false
  if (!includeUserdata.value && !includeCfg.value) return false
  if (includeUserdata.value && !props.selectedUser) return false
  return true
})

const handleSubmit = () => {
  if (!canSubmit.value) return
  const u = props.selectedUser
  const defaultName = u ? `${u.username || u.account_id}_Backup` : 'CS2_CFG_Backup'
  emit('submit', {
    accountId: includeUserdata.value && u ? u.account_id : '',
    name: packageName.value.trim() || defaultName,
    includeUserdata: includeUserdata.value && Boolean(u),
    includeCfg: includeCfg.value,
  })
}
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="portable-overlay" @click.self="!exporting && emit('close')">
      <div
        ref="dialogRef"
        class="portable-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="portable-export-title"
        tabindex="-1"
        data-testid="portable-export-modal"
      >
        <header class="portable-header">
          <div class="header-title">
            <SvgIcon name="archive" :size="16" />
            <h3 id="portable-export-title">导出离线便携包 (ZIP)</h3>
          </div>
          <button
            type="button"
            class="btn-close"
            :disabled="exporting"
            title="关闭 (Esc)"
            @click="emit('close')"
          >
            <SvgIcon name="close" :size="14" />
          </button>
        </header>

        <div class="portable-body">
          <p class="portable-desc">
            打包成独立 ZIP（自带 <code>restore.bat</code> 还原脚本），适合发微信/QQ 或拷 U 盘带去网吧和另一台电脑。
          </p>

          <div class="field-group">
            <label for="portable-pkg-name" class="field-label">压缩包名称</label>
            <input
              id="portable-pkg-name"
              v-model="packageName"
              type="text"
              class="input-control"
              data-autofocus
              data-testid="portable-name-input"
              placeholder="例如：主力号配置"
            />
          </div>

          <div class="checkbox-stack">
            <label class="check-card" :class="{ disabled: !selectedUser }">
              <input
                v-model="includeUserdata"
                type="checkbox"
                :disabled="!selectedUser"
                data-testid="portable-include-userdata"
              />
              <div class="check-text">
                <span class="check-title">
                  当前账号配置
                  <span v-if="selectedUser" class="mono-font check-sub">
                    ({{ selectedUser.username || selectedUser.account_id }})
                  </span>
                </span>
                <span class="check-hint">包含键位、游戏参数、画质、机器参数与启动项（优先打包已备份版本）</span>
              </div>
            </label>

            <label class="check-card">
              <input
                v-model="includeCfg"
                type="checkbox"
                data-testid="portable-include-cfg"
              />
              <div class="check-text">
                <span class="check-title">游戏通用 CFG（game/csgo/cfg）</span>
                <span class="check-hint">包含 autoexec.cfg、自定义跑图/道具脚本与子目录配置</span>
              </div>
            </label>
          </div>
        </div>

        <footer class="portable-footer">
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="exporting"
            @click="emit('close')"
          >
            取消
          </button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="!canSubmit"
            data-testid="portable-submit-btn"
            @click="handleSubmit"
          >
            <SvgIcon name="download" :size="13" />
            <span>{{ exporting ? '正在打包导出...' : '选择位置并导出 ZIP' }}</span>
          </button>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.portable-overlay {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: rgba(0, 0, 0, 0.56);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.portable-dialog {
  width: min(460px, calc(100vw - 32px));
  background: var(--bg-surface);
  border: 1px solid var(--stroke-2);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.portable-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  border-bottom: 1px solid var(--divider);
}

.header-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--color-text);
}

.header-title h3 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.btn-close {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-control);
  border: none;
  background: transparent;
  color: var(--color-text-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.btn-close:hover:not(:disabled) {
  background: var(--surface-4);
  color: var(--color-text);
}

.portable-body {
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.portable-desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--color-text-secondary);
}

.portable-desc code {
  font-family: var(--font-mono);
  font-size: 11.5px;
  padding: 1px 4px;
  border-radius: var(--radius-xs);
  background: var(--surface-3);
  color: var(--color-text);
}

.field-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

.checkbox-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.check-card {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  cursor: pointer;
}

.check-card.disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.check-card input {
  margin-top: 2px;
  accent-color: var(--accent);
}

.check-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.check-title {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--color-text);
}

.check-sub {
  font-size: 11.5px;
  color: var(--accent-light);
}

.check-hint {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.portable-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 18px;
  border-top: 1px solid var(--divider);
  background: var(--bg-surface-alt);
}
</style>
