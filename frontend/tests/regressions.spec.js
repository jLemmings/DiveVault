import { expect, test } from "@playwright/test";
import { readFileSync } from "node:fs";

import { isNightDive, pressureRange } from "../app/shared/utils/core.js";
import { baseData, buildDive, clone, gotoAndWait, installAppMocks } from "./helpers/app-fixtures.js";

// Regression tests for bugs found in the December 2026 review. Each test names
// the behaviour that used to break.

function requestBody(page, method, pathname) {
  return page
    .waitForRequest((request) => request.method() === method && new URL(request.url()).pathname === pathname)
    .then((request) => request.postDataJSON());
}

function mainNav(page) {
  return page.getByRole("navigation", { name: "Main" }).filter({ visible: true });
}

test.beforeEach(async ({ page }) => {
  await page.route("https://server.arcgisonline.com/**", (route) => route.abort());
});

test("loads every dive when the logbook is longer than one server page", async ({ page }) => {
  const data = baseData();
  // 250 committed dives; the server returns at most 200 per request.
  data.dives = Array.from({ length: 250 }, (_, index) =>
    buildDive({
      id: 1000 + index,
      site: `Site ${index}`,
      status: "complete",
      samples: [],
      started_at: new Date(Date.UTC(2025, 0, 1, 9) + index * 86400000).toISOString()
    })
  );
  const offsets = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.pathname === "/api/dives" && request.method() === "GET") offsets.push(url.searchParams.get("offset"));
  });
  await installAppMocks(page, { data });

  // The oldest dive is only on the second page.
  await gotoAndWait(page, "/logs/1000");
  await expect(page.getByRole("heading", { name: "Site 0" })).toBeVisible();
  await expect(page.getByText(/^Dive 1, /).first()).toBeVisible();
  expect(offsets).toContain("200");

  await gotoAndWait(page, "/");
  await expect(page.getByText(/Your latest/)).toHaveCount(0);
  await expect(page.getByText(/250 dives/).first()).toBeVisible();
});

test("deleting a dive does not switch the logbook to 'Your latest' dives", async ({ page }) => {
  const data = baseData();
  data.dives.push(buildDive({ id: 102, site: "House Reef", status: "complete", started_at: "2026-03-16T09:00:00Z" }));
  await installAppMocks(page, { data });
  await gotoAndWait(page, "/logs/102");

  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("menuitem", { name: "Delete dive" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Delete dive" }).click();
  await expect(page.getByText("Dive deleted.")).toBeVisible();
  await expect(page).toHaveURL(/\/$/);
  // 101 is the only committed dive left; the headline must count it, not say "Your latest".
  await expect(page.getByText("1 dive, 53 minutes underwater")).toBeVisible();
  await expect(page.getByText(/Your latest/)).toHaveCount(0);
});

test("a dive list read that started before a commit does not bring the import back", async ({ page }) => {
  await installAppMocks(page);
  await gotoAndWait(page, "/map");

  // The read that starts on the way to Imports is held back and then answers
  // with the list as it was before the commit.
  const stale = baseData().dives;
  let release;
  const gate = new Promise((resolve) => (release = resolve));
  let held = false;
  await page.route(
    (url) => url.pathname === "/api/dives",
    async (route) => {
      if (route.request().method() !== "GET" || held) {
        await route.fallback();
        return;
      }
      held = true;
      await gate;
      await route.fulfill({ json: { dives: clone(stale), limit: 200, offset: 0, total: stale.length } });
    }
  );

  await mainNav(page)
    .getByRole("link", { name: /Imports/ })
    .click();
  await expect(page).toHaveURL(/\/imports$/);
  await page.getByLabel("Where was it? Required").fill("House Reef");
  await page.getByRole("button", { name: "Add to logbook", exact: true }).click();
  await expect(page.getByText("House Reef is in your logbook.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Every dive has surfaced" })).toBeVisible();

  release();
  // The stale answer is dropped and the list read again from the server.
  await page.waitForTimeout(500);
  await expect(page.getByRole("heading", { name: "Every dive has surfaced" })).toBeVisible();
  await expect(page.getByRole("heading", { name: /waiting to surface/ })).toHaveCount(0);
});

test("editing a dive keeps gear that was recorded only as a snapshot", async ({ page }) => {
  const data = baseData();
  data.dives[0].fields.logbook.equipment_snapshot = [{ category: "Regulator", brand: "Old", name: "Old reg" }];
  data.profile.equipment_selection_enabled = false;
  await installAppMocks(page, { data });
  await gotoAndWait(page, "/logs/101/edit");

  await page.getByLabel("Buddy").fill("Sage");
  const sent = requestBody(page, "PUT", "/api/dives/101/logbook");
  await page.getByRole("button", { name: "Save changes" }).click();
  expect((await sent).logbook.equipment_snapshot).toEqual([{ category: "Regulator", brand: "Old", name: "Old reg" }]);
});

test("a manual dive keeps a water temperature of 0 °C", async ({ page }) => {
  await installAppMocks(page);
  await gotoAndWait(page, "/logs/create");

  await page.getByLabel("Date", { exact: true }).fill("2026-01-06");
  await page.getByLabel("Start time").fill("11:00");
  await page.getByLabel("Time underwater, minutes").fill("30");
  await page.getByLabel("Max depth, metres").fill("12");
  await page.getByLabel("Water, °C").fill("0");
  await page.getByLabel("Dive site, required").fill("Ice Lake");
  const sent = requestBody(page, "POST", "/api/dives");
  await page.getByRole("button", { name: "Add to logbook" }).click();
  expect((await sent).fields).toMatchObject({ temperature_surface_c: 0, temperature_minimum_c: 0, temperature_maximum_c: 0 });
});

test("'Check for new dives' answers even while an earlier error is showing", async ({ page }) => {
  await installAppMocks(page);
  await page.route(
    (url) => url.pathname === "/api/dives/202/logbook",
    (route) => route.fulfill({ status: 500, json: { error: "Could not save that draft." } })
  );
  await gotoAndWait(page, "/imports");

  // A failed save leaves an error on screen.
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page.getByText("Could not save that draft.")).toBeVisible();

  await page.getByRole("button", { name: "Check for new dives" }).first().click();
  await expect(page.getByText("No new dives. Dive Sync sends them here as soon as it has them.")).toBeVisible();
});

test("a failed site rename keeps the edit open on the same site", async ({ page }) => {
  const data = baseData();
  data.profile.dive_sites.unshift({ id: "site-0", name: "Alpha Reef", location: "", country: "", latitude: null, longitude: null });
  await installAppMocks(page, { data });
  await page.route(
    (url) => url.pathname === "/api/profile",
    async (route) => {
      if (route.request().method() === "PUT") {
        await route.fulfill({ status: 500, json: { error: "Service temporarily unavailable" } });
        return;
      }
      await route.fallback();
    }
  );
  await gotoAndWait(page, "/map");

  // A site without dives: if the form loses track of it, it falls back to
  // Blue Hole (which has dives), so a lost edit is visible.
  await page
    .getByRole("button", { name: /^Alpha Reef/ })
    .first()
    .click();
  await page.getByRole("button", { name: "Edit site" }).click();
  await page.getByLabel("Site name").fill("Alpha Reef North");
  await page.getByRole("button", { name: "Save site" }).click();

  await expect(page.getByText("Service temporarily unavailable")).toBeVisible();
  await expect(page.getByLabel("Site name")).toHaveValue("Alpha Reef North");
});

test("draws pressure from samples that store it as a single number", async ({ page }) => {
  const data = baseData();
  const dive = data.dives[0];
  dive.fields.tanks = [{ volume: 12 }];
  dive.samples = dive.samples.map((sample) => ({ ...sample, tank_pressure_bar: sample.tank_pressure_bar.primary }));
  await installAppMocks(page, { data });
  await gotoAndWait(page, "/logs/101");

  await expect(page.getByText("200 to 90 bar", { exact: true })).toBeVisible();
});

test("the user list says 'Account deleted.' in German", () => {
  const locale = JSON.parse(readFileSync(new URL("../i18n/locales/de.json", import.meta.url), "utf8"));
  expect(locale["Account deleted."]).toBe("Konto gelöscht.");
});

test("a dive added between two page reads is loaded once and not skipped", async ({ page }) => {
  const baseline = baseData();
  baseline.dives = Array.from({ length: 250 }, (_, index) =>
    buildDive({
      id: 1000 + index,
      site: `Site ${index}`,
      status: "complete",
      samples: [],
      started_at: new Date(Date.UTC(2025, 0, 1, 9) + (250 - index) * 86400000).toISOString()
    })
  );
  const data = await installAppMocks(page, { data: baseline });
  // Dive Sync adds a newest dive after the first page was read, which shifts
  // the second page by one.
  let added = false;
  let firstPageReads = 0;
  await page.route(
    (url) => url.pathname === "/api/dives",
    async (route) => {
      const url = new URL(route.request().url());
      if (route.request().method() === "GET" && url.searchParams.get("offset") === "0") firstPageReads += 1;
      if (route.request().method() === "GET" && url.searchParams.get("offset") === "200" && !added) {
        added = true;
        data.dives.unshift(
          buildDive({ id: 5000, site: "Fresh Sync", status: "complete", samples: [], started_at: "2026-06-01T09:00:00Z" })
        );
      }
      await route.fallback();
    }
  );

  await gotoAndWait(page, "/logs/5000");
  await expect(page.getByRole("heading", { name: "Fresh Sync" })).toBeVisible();
  expect(firstPageReads).toBeGreaterThan(1);

  await gotoAndWait(page, "/");
  await expect(page.getByText(/^251 dives/).first()).toBeVisible();
});

test("pure helpers: date-only start times and single-number pressures", () => {
  // new Date("2026-03-15") is UTC midnight, which used to read as a night dive.
  expect(isNightDive({ started_at: "2026-03-15" })).toBe(false);
  expect(isNightDive({ started_at: "2026-03-15T21:30:00" })).toBe(true);
  expect(isNightDive({ started_at: "2026-03-15T10:00:00" })).toBe(false);

  const dive = {
    duration_seconds: 600,
    fields: { tanks: [{ volume: 12 }] },
    samples: [
      { time_seconds: 0, tank_pressure_bar: 200 },
      { time_seconds: 300, tank_pressure_bar: { primary: 150 } },
      { time_seconds: 600, tank_pressure_bar: 120 }
    ]
  };
  expect(pressureRange(dive)).toEqual({ begin: 200, end: 120 });
});
