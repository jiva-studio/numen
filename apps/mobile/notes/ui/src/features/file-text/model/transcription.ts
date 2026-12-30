import type { Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { FileTextApi } from '../api/fileText'
import type { FileTextState } from './useFileText'

const REFRESH_DELAY_MS = 2000

interface Recording {
  readonly vaultId: string
  readonly path: string
}

/** The live text and the task stream for one recording. */
export function createTranscription(
  api: FileTextApi,
  timer: Timer,
  source: Recording,
  show: (state: FileTextState) => void,
) {
  let controller = new AbortController()
  let reading: AbortController | undefined
  let text = ''
  let hasRun = false
  const refresh = createReadTimer(timer, () => read('running'))

  function stopReading(): void {
    reading?.abort()
    refresh.stop()
  }

  function stop(): void {
    controller.abort()
    stopReading()
  }

  function showReadFailure(message: string, isFollowing: boolean): void {
    if (!isFollowing) stop()
    show({ kind: 'error', message, text, isFollowing })
  }

  async function read(phase: 'opening' | 'running' | 'final'): Promise<void> {
    reading = new AbortController()
    const { signal } = reading
    const result = await api.readTranscript(source.path, signal)
    if (signal.aborted) return
    if (!result.ok) {
      showReadFailure(result.error, phase === 'running')
      return
    }
    const transcript = result.value
    if (phase === 'opening' && !transcript) return
    hasRun ||= transcript !== null
    text = transcript?.text ?? text
    const isWhole = transcript?.isWhole === true
    if (isWhole) stop()
    show(getTextState(text, isWhole, phase === 'final', hasRun))
  }

  async function follow(isRequested: boolean): Promise<void> {
    const { signal } = controller
    await read(isRequested ? 'running' : 'opening')
    const isStopped = (): boolean => signal.aborted
    if (isStopped()) return
    for await (const status of api.watchTranscription(source.vaultId, source.path, signal)) {
      if (isStopped()) return
      if (!status.ok) {
        stopReading()
        show({ kind: 'error', message: status.error, text })
        continue
      }
      if (status.value) {
        hasRun = true
        if (!refresh.isActive()) {
          show(getTextState(text, false, false, hasRun))
          refresh.start()
        }
        continue
      }
      // The final text can arrive between a read and the last task update.
      stop()
      await read('final')
      return
    }
  }

  async function start() {
    stop()
    controller = new AbortController()
    const { signal } = controller
    const result = await api.transcribe(source.path, signal)
    if (signal.aborted) return
    if (!result.ok) return result
    hasRun = true
    await follow(true)
  }

  return { open: () => follow(false), start, stop }
}

function createReadTimer(timer: Timer, read: () => Promise<void>) {
  let handle: number | undefined
  let controller: AbortController | undefined
  function start(): void {
    controller = new AbortController()
    const { signal } = controller
    const isStopped = (): boolean => signal.aborted
    const tick = async (): Promise<void> => {
      if (isStopped()) return
      await read()
      if (!isStopped()) start()
    }
    handle = timer.start(() => runInBackground(tick(), reportFailure), REFRESH_DELAY_MS)
  }
  return {
    isActive: () => handle !== undefined,
    start,
    stop: () => {
      controller?.abort()
      if (handle !== undefined) timer.stop(handle)
      handle = undefined
    },
  }
}

function getTextState(
  text: string,
  isWhole: boolean,
  isFinal: boolean,
  hasRun: boolean,
): FileTextState {
  if (isWhole) return { kind: 'text', text }
  if (isFinal) return hasRun ? { kind: 'stopped', text } : { kind: 'ready' }
  return text ? { kind: 'text', text } : { kind: 'pending' }
}
