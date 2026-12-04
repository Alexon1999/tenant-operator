#!/usr/bin/env bash
set -euo pipefail
COUNT="${1:-100}"
for i in $(seq 1 "$COUNT"); do
  cat <<EOF | kubectl apply -f - &
apiVersion: platform.capgemini.com/v1
kind: Tenant
metadata:
  name: perf-$i
spec:
  size: small
  storage: { size: 10Gi }
  network: { isolation: open }
EOF
done
wait
