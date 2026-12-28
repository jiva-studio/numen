<script setup lang="ts">
/**
 * The screen a window holding nothing shows: the vaults this installation
 * holds, the vaults of the cloud that are not on this device, and the ways
 * into the one it is showing.
 */
import { WelcomePage } from '@numen/workbench'
import { t } from '@/shared/lib/t'
import { VERSION } from '../lib/version'
import { useWelcomeScreen, type WelcomeScreenProps } from '../model/useWelcomeScreen'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<WelcomeScreenProps>()

/* --------------------------------- State ---------------------------------- */
const { adding, ways, vaults, cloud, onRun, onOpen, onTakeFooter } = useWelcomeScreen(props)
</script>

<template>
  <WelcomePage
    :name="t('app.name')"
    :ways="ways"
    :vaults="vaults"
    :heading="t('palette.vaults')"
    :footer="adding"
    :cloud="cloud"
    :version="VERSION"
    @run="onRun"
    @open="onOpen"
    @take-footer="onTakeFooter"
  />
</template>
