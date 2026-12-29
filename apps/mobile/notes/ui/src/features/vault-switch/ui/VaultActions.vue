<script setup lang="ts">
/**
 * The sheets of the open vault, for its "…" in the sheet of vaults: the menu of what can be done with it, and the one that
 * says what is lost before the vault is removed. Rename is emitted, for the field at the foot of the screen to ask the
 * name.
 */
import { ref } from 'vue'
import { ActionSheet } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { useVaultActions } from '../model/useVaultActions'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ actions: ReturnType<typeof useVaultActions> }>()

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ rename: [] }>()

/* --------------------------------- State ---------------------------------- */
const isRemoving = ref(false)
const { name, items, removal } = props.actions

/* -------------------------------- Handlers -------------------------------- */
function onAct(id: string): void {
  if (id === 'rename') emit('rename')
  if (id === 'sync') runInBackground(props.actions.switchSync(), reportFailure)
  if (id === 'remove') isRemoving.value = true
}

function onRemove(): void {
  runInBackground(props.actions.remove(), reportFailure)
}
</script>

<template>
  <ActionSheet
    v-model:open="isOpen"
    :title="name"
    :items="items"
    :cancel-label="t('common.cancel')"
    @act="onAct"
  />
  <ActionSheet
    v-model:open="isRemoving"
    :title="name"
    :detail="removal.hint.value"
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="removal.text.value"
    done-tone="alarm"
    @done="onRemove"
  />
</template>
