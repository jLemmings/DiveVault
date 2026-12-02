<script>
import { DiveDetailView } from "~/features/logbook/index.js";
import { parseJson, apiError } from "~/shared/api/client.js";
import { publicDiverUrl } from "~/shared/api/endpoints.js";
import { isCommittedDive } from "~/shared/utils/core.js";
import { diveCoordinates } from "~/shared/utils/dive-map.js";
import { formatNumber, longDate, metres, minutes } from "~/shared/utils/format.js";
import { logbookTotals, maxDepthOf, newestFirst, siteOf } from "~/shared/utils/logbook.js";
import { buildSites } from "~/shared/utils/sites.js";
import { PATHS } from "~/routing/routes.js";
import BrandMark from "~/shared/components/chart/BrandMark.vue";
import TideLine from "~/shared/components/chart/TideLine.vue";
import SeaSwell from "~/shared/components/chart/SeaSwell.vue";
import HangingDives from "~/shared/components/chart/HangingDives.vue";
import SiteChart from "~/shared/components/chart/SiteChart.vue";

const FIRST_LINES = 20;

export default {
  name: "PublicProfileView",
  components: { DiveDetailView, BrandMark, TideLine, SeaSwell, HangingDives, SiteChart },
  props: { slug: { type: String, default: "" } },
  data() {
    return {
      paths: PATHS,
      loading: true,
      error: "",
      diver: null,
      dives: [],
      selectedId: null,
      selectedSite: "",
      chartShown: false,
      allShown: false
    };
  },
  computed: {
    publicColumns() {
      const numeric = { class: { th: "text-right", td: "text-right" } };
      return [
        { id: "date", header: this.$tx("Date") },
        { id: "site", header: this.$tx("Site") },
        { id: "place", header: this.$tx("Location") },
        { id: "depth", header: this.$tx("Max depth"), meta: numeric },
        { id: "time", header: this.$tx("Time"), meta: numeric }
      ];
    },
    selectedDive() {
      return this.dives.find((dive) => String(dive.id) === String(this.selectedId)) || null;
    },
    title() {
      return this.diver?.name ? this.$tx("{name}'s dives", { name: this.diver.name }) : this.$tx("A diver's logbook");
    },
    totals() {
      return logbookTotals(this.dives);
    },
    timeUnderwater() {
      const { seconds } = this.totals;
      return seconds < 5400 ? minutes(seconds) : `${formatNumber(Math.round(seconds / 3600))} h`;
    },
    lines() {
      return this.allShown ? this.dives : this.dives.slice(0, FIRST_LINES);
    },
    sites() {
      return buildSites([], this.dives);
    },
    hasPositions() {
      return this.dives.some((dive) => diveCoordinates(dive));
    }
  },
  watch: {
    slug: { immediate: true, handler: "load" }
  },
  methods: {
    longDate,
    metres,
    minutes,
    maxDepthOf,
    siteOf,
    // Saved locations aren't published, so there is only what the dive itself says.
    place(dive) {
      const location = dive.fields?.location;
      if (typeof location === "string") return location;
      if (location?.name) return location.name;
      const position = diveCoordinates(dive);
      if (!position) return "";
      const { lat, lon } = position;
      return `${formatNumber(Math.abs(lat), 2)} ${lat >= 0 ? "N" : "S"}, ${formatNumber(Math.abs(lon), 2)} ${lon >= 0 ? "E" : "W"}`;
    },
    async load() {
      this.loading = true;
      this.error = "";
      this.selectedId = null;
      try {
        const response = await fetch(publicDiverUrl(this.slug), { credentials: "omit" });
        const payload = await parseJson(response);
        if (!response.ok) throw apiError(payload, response);
        this.diver = payload?.diver || null;
        // Only finished dives are drawn: imports that are still waiting are not for showing.
        this.dives = newestFirst((Array.isArray(payload?.dives) ? payload.dives : []).filter(isCommittedDive));
      } catch (error) {
        this.error = error?.message || "Could not load the public logbook.";
        this.dives = [];
      } finally {
        this.loading = false;
      }
    },
    open(id) {
      this.selectedId = id;
      window.scrollTo(0, 0);
    },
    openRow(event, id) {
      if (!event.target.closest("button")) this.open(id);
    }
  }
};
</script>

<template>
  <div class="app public">
    <sea-swell />
    <header class="land spread public-top">
      <ULink raw class="brand" :to="paths.logbook"><brand-mark />DiveVault</ULink>
      <UButton color="neutral" variant="outline" icon="i-lucide-log-in" :to="paths.logbook">{{ $tx("Sign in") }}</UButton>
    </header>
    <main>
      <template v-if="loading || error">
        <div class="topside">
          <h1 class="h1">{{ error ? $tx("This logbook isn't public") : $tx("Reading the logbook…") }}</h1>
        </div>
        <tide-line />
        <p v-if="error" class="pad big" role="alert">{{ $tx(error) }}</p>
      </template>
      <dive-detail-view
        v-else-if="selectedDive"
        :key="selectedDive.id"
        :dive="selectedDive"
        :all-dives="dives"
        public-view
        @close="selectedId = null"
        @open="open"
      />
      <template v-else>
        <div class="topside public-head">
          <h1 class="h1 display">{{ title }}</h1>
          <div class="readings">
            <p>
              <strong>{{ totals.count }}</strong><span>{{ totals.count === 1 ? $tx("dive") : $tx("dives") }}</span>
            </p>
            <p>
              <strong>{{ timeUnderwater }}</strong><span>{{ $tx("underwater") }}</span>
            </p>
            <p v-if="totals.deepest !== null">
              <strong>{{ metres(totals.deepest) }}</strong><span>{{ $tx("deepest") }}</span>
            </p>
          </div>
        </div>
        <tide-line />
        <p v-if="!dives.length" class="pad big">{{ $tx("No finished dives to show yet.") }}</p>
        <template v-else>
          <hanging-dives :dives="dives" plumb @open="open" />
          <section class="pad stack public-log">
            <div class="row between">
              <h2 class="h2">{{ $tx("Logbook") }}</h2>
              <UButton
                v-if="hasPositions"
                color="neutral"
                variant="outline"
                :icon="chartShown ? 'i-lucide-eye-off' : 'i-lucide-map'"
                :aria-expanded="chartShown"
                @click="chartShown = !chartShown"
              >
                {{ chartShown ? $tx("Hide the chart of sites") : $tx("Show the chart of sites") }}
              </UButton>
            </div>
            <site-chart v-if="chartShown" :sites="sites" :selected-key="selectedSite" @select="selectedSite = $event" />
            <UTable
              class="card flush public-table"
              :data="lines"
              :columns="publicColumns"
              :ui="{ base: 'folds' }"
              :on-select="(event, row) => openRow(event, row.original.id)"
            >
              <template #date-cell="{ row }">{{ longDate(row.original.started_at) }}</template>
              <template #site-cell="{ row }">
                <UButton color="neutral" variant="link" class="public-site site p-0" @click="open(row.original.id)">
                  {{ siteOf(row.original) || $tx("No site") }}
                </UButton>
              </template>
              <template #place-cell="{ row }">
                <span v-if="place(row.original)" class="phone-label">{{ $tx("Location") }}</span>{{ place(row.original) }}
              </template>
              <template #depth-cell="{ row }">
                <span class="phone-label">{{ $tx("Max depth") }}</span>{{ metres(maxDepthOf(row.original)) }}
              </template>
              <template #time-cell="{ row }">
                <span class="phone-label">{{ $tx("Time") }}</span>{{ minutes(row.original.duration_seconds) }}
              </template>
            </UTable>
            <UButton v-if="lines.length < dives.length" color="neutral" variant="outline" class="self-start" @click="allShown = true">
              {{ $tx("Show all {count} dives", { count: dives.length }) }}
            </UButton>
          </section>
        </template>
      </template>
    </main>
  </div>
</template>

<style>
.public-head {
  padding-top: 24px;
  padding-bottom: 12px;
}

.public-log {
  padding-top: 8px;
  padding-bottom: 100px;
}

.public-log .site-chart {
  min-height: 480px;
}

.public-site {
  padding: 0;
  border: 0;
  background: none;
  font-style: italic;
}

@media (max-width: 700px) {
  .public-log .n {
    text-align: left;
  }
}
</style>
