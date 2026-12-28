/**
 * Type declarations and domain models for the flashcards preset tab.
 */
import type { Ref } from 'vue'
import type { Field } from '../lib/field'
import type { SettingValue } from '../lib/settings'
import type {
  Curve,
  Goal,
  PresetCounts,
  Settings,
  SettingsBounds,
  StopReason,
} from '../../lib/presets'

/** The value of one row of the receipt. */

interface PresetStatus {
  readonly problems: Readonly<Ref<readonly string[]>>
  readonly stopped: Readonly<Ref<StopReason>>
  readonly errorMessage: Readonly<Ref<string>>
  readonly hasExternalChange: Readonly<Ref<boolean>>
  /** Whether edited settings could not be written. */
  readonly hasUnsavedSettings: Readonly<Ref<boolean>>
}

interface PresetCurveData {
  readonly curve: Readonly<Ref<Curve>>
  readonly place: Readonly<Ref<number>>
  readonly isWaiting: Readonly<Ref<boolean>>
  readonly material: Readonly<Ref<PresetCounts | null>>
}

interface PresetTabActions {
  reload(): void
  chooseGoal(goal: Goal): void
  moveSlider(place: number): void
  flushPending(): void
  updateSetting(field: Field, value: SettingValue): void
  /** Gives up the unsaved settings for the version on disk. */
  takeFile(): void
  /** Writes the unsaved settings, and answers whether none is left unsaved, so the tab may close. */
  close(): Promise<boolean>
  /** Releases the tab without writing, when its file was moved to the trash. */
  discard(): void
}

/** What one preset tab holds. */
export interface PresetTabState {
  readonly id: string
  readonly settings: Readonly<Ref<Settings>>
  readonly bounds: Readonly<Ref<SettingsBounds>>
  readonly curves: PresetCurveData
  readonly status: PresetStatus
  readonly actions: PresetTabActions
}
