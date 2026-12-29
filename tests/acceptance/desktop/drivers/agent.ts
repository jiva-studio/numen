/** The person at the composer of the agent: the message and the Send and Stop buttons. */
import { expect, type Locator } from 'playwright/test'
import type { Scenario } from './scenario.js'

const COMPOSER = 'Ask about the vault'
/** The stand-in model answers within this time once it is not held. */
const ANSWER_LIMIT_MS = 20_000
/** A real model answers within this time. */
const LIVE_ANSWER_LIMIT_MS = 120_000
/** An agent program lists its models within this time, the start of its plugin included. */
const LISTING_LIMIT_MS = 15_000
/** The choice that leaves the model to the agent program. */
const DEFAULT_MODEL = 'Default model'
/** What the agent says in place of an answer. */
const NON_ANSWERS = ['The agent returned no answer.', 'Choose a model.']

export class AgentDriver {
  constructor(private readonly scenario: Scenario) {}

  private getField(): Locator {
    return this.scenario.page.getByRole('textbox', { name: COMPOSER }).first()
  }

  private getSend(): Locator {
    return this.scenario.page.getByRole('button', { name: 'Send' }).first()
  }

  private getStop(): Locator {
    return this.scenario.page.getByRole('button', { name: 'Stop the agent' }).first()
  }

  async send(message: string): Promise<void> {
    const field = this.getField()
    await expect(field, 'the composer of the agent is not shown: open the Agent tab first').toBeVisible()
    await field.fill(message)
    await expect(this.getSend()).toBeEnabled()
    await this.getSend().click()
  }

  /**
   * The list the person chooses a model from has each agent, its default model and the models of the table, in this order
   * and no other: a plugin whose program does not answer lists models of its own.
   */
  async expectModels(offered: readonly { agent: string; model: string }[]): Promise<void> {
    const { page } = this.scenario
    const picker = page.locator('.model-selector__pill').first()
    await expect(picker, 'the composer of the agent is not shown: open the Agent tab first').toBeEnabled({ timeout: LISTING_LIMIT_MS })
    await picker.click()
    const list = page.getByRole('listbox', { name: 'Model', exact: true })
    await expect(list).toBeVisible()
    const wanted = [...new Set(offered.map((one) => one.agent))].flatMap((agent) => [
      agent,
      DEFAULT_MODEL,
      ...offered.filter((one) => one.agent === agent).map((one) => one.model),
    ])
    await expect(list.locator('.searchable-list__heading, .searchable-list__text')).toHaveText(wanted, { timeout: LISTING_LIMIT_MS })
    await page.keyboard.press('Escape')
    await expect(list).toHaveCount(0)
  }

  async stop(): Promise<void> {
    await expect(this.getStop(), 'the agent is not working, so there is nothing to stop').toBeEnabled({ timeout: ANSWER_LIMIT_MS })
    await this.getStop().click()
    await expect(this.scenario.page.getByRole('button', { name: 'Stop the agent' })).toHaveCount(0)
  }

  async expectEmpty(): Promise<void> {
    await expect(this.getField()).toHaveValue('')
  }

  async expectCannotSend(): Promise<void> {
    await expect(this.getSend()).toBeDisabled()
  }

  async expectText(text: string): Promise<void> {
    await expect(this.getField()).toHaveValue(text)
  }

  /** The thread has a settled answer with words; a turn that failed or says the agent has nothing to answer with ends the wait at once. */
  async expectAnswered(): Promise<void> {
    const turns = this.scenario.page.locator('[data-voice="response"]')
    const failed = turns.and(this.scenario.page.locator('[data-state="failed"]'))
    const going = turns.and(this.scenario.page.locator(':not([data-state="settled"]):not([data-state="failed"])'))
    const readOutcome = async (): Promise<{ isDone: boolean; text: string }> => {
      if ((await failed.count()) > 0) return { isDone: true, text: `the agent failed: ${(await failed.first().innerText()).trim()}` }
      if ((await going.count()) > 0) return { isDone: false, text: 'the agent is still answering' }
      const texts = (await turns.allInnerTexts()).map((one) => one.trim())
      const nothing = texts.find((one) => NON_ANSWERS.includes(one))
      if (nothing !== undefined) return { isDone: true, text: `the agent replied "${nothing}" in place of an answer` }
      const hasAnswer = texts.some((one) => one !== '')
      return { isDone: hasAnswer, text: hasAnswer ? '' : 'the agent has not answered yet' }
    }
    let outcome = { isDone: false, text: '' }
    await expect
      .poll(
        async () => {
          outcome = await readOutcome()
          return outcome.isDone
        },
        { timeout: LIVE_ANSWER_LIMIT_MS, message: 'the agent has not answered' },
      )
      .toBe(true)
    expect(outcome.text, 'the agent has not answered').toBe('')
  }
}
