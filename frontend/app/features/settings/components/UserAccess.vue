<script>
import { askToConfirm } from "~/shared/composables/confirm.js";
import { fetchAuthSettings, fetchUsers, updateAuthSettings } from "~/shared/api/auth.js";
import { requireJson } from "~/shared/api/client.js";
import { userUrl } from "~/shared/api/endpoints.js";
import { parseDate } from "~/shared/utils/core.js";
import { dayMonthLong } from "~/shared/utils/format.js";
import ChartNote from "~/shared/components/chart/ChartNote.vue";
import InviteDialog from "./InviteDialog.vue";
import UserDialog from "./UserDialog.vue";

export default {
  name: "UserAccess",
  components: { ChartNote, InviteDialog, UserDialog },
  props: { api: { type: Object, required: true } },
  data() {
    return {
      users: [],
      ownerId: "",
      registrationOpen: false,
      loaded: false,
      busy: false,
      inviting: false,
      editing: null,
      status: "",
      error: ""
    };
  },
  mounted() {
    this.load();
  },
  computed: {
    userColumns() {
      return [
        { id: "name", header: this.$tx("Name") },
        { id: "email", header: this.$tx("Email") },
        { id: "role", header: this.$tx("Role") },
        { id: "seen", header: this.$tx("Last signed in") },
        { id: "actions", header: "", meta: { class: { td: "text-right" } } }
      ];
    }
  },
  methods: {
    initialsOf(user) {
      const words = this.fullName(user).split(/\s+/).filter(Boolean);
      return (words.length > 1 ? words[0][0] + words[words.length - 1][0] : (words[0] || "?").slice(0, 2)).toUpperCase();
    },
    async load() {
      this.error = "";
      try {
        const [settings, list] = await Promise.all([fetchAuthSettings(this.api).then(requireJson), fetchUsers(this.api).then(requireJson)]);
        this.registrationOpen = Boolean(settings?.public_registration_enabled);
        this.ownerId = settings?.owner_user_id || "";
        this.users = Array.isArray(list?.users) ? list.users : [];
        this.loaded = true;
      } catch (error) {
        this.error = error?.message || "Could not load who can sign in.";
      }
    },
    async run(action, message) {
      this.busy = true;
      this.status = "";
      this.error = "";
      try {
        await action();
        this.status = message;
        return true;
      } catch (error) {
        this.error = error?.message || "That change could not be saved.";
        return false;
      } finally {
        this.busy = false;
      }
    },
    // The switch moves at once and moves back if the server says no.
    async setRegistration(value) {
      const open = Boolean(value);
      const before = this.registrationOpen;
      this.registrationOpen = open;
      const saved = await this.run(
        async () => requireJson(await updateAuthSettings(this.api, { public_registration_enabled: open })),
        open ? "Anyone can register now." : "Registration is by invitation only."
      );
      if (!saved) this.registrationOpen = before;
    },
    async setActive(user) {
      const saved = await this.run(
        () =>
          this.api.json(userUrl(user.id), {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ is_active: !user.is_active })
          }),
        user.is_active ? "Account deactivated." : "Account reactivated."
      );
      if (saved) await this.load();
    },
    async remove(user) {
      const confirmed = await askToConfirm({
        title: this.$tx("Delete this account?"),
        body: this.$tx("Delete {email} and their data? This cannot be undone.", { email: user.email }),
        action: this.$tx("Delete account")
      });
      if (!confirmed) return;
      const saved = await this.run(() => this.api.json(userUrl(user.id), { method: "DELETE" }), "Account deleted.");
      if (saved) await this.load();
    },
    async accountSaved(message) {
      this.editing = null;
      await this.load();
      this.status = message;
    },
    roleOf(user) {
      if (user.id === this.ownerId) return this.$tx("Owner");
      const role = user.role === "admin" ? this.$tx("Admin") : this.$tx("User");
      return user.is_active ? role : this.$tx("{role}, deactivated", { role });
    },
    lastSeen(user) {
      const date = parseDate(user.last_login_at);
      if (!date) return this.$tx("Never");
      return date.toDateString() === new Date().toDateString() ? this.$tx("Today") : dayMonthLong(user.last_login_at);
    },
    fullName(user) {
      return [user.first_name, user.last_name].filter(Boolean).join(" ") || user.email;
    }
  }
};
</script>

<template>
  <section>
    <chart-note :status="status" :error="error" />
    <div class="pad stack">
      <div class="row between">
        <div>
          <h2 class="h2">{{ $tx("Who can sign in") }}</h2>
          <p class="soft">{{ $tx("Only you see this, as the owner of this DiveVault.") }}</p>
        </div>
        <div class="row">
          <UCheckbox
            :model-value="registrationOpen"
            :disabled="!loaded || busy"
            @update:model-value="setRegistration"
            :label="$tx('Anyone can register')"
          />
          <UButton color="neutral" variant="outline" icon="i-lucide-send" @click="inviting = true">{{ $tx("Invite someone") }}</UButton>
          <UButton icon="i-lucide-user-plus" @click="editing = { user: null }">{{ $tx("Create an account") }}</UButton>
        </div>
      </div>
      <UButton v-if="!loaded && error" color="neutral" variant="outline" icon="i-lucide-rotate-ccw" class="self-start" @click="load">{{
        $tx("Try again")
      }}</UButton>
      <UTable v-if="loaded" class="card flush" :data="users" :columns="userColumns" :ui="{ base: 'folds' }">
        <template #name-cell="{ row }">
          <UUser :name="fullName(row.original)" :avatar="{ text: initialsOf(row.original), size: 'sm' }" />
        </template>
        <template #email-cell="{ row }"
          ><span class="phone-label">{{ $tx("Email") }}</span
          >{{ row.original.email }}</template
        >
        <template #role-cell="{ row }">
          <span class="phone-label">{{ $tx("Role") }}</span>
          <UBadge :color="row.original.id === ownerId ? 'primary' : 'neutral'" variant="soft">{{ roleOf(row.original) }}</UBadge>
        </template>
        <template #seen-cell="{ row }"
          ><span class="phone-label">{{ $tx("Last signed in") }}</span
          >{{ lastSeen(row.original) }}</template
        >
        <template #actions-header
          ><span class="sr-only">{{ $tx("Actions") }}</span></template
        >
        <template #actions-cell="{ row }">
          <span v-if="row.original.id === ownerId" class="soft">{{ $tx("Can't be removed") }}</span>
          <span v-else class="line-actions-inner">
            <UButton
              color="neutral"
              variant="ghost"
              size="sm"
              icon="i-lucide-pencil"
              :disabled="busy"
              @click="editing = { user: row.original }"
            >
              {{ $tx("Edit") }}
            </UButton>
            <UButton
              color="neutral"
              variant="ghost"
              size="sm"
              :icon="row.original.is_active ? 'i-lucide-pause' : 'i-lucide-play'"
              :disabled="busy"
              @click="setActive(row.original)"
            >
              {{ row.original.is_active ? $tx("Deactivate") : $tx("Reactivate") }}
            </UButton>
            <UButton color="error" variant="ghost" size="sm" icon="i-lucide-trash-2" :disabled="busy" @click="remove(row.original)">
              {{ $tx("Delete") }}
            </UButton>
          </span>
        </template>
      </UTable>
    </div>
    <invite-dialog v-if="inviting" :api="api" @close="inviting = false" />
    <user-dialog v-if="editing" :api="api" :user="editing.user" @close="editing = null" @saved="accountSaved" />
  </section>
</template>
