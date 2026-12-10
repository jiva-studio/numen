import type { PlanOffer } from '../lib/subscriptionView'

export interface SubscribeStartProps {
  canChoosePlan: boolean
  canLinkKey: boolean
  offers: readonly PlanOffer[]
  saving: string
  keyProblem: string
  isLinking: boolean
  plansProblem?: string | undefined
  problems?: readonly string[] | undefined
}
