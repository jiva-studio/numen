/** What the card shows with no subscription: what Numen Sync does and the two links that open the dialogs. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { getPlanOffer } from '../lib/subscriptionView'
import SubscribeStart from './SubscribeStart.vue'

const GIB = 2 ** 30
const PLAN = { name: 'Pro', quotaBytes: 100 * GIB, currency: 'USD' }
const OFFERS = [
  getPlanOffer({ ...PLAN, id: 'pro', priceCents: 1000, period: 'month' }),
  getPlanOffer({ ...PLAN, id: 'pro-yearly', priceCents: 9600, period: 'year' }),
]

const mounted: VueWrapper[] = []

afterEach(() => {
  mounted.splice(0).forEach((one) => one.unmount())
})

const render = (canChoosePlan = true, canLinkKey = true) => {
  const wrapper = mount(SubscribeStart, {
    props: {
      canChoosePlan,
      canLinkKey,
      offers: OFFERS,
      saving: 'Save 20%',
      keyProblem: '',
      isLinking: false,
      typedKey: '',
      'onUpdate:typedKey': (value: string) => wrapper.setProps({ typedKey: value }),
    },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  return wrapper
}

const getLinkTexts = (wrapper: VueWrapper) =>
  wrapper.findAll('.sync-start__link').map((one) => one.text())

const clickLink = async (wrapper: VueWrapper, text: string) => {
  await wrapper
    .findAll('.sync-start__link')
    .find((one) => one.text() === text)
    ?.trigger('click')
  await flushPromises()
}

const findDialog = (): HTMLElement | null =>
  document.body.querySelector<HTMLElement>('[role="dialog"]')

const clickDialogButton = async (text: string) => {
  const buttons = Array.from(findDialog()?.querySelectorAll<HTMLButtonElement>('button') ?? [])
  buttons.find((one) => one.textContent?.trim() === text)?.click()
  await flushPromises()
}

describe('SubscribeStart', () => {
  it('says what Numen Sync does and offers Choose a plan and I have a key', () => {
    const wrapper = render()

    expect(wrapper.get('h3').text()).toBe('One plan for sync, agent and speech')
    expect(wrapper.text()).toContain(
      'with the Numen agent and speech to text. Change the plan any time.',
    )
    expect(getLinkTexts(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
  })

  it('opens the plans from Choose a plan, emits the plan Subscribe picks and closes', async () => {
    const wrapper = render()

    await clickLink(wrapper, 'Choose a plan')
    expect(findDialog()?.textContent).toContain('Choose a plan')
    await clickDialogButton('Subscribe')

    expect(wrapper.emitted('buy')).toHaveLength(1)
    expect(findDialog()).toBeNull()
  })

  it('opens the key dialog from I have a key and emits link-key and open-page from it', async () => {
    const wrapper = render()

    await clickLink(wrapper, 'I have a key')
    await wrapper.setProps({ typedKey: 'NUMEN-KEY' })
    findDialog()?.dispatchEvent(new Event('submit', { cancelable: true }))
    await clickDialogButton('About license keys')

    expect(wrapper.emitted('link-key')).toHaveLength(1)
    expect(wrapper.emitted('open-page')).toStrictEqual([['https://docs.numen.md/subscribe-sync/']])
  })

  it('offers only the link it is allowed', () => {
    expect(getLinkTexts(render(false, true))).toStrictEqual(['I have a key'])
    expect(getLinkTexts(render(true, false))).toStrictEqual(['Choose a plan'])
  })
})
