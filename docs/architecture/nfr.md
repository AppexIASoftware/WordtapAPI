---
title: Requisitos no funcionales observados
owner: TBD
sources:
  - .github/workflows/ci.yml
  - internal/interface/api/rest/server.go
  - internal/infrastructure/db/mysql/connection.go
verified: a105256
status: current
---

# Requisitos no funcionales

| Área | Comportamiento verificable |
|---|---|
| Calidad | CI ejecuta `go vet` y `go test` sobre todos los paquetes. |
| Protección de entrada | El servidor aplica un límite de cuerpo, CORS y límites de solicitudes. Las rutas de autenticación y vocabulario reciben límites propios. |
| Persistencia | La conexión comprueba MySQL al inicio y ajusta el máximo a 50 conexiones abiertas y 10 inactivas. |
| Disponibilidad observable | Las rutas de salud distinguen por estado HTTP si MySQL está accesible. |

Los límites técnicos descritos no son compromisos de disponibilidad, capacidad ni latencia.
