/** The words of a purchase or a restore that gave no subscription. */
import { afterEach, describe, expect, it } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import PurchaseNoticeCard from './PurchaseNoticeCard.vue'
import RestoreNoticeSheet from './RestoreNoticeSheet.vue'

const mounted: VueWrapper[] = []

afterEach(() => {
  for (const wrapper of mounted.splice(0)) wrapper.unmount()
})

const IN_GOOGLE_PLAY = { store: 'googlePlay' } as const
const IN_APP_STORE = { store: 'appStore' } as const

describe('the card of a purchase', () => {
  it.each([
    [
      'noConnection',
      IN_GOOGLE_PLAY,
      "Can't reach Google Play",
      'Check your internet connection and try again.',
    ],
    [
      'noConnection',
      IN_APP_STORE,
      "Can't reach the App Store",
      'Check your internet connection and try again.',
    ],
    [
      'billingUnavailable',
      IN_GOOGLE_PLAY,
      "Google Play doesn't allow purchases",
      'Check the Google account, the payment method and updates in the Play Store. Your country or this phone may not allow purchases.',
    ],
    [
      'billingUnavailable',
      IN_APP_STORE,
      "The App Store doesn't allow purchases",
      'Check the Apple Account, its payment method and Screen Time. This device may not allow purchases.',
    ],
    [
      'notOffered',
      IN_GOOGLE_PLAY,
      'No plans in Google Play',
      'Check the account and country in the Play Store; the subscription may not be sold there.',
    ],
    [
      'notOffered',
      IN_APP_STORE,
      'No plans in the App Store',
      'The subscription may not be sold in the country of your Apple Account.',
    ],
    [
      'failed',
      IN_APP_STORE,
      "Purchases aren't available right now",
      "The reason isn't known. Try again later.",
    ],
    [
      'noServerPlans',
      IN_APP_STORE,
      "Purchases aren't available right now",
      'The Numen server has no plans for the App Store.',
    ],
    [
      'plansTimedOut',
      IN_APP_STORE,
      "The Numen server isn't answering",
      "It didn't send the plans. Try again later.",
    ],
    [
      'offersTimedOut',
      IN_GOOGLE_PLAY,
      "Google Play isn't answering",
      "It didn't send the plans and prices. Try again later.",
    ],
    [
      'purchasesTimedOut',
      IN_APP_STORE,
      "The App Store isn't answering",
      "It didn't send the purchases of your Apple Account. Try again later.",
    ],
    [
      'unconfirmed',
      IN_APP_STORE,
      'Paid, waiting for confirmation',
      "Numen tries again by itself. You don't need to pay again.",
    ],
  ] as const)('says why for %s with %o', (reason, inStore, title, text) => {
    const card = mount(PurchaseNoticeCard, { props: { notice: { reason }, ...inStore } })

    expect(card.text()).toContain(title)
    expect(card.text()).toContain(text)
  })

  it('says the text of Numen Account in place of its own', () => {
    const card = mount(PurchaseNoticeCard, {
      props: { notice: { reason: 'serverFailed', message: 'no network' }, ...IN_GOOGLE_PLAY },
    })

    expect(card.text()).toContain("Numen couldn't complete the request")
    expect(card.text()).toContain('no network')
    expect(card.text()).not.toContain('Try again later')
  })
})

describe('the sheet of a restore', () => {
  it.each([
    [
      { reason: 'noSubscriptionFound' },
      IN_GOOGLE_PLAY,
      'No subscription found',
      'If you paid with another Google account, switch to it in the Play Store and try again.',
    ],
    [
      { reason: 'noSubscriptionFound' },
      IN_APP_STORE,
      'No subscription found',
      'If you paid with another Apple Account, sign in to it in the App Store and try again.',
    ],
    [
      { reason: 'serverFailed', message: 'no network' },
      IN_GOOGLE_PLAY,
      "Numen couldn't complete the request",
      'no network',
    ],
  ] as const)('says why for %o with %o', (notice, inStore, title, text) => {
    const props = { notice, ...inStore }
    mounted.push(mount(RestoreNoticeSheet, { attachTo: document.body, props }))

    const sheet = document.querySelector('[role="dialog"]')
    expect(sheet?.textContent).toContain(title)
    expect(sheet?.textContent).toContain(text)
  })
})
