/**
 * The popover that edits the connection between two notes: one row per record, each with its
 * direction, its description and a button that removes it.
 *
 * The widths of the rows and the pixels the controls land on are the browser's answer.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import type { NoteConnection } from '@numen/plugin-sdk'
import PlexLinkInspectorPopover from './PlexLinkInspectorPopover.vue'
import { WORDS as words } from '../words'

const createNoteConnection = (more: Partial<NoteConnection>): NoteConnection => ({
  first: 'Harbour.md',
  second: 'Lighthouse.md',
  role: 'jump',
  type: '',
  firstSide: null,
  secondSide: null,
  ...more,
})

const createRequest = (connection: NoteConnection) => ({
  nodeA: { id: 'a', title: 'Harbour', path: 'Harbour.md' },
  nodeB: { id: 'b', title: 'Lighthouse', path: 'Lighthouse.md' },
  connection,
  at: { x: 300, y: 260 },
})

const meta = {
  title: 'Plugins/Plex Graph/Link inspector popover',
  component: PlexLinkInspectorPopover,
  parameters: { layout: 'fullscreen' },
  args: {
    request: createRequest(
      createNoteConnection({ firstSide: { label: 'guides ships in', marker: null, note: '' } }),
    ),
  },
} satisfies Meta<typeof PlexLinkInspectorPopover>

export default meta
type Story = StoryObj<typeof meta>

const getDirections = (canvasElement: HTMLElement) =>
  [...canvasElement.querySelectorAll('.plex-link-row__dir-btn')].map((button) =>
    button.getAttribute('data-direction'),
  )

/** One record without a marker: one row, no kind of link and no checkbox. */
export const NoDirection: Story = {}

/** The record of the first note, pointing at the second. */
export const Forward: Story = {
  args: {
    request: createRequest(
      createNoteConnection({ firstSide: { label: 'guides ships in', marker: 'arrow', note: '' } }),
    ),
  },
}

/** The record of the second note, pointing at the first. */
export const Backward: Story = {
  args: {
    request: createRequest(
      createNoteConnection({ secondSide: { label: 'shelters', marker: 'arrow', note: '' } }),
    ),
  },
}

/** A record each way: two rows with arrows, each with its own description. */
export const BothDirections: Story = {
  args: {
    request: createRequest(
      createNoteConnection({
        firstSide: { label: 'guides ships in', marker: 'arrow', note: '' },
        secondSide: { label: 'shelters', marker: 'arrow', note: '' },
      }),
    ),
  },
}

/** A record of each note without an arrow. */
export const TwoRecordsWithoutArrows: Story = {
  args: {
    request: createRequest(
      createNoteConnection({
        firstSide: { label: 'guides ships in', marker: null, note: '' },
        secondSide: { label: 'shelters', marker: null, note: '' },
      }),
    ),
  },
}

/** Adding the reverse direction gives a second row with an empty description. */
export const AddReverseDirection: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)

    await userEvent.click(
      canvas.getByRole('button', { name: new RegExp(words.addReverseDirection) }),
    )

    await expect(getDirections(canvasElement)).toStrictEqual(['forward', 'backward'])
    await expect(
      canvas.getAllByRole('textbox').map((field) => (field as HTMLInputElement).value),
    ).toStrictEqual(['guides ships in', ''])
  },
}

/** With the last record removed, the popover says the link goes and offers to add one. */
export const NoRecordLeft: Story = {
  args: { request: createRequest(createNoteConnection({})) },
}
