import { describe, expect, it } from 'vitest'
import help from '../../help/images.md?raw'
import { readImage } from './image'
import { getImageType, resolvePath } from './paths'

const examples = [...help.matchAll(/^(`{3,})markdown\n([\s\S]*?)\n\1$/gmu)].flatMap((match) =>
  match[2]!.split('\n'),
)

describe('the examples of the help of images', () => {
  it('reads the address and the width of each example', () => {
    const read = examples.map((example) => {
      const image = readImage(example)
      return image.ok ? [image.value.address, image.value.width] : example
    })
    expect(read).toEqual([
      ['pier.png', undefined],
      ['pier.png', 300],
      ['field photos/pier.png', undefined],
      ['pier.png', undefined],
      ['pier.png', 300],
    ])
  })

  it('knows every file type the help lists', () => {
    const list = /## File types\n\n(.+)\./u.exec(help)![1]!.split(', ')
    for (const type of list) expect(getImageType(`pier.${type}`)).toBeDefined()
    expect(getImageType('pier.pdf')).toBeUndefined()
  })

  it.each(['![](my pier.png)', '![[Lake#Survey]]', '![[Lake]]'])('reads no image in %j', (text) => {
    expect(readImage(text).ok).toBe(false)
  })

  it('resolves a path from the folder of the note and from the vault folder', () => {
    expect(resolvePath('field/day.md', 'a%20pier.png')).toMatchObject({
      value: 'field/a pier.png',
    })
    expect(resolvePath('field/day.md', '/pier.png')).toMatchObject({ value: 'pier.png' })
  })

  it.each(['file:///tmp/pier.png', 'C:/pier.png', '../../pier.png'])(
    'resolves no file outside the vault for %s',
    (address) => {
      expect(resolvePath('field/day.md', address).ok).toBe(false)
    },
  )
})
