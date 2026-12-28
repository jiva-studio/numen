import { afterEach, describe, expect, it } from 'vitest'
import { formatBytes, formatBytesOf } from './bytes'
import { setLanguage } from './translator'

afterEach(() => {
  setLanguage('en')
})

describe('formatBytes', () => {
  it('uses the largest unit that keeps the figure at one or more', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(1023)).toBe('1,023 B')
    expect(formatBytes(1024)).toBe('1 KB')
    expect(formatBytes(73400320)).toBe('70 MB')
    expect(formatBytes(5 * 1024 ** 3)).toBe('5 GB')
    expect(formatBytes(1.5 * 1024 ** 3)).toBe('1.5 GB')
  })

  it('writes a figure that rounds up to 1024 in the next unit', () => {
    expect(formatBytes(1024 ** 2 - 1)).toBe('1 MB')
  })

  it('is written in Russian', () => {
    setLanguage('ru')

    expect(formatBytes(1536)).toBe('1,5 КБ')
  })

  it('takes a negative size for zero', () => {
    expect(formatBytes(-5)).toBe('0 B')
  })
})

describe('formatBytesOf', () => {
  it('writes both figures in the unit of the whole', () => {
    expect(formatBytesOf(12 * 1024 ** 2, 41 * 1024 ** 2)).toBe('12 of 41 MB')
    expect(formatBytesOf(512 * 1024, 41 * 1024 ** 2)).toBe('0.5 of 41 MB')
    expect(formatBytesOf(10, 900)).toBe('10 of 900 B')
  })

  it('is written in Russian', () => {
    setLanguage('ru')

    expect(formatBytesOf(512 * 1024, 41 * 1024 ** 2)).toBe('0,5 из 41 МБ')
  })
})
