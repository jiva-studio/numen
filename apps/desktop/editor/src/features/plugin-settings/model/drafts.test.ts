import { ref, shallowRef } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { PluginSettingInfo } from '@/entities/settings'
import type { JsonValue } from '@/shared/api/json'
import { createInstallation, createPluginInfo } from '@/testing/settings/installation'
import { appendPathEntry, useTextDrafts, removePathEntry } from './drafts'
import { usePluginFields, usePluginPaths, useSettingDefaults } from './usePluginFields'
import { useSettingsViews } from './useSettingsViews'

describe('useTextDrafts', () => {
  it('holds the text typed at a key until it is written and preserves other keys', () => {
    const write = vi.fn()
    const text = useTextDrafts(write)
    text.setDraft('endpoint', 'http://127.0.0.1:9/v1')
    text.setDraft('model', 'gpt-4')
    expect(text.getDraft('endpoint')).toBe('http://127.0.0.1:9/v1')
    expect(text.getDraft('model')).toBe('gpt-4')
    expect(text.getDraft('other')).toBeUndefined()

    text.writeDraft('endpoint', 'http://127.0.0.1:9/v1')
    expect(write).toHaveBeenCalledWith('endpoint', 'http://127.0.0.1:9/v1')
    expect(text.getDraft('endpoint')).toBeUndefined()
    expect(text.getDraft('model')).toBe('gpt-4')
  })
})

describe('appendPathEntry and removePathEntry', () => {
  it('appends non-empty unique paths and trims existing entries', () => {
    expect(appendPathEntry('/opt/a', '')).toBe('/opt/a')
    expect(appendPathEntry('', '/opt/a')).toBe('/opt/a')
    expect(appendPathEntry('/opt/a', '/opt/a')).toBe('/opt/a')
    expect(appendPathEntry('  /opt/a \n\n /opt/b  ', '/opt/b')).toBe('/opt/a\n/opt/b')
    expect(appendPathEntry('  /opt/a \n\n /opt/b  ', '/opt/c')).toBe('/opt/a\n/opt/b\n/opt/c')
  })

  it('removes a specific path or clears all when targetPath is empty or omitted', () => {
    expect(removePathEntry('/opt/a\n/opt/b')).toBe('')
    expect(removePathEntry('/opt/a\n/opt/b', '')).toBe('')
    expect(removePathEntry('  /opt/a \n\n /opt/b  ', '/opt/a')).toBe('/opt/b')
    expect(removePathEntry('/opt/a\n/opt/b\n/opt/c', '/opt/b')).toBe('/opt/a\n/opt/c')
  })
})

describe('usePluginFields, useSettingDefaults, and usePluginPaths', () => {
  it('coerces setting types and falls back when stored values have wrong types', () => {
    const stored: Record<string, JsonValue | undefined> = {
      boolTrue: true,
      boolBad: 'yes',
      numBad: 'nan',
      strBad: 123,
    }
    const plugin = createPluginInfo('p1', 'P1', {
      settings: [
        { key: 'boolTrue', type: 'boolean', title: 'B1', description: '', default: false },
        { key: 'boolBad', type: 'boolean', title: 'B2', description: '', default: false },
        { key: 'numBad', type: 'number', title: 'N1', description: '', default: 7 },
        { key: 'strBad', type: 'string', title: 'S1', description: '', default: 'fallback' },
        { key: 'noDefault', type: 'string', title: 'ND', description: '', default: undefined },
      ],
    })
    const installation = createInstallation({
      getSetting: (at) => stored[at[1] ?? ''],
    })
    const deps = {
      getSettings: () => installation.settings,
      getHost: () => installation.plugin,
      getPlugin: () => plugin,
    }

    const fields = usePluginFields(deps)
    expect(fields.getBooleanSetting('boolTrue', false)).toBe(true)
    expect(fields.getBooleanSetting('boolBad', false)).toBe(false)
    expect(fields.getNumberSetting('numBad', 7)).toBe(7)
    expect(fields.getNumberSetting('missingNum', undefined)).toBe(0)
    expect(fields.getStringSetting('strBad', 'fallback')).toBe('fallback')
    expect(fields.getStringSetting('missingStr', undefined)).toBe('')

    const defaults = useSettingDefaults(deps)
    defaults.resetSetting({
      key: 'noDefault',
      type: 'string',
      title: 'ND',
      description: '',
      default: undefined,
    })
    expect(installation.settings.write).not.toHaveBeenCalled()
  })

  it('handles path selection guards, multiple file paths, and clearing problems', async () => {
    const multiSetting: PluginSettingInfo = {
      key: 'files',
      type: 'file',
      multiple: true,
      title: 'Files',
      description: '',
      default: undefined,
    }
    const folderSetting: PluginSettingInfo = {
      key: 'dir',
      type: 'string',
      multiple: true,
      title: 'Dir',
      description: '',
      default: '',
    }
    const currentId = ref('p1')
    const currentValue = shallowRef<JsonValue | undefined>('/opt/first')
    let resolveChoose: ((problem: string) => void) | undefined

    const installation = createInstallation({
      getSetting: () => currentValue.value,
      choosePath: vi.fn(
        () =>
          new Promise<string>((resolve) => {
            resolveChoose = resolve
          }),
      ),
    })
    const deps = {
      getSettings: () => installation.settings,
      getHost: () => installation.plugin,
      getPlugin: () => createPluginInfo(currentId.value, 'P', { settings: [multiSetting] }),
    }
    const fields = usePluginFields(deps)
    const paths = usePluginPaths(deps, fields)

    expect(paths.hasManyPaths(multiSetting)).toBe(true)
    expect(paths.hasManyPaths(folderSetting)).toBe(false)

    // When problem is non-empty, does not append or write
    paths.choosePath(multiSetting)
    resolveChoose?.('rejected')
    await flushPromises()
    expect(paths.problems.value).toStrictEqual({ files: 'rejected' })
    expect(installation.settings.write).not.toHaveBeenCalled()

    // When previous is empty and problem is empty, does not append
    currentValue.value = ''
    paths.choosePath(multiSetting)
    resolveChoose?.('')
    await flushPromises()
    expect(installation.settings.write).not.toHaveBeenCalled()

    // When previous is non-empty and new setting value is undefined, appends empty fallback cleanly
    currentValue.value = '/opt/first'
    paths.choosePath(multiSetting)
    currentValue.value = undefined
    resolveChoose?.('')
    await flushPromises()
    expect(installation.settings.write).toHaveBeenCalledWith([
      { at: ['p1', 'files'], value: '"/opt/first"' },
    ])

    // When plugin changes while choosePath is in flight, drops result
    paths.problems.value = { files: 'err-a', other: 'err-b' }
    paths.choosePath(multiSetting)
    currentId.value = 'p2'
    resolveChoose?.('late-error')
    await flushPromises()
    expect(paths.problems.value).toStrictEqual({ files: 'err-a', other: 'err-b' })

    // clearPath clears only the target setting's problem
    paths.clearPath(multiSetting)
    expect(paths.problems.value).toStrictEqual({ files: '', other: 'err-b' })
  })
})

describe('useSettingsViews', () => {
  it('answers no views for a plugin that registered none', () => {
    const installation = createInstallation()

    const views = useSettingsViews({
      getSettings: () => installation.settings,
      getHost: () => installation.plugin,
      getPlugin: () => createPluginInfo('no-views', 'No Views'),
    })
    expect(views.views.value).toStrictEqual([])
  })
})
