#!/usr/bin/env bash
# Releases Owlee from fork-main: writes the change files into CHANGELOG.md, sets the version, commits
# `chore(release): <version>` and tags it `fork-v<version>`. The push of the tag runs the release
# (`.github/workflows/release.yml`). See RELEASE.md.
set -euo pipefail

OPTION="$*"
CHANGE_DIRECTORY=.changes
RELEASE_FILES=(CHANGELOG.md "$CHANGE_DIRECTORY" internal/platform/version.go apps/web/package.json)
WORK_DIR="$(mktemp -d)"

BOLD=$'\033[1m' BLUE=$'\033[34m' GREEN=$'\033[32m' RED=$'\033[31m' DIM=$'\033[2m' RESET=$'\033[0m'

heading() { printf '\n  %s%s%s\n' "$BOLD" "$*" "$RESET"; }
info() { printf '  %sℹ%s %s\n' "$BLUE" "$RESET" "$*"; }
ok() { printf '  %s✔%s %s\n' "$GREEN" "$RESET" "$*"; }
die() {
	printf '  %s✖%s %s\n' "$RED" "$RESET" "$*" >&2
	exit 1
}
confirm() {
	local answer
	printf '\n  %s [y/N] ' "$*"
	read -r answer
	[[ "$answer" =~ ^[Yy]$ ]]
}
hint() { printf '  %-40s%s%s%s\n' "$1" "$DIM" "$2" "$RESET"; }

cd "$(dirname "$0")/.."
trap 'rm -rf "$WORK_DIR"' EXIT

main() {
	[ -z "$OPTION" ] || die "'$OPTION' is not an option, expected none"
	check_repository
	next_fork_version
	if git rev-parse --quiet --verify "refs/tags/fork-v$new_version" > /dev/null; then
		die "fork-v$new_version already exists"
	fi
	confirm "Prepare fork-v$new_version?" || die "aborted, nothing changed"
	heading "Releasing fork-v$new_version"
	update_changelog
	rm "$CHANGE_DIRECTORY"/*.md
	ok "$CHANGE_DIRECTORY is empty, CHANGELOG.md lists the changes now"
	bash scripts/version.sh "$new_version" > /dev/null
	ok "internal/platform/version.go and apps/web/package.json set $version → $BOLD$new_version$RESET"
	commit
	push
}

check_repository() {
	local counts behind ahead entries
	heading "Checking the repository"
	branch="$(git symbolic-ref --quiet --short HEAD)" || die "HEAD is detached, expected fork-main"
	[ "$branch" = fork-main ] || die "$branch releases nothing, only fork-main does"
	[ -z "$(git status --porcelain)" ] || die "the working tree is not clean, commit or stash first"
	git fetch --quiet --prune --tags origin || die "could not fetch origin"
	counts="$(git rev-list --left-right --count "origin/fork-main...HEAD")"
	read -r behind ahead <<< "$counts"
	[ "$behind$ahead" = 00 ] || die "fork-main is $ahead commit(s) ahead of and $behind behind origin/fork-main, expected it in sync"
	ok "fork-main is clean and in sync with origin/fork-main"
	entries="$(git ls-files "$CHANGE_DIRECTORY" | grep -c '\.md$' || true)"
	[ "$entries" != 0 ] || die "$CHANGE_DIRECTORY has no change files, describe the changes first with scripts/change.sh"
	ok "$CHANGE_DIRECTORY lists $BOLD$entries$RESET change(s), the notes of this release"
}

next_fork_version() {
	local base number previous
	version="$(bash scripts/version.sh)"
	[[ "$version" =~ ^([0-9]+[.][0-9]+[.][0-9]+)(-fork[.]([1-9][0-9]*))?$ ]] ||
		die "expected a stable upstream version or a numbered fork release, got $version"
	base="${BASH_REMATCH[1]}"
	number="${BASH_REMATCH[3]:-0}"
	previous="v$base"
	if [ "$number" -gt 0 ]; then
		previous="fork-v$version"
	fi
	git merge-base --is-ancestor "refs/tags/$previous" HEAD ||
		die "$previous must be in the history of fork-main"
	new_version="$base-fork.$((number + 1))"
}

update_changelog() {
	scripts/change.sh --notes > "$WORK_DIR/notes.md"
	awk -v heading="## [v$new_version] - $(date +%Y-%m-%d)" -v notes="$WORK_DIR/notes.md" '
		/^## / { inside = 0 }
		/^## \[Unreleased\]$/ {
			inside = 1
			print
			print ""
			print heading
			print ""
			while ((getline line < notes) > 0) print line
			next
		}
		!inside
	' CHANGELOG.md > "$WORK_DIR/CHANGELOG.md"
	cp "$WORK_DIR/CHANGELOG.md" CHANGELOG.md
	ok "CHANGELOG.md lists the changes under $BOLD## [v$new_version]$RESET"
}

commit() {
	git add --all -- "${RELEASE_FILES[@]}"
	git commit --quiet --message "chore(release): $new_version"
	git tag --annotate "fork-v$new_version" --message "fork-v$new_version"
	ok "commit $DIM$(git rev-parse --short HEAD)$RESET $(git log -1 --format=%s), tag ${BOLD}fork-v$new_version$RESET"
}

push() {
	if confirm "Push fork-main and fork-v$new_version to origin?"; then
		git push --quiet --atomic origin fork-main "fork-v$new_version"
		ok "pushed ${BOLD}fork-v$new_version$RESET to origin"
		info "the release runs at $(git remote get-url origin | sed -E 's#^(ssh://)?git@github\.com[:/]#https://github.com/#; s#\.git$##')/actions/workflows/release.yml"
	else
		info "not pushed"
		heading "Next"
		hint "git push --atomic origin fork-main fork-v$new_version" "push the release later"
		hint "scripts/undo-release.sh" "undo the release commit and tag"
	fi
}

main
