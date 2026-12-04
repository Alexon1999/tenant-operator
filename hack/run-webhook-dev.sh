#!/usr/bin/env bash
# Run the manager locally with its admission webhook reachable from a Kind cluster.
# - generates a self-signed CA + serving cert (SAN = host IP as seen from the cluster)
# - registers a dev ValidatingWebhookConfiguration pointing at https://<host-ip>:<port>
# - removes that configuration when the manager exits
set -euo pipefail

HOST_IP="${HOST_IP:-$(docker network inspect kind -f '{{range .IPAM.Config}}{{println .Gateway}}{{end}}' 2>/dev/null | grep -E '^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$' | head -1 || true)}"
PORT="${WEBHOOK_PORT:-9443}"
CERT_DIR="${CERT_DIR:-/tmp/k8s-webhook-server/serving-certs}"
CONFIG_NAME="tenant-operator-dev-validating-webhook"

[ -n "$HOST_IP" ] || { echo "Cannot determine host IP (no docker network 'kind'). Set HOST_IP=<ip of this machine reachable from the cluster>" >&2; exit 1; }

mkdir -p "$CERT_DIR"
if [ ! -f "$CERT_DIR/tls.crt" ] || ! openssl x509 -in "$CERT_DIR/tls.crt" -noout -ext subjectAltName 2>/dev/null | grep -q "$HOST_IP"; then
  echo ">> generating webhook certs for IP $HOST_IP in $CERT_DIR"
  openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=tenant-operator-dev-ca" \
    -keyout "$CERT_DIR/ca.key" -out "$CERT_DIR/ca.crt" 2>/dev/null
  openssl req -newkey rsa:2048 -nodes -subj "/CN=tenant-operator-webhook" \
    -keyout "$CERT_DIR/tls.key" -out "$CERT_DIR/tls.csr" 2>/dev/null
  openssl x509 -req -in "$CERT_DIR/tls.csr" -CA "$CERT_DIR/ca.crt" -CAkey "$CERT_DIR/ca.key" -CAcreateserial \
    -days 30 -out "$CERT_DIR/tls.crt" -extfile <(printf "subjectAltName=IP:%s" "$HOST_IP") 2>/dev/null
fi
CA_BUNDLE="$(base64 -w0 < "$CERT_DIR/ca.crt")"

cleanup() { kubectl delete validatingwebhookconfiguration "$CONFIG_NAME" --ignore-not-found; }
trap cleanup EXIT

echo ">> registering $CONFIG_NAME -> https://$HOST_IP:$PORT"
kubectl apply -f - <<YAML
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingWebhookConfiguration
metadata:
  name: $CONFIG_NAME
webhooks:
- name: vtenant-v1.kb.io
  admissionReviewVersions: [v1]
  sideEffects: None
  failurePolicy: Fail
  clientConfig:
    url: https://$HOST_IP:$PORT/validate-platform-capgemini-com-v1-tenant
    caBundle: $CA_BUNDLE
  rules:
  - apiGroups: [platform.capgemini.com]
    apiVersions: [v1]
    operations: [CREATE, UPDATE]
    resources: [tenants]
YAML

go run ./cmd/main.go --webhook-port="$PORT" --webhook-cert-path="$CERT_DIR"
