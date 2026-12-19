import { doc } from '@numen/ui'

/** Calls `listener` each time the phone shows the app again; returns the stop of the watch. */
export function watchScreenShown(listener: () => void): () => void {
  const onChange = (): void => {
    if (doc.visibilityState === 'visible') listener()
  }
  doc.addEventListener('visibilitychange', onChange)
  return () => doc.removeEventListener('visibilitychange', onChange)
}
