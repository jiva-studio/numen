import { createSubscription } from './phone'

const PLAY_PHASES = {
  active: 'active',
  cancelled: 'active',
  paymentFailed: 'grace',
  onHold: 'readOnly',
} as const

/** The subscription bought in Google Play, as the account server answers it. */
export function createPlaySubscription(state: keyof typeof PLAY_PHASES) {
  return {
    ...createSubscription(PLAY_PHASES[state], state === 'cancelled'),
    role: 'owner',
    store: 'googlePlay',
    isPaymentFailed: state === 'paymentFailed' || state === 'onHold',
  }
}

/** The subscription bought in the App Store, as the account server answers it. */
export const createAppStoreSubscription = (state: keyof typeof PLAY_PHASES) => ({
  ...createPlaySubscription(state),
  store: 'appStore',
})
