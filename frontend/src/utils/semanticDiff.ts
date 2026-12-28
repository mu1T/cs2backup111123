import type {
  SemanticBindingDiff,
  SemanticConvarDiff,
  SemanticDiffReport,
  SemanticLaunchOptionDiff,
} from '../types'
import { findCommand } from './cfgCommands'
import {
  AUDIO_VISUAL_SECTION_FIELDS,
  MOUSE_SECTION_FIELDS,
  NETWORK_TELEMETRY_SECTION_FIELDS,
  RADAR_HUD_SECTION_FIELDS,
  formatBindingConsoleCommand,
  formatConvarConsoleCommand,
} from './configOverview'

const CURATED_CONVAR_LABELS: Record<string, string> = Object.fromEntries(
  [
    ...MOUSE_SECTION_FIELDS,
    ...RADAR_HUD_SECTION_FIELDS,
    ...NETWORK_TELEMETRY_SECTION_FIELDS,
    ...AUDIO_VISUAL_SECTION_FIELDS,
  ].map((field) => [field.key.toLowerCase(), field.label]),
)

export interface SemanticStatusMeta {
  label: string
  tone: 'added' | 'removed' | 'modified' | 'masked' | 'same'
}

export function formatSemanticStatusBadge(
  status: string,
  underlyingVcfgDiffers = false,
): SemanticStatusMeta {
  switch (status) {
    case 'added':
      return { label: '右侧新增', tone: 'added' }
    case 'removed':
      return { label: '右侧移除', tone: 'removed' }
    case 'modified':
      return { label: '已变更', tone: 'modified' }
    default:
      if (underlyingVcfgDiffers) {
        return { label: '底层 .vcfg 不同', tone: 'masked' }
      }
      return { label: '一致', tone: 'same' }
  }
}

export function describeConvarChinese(name: string): string {
  const lower = (name || '').trim().toLowerCase()
  if (!lower) return ''
  if (CURATED_CONVAR_LABELS[lower]) {
    return CURATED_CONVAR_LABELS[lower]
  }
  const dict = findCommand(lower)
  return dict?.desc || ''
}

export function shouldIncludeConvarRow(
  item: SemanticConvarDiff,
  onlyChanged: boolean,
): boolean {
  if (!onlyChanged) return true
  return item.status !== 'same' || item.underlying_vcfg_differs
}

export function shouldIncludeBindingRow(
  item: SemanticBindingDiff,
  onlyChanged: boolean,
): boolean {
  if (!onlyChanged) return true
  return item.status !== 'same' || item.underlying_vcfg_differs
}

export function shouldIncludeLaunchRow(
  item: SemanticLaunchOptionDiff,
  onlyChanged: boolean,
): boolean {
  if (!onlyChanged) return true
  return item.status !== 'same'
}

/**
 * 将右侧相对于左侧的新增/变更项格式化为只读 CS2 控制台指令，
 * 供玩家按需复制粘贴，绝不触碰任何 `.vcfg` 文件。
 */
export function buildRightDiffConsoleCommandList(report: SemanticDiffReport | null | undefined): string[] {
  if (!report) return []
  const lines: string[] = []

  for (const item of report.convars ?? []) {
    if (item.status === 'added' || item.status === 'modified') {
      lines.push(formatConvarConsoleCommand(item.name, item.right_value))
    }
  }

  for (const item of report.bindings ?? []) {
    if (item.status === 'added' || item.status === 'modified') {
      lines.push(
        formatBindingConsoleCommand(
          item.raw_key || item.key,
          item.right_action,
          item.right_is_unbound,
        ),
      )
    }
  }

  return lines
}

export function formatRightDiffConsoleCommands(report: SemanticDiffReport | null | undefined): string {
  return buildRightDiffConsoleCommandList(report).join('\n')
}
