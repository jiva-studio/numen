/**
 * What the field does with what is typed into it.
 *
 * The negatives matter most: a line that is not a number is not discarded and
 * is not handed on, and a number past the bounds is neither.
 */
import { flushPromises, mount } from '@vue/test-utils'
import { h } from 'vue'
import { describe, expect, it } from 'vitest'
import NumberField from './NumberField.vue'

type FieldProps = InstanceType<typeof NumberField>['$props']

const mountField = (props: Partial<FieldProps> = {}) =>
  mount(NumberField, {
    props: { modelValue: 20, min: 0, max: 240, step: 5, ...props },
  })

const getEmittedEvents = (field: ReturnType<typeof mountField>): readonly unknown[] =>
  (field.emitted('update:modelValue') ?? []).map((response) => (response as unknown[])[0])

const COMPOSING = [
  { mark: 'isComposing', init: { isComposing: true } },
  { mark: 'keyCode 229', init: { keyCode: 229 } },
]

describe('what is typed', () => {
  it('remains as it was typed while it is being typed', async () => {
    const field = mountField()
    await field.get('input').setValue('12x')

    expect(field.get('input').element.value).toBe('12x')
    expect(getEmittedEvents(field)).toEqual([])
  })

  it('is marked where nothing further would make a number of it', async () => {
    const field = mountField()
    await field.get('input').setValue('twenty')
    expect(field.get('input').attributes('aria-invalid')).toBe('true')
  })

  it('is left unmarked while a number could still be typed out of it', async () => {
    const field = mountField()
    await field.get('input').setValue('1.')
    expect(field.get('input').attributes('aria-invalid')).toBeUndefined()
  })

  it('is handed on as soon as it is a number the bounds allow', async () => {
    const field = mountField()
    await field.get('input').setValue('45')
    expect(getEmittedEvents(field)).toEqual([45])
  })

  it('holds no number at all once the field is emptied', async () => {
    const field = mountField()
    await field.get('input').setValue('')
    expect(getEmittedEvents(field)).toEqual([null])
  })

  it('marks a thousands group and passes nothing on', async () => {
    const field = mountField()
    await field.get('input').setValue('1,200')

    expect(field.get('input').attributes('aria-invalid')).toBe('true')
    expect(getEmittedEvents(field)).toEqual([])
  })
})

describe('a number between two places the step lays', () => {
  it('passes nothing on while active there', async () => {
    const field = mountField()
    await field.get('input').setValue('13')

    expect(field.get('input').element.value).toBe('13')
    expect(getEmittedEvents(field)).toEqual([])
  })

  it('is brought onto a place of the step once the field is left', async () => {
    const field = mountField()
    await field.get('input').setValue('13')
    await field.get('input').trigger('blur')

    expect(getEmittedEvents(field)).toEqual([15])
    expect(field.get('input').element.value).toBe('15')
  })

  it('leaves an arrow key standing on a place of the step', async () => {
    const field = mountField({ modelValue: 10 })
    await field.get('input').setValue('13')
    await field.get('input').trigger('keydown', { key: 'ArrowUp' })

    expect(getEmittedEvents(field)).toEqual([20])
    expect(field.get('input').element.value).toBe('20')
  })
})

describe('the bounds', () => {
  it('marks a number past them and passes nothing on', async () => {
    const field = mountField()
    await field.get('input').setValue('900')

    expect(field.get('input').element.value).toBe('900')
    expect(field.get('input').attributes('aria-invalid')).toBe('true')
    expect(getEmittedEvents(field)).toEqual([])
  })

  it('brings what remains there inside them once the field is left', async () => {
    const field = mountField()
    await field.get('input').setValue('900')
    await field.get('input').trigger('blur')

    expect(getEmittedEvents(field)).toEqual([240])
    expect(field.get('input').element.value).toBe('240')
    expect(field.get('input').attributes('aria-invalid')).toBeUndefined()
  })

  it('leaves no line that is not a number standing once the field is left', async () => {
    const field = mountField()
    await field.get('input').setValue('twenty')
    await field.get('input').trigger('blur')

    expect(field.get('input').element.value).toBe('')
    expect(getEmittedEvents(field)).toEqual([null])
  })
})

// A caller that narrows the allowed bounds does so under an existing number. The
// user did not type that number, so nothing is marked.
describe('the bounds moving under the number', () => {
  it('brings the number in, writes it out, and marks nothing', async () => {
    const field = mountField({ modelValue: 200 })
    await field.setProps({ max: 10 })

    expect(getEmittedEvents(field)).toEqual([10])
    expect(field.get('input').element.value).toBe('10')
    expect(field.get('input').attributes('aria-valuenow')).toBe('10')
    expect(field.get('input').attributes('aria-invalid')).toBeUndefined()
  })

  it('brings a number under a floor that rose up to it', async () => {
    const field = mountField({ modelValue: 20 })
    await field.setProps({ min: 100 })

    expect(getEmittedEvents(field)).toEqual([100])
    expect(field.get('input').element.value).toBe('100')
  })

  it('brings in a number the bounds it opened on never retained', () => {
    const field = mountField({ modelValue: 900 })
    expect(field.get('input').element.value).toBe('240')
    expect(getEmittedEvents(field)).toEqual([240])
  })
})

describe('the arrow keys', () => {
  it('move the number one step', async () => {
    const field = mountField()
    await field.get('input').trigger('keydown', { key: 'ArrowUp' })
    expect(getEmittedEvents(field)).toEqual([25])
    expect(field.get('input').element.value).toBe('25')
  })

  it('stop at the bounds', async () => {
    const field = mountField({ modelValue: 2 })
    await field.get('input').trigger('keydown', { key: 'ArrowDown' })
    await field.get('input').trigger('keydown', { key: 'ArrowDown' })

    expect(getEmittedEvents(field)).toEqual([0])
    expect(field.get('input').element.value).toBe('0')
  })

  it('leave a number written to the places its step is written to', async () => {
    const field = mountField({ modelValue: 0.81, min: 0.7, max: 0.99, step: 0.01 })
    await field.get('input').trigger('keydown', { key: 'ArrowUp' })

    expect(getEmittedEvents(field)).toEqual([0.82])
    expect(field.get('input').element.value).toBe('0.82')
  })

  it('leave a field that cannot be typed into at its current position', async () => {
    const field = mountField({ isDisabled: true })
    await field.get('input').trigger('keydown', { key: 'ArrowUp' })
    expect(getEmittedEvents(field)).toEqual([])
  })
})

// A spin button answers six keys, and a field answering two of them is a
// control the keyboard cannot reach the ends of.
describe('the other keys a spin button answers', () => {
  it('takes the number to the ends under home and end', async () => {
    const field = mountField()
    await field.get('input').trigger('keydown', { key: 'End' })
    expect(field.get('input').element.value).toBe('240')

    await field.get('input').trigger('keydown', { key: 'Home' })
    expect(field.get('input').element.value).toBe('0')
    expect(getEmittedEvents(field)).toEqual([240, 0])
  })

  it('moves ten steps under the page keys, and stops at the bounds', async () => {
    const field = mountField({ modelValue: 100 })
    await field.get('input').trigger('keydown', { key: 'PageDown' })
    expect(field.get('input').element.value).toBe('50')

    await field.get('input').trigger('keydown', { key: 'PageUp' })
    expect(field.get('input').element.value).toBe('100')

    await field.get('input').trigger('keydown', { key: 'PageDown' })
    await field.get('input').trigger('keydown', { key: 'PageDown' })
    await field.get('input').trigger('keydown', { key: 'PageDown' })
    expect(field.get('input').element.value).toBe('0')
  })

  it('leaves a field that cannot be typed into at its current position', async () => {
    const field = mountField({ isDisabled: true })
    await field.get('input').trigger('keydown', { key: 'End' })
    await field.get('input').trigger('keydown', { key: 'PageUp' })
    expect(getEmittedEvents(field)).toEqual([])
  })

  it('leaves a key it does not answer to the field it is typed into', async () => {
    const field = mountField()
    await field.get('input').trigger('keydown', { key: 'a' })
    expect(getEmittedEvents(field)).toEqual([])
    expect(field.get('input').element.value).toBe('20')
  })
})

// A caller writes its value when the field commits, so a field left alone
// is a field that has committed nowhere.
describe('leaving the field', () => {
  /** Every number the field has come to rest at, in the order it rested at them. */
  const getCommits = (field: ReturnType<typeof mountField>): readonly unknown[] =>
    (field.emitted('commit') ?? []).map((response) => (response as unknown[])[0])

  it('says nothing where nothing was typed into it', async () => {
    const field = mountField()
    await field.get('input').trigger('blur')
    await field.get('input').trigger('focus')
    await field.get('input').trigger('blur')

    expect(getCommits(field)).toEqual([])
  })

  it('says nothing where what was typed came to the number already standing', async () => {
    const field = mountField()
    await field.get('input').setValue('20')
    await field.get('input').trigger('blur')

    expect(getCommits(field)).toEqual([])
  })

  it('says it where the number the field evaluates to rest at is another one', async () => {
    const field = mountField()
    await field.get('input').setValue('45')
    await field.get('input').trigger('blur')
    await field.get('input').trigger('blur')

    expect(getCommits(field)).toEqual([45])
  })

  it('says nothing where a number set from outside is the one it is left at', async () => {
    const field = mountField()
    await field.setProps({ modelValue: 60 })
    await field.get('input').trigger('blur')

    expect(getCommits(field)).toEqual([])
  })
})

describe('what a screen reader receives', () => {
  it('is a number with bounds, and where in them it remains', () => {
    const input = mountField().get('input')
    expect(input.attributes('role')).toBe('spinbutton')
    expect(input.attributes('aria-valuemin')).toBe('0')
    expect(input.attributes('aria-valuemax')).toBe('240')
    expect(input.attributes('aria-valuenow')).toBe('20')
  })

  it('says no number remains there where none does', () => {
    const input = mountField({ modelValue: null }).get('input')
    expect(input.attributes('aria-valuenow')).toBeUndefined()
    expect(input.element.value).toBe('')
  })

  it('says nothing of its own where the number in force is what remains there', () => {
    expect(mountField().get('input').attributes('aria-valuetext')).toBeUndefined()
  })

  // The visible text is exposed through aria-valuetext, so assistive technology
  // reads what a sighted user sees.
  it('reads out a line that is no number, where no number remains with it', async () => {
    const field = mountField({ modelValue: null })
    await field.get('input').setValue('twenty')
    const input = field.get('input')

    expect(input.attributes('aria-invalid')).toBe('true')
    expect(input.attributes('aria-valuenow')).toBeUndefined()
    expect(input.attributes('aria-valuetext')).toBe('twenty')
  })

  it('reads out a number past the bounds, which are returned alongside it', async () => {
    const field = mountField()
    await field.get('input').setValue('900')
    const input = field.get('input')

    expect(input.attributes('aria-valuetext')).toBe('900')
    expect(input.attributes('aria-valuemax')).toBe('240')
  })
})

describe('a number set from outside', () => {
  it('is written into the field', async () => {
    const field = mountField()
    await field.setProps({ modelValue: 60 })
    expect(field.get('input').element.value).toBe('60')
  })

  it('leaves what is being typed alone where it means that number already', async () => {
    const field = mountField()
    await field.get('input').setValue('60.0')
    await field.setProps({ modelValue: 60 })
    expect(field.get('input').element.value).toBe('60.0')
  })

  // emptied whatever is standing in it.
  it('empties the field where the number is taken away under invalid text', async () => {
    const field = mountField()
    await field.get('input').setValue('twenty')
    await field.setProps({ modelValue: null })

    expect(field.get('input').element.value).toBe('')
    expect(field.get('input').attributes('aria-invalid')).toBeUndefined()
    expect(field.get('input').attributes('aria-valuetext')).toBeUndefined()
  })
})

/**
 * A field whose caller holds the value and may refuse one.
 *
 * Passing the value and the listener both leaves the value the caller's: what
 * caller holds after it.
 */
describe('a field the caller holds the value of', () => {
  const mountControlledField = (isRejected: (val: number | null) => boolean) => {
    let inForce: number | null = 20
    const field = mount(NumberField, {
      props: {
        modelValue: inForce,
        min: 0,
        max: 240,
        step: 5,
        'onUpdate:modelValue': async (val: number | null) => {
          if (isRejected(val)) return
          inForce = val
          await field.setProps({ modelValue: inForce })
        },
      },
    })
    return field
  }

  it('relies on the number the caller holds where the caller refuses one', async () => {
    const field = mountControlledField((val) => val === null)
    await field.get('input').setValue('')
    await field.get('input').trigger('blur')
    await field.vm.$nextTick()

    expect(field.get('input').element.value).toBe('20')
  })

  it('relies on the number the caller took where the caller took one', async () => {
    const field = mountControlledField((val) => val === null)
    await field.get('input').setValue('45')
    await field.get('input').trigger('blur')
    await field.vm.$nextTick()

    expect(field.get('input').element.value).toBe('45')
  })
})

describe('what the field is called', () => {
  it('is named by a label pointing at the id it is given', () => {
    const named = mount(
      () => [h('label', { for: 'minutes' }, 'Minutes a day'), h(NumberField, { id: 'minutes' })],
      { attachTo: document.body },
    )
    const field = named.get<HTMLInputElement>('input').element

    expect([...(field.labels ?? [])].map((label) => label.textContent)).toEqual(['Minutes a day'])
    named.unmount()
  })

  it('makes up an id of its own where it is given none, and no two alike', () => {
    const pair = mount(() => h('div', [h(NumberField, {}), h(NumberField, {})]))
    const ids = pair.findAll('input').map((field) => field.attributes('id'))

    expect(ids.every(Boolean)).toBe(true)
    expect(new Set(ids).size).toBe(2)
  })
})

describe('the Enter key', () => {
  it('commits the typed number and keeps the focus in the field', async () => {
    const field = mountField({ modelValue: 20 })
    await field.get('input').setValue('45')
    await field.get('input').trigger('keydown', { key: 'Enter' })
    await flushPromises()

    expect(getEmittedEvents(field).at(-1)).toBe(45)
    expect(field.emitted('commit')).toEqual([[45]])
  })

  it('brings a number off a place of the step onto one', async () => {
    const field = mountField({ modelValue: 20 })
    await field.get('input').setValue('47')
    await field.get('input').trigger('keydown', { key: 'Enter' })
    await flushPromises()

    expect(field.get('input').element.value).toBe('45')
  })

  it.each(COMPOSING)(
    'does not commit when Enter confirms a composition ($mark)',
    async ({ init }) => {
      const field = mountField({ modelValue: 20 })
      await field.get('input').setValue('45')
      await field.get('input').trigger('keydown', { key: 'Enter', ...init })
      await flushPromises()

      expect(field.emitted('commit')).toBeUndefined()
    },
  )
})

describe('what a caller reaches the field by', () => {
  it('exposes the element itself', () => {
    const field = mountField()
    expect(field.vm.element).toBe(field.get('input').element)
  })

  it('takes the keyboard when the caller asks for it', () => {
    const field = mount(NumberField, {
      attachTo: document.body,
      props: { modelValue: 20, min: 0, max: 240, step: 5 },
    })
    field.vm.focus()
    expect(document.activeElement).toBe(field.get('input').element)
    field.unmount()
  })
})
