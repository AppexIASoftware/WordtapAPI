# WordtapAPI

Servicio backend de API REST para la plataforma móvil de aprendizaje de idiomas **WordTap**.

[Swagger y OpenAPI](#documentación-de-la-api) · [Documentación técnica](docs/index.md) · [Entorno local](docs/operations/local-setup.md)

## Descripción general

WordtapAPI gestiona usuarios, progreso de aprendizaje, sesiones de minijuegos interactivos, notificaciones y procesamiento de pagos o suscripciones. Está desarrollado bajo los principios de **Clean Architecture** (Arquitectura Limpia) y el patrón **CQRS (Command Query Responsibility Segregation)** en Go, utilizando **Echo v5** para el enrutamiento HTTP y **GORM** para la persistencia en MySQL.

## Documentación de la API

Una vez iniciada la API, use estas direcciones. Los ejemplos suponen `PORT=8080`; si usa otro puerto o entorno, cambie la URL base.

| Recurso | URL local | Para qué sirve |
|---|---|---|
| Swagger UI | [http://localhost:8080/swagger](http://localhost:8080/swagger) | Explorar y probar operaciones por dominio. |
| OpenAPI en JSON | [http://localhost:8080/swagger/doc.json](http://localhost:8080/swagger/doc.json) | Consultar o importar la especificación. |
| Estado del servicio | [http://localhost:8080/api/v1/health](http://localhost:8080/api/v1/health) | Comprobar que la API responde y que MySQL está accesible. |

Las rutas funcionales usan el prefijo `/api/v1`. En Swagger, abra una operación para consultar su método, parámetros, cuerpo de entrada y respuestas. Para probar una ruta protegida, use **Authorize** con el **token de acceso** de una sesión de Wordtap, sin anteponer `Bearer`. La cuenta también debe tener el rol o permiso que exige la operación. Para una primera prueba sin sesión, ejecute `GET /health` desde Swagger.

![Swagger UI de WordtapAPI con las operaciones agrupadas por dominio, el selector de servidor y el botón Authorize](docs/assets/swagger-ui.png)

Swagger se genera desde anotaciones en comentarios Go (`@Router`, `@Summary`, `@Security`) sobre los [handlers de cada dominio](internal/interface/api/rest/routes/). Después de modificar una anotación, ejecute `go generate ./internal/interface/api/rest/routes/docs` desde la raíz del repositorio. El comando actualiza la especificación embebida `openapi.gen.json`; la configuración global está en `openapi.config.json`. Consulte la [guía de contratos HTTP](docs/api/contratos-api.md) para verificar el resultado y el [índice técnico](docs/index.md) para la arquitectura y las reglas de negocio.

---

## Arquitectura y estructura del proyecto

El código fuente está organizado en cuatro capas desacopladas:

```text
WordtapAPI/
├── cmd/
│   └── main.go                                  # Punto de entrada de la aplicación
├── internal/
│   ├── domain/                                  # Modelos de negocio puros y contratos
│   │   ├── entities/                            # Entidades del dominio
│   │   └── repositories/                        # Interfaces abstractas de repositorios
│   │
│   ├── application/                             # Casos de uso del negocio (CQRS)
│   │   └── features/
│   │       ├── user/                            # Dominio de usuario (comandos y consultas)
│   │       ├── course/                          # Creación, precios y catálogo de cursos
│   │       ├── lesson/                          # Lecciones y progreso de vocabulario
│   │       ├── teacher_application/             # Postulaciones docentes y moderación
│   │       └── platform_setting/                # Configuraciones institucionales globales
│   │
│   ├── infrastructure/                          # Adaptadores secundarios y persistencia
│   │   ├── db/mysql/                            # Conexión GORM y configuración de pool
│   │   └── repositories/                        # Implementaciones concretas de repositorios (MySQL)
│   │
│   └── interface/                               # Adaptadores primarios (HTTP REST)
│       └── api/
│           └── rest/
│               ├── middlewares/                 # Autenticación, registro, recuperación y CORS
│               ├── routes/                      # Controladores agrupados por característica
│               └── server.go                    # Configuración del servidor Echo
├── .env.example
├── .gitignore
├── go.mod
└── go.sum
```

---

## Tecnologías utilizadas

- **Lenguaje:** Go (1.25+)
- **Framework HTTP:** Echo v5 (`github.com/labstack/echo/v5`)
- **ORM / Acceso a datos:** GORM (`gorm.io/gorm`)
- **Driver de base de datos:** MySQL Driver (`gorm.io/driver/mysql`)
- **Gestión de entorno:** Godotenv (`github.com/joho/godotenv`)

---

## Puesta en marcha

### Requisitos previos

- Go `1.25` o superior instalado.
- Instancia de MySQL `8.0+` ejecutándose localmente o en la nube.

### Configuración del entorno

Crear un archivo `.env` en la raíz del proyecto basándose en `.env.example`:

```env
# Servidor HTTP
PORT=8080

# Base de datos MySQL
DB_HOST=127.0.0.1
DB_PORT=3306
DB_USER=usuario
DB_PASSWORD=password
DB_NAME=wordtap_db

# Control de migraciones y datos iniciales (opcional)
AUTO_MIGRATE=true
AUTO_SEED=true
```

Las tablas, incluida `teacher_games`, deben existir y estar actualizadas antes de usar la API. La migración de arranque se ejecuta únicamente cuando `AUTO_MIGRATE=true`; crear el repositorio de juegos no modifica el esquema ni verifica su compatibilidad. Si se desactiva, el esquema debe prepararse de antemano. No hay un procedimiento independiente de migración documentado en este repositorio: el flujo de arranque también ejecuta backfills que modifican datos. No habilites migraciones o semillas sobre una base real sin revisar sus efectos y contar con autorización.

### Ejecución de la API

1. **Instalar y sincronizar dependencias:**
   ```bash
   go mod tidy
   ```

2. **Ejecutar en modo desarrollo:**
   ```bash
   go run cmd/main.go
   ```

3. **Compilar binario ejecutable:**
   ```bash
   go build -o tmp/main.exe cmd/main.go
   ./tmp/main.exe
   ```

---

## Diagnóstico y estado del servicio

- **Endpoint de verificación de salud:**
  ```http
  GET /api/v1/health
  ```
  Retorna el estado operativo del servidor, la verificación de conexión activa con la base de datos MySQL y el tiempo de respuesta (ping) en milisegundos.

- **Postulaciones Docentes:**
  ```http
  POST /api/v1/teacher-applications             # Postulación de docente autenticado
  GET  /api/v1/teacher-applications/my-status   # Consulta de estado del postulante
  GET  /api/v1/admin/teacher-applications       # Lista de postulantes (Admin/Mod)
  POST /api/v1/admin/teacher-applications/:id/approve # Aprobación y ascenso de rol a instructor
  POST /api/v1/admin/teacher-applications/:id/reject  # Rechazo con motivo
  ```

- **Configuraciones de Plataforma:**
  ```http
  GET /api/v1/public-settings                   # Contacto y datos institucionales públicos
  GET /api/v1/admin/settings                    # Lista de configuraciones clave-valor
  PUT /api/v1/admin/settings                    # Modificación de configuración institucional
  ```
