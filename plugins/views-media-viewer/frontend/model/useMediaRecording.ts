import { getCurrentDate } from '@numen/ui'
import { computed, onUnmounted, ref, shallowRef } from 'vue'
import { openMicrophone } from '../api/microphone'
import type { RecorderTab } from '../api/saveRecording'
import { createRecordingControl } from './recordingControl'
import { createRecordingSaver } from './recordingSaver'

export type RecordingStatus = 'idle' | 'starting' | 'recording' | 'paused' | 'saving' | 'stopped'
export type RecordAction = 'start' | 'pause' | 'resume' | 'stop' | 'reset'

export function useMediaRecording(getTab: () => RecorderTab | undefined) {
  const status = ref<RecordingStatus>('idle')
  const getErrorMessage = shallowRef(() => '')
  const errorMessage = computed(() => getErrorMessage.value())
  const isRecording = computed(() => status.value === 'recording')
  const control = createRecordingControl()
  const saver = createRecordingSaver()
  let isClosed = false

  function reset(): void {
    saver.discard()
    control.clearElapsed()
    getErrorMessage.value = () => ''
    status.value = 'idle'
  }

  async function save(): Promise<void> {
    if (!saver.hasAudio() || status.value === 'saving') return
    status.value = 'saving'
    getErrorMessage.value = () => ''
    const message = await saver.save(() => isClosed)
    getErrorMessage.value = () => message
    status.value = 'stopped'
  }

  async function start(): Promise<void> {
    if (status.value !== 'idle') return
    saver.begin(getTab(), getCurrentDate().toISOString())
    status.value = 'starting'
    getErrorMessage.value = () => ''
    const result = await openMicrophone({
      async complete(blob) {
        control.microphone.release()
        saver.keep(blob, isClosed)
        status.value = 'stopped'
        await save()
      },
      fail(getMessage) {
        control.microphone.release()
        getErrorMessage.value = getMessage
        status.value = 'idle'
      },
    })
    if (!result.ok) {
      getErrorMessage.value = result.error
      status.value = 'idle'
      return
    }
    if (isClosed) {
      result.value.cancel()
      return
    }
    control.microphone.attach(result.value)
    status.value = 'recording'
  }

  function pause(): void {
    if (isRecording.value && control.microphone.pause()) status.value = 'paused'
  }

  function resume(): void {
    if (status.value === 'paused' && control.microphone.resume()) status.value = 'recording'
  }

  function stop(): void {
    control.microphone.stop(isRecording.value, () => {
      status.value = 'saving'
    })
  }

  async function onRecordAction(action: RecordAction): Promise<void> {
    await { start, reset, pause, resume, stop }[action]()
  }

  onUnmounted(() => {
    isClosed = true
    control.microphone.dispose(status.value === 'saving')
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
