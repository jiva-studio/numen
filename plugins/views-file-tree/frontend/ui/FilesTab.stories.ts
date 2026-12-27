/**
 * The tree of a vault, rendered.
 *
 * These stories check what only a browser can measure: the indentation of a
 * row inside a folder relative to the folder, and the position of the row menu.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor } from 'storybook/test'
import FilesTab from './FilesTab.vue'
import {
  createFilesTab,
  getMenuItem,
  LINKS,
  openMenuOn,
  PLAIN,
  getRows,
  TEMPLATES,
  type Room,
} from '../fixtures/filesTab'

const meta: Meta = {
  title: 'Plugins/File Tree Explorer/Tab',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

const room =
  (open: readonly string[] = [], given: Room = PLAIN) =>
  () => ({
    components: { FilesTab },
    setup: () => ({ state: createFilesTab(open, given) }),
    template: `<div class="numen h-screen bg-surface" style="inline-size: 20rem"><FilesTab :state="state" /></div>`,
  })

const getRowNames = (canvas: HTMLElement) => getRows(canvas).map((row) => row.textContent?.trim())

/** Every folder of the vault closed. */
export const TheVault: Story = {
  render: room(),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(4))
    await expect(getRowNames(canvasElement)).toEqual([
      'physics',
      'Entropy.md',
      'Boltzmann 1877.pdf',
      'Cover.png',
    ])

    // Each row shows an icon for its entry type next to the name.
    for (const row of getRows(canvasElement)) {
      const icon = row.querySelector('svg')
      await expect(icon).not.toBeNull()
    }
  },
}

/** A folder open, with its contents set in under it. */
export const AFolderOpened: Story = {
  render: room(['physics']),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(5))
    await expect(getRowNames(canvasElement)[1]).toBe('Kelvin.md')

    // What a folder holds is drawn inside it, one level deeper.
    const [holder, target] = getRows(canvasElement)
    await expect(Number(target!.getAttribute('aria-level'))).toBe(
      Number(holder!.getAttribute('aria-level')) + 1,
    )
  },
}

/** The context menu of a row, which lists the actions available for that row. */
export const TheMenuOnARow: Story = {
  render: room(),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(4))

    const note = getRows(canvasElement)[1] as HTMLElement
    await userEvent.click(note)
    await userEvent.pointer({ target: note, keys: '[MouseRight]' })

    const getMenuItems = () => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')]
    await waitFor(() => expect(getMenuItems().length).toBeGreaterThan(0))
    const transcriptText = getMenuItems().map((one) => one.textContent?.trim())
    await expect(transcriptText).toContain('Rename')
    await expect(transcriptText).toContain('Move to trash')

    await expect(document.body.querySelector('[role="menu"]')).toBeVisible()
  },
}

/** The templates of the vault offered under New on a folder. */
export const TemplatesUnderNew: Story = {
  render: room([], TEMPLATES),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(3))
    const garden = getRows(canvasElement)[0] as HTMLElement
    await openMenuOn(garden)
    await userEvent.click(await getMenuItem('New'))
    await userEvent.click(await getMenuItem('New note from template'))
    await expect(await getMenuItem('Planting plan')).toBeVisible()
  },
}

/** The media of a link note offered to download from its row. */
export const MediaOfALink: Story = {
  render: room([], LINKS),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(3))
    const link = getRows(canvasElement)[1] as HTMLElement
    await userEvent.click(link)
    await openMenuOn(link)
    await userEvent.click(await getMenuItem('Download media'))
    await expect(await getMenuItem('Audio only')).toBeVisible()
  },
}
