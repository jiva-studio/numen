import { getNow } from '@numen/ui'
import { ref } from 'vue'
import { BAR_COUNT, type Microphone } from '../api/microphone'

const createEmptyBars = (): number[] => Array<number>(BAR_COUNT).fill(0)

/** The open microphone with the clock and the level bars that follow it while it records. */
export function createRecordingControl() {
  const elapsedMs = ref(0)
  const bars = ref<number[]>(createEmptyBars())
  let microphone: Microphone | undefined
  let interval: ReturnType<typeof setInterval> | undefined
  let startedAt = 0

  function stopMeter(): void {
    clearInterval(interval)
    bars.value = createEmptyBars()
  }

  function startMeter(): void {
    startedAt = getNow() - elapsedMs.value
    interval = setInterval(() => {
      elapsedMs.value = getNow() - startedAt
      if (microphone) bars.value = microphone.readLevels()
    }, 100)
  }

  function attach(opened: Microphone): void {
    microphone = opened
    startMeter()
  }

  function release(): void {
    microphone = undefined
    stopMeter()
  }

  function pause(): boolean {
    if (!microphone) return false
    microphone.pause()
    elapsedMs.value = getNow() - startedAt
    stopMeter()
    return true
  }

  function resume(): boolean {
    if (!microphone) return false
    microphone.resume()
    startMeter()
    return true
  }

  function stop(isRunning: boolean, beforeStop: () => void): boolean {
    if (!microphone) return false
    if (isRunning) elapsedMs.value = getNow() - startedAt
    stopMeter()
    beforeStop()
    microphone.stop()
    return true
  }

  function dispose(isSaving: boolean): void {
    if (!isSaving) microphone?.cancel()
    stopMeter()
  }

  return {
    elapsedMs,
    bars,
    microphone: { attach, release, pause, resume, stop, dispose },
    clearElapsed: (): void => {
      elapsedMs.value = 0
    },
  }
}
