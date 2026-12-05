import { onBeforeUnmount, onMounted, ref } from 'vue'
import { listCameras, type CameraChoice } from '@/shared/api/camera'
import { nav } from '@/shared/api/dom'
import { runInBackground } from '@/shared/lib/async/background'

/** The pauses before each new read when the machine lists no camera: WebKit lists none while it refreshes its devices. */
const EMPTY_LIST_RETRY_MS = [300, 600, 1000, 1500]

/** How long after the video starts the list is read once more. */
const LATE_READ_MS = 1000

const wait = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms))

const getDevices = (): MediaDevices | undefined =>
  'mediaDevices' in nav ? nav.mediaDevices : undefined

/**
 * The cameras the machine lists, read again when a read is asked for, when the machine says its devices changed and
 * a second after the video started. A read that lists nothing is not taken for the answer: it is repeated, and the
 * list shown stays as it was.
 */
export function useCameraList(fallbackName: string) {
  const cameras = ref<CameraChoice[]>([])
  let isDisposed = false
  let reads = 0
  let lateTimer: ReturnType<typeof setTimeout> | undefined

  async function read(): Promise<void> {
    const mine = (reads += 1)
    const isStale = (): boolean => isDisposed || mine !== reads
    for (let tried = 0; ; tried += 1) {
      const found = await listCameras(fallbackName).catch((): CameraChoice[] => [])
      if (isStale()) return
      if (found.length > 0) {
        cameras.value = found
        return
      }
      const pause = EMPTY_LIST_RETRY_MS[tried]
      if (pause === undefined) return
      await wait(pause)
      if (isStale()) return
    }
  }

  const refresh = (): void => runInBackground(read(), () => undefined)

  function refreshLater(): void {
    clearTimeout(lateTimer)
    lateTimer = setTimeout(refresh, LATE_READ_MS)
  }

  onMounted(() => getDevices()?.addEventListener('devicechange', refresh))
  onBeforeUnmount(() => {
    isDisposed = true
    clearTimeout(lateTimer)
    getDevices()?.removeEventListener('devicechange', refresh)
  })

  return { cameras, refresh, refreshLater }
}
