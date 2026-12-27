/** The pictures of the file tree in the window, with the row menus the Templates and Media Importer plugins add to. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import type { Component } from 'vue'
import { AudioLines, Book, FileText, Folder, FolderOpen } from '@lucide/vue'
import {
  createFilesTab,
  buildFile,
  buildFolder,
  FROM_TEMPLATE,
  getMenuItem,
  LINKS,
  openMenuOn,
  PLAIN,
  getRows,
  TEMPLATES,
  type Room,
} from '../fixtures/filesTab'
import { ROOT } from '../model/useFileTree'
import type { Entry } from '../types'
import FilesTab from './FilesTab.vue'

const meta: Meta = {
  title: 'Screenshots/Desktop/Plugins/File Tree Explorer',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

const pane = (open: readonly string[], given: Room) => () => ({
  components: { FilesTab },
  setup: () => ({ state: createFilesTab(open, given) }),
  template: '<div class="numen h-full bg-surface"><FilesTab :state="state" /></div>',
})

const PHYSICS_ROOT: readonly Entry[] = [
  buildFolder('Physics'),
  buildFolder('Computation'),
  buildFolder('Reading'),
  buildFolder('Lectures'),
  buildFolder('Templates'),
  buildFile('Inbox.md'),
  buildFile('Reading list.md'),
]

/** A vault of physics notes, the papers they cite and the lectures they come from. */
const PHYSICS: Record<string, readonly Entry[]> = {
  [ROOT]: PHYSICS_ROOT,
  Physics: [
    buildFile('Physics/Entropy.md'),
    buildFile('Physics/Entropy of mixing.md'),
    buildFile('Physics/Free energy.md'),
    buildFile("Physics/Maxwell's demon.md"),
    buildFile('Physics/The second law.md'),
  ],
  Computation: [
    buildFile("Computation/Landauer's principle.md"),
    buildFile('Computation/Shannon entropy.md'),
  ],
  Reading: [
    buildFile('Reading/Boltzmann 1877.pdf', { isNote: false }),
    buildFile('Reading/On Heat and Order.epub', { isNote: false }),
    buildFile('Reading/Shannon 1948.pdf', { isNote: false }),
  ],
  Lectures: [
    buildFile('Lectures/Lecture 4.mp3', { isNote: false }),
    buildFile('Lectures/Lecture 5.mp3', { isNote: false }),
  ],
}

const getPhysicsIcon = (entry: Entry | null, isOpen: boolean): Component => {
  if (entry?.isFolder) return isOpen ? FolderOpen : Folder
  if (/\.(pdf|epub)$/.test(entry?.name ?? '')) return Book
  if (entry?.name.endsWith('.mp3')) return AudioLines
  return FileText
}

/** The tree of the vault in the window, three folders open and a note chosen. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'files', notePath: 'Physics/Entropy of mixing.md' },
    screenshot: [{ name: 'files' }],
  },
  render: pane(['Physics', 'Computation', 'Reading'], {
    ...PLAIN,
    vault: PHYSICS,
    getEntryIcon: getPhysicsIcon,
  }),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(17))
    await userEvent.click(
      within(canvasElement).getByRole('treeitem', { name: /^Entropy of mixing\.md/ }),
    )
  },
}

/** The vault with a folder of templates, and the New menu the Templates plugin adds to. */
const PHYSICS_TEMPLATES: Room = {
  ...TEMPLATES,
  vault: PHYSICS,
  getEntryIcon: getPhysicsIcon,
  items: {
    [FROM_TEMPLATE.command]: [
      { id: 'Templates/Derivation.md', title: 'Derivation' },
      { id: 'Templates/Lecture notes.md', title: 'Lecture notes' },
      { id: 'Templates/Paper summary.md', title: 'Paper summary' },
    ],
  },
}

/** The templates of the vault offered under New on a folder of the tree in the window. */
export const TemplatesInTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'files', notePath: 'Templates/Lecture notes.md' },
    screenshot: [{ name: 'new-from-template', plugin: 'tools-templates' }],
  },
  render: pane(['Physics'], PHYSICS_TEMPLATES),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(12))
    await openMenuOn(getRows(canvasElement)[0] as HTMLElement)
    await userEvent.click(await getMenuItem('New'))
    await userEvent.click(await getMenuItem('New note from template'))
    await expect(await getMenuItem('Paper summary')).toBeVisible()
  },
}

/** A vault with a link note to a recorded talk, and the row menu the Media Importer plugin adds to. */
const PHYSICS_LINKS: Room = {
  ...LINKS,
  getEntryIcon: getPhysicsIcon,
  vault: {
    ...PHYSICS,
    [ROOT]: [
      ...PHYSICS_ROOT.slice(0, 4),
      buildFile('Information is physical.md', { type: 'link' }),
      ...PHYSICS_ROOT.slice(5),
    ],
  },
}

/** The media of a link note offered to download from its row in the tree of the window. */
export const MediaInTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'files', notePath: 'Information is physical.md' },
    screenshot: [{ name: 'download-media', plugin: 'tools-media-importer' }],
  },
  render: pane(['Physics', 'Lectures'], PHYSICS_LINKS),
  play: async ({ canvasElement }) => {
    const link = await waitFor(() =>
      within(canvasElement).getByRole('treeitem', { name: /^Information is physical/ }),
    )
    await userEvent.click(link)
    await openMenuOn(link)
    await userEvent.click(await getMenuItem('Download media'))
    await expect(await getMenuItem('Audio only')).toBeVisible()
  },
}
