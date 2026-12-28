import type { chathistory } from '@numen/plugin-sdk/contracts'
import { t } from './t'

type Policy = chathistory.RetentionPolicy

/** The periods a person chooses from, each with the key of its text. */
const PERIODS = [
  { key: 'retention.oneMonth', policy: { unit: 'months', count: 1 } },
  { key: 'retention.sixMonths', policy: { unit: 'months', count: 6 } },
  { key: 'retention.oneYear', policy: { unit: 'months', count: 12 } },
  { key: 'retention.forever', policy: { unit: 'forever', count: 0 } },
] as const

/** Returns the identifier of a policy among the choices. */
export const getPolicyId = ({ unit, count }: Policy): string => `${count} ${unit}`

/** The periods as the choices of a select. */
export const listPeriodChoices = () =>
  PERIODS.map(({ key, policy }) => ({ id: getPolicyId(policy), text: t(key) }))

/** Returns the policy of a choice, undefined for an unknown identifier. */
export const findPolicy = (id: string): Policy | undefined =>
  PERIODS.find(({ policy }) => getPolicyId(policy) === id)?.policy
