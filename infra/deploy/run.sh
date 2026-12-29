#!/usr/bin/env bash
# 透過 SSM Run Command 在主機上執行標準輸入的腳本，印出結果，失敗時結束碼不是 0。
# 用法：AWS_REGION=... run.sh <instance id> < 腳本
# 腳本內容會留在 Run Command 的紀錄，不要放密碼；讓主機自己從 SSM 讀取。
set -euo pipefail
export AWS_PAGER=

instance_id=$1
script=$(cat)

command_id=$(aws ssm send-command \
  --instance-ids "$instance_id" \
  --document-name AWS-RunShellScript \
  --parameters "$(jq -n --arg script "$script" '{commands: [$script], executionTimeout: ["600"]}')" \
  --query Command.CommandId --output text)

result() {
  aws ssm get-command-invocation --command-id "$command_id" --instance-id "$instance_id" \
    --query "$1" --output text
}

status=Pending
for _ in {1..120}; do
  sleep 5
  status=$(result Status 2> /dev/null || echo Pending)
  case $status in Pending | InProgress | Delayed) ;; *) break ;; esac
done

result StandardOutputContent
if [[ $status != Success ]]; then
  result StandardErrorContent >&2
  echo "✗ 主機上的指令失敗（$status）" >&2
  exit 1
fi
