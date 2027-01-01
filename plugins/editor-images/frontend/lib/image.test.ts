import { describe, expect, it } from 'vitest'
import { collectReferences, readImage } from './image'
import { createLink, resolvePath } from './paths'

describe('images in a note', () => {
  it('reads a width from the description and leaves the file name intact', () => {
    expect(readImage('![Lake|300](<lake view.png>)')).toEqual({
      ok: true,
      value: { alt: 'Lake', width: 300, address: 'lake view.png' },
    })
  })

  it('leaves a note embed to the embed plugin', () => {
    expect(readImage('![[Lake#Survey]]').ok).toBe(false)
  })

  it('round trips a file name with spaces, brackets, Cyrillic and a hash', () => {
    const filename = 'Озеро #2 (утро) [вид].png'
    const image = readImage(createLink(filename))
    if (!image.ok) throw new Error('Missing image')
    expect(image.value.alt).toBe(filename)
    expect(resolvePath('Lake/Survey.md', image.value.address)).toEqual({
      ok: true,
      value: `Lake/${filename}`,
    })
  })

  it('does not leave the vault when resolving a relative path', () => {
    expect(resolvePath('Lake/Survey.md', '../../outside.png').ok).toBe(false)
    expect(resolvePath('Lake/Survey.md', '%2e%2e/%2e%2e/outside.png').ok).toBe(false)
  })

  it('recognizes references to one file from two folders and ignores code', () => {
    const paths = new Set<string>()
    collectReferences('Lake/Survey.md', '![Lake](../lake.png)', paths)
    collectReferences('Overview.md', '[Lake](lake.png) `![code](code.png)`', paths)
    expect([...paths]).toEqual(['lake.png'])
  })
})
