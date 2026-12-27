/** Pages one over another: a page opened slides in, Back slides it out, and Back itself stays in place. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { computed, ref } from 'vue'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import PageStack from './PageStack.vue'

const meta: Meta = {
  title: 'Components/Phone/Pages/Page stack',
  component: PageStack,
  render: () => ({
    components: { PageStack },
    setup: () => {
      const pages = ref(['Garden'])
      return {
        pages,
        page: computed(() => pages.value.at(-1) ?? ''),
        open: (name: string) => pages.value.push(name),
        back: () => pages.value.length > 1 && pages.value.pop(),
      }
    },
    template: `
      <div style="block-size: 100dvh">
        <PageStack :page="page" :depth="pages.length">
          <div style="padding: 2rem">
            <h1>{{ page }}</h1>
            <button type="button" @click="open(page + ' bed')">Open</button>
          </div>
          <template #chrome>
            <button type="button" style="position: absolute; inset-block-end: 1rem" @click="back">Back</button>
          </template>
        </PageStack>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

/** Open brings a deeper page to the front, and Back brings the first one again; Back is the same button throughout. */
export const OpensAndGoesBack: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const back = canvas.getByRole('button', { name: 'Back' })
    await userEvent.click(canvas.getByRole('button', { name: 'Open' }))
    await waitFor(() => expect(canvas.getAllByRole('heading')).toHaveLength(1))
    await expect(canvas.getByRole('heading')).toHaveTextContent('Garden bed')
    await userEvent.click(canvas.getByRole('button', { name: 'Back' }))
    await waitFor(() => expect(canvas.getAllByRole('heading')).toHaveLength(1))
    await expect(canvas.getByRole('heading')).toHaveTextContent('Garden')
    await expect(canvas.getByRole('button', { name: 'Back' })).toBe(back)
  },
}
