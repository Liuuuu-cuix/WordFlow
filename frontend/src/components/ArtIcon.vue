<script setup lang="ts">
defineProps<{
  name: 'home' | 'folder' | 'book' | 'dumbbell' | 'bot' | 'fox' | 'flame' | 'target' | 'trophy'
    | 'bolt' | 'stack' | 'check' | 'upload' | 'calendar'
}>()
</script>

<template>
  <svg class="art-icon" viewBox="0 0 48 48" aria-hidden="true" fill="none" stroke-linecap="round" stroke-linejoin="round">
    <g v-if="name === 'home'">
      <rect x="32" y="6" width="8" height="15" rx="2" fill="#ff9b39" />
      <path d="M7 20 24 6l17 14v20q0 4-4 4H11q-4 0-4-4Z" fill="#ffc258" />
      <path d="M7 22h34v7L24 16 7 29Z" fill="#f5a841" />
      <path d="M3 19 20 4q4-3 8 0l17 15c4 4-1 10-5 7L24 13 8 26c-4 3-9-3-5-7" fill="#f95d54" />
      <path d="M4 20 21 5q3-2 6 0l17 15" stroke="#ff8273" stroke-width="4" />
      <path d="M17 44V33a7 7 0 0 1 14 0v11" fill="#e6f9ff" />
      <path d="M20 44V33q4-9 8 0v11" fill="#42b9f6" />
      <circle cx="24" cy="21" r="3" fill="#fff8e4" />
    </g>
    <g v-else-if="name === 'folder'">
      <path d="M3 12q0-5 5-5h10c5 0 5 6 10 6h11q5 0 5 5v18q0 5-5 5H8q-5 0-5-5Z" fill="#f69b19" />
      <rect x="8" y="12" width="29" height="23" rx="3" transform="rotate(-8 22 24)" fill="#fff6d6" />
      <rect x="10" y="16" width="31" height="22" rx="3" fill="#fff" />
      <path d="M4 24q0-4 5-4h33q5 0 4 5l-3 13q-1 5-6 5H10q-5 0-6-5Z" fill="#ffb11c" />
      <path d="M5 24q0-4 5-4h32q5 0 4 5l-2 10q-1 4-6 4H10q-5 0-5-4Z" fill="#ffcf3a" />
      <path d="M12 26h10" stroke="#fff0a2" stroke-width="4" />
    </g>
    <g v-else-if="name === 'book'" transform="rotate(-8 24 24)">
      <rect x="6" y="4" width="35" height="40" rx="6" fill="#068cde" />
      <path d="M13 33h26v7H13a3.5 3.5 0 1 1 0-7" fill="#ecfbff" />
      <path d="M12 4h26q4 0 4 4v24q0 3-4 3H12q-4 0-6 4V10q0-6 6-6" fill="#24b7f5" />
      <path d="M12 4v31q-4 0-6 4V10q0-6 6-6" fill="#119cee" />
      <path d="M21 26 26 13q1-2 2 0l5 13m-10-4h8" stroke="white" stroke-width="3.6" />
      <path d="M28 35v11l3-2 4 2V35" fill="#ff6464" />
    </g>
    <g v-else-if="name === 'dumbbell'" transform="rotate(-40 24 24)">
      <rect x="1" y="20" width="46" height="9" rx="3" fill="#f98a0c" />
      <rect x="1" y="19" width="46" height="6" rx="3" fill="#ffbe33" />
      <rect x="4" y="14" width="7" height="21" rx="3.5" fill="#ff7149" />
      <rect x="37" y="14" width="7" height="21" rx="3.5" fill="#fd693f" />
      <rect x="9" y="9" width="9" height="31" rx="4" fill="#e95333" />
      <rect x="30" y="9" width="9" height="31" rx="4" fill="#e95333" />
      <rect x="9" y="8" width="9" height="27" rx="4" fill="#ff8250" />
      <rect x="30" y="8" width="9" height="27" rx="4" fill="#ff8250" />
      <path d="M13 14v6m21-6v6" stroke="#ffb395" stroke-width="3.6" />
    </g>
    <g v-else-if="name === 'bot'">
      <path d="M24 7v7" stroke="#8653dd" stroke-width="4" />
      <circle cx="24" cy="6" r="4.5" fill="#ffc636" />
      <rect x="1" y="21" width="46" height="14" rx="5" fill="#8354ca" />
      <rect x="5" y="12" width="38" height="31" rx="12" fill="#9058e4" />
      <rect x="5" y="11" width="38" height="28" rx="12" fill="#b080ff" />
      <rect x="10" y="17" width="28" height="17" rx="8.5" fill="#fff" />
      <path d="M17 23v4m14-4v4" stroke="#50368b" stroke-width="4.5" />
      <path d="M22 28q2 2 4 0" stroke="#8050cd" stroke-width="1.7" />
      <path d="m40 2 1.9 5L47 9l-5.1 1.9L40 16l-2-5-5-2 5-2Z" fill="#ffca20" />
    </g>
    <g v-else-if="name === 'fox'">
      <path d="M7 23Q0-3 10 6l10 8h8L38 6q10-9 3 17c12 26-46 26-34 0" fill="#ff8a21" />
      <path d="M9 18 7 9l8 6m24 3 2-9-8 6" fill="#df531d" />
      <path d="M5 26q12-4 19 7 7-11 19-7c1 22-39 22-38 0" fill="#fffcf0" />
      <path d="M16 22v3m16-3v3" stroke="#523326" stroke-width="4" />
      <path d="M21 31q-1-3 3-3t3 3q-3 4-6 0" fill="#552f24" />
      <path d="M15 12Q17 7 22 9q-1 2 0 3 2-7 8-5l-2 6" fill="#ff8a21" />
    </g>
    <g v-else-if="name === 'flame'">
      <path d="M26 2C27 12 15 13 15 24c-4-2-5-6-6-8C4 22 4 28 6 34a19 19 0 0 0 36-3q2-10-3-17c0 5-2 7-4 7C36 12 32 4 26 2" fill="#ff8418" />
      <path d="M13 38c-6-13 13-17 12-29 6 12-1 16 6 18 4 1 4-1 7-4q2 9-3 15c-6 9-17 9-22 0" fill="#ffb419" />
      <path d="M23 44c-13-2-5-14 2-19-1 7 9 7 6 15q-2 5-8 4" fill="#ffea77" />
      <path d="M9 11Q7 7 13 4q3 6-4 7" fill="#ffc338" />
    </g>
    <g v-else-if="name === 'target'">
      <circle cx="22" cy="26" r="20" fill="#ff6063" />
      <circle cx="22" cy="26" r="14" fill="white" />
      <circle cx="22" cy="26" r="8.5" fill="#ff6465" />
      <circle cx="22" cy="26" r="3.4" fill="#fff" />
      <path d="M23 25 40 8" stroke="#375b80" stroke-width="4" />
      <path d="m32 16 1-8 8-7 1 6 6 1-7 8Z" fill="#25b6ee" />
    </g>
    <g v-else-if="name === 'trophy'">
      <path d="M14 11H3q0 15 14 15m17-15h11q0 15-14 15" stroke="#fca818" stroke-width="5" />
      <path d="M20 27h8v9l6 3H14l6-3Z" fill="#f3a113" />
      <path d="M10 6h28v12q-1 13-14 13T10 18Z" fill="#ffcc2e" />
      <rect x="8" y="4" width="32" height="6" rx="3" fill="#ffdf56" />
      <rect x="11" y="38" width="26" height="6" rx="3" fill="#fbad1f" />
      <path d="m24 11 2.6 4.5 5 .8-3.6 3.8.8 5-4.8-2.3-4.8 2.3.8-5-3.6-3.8 5-.8Z" fill="#fff9d4" />
    </g>
    <g v-else-if="name === 'bolt'">
      <path d="M27 4 5 26q-3 5 2 5h12l-3 11q-1 6 5 3l22-24q2-4-3-4H29l3-11q0-5-5-2" fill="#ff9d00" />
      <path d="M27 2 5 24q-3 5 2 5h13l-4 12q-1 5 4 1l21-23q3-4-1-4H28l4-11q0-5-5-2" fill="#ffce22" />
    </g>
    <g v-else-if="name === 'stack'">
      <path d="m24 24 20 10v4L24 47 4 38v-5Z" fill="#28b8e9" />
      <path d="M7 30v6l17 7 17-7v-7" fill="#d7f5ff" />
      <path d="M3 26 24 16l21 10v5L24 40 3 31Z" fill="#54bb11" />
      <path d="M7 23v6l17 7 17-7v-7" fill="#e4ffd4" />
      <path d="M3 18 24 8l21 10v5L24 32 3 23Z" fill="#fa9034" />
      <path d="M7 15v6l17 7 17-7v-7" fill="#fff6e3" />
      <path d="M3 12 24 2l21 10-21 10Z" fill="#ffb31a" />
      <path d="m16 9 12 6" stroke="#fff1be" stroke-width="4" />
    </g>
    <g v-else-if="name === 'check'">
      <circle cx="24" cy="25" r="21" fill="#49aa07" />
      <circle cx="24" cy="22" r="20" fill="#70d522" />
      <path d="m14 23 7 7 13-15" stroke="white" stroke-width="5.5" />
    </g>
    <g v-else-if="name === 'upload'">
      <path d="M13 39c-14 0-17-20-4-23 3-17 28-17 31 2 12 4 9 21-3 21Z" fill="#41bdf7" />
      <path d="M15 26 24 17l9 9m-9-8v23" stroke="#fff" stroke-width="5.4" />
    </g>
    <g v-else-if="name === 'calendar'">
      <rect x="3" y="7" width="42" height="37" rx="7" fill="#65c5ff" />
      <path d="M3 15h42v21q0 6-6 6H9q-6 0-6-6" fill="#e9f7ff" />
      <path d="M14 4v7m20-7v7" stroke="#188ad4" stroke-width="6" />
      <path d="m15 28 6 6 11-12" stroke="#73cf24" stroke-width="5" />
    </g>
  </svg>
</template>

<style scoped>
.art-icon { display: block; width: 32px; height: auto; flex: none; }
</style>
