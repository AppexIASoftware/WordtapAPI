---
title: Compras, suscripciones y derechos de acceso
owner: TBD
sources:
  - internal/interface/api/rest/routes/billing/billing_router.go
  - internal/interface/api/rest/routes/billing/paypal_handlers.go
  - internal/domain/entities/payment.go
verified: a105256
status: current
---

# Compras, suscripciones y derechos de acceso

## Qué es, en simple

La facturación controla el pago individual de un curso y la suscripción. Cada operación tiene un inicio y una confirmación separados. La cuenta consulta el resultado comercial en `/api/v1/billing/entitlements/me`.

## Reglas de negocio

- Las operaciones de inicio y confirmación se registran con guarda de estudiante.
- La aprobación de una compra individual se tramita con el resultado de la captura del proveedor, no con el retorno visual al cliente.
- Los webhooks de PayPal tienen su propio handler. Este verifica la firma antes de aplicar el evento y comunica si ya había sido procesado.
- Los importes de una orden se guardan en unidades menores enteras y se interpretan junto a su moneda.

## Cómo funciona, paso a paso

```mermaid
sequenceDiagram
    participant M as App móvil
    participant A as WordtapAPI
    participant P as PayPal
    M->>A: Iniciar compra del curso
    A->>P: Crear checkout
    A-->>M: Datos de la sesión de pago
    M->>A: Confirmar orden
    A->>P: Capturar la orden
    alt Captura aceptada
        A->>A: Aprobar en repositorio
        A-->>M: Resultado de la confirmación
    else Captura fallida
        A-->>M: Responder error
    end
```

## Dónde está implementado

| Componente | Responsabilidad |
|---|---|
| `billing_router.go` | Rutas de oferta, checkout, confirmación, derechos de acceso y webhook. |
| `paypal_handlers.go` | Operaciones PayPal: checkout, confirmación, captura y tratamiento de eventos. |
| `entities/payment.go` | Órdenes, suscripciones, derechos de acceso y eventos de pago. |

Los estados `pending`, `approved`, `failed`, `refunded` y `cancelled` pertenecen a la orden; no deben confundirse con el estado de la suscripción o de liquidación.
