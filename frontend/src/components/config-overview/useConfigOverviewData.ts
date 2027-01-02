import { computed, ref, type Ref } from 'vue'
import type {
  ConfigProfile,
  DoctorReport,
  ManagedConvarsState,
  ManagedKeybindsState,
  ManagedScriptsState,
} from '../../types'
import {
  diagnoseAccountConfig,
  getAccountConfigProfile,
  getManagedConvars,
  getManagedKeybinds,
  getManagedScripts,
} from '../../utils/wails'

export interface UseConfigOverviewDataOptions {
  accountId: Readonly<Ref<string>>
  initialProfile: Readonly<Ref<ConfigProfile | null>>
  initialDoctorReport: Readonly<Ref<DoctorReport | null>>
}

export function useConfigOverviewData(options: UseConfigOverviewDataOptions) {
  const { accountId, initialProfile, initialDoctorReport } = options

  const loading = ref(false)
  const loadError = ref('')
  const profile = ref<ConfigProfile | null>(initialProfile.value ?? null)

  const doctorLoading = ref(false)
  const doctorError = ref('')
  const doctorReport = ref<DoctorReport | null>(initialDoctorReport.value ?? null)

  const managedKeybindsState = ref<ManagedKeybindsState | null>(null)
  const managedScriptsState = ref<ManagedScriptsState | null>(null)
  const managedConvarsState = ref<ManagedConvarsState | null>(null)

  const activeBindingsCount = computed(
    () => Object.values(profile.value?.bindings ?? {}).filter((b) => !b.is_unbound).length,
  )

  const totalScriptsNavCount = computed(() => {
    const managed = managedScriptsState.value?.scripts ?? []
    const covered = new Set<string>()
    for (const s of managed) {
      covered.add(s.id.toLowerCase())
      covered.add(s.entry_action.toLowerCase())
      for (const a of s.generated_aliases ?? []) covered.add(a.toLowerCase())
    }
    const activeBindings = Object.values(profile.value?.bindings ?? {}).filter((b) => !b.is_unbound)
    let logicCount = 0
    for (const b of activeBindings) {
      if (!b.logic) continue
      logicCount++
      if (b.logic.hold_alias) covered.add(b.logic.hold_alias.toLowerCase())
      if (b.logic.release_alias) covered.add(b.logic.release_alias.toLowerCase())
      if (b.logic.dispatcher_name && !b.logic.dispatcher_name.startsWith('bind ')) {
        covered.add(b.logic.dispatcher_name.toLowerCase())
      }
      for (const inv of b.logic.involved_aliases ?? []) covered.add(inv.toLowerCase())
      for (const st of b.logic.steps ?? []) {
        if (st.alias_name) covered.add(st.alias_name.toLowerCase())
      }
    }
    const plainAliases = Object.values(profile.value?.aliases ?? {}).filter(
      (a) => !covered.has(a.name.toLowerCase()),
    )
    return managed.length + logicCount + plainAliases.length
  })

  const autoexecMissingLaunch = computed(() => {
    if (managedKeybindsState.value) return !managedKeybindsState.value.autoexec_in_launch_options
    if (profile.value) return !profile.value.autoexec_in_launch_options
    return false
  })

  const autoexecExists = computed(() =>
    Boolean(
      managedKeybindsState.value?.autoexec_exists ||
        managedScriptsState.value?.autoexec_exists ||
        managedConvarsState.value?.autoexec_exists ||
        profile.value?.autoexec_exists,
    ),
  )

  const hasMalformedAutoexecBlock = computed(() =>
    Boolean(
      managedKeybindsState.value?.malformed_block ||
        managedScriptsState.value?.malformed_block ||
        managedConvarsState.value?.malformed_block,
    ),
  )

  async function fetchProfile() {
    if (!accountId.value || accountId.value === 'game_cfg') {
      profile.value = null
      return
    }
    loading.value = true
    loadError.value = ''
    try {
      profile.value = await getAccountConfigProfile(accountId.value)
    } catch (err) {
      loadError.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  }

  async function fetchDoctorReport() {
    if (!accountId.value || accountId.value === 'game_cfg') {
      doctorReport.value = null
      return
    }
    doctorLoading.value = true
    doctorError.value = ''
    try {
      doctorReport.value = await diagnoseAccountConfig(accountId.value)
    } catch (err) {
      doctorError.value = err instanceof Error ? err.message : String(err)
    } finally {
      doctorLoading.value = false
    }
  }

  async function fetchManagedKeybinds() {
    if (!accountId.value || accountId.value === 'game_cfg') {
      managedKeybindsState.value = null
      return
    }
    try {
      managedKeybindsState.value = await getManagedKeybinds(accountId.value)
    } catch {
      managedKeybindsState.value = null
    }
  }

  async function fetchManagedScripts() {
    if (!accountId.value || accountId.value === 'game_cfg') {
      managedScriptsState.value = null
      return
    }
    try {
      managedScriptsState.value = await getManagedScripts(accountId.value)
    } catch {
      managedScriptsState.value = null
    }
  }

  async function fetchManagedConvars() {
    if (!accountId.value || accountId.value === 'game_cfg') {
      managedConvarsState.value = null
      return
    }
    try {
      managedConvarsState.value = await getManagedConvars(accountId.value)
    } catch {
      managedConvarsState.value = null
    }
  }

  async function refreshAll() {
    await Promise.all([
      fetchProfile(),
      fetchDoctorReport(),
      fetchManagedKeybinds(),
      fetchManagedScripts(),
      fetchManagedConvars(),
    ])
  }

  return {
    loading,
    loadError,
    profile,
    doctorLoading,
    doctorError,
    doctorReport,
    managedKeybindsState,
    managedScriptsState,
    managedConvarsState,
    activeBindingsCount,
    totalScriptsNavCount,
    autoexecMissingLaunch,
    autoexecExists,
    hasMalformedAutoexecBlock,
    fetchProfile,
    fetchDoctorReport,
    fetchManagedKeybinds,
    fetchManagedScripts,
    fetchManagedConvars,
    refreshAll,
  }
}
