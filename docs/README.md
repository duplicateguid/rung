# Documentation site

This folder is a [Hugo](https://gohugo.io) site using the
[arcane-docs](https://github.com/duplicateguid/arcane-docs) theme. Hugo, Dart Sass and Go are pinned in the
repository's `mise.toml`. The `docs:*` tasks run Hugo through `mise exec`, which installs the pinned versions on first
use, so mise needs to be installed but not activated in your shell.

| Task | Does |
|---|---|
| `task docs:serve` | Live-reloading site at http://localhost:1313. |
| `task docs:build` | Builds into `docs/public`. Any Hugo warning fails the build. |
| `task docs:diagrams` | Rebuilds the Archify diagrams; see [diagrams/README.md](diagrams/README.md). |

The `Docs` workflow (`.github/workflows/docs.yaml`) runs the same build on every pull request that touches `docs/`.
It deploys to GitHub Pages on a push to `main`.

## The theme version

`go.mod` names no dependency, so every fresh build takes the newest theme release. A build adds a `require` line to
`go.mod` and writes `go.sum` (which is ignored). `go.mod` then shows as modified in your checkout: do not commit that
change.

## Layout

| Path | Contents |
|---|---|
| `hugo.toml` | Site config: title, description, menu, theme module import |
| `content/docs/` | Documentation pages, in Markdown |
| `layouts/docs/_markup/render-codeblock-mermaid.html` | Renders a `mermaid` code block as a diagram with zoom, pan and full screen |
| `layouts/shortcodes/archify.html` | Embeds an Archify diagram built into `static/diagrams/<name>/` |
| `diagrams/`, `static/diagrams/` | Archify diagram sources and the built pages |
| `assets/logo-light.svg`, `assets/logo-dark.svg` | The logo the repository's `README.md` shows |
| `assets/css/custom.css` | Styles for the Mermaid viewer and the Archify frames, on top of the theme's |
| `assets/js/mermaid/` | Self-hosted Mermaid and its viewer (see its README) |

`/` redirects to `/docs/`.

## Writing pages

- Start each page with front matter holding its `title`, a one-line `description`, an `icon` (a Google Material icon
  name) and a `weight`; the theme renders the title as the page heading, so the Markdown starts at `##`.
- A page gets into the sidebar by where its file is: the sidebar follows the folders under `content/docs/`, and the
  `weight` in a page's front matter orders it among its siblings. A folder is a section, described by its `_index.md`.
- Keep weights unique across the whole of `content/docs/`, in sidebar order: the previous and next links sort all
  pages by weight, whichever folder they are in.
- Link to another page by its file, relative to the current one: `[config](config.md#targets)`. Links then work on
  GitHub and on the site.
- Link to files outside `docs/` with a full GitHub URL.

The theme's [README](https://github.com/duplicateguid/arcane-docs#readme) covers the rest: settings, shortcodes and how
to change the look.
