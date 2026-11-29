<script>
// A text field that offers saved names. Anything else can still be typed.
export default {
  name: "SuggestField",
  props: {
    modelValue: { type: String, default: "" },
    label: { type: String, required: true },
    options: { type: Array, default: () => [] },
    placeholder: { type: String, default: "" },
    need: Boolean,
    detail: { type: Function, default: null }
  },
  emits: ["update:modelValue"],
  computed: {
    items() {
      const seen = new Set();
      return this.options
        .map((option) => ({ label: String(option?.name || "").trim(), description: this.detail?.(option) || undefined }))
        .filter((item) => item.label && !seen.has(item.label) && seen.add(item.label));
    }
  }
};
</script>

<template>
  <UFormField :label="label" class="field" :class="{ need }">
    <UInputMenu
      mode="autocomplete"
      class="w-full"
      :model-value="modelValue"
      :items="items"
      value-key="label"
      :placeholder="placeholder"
      :required="need"
      :trailing-icon="items.length ? undefined : ''"
      open-on-focus
      :content="{ hideWhenEmpty: true }"
      @update:model-value="$emit('update:modelValue', $event ?? '')"
    />
  </UFormField>
</template>
