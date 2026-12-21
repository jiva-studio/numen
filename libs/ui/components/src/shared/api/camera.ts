import { nav } from './dom'

/**
 * Opens the camera of a device, the one with the given identifier when there is one. The scanner asks the machine
 * for one unless a caller gives its own.
 */
export type ScannerCamera = (deviceId?: string) => Promise<MediaStream>

/** One camera of the machine, as the person tells it from the others. */
export interface CameraChoice {
  id: string
  text: string
}

/** How many frames a second the scanner reads. */
export const FRAMES_PER_SECOND = 8

/** Causes that mean the asked kind of camera is missing while another camera may still open. */
const MISSING_CAMERA_CAUSES = new Set(['OverconstrainedError', 'NotFoundError'])

/** Releases the camera: every track of the stream stops. */
export const stopStream = (stream: MediaStream): void => {
  stream.getTracks().forEach((track) => track.stop())
}

let rememberedCamera = ''

/** The camera the person chose in a scanner of this session, or an empty text. */
export const getRememberedCamera = (): string => rememberedCamera

/** Keeps the choice of the person for the scanners that open later in this session. */
export const rememberCamera = (deviceId: string): void => {
  rememberedCamera = deviceId
}

/**
 * Whether opening the camera asks the person first, as a phone does the first time: the camera then opens only once the
 * person answered. False where the machine cannot tell.
 */
export const isCameraAsked = async (): Promise<boolean> => {
  try {
    return (await nav.permissions.query({ name: 'camera' })).state === 'prompt'
  } catch {
    return false
  }
}

/** Whether the machine answered that it has no camera of the kind asked, which may only mean it is not ready yet. */
export const isMissingCamera = (cause: unknown): boolean =>
  cause instanceof DOMException && MISSING_CAMERA_CAUSES.has(cause.name)

const openFacingCamera = async (): Promise<MediaStream> => {
  try {
    return await nav.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } } })
  } catch (cause) {
    if (!isMissingCamera(cause)) throw cause
    return nav.mediaDevices.getUserMedia({ video: true })
  }
}

/**
 * Opens the camera with the given identifier. A camera that is gone, or none given, gives the one that faces away
 * from the person, or any camera when the machine has no such one.
 */
export const openMachineCamera: ScannerCamera = async (deviceId) => {
  if (deviceId !== undefined && deviceId !== '') {
    try {
      return await nav.mediaDevices.getUserMedia({ video: { deviceId: { exact: deviceId } } })
    } catch (cause) {
      if (!isMissingCamera(cause)) throw cause
    }
  }
  return openFacingCamera()
}

/**
 * The cameras of this machine by name; a name two cameras share gets its position after the first. A camera the
 * machine lists twice, as WebKit does while it refreshes its devices, counts once.
 */
export const listCameras = async (fallbackName: string): Promise<CameraChoice[]> => {
  if (!('mediaDevices' in nav) || typeof nav.mediaDevices.enumerateDevices !== 'function') return []
  const devices = await nav.mediaDevices.enumerateDevices()
  const ids = new Set<string>()
  const positions = new Map<string, number>()
  const cameras: CameraChoice[] = []
  for (const device of devices) {
    if (device.kind !== 'videoinput' || device.deviceId === '' || ids.has(device.deviceId)) continue
    ids.add(device.deviceId)
    const name = device.label || `${fallbackName} ${cameras.length + 1}`
    const position = (positions.get(name) ?? 0) + 1
    positions.set(name, position)
    cameras.push({ id: device.deviceId, text: position === 1 ? name : `${name} (${position})` })
  }
  return cameras
}

/** The identifier of the camera a stream comes from, or an empty text when the stream does not tell. */
export const readStreamCamera = (stream: MediaStream): string =>
  stream.getVideoTracks().at(0)?.getSettings().deviceId ?? ''

/** Why a camera did not open: the person did not allow it, none is there, another program holds it, or anything else. */
export type CameraFailure = 'denied' | 'missing' | 'busy' | 'failed'

export const getCameraFailure = (cause: unknown): CameraFailure => {
  const name = cause instanceof DOMException ? cause.name : ''
  if (name === 'NotAllowedError') return 'denied'
  if (name === 'NotFoundError' || name === 'OverconstrainedError') return 'missing'
  if (name === 'NotReadableError') return 'busy'
  return 'failed'
}

/**
 * The cameras known so far with what a new read found: the known ones stay as they are, the new ones follow. With
 * `dropMissing`, a known camera the read did not list is dropped.
 */
export const mergeCameras = (
  known: readonly CameraChoice[],
  found: readonly CameraChoice[],
  dropMissing: boolean,
): CameraChoice[] => {
  const foundIds = new Set(found.map((camera) => camera.id))
  const kept = dropMissing ? known.filter((camera) => foundIds.has(camera.id)) : [...known]
  const keptIds = new Set(kept.map((camera) => camera.id))
  return [...kept, ...found.filter((camera) => !keptIds.has(camera.id))]
}
