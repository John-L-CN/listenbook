<template>
  <router-view v-slot="{ Component }">
    <transition name="fade-slide" mode="out-in">
      <component :is="Component" :key="$route.path" />
    </transition>
  </router-view>
  <AudioPlayer />
</template>

<script setup>
import AudioPlayer from './components/AudioPlayer.vue'
</script>
