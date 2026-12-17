/** A sheet of choices above the floating bar: open, closed, crowded, and what a choice does. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import ChoiceSheet from './ChoiceSheet.vue'
import type { SheetSection } from './ChoiceSheet.types'
import { SECTIONS } from './fixtures/choices'

interface Knobs {
  sections: readonly SheetSection[]
  actionLabel: string
  isOpen: boolean
  onChoose?: (id: string) => void
  onAct?: () => void
}

const CROWDED: readonly SheetSection[] = [
  {
    id: 'here',
    title: 'On this phone',
    choices: Array.from({ length: 14 }, (_, index) => ({
      id: `place-${index}`,
      name: `Allotment ${index + 1}`,
      meta: `${index * 3 + 2} items · synced`,
      initial: 'A',
      hue: ((index % 8) + 1) as 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8,
      isCurrent: index === 0,
    })),
  },
]

const meta: Meta<Knobs> = {
  title: 'Phone/Choice sheet',
  component: ChoiceSheet,
  args: { sections: SECTIONS, actionLabel: 'New vault', isOpen: true },
  parameters: { reach: { keeps: 'Escape' } },
  render: (args) => ({
    components: { ChoiceSheet },
    setup: () => {
      const isOpen = ref(args.isOpen)
      const onChoose = (id: string) => args.onChoose?.(id)
      return { args, isOpen, onChoose }
    },
    template: `
      <div style="position: relative; block-size: 100vh; overflow: hidden; background: var(--numen-surface)">
        <button type="button" style="margin: 1.5rem" @click="isOpen = true">Vaults</button>
        <ChoiceSheet v-model:open="isOpen" title="Vaults" :sections="args.sections" :action-label="args.actionLabel"
          current-label="Open now" away-label="Not on this phone" @choose="onChoose" @act="args.onAct?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Two places on the phone, the current one marked, and one in the cloud. */
export const AChoiceSheet: Story = {}

/** Closed: nothing but what opens it. */
export const Closed: Story = {
  args: { isOpen: false },
  parameters: { reach: undefined },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement.ownerDocument.body).queryByRole('dialog')).toBeNull()
  },
}

/** No action at the foot. */
export const NoAction: Story = { args: { actionLabel: '' } }

/** Far more choices than fit: the sheet scrolls inside the screen. */
export const FarTooMany: Story = {
  args: { sections: CROWDED },
  play: async ({ canvasElement }) => {
    const dialog = within(canvasElement.ownerDocument.body).getByRole('dialog')
    await expect(within(dialog).getAllByRole('button')).toHaveLength(15)
  },
}

/** The sheet in the dark. */
export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    const dialog = within(canvasElement.ownerDocument.body).getByRole('dialog', { name: 'Vaults' })
    await waitFor(() => expect(dialog).toBeVisible())
  },
}

/** Focus moves into the sheet, a choice hands on its id, and the sheet closes and gives focus back. */
export const ChoosesAndCloses: Story = {
  args: { isOpen: false, onChoose: fn() },
  parameters: { reach: undefined },
  play: async ({ canvasElement, args }) => {
    const body = within(canvasElement.ownerDocument.body)
    const opener = body.getByRole('button', { name: 'Vaults' })
    await userEvent.click(opener)
    const dialog = await body.findByRole('dialog', { name: 'Vaults' })
    await waitFor(() =>
      expect(dialog.contains(canvasElement.ownerDocument.activeElement)).toBe(true),
    )
    await userEvent.click(within(dialog).getByRole('button', { name: /Work/ }))
    await expect(args.onChoose).toHaveBeenCalledWith('work')
    await waitFor(() => expect(body.queryByRole('dialog')).toBeNull())
    await waitFor(() => expect(canvasElement.ownerDocument.activeElement).toBe(opener))
  },
}

/** Escape closes the sheet without a choice. */
export const ClosesOnEscape: Story = {
  args: { onChoose: fn() },
  play: async ({ canvasElement, args }) => {
    const body = within(canvasElement.ownerDocument.body)
    await body.findByRole('dialog')
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(body.queryByRole('dialog')).toBeNull())
    await expect(args.onChoose).not.toHaveBeenCalled()
  },
}

/** The action at the foot is handed on. */
export const ActsAtTheFoot: Story = {
  args: { onAct: fn() },
  play: async ({ canvasElement, args }) => {
    const dialog = await within(canvasElement.ownerDocument.body).findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: 'New vault' }))
    await expect(args.onAct).toHaveBeenCalledTimes(1)
  },
}
