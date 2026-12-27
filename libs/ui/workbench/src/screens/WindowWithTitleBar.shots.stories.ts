/** The window with its title bar, drawn for the plugins whose pictures show it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { WorkspaceLayout, branch, createPane } from '@/features/workspace'
import { BOOK, FILES, FILE_COMMANDS, NOTE, drawWindow } from './fixtures/window'
import { Recognising, Searching } from './Window.shots.stories'

const meta: Meta = {
  title: 'Screenshots/Desktop/Plugins/Window with title bar',
  component: WorkspaceLayout,
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** The search over everything the window holds, with the title bar of the window above it. */
export const SearchingInTheWindow: Story = {
  ...Searching,
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'search', plugin: 'engines-embeddings' }],
  },
  render: () =>
    drawWindow({
      workspace: () => ({
        root: branch(
          'root',
          [createPane('main', [FILES]), createPane('middle', [NOTE, BOOK], BOOK)],
          [0.3, 0.7],
        ),
        axis: 'horizontal',
        focus: 'middle',
      }),
      panel: 'search',
      hasBars: true,
    }),
}

/** The commands over a scanned book, with the title bar of the window above it. */
export const RecognisingInTheWindow: Story = {
  ...Recognising,
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'recognise', plugin: 'engines-ocr' },
      { name: 'proofread', plugin: 'tools-proofreading' },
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
      hasBars: true,
    }),
}
