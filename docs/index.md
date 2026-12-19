---
title: Documentación técnica de WordtapAPI
owner: TBD
sources: []
verified: a105256
status: current
---

# Documentación técnica de WordtapAPI

Para conocer los límites del backend, empiece por el [contexto](architecture/c4-context.md) y los [contenedores](architecture/c4-containers.md). Para iniciar el servicio, siga la [guía de entorno local](operations/local-setup.md). La [referencia de contratos](api/contratos-api.md) indica cómo abrir Swagger.

## Dominios

| Sección | Documento | Qué explica |
|---|---|---|
| Aulas | [Aulas y cohortes](aulas-cohortes/aulas-y-cohortes.md) | Gestión docente, asignación de cursos y progreso. |
| Aulas | [Meta pedagógica semanal](aulas-cohortes/weekly-goal-and-progress.md) | Configuración de metas y cálculo de progreso. |
| Aulas | [Refuerzo SM-2](aulas-cohortes/auto-reinforce-sm2.md) | Configuración y ejecución programada del refuerzo. |
| Aulas | [Desafíos: vidas y reintentos](aulas-cohortes/desafios-en-el-aula.md) | Exenciones de vidas y reglas de reintento. |
| Content Vault | [Catálogo y biblioteca docente](content-vault/content-vault.md) | Banco oficial, biblioteca privada y categorías. |
| Minijuegos | [Autoría docente](minijuegos/docente.md) | Edición, orden y archivo de actividades docentes. |
| Minijuegos | [Administración](minijuegos/admin.md) | Administración del catálogo global y archivo de juegos vinculados. |
| Minijuegos | [Completado, XP y archivo](minijuegos/completado-xp-y-archivados.md) | Registro de victorias y disponibilidad de juegos archivados. |
| Cursos | [Revisión de cambios publicados](cursos/cambios-publicados-revision.md) | Revisión de cambios sin despublicar el curso vigente. |
| Tutor | [Tutor de inglés](tutor/tutor.md) | Integración del tutor desde la API. |
| Notificaciones | [Buzón del usuario](notificaciones/buzon.md) | Lecturas, estado y operaciones del buzón. |
| Notificaciones | [Preferencias](notificaciones/preferencias.md) | El contrato de preferencias de notificación. |
| Cursos | [Acceso al contenido](cursos/acceso-al-contenido.md) | Reglas de acceso a cursos y lecciones. |
| Acceso | [Sesión, roles y autorización](auth/sesion-y-autorizacion.md) | Ingreso, renovación, revocación y guardas de acceso. |
| Facturación | [Compras, suscripciones y accesos](billing/compras-y-suscripciones.md) | Checkout, confirmación, capturas y eventos del proveedor. |
| Legal | [Documentos y consentimiento](legal/documentos-y-consentimiento.md) | Publicación, versiones vigentes y aceptación por usuario. |

## Arquitectura y operación

| Documento | Qué explica |
|---|---|
| [Contexto C4](architecture/c4-context.md) | Clientes, backend, persistencia e integraciones. |
| [Contenedores C4](architecture/c4-containers.md) | Proceso Go, capas internas y worker. |
| [Modelo de datos](architecture/data-model.md) | Entidades seleccionadas y restricciones. |
| [Requisitos no funcionales](architecture/nfr.md) | Controles de entrada, persistencia y calidad comprobados en código. |
| [ADR 0001](adr/0001-documentacion-por-dominio.md) | Organización de guías y fuente del contrato HTTP. |
| [Contratos HTTP](api/contratos-api.md) | Rutas de Swagger y fuente de la especificación. |
| [Entorno local y comprobaciones](operations/local-setup.md) | Arranque, compilación y verificación. |
| [Configuración](operations/config.md) | Variables de arranque, persistencia e integraciones. |
| [Despliegue y reversión](operations/deploy-and-rollback.md) | Chequeo de salud, migración y compatibilidad al revertir. |
| [Clasificación de datos](security/data-classification.md) | Activos protegidos y controles del backend. |
| [Modelo de amenazas](security/threat-model.md) | Riesgos y controles observables en el backend. |
| [Glosario](glossary.md) | Términos de dominio y operación. |
