import { describe, expect, it } from 'vitest'
import { findSection, replaceSection } from './section'

describe('editing a section', () => {
  it('keeps nested headings and stops at the next heading of the same level', () => {
    const text = '# Lake\n## Depth\nFirst\n### Noon\nSecond\n## Wind\nCalm'
    const section = findSection(text, 'Depth')
    expect(section && text.slice(section.from, section.to)).toBe('First\n### Noon\nSecond\n')
    expect(section && replaceSection(text, section, 'Third')).toBe(
      '# Lake\n## Depth\nThird\n## Wind\nCalm',
    )
  })

  it('edits the current range after text moves and skips headings in fences', () => {
    const text = 'Before\n\n```md\n# Lake\n```\n\n# Lake\nFirst'
    const section = findSection(text, 'Lake')
    expect(section && replaceSection(text, section, 'Second')).toBe(text.replace('First', 'Second'))
  })

  it('adds a line below a heading at the end of a note', () => {
    const section = findSection('# Lake', 'Lake')
    expect(section && replaceSection('# Lake', section, 'Water')).toBe('# Lake\nWater')
  })

  it('leaves a missing heading without a range', () => {
    expect(findSection('# Lake', 'Wind')).toBeUndefined()
  })
})
