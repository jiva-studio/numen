import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import { fillDefaults, useFilled } from './useFilled'

interface Look {
  showPills: boolean
  duration: number
}

const DEFAULTS: Look = { showPills: true, duration: 420 }

describe('a group of props over its defaults', () => {
  it('takes each value given and keeps the default of the rest', () => {
    expect(fillDefaults(DEFAULTS, { duration: 0 })).toStrictEqual({ showPills: true, duration: 0 })
  })

  it('keeps the default of a value given as undefined', () => {
    expect(fillDefaults(DEFAULTS, { duration: undefined } as Partial<Look>)).toStrictEqual(DEFAULTS)
  })

  it('is the defaults when nothing is given', () => {
    expect(fillDefaults(DEFAULTS, undefined)).toStrictEqual(DEFAULTS)
  })

  it('stays the same object when the caller hands over a new object of the same values', () => {
    const given = shallowRef<Partial<Look>>({ duration: 0 })
    const look = useFilled(DEFAULTS, () => given.value)
    const first = look.value

    given.value = { duration: 0 }

    expect(look.value).toBe(first)
  })

  it('is a new object when a value changes', () => {
    const given = shallowRef<Partial<Look>>({ duration: 0 })
    const look = useFilled(DEFAULTS, () => given.value)
    const first = look.value

    given.value = { duration: 200 }

    expect(look.value).not.toBe(first)
    expect(look.value.duration).toBe(200)
  })
})
