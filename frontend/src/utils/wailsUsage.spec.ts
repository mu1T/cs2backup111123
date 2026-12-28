import { describe, expect, it } from 'vitest'
import wailsSource from './wails.ts?raw'

/**
 * Deterministic dead-binding guard for `frontend/src/utils/wails.ts`.
 *
 * `bindings-contract.ts` checks Go <-> TS binding name parity, but cannot catch a
 * backend binding wrapped in `wails.ts` that was never wired into any UI component
 * or composable. Every exported binding in `wails.ts` must either:
 *   1. Have at least one non-test call site in `frontend/src/`, OR
 *   2. Be explicitly registered in `INTENTIONALLY_RESERVED_EXPORTS` below.
 *
 * The test also fails when a reserved symbol IS now used, keeping the allowlist fresh.
 */
const INTENTIONALLY_RESERVED_EXPORTS = new Set<string>([
  // Runtime/default helpers exported for specs or future consumers
  'isWailsRuntime',
  'defaultViewmodel',
  // Legacy/reserved log & utility bindings not yet surfaced in UI
  'fetchLogs',
  'clearSystemLogs',
  'emitSystemLog',
  'resolveUserName',
  'getTextDiff',
  'startCS2Game',
])

const nonTestSources = import.meta.glob(
  [
    '../**/*.ts',
    '../**/*.vue',
    '!../**/*.spec.ts',
    '!../**/*.test.ts',
    '!./wails.ts',
  ],
  { query: '?raw', import: 'default', eager: true }
) as Record<string, string>

describe('wails.ts export usage guard', () => {
  it('ensures every exported binding is wired in UI/composables or explicitly reserved', () => {
    const exportedNames = [
      ...wailsSource.matchAll(/^export\s+(?:const|async\s+function|function)\s+(\w+)/gm),
    ].map((match) => match[1])

    expect(exportedNames.length).toBeGreaterThan(50)

    const sourceCorpus = Object.values(nonTestSources).join('\n')
    const unwired: string[] = []
    const staleReserved: string[] = []

    for (const name of exportedNames) {
      const used = new RegExp(`\\b${name}\\b`).test(sourceCorpus)
      const reserved = INTENTIONALLY_RESERVED_EXPORTS.has(name)
      if (!used && !reserved) {
        unwired.push(name)
      }
      if (used && reserved) {
        staleReserved.push(name)
      }
    }

    const unknownReserved = [...INTENTIONALLY_RESERVED_EXPORTS].filter(
      (name) => !exportedNames.includes(name)
    )

    expect(
      unwired,
      'Unwired wails.ts exports found — wire into UI or document in INTENTIONALLY_RESERVED_EXPORTS'
    ).toEqual([])
    expect(
      staleReserved,
      'Remove newly-wired exports from INTENTIONALLY_RESERVED_EXPORTS'
    ).toEqual([])
    expect(
      unknownReserved,
      'Remove deleted exports from INTENTIONALLY_RESERVED_EXPORTS'
    ).toEqual([])
  })
})
