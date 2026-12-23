import { doc } from '@numen/ui'

function watchVisibility(state: DocumentVisibilityState, listener: () => void): () => void {
  const onChange = (): void => {
    if (doc.visibilityState === state) listener()
  }
  doc.addEventListener('visibilitychange', onChange)
  return () => doc.removeEventListener('visibilitychange', onChange)
}

/** Whether the phone shows the app now. */
export const isScreenShown = (): boolean => doc.visibilityState === 'visible'

/** Calls `listener` each time the phone shows the app again; returns the stop of the watch. */
export const watchScreenShown = (listener: () => void): (() => void) =>
  watchVisibility('visible', listener)

/** Calls `listener` each time the phone hides the app; returns the stop of the watch. */
export const watchScreenHidden = (listener: () => void): (() => void) =>
  watchVisibility('hidden', listener)
