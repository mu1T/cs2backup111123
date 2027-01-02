import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ViewmodelCanvas from './ViewmodelCanvas.vue'
import type { ViewmodelParams } from '../utils/viewmodelProjection'
import type {
  ViewmodelSceneController,
  ViewmodelSceneFactory,
  ViewmodelSceneOptions,
  ViewmodelSceneStatus,
} from '../utils/viewmodelScene'
import type { Crosshair } from '../types'

function makeViewmodel(overrides: Partial<ViewmodelParams> = {}): ViewmodelParams {
  return {
    fov: 68,
    offset_x: 2.5,
    offset_y: 0,
    offset_z: -1.5,
    presetpos: 0,
    left_handed: false,
    ...overrides,
  }
}

function makeCrosshair(): Crosshair {
  return {
    format: 'cs2-v1',
    style: 4,
    follow_recoil: false,
    dot: false,
    t_style: false,
    outline_mode: 1,
    color: { r: 0, g: 255, b: 136, a: 255 },
    outline_color: { r: 0, g: 0, b: 0, a: 255 },
    gap: 2,
    length: 6,
    thickness: 2,
    spread_limit: 255,
    split_dist: 3,
    inner_alpha: 0,
    outer_alpha: 1,
    split_ratio: 1,
    screen_height: 1080,
    scope_dot_scale: 1,
    scope_dot_use_color: false,
  }
}

function createMockSceneFactory() {
  let capturedOptions: ViewmodelSceneOptions | null = null
  let currentStatus: ViewmodelSceneStatus = 'loading'
  const update = vi.fn()
  const resize = vi.fn()
  const dispose = vi.fn()

  const controller: ViewmodelSceneController = {
    update,
    resize,
    getStatus: () => currentStatus,
    dispose,
  }

  const factory: ViewmodelSceneFactory = vi.fn((opts: ViewmodelSceneOptions) => {
    capturedOptions = opts
    return controller
  })

  const emitStatus = (status: ViewmodelSceneStatus, detail?: string) => {
    currentStatus = status
    capturedOptions?.onStatusChange?.(status, detail)
  }

  return { factory, update, resize, dispose, emitStatus, getOptions: () => capturedOptions }
}

describe('ViewmodelCanvas', () => {
  beforeEach(() => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
      setTransform: vi.fn(),
      clearRect: vi.fn(),
      fillRect: vi.fn(),
      beginPath: vi.fn(),
      arc: vi.fn(),
      stroke: vi.fn(),
      fillStyle: '',
      strokeStyle: '',
      lineWidth: 1,
    } as unknown as CanvasRenderingContext2D)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('mounts scene controller with initial state and disposes on unmount', () => {
    const mock = createMockSceneFactory()
    const vm = makeViewmodel()

    const wrapper = mount(ViewmodelCanvas, {
      props: {
        viewmodel: vm,
        aspectMode: '16:9-native',
        backgroundId: 'mirage',
        sceneFactory: mock.factory,
      },
    })

    expect(mock.factory).toHaveBeenCalledTimes(1)
    expect(mock.getOptions()?.initialState.viewmodel).toEqual(vm)
    expect(mock.getOptions()?.initialState.aspectMode).toBe('16:9-native')
    expect(mock.resize).toHaveBeenCalled()

    wrapper.unmount()
    expect(mock.dispose).toHaveBeenCalledTimes(1)
  })

  it('forwards viewmodel, aspectMode, and ghost updates to scene controller', async () => {
    const mock = createMockSceneFactory()
    const initialVm = makeViewmodel({ fov: 60, offset_x: 1, offset_y: 1, offset_z: -1 })
    const ghostVm = makeViewmodel({ fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5 })

    const wrapper = mount(ViewmodelCanvas, {
      props: {
        viewmodel: initialVm,
        aspectMode: '16:9-native',
        ghostViewmodel: ghostVm,
        showGhost: false,
        sceneFactory: mock.factory,
      },
    })

    expect(wrapper.find('.vm-chip-ghost').exists()).toBe(false)

    await wrapper.setProps({
      viewmodel: makeViewmodel({ fov: 68, offset_x: -2, left_handed: true }),
      aspectMode: '4:3-stretched',
      showGhost: true,
    })
    await nextTick()

    expect(mock.update).toHaveBeenCalled()
    const lastCall = mock.update.mock.calls[mock.update.mock.calls.length - 1][0]
    expect(lastCall.viewmodel.offset_x).toBe(-2)
    expect(lastCall.viewmodel.left_handed).toBe(true)
    expect(lastCall.aspectMode).toBe('4:3-stretched')
    expect(lastCall.showGhost).toBe(true)
    expect(wrapper.find('.vm-chip-ghost').exists()).toBe(true)
  })

  it('applies exact game-ratio width and post-projection scaleX for blackbars and stretched modes', async () => {
    const mock = createMockSceneFactory()
    const wrapper = mount(ViewmodelCanvas, {
      props: {
        viewmodel: makeViewmodel(),
        aspectMode: '4:3-blackbars',
        sceneFactory: mock.factory,
      },
    })

    const stage = wrapper.find('.vm-stage')
    const stageEl = stage.element as HTMLElement
    expect(parseFloat(stageEl.style.width)).toBeCloseTo(75, 2)
    expect(stageEl.style.transform).toBe('none')
    expect(wrapper.text()).toContain('4:3 黑边')
    expect(wrapper.text()).toContain('Sx 1.00×')

    await wrapper.setProps({ aspectMode: '4:3-stretched' })
    expect(parseFloat(stageEl.style.width)).toBeCloseTo(75, 2)
    expect(stageEl.style.transform).toContain('scaleX(1.333333)')
    expect(wrapper.text()).toContain('4:3 拉伸')
    expect(wrapper.text()).toContain('Sx 1.33×')

    await wrapper.setProps({ aspectMode: '16:10-stretched' })
    expect(parseFloat(stageEl.style.width)).toBeCloseTo(90, 2)
    expect(stageEl.style.transform).toContain('scaleX(1.111111)')
    expect(wrapper.text()).toContain('16:10 拉伸')
    expect(wrapper.text()).toContain('Sx 1.11×')
  })

  it('switches between Mirage image background and solid background', async () => {
    const mock = createMockSceneFactory()
    const wrapper = mount(ViewmodelCanvas, {
      props: {
        viewmodel: makeViewmodel(),
        backgroundId: 'mirage',
        sceneFactory: mock.factory,
      },
    })

    expect(wrapper.find('img.vm-bg-image').exists()).toBe(true)
    expect(wrapper.find('.vm-bg-solid').exists()).toBe(false)

    await wrapper.setProps({ backgroundId: 'solid' })
    expect(wrapper.find('img.vm-bg-image').exists()).toBe(false)
    expect(wrapper.find('.vm-bg-solid').exists()).toBe(true)
  })

  it('reflects GLB loading, ready, and fallback status transitions', async () => {
    const mock = createMockSceneFactory()
    const wrapper = mount(ViewmodelCanvas, {
      props: {
        viewmodel: makeViewmodel(),
        sceneFactory: mock.factory,
      },
    })

    expect(wrapper.find('.vm-notice-loading').exists()).toBe(true)

    mock.emitStatus('fallback', '404 Not Found')
    await nextTick()
    expect(wrapper.find('.vm-notice-fallback').exists()).toBe(true)
    expect(wrapper.find('.vm-chip-status').text()).toBe('简化模型')
    expect(wrapper.emitted('status-change')?.[0]).toEqual(['fallback', '404 Not Found'])

    mock.emitStatus('glb')
    await nextTick()
    expect(wrapper.find('.vm-notice-loading').exists()).toBe(false)
    expect(wrapper.find('.vm-notice-fallback').exists()).toBe(false)
    expect(wrapper.find('.vm-chip-status').text()).toBe('3D 模型')
  })

  it('toggles crosshair overlay canvas visibility based on props', async () => {
    const mock = createMockSceneFactory()
    const wrapper = mount(ViewmodelCanvas, {
      props: {
        viewmodel: makeViewmodel(),
        crosshair: makeCrosshair(),
        showCrosshair: true,
        sceneFactory: mock.factory,
      },
    })

    const canvas = wrapper.find('canvas.vm-crosshair-layer')
    expect(canvas.exists()).toBe(true)
    expect((canvas.element as HTMLCanvasElement).style.display).not.toBe('none')

    await wrapper.setProps({ showCrosshair: false })
    expect((canvas.element as HTMLCanvasElement).style.display).toBe('none')
  })

  it('tracks left-hand calibration state across toggles and preserves stretched projection & FOV HUD', async () => {
    const mock = createMockSceneFactory()
    const wrapper = mount(ViewmodelCanvas, {
      props: {
        viewmodel: makeViewmodel({ fov: 68, offset_x: 2.5, left_handed: true }),
        aspectMode: '4:3-stretched',
        ghostViewmodel: makeViewmodel({ fov: 60, offset_x: 1.0, left_handed: false }),
        showGhost: true,
        sceneFactory: mock.factory,
      },
    })

    const viewport = wrapper.find('.vm-viewport')
    const stageEl = wrapper.find('.vm-stage').element as HTMLElement

    expect(viewport.attributes('data-left-handed')).toBe('true')
    expect(mock.getOptions()?.initialState.viewmodel.left_handed).toBe(true)
    expect(mock.getOptions()?.initialState.ghostViewmodel?.left_handed).toBe(false)
    expect(parseFloat(stageEl.style.width)).toBeCloseTo(75, 2)
    expect(stageEl.style.transform).toContain('scaleX(1.333333)')
    expect(wrapper.text()).toContain('VFOV 53.7°')
    expect(wrapper.text()).toContain('HFOV 68.0°')
    expect(wrapper.find('.vm-chip-ghost').exists()).toBe(true)

    // Switch back to right-handed: HUD FOV and stretched stage transform stay invariant
    await wrapper.setProps({
      viewmodel: makeViewmodel({ fov: 68, offset_x: 2.5, left_handed: false }),
    })
    await nextTick()

    expect(viewport.attributes('data-left-handed')).toBe('false')
    const lastCall = mock.update.mock.calls[mock.update.mock.calls.length - 1][0]
    expect(lastCall.viewmodel.left_handed).toBe(false)
    expect(stageEl.style.transform).toContain('scaleX(1.333333)')
    expect(wrapper.text()).toContain('VFOV 53.7°')
    expect(wrapper.text()).toContain('HFOV 68.0°')
  })
})
