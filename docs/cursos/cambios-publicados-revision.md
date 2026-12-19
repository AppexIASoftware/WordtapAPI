---
title: Revisión de cambios sobre cursos publicados
owner: TBD
sources:
  - internal/application/features/course/**
  - internal/interface/api/rest/routes/course/**
verified: TBD
status: draft
---

# Cambios sobre cursos publicados: revisión sin despublicar

## Objetivo y alcance

Cuando un docente edita el contenido de un curso ya publicado (datos del curso, lecciones, tarjetas o juegos vinculados), los cambios no deben llegar a los alumnos sin aprobación del administrador, pero el curso publicado tampoco debe dejar de estar visible durante la revisión.

## Arquitectura y flujo de datos

1. La primera edición de contenido de un curso publicado de un docente crea una **copia borrador** del curso en las tablas existentes (`courses`, `lessons`, `lesson_items`, `lesson_games`), identificada por `courses.origin_course_id`. Las lecciones y tarjetas copiadas conservan su origen en `lessons.origin_lesson_id` y `lesson_items.origin_item_id`.
2. Todas las mutaciones de contenido del docente autor se aplican sobre la copia. El curso publicado no se modifica.
3. El docente/admin ve la copia superpuesta en los listados y detalles (`has_pending_draft = true`); los alumnos y el catálogo público siguen viendo únicamente lo publicado.
4. Al enviar a revisión (`POST /api/v1/courses/:id/submit-review`), se crea una solicitud de revisión ligada a la copia (`course_review_requests.draft_course_id`) con la detección automática de cambios en `diff_summary.fields_changed`. La copia pasa a `in_review` y bloquea nuevas ediciones; el curso publicado sigue activo.
5. Al aprobar (`POST /api/v1/admin/course-reviews/:id/decision`, `status: approved`), en la misma transacción el contenido de la copia reemplaza al publicado conservando los identificadores originales de lecciones y tarjetas ya existentes (el progreso de los alumnos se preserva; las lecciones eliminadas retiran su progreso). La fila de la copia se elimina. Al rechazar o retirar la solicitud, la copia se descarta y lo publicado queda intacto.

El historial de solicitudes se conserva en `course_review_requests` (autor, resumen, diff, decisión, notas). El contenido publicado anterior se reemplaza al aprobar; no se conserva una versión anterior recuperable.

### Envíos desde borrador: copia base y diff

Un curso en borrador no tiene versión publicada contra la cual comparar, así que su contenido al enviarse —o al volver a borrador luego de una revisión— se guarda como **copia base** interna (`courses.status = 'snapshot'`, inservible para alumnos y listados). El siguiente envío desde borrador calcula el delta real contra esa base: tarjeta agregada/eliminada/modificada/reordenada (con su lección), lección nueva/eliminada y cambios de título, descripción u orden. Si todavía no existe base, el diff lista el inventario enviado (una entrada por tarjeta). Al aprobar, la base se elimina porque lo publicado pasa a ser la referencia; al rechazar o pedir cambios, la copia sometida queda como base de la próxima comparación. Un envío de curso publicado sin copia pendiente registra explícitamente «Sin cambios de contenido pendientes detectados».

### Visualización en la bandeja de aprobaciones

El inspector del admin muestra una fila por cambio con su acción exacta (agregada, eliminada, modificada, reordenada), la lección o sección de origen y el detalle antes → después cuando aplica (precio, título, nivel, orden). Las etiquetas de tarjeta son legibles (`en (es)`), nunca el JSON crudo que el editor guarda en `content_text`; los diffs ya guardados con JSON se limpian al mostrar. El contador de Aprobaciones del menú lateral refleja las solicitudes pendientes reales y se actualiza al decidir.

### Precios y compradores existentes

Un cambio de precio viaja en la copia y solo se publica al aprobar. Quienes ya compraron conservan su entitlement sin vencimiento: no se les cobra diferencia ni se les reembolsa si el precio baja después. El monto cobrado queda en `orders.amount_cents` (los reportes de ingresos suman esos valores históricos). La app muestra al comprador el precio que pagó —desde `course_prices` del resumen de entitlements, construido con su orden aprobada— y nunca el precio vigente del curso; quien no compró ve el precio actual publicado.

## Variables de entorno y configuración

Sin variables nuevas. El clonado es una capacidad opcional del repositorio MySQL (`CourseDraftCloneRepository` / `LessonDraftCloneRepository`); los repositorios sin esa capacidad conservan el flujo anterior.

## Contratos de API y ejemplos

- Editar contenido (tarjeta nueva sobre una lección publicada):

```bash
curl -X POST "$API/courses/$COURSE_ID/lessons/$LESSON_ID/items" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"item_type":"word","content_text":"nuevo contenido","sort_order":5,"is_required":true}'
```

La respuesta corresponde a la copia borrador; el curso publicado no cambia.

- Enviar los cambios a revisión:

```bash
curl -X POST "$API/courses/$COURSE_ID/submit-review" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{}'
```

- Aprobar (rol administrador o moderador):

```bash
curl -X POST "$API/admin/course-reviews/$REVIEW_ID/decision" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"status":"approved"}'
```

## Manejo de errores e idempotencia

- Enviar dos veces la misma copia devuelve error de revisión en curso; la copia en `in_review` no acepta nuevas ediciones.
- La creación de la copia es idempotente por curso de origen.
- Si la decisión falla, la transacción completa se revierte: la solicitud sigue pendiente y lo publicado no cambia.

## Mapeo de base de datos

Columnas nuevas (migración automática vía `AutoMigrate` o `ALTER TABLE` manual):

| Tabla | Columna | Uso |
|---|---|---|
| `courses` | `origin_course_id` | Curso publicado del que proviene la copia |
| `lessons` | `origin_lesson_id` | Lección publicada de origen |
| `lesson_items` | `origin_item_id` | Tarjeta publicada de origen |
| `course_review_requests` | `draft_course_id` | Copia sometida a revisión (se limpia al decidir) |

Las copias se excluyen de los listados de catálogo (`origin_course_id IS NULL`); nunca son visibles para los alumnos. La copia base reutiliza `origin_course_id` con `status = 'snapshot'` y se excluye igual que la copia borrador.

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: revisión sin despublicar vía copia borrador e intercambio atómico al aprobar. |
| 2026-12-11 | Actualizado: precio pagado visible para compradores existentes; diff específico por acción y lección en la bandeja; envíos desde borrador con copia base e inventario; retiro de revisión recarga el contenido publicado en el builder. |
