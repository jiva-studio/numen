<script setup lang="ts">
/**
 * The sheets of one vault: the menu of what can be done with it, and the one that says what is lost before the vault is
 * removed. The action chosen, or the removal once it is confirmed, is emitted as `act`.
 */
import { ref } from 'vue'
import { ActionSheet } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { useVaultActions } from '../model/useVaultActions'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ actions: ReturnType<typeof useVaultActions> }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [action: 'rename' | 'sync' | 'remove'] }>()

/* --------------------------------- State ---------------------------------- */
const isRemoving = ref(false)
const { name, items, isOpen, removal } = props.actions

/* -------------------------------- Handlers -------------------------------- */
function onAct(id: string): void {
  if (id === 'rename' || id === 'sync') emit('act', id)
  if (id === 'remove') isRemoving.value = true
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
    :detail="removal.hint"
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="removal.text"
    done-tone="alarm"
    @done="emit('act', 'remove')"
  />
</template>
