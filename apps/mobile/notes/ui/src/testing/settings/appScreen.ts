/** The settings in the whole application, opened and read as a person does on the phone. */
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { ValueRow } from '@numen/mobile-ui'

function getButton(name: string | RegExp): HTMLButtonElement {
  const buttons = [...document.querySelectorAll<HTMLButtonElement>('button')]
  const found = buttons.reverse().find((button) => {
    const text = button.getAttribute('aria-label') ?? button.textContent.trim()
    return typeof name === 'string' ? text === name : name.test(text)
  })
  if (!found) throw new Error(`no button ${String(name)}`)
  return found
}

/** Taps the button of the name, the last one drawn: a sheet lies over the page. */
export async function tap(name: string | RegExp): Promise<void> {
  getButton(name).click()
  await flushPromises()
}

export const tapTestId = async (testId: string): Promise<void> => {
  const found = document.querySelector<HTMLElement>(`[data-testid="${testId}"]`)
  if (!found) throw new Error(`no ${testId}`)
  found.click()
  await flushPromises()
}

/** Opens the settings from the list of vaults, and a section of them when it is named. */
export async function openSettings(section?: string): Promise<void> {
  await tap(/, switch vault$/)
  await tapTestId('open-settings')
  if (section !== undefined) await tapTestId(`settings-${section}`)
}

/** Goes back from a section to the first page, and from there out of the settings. */
export async function closeSettings(app: VueWrapper): Promise<void> {
  for (let page = 0; page < 3 && app.find('[data-testid="settings-screen"]').exists(); page++) {
    await tap('Back')
  }
}

const TITLES = {
  account: 'Identity',
  subscription: 'Subscription',
  vaults: 'Vaults',
  appearance: 'Appearance',
  dictation: 'Dictation',
  sync: 'Sync',
  plex: 'Plex',
  search: 'Semantic search',
  agent: 'Numen Agent',
} as const

export type SectionId = keyof typeof TITLES

export const SECTION_IDS = Object.keys(TITLES)

const findRows = (app: VueWrapper) => app.findAll('button[data-testid^="settings-"]')

const getSectionId = (testId: string | undefined): string => (testId ?? '').replace('settings-', '')

/** The sections on the first page, in their order. */
export const listSections = (app: VueWrapper): string[] =>
  findRows(app).map((row) => getSectionId(row.attributes('data-testid')))

/** The rows of the first page themselves, to tell a row that stays from one drawn anew. */
export const listRowElements = (app: VueWrapper): Element[] =>
  findRows(app).map((row) => row.element)

/** What a section says beside its name; empty when its row stands without it. */
export const readLine = (app: VueWrapper, id: SectionId): string =>
  app.get(`[data-testid="settings-${id}"]`).text().replace(TITLES[id], '').trim()

/** The plan the subscription page names as the current one; empty while it names none. */
export const readPlan = (app: VueWrapper): string =>
  app
    .findAllComponents(ValueRow)
    .find((row) => row.props('title') === 'Plan')
    ?.props('value') ?? ''
