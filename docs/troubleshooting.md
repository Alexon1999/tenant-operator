# Tenant Operator Troubleshooting

Tableau « symptôme → cause probable → action » sur 4 cas réels :

Symptôme	Cause probable	Action
PVC reste Pending	storageClass inexistante	vérifier kubectl get pvc, corriger la class, recréer
Tenant reste Failed	policy rejetée	kubectl describe tenant, corriger le spec
workqueue_depth élevé	charge / backoff	consulter les logs, augmenter MaxConcurrentReconciles
Webhook refuse à tort	validation trop stricte	vérifier le webhook, logs du manager, assouplir