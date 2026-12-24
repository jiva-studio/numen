import { onBeforeUnmount } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { NumenCore } from '@/shared/api/numenCore'
import type { NavigationStack } from '@/shared/model/navigationStack'
import type { HomePage } from '../lib/home'

/**
 * Follows the button and the gesture of Android that go back while the screen is mounted: `goBack` leaves a page, and
 * on the views the app goes behind the one the person used before.
 */
export function useAndroidBack(
  stack: Pick<NavigationStack<HomePage>, 'depth'>,
  goBack: () => void,
): void {
  const added = NumenCore.addListener('back', () => {
    if (stack.depth.value > 0) goBack()
    else runInBackground(NumenCore.moveToBackground(), reportFailure)
  })
  runInBackground(added, reportFailure)
  onBeforeUnmount(() =>
    runInBackground(
      added.then((handle) => handle.remove()),
      reportFailure,
    ),
  )
}
