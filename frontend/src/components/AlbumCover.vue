<template>
  <div
    class="relative aspect-square overflow-hidden select-none bg-surface2"
    :class="rounded"
  >
    <img
      v-if="hasCustomCover"
      :src="coverSrc"
      :alt="album?.title || '有声书封面'"
      class="w-full h-full object-cover transition-transform duration-500 ease-out"
      :class="{ 'group-hover:scale-[1.03]': hoverZoom }"
      @error="imgError = true"
    />

    <!-- Apple Books 典藏排版封面（无自定义封面时自动生成） -->
    <div
      v-else
      class="relative w-full h-full flex flex-col justify-between overflow-hidden transition-transform duration-500 ease-out"
      :class="[
        size === 'sm' ? 'p-1.5 items-center justify-center' : size === 'lg' ? 'p-6 sm:p-7' : 'p-3.5 sm:p-4',
        { 'group-hover:scale-[1.03]': hoverZoom }
      ]"
      :style="{ background: palette.bg, color: palette.text }"
    >
      <!-- 书脊折痕与纸张光泽 -->
      <div
        class="pointer-events-none absolute inset-y-0 left-0 w-[9%]"
        style="background: linear-gradient(90deg, rgba(0,0,0,0.14) 0%, rgba(255,255,255,0.14) 45%, rgba(0,0,0,0) 100%)"
      ></div>
      <div
        class="pointer-events-none absolute inset-0 opacity-35"
        style="background: radial-gradient(circle at 85% 15%, rgba(255,255,255,0.28) 0%, transparent 55%)"
      ></div>

      <!-- 小尺寸缩略图：仅展示精炼首字标，避免小尺寸文字拥挤 -->
      <template v-if="size === 'sm'">
        <span class="relative z-10 font-semibold tracking-tight text-base sm:text-lg opacity-90">
          {{ initialChar }}
        </span>
      </template>

      <!-- 标准与大尺寸：Apple Books 典藏书封排版 -->
      <template v-else>
        <div class="relative z-10 flex items-center justify-between pl-1.5">
          <div class="flex items-end gap-[2.5px] h-3 opacity-65">
            <span class="w-[2px] h-1.5 rounded-full bg-current"></span>
            <span class="w-[2px] h-3 rounded-full bg-current"></span>
            <span class="w-[2px] h-2 rounded-full bg-current"></span>
            <span class="w-[2px] h-2.5 rounded-full bg-current"></span>
          </div>
          <span
            class="uppercase font-medium tracking-[0.14em] opacity-55"
            :class="size === 'lg' ? 'text-[10px]' : 'text-[8px] sm:text-[9px]'"
          >
            Audio
          </span>
        </div>

        <div class="relative z-10 pl-1.5 my-auto py-1">
          <h4
            class="font-semibold tracking-[-0.02em] leading-[1.2] break-words line-clamp-3"
            :class="size === 'lg' ? 'text-xl sm:text-2xl' : 'text-sm sm:text-[15px]'"
          >
            {{ album?.title || '未命名专辑' }}
          </h4>
        </div>

        <div class="relative z-10 pl-1.5 flex items-center gap-2 opacity-50">
          <span class="h-px flex-1 bg-current opacity-45"></span>
          <span :class="size === 'lg' ? 'text-[10px]' : 'text-[8px]'" class="tracking-widest uppercase font-medium">
            ListenBook
          </span>
        </div>
      </template>
    </div>

    <!-- 极细内描边：区分浅色封面与纯白背景 -->
    <div
      class="pointer-events-none absolute inset-0 ring-1 ring-inset ring-strong/[0.08]"
      :class="rounded"
    ></div>
  </div>
</template>

<script setup>
import { ref, computed, watch } from 'vue'

const props = defineProps({
  album: {
    type: Object,
    default: () => ({})
  },
  size: {
    type: String,
    default: 'md',
    validator: (v) => ['sm', 'md', 'lg'].includes(v)
  },
  rounded: {
    type: String,
    default: 'rounded-[18px]'
  },
  hoverZoom: {
    type: Boolean,
    default: false
  }
})

const imgError = ref(false)

const coverSrc = computed(() => props.album?.cover_path || props.album?.coverPath || '')

watch(coverSrc, () => {
  imgError.value = false
})

const hasCustomCover = computed(() => {
  const src = coverSrc.value
  return Boolean(src && !src.includes('default-cover') && !imgError.value)
})

const PALETTES = [
  { bg: 'linear-gradient(145deg, #EFECE6 0%, #DFD9CE 100%)', text: '#262320' }, // 暖沙羊皮
  { bg: 'linear-gradient(145deg, #2D343E 0%, #1C2128 100%)', text: '#F4F5F7' }, // 冷冽板岩
  { bg: 'linear-gradient(145deg, #2A3A34 0%, #1A2521 100%)', text: '#F1F5F3' }, // 深松灰绿
  { bg: 'linear-gradient(145deg, #262F42 0%, #171D2B 100%)', text: '#F2F4F8' }, // 午夜靛蓝
  { bg: 'linear-gradient(145deg, #8A5848 0%, #6B4235 100%)', text: '#FBF7F4' }, // 陶土赤褐
  { bg: 'linear-gradient(145deg, #DCE2DA 0%, #C6CFC3 100%)', text: '#212822' }, // 烟熏鼠尾草
  { bg: 'linear-gradient(145deg, #DCD5CD 0%, #C8BEB4 100%)', text: '#2A2521' }, // 羊绒灰褐
  { bg: 'linear-gradient(145deg, #3D2E3A 0%, #271D25 100%)', text: '#F7F3F6' }, // 暮色墨梅
]

const palette = computed(() => {
  const title = String(props.album?.title ?? '0')
  const idNum = Number(props.album?.id) || 0
  let hash = 2166136261
  for (let i = 0; i < title.length; i++) {
    hash ^= title.charCodeAt(i)
    hash = Math.imul(hash, 16777619)
  }
  const idx = ((hash >>> 0) % PALETTES.length + idNum * 3) % PALETTES.length
  return PALETTES[idx]
})

const initialChar = computed(() => {
  const t = (props.album?.title || '听').trim()
  return t ? t.slice(0, 1).toUpperCase() : '听'
})
</script>
