<script setup lang="ts">
/**
 * The reminder to back up the identity, at the top of the home screen while `isAllowed`: "Back up" emits `back-up`,
 * Close puts it away until its schedule shows it again. It reads the identity again each time it is allowed, each time
 * the phone shows the app again and each time a dictation fails, since the dictation may have created the identity.
 */
import { onBeforeUnmount, onMounted, watch } from 'vue'
import { ReminderCard } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { watchScreenShown } from '@/shared/api/screen'
import { useBackupReminder } from '../model/useBackupReminder'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  identity: Pick<IdentityApi, 'getIdentity'>
  storage: DevicePreferences
  isAllowed: boolean
  dictationError?: string | null | undefined
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'back-up': [] }>()

/* --------------------------------- State ---------------------------------- */
const reminder = useBackupReminder(props.identity, props.storage)
let stopWatch: () => void = () => undefined

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  runInBackground(reminder.load(), reportFailure)
  stopWatch = watchScreenShown(() => {
    if (props.isAllowed) runInBackground(reminder.load(), reportFailure)
  })
})
onBeforeUnmount(() => stopWatch())
watch(
  () => props.isAllowed,
  (isAllowed) => {
    if (isAllowed) runInBackground(reminder.load(), reportFailure)
  },
)
watch(
  () => props.dictationError,
  (dictationError) => {
    if (dictationError && props.isAllowed) runInBackground(reminder.load(), reportFailure)
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onBackUp(): void {
  emit('back-up')
}

function onClose(): void {
  runInBackground(reminder.close(), reportFailure)
}
</script>

<template>
  <div v-if="isAllowed && reminder.isShown.value" class="backup-reminder">
    <ReminderCard
      :title="WORDS.title"
      :text="WORDS.text"
      :action-label="WORDS.backUp"
      :close-label="WORDS.close"
      @act="onBackUp"
      @close="onClose"
    />
  </div>
</template>

<style scoped>
.backup-reminder {
  position: absolute;
  z-index: var(--numen-lift-sheet);
  inset-inline: 0.75rem;
  inset-block-start: max(0.75rem, env(safe-area-inset-top));
}
</style>
