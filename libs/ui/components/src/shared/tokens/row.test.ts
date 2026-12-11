/**
 * The fields and choosers a row of settings is made of stand at the one height
 * the row names.
 *
 * The height is a class, so it is read off the class and not off a measurement:
 * nothing here lays anything out.
 */
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { NumberField } from '../ui/number-field'
import { SegmentedControl } from '../ui/segmented'
import { Select } from '../ui/select'

/** The height a row of controls shares, as the utility that paints it. */
const ROW = 'h-action'

const CHOICES = [
  { id: 'one', text: 'One' },
  { id: 'other', text: 'Other' },
]

describe('the height a row shares', () => {
  it('is what a field of digits remains at', () => {
    expect(mount(NumberField).get('input').classes()).toContain(ROW)
  })

  it('is what a line of choices remains at', () => {
    expect(
      mount(Select, {
        props: {
          choices: CHOICES,
          name: 'Choices',
          searchName: 'Search',
          emptyText: 'Nothing to choose',
        },
      })
        .get('button')
        .classes(),
    ).toContain(ROW)
  })

  it('is what a row of segments remains at', () => {
    expect(mount(SegmentedControl, { props: { choices: CHOICES } }).classes()).toContain(ROW)
  })
})
