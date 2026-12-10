import { ref } from 'vue'
import {
  asFailure,
  asValue,
  formatErrorMessage,
  type Failure,
  type Result,
} from '@numen/plugin-sdk'
import type { LinkRefusal, SubscriptionClient } from '../api/subscription'
import { WORDS as words } from '../../words'
import type { RequestIds } from './requestIds'
import type { SubscriptionReader } from './subscriptionReader'

type LinkKeyError = LinkRefusal | 'emptyKey' | 'failed'

type LinkKeyResult = Result<null, Failure<LinkKeyError>>

function getLinkKeyText(refusal: LinkRefusal, retryAfterSeconds: number): string {
  return refusal === 'tooManyAttempts' ? words.tooManyAttempts(retryAfterSeconds) : words[refusal]
}

const normalizeKey = (typed: string): string => typed.replace(/[\s-]/g, '').toUpperCase()

/** The key the person types to link a subscription: the text, what the server refused, and the link in flight. */
export function createKeyLink(
  client: SubscriptionClient,
  reader: SubscriptionReader,
  requestIds: RequestIds,
) {
  const typed = ref('')
  const problem = ref('')
  const isLinking = ref(false)

  async function link(text: string): Promise<LinkKeyResult> {
    const key = normalizeKey(text)
    if (key === '') return asFailure({ error: 'emptyKey', message: words.keyIsEmpty })
    try {
      const asked = reader.getVersion()
      const answer = await client.linkSubscription(key)
      if (answer.refusal !== undefined) {
        const message = getLinkKeyText(answer.refusal, answer.retryAfterSeconds ?? 0)
        return asFailure({ error: answer.refusal, message })
      }
      requestIds.endAction()
      await reader.applyIfCurrent(asked, answer.subscription)
      return asValue(null)
    } catch (failure) {
      return asFailure({ error: 'failed', message: formatErrorMessage(failure) })
    }
  }

  async function submit(): Promise<void> {
    if (isLinking.value) return
    isLinking.value = true
    try {
      const outcome = await link(typed.value)
      problem.value = outcome.ok ? '' : outcome.error.message
      if (outcome.ok) typed.value = ''
    } finally {
      isLinking.value = false
    }
  }

  return { typed, problem, isLinking, link, submit }
}
