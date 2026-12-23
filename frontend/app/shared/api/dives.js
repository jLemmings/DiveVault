import { API_ENDPOINTS, diveLogbookUrl, diveUrl } from "./endpoints.js";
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
// every dive, not just the newest page.
export async function fetchAllDives(api, { pageSize = 200 } = {}) {
  const dives = [];
  let total;
  for (;;) {
    const response = await api.request(`${API_ENDPOINTS.dives}?limit=${pageSize}&offset=${dives.length}&include_samples=1`);
    const payload = await requireJson(response);
    const page = Array.isArray(payload?.dives) ? payload.dives : [];
    dives.push(...page);
    total = Number(payload?.total) || dives.length;
    const limit = Number(payload?.limit) || page.length;
    if (!page.length || page.length < limit || dives.length >= total) break;
  }
  return { dives, total };
}

export function updateDiveLogbook(api, diveId, payload) {
  return api.request(diveLogbookUrl(diveId), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload)
  });
}
