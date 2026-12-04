/** The drawing of an arranged plex: its notes, the lines between them and the views placed at them, and how it moves from one frame to the next. */
export { default as PlexView } from './ui/render/PlexView.vue'
export {
  DEFAULT_DRAWN_LOOK,
  DEFAULT_NAMES,
  type PlexDrawnLook,
  type PlexNames,
  type PlexPending,
  type PlexWidgets,
} from './ui/render/props'
export {
  DEFAULT_BEHAVIOR,
  getBehavior,
  getInputStrategies,
  hasTouchPointer,
  type PlexBehavior,
} from './model/behavior'
export type { ReachStrategy } from './model/interaction/reachStrategy'
export type { ShowStrategy } from './model/interaction/destination'
export { useFreeSpace } from './model/sizing/room'
export type { PlexType, Probe } from './model/sizing/measure'
export { getOptionsForType as optionsForType, useTypeSize } from './model/sizing/plexScale'
export { usePlexTransition, type Clock } from './model/transition'
export { useWidgetRooms } from './model/useWidgetRooms'
export { useDrawnWidgets } from './model/useDrawnWidgets'
export { useFilled, useSameObject } from './model/useFilled'
