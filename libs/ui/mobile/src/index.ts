/**
 * What a phone application may use: the floating bar and its parts, the rows,
 * the turns of a chat, the cards and sheets that rise above the bar, what a
 * screen says when it is empty, the screen of a failure that leaves nothing
 * to show, and the switch between screens.
 */
import './styles.css'

export { FloatingButton, type FloatingTone } from './shared/ui/floating-button'
export { InitialAvatar, type AvatarSize, type Hue } from './shared/ui/initial-avatar'
export { ActionRow } from './shared/ui/action-row'
export { ListRow, type RowKind } from './shared/ui/list-row'
export { ScrollPane } from './shared/ui/scroll-pane'
export { SettingsGroup } from './shared/ui/settings-group'
export { ValueRow } from './shared/ui/value-row'
export { WaveFill } from './shared/ui/wave-fill'
export { SwitchRow } from './shared/ui/switch-row'
export { CheckRow } from './shared/ui/check-row'
export { ChoiceRow } from './shared/ui/choice-row'
export { SettingsPage } from './shared/ui/settings-page'
export { ThemeSwatch } from './shared/ui/theme-swatch'
export { PageStack } from './shared/ui/page-stack'
export { PageFoot, type FootAction } from './shared/ui/page-foot'
export { PageNote } from './shared/ui/page-note'
export { NoticeCard } from './shared/ui/notice-card'
export { AlertToast } from './shared/ui/alert-toast'
export { SegmentedControl, type Segment } from './shared/ui/segmented-control'
export { TextField } from './shared/ui/text-field'
export { TextArea } from './shared/ui/text-area'
export { StatusCard, StatusStack, type StackedStatus } from './shared/ui/status-stack'
export { CodeHeading } from './shared/ui/code-heading'
export { SearchableChoices } from './shared/ui/searchable-choices'
export {
  ActionSheet,
  type SheetAction,
  type SheetChoice,
  type SheetFootAction,
  type SheetSection,
} from './shared/ui/action-sheet'
export { MessageBubble } from './shared/ui/message-bubble'
export { IconActions, type IconAction } from './shared/ui/icon-actions'
export { ReplyText } from './shared/ui/reply-text'
export { AnswerCard, type AnswerAction } from './shared/ui/answer-card'
export { PermissionCard, type PermissionRow } from './shared/ui/permission-card'
export { SheetStatus } from './shared/ui/sheet-status'
export { RiseTransition } from './shared/ui/rise-transition'
export { EmptyState } from './shared/ui/empty-state'
export { ViewHeader } from './shared/ui/view-header'
export { GroupHeading } from './shared/ui/group-heading'
export { ErrorScreen } from './shared/ui/error-screen'
export { browserTimer, type Timer } from './shared/api/timer'
export { browserKeyboard, type Keyboard } from './shared/api/keyboard'

export {
  FloatingBar,
  FieldBack,
  MessageField,
  BarInput,
  ViewCapsule,
  useKeyboardInset,
  type AgentLock,
  type AgentTap,
  type BarAvatar,
  type BarView,
  type FloatingBarWords,
  type MessageFieldWords,
  type DictationStatus,
} from './features/floating-bar'
export { ScreenSwitch, type SwitchScreen } from './features/screen-switch'
