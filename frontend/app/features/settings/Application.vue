<script>
import { askToConfirm } from "~/shared/composables/confirm.js";
import { API_ENDPOINTS } from "~/shared/api/endpoints.js";
import { apiError, parseJson } from "~/shared/api/client.js";
import { normalizeRequiredLogbookFields, logbookRequirementFieldOptions } from "~/shared/utils/core.js";
import { formatNumber } from "~/shared/utils/format.js";
import { LOCALES } from "~/i18n/locales.js";
import TideLine from "~/shared/components/chart/TideLine.vue";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import AccountNav from "./components/AccountNav.vue";
import UserAccess from "./components/UserAccess.vue";
import packageJson from "../../../package.json";

const THEMES = [
  { value: "dark", label: "Night chart" },
  { value: "light", label: "Day chart" },
  { value: "system", label: "Follow the system" }
];
const SHOWABLE = ["weather_description", "visibility", "wetsuit_description", "weight_description"];
const LONG_REQUEST_MS = 120000;

function megabytes(bytes) {
  return `${formatNumber(Number(bytes) / (1024 * 1024), 1)} MB`;
}

function downloadName(disposition, fallback) {
  const match = /filename="?([^";]+)"?/i.exec(disposition || "");
  return match?.[1] || fallback;
}

export default {
  name: "ApplicationSettingsView",
  components: { TideLine, ChartNote, AccountNav, UserAccess },
  props: {
    api: { type: Object, required: true },
    profile: { type: Object, required: true },
    loaded: Boolean,
    loadError: { type: String, default: "" },
    canManageUsers: Boolean,
    locale: { type: String, default: "en" },
    theme: { type: String, default: "dark" },
    saveProfile: { type: Function, required: true },
    reloadAccount: { type: Function, required: true }
  },
  emits: ["retry", "locale", "theme"],
  data() {
    return {
      locales: LOCALES,
      themes: THEMES,
      version: packageJson.version,
      pending: null,
      restorePlan: null,
      busy: "",
      status: "",
      error: ""
    };
  },
  computed: {
    themeIcon() {
      return { light: "i-lucide-sun", dark: "i-lucide-moon" }[this.theme] || "i-lucide-monitor";
    },
    choices() {
      return this.pending || this.profile;
    },
    required() {
      return normalizeRequiredLogbookFields(this.choices.required_logbook_fields);
    },
    displayed() {
      return Array.isArray(this.choices.logbook_display_fields) ? this.choices.logbook_display_fields : [];
    },
    requirementOptions() {
      return logbookRequirementFieldOptions.map(({ key, label }) => ({ key, label: key === "site" ? "Site" : label }));
    },
    displayOptions() {
      return this.requirementOptions.filter((option) => SHOWABLE.includes(option.key));
    }
  },
  methods: {
    // These ticks save as they change, so there is no button to forget.
    async saveChoice(changes) {
      this.pending = { ...this.profile, ...changes };
      this.status = "";
      this.error = "";
      try {
        await this.saveProfile(changes);
        this.status = "Saved.";
      } catch (error) {
        this.error = error?.message || "Could not save that choice.";
      } finally {
        this.pending = null;
      }
    },
    toggleRequired(key) {
      const next = new Set([...this.required, "site"]);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      this.saveChoice({
        required_logbook_fields: this.requirementOptions.map((option) => option.key).filter((option) => next.has(option))
      });
    },
    toggleDisplayed(key) {
      const next = new Set(this.displayed);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      this.saveChoice({ logbook_display_fields: SHOWABLE.filter((option) => next.has(option)) });
    },
    async run(kind, action, fallback) {
      this.busy = kind;
      this.status = "";
      this.error = "";
      try {
        this.status = await action();
      } catch (error) {
        this.error = error?.message || fallback;
      } finally {
        this.busy = "";
      }
    },
    download(kind) {
      const files = {
        csv: [API_ENDPOINTS.exportsCsv, "divevault-dives.csv"],
        pdf: [API_ENDPOINTS.exportsPdf, "divevault-dives.pdf"],
        backup: [API_ENDPOINTS.backupExport, "divevault-backup.zip"]
      };
      const [url, fallback] = files[kind];
      return this.run(
        kind,
        async () => {
          const response = await this.api.request(url, {}, { timeoutMs: LONG_REQUEST_MS });
          if (!response.ok) throw apiError(await parseJson(response), response);
          if (kind === "backup" && !(await this.keepUnrestorableBackup(response.headers))) return "";
          const objectUrl = URL.createObjectURL(await response.blob());
          const link = document.createElement("a");
          link.href = objectUrl;
          link.download = downloadName(response.headers.get("Content-Disposition"), fallback);
          document.body.append(link);
          link.click();
          link.remove();
          URL.revokeObjectURL(objectUrl);
          return "Downloaded.";
        },
        "Could not make the download."
      );
    },
    // The server says when it could not restore the backup it just packed, so
    // this warns before the file is saved rather than when it is needed.
    async keepUnrestorableBackup(headers) {
      if (headers.get("X-DiveVault-Backup-Restorable") !== "false") return true;
      return askToConfirm({
        title: this.$tx("This server can't restore this backup"),
        body: this.$tx(
          "The backup unpacks to {size}. This server restores backups of up to {upload} uploaded and {limit} unpacked. Keep it, and raise MAX_BACKUP_IMPORT_BYTES and MAX_BACKUP_EXPANDED_BYTES before restoring it.",
          {
            size: megabytes(headers.get("X-DiveVault-Backup-Expanded-Bytes")),
            upload: megabytes(headers.get("X-DiveVault-Backup-Max-Import-Bytes")),
            limit: megabytes(headers.get("X-DiveVault-Backup-Max-Expanded-Bytes"))
          }
        ),
        action: this.$tx("Download anyway"),
        danger: false
      });
    },
    sendBackup(plan, mode) {
      return this.api.json(
        `${API_ENDPOINTS.backupImport}?mode=${mode}`,
        { method: "POST", headers: { "Content-Type": plan.type }, body: plan.file },
        { timeoutMs: LONG_REQUEST_MS }
      );
    },
    // A chosen backup is first checked without changing anything, so the
    // choice between adding and replacing is made knowing what each does.
    async restore(event) {
      const file = event.target.files?.[0];
      event.target.value = "";
      if (!file) return undefined;
      const type = file.name.toLowerCase().endsWith(".json") ? "application/json" : "application/zip";
      this.restorePlan = null;
      return this.run(
        "restore",
        async () => {
          const payload = await this.sendBackup({ file, type }, "preview");
          this.restorePlan = { file, type, summary: payload?.summary || {} };
          return "";
        },
        "Could not read that backup."
      );
    },
    async applyRestore(mode) {
      const plan = this.restorePlan;
      if (!plan) return undefined;
      if (mode === "replace") {
        const removed = Number(plan.summary.replace?.dives_removed ?? 0);
        const confirmed = await askToConfirm({
          title: this.$tx("Replace your data with the backup?"),
          body: this.$tn(
            removed,
            "Your dives, lists, gear and card PDFs will match {file}. {count} dive that isn't in the backup will be deleted. This cannot be undone.",
            "Your dives, lists, gear and card PDFs will match {file}. {count} dives that aren't in the backup will be deleted. This cannot be undone.",
            { file: plan.file.name }
          ),
          action: this.$tx("Replace with the backup")
        });
        if (!confirmed) return undefined;
      }
      return this.run(
        "restore",
        async () => {
          const payload = await this.sendBackup(plan, mode);
          this.restorePlan = null;
          await this.reloadAccount();
          if (mode === "replace") return "Your data now matches the backup.";
          const count = Number(payload?.summary?.dives_inserted ?? 0);
          return this.$tn(count, "Backup restored, with {count} dive added.", "Backup restored, with {count} dives added.");
        },
        "Could not restore that backup."
      );
    }
  }
};
</script>

<template>
  <section class="page">
    <div class="topside">
      <h1 class="h1">{{ $tx("Application, data and access") }}</h1>
    </div>
    <tide-line />
    <account-nav current="application" />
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
    <chart-note :status="status" :error="error" />

    <section class="pad cols items-start gap-5">
      <div class="stack card flex-[1_1_260px]">
        <h2 class="h2">{{ $tx("On this device") }}</h2>
        <UFormField :label="$tx('Language')">
          <USelect
            :model-value="locale"
            icon="i-lucide-languages"
            :items="locales.map((language) => ({ value: language.code, label: language.name }))"
            @update:model-value="$emit('locale', $event)"
          />
        </UFormField>
        <UFormField :label="$tx('Theme')">
          <USelect
            :model-value="theme"
            :icon="themeIcon"
            :items="themes.map((option) => ({ value: option.value, label: $tx(option.label) }))"
            @update:model-value="$emit('theme', $event)"
          />
        </UFormField>
      </div>
      <fieldset class="card flex-[1_1_300px]" :disabled="!loaded || pending !== null">
        <legend class="h2 float-left w-full pb-2.5">{{ $tx("Required to log a dive") }}</legend>
        <div class="clear-both grid grid-cols-2 gap-x-3">
          <UCheckbox
            v-for="option in requirementOptions"
            :key="option.key"
            :model-value="option.key === 'site' || required.includes(option.key)"
            :disabled="option.key === 'site'"
            :label="$tx(option.label)"
            @update:model-value="toggleRequired(option.key)"
          />
        </div>
      </fieldset>
      <fieldset class="card flex-[1_1_300px]" :disabled="!loaded || pending !== null">
        <legend class="h2 float-left w-full pb-2.5">{{ $tx("Show in the logbook") }}</legend>
        <div class="clear-both grid grid-cols-2 gap-x-3">
          <UCheckbox
            v-for="option in displayOptions"
            :key="option.key"
            :model-value="displayed.includes(option.key)"
            :label="$tx(option.label)"
            @update:model-value="toggleDisplayed(option.key)"
          />
        </div>
        <USwitch
          class="pt-2"
          :model-value="choices.equipment_selection_enabled !== false"
          :label="$tx('Let me pick gear when I log')"
          @update:model-value="saveChoice({ equipment_selection_enabled: $event })"
        />
      </fieldset>
    </section>

    <section class="pad cols items-start gap-5">
      <div class="stack card flex-[1_1_290px]">
        <h2 class="h2">{{ $tx("Take your dives with you") }}</h2>
        <p>{{ $tx("The CSV has one row for every recorded sample. The PDF is a one-page summary of up to 33 dives.") }}</p>
        <div class="row">
          <UButton color="neutral" variant="outline" icon="i-lucide-file-spreadsheet" :disabled="Boolean(busy)" @click="download('csv')">{{
            $tx("Download CSV")
          }}</UButton>
          <UButton color="neutral" variant="outline" icon="i-lucide-file-text" :disabled="Boolean(busy)" @click="download('pdf')">{{
            $tx("Download PDF")
          }}</UButton>
        </div>
      </div>
      <div class="stack card flex-[1_1_290px]">
        <h2 class="h2">{{ $tx("Back up") }}</h2>
        <p>{{ $tx("One ZIP with your dives, lists, gear and card PDFs. It leaves out passwords and other users.") }}</p>
        <div class="row">
          <UButton icon="i-lucide-archive" :loading="busy === 'backup'" :disabled="Boolean(busy)" @click="download('backup')">
            {{ busy === "backup" ? $tx("Packing…") : $tx("Download backup") }}
          </UButton>
        </div>
      </div>
      <div class="stack card flex-[1_1_290px]">
        <h2 class="h2">{{ $tx("Restore") }}</h2>
        <p>{{ $tx("Shows what a backup holds before anything changes. Then you add what's missing, or replace your data with it.") }}</p>
        <div v-if="!restorePlan" class="row">
          <UButton
            color="neutral"
            variant="outline"
            icon="i-lucide-upload"
            :loading="busy === 'restore'"
            :disabled="Boolean(busy)"
            @click="$refs.backup.click()"
          >
            {{ busy === "restore" ? $tx("Reading…") : $tx("Choose a backup") }}
          </UButton>
          <input ref="backup" hidden type="file" accept=".zip,.json,application/zip,application/json" @change="restore" />
        </div>
        <section v-else class="stack" :aria-label="$tx('What this backup holds')">
          <p class="wrap-anywhere-text font-semibold">{{ restorePlan.file.name }}</p>
          <dl class="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 [&_dd]:text-right [&_dd]:tabular-nums">
            <dt>{{ $tx("Dives in the backup") }}</dt>
            <dd>{{ restorePlan.summary.dives_in_backup ?? 0 }}</dd>
            <dt>{{ $tx("New to this logbook") }}</dt>
            <dd>{{ restorePlan.summary.dives_inserted ?? 0 }}</dd>
            <dt>{{ $tx("Already in this logbook") }}</dt>
            <dd>{{ restorePlan.summary.dives_existing ?? 0 }}</dd>
            <template v-if="restorePlan.summary.dives_conflicting">
              <dt>{{ $tx("Recorded differently in the backup") }}</dt>
              <dd>{{ restorePlan.summary.dives_conflicting }}</dd>
            </template>
            <dt>{{ $tx("New gear and list entries") }}</dt>
            <dd>{{ (restorePlan.summary.equipment_imported ?? 0) + (restorePlan.summary.profile_entries_imported ?? 0) }}</dd>
            <dt class="soft">{{ $tx("Dives a replace deletes") }}</dt>
            <dd class="soft">{{ restorePlan.summary.replace?.dives_removed ?? 0 }}</dd>
            <dt class="soft">{{ $tx("Gear a replace deletes") }}</dt>
            <dd class="soft">{{ restorePlan.summary.replace?.equipment_removed ?? 0 }}</dd>
          </dl>
          <p class="soft small">{{ $tx("Adding keeps everything you have. Replacing makes your account match the backup.") }}</p>
          <div class="row">
            <UButton icon="i-lucide-plus" :loading="busy === 'restore'" :disabled="Boolean(busy)" @click="applyRestore('merge')">
              {{ $tx("Add what's missing") }}
            </UButton>
            <UButton color="error" variant="outline" :disabled="Boolean(busy)" @click="applyRestore('replace')">
              {{ $tx("Replace with the backup") }}
            </UButton>
            <UButton color="neutral" variant="ghost" :disabled="Boolean(busy)" @click="restorePlan = null">{{ $tx("Cancel") }}</UButton>
          </div>
        </section>
      </div>
    </section>

    <user-access v-if="canManageUsers" :api="api" />
    <p class="soft small mt-auto px-(--gutter) pt-2 pb-4">DiveVault v{{ version }}</p>
  </section>
</template>
