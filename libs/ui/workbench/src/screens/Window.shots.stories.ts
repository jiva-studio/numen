/**
 * The whole window at rest: the files, the notes, a scanned book and the agent
 * in the panes they were divided into.
 *
 * Nothing here moves and nothing here waits. It is the screen a picture of the
 * product is taken from, so every piece is drawn in the state it settles in.
 */
import { isBefore } from '@numen/ui/testing'
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor, within } from 'storybook/test'
import { WorkspaceLayout, branch, createPane } from '@/features/workspace'
import { AGENT, BOOK, FILES, FILE_COMMANDS, NOTE, OTHER_NOTE, drawWindow } from './fixtures/window'

const meta: Meta = {
  title: 'Screenshots/Desktop/Manual/Window',
  component: WorkspaceLayout,
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

const getPane = (canvas: HTMLElement, id: string): HTMLElement => {
  const element = canvas.querySelector<HTMLElement>(`[data-workspace-pane="${id}"]`)
  if (!element) throw new Error(`no pane ${id}`)
  return element
}

/** The files beside two notes, one above the other. */
export const Writing: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'window', app: 'docs' },
      { name: 'writing', app: 'docs' },
      { name: 'theme-dracula', app: 'docs', preset: 'dracula' },
      { name: 'theme-solarized', app: 'docs', preset: 'solarized' },
      { name: 'window-editor', app: 'landing' },
    ],
  },
  render: () =>
    drawWindow({
      workspace: () => ({
        root: branch(
          'root',
          [
            createPane('main', [FILES]),
            // A branch inside a horizontal one is drawn the other way, so the
            // two notes stand one above the other.
            branch(
              'beside',
              [
                createPane('upper', [NOTE, BOOK], NOTE),
                createPane('lower', [OTHER_NOTE], OTHER_NOTE),
              ],
              [0.5, 0.5],
            ),
          ],
          [0.52, 0.48],
        ),
        axis: 'horizontal',
        focus: 'upper',
      }),
    }),
  play: async ({ canvasElement }) => {
    // Writing needs a place to type: the note in the pane is text that accepts a
    // caret.
    const note = await waitFor(() => within(canvasElement).getByRole('textbox', { name: 'Note' }))
    await expect(note).not.toHaveAttribute('readonly')
  },
}

/** The palette, over everything the window holds. */
export const Searching: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'searching', app: 'docs' },
      { name: 'window-search', app: 'landing' },
    ],
  },
  render: () =>
    drawWindow({
      workspace: () => ({
        root: branch(
          'root',
          [createPane('main', [FILES]), createPane('middle', [NOTE, BOOK], NOTE)],
          [0.46, 0.54],
        ),
        axis: 'horizontal',
        focus: 'middle',
      }),
      panel: 'search',
    }),
  play: async () => {
    // Searching means something to search with: the field carries what was
    // typed, and what it found is on offer under it.
    await waitFor(async () => {
      const field = document.body.querySelector<HTMLInputElement>('[data-palette="field"]')
      await expect(field?.value).toBe('entrop')
      await expect(
        document.body.querySelectorAll('[data-palette="list"] [role="option"]').length,
      ).toBeGreaterThan(0)
    })
  },
}

/** The commands, in the three groups they are drawn in. */
export const Commanding: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'commands', app: 'docs' }],
  },
  render: () =>
    drawWindow({
      workspace: () => ({
        root: branch(
          'root',
          [createPane('main', [FILES]), createPane('middle', [NOTE, BOOK], NOTE)],
          [0.46, 0.54],
        ),
        axis: 'horizontal',
        focus: 'middle',
      }),
      panel: 'commands',
    }),
  play: async () => {
    // Commanding means the commands are there to be run, in the three groups
    // the window sorts them into.
    await waitFor(async () => {
      const groups = [...document.body.querySelectorAll('[data-palette="title"]')]
      await expect(groups.map((group) => group.textContent?.trim())).toEqual([
        'Note',
        'General',
        'Vault',
      ])
    })
  },
}

/** The agent next to the note it is being queried about. */
export const Asking: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'asking', app: 'docs' },
      { name: 'window-agent', app: 'landing' },
    ],
  },
  render: () =>
    drawWindow({
      workspace: () => ({
        root: branch(
          'root',
          [
            createPane('source', [BOOK], BOOK),
            createPane('middle', [NOTE], NOTE),
            createPane('aside', [AGENT]),
          ],
          [0.4, 0.3, 0.3],
        ),
        axis: 'horizontal',
        focus: 'aside',
      }),
    }),
  play: async ({ canvasElement }) => {
    const source = getPane(canvasElement, 'source')
    const note = getPane(canvasElement, 'middle')
    const aside = getPane(canvasElement, 'aside')

    // The three stand in the order they were divided in, the agent last.
    await expect(isBefore(source, note, 'horizontal')).toBe(true)
    await expect(isBefore(note, aside, 'horizontal')).toBe(true)

    // The aside holds the agent's pane, which the views-agent-chat plugin draws.
    within(aside).getByRole('region', { name: 'Agent' })
  },
}

/**
 * The commands over a scanned book beside the files, offering to read its pages
 * with the plugin that recognises text.
 */
export const Recognising: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'recognise', app: 'docs' },
      { name: 'window-ocr', app: 'landing' },
    ],
  },
  render: () =>
    drawWindow({
      workspace: () => ({
        root: branch(
          'root',
          [createPane('aside', [FILES]), createPane('main', [BOOK, NOTE], BOOK)],
          [0.26, 0.74],
        ),
        axis: 'horizontal',
        focus: 'main',
      }),
      panel: 'commands',
      commands: FILE_COMMANDS,
    }),
  play: async () => {
    // The file in front is a scan, so the commands open on what can be made of
    // it, before the window's own and the vault's.
    await waitFor(async () => {
      const groups = [...document.body.querySelectorAll('[data-palette="title"]')]
      await expect(groups.map((group) => group.textContent?.trim())).toEqual([
        'File',
        'General',
        'Vault',
      ])
      await expect(
        within(document.body).getByText('Recognise the text with Document OCR'),
      ).toBeVisible()
    })
  },
}

/** The folders of the vault, with rows chosen across two of them. */
export const Filing: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'files', app: 'docs' },
      { name: 'window-files', app: 'landing' },
    ],
  },
  render: () =>
    drawWindow({
      workspace: () => ({
        root: branch(
          'root',
          [
            createPane('main', [FILES]),
            // A branch inside a horizontal one is drawn the other way, so the
            branch(
              'middle',
              [createPane('map', [OTHER_NOTE]), createPane('note', [NOTE, BOOK], NOTE)],
              [0.52, 0.48],
            ),
            createPane('aside', [AGENT]),
          ],
          [0.22, 0.5, 0.28],
        ),
        axis: 'horizontal',
        focus: 'map',
      }),
      selected: ['entropy', 'landauer'],
    }),
  play: async ({ canvasElement }) => {
    const tree = within(canvasElement).getByRole('tree', {
      name: 'Vault files',
    })
    const rows = within(tree).getAllByRole('treeitem')
    const selected = rows.filter((row) => row.getAttribute('aria-selected') === 'true')

    // The selection relies on two rows, and they are held in different
    // folders, which is the case a single run of rows would not cover.
    await expect(selected.map((row) => row.textContent?.trim())).toEqual([
      'Entropy.md',
      "Landauer's principle.md",
    ])
    const folders = rows.filter((row) => within(row).queryByText(/^(Physics|Computation)$/))
    await expect(folders).toHaveLength(2)
    for (const [at, folder] of folders.entries()) {
      await expect(rows.indexOf(folder)).toBeLessThan(rows.indexOf(selected[at]!))
    }
  },
}
