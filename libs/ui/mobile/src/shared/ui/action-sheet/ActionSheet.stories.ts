/** Every sheet of a phone: a card with the items, and Cancel apart under it; with Done, a choice is confirmed. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import ActionSheet from './ActionSheet.vue'
import type { SheetAction } from './ActionSheet.types'

const ACTIONS: readonly SheetAction[] = [
  { id: 'water', text: 'Water the bed' },
  { id: 'dig', text: 'Dig the bed over', tone: 'alarm' },
]

const WIDTHS: readonly SheetAction[] = [
  { id: '1', text: 'Thin' },
  { id: '2', text: 'Medium' },
  { id: '4', text: 'Thick' },
]

interface Knobs {
  onAct?: (id: string) => void
  onCancel?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Sheets/Action sheet',
  component: ActionSheet,
  args: { onAct: fn(), onCancel: fn() },
  render: (args) => ({
    components: { ActionSheet },
    setup: () => ({ args, actions: ACTIONS, isOpen: ref(true) }),
    template: `
      <div style="position: relative; block-size: 100dvh">
        <ActionSheet v-model:open="isOpen" title="Herb bed" detail="Sown in April" :items="actions"
          cancel-label="Cancel" @act="args.onAct?.($event)" @cancel="args.onCancel?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** An action is passed on and closes the sheet. */
export const Acts: Story = {
  play: async ({ args, canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(await body.findByRole('button', { name: 'Dig the bed over' }))
    await expect(args.onAct).toHaveBeenCalledWith('dig')
  },
}

/** Options with the current one marked: a choice closes the sheet. */
export const Options: Story = {
  render: (args) => ({
    components: { ActionSheet },
    setup: () => ({ args, widths: WIDTHS, isOpen: ref(true), width: ref('2') }),
    template: `
      <div style="position: relative; block-size: 100dvh">
        <ActionSheet v-model:open="isOpen" title="Fence width" :items="widths" :current="width" cancel-label="Cancel"
          @act="width = $event" />
      </div>
    `,
  }),
}

/** Options under a preview, with Done: a choice shows at once, Cancel puts the first one back. */
export const OptionsWithPreview: Story = {
  render: (args) => ({
    components: { ActionSheet },
    setup: () => {
      const width = ref('2')
      const opened = width.value
      return {
        args,
        widths: WIDTHS,
        isOpen: ref(true),
        width,
        putBack: () => (width.value = opened),
      }
    },
    template: `
      <div style="position: relative; block-size: 100dvh">
        <p data-testid="kept">{{ width }}</p>
        <ActionSheet v-model:open="isOpen" title="Fence width" :items="widths" :current="width" cancel-label="Cancel"
          done-label="Done" @act="width = $event" @cancel="putBack">
          <div style="block-size: 8rem; display: grid; place-items: center">
            <div :style="{ inlineSize: '80%', blockSize: width + 'px', background: 'var(--numen-ink)' }" />
          </div>
        </ActionSheet>
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(await body.findByRole('button', { name: 'Thick' }))
    await expect(body.getByTestId('kept')).toHaveTextContent('4')
    await userEvent.click(body.getByRole('button', { name: 'Cancel' }))
    await expect(body.getByTestId('kept')).toHaveTextContent('2')
  },
}

/** One thing to confirm: Cancel and the confirming button side by side, the removing one in the alarm colour. */
export const Confirms: Story = {
  render: (args) => ({
    components: { ActionSheet },
    setup: () => ({ args, isOpen: ref(true) }),
    template: `
      <div style="position: relative; block-size: 100dvh">
        <ActionSheet v-model:open="isOpen" title="Herb bed" detail="Its plants go with it" :items="[]"
          cancel-label="Cancel" done-label="Dig over" done-tone="alarm" @done="args.onAct?.('dig')" />
      </div>
    `,
  }),
  play: async ({ args, canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(await body.findByRole('button', { name: 'Dig over' }))
    await expect(args.onAct).toHaveBeenCalledWith('dig')
  },
}

/** One thing to confirm beside a second action, which leaves the sheet open. */
export const ConfirmsWithSecondaryAction: Story = {
  render: (args) => ({
    components: { ActionSheet },
    setup: () => ({ args, isOpen: ref(true) }),
    template: `
      <div style="position: relative; block-size: 100dvh">
        <ActionSheet v-model:open="isOpen" title="Herb bed" detail="Its plants go with it" :items="[]"
          cancel-label="Cancel" done-label="Dig over" done-tone="alarm" secondary-label="Show the plants"
          @secondary="args.onAct?.('show')" />
      </div>
    `,
  }),
  play: async ({ args, canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(await body.findByRole('button', { name: 'Show the plants' }))
    await expect(args.onAct).toHaveBeenCalledWith('show')
    await waitFor(() => expect(body.getByRole('button', { name: 'Dig over' })).toBeVisible())
  },
}

/** The menu of the floating bar: one card, the current choice marked, the seldom used actions at its foot. */
export const Menu: Story = {
  render: (args) => ({
    components: { ActionSheet },
    setup: () => ({ args, isOpen: ref(true), widths: WIDTHS, footActions: [] }),
    template: `
      <div style="position: relative; block-size: 100dvh">
        <ActionSheet v-model:open="isOpen" title="Fences" :items="widths" current="2" is-menu
          @act="args.onAct?.($event)" />
      </div>
    `,
  }),
  play: async ({ args, canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await expect(body.queryByRole('button', { name: 'Cancel' })).toBeNull()
    await userEvent.click(await body.findByRole('button', { name: /^Thick/ }))
    await expect(args.onAct).toHaveBeenCalledWith('4')
  },
}

/** Far more items than the screen holds: the card scrolls, and the last item can be reached and chosen. */
export const FarTooMany: Story = {
  render: (args) => ({
    components: { ActionSheet },
    setup: () => ({
      args,
      isOpen: ref(true),
      beds: Array.from({ length: 40 }, (_, index) => ({
        id: `bed-${index + 1}`,
        text: `Bed ${index + 1}`,
      })),
    }),
    template: `
      <div style="position: relative; block-size: 100dvh">
        <ActionSheet v-model:open="isOpen" title="Beds" :items="beds" cancel-label="Cancel"
          @act="args.onAct?.($event)" />
      </div>
    `,
  }),
  play: async ({ args, canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(await body.findByRole('button', { name: 'Bed 40' }))
    await expect(args.onAct).toHaveBeenCalledWith('bed-40')
  },
}
