import { t } from '@/shared/lib/t'

/** Why the synced vaults could not be listed, as every place that lists them says it. */
export const getListingProblem = (reason: string): string => t('sync.cloudNotListed', { reason })
