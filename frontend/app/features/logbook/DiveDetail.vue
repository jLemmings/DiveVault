<script>
import { averageDepthValue, diveSequenceNumber, importDraftSeed, isManualDive, pressureRange, primaryTank } from "~/shared/utils/core.js";
import { diveCoordinates, normalizeSiteName, savedSiteCoordinates } from "~/shared/utils/dive-map.js";
import { equipmentTitle, serviceWarning } from "~/shared/utils/equipment-dive.js";
import { bar, clockTime, dayMonthLong, degrees, formatNumber, metres, minutes, position, weekdayDate } from "~/shared/utils/format.js";
import { airUseOf, barUsed, gasOf, maxDepthOf, newestFirst, recorderOf, siteOf, waterTemperature } from "~/shared/utils/logbook.js";
import { PATHS, diveEditPath, divePath } from "~/routing/routes.js";
import TideLine from "~/shared/components/chart/TideLine.vue";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import DepthProfile from "~/shared/components/chart/DepthProfile.vue";

// Computer dive-mode codes other than open circuit.
const DIVE_MODES = { 1: "Freedive", 2: "Gauge", 3: "CCR", 4: "SCR" };
const WEATHER_WORDS = {
  sun: "Sunny",
  sunny: "Sunny",
  clouds: "Cloudy",
  cloudy: "Cloudy",
  rain: "Rain",
  rainy: "Rain",
  wind: "Windy",
  windy: "Windy"
};

export default {
  name: "DiveDetailView",
  components: { TideLine, ChartNote, DepthProfile },
  props: {
    dive: { type: Object, required: true },
    allDives: { type: Array, default: () => [] },
    diveSites: { type: Array, default: () => [] },
    equipment: { type: Array, default: () => [] },
    deleting: Boolean,
    publicView: Boolean,
    status: { type: String, default: "" },
    error: { type: String, default: "" }
  },
  emits: ["delete", "close", "open"],
  data() {
    return { paths: PATHS };
  },
  computed: {
    draft() {
      return importDraftSeed(this.dive);
    },
    title() {
      return siteOf(this.dive) || this.$tx("No site");
    },
    number() {
      return diveSequenceNumber(this.dive, this.allDives) || "";
    },
    subtitle() {
      const base = { number: this.number, date: weekdayDate(this.dive.started_at, { year: true }), time: clockTime(this.dive.started_at) };
      if (isManualDive(this.dive)) return this.$tx("Dive {number}, {date} at {time}, logged by hand", base);
      const recorder = recorderOf(this.dive);
      if (!recorder) return this.$tx("Dive {number}, {date} at {time}", base);
      return /^[AEIO]/i.test(recorder)
        ? this.$tx("Dive {number}, {date} at {time}, from an {recorder}", { ...base, recorder })
        : this.$tx("Dive {number}, {date} at {time}, from a {recorder}", { ...base, recorder });
    },
    shortSubtitle() {
      return this.$tx("Dive {number}, {date} at {time}", {
        number: this.number,
        date: dayMonthLong(this.dive.started_at),
        time: clockTime(this.dive.started_at)
      });
    },
    readings() {
      const average = averageDepthValue(this.dive);
      const water = waterTemperature(this.dive);
      const readings = [{ value: metres(maxDepthOf(this.dive)), label: "deepest" }];
      if (average !== null) readings.push({ value: metres(average), label: "average" });
      readings.push({ value: minutes(this.dive.duration_seconds), label: "underwater" });
      if (water !== null) readings.push({ value: degrees(water), label: "water" });
      return readings;
    },
    // Three on a phone: the depth always, then time, then water or, without a reading, what the tank gave.
    phoneReadings() {
      const readings = this.readings.filter((reading) => ["deepest", "underwater", "water"].includes(reading.label));
      const used = barUsed(this.dive);
      if (readings.length < 3 && used !== null) readings.push({ value: bar(used), label: "used" });
      return readings;
    },
    // Oldest first, so the left arrow goes back in time and the right one forward, as on the logbook chart.
    timeline() {
      return newestFirst(this.allDives).reverse();
    },
    place() {
      return this.timeline.findIndex((entry) => String(entry.id) === String(this.dive.id));
    },
    older() {
      return this.place > 0 ? this.timeline[this.place - 1] : null;
    },
    newer() {
      return this.place >= 0 && this.place < this.timeline.length - 1 ? this.timeline[this.place + 1] : null;
    },
    moreActions() {
      return [
        [
          {
            label: this.$tx("Delete dive"),
            icon: "i-lucide-trash-2",
            color: "error",
            disabled: this.deleting,
            onSelect: () => this.$emit("delete")
          }
        ]
      ];
    },
    sitePath() {
      const name = siteOf(this.dive);
      return name ? { path: PATHS.sites, query: { site: name } } : PATHS.sites;
    },
    weather() {
      const value = this.draft.weather_description.trim();
      const known = WEATHER_WORDS[value.toLowerCase()];
      return known ? this.$tx(known) : value;
    },
    coordinates() {
      const name = normalizeSiteName(siteOf(this.dive));
      const saved = name ? this.diveSites.find((site) => normalizeSiteName(site?.name) === name) : null;
      return savedSiteCoordinates(saved) || diveCoordinates(this.dive);
    },
    locationLabel() {
      return position(this.coordinates);
    },
    logbookLines() {
      const { buddy, guide, visibility, wetsuit_description: suit, weight_description: weights } = this.draft;
      return [
        { label: "Buddy", value: buddy },
        { label: "Guide", value: guide },
        { label: "Weather", value: this.weather },
        { label: "Visibility", value: visibility },
        { label: "Suit", value: suit },
        { label: "Weights", value: weights }
      ].filter((line) => line.value.trim());
    },
    gasLines() {
      const lines = [];
      const gas = gasOf(this.dive);
      const tank = primaryTank(this.dive);
      const { begin, end } = pressureRange(this.dive);
      const rate = airUseOf(this.dive);
      const mode = isManualDive(this.dive) ? "" : DIVE_MODES[this.dive.fields?.dive_mode_code];
      if (mode) lines.push({ key: "mode", label: "Mode", value: this.$tx(mode) });
      if (gas) lines.push({ key: "gas", label: "Gas", value: `${this.$tx(gas.name)}${gas.mix}` });
      if (tank?.volume > 0)
        lines.push({ key: "tank", label: "Tank", value: `${formatNumber(tank.volume, Number.isInteger(tank.volume) ? 0 : 1)} L` });
      if (typeof begin === "number" && typeof end === "number") {
        lines.push({
          key: "pressure",
          label: "Pressure",
          value: this.$tx("{from} to {to} bar", { from: formatNumber(begin), to: formatNumber(end) })
        });
      }
      if (rate !== null) lines.push({ key: "air", label: "Air use", value: `${formatNumber(rate, 1)} L/min SAC` });
      return lines;
    },
    gearLines() {
      if (this.publicView) return [];
      const byId = new Map(this.equipment.map((item) => [String(item.id), item]));
      const used = this.draft.equipment_ids.map((id) => byId.get(id)).filter(Boolean);
      // Backups from older versions can carry a snapshot instead of ids.
      const items = used.length ? used : this.draft.equipment_snapshot;
      return items.map((item, index) => ({
        key: item.id || index,
        label: item.category || item.type || "Gear",
        value: equipmentTitle(item),
        warning: used.length ? serviceWarning(item, this.dive.started_at) : ""
      }));
    }
  },
  mounted() {
    window.addEventListener("keydown", this.stepByKey);
  },
  beforeUnmount() {
    window.removeEventListener("keydown", this.stepByKey);
  },
  methods: {
    editPath() {
      return diveEditPath(this.dive.id);
    },
    stepPath(dive) {
      return this.publicView ? undefined : divePath(dive.id);
    },
    step(dive) {
      if (!dive) return;
      if (this.publicView) this.$emit("open", dive.id);
      else this.$router.push(divePath(dive.id));
    },
    // The arrow keys page through the logbook, unless they're busy in a field, the profile or a dialog.
    stepByKey(event) {
      if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      if (!["ArrowLeft", "ArrowRight"].includes(event.key)) return;
      const target = event.target;
      if (target?.closest?.("input, textarea, select, [contenteditable], [role=slider], [role=dialog], [role=alertdialog], [role=menu]"))
        return;
      if (document.querySelector("[role=dialog], [role=alertdialog]")) return;
      const dive = event.key === "ArrowLeft" ? this.older : this.newer;
      if (!dive) return;
      event.preventDefault();
      this.step(dive);
    }
  }
};
</script>

<template>
  <article class="page dive">
    <header v-if="!publicView" class="land spread phone-only">
      <UButton color="neutral" variant="ghost" icon="i-lucide-chevron-left" :to="paths.logbook">{{ $tx("Logbook") }}</UButton>
      <span class="row dive-phone-tools">
        <UButton color="neutral" variant="ghost" icon="i-lucide-pencil" :to="editPath()">{{ $tx("Edit") }}</UButton>
        <UDropdownMenu :items="moreActions" :content="{ align: 'end' }">
          <UButton color="neutral" variant="ghost" icon="i-lucide-ellipsis" :aria-label="$tx('More actions')" />
        </UDropdownMenu>
      </span>
    </header>
    <header class="topside dive-head">
      <div>
        <nav v-if="publicView || older || newer" class="row dive-steps" :aria-label="$tx('Other dives')">
          <UButton v-if="publicView" color="neutral" variant="ghost" icon="i-lucide-chevron-left" class="-ml-2.5" @click="$emit('close')">
            {{ $tx("All dives") }}
          </UButton>
          <template v-if="older || newer">
            <UButton
              color="neutral"
              variant="ghost"
              size="sm"
              icon="i-lucide-arrow-left"
              class="desk-only"
              :class="{ '-ml-2.5': !publicView }"
              :disabled="!older"
              :to="older ? stepPath(older) : undefined"
              :aria-keyshortcuts="'ArrowLeft'"
              @click="publicView && step(older)"
            >
              {{ $tx("Older dive") }}
            </UButton>
            <UButton
              color="neutral"
              variant="ghost"
              size="sm"
              trailing-icon="i-lucide-arrow-right"
              class="desk-only"
              :disabled="!newer"
              :to="newer ? stepPath(newer) : undefined"
              :aria-keyshortcuts="'ArrowRight'"
              @click="publicView && step(newer)"
            >
              {{ $tx("Newer dive") }}
            </UButton>
          </template>
        </nav>
        <h1 class="h1 site display">{{ title }}</h1>
        <p class="soft big desk-only">{{ subtitle }}</p>
        <p class="soft phone-only">{{ shortSubtitle }}</p>
        <div v-if="!publicView" class="row dive-actions desk-only">
          <UButton :to="editPath()" icon="i-lucide-pencil">{{ $tx("Edit logbook") }}</UButton>
          <UDropdownMenu :items="moreActions" :content="{ align: 'start' }">
            <UButton color="neutral" variant="outline" icon="i-lucide-ellipsis" :loading="deleting" :aria-label="$tx('More actions')" />
          </UDropdownMenu>
        </div>
      </div>
      <div class="readings desk-only">
        <p v-for="reading in readings" :key="reading.label">
          <strong>{{ reading.value }}</strong><span>{{ $tx(reading.label) }}</span>
        </p>
      </div>
    </header>
    <tide-line />
    <chart-note :status="status" :error="error" />

    <depth-profile :dive="dive" />

    <div class="cols pad dive-words">
      <div class="readings phone-only">
        <p v-for="reading in phoneReadings" :key="reading.label">
          <strong>{{ reading.value }}</strong><span>{{ $tx(reading.label) }}</span>
        </p>
      </div>
      <section class="stack card dive-notes">
        <h2 class="h2 desk-only">{{ $tx("Notes") }}</h2>
        <p v-if="draft.notes.trim()" class="dive-note">{{ draft.notes }}</p>
        <p v-else class="soft dive-note">{{ $tx("Nothing written for this dive.") }}</p>
      </section>
      <section v-if="logbookLines.length || coordinates" class="stack card dive-facts">
        <h2 class="h2 desk-only">{{ $tx("Logbook") }}</h2>
        <dl class="kv">
          <template v-for="line in logbookLines" :key="line.label">
            <dt>{{ $tx(line.label) }}</dt>
            <dd>{{ line.value }}</dd>
          </template>
          <template v-if="coordinates">
            <dt>{{ $tx("Location") }}</dt>
            <dd>
              <template v-if="publicView">{{ locationLabel }}</template>
              <ULink raw v-else class="text-primary" :to="sitePath">{{ locationLabel }}</ULink>
            </dd>
          </template>
        </dl>
      </section>
      <section v-if="gasLines.length || gearLines.length" class="stack card dive-facts">
        <h2 class="h2">{{ $tx("Gas and gear") }}</h2>
        <dl class="kv">
          <template v-for="line in gasLines" :key="line.key">
            <dt>{{ $tx(line.label) }}</dt>
            <dd>{{ line.value }}</dd>
          </template>
          <template v-for="line in gearLines" :key="line.key">
            <dt>{{ $tx(line.label) }}</dt>
            <dd>
              {{ line.value }}
              <UBadge v-if="line.warning" class="gear-warning" color="error" variant="soft" icon="i-lucide-triangle-alert">
                {{ $tx(line.warning) }}
              </UBadge>
            </dd>
          </template>
        </dl>
      </section>
      <nav v-if="older || newer" class="row phone-only dive-steps-phone" :aria-label="$tx('Other dives')">
        <UButton
          color="neutral"
          variant="outline"
          icon="i-lucide-arrow-left"
          :disabled="!older"
          :to="older ? stepPath(older) : undefined"
          @click="publicView && step(older)"
        >
          {{ $tx("Older dive") }}
        </UButton>
        <UButton
          color="neutral"
          variant="outline"
          trailing-icon="i-lucide-arrow-right"
          :disabled="!newer"
          :to="newer ? stepPath(newer) : undefined"
          @click="publicView && step(newer)"
        >
          {{ $tx("Newer dive") }}
        </UButton>
      </nav>
    </div>
  </article>
</template>

<style>
.dive-words {
  align-items: start;
  gap: 16px;
}

.dive-words > .readings {
  flex-basis: 100%;
}

.dive-notes {
  flex: 2 1 340px;
  min-width: 0;
}

.dive-facts {
  flex: 1 1 270px;
  min-width: 0;
}

.dive-note {
  max-width: 65ch;
  font-size: 17px;
  line-height: 1.6;
  overflow-wrap: anywhere;
  white-space: pre-line;
}

.gear-warning {
  display: flex;
  width: fit-content;
  margin-top: 4px;
}

.dive-head .readings p {
  min-width: 104px;
}

.dive-steps {
  gap: 4px;
  min-height: 32px;
  margin-bottom: 4px;
}

.dive-actions {
  gap: 8px;
  margin-top: 14px;
}

.dive-phone-tools {
  gap: 0;
}

.dive-steps-phone {
  flex-basis: 100%;
  flex-wrap: nowrap;
  gap: 10px;
}

.dive-steps-phone > * {
  flex: 1 1 0;
  justify-content: center;
}

@media (max-width: 700px) {
  .dive-steps {
    min-height: 0;
    margin-bottom: 0;
  }

  .dive-head {
    padding-top: 0;
    padding-bottom: 4px;
  }

  .dive-words {
    gap: 14px;
  }

  .dive-notes,
  .dive-facts {
    flex-basis: 100%;
  }

  .dive-note {
    font-size: 16px;
    line-height: 1.55;
  }

  .dive .kv {
    grid-template-columns: minmax(90px, max-content) minmax(0, 1fr);
    gap: 5px 12px;
  }
}
</style>
