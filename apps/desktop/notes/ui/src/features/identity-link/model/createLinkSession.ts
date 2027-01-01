/**
 * The device link dialog shows the current link and the last problem. A host starts on open.
 * Closing the dialog cancels an active link.
 */
import { computed, reactive, ref } from 'vue'
import { runInBackground } from '@numen/ui'
import type { Result } from '@numen/result'
import { createLinkPoll, type LinkInfo, type LinkMode, type LinkRole } from '@/entities/identity'
import type { LinkCalls } from '../lib/types'

function createLinkProblem() {
  const problem = reactive({
    message: '',
    invalidText: undefined as string | undefined,
    clear(): void {
      problem.message = ''
      problem.invalidText = undefined
    },
  })
  return problem
}

export function createLinkSession(getCalls: () => LinkCalls, role: LinkRole, stallMs?: number) {
  const link = ref<LinkInfo | undefined>(undefined)
  const problem = createLinkProblem()
  const isBusy = ref(false)
  const isStalled = ref(false)
  let lastMode: LinkMode = 'show'
  let lastText = ''
  let isDisposed = false
  let generation = 0

  const poll = createLinkPoll({
    read: () => getCalls().get(),
    cancel: () => getCalls().cancel(),
    stallMs,
    onInfo: (info) => {
      link.value = info
    },
    onStartError: (error) => {
      problem.message = error
    },
    onStalled: () => {
      isStalled.value = true
    },
  })

  const start = async (mode: LinkMode, scannedText = ''): Promise<void> => {
    if (isDisposed) return
    lastMode = mode
    lastText = scannedText
    generation += 1
    const started = generation
    link.value = undefined
    isStalled.value = false
    problem.clear()
    isBusy.value = true
    try {
      await poll.start(() =>
        getCalls().start(role, mode, scannedText, () => {
          if (!isDisposed && started === generation) problem.invalidText = scannedText
        }),
      )
    } finally {
      if (started === generation) isBusy.value = false
    }
  }

  const ask = async (call: () => Promise<Result<unknown, string>>): Promise<void> => {
    isBusy.value = true
    const started = generation
    try {
      const answer = await call()
      if (isDisposed || started !== generation) return
      problem.message = answer.ok ? '' : answer.error
    } finally {
      if (!isDisposed && started === generation) isBusy.value = false
    }
    await poll.readOnce()
  }

  const open = (): void => {
    if (role === 'host') runInBackground(start('show'), () => undefined)
  }
  const dispose = (): void => {
    isDisposed = true
    runInBackground(poll.stop(), () => undefined)
  }

  const answers = {
    decide: (isApproved: boolean) => ask(() => getCalls().decide(isApproved)),
    confirmJoin: (isApproved: boolean) => ask(() => getCalls().confirmJoin(isApproved)),
  }

  return {
    link,
    problem,
    isBusy,
    isStalled: computed(() => isStalled.value),
    lifetime: { open, dispose },
    start,
    retry: () => start(lastMode, lastText),
    answers,
  }
}
