<script>
import { i18n } from "~/i18n/index.js";
import { equipmentTitle, gearService } from "~/shared/utils/equipment-dive.js";
import { formatNumber, shortDate } from "~/shared/utils/format.js";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import { gearDrawing } from "./gear-drawings.js";
import GearDialog from "./GearDialog.vue";
import { askToConfirm } from "~/shared/composables/confirm.js";

const ORDER = { overdue: 0, due_soon: 1, serviced: 1, unknown: 2, untracked: 3 };

export default {
  name: "EquipmentView",
  components: { ChartNote, GearDialog },
  props: {
    equipment: { type: Array, required: true },
    dives: { type: Array, required: true },
    loaded: Boolean,
    saving: Boolean,
    servicingId: { type: String, default: null },
    saveEquipment: { type: Function, required: true },
    markServiced: { type: Function, required: true },
    status: { type: String, default: "" },
    error: { type: String, default: "" }
  },
  emits: ["retry"],
  data() {
    return { query: "", editing: null };
  },
  computed: {
    rows() {
      return this.equipment
        .map((item) => {
          const service = gearService(item, this.dives);
          const title = equipmentTitle(item) || this.$tx("Unnamed gear");
          const kind = item.category || item.type || "";
          return {
            id: String(item.id),
            item,
            service,
            title,
            kind,
            // Category names are the short form; a name is used where there is none.
            short: kind ? this.$tx(kind) : title,
            note: this.noteFor(service),
            drawing: gearDrawing(item),
            overdue: service.status === "overdue",
            usual: Boolean(item.is_default || item.is_standard)
          };
        })
        .sort(
          (left, right) =>
            ORDER[left.service.status] - ORDER[right.service.status] ||
            right.service.urgency - left.service.urgency ||
            left.title.localeCompare(right.title)
        );
    },
    visible() {
      const query = this.query.trim().toLowerCase();
      if (!query) return this.rows;
      return this.rows.filter((row) =>
        [row.title, row.kind, row.item.brand, row.item.model, row.item.serial, row.item.service_tag].join(" ").toLowerCase().includes(query)
      );
    },
    // Gear needing a look first: overdue, due soon, or kit used on every dive without any service date.
    attention() {
      return this.visible.filter((row) => this.needsLook(row));
    },
    ready() {
      return this.visible.filter((row) => !this.needsLook(row));
    },
    summary() {
      return [
        { key: "kit", value: formatNumber(this.rows.length), label: this.$tn(this.rows.length, "piece of gear", "pieces of gear") },
        {
          key: "due",
          value: formatNumber(this.rows.filter((row) => this.needsLook(row)).length),
          label: this.$tx("need a look"),
          warn: true
        },
        { key: "usual", value: formatNumber(this.rows.filter((row) => row.usual).length), label: this.$tx("on every dive") }
      ];
    },
    heading() {
      if (!this.loaded) return this.$tx("Gear");
      if (!this.rows.length) return this.$tx("Hang up your gear");
      const overdue = this.rows.filter((row) => row.overdue);
      if (overdue.length > 1) return this.$tx("{count} pieces of gear are due for service", { count: overdue.length });
      if (overdue.length) {
        let gear = overdue[0].short;
        // English reads "your regulator" but keeps "your BCD"; German nouns keep their capital.
        if (i18n.locale === "en" && /^[A-Z][a-z]/.test(gear)) gear = gear[0].toLowerCase() + gear.slice(1);
        return this.$tx("Your {gear} is due for service", { gear });
      }
      if (this.rows.some((row) => row.usual && row.service.status === "unknown"))
        return this.$tx("Your usual kit is missing service dates");
      return this.$tx("Your gear is ready to dive");
    }
  },
  methods: {
    needsLook(row) {
      const { status } = row.service;
      return status === "overdue" || status === "due_soon" || (status === "unknown" && row.usual);
    },
    // How far through its service interval a piece is, for the gauge; nothing to show without dates.
    gauge(row) {
      const { status, urgency } = row.service;
      if (status === "untracked" || status === "unknown") return null;
      return {
        value: Math.round(Math.min(1, Math.max(0.04, urgency)) * 100),
        color: status === "overdue" ? "error" : status === "due_soon" ? "warning" : "primary"
      };
    },
    dueLabel({ service }) {
      if (!service.due) return "";
      const date = shortDate(service.due.toISOString());
      return service.status === "overdue" ? this.$tx("Was due {date}", { date }) : this.$tx("Due {date}", { date });
    },
    noteFor({ status, limitedBy, days, divesLeft }) {
      if (status === "untracked") return this.$tx("not tracked");
      if (status === "unknown") return this.$tx("no service date");
      if (limitedBy === "dives") {
        if (divesLeft === 0) return this.$tx("due now");
        if (divesLeft < 0) return this.$tn(-divesLeft, "{count} dive overdue", "{count} dives overdue");
        return this.$tn(divesLeft, "{count} dive left", "{count} dives left");
      }
      if (days === 0) return this.$tx("due today");
      const months = Math.round(Math.abs(days) / 30.44);
      if (days < 0) {
        return Math.abs(days) < 61
          ? this.$tn(-days, "{count} day overdue", "{count} days overdue")
          : this.$tn(months, "{count} month overdue", "{count} months overdue");
      }
      return days < 61
        ? this.$tn(days, "{count} day left", "{count} days left")
        : this.$tn(months, "{count} month left", "{count} months left");
    },
    lastLabel({ service }) {
      if (service.status === "untracked") return this.$tx("Not tracked");
      return service.last ? shortDate(service.last.toISOString()) : "–";
    },
    everyLabel({ item, service }) {
      if (service.status === "untracked") return this.$tx("Not tracked");
      const months = Number(item.service_interval_months);
      const dives = Number(item.max_dives_before_service);
      const parts = [];
      if (months > 0) parts.push(this.$tn(months, "{count} month", "{count} months"));
      if (dives > 0) parts.push(this.$tn(dives, "{count} dive", "{count} dives"));
      if (!parts.length) return "–";
      return parts.length === 2 ? this.$tx("{time} or {dives}", { time: parts[0], dives: parts[1] }) : parts[0];
    },
    openById(id) {
      const row = this.rows.find((entry) => entry.id === id);
      if (row) this.editing = { item: row.item };
    },
    async save(next) {
      const exists = this.equipment.some((item) => String(item.id) === String(next.id));
      const list = exists ? this.equipment.map((item) => (String(item.id) === String(next.id) ? next : item)) : [next, ...this.equipment];
      if (await this.saveEquipment(list)) this.editing = null;
    },
    async remove(item) {
      const confirmed = await askToConfirm({
        title: this.$tx("Remove this gear?"),
        body: this.$tx("Remove {gear}? This cannot be undone.", { gear: equipmentTitle(item) }),
        action: this.$tx("Remove")
      });
      if (!confirmed) return;
      if (await this.saveEquipment(this.equipment.filter((entry) => String(entry.id) !== String(item.id)))) this.editing = null;
    }
  }
};
</script>

<template>
  <section class="page gear">
    <div class="topside">
      <div>
        <h1 class="h1">{{ heading }}</h1>
        <p class="soft big">{{ $tx("Everything you dive with, and when it is next due for service.") }}</p>
      </div>
      <UButton :disabled="!loaded" icon="i-lucide-plus" size="lg" @click="editing = { item: null }">{{ $tx("Add gear") }}</UButton>
    </div>
    <chart-note :status="status" :error="error" />

    <div v-if="!loaded" class="pad stack">
      <UButton color="neutral" variant="outline" class="self-start" v-if="error" @click="$emit('retry')">{{ $tx("Try again") }}</UButton>
      <p v-else class="soft">{{ $tx("Loading your gear…") }}</p>
    </div>

    <div v-else-if="!rows.length" class="pad">
      <div class="drawing gear-empty">
        <p class="h2">{{ $tx("Nothing in your kit yet") }}</p>
        <p class="soft">{{ $tx("Add a regulator, computer or anything else you service, and tick what comes on every dive.") }}</p>
        <UButton class="self-start" icon="i-lucide-plus" @click="editing = { item: null }">{{ $tx("Add your first piece") }}</UButton>
      </div>
    </div>

    <template v-else>
      <div class="pad gear-overview">
        <div class="tiles gear-summary">
          <div v-for="tile in summary" :key="tile.key" class="tile">
            <strong class="tile-value" :class="{ warn: tile.warn && tile.value !== '0' }">{{ tile.value }}</strong>
            <span class="tile-label"
              ><span class="tile-name">{{ tile.label }}</span></span
            >
          </div>
        </div>
        <UFormField class="kit-search" :label="$tx('Find gear')"
          ><UInput v-model="query" type="search" icon="i-lucide-search" :placeholder="$tx('Name, brand or serial')"
        /></UFormField>
      </div>

      <p v-if="!visible.length" class="pad big">{{ $tx("No gear matches that.") }}</p>

      <section
        v-for="group in [
          { key: 'attention', title: $tx('Needs attention'), rows: attention },
          { key: 'ready', title: $tx('Ready to dive'), rows: ready }
        ].filter((entry) => entry.rows.length)"
        :key="group.key"
        class="pad stack gear-group"
        :aria-labelledby="`gear-${group.key}`"
      >
        <h2 :id="`gear-${group.key}`" class="h2">
          {{ group.title }} <span class="soft group-count">{{ group.rows.length }}</span>
        </h2>
        <ul class="gear-grid">
          <li v-for="row in group.rows" :key="row.id" class="card gear-card" :class="{ overdue: row.overdue }">
            <div class="gear-top">
              <svg class="gear-mark" viewBox="-46 -10 92 80" aria-hidden="true">
                <path :d="row.drawing.d" fill-rule="evenodd" :transform="`translate(0 ${(60 - row.drawing.height) / 2})`" />
              </svg>
              <div class="grow">
                <h3 class="h3 gear-name">{{ row.title }}</h3>
                <p class="soft small gear-meta">
                  <span>{{ [row.kind ? $tx(row.kind) : "", row.item.serial].filter(Boolean).join(", ") || "–" }}</span>
                  <UBadge v-if="row.usual" color="primary" variant="soft" size="sm" icon="i-lucide-check">{{
                    $tx("On every dive")
                  }}</UBadge>
                </p>
              </div>
            </div>

            <div class="gear-service">
              <div class="row between gear-status">
                <strong :class="{ warn: row.overdue }">{{ row.note.charAt(0).toUpperCase() + row.note.slice(1) }}</strong>
                <span class="soft small">{{ dueLabel(row) }}</span>
              </div>
              <UProgress
                v-if="gauge(row)"
                :model-value="gauge(row).value"
                :color="gauge(row).color"
                size="sm"
                :aria-label="$tx('Service interval used')"
              />
            </div>

            <dl v-if="row.service.status !== 'untracked'" class="kv gear-facts">
              <dt>{{ $tx("Last service") }}</dt>
              <dd :class="{ soft: !row.service.last }">{{ lastLabel(row) }}</dd>
              <dt>{{ $tx("Every") }}</dt>
              <dd :class="{ soft: row.service.status === 'untracked' }">{{ everyLabel(row) }}</dd>
            </dl>

            <div class="row gear-actions">
              <UButton
                v-if="row.service.status !== 'untracked'"
                color="neutral"
                variant="outline"
                size="sm"
                icon="i-lucide-check"
                :loading="servicingId === row.id"
                :disabled="saving || servicingId !== null"
                @click="markServiced(row.id)"
              >
                {{ servicingId === row.id ? $tx("Saving…") : $tx("Mark serviced") }}
              </UButton>
              <UButton
                color="neutral"
                variant="ghost"
                size="sm"
                icon="i-lucide-pencil"
                :disabled="saving"
                @click="editing = { item: row.item }"
              >
                {{ $tx("Edit") }}
              </UButton>
            </div>
          </li>
        </ul>
      </section>
    </template>

    <gear-dialog
      v-if="editing"
      :item="editing.item"
      :saving="saving"
      :error="error"
      @close="editing = null"
      @save="save"
      @remove="remove"
    />
  </section>
</template>

<style>
.gear-overview {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  justify-content: space-between;
  gap: 20px 32px;
  padding-top: 0;
}

.gear-summary {
  flex: 1 1 420px;
  max-width: 640px;
}

.kit-search {
  width: 300px;
}

.gear-group {
  gap: 16px;
  padding-top: 12px;
}

.group-count {
  font-stretch: 78%;
  font-weight: 500;
}

.gear-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 16px;
}

.gear-card {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 20px;
}

/* Overdue gear is marked on its edge, as overdue rows were. */
.gear-card.overdue {
  border-color: color-mix(in srgb, var(--warn) 45%, var(--line));
  box-shadow: inset 3px 0 var(--warn);
}

.gear-top {
  display: flex;
  align-items: flex-start;
  gap: 14px;
}

.app .gear-mark {
  flex: none;
  width: 52px;
  height: 52px;
  padding: 8px;
  border-radius: var(--dv-radius);
  background: var(--w-bg);
  fill: var(--w-act);
}

.gear-card.overdue .gear-mark {
  fill: var(--w-warn);
}

.gear-name {
  overflow-wrap: anywhere;
}

.gear-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  margin-top: 2px;
}

.gear-service {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.gear-status strong {
  font-weight: 650;
}

.gear-facts {
  gap: 4px 16px;
  font-size: 14px;
}

.gear-actions {
  gap: 8px;
  margin-top: auto;
}

.gear-empty {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 32px;
}

@media (max-width: 700px) {
  .kit-search {
    width: 100%;
  }

  .gear-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
