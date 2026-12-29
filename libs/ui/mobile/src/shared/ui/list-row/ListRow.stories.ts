/** A row of a phone list: each kind, the mark of something not downloaded, and awkward titles. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { ARABIC, LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import ListRow from './ListRow.vue'
import type { RowKind } from './ListRow.types'

interface Knobs {
  title: string
  meta: string
  detail: string
  when: string
  kind: RowKind
  isAbsent: boolean
  onOpen?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/List row',
  component: ListRow,
  argTypes: {
    kind: { control: 'select', options: ['text', 'document', 'image', 'audio', 'other'] },
    isAbsent: { control: 'boolean' },
  },
  args: { title: 'Tomatoes', meta: 'Beds', detail: '', when: '', kind: 'text', isAbsent: false },
  render: (args) => ({
    components: { ListRow },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1.25rem; border-block-start: 1px solid var(--numen-rule)">
        <ListRow :title="args.title" :meta="args.meta" :detail="args.detail" :when="args.when" :kind="args.kind" :is-absent="args.isAbsent" absent-label="Not downloaded" @open="args.onOpen?.()" />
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

/** One line: the folder and the date are at the end of the row. */
export const WithADate: Story = { args: { meta: '', detail: 'Beds', when: '4 March' } }

/** A title and a folder far too long are cut, and the date is shown in full. */
export const FarTooLongWithADate: Story = {
  args: { title: LONG, meta: '', detail: LONG, when: '4 March 2025' },
}

/** Titles far too long, with nothing to break at, in Cyrillic and in Arabic: each stays on one line. */
export const AwkwardText: Story = {
  render: (args) => ({
    components: { ListRow },
    setup: () => ({ args, titles: [LONG, UNBREAKABLE, RUSSIAN, ARABIC] }),
    template: `
      <div style="padding: 1.25rem">
        <ListRow v-for="title in titles" :key="title" :title="title" :meta="args.meta" :kind="args.kind" />
      </div>
    `,
  }),
}

export const OpensOnATap: Story = {
  tags: ['behavior'],
  args: { onOpen: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: /Tomatoes/ }))
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
  },
}
