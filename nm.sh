#!/bin/bash
cd /content || exit 1
pkill -f "script -qfc agy" 2>/dev/null
pkill -f "tail -f agcode" 2>/dev/null
rm -f agy.log agcode.txt agy.typescript
touch agcode.txt
nohup setsid bash -c 'tail -f /content/agcode.txt | script -qfc "agy" /content/agy.typescript > /content/agy.log 2>&1' >/dev/null 2>&1 &
sleep 12
echo "=== agy.log ==="
head -c 1500 /content/agy.log
echo
echo "=== end ==="
