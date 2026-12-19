---
title: Minijuegos docentes
owner: TBD
sources:
  - internal/application/features/gamification/**
  - internal/infrastructure/repositories/teacher_game_repository.go
verified: TBD
status: draft
---

# Minijuegos (portal docente)

**Estado:** Vigente
**Para qué sirve:** Es el motor donde el docente crea sus actividades lúdicas personalizadas, las publica para sus aulas o las vincula dentro de lecciones, las ordena como se verán en la app y gestiona su ciclo de vida (activar, archivar, restaurar o eliminar).

Documento detallado de reglas de completado, XP y archivos: [Completado, XP y archivados en juegos](completado-xp-y-archivados.md).

## Qué es, en simple

Cada actividad del docente es un minijuego construido sobre un arquetipo base (emparejar, memoria, sopa de letras, etc.) con vocabulario propio o derivado de sus cursos y de la bóveda. Hay dos destinos posibles: publicarla como desafío standalone visible en la pestaña Desafíos del aula asignada, o dejarla solo para vincularla dentro de lecciones específicas desde el editor de curso. El docente las crea, las prueba en un simulador sin guardar, las ordena y las archiva o restaura desde aquí.

## Cómo funciona, paso a paso

1. En Minijuegos, el encabezado muestra los contadores de creadas, para el aula y solo en lecciones, y el docente ve sus actividades separadas en dos secciones: **Para el aula (Desafíos en la app)** y **Solo en lecciones**.
2. Con **«+ Nueva Actividad»** (o «Crear Primera Actividad» en el estado vacío) abre el editor: elige el arquetipo base, completa los datos pedagógicos (título, nivel CEFR, tiempo límite, errores permitidos/vidas, XP de recompensa, cantidad de palabras, categoría), define la fuente de vocabulario y, si la publica como standalone, la audiencia (todos los alumnos, cursos elegidos o aulas elegidas).
3. Durante la creación ve una **vista previa en vivo** a la derecha y puede abrir el **Sandbox** para jugar la actividad antes de guardar; el sandbox no persiste ningún progreso.
4. Al guardar, la actividad aparece en la sección que corresponde a su destino. Las standalone publicadas llegan a la pestaña Desafíos de las aulas/cursos de su audiencia; las de solo lección esperan ser vinculadas desde el editor de curso.
5. Con **«Ordenar en la app»** (solo sobre las actividades activas) puede arrastrar los juegos standalone dentro de su grupo de nivel pago para definir el orden en que se muestran en Desafíos; al guardar, un modal de confirmación resume el cambio. Los juegos de solo lección no aparecen en este modo: su orden se define dentro de cada lección, en el editor de curso.
6. Cada tarjeta permite **Probar Sandbox**, **Editar** (vuelve al editor con los datos cargados) y la acción de baja: **Archivar** si el juego tiene vínculos a lecciones o progreso de alumnos (el ícono ya nace como archivo en ese caso), o **Eliminar** permanentemente si no tiene ninguno. El modal explica el porqué en ambos casos.
7. Con el toggle **Mostrar: Activos / Archivados** (con su contador) se alterna entre las actividades vigentes y las archivadas. En Archivados, cada tarjeta ofrece **Restaurar** (con modal de confirmación previo), Editar, Probar y el borrado permanente como segundo paso.
8. Cuando un alumno termina un juego, su estado queda registrado por juego (estrellas, XP de la última partida y veces completado) y se refleja en las tarjetas de la app; si el juego luego se archiva, solo lo siguen viendo los alumnos que ya lo completaron. Ver documento detallado.

## Reglas de negocio

- El docente gestiona únicamente sus propias actividades; las globales de plataforma se administran desde la vista de [administración](admin.md).
- Una actividad tiene exactamente un destino principal: standalone publicada para Desafíos, o solo en lecciones. El orden de catálogo solo aplica a las standalone; el orden dentro de una lección se define al vincularla en el editor de curso.
- Los contadores del encabezado cuentan solo actividades activas por destino; el total de creadas incluye archivadas.
- El toggle Catálogo/Ordenar solo está disponible sobre las actividades activas; en Archivados siempre se muestra la grilla.
- La posición numérica de cada tarjeta en la grilla refleja su lugar dentro de su grupo (destino + nivel de acceso) en el orden de la app.
- Archivar nunca borra: conserva vínculos a lecciones, historial de completados y XP guardado. Restaurar exige confirmación y devuelve la actividad a Activos con todo intacto.
- Eliminar de forma permanente solo es posible sobre juegos ya archivados o sin vínculos ni progreso; nada con historial de alumnos desaparece de un solo paso.
- El Sandbox es solo simulación: jugar ahí no guarda progreso, puntos ni estrellas.
- El XP que muestra la tarjeta es la recompensa configurada de la actividad; los puntos reales al ganar se calculan desde ese valor según las estrellas obtenidas (ver documento detallado).

## Dónde está implementado

| Capa | Archivo | Qué hace |
|---|---|---|
| Web | `WordtapStudio/src/features/games/views/gamification-view.tsx` | Vista docente: secciones por destino, toggle Activos/Archivados, modos Catálogo/Ordenar y modales |
| Web | `WordtapStudio/src/features/games/components/gamification-header.tsx` | Encabezado con contadores y botón de nueva actividad |
| Web | `WordtapStudio/src/features/games/components/gamification-custom-card.tsx` | Tarjeta del docente: sandbox, estado, restaurar, editar, archivar/eliminar |
| Web | `WordtapStudio/src/features/games/components/game-creation-workspace.tsx` | Editor de actividad por pasos con vista previa en vivo |
| Web | `WordtapStudio/src/features/games/hooks/use-game-form.ts` | Estado y validaciones del formulario de creación/edición |
| Web | `WordtapStudio/src/features/games/components/game-sandbox-modal.tsx` | Simulador jugable sin persistencia |
| Web | `WordtapStudio/src/features/games/components/order-list.tsx` | Reordenamiento por arrastre solo de juegos standalone |
| Web | `WordtapStudio/src/features/games/components/delete-game-modal.tsx` y `confirm-remove-modal.tsx` | Confirmaciones de archivar/eliminar con el motivo explicado según vínculos y progreso |
| Web | `WordtapStudio/src/features/courses/components/builder/lesson-games-tab.tsx` | Vinculación y orden de juegos dentro de cada lección (editor de curso) |
| API | `WordtapAPI/internal/application/features/gamification/commands/` | Crear, actualizar (incluye `is_active`), reordenar y eliminar/archivar actividades |
| API | `WordtapAPI/internal/infrastructure/repositories/teacher_game_repository.go` | Persistencia, orden por destino/nivel y conteos de uso y completados |
| Móvil | `Wordtap/src/modules/Games/GamesRoute.tsx` | Catálogo global de plataforma con estado completado restaurado |
| Móvil | `Wordtap/src/modules/Classrooms/components/teacher-activities.tsx` | Desafíos del aula con la misma tarjeta compartida |
| Móvil | `Wordtap/src/components/ui/GameChallengeCard.tsx` | Componente compartido de tarjeta de juego para ambos listados |

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: documenta el apartado completo del docente verificado funcionalmente (creación con sandbox, publicación standalone o de lección, ordenamiento, ciclo de vida archivar/restaurar/eliminar y estados en la app). |

## Anexo técnico

- Persistencia: tabla `teacher_games` (arquetipo, reglas, `reward_xp`, `is_published_standalone`, audiencia, `sort_order` por destino+nivel, `is_active` como estado archivado) y `lesson_games` (vínculo lección↔juego con su propio `sort_order`).
- Contrato de API: el catálogo para el alumno expone por juego `completed`, `completed_stars`, `has_progress` y `completions_count` cuando aplica; el reordenamiento docente envía solo los standalone con su nueva posición por grupo.
- Sin variables de entorno propias de este apartado.
