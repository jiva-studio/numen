/**
 * Every situation a slider has to survive. Also the test corpus: each story is
 * run in a browser by `@storybook/addon-vitest`.
 *
 * A slider draws no number of its own, so the difficult cases are its
 * surroundings: its label, the displayed value, and the width left for the track.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor } from 'storybook/test'
import { ref } from 'vue'
import Slider from './Slider.vue'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'

interface Knobs {
  value: number
  min: number
  max: number
  step: number
  isDisabled: boolean
  label: string
  width: string
  onCommit?: (value: number) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Common/Controls/Slider',
  component: Slider,
  parameters: { layout: 'centered' },
  argTypes: {
    value: { control: 'number' },
    min: { control: 'number' },
    max: { control: 'number' },
    step: { control: 'number' },
    isDisabled: { control: 'boolean' },
    label: { control: 'text' },
    width: { control: 'text' },
  },
  args: {
    value: 40,
    min: 0,
    max: 100,
    step: 1,
    isDisabled: false,
    label: 'Overdue share',
    width: '12rem',
  },
  render: (args) => ({
    components: { Slider },
    setup: () => {
      const share = ref(args.value)
      return { args, share }
    },
    template: `
      <div style="display: flex; align-items: center; gap: 0.625rem; padding: 2rem">
        <span id="slider-label">{{ args.label }}</span>
        <div :style="{ inlineSize: args.width }">
          <Slider
            v-model="share"
            aria-labelledby="slider-label"
            :min="args.min"
            :max="args.max"
            :step="args.step"
            :is-disabled="args.isDisabled"
            @commit="args.onCommit?.($event)"
          />
        </div>
        <span style="font-variant-numeric: tabular-nums">{{ share }}%</span>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const handle = (canvas: HTMLElement): HTMLElement => {
  const found = canvas.querySelector<HTMLElement>('[role="slider"]')
  if (!found) throw new Error('no slider')
  return found
}

const getValueNow = (canvas: HTMLElement): string | null =>
  handle(canvas).getAttribute('aria-valuenow')

/** A share of a session, part of the way along its track. */
export const ASlider: Story = {}

/** The handle at the near end, where the track is empty behind it. */
export const AtTheStart: Story = { args: { value: 0 } }

/** The handle at the far end, where the track is full. */
export const AtTheEnd: Story = { args: { value: 100 } }

/** A step coarse enough that the handle lands on few places. */
export const ACoarseStep: Story = { args: { step: 25, value: 50 } }

/** A range that is neither nought to a hundred nor a whole number of steps. */
export const AnotherRange: Story = { args: { min: 5, max: 8, step: 1, value: 6 } }

/**
 * A value the ends do not hold. The handle is drawn at the end whatever it is
 * given, so the figure beside it and what it announces stand at that end too.
 */
export const PastTheEnd: Story = {
  args: { value: 90, max: 50 },
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('50'))
    await expect(canvasElement.textContent).toContain('50%')
  },
}

/** A value under the floor, which the handle is not drawn under either. */
export const UnderTheFloor: Story = {
  args: { value: -20 },
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('0'))
    await expect(canvasElement.textContent).toContain('0%')
  },
}

/**
 * A maximum that is not a multiple of the step. The handle moves to it, and a
 * step back returns to the value the step up started from.
 */
export const AStepAtTheCeiling: Story = {
  tags: ['behavior'],
  args: { min: 0, max: 10, step: 3, value: 9 },
  play: async ({ canvasElement }) => {
    await userEvent.tab()
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('10'))

    await userEvent.keyboard('{ArrowLeft}')
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('9'))
  },
}

/** A track in a narrow box. */
export const ANarrowBox: Story = { args: { width: '4rem' } }

/** A name in another script, and a name far longer than anything a setting is called. */
export const AwkwardText: Story = {
  render: (args) => ({
    components: { Slider },
    setup: () => ({
      args,
      rows: ref([RUSSIAN, LONG].map((label) => ({ label, share: args.value }))),
    }),
    template: `
      <div style="display: flex; flex-direction: column; gap: 1rem; padding: 2rem">
        <div v-for="(row, at) in rows" :key="at" style="display: flex; align-items: center; gap: 0.625rem">
          <span :id="'slider-label-' + at">{{ row.label }}</span>
          <div :style="{ flex: 'none', inlineSize: args.width }">
            <Slider
              v-model="row.share"
              :aria-labelledby="'slider-label-' + at"
              :min="args.min"
              :max="args.max"
              :step="args.step"
              :is-disabled="args.isDisabled"
            />
          </div>
          <span style="font-variant-numeric: tabular-nums">{{ row.share }}%</span>
        </div>
      </div>
    `,
  }),
}

/** A slider that cannot be moved. */
export const Disabled: Story = { args: { isDisabled: true } }

/** It is announced as a slider standing at a value, and takes its name from the words beside it. */
export const AnnouncedAsASlider: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const control = handle(canvasElement)
    await expect(control.getAttribute('role')).toBe('slider')
    await expect(control.getAttribute('aria-labelledby')).toBe('slider-label')
    await expect(control.getAttribute('aria-orientation')).toBe('horizontal')
    await expect(control.getAttribute('aria-valuemin')).toBe('0')
    await expect(control.getAttribute('aria-valuemax')).toBe('100')
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('40'))
  },
}

/** The arrows move it a step, and home and end take it to the ends. */
export const TheKeyboardMovesIt: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const control = handle(canvasElement)

    await userEvent.tab()
    await expect(document.activeElement).toBe(control)

    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('41'))

    await userEvent.keyboard('{ArrowLeft}{ArrowLeft}')
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('39'))

    await userEvent.keyboard('{End}')
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('100'))

    await userEvent.keyboard('{Home}')
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('0'))
  },
}

export const TheFigureIsReadOutAdjacentToIt: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    await expect(handle(canvasElement).textContent).toBe('')
    await expect(canvasElement.textContent).toContain('40%')

    await userEvent.tab()
    await userEvent.keyboard('{End}')
    await waitFor(() => expect(canvasElement.textContent).toContain('100%'))
  },
}

/**
 * A key walk commits once, when the key is released, not at each position it
 * passed.
 */
export const CommitsWhenTheKeyIsLetGo: Story = {
  tags: ['behavior'],
  render: (args) => ({
    components: { Slider },
    setup: () => {
      const share = ref(args.value)
      const rests = ref<number[]>([])
      return { args, share, rests }
    },
    template: `
      <div style="display: flex; align-items: center; gap: 0.625rem; padding: 2rem">
        <span id="slider-label">{{ args.label }}</span>
        <div :style="{ inlineSize: args.width }">
          <Slider
            v-model="share"
            aria-labelledby="slider-label"
            :min="args.min"
            :max="args.max"
            :step="args.step"
            @commit="rests.push($event)"
          />
        </div>
        <span data-slot="rests">{{ rests.join(' ') }}</span>
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const rests = () => canvasElement.querySelector('[data-slot="rests"]')?.textContent

    await userEvent.tab()
    await userEvent.keyboard('{ArrowRight>3/}')
    await waitFor(() => expect(getValueNow(canvasElement)).toBe('43'))
    await waitFor(() => expect(rests()).toBe('43'))

    await userEvent.keyboard('{End}')
    await waitFor(() => expect(rests()).toBe('43 100'))
  },
}

/** A key walk emits the place it rests at, once. */
export const EmitsWhereTheHandleRests: Story = {
  tags: ['behavior'],
  args: { onCommit: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.tab()
    await userEvent.keyboard('{ArrowRight>3/}')
    await waitFor(() => expect(args.onCommit).toHaveBeenCalledWith(43))
    await expect(args.onCommit).toHaveBeenCalledTimes(1)

    await userEvent.keyboard('{End}')
    await waitFor(() => expect(args.onCommit).toHaveBeenLastCalledWith(100))
    await expect(getValueNow(canvasElement)).toBe('100')
  },
}

export const DisabledTakesNoKeyboard: Story = {
  tags: ['behavior'],
  args: { isDisabled: true },
  play: async ({ canvasElement }) => {
    const control = handle(canvasElement)
    await userEvent.tab()
    await expect(document.activeElement).not.toBe(control)
  },
}
