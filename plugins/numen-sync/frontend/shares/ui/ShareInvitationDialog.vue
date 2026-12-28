<script setup lang="ts">
/**
 * The dialog "Share folder": the link to send with its validity, the wait for a device, the request to read
 * with its code and the buttons that allow or decline it, and the devices that read the folder.
 */
import { computed, ref, watch } from 'vue'
import { Copy } from '@lucide/vue'
import { Button, Dialog, Spinner } from '@numen/ui'
import { getCodeText } from '../lib/code'
import { getDeviceLabel } from '../lib/fingerprint'
import type { InvitationView } from '../model/invitation'
import { t } from '../../lib/t'
import SharePeopleList from './SharePeopleList.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ state: InvitationView }>()

/* --------------------------------- State ---------------------------------- */
const folderName = computed(() => props.state.name)
const isAsking = computed(() => props.state.request !== undefined)
const isWaiting = computed(() => props.state.isLinkAlive && !isAsking.value)
const step = computed(() => {
  if (isAsking.value) return 'asking'
  return props.state.isLinkAlive ? 'link' : 'done'
})
const isConfirmed = ref(false)
watch(
  () => props.state.request?.requestId,
  () => {
    isConfirmed.value = false
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onCopy(): void {
  props.state.copyLink().catch(props.state.fail)
}

function onRevoke(): void {
  props.state.revoke().catch(props.state.fail)
}

function onAllow(): void {
  props.state.approve().catch(props.state.fail)
}

function onDecline(): void {
  props.state.decline().catch(props.state.fail)
}
</script>

<template>
  <Dialog
    :label="t('share.title')"
    :close-label="t('dialog.close')"
    :step="step"
    @cancel="state.close"
  >
    <p v-if="state.isStarting" class="sync-dialog__text" role="status">
      <Spinner class="sync-dialog__spinner" />
      {{ t('share.preparing') }}
    </p>
    <div v-if="state.isLinkAlive" class="share-result">
      <textarea
        class="sync-field__input sync-field__input--code"
        readonly
        rows="3"
        :value="state.link"
        :aria-label="t('share.link')"
      />
      <p class="sync-dialog__text sync-dialog__text--hushed">
        {{ t('share.validUntil', { time: state.getTimeLeft() }) }}
      </p>
    </div>
    <p v-if="isWaiting" class="sync-dialog__text" role="status">
      <Spinner class="sync-dialog__spinner" />
      {{ t('share.waiting') }}
    </p>
    <div v-if="state.request" class="share-result" role="alert">
      <h3 class="share-people__title">{{ t('share.request') }}</h3>
      <p class="sync-dialog__text">
        {{
          t('share.wantsToJoin', {
            device: getDeviceLabel(state.request.deviceName, state.request.fingerprint),
            folder: folderName,
          })
        }}
        {{ t('share.code', { code: getCodeText(state.request.code) }) }}
      </p>
      <p class="sync-dialog__text">
        {{ t('share.fingerprint', { fingerprint: state.request.fingerprint }) }}
      </p>
      <p class="sync-dialog__text sync-dialog__text--hushed">{{ t('share.fingerprintNote') }}</p>
      <label class="sync-dialog__text">
        <input v-model="isConfirmed" type="checkbox" />
        {{ t('share.fingerprintConfirm') }}
      </label>
      <p class="sync-dialog__text sync-dialog__text--hushed">{{ t('share.readOnlyHint') }}</p>
    </div>
    <p v-if="state.error !== ''" class="sync-dialog__text sync-dialog__text--alarm" role="alert">
      {{ state.error }}
    </p>
    <section v-if="state.people.length > 0" class="share-people" :aria-label="t('share.people')">
      <h3 class="share-people__title">{{ t('share.people') }}</h3>
      <SharePeopleList
        :people="state.people"
        :is-busy="state.isBusy"
        @remove="state.removeAccess($event).catch(state.fail)"
      />
    </section>
    <template #actions>
      <Button v-if="isAsking" variant="ghost" :disabled="state.isBusy" @click="onDecline">
        {{ t('share.decline') }}
      </Button>
      <Button v-if="isAsking" :disabled="state.isBusy || !isConfirmed" @click="onAllow">
        {{ t('share.approve') }}
      </Button>
      <Button
        v-if="!isAsking && state.isLinkAlive"
        variant="ghost"
        :disabled="state.isBusy"
        @click="onRevoke"
      >
        {{ t('share.revoke') }}
      </Button>
      <Button v-if="!isAsking && state.isLinkAlive" variant="outline" @click="onCopy">
        <Copy :size="14" aria-hidden="true" />
        {{ t('share.copyLink') }}
      </Button>
      <Button v-if="!isAsking" @click="state.close">{{ t('share.done') }}</Button>
    </template>
  </Dialog>
</template>
