import { formatErrorMessage } from '@numen/plugin-sdk'
import { getCurrentDate } from '@numen/ui'
import { computed, onUnmounted, ref } from 'vue'
import { openMicrophone } from '../api/microphone'
import type { RecorderTab } from '../api/saveRecording'
import { createRecordingControl } from './recordingControl'
import { createRecordingSaver } from './recordingSaver'

export type RecordingStatus = 'idle' | 'starting' | 'recording' | 'paused' | 'saving' | 'stopped'
export type RecordAction = 'start' | 'pause' | 'resume' | 'stop' | 'reset'

export function useMediaRecording(getTab: () => RecorderTab | undefined) {
  const status = ref<RecordingStatus>('idle')
  const errorMessage = ref('')
  const isRecording = computed(() => status.value === 'recording')
  const control = createRecordingControl()
  const saver = createRecordingSaver()
  let isClosed = false

  function reset(): void {
    saver.discard()
    control.clearElapsed()
    errorMessage.value = ''
    status.value = 'idle'
  }

  async function save(): Promise<void> {
    if (!saver.hasAudio() || status.value === 'saving') return
    status.value = 'saving'
    errorMessage.value = ''
    try {
      await saver.save(() => isClosed)
    } catch (error) {
      errorMessage.value = formatErrorMessage(error)
    } finally {
      status.value = 'stopped'
    }
  }

  async function start(): Promise<void> {
    if (status.value !== 'idle') return
    saver.begin(getTab(), getCurrentDate().toISOString())
    status.value = 'starting'
    errorMessage.value = ''
    const result = await openMicrophone({
      async complete(blob) {
        control.release()
        saver.keep(blob, isClosed)
        status.value = 'stopped'
        await save()
      },
      fail(message) {
        control.release()
        errorMessage.value = message
        status.value = 'idle'
      },
    })
    if (!result.ok) {
      errorMessage.value = result.error
      status.value = 'idle'
      return
    }
    if (isClosed) {
      result.value.cancel()
      return
    }
    control.attach(result.value)
    status.value = 'recording'
  }

  function pause(): void {
    if (isRecording.value && control.pause()) status.value = 'paused'
  }

  function resume(): void {
    if (status.value === 'paused' && control.resume()) status.value = 'recording'
  }

  function stop(): void {
    control.stop(isRecording.value, () => {
      status.value = 'saving'
    })
  }

  async function onRecordAction(action: RecordAction): Promise<void> {
    const actions = { start, reset, pause, resume, stop }
    await actions[action]()
  }

  onUnmounted(() => {
    isClosed = true
    control.dispose(status.value === 'saving')
    saver.discard()
  })

  return {
    status,
    elapsedMs: control.elapsedMs,
    bars: control.bars,
    recordedAudioUrl: saver.recordedAudioUrl,
    errorMessage,
    isRecording,
    onRecordAction,
    save,
  }
}
