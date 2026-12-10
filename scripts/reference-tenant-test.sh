#!/usr/bin/env bash
# reference-tenant.sh's self-test. With --quick (the configs job), only what needs no build: each bad argument is
# refused (exit 2, naming it) before anything is written. Without it (the reference job), also: an overlay touching a
# kit-owned path is refused; then, on one built copy, the comparison passes unchanged, and fails, naming at least one
# baseline, with one palette token's lightness moved by 0.01. Needs what reference-tenant.sh needs; REFERENCE_WORK names
# the directory the copy is built in and kept.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$here/reference-tenant.sh"
KIT="$(cd "$here/.." && pwd)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/reference-test-XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
case "${1:-}" in
  "") QUICK="" ;;
  --quick) QUICK=1 ;;
  *) echo "usage: reference-tenant-test.sh [--quick]" >&2; exit 2 ;;
esac

baselines() { if [ -d "$KIT/testdata/reference/baselines" ]; then find "$KIT/testdata/reference/baselines" -type f | sort | xargs -r sha256sum; fi; }

# refused <case> <what the refusal says> [env assignments...] -- <arguments...>: exit 2, saying it, with no work
# directory made and the baselines as they were.
refused() {
  local name="$1" says="$2" envs=() out code=0 before
  shift 2
  while [ "$1" != -- ]; do envs+=("$1"); shift; done
  shift
  before="$(baselines)"
  mkdir -p "$WORK/tmp"
  out="$(env "${envs[@]}" TMPDIR="$WORK/tmp" "$BASH" "$SCRIPT" "$@" 2>&1)" || code=$?
  [ "$code" -eq 2 ] || { echo "FAIL $name: exit $code, want 2: $out" >&2; exit 1; }
  grep -qF -- "$says" <<<"$out" || { echo "FAIL $name: the refusal does not say \"$says\": $out" >&2; exit 1; }
  [ -z "$(ls -A "$WORK/tmp")" ] || { echo "FAIL $name: it made $(ls "$WORK/tmp")" >&2; exit 1; }
  [ "$before" = "$(baselines)" ] || { echo "FAIL $name: the baselines changed" >&2; exit 1; }
  echo "PASS refuses $name"
}

echo test >"$WORK/palette.css"
refused "an unknown argument" "unknown argument --every" -- --every
refused "an option without its value" "--pages needs a value" -- --pages
refused "a tolerance that is not a ratio" "is not a ratio from 0 to 1" -- --tolerance 2
refused "a tolerance that is not a number" "is not a ratio from 0 to 1" -- --tolerance 0.0.1
refused "a page that does not exist" "no page nosuch; the pages are" -- --pages login,nosuch
refused "a palette that does not exist" "no such file" -- --palette "$WORK/nosuch.css"
refused "baselines that do not exist" "no such directory" -- --baselines "$WORK/nosuch" --palette "$WORK/palette.css"
refused "--update under CI" "never by CI" CI=true -- --update
refused "--update with a tolerance" "a tolerance is for a comparison" -u CI -- --update --tolerance 0.1
# A palette proof (--palette with --baselines) compares its product's own baselines: never written, at its tolerance,
# showing its app name, and only pages it has baselines of.
WARM="$KIT/testdata/reference/palettes/warm"
refused "a palette proof with --update" "never written" -u CI -- --update --palette "$WARM/palette.css" --baselines "$WARM/baselines"
refused "a palette proof without its tolerance" "give its product's own --tolerance" -- --palette "$WARM/palette.css" --baselines "$WARM/baselines"
mkdir -p "$WORK/no-name/light/sign-in"
refused "a palette proof without an app name" "no app-name" -- --palette "$WARM/palette.css" --baselines "$WORK/no-name" --tolerance 0.08
refused "a palette proof of a page it has no baseline of" "holds no baseline of page login" -- --palette "$WARM/palette.css" --baselines "$WARM/baselines" --tolerance 0.08 --pages sign-in,login
[ -n "$QUICK" ] && exit 0

# An overlay may add tenant-owned files only: not a kit-owned file, nor one under a kit-owned link.
mkdir -p "$WORK/kit-file/ui/src/routes/login" "$WORK/kit-link/.claude/skills/extra"
echo '<p>not the kit login</p>' >"$WORK/kit-file/ui/src/routes/login/+page.svelte"
echo '# extra' >"$WORK/kit-link/.claude/skills/extra/SKILL.md"
check_overlay() {
  local name="$1" overlay="$2" says="$3" out code=0
  mkdir -p "$WORK/copy-$name"
  out="$(REFERENCE_OVERLAY="$overlay" REFERENCE_WORK="$WORK/copy-$name" "$BASH" "$SCRIPT" 2>&1)" || code=$?
  if [ "$code" -ne 2 ] || ! grep -qF -- "$says" <<<"$out"; then
    echo "FAIL the overlay with $name: exit $code: $out" >&2
    exit 1
  fi
  [ ! -f "$WORK/copy-$name/ready" ] || { echo "FAIL the overlay with $name: the copy was built" >&2; exit 1; }
  rm -rf "$WORK/copy-$name"
  echo "PASS refuses an overlay with $name"
}
check_overlay "a kit-owned file" "$WORK/kit-file" "touches ui/src/routes/login/+page.svelte, under the kit-owned ui/src/routes/login/+page.svelte"
check_overlay "a file under a kit-owned link" "$WORK/kit-link" "under the kit-owned .claude/skills"

# One built copy, compared twice: in REFERENCE_WORK if set (kept, so CI can upload the differing images), else here.
export REFERENCE_WORK="${REFERENCE_WORK:-$WORK/copy}"
mkdir -p "$REFERENCE_WORK"
if ! "$BASH" "$SCRIPT"; then
  echo "FAIL the unchanged reference tenant differs from its baselines" >&2
  exit 1
fi
echo "PASS the unchanged reference tenant matches its baselines"

# The kit's light --primary, its lightness (the first oklch component) moved by 0.01.
primary="$(sed -n 's/^\t--primary: oklch(\([0-9.]*\) \(.*\));$/\1 \2/p' "$KIT/ui/packages/tenant-kit-ui/src/lib/tokens.css" | head -n 1)"
[ -n "$primary" ] || { echo "FAIL no --primary in tokens.css" >&2; exit 1; }
read -r lightness rest <<<"$primary"
moved="$(awk -v l="$lightness" 'BEGIN { printf "%.3f", l + 0.01 }')"
printf ':root {\n\t--primary: oklch(%s %s);\n}\n' "$moved" "$rest" >"$WORK/moved.css"
echo "== --primary: oklch($lightness $rest) -> oklch($moved $rest), light theme"
code=0
out="$("$BASH" "$SCRIPT" --palette "$WORK/moved.css" 2>&1)" || code=$?
echo "$out" | tail -n 40
[ "$code" -eq 1 ] || { echo "FAIL the moved palette: exit $code, want 1" >&2; exit 1; }
if ! grep -Eq "differs: .*/baselines/[a-z-]+/[a-z-]+/[0-9]{2}-[a-z0-9-]+\.png$" <<<"$out"; then
  echo "FAIL the moved palette failed without naming a baseline that differs" >&2
  exit 1
fi
echo "PASS a palette token moved by 0.01 lightness fails, naming $(grep -c 'differs: ' <<<"$out") baselines"
