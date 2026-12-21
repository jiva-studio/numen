/** A row that holds a value: it opens a page or a sheet that changes the value, or only shows it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG } from '@/shared/fixtures/prose'
import { SettingsGroup } from '../settings-group'
import ValueRow from './ValueRow.vue'

interface Knobs {
  title: string
  detail: string
  value: string
  isStatic: boolean
  isPage: boolean
  isMono: boolean
  onOpen?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Value row',
  component: ValueRow,
  args: {
    title: 'Watering',
    detail: '',
    value: 'Every day',
    isStatic: false,
    isPage: false,
    isMono: false,
    onOpen: fn(),
  },
  render: (args) => ({
    components: { ValueRow },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <ValueRow :title="args.title" :detail="args.detail" :value="args.value" :is-static="args.isStatic"
          :is-page="args.isPage" :is-mono="args.isMono" @open="args.onOpen?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap on the row asks to open what changes its value. */
export const OpensItsValue: Story = {
  play: async ({ args, canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: /Watering/ }))
    await expect(args.onOpen).toHaveBeenCalledOnce()
  },
}

/** A row that opens a page ends in a chevron; one that opens a sheet or acts in place has none. */
export const OpensAPage: Story = {
  args: { isPage: true },
  play: async ({ args, canvasElement }) => {
    const row = within(canvasElement).getByRole('button', { name: /Watering/ })
    await expect(row.querySelector('svg')).toBeVisible()
    await userEvent.click(row)
    await expect(args.onOpen).toHaveBeenCalledOnce()
  },
}

/** A code that is only shown: no button, the value in a fixed-width face. */
export const ShownOnly: Story = {
  args: { title: 'Seed code', detail: 'The same on every shed', value: '3A1F … 9B47', isStatic: true, isMono: true },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).queryByRole('button')).toBeNull()
  },
}

/** A value far too long is cut, and the name keeps its room. */
export const FarTooLong: Story = { args: { value: LONG } }

/** In a group where one row opens a page, only that row draws a chevron, and the values of the others keep its room. */
export const AlignsTheValues: Story = {
  render: () => ({
    components: { SettingsGroup, ValueRow },
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <SettingsGroup title="Seeds">
          <ValueRow title="Beans" value="€4" is-static />
          <ValueRow title="Peas" value="€3" />
          <ValueRow title="More seeds" value="€9" is-page />
        </SettingsGroup>
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('button', { name: /More seeds/ }).querySelector('svg')).toBeVisible()
    await expect(canvas.getByRole('button', { name: /Peas/ }).querySelector('svg')).not.toBeVisible()
  },
}
