---
title: Sesión, roles y autorización
owner: TBD
sources:
  - internal/interface/api/rest/server.go
  - internal/interface/api/rest/routes/auth/auth_router.go
  - internal/interface/api/rest/routes/auth/auth_session.go
verified: a105256
status: current
---

# Sesión, roles y autorización

## Qué es, en simple

El backend emite la sesión de Wordtap después del ingreso con Google y decide si una solicitud está autorizada según el usuario, el rol y, cuando corresponde, el permiso.

## Cómo funciona, paso a paso

1. El cliente inicia sesión en `POST /api/v1/auth/google`.
2. En las rutas protegidas, `RequireAuth` valida la sesión y consulta el estado activo del usuario.
3. El router aplica la guarda de rol o permiso correspondiente. Si se necesita renovar la sesión, el cliente usa `/auth/refresh` de forma separada.
4. `/auth/logout` revoca la sesión identificada por el token de renovación presentado.

## Reglas de negocio

- Una renovación inválida o que ya no puede rotarse responde `401`.
- La renovación válida sustituye la sesión de refresco en el repositorio mediante `RotateSession`.
- El rol y los permisos son controles distintos. Por ejemplo, el catálogo público autenticado se registra para administrador, moderador y estudiante; el docente usa las rutas previstas para su contexto.

## Dónde está implementado

`server.go` ensambla `RequireAuth`, `RequireRole` y `RequirePermission`; `auth_router.go` registra los endpoints; `auth_session.go` implementa renovación, cierre y acciones sobre la cuenta.

## Diagramas

```mermaid
flowchart TD
    Peticion["Petición protegida"] --> Activa{"¿Sesión válida y usuario activo?"}
    Activa -->|No| Rechazo["Rechazar"]
    Activa -->|Sí| Guarda{"¿Cumple la guarda de la ruta?"}
    Guarda -->|No| Rechazo
    Guarda -->|Sí| Handler["Ejecutar handler"]
```
