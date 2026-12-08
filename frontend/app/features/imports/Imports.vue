<script>
import { importDraftSeed, isNightDive, missingImportFields, parseDate, pressureRange } from "~/shared/utils/core.js";
import { sortNamedCollection } from "~/shared/utils/equipment-dive.js";
import { clockTime, dayMonth, degrees, formatNumber, metres, minutes, sendKeys, weekdayDate } from "~/shared/utils/format.js";
import { maxDepthOf, recorderOf, siteOf, waterTemperature } from "~/shared/utils/logbook.js";
import { PATHS, divePath, importPath } from "~/routing/routes.js";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import DepthProfile from "~/shared/components/chart/DepthProfile.vue";
import ProfileThumb from "~/shared/components/chart/ProfileThumb.vue";
import SuggestField from "~/shared/components/logbook/SuggestField.vue";
import SiteField from "~/shared/components/logbook/SiteField.vue";
import DiveFields from "~/shared/components/logbook/DiveFields.vue";
import KitField from "~/shared/components/logbook/KitField.vue";

// A queue beside the dive being finished.
export default {
  name: "DiveImportQueueView",
  components: { ChartNote, DepthProfile, ProfileThumb, SuggestField, SiteField, DiveFields, KitField },
  props: {
    queue: { type: Array, required: true },
    dives: { type: Array, required: true },
    selectedId: { type: String, default: "" },
    draftFor: { type: Function, required: true },
    requiredFields: { type: Array, required: true },
    diveSites: { type: Array, required: true },
    buddies: { type: Array, required: true },
    guides: { type: Array, required: true },
    equipment: { type: Array, required: true },
    defaultEquipmentIds: { type: Array, required: true },
    equipmentEnabled: Boolean,
    saving: Boolean,
    createDiveSite: { type: Function, required: true },
    searchLocation: { type: Function, required: true },
    status: { type: String, default: "" },
    error: { type: String, default: "" }
  },
  emits: ["change", "save", "delete", "apply-people", "refresh"],
  data() {
    return { paths: PATHS, sharedBuddy: "", sharedGuide: "", keys: sendKeys() };
  },
  computed: {
    picked() {
      return this.queue.find((dive) => String(dive.id) === this.selectedId) || null;
    },
    dive() {
      return this.picked || this.queue[0] || null;
    },
    draft() {
      return this.draftFor(this.dive);
    },
    notesNeeded() {
      return this.requiredFields.includes("notes") && !this.draft.notes.trim();
    },
    siteIsTheOnlyNeed() {
      return this.requiredFields.every((field) => field === "site");
    },
    // The open dive's readings, as on the dive page.
    readings() {
      const { begin, end } = pressureRange(this.dive);
      const readings = [
        { key: "depth", value: metres(maxDepthOf(this.dive)), label: "deepest" },
        { key: "time", value: minutes(this.dive.duration_seconds), label: "underwater" }
      ];
      const water = waterTemperature(this.dive);
      if (water !== null) readings.push({ key: "water", value: degrees(water), label: "water" });
      if (typeof begin === "number" && typeof end === "number") {
        readings.push({ key: "used", value: `${formatNumber(begin - end)} bar`, label: "used" });
      }
      return readings;
    },
    source() {
      const parts = [];
      if (recorderOf(this.dive)) parts.push(recorderOf(this.dive));
      if (isNightDive(this.dive)) parts.push(this.$tx("night dive"));
      return parts.join(", ");
    },
    readyCount() {
      return this.queue.filter((dive) => !missingImportFields(this.draftFor(dive), this.requiredFields).length).length;
    },
    position() {
      return this.queue.indexOf(this.dive) + 1;
    },
    // When nothing waits: the dives that came in most recently, so the page still shows what it did.
    recent() {
      return [...this.dives]
        .filter((dive) => dive.imported_at)
        .sort((left, right) => (parseDate(right.imported_at)?.getTime() || 0) - (parseDate(left.imported_at)?.getTime() || 0))
        .slice(0, 5);
    },
    buddyOptions() {
      return sortNamedCollection(this.buddies);
    },
    guideOptions() {
      return sortNamedCollection(this.guides);
    }
  },
  methods: {
    importPath,
    divePath,
    dayMonth,
    maxDepthOf,
    metres,
    minutes,
    siteOf,
    arrivedOn(dive) {
      return this.$tx("Added {date}", { date: dayMonth(dive.imported_at) });
    },
    heading(dive) {
      return weekdayDate(dive.started_at);
    },
    time(dive) {
      return clockTime(dive.started_at);
    },
    line(dive) {
      return [clockTime(dive.started_at), metres(maxDepthOf(dive)), minutes(dive.duration_seconds)].join(", ");
    },
    state(dive) {
      const saved = importDraftSeed(dive);
      const missing = missingImportFields(this.draftFor(dive), this.requiredFields);
      const started = ["buddy", "guide", "notes", "weather_description"].some((key) => saved[key].trim());
      if (!missing.length) return { text: this.$tx("Ready for the logbook"), urgent: false, tone: "act" };
      if (missing[0].key === "site") {
        return {
          text: started ? this.$tx("Draft saved, needs a dive site") : this.$tx("Needs a dive site"),
          urgent: !started,
          tone: started ? "soft" : "warn"
        };
      }
      return {
        text: this.$tx("Needs: {fields}", { fields: missing.map((field) => this.$tx(field.label)).join(", ") }),
        urgent: true,
        tone: "warn"
      };
    },
    change(key, value) {
      this.$emit("change", this.dive.id, key, value);
    }
  }
};
</script>

<template>
  <section class="page imports" :class="{ picked, caught: !dive }">
    <!-- Nothing waiting: say so plainly, show what came in last, and offer the two ways dives arrive. -->
    <template v-if="!dive">
      <div class="topside">
        <div>
          <h1 class="h1">{{ $tx("Every dive has surfaced") }}</h1>
          <p class="soft big">{{ $tx("Nothing is waiting to be finished. New dives from your computer or a file land here first.") }}</p>
        </div>
        <UButton :to="paths.logbook" icon="i-lucide-book-open" size="lg">{{ $tx("Open the logbook") }}</UButton>
      </div>
      <chart-note :status="status" :error="error" />
      <div class="pad caught-up grid grid-cols-[minmax(0,1.4fr)_minmax(300px,1fr)] items-start gap-x-10 gap-y-6 max-[1024px]:grid-cols-1">
        <section class="flex flex-col gap-4" :aria-labelledby="recent.length ? 'recent-heading' : undefined">
          <template v-if="recent.length">
            <h2 id="recent-heading" class="h2">{{ $tx("Recently added") }}</h2>
            <ul class="flex flex-col border-t border-(--line)">
              <li v-for="entry in recent" :key="entry.id">
                <ULink raw class="arrival" :to="divePath(entry.id)">
                  <profile-thumb class="h-[67px] w-[88px]" :dive="entry" />
                  <span class="grow flex flex-col gap-0.5">
                    <span class="site text-[18px]">{{ siteOf(entry) || $tx("No site") }}</span>
                    <span class="soft"
                      >{{ dayMonth(entry.started_at) }}, {{ metres(maxDepthOf(entry)) }}, {{ minutes(entry.duration_seconds) }}</span
                    >
                  </span>
                  <span class="soft small flex-none max-[700px]:hidden">{{ arrivedOn(entry) }}</span>
                </ULink>
              </li>
            </ul>
          </template>
          <div v-else class="drawing caught-water">
            <p class="h2">{{ $tx("No dives have come in yet.") }}</p>
            <p class="soft">{{ $tx("Import a file or connect Dive Sync, and the dives appear here to be finished.") }}</p>
          </div>
        </section>
        <section class="flex flex-col gap-4" aria-labelledby="sources-heading">
          <h2 id="sources-heading" class="h2">{{ $tx("Bring in more dives") }}</h2>
          <div class="card grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2">
            <UIcon name="i-lucide-file-spreadsheet" class="row-span-2 size-[26px] text-(--act)" aria-hidden="true" />
            <div class="col-start-2">
              <h3 class="h3">{{ $tx("From a file") }}</h3>
              <p class="soft">{{ $tx("CSV, or Subsurface as XML, SSRF, gzip or ZIP. You see a preview before anything is saved.") }}</p>
            </div>
            <UButton class="col-start-2 mt-2 self-start justify-self-start" :to="paths.importFile" icon="i-lucide-upload">{{
              $tx("Import a file")
            }}</UButton>
          </div>
          <div class="card grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2">
            <UIcon name="i-lucide-monitor" class="row-span-2 size-[26px] text-(--act)" aria-hidden="true" />
            <div class="col-start-2">
              <h3 class="h3">{{ $tx("From your dive computer") }}</h3>
              <p class="soft">{{ $tx("Windows Dive Sync reads your computer and sends new dives here on its own.") }}</p>
            </div>
            <UButton
              class="col-start-2 mt-2 self-start justify-self-start"
              color="neutral"
              variant="outline"
              icon="i-lucide-refresh-cw"
              @click="$emit('refresh')"
            >
              {{ $tx("Check for new dives") }}
            </UButton>
          </div>
        </section>
      </div>
    </template>

    <template v-else>
      <div class="topside">
        <div>
          <h1 class="h1">{{ $tn(queue.length, "{count} dive waiting to surface", "{count} dives waiting to surface") }}</h1>
          <p class="soft big">
            <template v-if="siteIsTheOnlyNeed">{{ $tx("Name the site and each one moves into your logbook") }}</template>
            <template v-else>{{ $tx("Fill in what's required and each one moves into your logbook") }}</template>
          </p>
        </div>
        <div class="row">
          <UButton color="neutral" variant="ghost" @click="$emit('refresh')" icon="i-lucide-refresh-cw">{{
            $tx("Check for new dives")
          }}</UButton>
          <UButton color="neutral" variant="outline" :to="paths.importFile" icon="i-lucide-upload">{{ $tx("Import a file") }}</UButton>
        </div>
      </div>
      <chart-note :status="status" :error="error" />

      <div class="cols fill items-start gap-x-8 gap-y-6 px-(--gutter) pb-10 max-[700px]:pb-6">
        <aside class="side stack import-queue">
          <div class="flex flex-col gap-2">
            <p class="soft">
              {{ $tx("{ready} of {count} ready for the logbook", { ready: readyCount, count: queue.length }) }}
            </p>
            <UProgress :model-value="readyCount" :max="queue.length" size="sm" :aria-label="$tx('Ready for the logbook')" />
          </div>
          <ul class="flex flex-col gap-1">
            <li v-for="entry in queue" :key="entry.id">
              <ULink raw class="queue-dive" :to="importPath(entry.id)" :aria-current="entry === dive ? 'true' : undefined">
                <profile-thumb class="h-[55px] w-[72px]" :dive="entry" :now="entry === dive" />
                <span class="grow flex flex-col items-start gap-0.5">
                  <span class="text-[15px] font-[560]">{{ heading(entry) }}</span>
                  <span class="soft small">{{ line(entry) }}</span>
                  <span class="small mt-0.5" :class="state(entry).tone">{{ state(entry).text }}</span>
                </span>
              </ULink>
            </li>
          </ul>
          <form
            v-if="queue.length > 1"
            class="card stack same-people"
            @submit.prevent="$emit('apply-people', { buddy: sharedBuddy, guide: sharedGuide })"
          >
            <h2 class="h3">
              {{ queue.length === 3 ? $tx("Same people on all three?") : $tx("Same people on all {count}?", { count: queue.length }) }}
            </h2>
            <div class="form pair">
              <suggest-field v-model="sharedBuddy" :label="$tx('Buddy')" :options="buddyOptions" />
              <suggest-field v-model="sharedGuide" :label="$tx('Guide')" :options="guideOptions" />
            </div>
            <UButton
              class="self-stretch"
              color="neutral"
              variant="outline"
              type="submit"
              :disabled="saving || !(sharedBuddy.trim() || sharedGuide.trim())"
            >
              {{ $tx("Use for all {count} dives", { count: queue.length }) }}
            </UButton>
          </form>
        </aside>

        <section class="main stack import-dive">
          <UButton variant="link" :to="paths.imports" icon="i-lucide-chevron-left" class="import-back">{{ $tx("All imports") }}</UButton>
          <header class="flex flex-wrap items-end justify-between gap-x-7 gap-y-3">
            <div>
              <p class="soft small">{{ $tx("Dive {position} of {count}", { position, count: queue.length }) }}</p>
              <h2 class="h2 import-title">{{ heading(dive) }}, {{ time(dive) }}</h2>
              <p v-if="source" class="soft">{{ source }}</p>
            </div>
            <div class="readings">
              <p v-for="reading in readings" :key="reading.key">
                <strong>{{ reading.value }}</strong><span>{{ $tx(reading.label) }}</span>
              </p>
            </div>
          </header>
          <depth-profile :key="dive.id" :dive="dive" compact />
          <form
            class="stack card import-form"
            @submit.prevent="$emit('save', dive.id, true)"
            @keydown.enter.ctrl.exact.prevent="!saving && $emit('save', dive.id, true)"
            @keydown.enter.meta.exact.prevent="!saving && $emit('save', dive.id, true)"
          >
            <site-field
              :key="`site-${dive.id}`"
              :model-value="draft.site"
              :label="$tx('Where was it? Required')"
              :placeholder="$tx('Start typing a site')"
              :sites="diveSites"
              :recent-from="dives"
              :create-site="createDiveSite"
              :search-location="searchLocation"
              @update:model-value="change('site', $event)"
            />
            <dive-fields :draft="draft" :required="requiredFields" :buddies="buddies" :guides="guides" @change="change">
              <template #after>
                <kit-field
                  v-if="equipmentEnabled"
                  :key="`kit-${dive.id}`"
                  class="col-span-2 min-w-0"
                  :equipment="equipment"
                  :selected="draft.equipment_ids"
                  :usual="defaultEquipmentIds"
                  :date="dive.started_at || ''"
                  @change="change('equipment_ids', $event)"
                />
              </template>
            </dive-fields>
            <UFormField class="field" :class="{ need: notesNeeded }" :label="notesNeeded ? $tx('Notes, required') : $tx('Notes')"
              ><UTextarea :rows="2" autoresize :model-value="draft.notes" @update:model-value="change('notes', $event)"
            /></UFormField>
            <div class="flex flex-wrap items-center gap-x-4 gap-y-3 pt-1">
              <UButton type="submit" size="lg" :disabled="saving">
                <template v-if="saving">{{ $tx("Saving…") }}</template>
                <template v-else-if="queue.length > 1">{{ $tx("Add to logbook, open next") }}</template>
                <template v-else>{{ $tx("Add to logbook") }}</template>
              </UButton>
              <UButton color="neutral" variant="outline" size="lg" :disabled="saving" @click="$emit('save', dive.id, false)">
                {{ $tx("Save draft") }}
              </UButton>
              <span class="soft small desk-only save-keys" aria-hidden="true"
                ><UKbd v-for="key in keys.split(/[+ ]/)" :key="key" :value="key" size="sm" />{{ $tx("saves") }}</span
              >
              <UButton
                class="ml-auto max-[700px]:ml-0"
                color="error"
                variant="ghost"
                :disabled="saving"
                @click="$emit('delete', dive.id)"
                icon="i-lucide-trash-2"
                >{{ $tx("Delete this import") }}
              </UButton>
            </div>
          </form>
        </section>
      </div>
    </template>
  </section>
</template>

<style scoped>
/* All caught up: what arrived last on the left, the ways in on the right. */
.caught-up {
  padding-top: 8px;
}

.arrival {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 12px 8px;
  border-bottom: 1px solid var(--line);
  border-radius: var(--dv-radius-sm);
  transition: background-color 120ms var(--ease);
}

.arrival:hover {
  background: var(--hover);
}

.caught-water {
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  gap: 8px;
  min-height: 260px;
  margin: 0;
  padding: 28px;
}

/* Something waiting: the queue down the left, the open dive and its form on the right. */
.import-queue {
  position: sticky;
  top: 84px;
  flex: 0 1 340px;
}

.queue-dive {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 8px;
  border: 1px solid transparent;
  border-radius: var(--dv-radius);
  transition:
    background-color 120ms var(--ease),
    border-color 120ms var(--ease);
}

.queue-dive:hover {
  background: var(--hover);
}

.queue-dive[aria-current] {
  border-color: var(--line);
  background: var(--surface);
  box-shadow: var(--dv-shadow-sm);
}

.same-people {
  gap: 12px;
  padding: 16px;
}

.import-dive {
  flex: 1 1 560px;
}

.import-dive :deep(.drawing) {
  margin: 0;
}

.import-title {
  font-size: 26px;
}

.import-back {
  display: none;
}

/* On a phone the queue and the open dive are two screens: picking a dive swaps one for the other. */
@media (max-width: 700px) {
  .import-queue {
    position: static;
    flex-basis: 100%;
  }

  .imports:not(.picked) .import-dive,
  .imports.picked .import-queue,
  .imports.picked > .topside {
    display: none;
  }

  .imports.picked .import-back {
    display: flex;
    align-self: flex-start;
    margin-left: -10px;
  }
}
</style>
