import { describe, expect, it } from 'vitest'
import { findLineBreak, joinLines } from './lineBreak'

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

describe('the lines of a text joined', () => {
  it('are joined by the break given, and keep an empty last line as a break at the end', () => {
    expect(joinLines(['Milk', 'Bread', ''], '\r\n')).toBe('Milk\r\nBread\r\n')
    expect(joinLines(['Milk', 'Bread'], '\n')).toBe('Milk\nBread')
  })

  it('are no text where there is one empty line', () => {
    expect(joinLines([''], '\r\n')).toBe('')
  })
})
