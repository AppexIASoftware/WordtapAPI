---
title: Contratos HTTP y OpenAPI
owner: TBD
sources:
  - internal/interface/api/rest/server.go
  - internal/interface/api/rest/routes/docs/swagger_router.go
  - internal/interface/api/rest/routes/docs/swagger_spec.go
  - internal/interface/api/rest/routes/docs/openapi.config.json
  - internal/interface/api/rest/openapi/generate/**
  - internal/interface/api/rest/routes/docs/swagger_spec.go
  - internal/interface/api/rest/swagger_coverage_test.go
  - .github/workflows/ci.yml
verified: TBD
status: draft
---

# Contratos HTTP y OpenAPI

| Ruta | Uso |
|---|---|
| `/swagger` | Interfaz interactiva. |
| `/swagger/doc.json` | Especificación OpenAPI servida por el backend. |
| `/api/v1` | Prefijo de rutas funcionales; cada router define sus operaciones y guardas. |
| `/health`, `/healthz`, `/api/v1/health` | Comprobación de conexión con MySQL. |

`SwaggerJSON` incrusta la especificación generada en `routes/docs/openapi.gen.json` a partir de los comentarios Go de los handlers de `internal/interface/api/rest/routes/`. La configuración global (título, versión y esquema de autenticación) está en `routes/docs/openapi.config.json`. La especificación incluye las operaciones de `/api/v1` y los dos alias de salud fuera del prefijo. No incluye la portada de la API ni las rutas que sirven la documentación misma.

## Cómo mantener la especificación

1. Declare las anotaciones en el comentario del handler. Para cada operación indique `@Tags`, `@Summary`, `@Description`, `@ID` y `@Security` (`Public` o `BearerAuth`), agregue parámetros, cuerpo y respuestas, y cierre con `@Router /api/v1/ruta/{parametro} [get]`. Si una función atiende varias operaciones, repita el bloque o use `@Operation <método> <ruta> <objeto JSON>` en una sola línea.
2. Describa los parámetros, cuerpos y respuestas con `@Params`, `@Request` o `@RequestDTO` y `@Responses` usando JSON. `@Params` en `path` deben ser obligatorios. `@RequestDTO <DTO> required|optional [campos]` deriva el esquema de un struct local de campos escalares; use `@Request` cuando la solicitud tenga otra forma.
3. Declare los esquemas reutilizables con `@Schema <nombre> <esquema JSON>` o `@SchemaDTO <nombre> <DTO>` en el comentario de un handler que los utilice, y referéncielos como `#/components/schemas/<nombre>`.
4. Regenere la especificación y ejecute la comprobación de cobertura:

   ```sh
   go generate ./internal/interface/api/rest/routes/docs
   go test -count=1 ./internal/interface/api/rest ./internal/interface/api/rest/routes/docs -run Swagger
   ```

   CI ejecuta `go run ../../openapi/generate -check` desde `internal/interface/api/rest/routes/docs` para verificar que `openapi.gen.json` coincida con los comentarios; las pruebas comprueban además que Swagger cubra las rutas registradas. Esto no sustituye las pruebas de los handlers ni una auditoría de cada campo de los esquemas. `/swagger/doc.json` devuelve la especificación incrustada en el binario; no se editan los archivos generados a mano.
