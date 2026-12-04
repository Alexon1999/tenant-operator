# Tenant Operator Update and Rollback

Upgrade : 1) pousser la nouvelle image taguée SHA ; 2) mettre à jour le deployment → rolling ; 3) si changements CRD : appliquer le nouveau schéma compatible ; 4) vérifier tenant Ready (E2E).

Rollback : 1) revenir à l'image précédente (kubectl set image ou Helm rollback) ; 2) reversion CRD sans suppression destructrice ; 3) vérifier le tenant reste Ready.