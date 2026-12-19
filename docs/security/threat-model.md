---
title: Modelo de amenazas de WordtapAPI
owner: TBD
sources:
  - internal/interface/api/rest/server.go
  - internal/interface/api/rest/routes/auth/auth_session.go
  - internal/interface/api/rest/routes/billing/paypal_handlers.go
verified: a105256
status: current
---

# Modelo de amenazas

| Riesgo | Control en el backend |
|---|---|
| Solicitud a una ruta privada sin una cuenta activa | Middleware de autenticación y comprobación de usuario activo, más las guardas propias de la ruta. |
| Acceso a una acción de otro rol | Las rutas sensibles usan guardas de rol o permiso; la navegación de los clientes no aplica la autorización del servidor. |
| Reutilización de una sesión de renovación anterior | La renovación rota la sesión en el repositorio. Una sesión que no se puede rotar se rechaza. |
| Evento de facturación no confiable | Verificación de firma del webhook PayPal antes de sincronizar el evento. |
| Consumo excesivo de recursos HTTP | Límite de cuerpo, limitador del grupo versionado y limitadores específicos. |

Para conocer qué datos protege cada flujo, consulte [Clasificación de datos](data-classification.md).
