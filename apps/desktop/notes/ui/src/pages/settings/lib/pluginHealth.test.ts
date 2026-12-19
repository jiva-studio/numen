import { describe, expect, it } from 'vitest'
import type { PluginHealthItem } from '@/entities/plugin'
import { getManagedHealth, getMarkedSettings } from './pluginHealth'
import { WORDS as words } from '../words'

describe('getManagedHealth and getMarkedSettings', () => {
  const items: readonly PluginHealthItem[] = [
    {
      pluginId: 'p1',
      key: 'titled',
      severity: 'error',
      text: 'Has custom title',
      detail: 'd1',
      action: { command: 'cmd.allowed', values: { setting: 'source' }, title: 'Open Source' },
    },
    {
      pluginId: 'p1',
      key: 'untitled',
      severity: 'warning',
      text: 'Uses fallback title',
      detail: 'd2',
      action: { command: 'cmd.allowed', values: { setting: '' }, title: '' },
    },
    {
      pluginId: 'p1',
      key: 'disallowed',
      severity: 'warning',
      text: 'Cannot run command',
      detail: 'd3',
      action: { command: 'cmd.denied', values: {}, title: 'Ignored' },
    },
    {
      pluginId: 'p1',
      key: 'no-action',
      severity: 'error',
      text: 'No action',
      detail: 'd4',
    },
    {
      pluginId: 'p2',
      key: 'other',
      severity: 'error',
      text: 'Other plugin',
      detail: 'd5',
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
        actionLabel: words.healthAction,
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

  it('offers to enable a plugin only while that plugin is off', () => {
    const needs: readonly PluginHealthItem[] = [
      {
        pluginId: 'md.numen.sync',
        key: 'subscription-needed',
        severity: 'error',
        text: 'Sync needs a subscription',
        detail: '',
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
