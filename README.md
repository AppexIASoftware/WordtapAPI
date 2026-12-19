# WordtapAPI

Servicio backend de API REST para la plataforma móvil de aprendizaje de idiomas **WordTap**.

**[Documentación técnica](docs/index.md)** · **[Entorno local](docs/operations/local-setup.md)** · **[Contratos de API](docs/api/contratos-api.md)**

## Descripción general

WordtapAPI gestiona usuarios, progreso de aprendizaje, sesiones de minijuegos interactivos, notificaciones y procesamiento de pagos o suscripciones. Está desarrollado bajo los principios de **Clean Architecture** (Arquitectura Limpia) y el patrón **CQRS (Command Query Responsibility Segregation)** en Go, utilizando **Echo v5** para el enrutamiento HTTP y **GORM** para la persistencia en MySQL.

## 🔧 Configuración del entorno

Para iniciar la API, copie `.env.example` a `.env` en la raíz del proyecto y ajuste los valores según su entorno.

El archivo `.env.example` contiene las variables necesarias para el correcto funcionamiento de la API en producción. No incluya valores reales de credenciales ni claves secretas en Git.

## Tecnologías utilizadas

- Go 1.23
- Echo v5
- GORM MySQL
- Swagger UI

## Documentación de la API

Una vez iniciada la API, use estas direcciones. Los ejemplos suponen `PORT=8080`; si usa otro puerto o entorno, cambie la URL base.

| Recurso | URL local | Para qué sirve |
|---|---|---|
| Swagger UI | [http://localhost:8080/swagger](http://localhost:8080/swagger) | Explorar y probar operaciones por dominio. |
| OpenAPI en JSON | [http://localhost:8080/swagger/doc.json](http://localhost:8080/swagger/doc.json) | Consumo de la documentación máquina-readable. |

## Puesta en marcha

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