<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import QuickTaste from './QuickTaste.md'

const ANIM_DURATION_MS = 2700
const REDUCED_DURATION_MS = 1800

const rootEl = ref<HTMLElement | null>(null)
const isAnimating = ref(true)
const isManualReplay = ref(false)
const isPlaying = ref(false)

let timer: ReturnType<typeof setTimeout> | null = null

function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

function schedulePlayEnd(durationMs: number) {
  if (timer !== null) clearTimeout(timer)
  isPlaying.value = true
  timer = setTimeout(() => {
    isPlaying.value = false
    timer = null
  }, durationMs)
}

onMounted(() => {
  if (!prefersReducedMotion()) {
    schedulePlayEnd(ANIM_DURATION_MS)
  }
})

onBeforeUnmount(() => {
  if (timer !== null) clearTimeout(timer)
})

async function replay() {
  isManualReplay.value = true
  isAnimating.value = false
  await nextTick()
  const el = rootEl.value
  if (el) {
    // Force style/layout flush on pseudo-elements so CSS keyframes restart cleanly.
    void el.offsetWidth
    const sampleLine = el.querySelector<HTMLElement>('.line[data-sero-open]')
    if (sampleLine) {
      void window.getComputedStyle(sampleLine, '::before').animationName
    }
  }
  isAnimating.value = true
  schedulePlayEnd(prefersReducedMotion() ? REDUCED_DURATION_MS : ANIM_DURATION_MS)
}
</script>

<template>
  <div
    ref="rootEl"
    class="sero-hero-code vp-doc"
    :class="{
      'is-paren-animating': isAnimating,
      'is-manual-replay': isManualReplay
    }"
  >
    <QuickTaste />
    <button
      type="button"
      class="sero-paren-replay"
      :class="{ 'is-playing': isPlaying }"
      title="Replay outer parens animation"
      aria-label="Replay outer parentheses animation"
      @click="replay"
    >
      <svg
        class="sero-paren-replay-icon"
        viewBox="0 0 16 16"
        width="11"
        height="11"
        fill="none"
        stroke="currentColor"
        stroke-width="1.6"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M2.5 8a5.5 5.5 0 1 1 1.6 3.9" />
        <path d="M2.5 4.2V8h3.8" />
      </svg>
      <span>( )</span>
    </button>
  </div>
</template>
