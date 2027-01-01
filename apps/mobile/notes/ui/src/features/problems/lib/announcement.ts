/** Which problem is announced when it appears: each event once while it lasts, also over the launches of the app. */
import type { HealthLine } from '@/entities/plugin-health'
import {
  getProblems,
  SUBSCRIPTION_NEEDED,
  SYNC_STOPPED,
  type Problem,
  type ProblemSources,
} from './problems'

const SYNC_PROBLEM = 'sync/problem'
const SUBSCRIPTION_ENDED = 'subscription/ended'
const SUBSCRIPTION_PAYMENT = 'subscription/payment'

/** The events announced and not over yet, kept over the launches, and the events seen since the app started. */
export interface AnnouncementState {
  readonly announced: readonly string[]
  readonly seen: readonly string[]
}

function getLineEvent(line: HealthLine): string {
  if (line.key === SUBSCRIPTION_NEEDED) return SUBSCRIPTION_ENDED
  return SYNC_STOPPED.includes(line.key) ? SYNC_PROBLEM : line.id
}

function getProblemEvent(problem: Problem, health: readonly HealthLine[]): string {
  const line = health.find((one) => one.id === problem.id)
  return line ? getLineEvent(line) : problem.id
}

function isOver(event: string, sources: ProblemSources, seen: readonly string[]): boolean {
  if (event === SYNC_PROBLEM) return sources.identity !== null && !sources.syncProblem
  if (event !== SUBSCRIPTION_ENDED && event !== SUBSCRIPTION_PAYMENT) {
    return seen.includes(event) || sources.clearedHealth?.includes(event) === true
  }
  return (
    sources.subscription !== undefined && (sources.isSubscriptionConfirmed || seen.includes(event))
  )
}

/**
 * The worst problem that appeared since `state`, undefined when there is none, and the state after it. A source that is
 * not read yet reports nothing, so an event that no source reports is over only once a read says so or it was seen to
 * go since the app started.
 */
export function getAnnouncement(
  sources: ProblemSources,
  { announced, seen }: AnnouncementState,
): { readonly state: AnnouncementState; readonly problem: Problem | undefined } {
  const problems = getProblems(sources)
  const getEvent = (problem: Problem): string => getProblemEvent(problem, sources.health)
  const current = new Set([...problems.map(getEvent), ...sources.health.map(getLineEvent)])
  const lasting = announced.filter((event) => current.has(event) || !isOver(event, sources, seen))
  const appeared = problems.filter(
    (problem) => problem.tone === 'alarm' && !lasting.includes(getEvent(problem)),
  )
  return {
    state: {
      announced: [...new Set([...lasting, ...appeared.map(getEvent)])],
      seen: [...new Set([...seen, ...current])],
    },
    problem: appeared[0],
  }
}
