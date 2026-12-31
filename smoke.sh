#!/bin/bash
# Exercise the signed UI and helper against a fresh home without reading user history.
set -euo pipefail
cd "$(dirname "$0")"
box=$(mktemp -d)
export EASYSESSION_TEST_HOME="$box"
app=${1:-dist/EasySession.app}
"$app/Contents/MacOS/EasySession" --smoke
result="$box/Library/Application Support/SessionRelay/smoke.txt"
grep -F "status icon + quick filter OK | Catalog 0 | preview 2 | AG App fixture -> agy | 已撤回" "$result"
echo "Synthetic receipts: $box"

# Native catalog -> signed helper -> SwiftUI scope, no installed harness required.
box=$(mktemp -d)
box=$(cd "$box" && pwd -P)
export EASYSESSION_TEST_HOME="$box"
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
main="$box/Atlas"
tree="$box/Aurora"
git init -q "$main"
git -C "$main" -c user.name=Fixture -c user.email=test@example.invalid commit -q --allow-empty -m fixture
git -C "$main" worktree add -q --detach "$tree"
mkdir -p "$tree/src" "$box/.claude/projects/demo" "$box/.codex/sessions"
id=$(uuidgen | tr A-Z a-z)
printf '{"type":"user","sessionId":"%s","cwd":"%s","message":{"content":"fixture"}}\n' "$id" "$tree/src" > "$box/.claude/projects/demo/$id.jsonl"
for origin in codex_work_desktop codex_cli_rs; do
    id=$(uuidgen | tr A-Z a-z)
    printf '{"type":"session_meta","payload":{"id":"%s","originator":"%s","cwd":"%s"}}\n' "$id" "$origin" "$tree/src" > "$box/.codex/sessions/rollout-$id.jsonl"
done
for dir in antigravity antigravity-cli; do
    root="$box/.gemini/$dir"
    mkdir -p "$root"
    db="$root/conversation_summaries.db"
    sqlite3 "$db" 'create table conversation_summaries(conversation_id,workspace_uris,project_id,title,app_data_dir)'
    project=$(uuidgen | tr A-Z a-z)
    for mode in single multi; do
        if [[ "$mode" = multi && "$dir" = antigravity-cli ]];then continue;fi
        id=$(uuidgen | tr A-Z a-z)
        logs="$root/brain/$id/.system_generated/logs"
        mkdir -p "$logs"
        echo '{"type":"USER_INPUT","content":"fixture"}' > "$logs/transcript.jsonl"
        second="$tree/src"
        if [[ "$mode" = multi ]];then second="$main";fi
        sqlite3 "$db" "insert into conversation_summaries values('$id',json_array('$tree/src','$second'),'$project','fixture','$dir')"
    done
done
"$app/Contents/MacOS/EasySession" --smoke --workspace-smoke
grep -F "Five entry points + real Git + multi-root OK" "$box/Library/Application Support/SessionRelay/smoke.txt"
