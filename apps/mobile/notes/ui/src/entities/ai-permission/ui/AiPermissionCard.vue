<script setup lang="ts">
/**
 * The question whether the agent may send data to AI companies: each kind of data with the company that receives it, and
 * a line that the system asks for the microphone next with `hasMicrophonePrompt`.
 */
import { computed, markRaw } from 'vue'
import { Globe, MessageCircle, Mic } from '@lucide/vue'
import { PermissionCard } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ receiver: string; hasMicrophonePrompt: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  allow: []
  refuse: []
  'open-policy': []
}>()

/* --------------------------------- State ---------------------------------- */
const rows = computed(() => [
  { icon: markRaw(MessageCircle), data: t('aiPermission.chats'), receiver: props.receiver },
  {
    icon: markRaw(Globe),
    data: t('aiPermission.webSearches'),
    receiver: t('aiPermission.webSearchesReceiver'),
  },
  {
    icon: markRaw(Mic),
    data: t('aiPermission.speech'),
    receiver: t('aiPermission.speechReceiver'),
  },
])
</script>

<template>
  <PermissionCard
    :title="t('aiPermission.title')"
    :text="t('aiPermission.text')"
    :rows="rows"
    :note="hasMicrophonePrompt ? t('aiPermission.microphone') : ''"
    :policy-label="t('aiPermission.policy')"
    :refuse-label="t('aiPermission.refuse')"
    :allow-label="t('aiPermission.allow')"
    @allow="emit('allow')"
    @refuse="emit('refuse')"
    @open-policy="emit('open-policy')"
  />
</template>
