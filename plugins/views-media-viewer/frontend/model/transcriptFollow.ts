import { computed, ref, type Ref } from 'vue'
import { findCueAt } from '../lib/cues'
import { t } from '../lib/t'
import type { Cue } from '../types'

export interface TranscriptFollowOptions {
  readonly spans: Readonly<Ref<readonly Cue[]>>
  readonly times: Readonly<Ref<readonly string[]>>
  readonly isWorking: Readonly<Ref<boolean>>
  readonly isLoading: Readonly<Ref<boolean>>
  readonly isArticle: Readonly<Ref<boolean>>
  readonly canCreateText: Readonly<Ref<boolean>>
  readonly hasTimes: () => boolean
  readonly getPosition: () => number
}

/** The cue the playback is at, whether the view follows it, and what to say or offer while there is no cue to show. */
export function createTranscriptFollow(options: TranscriptFollowOptions) {
  const { spans, times, isWorking, isLoading, isArticle, canCreateText, hasTimes, getPosition } =
    options
  const following = ref(true)
  const current = computed(() => findCueAt(spans.value, getPosition()))
  const note = computed(() => {
    if (times.value.length) return ''
    return isWorking.value ? t('media.transcribing') : t('media.noTranscript')
  })

  const isStartable = computed(
    () =>
      !isLoading.value &&
      !isWorking.value &&
      !hasTimes() &&
      !isArticle.value &&
      canCreateText.value,
  )

  return {
    isStartable,
    view: {
      following,
      current,
      note,
      setFollowing: (isOn: boolean): void => {
        following.value = isOn
      },
    },
  }
}
