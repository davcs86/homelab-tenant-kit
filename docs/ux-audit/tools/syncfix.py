#!/usr/bin/env python3
"""syncfix.py <kitDocs> <tenantDocs> [--write]

A tenant's finding with owner "kit" takes the severity, the fix and the code of the kit finding in same_as, so that one
fault never has two answers. What only this tenant has to do stands in "here", and follows the kit's fix. Without
--write it lists what differs. With several ids in same_as the severity is the worst and the fixes follow each other.
"""
import json, pathlib, sys
SEV = ['critical', 'major', 'minor', 'polish']
kit, ten = (pathlib.Path(a) / 'findings.json' for a in sys.argv[1:3]); write = '--write' in sys.argv
K = {f['id']: f for f in json.loads(kit.read_text())['findings']}; d = json.loads(ten.read_text()); n = 0
for f in d['findings']:
    ks = [K[i] for i in f.get('same_as') or [] if i in K]
    if f['owner'] != 'kit' or not ks: continue
    sev = min((k['severity'] for k in ks), key=SEV.index)
    fix = ' '.join([k['fix'] for k in ks] + ([f['here']] if f.get('here') else [])); code = '; '.join(k['code'] for k in ks)
    if (sev, fix, code) == (f['severity'], f['fix'], f['code']): continue
    n += 1; print(f['id'], '+'.join(k['id'] for k in ks), f"{f['severity']} -> {sev}" if sev != f['severity'] else sev, 'fix differs' if fix != f['fix'] else 'code differs')
    if write: f.update(severity=sev, fix=fix, code=code)
if write: ten.write_text(json.dumps(d, indent=1, ensure_ascii=False) + '\n')
print(n, 'taken from the kit' if write else 'differ'); sys.exit(0 if write or not n else 1)
