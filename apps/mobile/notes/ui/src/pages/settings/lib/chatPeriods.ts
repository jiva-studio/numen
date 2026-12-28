import type { chathistory } from '@numen/plugin-sdk/contracts'
import { t, type TextKey } from '@/shared/lib/t'

type Policy = chathistory.RetentionPolicy

/** The periods the phone keeps chats for, each with its text. */
const PERIODS: readonly { readonly text: TextKey; readonly policy: Policy }[] = [
  { text: 'settings.chats.oneMonth', policy: { unit: 'months', count: 1 } },
  { text: 'settings.chats.sixMonths', policy: { unit: 'months', count: 6 } },
  { text: 'settings.chats.oneYear', policy: { unit: 'months', count: 12 } },
  { text: 'settings.chats.forever', policy: { unit: 'forever', count: 0 } },
]

/** Returns the identifier of a policy among the options. */
export const getPolicyId = ({ unit, count }: Policy): string => `${count} ${unit}`

/** The periods as the options of a sheet. */
export const getChatPeriods = () =>
  PERIODS.map(({ text, policy }) => ({ id: getPolicyId(policy), text: t(text) }))

/** Returns the policy of an option, undefined for an unknown identifier. */
export const findPolicy = (id: string): Policy | undefined =>
  PERIODS.find(({ policy }) => getPolicyId(policy) === id)?.policy
