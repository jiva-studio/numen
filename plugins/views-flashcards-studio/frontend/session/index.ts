/**
 * A session of the review: the cards of a deck asked one by one and answered, with the notes the
 * card links to and a conversation with an agent about it beside the card.
 */
export { default as Session } from './ui/Session.vue'
export { default as SessionSummary } from './ui/SessionSummary.vue'
export { default as AgentPanel } from './ui/AgentPanel.vue'
export { default as NotesPanel } from './ui/NotesPanel.vue'
export { useReviewSession, type Report } from './model/session'
export { usePanels } from './model/usePanels'
export { MOUNT_VIEW, mountEmptyView, type MountView } from './model/views'
export type { ReviewCard } from './lib/cards'
