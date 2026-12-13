import type { Plugin } from "@opencode/plugin/promise/plugin"

// homonto's HUD plugin (ADR 0096). The HUD is a placeholder: the server side
// does nothing yet, and tui.tsx shows a fixed panel.
export default {
  id: "homonto.hud",
  async setup() {
    return () => {}
  },
} satisfies Plugin
