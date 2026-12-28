import { describe, it, expect, vi, beforeEach } from 'vitest'

const h = vi.hoisted(() => ({
  isCS2Running: vi.fn(),
}))

vi.mock('./wails', () => h)

import {
  CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG,
  CS2_RUNNING_WRITE_TITLE,
  ensureCS2NotRunningForSteamShutdown,
  confirmIfCS2Running,
  isCS2RunningError,
} from './cs2Guard'

describe('cs2Guard', () => {
  beforeEach(() => {
    h.isCS2Running.mockReset()
  })

  describe('isCS2RunningError', () => {
    it('识别英文与中文 CS2 运行中错误', () => {
      expect(isCS2RunningError(new Error('cs2 is currently running'))).toBe(true)
      expect(isCS2RunningError(new Error('CS2 is running'))).toBe(true)
      expect(isCS2RunningError('检测到 CS2 正在运行，请先退出')).toBe(true)
      expect(isCS2RunningError(new Error('permission denied'))).toBe(false)
      expect(isCS2RunningError(null)).toBe(false)
    })
  })

  describe('ensureCS2NotRunningForSteamShutdown (hard-block, fail-closed)', () => {
    it('CS2 未运行时放行且不弹提示', async () => {
      h.isCS2Running.mockResolvedValue(false)
      const showMessage = vi.fn()
      const logAction = vi.fn()

      const allowed = await ensureCS2NotRunningForSteamShutdown({ showMessage, logAction })

      expect(allowed).toBe(true)
      expect(showMessage).not.toHaveBeenCalled()
      expect(logAction).not.toHaveBeenCalled()
    })

    it('CS2 正在运行时阻断并提示中文错误', async () => {
      h.isCS2Running.mockResolvedValue(true)
      const showMessage = vi.fn()
      const logAction = vi.fn()

      const allowed = await ensureCS2NotRunningForSteamShutdown({ showMessage, logAction })

      expect(allowed).toBe(false)
      expect(showMessage).toHaveBeenCalledWith(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG, true)
      expect(logAction).toHaveBeenCalledWith(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG)
    })

    it('支持自定义阻断文案', async () => {
      h.isCS2Running.mockResolvedValue(true)
      const showMessage = vi.fn()

      const allowed = await ensureCS2NotRunningForSteamShutdown({
        showMessage,
        blockMessage: '自定义阻断消息',
      })

      expect(allowed).toBe(false)
      expect(showMessage).toHaveBeenCalledWith('自定义阻断消息', true)
    })

    it('检测接口抛错时按 fail-closed 阻断并提示原因', async () => {
      h.isCS2Running.mockRejectedValue(new Error('snapshot failed'))
      const showMessage = vi.fn()
      const logAction = vi.fn()

      const allowed = await ensureCS2NotRunningForSteamShutdown({ showMessage, logAction })

      expect(allowed).toBe(false)
      expect(showMessage).toHaveBeenCalledWith('检测 CS2 运行状态失败: snapshot failed', true)
      expect(logAction).toHaveBeenCalledWith('检测 CS2 运行状态失败: snapshot failed')
    })
  })

  describe('confirmIfCS2Running (non-blocking confirm, fail-open)', () => {
    it('CS2 未运行时直接放行且不弹确认框', async () => {
      h.isCS2Running.mockResolvedValue(false)
      const confirm = vi.fn()

      const ok = await confirmIfCS2Running({ confirm, actionLabel: '保存配置' })

      expect(ok).toBe(true)
      expect(confirm).not.toHaveBeenCalled()
    })

    it('检测接口抛错时 fail-open 放行且不弹确认框', async () => {
      h.isCS2Running.mockRejectedValue(new Error('probe error'))
      const confirm = vi.fn()

      const ok = await confirmIfCS2Running({ confirm, actionLabel: '保存配置' })

      expect(ok).toBe(true)
      expect(confirm).not.toHaveBeenCalled()
    })

    it('未提供 confirm 回调时 fail-open 放行', async () => {
      h.isCS2Running.mockResolvedValue(true)

      const ok = await confirmIfCS2Running({ actionLabel: '保存配置' })

      expect(ok).toBe(true)
    })

    it('CS2 正在运行时弹出警告确认框，用户确认后返回 true', async () => {
      h.isCS2Running.mockResolvedValue(true)
      const confirm = vi.fn((opts) => {
        opts.onConfirm?.()
      })

      const ok = await confirmIfCS2Running({ confirm, actionLabel: '还原账号配置' })

      expect(ok).toBe(true)
      expect(confirm).toHaveBeenCalledTimes(1)
      expect(confirm.mock.calls[0][0]).toMatchObject({
        title: CS2_RUNNING_WRITE_TITLE,
        icon: 'warning',
      })
      expect(confirm.mock.calls[0][0].message).toContain('还原账号配置')
      expect(confirm.mock.calls[0][0].detail).toContain('覆盖')
    })

    it('CS2 正在运行时用户取消则返回 false', async () => {
      h.isCS2Running.mockResolvedValue(true)
      const confirm = vi.fn((opts) => {
        opts.onCancel?.()
      })

      const ok = await confirmIfCS2Running({ confirm, actionLabel: '还原账号配置' })

      expect(ok).toBe(false)
      expect(confirm).toHaveBeenCalledTimes(1)
    })
  })
})
