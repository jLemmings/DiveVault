import { computed, reactive } from "vue";
import { TOKEN_STORAGE_KEY } from "~/config/storage.js";
import { API_ENDPOINTS } from "~/shared/api/endpoints.js";

const state = reactive({
  loaded: false,
  token: null,
  user: null,
  sessionId: null
});

function applySession(token, mePayload) {
  state.token = token || null;
  state.user = mePayload
    ? {
        id: mePayload.user_id,
        firstName: mePayload.first_name || "",
        lastName: mePayload.last_name || "",
        role: mePayload.role || "user",
        isOwner: Boolean(mePayload.is_owner),
        primaryEmailAddress: { emailAddress: mePayload.email || "" },
        emailAddresses: [{ emailAddress: mePayload.email || "" }]
      }
    : null;
  state.sessionId = mePayload?.session_id || null;
}

async function loadUserFromToken(token) {
  const response = await fetch(API_ENDPOINTS.authMe, {
    headers: { Authorization: `Bearer ${token}` },
    credentials: "omit"
  });
  if (!response.ok) {
    throw new Error("Session expired");
  }
  return response.json();
}

async function initializeAuth() {
  if (state.loaded) return;
  const token = window.localStorage.getItem(TOKEN_STORAGE_KEY);
  if (!token) {
    state.loaded = true;
    return;
  }
  try {
    const mePayload = await loadUserFromToken(token);
    applySession(token, mePayload);
  } catch {
    window.localStorage.removeItem(TOKEN_STORAGE_KEY);
    applySession(null, null);
  } finally {
    state.loaded = true;
  }
}

async function loginWithPassword(email, password) {
  const response = await fetch(API_ENDPOINTS.authLogin, {
    method: "POST",
    credentials: "omit",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password })
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload?.error || "Unable to sign in");
  }
  const token = payload?.token;
  const mePayload = await loadUserFromToken(token);
  window.localStorage.setItem(TOKEN_STORAGE_KEY, token);
  applySession(token, mePayload);
  return mePayload;
}

async function registerUser(input) {
  const response = await fetch(API_ENDPOINTS.authRegister, {
    method: "POST",
    credentials: "omit",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input)
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload?.error || "Unable to register account");
  }
  return payload;
}

// Replaces the stored session token, e.g. after a password change revoked
// all previously issued sessions.
function replaceSessionToken(token) {
  if (!token) return;
  window.localStorage.setItem(TOKEN_STORAGE_KEY, token);
  state.token = token;
}

function useAuth() {
  return {
    getToken: async () => state.token,
    isLoaded: computed(() => state.loaded),
    isSignedIn: computed(() => Boolean(state.token && state.user)),
    sessionId: computed(() => state.sessionId),
    signOut: async () => {
      const token = state.token;
      window.localStorage.removeItem(TOKEN_STORAGE_KEY);
      applySession(null, null);
      if (!token) return;
      // Revoke the session on the server too, so a copy of the token stops working.
      try {
        await fetch(API_ENDPOINTS.authLogout, {
          method: "POST",
          headers: { Authorization: `Bearer ${token}` },
          credentials: "omit"
        });
      } catch {
        // Signing out locally still succeeded; the token expires on its own.
      }
    }
  };
}

function useUser() {
  return {
    user: computed(() => state.user)
  };
}

export { initializeAuth, loginWithPassword, registerUser, replaceSessionToken, useAuth, useUser };
