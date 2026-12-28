<script setup lang="ts">
/**
 * The identity of this device as two cards: the identity fingerprint, the rows the default slot adds
 * and the way to delete the identity after a confirmation (or, while no backup is made, to replace it
 * by a restore or by the identity of another device after a confirmation), and the list of the devices
 * of the identity with the link of a new one and the revoke of another. A revoked device shows only
 * itself.
 */
import { computed, ref } from 'vue'
import { Link, Trash2 } from '@lucide/vue'
import {
  CardAction,
  CardActions,
  ConfirmDialog,
  Fingerprint,
  IslandCard,
  formatDay,
  getDateLocale,
  getNow,
  type CardActionItem,
} from '@numen/ui'
import { NavigationRow } from '@numen/plugin-manager'
import type { AccountPlugin, DeviceInfo, IdentityInfo } from '@/entities/identity'
import { DevicesSection, type DeviceCalls } from '@/features/identity-link'
import { t } from '@/shared/lib/t'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'
import { getRestoreActions } from './restoreActions'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  info: IdentityInfo
  devices: DeviceCalls
  account?: AccountPlugin
  problem: string
  isBusy: boolean
  isAskingDelete: boolean
}>()

const emit = defineEmits<{
  (e: 'ask'): void
  (e: 'replace', id: string): void
  (e: 'confirm'): void
  (e: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const isLinking = ref(false)
/* Linking runs through the account server, so it waits until Numen Account is on. */
const canLink = computed(() => props.account?.isEnabled.value !== false)
const replacing = ref('')
const accountActions = computed<readonly CardActionItem[]>(() => [
  ...(props.info.isBackedUp || props.info.isRevoked
    ? []
    : getRestoreActions(props.isBusy, canLink.value)),
  {
    id: 'delete',
    label: props.info.isRevoked ? t('identity.deleteFromDevice') : t('identity.delete'),
    icon: Trash2,
    isDisabled: props.isBusy,
    isDanger: true,
  },
])
const linked = computed(() => {
  const date = formatDay(props.info.deviceAddedAt, getNow(), getDateLocale())
  return date === '' ? t('devices.linked') : t('devices.linkedOn', { date })
})
const thisDevice = computed<DeviceInfo>(() => ({
  name: props.info.deviceName,
  fingerprint: props.info.deviceFingerprint,
  addedAt: props.info.deviceAddedAt,
  isThis: true,
  isRevoked: false,
  removal: 'none',
  removalDetail: '',
  isAddedWithWords: false,
}))

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  if (id === 'delete') emit('ask')
  else replacing.value = id
}

function onConfirmReplace(): void {
  const id = replacing.value
  replacing.value = ''
  emit('replace', id)
}
</script>

<template>
  <IslandCard :title="t('identity.title')">
    <template #aside>
      <CardActions
        :items="accountActions"
        :more-label="t('common.moreActions')"
        @choose="onChoose"
      />
    </template>
    <SettingRow
      class="identity-details__fact"
      at="identity-account"
      :name="t('identity.fingerprint')"
      :detail="t('identity.fingerprintDetail')"
    >
      <Fingerprint
        class="identity-details__fingerprint"
        :value="info.accountFingerprint"
        is-short
      />
    </SettingRow>
    <slot />
    <p v-if="info.isRevoked" role="alert" class="identity-details__revoked">
      {{ t('devices.revoked') }}
    </p>
    <p v-if="problem !== ''" role="alert" class="identity-details__problem">{{ problem }}</p>
  </IslandCard>

  <IslandCard class="identity-details__devices" :title="t('devices.title')">
    <template #aside>
      <CardAction
        v-if="!info.isRevoked"
        is-primary
        :is-disabled="!canLink"
        v-bind="canLink ? {} : { disabledReason: t('identity.linkNeedsAccount') }"
        :label="t('devices.linkNew')"
        @click="isLinking = true"
      >
        <Link :size="14" aria-hidden="true" />
      </CardAction>
    </template>
    <DevicesSection
      v-if="!info.isRevoked"
      v-model:is-linking="isLinking"
      :calls="devices"
      :current="thisDevice"
      v-bind="account === undefined ? {} : { account }"
    />
    <NavigationRow
      v-else
      class="identity-details__current"
      is-static
      :name="info.deviceName"
      :detail="linked"
    >
      <template #name-suffix>
        <span class="settings-badge">{{ t('devices.thisDevice') }}</span>
      </template>
      <template #trail>
        <Fingerprint
          class="identity-details__fingerprint identity-details__fingerprint--device"
          :value="info.deviceFingerprint"
          is-short
        />
      </template>
    </NavigationRow>
  </IslandCard>

  <ConfirmDialog
    v-if="isAskingDelete"
    tone="danger"
    :text="t('identity.deleteWarning')"
    :label="t('identity.deleteTitle')"
    :close-label="t('common.close')"
    :confirm-text="t('common.delete')"
    :cancel-text="t('common.cancel')"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  />

  <ConfirmDialog
    v-if="replacing !== ''"
    tone="danger"
    :text="t('identity.replaceText')"
    :label="t('identity.replaceTitle')"
    :close-label="t('common.cancel')"
    :confirm-text="t('identity.replace')"
    :cancel-text="t('common.cancel')"
    @confirm="onConfirmReplace"
    @cancel="replacing = ''"
  />
</template>

<style scoped>
.identity-details__fingerprint {
  flex: none;
  color: var(--numen-ink);
}

.identity-details__fingerprint--device {
  color: var(--numen-hushed);
}

.identity-details__fact {
  --settings-name-wrap: normal;
}

.identity-details__devices {
  --island-body-padding: var(--numen-card-inset) 0;
}

.identity-details__problem {
  margin: 0;
  padding-block: 0.5rem;
  font-size: var(--numen-text-2);
  color: var(--numen-alarm);
}
</style>
