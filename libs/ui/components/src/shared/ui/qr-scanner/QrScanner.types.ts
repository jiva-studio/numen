import type { CameraFailure } from '@/shared/api/camera'

/** What a scanner says: while the camera starts, of a code it does not accept, why the camera did not open, and what a camera is called. */
export interface QrScannerWords {
  starting: string
  cameraName: string
  rejectedCode: string
  camera: Record<CameraFailure, string>
}
