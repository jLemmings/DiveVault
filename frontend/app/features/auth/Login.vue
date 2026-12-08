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
      // A recorded dive, as the logbook draws it: x is time across the panel, y is depth in metres.
      // Down to 18.4 m, a slow multilevel climb, three minutes at 5 m, then the surface.
      dive: [
        [4, 0],
        [8, 6.4],
        [12, 13.1],
        [16, 17.2],
        [19, 18.4],
        [25, 17.6],
        [31, 18],
        [37, 15.8],
        [44, 14.2],
        [51, 13.6],
        [57, 11.4],
        [63, 9.2],
        [68, 6.8],
        [71, 5.1],
        [80, 4.9],
        [83, 3.2],
        [86, 0]
      ],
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
    // The panel is drawn 20 m deep, so depth in metres times five is its place on a 0 to 100 scale.
    diveLine() {
      return this.dive.map(([x, depth], index) => `${index ? "L" : "M"}${x} ${depth * 5}`).join("");
    },
    diveBody() {
      return `${this.diveLine}Z`;
    },
    deepest() {
      return this.dive.reduce((deep, point) => (point[1] > deep[1] ? point : deep));
    },
    deepestReading() {
      return new Intl.NumberFormat(this.currentLocale, { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(this.deepest[1]);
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
  <div class="app">
    <header class="land spread">
      <span class="brand"><brand-mark />DiveVault</span>
      <UFormField class="w-[170px]" :label="$tx('Language')" :ui="{ label: 'sr-only' }">
        <USelect
          :model-value="currentLocale"
          :items="locales.map((language) => ({ value: language.code, label: language.name }))"
          icon="i-lucide-languages"
          @update:model-value="setLocale"
        />
      </UFormField>
    </header>
    <main class="arrival">
      <depth-water class="water" :contoured="false">
        <div class="relative min-h-[200px] flex-1 max-[800px]:min-h-[120px]" aria-hidden="true">
          <span
            v-for="depth in [5, 10, 15]"
            :key="depth"
            class="absolute inset-x-0 border-t border-dashed border-(--ink)/12"
            :style="{ top: `${depth * 5}%` }"
          >
            <span class="figure small absolute top-1 right-0 text-(--soft)">{{ depth }} m</span>
          </span>
          <svg class="dive-trace" viewBox="0 0 100 100" preserveAspectRatio="none">
            <path class="trace-body" :d="diveBody" />
            <path class="trace-line" :d="diveLine" />
          </svg>
          <span class="deepest" :style="{ left: `${deepest[0]}%`, top: `${deepest[1] * 5}%` }">
            <span class="figure">{{ deepestReading }} m</span>
          </span>
        </div>
        <p class="headline">{{ $tx("Your dives, from the surface down") }}</p>
      </depth-water>
      <form class="stack card sign-in" @submit.prevent="submit">
        <h1 class="h2 mb-1">{{ registering ? $tx("Create your account") : $tx("Sign in to your logbook") }}</h1>
        <UAlert
          v-if="demoMode"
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
            :type="registering ? 'email' : 'text'"
            inputmode="email"
            autocapitalize="none"
            autocomplete="username"
            required
        /></UFormField>
        <UFormField :label="$tx('Password')"
          ><UInput
            v-model="password"
            :type="showPassword ? 'text' : 'password'"
            :autocomplete="registering ? 'new-password' : 'current-password'"
            :ui="{ trailing: 'pe-1' }"
            required
          >
            <template #trailing>
              <UButton
                color="neutral"
                variant="link"
                size="sm"
                :icon="showPassword ? 'i-lucide-eye-off' : 'i-lucide-eye'"
                :aria-label="showPassword ? $tx('Hide password') : $tx('Show password')"
                :aria-pressed="showPassword"
                @click="showPassword = !showPassword"
              />
            </template> </UInput
        ></UFormField>
        <div class="mt-2 flex flex-col gap-3">
          <UButton type="submit" size="xl" block :loading="loading">{{ submitLabel }}</UButton>
          <p v-if="!registering" class="soft small text-center text-balance">
            {{ $tx("Forgot your password? Ask whoever runs this DiveVault to reset it for you.") }}
          </p>
          <UButton v-if="registering || canRegister" color="neutral" variant="ghost" block @click="toggleMode">
            {{ registering ? $tx("I already have an account") : $tx("Create an account") }}
          </UButton>
        </div>
      </form>
    </main>
  </div>
</template>

<style scoped>
/* The water panel and the form side by side: the panel says what DiveVault is, the form lets you in. */
.arrival {
  display: grid;
  flex: 1 0 auto;
  grid-template-columns: minmax(0, 1.25fr) minmax(320px, 1fr);
  align-content: center;
  align-items: center;
  gap: 32px;
  width: 100%;
  max-width: 1200px;
  margin: 0 auto;
  padding: 40px var(--gutter);
}

/* Tall enough to hold a whole dive, never so tall that the form floats in a field of empty page. */
.water {
  display: flex;
  height: clamp(480px, 72vh, 640px);
  margin: 0;
}

.water :deep(.depth-water-content) {
  display: flex;
  flex: 1;
  flex-direction: column;
  /* Room for the deepest reading, which hangs below the trace. */
  gap: 56px;
  padding: 40px;
}

/* The dive, from the surface at the top edge down to 20 m. */
.dive-trace {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  animation: record 1400ms var(--ease) 120ms both;
}

.trace-body {
  fill: var(--act);
  fill-opacity: 0.12;
}

.trace-line {
  fill: none;
  stroke: var(--act);
  stroke-linejoin: round;
  stroke-linecap: round;
  stroke-width: 2.5;
  vector-effect: non-scaling-stroke;
}

/* The deepest reading, set like the max depth on a dive computer, hanging under the point it names. */
.deepest {
  position: absolute;
  width: 0;
  height: 0;
  animation: reading 240ms var(--ease) 1200ms both;
}

.deepest::before {
  position: absolute;
  top: -4px;
  left: -4px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--act);
  content: "";
}

.deepest .figure {
  position: absolute;
  top: 12px;
  left: -12px;
  color: var(--ink);
  font-size: 20px;
  line-height: 1;
  white-space: nowrap;
}

/* The trace is recorded left to right, once, the way the computer logged it. */
@keyframes record {
  from {
    clip-path: inset(-8px 100% -8px 0);
  }

  to {
    clip-path: inset(-8px -8px -8px 0);
  }
}

@keyframes reading {
  from {
    opacity: 0;
  }
}

.headline {
  max-width: 12ch;
  font-size: clamp(40px, 5vw, 64px);
  font-stretch: 112%;
  font-weight: 560;
  letter-spacing: -0.02em;
  line-height: 1.04;
}

.sign-in {
  padding: 32px;
}

@media (max-width: 800px) {
  .arrival {
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
    padding-top: 16px;
  }

  .water {
    height: 320px;
  }

  .water :deep(.depth-water-content) {
    gap: 44px;
    padding: 24px;
  }

  .deepest .figure {
    font-size: 17px;
  }

  .headline {
    font-size: 32px;
  }

  .sign-in {
    padding: 20px;
  }
}
</style>
