import { onBeforeUnmount, onMounted, ref, type ShallowRef } from 'vue'
import { getCameraFailure, FRAMES_PER_SECOND, stopStream, type ScannerCamera } from '@/shared/api/camera'
import { doc, getNow } from '@/shared/api/dom'
import { decodeFrame } from './decodeFrame'
import type { QrScannerWords } from './QrScanner.types'

/** How long a code that stays in front of the camera is not reported again. */
const SAME_CODE_PAUSE_MS = 2000

/** How long the camera may take to open before the scanner reports it unavailable. */
const CAMERA_OPEN_MS = 10_000

interface OpeningCamera {
  stream: Promise<MediaStream>
  cancel: () => void
}

function openInTime(open: ScannerCamera): OpeningCamera {
  let cancel = (): void => undefined
  const stream = new Promise<MediaStream>((resolve, reject) => {
    let isLate = false
    const timer = setTimeout(() => {
      isLate = true
      reject(new Error('The camera did not open in time.'))
    }, CAMERA_OPEN_MS)
    const fail = (cause: unknown): void => {
      clearTimeout(timer)
      reject(cause)
    }
    cancel = () => {
      isLate = true
      fail(new Error('The scanner closed before the camera opened.'))
    }
    try {
      open().then((opened) => {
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

/**
 * The camera of one scanner and the frames read from it: what it is waiting for and the problem it shows.
 * The stream stops after the first scan; in the continuous mode it stops only
 * when the scanner unmounts.
 */
export function useQrScanner(
  video: Readonly<ShallowRef<HTMLVideoElement | null>>,
  source: QrScannerSource,
  emit: QrScannerEvents,
) {
  const status = ref<'waiting' | 'scanning' | 'failed'>('waiting')
  const problem = ref('')
  let stream: MediaStream | undefined
  let timer: ReturnType<typeof setInterval> | undefined
  let isDisposed = false
  const isGone = (): boolean => isDisposed
  let cancelOpening: (() => void) | undefined
  let rejected = ''
  let lastText = ''
  let lastAt = 0

  function readFrame(): void {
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

  function stop(): void {
    if (timer !== undefined) clearInterval(timer)
    timer = undefined
    cancelOpening?.()
    cancelOpening = undefined
    if (stream !== undefined) stopStream(stream)
    stream = undefined
    if (video.value !== null) video.value.srcObject = null
  }

  async function start(): Promise<void> {
    status.value = 'waiting'
    problem.value = ''
    try {
      const opening = openInTime(source.camera)
      cancelOpening = opening.cancel
      stream = await opening.stream
      cancelOpening = undefined
    } catch (cause) {
      if (isGone()) return
      status.value = 'failed'
      problem.value = source.words.camera[getCameraFailure(cause)]
      emit('unavailable', problem.value)
      return
    }
    if (isGone() || video.value === null) return stop()
    video.value.srcObject = stream
    await Promise.resolve(video.value.play()).catch(() => undefined)
    if (isGone()) return stop()
    status.value = 'scanning'
    timer = setInterval(readFrame, 1000 / FRAMES_PER_SECOND)
  }

  onMounted(start)
  onBeforeUnmount(() => {
    isDisposed = true
    stop()
  })

  return { status, problem }
}
