<script setup lang="ts">
/**
 * The screen a window holding nothing shows: the vaults this installation
 * holds, the vaults of the cloud that are not on this device, and the ways
 * into the one it is showing.
 */
import { WelcomePage } from '@numen/workbench'
import { WORDS as words } from '@/shared/ui/words'
import { VERSION } from '../lib/version'
import { WELCOME_WORDS } from '../words'
import { useWelcomeScreen, type WelcomeScreenProps } from '../model/useWelcomeScreen'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<WelcomeScreenProps>()

/* --------------------------------- State ---------------------------------- */
const { adding, ways, vaults, cloud, onRun, onOpen, onTakeFooter } = useWelcomeScreen(props)
</script>

<template>
  <WelcomePage
    :name="words.appName"
    :ways="ways"
    :vaults="vaults"
    :heading="words.vaults"
    :footer="adding"
    :cloud="cloud"
    :cloud-heading="WELCOME_WORDS.cloud"
    :version="VERSION"
    @run="onRun"
    @open="onOpen"
    @take-footer="onTakeFooter"
  />
</template>
