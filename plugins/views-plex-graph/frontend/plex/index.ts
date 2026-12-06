/** The drawing of an arranged plex: its notes, the lines between them and the views placed at them, and how it moves from one frame to the next. */
export { default as PlexView } from './ui/render/PlexView.vue'
export {
  DEFAULT_DRAWN_LOOK,
  DEFAULT_WORDING,
  type PlexDrawnLook,
  type PlexWording,
  type PlexPending,
  type PlexWidgets,
} from './ui/render/props'
export {
  DEFAULT_BEHAVIOR,
  getInputStrategies,
  hasTouchPointer,
  type PlexBehavior,
} from './model/behavior'
export { useFreeSpace } from './model/sizing/room'
export type { PlexType, Probe } from './model/sizing/measure'
export { getOptionsForType as optionsForType, useTypeSize } from './model/sizing/plexScale'
export { usePlexTransition } from './model/transition'
export { useWidgetRooms } from './model/useWidgetRooms'
export { useDrawnWidgets } from './model/useDrawnWidgets'
export { useFilled, useSameObject } from './model/useFilled'
export type { PlexWidget } from './model/plexWidget'
