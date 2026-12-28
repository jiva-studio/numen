import { t } from '@/shared/lib/t'

/** Why a link failed, for the reason the core gave. */
export const getLinkReason = (reason: string | undefined): string => {
  switch (reason) {
    case 'declined':
      return t('link.declined')
    case 'deviceHasIdentity':
      return t('link.deviceHasIdentity')
    case 'cancelled':
      return t('link.cancelled')
    case 'expired':
      return t('link.expired')
    case 'staleChain':
      return t('link.staleChain')
    default:
      return t('link.failed')
  }
}
