<script setup lang="ts">
/**
 * Where the license key comes from, the field for it, links to the page of the documentation about keys and to the
 * lost key page of the site, and the button to link it. A problem with the key is named under the field.
 */
import { ExternalLink } from '@lucide/vue'
import { Button, Dialog } from '@numen/ui'
import { WORDS as words } from '../../words'

defineProps<{ problem: string; isLinking: boolean }>()

const typed = defineModel<string>({ required: true })

const emit = defineEmits<{
  (event: 'link'): void
  (event: 'open-page', url: string): void
  (event: 'cancel'): void
}>()

function onSubmit(): void {
  if (typed.value.trim() !== '') emit('link')
}
</script>

<template>
  <Dialog
    :label="words.haveKey"
    :close-label="words.closeDialog"
    size="lg"
    is-form
    @submit="onSubmit"
    @cancel="emit('cancel')"
  >
    <p class="key-intro">{{ words.keyIntro }}</p>
    <div class="sync-field">
      <label class="sync-field__label" for="link-key-field">{{ words.licenseKey }}</label>
      <div class="sync-field__line">
        <input
          id="link-key-field"
          v-model="typed"
          class="sync-field__input sync-field__input--code sync-field__input--key"
          type="text"
          autocomplete="off"
          autocapitalize="characters"
          spellcheck="false"
          :placeholder="words.keyPlaceholder"
          :aria-invalid="problem !== ''"
        />
      </div>
      <p v-if="problem !== ''" role="alert" class="subscription__problem">{{ problem }}</p>
    </div>
    <template #actions>
      <button type="button" class="key-docs" @click="emit('open-page', words.keyDocsUrl)">
        {{ words.aboutKeys }}
        <ExternalLink :size="12" aria-hidden="true" />
      </button>
      <button
        type="button"
        class="key-docs key-docs--last"
        @click="emit('open-page', words.lostKeyUrl)"
      >
        {{ words.lostKey }}
        <ExternalLink :size="12" aria-hidden="true" />
      </button>
      <Button type="submit" :disabled="isLinking || typed.trim() === ''">
        {{ isLinking ? words.linkingKey : words.linkKey }}
      </Button>
    </template>
  </Dialog>
</template>

<style>
.key-intro {
  margin: 0;
  line-height: var(--numen-line-height);
}

.key-docs {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--numen-accent);
  font: inherit;
  font-weight: var(--numen-weight-medium);
  cursor: pointer;
}

.key-docs--last {
  margin-inline-end: auto;
}

.key-docs:hover {
  text-decoration: underline;
  text-underline-offset: 0.2em;
}

.key-docs:focus-visible {
  outline: var(--numen-stroke) solid var(--numen-accent);
  border-radius: var(--numen-radius-tight);
}
</style>
