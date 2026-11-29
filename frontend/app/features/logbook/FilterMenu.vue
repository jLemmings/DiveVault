<script>
// Several names can be picked; none picked means all of them.
export default {
  name: "FilterMenu",
  props: {
    label: { type: String, required: true },
    all: { type: String, required: true },
    options: { type: Array, required: true },
    modelValue: { type: Array, required: true }
  },
  emits: ["update:modelValue"],
  computed: {
    summary() {
      if (!this.modelValue.length) return this.all;
      return this.modelValue.length === 1 ? this.modelValue[0] : this.$tx("{count} chosen", { count: this.modelValue.length });
    }
  }
};
</script>

<template>
  <UFormField :label="label" class="filter">
    <USelectMenu
      class="w-full"
      multiple
      :model-value="modelValue"
      :items="options"
      :placeholder="all"
      :search-input="options.length > 8 ? { placeholder: $tx('Search') } : false"
      :clear="modelValue.length ? { 'aria-label': all } : false"
      @update:model-value="$emit('update:modelValue', $event || [])"
    >
      <template #default>
        <span class="truncate" :class="{ 'text-muted': !modelValue.length }">{{ summary }}</span>
      </template>
    </USelectMenu>
  </UFormField>
</template>
