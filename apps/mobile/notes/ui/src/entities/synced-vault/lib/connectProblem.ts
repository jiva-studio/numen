import { WORDS } from '../words'

/** Why a vault could not be connected, where no title says so. */
export const getConnectProblem = (reason: string): string => WORDS.notConnected(reason)
