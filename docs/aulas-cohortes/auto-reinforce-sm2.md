---
title: Automatización de refuerzo SM-2
owner: TBD
sources:
  - internal/domain/entities/classroom.go
  - internal/application/features/notificationdispatch/**
verified: TBD
status: draft
---

# Automatización de refuerzo SM-2

**Estado:** Vigente
**Para qué sirve:** Programa refuerzos automáticos sobre los términos críticos de cada aula, solo para los alumnos que vienen fallando, sin que el docente tenga que reclamarlos a mano.

## Qué es, en simple

Es un proceso programado del servidor que, cada 15 minutos, revisa las aulas que tienen la automatización activada. Si encuentra términos donde el grupo falla mucho y alumnos con dificultades en esos términos, les programa esos términos para repasarlos hoy y les avisa con una notificación.

## Cómo funciona, paso a paso

1. El docente activa la automatización en el editor del aula («Automatización de Refuerzo SM‑2»), define el umbral de fallo (20% a 80%), la frecuencia mínima entre envíos (24 h, 48 h, 72 h o 7 días) y el modo de juego recomendado, y guarda los cambios.
2. Un worker del servidor revisa cada 15 minutos las aulas activas con la automatización encendida cuyo enfriamiento ya venció (última ejecución + frecuencia configurada).
3. El sistema calcula los términos críticos del aula: aquellos cuya tasa de fallo grupal alcanza el umbral configurado entre los alumnos inscriptos, en los cursos asignados al aula. Se toman como máximo 6 términos.
4. Entre los inscriptos, selecciona a los alumnos en dificultad: quienes fallaron o tuvieron dificultad con esos términos, o cuya precisión en los cursos del aula es menor al 75%.
5. A cada alumno seleccionado se le programan esos términos para repaso inmediato y se le crea una notificación en su bandeja (con push si el envío push está configurado), titulada «Repaso Automático — <nombre del aula>» y con enlace al repaso diario en el modo elegido.
6. Si al menos un alumno fue afectado, se registra la hora de la corrida y la automatización vuelve a esperar el enfriamiento configurado antes de repetir.

## Reglas de negocio

- Viene **desactivada por defecto**; el aula además debe estar activa para que el worker la considere.
- Los cambios solo se guardan en modo edición, con «Guardar Cambios»; en modo vista los controles están deshabilitados.
- Valores fuera de rango vuelven a los defaults del sistema: umbral fuera de 20–80 → 40; frecuencia fuera de 24–168 horas → 48; modo de juego no reconocido → `match`.
- Solo reciben refuerzo los alumnos en dificultad sobre los términos críticos; el resto del aula no recibe nada.
- La corrida no se marca como ejecutada si ningún alumno fue afectado: el worker reintenta en el siguiente ciclo en lugar de consumir el enfriamiento.
- Enviar el push depende de la configuración de FCM del servidor; la notificación en la bandeja del alumno se crea igualmente.
- El modo de juego configurado define el enlace de la notificación (`/daily-review` con ese modo), no impone un minijuego distinto dentro de la sesión de repaso.

## Dónde está implementado

| Capa | Archivo | Qué hace |
|---|---|---|
| Web | `WordtapStudio/src/features/classrooms/components/cohort-auto-reinforce-card.tsx` | Tarjeta de configuración (activación, umbral, frecuencia y modo) |
| Web | `WordtapStudio/src/features/classrooms/hooks/use-cohort-form.ts` | Estado del formulario de automatización (defaults 40 / 48 h / `match`) |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-creation-workspace.tsx` | Envía `auto_reinforce_*` al crear y al actualizar el aula |
| API | `WordtapAPI/internal/domain/entities/classroom.go` | Columnas de configuración y normalización de rangos |
| API | `WordtapAPI/internal/application/features/classroom/commands/` | `create_classroom.go` y `update_classroom.go` aplican la configuración recibida |
| API | `WordtapAPI/internal/application/features/notificationdispatch/classroom_auto_reinforce_worker.go` | Worker periódico (cada 15 min) que despacha refuerzos |
| API | `WordtapAPI/internal/infrastructure/repositories/mysql_classroom_auto_reinforce.go` | Aulas candidatas: habilitadas, enfriamiento vencido, términos críticos y alumnos en dificultad |
| API | `WordtapAPI/internal/infrastructure/repositories/vocab_stumbles_query.go` | Selección de alumnos con dificultad (términos fallados o precisión < 75%) |
| API | `WordtapAPI/internal/application/features/notificationdispatch/reinforce_terms.go` | Programa los términos, crea notificaciones de bandeja y envía push |
| API | `WordtapAPI/internal/interface/api/rest/push_worker.go` | Arranca el worker al inicio del servidor, junto a los demás workers programados |

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: documenta el funcionamiento vigente de la automatización, verificado en código (worker, selección de alumnos y despacho) y contra datos reales de un aula. |

## Anexo técnico

- Columnas en `classrooms`: `auto_reinforce_enabled` (bool, default false), `auto_reinforce_min_fail` (int, default 40), `auto_reinforce_cooldown_h` (int, default 48), `auto_reinforce_game_key` (varchar, default `match`; valores válidos: `match`, `speed`, `scramble`, `listening`), `auto_reinforce_last_run_at` (timestamp nullable).
- Contrato de API: la creación/actualización de aulas acepta `auto_reinforce_enabled`, `auto_reinforce_min_fail`, `auto_reinforce_cooldown_hours` y `auto_reinforce_game_key`; las respuestas del aula exponen el objeto `autoReinforce` con `enabled`, `minFail`, `cooldownHours`, `gameKey` y `lastRunAt`.
- Tablas consumidas por el worker: `user_vocabularies` (fallos, dificultad y precisión por término), `classroom_enrollments`, `lesson_items`/`lessons`/`courses` para acotar el alcance a los cursos asignados publicados, y `notifications` para la bandeja del alumno.
- Sin variables de entorno propias: el worker se arranca siempre junto a los workers programados del servidor; si FCM no está configurado, el push es no-op pero la bandeja se notifica igual.
