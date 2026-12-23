#!/bin/bash
# Step 1 of the agy sign-in. Prints the Google URL, then waits for the code.
cd /content || exit 1
export PATH=$HOME/.local/bin:$PATH
rm -f agcode agy.log
touch agcode
setsid bash -c 'agy login --no-browser < <(tail -f /content/agcode)' > /content/agy.log 2>&1 &
sleep 7
echo "=== open this URL in a browser, approve, then copy the code it shows ==="
cat /content/agy.log
echo "=== then run nm-code.sh with the code ==="
