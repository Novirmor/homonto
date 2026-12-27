// The link to homonto's workflow runtime (ADR 0097). One `homonto runtime
// opencode` process per plugin instance holds the draft lifecycle, worker
// handback, context, panel and notifications; this file only carries JSON-RPC
// lines between it and the plugin. The runtime asks the plugin back for each
// OpenCode permission and reports progress stages through it.
import { spawn, type ChildProcessWithoutNullStreams } from "node:child_process"

export const RELAY_PROTOCOL = 2

export type ToolDefinition = { name: string; description: string; inputSchema: Record<string, unknown> }
export type Notice = { message: string; variant: "info" | "success" | "warning" | "error" }
export const object = (value: unknown): value is Record<string, unknown> =>
  value !== null && typeof value === "object" && !Array.isArray(value)

function isTool(value: unknown): value is ToolDefinition {
  return object(value) && typeof value.name === "string" && typeof value.description === "string" && object(value.inputSchema)
}

export function isNotice(value: unknown): value is Notice {
  return object(value) && typeof value.message === "string" &&
    (value.variant === "info" || value.variant === "success" || value.variant === "warning" || value.variant === "error")
}

type Options = {
  argv: string[]
  cwd: string
  ask(request: unknown): Promise<void>
  progress(callID: string, stage: string): void
}
type Pending = { resolve(value: unknown): void; reject(error: Error): void }

const MAX_LINE = 16 * 1024 * 1024

function failure(code: string, message: string) {
  return Object.assign(new Error(`[${code}] ${message}`), { code })
}

export function createRuntime(options: Options) {
  let child: ChildProcessWithoutNullStreams | undefined
  // Keep the handshake's aliases while the child is down. Only workflow
  // dispatches depend on this runtime; ordinary agents must remain usable.
  let workflowWorkers = new Set<string>()
  let ready: Promise<ToolDefinition[]> | undefined
  let disposed = false
  let nextID = 0
  const pending = new Map<number, Pending>()

  function write(message: Record<string, unknown>) {
    if (!child?.stdin?.writable) return false
    child.stdin.write(`${JSON.stringify({ jsonrpc: "2.0", ...message })}\n`)
    return true
  }

  function stopped(proc: ChildProcessWithoutNullStreams) {
    if (child !== proc) return
    child = undefined
    ready = undefined
    for (const [id, request] of pending) {
      pending.delete(id)
      request.reject(failure("runtime_unavailable", "homonto runtime stopped; retry, and run homonto doctor if it keeps stopping"))
    }
  }

  function handle(proc: ChildProcessWithoutNullStreams, message: unknown) {
    if (proc !== child || !object(message)) return
    if (message.method === "progress") {
      const p = message.params
      if (object(p) && typeof p.callID === "string" && typeof p.stage === "string") options.progress(p.callID, p.stage)
      return
    }
    if (message.method === "ask") {
      const id = message.id
      // An answer belongs only to the process that requested permission.
      void options.ask(message.params).then(
        () => { if (child === proc) write({ id, result: {} }) },
        (error: unknown) => {
          if (child !== proc) return
          const code = object(error) && typeof error.code === "string" ? error.code : "permission_unavailable"
          const reason = object(error) ? error.message ?? error : error
          write({ id, error: { code: -32000, message: String(reason), data: { code } } })
        },
      )
      return
    }
    if (typeof message.id !== "number" || message.method !== undefined) return
    const request = pending.get(message.id)
    if (!request) return
    pending.delete(message.id)
    if (message.error) {
      const reason = object(message.error) ? message.error.message : undefined
      request.reject(new Error(String(reason ?? "homonto runtime error")))
    }
    else request.resolve(message.result)
  }

  function start() {
    const proc = spawn(options.argv[0], options.argv.slice(1), { cwd: options.cwd, stdio: ["pipe", "pipe", "pipe"] })
    child = proc
    let buffer = ""
    proc.stdout.setEncoding("utf8")
    proc.stdout.on("data", (chunk: string) => {
      buffer += chunk
      if (buffer.length > MAX_LINE) { proc.kill(); return }
      for (;;) {
        const newline = buffer.indexOf("\n")
        if (newline < 0) break
        const line = buffer.slice(0, newline)
        buffer = buffer.slice(newline + 1)
        if (!line.trim()) continue
        try { handle(proc, JSON.parse(line)) } catch { /* malformed line */ }
      }
    })
    proc.stderr.resume()
    proc.stdin.on("error", () => {})
    proc.on("error", () => stopped(proc))
    proc.on("exit", () => stopped(proc))
  }

  function send(method: string, params: Record<string, unknown>): Promise<unknown> {
    if (disposed) return Promise.reject(failure("runtime_disposed", "workflow plugin disposed; restart OpenCode"))
    if (!child) start()
    const id = ++nextID
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject })
      if (!write({ id, method, params })) {
        pending.delete(id)
        reject(failure("runtime_unavailable", "homonto runtime is not running; check that homonto is on PATH and run homonto doctor"))
      }
    })
  }

  // tools starts the runtime when needed and checks its protocol.
  function tools(): Promise<ToolDefinition[]> {
    ready ??= send("initialize", {}).then((result) => {
      if (!object(result) || result.protocol !== RELAY_PROTOCOL || !Array.isArray(result.tools) || !result.tools.every(isTool)) {
        throw failure("runtime_mismatch", "homonto runtime speaks another protocol; run homonto apply with this homonto and restart OpenCode")
      }
      const workers = result.workflowWorkers ?? []
      if (!Array.isArray(workers) || !workers.every(w => typeof w === "string")) {
        throw failure("runtime_mismatch", "invalid workflow worker list")
      }
      workflowWorkers = new Set(workers)
      return result.tools
    })
    const current = ready
    current.catch(() => { if (ready === current) ready = undefined })
    return current
  }

  async function request(method: string, params: Record<string, unknown>) {
    await tools()
    return send(method, params)
  }

  return {
    tools,
    workflowWorker: (name: string) => workflowWorkers.has(name),
    request,
    // tool runs one tool call; aborting the signal cancels it in the runtime.
    async tool(sessionID: string, callID: string, name: string, args: unknown, signal: AbortSignal): Promise<string> {
      await tools()
      signal.throwIfAborted()
      const cancel = () => { write({ method: "cancel", params: { callID } }) }
      signal.addEventListener("abort", cancel, { once: true })
      try {
        const result = await send("tool", { sessionID, callID, name, args })
        if (!object(result) || typeof result.content !== "string") throw new Error("invalid homonto runtime result")
        return result.content
      } finally {
        signal.removeEventListener("abort", cancel)
      }
    },
    notify(method: string, params: Record<string, unknown>) {
      if (!disposed && child) write({ method, params })
    },
    dispose() {
      if (disposed) return
      disposed = true
      const proc = child
      child = undefined
      for (const [id, request] of pending) {
        pending.delete(id)
        request.reject(failure("runtime_disposed", "workflow plugin disposed; restart OpenCode"))
      }
      try { proc?.stdin?.end() } catch {}
      try { proc?.kill() } catch {}
    },
  }
}
