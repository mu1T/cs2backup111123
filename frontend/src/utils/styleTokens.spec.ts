import { describe, expect, it } from 'vitest'

/**
 * Deterministic WinUI 3 Fluent token & pure-SVG (ADR-0009) guard.
 *
 * 1. Every CSS custom property referenced via `var(--foo)` in any Vue SFC must be
 *    defined in `frontend/src/style.css` (or declared locally inside that SFC).
 * 2. No raw UI emoji may appear in Vue `<template>` markup — use `<SvgIcon>`.
 */
const vueSources = import.meta.glob('../**/*.vue', {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>

const BANNED_UI_EMOJI_RE =
  /[\u{26A0}\u{1F4A1}\u{2705}\u{274C}\u{1F525}\u{1F4C1}\u{1F4C2}\u{1F50D}\u{1F680}\u{2699}\u{1F4CB}\u{1F4BE}\u{1F5D1}\u{1F512}\u{1F513}\u{2728}]/gu

async function readStyleCssRaw(): Promise<string> {
  // Dynamic import avoids Vitest's static `.css` stubbing without requiring `@types/node`.
  const fsModName = 'node:' + 'fs'
  const fs = (await import(/* @vite-ignore */ fsModName)) as {
    readFileSync: (file: string, encoding: 'utf8') => string
  }
  return fs.readFileSync('src/style.css', 'utf8')
}

describe('WinUI 3 CSS token & pure-SVG guard', () => {
  it('ensures every CSS var(--*) referenced in Vue SFCs is defined in style.css or locally', async () => {
    const styleCss = await readStyleCssRaw()
    const globalDefs = new Set(
      [...styleCss.matchAll(/(--[a-zA-Z0-9_-]+)\s*:/g)].map((m) => m[1])
    )
    expect(globalDefs.size).toBeGreaterThan(40)
    expect(Object.keys(vueSources).length).toBeGreaterThan(10)

    const undefinedRefs: string[] = []
    for (const [filePath, src] of Object.entries(vueSources)) {
      const localDefs = new Set(
        [...src.matchAll(/(--[a-zA-Z0-9_-]+)\s*:/g)].map((m) => m[1])
      )
      for (const match of src.matchAll(/var\(\s*(--[a-zA-Z0-9_-]+)/g)) {
        const token = match[1]
        if (!globalDefs.has(token) && !localDefs.has(token)) {
          undefinedRefs.push(`${filePath}: ${token}`)
        }
      }
    }

    expect(
      undefinedRefs,
      'Undefined CSS custom properties found — use canonical tokens from frontend/src/style.css'
    ).toEqual([])
  })

  it('forbids raw UI emojis inside Vue templates (ADR-0009 pure-SVG standard)', () => {
    expect(Object.keys(vueSources).length).toBeGreaterThan(10)
    const emojiHits: string[] = []
    for (const [filePath, src] of Object.entries(vueSources)) {
      const tplMatch = src.match(/<template[^>]*>([\s\S]*?)<\/template>/)
      if (!tplMatch) continue
      const hits = tplMatch[1].match(BANNED_UI_EMOJI_RE)
      if (hits && hits.length > 0) {
        emojiHits.push(`${filePath}: ${[...new Set(hits)].join(' ')}`)
      }
    }

    expect(
      emojiHits,
      'Raw UI emojis found in Vue templates — replace with <SvgIcon> per ADR-0009'
    ).toEqual([])
  })
})
