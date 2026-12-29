import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import type { ActionFailure } from '../lib/actionFailure'
import { useProblemNotices } from './useProblemNotices'

function watchProblems(...first: readonly string[]) {
  const problems = ref(first)
  const failures: ActionFailure[] = []
  const scope = effectScope()
  scope.run(() =>
    useProblemNotices(
      () => problems.value,
      (failure) => failures.push(failure),
    ),
  )
  const setProblems = async (...next: readonly string[]): Promise<void> => {
    problems.value = next
    await nextTick()
  }
  return { setProblems, getTitles: () => failures.map(({ title }) => title) }
}

describe('useProblemNotices', () => {
  it('reports a problem that is there at the start as a sentence', () => {
    const { getTitles } = watchProblems('', 'the index is closed.', ' ')

    expect(getTitles()).toStrictEqual(['The index is closed'])
  })

  it('reports the same problem of two sources once', () => {
    const { getTitles } = watchProblems('no network', 'no network')

    expect(getTitles()).toStrictEqual(['No network'])
  })

  it('reports only the new problem when another one appears', async () => {
    const { setProblems, getTitles } = watchProblems('no network')

    await setProblems('no network', 'the index is closed')

    expect(getTitles()).toStrictEqual(['No network', 'The index is closed'])
  })

  it('reports a problem again when it appears after it was solved', async () => {
    const { setProblems, getTitles } = watchProblems('no network')

    await setProblems('')
    await setProblems('no network')

    expect(getTitles()).toStrictEqual(['No network', 'No network'])
  })
})
