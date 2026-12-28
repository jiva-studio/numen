import type { PluginListenerHandle } from '@capacitor/core'
import { ref, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { DictationApi } from '../api/dictation'

type GetApi = () => DictationApi | undefined

/** The dictation whose microphone is watched: whether it records, its audio source, and what a failure of it calls. */
interface MicrophoneUser {
  readonly isRecording: Readonly<Ref<boolean>>
  readonly getSourceId: () => string | undefined
  readonly onError: (reason: string) => void
}

function watchEvents(
  getApi: GetApi,
  listen: (api: DictationApi) => Promise<PluginListenerHandle>,
): void {
  watch(
    getApi,
    (api, _before, onCleanup) => {
      if (!api) return
      const listener = listen(api)
      onCleanup(() =>
        runInBackground(
          listener.then((handle) => handle.remove()),
          reportFailure,
        ),
      )
      runInBackground(listener, reportFailure)
    },
    { immediate: true },
  )
}

/**
 * Watches the native microphone of a dictation and reports its failures. Returns its loudness from 0 to 1, which is 0
 * while the dictation does not record. The events of another audio source are left out.
 */
export function useMicrophone(
  getApi: GetApi,
  { isRecording, getSourceId, onError }: MicrophoneUser,
): Readonly<Ref<number>> {
  const level = ref(0)

  watchEvents(getApi, (api) =>
    api.watchMicrophone(({ sourceId }) => {
      if (sourceId === getSourceId()) onError(t('dictation.microphoneFailed'))
    }),
  )
  watchEvents(getApi, (api) =>
    api.watchLevel((event) => {
      if (isRecording.value && event.sourceId === getSourceId()) level.value = event.level
    }),
  )
  watch(
    isRecording,
    () => {
      level.value = 0
    },
    { flush: 'sync' },
  )
  return level
}
