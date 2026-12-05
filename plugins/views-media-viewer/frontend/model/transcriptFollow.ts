import { computed, ref, type Ref } from 'vue'
import { findCueAt } from '../lib/cues'
import { WORDS } from '../words'
import type { Cue } from '../types'

export interface TranscriptFollowOptions {
  readonly spans: Readonly<Ref<readonly Cue[]>>
  readonly times: Readonly<Ref<readonly string[]>>
  readonly isWorking: Readonly<Ref<boolean>>
  readonly getPosition: () => number
}

/** The cue the playback is at, whether the view follows it, and what to say while there is no cue to show. */
export function createTranscriptFollow(options: TranscriptFollowOptions) {
  const { spans, times, isWorking, getPosition } = options
  const following = ref(true)
  const current = computed(() => findCueAt(spans.value, getPosition()))
  const note = computed(() => {
    if (times.value.length) return ''
    return isWorking.value ? WORDS.transcribing : WORDS.silence
  })

  return {
    following,
    current,
    note,
    setFollowing: (isOn: boolean): void => {
      following.value = isOn
    },
  }
}
