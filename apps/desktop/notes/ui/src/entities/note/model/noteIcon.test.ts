import { describe, expect, it } from 'vitest'
import { FileText } from '@lucide/vue'
import { getNoteIcon } from './noteIcon'

describe('the icon of a note', () => {
  const icon = { name: 'SampleIcon' }
  const findKindIcon = (kind: string) => (kind === 'sample' ? icon : undefined)

  it('is the icon of the tab kind that opens the note', () => {
    expect(getNoteIcon('sample', findKindIcon)).toBe(icon)
  })

  it('is the icon of a note for a tab kind no icon is found for, and for none', () => {
    expect(getNoteIcon('other', findKindIcon)).toBe(FileText)
    expect(getNoteIcon(undefined, findKindIcon)).toBe(FileText)
  })
})
