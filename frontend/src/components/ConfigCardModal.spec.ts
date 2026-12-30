import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ConfigCardModal from './ConfigCardModal.vue'
import type { ConfigProfile } from '../types'
import { resetEscapeStackForTesting } from '../utils/modalStack'

const mockSaveConfigCardFile = vi.fn()
const mockGetCrosshairState = vi.fn()

vi.mock('../utils/wails', () => ({
  saveConfigCardFile: (...args: unknown[]) => mockSaveConfigCardFile(...args),
  getCrosshairState: (...args: unknown[]) => mockGetCrosshairState(...args),
}))

function createStubCanvasContext() {
  const grad = { addColorStop: vi.fn() }
  return {
    save: vi.fn(),
    restore: vi.fn(),
    scale: vi.fn(),
    createLinearGradient: vi.fn(() => grad),
    createRadialGradient: vi.fn(() => grad),
    fillRect: vi.fn(),
    beginPath: vi.fn(),
    moveTo: vi.fn(),
    lineTo: vi.fn(),
    arcTo: vi.fn(),
    closePath: vi.fn(),
    fill: vi.fn(),
    stroke: vi.fn(),
    fillText: vi.fn(),
    measureText: vi.fn((t: string) => ({ width: t.length * 8 })),
    fillStyle: '',
    strokeStyle: '',
    lineWidth: 1,
    font: '',
    textAlign: 'left',
  }
}

function makeProfile(): ConfigProfile {
  return {
    autoexec_exists: true,
    autoexec_in_launch_options: true,
    autoexec_missing_launch: false,
    autoexec_has_bom: false,
    files_loaded: ['autoexec.cfg'],
    scanned_cfg_files: [],
    extra_slot_files: [],
    ignored_files: [],
    unbind_all_seen: false,
    convars: {
      sensitivity: { name: 'sensitivity', value: '1.5', version: 1, source: 'autoexec', overridden_by_cfg: true },
      cl_hud_radar_scale: { name: 'cl_hud_radar_scale', value: '1.1', version: 1, source: 'autoexec', overridden_by_cfg: true },
      cl_radar_scale: { name: 'cl_radar_scale', value: '0.45', version: 1, source: 'autoexec', overridden_by_cfg: true },
      volume: { name: 'volume', value: '0.5', version: 1, source: 'user_convars', overridden_by_cfg: false },
      fps_max: { name: 'fps_max', value: '0', version: 1, source: 'autoexec', overridden_by_cfg: true },
    },
    bindings: {
      space: { key: 'space', raw_key: 'space', action: '+jump', is_unbound: false, source: 'user_keys', overridden_by_cfg: false },
    },
    analog_bindings: {},
    aliases: {},
    exec_issues: [],
    launch_options: { raw: '+exec autoexec', flags: [], execs: [], convars: [], has_autoexec: true },
  }
}

describe('ConfigCardModal', () => {
  const writeTextMock = vi.fn().mockResolvedValue(undefined)
  let origGetContext: typeof HTMLCanvasElement.prototype.getContext
  let origToDataURL: typeof HTMLCanvasElement.prototype.toDataURL

  beforeEach(() => {
    resetEscapeStackForTesting()
    mockSaveConfigCardFile.mockReset()
    mockSaveConfigCardFile.mockResolvedValue('C:\\Users\\test\\Desktop\\card.png')
    mockGetCrosshairState.mockReset()
    mockGetCrosshairState.mockResolvedValue({ share_code: 'CSGO-FETCHED-CODE' })
    writeTextMock.mockReset()
    writeTextMock.mockResolvedValue(undefined)

    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })

    origGetContext = HTMLCanvasElement.prototype.getContext
    origToDataURL = HTMLCanvasElement.prototype.toDataURL
    HTMLCanvasElement.prototype.getContext = vi.fn(() => createStubCanvasContext()) as unknown as typeof HTMLCanvasElement.prototype.getContext
    HTMLCanvasElement.prototype.toDataURL = vi.fn(() => 'data:image/png;base64,iVBORw0KGgo=')
  })

  afterEach(() => {
    HTMLCanvasElement.prototype.getContext = origGetContext
    HTMLCanvasElement.prototype.toDataURL = origToDataURL
  })

  it('auto-fetches crosshair share code, switches preview tabs, toggles SteamID privacy, and exports PNG & MD', async () => {
    const wrapper = mount(ConfigCardModal, {
      props: {
        visible: true,
        playerName: 'ZywOo',
        accountId: '416225219',
        dpi: 800,
        profile: makeProfile(),
        videoResolutionText: '1280 × 960 (4:3)',
        videoRefreshRateText: '240 Hz',
        crosshairSummaryText: '经典静态 · 绿色',
      },
    })
    await flushPromises()

    expect(mockGetCrosshairState).toHaveBeenCalledWith('416225219')
    expect(wrapper.find('[data-testid="config-card-canvas"]').exists()).toBe(true)

    // Switch to plain text — SteamID hidden by default
    await wrapper.get('[data-testid="card-tab-plain"]').trigger('click')
    const plainPreview = wrapper.get('[data-testid="config-card-text-preview"]').text()
    expect(plainPreview).toContain('ZywOo')
    expect(plainPreview).toContain('1200 eDPI')
    expect(plainPreview).toContain('CSGO-FETCHED-CODE')
    expect(plainPreview).not.toContain('416225219')

    // Uncheck hide SteamID -> reveals SteamID
    await wrapper.get('[data-testid="card-hide-id-checkbox"]').setValue(false)
    expect(wrapper.get('[data-testid="config-card-text-preview"]').text()).toContain('416225219')

    // Copy text
    await wrapper.get('[data-testid="btn-copy-card-text"]').trigger('click')
    await flushPromises()
    expect(writeTextMock).toHaveBeenCalledTimes(1)
    expect(writeTextMock.mock.calls[0][0]).toContain('CSGO-FETCHED-CODE')

    // Switch to Markdown & export .md
    await wrapper.get('[data-testid="card-tab-markdown"]').trigger('click')
    expect(wrapper.get('[data-testid="config-card-text-preview"]').text()).toContain('# ZywOo 的 CS2 配置名片')

    await wrapper.get('[data-testid="btn-save-card-md"]').trigger('click')
    await flushPromises()
    expect(mockSaveConfigCardFile).toHaveBeenCalledWith(
      expect.stringMatching(/\.md$/),
      'md',
      expect.stringContaining('# ZywOo 的 CS2 配置名片'),
    )

    // Save PNG (works even while currently on markdown tab via offscreen render)
    await wrapper.get('[data-testid="btn-save-card-png"]').trigger('click')
    await flushPromises()
    expect(mockSaveConfigCardFile).toHaveBeenCalledWith(
      expect.stringMatching(/\.png$/),
      'png',
      'data:image/png;base64,iVBORw0KGgo=',
    )

    // Escape closes modal
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })
})
