import { describe, it, expect, vi, beforeEach } from 'vitest'
import { defineComponent, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { useEscapeHandler, resetEscapeStackForTesting } from './modalStack'

describe('modalStack LIFO Escape dispatch', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
  })

  it('closes stacked modals strictly one layer per Escape keypress (LIFO)', async () => {
    const snapshotsOpen = ref(true)
    const diffOpen = ref(false)
    const editorOpen = ref(false)
    const events: string[] = []

    const Harness = defineComponent({
      setup() {
        useEscapeHandler(snapshotsOpen, () => {
          events.push('snapshots')
          snapshotsOpen.value = false
        })
        useEscapeHandler(diffOpen, () => {
          events.push('diff')
          diffOpen.value = false
        })
        useEscapeHandler(editorOpen, () => {
          events.push('editor')
          editorOpen.value = false
        })
        return {}
      },
      template: '<div />',
    })

    const wrapper = mount(Harness)

    // Stack 3 layers: Snapshots -> Diff -> Editor
    diffOpen.value = true
    await wrapper.vm.$nextTick()
    editorOpen.value = true
    await wrapper.vm.$nextTick()

    // 1st Escape: only Editor closes
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await wrapper.vm.$nextTick()
    expect(events).toEqual(['editor'])
    expect(editorOpen.value).toBe(false)
    expect(diffOpen.value).toBe(true)
    expect(snapshotsOpen.value).toBe(true)

    // 2nd Escape: only Diff closes
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await wrapper.vm.$nextTick()
    expect(events).toEqual(['editor', 'diff'])
    expect(diffOpen.value).toBe(false)
    expect(snapshotsOpen.value).toBe(true)

    // 3rd Escape: Snapshots closes
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await wrapper.vm.$nextTick()
    expect(events).toEqual(['editor', 'diff', 'snapshots'])
    expect(snapshotsOpen.value).toBe(false)

    wrapper.unmount()
  })

  it('removes handler on unmount without affecting underlying layers', async () => {
    const baseOpen = ref(true)
    const topOpen = ref(true)
    const onBase = vi.fn(() => {
      baseOpen.value = false
    })
    const onTop = vi.fn(() => {
      topOpen.value = false
    })

    const Base = defineComponent({
      setup() {
        useEscapeHandler(baseOpen, onBase)
      },
      template: '<div />',
    })
    const Top = defineComponent({
      setup() {
        useEscapeHandler(topOpen, onTop)
      },
      template: '<div />',
    })

    const wBase = mount(Base)
    const wTop = mount(Top)

    wTop.unmount()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(onTop).not.toHaveBeenCalled()
    expect(onBase).toHaveBeenCalledTimes(1)

    wBase.unmount()
  })
})
