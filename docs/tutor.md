# Tutor de inglés: piloto por texto

## Objetivo y flujo

Wordtap envía el mensaje, un tema opcional y hasta seis intervenciones recientes a WordtapAPI. La API toma la identidad de la sesión, exige el rol de estudiante y obtiene el nivel declarado más un contexto pedagógico compacto del perfil (`first_name`, curso activo, últimas lecciones completadas, racha/precisión y palabras difíciles de SM-2). El proveedor configurado (Google Gemini por defecto, u OpenAI) recibe ese contexto para responder en inglés y aportar una corrección breve cuando corresponda. El nivel declarado no es una evaluación de dominio.

El adaptador nunca envía email, teléfono, identificadores internos de cuenta, tokens de sesión ni campos libres sin sanear; los metadatos de usuario van saneados y acotados en longitud. El texto libre puede incluir datos escritos por el alumno: no solicitar información personal y revisar la política de retención antes de habilitar el piloto. En OpenAI la petición usa `store: false`; esto no sustituye la revisión de las condiciones de tratamiento de datos del proveedor.

## Configuración

- `GEMINI_API_KEY`: secreto exclusivo del servidor (prioritario por defecto). Sin ninguna clave válida, la API sigue arrancando y el tutor responde `503`.
- `TUTOR_GEMINI_MODEL`: opcional. Por defecto, `gemini-3.5-flash-lite`.
- `TUTOR_PROVIDER`: opcional (`gemini` u `openai`). Si se omite, usa `GEMINI_API_KEY` si está definida y en caso contrario `OPENAI_API_KEY`.
- `OPENAI_API_KEY` y `TUTOR_OPENAI_MODEL` (por defecto `gpt-4.1-mini`): respaldo o alternativa cuando `TUTOR_PROVIDER=openai`.
- `ELEVENLABS_API_KEY`: opcional. Activa la síntesis MP3 con ElevenLabs (`POST /api/v1/tutor/speech`). Si falta o falla, el endpoint responde `503` y la app móvil hace fallback automático al TTS nativo del dispositivo.
- `TUTOR_ELEVENLABS_MODEL` (`eleven_flash_v2_5`), `TUTOR_ELEVENLABS_VOICE_ID` (`JBFqnCBsd6RMkjVDRZzb`), `TUTOR_ELEVENLABS_SPANISH_VOICE_ID` y `TUTOR_AUDIO_CACHE_DIR` (`storage/tutor_audio_cache`): modelo/voces y carpeta de caché MP3 en disco (LRU en memoria + disco por 30 días, máx. 200 MB y deduplicación `singleflight`).

Reiniciar el proceso de Go al cambiar la configuración. En desarrollo, desde WordtapAPI: `go run cmd/main.go`.

## Contrato HTTP

```bash
curl -X POST http://localhost:8080/api/v1/tutor/welcome \
  -H 'Authorization: Bearer <student-token>' \
  -H 'Content-Type: application/json' \
  -d '{"topic":"Travel"}'
```

```json
{"success":true,"data":{"message":"Hi! Ready to talk about Travel? Where are you going?","correction":"","response_lang":"en"}}
```

`POST /api/v1/tutor/welcome` inicia por defecto en español (`"es"`) y cachea el saludo por `(nivel, tema)` durante 24h (LRU, máx. 128 entradas) con deduplicación en vuelo (`singleflight`), consumiendo cupo solo en cache miss.

```bash
curl -X POST http://localhost:8080/api/v1/tutor/turns \
  -H 'Authorization: Bearer <student-token>' \
  -H 'Content-Type: application/json' \
  -d '{"topic":"Travel","message":"I travel Paris.","history":[{"role":"assistant","text":"Tell me about your trip."}]}'
```

```json
{"success":true,"data":{"message":"Where are you travelling?","correction":"Usa ‘to’ antes de un destino: I travel to Paris.","response_lang":"en"}}
```

`response_lang` devuelve `"es"` por defecto en bienvenida o cuando el alumno se expresa/pregunta en español, y `"en"` cuando practica en inglés (o mezcla palabras dentro de práctica en inglés). El prompt restringe al instructor exclusivamente a enseñanza y práctica de inglés, rechazando con cortesía peticiones fuera de dominio. El campo opcional `summary` (entrada) / `session_memory` (salida, máx. 280 caracteres) compacta el hilo cuando la sesión supera seis intervenciones; `/welcome` comparte caché global (`24h` LRU, máx. 128 entradas) y los turnos iniciales sin historial se cachean por alumno + progreso cuando incluyen contexto personalizado. Límites: 100 caracteres de tema, 800 por mensaje, seis intervenciones previas (o cuatro cuando incluye `summary`), 16 KiB de petición y 360 tokens de salida. Las únicas etiquetas de historial son `user` y `assistant`, y ambas se tratan como contexto no confiable.

`POST /api/v1/tutor/speech` sintetiza hasta 800 caracteres (`{"text":"...","lang":"en"|"es","voice_id":"<opcional>"}`) en `audio/mpeg` (`mp3_22050_32`), cacheado por hash SHA-256 (`X-Tutor-Audio-Cache: hit|miss`, versión `X-Tutor-Audio-Scope`); solo los cache miss consumen cupo diario de síntesis (`40`/alumno, `400`/proceso UTC). `GET /api/v1/tutor/voices` devuelve las voces ElevenLabs curadas permitidas y si la síntesis cloud está activa.

`POST /api/v1/tutor/improvements` guarda una corrección `"Una mejora"` (`{"target_text":"...","correction":"...","topic":"..."}`) como frase `draft` del alumno en `content_bank_items` y programa su repaso inicial difícil en `user_vocabularies` (SM-2, sin afectar el catálogo público).

## Errores, consumo e idempotencia

- `400`: petición inválida. `401`: sin sesión. `403`: rol no permitido.
- `429`: cupo diario agotado. Límite del piloto: 20 intentos por alumno y 200 por proceso; reinicia a medianoche UTC o al reiniciar el proceso. No es un cupo distribuido ni sobreviven sus contadores a un reinicio. Antes de escalar, agregar un presupuesto compartido y un límite en el proveedor.
- `503`: tutor deshabilitado o no disponible. No se devuelven detalles del proveedor. Los intentos enviados al proveedor cuentan aun si fallan; no hay reintentos automáticos ni garantía de idempotencia.

## Persistencia

Sin migraciones: solo se lee el nivel existente del perfil. El servidor no guarda conversaciones ni grabaciones del estudiante; únicamente cachea audios sintetizados del tutor por hash SHA-256 en `TUTOR_AUDIO_CACHE_DIR` (TTL 30 días, máx. 200 MB).
