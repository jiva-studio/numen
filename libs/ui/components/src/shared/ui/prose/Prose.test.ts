/**
 * Prose that carries links.
 *
 * The meaning of a link belongs to the caller: the component only reports that a link was pressed
 * and passes its target, so it needs no knowledge of a scheme.
 */
import { mount } from '@vue/test-utils'
import MarkdownIt from 'markdown-it'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import Prose from './Prose.vue'

const parseSpy = vi.spyOn(MarkdownIt.prototype, 'parse')

const prose = (text: string) => mount(Prose, { props: { text } })

describe('a link that was pressed', () => {
  it('says what it points at', async () => {
    const wrapper = prose('Read [the passage](numen:book.pdf?start=1&length=2) of it.')

    await wrapper.find('a').trigger('click')

    const followed = wrapper.emitted('follow')
    expect(followed).toHaveLength(1)
    expect(followed?.[0]?.[0]).toBe('numen:book.pdf?start=1&length=2')
  })

  it('is not followed here, whatever it points at', async () => {
    const wrapper = prose('Read [the site](https://example.com) about it.')

    await wrapper.find('a').trigger('click')

    const press = wrapper.emitted('follow')?.[0]?.[1] as MouseEvent
    expect(press.defaultPrevented).toBe(false)
  })
})

describe('a piece the caller names as a link', () => {
  const THERMO = {
    raw: '[[Thermodynamics]]',
    href: 'x://Thermodynamics',
    text: 'Thermodynamics',
  }
  const NOWHERE = { raw: '[[Nowhere]]', href: 'x://Nowhere', text: 'Nowhere' }

  it('is a link, pointing at the href it was named with', async () => {
    const wrapper = mount(Prose, {
      props: { text: 'It sits under [[Thermodynamics]].', links: [THERMO] },
    })

    await wrapper.find('a').trigger('click')

    expect(wrapper.find('a').text()).toBe('Thermodynamics')
    expect(wrapper.emitted('follow')?.[0]?.[0]).toBe('x://Thermodynamics')
  })

  it('is not followed by the browser', async () => {
    const wrapper = mount(Prose, {
      props: { text: 'It sits under [[Thermodynamics]].', links: [THERMO] },
    })

    await wrapper.find('a').trigger('click')

    const press = wrapper.emitted('follow')?.[0]?.[1] as MouseEvent
    expect(press.defaultPrevented).toBe(true)
  })

  it('draws plain text when no links are given', () => {
    expect(prose('It sits under [[Thermodynamics]].').find('a').exists()).toBe(false)
  })

  it('is drawn as reaching nothing where its href is unresolved', () => {
    const wrapper = mount(Prose, {
      props: {
        text: 'Under [[Nowhere]] and [[Thermodynamics]].',
        links: [NOWHERE, THERMO],
        unresolved: ['x://Nowhere'],
      },
    })

    const [nowhere, somewhere] = wrapper.findAll('a')
    expect(nowhere?.attributes('data-reaches')).toBe('nothing')
    expect(somewhere?.attributes('data-reaches')).toBeUndefined()
  })

  it('is not a link inside a code fence', () => {
    const wrapper = mount(Prose, {
      props: { text: '```\n[[Thermodynamics]]\n```', links: [THERMO] },
    })
    expect(wrapper.findAll('a')).toHaveLength(0)
  })

  it('is drawn once the caller names it', async () => {
    const wrapper = prose('See [[Thermodynamics]].')
    expect(wrapper.find('a').exists()).toBe(false)

    await wrapper.setProps({ links: [THERMO] })

    expect(wrapper.find('a').attributes('href')).toBe('x://Thermodynamics')
  })
})

describe('prose pressed anywhere else', () => {
  it('says nothing about a link', async () => {
    const wrapper = prose('Nothing here points anywhere.')

    await wrapper.find('p').trigger('click')

    expect(wrapper.emitted('follow')).toBeUndefined()
  })
})

describe('prose handed the same addresses again', () => {
  beforeEach(() => {
    parseSpy.mockClear()
  })

  it('is not drawn again while the unresolved addresses have the same members', async () => {
    const wrapper = mount(Prose, {
      props: {
        text: 'See [nowhere](https://example.com/nowhere).',
        unresolved: ['https://example.com/nowhere'],
      },
    })
    parseSpy.mockClear()

    await wrapper.setProps({ unresolved: ['https://example.com/nowhere'] })

    expect(parseSpy).not.toHaveBeenCalled()
  })

  it('is drawn again when the unresolved addresses change', async () => {
    const wrapper = mount(Prose, {
      props: { text: 'See [nowhere](https://example.com/nowhere).', unresolved: [] },
    })
    expect(wrapper.find('a').attributes('data-reaches')).toBeUndefined()
    parseSpy.mockClear()

    await wrapper.setProps({ unresolved: ['https://example.com/nowhere'] })

    expect(parseSpy).toHaveBeenCalledTimes(1)
    expect(wrapper.find('a').attributes('data-reaches')).toBeDefined()
  })

  it('is not drawn again while the links are the same', async () => {
    const link = { raw: '[[A]]', href: 'x://A', text: 'A' }
    const wrapper = mount(Prose, { props: { text: 'See [[A]].', links: [link] } })
    parseSpy.mockClear()

    await wrapper.setProps({ links: [{ ...link }] })

    expect(parseSpy).not.toHaveBeenCalled()
  })
})

describe('a picture in the text', () => {
  const ROOT = '/plugin/md.numen.tools.sync/'
  const SYNC_PICTURE = [
    'Synchronizes your vaults.',
    '',
    '<picture>',
    '  <source media="(prefers-color-scheme: dark)" srcset="screenshots/sync-dark.webp">',
    '  <img alt="The window while syncing" src="screenshots/sync-light.webp">',
    '</picture>',
    '',
    '## What You Can Do',
  ].join('\n')

  const pictured = (text: string) => mount(Prose, { props: { text, fileRoot: ROOT } })

  const getSources = (wrapper: ReturnType<typeof pictured>) =>
    wrapper.findAll('img').map((one) => one.attributes('src'))

  it('draws the image of each color scheme from the files of the text', () => {
    const wrapper = pictured(SYNC_PICTURE)

    expect(getSources(wrapper)).toStrictEqual([
      `${ROOT}screenshots/sync-light.webp`,
      `${ROOT}screenshots/sync-dark.webp`,
    ])
    expect(wrapper.text()).not.toContain('<picture>')
    expect(wrapper.text()).toContain('Synchronizes your vaults.')
    expect(wrapper.get('h2').text()).toBe('What You Can Do')
  })

  it('reads out the description once', () => {
    const wrapper = pictured(SYNC_PICTURE)

    const said = wrapper.findAll('img').map((one) => one.attributes('alt'))
    expect(said).toStrictEqual(['The window while syncing', ''])
  })

  it('draws a light source in place of the image in the light color scheme', () => {
    const wrapper = pictured(
      '<picture>\n<source media="(prefers-color-scheme: light)" srcset="day.webp">\n<img alt="A" src="night.webp">\n</picture>',
    )

    expect(getSources(wrapper)).toStrictEqual([`${ROOT}day.webp`, `${ROOT}night.webp`])
  })

  it('draws an image alone, with its size', () => {
    const wrapper = pictured(
      '<img src="./screenshots/one.webp" alt="One" width="640" height="400">',
    )

    const image = wrapper.get('img')
    expect(image.attributes()).toStrictEqual({
      src: `${ROOT}screenshots/one.webp`,
      alt: 'One',
      width: '640',
      height: '400',
    })
  })

  it('keeps the HTML as text where the caller serves no files', () => {
    const wrapper = mount(Prose, { props: { text: SYNC_PICTURE } })

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toContain('<picture>')
  })

  it('draws no image a path outside the files of the text names, and keeps it as text', () => {
    for (const src of [
      'https://example.com/track.webp',
      '//example.com/track.webp',
      '/etc/passwd',
      '../other-plugin/secret.webp',
      'screenshots/../../secret.webp',
      'javascript:alert(1)',
      'data:image/svg+xml,<svg onload=alert(1)>',
      'screenshots\\one.webp',
    ]) {
      const wrapper = pictured(`<img alt="A" src="${src}">`)

      expect(wrapper.find('img').exists(), src).toBe(false)
      expect(wrapper.text(), src).toContain('<img')
    }
  })

  it('draws the image in both color schemes where a source names a path outside the files', () => {
    const wrapper = pictured(
      '<picture>\n<source media="(prefers-color-scheme: dark)" srcset="https://example.com/x.webp">\n<img alt="A" src="a.webp">\n</picture>',
    )

    expect(getSources(wrapper)).toStrictEqual([`${ROOT}a.webp`])
  })

  it('keeps an attribute of no picture off the image, so an event handler never runs', () => {
    const ran = vi.fn()
    vi.stubGlobal('ranHandler', ran)
    const wrapper = pictured(
      '<img src="a.webp" alt="A" onerror="ranHandler()" style="position:fixed" class="x" srcset="b.webp">',
    )

    const image = wrapper.get('img')
    image.element.dispatchEvent(new Event('error'))

    expect(Object.keys(image.attributes()).sort()).toStrictEqual(['alt', 'src'])
    expect(ran).not.toHaveBeenCalled()
    vi.unstubAllGlobals()
  })

  it('keeps a script as text', () => {
    const ran = vi.fn()
    vi.stubGlobal('ranScript', ran)
    const wrapper = pictured(
      '<script>ranScript()</script>\n\n<picture>\n<script>ranScript()</script>\n<img alt="A" src="a.webp">\n</picture>',
    )

    expect(wrapper.find('script').exists()).toBe(false)
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toContain('<script>ranScript()</script>')
    expect(ran).not.toHaveBeenCalled()
    vi.unstubAllGlobals()
  })

  it('keeps HTML of any other kind as text', () => {
    const wrapper = pictured(
      '<div><img alt="A" src="a.webp"></div>\n\n<img alt="A" src="a.webp"> and words',
    )

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toContain('<div><img')
  })
})
