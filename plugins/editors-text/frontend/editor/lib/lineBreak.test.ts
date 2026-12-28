import { describe, expect, it } from 'vitest'
import { findLineBreak, replaceLineBreaks } from './lineBreak'

describe('the line break of a text file', () => {
  it('is the Windows break where the first break of the text is one', () => {
    expect(findLineBreak('Milk\r\nBread\r\n')).toBe('\r\n')
  })

  it('is the Unix break where the first break of the text is one', () => {
    expect(findLineBreak('Milk\nBread\n')).toBe('\n')
  })

  it('is the first break found in a text of mixed breaks', () => {
    expect(findLineBreak('Milk\nBread\r\nEggs\r\n')).toBe('\n')
    expect(findLineBreak('Milk\r\nBread\nEggs\n')).toBe('\r\n')
  })

  it('is the Unix break in a text of one line or none', () => {
    expect(findLineBreak('Milk')).toBe('\n')
    expect(findLineBreak('')).toBe('\n')
  })
})

describe('the breaks of a text replaced', () => {
  it('are the break given, whatever they were', () => {
    expect(replaceLineBreaks('Milk\r\nBread\rEggs\n', '\n')).toBe('Milk\nBread\nEggs\n')
    expect(replaceLineBreaks('Milk\nBread\r\n\n', '\r\n')).toBe('Milk\r\nBread\r\n\r\n')
  })

  it('leave a text with no break as it is', () => {
    expect(replaceLineBreaks('Milk', '\r\n')).toBe('Milk')
    expect(replaceLineBreaks('', '\r\n')).toBe('')
  })
})
