# Archify diagrams

Interactive diagrams for the docs site, rendered by [Archify](https://github.com/tt-a1i/archify) and committed as
static pages. Use them for diagrams too large to read as Mermaid. One directory per diagram:

```text
docs/diagrams/
  package.json, pnpm-lock.yaml   pinned Archify
  build-all.py                   the build
  theme-sync.js                  added to every page, see "Theme sync"
  ARCHIFY-LICENSE                Archify's NOTICE and Apache-2.0 licence, embedded in every page
  node-details.html.tmpl         click-for-detail panel, used when a diagram has node-details.json
  <name>/
    spec.json | sequence.json    Archify spec; its diagram_type picks the Archify subcommand
    node-details.json            optional: what/where/how/when/fails panel per node
    step-details.json            optional, with presenter.html.tmpl: keyboard stepper (sequence diagrams)
    presenter.html.tmpl
```

## Build

```sh
task docs:diagrams
```

It installs the pinned Archify (`pnpm install --frozen-lockfile`, through mise) and runs `build-all.py`, which writes
`docs/static/diagrams/<name>/index.html` for every diagram (or only the names passed to `build-all.py`). The build is
deterministic: a second run changes nothing. Commit the sources and the built pages together. The Docs workflow
rebuilds them and fails the pull request on any difference.

`build-all.py` post-processes each Archify page:

1. Strips the Google Fonts links, so the page makes no external request. The build fails if any `src`, `url()`,
   `@import` or non-link `href` still points off-site. Links the reader follows (`<a href>`) are allowed.
2. Adds Archify's notice and licence as an HTML comment.
3. Adds the stepper when `step-details.json` exists, and the node-details panel when `node-details.json` exists.
4. Adds `theme-sync.js`.

The build fails unless Archify's quality receipt passes the spec's `meta.quality_profile` (`showcase` by default).
Component `sources` and `meta.repository` are rejected: Archify only renders them against a full-history checkout of a
public GitHub repository. Put the evidence in the node's `detail` instead.

## Embed a diagram

```text
{{< archify name="<name>" title="Accessible title" >}}
```

Optional `height` (default `85vh`) and `link` (text of the full-screen link). The shortcode is
`docs/layouts/shortcodes/archify.html`. It frames the built page in an iframe, with an "Open full screen" link and,
without JavaScript, a link to the page. An Archify page is a whole document with its own global CSS and scripts, so it
is framed rather than inlined.

### Theme sync

The docs theme marks dark mode with a `data-dark-mode` attribute on `<html>`, absent in light mode. The shortcode starts
the frame with `?theme=light|dark` and posts `{type: 'archify-theme', theme}` to it on load and whenever the theme
changes. `theme-sync.js`, inside the frame, accepts the message only from the parent window and the same origin, then
clicks Archify's own theme button and restores the reader's stored preference, so the site theme never leaks into the
full-screen page.

## The Archify pin

Archify 3.4.0 is not on the npm registry under that name (an unrelated `archify` package is). The real one is the
GitHub repository `tt-a1i/archify`, tag `v3.4.0`, whose package sits in the `archify/` subdirectory. `package.json`
pins that commit (`50e924bcff4a9c89feb831b3ba94539e9cd84f72`) as a pnpm git-subdirectory dependency, and
`pnpm-lock.yaml` records it. npm cannot install a subdirectory of a git repository, so use pnpm.

To upgrade, change the commit in `package.json`, run `pnpm install` here, re-run `task docs:diagrams` and commit the
lockfile and every rebuilt page.

## Add a diagram

1. Create `docs/diagrams/<name>/spec.json` (or `sequence.json`) following Archify's spec format
   (`node_modules/archify/SKILL.md`, and `archify guide --draft <type>`).
2. Run `task docs:diagrams`.
3. Embed it with the `archify` shortcode and commit the sources and the built page.
