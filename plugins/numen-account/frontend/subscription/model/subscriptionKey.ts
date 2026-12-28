import { computed, ref, shallowRef, type Ref } from 'vue'
import {
  asFailure,
  asValue,
  formatErrorMessage,
  type Failure,
  type Result,
} from '@numen/plugin-sdk'
import type { LinkRefusal, SubscriptionClient } from '../api/subscription'
import { t } from '../../lib/t'
import type { RequestIds } from './requestIds'
import type { SubscriptionReader } from './subscriptionReader'

type LinkKeyError = LinkRefusal | 'emptyKey' | 'failed'

type LinkKeyResult = Result<null, Failure<LinkKeyError>>

function getWait(seconds: number): { unit: string; count: number } {
  if (seconds <= 0) return { unit: 'none', count: 0 }
  if (seconds < 3600) return { unit: 'minutes', count: Math.ceil(seconds / 60) }
  if (seconds < 48 * 3600) return { unit: 'hours', count: Math.ceil(seconds / 3600) }
  return { unit: 'days', count: Math.ceil(seconds / 86_400) }
}

function getLinkKeyText(refusal: LinkRefusal, retryAfterSeconds: number): string {
  return refusal === 'tooManyAttempts'
    ? t('key.refusal.tooManyAttempts', getWait(retryAfterSeconds))
    : t(`key.refusal.${refusal}`)
}

const normalizeKey = (typed: string): string => typed.replace(/[\s-]/g, '').toUpperCase()

/** The key the person types to link a subscription: the text, what the server refused, and the link in flight. */
export function createKeyLink(
  client: SubscriptionClient,
  reader: SubscriptionReader,
  requestIds: RequestIds,
) {
  const typed = ref('')
  const outcome = shallowRef<LinkKeyResult>(asValue(null))
  const problem: Readonly<Ref<string>> = computed(() =>
    outcome.value.ok ? '' : outcome.value.error.message,
  )
  const isLinking = ref(false)

  async function link(text: string): Promise<LinkKeyResult> {
    const key = normalizeKey(text)
    if (key === '') {
      return asFailure({
        error: 'emptyKey',
        get message() {
          return t('key.empty')
        },
      })
    }
    try {
      const asked = reader.getVersion()
      const answer = await client.linkSubscription(key)
      if (answer.refusal !== undefined) {
        const { refusal, retryAfterSeconds = 0 } = answer
        return asFailure({
          error: refusal,
          get message() {
            return getLinkKeyText(refusal, retryAfterSeconds)
          },
        })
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
      outcome.value = await link(typed.value)
      if (outcome.value.ok) typed.value = ''
    } finally {
      isLinking.value = false
    }
  }

  return { typed, problem, isLinking, link, submit }
}
