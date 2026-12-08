<script>
import { PATHS } from "~/routing/routes.js";

export default {
  name: "AccountNav",
  props: { current: { type: String, required: true } },
  data() {
    return { paths: PATHS };
  }
};
</script>

<template>
  <div class="mx-(--gutter) flex-none border-b border-(--line)">
    <UNavigationMenu
      :aria-label="$tx('Your account')"
      highlight
      color="primary"
      :items="[
        { label: $tx('You and your people'), icon: 'i-lucide-user', to: paths.diver, active: current === 'diver' },
        {
          label: $tx('Application, data and access'),
          icon: 'i-lucide-sliders-horizontal',
          to: paths.application,
          active: current === 'application'
        }
      ]"
    />
  </div>
</template>
