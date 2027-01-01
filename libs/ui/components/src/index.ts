/**
 * What an application may use.
 */
import './shared/tokens/theme.css'
import './shared/tokens/window.css'

export { Menu, getContextMenuAnchor, useContextMenu, useOutsidePress } from './shared/ui/menu'
export { Popover, type PopoverTone } from './shared/ui/popover'
export type { MenuItem, MenuTrigger } from './shared/ui/menu'

export { Button } from './shared/ui/button'

export { QrCode } from './shared/ui/qr-code'

export { QrScanner, type QrScannerWords } from './shared/ui/qr-scanner'
export type { ScannerCamera } from './shared/api/camera'

export { NumberField } from './shared/ui/number-field'

export { Switch } from './shared/ui/switch'

export { Slider } from './shared/ui/slider'

export { SegmentedControl } from './shared/ui/segmented'

export { Select, type SelectChoice } from './shared/ui/select'

export { SearchableList, SearchableListPopup } from './shared/ui/searchable-list'
export { filterItems } from './shared/ui/searchable-list'
export type { ListItem, SearchableListWords } from './shared/ui/searchable-list'

export { isTyping } from './shared/lib/dom/typing'
export { isComposingKey } from './shared/lib/dom/composition'

export { KeyCap, getKeyChord } from './shared/ui/key-cap'
export type { Keystroke } from './shared/ui/key-cap'
export { Fingerprint } from './shared/ui/fingerprint'

export {
  createRequestGuard,
  type InFlightRequest,
  type RequestGuard,
} from './shared/lib/async/requestGuard'

export { runInBackground } from './shared/lib/async/background'

export { reportFailure } from './shared/api/report'

export { Spinner } from './shared/ui/spinner'
export { ProgressRing } from './shared/ui/progress-ring'

export { StageList, type Stage, type StageState } from './shared/ui/stage-list'

export { Toast } from './shared/ui/toast'

export { createNamedIcon } from './shared/ui/named-icon'
export { LoadingIndicator } from './shared/ui/loading-indicator'
export { ErrorState } from './shared/ui/error-state'
export { FieldMessage } from './shared/ui/field-message'
export { EmptyBlock } from './shared/ui/empty-block'
export {
  CardAction,
  CardActions,
  IslandCard,
  type CardActionChoice,
  type CardActionItem,
} from './shared/ui/island-card'

export { ConfirmDialog } from './shared/ui/confirm-dialog'
export { Dialog, isModalOpen, provideDialogHost, trackOpenModal } from './shared/ui/dialog'
export { Skeleton } from './shared/ui/skeleton'

export { groupDigits, formatCount, formatPercent, pickPlural } from './shared/lib/format/digits'
export { formatBytes, formatBytesOf } from './shared/model/bytes'
export { formatDay } from './shared/lib/format/date'

export {
  applyLanguageChoice,
  createTranslator,
  getDateLocale,
  getLanguage,
  setLanguage,
} from './shared/model/translator'

export { Prose } from './shared/ui/prose'
export type { LinkPiece } from './shared/lib/text/marks'

export type { TextRange } from './shared/lib/text/textRange'
export { findSpokenLanguage } from './shared/lib/text/spokenLanguage'
export { splitLeadingEmoji, type LeadingEmoji } from './shared/lib/text/leadingEmoji'

export type { Position, Size } from './shared/lib/math/geometry'
export { clamp } from './shared/lib/math/bounds'
export { getAdjacentPlace, type Box } from './shared/lib/dom/place'
export { browserViewport, type Viewport } from './shared/api/viewport'
export { useFreeSpace, useViewport, useWholeViewport } from './shared/model/viewport'
export { getPageNavigationAction, type PageNavigationAction } from './shared/lib/dom/pageNavigation'
export { browserClock, getMonotonicNow, onNextFrame } from './shared/api/clock'
export type { Clock, Paint } from './shared/lib/time/clock'
export { getWriteDelay } from './shared/lib/time/writeDelay'
export {
  doc,
  getCurrentDate,
  getNow,
  hasDocument,
  hasWindow,
  measureLength,
  measureRect,
  measureWindow,
  nav,
  win,
} from './shared/api/dom'
export { joinClasses } from './shared/lib/dom/classes'

export { stepTo } from './shared/lib/dom/roving'

export { DragPreview, usePressDrag } from './shared/ui/drag-preview'

export { Tooltip, useTooltip } from './shared/ui/tooltip'
export { isPageMove, useMenuDismissal } from './shared/ui/menu/interaction/menuDismissal'

export { Tree } from './features/tree'
export type { Row, RowStatus, RowMarker } from './features/tree'
