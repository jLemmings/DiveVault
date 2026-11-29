<script>
import { equipmentTitle, serviceWarning } from "~/shared/utils/equipment-dive.js";

export default {
  name: "KitList",
  props: {
    equipment: { type: Array, required: true },
    selected: { type: Array, required: true },
    date: { type: String, default: "" }
  },
  emits: ["change"],
  computed: {
    items() {
      return [...this.equipment]
        .map((item) => ({ id: String(item.id), title: equipmentTitle(item), usual: Boolean(item.is_default || item.is_standard), item }))
        .sort((left, right) => right.usual - left.usual || left.title.localeCompare(right.title));
    }
  },
  methods: {
    chosen(id) {
      return this.selected.map(String).includes(id);
    },
    warning(item) {
      return serviceWarning(item, this.date);
    },
    toggle(id) {
      const current = this.selected.map(String);
      this.$emit("change", current.includes(id) ? current.filter((entry) => entry !== id) : [...current, id]);
    }
  }
};
</script>

<template>
  <div class="kit-list">
    <UCheckbox
      v-for="entry in items"
      :key="entry.id"
      :model-value="chosen(entry.id)"
      :label="entry.title || $tx('Unnamed gear')"
      :description="chosen(entry.id) && warning(entry.item) ? $tx(warning(entry.item)) : undefined"
      :ui="{ description: 'text-error' }"
      @update:model-value="toggle(entry.id)"
    />
    <p v-if="!items.length" class="soft">{{ $tx("Gear you add under Gear can be ticked here.") }}</p>
  </div>
</template>

<style>
.kit-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-top: 10px;
}
</style>
