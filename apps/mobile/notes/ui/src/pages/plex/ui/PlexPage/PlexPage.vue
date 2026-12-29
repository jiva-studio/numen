<script setup lang="ts">
/**
 * The Plex tab: the pane of the tab kind a plugin registered, opened on `path`, the note last opened, and not moved
 * to a path it says it shows already, `shownPath`. While no kind is registered it shows that it is loading as long
 * as the plugins are, and then says that there is no plex, with the reason in `failure` when it is known.
 */
import { NoticeCard } from '@numen/mobile-ui'
import type { AnyTabKind } from '@numen/plugin-host'
import { LoadingIndicator } from '@numen/ui'
import { usePluginTab } from '@/features/plugin-tab'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    kind: AnyTabKind | null
    path: string | null
    shownPath?: string | null
    isLoading?: boolean
    failure?: string
  }>(),
  { shownPath: null, isLoading: false, failure: '' },
)

/* --------------------------------- State ---------------------------------- */
const { state } = usePluginTab(
  () => props.kind,
  () => props.path,
  () => props.shownPath,
)
</script>

<template>
  <div v-if="kind" class="plex" data-testid="plex">
    <component :is="kind.pane" v-if="state" :state="state" />
  </div>
  <div v-else class="plex plex--empty" :aria-busy="isLoading">
    <LoadingIndicator
      v-if="isLoading"
      :label="t('plex.loading')"
      :delay="0"
      data-testid="plex-loading"
    />
    <NoticeCard
      v-else
      class="plex__notice"
      :title="t('plex.notLoaded')"
      :text="failure"
      data-testid="plex-empty"
    />
  </div>
</template>

<style scoped>
.plex {
  position: absolute;
  inset: 0;
}

.plex--empty {
  display: grid;
  place-items: center;
  padding: 1.25rem;
}

.plex__notice {
  margin: 0;
}
</style>
