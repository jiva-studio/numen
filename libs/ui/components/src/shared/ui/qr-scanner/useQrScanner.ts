import { computed, onBeforeUnmount, onMounted, ref, type Ref, type ShallowRef } from 'vue'
import {
  FRAMES_PER_SECOND,
  getCameraFailure,
  getRememberedCamera,
  isCameraAsked,
  isMissingCamera,
  readStreamCamera,
  rememberCamera,
  stopStream,
  type ScannerCamera,
} from '@/shared/api/camera'
import { doc, getNow } from '@/shared/api/dom'
import { runInBackground } from '@/shared/lib/async/background'
import { decodeFrame } from './decodeFrame'
import type { QrScannerWords } from './QrScanner.types'
import { useCameraList } from './useCameraList'

/** How long a code that stays in front of the camera is not reported again. */
const SAME_CODE_PAUSE_MS = 2000

/** How long the camera may take to open before the scanner reports it unavailable, unless the person is asked for it first. */
const CAMERA_OPEN_MS = 10_000

/** The pauses before each new try when the machine says it has no camera: it may not have listed its devices yet. */
const NO_CAMERA_RETRY_MS = [1500, 1500]

const wait = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms))

interface OpeningCamera {
  stream: Promise<MediaStream>
  cancel: () => void
}

function openInTime(open: ScannerCamera, deviceId: string): OpeningCamera {
  let cancel = (): void => undefined
  const stream = new Promise<MediaStream>((resolve, reject) => {
    let isLate = false
    let isSettled = false
    let timer: ReturnType<typeof setTimeout> | undefined
    runInBackground(
      isCameraAsked().then((isAsked) => {
        if (isAsked || isLate || isSettled) return
        timer = setTimeout(() => {
          isLate = true
          reject(new Error('The camera did not open in time.'))
        }, CAMERA_OPEN_MS)
      }),
      () => undefined,
    )
    const fail = (cause: unknown): void => {
      isSettled = true
      clearTimeout(timer)
      reject(cause)
    }
    cancel = () => {
      isLate = true
      fail(new Error('The scanner closed before the camera opened.'))
    }
    try {
      open(deviceId === '' ? undefined : deviceId).then((opened) => {
        isSettled = true
        clearTimeout(timer)
        if (isLate) stopStream(opened)
        else resolve(opened)
      }, fail)
    } catch (cause) {
      fail(cause)
    }
  })
  return { stream, cancel: () => cancel() }
}

interface OpenWatch {
  isStale: () => boolean
  hold: (cancel: () => void) => void
}

async function openWithRetry(
  source: QrScannerSource,
  deviceId: string,
  watch: OpenWatch,
  tried = 0,
): Promise<MediaStream> {
  try {
    const opening = openInTime(source.camera, deviceId)
    watch.hold(opening.cancel)
    return await opening.stream
  } catch (cause) {
    const pause = NO_CAMERA_RETRY_MS[tried]
    if (pause === undefined || !isMissingCamera(cause) || watch.isStale()) throw cause
    await wait(pause)
    if (watch.isStale()) throw cause
    return openWithRetry(source, deviceId, watch, tried + 1)
  }
}

export interface QrScannerSource {
  camera: ScannerCamera
  isAccepted: (text: string) => boolean
  isContinuous: boolean
  words: QrScannerWords
}

export interface QrScannerEvents {
  (e: 'scanned', text: string): void
  (e: 'failed', reason: string): void
  (e: 'unavailable', reason: string): void
}

function readPixels(view: HTMLVideoElement): ImageData | null {
  const canvas = doc.createElement('canvas')
  canvas.width = view.videoWidth
  canvas.height = view.videoHeight
  const drawing = canvas.getContext('2d', { willReadFrequently: true })
  if (drawing === null) return null
  drawing.drawImage(view, 0, 0)
  return drawing.getImageData(0, 0, canvas.width, canvas.height)
}

function createFrameReader(
  video: Readonly<ShallowRef<HTMLVideoElement | null>>,
  source: QrScannerSource,
  emit: QrScannerEvents,
  shown: { problem: Ref<string>; stop: () => void },
): () => void {
  const { problem, stop } = shown
  let rejected = ''
  let lastText = ''
  let lastAt = 0
  return () => {
    const view = video.value
    if (view === null || view.videoWidth === 0) return
    const pixels = readPixels(view)
    if (pixels === null) return
    const found = decodeFrame(pixels)
    if (found === null) return
    if (!source.isAccepted(found)) {
      if (found === rejected) return
      rejected = found
      problem.value = source.words.rejectedCode
      emit('failed', problem.value)
      return
    }
    if (source.isContinuous) {
      const now = getNow()
      const isRepeat = found === lastText && now - lastAt < SAME_CODE_PAUSE_MS
      lastText = found
      lastAt = now
      if (isRepeat) return
      problem.value = ''
      emit('scanned', found)
      return
    }
    stop()
    emit('scanned', found)
  }
}

/**
 * The camera of one scanner and the frames read from it: what it is waiting for, the problem it shows, the cameras
 * the machine has and the one in use. The stream stops after the first scan; in the continuous mode it stops only
 * when the scanner unmounts. Choosing another camera restarts the stream with it and keeps the choice for the
 * scanners that open later in the session.
 */
export function useQrScanner(
  video: Readonly<ShallowRef<HTMLVideoElement | null>>,
  source: QrScannerSource,
  emit: QrScannerEvents,
) {
  const status = ref<'waiting' | 'scanning' | 'failed'>('waiting')
  const problem = ref('')
  const { cameras, refresh: refreshCameras, refreshLater } = useCameraList(source.words.cameraName)
  const activeCameraId = ref('')
  const cameraId = computed(() =>
    cameras.value.some((camera) => camera.id === activeCameraId.value) ? activeCameraId.value : '',
  )
  let stream: MediaStream | undefined
  let timer: ReturnType<typeof setInterval> | undefined
  let isDisposed = false
  const isGone = (): boolean => isDisposed
  let cancelOpening: (() => void) | undefined
  let startCount = 0
  const readFrame = createFrameReader(video, source, emit, { problem, stop: () => stop() })

  function stop(): void {
    if (timer !== undefined) clearInterval(timer)
    timer = undefined
    cancelOpening?.()
    cancelOpening = undefined
    if (stream !== undefined) stopStream(stream)
    stream = undefined
    if (video.value !== null) video.value.srcObject = null
  }

  async function start(deviceId: string): Promise<void> {
    const mine = (startCount += 1)
    const isStale = (): boolean => isGone() || mine !== startCount
    status.value = 'waiting'
    problem.value = ''
    let opened: MediaStream
    try {
      opened = await openWithRetry(source, deviceId, {
        isStale,
        hold: (cancel) => (cancelOpening = cancel),
      })
    } catch (cause) {
      if (isStale()) return
      const failure = getCameraFailure(cause)
      activeCameraId.value = deviceId
      status.value = 'failed'
      problem.value = source.words.camera[failure]
      emit('unavailable', problem.value)
      if (failure !== 'denied') refreshCameras()
      return
    }
    if (isStale() || video.value === null) return stopStream(opened)
    stream = opened
    video.value.srcObject = opened
    activeCameraId.value = readStreamCamera(opened)
    timer = setInterval(readFrame, 1000 / FRAMES_PER_SECOND)
    refreshCameras()
    await Promise.resolve(video.value.play()).catch(() => undefined)
    if (isStale()) return
    status.value = 'scanning'
    refreshCameras()
    refreshLater()
  }

  function choose(deviceId: string): void {
    rememberCamera(deviceId)
    activeCameraId.value = deviceId
    stop()
    runInBackground(start(deviceId), () => undefined)
  }

  onMounted(() => start(getRememberedCamera()))
  onBeforeUnmount(() => {
    isDisposed = true
    stop()
  })

  return { status, problem, cameras, cameraId, choose }
}
