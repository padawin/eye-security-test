#!/bin/bash

set -euo pipefail
IFS=$'\n\t'

rm -rf test/mocks
mkdir -p test/mocks

reg='// mockable ([a-z_]+\.go)$'
mocks=$(grep -Er "^${reg}" ./src/ ./internal/ | sed -Ee "s~^([^:]+):${reg}~\1 \2~")
for mock in $mocks; do
	cmd=$(echo "${mock}" | awk '{print "mockgen -package mocks -source " $1 " -destination test/mocks/" $2}')
	echo "$cmd"
	sh -c "${cmd}"
done
