import { t } from '@/shared/lib/t'

/** Why a vault could not be connected, where no title says so. */
export const getConnectProblem = (reason: string): string => t('sync.notConnected', { reason })
