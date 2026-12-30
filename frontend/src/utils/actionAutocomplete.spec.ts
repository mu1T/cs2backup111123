import { describe, it, expect } from 'vitest'
import type { AliasEntry } from '../types'
import {
  appendActionCommand,
  applyActionCompletion,
  getActionCompletions,
  searchActionCatalog,
} from './actionAutocomplete'

const ALIASES: Record<string, AliasEntry> = {
  '+big_radar': {
    name: '+big_radar',
    body: 'cl_radar_scale 0.35',
    source: 'autoexec',
    source_file: 'autoexec.cfg',
    line: 4,
  },
}

describe('actionAutocomplete', () => {
  it('completes custom aliases, competitive actions, and CS2 dictionary commands with space-as-underscore', () => {
    const aliasHits = getActionCompletions('+big', ALIASES)
    expect(aliasHits[0].label).toBe('+big_radar')
    expect(aliasHits[0].source).toBe('alias')

    const spaceHits = getActionCompletions('cl show', ALIASES)
    expect(spaceHits.some((h) => h.label === 'cl_showfps')).toBe(true)

    const zhHits = getActionCompletions('闪光', ALIASES)
    expect(zhHits.some((h) => h.label === 'slot7')).toBe(true)
  })

  it('completes ConVars after toggle/incrementvar and preserves earlier semicolon segments', () => {
    const toggleHits = getActionCompletions('toggle cl_radar_s')
    expect(toggleHits.some((h) => h.label === 'toggle cl_radar_scale')).toBe(true)

    const target = toggleHits.find((h) => h.label === 'toggle cl_radar_scale')!
    expect(applyActionCompletion('+lookatweapon; toggle cl_radar_s', target)).toBe(
      '+lookatweapon; toggle cl_radar_scale 0 1',
    )

    expect(appendActionCommand('+lookatweapon', 'r_cleardecals')).toBe(
      '+lookatweapon; r_cleardecals',
    )
  })

  it('suggests value hints after a known ConVar and buy items after buy', () => {
    const valHits = getActionCompletions('cl_crosshairstyle ')
    expect(valHits.some((h) => h.label === 'cl_crosshairstyle 4')).toBe(true)

    const buyHits = getActionCompletions('buy ak')
    expect(buyHits[0].label).toBe('buy ak47')

    // Exact standalone match suppresses redundant single-item dropdown
    expect(getActionCompletions('slot10')).toEqual([])
    expect(getActionCompletions('buy ak47')).toEqual([])
  })

  it('searches catalog across scopes with Chinese multi-term queries', () => {
    const results = searchActionCatalog('准星', ALIASES, 'command', 20)
    expect(results.length).toBeGreaterThan(0)
    expect(results.some((r) => r.label.includes('crosshair'))).toBe(true)

    const templates = searchActionCatalog('', ALIASES, 'template', 20)
    expect(templates.some((t) => t.label.startsWith('toggle'))).toBe(true)
  })

  it('supports Chinese slang, buy aliases, pinyin, subsequence, and typo tolerance', () => {
    expect(getActionCompletions('前进', ALIASES)[0].label).toBe('+forward')
    expect(getActionCompletions('切刀', ALIASES)[0].label).toBe('slot3')
    expect(getActionCompletions('左右手', ALIASES).some((h) => h.label === 'switchhands')).toBe(true)
    expect(getActionCompletions('闭麦', ALIASES).some((h) => h.label === 'clutch_mode_toggle')).toBe(true)
    expect(getActionCompletions('qianjin', ALIASES)[0].label).toBe('+forward')
    expect(getActionCompletions('clrdsc', ALIASES).some((h) => h.label.includes('cl_radar_scale'))).toBe(true)
    expect(getActionCompletions('senstivity', ALIASES).some((h) => h.label === 'sensitivity')).toBe(true)
    expect(getActionCompletions('buy 全甲', ALIASES)[0].label).toBe('buy vesthelm')
    expect(getActionCompletions('buy 沙鹰', ALIASES)[0].label).toBe('buy deagle')
    expect(getActionCompletions('toggle 雷达缩放', ALIASES).some((h) => h.label === 'toggle cl_radar_scale')).toBe(true)
  })
})
