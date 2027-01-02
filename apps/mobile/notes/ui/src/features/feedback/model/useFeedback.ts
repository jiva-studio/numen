import { shallowRef } from 'vue'
import type { FeedbackApi, FeedbackDraft } from '../lib/feedback'
import { createFeedbackForm, type FeedbackForm } from './createFeedbackForm'

/** The feedback the person gives now, in `form`, or null. It closes once it is sent, or by `close` with nothing sent. */
export function useFeedback(api: FeedbackApi) {
  const form = shallowRef<FeedbackForm | null>(null)

  function close(): void {
    form.value = null
  }

  function open(draft: FeedbackDraft): void {
    const next = createFeedbackForm(api, draft, () => {
      if (form.value === next) close()
    })
    form.value = next
  }

  return { form, open, close }
}
