import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor } from 'storybook/test'
import { onBeforeUnmount } from 'vue'
import { createEditorHost } from './fixtures/editorHost'

const meta: Meta = {
  title: 'Components/Common/Controls/Markdown note editor',
  parameters: {
    frame: { place: 'tab', tab: { title: 'Lake survey' }, files: false },
    reach: { keeps: 'Escape hands Tab back to the page' },
  },
  loaders: [
    async () => {
      const host = createEditorHost()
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

export const LakeSurvey: Story = {
  play: async ({ canvasElement, loaded }) => {
    const shadow = canvasElement.querySelector('.plugin-pane-wrapper')?.shadowRoot
    const editor = shadow?.querySelector<HTMLElement>('.cm-content')
    if (!editor) throw new Error('The note editor is missing')
    await waitFor(() => expect(editor).toHaveTextContent('north shore'))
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
