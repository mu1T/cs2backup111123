import { computed, ref, watch, type Ref } from 'vue'
import type { SemanticDiffReport, UserCardInfo } from '../../types'
import { compareAccountProfiles } from '../../utils/wails'
import type { ConfigOverviewTab } from './types'

export interface UseConfigOverviewCompareOptions {
  visible: Readonly<Ref<boolean>>
  activeTab: Readonly<Ref<ConfigOverviewTab>>
  accountId: Readonly<Ref<string>>
  username: Readonly<Ref<string>>
  accounts: Readonly<Ref<UserCardInfo[]>>
}

export function useConfigOverviewCompare(options: UseConfigOverviewCompareOptions) {
  const { visible, activeTab, accountId, username, accounts } = options

  // 跨账号对比状态（左侧固定为当前账号，右侧可选任意其他本地 Steam 账号）
  const compareTargetId = ref('')
  const compareLoading = ref(false)
  const compareError = ref('')
  const compareReport = ref<SemanticDiffReport | null>(null)
  let compareSeq = 0

  const otherAccounts = computed(() =>
    (accounts.value ?? []).filter(
      (u) => u.account_id && u.account_id !== accountId.value && u.account_id !== 'game_cfg',
    ),
  )

  const compareTargetAccount = computed(
    () => otherAccounts.value.find((u) => u.account_id === compareTargetId.value) ?? null,
  )

  const compareLeftTitle = computed(() =>
    username.value ? `${username.value} (${accountId.value})` : accountId.value,
  )

  const compareRightTitle = computed(() => {
    const target = compareTargetAccount.value
    if (!target) return compareTargetId.value
    return target.username ? `${target.username} (${target.account_id})` : target.account_id
  })

  async function fetchCrossAccountDiff() {
    if (!accountId.value || accountId.value === 'game_cfg' || !compareTargetId.value) {
      compareReport.value = null
      compareError.value = ''
      return
    }
    const reqId = ++compareSeq
    compareLoading.value = true
    compareError.value = ''
    try {
      const res = await compareAccountProfiles(accountId.value, compareTargetId.value)
      if (reqId !== compareSeq) return
      compareReport.value = res
    } catch (err) {
      if (reqId !== compareSeq) return
      compareReport.value = null
      compareError.value = err instanceof Error ? err.message : String(err)
    } finally {
      if (reqId === compareSeq) {
        compareLoading.value = false
      }
    }
  }

  watch(
    [otherAccounts, accountId],
    ([list]) => {
      if (list.length === 0) {
        compareTargetId.value = ''
        compareReport.value = null
        return
      }
      if (!list.some((u) => u.account_id === compareTargetId.value)) {
        compareTargetId.value = list[0].account_id
      }
    },
    { immediate: true },
  )

  watch([visible, activeTab, accountId, compareTargetId], ([vis, tab, leftId, rightId]) => {
    if (vis && tab === 'compare' && leftId && rightId) {
      void fetchCrossAccountDiff()
    }
  })

  return {
    compareTargetId,
    compareLoading,
    compareError,
    compareReport,
    otherAccounts,
    compareLeftTitle,
    compareRightTitle,
    fetchCrossAccountDiff,
  }
}
