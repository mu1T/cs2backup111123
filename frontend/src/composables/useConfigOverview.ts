import { computed, ref } from 'vue'
import type { ConfigProfile } from '../types'
import type { OverviewSummary } from '../utils/accountSummary'
import { summarizeConfigProfile } from '../utils/configOverview'
import { getAccountConfigProfile } from '../utils/wails'
import type { ConfigOverviewTab } from '../components/ConfigOverviewModal.vue'

/**
 * 账号只读配置总览（Config Profile）摘要与弹窗状态 composable。
 *
 * 与 useViewmodel / useVideoSummary 同构：负责拉取四层 ConfigProfile，
 * 提炼账号卡上的紧凑摘要行，并控制 ConfigOverviewModal 的开关与目标页签。
 */
export function useConfigOverview() {
  const modalVisible = ref(false)
  const initialTab = ref<ConfigOverviewTab>('overview')
  const loading = ref(false)
  const profile = ref<ConfigProfile | null>(null)
  let loadSeq = 0

  const summary = computed<OverviewSummary>(() => {
    const base = summarizeConfigProfile(profile.value)
    return {
      ...base,
      loading: loading.value,
    }
  })

  function open(tab: ConfigOverviewTab = 'overview') {
    initialTab.value = tab
    modalVisible.value = true
  }

  function close() {
    modalVisible.value = false
  }

  async function load(accountID: string): Promise<ConfigProfile | null> {
    const reqId = ++loadSeq
    if (!accountID || accountID === 'game_cfg') {
      profile.value = null
      loading.value = false
      return null
    }
    loading.value = true
    try {
      const res = await getAccountConfigProfile(accountID)
      if (reqId === loadSeq) {
        profile.value = res
      }
      return res
    } catch (err) {
      if (reqId === loadSeq) {
        profile.value = null
      }
      console.warn(`Failed to load config profile for ${accountID}:`, err)
      return null
    } finally {
      if (reqId === loadSeq) {
        loading.value = false
      }
    }
  }

  return {
    modalVisible,
    initialTab,
    loading,
    profile,
    summary,
    open,
    close,
    load,
  }
}
