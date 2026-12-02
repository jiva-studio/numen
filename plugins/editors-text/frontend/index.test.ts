import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import type { Component } from 'vue'
import { createNamedIcon } from '@numen/ui'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { activate } from './index'

const ICON_LOAD_TIMEOUT = 30_000

const drawIcon = (icon: Component): Promise<string> => {
  const wrapper = mount(icon)
  return vi.waitFor(
    () => {
      const svg = wrapper.find('svg')
      expect(svg.exists()).toBe(true)
      return svg.element.innerHTML
    },
    { timeout: ICON_LOAD_TIMEOUT, interval: 50 },
  )
}

const activateWithoutVault = () => {
  const context = createMockPluginContext({
    initialEditorSettings: { lineNumbers: false, softWrap: true },
  })
  activate(context, createMockHostServices())
  return context
}

describe('the Text Editor plugin activated', () => {
  it('registers the text reader under its title, and nothing for notes', () => {
    const context = activateWithoutVault()

    expect(context.getRegisteredReaders().map((one) => [one.id, one.title])).toStrictEqual([
      ['text', 'Text Editor'],
    ])
    expect(context.getRegisteredTabKinds()).toStrictEqual([])
    expect(context.getRegisteredViews()).toStrictEqual([])
  })

  it(
    'draws its reader with the file-type icon the manifest names',
    async () => {
      const icon = activateWithoutVault().getRegisteredReaders()[0]?.icon
      if (!icon) throw new Error('the plugin registered its reader without an icon')

      expect(await drawIcon(icon)).toBe(await drawIcon(createNamedIcon('file-type')))
    },
    ICON_LOAD_TIMEOUT * 1.5,
  )
})
