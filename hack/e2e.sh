#!/usr/bin/env bash
# Scénario E2E reproductible : cluster kind isolé -> operator complet -> tenant team-a Ready.
# Jamais le cluster de dev : toutes les commandes ciblent le contexte kind-$CLUSTER.
set -euo pipefail

CLUSTER="${CLUSTER:-formation-e2e}"
CTX="kind-$CLUSTER"
IMG="${IMG:-example.com/tenant-operator:v0.0.1}"
CERT_MANAGER_VERSION="${CERT_MANAGER_VERSION:-v1.21.1}"

cd "$(dirname "$0")/.."

# make deploy réécrit le tag d'image de config/manager/kustomization.yaml : on le restaure en sortie.
KUSTOMIZATION=config/manager/kustomization.yaml
BACKUP="$(mktemp)"
cp "$KUSTOMIZATION" "$BACKUP"
trap 'cp "$BACKUP" "$KUSTOMIZATION"; rm -f "$BACKUP"' EXIT

# 1. Cluster kind dédié (créé, ou redémarré s'il est arrêté).
if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  docker start "$CLUSTER-control-plane" >/dev/null
else
  kind create cluster --name "$CLUSTER"
fi
kubectl config use-context "$CTX" >/dev/null
# L'API server d'un cluster redémarré met quelques secondes à être prêt (RBAC chargé).
for _ in $(seq 1 60); do
  kubectl --context "$CTX" get --raw /readyz >/dev/null 2>&1 && kubectl --context "$CTX" get nodes >/dev/null 2>&1 && break
  sleep 2
done
kubectl --context "$CTX" wait --for=condition=Ready node --all --timeout=120s

# 2. Image du manager chargée dans kind.
make docker-build IMG="$IMG"
kind load docker-image "$IMG" --name "$CLUSTER"

# 3. cert-manager (requis par les webhooks) : doit être Available avant le déploiement.
kubectl apply -f "https://github.com/cert-manager/cert-manager/releases/download/${CERT_MANAGER_VERSION}/cert-manager.yaml"
kubectl wait --for=condition=Available deployment/cert-manager-webhook -n cert-manager --timeout=300s

# 4. Operator complet : CRD + RBAC + manager + webhooks.
make install
make deploy IMG="$IMG"
kubectl wait --for=condition=Available deployment \
  -n tenant-operator-system tenant-operator-controller-manager --timeout=180s

# 5. Scénario nominal : tenant team-a (medium / strict).
# Le webhook ne sert qu'une fois son certificat émis par cert-manager.
kubectl wait --for=condition=Ready certificate/tenant-operator-serving-cert -n tenant-operator-system --timeout=120s
# Certificat prêt != webhook joignable (serveur à l'écoute, caBundle injecté) : on sonde en silence
# avec un dry-run côté serveur, qui passe par le webhook, avant le vrai apply.
for i in $(seq 1 60); do
  kubectl apply --dry-run=server -f config/samples/platform_v1_tenant.yaml >/dev/null 2>&1 && break
  [ "$i" -eq 60 ] && { echo "webhook toujours injoignable" >&2; exit 1; }
  sleep 2
done
kubectl apply -f config/samples/platform_v1_tenant.yaml

# Le StorageClass de kind est en WaitForFirstConsumer : le PVC ne se lie qu'à partir d'un pod consommateur.
# Les requests sont obligatoires car le ResourceQuota du tenant porte sur cpu/memory.
kubectl wait --for=create pvc/tenant-storage -n team-a --timeout=120s
kubectl apply -n team-a -f - <<'EOF'
apiVersion: v1
kind: Pod
metadata:
  name: storage-consumer
spec:
  containers:
    - name: pause
      image: busybox:1.37
      command: ["sleep", "infinity"]
      resources:
        requests: {cpu: 10m, memory: 16Mi}
        limits: {cpu: 50m, memory: 32Mi}
      volumeMounts:
        - {name: data, mountPath: /data}
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: tenant-storage
EOF

kubectl wait --for=jsonpath='{.status.ready}'=true tenant team-a --timeout=180s

echo "=== TENANT ===";    kubectl get tenant
echo "=== NAMESPACE ==="; kubectl get namespace
echo "=== PVC ===";       kubectl get pvc -A
echo "=== NETWORK ===";   kubectl get networkpolicy -A
echo "=== QUOTAS ===";    kubectl get resourcequota -A

# delete cluster
kind delete cluster --name "$CLUSTER"