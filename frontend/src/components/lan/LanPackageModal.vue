<script setup lang="ts">
import { computed } from 'vue'
import type { UserCardInfo } from '../../types'
import { useEscapeHandler } from '../../utils/modalStack'
import SvgIcon from '../SvgIcon.vue'

interface Props {
  visible: boolean
  mode: 'lan' | 'portable'
  allUsers: UserCardInfo[]
  targetAccount: string
  pkgName: string
  includeUserdata: boolean
  includeCfg: boolean
  creatingPackage: boolean
  exportingPortable: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  (e: 'update:targetAccount', value: string): void
  (e: 'update:pkgName', value: string): void
  (e: 'update:includeUserdata', value: boolean): void
  (e: 'update:includeCfg', value: boolean): void
  (e: 'close'): void
  (e: 'submit'): void
}>()

const targetAccountModel = computed({
  get: () => props.targetAccount,
  set: (val: string) => emit('update:targetAccount', val),
})

const pkgNameModel = computed({
  get: () => props.pkgName,
  set: (val: string) => emit('update:pkgName', val),
})

const includeUserdataModel = computed({
  get: () => props.includeUserdata,
  set: (val: boolean) => emit('update:includeUserdata', val),
})

const includeCfgModel = computed({
  get: () => props.includeCfg,
  set: (val: boolean) => emit('update:includeCfg', val),
})

const isBusy = computed(() => props.creatingPackage || props.exportingPortable)

const isSubmitDisabled = computed(() => {
  if (isBusy.value) return true
  if (!props.includeUserdata && !props.includeCfg) return true
  if (props.includeUserdata && !props.targetAccount) return true
  return false
})

const handleClose = () => {
  if (isBusy.value) return
  emit('close')
}

useEscapeHandler(
  computed(() => props.visible),
  handleClose
)
</script>

<template>
  <!-- Create LAN Package / Export Portable Package Modal -->
  <div v-if="visible" class="modal-overlay" @click.self="handleClose">
    <div class="modal-content">
      <div class="modal-header">
        <h3>
          <SvgIcon :name="mode === 'portable' ? 'upload' : 'archive'" :size="18" />
          {{ mode === 'portable' ? '导出离线便携包 (.zip)' : '生成局域网备份包' }}
        </h3>
        <button
          class="modal-close"
          title="关闭"
          :aria-label="mode === 'portable' ? '关闭导出便携包' : '关闭创建备份包'"
          @click="handleClose"
        >
          <SvgIcon name="x" :size="16" />
        </button>
      </div>

      <div class="modal-body">
        <div class="form-group">
          <label class="form-label">选择目标 Steam 账号:</label>
          <select
            v-model="targetAccountModel"
            class="select-control"
            :disabled="allUsers.length === 0"
            title="选择要打包进 ZIP 的 Steam 账号"
          >
            <option v-if="allUsers.length === 0" value="">未检测到本地 Steam 账号（仅可导出全局 CFG）</option>
            <option v-for="u in allUsers" :key="u.account_id" :value="u.account_id">
              {{ u.username }} ({{ u.account_id }})
            </option>
          </select>
        </div>

        <div class="form-group">
          <label class="form-label">自定义包名称 (选填):</label>
          <input
            v-model="pkgNameModel"
            type="text"
            class="input-control"
            placeholder="例如: 大号的CS2设置"
            title="选填。留空则按账号名与生成时间自动命名"
          />
        </div>

        <div class="checkbox-group">
          <label class="check-item">
            <input
              v-model="includeUserdataModel"
              type="checkbox"
              :disabled="allUsers.length === 0"
              title="包含 userdata/730：准星、键位绑定、视频画质参数等个人设置"
            />
            <span>包含 Userdata (730) [准星、键位绑定、视频画质参数]</span>
          </label>
          <label class="check-item">
            <input
              v-model="includeCfgModel"
              type="checkbox"
              title="包含 game/csgo/cfg 下的全局脚本，例如 autoexec.cfg 与控制台脚本"
            />
            <span>包含全局游戏 CFG (game/csgo/cfg) [autoexec.cfg、控制台脚本]</span>
          </label>
        </div>

        <div class="tip-box">
          <SvgIcon name="info" :size="14" />
          <template v-if="mode === 'portable'">
            导出后将生成包含 <code>restore.bat</code>、<code>metadata.json</code> 与 SHA-256 校验信息的离线压缩包，适合通过 U 盘或聊天工具发送给队友直接导入或一键还原。
          </template>
          <template v-else>
            打包后将自动在压缩包内写入 <code>restore.bat</code> 与 <code>metadata.json</code>，接收方无需安装任何软件即可一键还原配置。
          </template>
        </div>
      </div>

      <div class="modal-footer">
        <button
          class="btn btn-secondary"
          :title="mode === 'portable' ? '取消导出' : '放弃本次打包，不会生成任何文件'"
          :disabled="isBusy"
          @click="handleClose"
        >
          取消
        </button>
        <button
          class="btn btn-primary"
          :title="mode === 'portable' ? '选择保存位置并导出离线便携包' : '生成 ZIP 压缩包并立即加入共享列表'"
          :disabled="isSubmitDisabled"
          @click="emit('submit')"
        >
          <template v-if="mode === 'portable'">
            <span v-if="exportingPortable">正在导出...</span>
            <span v-else>选择位置并导出</span>
          </template>
          <template v-else>
            <span v-if="creatingPackage">正在打包...</span>
            <span v-else>生成并共享</span>
          </template>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: var(--control-height);
  padding: 0 14px;
  border-radius: var(--radius-control);
  font-family: var(--font-sans);
  font-size: 13px;
  font-weight: 500;
  line-height: 1;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard);
  border: 1px solid transparent;
}

.btn-primary {
  background: var(--accent);
  color: #fff;
}

.btn-primary:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-secondary {
  background: var(--bg-surface);
  color: var(--color-text);
  border: 1px solid var(--border-color);
}

.btn-secondary:hover:not(:disabled) {
  background: var(--bg-surface-alt);
}

.modal-overlay {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(0, 0, 0, 0.7);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}

.modal-content {
  /* 不能用 --bg-card：它是 rgba(255,255,255,0.05)，铺在 70% 黑的遮罩上
     等于没有背景，弹窗看起来是透明的。对话框要用实色。 */
  background: var(--bg-card-solid);
  border: 1px solid var(--border-color);
  border-radius: 10px;
  width: 480px;
  max-width: 90vw;
  box-shadow: var(--shadow-dialog);
}

.modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-color);
}

.modal-header h3 {
  font-size: 15px;
  color: var(--color-text);
}

.modal-close {
  background: none;
  border: none;
  color: var(--color-text-muted);
  font-size: 20px;
  cursor: pointer;
}

.modal-body {
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.form-label {
  font-size: 12px;
  color: var(--color-text-muted);
}

.input-control,
.select-control {
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  padding: 8px 12px;
  color: var(--color-text);
  font-size: 13px;
  height: 36px;
  line-height: 20px;
}

select.select-control {
  padding: 0 10px;
  cursor: pointer;
}

.input-control:focus,
.select-control:focus {
  outline: none;
  border-color: var(--accent);
}

.checkbox-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
  background: var(--bg-surface);
  padding: 12px;
  border-radius: 6px;
}

.check-item {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--color-text);
  cursor: pointer;
}

.tip-box {
  font-size: 12px;
  color: var(--color-text-secondary);
  background: var(--accent-subtle);
  border: 1px solid var(--accent-subtle-hover);
  padding: 10px 12px;
  border-radius: 6px;
  line-height: 1.5;
}

.modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 20px;
  border-top: 1px solid var(--border-color);
}
</style>
