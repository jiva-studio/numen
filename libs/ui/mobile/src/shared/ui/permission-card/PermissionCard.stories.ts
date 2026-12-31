/** The question for a permission above the floating bar: short names, a note under them, and long names in large text. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Globe, Mic, NotebookPen } from '@lucide/vue'
import { markRaw } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import PermissionCard from './PermissionCard.vue'
import type { PermissionCardProps } from './PermissionCard.types'

interface Knobs extends PermissionCardProps {
  textScale: number
  onAllow: () => void
  onRefuse: () => void
  onOpenPolicy: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Messages/Permission card',
  component: PermissionCard,
  args: {
    title: 'Allow the gardener?',
    text: 'It reads the plans of your beds to answer you.',
    rows: [
      { icon: markRaw(NotebookPen), data: 'Plans', receiver: 'The nursery' },
      { icon: markRaw(Globe), data: 'Seed searches', receiver: 'The seed library' },
      { icon: markRaw(Mic), data: 'Voice', receiver: 'This phone' },
    ],
    policyLabel: 'Privacy Policy',
    refuseLabel: 'Not now',
    allowLabel: 'Allow',
    textScale: 1,
    onAllow: fn(),
    onRefuse: fn(),
    onOpenPolicy: fn(),
  },
  render: ({ textScale, ...card }) => ({
    components: { PermissionCard },
    setup: () => ({ card, textScale }),
    template: `
      <div style="position: relative; block-size: 100vh; max-inline-size: 23.4375rem; background: var(--numen-surface)" :style="{ '--numen-phone-text': textScale * 1.0625 + 'rem' }">
        <div style="position: absolute; inset-inline: 0.75rem; inset-block-end: var(--numen-float-above)">
          <PermissionCard v-bind="card" />
        </div>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** The question, with its two answers and the policy. */
export const APermissionCard: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Privacy Policy' }))
    await expect(args.onOpenPolicy).toHaveBeenCalledOnce()
    await userEvent.click(canvas.getByRole('button', { name: 'Not now' }))
    await expect(args.onRefuse).toHaveBeenCalledOnce()
    await userEvent.click(canvas.getByRole('button', { name: 'Allow' }))
    await expect(args.onAllow).toHaveBeenCalledOnce()
  },
}

/** A quieter line under the rows says what follows Allow. */
export const WithANote: Story = {
  args: { note: 'Next, the gardener asks for the key of the shed.' },
  play: async ({ canvasElement }) => {
    const note = within(canvasElement).getByText('Next, the gardener asks for the key of the shed.')
    await waitFor(() => expect(note).toBeVisible())
  },
}

const LONG_ROWS: PermissionCardProps['rows'] = [
  { icon: markRaw(NotebookPen), data: 'Планы и заметки', receiver: 'Питомник через библиотеку' },
  { icon: markRaw(Globe), data: 'Поиск семян', receiver: 'Библиотека семян' },
  { icon: markRaw(Mic), data: 'Голос', receiver: 'Этот телефон или питомник' },
]

/** Names too long for one line go on over more lines, nothing is cut, and the policy stays beside the question. */
export const LongNamesInLargeText: Story = {
  args: {
    title: 'Разрешить садовнику?',
    text: 'Чтобы отвечать, он читает планы ваших грядок.',
    rows: LONG_ROWS,
    policyLabel: 'Политика',
    refuseLabel: 'Не сейчас',
    allowLabel: 'Разрешить',
    textScale: 1.4,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const title = canvas.getByText('Разрешить садовнику?').getBoundingClientRect()
    const policy = canvas.getByRole('button', { name: 'Политика' }).getBoundingClientRect()
    await expect(policy.top).toBeLessThan(title.bottom)
    await expect(policy.left).toBeGreaterThanOrEqual(title.right)
  },
}
