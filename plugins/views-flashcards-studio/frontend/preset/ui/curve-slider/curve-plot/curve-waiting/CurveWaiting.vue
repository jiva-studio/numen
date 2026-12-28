<script setup lang="ts">
import { LoadingIndicator } from '@numen/ui'
import { t } from '../../../../../lib/t'
</script>

<template>
  <LoadingIndicator data-control="waiting" :label="t('preset.waiting')" :delay="0" />
</template>
