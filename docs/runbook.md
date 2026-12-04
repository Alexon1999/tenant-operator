## Runbook — API Server down

1. Symptôme : erreurs en rafale + workqueue_depth qui monte ; apiserver KO.
2. Impact : les tenants existants restent opérationnels ; les nouveaux ne s'appliquent pas.
3. Actions : redémarrer kube-apiserver ; vérifier `kubectl get --raw /healthz`.
4. Restauration : observer le manager (backoff puis reprise) ; attendre
   `workqueue_depth` = 0 ; vérifier `kubectl get tenant` → Ready.
5. Post-mortem : cause ; ce qui aurait réduit l'impact (readiness du manager).
