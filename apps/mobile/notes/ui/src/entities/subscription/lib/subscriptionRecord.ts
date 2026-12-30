import type {
  AccountChoice,
  Subscription,
  SubscriptionPlan,
  SubscriptionRead,
} from './subscription'

/**
 * The subscription, the choice of the account server and the plans the phone read last, with the identity they belong
 * to. The subscription is null when the identity has none; it and the choice are undefined while they were never read.
 */
export interface SubscriptionRecord {
  readonly accountFingerprint: string
  readonly subscription: Subscription | null | undefined
  readonly choice: AccountChoice | undefined
  readonly plans: readonly SubscriptionPlan[]
}

const STATES: readonly unknown[] = [
  'active',
  'cancelled',
  'paymentFailed',
  'onHold',
  'expired',
] satisfies Subscription['state'][]

const isObject = (value: unknown): value is Readonly<Record<string, unknown>> =>
  typeof value === 'object' && value !== null

const hasTexts = (value: Readonly<Record<string, unknown>>, keys: readonly string[]): boolean =>
  keys.every((key) => typeof value[key] === 'string')

const hasNumbers = (value: Readonly<Record<string, unknown>>, keys: readonly string[]): boolean =>
  keys.every((key) => typeof value[key] === 'number')

const isSubscription = (value: unknown): value is Subscription =>
  isObject(value) &&
  hasTexts(value, ['planId', 'date', 'store']) &&
  hasNumbers(value, ['usedBytes', 'quotaBytes']) &&
  STATES.includes(value['state']) &&
  typeof value['isCanceled'] === 'boolean'

const isChoice = (value: unknown): value is AccountChoice =>
  isObject(value) && typeof value['isChosen'] === 'boolean' && hasTexts(value, ['role'])

const isStoreProduct = (value: unknown): value is SubscriptionPlan['storeProduct'] =>
  value === null || (isObject(value) && hasTexts(value, ['productId', 'basePlanId']))

const isPlan = (value: unknown): value is SubscriptionPlan =>
  isObject(value) &&
  hasTexts(value, ['id', 'name']) &&
  hasNumbers(value, ['quotaBytes', 'usageMultiple']) &&
  typeof value['isYearly'] === 'boolean' &&
  isStoreProduct(value['storeProduct'])

/** Whether a stored value is a record of the subscription. */
export const isSubscriptionRecord = (value: unknown): value is SubscriptionRecord =>
  isObject(value) &&
  hasTexts(value, ['accountFingerprint']) &&
  (value['subscription'] === null ||
    value['subscription'] === undefined ||
    isSubscription(value['subscription'])) &&
  (value['choice'] === undefined || isChoice(value['choice'])) &&
  Array.isArray(value['plans']) &&
  value['plans'].every(isPlan)

/** The record after a read: a part that was not read keeps the value of the last record. */
export const updateRecord = (
  accountFingerprint: string,
  last: SubscriptionRecord | undefined,
  read: SubscriptionRead | undefined,
  plans: readonly SubscriptionPlan[] | undefined,
): SubscriptionRecord => ({
  accountFingerprint,
  subscription: read ? read.subscription : last?.subscription,
  choice: read ? read.choice : last?.choice,
  plans: plans ?? last?.plans ?? [],
})
