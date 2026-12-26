import { computed, onUnmounted, reactive, watch, type Ref } from 'vue'

const activeLocks = reactive(new Set<symbol>())

/**
 * True whenever any open editor, modal with drafts, or active LAN transfer
 * must not be forcibly unmounted by tray hibernation.
 */
export const isHibernationBlocked = computed(() => activeLocks.size > 0)

/**
 * Acquires a hibernation lock and returns an idempotent release function.
 */
export function acquireHibernationLock(): () => void {
  const token = Symbol('hibernation-lock')
  activeLocks.add(token)
  let released = false
  return () => {
    if (released) return
    released = true
    activeLocks.delete(token)
  }
}

/**
 * Declaratively holds a hibernation lock whenever `active` is truthy.
 * Always releases on unmount so stale locks can never leak.
 */
export function useHibernationGuard(active: Ref<boolean>) {
  let release: (() => void) | null = null

  watch(
    active,
    (isActive) => {
      if (isActive && !release) {
        release = acquireHibernationLock()
      } else if (!isActive && release) {
        release()
        release = null
      }
    },
    { immediate: true }
  )

  onUnmounted(() => {
    if (release) {
      release()
      release = null
    }
  })
}

export function resetHibernationLocks() {
  activeLocks.clear()
}
