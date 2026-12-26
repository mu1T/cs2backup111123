import { onUnmounted, watch, type Ref } from 'vue'

interface EscapeEntry {
  id: symbol
  handler: () => void
}

const escapeStack: EscapeEntry[] = []
let listenerAttached = false

const handleWindowKeydown = (e: KeyboardEvent) => {
  if (e.key !== 'Escape' || escapeStack.length === 0) return
  if (e.defaultPrevented) return
  const top = escapeStack[escapeStack.length - 1]
  if (!top) return
  e.preventDefault()
  top.handler()
}

function ensureListener() {
  if (!listenerAttached && typeof window !== 'undefined') {
    window.addEventListener('keydown', handleWindowKeydown)
    listenerAttached = true
  }
}

function removeEntry(id: symbol) {
  const idx = escapeStack.findIndex((entry) => entry.id === id)
  if (idx !== -1) {
    escapeStack.splice(idx, 1)
  }
}

/**
 * Registers an Escape handler on a global LIFO modal stack whenever `active` is true.
 * Pressing Escape invokes ONLY the topmost open modal's handler, preventing stacked
 * modals (e.g. Snapshots -> DiffModal -> TextEditorModal -> ConfirmModal) from
 * cascading closed on a single keypress.
 */
export function useEscapeHandler(active: Ref<boolean>, handler: () => void) {
  const id = Symbol('escape-modal')
  ensureListener()

  watch(
    active,
    (isOpen) => {
      removeEntry(id)
      if (isOpen) {
        escapeStack.push({ id, handler })
      }
    },
    { immediate: true }
  )

  onUnmounted(() => {
    removeEntry(id)
  })
}

export function resetEscapeStackForTesting() {
  escapeStack.length = 0
}
