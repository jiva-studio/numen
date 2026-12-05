import { describe, expect, it } from 'vitest'
import { formatPathLabel, getChooseButtonLabel, parsePaths } from './pathField'

describe('the paths held in a setting', () => {
  it('are the lines of the text, trimmed, without the empty ones', () => {
    expect(parsePaths('  /a/b \n\n/c\n   \n')).toStrictEqual(['/a/b', '/c'])
  })

  it('are none in an empty text', () => {
    expect(parsePaths('')).toStrictEqual([])
  })
})

describe('the button that chooses a path', () => {
  const words = { pathChoose: 'Choose', pathAdd: 'Add' }

  it('says choose for a setting of one path', () => {
    expect(getChooseButtonLabel(false, words)).toBe('Choose')
  })

  it('says add for a setting of many paths', () => {
    expect(getChooseButtonLabel(true, words)).toBe('Add')
  })

  it('says choose for a setting of many paths that has no word for add', () => {
    expect(getChooseButtonLabel(true, { pathChoose: 'Choose' })).toBe('Choose')
  })
})

describe('the label of a path', () => {
  it('is the last two parts of a path with more of them', () => {
    expect(formatPathLabel('/home/user/notes/vault')).toBe('…/notes/vault')
  })

  it('reads a path of Windows the same way', () => {
    expect(formatPathLabel('C:\\Users\\me\\vault')).toBe('…/me/vault')
  })

  it('is the path itself when it has two parts or fewer', () => {
    expect(formatPathLabel('/home/user')).toBe('/home/user')
  })
})
