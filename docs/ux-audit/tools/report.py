#!/usr/bin/env python3
"""report.py <docsDir> [--captures <outDir> --phase before|after] [--check]

<docsDir> is a repository's docs/ux-audit. It holds findings.json (the source of truth: "repo", "title", "views",
"findings") and summary.md (hand-written). This script copies captures in as WebP and writes, from findings.json:
  README.md                      the repository's report: summary, tracker by severity, redundancies, screen index
  screens/<view>/README.md       one report per screen: every screenshot with the findings visible in it, by severity
  screens/<view>/<phase>/<variant>.webp
--check verifies that every reference resolves and every screenshot has a verdict, and writes nothing.
"""
import json, pathlib, sys, concurrent.futures as cf
SEV = ['critical', 'major', 'minor', 'polish']; STATUS = ['open', 'fixed', 'kit', 'deferred', 'rejected']
CAT = ['usability', 'hierarchy', 'layout', 'consistency', 'accessibility', 'redundancy', 'content', 'visual', 'state']
ORDER = ['phone-390-light', 'phone-390-light+scrolled', 'phone-390-dark', 'phone-360-light', 'phone-390-text200', 'reflow-320-light', 'landscape-844-light', 'tablet-768-light', 'tablet-1024-light', 'desktop-1280-light', 'desktop-1280-dark', 'desktop-1920-light']
def conv(job):
    from PIL import Image
    src, dst, force = job
    if not force and dst.exists() and dst.stat().st_mtime >= src.stat().st_mtime: return
    im = Image.open(src).convert('RGB'); dst.parent.mkdir(parents=True, exist_ok=True); im.save(dst, 'WEBP', lossless=True, quality=80, method=5)
def main():
    a = sys.argv[1:]; docs = pathlib.Path(a[0]); check = '--check' in a
    if '--captures' in a:
        out = pathlib.Path(a[a.index('--captures') + 1]); phase = a[a.index('--phase') + 1]
        jobs = [(p, docs / 'screens' / p.parent.name / phase / (p.stem + '.webp'), '--force' in a) for p in out.glob('*/*.png') if not p.name.startswith('_') and 'FAIL' not in p.name]
        with cf.ProcessPoolExecutor(3) as ex: list(ex.map(conv, jobs, chunksize=8))
        print(f'{len(jobs)} captures -> {docs}/screens ({phase})')
        if not (docs / 'findings.json').exists(): return
    D = json.loads((docs / 'findings.json').read_text()); F = D['findings']; V = {v['id']: v for v in D['views']}; bad = []
    ids = [f['id'] for f in F]; bad += [f'duplicate id {i}' for i in set(ids) if ids.count(i) > 1]
    shots = {v: sorted({p.stem for p in (docs / 'screens' / v).glob('*/*.webp')}, key=lambda s: ORDER.index(s) if s in ORDER else 99) for v in V}
    for v in V:
        if not shots[v]: bad.append(f'view {v}: no screenshot')
        if not V[v].get('works'): bad.append(f'view {v}: "works" (what is right about it) is empty')
    for d in (docs / 'screens').glob('*'):
        if d.is_dir() and d.name not in V: bad.append(f'screens/{d.name}: not in "views"')
    for f in F:
        for k in ('id', 'severity', 'category', 'owner', 'title', 'evidence', 'why', 'fix', 'where', 'status'):
            if not f.get(k): bad.append(f"{f.get('id')}: no {k}")
        if f['severity'] not in SEV or f['category'] not in CAT or f['status'] not in STATUS or f['owner'] not in ('tenant', 'kit'): bad.append(f"{f['id']}: a severity, category, status or owner outside the list")
        if f['status'] in ('deferred', 'rejected', 'fixed') and not f.get('resolution'): bad.append(f"{f['id']}: {f['status']} without a resolution")
        for v, caps in f['where'].items():
            if v not in V: bad.append(f"{f['id']}: unknown view {v}"); continue
            for c in (caps if caps != 'all' else []):
                if c not in shots[v]: bad.append(f"{f['id']}: no screenshot {v}/{c}")
        for r in f.get('same_as', []):
            if r not in ids and not r.startswith('KIT-'): bad.append(f"{f['id']}: same_as {r} does not exist")
    if bad: print('\n'.join(bad)); sys.exit(1)
    if check: print(f'ok: {len(V)} screens, {sum(map(len, shots.values()))} screenshots, {len(F)} findings'); return
    seen = lambda f, v, c: v in f['where'] and (f['where'][v] == 'all' or c in f['where'][v])
    link = lambda f, up: f"[{f['id']}]({up}README.md#{f['id'].lower()})"
    for v, meta in V.items():
        mine = sorted((f for f in F if v in f['where']), key=lambda f: SEV.index(f['severity'])); L = [f"# {meta['title']}", '', f"`{meta['route']}`" + (f" · {meta['who']}" if meta.get('who') else '') + (' · kit-owned screen' if meta.get('kit') else ''), '', f"[All findings of {D['repo']}](../../README.md)", '', f"**What works:** {meta['works']}", '']
        if meta.get('verdict'): L += [f"**Verdict{' before the fixes' if (docs / 'screens' / v / 'after').is_dir() and (docs / 'screens' / v / 'before').is_dir() else ''}:** {meta['verdict']}", '']
        L += ['## Findings on this screen', '']
        if mine:
            L += ['| Severity | Finding | Status |', '|---|---|---|'] + [f"| {f['severity']} | {link(f, '../../')} {f['title']} | {f['status']} |" for f in mine]
        else: L += ['None.']
        L += ['', '## Screenshots', '']
        for c in shots[v]:
            here = [f for f in mine if seen(f, v, c)]; before, after = (docs / 'screens' / v / f / (c + '.webp') for f in ('before', 'after')); L += [f'### {c}', '']
            for s in SEV:
                g = [f for f in here if f['severity'] == s]
                if g: L += [f"- **{s}:** " + '; '.join(f"{link(f, '../../')} {f['title']}" for f in g)]
            if not here: L += ['No finding in this capture.']
            w = 260 if c.startswith(('phone', 'reflow')) else 420
            if before.exists() and after.exists(): L += ['', '| Before | After |', '|---|---|', f'| <img src="before/{c}.webp" width="{w}" alt="{meta["title"]}, {c}, before"> | <img src="after/{c}.webp" width="{w}" alt="{meta["title"]}, {c}, after"> |', '']
            else: phase = 'before' if before.exists() else 'after'; L += ['', f'<img src="{phase}/{c}.webp" width="{w if w < 300 else 720}" alt="{meta["title"]}, {c}{", after" if phase == "after" else ""}">', '']
        (docs / 'screens' / v / 'README.md').write_text('\n'.join(L).rstrip() + '\n')
    n = lambda s, st=None: sum(1 for f in F if f['severity'] == s and (st is None or f['status'] == st))
    L = [f"# {D['title']}", '', (docs / 'summary.md').read_text().strip(), '', '## Tracker', '', '| Severity | ' + ' | '.join(STATUS) + ' | total |', '|---|' + '---|' * (len(STATUS) + 1)]
    L += [f'| {s} | ' + ' | '.join(str(n(s, t)) for t in STATUS) + f' | {n(s)} |' for s in SEV] + ['']
    red = [f for f in F if f['category'] == 'redundancy' or len(f['where']) > 2 or f.get('same_as')]
    if red: L += ['## Consolidated: one cause, several screens', '', '| Finding | Owner | Screens | Same cause as |', '|---|---|---|---|'] + [f"| {link(f, '')} {f['title']} | {f['owner']} | {len(f['where'])} | {', '.join(f.get('same_as', [])) or '-'} |" for f in red] + ['']
    for s in SEV:
        g = [f for f in F if f['severity'] == s]
        if not g: continue
        L += [f'## {s.capitalize()}', '']
        for f in g:
            L += [f"### {f['id']}", '', f"**{f['title']}** · {f['category']} · {'kit' if f['owner'] == 'kit' else 'this repository'} · **{f['status']}**", '', f"- **Seen:** {f['evidence']}", f"- **Why it matters:** {f['why']}", f"- **Fix:** {f['fix']}"]
            if f.get('code'): L += [f"- **Code:** {f['code']}"]
            if f.get('same_as'): L += [f"- **Same cause as:** {', '.join(f['same_as'])}"]
            if f.get('resolution'): L += [f"- **Resolution:** {f['resolution']}"]
            L += ['- **Screens:** ' + ', '.join(f"[{V[v]['title']}](screens/{v}/README.md)" + ('' if c == 'all' else f" ({', '.join(c)})") for v, c in f['where'].items()), '']
    L += ['## Screens', '', '| Screen | Route | Screenshots | critical | major | minor | polish |', '|---|---|---|---|---|---|---|']
    for v, m in V.items(): L += [f"| [{m['title']}](screens/{v}/README.md) | `{m['route']}` | {len(shots[v])} | " + ' | '.join(str(sum(1 for f in F if v in f['where'] and f['severity'] == s)) for s in SEV) + ' |']
    (docs / 'README.md').write_text('\n'.join(L).rstrip() + '\n'); print(f'wrote {docs}: {len(V)} screens, {len(F)} findings')
main()
