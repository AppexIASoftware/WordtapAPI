---
title: Content Vault
owner: TBD
sources:
  - internal/application/features/vault/**
  - internal/interface/api/rest/routes/vault/**
verified: TBD
status: draft
---

# Content Vault (portal docente)

**Estado:** Vigente
**Para qué sirve:** Es el banco de contenidos pedagógicos del docente: el catálogo oficial de Wordtap para reutilizar términos en sus cursos y su biblioteca privada para crear los propios.

## Qué es, en simple

El apartado tiene dos bancos. El **Banco Oficial Wordtap** es el catálogo certificado, de solo lectura para el docente. **Mi Biblioteca Privada** es su repositorio exclusivo: ahí crea, edita y elimina sus propios términos (vocabulario, oraciones, colocaciones, modismos, falsos amigos y pares mínimos) con nivel CEFR, para usarlos después en sus cursos y lecciones.

## Cómo funciona, paso a paso

1. El docente entra a «Content Vault» y elige el banco (Oficial o Privada); la pestaña activa queda en la URL y es compartible.
2. Puede buscar por término, IPA o traducción (búsqueda con debounce) y filtrar por tipo de contenido y nivel CEFR (A1–C1).
3. En el banco oficial solo explora tarjetas; no puede crear, editar ni eliminar ítems oficiales.
4. En su biblioteca privada usa «Nuevo Término Privado» para crear un término (o edita uno existente desde su tarjeta): define texto, traducción, tipo, nivel, categoría y campos lingüísticos según el tipo elegido. Puede crear una categoría nueva sin salir del modal.
5. Al guardar, el término queda en su biblioteca y disponible para construir cursos y lecciones.
6. Al eliminar, el sistema pide confirmación explícita en un modal que identifica el término; si la API falla, el error se muestra dentro del mismo modal y este no se cierra.

## Reglas de negocio

- El banco oficial es de solo lectura para el docente: crear, editar y eliminar solo operan sobre la biblioteca privada.
- Las mutaciones del docente apuntan siempre a su biblioteca privada, nunca al catálogo oficial.
- La búsqueda espera 250 ms tras dejar de escribir antes de consultar, y los filtros de tipo y CEFR se combinan con la búsqueda.
- La pestaña (oficial/privada) y la vista de creación/edición con el ítem elegido viven en la URL, así un enlace reproduce exactamente la misma vista.
- Eliminar un término privado exige confirmación en modal de validación; no hay borrado con un solo clic ni `window.confirm()`.
- Los estados de carga muestran skeleton con la misma silueta de la grilla; los estados vacíos son explícitos por banco y por búsqueda, sin datos de ejemplo.

## Dónde está implementado

| Capa | Archivo | Qué hace |
|---|---|---|
| Web | `WordtapStudio/src/features/vault/views/teacher-vault-view.tsx` | Vista docente: pestañas, filtros, búsqueda, grilla y editor |
| Web | `WordtapStudio/src/features/vault/components/item-card.tsx` | Tarjeta de término con acciones según permisos del banco |
| Web | `WordtapStudio/src/features/vault/components/new-item-modal.tsx` | Crear/editar término (composición del modal) |
| Web | `WordtapStudio/src/features/vault/hooks/use-vault-mutations.ts` | Mutaciones de creación, edición y borrado del banco activo |
| Web | `WordtapStudio/src/features/vault/hooks/use-vault-delete-confirm.ts` | Confirmación de borrado con error inline en el modal |
| Web | `WordtapStudio/src/features/vault/components/new-category-modal.tsx` | Alta rápida de categorías desde el editor |
| Web | `WordtapStudio/src/features/vault/components/skeleton.tsx` | Skeleton de carga de la grilla |
| API | `WordtapAPI/internal/interface/api/rest/routes/vault/` | Rutas de consulta del banco oficial, biblioteca privada y categorías |
| API | `WordtapAPI/internal/infrastructure/db/mysql/` (semillas de bóveda) | Datasets del catálogo oficial versionados como slices |

## Historial

| Fecha | Cambio |
|---|---|
| 2026-12-11 | Creado: documenta el apartado verificado funcionalmente en el portal docente (banco oficial de solo lectura, biblioteca privada editable, filtros, búsqueda, categorías y borrado con confirmación). |

## Anexo técnico

- Contrato de API: el banco oficial se consulta con `bank_type`, `cefr_level`, `q` y `limit`; la biblioteca privada usa el mismo conjunto de filtros acotada al docente autenticado. Las mutaciones (crear, actualizar, eliminar) escriben solo en el banco privado del docente.
- Tipos de contenido del filtro: `vocabulary`, `phrase`, `collocation`, `idioms`, `false_friend`, `minimal_pair`. Niveles CEFR: A1 a C1.
- Tablas involucradas: ítems del banco de contenido y categorías asociadas; los ítems oficiales se siembran desde datasets versionados y los privados pertenecen al docente creador.
