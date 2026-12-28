import { formatErrorMessage, ReportedError } from '@numen/plugin-sdk'
import { ref } from 'vue'
import type { RecorderTab } from '../api/saveRecording'
import { t } from '../lib/t'

/** The recorded audio, the address it plays from, and its save into the vault, which happens once whatever number of tries. */
export function createRecordingSaver() {
  const recordedAudioUrl = ref('')
  let audio: Blob | undefined
  let savedPath = ''
  let target: RecorderTab | undefined
  let captureDate = ''

  function discard(): void {
    if (recordedAudioUrl.value) URL.revokeObjectURL(recordedAudioUrl.value)
    recordedAudioUrl.value = ''
    audio = undefined
    savedPath = ''
  }

  async function write(isClosed: () => boolean): Promise<void> {
    const tab = target
    if (!tab || !audio) throw new ReportedError(t('recorder.noVault'))
    if (!savedPath) {
      const result = await tab.save(audio, captureDate)
      if (!result.ok) throw new ReportedError(result.error)
      savedPath = result.value
    }
    if (!isClosed()) await tab.open(savedPath)
  }

  /** Saves the audio once and opens it; returns a function that gives the words of what went wrong, or an empty text. */
  async function save(isClosed: () => boolean): Promise<() => string> {
    try {
      await write(isClosed)
      return () => ''
    } catch (error) {
      return () => formatErrorMessage(error)
    }
  }

  return {
    recordedAudioUrl,
    discard,
    save,
    hasAudio: (): boolean => audio !== undefined,
    begin: (tab: RecorderTab | undefined, date: string): void => {
      target = tab
      captureDate = date
    },
    keep: (blob: Blob, isClosed: boolean): void => {
      audio = blob
      if (!isClosed) recordedAudioUrl.value = URL.createObjectURL(blob)
    },
  }
}
