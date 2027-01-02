import { API_ENDPOINTS, diveLogbookUrl, diveSamplesUrl, diveUrl } from "./endpoints.js";
import { requireJson } from "./client.js";

export function createDive(api, payload) {
  return api.request(API_ENDPOINTS.dives, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload)
  });
}

export function deleteDive(api, diveId) {
  return api.request(diveUrl(diveId), { method: "DELETE" });
}

// The server caps each page (MAX_LIST_LIMIT, 200 by default), so the whole
// logbook is read page by page. Dive numbers, lookups and statistics all need
// every dive, not just the newest page. Pages carry a small sample_preview per
// dive instead of all samples; fetchDiveSamples loads those for an open dive.
//
// Pages are offsets into a list that can change between requests: Dive Sync
// may add a dive, or another tab delete one. That shifts later pages, so a
// dive can arrive twice while another is skipped. Such a read is done again;
// if the list keeps changing, the last read is used without duplicates and
// its total still shows that dives may be missing.
export async function fetchAllDives(api, { pageSize = 200, attempts = 3 } = {}) {
  let read;
  for (let attempt = 0; attempt < attempts; attempt += 1) {
    read = await readDivePages(api, pageSize);
    if (read.consistent) break;
  }
  return { dives: read.dives, total: read.total };
}

async function readDivePages(api, pageSize) {
  const byId = new Map();
  let offset = 0;
  let firstTotal;
  let total;
  let overlapped = false;
  for (;;) {
    const response = await api.request(`${API_ENDPOINTS.dives}?limit=${pageSize}&offset=${offset}`);
    const payload = await requireJson(response);
    const page = Array.isArray(payload?.dives) ? payload.dives : [];
    for (const dive of page) {
      const id = String(dive?.id);
      if (byId.has(id)) overlapped = true;
      byId.set(id, dive);
    }
    offset += page.length;
    total = Number(payload?.total) || offset;
    firstTotal ??= total;
    const limit = Number(payload?.limit) || page.length;
    if (!page.length || page.length < limit || offset >= total) break;
  }
  const dives = [...byId.values()];
  return { dives, total: Math.max(total, dives.length), consistent: !overlapped && total === firstTotal && dives.length === total };
}

export async function fetchDiveSamples(api, diveId) {
  const payload = await requireJson(await api.request(diveSamplesUrl(diveId)));
  return Array.isArray(payload?.samples) ? payload.samples : [];
}

export function updateDiveLogbook(api, diveId, payload) {
  return api.request(diveLogbookUrl(diveId), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload)
  });
}
