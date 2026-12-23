# Tools of the UX audits

The reports of the kit and of its tenants are generated. `findings.json` is the source of each; `summary.md` is written
by hand. Change those two and generate again, never a `README.md`. The tools are kept here once, for every repository.

```sh
tools=docs/ux-audit/tools
python3 $tools/report.py docs/ux-audit                 # README.md and one report per screen
python3 $tools/report.py docs/ux-audit --check         # every reference resolves, every screenshot has a verdict
python3 $tools/report.py docs/ux-audit --captures <dir> --phase after   # adds screenshots, as lossless WebP (needs Pillow)
python3 $tools/syncfix.py <kit>/docs/ux-audit <tenant>/docs/ux-audit --write   # a kit finding's fix, copied to a tenant
python3 $tools/promote.py docs/ux-audit commsgun=<dir> glpbuddy=<dir> …        # PROMOTION.md, from promotion.json
```
