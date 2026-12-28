/** An invented preset for the stories of its tab: the curve of its goal, the state of the tab and the tab over it. */
import { fn } from 'storybook/test'
import { ref, shallowRef } from 'vue'
import {
  DEFAULTS,
  type Curve,
  type PresetCounts,
  type Settings,
  type SettingsBounds,
} from '../../lib/presets'
import { StopReason } from '../../lib/stop'
import type { PresetTabState } from '../model/types'
import { buildPoint } from './point'
import PresetTab from '../ui/PresetTab.vue'

const buildCurve = (overrides: Partial<Curve> = {}): Curve => ({
  goal: 'minutes',
  grid: [0, 10, 20, 30],
  days: [],
  at: [
    buildPoint({ backlog: [400, 400, 400, 400, 400, 400, 400] }),
    buildPoint({
      reviews: 40,
      retained: 0.8,
      clears: 12,
      backlog: [400, 360, 330, 300, 280, 260, 250],
    }),
    buildPoint({
      reviews: 80,
      retained: 0.88,
      clears: 6,
      backlog: [400, 300, 210, 130, 70, 20, 0],
    }),
    buildPoint({ reviews: 120, retained: 0.93, clears: 4, backlog: [400, 260, 140, 50, 0, 0, 0] }),
  ],
  now: { index: 2, value: 20, day: '' },
  suggested: { index: 3, value: 30, day: '' },
  decks: 3,
  cards: 400,
  overdue: 120,
  unbegun: 40,
  isHonest: true,
  ...overrides,
})

const MATERIAL: PresetCounts = { decks: 3, cards: 400, overdue: 120, unbegun: 40 }

export interface Knobs {
  place: number
  goal: Settings['goal']
  isWaiting: boolean
  isHonest: boolean
  errorMessage?: string
  hasExternalChange?: boolean
  hasUnsavedSettings?: boolean
  takeFile?: () => void
}

/** How far each setting goes, as the application answers a read. */
const BOUNDS: SettingsBounds = {
  minutesADay: { min: 0, max: 24 * 60 },
  newADay: { min: 0, max: 9999 },
  reviewsADay: { min: 0, max: 9999 },
  retention: { min: 0.7, max: 0.99 },
  backlog: { min: 0, max: 100 },
  interval: { min: 1, max: 365 },
}

export const createPresetTab = (args: Knobs): PresetTabState => {
  const place = ref(args.place)
  const picture = buildCurve({ goal: args.goal, isHonest: args.isHonest })
  return {
    id: 'Sanskrit.md',
    settings: shallowRef({ ...DEFAULTS, goal: args.goal }),
    bounds: shallowRef(BOUNDS),
    curves: {
      curve: shallowRef(picture),
      material: shallowRef(args.isHonest ? MATERIAL : null),
      place,
      isWaiting: ref(args.isWaiting),
    },
    status: {
      problems: shallowRef([]),
      stopped: ref(StopReason.NOTHING),
      errorMessage: ref(args.errorMessage ?? ''),
      hasExternalChange: ref(args.hasExternalChange ?? false),
      hasUnsavedSettings: ref(args.hasUnsavedSettings ?? false),
    },
    actions: {
      reload: fn(),
      chooseGoal: fn(),
      moveSlider: (pos: number) => {
        place.value = pos
      },
      flushPending: fn(),
      updateSetting: fn(),
      takeFile: args.takeFile ?? fn(),
      close: fn(async () => true),
      discard: fn(),
    },
  }
}

export const renderPreset = (args: Knobs) => ({
  components: { PresetTab },
  setup: () => ({ state: createPresetTab(args) }),
  template: `
    <div class="numen" style="height:100vh;overflow:auto;background:var(--numen-surface)">
      <PresetTab :state="state" />
    </div>
  `,
})
