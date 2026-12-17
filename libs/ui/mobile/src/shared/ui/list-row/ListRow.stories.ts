/** A row of a phone list: each kind, the mark of something not downloaded, and awkward titles. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { ARABIC, LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import ListRow from './ListRow.vue'
import type { RowKind } from './ListRow.types'

interface Knobs {
  title: string
  meta: string
  kind: RowKind
  isAbsent: boolean
  onOpen?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/List row',
  component: ListRow,
  argTypes: {
    kind: { control: 'select', options: ['text', 'document', 'image', 'audio', 'other'] },
    isAbsent: { control: 'boolean' },
  },
  args: { title: 'Tomatoes', meta: 'Beds', kind: 'text', isAbsent: false },
  render: (args) => ({
    components: { ListRow },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1.25rem; border-block-start: 1px solid var(--numen-rule)">
        <ListRow :title="args.title" :meta="args.meta" :kind="args.kind" :is-absent="args.isAbsent" absent-label="Not downloaded" @open="args.onOpen?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A text with its folder under it. */
export const AListRow: Story = {}

/** A document that is not on the phone yet. */
export const NotDownloaded: Story = {
  args: {
    title: 'seed-catalog.pdf',
    meta: 'Plans · PDF · not downloaded',
    kind: 'document',
    isAbsent: true,
  },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByRole('img', { name: 'Not downloaded' })).toBeVisible()
  },
}

/** A picture. */
export const Image: Story = {
  args: { title: 'south-bed.jpg', meta: 'Beds · IMAGE', kind: 'image' },
}

/** A recording. */
export const Audio: Story = {
  args: { title: 'grandma-sauce.m4a', meta: 'Kitchen · AUDIO', kind: 'audio', isAbsent: true },
}

/** No quieter line. */
export const NoMeta: Story = { args: { meta: '' } }

/** A title far too long is cut at the end of the line. */
export const FarTooLong: Story = { args: { title: LONG } }

/** A title with nowhere to break is cut as well. */
export const Unbroken: Story = { args: { title: UNBREAKABLE, kind: 'document' } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { title: RUSSIAN } }

/** Arabic, right to left. */
export const RightToLeft: Story = { args: { title: ARABIC } }

/** The row in the dark. */
export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('button', { name: /Tomatoes/ })).toBeVisible()
  },
}

/** A tap on the row opens it. */
export const OpensOnATap: Story = {
  args: { onOpen: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: /Tomatoes/ }))
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
  },
}
