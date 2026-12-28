import type { LinkDirection } from '@numen/plugin-sdk'
import type { NameRelation } from '../types'
import { t } from './t'

/** What a name is to a person using assistive technology: its title, and how it is related to the note it is named under. */
export const getNameLabel = (
  title: string,
  owner: string,
  relation: NameRelation,
  direction: LinkDirection = 'both',
): string =>
  t(relation === 'reference' ? `label.reference.${direction}` : `label.${relation}`, {
    title,
    owner,
  })
