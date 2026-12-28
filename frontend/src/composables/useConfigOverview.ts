import { computed, ref } from 'vue'
import type { ConfigProfile, DoctorReport } from '../types'
import type { OverviewSummary } from '../utils/accountSummary'
import { summarizeConfigProfile } from '../utils/configOverview'
import { diagnoseAccountConfig, getAccountConfigProfile } from '../utils/wails'
import type { ConfigOverviewTab } from '../components/ConfigOverviewModal.vue'

/**
 * 账号只读配置总览（Config Profile）与只读配置体检（Config Doctor）摘要 composable。
 *
 * 与 useViewmodel / useVideoSummary 同构：负责拉取四层 ConfigProfile 与 DoctorReport，
 * 提炼账号卡上的紧凑摘要行与健康状态，并控制 ConfigOverviewModal 的开关与目标页签。
 */
export function useConfigOverview() {
  const modalVisible = ref(false)
  const initialTab = ref<ConfigOverviewTab>('overview')
  const loading = ref(false)
  const profile = ref<ConfigProfile | null>(null)
  const doctorReport = ref<DoctorReport | null>(null)
  let loadSeq = 0

  const summary = computed<OverviewSummary>(() => {
    const base = summarizeConfigProfile(profile.value)
    const report = doctorReport.value
    return {
      ...base,
      loading: loading.value,
      doctorLoaded: report !== null,
      doctorHealthy: report ? report.healthy : true,
      doctorWarningCount: report ? report.warning_count : 0,
      doctorSuggestionCount: report ? report.suggestion_count : 0,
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
      doctorReport.value = null
      loading.value = false
      return null
    }
    loading.value = true
    try {
      const [profileRes, doctorRes] = await Promise.allSettled([
        getAccountConfigProfile(accountID),
        diagnoseAccountConfig(accountID),
      ])
      if (reqId === loadSeq) {
        if (profileRes.status === 'fulfilled') {
          profile.value = profileRes.value
        } else {
          profile.value = null
          console.warn(`Failed to load config profile for ${accountID}:`, profileRes.reason)
        }
        if (doctorRes.status === 'fulfilled') {
          doctorReport.value = doctorRes.value
        } else {
          doctorReport.value = null
          console.warn(`Failed to diagnose config for ${accountID}:`, doctorRes.reason)
        }
      }
      return profileRes.status === 'fulfilled' ? profileRes.value : null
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
    doctorReport,
    summary,
    open,
    close,
    load,
  }
}
