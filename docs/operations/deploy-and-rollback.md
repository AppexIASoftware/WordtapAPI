---
title: Arranque, despliegue y reversión
owner: TBD
sources:
  - cmd/main.go
  - internal/infrastructure/db/mysql/migrate.go
  - internal/interface/api/rest/routes/health/health_router.go
  - .github/workflows/ci.yml
verified: a105256
status: current
---

# Arranque, despliegue y reversión

## Validación de una entrega

1. Ejecute los controles de [entorno local y CI](local-setup.md).
2. Compile el binario del commit correspondiente y defina las variables del entorno de destino.
3. Evalúe si se necesita aplicar una migración o semilla. Ambos pasos están condicionados a variables explícitas en `cmd/main.go`.
4. Tras iniciar el servicio, consulte `/healthz`: devuelve `200` cuando MySQL responde y `503` si no se logra conectar. Use el estado HTTP y `database.connected`, incluso si el texto general del cuerpo dice `ok`.

## Reversión

Una reversión del binario y una del esquema son operaciones distintas. Si el despliegue cambió la base de datos, compruebe primero que la versión anterior del binario es compatible con el esquema resultante. El arranque automatiza la migración hacia el modelo configurado cuando se solicita; no expone un procedimiento de reversión automática.
