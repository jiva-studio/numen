import { describe, expect, it } from 'vitest'
import { isOwnFactsView, isQrView, type LinkView } from './phases'

const ALL: readonly LinkView[] = [
  'scan',
  'preparing',
  'stalled',
  'refused',
  'qr',
  'waiting',
  'peer',
  'account',
  'linking',
  'linked',
  'failed',
]

describe('the views of a link dialog', () => {
  it('shows the device facts in the waiting and account views', () => {
    expect(ALL.filter(isOwnFactsView)).toStrictEqual(['waiting', 'account'])
  })

  it('draws the QR code while it is shown or prepared', () => {
    expect(ALL.filter(isQrView)).toStrictEqual(['preparing', 'qr'])
  })
})
