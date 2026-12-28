import { formatPercent } from '@numen/ui'
import { t } from '../../lib/t'
import type { BuyFact, LearningFact, MaterialFact } from './facts'

/** A count formatted for display. */
export const count = (value: number): string => `${Math.round(value)}`

/** An error clause as a sentence. */
export const sayAsSentence = (clause: string): string =>
  `${clause.charAt(0).toUpperCase()}${clause.slice(1)}.`

/** A fact about what a setting provides, formatted as text. */
export const formatBuyFact = (fact: BuyFact): string => {
  switch (fact.kind) {
    case 'daysOff':
      return t('preset.daysOff', { count: Math.round(fact.days) })
    case 'minutesADay':
      return t('preset.minutesADay', { count: Math.round(fact.minutes) })
    case 'remembered':
      return t('preset.remembered', { share: formatPercent(fact.share) })
    case 'cardsASession':
      return t('preset.cardsASession', { count: Math.round(fact.cards) })
    case 'cannotGetThere':
      return t('preset.notReachable', { short: count(fact.short), cards: count(fact.cards) })
    case 'overdueGone':
      return t('preset.overdueGone', { count: Math.round(fact.days) })
    case 'overdueStays':
      return t('preset.overdueStays', { count: Math.round(fact.horizon) })
  }
}

export const formatMaterialFact = (fact: MaterialFact): { figure: string; name: string } => {
  const figure = count(fact.count)
  switch (fact.kind) {
    case 'decks':
      return { figure, name: t('preset.materialDecks', { count: Math.round(fact.count) }) }
    case 'cards':
      return { figure, name: t('preset.materialCards', { count: Math.round(fact.count) }) }
    case 'overdue':
      return { figure, name: t('preset.materialOverdue') }
    case 'unbegun':
      return { figure, name: t('preset.materialNew') }
  }
}

/** A fact about what is learned, formatted as a figure and its name. */
export const formatLearningFact = (fact: LearningFact): { figure: string; name: string } => {
  switch (fact.kind) {
    case 'notYet':
      return { figure: t('preset.notYet'), name: t('preset.daysAhead') }
    case 'allToday':
      return { figure: t('preset.today'), name: t('preset.allLearned') }
    case 'daysToLearn':
      return {
        figure: count(fact.days),
        name: t('preset.daysToLearn', { count: Math.round(fact.days) }),
      }
    case 'learnedToday':
      return {
        figure: t('preset.learnedOf', { learned: count(fact.learned), cards: count(fact.cards) }),
        name: t('preset.learnedToday'),
      }
  }
}
