/** The words of a purchase or a restore that gave no subscription. */
import { afterEach, describe, expect, it } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import PurchaseNoticeCard from './PurchaseNoticeCard.vue'
import RestoreNoticeSheet from './RestoreNoticeSheet.vue'

const mounted: VueWrapper[] = []

afterEach(() => {
  for (const wrapper of mounted.splice(0)) wrapper.unmount()
})

describe('the card of a purchase', () => {
  it.each([
    ['noConnection', "Can't reach Google Play", 'Check your internet connection and try again.'],
    [
      'billingUnavailable',
      "Google Play doesn't allow purchases",
      'Check the Google account, the payment method and updates in the Play Store. Your country or this phone may not allow purchases.',
    ],
    [
      'notOffered',
      'No plans in Google Play',
      'Check the account and country in the Play Store; the subscription may not be sold there.',
    ],
    [
      'failed',
      "Purchases aren't available right now",
      "The reason isn't known. Try again later.",
    ],
    [
      'unconfirmed',
      'Paid, waiting for confirmation',
      "Numen tries again by itself. You don't need to pay again.",
    ],
  ] as const)('says why for %s', (reason, title, text) => {
    const card = mount(PurchaseNoticeCard, { props: { notice: { reason } } })

    expect(card.text()).toContain(title)
    expect(card.text()).toContain(text)
  })

  it('says the text of Numen Account in place of its own', () => {
    const card = mount(PurchaseNoticeCard, {
      props: { notice: { reason: 'serverFailed', message: 'no network' } },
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
      'No subscription found',
      'If you paid with another Google account, switch to it in the Play Store and try again.',
    ],
    [
      { reason: 'serverFailed', message: 'no network' },
      "Numen couldn't complete the request",
      'no network',
    ],
  ] as const)('says why for %o', (notice, title, text) => {
    mounted.push(mount(RestoreNoticeSheet, { attachTo: document.body, props: { notice } }))

    const sheet = document.querySelector('[role="dialog"]')
    expect(sheet?.textContent).toContain(title)
    expect(sheet?.textContent).toContain(text)
  })
})
