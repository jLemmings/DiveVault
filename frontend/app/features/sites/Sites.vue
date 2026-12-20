<script>
import { numericCoordinate, normalizeSiteName, validCoordinates } from "~/shared/utils/dive-map.js";
import { dayMonthLong, position } from "~/shared/utils/format.js";
import { askToConfirm } from "~/shared/composables/confirm.js";
import { buildSites } from "~/shared/utils/sites.js";
import { divePath } from "~/routing/routes.js";
import TideLine from "~/shared/components/chart/TideLine.vue";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import SiteChart from "~/shared/components/chart/SiteChart.vue";
import SiteDialog from "~/shared/components/logbook/SiteDialog.vue";

const LIST_LENGTH = 6;

function sitePayload(site) {
  return {
    id: site.id,
    name: site.name,
    location: site.location || "",
    country: site.country || "",
    latitude: site.latitude ?? null,
    longitude: site.longitude ?? null
  };
}

function draftOf(site) {
  return {
    name: site?.name || "",
    location: site?.saved?.location || "",
    country: site?.saved?.country || "",
    latitude: site?.coordinates ? String(Number(site.coordinates.lat.toFixed(6))) : "",
    longitude: site?.coordinates ? String(Number(site.coordinates.lon.toFixed(6))) : ""
  };
}

export default {
  name: "SitesView",
  components: { TideLine, ChartNote, SiteChart, SiteDialog },
  props: {
    dives: { type: Array, required: true },
    savedSites: { type: Array, required: true },
    loaded: Boolean,
    loadError: { type: String, default: "" },
    saveProfile: { type: Function, required: true },
    searchLocation: { type: Function, required: true },
    // A site name from the address (/map?site=...), so a dive can open its own site.
    initialSite: { type: String, default: "" }
  },
  emits: ["retry", "show-dives"],
  data() {
    return {
      pickedKey: normalizeSiteName(this.initialSite),
      draft: draftOf(null),
      query: "",
      showAll: false,
      adding: false,
      editing: false,
      saving: false,
      searching: false,
      status: "",
      error: ""
    };
  },
  computed: {
    sites() {
      return buildSites(this.savedSites, this.dives);
    },
    selected() {
      return this.sites.find((site) => site.key === this.pickedKey) || this.sites.find((site) => site.name) || this.sites[0] || null;
    },
    selectedKey() {
      return this.selected?.key || "";
    },
    changed() {
      return Boolean(this.selected) && JSON.stringify(this.draft) !== JSON.stringify(draftOf(this.selected));
    },
    // Only a site being edited can be moved on the chart; otherwise a stray drag while panning would move it.
    chartDraft() {
      if (!this.selected?.name || !this.loaded || !this.editing) return null;
      const lat = numericCoordinate(this.draft.latitude);
      const lon = numericCoordinate(this.draft.longitude);
      return { key: this.selectedKey, name: this.draft.name, coordinates: validCoordinates(lat, lon) ? { lat, lon } : null };
    },
    summary() {
      const { count, last } = this.selected;
      if (!count) return this.$tx("No dives here yet.");
      if (!last) return this.$tn(count, "{count} dive.", "{count} dives.");
      return this.$tn(count, "{count} dive, on {date}.", "{count} dives, last on {date}.", { date: dayMonthLong(last) });
    },
    matches() {
      const query = this.query.trim().toLowerCase();
      return this.sites.filter((site) => {
        if (site.key === this.selectedKey && !query) return false;
        return !query || [site.name, site.saved?.location, site.saved?.country].join(" ").toLowerCase().includes(query);
      });
    },
    place() {
      const saved = this.selected?.saved;
      return [saved?.location, saved?.country].filter(Boolean).join(", ");
    },
    positionLabel() {
      return position(this.selected?.coordinates);
    },
    listed() {
      return this.showAll || this.query ? this.matches : this.matches.slice(0, LIST_LENGTH);
    }
  },
  watch: {
    selectedKey: {
      immediate: true,
      handler() {
        this.draft = draftOf(this.selected);
        this.editing = false;
      }
    },
    initialSite(name) {
      if (name) this.pickedKey = normalizeSiteName(name);
    },
    savedSites() {
      this.draft = draftOf(this.selected);
    }
  },
  methods: {
    divePath,
    async pick(key) {
      if (key === this.selectedKey) return;
      if (this.editing && this.changed) {
        const leave = await askToConfirm({
          title: this.$tx("Leave without saving?"),
          body: this.$tx("Leave this site without saving your changes?"),
          action: this.$tx("Leave without saving")
        });
        if (!leave) return;
      }
      this.pickedKey = key;
      this.status = "";
      this.error = "";
    },
    // Only reached while editing: the new position waits in the draft until it is saved or cancelled.
    movePin({ lat, lon }) {
      this.draft = { ...this.draft, latitude: String(lat), longitude: String(lon) };
    },
    startEditing() {
      this.status = "";
      this.error = "";
      this.editing = true;
    },
    cancelEditing() {
      this.draft = draftOf(this.selected);
      this.editing = false;
      this.error = "";
    },
    async write(list, message) {
      await this.saveProfile({ dive_sites: list.map(sitePayload) });
      this.status = message;
    },
    async add(site) {
      if (this.savedSites.some((entry) => normalizeSiteName(entry.name) === normalizeSiteName(site.name))) {
        throw new Error("A site with that name is already saved.");
      }
      const id = `site-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
      await this.write([...this.savedSites, { id, ...site }], "Site saved.");
      return site;
    },
    added(name) {
      this.adding = false;
      this.pickedKey = normalizeSiteName(name);
    },
    async save() {
      const { saved } = this.selected;
      const name = this.draft.name.trim();
      const key = normalizeSiteName(name);
      const blank = !String(this.draft.latitude).trim() && !String(this.draft.longitude).trim();
      const latitude = numericCoordinate(this.draft.latitude);
      const longitude = numericCoordinate(this.draft.longitude);
      this.status = "";
      this.error = "";
      if (!name) {
        this.error = "Enter a name for the site.";
        return;
      }
      if (!blank && !validCoordinates(latitude, longitude)) {
        this.error = "Enter both latitude and longitude, or neither.";
        return;
      }
      if (this.savedSites.some((entry) => entry !== saved && normalizeSiteName(entry.name) === key)) {
        this.error = "A site with that name is already saved.";
        return;
      }
      const next = {
        id: saved?.id || `site-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
        name,
        location: this.draft.location.trim(),
        country: this.draft.country.trim(),
        latitude: blank ? null : latitude,
        longitude: blank ? null : longitude
      };
      this.saving = true;
      try {
        const list = saved ? this.savedSites.map((entry) => (entry === saved ? next : entry)) : [...this.savedSites, next];
        await this.write(list, "Site saved.");
        // Follow a renamed site only once it is saved: picking the new name
        // earlier selects another site, which resets the form, so a failed save
        // would lose the edit and show the error over a different site.
        this.pickedKey = key;
        this.editing = false;
      } catch (error) {
        this.error = error?.message || "Could not save the site.";
      } finally {
        this.saving = false;
      }
    },
    async remove() {
      const { saved, name } = this.selected;
      const confirmed = await askToConfirm({
        title: this.$tx("Remove this site?"),
        body: this.$tx("Remove {site} from your saved sites? Dives there keep the name.", { site: name }),
        action: this.$tx("Remove")
      });
      if (!confirmed) return;
      this.saving = true;
      this.error = "";
      try {
        await this.write(
          this.savedSites.filter((entry) => entry !== saved),
          "Site removed."
        );
      } catch (error) {
        this.error = error?.message || "Could not remove the site.";
      } finally {
        this.saving = false;
      }
    },
    async find() {
      const query = [this.draft.location, this.draft.country]
        .map((part) => part.trim())
        .filter(Boolean)
        .join(", ");
      this.status = "";
      this.error = "";
      if (!query) {
        this.error = "Enter a location to search for.";
        return;
      }
      this.searching = true;
      try {
        const result = await this.searchLocation(query);
        if (!result) {
          this.error = this.$tx("Nothing found for {place}.", { place: query });
          return;
        }
        this.draft = {
          ...this.draft,
          country: typeof result.country === "string" && result.country ? result.country : this.draft.country,
          latitude: String(result.latitude),
          longitude: String(result.longitude)
        };
        this.status = "Found it. Save the site to keep the position.";
      } catch (error) {
        this.error = error?.message || "Could not search for that location.";
      } finally {
        this.searching = false;
      }
    }
  }
};
</script>

<template>
  <section class="page">
    <tide-line />
    <chart-note :status="status" :error="error" />
    <UAlert
      v-if="!loaded && loadError"
      class="note"
      color="error"
      variant="subtle"
      icon="i-lucide-circle-alert"
      role="alert"
      :title="$tx(loadError)"
      :actions="[{ label: $tx('Try again'), color: 'error', variant: 'outline', onClick: () => $emit('retry') }]"
    />
    <div class="cols fill sites-layout">
      <site-chart class="main" :sites="sites" :selected-key="selectedKey" :draft="chartDraft" @select="pick" @move="movePin" />
      <aside class="side pad stack sites-side">
        <div class="row between">
          <h1 class="h1">{{ $tx("Sites") }}</h1>
          <UButton color="neutral" variant="outline" :disabled="!loaded" @click="adding = true" icon="i-lucide-plus"
            >{{ $tx("Add a site") }}
          </UButton>
        </div>

        <p v-if="!selected" class="big">{{ $tx("No sites yet. Add one, or name the site when you log a dive.") }}</p>
        <form v-else class="stack card" @submit.prevent="save">
          <div class="row between -mb-2">
            <h2 class="h2 site act wrap-anywhere-text">{{ selected.name || $tx("No site") }}</h2>
            <UButton
              v-if="loaded && selected.name && !editing"
              color="neutral"
              variant="outline"
              size="sm"
              icon="i-lucide-pencil"
              @click="startEditing"
            >
              {{ selected.saved ? $tx("Edit site") : $tx("Add details") }}
            </UButton>
          </div>
          <p>
            {{ summary }}
            <UButton variant="link" class="p-0 align-baseline" v-if="!selected.name && selected.lastId" :to="divePath(selected.lastId)">{{
              $tx("Open the dive")
            }}</UButton>
            <UButton variant="link" class="p-0 align-baseline" v-else-if="selected.count" @click="$emit('show-dives', selected.name)">
              {{ $tx("Show them") }}
            </UButton>
          </p>
          <dl v-if="selected.name && !editing" class="kv">
            <dt>{{ $tx("Location") }}</dt>
            <dd :class="{ soft: !place }">{{ place || "–" }}</dd>
            <dt>{{ $tx("Position") }}</dt>
            <dd :class="{ soft: !positionLabel }">{{ positionLabel || $tx("Not on the chart yet") }}</dd>
          </dl>
          <template v-if="selected.name && loaded && editing">
            <UFormField :label="$tx('Site name')"><UInput v-model="draft.name" /></UFormField>
            <div class="form pair">
              <UFormField :label="$tx('Location')"><UInput v-model="draft.location" /></UFormField>
              <UFormField :label="$tx('Country')"><UInput v-model="draft.country" /></UFormField>
              <UFormField :label="$tx('Latitude')"><UInput v-model="draft.latitude" inputmode="decimal" /></UFormField>
              <UFormField :label="$tx('Longitude')"><UInput v-model="draft.longitude" inputmode="decimal" /></UFormField>
            </div>
            <UButton class="self-start" color="neutral" variant="outline" :loading="searching" @click="find" icon="i-lucide-search">
              {{ searching ? $tx("Searching…") : $tx("Find by location") }}
            </UButton>
            <p class="soft small">
              {{
                chartDraft?.coordinates
                  ? $tx("You can also drag the marker on the chart.")
                  : $tx("You can also click the chart to place it.")
              }}
            </p>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="flex flex-wrap items-center gap-2">
                <UButton type="submit" :loading="saving">{{ saving ? $tx("Saving…") : $tx("Save site") }}</UButton>
                <UButton color="neutral" variant="ghost" :disabled="saving" @click="cancelEditing">{{ $tx("Cancel") }}</UButton>
              </span>
              <UButton color="error" variant="ghost" v-if="selected.saved" :disabled="saving" @click="remove" icon="i-lucide-trash-2"
                >{{ $tx("Remove") }}
              </UButton>
            </div>
          </template>
        </form>

        <template v-if="sites.length">
          <UFormField :label="$tx('Find a saved site')"
            ><UInput v-model="query" type="search" icon="i-lucide-search" :placeholder="$tx('Name, location or country')"
          /></UFormField>
          <ul class="flex flex-col gap-0.5">
            <li v-for="site in listed" :key="site.key">
              <UButton
                block
                color="neutral"
                :variant="site.key === selectedKey ? 'soft' : 'ghost'"
                class="min-h-11 justify-between text-left"
                :aria-current="site.key === selectedKey ? 'true' : undefined"
                @click="pick(site.key)"
              >
                <span class="site wrap-anywhere-text text-[18px]" :class="{ act: site.key === selectedKey }">{{
                  site.name || $tx("No site")
                }}</span>
                <UBadge :color="site.coordinates ? 'neutral' : 'warning'" variant="soft">
                  {{
                    site.coordinates
                      ? $tn(site.count, "{count} dive", "{count} dives")
                      : $tn(site.count, "{count} dive, not on the chart yet", "{count} dives, not on the chart yet")
                  }}
                </UBadge>
              </UButton>
            </li>
          </ul>
          <p v-if="query && !matches.length" class="soft">{{ $tx("No site matches that.") }}</p>
          <UButton
            v-if="!query && !showAll && matches.length > listed.length"
            color="neutral"
            variant="ghost"
            class="self-start"
            @click="showAll = true"
          >
            {{ $tx("Show all {count} sites", { count: sites.length }) }}
          </UButton>
        </template>
      </aside>
    </div>

    <site-dialog v-if="adding" :save="add" :search-location="searchLocation" @close="adding = false" @saved="added" />
  </section>
</template>

<style scoped>
.sites-layout {
  min-height: calc(100vh - 110px);
}

.sites-layout > .site-chart {
  min-height: 480px;
}

.sites-side {
  flex-basis: 420px;
  border-left: 1px solid var(--line);
  background: var(--surface-2);
}

@media (max-width: 700px) {
  .sites-layout {
    display: block;
  }

  .sites-layout > .site-chart {
    min-height: 340px;
  }

  .sites-side {
    border-top: 1px solid var(--line);
    border-left: 0;
  }
}
</style>
