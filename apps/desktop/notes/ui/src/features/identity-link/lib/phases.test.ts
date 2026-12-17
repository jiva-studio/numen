import { describe, expect, it } from 'vitest'
import { isOwnFactsView, isQrView, isStepsView, type LinkView } from './phases'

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
  it('draws the steps in the views of a link that is going on', () => {
    expect(ALL.filter(isStepsView)).toStrictEqual(['preparing', 'qr', 'peer', 'linking', 'linked'])
  })

  it('shows the device facts in the waiting and account views', () => {
    expect(ALL.filter(isOwnFactsView)).toStrictEqual(['waiting', 'account'])
  })

  it('draws the QR code while it is shown or prepared', () => {
    expect(ALL.filter(isQrView)).toStrictEqual(['preparing', 'qr'])
  })
})
