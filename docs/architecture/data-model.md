---
title: Relaciones de datos y restricciones
owner: TBD
sources:
  - internal/domain/entities/classroom.go
  - internal/domain/entities/legal.go
  - internal/domain/entities/payment.go
  - internal/infrastructure/db/mysql/migrate.go
verified: a105256
status: current
---

# Modelo de datos: aulas, pagos y consentimiento

Este mapa describe relaciones seleccionadas de las entidades persistentes. No sustituye la migración ni enumera todas las tablas.

```mermaid
erDiagram
    CLASSROOM ||--o{ CLASSROOM_ENROLLMENT : contiene
    USER ||--o{ CLASSROOM_ENROLLMENT : se_matricula
    USER ||--o{ LEGAL_ACCEPTANCE : acepta
    LEGAL_DOCUMENT ||--o{ LEGAL_ACCEPTANCE : version_aceptada
```

La relación legal del diagrama es lógica: se identifica por `slug` y `version`.

| Entidad | Campos o restricciones relevantes |
|---|---|
| `ClassroomEnrollment` | `classroom_id` y `student_id` forman una clave única compuesta. |
| `LegalDocument` | `slug` y `version` identifican una versión; `is_current` marca la vigente. |
| `LegalAcceptance` | La clave de usuario, documento y versión evita duplicar la misma aceptación. |
| `Order` | `amount_cents`, moneda, estado de pago y campos separados para el reparto y estado de liquidación. |
| `UserEntitlement` y `Subscription` | Modelan accesos y suscripciones por separado de las órdenes; ver [Facturación](../billing/compras-y-suscripciones.md). |
