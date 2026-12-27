/**
 * Every situation a switch has to survive. Also the test corpus: each story is
 * run in a browser by `@storybook/addon-vitest`.
 *
 * A switch draws no words of its own, so what is awkward about it is the name
 * beside it and the keyboard reaching it.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor } from 'storybook/test'
import { ref } from 'vue'
import Switch from './Switch.vue'
import { LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'

interface Knobs {
  isOn: boolean
  isDisabled: boolean
  label: string
  onChange?: (value: boolean) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Common/Controls/Switch',
  component: Switch,
  parameters: { layout: 'centered' },
  argTypes: {
    isOn: { control: 'boolean' },
    isDisabled: { control: 'boolean' },
    label: { control: 'text' },
  },
  args: { isOn: true, isDisabled: false, label: 'Show the grid' },
  render: (args) => ({
    components: { Switch },
    setup: () => {
      const isOn = ref(args.isOn)
      const onChange = (value: boolean): void => {
        isOn.value = value
        args.onChange?.(value)
      }
      return { args, isOn, onChange }
    },
    // A switch is not a form control, so a label around it is empty: the
    // words beside it are pointed at instead, which is how a window does it.
    template: `
      <div style="display: flex; align-items: center; gap: 0.625rem; padding: 2rem; inline-size: 20rem">
        <Switch :model-value="isOn" :is-disabled="args.isDisabled" aria-labelledby="switch-label" @update:model-value="onChange" />
        <span id="switch-label" style="min-inline-size: 0; overflow-wrap: anywhere">{{ args.label }}</span>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const getSwitch = (canvas: HTMLElement): HTMLElement => {
  const found = canvas.querySelector<HTMLElement>('[role="switch"]')
  if (!found) throw new Error('no switch')
  return found
}

export const ASwitch: Story = {}

export const Off: Story = { args: { isOn: false } }

/** Each press hands on the state it turns the switch to. */
export const HandsOnTheNewState: Story = {
  tags: ['behavior'],
  args: { isOn: false, onChange: fn() },
  play: async ({ canvasElement, args }) => {
    const control = getSwitch(canvasElement)

    await userEvent.click(control)
    await expect(args.onChange).toHaveBeenLastCalledWith(true)

    await userEvent.click(control)
    await expect(args.onChange).toHaveBeenLastCalledWith(false)
    await expect(args.onChange).toHaveBeenCalledTimes(2)
  },
}

/** A switch that cannot be toggled. */
export const Disabled: Story = { args: { isDisabled: true } }

/**
 * A write in flight: the parent keeps the old value for a while and then passes the new one.
 * The switch reads busy and keeps its state on the press, and turns when the value arrives.
 */
export const BusyUntilTheAnswer: Story = {
  render: () => ({
    components: { Switch },
    setup: () => {
      const isOn = ref(true)
      const isBusy = ref(false)
      const onChange = (value: boolean): void => {
        isBusy.value = true
        setTimeout(() => {
          isOn.value = value
          isBusy.value = false
        }, 300)
      }
      return { isOn, isBusy, onChange }
    },
    template: `<div style="padding: 2rem"><Switch :model-value="isOn" :is-busy="isBusy" aria-label="Busy" @update:model-value="onChange" /></div>`,
  }),
  play: async ({ canvasElement }) => {
    const control = getSwitch(canvasElement)

    await userEvent.click(control)
    await waitFor(() => expect(control.getAttribute('aria-busy')).toBe('true'))
    // Pressed and waiting: nothing has changed.
    await expect(control.getAttribute('aria-checked')).toBe('true')

    await waitFor(() => expect(control.getAttribute('aria-checked')).toBe('false'))
    await waitFor(() => expect(control.getAttribute('aria-busy')).not.toBe('true'))
  },
}

/** A name in another script, a name far longer than a setting is called, and one with nothing to break at. */
export const AwkwardText: Story = {
  render: (args) => ({
    components: { Switch },
    setup: () => ({
      args,
      rows: ref([RUSSIAN, LONG, UNBREAKABLE].map((label) => ({ label, isOn: args.isOn }))),
    }),
    template: `
      <div style="display: flex; flex-direction: column; gap: 1rem; padding: 2rem; inline-size: 20rem">
        <div v-for="(row, at) in rows" :key="at" style="display: flex; align-items: center; gap: 0.625rem">
          <Switch v-model="row.isOn" :is-disabled="args.isDisabled" :aria-labelledby="'switch-label-' + at" />
          <span :id="'switch-label-' + at" style="min-inline-size: 0; overflow-wrap: anywhere">{{ row.label }}</span>
        </div>
      </div>
    `,
  }),
}

/**
 * No name at all. The keyboard rule is off here because this is a switch with
 * nothing to read out, which is the whole of what the story draws.
 */
export const NoTextAtAll: Story = { args: { label: '' }, parameters: { reach: false } }

/** The space bar toggles it, and the focus ring shows keyboard focus. */
export const TheSpaceBarTurnsIt: Story = {
  tags: ['behavior'],
  args: { isOn: false },
  play: async ({ canvasElement }) => {
    const control = getSwitch(canvasElement)

    await userEvent.tab()
    await expect(document.activeElement).toBe(control)

    await userEvent.keyboard(' ')
    await expect(control.getAttribute('aria-checked')).toBe('true')

    await userEvent.keyboard(' ')
    await expect(control.getAttribute('aria-checked')).toBe('false')
  },
}

export const DisabledTakesNoKeyboard: Story = {
  tags: ['behavior'],
  args: { isDisabled: true },
  play: async ({ canvasElement }) => {
    const control = getSwitch(canvasElement)
    await userEvent.tab()
    await expect(document.activeElement).not.toBe(control)
  },
}
