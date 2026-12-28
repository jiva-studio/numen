/**
 * The agent button and its message field: at rest, open, holding words,
 * pinned, dictating with one tap to start and one to stop or while a finger is
 * held down, the scroll of a text longer than the field, and the ways the field is closed and cleared. A tap on the
 * microphone in the first story dictates with a simulated voice.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { getPointerPosition, getVisibleFraction, isBefore } from '@numen/ui/testing'
import { nextTick, ref } from 'vue'
import { expect, fireEvent, fn, userEvent, waitFor, within } from 'storybook/test'
import type { Timer } from '@/shared/api/timer'
import { LONG } from '@/shared/fixtures/prose'
import { createManualTimer } from '@/shared/fixtures/timer'
import {
  createManualDictation,
  SPOKEN_FRAMES,
  type ManualDictation,
} from '../../fixtures/dictation'
import { useSimulatedVoice } from '../../fixtures/voice'
import { BAR_WORDS } from '../../fixtures/words'
import MessageField from './MessageField.vue'

interface Knobs {
  isOpen: boolean
  isPinned: boolean
  text: string
  dictation?: ManualDictation
  timer?: Timer
  onSend?: (text: string) => void
  onRecord?: (step: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Bar/Message field',
  component: MessageField,
  argTypes: {
    isPinned: { control: 'boolean' },
    dictation: { table: { disable: true } },
    timer: { table: { disable: true } },
  },
  args: { isOpen: false, isPinned: false, text: '' },
  render: (args) => ({
    components: { MessageField },
    setup: () => {
      const text = ref(args.text)
      const isOpen = ref(args.isOpen)
      const { status, record } = args.dictation
        ? args.dictation.connect(text)
        : useSimulatedVoice(text, { stage: 'idle', text: '', error: null })
      const onRecord = (step: 'start' | 'stop' | 'cancel') => {
        record(step)
        args.onRecord?.(step)
      }
      return { args, text, isOpen, status, onRecord, words: BAR_WORDS.message }
    },
    template: `
      <div style="display: flex; flex-direction: column; justify-content: flex-end; block-size: 100vh; box-sizing: border-box; padding: 0 1rem var(--numen-float-bottom); background: linear-gradient(var(--numen-surface), var(--numen-edge))">
        <MessageField v-model="text" v-model:open="isOpen" :is-pinned="args.isPinned" :words="words"
          :dictation="status" :timer="args.timer"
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

/** A tap opens the field and leaves the focus out of it; a tap in the field takes it, and Send closes the field. */
export const OpensWritesAndSends: Story = {
  tags: ['behavior'],
  args: { onSend: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(getAgent(canvasElement, 'Ask'))
    const field = canvas.getByRole('textbox', { name: 'Message' })
    await waitFor(() => expect(getAgent(canvasElement, 'Start dictation')).toBeVisible())
    await expect(field).not.toHaveFocus()
    await userEvent.click(field)
    await expect(field).toHaveFocus()
    await userEvent.keyboard('Peas in March')
    await userEvent.click(getAgent(canvasElement, 'Send'))
    await expect(args.onSend).toHaveBeenCalledWith('Peas in March')
    await waitFor(() => expect(getAgent(canvasElement, 'Ask')).toBeVisible())
  },
}

/** Escape closes the field and gives focus to the agent button. */
export const ClosesOnEscape: Story = {
  tags: ['behavior'],
  args: { isOpen: true, text: 'Peas' },
  play: async ({ canvasElement }) => {
    const field = within(canvasElement).getByRole('textbox', { name: 'Message' })
    await userEvent.click(field)
    await userEvent.keyboard('{Escape}')
    const agent = getAgent(canvasElement, 'Ask')
    await waitFor(() => expect(agent).toHaveFocus())
  },
}

const LONG_TEXT = [LONG, LONG, LONG].join(' ')

const manualDictation = createManualDictation()
const DICTATED = { dictation: manualDictation }

const getField = (canvas: HTMLElement) =>
  within(canvas).getByRole<HTMLTextAreaElement>('textbox', { name: 'Message' })

const getScrollEnd = (field: HTMLTextAreaElement) => field.scrollHeight - field.clientHeight

const waitForLayout = () =>
  new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)))

async function startDictation(canvas: HTMLElement): Promise<void> {
  await userEvent.click(getAgent(canvas, 'Ask'))
  await userEvent.click(await within(canvas).findByRole('button', { name: 'Start dictation' }))
  await waitFor(() => expect(getAgent(canvas, 'Stop dictation')).toBeVisible())
}

const stopDictation = (canvas: HTMLElement) => userEvent.click(getAgent(canvas, 'Stop dictation'))

const holdDown = (target: HTMLElement) =>
  fireEvent.pointerDown(target, { pointerId: 1, button: 0, pointerType: 'touch' })

const liftFinger = (target: HTMLElement) =>
  fireEvent.pointerUp(target, { pointerId: 1, button: 0, pointerType: 'touch' })

const pressTimer = createManualTimer()

async function hearFrame(words: string): Promise<void> {
  manualDictation.writeFrame(words)
  await waitForLayout()
}

function getFrames(text: string): string[] {
  const words = text.split(' ')
  return Array.from({ length: Math.ceil(words.length / 4) }, (_, index) =>
    words.slice(0, (index + 1) * 4).join(' '),
  )
}

async function expectFullFieldAtItsEnd(field: HTMLTextAreaElement, reason: string): Promise<void> {
  await expect(getScrollEnd(field), `${reason}: the field is full`).toBeGreaterThan(0)
  await waitFor(() =>
    expect(
      Math.abs(getScrollEnd(field) - field.scrollTop),
      `${reason}: pixels between the visible part and the end of the text`,
    ).toBeLessThanOrEqual(1),
  )
}

/** One tap starts a dictation and one ends it; the microphone beside Send adds more words to those heard. */
export const DictatesWithTapsAndGoesOn: Story = {
  tags: ['behavior'],
  args: { ...DICTATED, onRecord: fn(), onSend: fn() },
  play: async ({ canvasElement, args, step }) => {
    const field = getField(canvasElement)
    await step('dictate the first words', async () => {
      await startDictation(canvasElement)
      await expect(field).not.toHaveFocus()
      await hearFrame('Turn the compost')
      await stopDictation(canvasElement)
      manualDictation.end()
    })
    await step('go on from the microphone beside Send', async () => {
      await waitFor(() => expect(getAgent(canvasElement, 'Send')).toBeVisible())
      await userEvent.click(getAgent(canvasElement, 'Start dictation'))
      await hearFrame('and water the peas')
      await stopDictation(canvasElement)
      manualDictation.end()
    })
    await userEvent.click(await within(canvasElement).findByRole('button', { name: 'Send' }))
    await expect(args.onRecord).toHaveBeenCalledTimes(4)
    await expect(args.onSend).toHaveBeenCalledWith('Turn the compost and water the peas')
  },
}

/** A finger held on the chat button, then on the microphone beside Send, dictates while it is down and sends nothing. */
export const DictatesWhileAFingerIsHeld: Story = {
  tags: ['behavior'],
  args: { ...DICTATED, timer: pressTimer.timer, onRecord: fn(), onSend: fn() },
  play: async ({ canvasElement, args, step }) => {
    const field = getField(canvasElement)
    await step('hold the chat button', async () => {
      await holdDown(getAgent(canvasElement, 'Ask'))
      await expect(args.onRecord).not.toHaveBeenCalled()
      pressTimer.fire()
      await waitFor(() => expect(getAgent(canvasElement, 'Stop dictation')).toBeVisible())
      await expect(field).not.toHaveFocus()
      await hearFrame('Turn the compost')
      await liftFinger(getAgent(canvasElement, 'Stop dictation'))
      manualDictation.end()
    })
    await step('hold the microphone beside Send, which goes away under the finger', async () => {
      await waitFor(() => expect(getAgent(canvasElement, 'Send')).toBeVisible())
      const microphone = getAgent(canvasElement, 'Start dictation')
      await holdDown(microphone)
      pressTimer.fire()
      await waitFor(() => expect(microphone).not.toBeInTheDocument())
      await hearFrame('and water the peas')
      await liftFinger(field)
      manualDictation.end()
    })
    await expect(args.onRecord).toHaveBeenCalledTimes(4)
    await waitFor(() => expect(getAgent(canvasElement, 'Send')).toBeVisible())
    await expect(field).toHaveValue('Turn the compost and water the peas')
    await expect(args.onSend).not.toHaveBeenCalled()
  },
}

/** The last line of a full field stays above the waves for as long as they are drawn. */
export const KeepsTheWordsAboveTheWaves: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    await startDictation(canvasElement)
    const field = getField(canvasElement)
    for (const words of ['Turn', LONG, LONG_TEXT]) {
      await hearFrame(words)
      const waves = canvasElement.querySelector('.dictation-waves')!
      const lastWord = canvasElement.querySelector('.dictation-preview__line')!.lastElementChild!
      await waitFor(() =>
        expect(isBefore(lastWord, waves, 'vertical'), `after "${words.slice(-20)}"`).toBe(true),
      )
    }
    await expectFullFieldAtItsEnd(field, 'with the waves under it')
    await stopDictation(canvasElement)
    manualDictation.end()
  },
}

/** The waves fade out after a dictation, and Clear and the microphone come in after them. */
export const FadesTheWavesBeforeTheActions: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    const getWaves = () => canvasElement.querySelector('.dictation-waves')
    const getFadeProgress = () =>
      getWaves()?.getAnimations()[0]?.effect?.getComputedTiming().progress ?? 1
    await startDictation(canvasElement)
    await hearFrame(LONG_TEXT)
    await stopDictation(canvasElement)
    manualDictation.end()
    await nextTick()
    await expect(getWaves()).not.toBeNull()
    for (const name of ['Clear', 'Start dictation']) {
      await waitFor(() => expect(getAgent(canvasElement, name)).toBeVisible())
      await expect(
        getFadeProgress(),
        `how far the waves are gone when ${name} is visible`,
      ).toBeGreaterThan(0.5)
    }
    await waitFor(() => expect(getWaves()).toBeNull())
  },
}

/** Every frame of a dictation longer than the field, and its final text, leave the end of the text in view. */
export const KeepsTheEndOfADictationInView: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement, step }) => {
    await startDictation(canvasElement)
    const field = getField(canvasElement)
    await step('hear the text frame by frame', async () => {
      let fullFrames = 0
      for (const words of getFrames(LONG_TEXT)) {
        await hearFrame(words)
        await expect(field).toHaveValue(words)
        if (getScrollEnd(field) === 0) continue
        fullFrames += 1
        await expectFullFieldAtItsEnd(field, `after "${words.slice(-20)}"`)
      }
      await expect(fullFrames).toBeGreaterThan(3)
    })
    await step('stop and hear the final text', async () => {
      await stopDictation(canvasElement)
      await hearFrame(`${LONG_TEXT}. ${LONG}.`)
      await expectFullFieldAtItsEnd(field, 'after the final text')
      manualDictation.end()
      await waitForLayout()
      await expect(field).not.toHaveAttribute('readonly')
      await expectFullFieldAtItsEnd(field, 'after the dictation')
    })
  },
}

/** The final text alone, longer than what was heard before the stop, leaves its end in view. */
export const ShowsTheEndOfTheFinalText: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    await startDictation(canvasElement)
    await hearFrame('Turn the compost')
    await stopDictation(canvasElement)
    await hearFrame(LONG_TEXT)
    manualDictation.end()
    await waitForLayout()
    await expectFullFieldAtItsEnd(getField(canvasElement), 'after the final text')
  },
}

/** A dictation that goes on after a draft longer than the field leaves the new words in view. */
export const GoesOnAfterALongDraft: Story = {
  tags: ['behavior'],
  args: { ...DICTATED, text: LONG_TEXT },
  play: async ({ canvasElement }) => {
    await startDictation(canvasElement)
    const field = getField(canvasElement)
    for (const words of getFrames(LONG)) {
      await hearFrame(words)
      await expect(field).toHaveValue(`${LONG_TEXT} ${words}`)
      await expectFullFieldAtItsEnd(field, `after "${words.slice(-20)}"`)
    }
    await stopDictation(canvasElement)
    manualDictation.end()
  },
}

/** The frame that fills the field and turns it to the whole width leaves the end of the text in view. */
export const ShowsTheEndWhenItTurnsWide: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    await startDictation(canvasElement)
    const field = getField(canvasElement)
    const narrowWidth = field.clientWidth
    await hearFrame(LONG_TEXT)
    await expect(field.clientWidth).toBeGreaterThan(narrowWidth)
    await expectFullFieldAtItsEnd(field, 'after the frame')
    await stopDictation(canvasElement)
    manualDictation.end()
  },
}

/** The words that fade in are drawn at the scroll of the field, with the last one in view. */
export const FadesTheNewWordsInView: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    await startDictation(canvasElement)
    const field = getField(canvasElement)
    await waitFor(async () => expect(await getVisibleFraction(field)).toBeGreaterThan(0.9))
    for (const words of getFrames(LONG_TEXT)) {
      manualDictation.writeFrame(words)
      await nextTick()
      const line = canvasElement.querySelector('.dictation-preview__line')!
      for (const fade of line.getAnimations({ subtree: true })) fade.pause()
      await waitForLayout()
      const lastWord = line.lastElementChild!
      await expect(lastWord).toHaveTextContent(words.split(' ').at(-1)!)
      const offset =
        getPointerPosition(field, 0, 0).clientY - getPointerPosition(line, 0, 0).clientY
      await expect(
        Math.abs(offset - field.scrollTop),
        `after "${words.slice(-20)}": pixels between the scroll of the words and of the field`,
      ).toBeLessThanOrEqual(1)
      await waitFor(async () =>
        expect(
          await getVisibleFraction(lastWord),
          `after "${words.slice(-20)}": the visible part of the last word`,
        ).toBeGreaterThan(0.9),
      )
    }
    await expect(getScrollEnd(field)).toBeGreaterThan(0)
    await stopDictation(canvasElement)
    manualDictation.end()
  },
}

function getVisibleLength(canvas: HTMLElement): number {
  const letters = [...canvas.querySelectorAll('.dictation-preview__line > span > span')]
  const waiting = letters.findIndex((letter) =>
    letter.getAnimations().some(({ effect }) => (effect?.getComputedTiming().progress ?? 1) === 0),
  )
  return letters
    .slice(0, waiting < 0 ? letters.length : waiting)
    .reduce((length, { textContent }) => length + textContent.length, 0)
}

/** The words go on appearing between the frames, and a correction hides no word that is there. */
export const CorrectsWordsAsTheyAreSpoken: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    await startDictation(canvasElement)
    const preview = () => canvasElement.querySelector('.dictation-preview')
    let lost = 0
    const getLength = () =>
      preview() ? getVisibleLength(canvasElement) : getField(canvasElement).value.length
    for (const words of SPOKEN_FRAMES) {
      const { length } = getField(canvasElement).value
      await waitFor(() => expect(getLength()).toBeGreaterThanOrEqual(length - 2))
      const before = getLength()
      await hearFrame(words)
      if (preview()) lost = Math.max(lost, before - getVisibleLength(canvasElement))
    }
    await expect(lost, 'letters that went away when a frame arrived').toBeLessThanOrEqual(1)
    await waitFor(() => expect(preview()).toBeNull())
    await expect(getField(canvasElement)).toHaveValue(SPOKEN_FRAMES.at(-1)!)
    await stopDictation(canvasElement)
    manualDictation.end()
  },
}

const getProgress = (letter: Element) => {
  const [animation] = letter.getAnimations()
  return animation ? (animation.effect?.getComputedTiming().progress ?? 0) : 1
}

const getLetters = (canvas: HTMLElement) =>
  [...canvas.querySelectorAll('.dictation-preview__line > span > span')].filter((letter) =>
    letter.textContent.trim(),
  )

function blockPage(duration: number): void {
  const end = performance.now() + duration
  while (performance.now() < end);
}

/** The letters appear in reading order, also when the page was busy and painted the earlier ones late. */
export const TypesInReadingOrder: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    await startDictation(canvasElement)
    manualDictation.writeFrame(LONG)
    await nextTick()
    blockPage(300)
    await waitForLayout()
    await hearFrame(`${LONG} ${LONG}`)
    const preview = () => canvasElement.querySelector('.dictation-preview')
    let overtaking = 0
    while (preview()) {
      const steps = getLetters(canvasElement).map(getProgress)
      overtaking = Math.max(
        overtaking,
        ...steps.map((progress, index) => progress - (steps[index - 1] ?? 1)),
      )
      await waitForLayout()
    }
    await expect(overtaking, 'the lead of a letter over the one before it').toBeLessThan(0.01)
    await stopDictation(canvasElement)
    manualDictation.end()
  },
}

/** A long text that arrives at once makes the field grow line by line, with the letters that appear in its last line. */
export const GrowsWithTheLettersThatAppear: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    await startDictation(canvasElement)
    await hearFrame('Turn')
    const field = getField(canvasElement)
    const waves = canvasElement.querySelector('.dictation-waves')!
    const getRoomUnder = (letter: Element) =>
      getPointerPosition(waves, 0, 0).clientY - getPointerPosition(letter, 0, 1).clientY
    const room = getRoomUnder(getLetters(canvasElement).at(-1)!)
    const height = field.clientHeight
    await hearFrame(LONG_TEXT)
    await expect(field.clientHeight).toBeLessThan(height * 2)
    const rooms: number[] = []
    // Asking every letter for its animation takes longer than a frame, so it is done once.
    const letters = getLetters(canvasElement).flatMap((letter) =>
      letter.getAnimations().map((animation) => ({ letter, animation })),
    )
    let sampledAt = performance.now()
    while (canvasElement.querySelector('.dictation-preview')) {
      const last = letters
        .filter(({ animation }) => (animation.effect?.getComputedTiming().progress ?? 0) > 0.2)
        .at(-1)?.letter
      // The letters go on while the page is busy and the field cannot, so a look after a pause tells nothing.
      const isOnTime = performance.now() - sampledAt < 100
      sampledAt = performance.now()
      if (last && isOnTime) rooms.push(getRoomUnder(last))
      await waitForLayout()
    }
    await expect(rooms).not.toHaveLength(0)
    await expect(Math.min(...rooms)).toBeGreaterThanOrEqual(room - 2)
    await expect(Math.max(...rooms)).toBeLessThan(room + 54)
    await expectFullFieldAtItsEnd(field, 'once every letter is there')
    await stopDictation(canvasElement)
    manualDictation.end()
  },
}

const getBox = (canvas: HTMLElement) => canvas.querySelector('.message-field__box')!

const getSurface = (canvas: HTMLElement) => canvas.querySelector('.message-field__surface')!

/** A long text runs on under its buttons to the lower edge of the field, and the buttons take their taps over it. */
export const RunsOnUnderTheButtons: Story = {
  tags: ['behavior'],
  args: { isOpen: true, text: LONG_TEXT },
  play: async ({ canvasElement }) => {
    const field = getField(canvasElement)
    const clear = await within(canvasElement).findByRole('button', { name: 'Clear' })
    await waitFor(() => expect(clear).toBeVisible())
    const microphone = getAgent(canvasElement, 'Start dictation')
    const getHit = (target: Element, inline: number) => {
      const { clientX, clientY } = getPointerPosition(target, inline, 0.5)
      return document.elementFromPoint(clientX, clientY)
    }
    const fieldEnd = getPointerPosition(field, 0, 1).clientY
    const boxEnd = getPointerPosition(getBox(canvasElement), 0, 1).clientY
    await expect(Math.abs(boxEnd - fieldEnd)).toBeLessThanOrEqual(2)
    await expect(getHit(clear, 0.5)?.closest('button')).toBe(clear)
    await expect(getHit(microphone, 0.5)?.closest('button')).toBe(microphone)
    await expect(getHit(clear, 1.5)).toBe(field)
  },
}

async function dragGrip(canvas: HTMLElement, distances: readonly number[]): Promise<void> {
  const grip = canvas.querySelector('.message-field__grip')!
  const { clientX, clientY } = getPointerPosition(grip, 0.5, 0.5)
  const touch = { pointerId: 1, pointerType: 'touch', clientX }
  await fireEvent.pointerDown(grip, { ...touch, clientY })
  for (const distance of distances) {
    await fireEvent.pointerMove(grip, { ...touch, clientY: clientY + distance })
    await waitForLayout()
  }
}

function restAt(distance: number): readonly number[] {
  // The speed of the finger is measured over the last 100 ms, so one that rests this long makes no flick.
  return Array<number>(9).fill(distance)
}

async function liftGrip(canvas: HTMLElement, distance: number): Promise<void> {
  const clientY = getPointerPosition(getBox(canvas), 0.5, 0).clientY + distance
  await fireEvent.pointerUp(document.body, { pointerId: 1, pointerType: 'touch', clientY })
}

/** The field follows a finger on its grip, springs back from a short drag and closes from a long one. */
export const FollowsAFingerIntoTheButton: Story = {
  tags: ['behavior'],
  args: { isOpen: true, text: LONG_TEXT },
  play: async ({ canvasElement, step }) => {
    const getTop = () => getPointerPosition(getBox(canvasElement), 0, 0).clientY
    await waitFor(() => expect(getAgent(canvasElement, 'Clear')).toBeVisible())
    await waitForLayout()
    const top = getTop()
    await step('drag a little and let go', async () => {
      await dragGrip(canvasElement, [10, ...restAt(20)])
      await expect(getTop()).toBeGreaterThan(top + 5)
      await liftGrip(canvasElement, 0)
      await waitFor(() => expect(getTop()).toBeCloseTo(top, 0))
      await expect(getAgent(canvasElement, 'Send')).toBeVisible()
    })
    await step('drag far and let go', async () => {
      await dragGrip(canvasElement, [30, 60, ...restAt(90)])
      await expect(Math.abs(getTop() - top - 90)).toBeLessThanOrEqual(10)
      await liftGrip(canvasElement, 0)
      await waitFor(() => expect(getAgent(canvasElement, 'Ask')).toBeVisible())
      await expect(getField(canvasElement)).toHaveValue(LONG_TEXT)
    })
    await step('the card ends as the ground of the button', async () => {
      const getCorners = (element: Element) =>
        [0, 1].flatMap((part) => {
          const { clientX, clientY } = getPointerPosition(element, part, part)
          return [Math.round(clientX), Math.round(clientY)]
        })
      await waitFor(() =>
        expect(getCorners(getSurface(canvasElement))).toEqual(
          getCorners(getAgent(canvasElement, 'Ask')),
        ),
      )
    })
  },
}

/** Clear empties the field at once, and the field shrinks to one line through every height between. */
export const ShrinksWhenItIsCleared: Story = {
  tags: ['behavior'],
  args: { isOpen: true, text: LONG_TEXT },
  play: async ({ canvasElement }) => {
    const height = getBox(canvasElement).clientHeight
    await userEvent.click(await within(canvasElement).findByRole('button', { name: 'Clear' }))
    await expect(getField(canvasElement)).toHaveValue('')
    const cleared = canvasElement.querySelector('.cleared-text__box')!
    const fades = cleared.getAnimations({ subtree: true })
    for (const fade of fades) fade.pause()
    const heights = [0, 0.25, 0.5, 0.75, 1].map((part) => {
      for (const fade of fades) {
        fade.currentTime = part * Number(fade.effect!.getComputedTiming().duration)
      }
      const { clientY: top } = getPointerPosition(cleared, 0, 0)
      return getPointerPosition(getBox(canvasElement), 0, 1).clientY - top
    })
    await expect(heights[0]).toBeCloseTo(height + 2, 0)
    await expect(heights.at(-1)).toBeCloseTo(getBox(canvasElement).clientHeight + 2, 0)
    await expect(heights).toEqual([...new Set(heights)].sort((one, other) => other - one))
    for (const fade of fades) fade.finish()
    await waitFor(() => expect(cleared).not.toBeInTheDocument())
  },
}

/** A chat page drawn with a draft longer than six lines is scrolled to where the text goes on. */
export const PinnedShowsTheEndOfALongDraft: Story = {
  tags: ['behavior'],
  args: { isPinned: true, text: LONG_TEXT },
  play: async ({ canvasElement }) => {
    await waitForLayout()
    await expectFullFieldAtItsEnd(getField(canvasElement), 'once drawn')
  },
}

/** A tap that opens the field over a draft longer than the field shows the end of the draft. */
export const OpensAtTheEndOfALongDraft: Story = {
  tags: ['behavior'],
  args: { text: LONG_TEXT },
  play: async ({ canvasElement }) => {
    const field = getField(canvasElement)
    await userEvent.click(getAgent(canvasElement, 'Ask'))
    await waitFor(() => expect(getAgent(canvasElement, 'Send')).toBeVisible())
    await waitForLayout()
    await expectFullFieldAtItsEnd(field, 'once open')
  },
}

/** Typing in the middle of a text that was dictated leaves the scroll where the person put it. */
export const KeepsItsScrollWhileTypingInTheMiddle: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: keyboard } = await import('vitest/browser')
    await startDictation(canvasElement)
    const field = getField(canvasElement)
    await hearFrame(LONG_TEXT)
    await stopDictation(canvasElement)
    manualDictation.end()
    await waitFor(() => expect(canvasElement.querySelector('.dictation-preview')).toBeNull())

    const middle = Math.round(getScrollEnd(field) / 2)
    await expect(middle).toBeGreaterThan(1)
    field.scrollTop = middle
    await keyboard.click(field)
    await expect(field.selectionStart).toBeLessThan(LONG_TEXT.length)
    for (const letter of 'peas') {
      await keyboard.keyboard(letter)
      await waitForLayout()
      await expect(Math.abs(field.scrollTop - middle)).toBeLessThanOrEqual(1)
    }
    await expect(field.value).toHaveLength(LONG_TEXT.length + 4)
    await expect(field.value.endsWith('peas')).toBe(false)
  },
}

/** An edit taken back, which leaves the text as it was dictated, does not move the scroll. */
export const KeepsItsScrollWhenAnEditIsTakenBack: Story = {
  tags: ['behavior'],
  args: DICTATED,
  play: async ({ canvasElement }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: keyboard } = await import('vitest/browser')
    await startDictation(canvasElement)
    const field = getField(canvasElement)
    await hearFrame(LONG_TEXT)
    await stopDictation(canvasElement)
    manualDictation.end()
    await waitFor(() => expect(canvasElement.querySelector('.dictation-preview')).toBeNull())

    const middle = Math.round(getScrollEnd(field) / 2)
    await expect(middle).toBeGreaterThan(1)
    field.scrollTop = middle
    await keyboard.click(field)
    await keyboard.keyboard('x')
    await waitForLayout()
    await expect(field.value).toHaveLength(LONG_TEXT.length + 1)
    await keyboard.keyboard('{Backspace}')
    await waitForLayout()
    await expect(field).toHaveValue(LONG_TEXT)
    await expect(Math.abs(field.scrollTop - middle)).toBeLessThanOrEqual(1)
  },
}
