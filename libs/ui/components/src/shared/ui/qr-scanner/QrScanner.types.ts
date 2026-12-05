import type { CameraFailure } from '@/shared/api/camera'

/** What a scanner says: while the camera starts, of a code it does not accept, and why the camera did not open. */
export interface QrScannerWords {
  starting: string
  rejectedCode: string
  camera: Record<CameraFailure, string>
}
