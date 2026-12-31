<template>
  <div ref="containerRef" class="relative h-full w-full overflow-hidden bg-white">
    <iframe
      sandbox="allow-scripts"
      referrerpolicy="no-referrer"
      :srcdoc="srcdoc"
      :title="title"
      class="pointer-events-none block border-0 bg-white"
      :style="frameStyle"
    ></iframe>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const props = withDefaults(
  defineProps<{
    srcdoc: string
    title: string
    viewportWidth?: number
    viewportHeight?: number
  }>(),
  {
    viewportWidth: 1280,
    viewportHeight: 800
  }
)

const containerRef = ref<HTMLElement | null>(null)
const containerWidth = ref(0)
let observer: ResizeObserver | null = null

const updateWidth = () => {
  if (containerRef.value) {
    containerWidth.value = containerRef.value.clientWidth
  }
}

const scale = computed(() => {
  if (containerWidth.value <= 0 || props.viewportWidth <= 0) return 0.35
  return containerWidth.value / props.viewportWidth
})

const frameStyle = computed(() => ({
  width: `${props.viewportWidth}px`,
  height: `${props.viewportHeight}px`,
  transform: `scale(${scale.value})`,
  transformOrigin: 'top left'
}))

onMounted(() => {
  updateWidth()
  if (typeof ResizeObserver !== 'undefined' && containerRef.value) {
    observer = new ResizeObserver(updateWidth)
    observer.observe(containerRef.value)
  }
})

onBeforeUnmount(() => {
  observer?.disconnect()
  observer = null
})
</script>
