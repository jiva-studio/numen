import { describe, expect, it } from 'vitest'
import { getLinkFailure } from './failure'

describe('the failure of a link dialog', () => {
  it('says the server is unavailable when the link stalls', () => {
    expect(getLinkFailure('stalled', undefined, '')).toStrictEqual({
      heading: 'The link did not start',
      message: 'Numen Account server is unavailable. Try again later.',
    })
  })

  it('says the problem of a refused start', () => {
    expect(getLinkFailure('refused', undefined, 'Another link is running.')?.message).toBe(
      'Another link is running.',
    )
  })

  it('has none while the link goes on', () => {
    expect(getLinkFailure('qr', undefined, 'clipboard')).toBeUndefined()
  })
})
