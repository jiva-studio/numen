/**
 * The agent button and its message field: at rest, open, holding words,
 * pinned, recording, and the gestures of the button. Holding the button in the
 * first story records a sentence word by word.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import type { Timer } from '@/shared/api/timer'
import { browserTimer } from '@/shared/api/timer'
import { LONG } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import { createManualTimer } from '@/shared/fixtures/timer'
import { useListeningStandIn } from '../../fixtures/listening'
import { BAR_WORDS } from '../../fixtures/words'
import MessageField from './MessageField.vue'

interface Knobs {
  isOpen: boolean
  isPinned: boolean
  text: string
  timer: Timer
  onSend?: (text: string) => void
  onRecord?: (step: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Message field',
  component: MessageField,
  argTypes: { isPinned: { control: 'boolean' }, timer: { table: { disable: true } } },
  args: { isOpen: false, isPinned: false, text: '', timer: browserTimer },
  render: (args) => ({
    components: { MessageField },
    setup: () => {
      const text = ref(args.text)
      const isOpen = ref(args.isOpen)
      const recognition = ref<{ draft: string; start: number }>()
      const listen = useListeningStandIn(text, recognition)
      const onRecord = (step: 'start' | 'stop' | 'cancel') => {
        listen(step)
        args.onRecord?.(step)
      }
      return { args, text, isOpen, recognition, onRecord, words: BAR_WORDS.message }
    },
    template: `
      <div style="display: flex; flex-direction: column; justify-content: flex-end; block-size: 100vh; box-sizing: border-box; padding: 0 1rem var(--numen-float-bottom); background: linear-gradient(var(--numen-surface), var(--numen-edge))">
        <MessageField v-model="text" v-model:open="isOpen" :is-pinned="args.isPinned" :words="words" :timer="args.timer"
          :dictation="{ error: null, recognition, isFinishing: false }"
          :start-inset="args.isPinned ? 'calc(var(--numen-float-size) + 0.5rem)' : '0rem'"
          @send="args.onSend?.($event)" @record="onRecord" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const getAgent = (canvas: HTMLElement, name: string | RegExp) =>
  within(canvas).getByRole('button', { name })

const pressAt = (target: Element, x: number) => ({ target, coords: { clientX: x, clientY: 20 } })

/** At rest: the agent button alone, its chat mark filled. */
export const AMessageField: Story = {}

/** Open and empty: the button is inside the field on the accent and offers to talk. */
export const Open: Story = { args: { isOpen: true } }

/** Open with words: the button offers to send. */
export const WithWords: Story = { args: { isOpen: true, text: 'What should I plant in March?' } }

/** A message far too long grows the field to six lines and scrolls after that. */
export const FarTooLong: Story = { args: { isOpen: true, text: `${LONG}\n${LONG}\n${LONG}` } }

/** Pinned, as on a chat page: open from the start, no close button. */
export const Pinned: Story = { args: { isPinned: true } }

/** Open in the dark. */
export const Dark: Story = {
  globals: DARK,
  args: { isOpen: true, text: 'Peas' },
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(getAgent(canvasElement, 'Send; hold to talk')).toBeVisible()
  },
}

/** A tap opens the field with focus in it; words typed are sent by the next tap, and the field closes. */
export const OpensWritesAndSends: Story = {
  args: { onSend: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(getAgent(canvasElement, 'Ask; hold to talk'))
    const field = canvas.getByRole('textbox', { name: 'Message' })
    await waitFor(() => expect(field).toHaveFocus())
    await userEvent.type(field, 'Peas in March')
    await userEvent.click(getAgent(canvasElement, 'Send; hold to talk'))
    await expect(args.onSend).toHaveBeenCalledWith('Peas in March')
    await waitFor(() => expect(getAgent(canvasElement, 'Ask; hold to talk')).toBeVisible())
  },
}

/** Escape closes the field and gives focus to the agent button. */
export const ClosesOnEscape: Story = {
  args: { isOpen: true, text: 'Peas' },
  play: async ({ canvasElement }) => {
    const field = within(canvasElement).getByRole('textbox', { name: 'Message' })
    await userEvent.click(field)
    await userEvent.keyboard('{Escape}')
    const agent = getAgent(canvasElement, 'Ask; hold to talk')
    await waitFor(() => expect(agent).toHaveFocus())
  },
}

const manualHold = createManualTimer()

/** A hold records while the finger is down and keeps what it heard. */
export const RecordsWhileHeld: Story = {
  args: { timer: manualHold.timer, onRecord: fn() },
  play: async ({ canvasElement, args }) => {
    const agent = getAgent(canvasElement, 'Ask; hold to talk')
    const user = userEvent.setup()
    await user.pointer({ keys: '[MouseLeft>]', ...pressAt(agent, 300) })
    manualHold.fire()
    await expect(args.onRecord).toHaveBeenCalledWith('start')
    const field = within(canvasElement).getByRole('textbox', { name: 'Message' })
    await waitFor(() => expect(field).toHaveAttribute('placeholder', 'Listening…'))
    await waitFor(() => expect(field).not.toHaveValue(''))
    await user.pointer({ keys: '[/MouseLeft]', ...pressAt(agent, 300) })
    await expect(args.onRecord).toHaveBeenLastCalledWith('stop')
    await waitFor(() => expect(getAgent(canvasElement, 'Send; hold to talk')).toBeVisible())
  },
}

const manualSlide = createManualTimer()

/** Sliding the held finger left marks the close button, then cancels and drops what was heard. */
export const CancelsOnASlideLeft: Story = {
  args: { timer: manualSlide.timer, onRecord: fn() },
  play: async ({ canvasElement, args }) => {
    const agent = getAgent(canvasElement, 'Ask; hold to talk')
    const user = userEvent.setup()
    await user.pointer({ keys: '[MouseLeft>]', ...pressAt(agent, 300) })
    manualSlide.fire()
    await user.pointer(pressAt(agent, 200))
    const cancel = within(canvasElement).getByRole('button', { name: 'Cancel recording' })
    await waitFor(() => expect(cancel).toBeVisible())
    await user.pointer(pressAt(agent, 150))
    await expect(args.onRecord).toHaveBeenLastCalledWith('cancel')
    await user.pointer({ keys: '[/MouseLeft]', ...pressAt(agent, 150) })
    await waitFor(() => expect(getAgent(canvasElement, 'Ask; hold to talk')).toBeVisible())
  },
}
