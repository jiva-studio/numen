/**
 * What a phone application may use: the floating bar and its parts, the rows,
 * the turns of a chat, the cards and sheets that rise above the bar, the
 * reminder card, and the switch between screens.
 */
import './styles.css'

export { FloatingButton, type FloatingTone } from './shared/ui/floating-button'
export { InitialAvatar, type AvatarSize, type Hue } from './shared/ui/initial-avatar'
export { ListRow, type RowKind } from './shared/ui/list-row'
export { MessageBubble } from './shared/ui/message-bubble'
export { ReplyText } from './shared/ui/reply-text'
export { AnswerCard } from './shared/ui/answer-card'
export { ChoiceSheet, type SheetChoice, type SheetSection } from './shared/ui/choice-sheet'
export { SheetButton } from './shared/ui/sheet-button'
export { SheetStatus } from './shared/ui/sheet-status'
export { RiseTransition } from './shared/ui/rise-transition'
export { ReminderCard } from './shared/ui/reminder-card'
export { browserTimer, type Timer } from './shared/api/timer'
export { browserKeyboard, type Keyboard } from './shared/api/keyboard'

export {
  FloatingBar,
  MESSAGE_FIELD_WORDS,
  MessageField,
  SearchField,
  ViewCapsule,
  type BarAvatar,
  type BarView,
  type FloatingBarWords,
  type MessageFieldWords,
  type DictationStatus,
} from './features/floating-bar'
export { ScreenSwitch, type SwitchScreen } from './features/screen-switch'
