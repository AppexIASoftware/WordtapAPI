---
title: Documentos legales y consentimiento
owner: TBD
sources:
  - internal/interface/api/rest/routes/legal/router.go
  - internal/domain/entities/legal.go
verified: a105256
status: current
---

# Documentos legales y consentimiento

## Qué es, en simple

La API sirve las versiones vigentes y registra qué versión aceptó cada usuario. Las entidades admiten privacidad, términos y seguridad.

## Cómo funciona, paso a paso

1. El cliente obtiene las versiones vigentes en `GET /api/v1/legal/current`.
2. El usuario autenticado consulta sus aceptaciones y registra la versión que está aceptando en `/api/v1/legal/acceptances`.
3. La administración publica nuevas versiones en `POST /api/v1/admin/legal/documents`.

## Reglas de negocio

- La lectura de documentos vigentes no exige sesión. Las aceptaciones pertenecen al usuario autenticado.
- La publicación exige la guarda administrativa.
- Una versión que ya no está vigente produce `409 Conflict`; el cliente debe volver a consultar el documento.
- La identidad de la aceptación incluye usuario, tipo de documento y versión.

## Dónde está implementado

`routes/legal/router.go` define las rutas y traduce errores del dominio; `entities/legal.go` define los identificadores y las restricciones de unicidad.
