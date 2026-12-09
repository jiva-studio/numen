<script setup lang="ts">
/**
 * A row of the card "Synced vaults": a square icon tinted with the state and named by the state word (the progress ring while it transfers),
 * the name with the emoji it starts with drawn as its icon before it, one quiet line with the qualifier or the last sync followed by the facts,
 * and what the person does with the vault on the right.
 */
import { computed } from 'vue'
import { Check, CircleAlert, CloudOff, RefreshCw } from '@lucide/vue'
import type { VaultRowProps } from './VaultRow.types'
import { WORDS as words } from '../words'
import { ProgressRing, splitLeadingEmoji } from '@numen/ui'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<VaultRowProps>()

/* --------------------------------- State ---------------------------------- */
const ICONS = { ok: Check, syncing: RefreshCw, off: CloudOff, conflict: CircleAlert } as const
const icon = computed(() => ICONS[props.kind])
const shownFacts = computed(() => [props.qualifier, ...props.facts].filter((one) => one !== ''))
const ring = computed(() => props.progress ?? undefined)
const shownName = computed(() => splitLeadingEmoji(props.name))
</script>

<template>
  <li class="vault-row" :class="`vault-row--${kind}`">
    <span v-if="isTransferring" class="vault-row__icon vault-row__icon--ring">
      <ProgressRing :value="ring" :label="words.syncProgressName" />
    </span>
    <span v-else-if="status === ''" class="vault-row__icon" aria-hidden="true">
      <component :is="icon" />
    </span>
    <span v-else class="vault-row__icon" role="img" :aria-label="status">
      <component :is="icon" aria-hidden="true" />
    </span>
    <div class="vault-row__label">
      <span class="vault-row__name">
        <span v-if="shownName.emoji" class="vault-row__emoji" aria-hidden="true">
          {{ shownName.emoji }}
        </span>
        <span>{{ shownName.label }}</span>
      </span>
      <span
        v-if="shownFacts.length > 0"
        class="vault-row__line vault-row__line--facts"
        role="status"
      >
        <span v-for="(one, index) in shownFacts" :key="one" class="vault-row__piece">
          {{ index < shownFacts.length - 1 ? `${one} ·` : one }}
        </span>
      </span>
    </div>
    <div v-if="$slots['actions']" class="vault-row__actions"><slot name="actions" /></div>
  </li>
</template>
