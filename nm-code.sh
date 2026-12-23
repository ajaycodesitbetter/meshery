#!/bin/bash
# Step 2 of the agy sign-in. Pass the authorization code as the first argument.
export PATH=$HOME/.local/bin:$PATH
if [ -z "$1" ]; then
  echo "usage: nm-code.sh <authorization code or full callback URL>"
  exit 1
fi
echo "$1" >> /content/agcode
sleep 5
echo "=== agy.log tail ==="
tail -6 /content/agy.log
echo "=== status ==="
agy login --status
