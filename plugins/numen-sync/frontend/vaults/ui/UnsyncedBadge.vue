<script setup lang="ts">
/**
 * Trigger badge shown in the title bar when the current vault is not syncing.
 */
import { CloudOff } from '@lucide/vue'
import { t } from '../../lib/t'
</script>

<template>
  <span class="unsynced-vault">
    <CloudOff class="unsynced-vault__icon" aria-hidden="true" />
    <span class="unsynced-vault__label">{{ t('status.notSyncing') }}</span>
  </span>
</template>
