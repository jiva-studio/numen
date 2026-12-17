/** An avatar holding an initial: each of the eight hues, both sizes, and the outlined one. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import InitialAvatar from './InitialAvatar.vue'
import type { AvatarSize, Hue } from './InitialAvatar.types'

interface Knobs {
  initial: string
  hue: Hue
  size: AvatarSize
  isOutlined: boolean
}

const HUES: readonly Hue[] = [1, 2, 3, 4, 5, 6, 7, 8]

const meta: Meta<Knobs> = {
  title: 'Phone/Initial avatar',
  component: InitialAvatar,
  argTypes: {
    hue: { control: 'select', options: HUES },
    size: { control: 'inline-radio', options: ['bar', 'row'] },
    isOutlined: { control: 'boolean' },
  },
  args: { initial: 'G', hue: 4, size: 'bar', isOutlined: false },
  render: (args) => ({
    components: { InitialAvatar },
    setup: () => ({ args }),
    template: `<div style="padding: 2rem"><InitialAvatar v-bind="args" /></div>`,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** An initial on a hue, as in a floating bar. */
export const AnInitialAvatar: Story = {}

/** The smaller size of a row in a list. */
export const InARow: Story = { args: { size: 'row' } }

/** Outlined, for something not here yet. */
export const Outlined: Story = { args: { isOutlined: true, initial: 'R' } }

/** A letter of another script. */
export const OtherScripts: Story = { args: { initial: 'Ж' } }

/** Every hue side by side, in the dark. */
export const EveryHueInTheDark: Story = {
  globals: DARK,
  render: () => ({
    components: { InitialAvatar },
    setup: () => ({ hues: HUES }),
    template: `<div style="display: flex; gap: 0.5rem; padding: 2rem"><InitialAvatar v-for="hue in hues" :key="hue" :initial="String(hue)" :hue="hue" /></div>`,
  }),
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByText('8')).toBeVisible()
  },
}
