/** The permission read and set through the real client of the plugin, whose answers the test gives. */
import { describe, expect, it } from 'vitest'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { createAiPermissionApi } from './aiPermission'

const NOT_SAVED = new PluginRefusal('unavailable', 'The choice could not be saved.', 503)

function createPermission(stored: string, setPermission: unknown = {}) {
  const plugin = createPluginFetch({
    GetPermission: { state: stored },
    SetPermission: setPermission,
  })
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  const permission = createAiPermissionApi(plugins, 'test.compute.service', 'https://example.com')
  const getSent = () => plugin.getRequests('SetPermission').map((one) => one.body)
  return { permission, getSent }
}

describe('the permission of the AI services', () => {
  it('is not known before it was read, and is what the plugin keeps after', async () => {
    const { permission } = createPermission('undecided')
    expect(permission.state.value).toBeUndefined()
    await permission.load()
    expect(permission.state.value).toBe('undecided')
  })

  it('is allowed once the plugin kept it', async () => {
    const { permission, getSent } = createPermission('undecided')
    expect((await permission.allow()).ok).toBe(true)
    expect(getSent()).toEqual([{ state: 'allowed' }])
    expect(permission.state.value).toBe('allowed')
  })

  it('stays undecided when the plugin could not keep it', async () => {
    const { permission } = createPermission('undecided', NOT_SAVED)
    await permission.load()
    expect((await permission.allow()).ok).toBe(false)
    expect(permission.state.value).toBe('undecided')
  })

  it('is off before the plugin answers', async () => {
    const { permission, getSent } = createPermission('allowed')
    await permission.load()
    const turningOff = permission.disable()
    expect(permission.state.value).toBe('off')
    await turningOff
    expect(getSent()).toEqual([{ state: 'off' }])
    expect(permission.state.value).toBe('off')
  })

  it('is what the plugin says after it could not keep the choice', async () => {
    const { permission } = createPermission('allowed', NOT_SAVED)
    expect((await permission.disable()).ok).toBe(false)
    expect(permission.state.value).toBe('allowed')
  })
})
