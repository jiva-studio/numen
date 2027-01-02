import { parser } from '@lezer/markdown'
import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { describe, expect, it } from 'vitest'
import { activate } from './index'

function createEditor() {
  const plugin = createMockPluginContext()
  activate(plugin)
  const registration = plugin.getRegisteredEditorExtensions()[0]
  if (!registration?.syntax) throw new Error('Missing web embed syntax')
  const markdown = parser.configure(registration.syntax)
  return {
    plugin,
    markdown,
    async render(source: string) {
      const first = markdown.parse(source).topNode.firstChild
      const node = first?.getChild('WebVideo') ?? first
      const input = { source, text: source, path: 'Note.md', language: '', isReadOnly: false }
      const renderer = registration.renderers?.find(
        (one) => one.node === node?.name && one.canRender?.(input),
      )
      if (!renderer) return
      const element = document.createElement('div')
      await renderer.render(input, element, new AbortController().signal)
      return element
    },
  }
}

describe('web embeds in notes', () => {
  it.each([
    'https://www.youtube.com/watch?v=azAZ09-_abc',
    'https://youtu.be/azAZ09-_abc',
    'https://m.youtube.com/shorts/azAZ09-_abc',
    'https://music.youtube.com/watch?v=azAZ09-_abc',
    'https://www.youtube.com/live/azAZ09-_abc',
    'https://www.youtube.com/v/azAZ09-_abc',
    'https://www.youtube-nocookie.com/embed/azAZ09-_abc',
  ])('recognizes %s before the Markdown image parser', async (address) => {
    const { render } = createEditor()
    const element = await render(`![](${address})`)
    const frame = element?.querySelector('iframe')
    expect(frame?.src).toBe('https://www.youtube-nocookie.com/embed/azAZ09-_abc')
    expect(frame?.getAttribute('referrerpolicy')).toBe('strict-origin-when-cross-origin')
    expect(element?.querySelector('a')?.href).toBe(address)
  })

  it('keeps each video on its own line before another video, prose or a picture', () => {
    const { markdown } = createEditor()
    const first = '![](https://youtu.be/azAZ09-_abc)'
    const second = '![](https://www.youtube.com/watch?v=azAZ09-_abc)'
    const source = [first + '  ', second, 'Notes below', first, '![Lake](lake.png)'].join('\n')
    const tree = markdown.parse(source)
    const videos: string[] = []
    tree.iterate({
      enter(node) {
        if (node.name === 'WebVideo') videos.push(source.slice(node.from, node.to))
      },
    })
    expect(videos).toEqual([first, second, first])
    expect(tree.toString()).toContain('Image(')
  })

  it('keeps regular links, images and code in their original grammar', () => {
    const { markdown } = createEditor()
    const source = [
      '[Video](https://youtu.be/azAZ09-_abc)',
      '![](https://example.org/image.png)',
      '![[Survey]]',
      '`![](https://youtu.be/azAZ09-_abc)`',
    ].join('\n\n')
    const tree = markdown.parse(source).toString()
    expect(tree).toContain('Link(')
    expect(tree).toContain('Image(')
    expect(tree).not.toContain('WebVideo')
  })

  it('frames an approved page and decodes its query separators', async () => {
    const { render } = createEditor()
    const source =
      '<iframe src="https://www.openstreetmap.org/export/embed.html?bbox=1,2,3,4&amp;layer=mapnik"></iframe>'
    const frame = (await render(source))?.querySelector('iframe')
    expect(frame?.src).toBe(
      'https://www.openstreetmap.org/export/embed.html?bbox=1,2,3,4&layer=mapnik',
    )
    expect(frame?.getAttribute('sandbox')).toBe(
      'allow-scripts allow-same-origin allow-presentation',
    )
    expect(frame?.getAttribute('referrerpolicy')).toBe('no-referrer')
  })

  it('opens an unapproved page only through its original link', async () => {
    const { plugin, render } = createEditor()
    const source = '<iframe src="https://example.org/article"></iframe>'
    const element = await render(source)
    expect(element?.querySelector('iframe')).toBeNull()
    expect(plugin.getOpenedAddresses()).toEqual([])
    element?.querySelector('a')?.click()
    expect(plugin.getOpenedAddresses()).toEqual(['https://example.org/article'])
  })

  it.each([
    '![](https://youtube.com.example.org/watch?v=azAZ09-_abc)',
    '![](https://www.youtube.com/watch?v=short)',
    '![](https://www.youtube.com/watch?v=azAZ09-_ab.)',
    '![](https://user@www.youtube.com/watch?v=azAZ09-_abc)',
    '<iframe src="https://www.youtube-nocookie.com/embed/short"></iframe>',
    '<iframe src="javascript:alert(1)"></iframe>',
    '<iframe src="https://example.org" onload="alert(1)"></iframe>',
    '<iframe srcdoc="anything"></iframe>',
    '<iframe src="https://example.org"></iframe><script>test()</script>',
  ])('leaves unsupported markup alone in %s', async (source) => {
    const { render } = createEditor()
    expect(await render(source)).toBeUndefined()
  })
})
