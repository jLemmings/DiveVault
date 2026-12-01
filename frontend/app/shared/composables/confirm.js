import { reactive } from "vue";

// One question at a time, answered in the app's own dialog rather than the browser's.
export const confirmState = reactive({ request: null });

// Callers pass text that is already translated. Resolves true only when the action button is pressed.
export function askToConfirm({ title, body = "", action, danger = true }) {
  return new Promise((resolve) => {
    confirmState.request?.resolve(false);
    confirmState.request = { title, body, action, danger, resolve };
  });
}

export function answerConfirm(answer) {
  const request = confirmState.request;
  confirmState.request = null;
  request?.resolve(Boolean(answer));
}
