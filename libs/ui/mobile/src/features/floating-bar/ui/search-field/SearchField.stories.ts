/** The search that grows out of its button: closed, open, typed into, and closed again. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { LONG } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import SearchField from './SearchField.vue'

interface Knobs {
  isOpen: boolean
  query: string
  onQuery?: (query: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Search field',
  component: SearchField,
  args: { isOpen: false, query: '' },
  render: (args) => ({
    components: { SearchField },
    setup: () => ({ args, isOpen: ref(args.isOpen), query: ref(args.query) }),
    template: `
      <div style="padding: 2rem 1rem; background: linear-gradient(var(--numen-surface), var(--numen-edge))">
        <SearchField v-model="query" v-model:open="isOpen" label="Search" close-label="Close search"
          placeholder="Search the garden" rest-inset="calc(100% - var(--numen-float-size))"
          @update:model-value="args.onQuery?.($event)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Closed: the button alone. */
export const ASearchField: Story = {}

/** Open and empty. */
export const Open: Story = { args: { isOpen: true } }

/** Open with a query far too long for the field. */
export const FarTooLong: Story = { args: { isOpen: true, query: LONG } }

/** Open in the dark. */
export const Dark: Story = {
  globals: DARK,
  args: { isOpen: true },
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    const field = within(canvasElement).getByRole('searchbox')
    await waitFor(() => expect(field).toBeVisible())
  },
}

/** The button opens the field with focus in it; Escape closes it, empties it and gives focus back. */
export const OpensTypesAndCloses: Story = {
  args: { onQuery: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Search' }))
    const field = canvas.getByRole('searchbox')
    await waitFor(() => expect(field).toHaveFocus())
    await userEvent.type(field, 'peas')
    await expect(field).toHaveValue('peas')
    await expect(args.onQuery).toHaveBeenLastCalledWith('peas')
    await userEvent.keyboard('{Escape}')
    const button = canvas.getByRole('button', { name: 'Search' })
    await waitFor(() => expect(button).toHaveFocus())
    await expect(field).toHaveValue('')
  },
}

/** The Back button closes an open search. */
export const ClosesOnBack: Story = {
  args: { isOpen: true, query: 'peas' },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Close search' }))
    await expect(canvas.getByRole('button', { name: 'Search' })).toHaveAttribute(
      'aria-expanded',
      'false',
    )
  },
}
