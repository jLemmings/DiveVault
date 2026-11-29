import { initializeAuth } from "~/shared/composables/auth.js";
import { installI18n } from "~/i18n/index.js";

async function loadAppConfig() {
  if (window.__APP_CONFIG__) return;
  await new Promise((resolve) => {
    const script = document.createElement("script");
    script.src = "/config.js";
    script.async = false;
    script.onload = resolve;
    script.onerror = resolve;
    document.head.appendChild(script);
  });
  window.__APP_CONFIG__ = window.__APP_CONFIG__ || { authEnabled: true, demoMode: false };
}

// A required field only shows its warning once the diver has been in it and left, or tried to send its form.
function trackTouchedFields() {
  document.addEventListener("focusout", (event) => {
    event.target?.closest?.(".field")?.setAttribute("data-touched", "");
  });
  document.addEventListener(
    "submit",
    (event) => {
      event.target?.setAttribute?.("data-tried", "");
    },
    true
  );
  document.addEventListener(
    "click",
    (event) => {
      const button = event.target?.closest?.("button[type=submit], button:not([type])");
      button?.form?.setAttribute("data-tried", "");
    },
    true
  );
}

export default defineNuxtPlugin(async (nuxtApp) => {
  trackTouchedFields();
  await loadAppConfig();
  await initializeAuth();
  installI18n(nuxtApp);
});
