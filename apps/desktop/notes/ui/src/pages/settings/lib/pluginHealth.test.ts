import { afterEach, describe, expect, it } from 'vitest'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator, getLanguage, setLanguage } from '@numen/ui'
import type { PluginHealthItem } from '@/entities/plugin'
import { getManagedHealth, getMarkedSettings } from './pluginHealth'
import { t } from '@/shared/lib/t'

afterEach(() => {
  setLanguage('en')
  setPluginLocales([], { createTranslator, getLanguage })
})

describe('getManagedHealth and getMarkedSettings', () => {
  const items: readonly PluginHealthItem[] = [
    {
      pluginId: 'p1',
      key: 'titled',
      severity: 'error',
      text: 'Has custom title',
      detail: 'd1',
      params: {},
      action: { command: 'cmd.allowed', values: { setting: 'source' }, title: 'Open Source' },
    },
    {
      pluginId: 'p1',
      key: 'untitled',
      severity: 'warning',
      text: 'Uses fallback title',
      detail: 'd2',
      params: {},
      action: { command: 'cmd.allowed', values: { setting: '' }, title: '' },
    },
    {
      pluginId: 'p1',
      key: 'disallowed',
      severity: 'warning',
      text: 'Cannot run command',
      detail: 'd3',
      params: {},
      action: { command: 'cmd.denied', values: {}, title: 'Ignored' },
    },
    {
      pluginId: 'p1',
      key: 'no-action',
      severity: 'error',
      text: 'No action',
      detail: 'd4',
      params: {},
    },
    {
      pluginId: 'p2',
      key: 'other',
      severity: 'error',
      text: 'Other plugin',
      detail: 'd5',
      params: {},
      action: { command: 'cmd.allowed', values: { setting: 'otherSetting' }, title: 'Other' },
    },
  ]

  it('filters health items by plugin and resolves action labels', () => {
    expect(
      getManagedHealth(items, 'p1', {
        canRunCommand: (cmd) => cmd === 'cmd.allowed',
        isPluginEnabled: () => false,
      }),
    ).toStrictEqual([
      {
        key: 'titled',
        severity: 'error',
        text: 'Has custom title',
        detail: 'd1',
        actionLabel: 'Open Source',
      },
      {
        key: 'untitled',
        severity: 'warning',
        text: 'Uses fallback title',
        detail: 'd2',
        actionLabel: t('settings.fix'),
      },
      {
        key: 'disallowed',
        severity: 'warning',
        text: 'Cannot run command',
        detail: 'd3',
        actionLabel: '',
      },
      {
        key: 'no-action',
        severity: 'error',
        text: 'No action',
        detail: 'd4',
        actionLabel: '',
      },
    ])
  })

  it('gives the text, the detail and the title of the action in the current language', () => {
    const texts = {
      'health.upload': 'Файлов не отправлено: {count}',
      'health.upload.detail': 'Хранилище {vault}',
      'health.upload.action': 'Открыть {vault}',
    }
    const english = Object.fromEntries(Object.keys(texts).map((key) => [key, key]))
    setPluginLocales(
      [{ id: 'p1', locales: { en: JSON.stringify(english), ru: JSON.stringify(texts) } }],
      { createTranslator, getLanguage },
    )
    setLanguage('ru')

    expect(
      getManagedHealth(
        [
          {
            pluginId: 'p1',
            key: 'upload',
            severity: 'error',
            text: 'health.upload',
            detail: 'health.upload.detail',
            params: { count: '3', vault: 'Herbarium' },
            action: { command: 'cmd.allowed', values: {}, title: 'health.upload.action' },
          },
        ],
        'p1',
        { canRunCommand: () => true, isPluginEnabled: () => false },
      ),
    ).toStrictEqual([
      {
        key: 'upload',
        severity: 'error',
        text: 'Файлов не отправлено: 3',
        detail: 'Хранилище Herbarium',
        actionLabel: 'Открыть Herbarium',
      },
    ])
  })

  it('offers to enable a plugin only while that plugin is off', () => {
    const needs: readonly PluginHealthItem[] = [
      {
        pluginId: 'md.numen.sync',
        key: 'subscription-needed',
        severity: 'error',
        text: 'Sync needs a subscription',
        detail: '',
        params: {},
        action: {
          command: 'app:plugin.enable',
          values: { plugin: 'md.numen.account' },
          title: 'Enable Numen Account',
        },
      },
    ]
    const readLabel = (isAccountOn: boolean) =>
      getManagedHealth(needs, 'md.numen.sync', {
        canRunCommand: (cmd) => cmd === 'app:plugin.enable',
        isPluginEnabled: (id) => id === 'md.numen.account' && isAccountOn,
      })[0]?.actionLabel

    expect(readLabel(false)).toBe('Enable Numen Account')
    expect(readLabel(true)).toBe('')
  })

  it('returns only non-empty setting keys for the requested plugin', () => {
    expect(getMarkedSettings(items, 'p1')).toStrictEqual(['source'])
    expect(getMarkedSettings(items, 'p2')).toStrictEqual(['otherSetting'])
    expect(getMarkedSettings(items, 'p3')).toStrictEqual([])
  })
})
