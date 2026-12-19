---
title: Configuración y variables de entorno
owner: TBD
sources:
  - .env.example
  - cmd/main.go
  - internal/infrastructure/db/mysql/connection.go
  - internal/interface/api/rest/server.go
verified: a105256
status: current
---

# Configuración y variables de entorno

| Grupo | Variables | Uso |
|---|---|---|
| Escucha | `HOST`, `PORT` | Dirección del proceso HTTP. `PORT` es obligatorio. |
| Base de datos | `DATABASE_URL` o `DB_USER`, `DB_PASSWORD`, `DB_HOST`, `DB_PORT`, `DB_NAME` | La conexión prioriza `DATABASE_URL` cuando tiene un valor. |
| Inicialización | `AUTO_MIGRATE`, `AUTO_SEED` | Solo se ejecutan en el arranque si la variable respectiva es `true`. |
| Servidor REST | `CORS_ALLOWED_ORIGINS`, `JWT_SECRET`, `GOOGLE_CLIENT_ID` | El ensamblado del servidor devuelve error si falta una de estas variables. |
| Facturación | `PAYPAL_ENV`, `PAYPAL_CLIENT_ID`, `PAYPAL_CLIENT_SECRET`, `PAYPAL_WEBHOOK_ID` | Opciones de integración de pagos incluidas en el archivo de ejemplo. |
| Tutor | `TUTOR_PROVIDER` y las opciones del proveedor | Ajustes de proveedores de texto y voz; consulte el inventario en `.env.example`. |

El proceso usa `.env` si existe y continúa con el entorno del sistema cuando no encuentra ese archivo. No incluya los valores de credenciales, contraseñas ni claves reales en Git.
