#!/bin/bash
cd /content || exit 1
rm -f agy.log agcode.txt agy.typescript
touch agcode.txt
( tail -f agcode.txt | script -qfc "agy" agy.typescript > agy.log 2>&1 & )
sleep 10
echo "=== agy.log head ==="
head -c 1200 agy.log
echo
echo "=== end ==="
