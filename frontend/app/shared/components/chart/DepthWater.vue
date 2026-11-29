<script>
import { WAVE_SPAN, waveLine } from "./waves.js";

// Open water below the waterline where a page has nothing to chart yet: one continuous fall from the
// shallows to the page's own floor colour, with two faint contours drifting through it. It replaces the
// stacked depth bands, which read as hard stripes when they carried no data.
export default {
  name: "DepthWater",
  props: {
    // The colour the water fades into, so it meets whatever comes after it without an edge.
    floor: { type: String, default: "deep" },
    height: { type: String, default: "" },
    // A thin strip of water has no room for contours; squeezed, they read as ruled lines.
    contoured: { type: Boolean, default: true }
  },
  data() {
    return {
      span: WAVE_SPAN,
      contours: [
        { key: "upper", d: waveLine({ level: 70, amplitude: 7, period: 480 }) },
        { key: "lower", d: waveLine({ level: 140, amplitude: 6, period: 360 }) }
      ]
    };
  },
  computed: {
    style() {
      return { "--water-floor": `var(--${this.floor})`, minHeight: this.height || undefined };
    }
  }
};
</script>

<template>
  <div class="depth-water" :style="style">
    <svg v-if="contoured" class="depth-contours" :viewBox="`0 0 ${span} 200`" preserveAspectRatio="none" aria-hidden="true">
      <path v-for="contour in contours" :key="contour.key" class="depth-contour" :class="contour.key" :d="contour.d" />
    </svg>
    <div v-if="$slots.default" class="depth-water-content">
      <slot></slot>
    </div>
  </div>
</template>
