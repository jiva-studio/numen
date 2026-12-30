/**
 * The question for the permission to send data to AI companies on the home screen, over a Numen Compute in memory that
 * keeps the answer. What reaches the agent is what the screen asks it.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { asValue } from '@numen/result'
import type { AiPermissionState } from '@/entities/ai-permission'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { POLICY_URL } from '@/testing/aiPermission'
import { NO_PLUGINS, agent, createStoryPhone } from '@/testing/home'
import HomeScreen from './HomeScreen.vue'

const QUESTION = 'What do I plant in March?'
const DEVICE = {
  timer: { start: () => 0, stop: () => undefined },
  keyboard: { getInset: () => 0, watch: () => () => undefined },
  storage: createMemoryStorage(),
}

async function openHome(state: AiPermissionState, listModels = agent.listModels) {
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
      device: DEVICE,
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

describe('a dictation refused without the permission', () => {
  it('shows the card, and starts again after Allow without another tap', async () => {
    const phone = await openHome('undecided')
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
    const phone = await openHome('undecided', () =>
      Promise.resolve(
        asValue([
          {
            connectionId: 'test.compute.service/agent',
            value: 'test.compute.service/agent|anthropic/claude-haiku',
            title: 'Numen Compute · Claude Haiku',
          },
        ]),
      ),
    )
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
