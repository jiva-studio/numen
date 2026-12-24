import { reportFailure, runInBackground } from '@numen/ui'
import { NumenCore } from './numenCore'

/** Calls `listener` each time the person goes back with the button or the gesture of Android; returns the stop of it. */
export function watchAndroidBack(listener: () => void): () => void {
  const added = NumenCore.addListener('back', listener)
  runInBackground(added, reportFailure)
  return () => runInBackground(added.then((handle) => handle.remove()), reportFailure)
}

/** Puts the app behind the one the person used before, still running. */
export const moveToBackground = (): Promise<void> => NumenCore.moveToBackground()
