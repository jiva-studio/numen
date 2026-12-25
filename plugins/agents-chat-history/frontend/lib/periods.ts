import type { chathistory } from '@numen/plugin-sdk/contracts'

type Policy = chathistory.RetentionPolicy

/** The periods a person chooses from, each with its text. */
const PERIODS: readonly { readonly text: string; readonly policy: Policy }[] = [
  { text: '1 month', policy: { unit: 'months', count: 1 } },
  { text: '6 months', policy: { unit: 'months', count: 6 } },
  { text: '1 year', policy: { unit: 'months', count: 12 } },
  { text: 'Forever', policy: { unit: 'forever', count: 0 } },
]

/** Returns the identifier of a policy among the choices. */
export const getPolicyId = ({ unit, count }: Policy): string => `${count} ${unit}`

/** The periods as the choices of a select. */
export const PERIOD_CHOICES = PERIODS.map(({ text, policy }) => ({ id: getPolicyId(policy), text }))

/** Returns the policy of a choice, undefined for an unknown identifier. */
export const findPolicy = (id: string): Policy | undefined =>
  PERIODS.find(({ policy }) => getPolicyId(policy) === id)?.policy
