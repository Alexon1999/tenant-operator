# Tenant Operator Architecture

kubectl apply Tenant
    ▼
Admission (webhook)
    ▼
Tenant Controller → ProvisioningEngine → [Policy, Storage, Network]
    ▼
Namespace, Quotas, PVC, NetworkPolicy, Security
    ▼
Tenant Ready → metrics (Prometheus/Grafana)