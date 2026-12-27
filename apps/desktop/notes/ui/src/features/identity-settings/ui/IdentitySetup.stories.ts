/**
 * The two steps that make a new identity, in the area of a tab: the twelve words that are written down, and the check
 * of three of them. Both are drawn in the shared dialog, so the screenshots show its width, rhythm and buttons.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import IdentitySetup from './IdentitySetup.vue'
import type { IdentitySetupProps } from './IdentitySetup.types'

const onCheck = fn()
const onBack = fn()
const onCancel = fn()
const onKeep = fn()

const WORDS = 'amber basil cedar delta ember fjord grove harbor ivory jungle kernel lantern'.split(
  ' ',
)

const meta: Meta<IdentitySetupProps> = {
  title: 'Screens/Desktop/Identity/Identity setup',
  component: IdentitySetup,
  parameters: { layout: 'fullscreen' },
  args: {
    stage: 'words',
    recoveryWords: WORDS,
    positions: [2, 5, 9],
    entered: {},
    wrong: [],
    isComplete: false,
    problem: '',
    isBusy: false,
    isCopied: false,
  },
  render: (args) => ({
    components: { IdentitySetup },
    setup: () => ({ args, onCheck, onBack, onCancel, onKeep }),
    template: `
      <div
        class="numen"
        style="position:relative;contain:strict;box-sizing:border-box;inline-size:760px;block-size:560px;margin:1.5rem auto;border:1px solid var(--numen-rule);background:var(--numen-surface)"
      >
        <IdentitySetup v-bind="args" @check="onCheck" @back="onBack" @cancel="onCancel" @keep="onKeep" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<IdentitySetupProps>

/** The twelve words, shown once, and the warning that the words cannot be recovered. */
export const Words: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(canvas.getByRole('dialog', { name: 'Recovery words' })).toBeVisible()
    await expect(canvas.getByText('amber')).toBeVisible()
    await userEvent.click(canvas.getByRole('button', { name: 'I wrote the words down' }))
    await expect(onCheck).toHaveBeenCalled()
  },
}

/** Cancel closes the dialog. */
export const Cancelled: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    await userEvent.click(
      within(canvasElement.ownerDocument.body).getByRole('button', { name: 'Cancel' }),
    )
    await expect(onCancel).toHaveBeenCalled()
  },
}

/** The stage that asks for three of the words. */
const CHECK = { stage: 'check', recoveryWords: [] } satisfies Partial<IdentitySetupProps>

/** Three empty fields and a Continue that waits. */
export const CheckEmpty: Story = {
  args: CHECK,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(canvas.getByRole('dialog', { name: 'Check the words' })).toBeVisible()
    await expect(canvas.getByRole('button', { name: 'Continue' })).toBeDisabled()
  },
}

/** All three words are entered and Continue is asked for. */
export const CheckFilled: Story = {
  args: { ...CHECK, entered: { 2: 'basil', 5: 'fjord', 9: 'ivory' }, isComplete: true },
  play: async ({ canvasElement }) => {
    await expect(
      within(canvasElement.ownerDocument.body).getByRole('button', { name: 'Continue' }),
    ).toBeEnabled()
  },
}

/** A refusal of the core stays in the dialog. */
export const CheckMistaken: Story = {
  args: {
    ...CHECK,
    entered: { 2: 'basil', 5: 'wrong', 9: 'ivory' },
    wrong: [5],
    problem: 'Check the words.',
  },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement.ownerDocument.body).getByRole('alert')).toHaveTextContent(
      'Check the words.',
    )
  },
}

/** While the identity is made, Back and Continue wait. */
export const CheckBusy: Story = {
  args: { ...CHECK, isBusy: true, isComplete: true },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(canvas.getByRole('button', { name: 'Back' })).toBeDisabled()
    await userEvent.tab()
  },
}
