<script>
import { sortNamedCollection } from "~/shared/utils/equipment-dive.js";
import SuggestField from "./SuggestField.vue";

const DRAFT_KEYS = {
  imported: { weather: "weather_description", suit: "wetsuit_description", weights: "weight_description" },
  manual: { weather: "weatherDescription", suit: "wetsuitDescription", weights: "weightDescription" }
};

// People, conditions and what you wore. Used by all three logbook forms.
export default {
  name: "DiveFields",
  components: { SuggestField },
  props: {
    draft: { type: Object, required: true },
    // Manual drafts use camelCase keys; imported and logged dives use the stored ones.
    manual: Boolean,
    required: { type: Array, default: () => [] },
    buddies: { type: Array, default: () => [] },
    guides: { type: Array, default: () => [] }
  },
  emits: ["change"],
  computed: {
    keys() {
      return DRAFT_KEYS[this.manual ? "manual" : "imported"];
    },
    buddyOptions() {
      return sortNamedCollection(this.buddies);
    },
    guideOptions() {
      return sortNamedCollection(this.guides);
    }
  },
  methods: {
    needs(field, value) {
      return this.required.includes(field) && !String(value || "").trim();
    },
    labelled(field, label) {
      return this.required.includes(field) ? this.$tx("{field}, required", { field: this.$tx(label) }) : this.$tx(label);
    }
  }
};
</script>

<template>
  <div class="dive-fields">
    <slot name="before"></slot>
    <suggest-field
      :model-value="draft.buddy"
      :label="labelled('buddy', 'Buddy')"
      :options="buddyOptions"
      :need="needs('buddy', draft.buddy)"
      @update:model-value="$emit('change', 'buddy', $event)"
    />
    <suggest-field
      :model-value="draft.guide"
      :label="labelled('guide', 'Guide')"
      :options="guideOptions"
      :need="needs('guide', draft.guide)"
      @update:model-value="$emit('change', 'guide', $event)"
    />
    <UFormField
      class="field"
      :class="{ need: needs('weather_description', draft[keys.weather]) }"
      :label="labelled('weather_description', 'Weather')"
    >
      <!-- Weather notes run long, so the field grows with them instead of cutting them off. -->
      <UTextarea
        :model-value="draft[keys.weather]"
        :rows="1"
        autoresize
        :maxrows="4"
        :placeholder="manual ? $tx('Sunny, calm') : ''"
        @update:model-value="$emit('change', keys.weather, $event)"
      />
    </UFormField>
    <UFormField class="field" :class="{ need: needs('visibility', draft.visibility) }" :label="labelled('visibility', 'Visibility')">
      <UInput
        :model-value="draft.visibility"
        :placeholder="manual ? '18 m' : ''"
        @update:model-value="$emit('change', 'visibility', $event)"
      />
    </UFormField>
    <UFormField
      class="field"
      :class="{ need: needs('wetsuit_description', draft[keys.suit]) }"
      :label="labelled('wetsuit_description', 'Suit')"
    >
      <UInput
        :model-value="draft[keys.suit]"
        :placeholder="manual ? $tx('5 mm full suit') : ''"
        @update:model-value="$emit('change', keys.suit, $event)"
      />
    </UFormField>
    <UFormField
      class="field"
      :class="{ need: needs('weight_description', draft[keys.weights]) }"
      :label="labelled('weight_description', 'Weights')"
    >
      <UInput
        :model-value="draft[keys.weights]"
        :placeholder="manual ? '8 kg' : ''"
        @update:model-value="$emit('change', keys.weights, $event)"
      />
    </UFormField>
    <slot name="after"></slot>
  </div>
</template>

<style>
.dive-fields {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  align-items: start;
  gap: 14px 18px;
}

.dive-fields > .span-two {
  grid-column: span 2;
  min-width: 0;
}

.dive-fields > .span-all {
  grid-column: 1 / -1;
  min-width: 0;
}

@media (max-width: 1100px) {
  .dive-fields {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
