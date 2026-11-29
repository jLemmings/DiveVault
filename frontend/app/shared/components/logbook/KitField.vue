<script>
import { equipmentTitle, serviceWarning } from "~/shared/utils/equipment-dive.js";
import KitList from "./KitList.vue";

// One line for the usual answer, and the whole list only when someone wants to choose.
export default {
  name: "KitField",
  components: { KitList },
  props: {
    equipment: { type: Array, required: true },
    selected: { type: Array, required: true },
    usual: { type: Array, required: true },
    date: { type: String, default: "" }
  },
  emits: ["change"],
  data() {
    return { choosing: false };
  },
  computed: {
    isUsual() {
      return (
        this.usual.length > 0 &&
        this.usual.length === this.selected.length &&
        this.usual.every((id) => this.selected.map(String).includes(id))
      );
    },
    answer() {
      if (this.choosing) return "choose";
      if (!this.selected.length) return "none";
      return this.isUsual ? "usual" : "choose";
    },
    answers() {
      const answers = [];
      if (this.usual.length)
        answers.push({ value: "usual", label: this.$tn(this.usual.length, "Usual kit, {count} item", "Usual kit, {count} items") });
      answers.push({ value: "none", label: this.$tx("No gear") });
      if (this.equipment.length) answers.push({ value: "choose", label: this.$tx("Choose gear") });
      return answers;
    },
    warnings() {
      return this.equipment
        .filter((item) => this.selected.map(String).includes(String(item.id)))
        .map((item) => ({ id: item.id, title: equipmentTitle(item), text: serviceWarning(item, this.date) }))
        .filter((entry) => entry.text);
    }
  },
  methods: {
    answerWith(value) {
      this.choosing = value === "choose";
      if (value === "usual") this.$emit("change", [...this.usual]);
      if (value === "none") this.$emit("change", []);
    }
  }
};
</script>

<template>
  <div>
    <UFormField :label="$tx('Kit')">
      <USelect :model-value="answer" :items="answers" @update:model-value="answerWith" />
    </UFormField>
    <kit-list v-if="answer === 'choose'" :equipment="equipment" :selected="selected" :date="date" @change="$emit('change', $event)" />
    <div v-else-if="warnings.length" class="kit-warnings">
      <UBadge v-for="warning in warnings" :key="warning.id" color="error" variant="soft" icon="i-lucide-triangle-alert">
        {{ warning.title }}: {{ $tx(warning.text) }}
      </UBadge>
    </div>
  </div>
</template>

<style>
.kit-warnings {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding-top: 8px;
}
</style>
