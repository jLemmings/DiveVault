<script>
export default {
  name: "ChartNote",
  props: { status: { type: String, default: "" }, error: { type: String, default: "" } },
  watch: {
    // The message can be above the button that caused it, so it comes into view.
    async error(value) {
      if (!value) return;
      await this.$nextTick();
      this.$refs.error?.$el?.scrollIntoView({ block: "nearest" });
    },
    async status(value) {
      if (!value) return;
      await this.$nextTick();
      this.$refs.status?.$el?.scrollIntoView({ block: "nearest" });
    }
  }
};
</script>

<template>
  <UAlert
    v-if="error"
    ref="error"
    class="note"
    color="error"
    variant="subtle"
    icon="i-lucide-circle-alert"
    role="alert"
    :title="$tx(error)"
  />
  <UAlert
    v-else-if="status"
    ref="status"
    class="note"
    color="primary"
    variant="subtle"
    icon="i-lucide-info"
    role="status"
    :title="$tx(status)"
  >
    <template v-if="$slots.default" #actions>
      <slot></slot>
    </template>
  </UAlert>
</template>
