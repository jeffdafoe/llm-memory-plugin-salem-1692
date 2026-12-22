#!/usr/bin/env bash
# Weekly check for version pins that Dependabot does not watch (LLM-923).
#
# Dependabot plus dependabot-auto-merge.yml keeps npm, Go modules and Actions
# current for patch and minor updates. This script covers the rest:
#   - exact pins nothing else bumps: the Go toolchain and Godot
#   - major lines that only end by choice: PostgreSQL, flagged near end of life
#   - Dependabot PRs that wait for a person (majors are not auto-merged)
#   - Go dependencies with a newer major module path, which Dependabot never
#     offers because a new major is a new import path (pgx/v5 -> pgx/v6)
#
# Usage: stale-pins.sh [report|issue]
#   report  print the report (and write it to the step summary in CI). Default.
#   issue   also open, update or close the one open issue labelled stale-pins.
#
# A stale pin is a finding, not a failure: the run stays green and the issue
# carries the list. The run fails only when a check cannot complete (a source
# is down, a pin cannot be read), and then it leaves the issue alone, so an
# outage can never close an issue whose pins are still stale.
#
# Every finding has a stable ID, shown in the report. A finding someone has
# decided to live with goes in .github/stale-pins-accepted with a review date
# (LLM-1093): until that date it is listed as accepted and does not keep the
# issue open.
#
# Needs bash, curl, jq, GNU date/sed/sort and an authenticated gh (GH_TOKEN).

set -euo pipefail
# An unexpected exit under set -e would end the run with no report and no
# reason. Say so on the way out. REPORT_PRINTED is set once the report is out.
REPORT_PRINTED=""
trap 'rc=$?; if [ "$rc" -ne 0 ] && [ -z "$REPORT_PRINTED" ]; then echo "stale-pins.sh: stopped with exit $rc before the report was printed" >&2; fi' EXIT

MODE="${1:-report}"
case "$MODE" in
    report|issue) ;;
    *) echo "usage: $0 [report|issue]" >&2; exit 2 ;;
esac

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
REPO="${GITHUB_REPOSITORY:-jeffdafoe/llm-memory-plugin-salem-1692}"
LABEL="stale-pins"
ISSUE_TITLE="Stale version pins"
ACCEPTED_FILE=".github/stale-pins-accepted"
DEPENDABOT_MAX_AGE_DAYS=14
EOL_WARN_MONTHS=12

TODAY="$(date -u +%F)"
EOL_WARN_DATE="$(date -u -d "+${EOL_WARN_MONTHS} months" +%F)"

findings=()
finding_ids=()
accepted=()
errors=()

# finding ID TEXT
# ID names the finding the same way every week (it carries no version), so an
# entry in ACCEPTED_FILE keeps matching while the latest release moves on.
# It carries no location either: the copies of one pin, and one module
# required in more than one go.mod, share an ID, so one entry accepts them
# all. They are one decision and are upgraded together.
finding() {
    finding_ids+=("$1")
    findings+=("$2 ID: \`$1\`.")
}

error() {
    errors+=("$1")
}

fetch() {
    curl -fsSL --retry 2 --max-time 30 "$1"
}

# True when version $1 sorts before version $2.
version_lt() {
    [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -n 1)" = "$1" ]
}

# $1 with leading and trailing whitespace removed.
trim() {
    local s="$1"
    s="${s#"${s%%[![:space:]]*}"}"
    s="${s%"${s##*[![:space:]]}"}"
    printf '%s' "$s"
}

# Value of a top-level key in an Ansible vars file, quotes stripped.
yaml_var() {
    sed -nE "s/^$2:[[:space:]]*\"?([^\"#[:space:]]*)\"?.*/\1/p" "$ROOT/$1" | head -n 1
}

# compare_pins NAME LATEST "where=version"...
# Flags each pin older than LATEST (skipped when LATEST is empty) and flags the
# set when the pins disagree, since every copy has to change together. The
# finding ID is NAME in lower case with dashes ("Go toolchain" is
# go-toolchain), and "<ID> mismatch" for the disagreement.
compare_pins() {
    local name="$1" latest="$2"
    shift 2
    local id pin where version seen=""
    id="$(printf '%s' "$name" | tr '[:upper:] ' '[:lower:]-')"
    for pin in "$@"; do
        where="${pin%%=*}"
        version="${pin#*=}"
        if [ -z "$version" ]; then
            error "$name: could not read the version from \`$where\`."
            continue
        fi
        if [ -n "$latest" ] && version_lt "$version" "$latest"; then
            finding "$id" "**$name**: \`$where\` pins $version. The latest stable release is $latest."
        fi
        seen+="$version"$'\n'
    done
    local distinct
    distinct="$(printf '%s' "$seen" | sort -u)"
    if [ "$(printf '%s\n' "$distinct" | grep -c .)" -gt 1 ]; then
        finding "$id mismatch" "**$name**: the pins disagree ($(printf '%s\n' "$distinct" | paste -sd, - | sed 's/,/, /g')). Change every copy together."
    fi
}

check_go_toolchain() {
    local latest
    if ! latest="$(fetch 'https://go.dev/dl/?mode=json' | jq -r '[.[] | select(.stable)][0].version // empty | ltrimstr("go")')" || [ -z "$latest" ]; then
        error "Go: could not read the latest stable release from go.dev."
        return
    fi
    compare_pins "Go toolchain" "$latest" \
        "engine/go.mod=$(sed -n 's/^toolchain go//p' "$ROOT/engine/go.mod")" \
        "infrastructure/group_vars/all.yml go_version=$(yaml_var infrastructure/group_vars/all.yml go_version)"
}

check_godot() {
    local tag latest
    if ! tag="$(gh api repos/godotengine/godot/releases/latest --jq .tag_name)" || [[ "$tag" != *-stable ]]; then
        error "Godot: could not read the latest stable release from godotengine/godot (got \`${tag:-nothing}\`)."
        return
    fi
    latest="${tag%-stable}"

    local pins=("infrastructure/group_vars/all.yml godot_version=$(yaml_var infrastructure/group_vars/all.yml godot_version)")
    # client-tests.yml spells the version out in the cache key, the asset name
    # and the download URL. Each distinct version found there is one pin.
    local workflow=".github/workflows/client-tests.yml" ci_versions version
    ci_versions="$(grep -oE '[0-9]+\.[0-9]+(\.[0-9]+)?-stable' "$ROOT/$workflow" | sed 's/-stable$//' | sort -u || true)"
    if [ -z "$ci_versions" ]; then
        error "Godot: found no \`X.Y.Z-stable\` version in \`$workflow\`."
    fi
    for version in $ci_versions; do
        pins+=("$workflow=$version")
    done
    compare_pins "Godot" "$latest" "${pins[@]}"
    # The program's checksum has a copy in each file. No "latest" to compare
    # with, so this only checks that the copies agree.
    compare_pins "Godot checksum" "" \
        "infrastructure/group_vars/all.yml godot_sha512=$(yaml_var infrastructure/group_vars/all.yml godot_sha512)" \
        "$workflow EXPECTED_SHA512=$(sed -nE 's/^[[:space:]]*EXPECTED_SHA512="([0-9a-f]+)"$/\1/p' "$ROOT/$workflow")"
}

# check_eol PRODUCT NAME "where=major"...
# endoflife.date returns eol as a date, or false while no date is set.
check_eol() {
    local product="$1" name="$2"
    shift 2
    compare_pins "$name major" "" "$@"

    local majors major json eol
    # sed, not grep: grep exits 1 when every pin is unreadable, and under
    # pipefail that would end the script before the report is printed.
    majors="$(for pin in "$@"; do printf '%s\n' "${pin#*=}"; done | sed '/^$/d' | sort -u)"
    for major in $majors; do
        # Anything but a boolean or a real YYYY-MM-DD date is an error. A
        # missing or null eol must not read as "still supported".
        if ! json="$(fetch "https://endoflife.date/api/$product/$major.json")" \
            || ! eol="$(printf '%s' "$json" | jq -er '.eol | if type == "boolean" then tostring elif type == "string" and test("^[0-9]{4}-[0-9]{2}-[0-9]{2}$") then . else error("bad eol") end')" \
            || { [ "$eol" != "true" ] && [ "$eol" != "false" ] && [ "$(date -u -d "$eol" +%F 2>/dev/null)" != "$eol" ]; }; then
            error "$name: could not read the end-of-life date of $major from endoflife.date."
            continue
        fi
        if [ "$eol" = "false" ]; then
            continue
        fi
        if [ "$eol" = "true" ]; then
            finding "eol $product $major" "**$name $major** is past end of life."
        elif [[ "$eol" < "$TODAY" ]]; then
            finding "eol $product $major" "**$name $major** reached end of life on $eol."
        elif [[ "$eol" < "$EOL_WARN_DATE" ]]; then
            finding "eol $product $major" "**$name $major** reaches end of life on $eol, less than $EOL_WARN_MONTHS months from now."
        fi
    done
}

check_postgres() {
    check_eol postgresql "PostgreSQL" \
        "infrastructure/group_vars/all.yml postgresql_version=$(yaml_var infrastructure/group_vars/all.yml postgresql_version)" \
        "engine/sim/repo/pg/integration_test.go=$(grep -oE 'embeddedpostgres\.V[0-9]+' "$ROOT/engine/sim/repo/pg/integration_test.go" | head -n 1 | sed 's/.*\.V//')"
}

check_dependabot_prs() {
    local cutoff prs limit=200
    cutoff="$(date -u -d "-${DEPENDABOT_MAX_AGE_DAYS} days" +%FT%TZ)"
    # The age filter runs on the server, so the limit applies only to old PRs.
    # dependabot.yml caps open PRs far below it; a full page still means the
    # list may be cut short, and that is an error rather than a clean result.
    if ! prs="$(gh pr list -R "$REPO" --author app/dependabot --state open --limit "$limit" \
        --search "created:<$cutoff" --json number,title,createdAt,url \
        --jq ".[] | \"[#\(.number)](\(.url)) \(.title) (open since \(.createdAt[0:10]))\"")"; then
        error "Dependabot: could not list open pull requests."
        return
    fi
    if [ "$(printf '%s\n' "$prs" | grep -c .)" -ge "$limit" ]; then
        error "Dependabot: $limit or more old PRs are open, so the list may be incomplete."
        return
    fi
    local pr
    while IFS= read -r pr; do
        if [ -z "$pr" ]; then
            continue
        fi
        if [[ "$pr" =~ ^\[#([0-9]+)\] ]]; then
            finding "dependabot #${BASH_REMATCH[1]}" "**Dependabot PR waiting more than $DEPENDABOT_MAX_AGE_DAYS days**: $pr"
        else
            error "Dependabot: cannot read the PR number from \`$pr\`."
        fi
    done <<< "$prs"
}

# Direct requirements of a go.mod as "path version" lines.
direct_requires() {
    awk '
        /^require \(/ { block = 1; next }
        block && /^\)/ { block = 0; next }
        block && NF >= 2 && !/\/\/ indirect/ { print $1, $2 }
        /^require [^(]/ && !/\/\/ indirect/ { print $2, $3 }
    ' "$1"
}

# Module path of the next major version, or nothing when there is none to look
# for. A v0 module goes to v1 at the same path, and Dependabot offers that one.
next_major_path() {
    local path="$1" version="$2"
    case "$version" in
        v0.*|*+incompatible) return ;;
    esac
    if [[ "$path" =~ ^(gopkg\.in/.+)\.v([0-9]+)$ ]]; then
        echo "${BASH_REMATCH[1]}.v$((BASH_REMATCH[2] + 1))"
    elif [[ "$path" =~ ^(.+)/v([0-9]+)$ ]] && [ "${BASH_REMATCH[2]}" -ge 2 ]; then
        echo "${BASH_REMATCH[1]}/v$((BASH_REMATCH[2] + 1))"
    else
        echo "$path/v2"
    fi
}

# check_go_majors GO_MOD
# Asks the module proxy whether the next major path has a tagged stable release.
# Only N+1 is probed. A module that skips a major (v5 straight to v7) is missed.
check_go_majors() {
    local gomod="$1" path version next escaped code stable
    local body
    body="$(mktemp)"
    while read -r path version; do
        next="$(next_major_path "$path" "$version")"
        if [ -z "$next" ]; then
            continue
        fi
        # The proxy wants upper-case letters escaped as "!" plus lower case.
        escaped="$(printf '%s' "$next" | sed -E 's/([A-Z])/!\L\1/g')"
        # Without -f, curl exits non-zero only when the transfer itself fails.
        # That can happen after a 200 header, and a cut-off list must not pass.
        if ! code="$(curl -sS -o "$body" -w '%{http_code}' --retry 2 --max-time 30 "https://proxy.golang.org/$escaped/@v/list")"; then
            error "Go modules: could not download the version list for \`$next\`."
            continue
        fi
        case "$code" in
            200)
                stable="$(grep -v -- '-' "$body" | sort -V | tail -n 1 || true)"
                if [ -n "$stable" ]; then
                    finding "go-major $next" "**Go module major**: \`$gomod\` requires \`$path\` $version. \`$next\` is out ($stable). The upgrade changes the import path, so Dependabot does not offer it."
                fi
                ;;
            404|410)
                ;;
            *)
                error "Go modules: the module proxy answered HTTP ${code:-none} for \`$next\`."
                ;;
        esac
    done < <(direct_requires "$ROOT/$gomod")
    rm -f "$body"
}

# apply_accepted
# Reads ACCEPTED_FILE, one "ID | YYYY-MM-DD | reason" entry per line (blank
# lines and # comments skipped), and moves each finding whose ID has an entry
# dated today or later to the accepted list. After the date, the finding
# stays a finding and says that its acceptance ran out. An entry that no
# finding used becomes a finding of its own, so the list does not outlive
# the upgrade that ended it. That step is skipped when any check failed: a
# check that did not complete reports nothing for its entries to match. An
# unreadable file, a line that does not parse, a bad date and a repeated ID
# are errors.
apply_accepted() {
    local file="$ROOT/$ACCEPTED_FILE" contents
    # Read the whole file first: a failed read inside the loop below would
    # look like the end of the file, and an empty list must not come from that.
    if [ ! -f "$file" ] || ! contents="$(cat -- "$file")"; then
        error "Accepted list: cannot read \`$ACCEPTED_FILE\`."
        return
    fi
    local -A review_by=() reason_of=() used=()
    local order=() line number=0 id date reason
    while IFS= read -r line || [ -n "$line" ]; do
        number=$((number + 1))
        line="${line%$'\r'}"
        if [[ "$line" =~ ^[[:space:]]*(#.*)?$ ]]; then
            continue
        fi
        # The reason may itself contain "|": only the first two split.
        if ! [[ "$line" =~ ^([^|]*)\|([^|]*)\|(.*)$ ]]; then
            error "Accepted list: line $number of \`$ACCEPTED_FILE\` is not \`ID | YYYY-MM-DD | reason\`."
            continue
        fi
        id="$(trim "${BASH_REMATCH[1]}")"
        date="$(trim "${BASH_REMATCH[2]}")"
        reason="$(trim "${BASH_REMATCH[3]}")"
        if [ -z "$id" ] || [ -z "$reason" ]; then
            error "Accepted list: line $number of \`$ACCEPTED_FILE\` needs an ID and a reason."
            continue
        fi
        if ! [[ "$date" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || [ "$(date -u -d "$date" +%F 2>/dev/null)" != "$date" ]; then
            error "Accepted list: line $number of \`$ACCEPTED_FILE\` has \`$date\`, which is not a YYYY-MM-DD date."
            continue
        fi
        if [ -n "${review_by[$id]+x}" ]; then
            error "Accepted list: \`$id\` is listed twice in \`$ACCEPTED_FILE\`."
            continue
        fi
        review_by[$id]="$date"
        reason_of[$id]="$reason"
        order+=("$id")
    done <<< "$contents"

    local i kept=() kept_ids=()
    for i in "${!findings[@]}"; do
        id="${finding_ids[$i]}"
        if [ -z "${review_by[$id]+x}" ]; then
            kept+=("${findings[$i]}")
            kept_ids+=("$id")
            continue
        fi
        used[$id]=1
        if [[ "${review_by[$id]}" < "$TODAY" ]]; then
            kept+=("${findings[$i]} It was accepted until ${review_by[$id]} (${reason_of[$id]}). Look at it again, then raise the date or remove the entry from \`$ACCEPTED_FILE\`.")
            kept_ids+=("$id")
        else
            accepted+=("${findings[$i]} Accepted until ${review_by[$id]}: ${reason_of[$id]}")
        fi
    done
    findings=(${kept[@]+"${kept[@]}"})
    finding_ids=(${kept_ids[@]+"${kept_ids[@]}"})

    if [ "${#errors[@]}" -gt 0 ]; then
        return
    fi
    for id in ${order[@]+"${order[@]}"}; do
        if [ -z "${used[$id]+x}" ]; then
            finding "accepted-unused $id" "**Accepted list**: the entry for \`$id\` matches no finding. Remove it from \`$ACCEPTED_FILE\`."
        fi
    done
}

check_go_toolchain
check_godot
check_postgres
check_dependabot_prs
check_go_majors engine/go.mod
apply_accepted

report="$(mktemp)"
{
    echo "## $ISSUE_TITLE"
    echo
    if [ "${#findings[@]}" -eq 0 ] && [ "${#errors[@]}" -gt 0 ]; then
        echo "No stale pins in the checks that completed."
    elif [ "${#findings[@]}" -eq 0 ] && [ "${#accepted[@]}" -gt 0 ]; then
        echo "Nothing needs a person now. The accepted findings are below."
    elif [ "${#findings[@]}" -eq 0 ]; then
        echo "All pins are current."
    else
        echo "These pins are behind and need a person to update them."
        echo
        printf -- '- %s\n' "${findings[@]}"
    fi
    if [ "${#accepted[@]}" -gt 0 ]; then
        echo
        echo "### Accepted"
        echo
        echo "Known, and accepted until the date given in \`$ACCEPTED_FILE\`."
        echo
        printf -- '- %s\n' "${accepted[@]}"
    fi
    if [ "${#errors[@]}" -gt 0 ]; then
        echo
        echo "### The check could not complete"
        echo
        printf -- '- %s\n' "${errors[@]}"
    fi
    echo
    echo "---"
    run=""
    if [ -n "${GITHUB_RUN_ID:-}" ]; then
        run=" ([run](${GITHUB_SERVER_URL}/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID}))"
    fi
    echo "Checked on $TODAY by \`.github/workflows/stale-pins.yml\`$run. The check is described in LLM-923."
} > "$report"

cat "$report"
REPORT_PRINTED=1
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    cat "$report" >> "$GITHUB_STEP_SUMMARY"
fi

if [ "${#errors[@]}" -gt 0 ]; then
    rm -f "$report"
    exit 1
fi

if [ "$MODE" = "issue" ]; then
    number="$(gh issue list -R "$REPO" --label "$LABEL" --state open --limit 1 --json number --jq '.[0].number // empty')"
    if [ "${#findings[@]}" -gt 0 ]; then
        if [ -n "$number" ]; then
            gh issue edit "$number" -R "$REPO" --body-file "$report"
        else
            gh label create "$LABEL" -R "$REPO" --color FBCA04 \
                --description "Version pins behind the latest release (LLM-923)" --force
            gh issue create -R "$REPO" --title "$ISSUE_TITLE" --label "$LABEL" --body-file "$report"
        fi
    elif [ -n "$number" ]; then
        if [ "${#accepted[@]}" -gt 0 ]; then
            gh issue close "$number" -R "$REPO" --comment "Nothing needs a person as of $TODAY. ${#accepted[@]} finding(s) are accepted in \`$ACCEPTED_FILE\` until their review date."
        else
            gh issue close "$number" -R "$REPO" --comment "All pins are current as of $TODAY."
        fi
    fi
fi

rm -f "$report"
