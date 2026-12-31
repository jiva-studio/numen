<script setup lang="ts">
/**
 * The card above the floating bar that asks the person for a permission: the question with the button of the policy
 * beside it, why it is asked, a row for each kind of data with its receiver under it, and a quieter `note` when it has
 * one. The two answers are under the card, and nothing else closes it.
 */
import PermissionCardRow from './PermissionCardRow.vue'
import PermissionHead from './PermissionHead.vue'
import type { PermissionCardProps } from './PermissionCard.types'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<PermissionCardProps>(), { note: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  allow: []
  refuse: []
  'open-policy': []
}>()
</script>

<template>
  <section class="numen permission-card rise-numen" :aria-label="title">
    <div class="permission-card__sheet card-numen">
      <PermissionHead :title="title" :policy-label="policyLabel" @open-policy="emit('open-policy')" />
      <p class="permission-card__text">{{ text }}</p>
      <dl class="permission-card__rows">
        <PermissionCardRow v-for="row in rows" :key="row.data" v-bind="row" />
      </dl>
      <p v-if="note" class="permission-card__note">{{ note }}</p>
    </div>
    <div class="permission-card__actions">
      <button
        type="button"
        class="sheet-button-numen card-numen permission-card__button"
        @click="emit('refuse')"
      >
        {{ refuseLabel }}
      </button>
      <button
        type="button"
        class="sheet-button-numen card-numen permission-card__button permission-card__button--main"
        @click="emit('allow')"
      >
        {{ allowLabel }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.permission-card {
  display: flex;
  flex-direction: column;
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  transform-origin: 85% 100%;
}

.permission-card__sheet {
  min-block-size: 0;
  overflow-y: auto;
  box-shadow: var(--numen-panel-shadow);
}

.permission-card__text {
  margin: 0;
  padding: 0 1.125rem;
  line-height: var(--numen-line-height-loose);
}

.permission-card__rows {
  margin: 0;
  padding: 0.375rem 1.125rem 0.5rem;
}

.permission-card__note {
  margin: 0;
  padding: 0 1.125rem 0.875rem;
  color: var(--numen-hushed);
  font-size: 0.875em;
}

.permission-card__actions {
  display: flex;
  flex: none;
  gap: 0.5rem;
  margin-block-start: 0.5rem;
}

.permission-card__button {
  background: var(--numen-raised);
  box-shadow: var(--numen-phone-button-shadow);
}

.permission-card__button--main {
  border-color: var(--numen-phone-accent-edge);
  background: var(--numen-accent);
  color: var(--numen-accent-ink);
}

.permission-card__button:active {
  background-image: var(--numen-press-layer);
}
</style>
