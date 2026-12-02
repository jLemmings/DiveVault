<script>
import { answerConfirm, confirmState } from "~/shared/composables/confirm.js";

// Mounted once by the app; shows whatever askToConfirm() is waiting on.
export default {
  name: "ConfirmDialog",
  computed: {
    request() {
      return confirmState.request;
    }
  },
  methods: {
    answer(value) {
      answerConfirm(value);
    },
    openChanged(open) {
      if (!open) this.answer(false);
    },
    // Cancel takes focus first, so Enter alone never deletes anything.
    focusCancel(event) {
      const cancel = event.target?.querySelector?.("[data-confirm-cancel]");
      if (!cancel) return;
      event.preventDefault();
      cancel.focus();
    }
  }
};
</script>

<template>
  <UModal
    v-if="request"
    :open="true"
    :title="request.title"
    :description="request.body || undefined"
    :close="{ color: 'neutral', variant: 'ghost', 'aria-label': $tx('Close') }"
    :content="{ onOpenAutoFocus: focusCancel, role: 'alertdialog' }"
    :ui="{ content: ['sheet', 'sm:max-w-md'], header: 'sheet-head', title: 'h2', description: 'soft', footer: 'confirm-foot' }"
    @update:open="openChanged"
  >
    <template #footer>
      <UButton data-confirm-cancel color="neutral" variant="outline" @click="answer(false)">{{ $tx("Cancel") }}</UButton>
      <UButton :color="request.danger ? 'error' : 'primary'" @click="answer(true)">{{ request.action }}</UButton>
    </template>
  </UModal>
</template>

<style>
.confirm-foot {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}
</style>
