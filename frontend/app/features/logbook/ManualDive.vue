<script>
import { logbookRequirementFieldOptions, missingImportFields } from "~/shared/utils/core.js";
import { phoneScreen } from "~/shared/composables/phone-screen.js";
import { sendKeys } from "~/shared/utils/format.js";
import TideLine from "~/shared/components/chart/TideLine.vue";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import SiteField from "~/shared/components/logbook/SiteField.vue";
import DiveFields from "~/shared/components/logbook/DiveFields.vue";
import KitList from "~/shared/components/logbook/KitList.vue";

const TANK_SIZES = ["9", "12", "15"];
const WATER_ISSUE_FIELDS = new Set(["date", "time", "depth", "duration", "water", "pressure", "site"]);

function optionalNumber(value) {
  const text = String(value ?? "").trim();
  return text ? Number.parseFloat(text) : null;
}

// Laid out in the order it was dived: going in, at the bottom, coming up.
export default {
  name: "ManualDiveEntryView",
  components: { TideLine, ChartNote, SiteField, DiveFields, KitList },
  mixins: [phoneScreen],
  props: {
    draft: { type: Object, required: true },
    requiredFields: { type: Array, required: true },
    diveSites: { type: Array, required: true },
    buddies: { type: Array, required: true },
    guides: { type: Array, required: true },
    equipment: { type: Array, required: true },
    equipmentEnabled: Boolean,
    creating: Boolean,
    createDiveSite: { type: Function, required: true },
    searchLocation: { type: Function, required: true },
    error: { type: String, default: "" }
  },
  emits: ["change", "create", "cancel"],
  data() {
    return { tankSizes: TANK_SIZES, step: 1, attempted: false, keys: sendKeys() };
  },
  computed: {
    issues() {
      const { draft } = this;
      const issues = [];
      const add = (key, text) => issues.push({ key, text });
      const duration = Number.parseFloat(draft.durationMinutes);
      const depth = Number.parseFloat(draft.maxDepthM);
      const water = optionalNumber(draft.temperatureC);
      const begin = optionalNumber(draft.beginPressureBar);
      const end = optionalNumber(draft.endPressureBar);
      const badPressure = (value) => value !== null && !(value >= 0 && value <= 400);
      if (!draft.date) add("date", this.$tx("Enter the date."));
      if (!draft.time) add("time", this.$tx("Enter the start time."));
      if (!(duration > 0)) add("duration", this.$tx("Enter the minutes underwater."));
      if (!(depth >= 0)) add("depth", this.$tx("Enter the max depth."));
      if (water !== null && !Number.isFinite(water)) add("water", this.$tx("Enter the water temperature as a number."));
      if (badPressure(begin) || badPressure(end)) add("pressure", this.$tx("Pressures must be between 0 and 400 bar."));
      else if (begin !== null && end !== null && end > begin) add("pressure", this.$tx("Pressure out can't be higher than pressure in."));
      const logbook = {
        site: draft.site,
        buddy: draft.buddy,
        guide: draft.guide,
        weather_description: draft.weatherDescription,
        visibility: draft.visibility,
        wetsuit_description: draft.wetsuitDescription,
        weight_description: draft.weightDescription,
        notes: draft.notes
      };
      for (const field of missingImportFields(logbook, this.requiredFields)) {
        const option = logbookRequirementFieldOptions.find((entry) => entry.key === field.key) || field;
        add(field.key, this.$tx("{field} is required.", { field: this.$tx(option.label) }));
      }
      return issues;
    },
    // The first phone screen is the dive itself; people and notes come after.
    stepIssues() {
      return this.isPhone && this.step === 1 ? this.issues.filter((issue) => WATER_ISSUE_FIELDS.has(issue.key)) : this.issues;
    },
    startedAt() {
      return this.draft.date ? `${this.draft.date}T${this.draft.time || "00:00"}` : "";
    },
    notesNeeded() {
      return this.requiredFields.includes("notes") && !this.draft.notes.trim();
    }
  },
  methods: {
    change(key, value) {
      this.$emit("change", key, value);
    },
    submit() {
      this.attempted = true;
      if (this.stepIssues.length || this.creating) return;
      if (this.isPhone && this.step === 1) {
        this.step = 2;
        this.attempted = false;
        window.scrollTo(0, 0);
        return;
      }
      this.$emit("create");
    }
  }
};
</script>

<template>
  <form
    class="page manual"
    :class="`step-${step}`"
    novalidate
    @submit.prevent="submit"
    @keydown.enter.ctrl.exact.prevent="submit"
    @keydown.enter.meta.exact.prevent="submit"
  >
    <header class="land spread phone-only">
      <h1 class="h1">{{ $tx("Log a dive") }}</h1>
      <UButton variant="link" @click="$emit('cancel')">{{ $tx("Cancel") }}</UButton>
    </header>
    <div class="topside manual-top">
      <div class="desk-only manual-title">
        <div>
          <h1 class="h1">{{ $tx("Log a dive") }}</h1>
          <p class="soft big">{{ $tx("Fill it in the way you dived it: in, down, and up.") }}</p>
        </div>
      </div>
      <site-field
        v-if="!isPhone || step === 1"
        class="manual-site"
        :model-value="draft.site"
        :label="$tx('Dive site, required')"
        :placeholder="isPhone ? $tx('Choose or type a site') : $tx('Choose a saved site or type a new one')"
        :sites="diveSites"
        :create-site="createDiveSite"
        :search-location="searchLocation"
        @update:model-value="change('site', $event)"
      />
      <div class="manual-when">
        <UFormField :label="$tx('Date')"
          ><UInput type="date" :model-value="draft.date" @update:model-value="change('date', $event)"
        /></UFormField>
        <UFormField :label="$tx('Start time')"
          ><UInput type="time" :model-value="draft.time" @update:model-value="change('time', $event)"
        /></UFormField>
      </div>
      <UButton variant="link" v-if="isPhone && step === 2" @click="step = 1">{{ $tx("Back to the dive") }}</UButton>
    </div>
    <tide-line />
    <chart-note :error="error" />

    <div class="descent">
      <svg class="descent-water" viewBox="0 0 1280 380" preserveAspectRatio="none" aria-hidden="true">
        <rect class="b1" width="1280" height="64" />
        <rect class="b2" y="64" width="1280" height="150" />
        <rect class="b3" y="214" width="1280" height="166" />
        <path class="trace now dash" vector-effect="non-scaling-stroke" d="M290 0C310 170 380 278 486 286M794 286C900 278 970 170 990 0" />
      </svg>
      <fieldset class="leg leg-in">
        <legend class="h2">{{ $tx("Going in") }}</legend>
        <div class="leg-fields">
          <UFormField :label="isPhone ? $tx('Tank, litres') : $tx('Tank size, litres')">
            <USelect
              :model-value="draft.tankVolumeL === '' ? 'none' : String(draft.tankVolumeL)"
              :items="[
                { value: 'none', label: $tx('Not noted') },
                ...tankSizes.map((size) => ({ value: String(size), label: String(size) }))
              ]"
              @update:model-value="change('tankVolumeL', $event === 'none' ? '' : $event)"
            />
          </UFormField>
          <UFormField :label="isPhone ? $tx('Pressure, bar') : $tx('Pressure in, bar')"
            ><UInput
              type="number"
              min="0"
              max="400"
              :model-value="draft.beginPressureBar"
              @update:model-value="change('beginPressureBar', $event)"
          /></UFormField>
        </div>
      </fieldset>
      <fieldset class="leg leg-bottom">
        <legend class="h2">{{ $tx("At the bottom") }}</legend>
        <div class="leg-fields">
          <UFormField :label="isPhone ? $tx('Max depth, m') : $tx('Max depth, metres')"
            ><UInput type="number" min="0" step="0.1" :model-value="draft.maxDepthM" @update:model-value="change('maxDepthM', $event)"
          /></UFormField>
          <UFormField :label="$tx('Water, °C')"
            ><UInput type="number" step="any" :model-value="draft.temperatureC" @update:model-value="change('temperatureC', $event)"
          /></UFormField>
        </div>
      </fieldset>
      <fieldset class="leg leg-up">
        <legend class="h2">{{ $tx("Coming up") }}</legend>
        <div class="leg-fields">
          <UFormField :label="isPhone ? $tx('Minutes') : $tx('Time underwater, minutes')"
            ><UInput
              type="number"
              min="1"
              step="any"
              :model-value="draft.durationMinutes"
              @update:model-value="change('durationMinutes', $event)"
          /></UFormField>
          <UFormField :label="isPhone ? $tx('Pressure, bar') : $tx('Pressure out, bar')"
            ><UInput
              type="number"
              min="0"
              max="400"
              :model-value="draft.endPressureBar"
              @update:model-value="change('endPressureBar', $event)"
          /></UFormField>
        </div>
      </fieldset>
    </div>

    <div class="cols pad manual-words">
      <section class="main stack card manual-about">
        <h2 class="h2">{{ $tx("About the dive") }}</h2>
        <dive-fields :draft="draft" manual :required="requiredFields" :buddies="buddies" :guides="guides" @change="change" />
        <UFormField class="field" :class="{ need: notesNeeded }" :label="notesNeeded ? $tx('Notes, required') : $tx('Notes')"
          ><UTextarea
            rows="3"
            :model-value="draft.notes"
            :placeholder="$tx('What did you see?')"
            @update:model-value="change('notes', $event)"
        /></UFormField>
      </section>
      <section v-if="equipmentEnabled && (!isPhone || step === 2)" class="side stack card manual-end">
        <h2 class="h2">{{ $tx("Your usual kit") }}</h2>
        <kit-list :equipment="equipment" :selected="draft.equipment_ids" :date="startedAt" @change="change('equipment_ids', $event)" />
      </section>
    </div>

    <div class="pad stack manual-actions">
      <ul v-if="attempted && stepIssues.length" class="warn" role="alert">
        <li v-for="issue in stepIssues" :key="issue.text">{{ issue.text }}</li>
      </ul>
      <div class="row">
        <UButton type="submit" size="lg" :disabled="creating">
          <template v-if="creating">{{ $tx("Saving…") }}</template>
          <template v-else-if="isPhone && step === 1">{{ $tx("Next: people and notes") }}</template>
          <template v-else>{{ $tx("Add to logbook") }}</template>
        </UButton>
        <UButton color="neutral" variant="ghost" size="lg" @click="$emit('cancel')" class="desk-only">{{ $tx("Cancel") }}</UButton>
        <span class="soft small desk-only" aria-hidden="true">{{ $tx("{keys} saves", { keys }) }}</span>
      </div>
    </div>
  </form>
</template>

<style>
.manual-top {
  align-items: flex-start;
}

.manual-title {
  flex: 1 1 320px;
}

.manual-site {
  flex: 1 1 280px;
  max-width: 440px;
}

.manual-when {
  display: grid;
  grid-template-columns: minmax(0, 160px) minmax(0, 132px);
  gap: 14px 24px;
}

.descent {
  position: relative;
  display: flex;
  flex: none;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px 24px;
  min-height: 300px;
  margin: 0 var(--gutter);
  padding: 24px;
  overflow: hidden;
  border-radius: var(--dv-radius-water);
}

.app .descent-water {
  position: absolute;
  inset: 0;
  width: 100%;
  max-width: none;
  height: 100%;
}

.leg {
  position: relative;
  flex: 0 1 240px;
  padding: 12px 16px 16px;
  border: 1px solid var(--line);
  border-radius: var(--dv-radius-lg);
  background: var(--w-panel);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
}

.leg legend {
  float: left;
  width: 100%;
  padding: 0 0 10px;
  font-size: 20px;
}

.leg-fields {
  display: grid;
  clear: both;
  gap: 14px 18px;
}

.leg-bottom {
  flex-basis: 300px;
  margin-top: 96px !important;
}

.leg-bottom .leg-fields {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: end;
}

.manual-words {
  align-items: start;
  gap: 20px;
}

.manual-end {
  flex-basis: 260px;
}

.manual-actions {
  padding-top: 0;
  padding-bottom: 40px;
}

.manual-actions > .row {
  gap: 10px 14px;
}

@media (max-width: 1000px) {
  .descent-water path {
    display: none;
  }
}

@media (max-width: 700px) {
  .manual-site {
    flex: none;
    max-width: none;
  }

  .manual-top {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    padding-top: 6px;
    padding-bottom: 6px;
  }

  .manual-when {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px 18px;
  }

  .descent {
    display: block;
    min-height: 0;
    padding: 0;
  }

  .descent-water {
    display: none;
  }

  .leg {
    display: flow-root;
    width: 100%;
    margin-top: 0 !important;
    padding: 16px var(--gutter) 18px !important;
    border: 0;
    border-radius: 0;
    box-shadow: none;
    backdrop-filter: none;
    -webkit-backdrop-filter: none;
  }

  .leg legend {
    float: left;
    width: 100%;
    padding-bottom: 6px;
    font-size: 19px;
    font-weight: 700;
  }

  .leg-fields {
    clear: both;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: end;
  }

  .leg-in {
    background: var(--shoal);
  }

  .leg-bottom {
    background: var(--mid);
  }

  .leg-up {
    background: var(--shelf);
  }

  .step-1 .manual-about,
  .step-2 .descent,
  .step-2 .manual-when {
    display: none;
  }

  .step-1 .manual-words {
    display: none;
  }

  /* On a phone the next step, or saving, stays in reach at the foot of the screen. */
  .manual-actions {
    position: sticky;
    z-index: 5;
    bottom: 0;
    margin-top: auto;
    padding-top: 12px;
    padding-bottom: calc(12px + env(safe-area-inset-bottom));
    border-top: 1px solid var(--line);
    background: var(--deep);
  }

  .manual-actions [data-slot="base"][type="submit"] {
    flex: 1;
    justify-content: center;
  }
}
</style>
