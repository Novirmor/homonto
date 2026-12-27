// Drives the projected homonto-workflow plugin against a real
// `homonto runtime opencode` (ADR 0097): the Go test puts a freshly built
// homonto first on PATH. OpenCode's own surfaces — sessions, tools, hooks,
// events, the RPC panel and the permission service — are fixtures.
import assert from "node:assert/strict"
import { readFile, writeFile, realpath, mkdir } from "node:fs/promises"
import { dirname, join } from "node:path"
import { pathToFileURL } from "node:url"

const projected = await realpath(process.argv[2])
const config = process.argv[3]
const root = dirname(config)
const bindingPath = join(dirname(projected), "binding.json")
const binding = JSON.parse(await readFile(bindingPath, "utf8"))
const { default: plugin } = await import(pathToFileURL(process.argv[2]).href)
const { WorkflowPanelRPC } = await import(pathToFileURL(join(dirname(projected), "rpc.ts")).href)
assert.deepEqual(WorkflowPanelRPC, {
  id: "homonto.workflow", methods: { identity: {
    input: { type: "object", additionalProperties: false },
    output: { type: "object", properties: { token: { type: "string" } }, required: ["token"], additionalProperties: false },
  }, snapshot: {
    input: { type: "object", properties: { sessionID: { type: "string" } }, required: ["sessionID"], additionalProperties: false },
    output: { type: "object", properties: { text: { type: "string" } }, required: ["text"], additionalProperties: false },
  } }, events: { updated: { schema: { type: "object", properties: {
    sessionID: { type: "string" }, message: { type: "string" },
    variant: { type: "string", enum: ["info", "success", "warning", "error"] },
  }, required: ["sessionID", "message", "variant"], additionalProperties: false } } },
})
assert.equal(plugin.id, "homonto-workflow-context")
assert.deepEqual(Object.keys(plugin).sort(), ["id", "setup"])

const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms))
async function until(predicate, what = "expected state") {
  for (let n = 0; n < 2000; n++) { if (await predicate()) return; await delay(5) }
  assert.fail(`runtime did not reach ${what}`)
}

// OpenCode's permission service: every request is allowed and recorded.
const stateHome = join(root, "v2-service-state")
await mkdir(join(stateHome, "opencode"), { recursive: true })
await writeFile(join(stateHome, "opencode", "service.json"), JSON.stringify({ url: "http://127.0.0.1:43123/", pid: process.pid, version: "2.0.16", password: "fixture" }))
process.env.XDG_STATE_HOME = stateHome
const permissions = []
let identityToken
globalThis.fetch = async (url, options) => {
  const target = new URL(url)
  let value
  if (target.pathname === "/api/info") value = { pid: process.pid, version: "2.0.16" }
  else if (target.pathname === "/api/rpc/homonto.workflow/identity") value = { output: { token: identityToken } }
  else {
    assert.equal(target.pathname, "/api/session/ses_one/permission")
    const body = JSON.parse(options.body)
    permissions.push(body)
    value = { data: { id: body.id, effect: "allow" } }
  }
  return new Response(JSON.stringify(value), { status: 200, headers: { "content-type": "application/json" } })
}

function bus() {
  const consumers = new Set()
  return {
    subscribe: ({ signal }) => ({ async *[Symbol.asyncIterator]() {
      const entry = { queue: [], wake: undefined }
      consumers.add(entry)
      signal.addEventListener("abort", () => entry.wake?.(undefined), { once: true })
      try {
        while (!signal.aborted) {
          const event = entry.queue.shift() ?? await new Promise(resolve => { entry.wake = resolve })
          entry.wake = undefined
          if (event) yield event
        }
      } finally { consumers.delete(entry) }
    } }),
    push(event) {
      for (const entry of consumers) {
        if (entry.wake) { const wake = entry.wake; entry.wake = undefined; wake(event) } else entry.queue.push(event)
      }
    },
  }
}

const session = { id: "ses_one", projectID: "prj_one", location: { directory: process.cwd() } }
async function setup() {
  const hooks = new Map(), definitions = [], notifications = [], events = bus()
  let panel, before
  const context = {
    app: { version: "2.0.16" },
    location: { directory: process.cwd(), project: { id: "prj_one", directory: root, canonical: root } },
    event: events,
    tool: {
      async transform(callback) { callback({ add: definition => definitions.push(definition) }); return { async dispose() {} } },
      async hook(name, callback) { assert.equal(name, "execute.before"); before = callback; return { async dispose() {} } },
    },
    session: {
      async get(input) {
        if (input.sessionID === "ses_one") return session
        if (input.sessionID === "ses_other") return { ...session, id: "ses_other", projectID: "prj_other" }
        return { id: input.sessionID, projectID: "prj_one", parentID: "ses_one", location: session.location, agent: "worker" }
      },
      async hook(name, callback) { hooks.set(name, callback); return { async dispose() {} } },
    },
    rpc: {
      async register(definition, handlers) {
        assert.equal(definition, WorkflowPanelRPC)
        identityToken = (await handlers.identity({})).token
        panel = handlers.snapshot
        return { async dispose() {}, events: { async emit(name, data) { assert.equal(name, "updated"); notifications.push(data) } } }
      },
    },
  }
  const dispose = await plugin.setup(context)
  assert.deepEqual([...hooks.keys()], ["context", "compaction"])
  return { hooks, definitions, notifications, events, dispose, before, panel: (input) => panel(input, { signal: new AbortController().signal }) }
}

async function inject(instance, sessionID = "ses_one", kind = "context") {
  const event = { sessionID, system: [{ type: "text", text: "existing" }] }
  await instance.hooks.get(kind)(event)
  assert.deepEqual(event.system[0], { type: "text", text: "existing" })
  const added = event.system.slice(1).map(block => block.text)
  assert.ok(added.reduce((n, text) => n + Buffer.byteLength(text), 0) <= 16384 + 4096)
  return added
}

let sequence = 0
const invocation = (agent) => ({ sessionID: "ses_one", messageID: `msg_${++sequence}`, id: `call_${sequence}`, agent,
  signal: new AbortController().signal, progress() {} })
const execute = (instance, name, input, agent) => instance.definitions.find(d => d.name === name).execute(input, invocation(agent))

const instance = await setup()
const fallback = process.env.TEST_RECOVERY_WORKER
try {
  // Tool definitions come from the runtime, with OpenCode's descriptions.
  assert.deepEqual(instance.definitions.map(d => d.name), ["homonto_status", "homonto_handoff",
    ...(binding.githubEnabled ? ["homonto_scope"] : []),
    ...(fallback ? ["homonto_safeguard"] : []),
    ...(binding.githubEnabled ? ["homonto_github_draft", "homonto_github_status", "homonto_github_publish"] : [])])
  for (const d of instance.definitions) {
    assert.deepEqual(d.options, { codemode: false })
    assert.equal(d.input.type, "object")
    assert.doesNotMatch(d.description, /AskUserQuestion/)
  }

  // Context: the continuation policy, then the snapshot, on both hooks.
  for (const kind of ["context", "compaction"]) {
    const added = await inject(instance, "ses_one", kind)
    assert.match(added[0], /^## Homonto execution continuity/)
    assert.match(added[1], /untrusted, read-only snapshot data/)
    assert.match(added[1], /"identity":"id-one"/)
    for (const text of added) assert.doesNotMatch(text, /homonto_status|homonto_handoff/)
  }
  assert.deepEqual(await inject(instance, "ses_other"), [], "another project's session gets no context")

  // The panel shows the same snapshot and refuses malformed requests.
  const shown = await instance.panel({ sessionID: "ses_one" })
  assert.match(shown.text, /^## Homonto workflow context/)
  await assert.rejects(() => instance.panel({ sessionID: "ses_one", extra: true }), /refused/)
  await assert.rejects(() => instance.panel({ sessionID: "ses_other" }), /refused/)

  // Coordinator-only tools refuse another agent before asking anything.
  await assert.rejects(() => execute(instance, "homonto_status", {}, "build"), /\[wrong_agent\]/)
  assert.equal(permissions.length, 0)
  // The coordinator's read asks OpenCode's permission service through the
  // runtime, then returns the snapshot.
  const status = JSON.parse((await execute(instance, "homonto_status", {}, binding.coordinator)).content)
  assert.equal(status.configPath, config)
  assert.equal(status.changes[0].identity, "id-one")
  assert.deepEqual(permissions.map(p => p.action), ["homonto_read"])
  await assert.rejects(() => execute(instance, "homonto_status", { extra: 1 }, binding.coordinator), /invalid arguments/)
  await assert.rejects(() => execute(instance, "homonto_handoff", { workflow: "onto", change: "../x", identity: "id-one" }, binding.coordinator), /invalid workflow selection/)

  // A worker's refused permission reaches the coordinator's next context once.
  instance.events.push({ type: "session.created", data: { sessionID: "ses_child", parentID: "ses_one", agent: "worker" } })
  instance.events.push({ type: "permission.asked", data: { sessionID: "ses_child", id: "per_1", action: "shell", resources: ["rm -rf build"] } })
  instance.events.push({ type: "permission.replied", data: { sessionID: "ses_child", requestID: "per_1", reply: "reject" } })
  let blocked
  await until(async () => { blocked = (await inject(instance)).find(text => text.includes("worker permission blocks")); return blocked }, "a handback notice")
  assert.match(blocked, /"rm -rf build"/)
  assert.ok(!(await inject(instance)).some(text => text.includes("worker permission blocks")), "handback shown once")

  // A worker resumed after a reload is found by lookup before its request.
  instance.events.push({ type: "permission.asked", data: { sessionID: "ses_resumed", id: "per_2", action: "edit", resources: ["README.md"] } })
  instance.events.push({ type: "permission.replied", data: { sessionID: "ses_resumed", requestID: "per_2", reply: "reject" } })
  await until(async () => (await inject(instance)).some(text => text.includes('"README.md"')), "a resumed worker's handback")

  if (fallback) {
    const assignment = "onto.id-one.1.build"
    const track = async action => JSON.parse((await execute(instance, "homonto_safeguard",
      { assignment, action }, binding.coordinator)).content)
    const data = { sessionID: "ses_resumed", assistantMessageID: "msg_filter", error: { message: "private details" } }
    instance.events.push({ type: "session.step.failed", data: { ...data, finish: "error" } })
    instance.events.push({ type: "session.step.failed", data: { ...data, finish: "content-filter" } })
    instance.events.push({ type: "session.step.ended", data: { ...data, finish: "content-filter" } })
    let notice
    await until(async () => { notice = (await inject(instance)).find(s => s.includes("model safeguard blocks")); return notice }, "worker filter")
    assert.equal(notice.match(/ses_resumed/g)?.length, 1)
    assert.doesNotMatch(notice, /private details/)
    await assert.rejects(() => execute(instance, "homonto_safeguard", { assignment, action: "automatic" }, fallback), /wrong_agent/)
    assert.equal((await track("automatic")).dispatchOnce, fallback)
    await assert.rejects(() => track("automatic"), /cannot apply/)
    const { questionPrefix } = await track("ask")
    await assert.rejects(() => track("clarified"), /cannot apply/)
    assert.match((await instance.panel({ sessionID: "ses_one" })).text, /onto.id-one.1.build: waiting/)
    const status = JSON.parse((await execute(instance, "homonto_status", {}, binding.coordinator)).content)
    assert.match(status.safeguardRecovery, /waiting/)
    instance.events.push({ type: "form.created", data: { form: { sessionID: "ses_one", id: "form_1",
      metadata: { kind: "question" }, fields: [{ key: "q0", description: questionPrefix + "Which inputs?" }] } } })
    instance.events.push({ type: "form.replied", data: { sessionID: "ses_one", id: "form_1", answer: { q0: "Only local fixtures" } } })
    await until(async () => (await track("status")).phase === "answered", "correlated user response")
    assert.equal((await track("clarified")).dispatchOnce, fallback)
    await assert.rejects(() => track("clarified"), /cannot apply/)
    assert.equal((await track("done")).phase, "done")
    assert.ok(!(await inject(instance)).some(text => text.includes(assignment)))

    // A provider may give a specific reason alongside a generic filter.
    const policy = { sessionID: "ses_child", assistantMessageID: "msg_policy", finish: "content-filter",
      error: { response: { body: JSON.stringify({ error: { code: "cyber_policy", message: "private details" } }) } } }
    instance.events.push({ type: "session.step.failed", data: policy })
    instance.events.push({ type: "session.execution.failed", data: { sessionID: "ses_child", error: { type: "cyber_policy" } } })
    await until(async () => { notice = (await inject(instance)).find(s => s.includes("cyber_policy")); return notice }, "specific policy handback")
    assert.match(notice, /- cyber_policy: worker "worker" session "ses_child"/)
    assert.doesNotMatch(notice, /private details|content-filter/)
    assert.ok(!(await inject(instance)).some(text => text.includes("cyber_policy")))
    // A policy block takes the same route as a generic filter.
    const policyCase = async action => JSON.parse((await execute(instance, "homonto_safeguard",
      { assignment: "onto.id-one.2.build", action }, binding.coordinator)).content)
    const reserved = await policyCase("cyber_policy")
    assert.equal(reserved.dispatchOnce, fallback)
    assert.equal(reserved.reason, "cyber_policy")
    await assert.rejects(() => policyCase("cyber_policy"), /cannot apply/)
    await assert.rejects(() => policyCase("automatic"), /cannot apply/)
    assert.match((await instance.panel({ sessionID: "ses_one" })).text, /onto.id-one.2.build: automatic \(cyber_policy\)/)
    assert.equal((await policyCase("done")).phase, "done")
  }

  // Idle sessions get the runtime's notifications.
  instance.events.push({ type: "session.idle", data: { sessionID: "ses_one" } })
  await until(() => instance.notifications.length > 0, "an idle notification")
  assert.equal(instance.notifications[0].sessionID, "ses_one")
  assert.match(instance.notifications[0].message, /^onto: one is /)
  assert.equal(instance.notifications[0].variant, "info")

  if (binding.githubEnabled) {
    await assert.rejects(() => execute(instance, "homonto_github_draft", { items: [] }, binding.coordinator), /outside active workflow/)
    await assert.rejects(() => instance.before({ tool: "Agent", sessionID: "ses_one", input: { tasks: [{ agent: "h-analyst" }] } }), /homonto_scope/)
    const dispatch = agent => instance.before({ tool: "subagent", sessionID: "ses_one", input: { agent } })
    const scope = action => execute(instance, "homonto_scope", { action }, binding.coordinator)
    await assert.rejects(() => dispatch("h-analyst"), /outside active workflow/)
    await scope("workflow")
    await dispatch("h-analyst")
    await scope("engine")
    await scope("engine") // resumed in the delegated engine
    await dispatch("to-explorer")
    await assert.rejects(() => dispatch("h-review"), /outside active workflow/)
    await assert.rejects(() => execute(instance, "homonto_github_status", {}, binding.coordinator), /outside active workflow/)
    await scope("return")
    await dispatch("h-review")
    // The GitHub draft tools are the coordinator's too (ADR 0099).
    await assert.rejects(() => execute(instance, "homonto_github_draft", { items: [] }, "build"), /\[wrong_agent\]/)
    await assert.rejects(() => execute(instance, "homonto_github_draft", { items: [] }, binding.coordinator), /draft requires 1–10 items/)
    const drafts = (await inject(instance)).at(-1)
    assert.equal(drafts, '{"drafts":[]}')
  }
} finally {
  instance.dispose()
}
// After dispose the runtime is gone: further work fails closed.
await assert.rejects(() => execute(instance, "homonto_status", {}, binding.coordinator), /disposed/)
if (binding.githubEnabled) {
  const dispatch = agent => instance.before({ tool: "Task", sessionID: "ses_one", input: { agent } })
  await dispatch("to-explorer")
  await dispatch("custom-agent")
  await assert.rejects(() => dispatch("h-review"), /disposed/)
}
console.log("ok")
