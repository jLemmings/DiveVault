<script>
import { defineAsyncComponent } from "vue";
import { licensePdfUrl } from "~/shared/api/endpoints.js";
import { localDate, shortDate } from "~/shared/utils/format.js";
import { MAX_LICENSE_BYTES, bytesToBase64, slugFromName } from "~/shared/utils/settings-profile.js";
import TideLine from "~/shared/components/chart/TideLine.vue";
import SeaSwell from "~/shared/components/chart/SeaSwell.vue";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import ChartDialog from "~/shared/components/chart/ChartDialog.vue";
import AccountNav from "./components/AccountNav.vue";
import NameList from "./components/NameList.vue";
import CardDialog from "./components/CardDialog.vue";
import DetailsDialog from "./components/DetailsDialog.vue";
import { askToConfirm } from "~/shared/composables/confirm.js";

const LicensePdfPreview = defineAsyncComponent(() => import("~/shared/components/LicensePdfPreview.vue"));
const CARD_FIELDS = ["id", "company", "certification_name", "student_number", "certification_date", "instructor_number"];
const FIND_CARDS_FROM = 6;

export default {
  name: "DiverView",
  components: { TideLine, SeaSwell, ChartNote, ChartDialog, AccountNav, NameList, CardDialog, DetailsDialog, LicensePdfPreview },
  props: {
    api: { type: Object, required: true },
    profile: { type: Object, required: true },
    loaded: Boolean,
    loadError: { type: String, default: "" },
    name: { type: String, default: "" },
    email: { type: String, default: "" },
    saveProfile: { type: Function, required: true },
    profileUpdated: { type: Function, required: true }
  },
  emits: ["retry", "password", "sign-out"],
  data() {
    return {
      status: "",
      error: "",
      editingDetails: false,
      editingCard: null,
      cardSaving: false,
      cardError: "",
      cardQuery: "",
      hasPdf: {},
      uploadingId: null,
      attachingId: null,
      pdf: null,
      sharing: { enabled: false, slug: "" },
      sharingSaving: false
    };
  },
  computed: {
    shownEmail() {
      return this.profile.email || this.email;
    },
    cards() {
      return Array.isArray(this.profile.licenses) ? this.profile.licenses : [];
    },
    shownCards() {
      const query = this.cardQuery.trim().toLowerCase();
      if (this.cards.length < FIND_CARDS_FROM || !query) return this.cards;
      return this.cards.filter((card) =>
        [card.certification_name, card.company, card.student_number, card.instructor_number].join(" ").toLowerCase().includes(query)
      );
    },
    cardFinder() {
      return this.cards.length >= FIND_CARDS_FROM;
    },
    publicUrl() {
      const slug = this.profile.public_slug;
      return this.profile.public_dives_enabled && slug ? `${window.location.origin}/public/${slug}` : "";
    },
    // The address as it will read once saved, shown while the name is typed.
    linkPreview() {
      return `${window.location.origin}/public/${slugFromName(this.sharing.slug) || "…"}`;
    },
    slugChanged() {
      return slugFromName(this.sharing.slug) !== (this.profile.public_slug || "");
    }
  },
  watch: {
    profile: {
      immediate: true,
      handler(profile) {
        this.sharing = { enabled: Boolean(profile.public_dives_enabled), slug: profile.public_slug || slugFromName(this.name) };
        this.findPdfs();
      }
    }
  },
  methods: {
    cardDate(value) {
      return localDate(value) && /^\d{4}-\d{2}-\d{2}/.test(value) ? shortDate(value) : value;
    },
    request(...args) {
      return this.api.request(...args);
    },
    // The profile doesn't say which cards have a PDF, so each is asked and only the answer's status is read.
    async findPdfs() {
      for (const card of this.cards) {
        if (card.id in this.hasPdf) continue;
        if (card.pdf) {
          this.hasPdf[card.id] = true;
          continue;
        }
        try {
          const response = await this.api.request(licensePdfUrl(card.id));
          this.hasPdf[card.id] = response.ok;
          response.body?.cancel().catch(() => {});
        } catch {
          // Not knowing only means the card offers "Attach" rather than "Open".
        }
      }
    },
    async run(action, fallback) {
      this.status = "";
      this.error = "";
      try {
        this.status = await action();
      } catch (error) {
        this.error = error?.message || fallback;
      }
    },
    async saveList(key, list) {
      await this.saveProfile({ [key]: list });
      this.status = "List saved.";
    },
    detailsSaved() {
      this.editingDetails = false;
      this.status = "Details saved.";
    },
    async writeCards(list, message) {
      this.cardSaving = true;
      this.cardError = "";
      try {
        await this.saveProfile({ licenses: list.map((card) => Object.fromEntries(CARD_FIELDS.map((key) => [key, card[key] || ""]))) });
        this.editingCard = null;
        this.status = message;
      } catch (error) {
        this.cardError = error?.message || "Could not save the card.";
      } finally {
        this.cardSaving = false;
      }
    },
    saveCard(next) {
      const exists = this.cards.some((card) => card.id === next.id);
      this.writeCards(exists ? this.cards.map((card) => (card.id === next.id ? next : card)) : [...this.cards, next], "Card saved.");
    },
    async removeCard(card) {
      const title = card.certification_name || card.company;
      const confirmed = await askToConfirm({
        title: this.$tx("Remove this card?"),
        body: this.$tx("Remove {card}? This cannot be undone.", { card: title }),
        action: this.$tx("Remove")
      });
      if (!confirmed) return;
      const rest = this.cards.filter((entry) => entry.id !== card.id);
      this.writeCards(rest, "Card removed.");
    },
    attach(card) {
      this.editingCard = null;
      this.attachingId = card.id;
      this.$refs.pdfInput.click();
    },
    async uploadPdf(event) {
      const file = event.target.files?.[0];
      const id = this.attachingId;
      event.target.value = "";
      if (!file || !id) return;
      await this.run(async () => {
        if (file.type !== "application/pdf" && !file.name.toLowerCase().endsWith(".pdf")) throw new Error("Choose a PDF file.");
        if (file.size > MAX_LICENSE_BYTES) throw new Error("The PDF must be 10 MB or smaller.");
        this.uploadingId = id;
        try {
          const profile = await this.api.json(licensePdfUrl(id), {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              filename: file.name,
              content_type: "application/pdf",
              data_b64: bytesToBase64(new Uint8Array(await file.arrayBuffer()))
            })
          });
          this.hasPdf[id] = true;
          this.profileUpdated(profile);
          return "PDF attached.";
        } finally {
          this.uploadingId = null;
        }
      }, "Could not attach the PDF.");
    },
    openPdf(card) {
      this.pdf = { title: card.certification_name || card.company, file: { preview_url: card.pdf?.preview_url || licensePdfUrl(card.id) } };
    },
    // The switch saves at once; a new link name is saved with its own button.
    async saveSharing(enabled = this.sharing.enabled) {
      const before = this.sharing.enabled;
      // What becomes public is said before anything is published.
      if (enabled && !before) {
        const confirmed = await askToConfirm({
          title: this.$tx("Make your logbook public?"),
          body: `${this.$tx("Visitors see your name and, for each dive in your logbook, its date, site, place, depth, time, gas and tank, buddy, guide, conditions and notes.")} ${this.$tx("Imports you haven't reviewed, your gear, cards, email and saved lists stay private.")}`,
          action: this.$tx("Make it public"),
          danger: false
        });
        if (!confirmed) return;
      }
      this.sharing.enabled = enabled;
      this.sharingSaving = true;
      await this.run(async () => {
        const slug = slugFromName(this.sharing.slug);
        if (enabled && !slug) throw new Error("Enter a link name.");
        await this.saveProfile({ public_dives_enabled: enabled, public_slug: slug });
        if (enabled === before) return "Link name saved.";
        return enabled ? "Your logbook is public." : "Your logbook is private.";
      }, "Could not save sharing.");
      if (this.error) this.sharing.enabled = Boolean(this.profile.public_dives_enabled);
      this.sharingSaving = false;
    },
    async copyLink() {
      await this.run(async () => {
        if (!navigator.clipboard?.writeText) throw new Error("Copying isn't available in this browser.");
        await navigator.clipboard.writeText(this.publicUrl);
        return "Link copied.";
      }, "Could not copy the link.");
    }
  }
};
</script>

<template>
  <section class="page">
    <sea-swell />
    <div class="topside">
      <div>
        <h1 class="h1">{{ name }}</h1>
        <p class="soft big wrap-anywhere-text">{{ shownEmail }}</p>
      </div>
      <div class="row">
        <UButton color="neutral" variant="outline" icon="i-lucide-pencil" :disabled="!loaded" @click="editingDetails = true">{{
          $tx("Edit details")
        }}</UButton>
        <UButton color="neutral" variant="outline" icon="i-lucide-key-round" @click="$emit('password')">{{
          $tx("Change password")
        }}</UButton>
        <UButton color="neutral" variant="ghost" icon="i-lucide-log-out" @click="$emit('sign-out')">{{ $tx("Sign out") }}</UButton>
      </div>
    </div>
    <tide-line />
    <account-nav current="diver" />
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

    <section class="mid pad stack">
      <div class="row between">
        <h2 class="h2">{{ $tx("Certification cards") }}</h2>
        <UButton
          v-if="!loaded || cards.length"
          color="neutral"
          variant="outline"
          icon="i-lucide-plus"
          :disabled="!loaded"
          @click="editingCard = { card: null }"
          >{{ $tx("Add a card") }}</UButton
        >
      </div>
      <UFormField v-if="cardFinder" class="max-w-[280px]" :label="$tx('Find a card')"
        ><UInput v-model="cardQuery" type="search" icon="i-lucide-search"
      /></UFormField>
      <div v-if="loaded && !cards.length" class="card flex flex-wrap items-center gap-x-4 gap-y-3">
        <UIcon name="i-lucide-id-card" class="size-8 text-(--act)" aria-hidden="true" />
        <p class="big min-w-0 flex-[1_1_280px]">{{ $tx("Keep your cards here, with the PDF, for the next dive centre that asks") }}</p>
        <UButton icon="i-lucide-plus" @click="editingCard = { card: null }">{{ $tx("Add your first card") }}</UButton>
      </div>
      <ul v-else class="flex flex-wrap items-stretch gap-x-5 gap-y-3">
        <UCard
          v-for="card in shownCards"
          :key="card.id"
          as="li"
          class="cert-card min-h-[226px] max-w-[382px] flex-[1_1_280px] justify-between rounded-[14px] px-6 py-5"
          :ui="{ body: 'stack' }"
        >
          <p class="h2 wrap-anywhere-text">{{ card.certification_name || card.company }}</p>
          <dl class="kv">
            <template v-if="card.company">
              <dt>{{ $tx("Agency") }}</dt>
              <dd>{{ card.company }}</dd>
            </template>
            <template v-if="card.student_number">
              <dt>{{ $tx("Diver no.") }}</dt>
              <dd>{{ card.student_number }}</dd>
            </template>
            <template v-if="card.instructor_number">
              <dt>{{ $tx("Instructor") }}</dt>
              <dd>{{ card.instructor_number }}</dd>
            </template>
            <template v-if="card.certification_date">
              <dt>{{ $tx("Certified") }}</dt>
              <dd>{{ cardDate(card.certification_date) }}</dd>
            </template>
          </dl>
          <div class="row">
            <UButton v-if="hasPdf[card.id]" size="sm" icon="i-lucide-file-text" @click="openPdf(card)">{{ $tx("Open PDF") }}</UButton>
            <UButton
              v-else
              size="sm"
              icon="i-lucide-paperclip"
              :loading="uploadingId === card.id"
              :disabled="uploadingId !== null"
              @click="attach(card)"
            >
              {{ uploadingId === card.id ? $tx("Attaching…") : $tx("Attach PDF") }}
            </UButton>
            <UButton size="sm" color="neutral" variant="ghost" icon="i-lucide-pencil" @click="editingCard = { card }">{{
              $tx("Edit")
            }}</UButton>
          </div>
        </UCard>
      </ul>
      <input ref="pdfInput" hidden type="file" accept="application/pdf,.pdf" @change="uploadPdf" />
    </section>

    <div class="cols pad people items-start gap-5">
      <name-list
        kind="buddy"
        :title="$tx('Buddies')"
        :add-label="$tx('Add a buddy')"
        :empty="$tx('Saved buddies are offered when you log.')"
        :entries="profile.buddies || []"
        :disabled="!loaded"
        :save="(list) => saveList('buddies', list)"
      />
      <name-list
        kind="guide"
        :title="$tx('Guides and instructors')"
        :add-label="$tx('Add a guide')"
        :empty="$tx('Saved guides are offered when you log.')"
        :entries="profile.guides || []"
        :disabled="!loaded"
        :save="(list) => saveList('guides', list)"
      />
      <form class="stack card flex-[1_1_320px]" @submit.prevent="saveSharing()">
        <h2 class="h2">{{ $tx("Public logbook") }}</h2>
        <USwitch
          :model-value="sharing.enabled"
          :loading="sharingSaving"
          :disabled="!loaded || sharingSaving"
          :label="$tx('Anyone with the link can see my dives')"
          @update:model-value="saveSharing"
        />
        <p class="soft small">
          {{
            $tx(
              "Visitors see your name and, for each dive in your logbook, its date, site, place, depth, time, gas and tank, buddy, guide, conditions and notes."
            )
          }}
          {{ $tx("Imports you haven't reviewed, your gear, cards, email and saved lists stay private.") }}
        </p>
        <UFormField :label="$tx('Link name')"><UInput v-model="sharing.slug" autocapitalize="none" :disabled="!loaded" /></UFormField>
        <p class="wrap-anywhere-text text-[14px]" :class="{ soft: !publicUrl || slugChanged }">
          {{ publicUrl && !slugChanged ? publicUrl : linkPreview }}
        </p>
        <div class="row">
          <UButton
            v-if="slugChanged && (sharing.enabled || profile.public_slug)"
            type="submit"
            :loading="sharingSaving"
            :disabled="!loaded"
          >
            {{ sharingSaving ? $tx("Saving…") : $tx("Save link name") }}
          </UButton>
          <template v-if="publicUrl && !slugChanged">
            <UButton color="neutral" variant="outline" icon="i-lucide-copy" @click="copyLink">{{ $tx("Copy link") }}</UButton>
            <UButton
              color="neutral"
              variant="ghost"
              trailing-icon="i-lucide-arrow-up-right"
              :to="publicUrl"
              target="_blank"
              rel="noreferrer"
            >
              {{ $tx("See it") }}
            </UButton>
          </template>
        </div>
      </form>
    </div>

    <details-dialog
      v-if="editingDetails"
      :name="name"
      :email="shownEmail"
      :save="saveProfile"
      @close="editingDetails = false"
      @saved="detailsSaved"
    />
    <card-dialog
      v-if="editingCard"
      :card="editingCard.card"
      :has-pdf="Boolean(editingCard.card && hasPdf[editingCard.card.id])"
      :saving="cardSaving"
      :error="cardError"
      @close="
        editingCard = null;
        cardError = '';
      "
      @save="saveCard"
      @remove="removeCard"
      @attach="attach"
    />
    <chart-dialog v-if="pdf" :title="pdf.title" wide @close="pdf = null">
      <license-pdf-preview :pdf="pdf.file" :authenticated-fetch="request" />
    </chart-dialog>
  </section>
</template>

<style scoped>
.cert-card .kv {
  gap: 2px 12px;
}

/* Room at the foot of the page, above the phone's tab bar. */
.people {
  padding-bottom: 110px;
}

@media (max-width: 700px) {
  .people {
    padding-bottom: 60px;
  }
}
</style>
