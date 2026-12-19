---
title: Datos sensibles y controles del backend
owner: TBD
sources:
  - internal/interface/api/rest/routes/auth/auth_session.go
  - internal/interface/api/rest/server.go
  - internal/domain/entities/legal.go
  - internal/domain/entities/payment.go
  - internal/domain/entities/classroom.go
verified: a105256
status: current
---

# Clasificación de datos y controles

| Activo | Control o tratamiento |
|---|---|
| Credenciales de sesión | Rotación y revocación en las operaciones de autenticación. No se incluyen en ejemplos. |
| Datos de cuentas y matrícula | Las rutas privadas requieren autenticación y, según el router, rol o permiso; se deben ocultar datos personales y códigos de aula en capturas. |
| Órdenes y derechos de acceso | El backend registra importes, estado e identificadores de proveedor. Las operaciones del estudiante se autorizan en el servidor. |
| Aceptaciones legales | Se registra la versión, el origen, el usuario y la fecha de aceptación. |

El control del origen HTTP y el límite de cuerpo se aplican en el servidor REST. La autorización de cada operación se define en su ruta y caso de uso; consulte [Sesión y autorización](../auth/sesion-y-autorizacion.md).
