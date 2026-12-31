/**
 * The question for the permission to send data to AI companies on the home screen, over a Numen Compute in memory that
 * keeps the answer. What reaches the agent is what the screen asks it.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type DOMWrapper } from '@vue/test-utils'
import type { Timer } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import type { AiPermissionState } from '@/entities/ai-permission'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { POLICY_URL } from '@/testing/aiPermission'
import { NO_PLUGINS, agent, createStoryPhone } from '@/testing/home'
import HomeScreen from './HomeScreen.vue'
import type { HomeScreenProps } from './HomeScreen.types'

const MICROPHONE_NOTE = 'Next, the phone asks for the microphone.'
const QUESTION = 'What do I plant in March?'
const DEVICE: HomeScreenProps['device'] = {
  timer: { start: () => 0, stop: () => undefined },
  keyboard: { getInset: () => 0, watch: () => () => undefined },
  storage: createMemoryStorage(),
}

interface HomeSetup {
  readonly listModels?: typeof agent.listModels
  readonly device?: Partial<HomeScreenProps['device']>
}

async function openHome(
  state: AiPermissionState,
  { listModels = agent.listModels, device = {} }: HomeSetup = {},
) {
  const phone = createStoryPhone({ aiPermission: state })
  const asked: string[] = []
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: phone.getVault(),
      notes: phone.notes,
      files: phone.files,
      menu: {
        vaults: phone.vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
        sync: phone.sync,
      },
      identity: phone.identity,
      watchVault: phone.watch,
      agent: {
        ...agent,
        permission: phone.aiPermission,
        listModels,
        ask: (question, show) => {
          asked.push(question.text)
          return agent.ask(question, show)
        },
      },
      plugins: NO_PLUGINS,
      device: { ...DEVICE, ...device },
    },
    slots: { plex: '<p>the plex</p>' },
  })
  await flushPromises()

  const getAgentButton = () => home.get('.message-field__agent')
  const tapAgent = async (): Promise<void> => {
    await getAgentButton().trigger('click')
    await flushPromises()
  }
  return {
    home,
    asked,
    permission: phone.aiPermission,
    tapAgent,
    getAgentButton,
    getRecorded: () => home.emitted('record'),
    getAgentLabel: () => getAgentButton().attributes('aria-label'),
    getField: () => home.get<HTMLTextAreaElement>('.message-field__input'),
    findCard: () => home.find('section[aria-label="Allow the AI agent?"]'),
    tap: async (name: string): Promise<void> => {
      const button = home.findAll('button').find((one) => one.text() === name)
      if (!button) throw new Error(`no button ${name}`)
      await button.trigger('click')
      await flushPromises()
    },
    write: async (): Promise<void> => {
      await tapAgent()
      await home.get('.message-field__input').setValue(QUESTION)
    },
  }
}

async function hold(
  button: Omit<DOMWrapper<Element>, 'exists'>,
  fireTimer: () => void,
): Promise<void> {
  await button.trigger('pointerdown', { button: 0, pointerId: 1 })
  fireTimer()
  await flushPromises()
  button.element.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1, bubbles: true }))
  button.element.dispatchEvent(new MouseEvent('click', { detail: 1, bubbles: true }))
  await flushPromises()
}

function createHoldTimer() {
  let latest: () => void = () => undefined
  const timer: Timer = {
    start: (run) => {
      latest = run
      return 0
    },
    stop: () => undefined,
  }
  return { timer, fire: () => latest() }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the first message to the agent', () => {
  it('waits in the field while the card asks, and the keyboard closes', async () => {
    const phone = await openHome('undecided')
    await phone.write()
    phone.getField().element.focus()
    await phone.tapAgent()

    expect(phone.findCard().exists()).toBe(true)
    expect(document.activeElement).not.toBe(phone.getField().element)
    expect(phone.getField().element.value).toBe(QUESTION)
    expect(phone.asked).toEqual([])
    expect(phone.permission.state.value).toBe('undecided')
  })

  it('is sent once after Allow, and the next one needs no answer', async () => {
    const phone = await openHome('undecided')
    await phone.write()
    await phone.tapAgent()
    await phone.tap('Allow')

    expect(phone.asked).toEqual([QUESTION])
    expect(phone.getField().element.value).toBe('')
    expect(phone.findCard().exists()).toBe(false)

    await phone.write()
    await phone.tapAgent()
    expect(phone.asked).toEqual([QUESTION, QUESTION])
  })

  it('keeps the waiting message and asks again after the vaults close', async () => {
    const phone = await openHome('undecided')
    await phone.write()
    await phone.tapAgent()
    expect(phone.findCard().exists()).toBe(true)
    await phone.home.get('.home-foot__veil').trigger('click')
    await phone.home.get('button[aria-label="Notebook, switch vault"]').trigger('click')
    await flushPromises()

    expect(document.querySelector('[role="dialog"]')).not.toBeNull()
    expect(phone.findCard().exists()).toBe(false)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(phone.findCard().exists()).toBe(false)
    expect(phone.permission.state.value).toBe('undecided')
    expect(phone.asked).toEqual([])

    await phone.tapAgent()
    expect(phone.getField().element.value).toBe(QUESTION)
    await phone.tapAgent()
    expect(phone.findCard().exists()).toBe(true)
    await phone.tap('Allow')
    expect(phone.asked).toEqual([QUESTION])
  })

  it('is not sent after Not now, which turns the services off until Allow', async () => {
    const phone = await openHome('undecided')
    await phone.write()
    await phone.tapAgent()
    await phone.tap('Not now')

    expect(phone.permission.state.value).toBe('off')
    expect(phone.findCard().exists()).toBe(false)
    expect(phone.getAgentLabel()).toBe('Send to Numen, AI services are off')
    expect(phone.getField().element.value).toBe(QUESTION)

    await phone.tapAgent()
    expect(phone.asked).toEqual([])
    await phone.tap('Allow')
    expect(phone.asked).toEqual([QUESTION])
    expect(phone.getAgentLabel()).toBe('Ask Numen')
  })

  it('stays in the field with nothing decided when the person goes to another view', async () => {
    const phone = await openHome('undecided')
    await phone.write()
    await phone.tapAgent()
    await phone.home.get('button[aria-label="Notes"]').trigger('click')
    await flushPromises()

    expect(phone.findCard().exists()).toBe(false)
    expect(phone.permission.state.value).toBe('undecided')
    expect(phone.getField().element.value).toBe(QUESTION)
    expect(phone.asked).toEqual([])
  })
})

describe('the agent button while the AI services are off', () => {
  it('asks again on a tap, and opens the field after Allow', async () => {
    const phone = await openHome('off')
    expect(phone.getAgentLabel()).toBe('Ask Numen, AI services are off')
    await phone.tapAgent()
    expect(phone.findCard().exists()).toBe(true)

    await phone.tap('Allow')
    expect(phone.getAgentLabel()).toBe('Start dictation')
  })
})

describe('the first dictation', () => {
  it('waits for Allow after a tap and starts once without another tap', async () => {
    const phone = await openHome('undecided')
    await phone.tapAgent()
    expect(phone.findCard().exists()).toBe(false)
    await phone.tapAgent()
    expect(phone.findCard().exists()).toBe(true)
    expect(phone.getRecorded()).toBeUndefined()

    await phone.tap('Allow')
    expect(phone.findCard().exists()).toBe(false)
    expect(phone.getRecorded()).toEqual([['start']])
  })

  it('waits for Allow after a long press and starts again on the next tap', async () => {
    const { timer, fire } = createHoldTimer()
    const phone = await openHome('undecided', { device: { timer } })
    await hold(phone.getAgentButton(), fire)
    expect(phone.findCard().exists()).toBe(true)
    expect(phone.getRecorded()).toBeUndefined()

    await phone.tap('Allow')
    expect(phone.getRecorded()).toEqual([['start']])
    expect(phone.getAgentLabel()).toBe('Start dictation')
    await phone.tapAgent()
    expect(phone.getRecorded()).toEqual([['start'], ['start']])
  })

  it('waits for Allow after a tap on the microphone next to Send and keeps the text', async () => {
    const phone = await openHome('undecided')
    await phone.write()
    await phone.home.get('.message-field__more').trigger('click')
    await flushPromises()
    expect(phone.findCard().exists()).toBe(true)
    expect(phone.getRecorded()).toBeUndefined()

    await phone.tap('Allow')
    expect(phone.getRecorded()).toEqual([['start']])
    expect(phone.asked).toEqual([])
    expect(phone.getField().element.value).toBe(QUESTION)
  })

  it('waits for Allow on the page of a chat', async () => {
    const { timer, fire } = createHoldTimer()
    const phone = await openHome('undecided', { device: { timer } })
    await phone.home.get('button[aria-label="Chats"]').trigger('click')
    await flushPromises()
    await phone.home.get('.chats-view__row').trigger('click')
    await flushPromises()
    await hold(phone.getAgentButton(), fire)
    expect(phone.findCard().exists()).toBe(true)
    expect(phone.getRecorded()).toBeUndefined()

    await phone.tap('Allow')
    expect(phone.getRecorded()).toEqual([['start']])
  })

  it('never starts after Not now', async () => {
    const phone = await openHome('undecided')
    await phone.tapAgent()
    await phone.tapAgent()
    await phone.tap('Not now')

    expect(phone.getRecorded()).toBeUndefined()
    expect(phone.permission.state.value).toBe('off')
  })

  it('starts at once with the permission given', async () => {
    const phone = await openHome('allowed')
    await phone.tapAgent()
    await phone.tapAgent()

    expect(phone.findCard().exists()).toBe(false)
    expect(phone.getRecorded()).toEqual([['start']])
  })
})

describe('the line of the card about the microphone', () => {
  it('is shown for a dictation while the microphone permission is undecided', async () => {
    const phone = await openHome('undecided', {
      device: { isMicrophoneUndecided: () => Promise.resolve(true) },
    })
    await phone.tapAgent()
    await phone.tapAgent()

    expect(phone.findCard().text()).toContain(MICROPHONE_NOTE)
  })

  it('is absent for a dictation with a decided microphone permission', async () => {
    const phone = await openHome('undecided', {
      device: { isMicrophoneUndecided: () => Promise.resolve(false) },
    })
    await phone.tapAgent()
    await phone.tapAgent()

    expect(phone.findCard().exists()).toBe(true)
    expect(phone.findCard().text()).not.toContain(MICROPHONE_NOTE)
  })

  it('is absent for a message', async () => {
    const phone = await openHome('undecided', {
      device: { isMicrophoneUndecided: () => Promise.resolve(true) },
    })
    await phone.write()
    await phone.tapAgent()

    expect(phone.findCard().exists()).toBe(true)
    expect(phone.findCard().text()).not.toContain(MICROPHONE_NOTE)
  })
})

describe('a dictation refused while the AI services are off', () => {
  it('shows the card, and starts again after Allow without another tap', async () => {
    const phone = await openHome('off')
    await phone.home.setProps({ device: { ...DEVICE, refusedDictation: {} } })
    await flushPromises()
    expect(phone.findCard().exists()).toBe(true)
    expect(phone.home.emitted('record')).toBeUndefined()

    await phone.tap('Allow')
    expect(phone.home.emitted('record')).toEqual([['start']])
  })
})

describe('the card', () => {
  it('names the company of the chosen model', async () => {
    const phone = await openHome('undecided', {
      listModels: () =>
        Promise.resolve(
          asValue([
            {
              connectionId: 'test.compute.service/agent',
              value: 'test.compute.service/agent|anthropic/claude-haiku',
              title: 'Numen Compute · Claude Haiku',
            },
          ]),
        ),
    })
    await phone.write()
    await phone.tapAgent()

    expect(phone.findCard().findAll('dd').map((one) => one.text())).toEqual([
      'Anthropic via OpenRouter',
      'Perplexity',
      'This phone or Deepgram',
    ])
  })

  it('opens the page that names the companies', async () => {
    const phone = await openHome('undecided')
    await phone.write()
    await phone.tapAgent()
    await phone.tap('Privacy Policy')

    expect(phone.home.emitted('open-link')).toEqual([[POLICY_URL]])
    expect(phone.findCard().exists()).toBe(true)
  })
})
