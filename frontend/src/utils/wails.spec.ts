import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import wailsSource from './wails.ts?raw'
import wailsMockSource from './wailsMock.ts?raw'

/**
 * 绑定层（`utils/wails.ts`）的唯一直接测试。
 *
 * 这个文件是所有前后端通信的入口，之前只被上层 composable 用 `vi.mock` 整个
 * 替换掉，从来没有真正跑过它自己的两条分支：
 * - 桌面端：走生成的绑定（`wailsjs/go/main/App`）
 * - 浏览器预览：走 mock 兜底
 *
 * 把调用从 `window.go.main.App.X` 换成生成函数之后，这两条分支都必须还活着。
 */

const h = vi.hoisted(() => ({
  GetAppInfo: vi.fn(),
  GetUsers: vi.fn(),
  GetLogs: vi.fn(),
  GetConfigFileReadOnly: vi.fn(),
  SaveConfigFileText: vi.fn(),
  ExportPortablePackage: vi.fn(),
  ImportPortablePackage: vi.fn(),
  DeleteRemoteBackup: vi.fn(),
  DeleteLANPackage: vi.fn(),
  RemoveManualDevice: vi.fn(),
}))

vi.mock('../../wailsjs/go/main/App', () => h)

import {
  isWailsAvailable,
  getAppInfo,
  getUsers,
  getLogs,
  getConfigFileReadOnly,
  saveConfigFileText,
  exportPortablePackage,
  importPortablePackage,
  deleteRemoteBackup,
  deleteLANPackage,
  removeManualDevice,
  addManualDevice,
  getDiscoveredDevices,
} from './wails'

/**
 * 装一个最小的 Wails 运行时桩。
 *
 * `isWailsAvailable` 要求 `window.runtime` 和 `window.go.main.App` **同时**存在
 * ——只装 go 会被判定成浏览器环境，这条一开始就踩了。
 */
function installWailsStub() {
  ;(window as unknown as { runtime?: unknown }).runtime = {
    EventsOn: () => () => undefined,
    EventsEmit: () => undefined,
  }
  ;(window as unknown as { go?: unknown }).go = {
    main: {
      App: {
        GetAppInfo: () => undefined,
        GetUsers: () => undefined,
        GetLogs: () => undefined,
        GetConfigFileReadOnly: () => undefined,
        SaveConfigFileText: () => undefined,
        ExportPortablePackage: () => undefined,
        ImportPortablePackage: () => undefined,
        DeleteRemoteBackup: () => undefined,
        DeleteLANPackage: () => undefined,
        RemoveManualDevice: () => undefined,
      },
    },
  }
}

function removeWailsStub() {
  delete (window as unknown as { go?: unknown }).go
  delete (window as unknown as { runtime?: unknown }).runtime
}

describe('绑定层', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockReset())
    removeWailsStub()
  })
  afterEach(() => {
    removeWailsStub()
  })

  describe('环境判定', () => {
    it('没有 window.go 时判定为浏览器环境', () => {
      expect(isWailsAvailable()).toBe(false)
    })

    it('注入了 window.go.main.App 之后判定为桌面环境', () => {
      installWailsStub()
      expect(isWailsAvailable()).toBe(true)
    })
  })

  describe('桌面端：走生成的绑定', () => {
    beforeEach(installWailsStub)

    it('getAppInfo 把结果原样透传', async () => {
      const info = { name: 'CS2', version: '9.9.9', description: '', os: 'windows', arch: 'amd64' }
      h.GetAppInfo.mockResolvedValue(info)

      await expect(getAppInfo()).resolves.toEqual(info)
      expect(h.GetAppInfo).toHaveBeenCalledTimes(1)
    })

    it('getUsers 走生成的 GetUsers', async () => {
      h.GetUsers.mockResolvedValue([{ account_id: '1' }])

      const users = await getUsers()
      expect(users).toHaveLength(1)
      expect(h.GetUsers).toHaveBeenCalledTimes(1)
    })

    it('getLogs 走生成的 GetLogs', async () => {
      h.GetLogs.mockResolvedValue([{ id: 1, timestamp: '', level: 'info', message: 'hi' }])

      const logs = await getLogs()
      expect(logs[0].message).toBe('hi')
      expect(h.GetLogs).toHaveBeenCalledTimes(1)
    })

    it('后端抛错时退回 mock，而不是把异常抛给调用方', async () => {
      h.GetAppInfo.mockRejectedValue(new Error('bridge down'))

      const info = await getAppInfo()
      // 兜底值来自 mock，不是后端
      expect(info.name).toBe('CS2 Config Backup & Sync')
      expect(info.os).toBe('browser')
    })

    it('后端抛错时 getUsers 退回 mock 账号列表', async () => {
      h.GetUsers.mockRejectedValue(new Error('bridge down'))

      const users = await getUsers()
      expect(Array.isArray(users)).toBe(true)
      expect(users.length).toBeGreaterThan(0)
    })
  })

  describe('浏览器预览：走 mock 兜底', () => {
    it('没有 window.go 时不调生成绑定，直接返回兜底值', async () => {
      const info = await getAppInfo()

      expect(h.GetAppInfo).not.toHaveBeenCalled()
      expect(info.name).toBe('CS2 Config Backup & Sync')
    })

    it('没有 window.go 时 getUsers 返回 mock 账号', async () => {
      const users = await getUsers()

      expect(h.GetUsers).not.toHaveBeenCalled()
      expect(users.length).toBeGreaterThan(0)
    })

    it('window.go 存在但缺某个方法时，该方法单独退回 mock', async () => {
      // 只装 GetAppInfo，不装 GetUsers —— 模拟「旧版后端没有新绑定」
      ;(window as unknown as { go?: unknown }).go = {
        main: { App: { GetAppInfo: () => undefined } },
      }
      h.GetAppInfo.mockResolvedValue({ name: 'from-backend', version: '', description: '', os: '', arch: '' })

      const info = await getAppInfo()
      expect(info.name).toBe('from-backend')

      const users = await getUsers()
      expect(h.GetUsers).not.toHaveBeenCalled()
      expect(users.length).toBeGreaterThan(0)
    })
  })

  describe('Wave 2 新增绑定封装', () => {
    it('桌面端：getConfigFileReadOnly 和 saveConfigFileText 透传 restoreReadOnly 默认 false 与显式 true', async () => {
      installWailsStub()
      h.GetConfigFileReadOnly.mockResolvedValue(true)
      h.SaveConfigFileText.mockResolvedValue(undefined)

      await expect(getConfigFileReadOnly('123456789', '730/local/cfg/cs2_video.txt')).resolves.toBe(true)
      expect(h.GetConfigFileReadOnly).toHaveBeenCalledWith('123456789', 'cs2_video.txt')

      // 3-arg backward compatible default restoreReadOnly = false
      await saveConfigFileText('123456789', 'local/cfg/cs2_video.txt', 'content-a')
      expect(h.SaveConfigFileText).toHaveBeenCalledWith('123456789', 'cs2_video.txt', 'content-a', false)

      // 4-arg explicit restoreReadOnly = true
      await saveConfigFileText('123456789', 'cs2_video.txt', 'content-b', true)
      expect(h.SaveConfigFileText).toHaveBeenCalledWith('123456789', 'cs2_video.txt', 'content-b', true)
    })

    it('桌面端：便携包导入/导出与清理绑定透传参数并处理取消返回 null', async () => {
      installWailsStub()
      h.ExportPortablePackage.mockResolvedValue('D:\\Exports\\pkg.zip')
      h.ImportPortablePackage.mockResolvedValueOnce(null).mockResolvedValueOnce({
        account_id: 'remote_20261226_120000',
        dest_dir: 'backup/userdata_backup/remote_20261226_120000',
        total_files: 3,
        total_bytes: 1024,
        source_name: '本地导入',
        download_time: '2026-12-26 12:00:00',
      })
      h.DeleteRemoteBackup.mockResolvedValue(undefined)
      h.DeleteLANPackage.mockResolvedValue(undefined)
      h.RemoveManualDevice.mockResolvedValue(undefined)

      await expect(exportPortablePackage('123', 'MyPkg', true, true)).resolves.toBe('D:\\Exports\\pkg.zip')
      expect(h.ExportPortablePackage).toHaveBeenCalledWith('123', 'MyPkg', true, true)

      await expect(importPortablePackage()).resolves.toBeNull()
      await expect(importPortablePackage()).resolves.toMatchObject({ account_id: 'remote_20261226_120000' })

      await deleteRemoteBackup('remote_20261226_120000')
      expect(h.DeleteRemoteBackup).toHaveBeenCalledWith('remote_20261226_120000')

      await deleteLANPackage('backup/lan_packages/test.zip')
      expect(h.DeleteLANPackage).toHaveBeenCalledWith('backup/lan_packages/test.zip')

      await removeManualDevice('192.168.1.50', 8765)
      expect(h.RemoveManualDevice).toHaveBeenCalledWith('192.168.1.50', 8765)
    })

    it('浏览器预览：只读状态、便携包与手动设备清理均走 mock 兜底', async () => {
      await saveConfigFileText('123456789', 'cs2_video.txt', 'v1', true)
      await expect(getConfigFileReadOnly('123456789', 'cs2_video.txt')).resolves.toBe(true)

      await saveConfigFileText('123456789', 'cs2_video.txt', 'v2')
      await expect(getConfigFileReadOnly('123456789', 'cs2_video.txt')).resolves.toBe(false)

      const exported = await exportPortablePackage('123456789', 'Demo', true, false)
      expect(exported).toMatch(/\.zip$/)

      const imported = await importPortablePackage()
      expect(imported?.account_id).toMatch(/^remote_/)
      if (imported) {
        await deleteRemoteBackup(imported.account_id)
      }

      await addManualDevice('10.0.0.88', 8765)
      await removeManualDevice('10.0.0.88', 8765)
      const devs = await getDiscoveredDevices()
      expect(devs.some((d) => d.ip === '10.0.0.88' && d.port === 8765)).toBe(false)
    })
  })

  describe('懒加载分块守卫', () => {
    it('wails.ts 不静态导入 mocks/data 或 wailsMock，仅按需动态加载 ./wailsMock', () => {
      expect(wailsSource).not.toMatch(/from\s+['"][^'"]*mocks\/data['"]/)
      expect(wailsSource).not.toMatch(/import\s+[\s\S]*?from\s+['"]\.\/wailsMock['"]/)
      expect(wailsSource).toMatch(/import\(['"]\.\/wailsMock['"]\)/)
    })

    it('wailsMock.ts 不反向导入 ./wails，避免循环依赖', () => {
      expect(wailsMockSource).not.toMatch(/from\s+['"]\.\/wails['"]/)
      expect(wailsMockSource).not.toMatch(/import\(['"]\.\/wails['"]\)/)
    })
  })
})
