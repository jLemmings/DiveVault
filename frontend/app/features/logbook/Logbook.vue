<script>
import { buildDiveSequenceMap, importDraftSeed, numberOrZero, parseDate } from "~/shared/utils/core.js";
import { bar, dayMonth, dayMonthTime, degrees, formatNumber, metres, minutes, shortDate } from "~/shared/utils/format.js";
import { barUsed, logbookTotals, maxDepthOf, recorderOf, siteOf, waterTemperature } from "~/shared/utils/logbook.js";
import { PATHS, divePath } from "~/routing/routes.js";
import TideLine from "~/shared/components/chart/TideLine.vue";
import DepthWater from "~/shared/components/chart/DepthWater.vue";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import HangingDives from "~/shared/components/chart/HangingDives.vue";
import FilterMenu from "./FilterMenu.vue";

const OPTIONAL_COLUMNS = [
  { key: "weather_description", label: "Weather" },
  { key: "visibility", label: "Visibility" },
  { key: "wetsuit_description", label: "Suit" },
  { key: "weight_description", label: "Weights" }
];
const NUMERIC_FIRST = ["number", "date", "depth", "time", "water", "used"];
// Columns a diver can hide; the rest always show. Less used ones start hidden to keep the table to one screen.
const HIDEABLE = ["number", "buddy", "guide", "water", "used", "recorder"];
const HIDDEN_BY_DEFAULT = ["guide", "recorder"];
const COLUMN_STORAGE_KEY = "divevault.logbookHiddenColumns";

function storedHiddenColumns() {
  try {
    const stored = JSON.parse(window.localStorage.getItem(COLUMN_STORAGE_KEY));
    if (Array.isArray(stored)) return stored.filter((key) => HIDEABLE.includes(key));
  } catch {
    // Private windows and blocked storage fall back to the defaults.
  }
  return [...HIDDEN_BY_DEFAULT];
}
const NEXT_PAGE_LABEL = { date: ["Newer dives", "Older dives"], other: ["Previous", "Next"] };

export default {
  name: "LogbookView",
  components: { TideLine, DepthWater, ChartNote, HangingDives, FilterMenu },
  props: {
    dives: { type: Array, required: true },
    waitingCount: { type: Number, default: 0 },
    truncated: Boolean,
    displayFields: { type: Array, default: () => [] },
    search: { type: String, default: "" },
    status: { type: String, default: "" },
    error: { type: String, default: "" }
  },
  emits: ["update:search"],
  data() {
    return {
      paths: PATHS,
      sortKey: "date",
      descending: true,
      siteFilters: [],
      buddyFilters: [],
      guideFilters: [],
      page: 0,
      pageSize: 10,
      pageSizes: [5, 10, 20, 50],
      hiddenColumns: storedHiddenColumns(),
      filtersOpen: false
    };
  },
  computed: {
    totals() {
      return logbookTotals(this.dives);
    },
    hours() {
      return Math.round(this.totals.seconds / 3600);
    },
    headline() {
      const { count, seconds } = this.totals;
      if (this.truncated) return this.$tx("Your latest {count} dives", { count: formatNumber(count) });
      if (seconds < 5400) {
        return this.$tn(count, "{count} dive, {minutes} minutes underwater", "{count} dives, {minutes} minutes underwater", {
          minutes: Math.round(seconds / 60)
        });
      }
      return this.$tx("{count} dives, {hours} hours underwater", { count: formatNumber(count), hours: formatNumber(this.hours) });
    },
    shortHeadline() {
      return this.$tn(this.totals.count, "{count} dive", "{count} dives");
    },
    rows() {
      const numbers = buildDiveSequenceMap(this.dives);
      return this.dives.map((dive) => {
        const draft = importDraftSeed(dive);
        return {
          id: dive.id,
          number: numbers.get(String(dive.id)) || 0,
          started: parseDate(dive.started_at)?.getTime() || 0,
          startedAt: dive.started_at,
          site: siteOf(dive),
          buddy: draft.buddy.trim(),
          guide: draft.guide.trim(),
          depth: maxDepthOf(dive),
          seconds: numberOrZero(dive.duration_seconds),
          water: waterTemperature(dive),
          used: barUsed(dive),
          recorder: recorderOf(dive),
          vendor: dive.vendor || "",
          draft
        };
      });
    },
    filtered() {
      const query = this.search.trim().toLowerCase();
      const rows = this.rows.filter((row) => {
        if (this.siteFilters.length && !this.siteFilters.includes(row.site)) return false;
        if (this.buddyFilters.length && !this.buddyFilters.includes(row.buddy)) return false;
        if (this.guideFilters.length && !this.guideFilters.includes(row.guide)) return false;
        if (!query) return true;
        const recorder = row.recorder || this.$tx("By hand");
        return [row.site, row.buddy, row.guide, recorder, row.vendor, dayMonth(row.startedAt), shortDate(row.startedAt)]
          .join(" ")
          .toLowerCase()
          .includes(query);
      });
      const direction = this.descending ? -1 : 1;
      return rows.sort((left, right) => (this.compare(left, right) || numberOrZero(left.id) - numberOrZero(right.id)) * direction);
    },
    pageCount() {
      return Math.max(1, Math.ceil(this.filtered.length / this.pageSize));
    },
    currentPage() {
      return Math.min(this.page, this.pageCount - 1);
    },
    shown() {
      const from = this.currentPage * this.pageSize;
      return this.filtered.slice(from, from + this.pageSize);
    },
    range() {
      const total = this.filtered.length;
      return this.$tx("Showing {from} to {to} of {total}", {
        from: total ? this.currentPage * this.pageSize + 1 : 0,
        to: Math.min((this.currentPage + 1) * this.pageSize, total),
        total
      });
    },
    pagerLabels() {
      const [back, forward] = NEXT_PAGE_LABEL[this.sortKey === "date" && this.descending ? "date" : "other"];
      return { back, forward };
    },
    columns() {
      return [
        { key: "number", label: "No." },
        { key: "date", label: "Date" },
        { key: "site", label: "Site" },
        { key: "buddy", label: "Buddy" },
        { key: "guide", label: "Guide" },
        { key: "depth", label: "Max depth", numeric: true },
        { key: "time", label: "Time", numeric: true },
        { key: "water", label: "Water", numeric: true },
        { key: "used", label: "Used", numeric: true },
        { key: "recorder", label: "Recorded by" }
      ];
    },
    visibleColumns() {
      return this.columns.filter((column) => !this.hiddenColumns.includes(column.key));
    },
    hideableColumns() {
      return this.columns.filter((column) => HIDEABLE.includes(column.key));
    },
    columnItems() {
      return [
        { type: "label", label: this.$tx("Columns") },
        ...this.hideableColumns.map((column) => ({
          type: "checkbox",
          label: this.$tx(column.label),
          checked: this.shows(column.key),
          onUpdateChecked: () => this.toggleColumn(column.key),
          onSelect: (event) => event.preventDefault()
        }))
      ];
    },
    tableColumns() {
      const numeric = { th: "text-right", td: "text-right" };
      return [
        ...this.visibleColumns.map((column) => ({
          id: column.key,
          header: this.$tx(column.label),
          meta: {
            column,
            sortable: true,
            class: column.numeric ? numeric : column.key === "number" || column.key === "recorder" ? { td: "text-muted" } : {}
          }
        })),
        ...this.optionalColumns.map((column) => ({
          id: column.key,
          header: this.$tx(column.label),
          meta: { column, free: true, class: { td: "max-w-56 truncate" } }
        }))
      ];
    },
    plainColumns() {
      return this.tableColumns.filter((column) => column.id !== "site");
    },
    tableMeta() {
      const latest = this.currentPage === 0 && this.sortKey === "date" && this.descending ? this.shown[0]?.id : null;
      return { class: { tr: (row) => (row.original.id === latest ? "is-latest" : "") } };
    },
    tiles() {
      const tiles = [];
      if (this.totals.deepest !== null) {
        tiles.push({
          key: "deepest",
          icon: "i-lucide-arrow-down-to-line",
          label: "deepest",
          value: metres(this.totals.deepest),
          site: this.totals.deepestSite
        });
      }
      tiles.push({
        key: "underwater",
        icon: "i-lucide-timer",
        label: "underwater",
        value: this.totals.seconds < 5400 ? minutes(this.totals.seconds) : this.$tx("{hours} hours", { hours: formatNumber(this.hours) })
      });
      if (this.totals.bar) tiles.push({ key: "breathed", icon: "i-lucide-wind", label: "breathed", value: bar(this.totals.bar) });
      return tiles;
    },
    activeFilterCount() {
      return this.siteFilters.length + this.buddyFilters.length + this.guideFilters.length;
    },
    narrowed() {
      return Boolean(this.activeFilterCount || this.search.trim());
    },
    // Every name picked in a filter, so each can be taken off on its own.
    filterChips() {
      const chips = [];
      for (const [key, label] of [
        ["siteFilters", "Site"],
        ["buddyFilters", "Buddy"],
        ["guideFilters", "Guide"]
      ]) {
        for (const name of this[key]) chips.push({ id: `${key}-${name}`, key, name, label: `${this.$tx(label)}: ${name}` });
      }
      return chips;
    },
    sortItems() {
      return this.columns.map((column) => ({ value: column.key, label: this.$tx(column.label) }));
    },
    optionalColumns() {
      return OPTIONAL_COLUMNS.filter((column) => this.displayFields.includes(column.key));
    },
    siteOptions() {
      return this.namesOf("site");
    },
    buddyOptions() {
      return this.namesOf("buddy");
    },
    guideOptions() {
      return this.namesOf("guide");
    }
  },
  watch: {
    search() {
      this.page = 0;
    },
    siteFilters() {
      this.page = 0;
    },
    buddyFilters() {
      this.page = 0;
    },
    guideFilters() {
      this.page = 0;
    },
    pageSize() {
      this.page = 0;
    },
    hiddenColumns(value) {
      try {
        window.localStorage.setItem(COLUMN_STORAGE_KEY, JSON.stringify(value));
      } catch {
        // The choice still holds for this visit.
      }
    }
  },
  methods: {
    bar,
    dayMonth,
    dayMonthTime,
    degrees,
    metres,
    minutes,
    divePath,
    compare(left, right) {
      const key = { date: "started", time: "seconds" }[this.sortKey] || this.sortKey;
      const first = left[key];
      const second = right[key];
      if (["site", "buddy", "guide", "recorder"].includes(key))
        return String(first).localeCompare(String(second), undefined, { sensitivity: "base" });
      return (first ?? -1) - (second ?? -1);
    },
    sortBy(key) {
      this.descending = this.sortKey === key ? !this.descending : NUMERIC_FIRST.includes(key);
      this.sortKey = key;
      this.page = 0;
    },
    heading(column) {
      const label = this.$tx(column.label);
      if (column.key !== this.sortKey || column.key !== "date") return label;
      return this.descending ? this.$tx("Date, newest first") : this.$tx("Date, oldest first");
    },
    namesOf(key) {
      return [...new Set(this.rows.map((row) => row[key]).filter(Boolean))].sort((left, right) =>
        left.localeCompare(right, undefined, { sensitivity: "base", numeric: true })
      );
    },
    cellText(key, row) {
      switch (key) {
        case "date":
          return dayMonthTime(row.startedAt);
        case "depth":
          return metres(row.depth);
        case "time":
          return minutes(row.seconds);
        case "water":
          return degrees(row.water);
        case "used":
          return bar(row.used);
        case "recorder":
          return row.recorder || this.$tx("By hand");
        default:
          return key in row ? row[key] : row.draft[key];
      }
    },
    shows(key) {
      return !this.hiddenColumns.includes(key);
    },
    toggleColumn(key) {
      this.hiddenColumns = this.shows(key) ? [...this.hiddenColumns, key] : this.hiddenColumns.filter((entry) => entry !== key);
    },
    open(id) {
      this.$router.push(divePath(id));
    },
    dropFilter(chip) {
      this[chip.key] = this[chip.key].filter((name) => name !== chip.name);
    },
    clearFilters() {
      this.siteFilters = [];
      this.buddyFilters = [];
      this.guideFilters = [];
      this.$emit("update:search", "");
    },
    openRow(event, id) {
      if (event.target.closest?.("a") || window.getSelection()?.toString()) return;
      this.open(id);
    }
  }
};
</script>

<template>
  <section class="page logbook">
    <div v-if="!dives.length" class="topside">
      <div>
        <h1 class="h1">{{ $tx("Your logbook starts at the surface") }}</h1>
        <p class="soft big">{{ $tx("Log a dive by hand, or bring dives from your computer.") }}</p>
      </div>
      <UButton v-if="waitingCount" color="neutral" variant="outline" trailing-icon="i-lucide-arrow-right" :to="paths.imports">
        {{ $tn(waitingCount, "Finish {count} imported dive", "Finish {count} imported dives") }}
      </UButton>
    </div>
    <div v-else class="topside logbook-head">
      <div>
        <h1 class="h1">
          <span class="desk-only">{{ headline }}</span><span class="phone-only">{{ shortHeadline }}</span>
        </h1>
      </div>
      <div class="tiles logbook-tiles">
        <div v-for="tile in tiles" :key="tile.key" class="tile">
          <span class="tile-label"
            ><UIcon :name="tile.icon" class="nav-icon" aria-hidden="true" /><span class="tile-name">{{ $tx(tile.label) }}</span></span
          >
          <strong class="tile-value">{{ tile.value }}</strong>
          <span v-if="tile.site" class="tile-sub site">{{ tile.site }}</span>
        </div>
      </div>
    </div>
    <tide-line />
    <chart-note :status="status" :error="error" />

    <template v-if="!dives.length">
      <depth-water class="empty-water">
        <div class="row">
          <UButton size="lg" icon="i-lucide-plus" :to="paths.create">{{ $tx("Log your first dive") }}</UButton>
          <UButton size="lg" color="neutral" variant="outline" icon="i-lucide-upload" :to="paths.importFile">{{
            $tx("Import a file")
          }}</UButton>
        </div>
      </depth-water>
    </template>
    <template v-else>
      <hanging-dives :dives="dives" strip @open="open" />

      <div class="pad stack every-dive">
        <div class="row end logbook-tools">
          <h2 class="h2 grow">{{ $tx("Every dive") }}</h2>
          <UFormField class="logbook-search" :label="$tx('Search')"
            ><UInput
              type="search"
              :model-value="search"
              :placeholder="$tx('Site, buddy or guide')"
              @update:model-value="$emit('update:search', $event)"
          /></UFormField>
          <filter-menu v-model="siteFilters" class="desk-only" :label="$tx('Site')" :all="$tx('All sites')" :options="siteOptions" />
          <filter-menu v-model="buddyFilters" class="desk-only" :label="$tx('Buddy')" :all="$tx('All buddies')" :options="buddyOptions" />
          <filter-menu v-model="guideFilters" class="desk-only" :label="$tx('Guide')" :all="$tx('All guides')" :options="guideOptions" />
          <UDropdownMenu :items="columnItems" :content="{ align: 'end' }">
            <UButton
              color="neutral"
              variant="outline"
              size="lg"
              icon="i-lucide-columns-3"
              trailing-icon="i-lucide-chevron-down"
              class="desk-only"
            >
              {{ $tx("Columns") }}
            </UButton>
          </UDropdownMenu>
          <UButton
            class="phone-only filters-button"
            color="neutral"
            variant="outline"
            size="lg"
            icon="i-lucide-sliders-horizontal"
            :aria-haspopup="'dialog'"
            @click="filtersOpen = true"
          >
            {{ $tx("Filters") }}
            <UBadge v-if="activeFilterCount" color="primary" variant="solid" size="sm">{{ activeFilterCount }}</UBadge>
          </UButton>
        </div>

        <div v-if="filterChips.length || narrowed" class="row filter-chips" role="group" :aria-label="$tx('Active filters')">
          <UButton
            v-for="chip in filterChips"
            :key="chip.id"
            size="sm"
            color="neutral"
            variant="soft"
            trailing-icon="i-lucide-x"
            :aria-label="$tx('Remove filter {name}', { name: chip.label })"
            @click="dropFilter(chip)"
          >
            {{ chip.label }}
          </UButton>
          <UButton size="sm" color="neutral" variant="link" icon="i-lucide-filter-x" @click="clearFilters">{{
            $tx("Clear filters")
          }}</UButton>
        </div>

        <div v-if="!filtered.length" class="stack no-match">
          <p class="big">{{ $tx("No dives match. Clear the search or a filter to see more.") }}</p>
          <UButton class="self-start" color="neutral" variant="outline" icon="i-lucide-filter-x" @click="clearFilters">{{
            $tx("Clear filters")
          }}</UButton>
        </div>
        <template v-else>
          <UTable
            class="log-table card flush desk-only"
            :data="shown"
            :columns="tableColumns"
            :meta="tableMeta"
            :on-select="(event, row) => openRow(event, row.original.id)"
          >
            <template v-for="column in tableColumns" :key="`${column.id}-header`" #[`${column.id}-header`]>
              <UButton
                v-if="column.meta.sortable"
                color="neutral"
                variant="ghost"
                size="xs"
                class="sort-button -mx-2"
                :class="{ sorted: sortKey === column.id }"
                :trailing-icon="sortKey === column.id ? (descending ? 'i-lucide-arrow-down' : 'i-lucide-arrow-up') : undefined"
                @click="sortBy(column.id)"
              >
                {{ heading(column.meta.column) }}
              </UButton>
              <span v-else>{{ $tx(column.meta.column.label) }}</span>
            </template>
            <template #site-cell="{ row }">
              <ULink raw class="site table-site" :to="divePath(row.original.id)">{{ row.original.site || $tx("No site") }}</ULink>
            </template>
            <template v-for="column in plainColumns" :key="`${column.id}-cell`" #[`${column.id}-cell`]="{ row }">
              <span :title="column.meta.free ? cellText(column.id, row.original) : undefined">{{ cellText(column.id, row.original) }}</span>
            </template>
          </UTable>

          <ul class="list card phone-only dive-lines">
            <li v-for="row in shown" :key="row.id">
              <ULink raw class="dive-line" :to="divePath(row.id)">
                <span class="site big">{{ row.site || $tx("No site") }}</span>
                <span>{{ metres(row.depth) }}, {{ minutes(row.seconds) }}</span>
                <span class="soft"
                  >{{ dayMonth(row.startedAt) }}<template v-if="row.buddy">, {{ row.buddy }}</template></span
                >
                <span v-for="column in optionalColumns" v-show="row.draft[column.key]" :key="column.key" class="soft extra">
                  {{ $tx(column.label) }}: {{ row.draft[column.key] }}
                </span>
              </ULink>
            </li>
          </ul>

          <div class="row between pager">
            <span class="soft">{{ range }}</span>
            <div class="row pager-controls">
              <UFormField :label="$tx('Dives per page')" orientation="horizontal" class="rows-per-page">
                <USelect v-model="pageSize" :items="pageSizes" class="w-20" />
              </UFormField>
              <UButton
                v-if="currentPage > 0"
                color="neutral"
                variant="outline"
                icon="i-lucide-chevron-left"
                @click="page = currentPage - 1"
              >
                {{ $tx(pagerLabels.back) }}
              </UButton>
              <UButton
                v-if="currentPage < pageCount - 1"
                color="neutral"
                variant="outline"
                trailing-icon="i-lucide-chevron-right"
                @click="page = currentPage + 1"
              >
                {{ $tx(pagerLabels.forward) }}
              </UButton>
            </div>
          </div>
        </template>
      </div>
    </template>

    <USlideover
      v-model:open="filtersOpen"
      side="bottom"
      :title="$tx('Filter and sort')"
      :close="{ color: 'neutral', variant: 'ghost', 'aria-label': $tx('Close') }"
      :ui="{ content: 'sheet filter-sheet', header: 'sheet-head', title: 'h2', body: 'stack', footer: 'filter-foot' }"
    >
      <template #body>
        <filter-menu v-model="siteFilters" :label="$tx('Site')" :all="$tx('All sites')" :options="siteOptions" />
        <filter-menu v-model="buddyFilters" :label="$tx('Buddy')" :all="$tx('All buddies')" :options="buddyOptions" />
        <filter-menu v-model="guideFilters" :label="$tx('Guide')" :all="$tx('All guides')" :options="guideOptions" />
        <UFormField :label="$tx('Sort by')">
          <USelect class="w-full" :model-value="sortKey" :items="sortItems" @update:model-value="sortBy" />
        </UFormField>
        <UButton
          class="self-start"
          color="neutral"
          variant="outline"
          :icon="descending ? 'i-lucide-arrow-down-wide-narrow' : 'i-lucide-arrow-up-narrow-wide'"
          @click="sortBy(sortKey)"
        >
          {{ descending ? $tx("Highest or newest first") : $tx("Lowest or oldest first") }}
        </UButton>
      </template>
      <template #footer>
        <UButton color="neutral" variant="ghost" :disabled="!activeFilterCount" @click="clearFilters">{{ $tx("Clear filters") }}</UButton>
        <UButton class="grow justify-center" @click="filtersOpen = false">
          {{ $tn(filtered.length, "Show {count} dive", "Show {count} dives") }}
        </UButton>
      </template>
    </USlideover>
  </section>
</template>

<style>
.logbook-head {
  align-items: end;
  padding-top: 22px;
  padding-bottom: 16px;
}

.logbook-tiles {
  flex: 1 1 560px;
  max-width: 760px;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
}

.filter-chips {
  gap: 6px 8px;
  margin-top: -4px;
}

.no-match {
  gap: 12px;
}

.filter-foot {
  display: flex;
  align-items: center;
  gap: 10px;
  padding-bottom: calc(16px + env(safe-area-inset-bottom));
}

.filter-sheet {
  max-height: 88dvh;
}

.pager-controls {
  gap: 8px 12px;
}

.every-dive {
  padding-top: 8px;
}

.logbook-search {
  width: 250px;
}

.logbook-tools .filter {
  width: 160px;
}

.rows-per-page {
  align-items: center;
  gap: 8px;
}

.log-table tbody tr {
  cursor: pointer;
}

.log-table tbody tr:hover td {
  background: var(--hover);
}

.log-table tr.is-latest td {
  background: var(--act-soft);
}

.log-table tr.is-latest td:first-child {
  box-shadow: inset 3px 0 var(--act);
}

.table-site {
  color: var(--ink);
  font-size: 16px;
  font-weight: 600;
}

.sort-button.sorted {
  color: var(--ink);
}

.empty-water {
  flex: 1 0 300px;
}

.dive-lines {
  flex-direction: column;
  padding-top: 4px;
  padding-bottom: 4px;
}

.dive-line {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 0 12px;
  overflow-wrap: anywhere;
}

.dive-line .extra {
  grid-column: 1 / -1;
}

@media (max-width: 1024px) {
  .logbook-tools > .h2 {
    flex-basis: 100%;
  }

  .logbook-tools > .logbook-search {
    flex: 2 1 180px;
  }

  .logbook-tools > .filter {
    flex: 1 1 120px;
  }
}

@media (max-width: 700px) {
  .logbook-head {
    padding-top: 8px;
    padding-bottom: 4px;
  }

  .every-dive {
    padding-top: 16px;
  }

  .logbook-tools {
    gap: 10px 14px;
  }

  .logbook-tools > * {
    flex: 1 1 140px;
    min-width: 0;
  }

  .logbook-tools > .h2 {
    flex-basis: 100%;
  }

  .logbook-tools > .logbook-search {
    flex: 1 1 0;
  }

  .logbook-tools > .filters-button {
    flex: none;
    align-self: flex-end;
  }

  .pager {
    gap: 12px;
  }

  .pager :is(button, [role="combobox"]) {
    min-height: 44px;
  }
}
</style>
