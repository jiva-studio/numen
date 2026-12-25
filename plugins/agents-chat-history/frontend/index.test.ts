import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { describe, expect, it } from 'vitest'
import { activate } from './index'
import RetentionPanel from './ui/RetentionPanel.vue'

describe('activate', () => {
  it('registers the settings view the manifest declares', () => {
    const context = createMockPluginContext()
    activate(context)
    expect(context.getRegisteredSettingsViews()).toMatchObject([
      { id: 'retention', component: RetentionPanel },
    ])
  })
})
