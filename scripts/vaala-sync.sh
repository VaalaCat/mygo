#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
script=scripts/vaala-sync.sh
patches=${2:-vaala-patches}
upstream=github.com/egoist/mygo
fork=github.com/VaalaCat/mygo
title="chore: rewrite module path to $fork"

die() { echo "$*" >&2; exit 1; }
[[ $# -le 2 && ${1:-} =~ ^(rebuild|sync-back)$ ]] || die "usage: $script {rebuild|sync-back} [patches-branch]"
[[ -z $(git status --porcelain) ]] || die 'Commit or stash changes first.'
branch=$(git symbolic-ref --short HEAD)
[[ $branch != "$patches" ]] || die 'Run on the fork branch.'
base=$(git rev-parse --verify "refs/heads/$patches")
rename=$(git log -1 --first-parent --format=%H --diff-filter=A -- "$script")
[[ -n $rename && $(git show -s --format=%s "$rename") == "$title" ]] || die 'Missing module rewrite commit.'

# 1. 在临时索引里转换跟踪的文本文件，完成前不改工作区或分支。
tmp=$(mktemp -d "$(git rev-parse --absolute-git-dir)/vaala-sync.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
export GIT_INDEX_FILE=$tmp/index
rewrite() {
    git grep --cached -IlzF "$1" -- "${@:3}" > "$tmp/paths"
    git checkout-index -f --prefix="$tmp/src/" -z --stdin < "$tmp/paths"
    (cd "$tmp/src" && xargs -0 perl -pi -e "s|\\Q$1\\E|$2|g" -- < "$tmp/paths")
    git --work-tree="$tmp/src" update-index -z --stdin < "$tmp/paths"
}

# 2. 单独应用双路径迁移器、Kotlin 命名和调用栈诊断的模块适配。
module_adapters=(internal/uimigrate/{attrs,migrate,migrate_test}.go internal/nativegen/{kotlingen,nativegen_test}.go ui/tester.go)
git diff --full-index "$rename^" "$rename" -- "${module_adapters[@]}" > "$tmp/module-adapters"
parent=$base
if ! git diff --quiet "$rename" HEAD -- . ":!$script"; then
    [[ $1 == sync-back ]] || die 'Run sync-back before rebuilding.'
    [[ $(git rev-parse "$rename^") == "$base" ]] || die 'The patches branch has diverged.'
    git read-tree HEAD
    git update-index --force-remove "$script"
    git apply --cached --3way -R "$tmp/module-adapters"
    rewrite "$fork" "$upstream" .
    parent=$(git commit-tree "$(git write-tree)" -p "$base" -m "$(git log -1 --format=%s)")
fi

# 3. 从功能分支重建 Go 模块，保留旧版对照工程和已应用的模块适配。
git read-tree "$parent"
git apply --cached --3way "$tmp/module-adapters"
rewrite "$upstream" "$fork" go.mod '*.go' '*.go.tmpl' 'cmd/mygo/template/shared/.agents/skills/mygo-skills/SKILL.md' ':!benchmarks/dashboard/mygo-old/**' "${module_adapters[@]/#/:!}"
git restore --staged --source=HEAD -- "$script"
tip=$(git commit-tree "$(git write-tree)" -p "$parent" -m "$title")
unset GIT_INDEX_FILE
if [[ $parent != "$base" ]]; then
    git diff --quiet HEAD "$tip" || die 'Round-trip changed the fork; branches left untouched.'
    git update-ref "refs/heads/$patches" "$parent" "$base"
fi
git reset --keep "$tip"
