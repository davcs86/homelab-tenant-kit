#!/usr/bin/env bash
# Runs go/identity/ldap, and role refresh and the import's pre-flight through it, against the platform's pinned
# directory image (render.go's lldapImage), started and filled by the generated tenants' scripts/directory.sh. Needs Go,
# bash, openssl and a Docker daemon.
set -euo pipefail

KIT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d)"
cleanup() {
  [ ! -f "$WORK/directory.sh" ] || bash "$WORK/directory.sh" stop "$WORK/directory"
  rm -rf "$WORK"
}
trap cleanup EXIT

image="$(sed -n 's/^const lldapImage = "\(.*\)"$/\1/p' "$KIT/go/scaffold/render.go")"
[ -n "$image" ] || { echo "no lldapImage in go/scaffold/render.go" >&2; exit 1; }
# The template's only directive is the image.
sed "s|\[\[\.LDAPImage\]\]|${image}|" "$KIT/go/scaffold/templates/api-ldap/kit/scripts/directory.sh.tmpl" >"$WORK/directory.sh"
if grep -q '\[\[' "$WORK/directory.sh"; then echo "directory.sh.tmpl holds another directive" >&2; exit 1; fi

bash "$WORK/directory.sh" start "$WORK/directory" ref
# The platform's hidden sso-sub attribute (homelab-platform v0.3.0 scripts/sso_sync.py:313-314).
bash "$WORK/directory.sh" attribute "$WORK/directory"
: >"$WORK/directory/people"
chmod 600 "$WORK/directory/people"
# ana may sign in with single sign-on (sso_people) and has an sso-sub; bob has an sso-sub but is not in sso_people;
# carol has neither; dee, with an sso-sub, is in two role groups a roles.yaml may make exclusive.
for spec in "ana ref ref-editor sso_people" "bob ref" "carol ref-editor" "dee ref ref-editor ref-reader sso_people"; do
  read -r uid groups <<<"$spec"
  # shellcheck disable=SC2086 # the groups are words
  echo "$uid=$(bash "$WORK/directory.sh" person "$WORK/directory" "$uid" $groups)" >>"$WORK/directory/people"
done
for uid in ana bob dee; do
  sub="$(cat /proc/sys/kernel/random/uuid)"
  bash "$WORK/directory.sh" set-sub "$WORK/directory" "$uid" "$sub"
  echo "$uid.sso-sub=$sub" >>"$WORK/directory/people"
done

tests=(TestPlatformDirectory TestPlatformDirectoryReadsHiddenSSOSub TestPlatformDirectoryResolves TestPlatformRefreshSeesARemoval
  TestPlatformImportPreFlight TestPlatformRoleRules)
out="$(cd "$KIT/go" && TENANTKIT_TEST_LDAP="$WORK/directory" go test -count=1 -v \
  -run "^($(IFS='|'; echo "${tests[*]}"))\$" ./identity/ldap 2>&1)" || { echo "$out"; exit 1; }
echo "$out"
if grep -q -e '--- SKIP' -e 'no tests to run' <<<"$out"; then echo "the directory test did not run" >&2; exit 1; fi
for t in "${tests[@]}"; do
  grep -q -- "^--- PASS: $t " <<<"$out" || { echo "$t did not pass" >&2; exit 1; }
done
echo "PASS the LDAP source against the platform's directory image"
echo "PASS the read-only bind account reads the hidden sso-sub, entryUUID and sso_people"
echo "PASS the directory resolves people by entryUUID, sso-sub and user id, and its sanity probe holds"
echo "PASS one role-refresh pass revokes a person removed from the directory, and only with a passing probe"
echo "PASS the import's directory pre-flight records who passes and refuses, by id only, who does not"
echo "PASS with exclusive roles, a refresh ends a conflicted person's sessions only and the pre-flight refuses them"
