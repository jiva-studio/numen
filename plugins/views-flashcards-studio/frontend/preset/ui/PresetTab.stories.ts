/**
 * The preset tab: the goal, the curve plot, the backlog plot below it, and the
 * rows of settings derived from the curve. These stories cover what only a
 * browser can verify: the readout under the knob, the bubble above it, the
 * keyboard focus and the pointer drag.
 */
import { getPointerPosition } from '@numen/ui/testing'
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import PresetTab from './PresetTab.vue'
import { createPresetTab, renderPreset, type Knobs } from '../fixtures/presetTab'
import { t } from '../../lib/t'
import { formatBacklogDays, formatBuys, formatGoalValue } from '../lib/formatPreset'

const bothWays = (args: Knobs) => ({
  components: { PresetTab },
  setup: () => ({
    answered: createPresetTab({ ...args, isHonest: true, isWaiting: false }),
    waiting: createPresetTab({ ...args, isHonest: false, isWaiting: true }),
  }),
  template: `
    <div class="numen" style="height:100vh;overflow:auto;background:var(--numen-surface)">
      <div data-tab="answered" style="inline-size:40rem"><PresetTab :state="answered" /></div>
      <div data-tab="waiting" style="inline-size:40rem"><PresetTab :state="waiting" /></div>
    </div>
  `,
})

const getTabs = (canvas: HTMLElement): readonly HTMLElement[] =>
  Array.from(canvas.querySelectorAll<HTMLElement>('[data-tab]'))

const getRooms = (tab: HTMLElement): readonly HTMLElement[] =>
  Array.from(tab.querySelectorAll<HTMLElement>('[data-control="room"]'))

const meta: Meta<Knobs> = {
  title: 'Plugins/Flashcards Studio/Preset',
  component: PresetTab,
  parameters: { layout: 'fullscreen' },
  argTypes: {
    place: { control: { type: 'range', min: 0, max: 3, step: 1 } },
    goal: { control: 'inline-radio', options: ['minutes', 'retention', 'date'] },
    isWaiting: { control: 'boolean' },
    isHonest: { control: 'boolean' },
  },
  args: { place: 2, goal: 'minutes', isWaiting: false, isHonest: true },
  render: renderPreset,
}

export default meta
type Story = StoryObj<Knobs>

const getImage = (canvas: HTMLElement): SVGSVGElement =>
  within(canvas).getByRole('slider', { name: t('preset.knob') }) as unknown as SVGSVGElement

const getBubbleLine = (value: number): string =>
  formatBuys('minutes', {
    value,
    reviews: 0,
    minutes: 0,
    horizon: 7,
    clears: null,
    short: 0,
    cards: 400,
  })[0]!

/**
 * The knob moved to either end of its grid with the keyboard: the readout under
 * the knob and the bubble above it show the value at each end.
 */
export const TheKnobMovesToEitherEnd: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const picture = getImage(canvasElement)
    picture.focus()
    await expect(picture).toHaveFocus()

    for (const [key, value] of [
      ['{Home}', 0],
      ['{End}', 30],
    ] as const) {
      await userEvent.keyboard(key)
      await waitFor(() => expect(picture).toHaveAttribute('aria-valuenow', String(value)))

      await expect(within(canvasElement).getByText(formatGoalValue('minutes', value))).toBeVisible()
      await expect(within(canvasElement).getByText(getBubbleLine(value))).toBeVisible()
    }
  },
}

/**
 * With the answer in, the backlog is drawn with its two axes labelled and the days
 * of the run; while the answer is pending there is no backlog.
 */
export const TheBacklogIsDrawnWithTheAnswer: Story = {
  render: bothWays,
  play: async ({ canvasElement }) => {
    const [answered, waiting] = getTabs(canvasElement)
    const canvas = within(answered!)
    await expect(canvas.getByText(t('preset.cardsOverdue'))).toBeVisible()
    await expect(canvas.getByText(t('preset.daysFromToday'))).toBeVisible()
    await expect(canvas.getByText(formatBacklogDays(1))).toBeVisible()
    await expect(canvas.getByText(formatBacklogDays(7))).toBeVisible()

    await expect(answered!.querySelectorAll('[data-backlog="picture"]')).toHaveLength(1)
    await expect(waiting!.querySelectorAll('[data-backlog="picture"]')).toHaveLength(0)
  },
}

/** The curve response is pending: the waiting text replaces the plot, and the settings are still there. */
export const WaitingForAnAnswer: Story = {
  args: { isHonest: false, isWaiting: true },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    canvas.getByText(t('preset.waiting'))
    await expect(canvas.queryByRole('slider', { name: t('preset.knob') })).toBeNull()
    await expect(getRooms(canvasElement).length).toBeGreaterThan(0)
    await expect(canvas.getByRole('region', { name: t('preset.settings') })).toBeVisible()
  },
}

/** Settings that could not be written: the reason, the file read again, and the settings given up. */
export const SettingsNotSaved: Story = {
  args: {
    errorMessage: t('preset.unwritten'),
    hasUnsavedSettings: true,
    takeFile: fn(),
  },
  play: async ({ args, canvasElement }) => {
    const strip = within(canvasElement).getByRole('alert')
    await expect(strip).toHaveTextContent(t('preset.unwritten'))
    await expect(within(strip).getByRole('button', { name: t('preset.reload') })).toBeVisible()
    await userEvent.click(within(strip).getByRole('button', { name: t('file.takeDisk') }))
    await expect(args.takeFile).toHaveBeenCalledOnce()
  },
}

/** Settings that were not written over a file changed on disk. */
export const ChangedOnDisk: Story = {
  args: { hasExternalChange: true, hasUnsavedSettings: true, takeFile: fn() },
  play: async ({ args, canvasElement }) => {
    const strip = within(canvasElement).getByRole('status')
    await expect(strip).toHaveTextContent(t('preset.changed'))
    await userEvent.click(within(strip).getByRole('button', { name: t('file.takeDisk') }))
    await expect(args.takeFile).toHaveBeenCalledOnce()
  },
}

/** The keyboard reaches the knob by Tab, and the arrow keys then move it. */
export const TheKnobTakesTheKeyboardFocus: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const picture = getImage(canvasElement)
    const was = picture.getAttribute('aria-valuenow')

    for (let press = 0; press < 12 && document.activeElement !== picture; press += 1) {
      await userEvent.tab()
    }
    await waitFor(() => expect(picture).toHaveFocus())

    await userEvent.keyboard('{End}')
    await waitFor(() => expect(picture.getAttribute('aria-valuenow')).not.toBe(was))
  },
}

/**
 * The knob is dragged and not only moved with the arrow keys. The plot reads the
 * pointer position from its own element: the pointer coordinates relative to the
 * screen, and the pointer capture that keeps the drag on the element after the
 * pointer leaves it. Only a browser provides both, so only a browser can verify
 * that the element receives the pointer events.
 */
export const TheKnobFollowsThePointer: Story = {
  tags: ['behavior'],
  args: { place: 3 },
  play: async ({ canvasElement }) => {
    const picture = getImage(canvasElement)
    const was = picture.getAttribute('aria-valuenow')

    // The element answers for the pointer: without a screen matrix nothing can
    // be read off it, and without capture the drag is lost the moment the
    // pointer leaves the knob.
    await expect(picture.getScreenCTM?.()).not.toBeNull()

    const coords = (share: number) => ({
      ...getPointerPosition(picture, share),
      pointerId: 1,
      isPrimary: true,
      bubbles: true,
      cancelable: true,
    })

    picture.dispatchEvent(new PointerEvent('pointerdown', { ...coords(0.1), button: 0 }))
    picture.dispatchEvent(new PointerEvent('pointermove', coords(0.9)))
    picture.dispatchEvent(new PointerEvent('pointerup', coords(0.9)))

    await waitFor(() => expect(picture.getAttribute('aria-valuenow')).not.toBe(was))
  },
}
