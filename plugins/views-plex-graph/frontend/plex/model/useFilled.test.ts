import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import { useFilled } from './useFilled'

interface Look {
  showPills: boolean
  duration: number
}

const DEFAULTS: Look = { showPills: true, duration: 420 }

describe('a group of props over its defaults', () => {
  it('takes each value given and keeps the default of the rest', () => {
    expect(useFilled(DEFAULTS, () => ({ duration: 0 })).value).toStrictEqual({
      showPills: true,
      duration: 0,
    })
  })

  it('keeps the default of a value given as undefined', () => {
    expect(useFilled(DEFAULTS, () => ({ duration: undefined })).value).toStrictEqual(DEFAULTS)
  })

  it('is the defaults when nothing is given', () => {
    expect(useFilled(DEFAULTS, () => undefined).value).toStrictEqual(DEFAULTS)
  })

  it('keeps the same object for a new group of the same values', () => {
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
