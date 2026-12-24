import { WORDS } from '../words'

/** Why the synced vaults could not be listed, as every place that lists them says it. */
export const getListingProblem = (reason: string): string => WORDS.cloudNotListed(reason)
