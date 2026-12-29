import { watch, onBeforeUnmount, type Ref } from 'vue'

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'textarea:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

/**
 * 全局 LIFO 焦点陷阱栈：多个弹窗叠放（如 配置总览 -> 文本编辑器 -> 确认框）时，
 * 只有最顶层弹窗拦截 Tab，避免底层弹窗把焦点抢回背景。
 */
const activeTrapStack: symbol[] = []

function pushTrap(id: symbol) {
  removeTrap(id)
  activeTrapStack.push(id)
}

function removeTrap(id: symbol) {
  const idx = activeTrapStack.indexOf(id)
  if (idx !== -1) {
    activeTrapStack.splice(idx, 1)
  }
}

function isTopTrap(id: symbol): boolean {
  return activeTrapStack.length > 0 && activeTrapStack[activeTrapStack.length - 1] === id
}

export function resetFocusTrapStackForTesting() {
  activeTrapStack.length = 0
}

/**
 * 对话框焦点管理：
 * 1. 打开时把焦点移入对话框（优先 [data-autofocus]，其次首个可聚焦元素）
 * 2. Tab / Shift+Tab 仅在最顶层对话框内循环，不会跑到背景内容，也不会被底层弹窗抢焦点
 * 3. 关闭时把焦点归还给打开前的元素
 */
export function useFocusTrap(visible: Ref<boolean>, container: Ref<HTMLElement | null>) {
  const id = Symbol('focus-trap')
  let lastActive: HTMLElement | null = null

  const getFocusable = (): HTMLElement[] => {
    const root = container.value
    if (!root) return []
    return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
      (el) => el.offsetParent !== null || el === document.activeElement
    )
  }

  const onKeydown = (e: KeyboardEvent) => {
    if (e.key !== 'Tab' || !isTopTrap(id)) return
    const root = container.value
    if (!root) return
    const nodes = getFocusable()
    if (nodes.length === 0) {
      e.preventDefault()
      root.focus()
      return
    }
    const first = nodes[0]
    const last = nodes[nodes.length - 1]
    const active = document.activeElement as HTMLElement | null
    const inside = active ? root.contains(active) : false

    if (e.shiftKey) {
      if (!inside || active === first) {
        e.preventDefault()
        last.focus()
      }
    } else if (!inside || active === last) {
      e.preventDefault()
      first.focus()
    }
  }

  watch(
    visible,
    (isVisible) => {
      if (isVisible) {
        pushTrap(id)
        lastActive = (document.activeElement as HTMLElement) || null
        document.addEventListener('keydown', onKeydown, true)
        requestAnimationFrame(() => {
          if (!isTopTrap(id)) return
          const root = container.value
          if (!root) return
          const preferred = root.querySelector<HTMLElement>('[data-autofocus]')
          const nodes = getFocusable()
          ;(preferred || nodes[0] || root).focus?.()
        })
      } else {
        removeTrap(id)
        document.removeEventListener('keydown', onKeydown, true)
        if (lastActive && typeof lastActive.focus === 'function') {
          lastActive.focus()
        }
        lastActive = null
      }
    },
    { immediate: true }
  )

  onBeforeUnmount(() => {
    removeTrap(id)
    document.removeEventListener('keydown', onKeydown, true)
  })
}
