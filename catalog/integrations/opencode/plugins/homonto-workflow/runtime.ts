// The link to homonto's workflow runtime (ADR 0097). One `homonto runtime
// opencode` process per plugin instance holds the draft lifecycle, worker
// handback, context, panel and notifications; this file only carries JSON-RPC
// lines between it and the plugin. The runtime asks the plugin back for each
// OpenCode permission and reports progress stages through it.
import { spawn, type ChildProcess } from "node:child_process"

export const RELAY_PROTOCOL = 1

export type ToolDefinition = { name: string; description: string; inputSchema: Record<string, unknown> }
export type Notice = { message: string; variant: "info" | "success" | "warning" | "error" }
export type AskRequest = { sessionID: string; callID: string; permission: string; patterns: string[]; metadata: Record<string, unknown> }

type Options = {
  argv: string[]
  cwd: string
  ask(request: AskRequest): Promise<void>
  progress(callID: string, stage: string): void
}
type Pending = { resolve(value: any): void; reject(error: Error): void }

const MAX_LINE = 16 * 1024 * 1024

function failure(code: string, message: string) {
  return Object.assign(new Error(`[${code}] ${message}`), { code })
}

export function createRuntime(options: Options) {
  let child: ChildProcess | undefined
  let ready: Promise<ToolDefinition[]> | undefined
  let disposed = false
  let nextID = 0
  const pending = new Map<number, Pending>()

  function write(message: Record<string, unknown>) {
    if (!child?.stdin?.writable) return false
    child.stdin.write(JSON.stringify({ jsonrpc: "2.0", ...message }) + "\n")
    return true
  }

  function stopped(proc: ChildProcess) {
    if (child !== proc) return
    child = undefined
    ready = undefined
    for (const [id, request] of pending) {
      pending.delete(id)
      request.reject(failure("runtime_unavailable", "homonto runtime stopped; retry, and run homonto doctor if it keeps stopping"))
    }
  }

  function handle(message: any) {
    if (!message || typeof message !== "object") return
    if (message.method === "progress") {
      const p = message.params
      if (p && typeof p.callID === "string" && typeof p.stage === "string") options.progress(p.callID, p.stage)
      return
    }
    if (message.method === "ask") {
      const id = message.id
      options.ask(message.params).then(
        () => write({ id, result: {} }),
        (error: any) => write({ id, error: { code: -32000, message: String(error?.message ?? error),
          data: { code: typeof error?.code === "string" ? error.code : "permission_unavailable" } } }),
      )
      return
    }
    const request = pending.get(message.id)
    if (!request) return
    pending.delete(message.id)
    if (message.error) request.reject(new Error(String(message.error.message ?? "homonto runtime error")))
    else request.resolve(message.result)
  }

  function start() {
    const proc = spawn(options.argv[0], options.argv.slice(1), { cwd: options.cwd, stdio: ["pipe", "pipe", "pipe"] })
    child = proc
    let buffer = ""
    proc.stdout!.setEncoding("utf8")
    proc.stdout!.on("data", (chunk: string) => {
      buffer += chunk
      if (buffer.length > MAX_LINE) { proc.kill(); return }
      let newline: number
      while ((newline = buffer.indexOf("\n")) >= 0) {
        const line = buffer.slice(0, newline)
        buffer = buffer.slice(newline + 1)
        if (!line.trim()) continue
        try { handle(JSON.parse(line)) } catch { /* malformed line */ }
      }
    })
    proc.stderr!.resume()
    proc.stdin!.on("error", () => {})
    proc.on("error", () => stopped(proc))
    proc.on("exit", () => stopped(proc))
  }

  function send(method: string, params: Record<string, unknown>): Promise<any> {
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
      if (!result || result.protocol !== RELAY_PROTOCOL || !Array.isArray(result.tools)) {
        throw failure("runtime_mismatch", "homonto runtime speaks another protocol; run homonto apply with this homonto and restart OpenCode")
      }
      return result.tools as ToolDefinition[]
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
    request,
    // tool runs one tool call; aborting the signal cancels it in the runtime.
    async tool(sessionID: string, callID: string, name: string, args: unknown, signal: AbortSignal): Promise<string> {
      await tools()
      signal.throwIfAborted()
      const cancel = () => { write({ method: "cancel", params: { callID } }) }
      signal.addEventListener("abort", cancel, { once: true })
      try {
        const result = await send("tool", { sessionID, callID, name, args })
        if (!result || typeof result.content !== "string") throw new Error("invalid homonto runtime result")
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
