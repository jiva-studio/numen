import { describe, expect, it } from 'vitest'
import { CALIBRATION_OUTCOME, FLOOR_SOURCE } from './codes'
import { createFakeClient, createState } from './fixtures'
import { useFloor } from './useFloor'

const reported = (text: string): Error => Object.assign(new Error(text), { name: 'ReportedError' })
const unavailable = (): Error =>
  Object.assign(new Error('unavailable'), {
    name: 'ConnectError',
    code: 14,
    rawMessage: 'no embedder',
  })

function createGate() {
  const pendingResolvers: Array<() => void> = []
  return {
    wait: () => new Promise<void>((resolve) => pendingResolvers.push(resolve)),
    release: () => pendingResolvers.splice(0).forEach((resolve) => resolve()),
    count: () => pendingResolvers.length,
  }
}

const flush = () => new Promise((resolve) => setTimeout(resolve, 0))

describe('useFloor', () => {
  it('loads the state', async () => {
    const client = createFakeClient()
    const floor = useFloor({ client })
    expect(floor.progress.status.value).toBe('loading')
    expect(floor.progress.loadError.value).toBe('')
    expect(floor.progress.actionError.value).toBe('')
    expect(floor.probing.probeError.value).toBe('')
    expect(floor.threshold.isManual.value).toBe(false)
    expect(floor.progress.isBusy.value).toBe(false)
    await floor.actions.load()
    expect(floor.progress.status.value).toBe('ready')
    expect(floor.threshold.state.value?.floor).toBe(0.41)
    expect(floor.threshold.state.value?.model).toBe('bge-m3')
    expect(floor.threshold.state.value?.automaticFloor).toBe(0.41)
    expect(client.getFloor).toHaveBeenCalledTimes(1)
  })

  it('keeps an unavailable embedder as an error state with its message', async () => {
    const client = createFakeClient()
    client.getFloor.mockRejectedValueOnce(unavailable())
    const floor = useFloor({ client })
    await floor.actions.load()
    expect(floor.progress.status.value).toBe('error')
    expect(floor.progress.loadError.value).toBe('no embedder')
    await floor.actions.load()
    expect(floor.progress.status.value).toBe('ready')
    expect(floor.progress.loadError.value).toBe('')
  })

  it('keeps the shown state when a later load fails', async () => {
    const client = createFakeClient()
    const floor = useFloor({ client })
    await floor.actions.load()
    client.getFloor.mockRejectedValueOnce(reported('boom'))
    await floor.actions.load()
    expect(floor.progress.status.value).toBe('error')
    expect(floor.threshold.state.value).not.toBeNull()
  })

  it('calibrates, shows the busy state, and takes the state of the answer', async () => {
    const client = createFakeClient()
    const floor = useFloor({ client })
    await floor.actions.load()
    client.calibrateFloor.mockImplementationOnce(async () => {
      expect(floor.progress.isCalibrating.value).toBe(true)
      expect(floor.progress.isBusy.value).toBe(true)
      return {
        outcome: CALIBRATION_OUTCOME.DONE,
        state: createState({ floor: 0.5, automaticFloor: 0.5 }),
      }
    })
    await floor.actions.calibrate()
    expect(floor.progress.isCalibrating.value).toBe(false)
    expect(floor.progress.isBusy.value).toBe(false)
    expect(floor.threshold.state.value?.floor).toBe(0.5)
    expect(floor.threshold.isTooFew.value).toBe(false)
  })

  it('reads the state again when the calibration answer carries none', async () => {
    const client = createFakeClient()
    client.calibrateFloor.mockResolvedValueOnce({ outcome: CALIBRATION_OUTCOME.DONE })
    const floor = useFloor({ client })
    await floor.actions.load()
    await floor.actions.calibrate()
    expect(client.getFloor).toHaveBeenCalledTimes(2)
  })

  it('maps the TOO_FEW outcome to the not-enough state', async () => {
    const client = createFakeClient(
      createState({ calibration: undefined, source: FLOOR_SOURCE.MODEL }),
    )
    client.calibrateFloor.mockResolvedValueOnce({ outcome: CALIBRATION_OUTCOME.TOO_FEW })
    const floor = useFloor({ client })
    await floor.actions.load()
    await floor.actions.calibrate()
    expect(floor.threshold.isTooFew.value).toBe(true)
    expect(floor.progress.actionError.value).toBe('')
  })

  it('shows a calibration error inline and leaves the busy state', async () => {
    const client = createFakeClient()
    client.calibrateFloor.mockRejectedValueOnce(unavailable())
    const floor = useFloor({ client })
    await floor.actions.load()
    await floor.actions.calibrate()
    expect(floor.progress.actionError.value).toContain('no embedder')
    expect(floor.progress.isCalibrating.value).toBe(false)
  })

  it('ignores a second calibration while one runs', async () => {
    const client = createFakeClient()
    const gate = createGate()
    client.calibrateFloor.mockImplementationOnce(async () => {
      await gate.wait()
      return { outcome: CALIBRATION_OUTCOME.DONE }
    })
    const floor = useFloor({ client })
    await floor.actions.load()
    const first = floor.actions.calibrate()
    await floor.actions.calibrate()
    gate.release()
    await first
    expect(client.calibrateFloor).toHaveBeenCalledTimes(1)
  })

  it('switches to the manual mode with the automatic value as the start', async () => {
    const client = createFakeClient()
    const floor = useFloor({ client })
    await floor.actions.load()
    await floor.actions.setMode(true)
    expect(client.setFloor).toHaveBeenCalledWith({ isManual: true, floor: 0.41 })
    expect(floor.threshold.isManual.value).toBe(true)
  })

  it('switches back to the automatic mode', async () => {
    const client = createFakeClient(createState({ isManual: true, manualFloor: 0.5, floor: 0.5 }))
    const floor = useFloor({ client })
    await floor.actions.load()
    await floor.actions.setMode(false)
    expect(client.setFloor).toHaveBeenCalledWith({ isManual: false, floor: 0.5 })
    expect(floor.threshold.isManual.value).toBe(false)
  })

  it('writes only the last slider value after the pause', async () => {
    const client = createFakeClient(createState({ isManual: true, manualFloor: 0.4, floor: 0.4 }))
    const gate = createGate()
    const floor = useFloor({ client, wait: gate.wait })
    await floor.actions.load()
    const first = floor.actions.setManualFloor(0.5)
    const second = floor.actions.setManualFloor(0.6)
    expect(floor.threshold.manualValue.value).toBe(0.6)
    expect(client.setFloor).not.toHaveBeenCalled()
    gate.release()
    await Promise.all([first, second])
    expect(client.setFloor).toHaveBeenCalledTimes(1)
    expect(client.setFloor).toHaveBeenCalledWith({ isManual: true, floor: 0.6 })
  })

  it('waits the configured pause', async () => {
    const client = createFakeClient(createState({ isManual: true, manualFloor: 0.4, floor: 0.4 }))
    const waits: number[] = []
    const floor = useFloor({
      client,
      wait: async (ms) => {
        waits.push(ms)
      },
    })
    await floor.actions.load()
    await floor.actions.setManualFloor(0.5)
    expect(waits).toEqual([300])
  })

  it('drops a pending slider write when the mode changes', async () => {
    const client = createFakeClient(createState({ isManual: true, manualFloor: 0.4, floor: 0.4 }))
    const gate = createGate()
    const floor = useFloor({ client, wait: gate.wait })
    await floor.actions.load()
    const pending = floor.actions.setManualFloor(0.7)
    await floor.actions.setMode(false)
    gate.release()
    await pending
    expect(client.setFloor).toHaveBeenCalledTimes(1)
    expect(client.setFloor).toHaveBeenCalledWith({ isManual: false, floor: 0.7 })
  })

  it('shows a write error inline', async () => {
    const client = createFakeClient()
    client.setFloor.mockRejectedValueOnce(reported('invalid floor'))
    const floor = useFloor({ client })
    await floor.actions.load()
    await floor.actions.setMode(true)
    expect(floor.progress.actionError.value).toBe('invalid floor')
  })

  it('checks a query', async () => {
    const client = createFakeClient()
    const floor = useFloor({ client })
    await floor.actions.load()
    await floor.actions.probe('  love  ')
    expect(client.probeFloor).toHaveBeenCalledWith({ query: 'love' })
    expect(floor.probing.probeResult.value?.doesPass).toBe(true)
    expect(floor.probing.isProbing.value).toBe(false)
  })

  it('skips an empty query', async () => {
    const client = createFakeClient()
    const floor = useFloor({ client })
    await floor.actions.probe('   ')
    expect(client.probeFloor).not.toHaveBeenCalled()
  })

  it('shows a probe error and clears the earlier result', async () => {
    const client = createFakeClient()
    const floor = useFloor({ client })
    await floor.actions.probe('love')
    client.probeFloor.mockRejectedValueOnce(unavailable())
    await floor.actions.probe('peace')
    expect(floor.probing.probeResult.value).toBeNull()
    expect(floor.probing.probeError.value).toBe('no embedder')
  })

  it('ignores answers that arrive after the scope ended', async () => {
    const { effectScope } = await import('vue')
    const client = createFakeClient()
    const gate = createGate()
    client.getFloor.mockImplementationOnce(async () => {
      await gate.wait()
      return createState()
    })
    const scope = effectScope()
    const floor = scope.run(() => useFloor({ client }))!
    const loading = floor.actions.load()
    scope.stop()
    gate.release()
    await loading
    await flush()
    expect(floor.threshold.state.value).toBeNull()
  })

  it('sets loading while state is absent and keeps ready when reloading after a prior load', async () => {
    const client = createFakeClient()
    const gate = createGate()
    client.getFloor.mockRejectedValueOnce(unavailable())
    const floor = useFloor({ client })
    await floor.actions.load()
    expect(floor.progress.status.value).toBe('error')

    client.getFloor.mockImplementationOnce(async () => {
      await gate.wait()
      return createState()
    })
    const firstRetry = floor.actions.load()
    expect(floor.progress.status.value).toBe('loading')
    gate.release()
    await firstRetry
    expect(floor.progress.status.value).toBe('ready')

    client.getFloor.mockRejectedValueOnce(reported('boom'))
    await floor.actions.load()
    expect(floor.progress.status.value).toBe('error')

    client.getFloor.mockImplementationOnce(async () => {
      await gate.wait()
      return createState()
    })
    const secondRetry = floor.actions.load()
    expect(floor.progress.status.value).toBe('ready')
    gate.release()
    await secondRetry
    expect(floor.progress.status.value).toBe('ready')
  })

  it('resets isTooFew when calibration succeeds without calibration stats or when calibrated state loads', async () => {
    const uncalibrated = createState({ calibration: undefined, source: FLOOR_SOURCE.MODEL })
    const client = createFakeClient(uncalibrated)
    const floor = useFloor({ client })
    await floor.actions.load()

    client.calibrateFloor.mockResolvedValueOnce({ outcome: CALIBRATION_OUTCOME.TOO_FEW })
    await floor.actions.calibrate()
    expect(floor.threshold.isTooFew.value).toBe(true)

    await floor.actions.calibrate()
    expect(floor.threshold.isTooFew.value).toBe(false)

    client.calibrateFloor.mockResolvedValueOnce({ outcome: CALIBRATION_OUTCOME.TOO_FEW })
    await floor.actions.calibrate()
    expect(floor.threshold.isTooFew.value).toBe(true)

    client.getFloor.mockResolvedValueOnce(createState())
    await floor.actions.load()
    expect(floor.threshold.isTooFew.value).toBe(false)
  })

  it('keeps manualValue while a slider write is pending and updates it once settled or mode switches', async () => {
    const client = createFakeClient(createState({ isManual: true, manualFloor: 0.4, floor: 0.4 }))
    const gate = createGate()
    const floor = useFloor({ client, wait: gate.wait })
    await floor.actions.load()

    const pending = floor.actions.setManualFloor(0.75)
    client.getFloor.mockResolvedValueOnce(
      createState({ isManual: true, manualFloor: 0.3, floor: 0.3 }),
    )
    await floor.actions.load()
    expect(floor.threshold.manualValue.value).toBe(0.75)

    gate.release()
    await pending
    client.getFloor.mockResolvedValueOnce(
      createState({ isManual: true, manualFloor: 0.3, floor: 0.3 }),
    )
    await floor.actions.load()
    expect(floor.threshold.manualValue.value).toBe(0.3)

    const dropped = floor.actions.setManualFloor(0.8)
    client.setFloor.mockResolvedValueOnce({
      state: createState({ isManual: false, manualFloor: 0.33, floor: 0.33 }),
    })
    await floor.actions.setMode(false)
    expect(floor.threshold.manualValue.value).toBe(0.33)
    gate.release()
    await dropped
  })

  it('ignores setMode and setManualFloor before state is loaded', async () => {
    const client = createFakeClient()
    const floor = useFloor({ client })

    await floor.actions.setMode(true)
    await floor.actions.setManualFloor(0.5)

    expect(client.setFloor).not.toHaveBeenCalled()
    expect(floor.threshold.manualValue.value).toBe(0)
  })

  it('advances generation monotonically across interleaved slider and mode changes', async () => {
    const client = createFakeClient(createState({ isManual: true, manualFloor: 0.4, floor: 0.4 }))
    const gate = createGate()
    const floor = useFloor({ client, wait: gate.wait })
    await floor.actions.load()

    const first = floor.actions.setManualFloor(0.5)
    const second = floor.actions.setManualFloor(0.6)
    await floor.actions.setMode(false)
    gate.release()
    await Promise.all([first, second])
    expect(client.setFloor).toHaveBeenCalledTimes(1)
    expect(client.setFloor).toHaveBeenLastCalledWith({ isManual: false, floor: 0.6 })

    client.setFloor.mockClear()
    const third = floor.actions.setManualFloor(0.55)
    await floor.actions.setMode(true)
    const fourth = floor.actions.setManualFloor(0.65)
    gate.release()
    await Promise.all([third, fourth])
    expect(client.setFloor).toHaveBeenCalledTimes(2)
    expect(client.setFloor).toHaveBeenLastCalledWith({ isManual: true, floor: 0.65 })
  })

  it('clears actionError and probeError on the next successful call and skips concurrent probes', async () => {
    const client = createFakeClient()
    const gate = createGate()
    const floor = useFloor({ client })
    await floor.actions.load()

    client.setFloor.mockRejectedValueOnce(reported('invalid floor'))
    await floor.actions.setMode(true)
    expect(floor.progress.actionError.value).toBe('invalid floor')
    await floor.actions.setMode(true)
    expect(floor.progress.actionError.value).toBe('')

    client.probeFloor.mockRejectedValueOnce(unavailable())
    await floor.actions.probe('first')
    expect(floor.probing.probeError.value).toBe('no embedder')

    client.probeFloor.mockImplementationOnce(async () => {
      expect(floor.probing.isProbing.value).toBe(true)
      await gate.wait()
      return { bestSimilarity: 0.5, floor: 0.41, doesPass: true }
    })
    const activeProbe = floor.actions.probe('second')
    await floor.actions.probe('ignored')
    gate.release()
    await activeProbe
    expect(client.probeFloor).toHaveBeenCalledTimes(2)
    expect(floor.probing.probeError.value).toBe('')
  })

  it('ignores rejected load, calibrate, write, and probe calls after the scope ends', async () => {
    const { effectScope } = await import('vue')
    const client = createFakeClient()
    const gate = createGate()
    const scope = effectScope()
    const floor = scope.run(() => useFloor({ client }))!
    await floor.actions.load()

    client.getFloor.mockImplementationOnce(async () => {
      await gate.wait()
      throw unavailable()
    })
    client.calibrateFloor.mockImplementationOnce(async () => {
      await gate.wait()
      throw unavailable()
    })
    client.setFloor.mockImplementationOnce(async () => {
      await gate.wait()
      throw unavailable()
    })
    client.probeFloor.mockImplementationOnce(async () => {
      await gate.wait()
      throw unavailable()
    })

    const loading = floor.actions.load()
    const calibrating = floor.actions.calibrate()
    const writing = floor.actions.setMode(true)
    const probing = floor.actions.probe('peace')
    scope.stop()
    gate.release()
    await Promise.all([loading, calibrating, writing, probing])

    expect(floor.progress.loadError.value).toBe('')
    expect(floor.progress.actionError.value).toBe('')
    expect(floor.probing.probeError.value).toBe('')
    expect(floor.progress.status.value).toBe('ready')
  })
})
