/** The story the keyboard walk of this Storybook is proved against. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { Button, NumberField } from '@numen/ui'

const meta: Meta = {
  title: 'Components/Common/Controls/Keyboard walk',
  tags: ['behavior'],
}
export default meta
type Story = StoryObj

/** Four fields and a button. */
export const FieldsAndAButton: Story = {
  render: () => ({
    components: { Button, NumberField },
    setup: () => ({ pages: ref<number | null>(12) }),
    template: `
      <form style="display: grid; justify-items: start; gap: 1rem; padding: 2rem" @submit.prevent>
        <label>Title <input type="text" value="Entropy" /></label>
        <label>Search <input type="search" /></label>
        <label>Summary <textarea>How much a description leaves open.</textarea></label>
        <label for="pages">Pages</label>
        <NumberField id="pages" v-model="pages" />
        <Button>Save</Button>
      </form>`,
  }),
}
