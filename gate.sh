#!/bin/bash
# Everything after `agy` is signed in, in one command.
# Requires: /content/meshery checked out at the PR head, /content/ghtoken with the
# GitHub classic token (public_repo) for ajaycodesitbetter.
set -x
cd /content/meshery || exit 1
export PATH=/usr/local/go/bin:/root/go/bin:$HOME/.local/bin:$PATH
export GIT_TERMINAL_PROMPT=0

if [ -f /content/ghtoken ]; then
  export GH_TOKEN=$(cat /content/ghtoken)
fi
gh auth status 2>&1 | head -6

if ! agy login --status 2>&1 | grep -qi "signed in"; then
  if agy login --status 2>&1 | grep -qi "not signed in"; then
    echo "AGY_NOT_SIGNED_IN"
    exit 2
  fi
fi

git fetch -q https://github.com/ajaycodesitbetter/meshery.git fix/azure-batch-storage-reference-21403
git checkout -q -B fix/azure-batch-storage-reference-21403 FETCH_HEAD
echo "HEAD=$(git rev-parse HEAD)"

no-mistakes init --fork-url https://github.com/ajaycodesitbetter/meshery.git

nohup setsid no-mistakes axi run --yes --intent "Azure Batch: take the StorageAccount reference name from metadata.name (#21403)" > /content/nmrun.log 2>&1 &
echo "GATE_STARTED"
echo "poll with: tail -40 /content/nmrun.log"
