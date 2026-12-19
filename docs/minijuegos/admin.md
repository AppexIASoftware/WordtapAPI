---
title: Administración del catálogo de minijuegos
owner: TBD
sources:
  - internal/application/features/gamification/**
  - internal/interface/api/rest/routes/gamification/**
verified: TBD
status: draft
---

# Minijuegos - administración (plataforma)

**Estado:** Vigente
**Para qué sirve:** Es la consola del administrador sobre el catálogo de minijuegos: crea y mantiene únicamente los juegos globales de la plataforma y los ordena como se verán en la app. Las actividades de los docentes no tienen apartado en esta vista. El moderador no tiene apartado de Minijuegos en su navegación.

Documento del rol docente: [Minijuegos (portal docente)](docente.md). Reglas de completado, XP y archivos: [Completado, XP y archivados en juegos](completado-xp-y-archivados.md).

## Qué es, en simple

La vista de administración es una sola lista: los **Juegos Globales** de la plataforma, que el administrador crea, edita, ordena, prueba, archiva y restaura. Encima, un tablero resume cuántos juegos globales y de docentes hay, cuántos docentes creadores y cursos vinculados existen, y cuántas actividades están habilitadas en la app.

## Cómo funciona, paso a paso

1. El administrador entra a Minijuegos y ve el tablero de conteos junto a la lista de juegos globales.
2. Crea una actividad con «Crear Juego Global»: el mismo editor del docente, pero sin vínculo a curso ni audiencia de aula, porque el juego es de la plataforma y se ofrece en el catálogo global de la app.
3. Puede probar cualquier juego global en el Sandbox (sin persistir), editarlo, o entrar al modo **Ordenar en la app** para arrastrar los globales dentro de su grupo de nivel de acceso y guardar el nuevo orden con confirmación.
4. Al eliminar un juego global activo con vínculos a lecciones o con progreso de alumnos registrado, no se borra: se archiva, y el toast lo confirma indicando el motivo. Desde la vista de archivados puede restaurarlo (con modal de confirmación) o, si ya está archivado, eliminarlo de forma permanente.
5. El toggle **Mostrar: Activos / Archivados** (con su conteo) filtra esta única lista de juegos globales.

## Reglas de negocio

- Solo el administrador gestiona los juegos globales: los endpoints de globales rechazan cualquier actividad cuyo dueño no sea la plataforma.
- Las actividades de los docentes no aparecen en esta vista: su ciclo de vida completo lo maneja el docente dueño desde el portal docente.
- El ordenamiento de administración aplica únicamente a juegos globales, agrupados por nivel de acceso; ese orden es el que consume el catálogo global de la app.
- La misma regla de archivo-protección que en el portal docente: un global activo con vínculos a lecciones o con progreso de alumnos se archiva en vez de borrarse, la tarjeta anticipa el ícono de archivo, el modal explica por qué no puede eliminarse de forma permanente, y restaurar pide confirmación.
- Las actividades archivadas no se ofrecen a los alumnos, salvo que ya las hayan completado, caso en el que siguen visibles como registro completado no jugable (ver documento detallado).
- El moderador no tiene sección de Minijuegos: su navegación no incluye este apartado.

## Dónde está implementado

| Capa | Archivo | Qué hace |
|---|---|---|
| Web | `WordtapStudio/src/features/games/views/admin-gamification-view.tsx` | Vista de administración: solo juegos globales, toggle de archivados y flujos de restaurar |
| Web | `WordtapStudio/src/features/games/components/gamification-global-panel.tsx` | Tarjeta y acciones de juegos globales (probar, editar, archivar/restaurar, eliminar) |
| Web | `WordtapStudio/src/features/games/components/game-creation-workspace.tsx` | Editor compartido; en admin crea o edita juegos globales sin curso |
| Web | `WordtapStudio/src/components/layout/sidebar/admin-nav.tsx` | Entrada Minijuegos de la navegación de administración |
| API | `WordtapAPI/internal/application/features/gamification/commands/delete_global_game.go` | Archiva globales con vínculos o progreso en vez de borrarlos |
| API | `WordtapAPI/internal/application/features/gamification/commands/update_global_game.go` | Edición de globales, incluida la reactivación (`is_active`) |
| API | `WordtapAPI/internal/application/features/gamification/queries/list_global_games.go` | Catálogo global para clientes, con completados y archivados solo para quien lo completó |
| API | `WordtapAPI/internal/infrastructure/repositories/teacher_game_repository.go` | Orden del catálogo global por nivel de acceso y `sort_order` |

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: separa la documentación por rol — este archivo cubre administración/plataforma; el flujo del docente queda en docente.md. Verificado contra el código de la vista de administración. |
| 2026-12-11 | Actualizado: el toggle Mostrar Activos/Archivados solo aparece en Juegos Globales; Actividades de Docentes siempre muestra el conjunto activo. |
| 2026-12-11 | Actualizado: se eliminó por completo la pestaña de actividades de docentes de la vista de administración; queda solo el catálogo global. |

## Anexo técnico

- Endpoints: `POST/PUT/DELETE /api/v1/admin/games` (CRUD de globales) y `POST /api/v1/admin/games/reorder` (orden por nivel de acceso). La restauración usa la actualización con `is_active=true`.
- Los juegos globales comparten la tabla `teacher_games` con `is_global=true` y `owner_type=platform`; las actividades de docentes usan la misma tabla con su `teacher_id`.
- Sin variables de entorno propias de este apartado.
