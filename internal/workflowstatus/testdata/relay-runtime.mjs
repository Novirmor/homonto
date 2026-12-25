import assert from "node:assert/strict"
import { createInterface } from "node:readline"
import { pathToFileURL } from "node:url"

// Each new child starts its permission IDs from the same value.
async function serve() {
  const replies = []
  const send = message => process.stdout.write(`${JSON.stringify({ jsonrpc: "2.0", ...message })}\n`)
  for await (const line of createInterface({ input: process.stdin })) {
    const { id, method } = JSON.parse(line)
    if (method === "initialize") send({ id, result: { protocol: 1, tools: [] } })
    else if (method === "begin") {
      send({ method: "ask", id: "ask-1", params: {} })
      send({ id, result: {} })
    } else if (method === "stop") process.exit(0)
    else if (method === "inspect" || method === "collision") {
      if (method === "collision") send({ id, method: "unexpected", result: "not a response" })
      send({ id, result: replies })
    } else replies.push(id)
  }
}

async function testRestart() {
  const { createRuntime } = await import(pathToFileURL(process.argv[2]).href)
  const answers = []
  const runtime = createRuntime({
    argv: [process.execPath, process.argv[1], "--child"],
    cwd: process.cwd(),
    ask: () => new Promise(resolve => answers.push(resolve)),
    progress: () => {},
  })
  try {
    await runtime.request("begin", {})
    await assert.rejects(runtime.request("stop", {}), /runtime stopped/)
    await runtime.request("begin", {})
    assert.equal(answers.length, 2)
    answers[0]()
    assert.deepEqual(await runtime.request("inspect", {}), [])
    answers[1]()
    assert.deepEqual(await runtime.request("collision", {}), ["ask-1"])
  } finally {
    runtime.dispose()
  }
}

if (process.argv[2] === "--child") await serve()
else await testRestart()
