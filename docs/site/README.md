# Documentation site

Edit the English Markdown in [`../guides/`](../guides/). The site reads the
working tree for `main` and the three newest local `vX.Y.Z` tags for release
editions. It reads Markdown from those tags, never their build code.

## Preview

With Node 24, npm, Task and Python 3, run this from the repository root:

```sh
task docs-serve
```

Open [localhost:4317](http://127.0.0.1:4317/). For a fast rebuild while the
server runs, use `npm --prefix docs/site run build` in another terminal.
Refresh the browser. Serve the files over HTTP so search can load its index.

`task docs-build` installs the locked dependencies, builds `docs/site/dist/`
and checks local links, assets, heading anchors and search coverage.
To reproduce the release menu in a shallow clone, fetch the release tags
and their objects first. A checkout without tags builds `main` alone.

## Add a guide

1. Add a Markdown file in `docs/guides/` with one `#` title. Use `##` for
   the on-page outline and `###` for subsections. Link to other guides by
   relative `.md` path so the links work in GitHub as well.
2. Link it from the [guide index](../guides/README.md) and add its filename
   without `.md` to `nav` in `layout.mjs`.
3. Run `task docs-build`. Try the new heading with Ctrl+K or ⌘K and
   follow a link to a different edition.

For glossary entries, use a `###` term followed by a definition paragraph
under its alphabetical group. Include a practical example or a related link.

## Write a guide

Give each page one job, following [Diátaxis](https://diataxis.fr/):

| Page type | It answers | Examples |
|---|---|---|
| Tutorial | "Show me, step by step" | `getting-started`, `compare-engines` |
| How-to | "How do I do X?" | `no-workflow`, `to-workflow`, `workflow-cleanup` |
| Explanation | "How does this work, and why?" | `concepts`, `engine-rules` |
| Reference | "What does this flag do?" | `configuration`, `*-reference` |

Link to the other types; don't repeat them. Use the same words
everywhere:

- **Engine**: `no`, `to` or `onto`. Don't call an engine a workflow.
- **`h`**: the `/h-*` commands. It isn't an engine.
- **Workflow**: only for `[workflows.h]`, `[workflow]`, `homonto workflow` and
  other literal names.
- **Assistant**: OpenCode, Claude Code or Antigravity. Keep "harness" for the
  `harnesses` key and the glossary.

Write to "you", put conditions before instructions and use sentence case in
headings. Run each command you document and paste its real output.

## Publish

In the repository's **Settings → Pages**, select **GitHub Actions** as the
source. Run **Actions → Documentation → Run workflow** on `main` for the
first deployment or to retry a failed refresh. The publish job reports
the site URL. Pushes to `main` publish when Pages is enabled. After each
successful stable release, `release.yml` dispatches the same workflow on
`main` to refresh the version menu. Prereleases skip that step. Pull
requests build and check the site without publishing.
