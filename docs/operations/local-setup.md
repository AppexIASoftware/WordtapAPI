---
title: Entorno local y comprobaciones
owner: TBD
sources:
  - .env.example
  - go.mod
  - cmd/main.go
  - .github/workflows/ci.yml
verified: a105256
status: current
---

# Entorno local y comprobaciones

1. Use la versión de Go declarada en `go.mod`. CI toma la versión de ese archivo.
2. Prepare MySQL y copie `.env.example` a `.env`. Complete la [configuración](config.md) para un entorno local.
3. Desde la raíz, ejecute `go run ./cmd`. `PORT` es obligatorio.
4. Compruebe `/healthz` antes de probar rutas funcionales y consulte `/swagger` para los contratos.

Comprobaciones del repositorio:

```sh
go vet ./...
go test -count=1 ./... -timeout 120s
```

Para compilar sin arrancar el servicio, ejecute `go build -o wordtap-api ./cmd`.
