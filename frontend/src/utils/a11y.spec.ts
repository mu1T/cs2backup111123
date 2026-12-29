import { defineComponent, ref, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { resetFocusTrapStackForTesting, useFocusTrap } from './a11y'

describe('useFocusTrap LIFO stack', () => {
  afterEach(() => {
    resetFocusTrapStackForTesting()
    document.body.innerHTML = ''
  })

  it('keeps Tab cycling inside topmost nested modal and resumes parent trap after child closes', async () => {
    const Harness = defineComponent({
      setup() {
        const parentOpen = ref(true)
        const childOpen = ref(false)
        const parentRef = ref<HTMLElement | null>(null)
        const childRef = ref<HTMLElement | null>(null)
        useFocusTrap(parentOpen, parentRef)
        useFocusTrap(childOpen, childRef)
        return { parentOpen, childOpen, parentRef, childRef }
      },
      template: `
        <div>
          <div v-if="parentOpen" ref="parentRef" tabindex="-1">
            <button data-testid="p1">P1</button>
            <button data-testid="p2">P2</button>
          </div>
          <div v-if="childOpen" ref="childRef" tabindex="-1">
            <button data-testid="c1">C1</button>
            <button data-testid="c2">C2</button>
          </div>
        </div>
      `,
    })

    const wrapper = mount(Harness, { attachTo: document.body })
    // jsdom sets offsetParent=null; focus explicitly to simulate active element inside child
    wrapper.vm.childOpen = true
    await nextTick()

    const c2 = wrapper.get('[data-testid="c2"]').element as HTMLElement
    Object.defineProperty(c2, 'offsetParent', { value: document.body, configurable: true })
    const c1 = wrapper.get('[data-testid="c1"]').element as HTMLElement
    Object.defineProperty(c1, 'offsetParent', { value: document.body, configurable: true })
    const p1 = wrapper.get('[data-testid="p1"]').element as HTMLElement
    Object.defineProperty(p1, 'offsetParent', { value: document.body, configurable: true })
    const p2 = wrapper.get('[data-testid="p2"]').element as HTMLElement
    Object.defineProperty(p2, 'offsetParent', { value: document.body, configurable: true })

    c2.focus()
    expect(document.activeElement).toBe(c2)

    // Pressing Tab at last element of child wraps to c1 — parent trap must NOT steal focus to p1
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    expect(document.activeElement).toBe(c1)

    // Close child modal -> parent trap resumes ownership
    wrapper.vm.childOpen = false
    await nextTick()

    p2.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    expect(document.activeElement).toBe(p1)

    wrapper.unmount()
  })
})
