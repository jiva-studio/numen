/** What every story of the settings shares: the knobs, the phone kept in memory each story starts with, the screen. */
import type { Meta } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getPointerPosition } from '@numen/ui/testing'
import { SettingsScreen } from '@/pages/settings'
import { createSettingsPages } from './pages'
import { createSettingsPhone, type PhoneSetup } from './phone'
import { createStoryThemes } from './storyThemes'

/** What a story sets: the phone it starts with and the pages opened, the first page when none is named. */
export interface SettingsKnobs {
  setup: PhoneSetup
  start: readonly string[]
}

/** Everything of the meta of a story file of the settings but its title. */
export const SETTINGS_STORY: Omit<Meta<SettingsKnobs>, 'title'> = {
  component: SettingsScreen,
  parameters: { layout: 'fullscreen' },
  args: { setup: {}, start: [] },
  loaders: [
    ({ args }) =>
      Promise.resolve({ phone: createSettingsPhone({ themes: createStoryThemes(), ...args.setup }) }),
  ],
  render: (args, { loaded }) => ({
    components: { SettingsScreen },
    setup: () => ({
      phone: loaded['phone'] as ReturnType<typeof createSettingsPhone>,
      stack: createSettingsPages(args.start),
    }),
    template: `
      <div style="block-size: 100dvh">
        <SettingsScreen :apis="phone.apis" :stack="stack" />
      </div>
    `,
  }),
}

export const getCanvas = (canvasElement: HTMLElement) => within(canvasElement)

function isUnderFinger(element: HTMLElement): boolean {
  const { clientX, clientY } = getPointerPosition(element)
  return element.contains(document.elementFromPoint(clientX, clientY))
}

/** Chooses an option of the open sheet once a finger can reach it: the sheet has slid in and nothing cuts it off. */
export const chooseInSheet = async (name: string) => {
  const option = await within(document.body).findByRole('button', { name })
  await waitFor(() => expect(isUnderFinger(option)).toBe(true))
  await userEvent.click(option)
}
