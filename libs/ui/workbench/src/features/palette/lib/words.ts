/** The words the palette is drawn with, and the ones it uses where the caller gives none. */
import { t } from '@/shared/model/t'
import type { ActionWords } from './actions'

/**
 * `name` names the palette, `placeholder` is shown in the empty field, `heading` is the question above the field,
 * `crumb` the step the field is on, and `actions` the words of the action panel.
 */
export interface PaletteWords {
  name?: string
  placeholder?: string
  heading?: string | undefined
  crumb?: string
  actions?: ActionWords
}

/** The words given, over the defaults for the ones left out. */
export const resolvePaletteWords = (words: PaletteWords) => ({
  name: t('palette.name'),
  placeholder: t('palette.search'),
  crumb: '',
  actions: {
    name: t('palette.actions'),
    placeholder: t('palette.searchActions'),
    silence: t('palette.noActions'),
  },
  ...words,
})
