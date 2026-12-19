---
title: Contexto de WordtapAPI
owner: TBD
sources:
  - cmd/main.go
  - internal/interface/api/rest/server.go
  - internal/interface/api/rest/routes/billing/paypal_handlers.go
verified: a105256
status: current
---

# Contexto del sistema · C4 nivel 1

WordtapAPI es el backend compartido por Wordtap móvil y Wordtap Studio. La app consume aprendizaje y servicios del estudiante; Studio administra cursos, contenido y aulas. Ambos pasan por la API para leer y modificar los datos de negocio.

```mermaid
flowchart LR
    E["Estudiante"] --> M["Wordtap móvil"]
    P["Equipo académico"] --> S["Wordtap Studio"]
    M --> A["WordtapAPI"]
    S --> A
    A --> D["MySQL"]
    A --> G["Google: identidad"]
    A --> W["PayPal: pagos"]
```

El ensamblado y las fronteras de cada proceso se explican en [Contenedores](c4-containers.md). Los clientes pueden consultar las rutas en [Contratos HTTP](../api/contratos-api.md).
