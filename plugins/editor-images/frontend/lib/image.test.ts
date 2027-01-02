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

  it('draws wiki image embeds and counts ordinary wiki links as references', () => {
    expect(readImage('![[Images/lake.png|300]]')).toEqual({
      ok: true,
      value: { address: 'Images/lake.png', alt: 'Images/lake.png', width: 300, isWiki: true },
    })
    expect(readImage('[[photo.png]]').ok).toBe(false)
    const paths = new Set<string>()
    const names = new Set<string>()
    collectReferences(
      'Notes/Day.md',
      '[[photo.png]] [[Images/lake.png|view]] `[[code.png]]`',
      paths,
      names,
    )
    expect(names).toEqual(new Set(['photo.png']))
    expect(paths).toContain('Images/lake.png')
    expect(paths).not.toContain('code.png')
  })

  it('keeps wiki images with aliases, relative paths and vault paths in use', () => {
    const paths = new Set<string>()
    const names = new Set<string>()
    collectReferences(
      'Lake/Survey/Day.md',
      '![[photo.png|Lake]] ![[folder/image.png]] ![[../bird.jpg|Bird]] ![[/root.png]]',
      paths,
      names,
    )
    expect(paths).toEqual(
      new Set([
        'Lake/Survey/photo.png',
        'photo.png',
        'Lake/Survey/folder/image.png',
        'folder/image.png',
        'Lake/bird.jpg',
        'root.png',
      ]),
    )
    expect(names).toEqual(new Set(['photo.png']))
  })

  it('resolves Markdown paths relative to the note or from the vault root', () => {
    const paths = new Set<string>()
    collectReferences('Lake/Survey/Day.md', '![Lake](../../lake.png) ![Bird](/bird.png)', paths)
    expect(paths).toEqual(new Set(['lake.png', 'bird.png']))
  })

  it('keeps HTML images in prose and blocks while ignoring examples in code', () => {
    const paths = new Set<string>()
    const body = [
      'A photo <img alt="Lake" src="../Images/lake%20view.png">',
      '',
      '<figure>',
      "<IMG SRC='/bird.png' width='300'>",
      '<img data-src="preview.png" src=land.png>',
      '</figure>',
      '',
      '`<img src="example.png">`',
      '```html',
      '<img src="code.png">',
      '```',
    ].join('\n')
    collectReferences('Notes/Day.md', body, paths)
    expect(paths).toEqual(new Set(['Images/lake view.png', 'bird.png', 'Notes/land.png']))
  })

  it('keeps images with widths in table headers and cells, including escaped pipes', () => {
    const paths = new Set<string>()
    const names = new Set<string>()
    const body = [
      '| ![Lake|300](lake.png) | ![[cover.png\\|200]] |',
      '| --- | --- |',
      '| ![[../bird.png|120]] | ![View\\|300](/view.png) |',
      '| `![[code.png]]` | <img src="land.png"> |',
    ].join('\n')
    collectReferences('Notes/Day.md', body, paths, names)
    expect(paths).toEqual(
      new Set([
        'Notes/lake.png',
        'Notes/cover.png',
        'cover.png',
        'bird.png',
        'view.png',
        'Notes/land.png',
      ]),
    )
    expect(names).toEqual(new Set(['cover.png']))
  })

  it('ignores wiki image examples in code and leaves note embeds alone', () => {
    const paths = new Set<string>()
    const names = new Set<string>()
    collectReferences('Day.md', '`![[code.png]]` ![[Lake#Survey]]', paths, names)
    expect(paths.size).toBe(0)
    expect(names.size).toBe(0)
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
