import type { LegalDocument } from '@numen/plugin-sdk'
import type { SubscriptionRole } from '../../types'
import type { PlanOffer } from '../lib/subscriptionView'

export interface AccountActionsProps {
  legal: readonly LegalDocument[]
  hasAccountActions: boolean
  canManage: boolean
  canChange: boolean
  canUnlink: boolean
  isExporting: boolean
  role: SubscriptionRole | undefined
  isChargedByAppStore: boolean
  offers: readonly PlanOffer[]
  saving: string
  currentId: string
  currentLine: string
}
