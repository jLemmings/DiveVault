// The four places topside. Settings live under the diver's name, which is the fifth tab on a phone.
export const NAV_ITEMS = [
  { id: "logbook", path: "/", label: "Logbook", icon: "i-lucide-book-open", views: ["logbook", "dive", "edit", "create"] },
  { id: "imports", path: "/imports", label: "Imports", icon: "i-lucide-inbox", views: ["imports", "importFile"] },
  { id: "sites", path: "/map", label: "Sites", icon: "i-lucide-map-pin", views: ["sites"] },
  { id: "gear", path: "/equipment", label: "Gear", icon: "i-lucide-wrench", views: ["gear"] }
];

export const ACCOUNT_VIEWS = ["diver", "application"];
