import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { onBeforeUnmount } from 'vue'
import { createEditorHost } from '../fixtures/editorHost'

const meta: Meta = {
  title: 'Screenshots/Desktop/Plugins/Editor extensions',
  parameters: {
    frame: { place: 'tab', tab: { title: 'Lake survey' }, files: false },
    reach: { keeps: 'Escape hands Tab back to the page' },
  },
  loaders: [
    async ({ parameters }) => {
      const host = createEditorHost('desktop.notes', { sample: parameters.sample })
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

export const Callouts: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'survey', plugin: 'editor-callouts', width: 820, height: 420 }],
    sample:
      '# Lake survey\n\n> [!tip]+ Weather\n> Take the first reading before the wind picks up.\n\n> [!warning] Shallow water\n> Keep the boat clear of the rocks near the pier.\n\n> [!note]- Field notes\n> The water was still at the start of the survey.\n',
  },
}

export const Embeds: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'survey', plugin: 'editor-embeds', width: 820, height: 420 }],
    sample:
      '# Lake survey\n\n## Conditions at the pier\n\n![[Survey log#Conditions]]\n\nThe equipment list is in [[Survey log]].\n',
  },
}

export const Images: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'survey', plugin: 'editor-images', width: 820, height: 420 }],
    sample:
      '# Lake survey\n\n![The lake at sunrise|480](lake.png)\n\nThe first survey station is on the north shore.\n',
  },
}

export const Math: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'survey', plugin: 'editor-math', width: 820, height: 420 }],
    sample:
      '# Lake survey\n\nThe mean depth is $d = (d_1 + d_2) / 2$.\n\n$$\nd = \\frac{1.2 + 4.5}{2} = 2.85\\,\\text{m}\n$$\n',
  },
}

export const Mermaid: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'survey', plugin: 'editor-mermaid', width: 820, height: 420 }],
    sample:
      '# Lake survey\n\n```mermaid\nflowchart LR\n  Shore --> Pier\n  Pier --> Island\n  Island --> Shore\n```\n',
  },
}

export const Tables: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'survey', plugin: 'editor-tables', width: 820, height: 420 }],
    sample:
      '# Lake survey\n\n| Station | Depth (m) | Time |\n| --- | ---: | --- |\n| North shore | 1.2 | 08:00 |\n| Pier | 4.5 | 09:30 |\n| Island | 3.0 | 10:15 |\n',
  },
}
