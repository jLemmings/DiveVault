<script>
import { inviteUser } from "~/shared/api/auth.js";
import { requireJson } from "~/shared/api/client.js";
import ChartDialog from "~/shared/components/chart/ChartDialog.vue";
import ChartNote from "~/shared/components/chart/ChartNote.vue";

export default {
  name: "InviteDialog",
  components: { ChartDialog, ChartNote },
  props: { api: { type: Object, required: true } },
  emits: ["close"],
  data() {
    return {
      draft: { email: "", first_name: "", last_name: "", role: "user", expires_in_days: 7 },
      saving: false,
      status: "",
      error: "",
      url: ""
    };
  },
  methods: {
    async submit() {
      this.saving = true;
      this.error = "";
      this.status = "";
      try {
        const email = this.draft.email.trim();
        const payload = await requireJson(await inviteUser(this.api, { ...this.draft, email }));
        const url = String(payload?.invite_url || "");
        this.url = url.startsWith("/") ? `${window.location.origin}${url}` : url;
        this.status = this.$tx("Invitation made for {email}. Send them this link.", { email });
      } catch (error) {
        this.error = error?.message || "Could not create the invitation.";
      } finally {
        this.saving = false;
      }
    },
    async copy() {
      try {
        await navigator.clipboard.writeText(this.url);
        this.status = "Link copied.";
      } catch {
        this.error = "Could not copy the link.";
      }
    }
  }
};
</script>

<template>
  <chart-dialog
    :title="$tx('Invite someone')"
    :intro="$tx('You get a link that works once. DiveVault sends no email.')"
    :busy="saving"
    @close="$emit('close')"
  >
    <form class="stack" @submit.prevent="submit">
      <UFormField :label="$tx('Email')"><UInput v-model="draft.email" type="email" required /></UFormField>
      <div class="form">
        <UFormField :label="$tx('First name')"><UInput v-model.trim="draft.first_name" /></UFormField>
        <UFormField :label="$tx('Last name')"><UInput v-model.trim="draft.last_name" /></UFormField>
        <UFormField :label="$tx('Role')">
          <USelect
            v-model="draft.role"
            :items="[
              { value: 'user', label: $tx('User') },
              { value: 'admin', label: $tx('Admin') }
            ]"
          />
        </UFormField>
        <UFormField :label="$tx('Link works for, days')"
          ><UInput v-model.number="draft.expires_in_days" type="number" min="1" max="30"
        /></UFormField>
      </div>
      <chart-note :status="status" :error="error" />
      <UFormField v-if="url" :label="$tx('Invitation link')"
        ><UInput :model-value="url" readonly @focus="$event.target.select()"
      /></UFormField>
      <div class="row">
        <UButton :color="url ? 'neutral' : 'primary'" :variant="url ? 'outline' : 'solid'" type="submit" :loading="saving">
          {{ saving ? $tx("Saving…") : $tx("Make invitation") }}
        </UButton>
        <UButton v-if="url" icon="i-lucide-copy" @click="copy">{{ $tx("Copy link") }}</UButton>
      </div>
    </form>
  </chart-dialog>
</template>
