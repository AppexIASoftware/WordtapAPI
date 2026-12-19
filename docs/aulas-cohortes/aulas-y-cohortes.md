---
title: Aulas y cohortes
owner: TBD
sources:
  - internal/application/features/classroom/**
  - internal/interface/api/rest/routes/classroom/**
verified: TBD
status: draft
---

# Aulas y Cohortes (portal docente)

**Estado:** Vigente
**Para qué sirve:** Es el espacio donde el docente crea sus aulas virtuales, asigna cursos y lecciones, sigue el progreso de sus alumnos y configura las reglas pedagógicas de cada cohorte.

## Qué es, en simple

Cada aula es una cohorte privada con código de invitación. El docente define qué cursos y lecciones la componen y en qué orden los ve el alumno dentro de esa aula, fija una meta semanal de palabras dominadas y puede activar refuerzos automáticos de repaso. El alumno se une con el código y ve los cursos del aula en el orden definido por su docente, con sus cursos comprados primero y luego ordenados por su propio progreso.

Documentos detallados de reglas asociadas: [Meta pedagógica semanal y progreso en el aula](weekly-goal-and-progress.md), [Automatización de refuerzo SM‑2](auto-reinforce-sm2.md) y [Desafíos en el aula: vidas y reintentos](desafios-en-el-aula.md).

## Cómo funciona, paso a paso

1. El docente crea un aula desde «Aulas & Cohortes» y le asigna nombre, nivel y una primera selección de cursos publicados con sus lecciones.
2. En la pestaña **Configuración General & Cursos** define la identidad del aula, selecciona o quita cursos y lecciones, define el orden de los cursos en esa aula arrastrando las tarjetas asignadas, elige la meta pedagógica semanal y la automatización de refuerzo SM‑2 (opcional), y guarda con «Guardar Cambios».
3. El sistema genera el código de invitación del aula; los alumnos se inscriben con ese código y pasan a ver los cursos asignados en la app móvil.
4. En **Mapa de Progresión Pedagógica** el docente inspecciona la ruta real del alumno (lecciones, retos y minijuegos secuenciados) para los cursos y lecciones asignados.
5. En **Estudiantes**, el diagnóstico del aula muestra los términos críticos (fallos reales agrupados por término y curso) y la tabla de alumnos con filtros por plan y por rezago (<75% de precisión). Desde ahí se puede ir al detalle de cada alumno y generar una sesión de refuerzo manual sobre los términos críticos.
6. En **Minijuegos** el docente activa o desactiva los minijuegos standalone disponibles para el aula.
7. En **Historial de Avisos** quedan registrados los avisos enviados al aula.
8. La edición es por modo: en vista de solo lectura se usa «Habilitar Edición» para modificar; «Cancelar» restaura los valores anteriores sin guardar.

## Reglas de negocio

- Solo se pueden asignar cursos publicados y disponibles para el docente (de plataforma o propios), con al menos una lección seleccionada; los cursos pendientes se muestran pero no se pueden asignar ni llegan al alumno.
- El orden de los cursos es **propio de cada aula**: se guarda en la secuencia de cursos asignados del aula y no depende del orden global del catálogo. Dos aulas con los mismos cursos pueden mostrarlos en distinto orden.
- En la app del alumno, el orden del aula combina acceso y progreso: primero los cursos con acceso activo (comprados, gratuitos o autorizados); dentro de cada grupo de acceso van los terminados (100%), luego los que están en progreso y al final los sin empezar; dentro de cada grupo se respeta el orden definido por el docente para esa aula.
- El primer curso de la lista es el curso principal visible del aula en listados secundarios.
- La meta semanal acepta 25, 50, 75 o 100 palabras dominadas por alumno (default 50) y solo cambia en modo edición al guardar. Ver documento de meta semanal.
- La automatización SM‑2 viene desactivada por defecto; activa, programa refuerzos solo para alumnos con fallos o precisión menor al 75%. Ver documento de automatización.
- El refuerzo manual («Generar Sesión de Refuerzo») filtra por defecto a los alumnos con fallos; la programación personalizada solo agenda términos que cada alumno ya practicó y aún no domina.
- El diagnóstico de términos críticos se calcula con datos reales de los alumnos inscriptos en los cursos del aula (tasa de fallo SM‑2 por término), nunca con datos de ejemplo.
- Los cambios de configuración persisten en el servidor (MySQL) al guardar; cancelar la edición no guarda nada.

## Dónde está implementado

| Capa | Archivo | Qué hace |
|---|---|---|
| Web | `WordtapStudio/src/features/classrooms/views/` | Vistas del apartado (listado y detalle de aula) |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-creation-workspace.tsx` | Orquesta las pestañas del detalle y el guardado |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-course-selector.tsx` | Selección de cursos/lecciones y orden del aula |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-course-card.tsx` | Tarjeta de curso: selección, posición y arrastre |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-goal-selector.tsx` | Meta pedagógica semanal |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-auto-reinforce-card.tsx` | Automatización de refuerzo SM‑2 |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-curriculum-panel.tsx` | Mapa de progresión pedagógica del alumno |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-stumble-cards.tsx` | Diagnóstico de términos críticos del aula |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-student-table.tsx` | Tabla de alumnos con filtros |
| Web | `WordtapStudio/src/features/classrooms/components/cohort-games-tab.tsx` | Minijuegos activos del aula |
| Web | `WordtapStudio/src/features/classrooms/hooks/use-cohort-form.ts` | Estado del formulario: identidad, cursos, meta y automatización |
| API | `WordtapAPI/internal/application/features/classroom/commands/` | Crear y actualizar aulas con validaciones de propiedad y selección |
| API | `WordtapAPI/internal/infrastructure/repositories/classroom_courses.go` | Resuelve los cursos del aula respetando su orden propio |
| API | `WordtapAPI/internal/infrastructure/repositories/mysql_classroom_diagnostics.go` | Diagnóstico, progreso y métricas por alumno del aula |
| API | `WordtapAPI/internal/application/features/notificationdispatch/classroom_auto_reinforce_worker.go` | Worker de refuerzo automático cada 15 minutos |
| Móvil | `Wordtap/src/modules/Classrooms/` | Lista de aulas del alumno, detalle, cursos por progreso y desafíos |

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: documenta el apartado completo verificado funcionalmente (configuración, orden por aula, meta semanal, automatización, diagnóstico, refuerzo manual, minijuegos e historial), con verificación en código y datos reales. |
| 2026-12-11 | Actualizado: el orden de cursos del alumno prioriza los cursos con acceso activo (comprados) antes que el progreso; el detalle de Desafíos y vidas vive en [Desafíos en el aula: vidas y reintentos](desafios-en-el-aula.md). |

## Anexo técnico

- Persistencia: tabla `classrooms` (identidad, `assigned_courses` como secuencia CSV que define el orden, `assigned_lessons` como JSON, `weekly_goal_words`, columnas `auto_reinforce_*`), `classroom_enrollments` para los alumnos inscriptos.
- Contrato de API: crear/actualizar un aula acepta `name`, `level`, `course_ids` (en el orden deseado del aula), `lesson_ids`, `game_ids`, `weekly_goal_words` y `auto_reinforce_*`; las respuestas exponen `assignedCourses` en ese mismo orden, `weeklyGoalWords` y el objeto `autoReinforce`.
- La vista de estudiante recibe los cursos ya ordenados por el aula y aplica en el cliente móvil el orden por acceso (comprados/autorizados primero) y progreso dentro de cada grupo.
- Sin variables de entorno propias de este apartado.
