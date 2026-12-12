/** @jsxImportSource @opentui/solid */
import { Plugin, usePlugin } from "@opencode/plugin/tui"
import { Show } from "solid-js"

// homonto's HUD plugin (ADR 0096), a placeholder: one panel with a fixed
// line, the same text Claude Code's HUD status line row shows.
const placeholder = "homonto hud (preview)"

function HUDPanel() {
  const ctx = usePlugin()
  return (
    <box flexDirection="column" width="100%" height="100%" padding={1}>
      <text fg={ctx.theme.text.base}>{placeholder}</text>
    </box>
  )
}

function HUDCommand() {
  const ctx = usePlugin()
  ctx.keymap.layer(() => ({
    mode: "global",
    commands: [{
      id: "homonto.hud",
      title: "Open homonto HUD",
      group: "Homonto",
      palette: true,
      run: () => {
        if (!ctx.ui.panel.open("homonto.hud")) {
          ctx.ui.toast.show({ message: "Open a session to view the homonto HUD.", variant: "info" })
        }
      },
    }],
  }))
  return null
}

export default Plugin.define({
  id: "homonto-hud-tui",
  setup(ctx) {
    const removePanel = ctx.ui.slot({
      append: "session.panel",
      render: (panel) => (
        <Show when={panel.name === "homonto.hud"}>
          <HUDPanel />
        </Show>
      ),
    })
    const removeCommand = ctx.ui.slot({ append: "app", render: () => <HUDCommand /> })
    return () => {
      removeCommand()
      removePanel()
      if (ctx.ui.panel.current()?.name === "homonto.hud") ctx.ui.panel.close()
    }
  },
})
