import { describe, it, expect } from 'vitest'
import {
  areBindKeysEquivalent,
  canonicalBindKey,
  describeHandwrittenConflictPosition,
  mapKeyboardEventToCS2Key,
  mapMouseButtonToCS2Key,
  mapWheelDeltaToCS2Key,
  previewManagedBindLines,
  validateKeybindDraft,
} from './keyCapture'

describe('keyCapture utilities', () => {
  it('maps keyboard, mouse button, and wheel events to canonical CS2 keys', () => {
    expect(mapKeyboardEventToCS2Key({ code: 'KeyF', key: 'f' })).toBe('f')
    expect(mapKeyboardEventToCS2Key({ code: 'Digit4', key: '4' })).toBe('4')
    expect(mapKeyboardEventToCS2Key({ code: 'ShiftLeft', key: 'Shift' })).toBe('shift')
    expect(mapKeyboardEventToCS2Key({ code: 'Numpad1', key: '1' })).toBe('kp_1')
    expect(mapKeyboardEventToCS2Key({ code: 'Escape', key: 'Escape' })).toBeNull()
    expect(mapMouseButtonToCS2Key(3)).toBe('mouse4')
    expect(mapMouseButtonToCS2Key(4)).toBe('mouse5')
    expect(mapWheelDeltaToCS2Key(-120)).toBe('mwheelup')
    expect(mapWheelDeltaToCS2Key(120)).toBe('mwheeldown')
  })

  it('recognizes scancode and legacy keypad equivalence without losing canonical names', () => {
    expect(canonicalBindKey('scancode26')).toBe('w')
    expect(canonicalBindKey('scancode225')).toBe('shift')
    expect(canonicalBindKey('kp_end')).toBe('kp_1')
    expect(areBindKeysEquivalent('scancode26', 'W')).toBe(true)
    expect(areBindKeysEquivalent('scancode225', 'shift')).toBe(true)
    expect(areBindKeysEquivalent('scancode25', 'v')).toBe(true)
    expect(areBindKeysEquivalent('scancode25', 'c')).toBe(false)
  })

  it('validates keys/actions and previews bind, unbind, and managed-key removal accurately', () => {
    expect(validateKeybindDraft('mouse4', 'slot7', 'upsert')).toBe('')
    expect(validateKeybindDraft('bad key', 'slot7', 'upsert')).not.toBe('')
    expect(validateKeybindDraft('v', 'say "hi"', 'upsert')).not.toBe('')
    expect(validateKeybindDraft('v', '<unbound>', 'upsert')).not.toBe('')
    expect(validateKeybindDraft('v', '', 'unbind')).toBe('')

    expect(
      previewManagedBindLines({
        mode: 'upsert',
        key: 'mouse5',
        action: '+voicerecord',
        previousKey: 'v',
        unbindPreviousKey: true,
      }),
    ).toEqual(['unbind "v"', 'bind "mouse5" "+voicerecord"'])

    // Moving an already-managed key without unbinding explicitly previews removal from managed block
    expect(
      previewManagedBindLines({
        mode: 'upsert',
        key: 'mouse5',
        action: '+voicerecord',
        previousKey: 'v',
        unbindPreviousKey: false,
        previousKeyIsManaged: true,
      }),
    ).toEqual(['// 同时移出原按键 "v"', 'bind "mouse5" "+voicerecord"'])

    // Same physical key (scancode225 -> shift) does NOT emit unbind or removal notice
    expect(
      previewManagedBindLines({
        mode: 'upsert',
        key: 'shift',
        action: '+sprint',
        previousKey: 'scancode225',
        unbindPreviousKey: true,
        previousKeyIsManaged: true,
      }),
    ).toEqual(['bind "shift" "+sprint"'])
  })

  it('describes handwritten conflict positions including launch_exec', () => {
    expect(describeHandwrittenConflictPosition('launch_exec', true)).toContain('+exec')
    expect(describeHandwrittenConflictPosition('after_block', true)).toContain('后面')
    expect(describeHandwrittenConflictPosition('before_block', false)).toContain('前面')
  })
})
