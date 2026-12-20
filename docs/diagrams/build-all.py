#!/usr/bin/env python3
"""Build every Archify diagram under docs/diagrams/ into docs/static/diagrams/.

Usage: build-all.py [--out DIR] [NAME ...]

A diagram is a directory docs/diagrams/<name>/ holding a ``sequence.json`` or
``spec.json`` (an Archify spec; its ``diagram_type`` picks the archify
subcommand). The pinned archify in node_modules (see package.json) turns it
into a self-contained page, which is then post-processed and written to
<out>/<name>/index.html:

1. External font requests are stripped, so the page makes no network request
   (the monospace stack in the page's CSS is the fallback).
2. The Archify licence notice is added.
3. If the directory has ``step-details.json`` and ``presenter.html.tmpl``, the
   keyboard stepper is added (sequence diagrams only).
4. If it has ``node-details.json`` (any diagram type), the shared
   ``node-details.html.tmpl`` panel is added: focusing a node (click, or Enter)
   shows its what/where/how/when/fails. Keys must be node ids of the spec.
5. ``theme-sync.js`` is added so the page follows the docs site theme when
   framed by the ``archify`` shortcode.

Component ``sources`` and ``meta.repository`` are rejected: Archify only renders
them when it can verify them against a full-history checkout of the public
GitHub repository, which the shallow CI clone and the private repo cannot
provide. Put the evidence in the node's ``where`` detail instead.

The page is both the iframe target and the full-screen page. The build is
deterministic: re-running it on unchanged sources yields no diff. Run it
through ``task docs:diagrams``; CI runs it and fails on any uncommitted diff.
"""
import argparse
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
DEFAULT_OUT = HERE.parent / 'static' / 'diagrams'
ARCHIFY_BIN = HERE / 'node_modules' / '.bin' / 'archify'
ARCHIFY_PKG = HERE / 'node_modules' / 'archify' / 'package.json'
LICENSE_FILE = HERE / 'ARCHIFY-LICENSE'
THEME_SYNC = HERE / 'theme-sync.js'
SPEC_NAMES = ('sequence.json', 'spec.json')
DETAILS_NAME = 'step-details.json'
PRESENTER_NAME = 'presenter.html.tmpl'
NODE_DETAILS_NAME = 'node-details.json'
NODE_TEMPLATE = HERE / 'node-details.html.tmpl'
PLACEHOLDER = '__STEPS__'
NODE_PLACEHOLDER = '__NODES__'
NODE_COLLECTIONS = ('components', 'nodes', 'states', 'participants')
DEFAULT_QUALITY = 'showcase'
ARCHIFY_URL = 'https://github.com/tt-a1i/archify'

# Archify loads JetBrains Mono from Google Fonts: a preconnect, an async
# stylesheet and a <noscript> copy. All of it goes; the CSS font stack falls
# back to a system monospace font.
FONT_LINK = re.compile(r'[ \t]*<link\b[^>]*fonts\.(?:gstatic|googleapis)\.com[^>]*>\n?')
FONT_NOSCRIPT = re.compile(r'[ \t]*<noscript>\s*</noscript>\n?')
FONT_COMMENT = re.compile(
    r'[ \t]*<!-- Async font load:.*?-->\n?', re.DOTALL)
EXTERNAL_REQUEST = re.compile(
    r'''(?:\b(?:href|src)\s*=\s*["']?|url\(\s*["']?|@import\s+["']?)((?:https?:)?//[^\s"')>]+)''')
# Namespace URIs are identifiers, not requests.
NAMESPACE = re.compile(r'^(?:https?:)?//www\.w3\.org/')


def steps(spec, details):
    """Return the ordered step records the presenter script reads."""
    segments = spec.get('segments', [])
    names = {p['id']: p['label'] for p in spec['participants']}
    out = []
    for message in sorted(spec['messages'], key=lambda m: m['y']):
        if message['id'] not in details:
            raise SystemExit(f"missing details for step {message['id']}")
        phase = next((s['label'] for s in segments if s['from'] <= message['y'] <= s['to']), '')
        out.append({
            'id': message['id'], 'phase': phase, 'from': message['from'], 'to': message['to'],
            'fromLabel': names[message['from']], 'toLabel': names[message['to']],
            'label': message['label'], 'note': message.get('note', ''), 'd': details[message['id']],
        })
    return out


def node_ids(spec):
    """Return the ids of every node the spec draws (any diagram type)."""
    return {n['id'] for key in NODE_COLLECTIONS for n in spec.get(key, [])}


def check_node_details(spec, node_details):
    """Fail on detail keys that are not nodes of ``spec`` (dead sidecar entries)."""
    unknown = sorted(set(node_details) - node_ids(spec))
    if unknown:
        raise SystemExit(f'{NODE_DETAILS_NAME} has no node for: ' + ', '.join(unknown))


def check_sources(spec):
    """Reject repository evidence Archify cannot verify in this build."""
    if 'repository' in spec.get('meta', {}) or any('sources' in c for c in spec.get('components', [])):
        raise SystemExit('component sources / meta.repository need a full-history checkout of a public '
                         'GitHub repo (archify --repo-root); put the evidence in node-details.json "where"')


def node_panel(spec, node_details, template):
    """Return the click-for-detail panel markup with its node details inlined."""
    if NODE_PLACEHOLDER not in template:
        raise SystemExit(f'{NODE_TEMPLATE.name} has no {NODE_PLACEHOLDER} placeholder')
    check_node_details(spec, node_details)
    data = json.dumps(node_details, sort_keys=True).replace('</', '<\\/')
    return template.replace(NODE_PLACEHOLDER, data, 1)


def strip_external_fonts(page):
    """Remove the Google Fonts <link> tags (and the comment and empty
    <noscript> that go with them) from an Archify page."""
    page = FONT_LINK.sub('', page)
    page = FONT_NOSCRIPT.sub('', page)
    return FONT_COMMENT.sub('', page)


# A link the reader follows (<a href>) is not a request the page makes; Archify
# 3.x adds a credit link to its GitHub repository.
ANCHOR_HREF = re.compile(r'''(<a\b[^>]*?)\bhref\s*=\s*["']?(?:https?:)?//[^\s"'>]+''')


def external_requests(page):
    """Return the URLs in href/src/url()/@import that point off-site, ignoring <a href> links."""
    page = ANCHOR_HREF.sub(r'\1', page)
    return [m.group(1) for m in EXTERNAL_REQUEST.finditer(page) if not NAMESPACE.match(m.group(1))]


NOTICE_HEAD = 'The diagram above is rendered by Archify'


def licence_notice(version, licence):
    """Return the HTML comment crediting Archify under its MIT licence."""
    if '-->' in licence:
        raise SystemExit('ARCHIFY-LICENSE must not contain "-->"')
    return (f'<!--\n{NOTICE_HEAD} {version} ({ARCHIFY_URL}),\n'
            'whose runtime is embedded in this page. The Archify notice and licence follow:\n\n'
            f'{licence.rstrip()}\n-->\n\n')


def presenter(spec, details, template):
    """Return the stepper markup for ``spec`` with its step list inlined."""
    if PLACEHOLDER not in template:
        raise SystemExit(f'{PRESENTER_NAME} has no {PLACEHOLDER} placeholder')
    data = json.dumps(steps(spec, details)).replace('</', '<\\/')
    return template.replace(PLACEHOLDER, data, 1)


def insert_before_body_end(page, fragment):
    """Insert ``fragment`` before the last </body> of ``page``."""
    end = page.rindex('</body>')
    return page[:end] + fragment + page[end:]


def assemble(page, *, version, licence, spec, details, template, theme_sync, node_details=None, node_template=''):
    """Post-process the plain `archify deliver` output into the final page."""
    if NOTICE_HEAD in page:
        raise SystemExit('input already post-processed; pass the plain archify output')
    page = strip_external_fonts(page)
    fragment = licence_notice(version, licence)
    if details is not None:
        fragment += presenter(spec, details, template)
    if node_details is not None:
        fragment += node_panel(spec, node_details, node_template)
    fragment += f'<script>\n{theme_sync}</script>\n'
    page = insert_before_body_end(page, fragment)
    found = external_requests(page)
    if found:
        raise SystemExit('page still makes external requests: ' + ', '.join(sorted(set(found))))
    return page


def discover(root, names=()):
    """Return (name, spec path) for each diagram directory under ``root``."""
    found = []
    for path in sorted(root.iterdir()):
        spec = next((path / n for n in SPEC_NAMES if (path / n).is_file()), None)
        if path.is_dir() and spec and (not names or path.name in names):
            found.append((path.name, spec))
    missing = set(names) - {n for n, _ in found}
    if missing:
        raise SystemExit('no such diagram: ' + ', '.join(sorted(missing)))
    return found


def run_archify(spec_path, spec, output):
    """Run the pinned archify on ``spec_path``, writing ``output``."""
    if not ARCHIFY_BIN.exists():
        raise SystemExit('archify is not installed: run `pnpm install --frozen-lockfile` in docs/diagrams')
    quality = spec.get('meta', {}).get('quality_profile', DEFAULT_QUALITY)
    env = dict(os.environ, ARCHIFY_UPDATE_CHECK_DISABLED='1')
    done = subprocess.run([str(ARCHIFY_BIN), 'deliver', spec['diagram_type'], str(spec_path), str(output),
                           '--quality', quality], check=True, env=env, capture_output=True, text=True)
    receipt = done.stdout.strip().splitlines()[-1] if done.stdout.strip() else ''
    if f'composition {quality}: pass' not in receipt:
        raise SystemExit(f'{spec_path}: archify did not pass the {quality} quality profile: {receipt}')
    return receipt


def build_diagram(name, spec_path, out_root):
    """Build one diagram into ``out_root/<name>/index.html``."""
    spec = json.loads(spec_path.read_text())
    check_sources(spec)
    src = spec_path.parent
    node_path = src / NODE_DETAILS_NAME
    node_details = json.loads(node_path.read_text()) if node_path.is_file() else None
    details_path = src / DETAILS_NAME
    details = json.loads(details_path.read_text()) if details_path.is_file() else None
    template = (src / PRESENTER_NAME).read_text() if details is not None else ''
    version = json.loads(ARCHIFY_PKG.read_text())['version']
    with tempfile.TemporaryDirectory() as tmp:
        raw = pathlib.Path(tmp) / 'archify.html'
        receipt = run_archify(spec_path, spec, raw)
        print(f'{name}: {receipt}')
        page = assemble(raw.read_text(), version=version, licence=LICENSE_FILE.read_text(), spec=spec,
                        details=details, template=template, theme_sync=THEME_SYNC.read_text(),
                        node_details=node_details, node_template=NODE_TEMPLATE.read_text())
    target = out_root / name / 'index.html'
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(page)
    return target


def main(argv):
    parser = argparse.ArgumentParser(description=__doc__.split('\n\n')[0])
    parser.add_argument('--out', type=pathlib.Path, default=DEFAULT_OUT, help='output root')
    parser.add_argument('names', nargs='*', help='diagram directory names (default: all)')
    args = parser.parse_args(argv[1:])
    diagrams = discover(HERE, args.names)
    if not diagrams:
        raise SystemExit('no diagrams found under docs/diagrams/')
    for name, spec_path in diagrams:
        print(f'built {build_diagram(name, spec_path, args.out)}')


if __name__ == '__main__':
    main(sys.argv)
