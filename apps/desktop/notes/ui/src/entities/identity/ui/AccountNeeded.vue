<script setup lang="ts">
/**
 * What a step of the identity shows while it waits for Numen Account and the plugin is turned off: the step it waits
 * on and the button that turns the plugin on, or only the button with its own label and a line under it. The step goes
 * on by itself once the plugin runs.
 */
import { ref } from 'vue'
import { Button, runInBackground } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import type { AccountPlugin } from '../model/account'
import { IDENTITY_WORDS as words } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ text?: string; action?: string; note?: string; account: AccountPlugin }>()

/* --------------------------------- State ---------------------------------- */
const isBusy = ref(false)
const problem = ref('')

/* -------------------------------- Handlers -------------------------------- */
function onEnable(): void {
  isBusy.value = true
  problem.value = ''
  runInBackground(
    props.account.enable().finally(() => {
      isBusy.value = false
    }),
    (caught) => {
      problem.value = formatError(caught)
    },
  )
}
</script>

<template>
  <div class="account-needed" role="status">
    <p v-if="text" class="account-needed__text">{{ text }}</p>
    <Button type="button" variant="solid" :disabled="isBusy" @click="onEnable">
      {{ action ?? words.enableAccount }}
    </Button>
    <p v-if="note" class="account-needed__note">{{ note }}</p>
    <p v-if="problem !== ''" role="alert" class="account-needed__problem">{{ problem }}</p>
  </div>
</template>

<style scoped>
.account-needed {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--numen-inset);
  padding-block: 1rem;
  text-align: center;
}

.account-needed__text {
  margin: 0;
  color: var(--numen-ink);
  font-weight: var(--numen-weight-semibold);
}

.account-needed__note {
  margin: 0;
  color: var(--numen-hushed);
}

.account-needed__problem {
  margin: 0;
  color: var(--numen-alarm);
}
</style>
