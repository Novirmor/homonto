// OpenCode's side of homonto's workflow runtime (ADR 0097). The runtime itself
// — drafts and their approval, worker handback, context, panel text and idle
// notifications — runs in `homonto runtime opencode` (runtime.ts). This plugin
// keeps what needs OpenCode: the binding and workspace checks, the
// coordinator-only rule, OpenCode's permission service, its events, and the
// panel.
import type { Plugin } from "@opencode/plugin/promise/plugin"
import type { SessionContext } from "@opencode/plugin/promise/session"
import type { ToolContext as Invocation } from "@opencode/plugin/promise/tool"
import { randomUUID } from "node:crypto"
import { lstat, readFile, realpath } from "node:fs/promises"
import { basename, dirname, isAbsolute, join, relative, resolve, sep } from "node:path"
import { fileURLToPath } from "node:url"
import { WorkflowPanelRPC } from "./rpc.ts"
import { createAuthorization } from "./authorization.ts"
import { requireCoordinator, requireLiveContext } from "./compat.ts"
import { createRuntime, isNotice, object, type Notice } from "./runtime.ts"

type Binding = { version: 1; configPath: string; configRoot: string; coordinator: string; githubEnabled: boolean }

// Shown when the runtime itself cannot be reached; the runtime words every
// other outcome, including an unreadable snapshot.
const UNAVAILABLE = "Workflow observation unavailable; completion is not established. The homonto runtime did not answer; check that homonto is on PATH and run homonto doctor. No stale workflow context was reused."
const CONTEXT_UNAVAILABLE = `## Homonto workflow context\n${UNAVAILABLE}`

const text = (value: unknown): value is string => typeof value === "string" && value.length > 0
const absolute = (value: unknown): value is string => typeof value === "string" && isAbsolute(value) && resolve(value) === value

// Some providers expose a more specific policy code alongside a generic
// content-filter finish. Inspect structured fields only, never provider prose.
function cyberPolicy(data: Record<string, unknown>): boolean {
  const tagged = (value: unknown) => object(value) && (value.code === "cyber_policy" || value.type === "cyber_policy")
  if (data.finish === "cyber_policy" || data.rawFinish === "cyber_policy" || tagged(data.error)) return true
  if (!object(data.error) || !object(data.error.response)) return false
  const body = data.error.response.body
  if (!text(body) || body.length > 65536) return false
  try {
    const parsed: unknown = JSON.parse(body)
    return tagged(parsed) || (object(parsed) && tagged(parsed.error))
  } catch {
    return false
  }
}

function within(root: string, directory: string) {
  const path = relative(root, directory)
  return path !== ".." && !path.startsWith(`..${sep}`) && !isAbsolute(path)
}

async function selectedBinding(signal?: AbortSignal): Promise<Binding> {
  const module = await realpath(fileURLToPath(import.meta.url))
  const plugin = dirname(module)
  const catalog = resolve(plugin, "../..")
  const control = dirname(catalog)
  if (basename(plugin) !== "homonto-workflow" || basename(dirname(plugin)) !== "plugins" ||
      basename(catalog) !== "catalog" || basename(control) !== ".homonto") {
    throw new Error("V2 workflow context requires a materialized homonto catalog")
  }
  const path = join(plugin, "binding.json")
  const info = await lstat(path)
  if (!info.isFile() || info.size > 16384) throw new Error("invalid workflow binding file")
  const binding: unknown = JSON.parse(await readFile(path, { encoding: "utf8", signal }))
  if (!object(binding) || binding.version !== 1 || !absolute(binding.configPath) || !absolute(binding.configRoot) ||
      dirname(binding.configPath) !== binding.configRoot || await realpath(binding.configRoot) !== dirname(control) ||
      (binding.coordinator !== undefined && !text(binding.coordinator)) ||
      (binding.githubEnabled !== undefined && typeof binding.githubEnabled !== "boolean")) {
    throw new Error("invalid selected workflow config; run homonto apply")
  }
  return { version: 1, configPath: binding.configPath, configRoot: binding.configRoot,
    coordinator: typeof binding.coordinator === "string" ? binding.coordinator : "homonto",
    githubEnabled: binding.githubEnabled === true }
}

// deadline races work against a timer and the plugin's lifetime.
async function deadline<T>(work: (signal: AbortSignal) => Promise<T>, ms: number, parents: AbortSignal[]): Promise<T> {
  const controller = new AbortController()
  const signal = AbortSignal.any([controller.signal, ...parents])
  const timer = setTimeout(() => controller.abort(), ms)
  timer.unref?.()
  let interrupt!: () => void
  const interrupted = new Promise<never>((_resolve, reject) => {
    interrupt = () => reject(new Error("workflow request interrupted"))
    signal.addEventListener("abort", interrupt, { once: true })
  })
  try {
    signal.throwIfAborted()
    return await Promise.race([work(signal), interrupted])
  } finally {
    clearTimeout(timer)
    signal.removeEventListener("abort", interrupt)
    controller.abort()
  }
}

export default {
  id: "homonto-workflow-context",
  async setup(ctx) {
    const binding = await selectedBinding()
    const root = await realpath(binding.configRoot)
    const identity = randomUUID()
    if (!within(root, await realpath(ctx.location.directory))) throw new Error("workflow context loaded outside its bound workspace")
    const lifetime = new AbortController()
    const registrations: { dispose(): Promise<void> }[] = []
    const calls = new Map<string, Invocation>()
    const children = new Set<string>()
    let disposed = false
    const authorization = createAuthorization(ctx, identity)

    const runtime = createRuntime({
      argv: ["homonto", "runtime", "opencode", "--config", binding.configPath, ...(binding.githubEnabled ? ["--host", "github"] : [])],
      cwd: binding.configRoot,
      ask: async (request) => {
        const call = object(request) && text(request.callID) ? calls.get(request.callID) : undefined
        if (!call || !object(request) || call.sessionID !== request.sessionID || !text(request.permission) ||
            !Array.isArray(request.patterns) || !request.patterns.every(text) ||
            !object(request.metadata)) {
          throw Object.assign(new Error("[permission_context_unavailable] permission request has no live tool invocation"), { code: "permission_context_unavailable" })
        }
        await toolContext(call).ask({ permission: request.permission, patterns: request.patterns, metadata: request.metadata })
      },
      progress: (callID, stage) => { const call = calls.get(callID); if (call) progress(call, stage) },
    })

    async function checkBinding(signal: AbortSignal) {
      const current = await selectedBinding(signal)
      if (current.configPath !== binding.configPath || current.configRoot !== binding.configRoot ||
          current.coordinator !== binding.coordinator || current.githubEnabled !== binding.githubEnabled) {
        throw new Error("workflow binding changed; reload the plugin")
      }
    }

    // inScope reports whether a session belongs to this project and workspace.
    async function inScope(sessionID: string, signal: AbortSignal) {
      const session = await ctx.session.get({ sessionID }, { signal })
      if (signal.aborted || disposed) return false
      return session.id === sessionID && session.projectID === ctx.location.project.id &&
        within(root, await realpath(session.location.directory))
    }

    const dispose = () => {
      if (disposed) return
      disposed = true
      lifetime.abort()
      runtime.dispose()
      authorization.dispose()
      calls.clear()
      children.clear()
      for (const registration of registrations) {
        try { void registration.dispose().catch(() => {}) } catch {}
      }
    }

    const panel = async (input: unknown, context: { signal: AbortSignal }) => {
      if (!object(input) || typeof input.sessionID !== "string" || !input.sessionID ||
          Object.keys(input).length !== 1 || disposed || context.signal.aborted) {
        throw new Error("workflow panel request refused")
      }
      const sessionID = input.sessionID
      try {
        return await deadline(async (signal) => {
          const checked = async () => {
            if (!await inScope(sessionID, signal)) throw new Error("workflow panel session out of scope")
            await checkBinding(signal)
          }
          await checked()
          let result: unknown
          try { result = await runtime.request("panel", { sessionID }) } catch { result = { text: UNAVAILABLE } }
          await checked()
          if (!object(result) || typeof result.text !== "string") throw new Error("invalid panel text")
          return { text: result.text }
        }, 1500, [context.signal, lifetime.signal])
      } catch {
        throw new Error("workflow panel request refused")
      }
    }

    const inject = async (event: SessionContext) => {
      if (disposed) return
      let blocks: string[]
      try {
        blocks = await deadline(async (signal) => {
          if (!await inScope(event.sessionID, signal)) return []
          await checkBinding(signal)
          const result = await runtime.request("context", { sessionID: event.sessionID })
          await checkBinding(signal)
          if (!await inScope(event.sessionID, signal)) return []
          if (!object(result) || !Array.isArray(result.blocks) || !result.blocks.every(text)) throw new Error("invalid context")
          return result.blocks
        }, 1500, [lifetime.signal])
      } catch {
        blocks = disposed ? [] : [CONTEXT_UNAVAILABLE]
      }
      if (disposed) return
      for (const block of blocks) event.system.push({ type: "text", text: block })
    }

    const agentName = (agent: unknown) => text(agent) ? agent : object(agent) && text(agent.name) ? agent.name
      : object(agent) && text(agent.id) ? agent.id : undefined

    function child(sessionID: string, parentID: string, agent: unknown) {
      if (!sessionID || !parentID || sessionID === parentID || children.size >= 4096) return
      children.add(sessionID)
      runtime.notify("event", { type: "session.child", data: { sessionID, parentID, agent: agentName(agent) ?? "" } })
    }

    // Creation events are not replayed after reload. Resolve a resumed worker
    // on demand, with a deadline so an unavailable host cannot stall the stream.
    async function recoverChild(sessionID: string) {
      if (children.has(sessionID)) return
      try {
        const session = await deadline((signal) => ctx.session.get({ sessionID }, { signal }), 1000, [lifetime.signal])
        if (disposed || session.id !== sessionID || session.projectID !== ctx.location.project.id || !text(session.parentID)) return
        child(sessionID, session.parentID, session.agent)
      } catch {}
    }

    const forwarded = new Set(["permission.replied", "session.deleted", "server.instance.disposed", "question.asked",
      "question.replied", "question.rejected", "form.created", "form.replied", "form.cancelled"])

    // Await discovery before forwarding a worker's permission request so a
    // reply cannot overtake its lookup.
    async function observe(event: { type: string; data?: unknown; properties?: unknown }) {
      const data = event.data ?? event.properties
      if (!object(data)) return
      if (event.type === "session.created") {
        if (text(data.sessionID) && text(data.parentID) && (data.projectID === undefined || data.projectID === ctx.location.project.id)) {
          child(data.sessionID, data.parentID, data.agent)
        }
      } else if (event.type === "session.step.failed" || event.type === "session.step.ended" || event.type === "session.execution.failed") {
        const policy = cyberPolicy(data)
        if (!text(data.sessionID) || (!policy && (data.finish !== "content-filter" || !text(data.assistantMessageID)))) return
        await recoverChild(data.sessionID)
        if (!disposed && children.has(data.sessionID)) runtime.notify("event", {
          type: "worker.safeguard", data: { sessionID: data.sessionID, assistantMessageID: data.assistantMessageID,
            reason: policy ? "cyber_policy" : "content-filter" },
        })
      } else if (event.type === "permission.asked") {
        if (!text(data.sessionID)) return
        await recoverChild(data.sessionID)
        if (!disposed) runtime.notify("event", { type: event.type, data })
      } else if (forwarded.has(event.type)) {
        if (event.type === "session.deleted") {
          const id = object(data.info) ? data.info.id : data.sessionID
          if (text(id)) children.delete(id)
        }
        runtime.notify("event", { type: event.type, data })
      }
    }

    function progress(call: Invocation, stage: string) {
      try { void Promise.resolve(call.progress?.({ title: stage })).catch(() => {}) } catch {}
    }

    async function validateSession(sessionID: string, parent: AbortSignal, report: (stage: string) => void = () => {}) {
      const controller = new AbortController()
      const signal = AbortSignal.any([parent, lifetime.signal, controller.signal])
      let stage = "session lookup", timedOut = false
      const stopped = () => new Error(timedOut
        ? `[preflight_timeout] ${stage} exceeded 5 seconds; check the OpenCode service and retry in the selected workspace`
        : "[invocation_cancelled] workflow preflight aborted or plugin disposed; resume only in a new authorized invocation")
      const active = () => { if (signal.aborted || disposed) throw stopped() }
      let interrupt!: () => void
      const interrupted = new Promise<never>((_resolve, reject) => {
        interrupt = () => reject(stopped())
        signal.addEventListener("abort", interrupt, { once: true })
      })
      const timer = setTimeout(() => { timedOut = true; controller.abort() }, 5000)
      timer.unref?.()
      const work = async () => {
        active()
        report("Checking OpenCode session")
        const session = await ctx.session.get({ sessionID }, { signal }).catch(() => {
          throw new Error("[session_unavailable] OpenCode session lookup failed; resume in a live session in the selected workspace")
        })
        active()
        if (!session || !text(session.id) || !text(session.projectID) || !session.location || !text(session.location.directory)) {
          throw new Error("[session_unavailable] OpenCode returned incomplete session context; use a compatible live OpenCode session in the selected workspace")
        }
        if (session.id !== sessionID) throw new Error("[session_mismatch] OpenCode returned another session; restart OpenCode in the selected workspace")
        if (session.projectID !== ctx.location.project.id) throw new Error("[project_mismatch] session belongs to another project; resume in the selected workspace")
        stage = "workspace validation"
        const directory = await realpath(session.location.directory).catch(() => {
          throw new Error("[workspace_unavailable] session directory cannot be resolved; reopen the selected workspace")
        })
        active()
        if (!within(root, directory)) throw new Error("[workspace_mismatch] workflow session outside selected config; resume in the workspace where this integration was applied")
        stage = "binding validation"
        report("Checking workflow binding")
        await checkBinding(signal).catch(() => {
          throw new Error("[binding_changed] workflow binding unavailable or changed; run homonto apply with the selected --config and restart OpenCode")
        })
        active()
      }
      try { await Promise.race([work(), interrupted]) } finally {
        clearTimeout(timer)
        signal.removeEventListener("abort", interrupt)
        controller.abort()
      }
    }

    async function permitted(call: Invocation) {
      requireLiveContext(toolContext(call))
      if (disposed) throw new Error("[plugin_disposed] workflow plugin disposed; restart OpenCode before retrying")
      if (!text(call.id) || call.id.length > 256) throw new Error("[missing_call_id] tool invocation ID is missing or invalid; use a compatible live OpenCode session")
      await validateSession(call.sessionID, call.signal, stage => progress(call, stage))
    }

    function toolContext(call: Invocation) {
      return {
        sessionID: call?.sessionID, messageID: call?.messageID, agent: call?.agent, abort: call?.signal,
        progress: (stage: string) => progress(call, stage),
        ask: async (request: { permission: string; patterns: string[]; metadata: Record<string, unknown> }) => {
          if (!Object.values(request.metadata).every(v => typeof v === "string")) throw new Error("invalid permission metadata")
          await permitted(call)
          await authorization.ask(call, { permission: request.permission, patterns: request.patterns,
            metadata: request.metadata as Record<string, string> }, stage => progress(call, stage))
          await permitted(call)
        },
      }
    }

    // run checks the invocation, lets the runtime execute the tool and checks
    // the invocation again before releasing the result.
    // Every runtime tool belongs to the coordinator (ADR 0099).
    async function run(name: string, input: unknown, call: Invocation) {
      requireCoordinator(toolContext(call), binding)
      await permitted(call)
      if (calls.has(call.id)) throw new Error("[duplicate_call_id] tool invocation ID is already running")
      calls.set(call.id, call)
      try {
        const content = await runtime.tool(call.sessionID, call.id, name, input, AbortSignal.any([call.signal, lifetime.signal]))
        await permitted(call)
        return { content }
      } finally {
        calls.delete(call.id)
      }
    }

    try {
      const tools = await runtime.tools()
      registrations.push(await ctx.session.hook("context", inject))
      registrations.push(await ctx.session.hook("compaction", inject))
      registrations.push(await ctx.tool.transform(editor => {
        for (const definition of tools) {
          editor.add({ name: definition.name, description: definition.description, options: { codemode: false },
            input: definition.inputSchema, execute: (input, call) => run(definition.name, input, call) })
        }
      }))
      if (binding.githubEnabled) {
        registrations.push(await ctx.tool.hook("execute.before", async (event) => {
          if (["task", "agent", "subagent", "spawn_agent", "invoke_subagent"].includes(event.tool.toLowerCase())) {
            const input = event.input
            const specs: unknown[] = [input]
            if (object(input)) {
              for (const key of ["tasks", "chain", "Subagents"]) {
                const batch = input[key]
                if (Array.isArray(batch)) specs.push(...batch)
              }
            }
            if (!specs.some(spec => object(spec) && ["agent", "subagent_type", "subagentType", "TypeName", "name"].some(key => {
              const name = spec[key]
              return typeof name === "string" && runtime.workflowWorker(name.trim())
            }))) return
            const decision = await runtime.request("dispatch", { sessionID: event.sessionID, tool: event.tool, args: event.input })
            if (!object(decision) || typeof decision.deny !== "string") throw new Error("workflow dispatch scope unavailable")
            if (decision.deny) throw new Error(decision.deny)
          }
          if (event.tool === "question") runtime.notify("before", { tool: event.tool, sessionID: event.sessionID, callID: event.id, args: event.input })
        }))
      }
      const rpc = await ctx.rpc.register(WorkflowPanelRPC, {
        identity: async () => ({ token: identity }),
        snapshot: panel,
      })
      registrations.push(rpc)
      const subscriber = ctx.event.subscribe({ signal: lifetime.signal })
      void (async () => {
        try {
          for await (const event of subscriber) {
            if (disposed) return
            await observe(event)
            if (event.type !== "session.idle" || !object(event.data) || typeof event.data.sessionID !== "string") continue
            const sessionID = event.data.sessionID
            let notices: Notice[]
            try {
              await validateSession(sessionID, lifetime.signal)
              const result = await runtime.request("idle", { sessionID })
              if (!object(result) || !Array.isArray(result.notices) || !result.notices.every(isNotice)) throw new Error("invalid notices")
              notices = result.notices
            } catch {
              notices = [{ message: "Workflow observation unavailable; completion is not established", variant: "error" }]
            }
            for (const notice of notices) {
              if (disposed) return
              await rpc.events.emit("updated", { sessionID, message: notice.message, variant: notice.variant }).catch(() => {})
            }
          }
        } catch {}
      })()
    } catch (error) {
      dispose()
      throw error
    }
    return dispose
  },
} satisfies Plugin
