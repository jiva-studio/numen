/** The block of stored vectors on the Search page of the settings, with invented recipes, in a settings-wide column. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import type { VectorRecipe } from '../../lib/types'
import VectorRecipeList from './VectorRecipeList.vue'

const RECIPES: readonly VectorRecipe[] = [
  { recipe: 'wide', name: 'Wide model', width: 1024, size: 419_430_400, isCurrent: false },
  { recipe: 'small', name: 'Small model', width: 384, size: 157_286_400, isCurrent: true },
  { recipe: 'old', name: '', width: 768, size: 314_572_800, isCurrent: false },
]

const onDelete = fn()

const meta: Meta<typeof VectorRecipeList> = {
  title: 'Window/Settings/Stored vectors',
  component: VectorRecipeList,
  parameters: { layout: 'padded' },
  args: { recipes: RECIPES, deleting: '', problem: '', onDelete },
  render: (args) => ({
    components: { VectorRecipeList },
    setup: () => ({ args }),
    template: '<div class="numen" style="inline-size:40rem"><VectorRecipeList v-bind="args" /></div>',
  }),
}

export default meta
type Story = StoryObj<typeof meta>

/** The recipe search uses comes first and says so; each other recipe can be deleted. */
export const SeveralRecipes: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByText('In use')).toBeVisible()
    await expect(canvas.getByText('1,024 dimensions · 400.0 MB')).toBeVisible()
    await expect(canvas.getByText('Unnamed source')).toBeVisible()
    await userEvent.click(canvas.getByRole('button', { name: 'Delete the vectors of Wide model' }))
    await expect(onDelete).toHaveBeenCalledWith('wide')
  },
}

/** While one recipe is deleted, every button waits. */
export const Deleting: Story = {
  args: { deleting: 'wide' },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('button', { name: 'Delete the vectors of Wide model' })).toBeDisabled()
    await expect(canvas.getByRole('button', { name: 'Delete the vectors of Unnamed source' })).toBeDisabled()
  },
}

/** A refusal is shown under the rows. */
export const Refused: Story = {
  args: { problem: 'Search uses these vectors now, so they cannot be deleted.' },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByRole('alert')).toHaveTextContent(
      'Search uses these vectors now, so they cannot be deleted.',
    )
  },
}
