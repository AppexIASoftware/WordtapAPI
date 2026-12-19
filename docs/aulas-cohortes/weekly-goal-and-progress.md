---
title: Meta pedagógica y progreso del aula
owner: TBD
sources:
  - internal/domain/entities/classroom.go
  - internal/application/features/classroom/**
verified: TBD
status: draft
---

# Meta pedagógica semanal y progreso en el aula

**Estado:** Vigente
**Para qué sirve:** Permite que cada docente defina cuántas palabras dominadas por semana espera de cada alumno, y muestra ese avance en la barra de progreso que ve el estudiante en la app.

## Qué es, en simple

En cada aula conviven dos progresos distintos. El **progreso del curso** cuenta lecciones completadas (por ejemplo, 1/1 en Inglés básico). La **meta semanal** cuenta palabras dominadas de verdad según el repaso espaciado (SM‑2), no lecciones terminadas: un alumno puede tener el curso completo y todavía 0 palabras dominadas en la meta.

## Cómo funciona, paso a paso

1. El docente abre el aula en modo edición, elige la meta en la sección «Meta Pedagógica Semanal» (25, 50, 75 o 100 palabras) y guarda los cambios.
2. La meta se guarda en el aula y el sistema la devuelve al alumno en su sesión de estudiante.
3. El alumno completa lecciones: cada lección terminada suma al progreso de su curso (lecciones completadas sobre lecciones asignadas del curso).
4. Las palabras se dominan practicando: cada respuesta correcta en repasos o minijuegos con sincronización SM‑2 avanza la repetición de esa palabra (1ª correcta: intervalo de 1 día; 2ª: 6 días; 3ª: intervalo según el factor de facilidad, ~15 días).
5. Con repetición ≥ 3 e intervalo ≥ 7 días, la palabra cuenta como dominada y suma 1 a la barra de la meta semanal.
6. En la app, la barra muestra «palabras dominadas de meta» y su porcentaje, tanto en la tarjeta del aula como en el detalle del aula.

## Reglas de negocio

- La meta solo se puede cambiar en modo edición del aula, con «Guardar Cambios»; en modo vista los botones no tienen efecto.
- Las opciones son valores fijos: 25, 50, 75 o 100 palabras por semana.
- Si la meta no se envía o es cero, el aula queda con el valor por defecto de 50.
- Terminar un curso no avanza la meta semanal: solo suman las palabras dominadas por SM‑2.
- Solo cuentan las palabras de los cursos asignados a esa aula (lecciones y cursos publicados).
- Una respuesta incorrecta en el repaso reinicia la repetición SM‑2 de esa palabra a cero.
- El contador de dominadas es acumulado histórico sobre los cursos del aula: no filtra por semana ni se reinicia cada lunes; al alcanzar la meta, la barra queda al 100% hasta que el docente la suba.
- La meta no dispara notificaciones, alertas ni asignaciones automáticas: es solo el denominador de la barra de progreso.
- El orden de cursos del alumno en el aula combina acceso y progreso: primero los cursos con acceso activo del alumno (comprados, gratuitos o autorizados), sin importar su progreso; dentro de cada grupo de acceso van los terminados (100%), luego los que están en progreso y al final los sin empezar; dentro de cada grupo se respeta el orden que el docente definió para esa aula.

## Dónde está implementado

| Capa | Archivo | Qué hace |
|---|---|---|
| Web | `WordtapStudio/src/features/classrooms/components/cohort-goal-selector.tsx` | Selector de meta (25/50/75/100) en el editor del aula |
| Web | `WordtapStudio/src/features/classrooms/hooks/use-cohort-form.ts` | Estado `weeklyGoal` del formulario (default 50) |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-creation-workspace.tsx` | Envía `weekly_goal_words` al crear y al actualizar el aula |
| API | `WordtapAPI/internal/domain/entities/classroom.go` | Columna `weekly_goal_words` (default 50) |
| API | `WordtapAPI/internal/application/features/classroom/commands/create_classroom.go` | Aplica la meta al crear (default 50 si viene ≤ 0) |
| API | `WordtapAPI/internal/application/features/classroom/commands/update_classroom.go` | Aplica la meta al actualizar solo si es mayor que 0 |
| API | `WordtapAPI/internal/infrastructure/repositories/mysql_classroom_diagnostics.go` | Calcula palabras dominadas y lecciones completadas por alumno |
| API | `WordtapAPI/internal/domain/entities/progress_stats.go` | Reglas SM‑2 de repetición e intervalos por palabra |
| API | `WordtapAPI/internal/interface/api/rest/routes/classroom/student_classroom_router.go` | Expone `weeklyGoalWords` y `studentProgress.weeklyGoal` al alumno |
| Móvil | `Wordtap/src/utils/course-progress-order.ts` | Buckets de progreso con grupo prioritario opcional (acceso/comprados primero) |
| Móvil | `Wordtap/src/modules/Classrooms/components/classroom-courses-tab.tsx` | Orden visible de cursos del aula: acceso, progreso y orden del docente |
| Móvil | `Wordtap/src/modules/Classrooms/ClassroomDetail.tsx` | Barra «X de Y dominadas» y porcentaje del detalle del aula |
| Móvil | `Wordtap/src/modules/Classrooms/Classrooms.tsx` | Meta y porcentaje en la tarjeta del aula |

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: documenta el funcionamiento vigente de la meta semanal, su relación con el SM‑2 y con el progreso por curso, verificado en código y contra datos reales de un aula. |
| 2026-12-11 | Actualizado: el orden de cursos del alumno prioriza los cursos con acceso activo (comprados) sobre el progreso, conservando el orden del docente dentro de cada grupo. |

## Anexo técnico

- Tablas y columnas: `classrooms.weekly_goal_words`; `user_vocabularies` (`repetition_number`, `interval_days`, `times_seen`, `times_correct`, `next_review_date`); `user_lesson_progresses` (`completed_at`, `progress_percent`) para el progreso por lección.
- Contrato de API: la creación/actualización de aulas acepta `weekly_goal_words` (entero); las respuestas del aula exponen `weeklyGoalWords`, y la vista de estudiante suma `studentProgress.weeklyGoal`.
- Sin variables de entorno involucradas. Mensajes de error: no se agregaron validaciones nuevas para este campo; un valor ≤ 0 se ignora en la actualización y cae al default en la creación.
