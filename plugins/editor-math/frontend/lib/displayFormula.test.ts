import { describe, expect, it } from 'vitest'
import { getDisplayFormula } from './displayFormula'

describe('display formula source', () => {
  it('renders a leading hash literally and leaves macro parameters alone', () => {
    expect(getDisplayFormula('$$\n> # x\n> #1\n> $$')).toBe('\n\\# x\n#1\n')
  })
  it('keeps comparisons and removes only the quote prefixes on continuation lines', () => {
    expect(getDisplayFormula('$$x > y\n> z > 0\n> $$')).toBe('x > y\nz > 0\n')
  })

  it('removes nested quote prefixes and preserves the indentation of the formula', () => {
    expect(getDisplayFormula('$$\n> >   x^2\n> > $$')).toBe('\n  x^2\n')
  })
})
