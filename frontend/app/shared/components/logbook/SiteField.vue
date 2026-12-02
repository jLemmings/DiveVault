<script>
import { normalizeName, sortNamedCollection } from "~/shared/utils/equipment-dive.js";
import { newestFirst, siteOf } from "~/shared/utils/logbook.js";
import { dayMonth } from "~/shared/utils/format.js";
import SuggestField from "./SuggestField.vue";
import SiteDialog from "./SiteDialog.vue";

export default {
  name: "SiteField",
  components: { SuggestField, SiteDialog },
  props: {
    modelValue: { type: String, default: "" },
    label: { type: String, required: true },
    placeholder: { type: String, default: "" },
    sites: { type: Array, default: () => [] },
    // Pass completed dives to offer the last few sites as one-tap answers.
    recentFrom: { type: Array, default: () => [] },
    createSite: { type: Function, required: true },
    searchLocation: { type: Function, required: true }
  },
  emits: ["update:modelValue"],
  data() {
    return { adding: false, added: "" };
  },
  computed: {
    options() {
      return sortNamedCollection(this.sites);
    },
    // The last few sites, each with the day it was last dived.
    recent() {
      const seen = new Map();
      for (const dive of newestFirst(this.recentFrom)) {
        const name = siteOf(dive);
        if (name && !seen.has(name)) seen.set(name, dayMonth(dive.started_at));
        if (seen.size === 3) break;
      }
      return [...seen].map(([name, last]) => ({ name, last }));
    },
    unsaved() {
      const name = normalizeName(this.modelValue);
      return Boolean(name) && !this.options.some((site) => normalizeName(site.name) === name);
    },
    showRow() {
      return Boolean(this.recent.length || this.unsaved || this.added);
    }
  },
  methods: {
    describe(site) {
      return [site.location, site.country].filter(Boolean).join(", ");
    },
    update(value) {
      this.added = "";
      this.$emit("update:modelValue", value);
    },
    saved(name) {
      this.adding = false;
      if (name !== this.modelValue) this.$emit("update:modelValue", name);
      this.added = name;
    }
  }
};
</script>

<template>
  <div>
    <suggest-field
      :model-value="modelValue"
      :label="label"
      :placeholder="placeholder"
      :options="options"
      :detail="describe"
      :need="!modelValue.trim()"
      @update:model-value="update"
    />
    <div v-if="showRow" class="row site-answers">
      <span v-if="recent.length" class="soft">{{ $tx("Dived recently:") }}</span>
      <UButton
        v-for="site in recent"
        :key="site.name"
        color="neutral"
        variant="outline"
        class="recent-site"
        :aria-label="$tx('{site}, last dived {date}', { site: site.name, date: site.last })"
        @click="update(site.name)"
      >
        <span class="site">{{ site.name }}</span>
        <span class="soft">{{ site.last }}</span>
      </UButton>
      <UButton v-if="unsaved" size="sm" variant="link" icon="i-lucide-plus" @click="adding = true">{{ $tx("Save as a new site") }}</UButton>
      <p v-if="added" role="status">{{ $tx("{site} added to your sites.", { site: added }) }}</p>
    </div>
    <site-dialog
      v-if="adding"
      :name="modelValue"
      :save="createSite"
      :search-location="searchLocation"
      @close="adding = false"
      @saved="saved"
    />
  </div>
</template>

<style>
.site-answers {
  gap: 8px 10px;
  padding-top: 10px;
}

.recent-site {
  gap: 8px;
  min-height: 40px;
}

.recent-site .site {
  font-size: 17px;
  font-weight: 700;
}

.recent-site .soft {
  font-size: 13px;
}
</style>
