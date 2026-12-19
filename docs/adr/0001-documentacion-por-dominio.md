---
title: 0001 — Documentación por dominio y contratos en el backend
owner: TBD
sources:
  - internal/interface/api/rest/routes/docs/swagger_router.go
verified: a105256
status: current
---

# 0001. Documentación por dominio y contratos en el backend

**Estado:** aceptado para esta entrega documental.

## Contexto

Wordtap móvil y Studio consumen las mismas operaciones de WordtapAPI. Ya existen guías funcionales de backend y una especificación OpenAPI servida por el propio proceso.

## Decisión

Mantener los documentos funcionales por dominio y las secciones transversales por responsabilidad. Los Markdown explican reglas, flujos y puntos de integración. La especificación servida en `/swagger/doc.json` es la referencia de contrato en el repositorio backend.

## Consecuencias

- Los clientes enlazan los contratos en lugar de mantener copias independientes.
- Un cambio de comportamiento exige revisar la guía del dominio; si cambia la interfaz HTTP, también se revisan las anotaciones OpenAPI del handler.
