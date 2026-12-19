---
title: Completado, XP y archivo de minijuegos
owner: TBD
sources:
  - internal/domain/entities/lesson_game.go
  - internal/infrastructure/repositories/user_stats.go
verified: TBD
status: draft
---

# Completado, XP y archivados en juegos

**Estado:** Vigente
**Para qué sirve:** Que cada juego (de lección, del catálogo global y Desafío de aula) recuerde si el alumno ya lo completó, con qué estrellas y cuánto XP vale su última partida, y que un juego archivado solo se siga mostrando a quienes ya lo completaron.

## Qué es, en simple

Al terminar un juego se guarda un registro por alumno y juego: estrellas de esa partida, XP obtenido y veces completado. El XP total del perfil es la suma de los valores guardados por juego. Si el docente archiva un juego, desaparece para todos los alumnos excepto para quienes ya lo habían completado, que lo siguen viendo marcado como completado pero ya no pueden jugarlo.

## Cómo funciona, paso a paso

1. El alumno juega desde una lección, desde el catálogo global o desde la pestaña Desafíos de su aula.
2. Al ganar, la app registra la victoria con el id del juego, las estrellas de la partida (según errores cometidos frente a las vidas configuradas) y el aula de origen cuando aplica.
3. El servidor calcula el XP de la partida: el `reward_xp` del juego escalado por estrellas (3★ = 100%, 2★ ≈ 67%, 1★ ≈ 33%; sin recompensa configurada se usa la base histórica de estrellas × 10).
4. Ese valor **reemplaza** al guardado para ese juego, aunque sea menor, y el total del perfil se ajusta por la diferencia. Las estrellas guardadas también pasan a ser las de la última partida.
5. El contador de juegos completados cuenta juegos distintos: repetir el mismo juego no lo incrementa.
6. El modal de victoria muestra «+N XP» con el valor obtenido en esa partida, devuelto por el servidor.
7. Al volver, las tarjetas muestran el estado real restaurado desde el servidor: completado con sus estrellas, o pendiente.
8. Al terminar un Desafío de aula, la app vuelve con `goBack()` a la instancia del aula que estaba abierta, conservando su pestaña Desafíos; una lección vuelve a su curso, y el resto de los orígenes regresa a su pantalla anterior.
9. Al eliminar un juego activo que tiene vínculos a lecciones **o** progreso de alumnos ya registrado, el juego no se borra: se archiva (`is_active = false`). Esto aplica igual a los juegos propios del docente y a los globales de plataforma del admin. La tarjeta muestra el ícono de archivar desde el inicio en ese caso, y el modal de confirmación explica por qué no puede eliminarse de forma permanente (vínculos a lecciones o progreso registrado, con sus conteos). El juego archivado deja de ofrecerse a los alumnos que no lo completaron y queda visible solo para quienes ya lo terminaron, como registro completado no jugable. Los vínculos a lecciones y los completados se conservan.
10. Desde la pestaña Archivados de Minijuegos, restaurar pide confirmación en un modal antes de reactivar la actividad; al confirmar, vuelve a estar disponible con su historial de completados intacto. Eliminar un juego ya archivado sí lo borra de forma permanente.

## Reglas de negocio

- El valor guardado por juego siempre es el de la **última partida ganada**, aunque baje: estrellas y XP pueden disminuir al repetir.
- El XP total del perfil es la suma de los valores guardados por juego; nunca queda negativo.
- Ganar sin registrar el juego (sesiones sin id, como repasos sueltos) mantiene la fórmula histórica de estrellas × 10 acumulable.
- El contador de juegos completados es de juegos distintos; las palabras practicadas, la racha y la actividad diaria siguen contando por partida.
- Un juego archivado solo es visible, en las listas del alumno, para quien ya lo completó; en ese caso se muestra como completado/archivado y no se puede jugar.
- Archivar no borra registros: si el juego se restaura, los completados reaparecen tal cual. Borrar definitivamente un juego elimina también sus registros de completado.
- Un juego activo con vínculos a lecciones o con progreso de alumnos nunca se borra en el primer paso: siempre se archiva. El borrado permanente solo ocurre sobre un juego ya archivado (docente) o sobre uno sin vínculos ni progreso.
- Los juegos «solo en lecciones» no se ordenan desde el catálogo de Minijuegos: su orden lo define el vínculo dentro de cada lección, en el editor de curso. Solo los juegos standalone de aula se reordenan desde «Ordenar en la app».
- La tarjeta de juego es un componente compartido entre el catálogo global y los Desafíos del aula, con los mismos estados: pendiente, completado (con estrellas), bloqueado, PRO, siguiente y archivado.

## Dónde está implementado

| Capa | Archivo | Qué hace |
|---|---|---|
| API | `WordtapAPI/internal/domain/entities/lesson_game.go` | Entidad `UserGameCompletion` (estrellas, `best_xp` vigente, veces, aula) |
| API | `WordtapAPI/internal/infrastructure/db/mysql/migrate.go` | Registra la tabla en AutoMigrate |
| API | `WordtapAPI/internal/infrastructure/repositories/user_stats.go` | Registro transaccional de victoria: reemplazo de valor, delta al total y conteo distinto |
| API | `WordtapAPI/internal/domain/entities/progress_stats.go` | Estadísticas del alumno con puntos explícitos y piso en cero |
| API | `WordtapAPI/internal/application/features/gamification/queries/get_user_progress.go` | Expone `completed_game_ids` en el resumen de progreso |
| API | `WordtapAPI/internal/application/features/gamification/queries/list_global_games.go` | Catálogo global con completados y archivados solo para quien lo completó |
| API | `WordtapAPI/internal/application/features/gamification/queries/list_student_teacher_games.go` | Desafíos standalone con la misma regla de visibilidad |
| API | `WordtapAPI/internal/application/features/lesson/queries/list_lesson_games.go` | Juegos de lección: archivado visible solo si está completado |
| API | `WordtapAPI/internal/application/features/gamification/commands/update_teacher_game.go` | Acepta `is_active` para restaurar actividades propias |
| API | `WordtapAPI/internal/application/features/gamification/commands/delete_teacher_game.go` y `delete_global_game.go` | Archivan en vez de borrar cuando hay vínculos a lecciones o progreso de alumnos registrados |
| Web | `WordtapStudio/src/features/games/views/gamification-view.tsx` | Pestaña Archivados con acción Restaurar |
| Web | `WordtapStudio/src/features/games/components/gamification-custom-card.tsx` | Tarjeta del docente con botón Restaurar cuando está archivada |
| Web | `WordtapStudio/src/features/games/components/order-list.tsx` | Ordenamiento solo de juegos standalone; los de lección quedan fuera |
| Móvil | `Wordtap/src/components/ui/GameChallengeCard.tsx` | Tarjeta compartida de juego (estados, chips de tiempo/vidas/XP) |
| Móvil | `Wordtap/src/modules/Games/GamesRoute.tsx` | Catálogo global: restaura completados y bloquea archivados |
| Móvil | `Wordtap/src/modules/Classrooms/components/teacher-activities.tsx` | Desafíos del aula sobre la misma tarjeta compartida |
| Móvil | `Wordtap/src/modules/Games/MinigameRunner.tsx` | Registra la victoria con juego/aula y vuelve por `goBack()` al aula en Desafíos |
| Móvil | `Wordtap/src/modules/Games/archetypes/GameWrapper.tsx` | Modal de victoria con el XP obtenido en la partida |

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: documenta la funcionalidad implementada y verificada en vivo (registro por juego, reemplazo de XP por último resultado, visibilidad de archivados solo para completadores, restauración docente, exclusión de juegos de lección del ordenamiento de catálogo y tarjeta compartida). |
| 2026-12-11 | Actualizado: regla de archivo por progreso en docente y admin (nunca borrado directo si hay vínculos o completados), ícono de archivar desde el inicio en la tarjeta y confirmación previa al restaurar. |

## Anexo técnico

- Tabla nueva `user_game_completions`: `user_id` + `teacher_game_id` únicos, `classroom_id` nullable (último contexto), `stars_earned`, `best_xp`, `times_completed`, `completed_at`; FKs a `users` y `teacher_games` con cascada. En entornos con migraciones manuales, crearla con el mismo DDL que genera AutoMigrate.
- `points_earned` en la respuesta de victoria es el XP obtenido en esa partida (escalado completo), no la diferencia contra el total: el delta interno puede ser menor o negativo.
- Las listas del alumno incluyen archivados completados con `is_active=false` y `completed=true`; el cliente los muestra deshabilitados.
- Sin variables de entorno nuevas. El reinicio de la API es necesario para cargar el binario; la app requiere recargar el bundle.
