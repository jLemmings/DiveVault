<script>
import { WAVE_SPAN, wavePath } from "./waves.js";

const HEIGHT = 44;

// The waterline under every page head: three swells at different speeds and directions, the last one the
// colour of the shallow water below, so the page reads as one surface rather than a seam.
const LAYERS = [
  { key: "back", level: 15, amplitude: 8, period: 360 },
  { key: "mid", level: 23, amplitude: 7, period: 288 },
  { key: "front", level: 31, amplitude: 6, period: 480 }
];

export default {
  name: "TideLine",
  data() {
    return {
      span: WAVE_SPAN,
      height: HEIGHT,
      layers: LAYERS.map((layer) => ({ key: layer.key, d: wavePath({ ...layer, floor: HEIGHT + 1 }) }))
    };
  }
};
</script>

<template>
  <div class="tide" aria-hidden="true">
    <svg :viewBox="`0 0 ${span} ${height}`" preserveAspectRatio="none">
      <path v-for="layer in layers" :key="layer.key" class="wave" :class="layer.key" :d="layer.d" />
    </svg>
  </div>
</template>
