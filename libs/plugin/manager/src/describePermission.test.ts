import { describe, expect, it } from 'vitest'
import { describePermission } from './describePermission'
import { PERMISSION } from './vocabulary'

describe('describePermission', () => {
  it.each(Object.values(PERMISSION))('describes the permission %s in plain words', (permission) => {
    expect(describePermission(permission)).not.toBe('Access the app does not describe.')
  })

  it('names the operation of a connections permission', () => {
    expect(describePermission('connections:use:chat.complete')).toBe(
      'Call chat.complete through your connections.',
    )
  })

  it('says it does not describe an unknown permission', () => {
    expect(describePermission('vault:erase')).toBe('Access the app does not describe.')
  })
})
