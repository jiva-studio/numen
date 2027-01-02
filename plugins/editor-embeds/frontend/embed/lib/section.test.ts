import { describe, expect, it } from 'vitest'
import { editSection, readSection } from './section'

describe('editing a section', () => {
  it('keeps nested headings and stops at the next heading of the same level', () => {
    const text = '# Lake\n## Depth\nFirst\n### Noon\nSecond\n## Wind\nCalm'
    const section = readSection(text, 'Depth')
    expect(section?.body).toBe('First\n### Noon\nSecond\n')
    expect(section && editSection(section, 'Third').source).toBe(
      '# Lake\n## Depth\nThird\n## Wind\nCalm',
    )
  })

  it('edits the current range after text moves and skips headings in fences', () => {
    const text = 'Before\n\n```md\n# Lake\n```\n\n# Lake\nFirst'
    const section = readSection(text, 'Lake')
    expect(section && editSection(section, 'Second').source).toBe(text.replace('First', 'Second'))
  })

  it('adds a line below a heading at the end of a note', () => {
    const section = readSection('# Lake', 'Lake')
    expect(section && editSection(section, 'Water').source).toBe('# Lake\nWater')
  })

  it('leaves a missing heading without a range', () => {
    expect(readSection('# Lake', 'Wind')).toBeUndefined()
  })
})
