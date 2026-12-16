#!/usr/bin/env bash
# Exercises role-set-configs.sh's decisions against a fake go, which renders a configuration's "# digests:" line: which
# configurations run every role set, and what makes two of them one UI.
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/role-set-configs.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin" "$WORK/configs" "$WORK/overlays"
export GENERATED_TENANTS_OVERLAYS="$WORK/overlays"

# go -C <dir> run <main.go> <out-dir> <tenantkit.yaml>...: one "<hash>  kit  <path>" line per word "path=hash".
cat >"$WORK/bin/go" <<'FAKE'
#!/usr/bin/env bash
[ "$1" = -C ] && [ "$3" = run ] || exit 2
out="$5"
shift 5
for config in "$@"; do
  for word in $(sed -n 's/^# digests: //p' "$config"); do echo "${word#*=}  kit  ${word%%=*}"; done >"$out/$(basename "$config" .yaml).digests"
done
FAKE
chmod +x "$WORK/bin/go"

# config <name> <digests> [line...]: writes a configuration and prints its path.
config() {
  local name="$1" digests="$2"
  shift 2
  { printf '%s\n' "name: $name" "$@"; echo "# digests: $digests"; } >"$WORK/configs/$name.yaml"
  echo "$WORK/configs/$name.yaml"
}
# listed <configs...>: the names role-set-configs.sh prints, on one line.
listed() { env PATH="$WORK/bin:$PATH" "$BASH" "$SCRIPT" "$@" | xargs -r -n 1 basename | sed 's/\.yaml$//' | paste -sd ' '; }
check() {
  local name="$1" want="$2" got
  shift 2
  got="$(listed "$@")"
  [ "$got" = "$want" ] || { echo "FAIL $name: listed \"$got\", want \"$want\"" >&2; exit 1; }
  echo "PASS $name"
}
UI="ui/page=1 api/acl/roles.yaml=1"

check "a configuration without the ui part is never listed" "" "$(config a 'api/a.go=1 api/acl/roles.yaml=1')"
check "the first configuration with a UI is listed, one with the same UI is not, whatever else differs" "a" \
  "$(config a "$UI api/a.go=1" 'store: sqlite')" "$(config b "$UI api/b.go=2" 'store: postgres')"
check "they are listed in the order given" "b" "$(config b "$UI")" "$(config a "$UI")"
check "another ui/ file is another UI" "a b" "$(config a "$UI")" "$(config b 'ui/page=2 api/acl/roles.yaml=1')"
check "another role set is another UI" "a b" "$(config a "$UI")" "$(config b 'ui/page=1 api/acl/roles.yaml=2')"
check "a choice that renders the same ui/ tree and role set is the same UI" "a" \
  "$(config a "$UI" 'identity: [ldap]' 'external_accounts: existing')" "$(config b "$UI" 'identity: [local, ldap]')"
check "another ui choice is another UI" "a b" "$(config a "$UI")" "$(config b "$UI" 'ui: {e2e_role: reader}')"
mkdir -p "$WORK/overlays/b/ui" "$WORK/overlays/c/api/internal" "$WORK/overlays/d/api/acl"
echo slot >"$WORK/overlays/b/ui/slot.ts"
echo hook >"$WORK/overlays/c/api/internal/hook.go"
echo roles >"$WORK/overlays/d/api/acl/roles.yaml"
check "an overlay over ui/ or the role set is another UI; one over anything else is not" "a b d" \
  "$(config a "$UI")" "$(config b "$UI")" "$(config c "$UI")" "$(config d "$UI")"

code=0
env PATH="$WORK/bin:$PATH" "$BASH" "$SCRIPT" >/dev/null 2>&1 || code=$?
[ "$code" -eq 2 ] || { echo "FAIL no configuration: exit $code, want 2" >&2; exit 1; }
echo "PASS no configuration is a usage error"
code=0
env PATH="$WORK/bin:$PATH" "$BASH" "$SCRIPT" "$WORK/configs/nosuch.yaml" >/dev/null 2>&1 || code=$?
[ "$code" -eq 2 ] || { echo "FAIL a missing configuration: exit $code, want 2" >&2; exit 1; }
echo "PASS a missing configuration is a usage error"
