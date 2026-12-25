import type { chathistory } from '@numen/plugin-sdk/contracts'

type Policy = chathistory.RetentionPolicy

/** The periods the phone keeps chats for, each with its text. */
const PERIODS: readonly { readonly text: string; readonly policy: Policy }[] = [
  { text: '1 month', policy: { unit: 'months', count: 1 } },
  { text: '6 months', policy: { unit: 'months', count: 6 } },
  { text: '1 year', policy: { unit: 'months', count: 12 } },
  { text: 'Forever', policy: { unit: 'forever', count: 0 } },
]

/** Returns the identifier of a policy among the options. */
export const getPolicyId = ({ unit, count }: Policy): string => `${count} ${unit}`

/** The periods as the options of a sheet. */
export const CHAT_PERIODS = PERIODS.map(({ text, policy }) => ({ id: getPolicyId(policy), text }))

/** Returns the policy of an option, undefined for an unknown identifier. */
export const findPolicy = (id: string): Policy | undefined =>
  PERIODS.find(({ policy }) => getPolicyId(policy) === id)?.policy
