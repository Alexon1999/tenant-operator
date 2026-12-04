# tenant-operator
// TODO(user): Add simple overview of use/purpose

## Description
// TODO(user): An in-depth paragraph about your project and overview of use

## Installation

L'opérateur introduit une CRD cluster-scoped `Tenant` (`platform.capgemini.com/v1`).
Pour chaque Tenant, il provisionne un Namespace du même nom et un ResourceQuota `tenant-quota`.

### Prérequis

- Go v1.24.6+ (uniquement pour `make run` / les tests)
- Docker, [kind](https://kind.sigs.k8s.io/) et `kubectl`
- [cert-manager](https://cert-manager.io/) dans le cluster (requis par `config/default` pour les certificats du webhook)

Créer un cluster kind et installer cert-manager :

```sh
kind create cluster --name tenant-operator
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/latest/download/cert-manager.yaml
kubectl -n cert-manager wait --for=condition=Available deployment --all --timeout=120s
```

### Option A — Développement local (CRD seule)

`make install` n'installe que la CRD ; le contrôleur tourne sur votre poste, contre le contexte kubeconfig courant.
Les webhooks ne sont pas déployés dans ce mode.

```sh
make install
make run
```

### Option B — Déploiement complet dans le cluster

Construire l'image (le tag `tenant-operator:dev` est celui référencé par `config/manager/kustomization.yaml`), la charger dans kind, puis déployer :

```sh
make docker-build IMG=tenant-operator:dev
kind load docker-image tenant-operator:dev --name tenant-operator
kubectl apply -k config/default
kubectl -n tenant-operator-system rollout status deployment/tenant-operator-controller-manager
```

**Alternative : `make deploy`.** Il régénère les manifests, fixe l'image passée via `IMG` (en modifiant `config/manager/kustomization.yaml`) puis applique `config/default`. À utiliser pour déployer une autre image, par exemple depuis un registre :

```sh
make deploy IMG=<registry>/tenant-operator:<tag>   # remplace kubectl apply -k config/default
make undeploy                                      # désinstallation correspondante
```

> Si vous obtenez des erreurs RBAC, utilisez un contexte avec les droits `cluster-admin`.

### Utilisation

Un Tenant est cluster-scoped : pas de `metadata.namespace`, nom unique dans tout le cluster.

```sh
kubectl apply -f config/samples/platform_v1_tenant.yaml   # ou : kubectl apply -k config/samples/
```

```yaml
apiVersion: platform.capgemini.com/v1
kind: Tenant
metadata:
  name: team-a
spec:
  size: medium          # défaut : medium
  storage:
    size: 100Gi
  network:
    isolation: strict   # strict | open
```

Vérification :

```sh
kubectl get tenants
kubectl get namespace team-a
kubectl -n team-a get resourcequota tenant-quota
```

### Désinstallation

```sh
kubectl delete -k config/samples/     # supprime les Tenants (Namespace et quota supprimés par garbage collection)
kubectl delete -k config/default      # Option B : retire l'opérateur, la CRD et le RBAC
make uninstall                        # Option A : retire la CRD
kind delete cluster --name tenant-operator   # optionnel : supprime le cluster
```

> Supprimer la CRD supprime tous les Tenants existants. Supprimez d'abord les Tenants tant que l'opérateur tourne.

# Tous les commandes utiles

```bash
make generate    # deepcopy (si types touchés)
make manifests   # CRD + RBAC
make install     # CRD/RBAC dans le cluster
make run         # controller local sur kind
make test        # tests envtest
```

init go
```bash
go mod init <module-name>
```
init kubebuilder project
```bash
kubebuilder init --domain <domain> --repo <module-name>
```
create api

```bash
kubebuilder create api --group <group> --version <version> --kind <kind>
```


export IMG=<registry>/tenant-operator:dev
make docker-build IMG=$IMG
make docker-push IMG=$IMG
kind load docker-image $IMG --name formation-e2e     # facultatif
docker run --rm $IMG id                              # non-root ?
hack/e2e.sh                                           # re-run complet
trivy image $IMG --severity CRITICAL
syft scan $IMG -o cyclonedx-json > sbom.json
kubectl apply -k config/default