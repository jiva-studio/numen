<script setup lang="ts">
/**
 * The row of buttons of a link dialog for its view: the way out at the left, one extra way (copy the link, paste it
 * instead) in the middle and the one step forward at the right. The scan has no button to close it: Escape and the
 * backdrop do.
 */
import { computed } from 'vue'
import { Button } from '@numen/ui'
import type { LinkView } from '../../lib/phases'
import { getPrimaryAction } from '../../lib/primaryAction'
import { t } from '@/shared/lib/t'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  view: LinkView
  isBusy: boolean
  hasInput: boolean
  isPasting: boolean
  extra?: { label: string; isDisabled: boolean }
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'decline'): void
  (e: 'extra'): void
}>()

/* --------------------------------- State ---------------------------------- */
const primary = computed(() => getPrimaryAction(props.view, props))
const isAsking = computed(() => props.view === 'peer' || props.view === 'account')
const isDone = computed(() => props.view === 'linked')
</script>

<template>
  <div class="link-actions">
    <Button
      v-if="!isDone && view !== 'scan'"
      type="button"
      variant="ghost"
      :disabled="isAsking && isBusy"
      @click="isAsking ? emit('decline') : emit('close')"
    >
      {{ view === 'peer' ? t('link.decline') : isAsking ? t('common.cancel') : t('common.close') }}
    </Button>
    <Button
      v-if="extra"
      type="button"
      variant="outline"
      :disabled="extra.isDisabled"
      @click="emit('extra')"
    >
      {{ extra.label }}
    </Button>
    <Button v-if="primary" type="submit" variant="solid" :disabled="primary.isDisabled">
      {{ primary.label }}
    </Button>
    <Button v-if="isDone" type="button" variant="solid" @click="emit('close')">
      {{ t('link.done') }}
    </Button>
  </div>
</template>

<style scoped>
.link-actions {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.link-actions > :only-child {
  margin-inline-start: auto;
}
</style>
