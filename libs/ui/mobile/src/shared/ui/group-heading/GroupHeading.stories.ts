/** The small heading over a group of rows. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'
import GroupHeading from './GroupHeading.vue'

const meta = {
  title: 'Components/Phone/Rows/Group heading',
  component: GroupHeading,
  args: { title: 'Seeds' },
} satisfies Meta<typeof GroupHeading>

export default meta
type Story = StoryObj<typeof meta>

/** The name of a group. */
export const AGroupHeading: Story = {}

/** A name far too long, in Cyrillic, wraps. */
export const FarTooLong: Story = { args: { title: `${RUSSIAN} ${LONG}` } }
