/**
 * A row of full screens and the switch between them: the screen leaving
 * shrinks, both slide, the one arriving grows. Swipe across, or use the
 * buttons on each screen.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import { SCREENS } from '../fixtures/screens'
import ScreenSwitch from './ScreenSwitch.vue'

interface Knobs {
  current: string
  isSwipeable: boolean
  onChange?: (id: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Screen switch',
  component: ScreenSwitch,
  argTypes: { isSwipeable: { control: 'boolean' } },
  args: { current: 'map', isSwipeable: true },
  render: (args) => ({
    components: { ScreenSwitch },
    setup: () => {
      const current = ref(args.current)
      const go = (id: string) => {
        current.value = id
        args.onChange?.(id)
      }
      return { args, current, go, screens: SCREENS }
    },
    template: `
      <div style="block-size: 100vh">
        <ScreenSwitch :model-value="current" :screens="screens" :is-swipeable="args.isSwipeable" @update:model-value="go">
          <template v-for="(screen, index) in screens" #[screen.id] :key="screen.id">
            <div style="padding: 4rem 1.25rem; font-size: var(--numen-phone-text)">
              <h1 style="margin: 0 0 1.5rem; font-size: var(--numen-phone-title)">{{ screen.label }}</h1>
              <button v-if="index > 0" type="button" @click="go(screens[index - 1].id)">To {{ screens[index - 1].label }}</button>
              <button v-if="index < screens.length - 1" type="button" @click="go(screens[index + 1].id)">To {{ screens[index + 1].label }}</button>
            </div>
          </template>
        </ScreenSwitch>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** The first screen in force. */
export const AScreenSwitch: Story = {}

/** The middle screen in force. */
export const InTheMiddle: Story = { args: { current: 'list' } }

/** The switch in the dark. */
export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('heading', { name: 'Map' })).toBeVisible()
  },
}

/** A button on a screen moves the row, and the screen it reaches is the one in reach. */
export const MovesToAnotherScreen: Story = {
  args: { onChange: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'To List' }))
    await expect(args.onChange).toHaveBeenCalledWith('list')
    await waitFor(() => expect(canvas.getByRole('heading', { name: 'List' })).toBeVisible())
    await expect(canvas.queryByRole('heading', { name: 'Map' })).toBeNull()
  },
}

/** A swipe to the left goes to the next screen. */
export const SwipesToTheNext: Story = {
  args: { onChange: fn() },
  play: async ({ canvasElement, args }) => {
    const heading = within(canvasElement).getByRole('heading', { name: 'Map' })
    await userEvent.pointer([
      { keys: '[MouseLeft>]', target: heading, coords: { clientX: 300, clientY: 100 } },
      { target: heading, coords: { clientX: 150, clientY: 105 } },
      { keys: '[/MouseLeft]', target: heading, coords: { clientX: 150, clientY: 105 } },
    ])
    await expect(args.onChange).toHaveBeenCalledWith('list')
  },
}
