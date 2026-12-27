/** The stages of a task in one fixed list: done, active and coming stages share their rows. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import StageList from './StageList.vue'
import type { Stage } from './types'

const labels = ['First sheet', 'Second sheet', 'Restore']
const make = (states: readonly Stage['state'][]): Stage[] =>
  labels.map((label, at) => ({ id: label, label, state: states[at] ?? 'pending' }))

const LISTS = [
  make(['pending', 'pending', 'pending']),
  make(['active', 'pending', 'pending']),
  make(['done', 'active', 'pending']),
  make(['done', 'done', 'active']),
  make(['done', 'done', 'done']),
]

const meta: Meta<typeof StageList> = {
  title: 'Components/Common/Feedback/Stage list',
  component: StageList,
  parameters: { layout: 'centered' },
}

export default meta
type Story = StoryObj<typeof StageList>

/** The list at every step of a task, from no stage started to all of them done. */
export const EveryStep: Story = {
  render: () => ({
    components: { StageList },
    setup: () => ({ lists: LISTS }),
    template: `
      <div style="display:flex;flex-wrap:wrap;gap:2rem">
        <StageList v-for="(stages, at) in lists" :key="at" :stages="stages" />
      </div>
    `,
  }),
}
