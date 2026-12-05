import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { createPluginStyles } from '../styles'
import { createCustomTabKind as createKindOver, pickCustomTabParts } from './customTabKind'
import {
  attachPluginRoot,
  extractFilename,
  parseTitle,
  renderFallback,
  renderPaneContent,
  parsePluginComponent,
  stripMarkdownExtension,
} from './pane/pluginView'
import { adoptHostStyles, parseStatePath, PANE_LAYOUT_STYLE } from './pane/paneHost'
import type { TabKindRegistration } from '@numen/plugin-sdk'
import { createTestHostDeps } from '../testing/hostDeps'

const styles = createPluginStyles()

const NO_HOST = createTestHostDeps({
  target: 'desktop.editor',
  registerKind: () => () => undefined,
})

const createCustomTabKind = (
  pluginId: string,
  registration: Parameters<typeof createKindOver>[1],
  deps?: Partial<Parameters<typeof createKindOver>[2]>,
) => createKindOver(pluginId, registration, { ...NO_HOST, styles, ...deps })

const createPluginPaneWrapper = (pluginId: string, component: TabKindRegistration['component']) =>
  createCustomTabKind(pluginId, pickCustomTabParts({ kind: 'test.kind', component })).pane

describe('pluginView helpers and stylesheet adoption', () => {
  it('resolves sync, async, and functional components and extracts paths/titles', () => {
    expect(parsePluginComponent(null)).toBeNull()
    expect(parsePluginComponent(undefined)).toBeNull()
    expect(parsePluginComponent({ default: null })).toBeNull()
    expect(parsePluginComponent({ default: undefined })).toBeNull()
    expect(parsePluginComponent('div')).toBe('div')

    const syncComp = { name: 'Sync', setup: () => () => null }
    expect(parsePluginComponent(syncComp)).toBe(syncComp)
    expect(parsePluginComponent({ default: syncComp })).toBe(syncComp)

    const objWithLoaderOnly = { loader: () => Promise.resolve(syncComp) }
    expect(parsePluginComponent(objWithLoaderOnly)).toBe(objWithLoaderOnly)

    const fnWithSetup = Object.assign(() => null, { setup: () => null })
    const fnWithRender = Object.assign(() => null, { render: () => null })
    const fnWithProps = Object.assign(() => null, { props: ['a'] })
    const fnWithName = Object.assign(() => null, { __name: 'Named' })
    const fnWithArity = (props: unknown) => props
    expect(parsePluginComponent(fnWithSetup)).toBe(fnWithSetup)
    expect(parsePluginComponent(fnWithRender)).toBe(fnWithRender)
    expect(parsePluginComponent(fnWithProps)).toBe(fnWithProps)
    expect(parsePluginComponent(fnWithName)).toBe(fnWithName)
    expect(parsePluginComponent(fnWithArity)).toBe(fnWithArity)

    const asyncObj = { type: 'async', loader: () => Promise.resolve(syncComp) }
    expect(parsePluginComponent(asyncObj)).not.toBe(asyncObj)

    const nonLoaderAsync = { type: 'async', loader: 'invalid' }
    expect(parsePluginComponent(nonLoaderAsync)).toBe(nonLoaderAsync)
    const wrongTypeAsync = { type: 'other', loader: () => Promise.resolve(syncComp) }
    expect(parsePluginComponent(wrongTypeAsync)).toBe(wrongTypeAsync)

    expect(parseTitle('Plain')).toBe('Plain')
    expect(parseTitle({ value: 'RefVal' })).toBe('RefVal')
    expect(parseTitle(null)).toBe('')
    expect(parseTitle(42)).toBe('')

    expect(extractFilename(undefined)).toBe('')
    expect(extractFilename('')).toBe('')
    expect(extractFilename('folder/note.md')).toBe('note.md')

    expect(stripMarkdownExtension('note.md')).toBe('note')
    expect(stripMarkdownExtension('note.md.bak')).toBe('note.md.bak')

    expect(parseStatePath(null)).toBe('')
    expect(parseStatePath('str')).toBe('')
    expect(parseStatePath(Object.assign(() => null, { path: 'fn.md' }))).toBe('')
    expect(parseStatePath({ path: 123 })).toBe('')
    expect(parseStatePath({ path: 'a.md' })).toBe('a.md')
    expect(parseStatePath({ file: 'b.md' })).toBe('b.md')
    expect(parseStatePath({ at: 'c.md' })).toBe('c.md')
  })

  it('copies and adopts host stylesheets or falls back to cloning head nodes', () => {
    class MockSheet {
      text = ''
      baseURL?: string | undefined
      constructor(opts?: { baseURL?: string }) {
        this.baseURL = opts?.baseURL
      }
      replaceSync(t: string) {
        this.text = t
      }
    }
    vi.stubGlobal('CSSStyleSheet', MockSheet)
    Object.defineProperty(document, 'adoptedStyleSheets', {
      value: [],
      writable: true,
      configurable: true,
    })

    const headStyle = document.createElement('style')
    headStyle.textContent = '.host { color: blue; }'
    document.head.appendChild(headStyle)

    const pluginStyle = document.createElement('style')
    pluginStyle.setAttribute('data-plugin-id', 'p1')
    document.head.appendChild(pluginStyle)

    const bodyStyle = document.createElement('style')
    document.body.appendChild(bodyStyle)

    const normalSheet = {
      disabled: false,
      ownerNode: headStyle,
      cssRules: [{ cssText: '.host { color: blue; }' }, { cssText: '.b { margin: 0; }' }],
      media: { length: 0, mediaText: '' },
      href: null,
    } as unknown as CSSStyleSheet
    const mediaSheet = {
      disabled: false,
      ownerNode: null,
      cssRules: [{ cssText: '.media { display: block; }' }],
      media: { length: 1, mediaText: 'screen' },
      href: 'https://example.org/app.css',
    } as unknown as CSSStyleSheet
    const disabledSheet = {
      disabled: true,
      ownerNode: headStyle,
      cssRules: [],
      media: { length: 0, mediaText: '' },
    } as unknown as CSSStyleSheet
    const pluginOwnedSheet = {
      disabled: false,
      ownerNode: pluginStyle,
      cssRules: [],
      media: { length: 0, mediaText: '' },
    } as unknown as CSSStyleSheet
    const bodyOwnedSheet = {
      disabled: false,
      ownerNode: bodyStyle,
      cssRules: [],
      media: { length: 0, mediaText: '' },
    } as unknown as CSSStyleSheet

    const sheetsSpy = vi
      .spyOn(document, 'styleSheets', 'get')
      .mockReturnValue([
        normalSheet,
        mediaSheet,
        disabledSheet,
        pluginOwnedSheet,
        bodyOwnedSheet,
      ] as unknown as StyleSheetList)

    try {
      const fakeShadow = {
        adoptedStyleSheets: [] as CSSStyleSheet[],
        appendChild: vi.fn(),
      } as unknown as ShadowRoot

      adoptHostStyles(fakeShadow)
      expect(fakeShadow.adoptedStyleSheets.length).toBe(2)
      const firstCopy = fakeShadow.adoptedStyleSheets[0] as unknown as MockSheet
      const secondCopy = fakeShadow.adoptedStyleSheets[1] as unknown as MockSheet
      expect(firstCopy.text).toBe('.host { color: blue; }\n.b { margin: 0; }')
      expect(secondCopy.text).toBe('@media screen {\n.media { display: block; }\n}')
      expect(secondCopy.baseURL).toBe('https://example.org/app.css')

      // Second adoption reuses cached copy
      const secondShadow = {
        adoptedStyleSheets: [] as CSSStyleSheet[],
        appendChild: vi.fn(),
      } as unknown as ShadowRoot
      adoptHostStyles(secondShadow)
      expect(secondShadow.adoptedStyleSheets[0]).toBe(fakeShadow.adoptedStyleSheets[0])

      // When a sheet throws on cssRules, falls back to cloning head styles
      const throwingSheet = {
        disabled: false,
        ownerNode: null,
        get cssRules(): never {
          throw new Error('cors')
        },
      } as unknown as CSSStyleSheet
      sheetsSpy.mockReturnValue([throwingSheet] as unknown as StyleSheetList)

      const fallbackShadow = {
        adoptedStyleSheets: [] as CSSStyleSheet[],
        appendChild: vi.fn(),
      } as unknown as ShadowRoot
      adoptHostStyles(fallbackShadow)
      expect(fallbackShadow.appendChild).toHaveBeenCalled()
      expect(
        (fallbackShadow.appendChild as ReturnType<typeof vi.fn>).mock.calls[0]?.[0]?.textContent,
      ).toBe('.host { color: blue; }')

      const realHostDiv = document.createElement('div')
      const attachedShadow = attachPluginRoot(realHostDiv)
      expect(attachedShadow?.querySelector('style')?.textContent).toBe('.host { color: blue; }')

      // attachPluginRoot edge cases
      expect(attachPluginRoot(null)).toBeNull()
      const existingShadow = {} as ShadowRoot
      expect(attachPluginRoot({ shadowRoot: existingShadow } as HTMLElement)).toBe(existingShadow)
      let noAttachReads = 0
      expect(
        attachPluginRoot({
          get shadowRoot() {
            return noAttachReads++ > 0 ? existingShadow : null
          },
        } as unknown as HTMLElement),
      ).toBeNull()
      let lateShadowReads = 0
      expect(
        attachPluginRoot({
          get shadowRoot() {
            return lateShadowReads++ > 0 ? existingShadow : null
          },
          attachShadow: () => {
            throw new Error('already attached')
          },
        } as unknown as HTMLElement),
      ).toBe(existingShadow)
      const nonShadowEl = {
        shadowRoot: null,
        attachShadow: () => {
          throw new Error('fail')
        },
      } as unknown as HTMLElement
      expect(attachPluginRoot(nonShadowEl)).toBeNull()
    } finally {
      sheetsSpy.mockRestore()
      headStyle.remove()
      pluginStyle.remove()
      bodyStyle.remove()
      vi.unstubAllGlobals()
      Reflect.deleteProperty(document, 'adoptedStyleSheets')
    }
  })

  it('leaves the code editor rules a saved search drew into the window out of a pane', () => {
    const windowStyle = document.createElement('style')
    windowStyle.textContent = '.host { color: blue; }'
    const editorStyle = document.createElement('style')
    editorStyle.textContent = '.\u037c1 .cm-scroller { font-family: monospace; }'
    document.head.append(editorStyle, windowStyle)
    try {
      const pane = attachPluginRoot(document.createElement('div'))
      const sheets = [
        ...(pane?.adoptedStyleSheets ?? []),
        ...[...(pane?.querySelectorAll('style') ?? [])].map((style) => style.sheet),
      ]

      expect(
        sheets.flatMap((sheet) =>
          [...(sheet?.cssRules ?? [])].map((rule) => (rule as CSSStyleRule).selectorText),
        ),
      ).toEqual(['.host'])
    } finally {
      editorStyle.remove()
      windowStyle.remove()
    }
  })

  it('renders wrapper, pane content, adopted styles, and fallback VNodes', async () => {
    const fallback = renderFallback('my.plugin', new Error('crash detail'))
    expect(fallback.props?.class).toBe('plugin-error-fallback p-4 text-red-500')
    const children = fallback.children as Array<{
      props?: Record<string, unknown>
      children?: unknown
    }>
    expect(children[0]?.props?.class).toBe('font-bold')
    expect(children[0]?.children).toBe('Plugin "my.plugin" crashed')
    expect(children[1]?.props?.class).toBe('text-xs mt-2')
    expect(children[1]?.children).toBe('crash detail')

    expect(
      renderPaneContent({
        pluginId: 'p',
        styles,
        component: null,
        state: {},
        shadowRoot: null,
        containerClass: 'c',
      }),
    ).toBeNull()

    styles.register('p', '/p.css')
    const Comp = defineComponent({ setup: () => () => h('span', 'hi') })
    const adoptedNodes = renderPaneContent({
      pluginId: 'p',
      styles,
      component: Comp,
      state: {},
      shadowRoot: null,
      containerClass: 'custom-container',
      hasAdoptedStyle: true,
    }) as Array<{ type?: unknown; props?: Record<string, unknown>; children?: unknown }>
    expect(adoptedNodes[0]?.type).toBe('style')
    expect(adoptedNodes[0]?.children).toBe(PANE_LAYOUT_STYLE)
    expect(adoptedNodes[1]).toBeNull()
    expect(adoptedNodes[2]?.props?.class).toBe(
      'custom-container h-full w-full min-h-0 min-w-0 flex flex-col flex-1',
    )
    styles.clear()

    // 1-arg createPluginPaneWrapper and non-Error throw
    let singleCompSetups = 0
    const CountingComp = defineComponent({
      setup: () => {
        singleCompSetups++
        return () => h('span', 'hi')
      },
    })
    const SingleArgWrapper = createPluginPaneWrapper('plugin', CountingComp)
    const mountedSingle = mount(SingleArgWrapper, { props: { state: 'primitive' } })
    await mountedSingle.vm.$nextTick()
    expect(singleCompSetups).toBe(1)
    expect(mountedSingle.attributes('data-plugin-id')).toBe('plugin')
    expect(mountedSingle.classes()).toContain('plugin-pane-plugin')
    expect(mountedSingle.element.shadowRoot?.textContent).toContain('hi')
    mountedSingle.unmount()

    const StringThrower = defineComponent({
      setup: () => () => {
        throw 'string error'
      },
    })
    const ThrowWrapper = createPluginPaneWrapper('a/b:c', StringThrower)
    const mountedThrow = mount(ThrowWrapper, { props: { state: {} } })
    await mountedThrow.vm.$nextTick()
    expect(mountedThrow.text()).toContain('string error')
    mountedThrow.unmount()

    // Adopted style in createPluginPaneWrapper
    class FakeSheet {
      cssText = ''
      replaceSync(text: string) {
        this.cssText = text
      }
    }
    vi.stubGlobal('CSSStyleSheet', FakeSheet)
    Object.defineProperty(document, 'adoptedStyleSheets', {
      value: [],
      writable: true,
      configurable: true,
    })
    Object.defineProperty(ShadowRoot.prototype, 'adoptedStyleSheets', {
      value: [],
      writable: true,
      configurable: true,
    })
    try {
      await styles.load(
        'styled.pane',
        '/styled.css',
        async () => ({ ok: true, text: async () => '.a {}' }) as unknown as Response,
      )
      const StyledWrapper = createPluginPaneWrapper('styled.pane', Comp)
      const mountedStyled = mount(StyledWrapper, {
        props: { state: {} },
        attachTo: document.body,
      })
      await mountedStyled.vm.$nextTick()
      const sr = mountedStyled.element.shadowRoot!
      expect(sr.adoptedStyleSheets.length).toBeGreaterThan(0)
      expect(sr.querySelector('link')).toBeNull()
      expect(sr.querySelector('.plugin-view-styled-pane')).not.toBeNull()
      mountedStyled.unmount()
      expect(sr.adoptedStyleSheets).toHaveLength(0)

      // When attachShadow fails (shadowRoot is null), mounting does not attempt to adopt plugin style onto null
      const attachSpy = vi.spyOn(HTMLElement.prototype, 'attachShadow').mockImplementation(() => {
        throw new Error('no shadow')
      })
      const mountedNoShadow = mount(StyledWrapper, { props: { state: {} } })
      await mountedNoShadow.vm.$nextTick()
      expect(mountedNoShadow.text()).toContain('hi')
      mountedNoShadow.unmount()
      attachSpy.mockRestore()
    } finally {
      styles.clear()
      vi.unstubAllGlobals()
      Reflect.deleteProperty(document, 'adoptedStyleSheets')
      Reflect.deleteProperty(ShadowRoot.prototype, 'adoptedStyleSheets')
    }
  })
})
