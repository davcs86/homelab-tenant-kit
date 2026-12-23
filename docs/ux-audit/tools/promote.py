#!/usr/bin/env python3
"""promote.py <kitDocs> <tenant=docsDir>... [--check]

Writes <kitDocs>/PROMOTION.md, the report of what moves into the tenant kit, from the audits' findings.json:
  promotion.json   hand-written: "intro", "pieces" [{"id", "name", "kind", "what", "closes": [KIT ids], "design",
                   "tenants"}], "order", "shared" [[what, seen in, goes where]], "questions" [{"title", "text", "closes"}]
Every kit finding belongs to exactly one piece or question; every tenant finding with owner "kit" names a kit finding
in same_as. Anything left over fails.
"""
import json, pathlib, sys
SEV = ['critical', 'major', 'minor', 'polish']
def main():
    a = [x for x in sys.argv[1:] if x != '--check']; kit = pathlib.Path(a[0]); K = json.loads((kit / 'findings.json').read_text())['findings']; P = json.loads((kit / 'promotion.json').read_text())
    T = {n: json.loads((pathlib.Path(d) / 'findings.json').read_text())['findings'] for n, d in (x.split('=', 1) for x in a[1:])}; by = {f['id']: f for f in K}; bad = []; seen = {i: {} for i in by}; home = {}
    for kind in ('pieces', 'questions'):
        for p in P[kind]:
            for i in p['closes']:
                if i not in by: bad.append(f"{p.get('id') or p['title']}: unknown {i}")
                elif i in home: bad.append(f'{i} is in {home[i]} and in ' + (p.get('id') or p['title']))
                home[i] = p.get('id') or p['title']
    bad += [f'{i} ({by[i]["title"]}) is in no piece' for i in by if i not in home]
    for n, fs in T.items():
        for f in fs:
            to = [r for r in f.get('same_as', []) if r.startswith('KIT-')]
            if f['owner'] == 'kit' and not to: bad.append(f"{n} {f['id']} ({f['title']}): owner kit, but no KIT finding in same_as")
            for r in to:
                if r not in by: bad.append(f"{n} {f['id']}: unknown {r}")
                else: seen[r].setdefault(n, []).append(f['id'])
    if bad: print('\n'.join(bad)); sys.exit(1)
    if '--check' in sys.argv: print(f'ok: {len(K)} kit findings, {len(P["pieces"])} pieces, {len(P["questions"])} questions, {sum(len(v) for s in seen.values() for v in s.values())} tenant references'); return
    url = lambda n, i: f'[{i}](https://github.com/davcs86/{n}/blob/main/docs/ux-audit/README.md#{i.lower()})'
    fl = lambda i: f'[{i}](README.md#{i.lower()})'; worst = lambda p: min((SEV.index(by[i]['severity']) for i in p['closes']), default=3)
    L = ['# What moves into the tenant kit', '', P['intro'].strip(), '', '## The changes', '', '| | Change | Kind | Worst finding | Findings | Tenants that show it |', '|---|---|---|---|---|---|']
    pieces = sorted(P['pieces'], key=worst)
    for p in pieces:
        t = sorted({n for i in p['closes'] for n in seen[i]}); L += [f"| [{p['id']}](#{p['id'].lower()}) | {p['name']} | {p['kind']} | {SEV[worst(p)]} | {len(p['closes'])} | {', '.join(t) or 'the reference tenant only'} |"]
    L += ['']
    if P.get('order'): L += ['## The order', '', P['order'].strip(), '']
    for p in pieces:
        L += [f"### {p['id']}", '', f"**{p['name']}** · {p['kind']}", '', p['what'], '']
        if p.get('design'): L += [f"**Design documents:** {p['design']}", '']
        if p.get('tenants'): L += [f"**After the upgrade a tenant:** {p['tenants']}", '']
        L += ['| Closes | Severity | Status | Seen in tenants as |', '|---|---|---|---|']
        for i in sorted(p['closes'], key=lambda i: SEV.index(by[i]['severity'])): L += [f"| {fl(i)} {by[i]['title']} | {by[i]['severity']} | {by[i]['status']} | " + ('; '.join(f"{n} " + ', '.join(url(n, x) for x in xs) for n, xs in seen[i].items()) or '-') + ' |']
        L += ['']
    if P.get('shared'):
        L += ['## What the tenants share without a finding in the kit', '', '| What | Seen in | Goes where |', '|---|---|---|'] + ['| ' + ' | '.join(r) + ' |' for r in P['shared']] + ['']
    if P['questions']:
        L += ['## For the owner to decide', '']
        for q in P['questions']: L += [f"### {q['title']}", '', q['text'], ''] + (['Findings: ' + ', '.join(fl(i) for i in q['closes']), ''] if q['closes'] else [])
    (kit / 'PROMOTION.md').write_text('\n'.join(L).rstrip() + '\n'); print(f'wrote {kit}/PROMOTION.md: {len(pieces)} changes, {len(P["questions"])} questions')
main()
