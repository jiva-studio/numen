/**
 * The state of the search relevance panel and the calls that change it.
 */
import { computed, getCurrentScope, onScopeDispose, ref, shallowRef, type Ref } from 'vue'
import { CALIBRATION_OUTCOME } from './codes'
import { getErrorMessage, getInitialManual } from './present'
import type { FloorClient, FloorProbeResult, FloorState, Wait } from './types'
import { createFloorClient } from '../api/wire'
import { sleep } from './wait'
/** The pause after the last slider move before the value is written. */
const SLIDER_DEBOUNCE_MS = 300

export interface UseFloorOptions {
  client?: FloorClient
  wait?: Wait
  debounceMs?: number
}

export type FloorStatus = 'loading' | 'ready' | 'error'

/** The query the person tries against the floor, and what it found. */
function createFloorProbe(client: FloorClient, isDisposed: () => boolean) {
  const probeResult = shallowRef<FloorProbeResult | null>(null)
  const probeError = ref('')
  const isProbing = ref(false)

  async function probe(query: string): Promise<void> {
    const text = query.trim()
    if (text === '' || isProbing.value) return
    isProbing.value = true
    probeError.value = ''
    try {
      probeResult.value = await client.probeFloor({ query: text })
    } catch (error) {
      if (isDisposed()) return
      probeResult.value = null
      probeError.value = getErrorMessage(error)
    } finally {
      isProbing.value = false
    }
  }

  return { state: { probeResult, probeError, isProbing }, probe }
}

export interface ManualFloorOptions {
  readonly getState: () => FloorState | null
  readonly write: (isManualMode: boolean, floor: number) => Promise<void>
  readonly wait: Wait
  readonly debounceMs: number
  readonly isDisposed: () => boolean
}

/** The value of the manual slider: it moves at once and is written after the pause that follows the last move. */
function createManualFloor(options: ManualFloorOptions) {
  const { getState, write, wait, debounceMs, isDisposed } = options
  const manualValue = ref(0)
  let generation = 0
  let isSliderPending = false

  /** Switches between the automatic and the manual threshold, dropping a pending slider write. */
  async function setMode(isManualMode: boolean): Promise<void> {
    const current = getState()
    if (current === null) return
    generation += 1
    isSliderPending = false
    const start = isManualMode ? getInitialManual(current) : manualValue.value
    manualValue.value = start
    await write(isManualMode, start)
  }

  /** Moves the slider at once and writes the value after the pause that follows the last move. */
  async function setManualFloor(value: number): Promise<void> {
    if (getState() === null) return
    manualValue.value = value
    generation += 1
    isSliderPending = true
    const mine = generation
    await wait(debounceMs)
    if (mine !== generation || isDisposed()) return
    isSliderPending = false
    await write(true, value)
  }

  return {
    manualValue,
    actions: { setMode, setManualFloor },
    /** Takes the manual value of a state that came from the server, unless the slider has a write pending. */
    follow: (next: FloorState): void => {
      if (!isSliderPending) manualValue.value = getInitialManual(next)
    },
    dispose: (): void => {
      generation += 1
    },
  }
}

export interface CalibrationOptions {
  readonly client: FloorClient
  readonly actionError: Ref<string>
  readonly refresh: (response: FloorState | undefined) => Promise<void>
  readonly isDisposed: () => boolean
}

/** The calibration of the floor on the vault, one at a time, and whether the vault had too few notes for it. */
function createCalibration(options: CalibrationOptions) {
  const { client, actionError, refresh, isDisposed } = options
  const isCalibrating = ref(false)
  const isTooFew = ref(false)

  async function calibrate(): Promise<void> {
    if (isCalibrating.value) return
    isCalibrating.value = true
    actionError.value = ''
    try {
      const answer = await client.calibrateFloor({})
      isTooFew.value = answer.outcome === CALIBRATION_OUTCOME.TOO_FEW
      await refresh(answer.state)
    } catch (error) {
      if (!isDisposed()) actionError.value = getErrorMessage(error)
    } finally {
      isCalibrating.value = false
    }
  }

  return { isCalibrating, isTooFew, calibrate }
}

export function useFloor(options: UseFloorOptions) {
  const client = options.client ?? createFloorClient()

  const state = shallowRef<FloorState | null>(null)
  const status = ref<FloorStatus>('loading')
  const loadError = ref('')
  const actionError = ref('')
  let isDisposed = false
  const probing = createFloorProbe(client, () => isDisposed)
  const manual = createManualFloor({
    getState: () => state.value,
    write,
    wait: options.wait ?? sleep,
    debounceMs: options.debounceMs ?? SLIDER_DEBOUNCE_MS,
    isDisposed: () => isDisposed,
  })
  if (getCurrentScope()) {
    onScopeDispose(() => {
      isDisposed = true
      manual.dispose()
    })
  }

  const calibration = createCalibration({
    client,
    actionError,
    refresh,
    isDisposed: () => isDisposed,
  })
  const { isCalibrating, isTooFew } = calibration
  const isManual = computed(() => state.value?.isManual === true)
  function applyState(next: FloorState | undefined): void {
    if (next === undefined || isDisposed) return
    state.value = next
    manual.follow(next)
    if (next.calibration !== undefined) isTooFew.value = false
  }

  async function load(): Promise<void> {
    status.value = state.value === null ? 'loading' : 'ready'
    try {
      applyState(await client.getFloor({}))
      loadError.value = ''
      status.value = 'ready'
    } catch (error) {
      if (isDisposed) return
      loadError.value = getErrorMessage(error)
      status.value = 'error'
    }
  }

  async function refresh(response: FloorState | undefined): Promise<void> {
    if (response !== undefined) {
      applyState(response)
      return
    }
    await load()
  }

  async function write(isManualMode: boolean, floor: number): Promise<void> {
    actionError.value = ''
    try {
      const answer = await client.setFloor({ isManual: isManualMode, floor })
      await refresh(answer.state)
    } catch (error) {
      if (!isDisposed) actionError.value = getErrorMessage(error)
    }
  }
  /** Shows a failure that no action of this model handled itself. */
  function reportFailure(error: unknown): void {
    if (!isDisposed) actionError.value = getErrorMessage(error)
  }

  return {
    threshold: { state, isManual, manualValue: manual.manualValue, isTooFew },
    progress: { status, loadError, actionError, isCalibrating, isBusy: isCalibrating },
    probing: probing.state,
    actions: {
      load,
      calibrate: calibration.calibrate,
      reportFailure,
      probe: probing.probe,
      ...manual.actions,
    },
  }
}
