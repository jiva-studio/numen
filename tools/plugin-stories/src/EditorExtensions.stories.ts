import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor } from 'storybook/test'
import { onBeforeUnmount } from 'vue'
import { createEditorHost } from './fixtures/editorHost'
import { getEditorPluginId } from './fixtures/editorPlugins'

const meta: Meta = {
  title: 'Components/Common/Controls/Markdown note editor',
  parameters: {
    frame: { place: 'tab', tab: { title: 'Lake survey' }, files: false },
    reach: { keeps: 'Escape hands Tab back to the page' },
  },
  loaders: [
    async ({ parameters }) => {
      const host = createEditorHost(
        parameters.frame.place === 'phone' ? 'mobile.notes' : 'desktop.notes',
      )
      return { host, ...(await host.openNote()) }
    },
  ],
  render: (_, { loaded }) => ({
    components: { EditorPane: loaded.pane },
    setup() {
      onBeforeUnmount(() => loaded.host.close())
      return { state: loaded.state }
    },
    template: '<EditorPane :state="state" />',
  }),
}

export default meta
type Story = StoryObj

function getEditor(canvas: HTMLElement): HTMLElement {
  const editor = canvas
    .querySelector('.plugin-pane-wrapper')
    ?.shadowRoot?.querySelector<HTMLElement>('.cm-content')
  if (!editor) throw new Error('The note editor is missing')
  return editor
}

async function checkExtensions(editor: HTMLElement) {
  await waitFor(
    async () => {
      await expect(editor.querySelector('.cm-table td')).toHaveTextContent('North shore')
      await expect(
        editor.querySelector<HTMLImageElement>('.cm-picture img')?.naturalWidth,
      ).toBeGreaterThan(0)
      await expect(editor.querySelector('.cm-callout-title')).toHaveAttribute(
        'aria-expanded',
        'false',
      )
      await expect(editor.querySelector('svg[id^="numen-mermaid-"]')).toBeInTheDocument()
      await expect(editor.querySelectorAll('.katex')).toHaveLength(2)
      await expect(editor.querySelector('.cm-embed .cm-content')).toHaveTextContent(
        'wind picked up',
      )
    },
    { timeout: 10000 },
  )
}

/** The survey in a desktop tab, with the six extensions active together. */
export const LakeSurvey: Story = {
  play: async ({ canvasElement, loaded }) => {
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    if (!('__vitest_browser__' in window)) return
    const { userEvent } = await import('vitest/browser')
    const before = loaded.host.readBody()
    editor.focus()
    await userEvent.keyboard('{End}')
    await userEvent.keyboard('x')
    await waitFor(() => expect(loaded.host.readBody()).toContain('Lake surveyx'))
    await userEvent.keyboard('{Backspace}')
    await waitFor(() => expect(loaded.host.readBody()).toBe(before))
  },
}

/** The same note in a narrow phone editor. */
export const PhoneSurvey: Story = {
  parameters: {
    frame: { place: 'phone', tab: { title: 'Lake survey' }, isPhoneEditor: true },
  },
  play: async ({ canvasElement }) => {
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    if (!('__vitest_browser__' in window)) return
    const getTitle = () => {
      const title = editor.querySelector<HTMLElement>('.cm-callout-title')
      if (!title) throw new Error('The callout is missing')
      return title
    }
    await userEvent.click(getTitle())
    await waitFor(() => expect(editor).toHaveTextContent('The water was still'))
    await userEvent.click(getTitle())
    await waitFor(() => expect(editor).not.toHaveTextContent('The water was still'))
  },
}

/** Editing a cell survives removing and restoring its table extension. */
export const KeepsCellEdits: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: browser } = await import('vitest/browser')
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const original = loaded.host.readBody()
    const cell = editor.querySelector<HTMLElement>('.cm-table td')
    if (!cell) throw new Error('The first cell is missing')
    await browser.fill(cell, 'West shore')
    await waitFor(() => expect(loaded.host.readBody()).toContain('| West shore | 1.2 | 08:00 |'))
    const tables = getEditorPluginId('tables')
    await loaded.activation.deactivatePlugin(tables)
    await waitFor(async () => {
      await expect(editor.querySelector('.cm-table')).toBeNull()
      await expect(editor).toHaveTextContent('| West shore | 1.2 | 08:00 |')
    })
    editor.focus()
    const isMac = /Mac|iPhone|iPad/u.test(navigator.platform)
    await browser.keyboard(isMac ? '{Meta>}z{/Meta}' : '{Control>}z{/Control}')
    await waitFor(() => expect(loaded.host.readBody()).toBe(original))
    await browser.keyboard(isMac ? '{Meta>}{Shift>}z{/Shift}{/Meta}' : '{Control>}y{/Control}')
    await waitFor(() => expect(loaded.host.readBody()).toContain('| West shore | 1.2 | 08:00 |'))
    await loaded.activation.startPlugin(tables)
    await waitFor(() =>
      expect(editor.querySelector('.cm-table td')).toHaveTextContent('West shore'),
    )
    const images = getEditorPluginId('images')
    await loaded.activation.deactivatePlugin(images)
    await waitFor(async () => {
      await expect(editor.querySelector('.cm-picture')).toBeNull()
      await expect(editor).toHaveTextContent('![The lake at sunrise](lake.png)')
    })
    await loaded.activation.startPlugin(images)
    await waitFor(async () => {
      await expect(
        editor.querySelector<HTMLImageElement>('.cm-picture img')?.naturalWidth,
      ).toBeGreaterThan(0)
      await expect(editor.querySelector('.cm-table td')).toHaveTextContent('West shore')
    })
  },
}

/** Typing in the embedded section changes the survey log alone. */
export const EditsTheLog: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: browser } = await import('vitest/browser')
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const embedded = editor.querySelector<HTMLElement>('.cm-embed .cm-content')
    if (!embedded) throw new Error('The survey log is missing')
    const before = loaded.host.readBody()
    embedded.focus()
    await browser.keyboard('{End}')
    await browser.keyboard('x')
    await waitFor(() => expect(loaded.host.readNoteBody('Survey log.md')).toContain('x'))
    await expect(loaded.host.readNoteBody('Survey log.md')).toContain(
      'The depth gauge is in the boat.',
    )
    await expect(loaded.host.readBody()).toBe(before)
  },
}
