import { onBeforeUnmount, onMounted, ref } from 'vue'
import { listCameras, mergeCameras, type CameraChoice } from '@/shared/api/camera'
import { nav } from '@/shared/api/dom'
import { runInBackground } from '@/shared/lib/async/background'

/** The pauses before each new read when the machine lists no camera: WebKit lists none while it refreshes its devices. */
const EMPTY_LIST_RETRY_MS = [300, 600, 1000, 1500]

/** How long after the video starts the list is read once more. */
const LATE_READ_MS = 1000

/** How long after a change of devices the list is read again before a camera missing from both reads is dropped. */
const CONFIRM_REMOVAL_MS = 700

const wait = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms))

const getDevices = (): MediaDevices | undefined =>
  'mediaDevices' in nav ? nav.mediaDevices : undefined

/**
 * The cameras the machine lists, read again when a read is asked for, when the machine says its devices changed and
 * a second after the video started. WebKit lists nothing, a camera twice or only some cameras while it refreshes its
 * devices, so a read that lists nothing is repeated and the cameras known stay in the list: one is dropped only
 * when the machine says its devices changed and two reads in a row do not list it.
 */
export function useCameraList(fallbackName: string) {
  const cameras = ref<CameraChoice[]>([])
  let isDisposed = false
  let reads = 0
  let lateTimer: ReturnType<typeof setTimeout> | undefined

  const listNow = (): Promise<CameraChoice[]> =>
    listCameras(fallbackName).catch((): CameraChoice[] => [])

  async function readUntilListed(isStale: () => boolean): Promise<CameraChoice[] | undefined> {
    for (let tried = 0; ; tried += 1) {
      const found = await listNow()
      if (isStale()) return undefined
      if (found.length > 0) return found
      const pause = EMPTY_LIST_RETRY_MS[tried]
      if (pause === undefined) return undefined
      await wait(pause)
      if (isStale()) return undefined
    }
  }

  async function read(isChange: boolean): Promise<void> {
    const mine = (reads += 1)
    const isStale = (): boolean => isDisposed || mine !== reads
    let found = await readUntilListed(isStale)
    if (found === undefined) return
    if (isChange) {
      await wait(CONFIRM_REMOVAL_MS)
      if (isStale()) return
      found = mergeCameras(found, await listNow(), false)
      if (isStale()) return
    }
    cameras.value = mergeCameras(cameras.value, found, isChange)
  }

  const refresh = (): void => runInBackground(read(false), () => undefined)
  const refreshChanged = (): void => runInBackground(read(true), () => undefined)

  function refreshLater(): void {
    clearTimeout(lateTimer)
    lateTimer = setTimeout(refresh, LATE_READ_MS)
  }

  onMounted(() => getDevices()?.addEventListener('devicechange', refreshChanged))
  onBeforeUnmount(() => {
    isDisposed = true
    clearTimeout(lateTimer)
    getDevices()?.removeEventListener('devicechange', refreshChanged)
  })

  return { cameras, refresh, refreshLater }
}
