<script setup lang="ts">
/**
 * The dialog "Join folder": the link pasted and what it offers, then the code to tell the owner
 * while the owner decides, then how the request ended.
 */
import { computed } from 'vue'
import { Button, Dialog, Spinner } from '@numen/ui'
import { getAcceptanceEndText } from '../lib/acceptanceEnd'
import { getCodeText } from '../lib/code'
import { getShortFingerprint } from '../lib/fingerprint'
import type { AcceptanceView } from '../model/acceptance'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ view: AcceptanceView }>()

/* --------------------------------- State ---------------------------------- */
const isLink = computed(() => props.view.phase === 'link')
const isWaiting = computed(
  () => props.view.phase === 'connecting' || props.view.phase === 'waiting',
)
const canAccept = computed(() => isLink.value && props.view.preview !== undefined)
const endText = computed(() => getAcceptanceEndText(props.view.phase, props.view.reason))
const problem = computed(() => props.view.error || props.view.previewError)

/* -------------------------------- Handlers -------------------------------- */
function onInput(event: Event): void {
  props.view.setLink((event.target as HTMLTextAreaElement).value).catch(props.view.fail)
}

function onAccept(): void {
  if (canAccept.value) props.view.accept().catch(props.view.fail)
}
</script>

<template>
  <Dialog
    is-form
    :label="t('accept.title')"
    :close-label="t('dialog.close')"
    :hint="t('accept.text')"
    :step="view.phase"
    @submit="onAccept"
    @cancel="view.close"
  >
    <label v-if="isLink" class="sync-field">
      <span class="sync-field__label">{{ t('share.link') }}</span>
      <textarea
        class="sync-field__input sync-field__input--code"
        rows="4"
        :value="view.text"
        :aria-invalid="view.previewError !== ''"
        @input="onInput"
      />
    </label>
    <p v-if="view.preview" class="sync-dialog__text" role="status">
      {{
        t('accept.invitation', {
          owner: getShortFingerprint(view.preview.ownerFingerprint),
          folder: view.preview.folder,
        })
      }}
    </p>
    <p v-if="view.phase === 'connecting'" class="sync-dialog__text" role="status">
      <Spinner class="sync-dialog__spinner" />
      {{ t('accept.connecting') }}
    </p>
    <div v-if="view.phase === 'waiting'" class="share-result" role="status">
      <p class="sync-dialog__text">{{ t('accept.codeText') }}</p>
      <p class="share-code">{{ getCodeText(view.code) }}</p>
      <p class="sync-dialog__text">
        <Spinner class="sync-dialog__spinner" />
        {{ t('accept.waiting') }}
      </p>
    </div>
    <p v-if="endText !== ''" class="sync-dialog__text" role="status">{{ endText }}</p>
    <p v-if="problem !== ''" class="sync-dialog__text sync-dialog__text--alarm" role="alert">
      {{ problem }}
    </p>
    <template #actions>
      <template v-if="isLink">
        <Button type="button" variant="ghost" @click="view.close">
          {{ canAccept ? t('share.decline') : t('dialog.cancel') }}
        </Button>
        <Button type="submit" :disabled="!canAccept">
          {{ canAccept ? t('accept.accept') : t('accept.join') }}
        </Button>
      </template>
      <Button v-else-if="isWaiting" type="button" variant="ghost" @click="view.close">
        {{ t('dialog.cancel') }}
      </Button>
      <Button v-else type="button" @click="view.close">{{ t('share.done') }}</Button>
    </template>
  </Dialog>
</template>
