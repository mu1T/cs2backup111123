/**
 * 桌面端运行于 Wails 时，后端 AppService 已直接推送带详细指令/键值变更的
 * 结构化日志事件；前端仅在浏览器预览或单元测试（无 window.go.main.App）时
 * 补记镜像日志，避免同一操作在运行日志抽屉里重复出现两条。
 */
export function shouldMirrorBackendLog(): boolean {
  if (typeof window === 'undefined') return true
  const w = window as unknown as { go?: { main?: { App?: unknown } } }
  return !w.go?.main?.App
}
