<script>
import { loginWithPassword, registerUser } from "~/shared/composables/auth.js";
import { authStatusUrl } from "~/shared/api/endpoints.js";
import { LOCALES } from "~/i18n/locales.js";
import BrandMark from "~/shared/components/chart/BrandMark.vue";
import DepthWater from "~/shared/components/chart/DepthWater.vue";

export default {
  name: "LoginView",
  components: { BrandMark, DepthWater },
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
  <div class="app arrival">
    <header class="land arrival-top">
      <span class="brand"><brand-mark />DiveVault</span>
      <UFormField class="arrival-language" :label="$tx('Language')">
        <USelect
          :model-value="currentLocale"
          :items="locales.map((language) => ({ value: language.code, label: language.name }))"
          icon="i-lucide-languages"
          @update:model-value="setLocale"
        />
      </UFormField>
    </header>
    <main class="arrival-main">
      <depth-water class="arrival-water">
        <p class="arrival-line">{{ $tx("Your dives, from the surface down.") }}</p>
      </depth-water>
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
        <p v-if="!registering" class="soft small arrival-forgot">
          {{ $tx("Forgot your password? Ask whoever runs this DiveVault to reset it for you.") }}
        </p>
        <UButton v-if="registering || canRegister" color="neutral" variant="ghost" block @click="toggleMode">
          {{ registering ? $tx("I already have an account") : $tx("Create an account") }}
        </UButton>
      </form>
    </main>
  </div>
</template>

<style>
.arrival-top {
  justify-content: space-between;
}

.arrival-language {
  width: 170px;
}

.arrival-language [data-slot="label"] {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
}

/* The water panel and the form side by side: the panel says what DiveVault is, the form lets you in. */
.app.arrival > .arrival-main {
  display: grid;
  flex: 1 0 auto;
  grid-template-columns: minmax(0, 1.25fr) minmax(320px, 1fr);
  align-items: stretch;
  gap: 24px;
  width: 100%;
  max-width: 1200px;
  margin: 0 auto;
  padding: 40px var(--gutter);
}

.app.arrival .arrival-water {
  display: flex;
  min-height: 480px;
  margin: 0;
}

.arrival-water .depth-water-content {
  display: flex;
  align-items: flex-end;
  padding: 40px;
}

.arrival-line {
  max-width: 12ch;
  font-size: clamp(40px, 5vw, 64px);
  font-stretch: 112%;
  font-weight: 760;
  letter-spacing: -0.03em;
  line-height: 1.02;
}

.arrival-form {
  align-self: center;
  gap: 18px;
  min-width: 0;
  padding: 32px;
}

.arrival-form .arrival-submit {
  align-self: stretch;
}

.arrival-forgot {
  margin-top: -6px;
  text-align: center;
}

@media (max-width: 800px) {
  .app.arrival > .arrival-main {
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
    padding-top: 16px;
  }

  .app.arrival .arrival-water {
    min-height: 200px;
  }

  .arrival-water .depth-water-content {
    padding: 24px;
  }

  .arrival-line {
    font-size: 36px;
  }

  .arrival-form {
    padding: 20px;
  }
}
</style>
