<script>
// A modal sheet. Nuxt UI supplies the focus trap, Escape and the inert background; the first field gets focus.
export default {
  name: "ChartDialog",
  props: {
    title: { type: String, required: true },
    intro: { type: String, default: "" },
    wide: Boolean,
    busy: Boolean
  },
  emits: ["close"],
  methods: {
    openChanged(open) {
      if (!open && !this.busy) this.$emit("close");
    },
    focusFirstField(event) {
      const field = event.target?.querySelector?.(
        ".sheet-body input:not([type=checkbox]), .sheet-body textarea, .sheet-body button[role=combobox]"
      );
      if (!field) return;
      event.preventDefault();
      field.focus();
    }
  }
};
</script>

<template>
  <UModal
    :open="true"
    :title="title"
    :description="intro || undefined"
    :dismissible="!busy"
    :close="{ color: 'neutral', variant: 'ghost', disabled: busy, 'aria-label': $tx('Close') }"
    :content="{ onOpenAutoFocus: focusFirstField }"
    :ui="{
      content: ['sheet', wide ? 'sm:max-w-4xl' : 'sm:max-w-2xl'],
      header: 'sheet-head',
      title: 'h2',
      description: 'soft',
      body: 'sheet-body'
    }"
    @update:open="openChanged"
  >
    <template #body>
      <div class="stack">
        <slot></slot>
      </div>
    </template>
  </UModal>
</template>
