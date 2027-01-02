/**
 * WebDAV 云同步展示层辅助工具：将后端错误转换成直白的中文提示，并格式化同步时间。
 */

export function extractErrorMessage(err: unknown): string {
  if (!err) return ''
  if (typeof err === 'string') return err.trim()
  if (typeof err === 'object' && 'message' in err) {
    const msg = (err as { message?: unknown }).message
    if (typeof msg === 'string') return msg.trim()
  }
  return String(err).trim()
}

export function formatWebDAVError(err: unknown, fallback = '操作失败，请检查配置和网络连接'): string {
  const raw = extractErrorMessage(err)
  if (!raw) return fallback

  const lower = raw.toLowerCase()

  if (
    lower.includes('401') ||
    lower.includes('unauthorized') ||
    lower.includes('authentication failed') ||
    raw.includes('认证失败')
  ) {
    return '账号或密码验证失败（401），请检查用户名和 WebDAV 应用密码。'
  }

  if (
    lower.includes('403') ||
    lower.includes('forbidden') ||
    raw.includes('访问被拒绝')
  ) {
    return '服务器拒绝访问（403），请确认账号对该目录拥有读写权限。'
  }

  if (
    raw.includes('允许不安全 HTTP') ||
    raw.includes('仅允许 HTTPS') ||
    lower.includes('insecure http') ||
    lower.includes('https only')
  ) {
    return '默认仅允许 HTTPS 加密连接；若需连接局域网 NAS，请先开启「允许 HTTP（仅局域网 NAS）」。'
  }

  if (
    lower.includes('404') ||
    lower.includes('not found') ||
    raw.includes('服务路径不存在')
  ) {
    return '找不到服务器上的指定路径（404），请检查服务器地址或远程目录是否正确。'
  }

  if (lower.includes('429') || lower.includes('too many requests')) {
    return '请求过于频繁（429），请稍后再试（坚果云等网盘有接口频率限制）。'
  }

  if (lower.includes('dpapi') || raw.includes('当前系统不支持')) {
    return '当前系统不支持 Windows 账户加密（DPAPI），无法加解密密码。'
  }

  if (raw.includes('尚未启用')) {
    return '云同步尚未启用，请先打开左侧开关并保存配置。'
  }

  if (
    raw.includes('服务器地址不能为空') ||
    raw.includes('缺少主机名') ||
    raw.includes('地址格式无效') ||
    raw.includes('不支持的 WebDAV 协议') ||
    raw.includes('内嵌用户名') ||
    raw.includes('查询参数') ||
    raw.includes('路径穿越') ||
    raw.includes('非法空字符')
  ) {
    return raw
  }

  if (lower.includes('deadline exceeded') || lower.includes('timeout') || raw.includes('超时')) {
    return '连接服务器超时，请检查网络或服务器响应速度。'
  }

  if (lower.includes('no such host') || lower.includes('lookup ')) {
    return '无法解析服务器域名，请检查地址拼写和网络连接。'
  }

  if (lower.includes('connection refused')) {
    return '服务器拒绝连接，请检查地址、端口及 WebDAV 服务是否已启动。'
  }

  if (lower.includes('x509') || lower.includes('certificate') || lower.includes('tls')) {
    return 'HTTPS 证书校验失败，请检查服务器证书配置。'
  }

  if (
    lower.includes('dial tcp') ||
    lower.includes('network') ||
    lower.includes('eof') ||
    lower.includes('connection reset') ||
    raw.includes('无法连接') ||
    raw.includes('连接失败')
  ) {
    return '无法连接到 WebDAV 服务器，请检查网络或服务器地址。'
  }

  return raw
}

export function formatSyncTimestamp(iso?: string): string {
  if (!iso || !iso.trim()) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
