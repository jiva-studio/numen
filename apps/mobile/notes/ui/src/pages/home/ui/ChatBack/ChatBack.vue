<script setup lang="ts">
/** Back of a chat, drawn inside the message field. */
import { FieldBack } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
</script>

<template>
  <FieldBack :label="t('common.back')" data-testid="back" />
</template>
