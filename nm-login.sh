#!/bin/bash
# Starts the agy sign-in detached and prints the URL.
# Files: /content/agy.log (output), /content/agcode (stdin feed for the code).
cd /content || exit 1
export PATH=/usr/local/bin:$HOME/.local/bin:$PATH
pkill -f "agy login" 2>/dev/null
rm -f agcode agy.log
touch agcode
setsid bash -c 'agy login --no-browser < <(tail -f /content/agcode)' > /content/agy.log 2>&1 &
sleep 15
echo "=== process (must show a line) ==="
ps -ef | grep "[a]gy login" | head -2
echo "=== log (URL is here) ==="
cat /content/agy.log
echo "=== end ==="
