<script>
import { loginWithPassword, registerUser } from "~/shared/composables/auth.js";
import { authStatusUrl } from "~/shared/api/endpoints.js";
import { LOCALES } from "~/i18n/locales.js";
import BrandMark from "~/shared/components/chart/BrandMark.vue";
import TideLine from "~/shared/components/chart/TideLine.vue";
import DepthWater from "~/shared/components/chart/DepthWater.vue";
import SeaSwell from "~/shared/components/chart/SeaSwell.vue";

export default {
  name: "LoginView",
  components: { BrandMark, TideLine, DepthWater, SeaSwell },
  props: {
    currentLocale: { type: String, default: "en" },
    setLocale: { type: Function, required: true }
  },
  data() {
    return {
      locales: LOCALES,
      registering: false,
      email: "",
      password: "",
      firstName: "",
      lastName: "",
      showPassword: false,
      inviteToken: new URLSearchParams(window.location.search).get("invite_token") || "",
      authStatus: { bootstrap_registration_open: false, public_registration_open: false, invite: null },
      demoMode: Boolean(window.__APP_CONFIG__?.demoMode),
      loading: false,
      error: "",
      message: ""
    };
  },
  computed: {
    canRegister() {
      return Boolean(this.authStatus.public_registration_open || this.authStatus.invite);
    },
    registerNote() {
      if (this.inviteToken && this.authStatus.invite)
        return this.$tx("This invitation is for {email}.", { email: this.authStatus.invite.email });
      if (this.authStatus.bootstrap_registration_open) return this.$tx("The first account becomes the owner of this DiveVault.");
      return "";
    },
    submitLabel() {
      if (this.loading) return this.registering ? this.$tx("Creating your account…") : this.$tx("Signing in…");
      return this.registering ? this.$tx("Create account") : this.$tx("Sign in");
    }
  },
  mounted() {
    this.loadAuthStatus();
  },
  methods: {
    async loadAuthStatus() {
      try {
        const query = this.inviteToken ? `?invite_token=${encodeURIComponent(this.inviteToken)}` : "";
        const response = await fetch(authStatusUrl(query));
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(payload?.error || "Unable to load sign-in options.");
        this.authStatus = {
          bootstrap_registration_open: Boolean(payload?.bootstrap_registration_open),
          public_registration_open: Boolean(payload?.public_registration_open),
          invite: payload?.invite || null
        };
        const { invite } = this.authStatus;
        if (invite) {
          this.registering = true;
          this.email = invite.email || this.email;
          this.firstName = invite.first_name || this.firstName;
          this.lastName = invite.last_name || this.lastName;
        }
      } catch (error) {
        this.error = error?.message || "Unable to load sign-in options.";
      }
    },
    toggleMode() {
      this.registering = !this.registering;
      this.error = "";
      this.message = "";
    },
    async submit() {
      this.loading = true;
      this.error = "";
      this.message = "";
      try {
        if (this.registering) await this.register();
        else await loginWithPassword(this.email.trim(), this.password);
      } catch (error) {
        this.error = error?.message || "That didn't work. Try again.";
      } finally {
        this.loading = false;
      }
    },
    async register() {
      await registerUser({
        email: this.email.trim(),
        password: this.password,
        first_name: this.firstName.trim(),
        last_name: this.lastName.trim(),
        invite_token: this.inviteToken || undefined
      });
      this.registering = false;
      this.message = "Account created. Sign in with your new credentials.";
      if (this.inviteToken) {
        const url = new URL(window.location.href);
        url.searchParams.delete("invite_token");
        window.history.replaceState(window.history.state, "", url.toString());
        this.inviteToken = "";
        this.authStatus.invite = null;
      }
    }
  }
};
</script>

<template>
  <div class="app shelf arrival">
    <sea-swell tall />
    <header class="land arrival-top">
      <UFormField class="arrival-language" :label="$tx('Language')">
        <USelect
          :model-value="currentLocale"
          :items="locales.map((language) => ({ value: language.code, label: language.name }))"
          icon="i-lucide-languages"
          @update:model-value="setLocale"
        />
      </UFormField>
    </header>
    <div class="arrival-mast">
      <div class="arrival-name">
        <brand-mark />
        <p>DiveVault</p>
      </div>
    </div>
    <tide-line />
    <depth-water class="arrival-water" floor="shelf" height="64px" :contoured="false" />
    <main class="arrival-main">
      <p class="site arrival-line">{{ $tx("Your dives, from the surface down.") }}</p>
      <form class="stack card arrival-form" @submit.prevent="submit">
        <h1 class="h2">{{ registering ? $tx("Create your account") : $tx("Sign in") }}</h1>
        <UAlert
          v-if="demoMode"
          class="arrival-demo"
          color="primary"
          variant="subtle"
          icon="i-lucide-info"
          :title="
            $tx('This is a demo and resets on a schedule. Sign in as {user} with the password {password}.', {
              user: 'admin',
              password: 'admin'
            })
          "
        />
        <p v-if="registering && registerNote">{{ registerNote }}</p>
        <UAlert v-if="message" color="success" variant="subtle" icon="i-lucide-circle-check" role="status" :title="$tx(message)" />
        <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" role="alert" :title="$tx(error)" />
        <div v-if="registering" class="form pair">
          <UFormField :label="$tx('First name')"><UInput v-model="firstName" autocomplete="given-name" /></UFormField>
          <UFormField :label="$tx('Last name')"><UInput v-model="lastName" autocomplete="family-name" /></UFormField>
        </div>
        <!-- The demo signs in as "admin", so this is not an email-type input. -->
        <UFormField :label="$tx('Email')"
          ><UInput
            v-model="email"
            icon="i-lucide-mail"
            :type="registering ? 'email' : 'text'"
            inputmode="email"
            autocapitalize="none"
            autocomplete="username"
            required
        /></UFormField>
        <UFormField :label="$tx('Password')"
          ><UInput
            v-model="password"
            icon="i-lucide-lock"
            :type="showPassword ? 'text' : 'password'"
            :autocomplete="registering ? 'new-password' : 'current-password'"
            required
        /></UFormField>
        <UCheckbox v-model="showPassword" :label="$tx('Show password')" />
        <UButton type="submit" size="xl" block :loading="loading" class="arrival-submit">{{ submitLabel }}</UButton>
        <UButton v-if="registering || canRegister" color="neutral" variant="ghost" block @click="toggleMode">
          {{ registering ? $tx("I already have an account") : $tx("Create an account") }}
        </UButton>
      </form>
    </main>
  </div>
</template>

<style>
.arrival {
  background: var(--shelf);
}

.arrival-top {
  justify-content: flex-end !important;
  padding-top: 22px;
  padding-bottom: 0;
}

.arrival-language {
  width: 170px;
  margin-left: auto;
}

.arrival-mast {
  padding: 34px var(--gutter) 22px;
}

.arrival-name {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 28px;
  max-width: 1040px;
  margin: 0 auto;
}

.arrival-name svg {
  width: 150px;
}

.arrival-name p {
  font-size: clamp(56px, 9vw, 108px);
  font-weight: 800;
  line-height: 1;
}

.arrival-water {
  min-height: 64px;
}

.app.arrival > .arrival-main {
  flex: 1 0 auto;
  flex-direction: row;
  flex-wrap: wrap;
  align-content: flex-start;
  align-items: flex-start;
  gap: 34px 90px;
  width: 100%;
  max-width: 1120px;
  margin: 0 auto;
  padding: 56px var(--gutter) 90px;
}

.arrival-line {
  flex: 1 1 300px;
  font-size: 44px;
  font-weight: 700;
  line-height: 1.12;
}

.arrival-form {
  flex: 1 1 300px;
  gap: 18px;
  min-width: 0;
}

.arrival-form .arrival-submit {
  align-self: stretch;
}

@media (max-width: 700px) {
  .arrival-mast {
    padding-top: 8px;
    padding-bottom: 12px;
  }

  .arrival-name svg {
    width: 88px;
  }

  .app.arrival > .arrival-main {
    gap: 22px;
    padding-top: 26px;
  }

  .arrival-line {
    flex-basis: 100%;
    font-size: 30px;
  }

  .arrival-form {
    flex-basis: 100%;
  }
}
</style>
