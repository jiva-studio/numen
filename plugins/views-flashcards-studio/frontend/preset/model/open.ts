/**
 * Tab state and coordinator for an open flashcard preset.
 */
import { StopReason } from '../../lib/stop'
import { ref, shallowRef, type Ref } from 'vue'
import { formatErrorMessage, type MessageWriter, type UnsavedBuffer } from '@numen/plugin-sdk'
import {
  DEFAULTS,
  type Goal,
  type Presets,
  type Settings,
  type SettingsBounds,
} from '../../lib/presets'
import { findNearestGridValue, getGoalValue, produceSchedule } from '../lib/curve'
import { getShapeKey, getGoalField } from '../lib/fields'
import { WORDS as words } from '../lib/words'
import { applyGoal, applyTypedSetting, findGridIndex, reconcileSettings } from '../lib/settings'
import { updateCurves } from './curves'
import { createCurveState, type CurveState } from './curveState'
import { createWriteQueue, takeRead, type WriteOptions, type WriteQueue } from './presetWrite'
import { discardWrites, requestWrite, writeUnsaved } from './writeQueue'
import type { PresetTabState } from './types'
import type { Field } from '../lib/field'
import type { SettingValue } from '../lib/settings'

/** State held by one open preset tab. */
export interface OpenPreset {
  readonly path: Ref<string>
  readonly settings: Ref<Settings>
  readonly problems: Ref<readonly string[]>
  readonly stopped: Ref<StopReason>
  readonly curves: CurveState
  readonly writeQueue: WriteQueue
}

export function createOpenPreset(path: string, today: string, bounds: SettingsBounds): OpenPreset {
  return {
    path: ref(path),
    settings: shallowRef<Settings>(DEFAULTS),
    problems: shallowRef<readonly string[]>([]),
    stopped: ref<StopReason>(StopReason.NOTHING),
    curves: createCurveState(DEFAULTS, today, bounds),
    writeQueue: createWriteQueue(),
  }
}

export interface ReadPresetContext {
  core: Presets
  bounds: Ref<SettingsBounds>
  titles: Map<string, string>
  today: string
}

/** Reads the preset settings and curve from the vault. */
export const readPreset = async (one: OpenPreset, context: ReadPresetContext): Promise<void> => {
  const { core, bounds, titles, today } = context
  const queue = one.writeQueue
  let answer
  try {
    answer = await core.read(one.path.value)
  } catch {
    // The window states what failed; the error returned by the call adds nothing the user can act on.
    one.writeQueue.status.errorMessage.value = words.unreachable
    one.curves.current.isWaiting.value = false
    return
  }
  if (answer.ok && !takeRead(queue, answer.value)) return
  one.writeQueue.status.errorMessage.value = answer.ok ? '' : words.notRead(answer.error)
  if (answer.ok) one.writeQueue.status.hasFailedWrite.value = false
  one.writeQueue.status.hasExternalChange.value = false
  one.curves.requests.answers.clear()
  const readItem = answer.ok ? answer.value.preset : null
  if (answer.ok) {
    bounds.value = answer.value.bounds
  }
  if (!readItem) {
    one.problems.value = []
    one.stopped.value = StopReason.NOTHING
    one.curves.current.isWaiting.value = false
    return
  }
  if (readItem.title) titles.set(one.path.value, readItem.title)
  one.problems.value = readItem.problems
  one.stopped.value = readItem.stopsOn
  one.settings.value = reconcileSettings(
    readItem.settings,
    one.settings.value,
    one.writeQueue.unsaved.dirtyFields,
  )
  await updateCurves(one.curves, {
    path: one.path.value,
    getSettings: () => one.settings.value,
    core,
    bounds: bounds.value,
    today,
    setErrorMessage: (msg) => {
      one.writeQueue.status.errorMessage.value = msg
    },
  })
}

export interface PresetStateContext {
  onClosed: (path: string) => void
  core: Presets
  bounds: Ref<SettingsBounds>
  writeMessage: MessageWriter
  getToday: () => string
  titles: Map<string, string>
}

/** Shows the failure of an operation that runs in the background. */
export const createFailureReporter =
  (context: { readonly writeMessage: MessageWriter }) =>
  (error: unknown): void => {
    context.writeMessage(formatErrorMessage(error), 'error')
  }

/** What a write of the preset is sent with. */
export const createWriteOptions = (
  one: OpenPreset,
  context: Pick<PresetStateContext, 'core' | 'writeMessage'>,
): WriteOptions => ({
  path: one.path.value,
  getSettings: () => one.settings.value,
  core: context.core,
  writeMessage: context.writeMessage,
})

const redrawCurves = (one: OpenPreset, context: PresetStateContext): void => {
  updateCurves(one.curves, {
    path: one.path.value,
    getSettings: () => one.settings.value,
    core: context.core,
    bounds: context.bounds.value,
    today: context.getToday(),
    setErrorMessage: (msg) => {
      one.writeQueue.status.errorMessage.value = msg
    },
  }).catch(createFailureReporter(context))
}

const readAgain = (one: OpenPreset, context: PresetStateContext): Promise<void> =>
  readPreset(one, {
    core: context.core,
    bounds: context.bounds,
    titles: context.titles,
    today: context.getToday(),
  })

/**
 * Gives up the settings that are not saved. The tab goes back to the settings last saved at once, so it
 * can be closed where the file cannot be read, and shows the file once it is read.
 */
const takeFile = (one: OpenPreset, context: PresetStateContext): void => {
  discardWrites(one.writeQueue)
  const was = one.settings.value
  const settings = one.writeQueue.unsaved.saved ?? DEFAULTS
  const { curve, place } = one.curves.current
  one.settings.value = settings
  if (settings.goal === was.goal) {
    const value = getGoalValue(settings, context.getToday())
    place.value = Math.max(findNearestGridValue(curve.value.grid, value), 0)
  } else redrawCurves(one, context)
  readAgain(one, context).catch(createFailureReporter(context))
}

/** Writes the settings over the file, after a read where the file changed since the tab read it. */
const keepMine = async (one: OpenPreset, context: PresetStateContext): Promise<void> => {
  if (one.writeQueue.status.hasExternalChange.value) await readAgain(one, context)
  await writeUnsaved(one.writeQueue, createWriteOptions(one, context))
}

/** Writes the settings of a preset, and answers what the person is asked about where they stay unwritten. */
export const flushPreset = async (
  one: OpenPreset,
  context: PresetStateContext,
): Promise<UnsavedBuffer | null> => {
  const isWritten = await writeUnsaved(one.writeQueue, createWriteOptions(one, context))
  if (isWritten || one.writeQueue.unsaved.saved === null) return null
  return {
    name: one.path.value,
    keep: () => keepMine(one, context),
    take: () => Promise.resolve(takeFile(one, context)),
  }
}

const createGoalChooser = (one: OpenPreset, context: PresetStateContext) => (goal: Goal) => {
  const was = one.settings.value
  if (goal === was.goal) return
  one.settings.value = applyGoal(was, goal, context.getToday())
  one.writeQueue.unsaved.dirtyFields.add('goal')
  if (one.settings.value.byDate !== was.byDate) one.writeQueue.unsaved.dirtyFields.add('byDate')
  requestWrite(one.writeQueue, createWriteOptions(one, context)).catch(
    createFailureReporter(context),
  )
  redrawCurves(one, context)
}

const createSettingUpdater =
  (one: OpenPreset, context: PresetStateContext) => (field: Field, value: SettingValue) => {
    const was = one.settings.value
    one.settings.value = applyTypedSetting(was, { field, value }, context.bounds.value)
    if (one.settings.value !== was) one.writeQueue.unsaved.dirtyFields.add(field)

    if (field === getGoalField(one.settings.value.goal)) {
      const place = findGridIndex(one.curves.current.curve.value.grid, value, context.getToday())
      if (place >= 0) one.curves.current.place.value = place
    }
    if (getShapeKey(one.settings.value) !== one.curves.drawing.shape) {
      redrawCurves(one, context)
    }
  }

const createSliderMover = (one: OpenPreset, context: PresetStateContext) => (place: number) => {
  const was = one.settings.value
  one.settings.value = produceSchedule(was, place, {
    curve: one.curves.current.curve.value,
    today: context.getToday(),
    within: context.bounds.value,
  })
  one.curves.current.place.value = place
  one.writeQueue.unsaved.dirtyFields.add(getGoalField(one.curves.current.curve.value.goal))
}

const createTabCloser =
  (one: OpenPreset, context: PresetStateContext) => async (): Promise<boolean> => {
    // A preset that was never read has no settings of its own to lose.
    const canClose =
      one.writeQueue.unsaved.saved === null ||
      (await writeUnsaved(one.writeQueue, createWriteOptions(one, context)))
    if (canClose) context.onClosed(one.path.value)
    return canClose
  }

/** Creates the public tab state interface for an open preset. */
export const createPresetState = (
  one: OpenPreset,
  id: string,
  context: PresetStateContext,
): PresetTabState => ({
  id,
  settings: one.settings,
  bounds: context.bounds,
  curves: {
    curve: one.curves.current.curve,
    material: one.curves.current.material,
    place: one.curves.current.place,
    isWaiting: one.curves.current.isWaiting,
  },
  status: {
    problems: one.problems,
    stopped: one.stopped,
    errorMessage: one.writeQueue.status.errorMessage,
    hasExternalChange: one.writeQueue.status.hasExternalChange,
    hasUnsavedSettings: one.writeQueue.status.hasUnsavedSettings,
  },
  actions: {
    reload: () => {
      readAgain(one, context).catch(createFailureReporter(context))
    },
    chooseGoal: createGoalChooser(one, context),
    moveSlider: createSliderMover(one, context),
    flushPending: () => {
      requestWrite(one.writeQueue, createWriteOptions(one, context)).catch(
        createFailureReporter(context),
      )
    },
    updateSetting: createSettingUpdater(one, context),
    takeFile: () => takeFile(one, context),
    close: createTabCloser(one, context),
    discard: () => {
      discardWrites(one.writeQueue)
      context.onClosed(one.path.value)
    },
  },
})
