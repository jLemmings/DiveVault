import { expect, test } from "@playwright/test";

import { baseData, buildDive, gotoAndWait, installAppMocks } from "./helpers/app-fixtures.js";

// Restoring backups, backup sizes, what the public logbook shows and how dive
// samples are loaded.

test.beforeEach(async ({ page }) => {
  await page.route("https://server.arcgisonline.com/**", (route) => route.abort());
});

function watchRequests(page, pattern) {
  const seen = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (pattern.test(url.pathname)) seen.push(url);
  });
  return seen;
}

test("dive lists load a sample preview and an open dive loads its samples once", async ({ page }) => {
  const data = baseData();
  const dive = data.dives.find((entry) => entry.id === 101);
  // 100 samples: the list's preview skips the low reading at sample 50.
  dive.samples = Array.from({ length: 100 }, (_, index) => ({
    time_seconds: index * 30,
    depth_m: index < 50 ? index / 2 : (100 - index) / 2,
    tank_pressure_bar: { primary: index === 50 ? 60 : 200 - index }
  }));
  dive.sample_count = 100;
  dive.fields.tanks = [{ volume: 12 }];
  await installAppMocks(page, { data });
  const lists = watchRequests(page, /^\/api\/dives$/);
  const samples = watchRequests(page, /^\/api\/dives\/\d+\/samples$/);

  await gotoAndWait(page, "/");
  await expect.poll(() => lists.length).toBeGreaterThan(0);
  expect(lists.every((url) => !url.searchParams.has("include_samples"))).toBe(true);
  expect(samples).toHaveLength(0);

  await gotoAndWait(page, "/logs/101");
  // The full samples hold the 60 bar reading the preview leaves out.
  await expect(page.getByText("200 to 60 bar", { exact: true })).toBeVisible();
  expect(samples.map((url) => url.pathname)).toEqual(["/api/dives/101/samples"]);

  // Going back to the list and opening the dive again uses the loaded samples.
  await page.getByRole("link", { name: "Logbook" }).filter({ visible: true }).first().click();
  await expect(page).toHaveURL(/\/$/);
  await page.goBack();
  await expect(page).toHaveURL(/\/logs\/101$/);
  await expect(page.getByText("200 to 60 bar", { exact: true })).toBeVisible();
  expect(samples).toHaveLength(1);
});

test("warns before saving a backup this server could not restore", async ({ page }) => {
  const data = baseData();
  data.backup = {
    restorable: false,
    expandedBytes: 150 * 1024 * 1024,
    maxImportBytes: 25 * 1024 * 1024,
    maxExpandedBytes: 100 * 1024 * 1024
  };
  await installAppMocks(page, { data });
  await gotoAndWait(page, "/settings/application");
  let downloads = 0;
  page.on("download", () => {
    downloads += 1;
  });

  await page.getByRole("button", { name: "Download backup" }).click();
  const warning = page.getByRole("alertdialog", { name: "This server can't restore this backup" });
  await expect(warning).toContainText("unpacks to 150.0 MB");
  await expect(warning).toContainText("up to 25.0 MB uploaded and 100.0 MB unpacked");
  await expect(warning).toContainText("MAX_BACKUP_EXPANDED_BYTES");
  await warning.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByText("Downloaded.")).toHaveCount(0);
  expect(downloads).toBe(0);

  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download backup" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Download anyway" }).click();
  await download;
  await expect(page.getByText("Downloaded.")).toBeVisible();
});

test("saves a restorable backup without asking", async ({ page }) => {
  await installAppMocks(page);
  await gotoAndWait(page, "/settings/application");
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download backup" }).click();
  expect((await download).suggestedFilename()).toBe("divevault-backup-test.zip");
  await expect(page.getByRole("alertdialog")).toHaveCount(0);
});

test("a restore shows what the backup holds, then adds or replaces", async ({ page }) => {
  const data = await installAppMocks(page);
  await gotoAndWait(page, "/settings/application");
  const backupFile = { name: "divevault-backup.zip", mimeType: "application/zip", buffer: Buffer.from("PK-test") };

  // Choosing a file only previews it.
  await page.locator("input[type=file]").setInputFiles(backupFile);
  const holds = page.getByRole("region", { name: "What this backup holds" });
  await expect(holds).toContainText("divevault-backup.zip");
  await expect(holds.getByText("New to this logbook")).toBeVisible();
  await expect(holds).toContainText("Dives a replace deletes");
  expect(data.backupImports).toEqual(["preview"]);

  await holds.getByRole("button", { name: "Add what's missing" }).click();
  await expect(page.getByText("Backup restored, with 2 dives added.")).toBeVisible();
  expect(data.backupImports).toEqual(["preview", "merge"]);
  await expect(holds).toHaveCount(0);

  // Replacing asks first and names what it deletes.
  await page.locator("input[type=file]").setInputFiles(backupFile);
  await page.getByRole("button", { name: "Replace with the backup" }).click();
  const question = page.getByRole("alertdialog", { name: "Replace your data with the backup?" });
  await expect(question).toContainText("4 dives that aren't in the backup will be deleted");
  await question.getByRole("button", { name: "Cancel" }).click();
  expect(data.backupImports).toEqual(["preview", "merge", "preview"]);

  await page.getByRole("button", { name: "Replace with the backup" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Replace with the backup" }).click();
  await expect(page.getByText("Your data now matches the backup.")).toBeVisible();
  expect(data.backupImports).toEqual(["preview", "merge", "preview", "replace"]);
});

test("the public logbook draws dives that carry no samples", async ({ page }) => {
  const data = baseData();
  // What the backend's public projection sends: no samples or previews.
  data.dives = data.dives.map((dive) => buildDive({ ...dive, id: dive.id, samples: [] }));
  await installAppMocks(page, { data });
  await gotoAndWait(page, "/public/avery-marlow");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});
