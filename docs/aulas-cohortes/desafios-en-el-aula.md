---
title: Desafíos en el aula, vidas y reintentos
owner: TBD
sources:
  - internal/infrastructure/repositories/user_stats.go
  - internal/interface/api/rest/routes/gamification/lives_router.go
verified: TBD
status: draft
---

# Desafíos en el aula: vidas y reintentos

**Estado:** Vigente
**Para qué sirve:** Define cuándo un alumno puede reintentar los Desafíos de su aula sin gastar vidas. La regla premia la compra: quien ya compró al menos un curso asignado a su aula juega los desafíos de esa aula sin límite de vidas.

## Qué es, en simple

Cada error en un minijuego descuenta una vida del saldo diario, salvo que el jugador esté exento. Sin vidas, la partida se corta y el botón de reintento no aparece hasta la renovación diaria. En los Desafíos del aula, un alumno matriculado que compró al menos un curso asignado a esa aula no descuenta vidas: puede reintentar siempre, incluso con el saldo en cero.

## Cómo funciona, paso a paso

1. El alumno abre la pestaña Desafíos de su aula y entra a una actividad (juego standalone del docente visible para su cohorte).
2. La app consulta la decisión de vidas del contexto de aula (`GET /gamification/lives?context=classroom&classroom_id=…&teacher_game_id=…`).
3. La API resuelve la exención: alumno matriculado en esa aula **y** con entitlement vigente sobre al menos un curso asignado al aula, y el juego visible en esa aula según su audiencia.
4. Exento: `can_play=true` y `deducts_lives=false` siempre; cada error responde sin descontar y el modal de derrota ofrece Reintentar.
5. No exento: cada error descuenta una vida (`POST /gamification/lives/deduct`); al llegar a cero, `can_play=false`, el modal muestra el límite diario con su hora de renovación y no ofrece reintento.

## Reglas de negocio

- La exención de aula exige dos cosas a la vez: matrícula en el aula y compra (entitlement vigente) de **al menos un** curso asignado a esa aula; no hace falta haber comprado el curso puntual del juego.
- Cuentan como visibles en el aula los juegos del docente del aula que: están atados a un curso asignado, fueron asignados explícitamente a esa aula (`selected_classrooms`), apuntan a un curso del aula (`selected_courses`), o son standalone publicados abiertos a todos sus alumnos (`all_students`).
- Una suscripción activa de plataforma **no** exime dentro del aula: sin compra de un curso del aula, el alumno matriculado descuenta vidas igual.
- Los juegos de lección de un curso comprado ya estaban exentos por la regla de contexto de curso; esta regla cubre los Desafíos standalone del aula.
- Las vidas configuradas por juego en Studio (corazones por partida) son un límite independiente: agotarlas muestra derrota, pero el reintento sigue disponible si hay vidas diarias o exención.

## Dónde está implementado

| Capa | Archivo | Qué hace |
|---|---|---|
| API | `WordtapAPI/internal/infrastructure/repositories/user_stats.go` | `isLifeDeductionExemptTx`: matrícula + compra de un curso asignado + audiencia del juego en el aula; `GetLivesState`/`DeductUserLife` aplican la decisión |
| API | `WordtapAPI/internal/interface/api/rest/routes/gamification/lives_router.go` | `GET /gamification/lives` y `POST /gamification/lives/deduct` con contexto `classroom` |
| Móvil | `Wordtap/src/modules/Games/MinigameRunner.tsx` | Consulta vidas al entrar y en cada error; Reintentar solo con `can_play` |
| Móvil | `Wordtap/src/modules/Classrooms/ClassroomDetail.tsx` | Lanza los Desafíos con `livesContext: 'classroom'`, `classroom_id`, `course_id` del juego y `teacher_game_id` |

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: documenta la exención de vidas en Desafíos del aula para quien compró al menos un curso del aula, incluida la cobertura de juegos standalone para todos los alumnos verificada contra datos reales. |

## Anexo técnico

- Contrato: la respuesta de vidas expone `lives_remaining`, `max_lives`, `can_play`, `deducts_lives` y `next_reset_at`; la app decide el reintento y el contador mostrado desde `can_play`/`deducts_lives`.
- Persistencia: `classroom_enrollments` (matrícula), `user_entitlements` + `products.course_id` (compra vigente), `classrooms.assigned_courses` (cursos del aula), `teacher_games` (`audience_scope`, `assigned_classroom_ids`, `assigned_course_ids`, `is_published_standalone`), `user_learning_stats` (saldo de vidas).
