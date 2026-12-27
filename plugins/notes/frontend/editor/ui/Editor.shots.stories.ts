/** The pictures of the editor in the window, and of the themes it is drawn with. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { BookOpen, FileText } from '@lucide/vue'
import Editor from './Editor.vue'

/** A note of the vault on entropy, as it is written. */
const ENTROPY = `# Entropy

How many arrangements a state could have been made of, counted the same way in a gas
and in a **message**. Boltzmann counted the microstates a temperature leaves open;
Shannon counted the messages a channel could have sent.

## Where the two meet

A demon that sorts fast molecules from slow ones appears to lower the entropy of the
gas *for nothing*. It does not: the knowing is paid for when the memory holding it is
cleared, at kT ln 2 a bit.

| Who | Counted | Year |
|:----|:--------|-----:|
| Boltzmann | arrangements of a gas | 1877 |
| Shannon | messages of a channel | 1948 |
| Landauer | the cost of erasing a bit | 1961 |

- Boltzmann, 1877 — *Über die Beziehung*, p. 373
- Shannon, 1948 — the same logarithm, in bits
- Landauer, 1961 — what clearing one bit costs

> The measure is not about heat. It is about how much a description leaves open.
`

const meta = {
  title: 'Screenshots/Desktop/Plugins/Note editor',
  component: Editor,
  parameters: {
    layout: 'fullscreen',
    reach: { keeps: 'Escape hands Tab back to the page' },
  },
  args: { modelValue: ENTROPY },
} satisfies Meta<typeof Editor>

export default meta
type Story = StoryObj<typeof meta>

/** The note open in a tab of the window, its marks drawn as they read. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Entropy', icon: FileText },
      otherTabs: [
        { title: "Maxwell's demon", icon: FileText },
        { title: 'Boltzmann 1877', icon: BookOpen },
      ],
      selected: 'Physics/Entropy.md',
    },
    screenshot: [
      { name: 'editor' },
      { name: 'dracula', plugin: 'themes-presets', preset: 'dracula' },
      { name: 'solarized', plugin: 'themes-presets', preset: 'solarized' },
    ],
  },
  render: () => ({
    components: { Editor },
    setup: () => ({ text: ENTROPY }),
    template: '<Editor :model-value="text" class="h-full bg-surface" />',
  }),
}
