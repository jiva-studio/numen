/** A small picture of a theme, drawn with the tokens in force where it stands. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import ThemeSwatch from './ThemeSwatch.vue'

const meta: Meta = {
  title: 'Phone/Theme swatch',
  component: ThemeSwatch,
  render: () => ({
    components: { ThemeSwatch },
    template: `
      <div style="display: flex; gap: 1rem; padding: 1rem">
        <ThemeSwatch />
        <ThemeSwatch
          style="--numen-surface: var(--numen-ink); --numen-ink: var(--numen-raised); color-scheme: dark" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

/** The theme in force, and another one scoped to the second swatch. */
export const TwoThemes: Story = {}
