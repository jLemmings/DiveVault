<script>
import ChartDialog from "~/shared/components/chart/ChartDialog.vue";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import { GEAR_DRAWING_OPTIONS } from "./gear-drawings.js";

function newId() {
  return `equipment-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

function draftOf(item) {
  const text = (key) => (item?.[key] === null || item?.[key] === undefined ? "" : String(item[key]));
  return {
    id: item ? item.id : newId(),
    name: text("name"),
    category: item ? text("category") || text("type") : "Regulator",
    icon: text("icon") || "scuba_diving",
    brand: text("brand"),
    model: text("model"),
    serial: text("serial"),
    vendor: text("vendor"),
    year_bought: text("year_bought"),
    warranty: text("warranty"),
    service_tag: text("service_tag"),
    last_service_date: text("last_service_date") || text("last_serviced_at").slice(0, 10),
    next_service_due: text("next_service_due").slice(0, 10),
    service_interval_months: item ? text("service_interval_months") : "12",
    max_dives_before_service: text("max_dives_before_service"),
    track_service: item?.track_service !== false,
    is_default: Boolean(item?.is_default || item?.is_standard)
  };
}

export default {
  name: "GearDialog",
  components: { ChartDialog, ChartNote },
  props: {
    item: { type: Object, default: null },
    saving: Boolean,
    error: { type: String, default: "" }
  },
  emits: ["close", "save", "remove"],
  data() {
    return { draft: draftOf(this.item), drawings: GEAR_DRAWING_OPTIONS };
  },
  methods: {
    submit() {
      const draft = { ...this.draft };
      for (const key of ["name", "category", "brand", "model", "serial", "vendor", "warranty", "service_tag"])
        draft[key] = draft[key].trim();
      if (!draft.name) draft.name = [draft.brand, draft.vendor, draft.model, draft.category].filter(Boolean).join(" ");
      this.$emit("save", {
        ...this.item,
        ...draft,
        type: draft.category,
        // "Usual kit" has two spellings in stored records, and both follow the tick.
        is_standard: draft.is_default,
        year_bought: Number.parseInt(draft.year_bought, 10) || null,
        service_interval_months: Number.parseInt(draft.service_interval_months, 10) || null,
        max_dives_before_service: Number.parseInt(draft.max_dives_before_service, 10) || null
      });
    }
  }
};
</script>

<template>
  <chart-dialog :title="item ? $tx('Edit gear') : $tx('Add gear')" :busy="saving" @close="$emit('close')">
    <form class="stack" @submit.prevent="submit">
      <div class="form">
        <UFormField :label="$tx('Name')"><UInput v-model="draft.name" /></UFormField>
        <UFormField :label="$tx('Kind')"><UInput v-model="draft.category" /></UFormField>
        <UFormField :label="$tx('Brand')"><UInput v-model="draft.brand" /></UFormField>
        <UFormField :label="$tx('Model')"><UInput v-model="draft.model" /></UFormField>
        <UFormField :label="$tx('Serial')"><UInput v-model="draft.serial" /></UFormField>
        <UFormField :label="$tx('Drawn as')">
          <USelect v-model="draft.icon" :items="drawings.map((option) => ({ label: $tx(option.label), value: option.icon }))" />
        </UFormField>
      </div>
      <h3 class="h3">{{ $tx("Service") }}</h3>
      <UCheckbox v-model="draft.track_service" :label="$tx('Track its service')" />
      <div v-if="draft.track_service" class="form">
        <UFormField :label="$tx('Last service')"><UInput v-model="draft.last_service_date" type="date" /></UFormField>
        <UFormField :label="$tx('Next service, if booked')"><UInput v-model="draft.next_service_due" type="date" /></UFormField>
        <UFormField :label="$tx('Every, months')"><UInput v-model="draft.service_interval_months" inputmode="numeric" /></UFormField>
        <UFormField :label="$tx('Every, dives')"><UInput v-model="draft.max_dives_before_service" inputmode="numeric" /></UFormField>
      </div>
      <h3 class="h3">{{ $tx("Where it came from") }}</h3>
      <div class="form">
        <UFormField :label="$tx('Bought from')"><UInput v-model="draft.vendor" /></UFormField>
        <UFormField :label="$tx('Year bought')"><UInput v-model="draft.year_bought" inputmode="numeric" /></UFormField>
        <UFormField :label="$tx('Warranty')"><UInput v-model="draft.warranty" /></UFormField>
        <UFormField :label="$tx('Tag')"><UInput v-model="draft.service_tag" /></UFormField>
      </div>
      <UCheckbox v-model="draft.is_default" :label="$tx('On every dive, as part of my usual kit')" />
      <chart-note :error="error" />
      <div class="row">
        <UButton type="submit" :loading="saving">{{ saving ? $tx("Saving…") : $tx("Save gear") }}</UButton>
        <UButton v-if="item" color="error" variant="ghost" icon="i-lucide-trash-2" :disabled="saving" @click="$emit('remove', item)">
          {{ $tx("Remove") }}
        </UButton>
      </div>
    </form>
  </chart-dialog>
</template>
