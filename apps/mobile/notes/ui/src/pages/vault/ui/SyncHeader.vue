<script setup lang="ts">
/** The top of the Notes tab, with the action "Numen Sync", which emits `open-sync`. */
import { IonButton, IonHeader, IonToolbar } from '@ionic/vue'
import { WORDS } from '../words'

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-sync': [] }>()
</script>

<template>
  <IonHeader>
    <IonToolbar>
      <IonButton slot="end" fill="clear" data-testid="open-sync" @click="emit('open-sync')">
        {{ WORDS.openSync }}
      </IonButton>
    </IonToolbar>
  </IonHeader>
</template>
