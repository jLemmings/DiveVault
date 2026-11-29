<script>
import { WAVE_SPAN, wavePath } from "./waves.js";

const HEIGHT = 220;

export default {
  name: "SeaSwell",
  props: { tall: Boolean },
  data() {
    return {
      span: WAVE_SPAN,
      height: HEIGHT,
      layers: [
        { key: "far", d: wavePath({ level: 92, amplitude: 22, period: 720, floor: HEIGHT }) },
        { key: "near", d: wavePath({ level: 136, amplitude: 16, period: 480, floor: HEIGHT }) }
      ]
    };
  }
};
</script>

<template>
  <div class="swell" :class="{ tall }" aria-hidden="true">
    <svg :viewBox="`0 0 ${span} ${height}`" preserveAspectRatio="none">
      <path v-for="layer in layers" :key="layer.key" class="wave" :class="layer.key" :d="layer.d" />
    </svg>
  </div>
</template>
