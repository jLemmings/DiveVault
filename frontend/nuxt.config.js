import { statfsSync } from "node:fs";
import path from "node:path";
import { defineNuxtConfig } from "nuxt/config";
import { DEFAULT_LOCALE, NUXT_LOCALES } from "./app/i18n/locales.js";
import { PRERENDER_ROUTES } from "./app/routing/routes.js";

const repoRoot = path.resolve(__dirname, "..");
// A Windows folder mounted into Linux (dev container, WSL) is a 9p file system, which passes on no change
// events, so there the dev server has to poll. Everywhere else it keeps the native watchers.
const V9FS_MAGIC = 0x01021997;
const needsPolling = process.platform === "linux" && statfsSync(__dirname).type === V9FS_MAGIC;
const apiTarget = process.env.VITE_API_PROXY_TARGET || "http://127.0.0.1:8000";

export default defineNuxtConfig({
  compatibilityDate: "2026-07-02",
  ssr: false,
  app: {
    rootId: "app",
    head: {
      title: "DiveVault",
      meta: [
        { name: "viewport", content: "width=device-width, initial-scale=1" },
        { name: "referrer", content: "strict-origin-when-cross-origin" }
      ]
    }
  },
  // Fonts are bundled and self-hosted: no third-party requests (privacy) and
  // compatible with the backend's strict Content-Security-Policy.
  css: ["~/assets/fonts.css", "~/assets/styles.css"],
  alias: {
    "#features": path.resolve(__dirname, "app/features"),
    "#i18n": path.resolve(__dirname, "app/i18n"),
    "#routing": path.resolve(__dirname, "app/routing"),
    "#shared": path.resolve(__dirname, "app/shared")
  },
  modules: ["@nuxt/ui", "@nuxtjs/i18n"],
  ui: {
    fonts: false,
    // The app keeps its own light/dark choice (data-theme on <html>); Nuxt UI follows it from styles.css.
    colorMode: false
  },
  // Bundle the icons Nuxt UI uses instead of fetching them from the public
  // Iconify API at runtime (privacy, offline use and a strict CSP).
  icon: {
    provider: "none",
    fallbackToApi: false,
    clientBundle: {
      scan: true,
      icons: [
        "lucide:archive",
        "lucide:arrow-down",
        "lucide:arrow-down-to-line",
        "lucide:arrow-down-wide-narrow",
        "lucide:arrow-left",
        "lucide:arrow-right",
        "lucide:arrow-up",
        "lucide:arrow-up-narrow-wide",
        "lucide:arrow-up-right",
        "lucide:book-open",
        "lucide:check",
        "lucide:chevron-down",
        "lucide:chevron-left",
        "lucide:chevron-right",
        "lucide:chevron-up",
        "lucide:chevrons-left",
        "lucide:chevrons-right",
        "lucide:circle-alert",
        "lucide:circle-check",
        "lucide:circle-user",
        "lucide:circle-x",
        "lucide:columns-3",
        "lucide:copy",
        "lucide:copy-check",
        "lucide:download",
        "lucide:ellipsis",
        "lucide:eye",
        "lucide:eye-off",
        "lucide:file",
        "lucide:file-spreadsheet",
        "lucide:file-text",
        "lucide:folder",
        "lucide:folder-open",
        "lucide:grip-vertical",
        "lucide:hash",
        "lucide:inbox",
        "lucide:info",
        "lucide:key-round",
        "lucide:languages",
        "lucide:lightbulb",
        "lucide:loader-circle",
        "lucide:lock",
        "lucide:log-in",
        "lucide:log-out",
        "lucide:mail",
        "lucide:map",
        "lucide:map-pin",
        "lucide:menu",
        "lucide:minus",
        "lucide:monitor",
        "lucide:moon",
        "lucide:panel-left-close",
        "lucide:panel-left-open",
        "lucide:paperclip",
        "lucide:pause",
        "lucide:pencil",
        "lucide:play",
        "lucide:plus",
        "lucide:refresh-cw",
        "lucide:rotate-ccw",
        "lucide:search",
        "lucide:send",
        "lucide:sliders-horizontal",
        "lucide:square",
        "lucide:star",
        "lucide:sun",
        "lucide:terminal",
        "lucide:timer",
        "lucide:trash-2",
        "lucide:triangle-alert",
        "lucide:upload",
        "lucide:user",
        "lucide:user-plus",
        "lucide:wind",
        "lucide:wrench",
        "lucide:x"
      ]
    }
  },
  appConfig: {
    ui: {
      colors: { primary: "sky", neutral: "slate", error: "red" },
      button: { defaultVariants: { color: "primary", variant: "solid", size: "md" } },
      input: { slots: { root: "w-full" }, defaultVariants: { size: "lg" } },
      select: { slots: { base: "w-full" }, defaultVariants: { size: "lg" } },
      selectMenu: { slots: { base: "w-full" }, defaultVariants: { size: "lg" } },
      textarea: { slots: { root: "w-full" }, defaultVariants: { size: "lg" } },
      inputMenu: { slots: { root: "w-full" }, defaultVariants: { size: "lg" } },
      formField: { slots: { label: "text-muted font-medium" } }
    }
  },
  i18n: {
    defaultLocale: DEFAULT_LOCALE,
    strategy: "no_prefix",
    detectBrowserLanguage: false,
    langDir: "locales",
    locales: NUXT_LOCALES,
    experimental: {
      prerenderMessages: true
    }
  },
  postcss: {
    plugins: {
      "@tailwindcss/postcss": {},
      autoprefixer: {}
    }
  },
  // Nuxt hands these options to Vite's watcher as well as its own.
  watchers: needsPolling ? { chokidar: { usePolling: true, interval: 500, binaryInterval: 2000 } } : {},
  devtools: { enabled: false },
  typescript: { shim: false },
  vite: {
    envDir: repoRoot,
    server: {
      proxy: {
        "/config.js": { target: apiTarget, changeOrigin: true },
        "/api": { target: apiTarget, changeOrigin: true },
        "/health": { target: apiTarget, changeOrigin: true }
      }
    }
  },
  nitro: {
    prerender: {
      routes: PRERENDER_ROUTES
    },
    output: {
      publicDir: path.resolve(__dirname, "dist")
    }
  }
});
