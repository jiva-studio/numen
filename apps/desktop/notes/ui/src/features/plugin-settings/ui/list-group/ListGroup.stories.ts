/**
 * The card of a list setting. The story holds the list the way the page does: an item the card adds
 * goes last, an item it removes leaves the list, and Reset gives back the first list. Every value here
 * is invented.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { computed, ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { t } from '@/shared/lib/t'
import ListGroup from './ListGroup.vue'

interface Knobs {
  items: readonly string[]
  isMarked: boolean
  onAdd: (item: string) => void
  onRemove: (item: string) => void
  onReset: () => void
}

const TITLE = 'Ignored folders'

const render = (args: Knobs) => ({
  components: { ListGroup },
  setup: () => {
    const items = ref<readonly string[]>([...args.items])
    const isChanged = computed(() => items.value.join('/') !== args.items.join('/'))
    const onAdd = (item: string) => {
      args.onAdd(item)
      items.value = [...items.value, item]
    }
    const onRemove = (item: string) => {
      args.onRemove(item)
      items.value = items.value.filter((one) => one !== item)
    }
    const onReset = () => {
      args.onReset()
      items.value = [...args.items]
    }
    return { items, isChanged, isMarked: args.isMarked, onAdd, onRemove, onReset }
  },
  template: `
    <div class="numen" style="padding:1rem;background:var(--numen-surface)">
      <ListGroup
        at="folders"
        name="${TITLE}"
        detail="Folders whose notes are not searched for tasks"
        details="Notes inside these folders, and inside the folders below them, are skipped when the vault is searched for tasks."
        :items="items"
        :is-changed="isChanged"
        :is-marked="isMarked"
        @add="onAdd"
        @remove="onRemove"
        @reset="onReset"
      />
    </div>
  `,
})

const meta: Meta<Knobs> = {
  title: 'Components/Desktop/Settings/List group',
  component: ListGroup,
  parameters: { layout: 'fullscreen' },
  args: {
    items: ['templates', 'archive/old', 'drafts'],
    isMarked: false,
    onAdd: fn(),
    onRemove: fn(),
    onReset: fn(),
  },
  render,
}

export default meta
type Story = StoryObj<Knobs>

const getGroup = (canvasElement: HTMLElement) => {
  const canvas = within(canvasElement)
  const list = canvas.getByRole('list', { name: TITLE })
  return {
    canvas,
    list,
    add: () => canvas.getByRole('button', { name: t('settings.addItem') }),
    field: () => canvas.getByRole<HTMLInputElement>('textbox', { name: t('settings.newItem') }),
    queryField: () => canvas.queryByRole('textbox', { name: t('settings.newItem') }),
    remove: (item: string) =>
      canvas.getByRole('button', { name: t('settings.removeItem', { item }) }),
    items: () =>
      within(list)
        .queryAllByRole('listitem')
        .map((one) => one.textContent?.trim()),
  }
}

export const ThreeItems: Story = {
  name: 'The card is titled with the setting, has Add in its header and one row per item with a remove button',
}

export const NoItems: Story = {
  name: 'An empty list says there are no items and keeps Add in the header',
  args: { items: [] },
}

export const AboutAndMark: Story = {
  name: 'A marked list shows its mark, and the info button opens the details of the setting',
  args: { isMarked: true },
  play: async ({ canvasElement }) => {
    const { canvas } = getGroup(canvasElement)

    await userEvent.click(canvas.getByRole('button', { name: `About ${TITLE}` }))

    await expect(
      await within(document.body).findByRole('dialog', { name: `About ${TITLE}` }),
    ).toHaveTextContent('Notes inside these folders')
  },
}

export const AddByEnter: Story = {
  tags: ['behavior'],
  name: 'Add opens a focused row at the end, and Enter commits the trimmed text as the last item',
  play: async ({ canvasElement, args }) => {
    const { add, field, queryField, items } = getGroup(canvasElement)

    await userEvent.click(add())
    await expect(field()).toHaveFocus()
    await userEvent.type(field(), '  notes  {Enter}')

    await expect(args.onAdd).toHaveBeenCalledTimes(1)
    await expect(args.onAdd).toHaveBeenCalledWith('notes')
    await expect(items()).toStrictEqual(['templates', 'archive/old', 'drafts', 'notes'])
    await expect(queryField()).toBeNull()
    await expect(add()).toHaveFocus()
  },
}
