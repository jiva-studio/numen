<script setup lang="ts">
/**
 * Where the license key comes from, the field for it, links to the page of the documentation about keys and to the
 * lost key page of the site, and the button to link it. A problem with the key is named under the field.
 */
import { ExternalLink } from '@lucide/vue'
import { Button, Dialog } from '@numen/ui'
import { t } from '../../lib/t'

defineProps<{ problem: string; isLinking: boolean }>()

const typed = defineModel<string>({ required: true })

const emit = defineEmits<{
  (event: 'link'): void
  (event: 'open-page', url: string): void
  (event: 'cancel'): void
}>()

const KEY_DOCS_URL = 'https://docs.numen.md/subscribe-sync/'
const LOST_KEY_URL = 'https://numen.md/pro/key'
const KEY_PLACEHOLDER = 'XXXXX-XXXXX-XXXXX-XXXXX-XXXXX'

function onSubmit(): void {
  if (typed.value.trim() !== '') emit('link')
}
</script>

<template>
  <Dialog
    :label="t('key.have')"
    :close-label="t('dialog.close')"
    size="lg"
    is-form
    @submit="onSubmit"
    @cancel="emit('cancel')"
  >
    <p class="key-intro">{{ t('key.intro') }}</p>
    <div class="sync-field">
      <label class="sync-field__label" for="link-key-field">{{ t('key.title') }}</label>
      <div class="sync-field__line">
        <input
          id="link-key-field"
          v-model="typed"
          class="sync-field__input sync-field__input--code sync-field__input--key"
          type="text"
          autocomplete="off"
          autocapitalize="characters"
          spellcheck="false"
          :placeholder="KEY_PLACEHOLDER"
          :aria-invalid="problem !== ''"
        />
      </div>
      <p v-if="problem !== ''" role="alert" class="subscription__problem">{{ problem }}</p>
    </div>
    <template #actions>
      <button type="button" class="key-docs" @click="emit('open-page', KEY_DOCS_URL)">
        {{ t('key.about') }}
        <ExternalLink :size="12" aria-hidden="true" />
      </button>
      <button
        type="button"
        class="key-docs key-docs--last"
        @click="emit('open-page', LOST_KEY_URL)"
      >
        {{ t('key.lost') }}
        <ExternalLink :size="12" aria-hidden="true" />
      </button>
      <Button type="submit" :disabled="isLinking || typed.trim() === ''">
        {{ isLinking ? t('key.linking') : t('key.link') }}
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
