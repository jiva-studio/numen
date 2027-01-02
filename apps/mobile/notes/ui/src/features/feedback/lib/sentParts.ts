import { t } from '@/shared/lib/t'
import type { FeedbackDevice, FeedbackRating } from './feedback'

/** One part of the feedback as the sheet lists it. */
export interface SentPart {
  readonly name: string
  readonly text: string
}

const PLATFORM_NAMES: Readonly<Record<string, string>> = { android: 'Android', ios: 'iOS' }

/** Returns the title of the sheet: a bad rating is a report. */
export const getSheetTitle = (rating: FeedbackRating): string =>
  rating === 'down' ? t('feedback.report') : t('feedback.title')

/** Lists what is sent beside the comment and the conversation, without the parts that are empty. */
export function getSentParts(form: {
  readonly rating: FeedbackRating
  readonly passages: { readonly question: string; readonly reply: string; readonly model: string }
  readonly device: FeedbackDevice
}): readonly SentPart[] {
  const { rating, passages, device } = form
  return [
    { name: t('feedback.rating'), text: t(rating === 'up' ? 'feedback.good' : 'feedback.bad') },
    { name: t('feedback.question'), text: passages.question },
    { name: t('feedback.reply'), text: passages.reply },
    { name: t('feedback.model'), text: passages.model },
    { name: t('feedback.platform'), text: PLATFORM_NAMES[device.platform] ?? device.platform },
    { name: t('feedback.version'), text: device.appVersion },
  ].filter((part) => part.text !== '')
}
