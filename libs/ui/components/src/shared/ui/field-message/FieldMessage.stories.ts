import type { Meta, StoryObj } from '@storybook/vue3-vite'
import FieldMessage from './FieldMessage.vue'

const meta = {
  title: 'Components/Common/Feedback/Field message',
  component: FieldMessage,
} satisfies Meta<typeof FieldMessage>

export default meta
type Story = StoryObj<typeof meta>

export const Progress: Story = {
  args: { text: '8 of 12 words entered', isError: false },
}

export const InvalidInput: Story = {
  args: { text: 'Remove the extra word.', isError: true },
}
