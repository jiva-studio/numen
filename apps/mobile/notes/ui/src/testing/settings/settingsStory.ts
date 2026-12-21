/** What every story of the settings shares: the knobs, the phone held in memory each story starts with, the screen. */
import type { Meta } from '@storybook/vue3-vite'
import { fn, within } from 'storybook/test'
import { SettingsScreen } from '@/pages/settings'
import { createSettingsPhone, type PhoneSetup } from './phone'
import { createStoryThemes } from './storyThemes'

/** What a story sets: the phone it starts with and the pages open over the first one. */
export interface SettingsKnobs {
  setup: PhoneSetup
  start: readonly string[]
  onClose: () => void
}

/** Everything of the meta of a story file of the settings but its title. */
export const SETTINGS_STORY: Omit<Meta<SettingsKnobs>, 'title'> = {
  component: SettingsScreen,
  parameters: { layout: 'fullscreen' },
  args: { setup: {}, start: [], onClose: fn() },
  loaders: [async ({ args }) => ({ phone: await createSettingsPhone({ themes: createStoryThemes(), ...args.setup }) })],
  render: (args, { loaded }) => ({
    components: { SettingsScreen },
    setup: () => ({ args, phone: loaded['phone'] as Awaited<ReturnType<typeof createSettingsPhone>> }),
    template: `
      <div style="block-size: 100dvh">
        <SettingsScreen :apis="phone.apis" :start="args.start" @close="args.onClose" />
      </div>
    `,
  }),
}

export const getCanvas = (canvasElement: HTMLElement) => within(canvasElement)
