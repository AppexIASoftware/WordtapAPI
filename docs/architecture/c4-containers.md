---
title: Contenedores y capas de WordtapAPI
owner: TBD
sources:
  - cmd/main.go
  - internal/interface/api/rest/server.go
  - internal/infrastructure/db/mysql/connection.go
verified: a105256
status: current
---

# Contenedores del sistema · C4 nivel 2

```mermaid
flowchart LR
    Clientes["Clientes HTTP"] --> REST
    subgraph Go["Proceso WordtapAPI"]
        REST["Servidor REST y middleware"] --> Aplicacion["Casos de uso"]
        Aplicacion --> Repos["Repositorios y servicios"]
        Worker["Worker programado de notificaciones"]
    end
    Repos --> DB["MySQL"]
    Worker --> DB
```

| Capa | Responsabilidad |
|---|---|
| `cmd/main.go` | Lee el entorno, conecta MySQL, ejecuta inicialización opcional y arranca el proceso. El worker programado se inicia en el mismo proceso. |
| `internal/interface/api/rest/` | Compone dependencias, agrupa rutas, aplica autenticación y autorización, y convierte solicitudes y respuestas HTTP. |
| `internal/application/features/` | Ejecuta casos de uso. Las operaciones de escritura y lectura se distinguen mediante comandos y consultas en dominios como cursos y aulas. |
| `internal/domain/` | Define entidades y contratos de repositorios. |
| `internal/infrastructure/` | Implementa la persistencia MySQL, repositorios y adaptadores externos. |

El mapa de persistencia incluye un [ejemplo de relaciones y restricciones](data-model.md).
