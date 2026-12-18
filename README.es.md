<h1 align="center">Errandry</h1>

<p align="center"><b>Dale a tu agente un recado, no tus llaves.</b></p>

<p align="center">
Un protocolo abierto y una herramienta pequeña para entregar a un agente de IA una parte acotada de tu autoridad:<br>
esta carpeta, durante dos horas, un billete por menos de 50.000 wones. Firmado por ti. Comprobado en cada acción.
</p>

<p align="center">
<a href="README.md">English</a> | <a href="README.ko.md">한국어</a> | <a href="README.zh-CN.md">简体中文</a> | <b>Español</b> | <a href="README.ja.md">日本語</a>
</p>

<p align="center">
<a href="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml"><img src="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
<img src="https://img.shields.io/badge/spec-0.1%20experimental-orange" alt="spec 0.1 experimental">
<img src="https://img.shields.io/badge/conformance-110%20vectors%2C%202%20implementations-brightgreen" alt="110 vectors, 2 implementations">
<a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0"></a>
</p>

<p align="center"><img src="docs/assets/demo.gif" alt="Un agente guionizado lee la carpeta que se le dio, se le niega todo lo demás y luego compra exactamente un billete de tren dentro del límite que firmó el propietario" width="900"></p>

## El problema

Le pides a un asistente que compre un billete de tren. Hoy, para hacerlo, inicia sesión como si fueras tú.
Desde ese momento puede hacer todo lo que permite tu contraseña, durante el tiempo que quiera, y el
servicio del otro lado no lo distingue de ti.

Los servicios se han dado cuenta. En 2026, un tribunal de apelaciones de Estados Unidos escribió que en el centro de un pleito entre Amazon
y una empresa de IA estaba "la decisión de Perplexity de no usar una cadena user-agent"
([sentencia](https://cdn.ca9.uscourts.gov/datastore/opinions/2026/08/04/26-1444.pdf)). Una aerolínea
reescribió su contrato de transporte para prohibir los agentes de IA "con independencia de que el Pasajero
u otra persona supervise o apruebe sus acciones"
([noticia](https://onemileatatime.com/news/united-airlines-bans-ai-agents-protect-customers/)).
En Corea, en pocas semanas, Naver, Coupang, Korail, Musinsa y las tres operadoras móviles dejaron fuera
a una misma aplicación asistente. Las operadoras dieron el motivo: es difícil confirmar "si se trata del
cliente y si se delegó la autoridad"
([noticia, en coreano; traducción nuestra](https://www.ddaily.co.kr/page/view/2026120411371998928)).

Así que un agente entra de una de dos maneras: se hace pasar por ti, o lo bloquean. Lo primero es
inseguro para ti y opaco para el servicio. Lo segundo desperdicia aquello para lo que sirven los agentes.

Falta algo muy corriente, que la gente hace todos los días: **mandar a alguien a un recado.** Ve allí,
haz esto, no gastes más de tanto, vuelve antes de las seis. Con una nota de una persona que responde por
ello, y que el tendero puede comprobar.

## Qué es Errandry

**Una concesión (grant).** Tú firmas lo que un agente puede hacer, dónde, cuánto y hasta cuándo. El agente
no puede ampliarla ni prolongarla.

**Un ejecutor (enforcer).** Quien custodia un recurso (una carpeta de tu Mac, una cuenta en una tienda)
contrasta cada operación con la concesión, con hechos que calcula él mismo y contadores que él mismo lleva. Nunca le pregunta al
modelo si algo está bien.

**Un recibo (receipt).** El ejecutor firma y encadena su decisión sobre cada petición de tu agente, de
modo que puedes ver qué hizo y qué se le negó.

Funciona con los agentes que la gente ya usa. Cualquiera puede construir un agente y nadie tiene que
registrarlo en ningún sitio. La clave de un agente solo demuestra que vuelve a pedir la misma clave.
Todo lo que puede hacer procede de una concesión.

## Pruébalo en 60 segundos

Sin cuenta, sin clave de API, sin modelo. Necesitas [Go](https://go.dev/dl/) 1.25 o posterior, en macOS o Linux.

```sh
go run github.com/LHANTAEK/errandry/cmd/errandry@latest demo
```

Eso ejecuta en tu máquina la grabación de arriba: el ejecutor local y un servicio de reservas de prueba en
127.0.0.1. Cada resultado en pantalla es una decisión que tomaron ellos. No hay nada simulado.

## Úsalo con tu agente

```sh
go install github.com/LHANTAEK/errandry/cmd/errandry@latest   # lo deja en $(go env GOPATH)/bin

errandry init                                      # tu clave y un estado vacío
errandry install claude-code                       # o bien: codex, gemini, hermes, opencode, goose
claude mcp add --scope user errandry -- errandry mcp --agent claude-code
```

Ahora el agente tiene las herramientas de Errandry y ninguna concesión. Dale un recado:

```sh
errandry allow claude-code read ~/Documents/meetings --for 2h
```

```text
claude-code may now, for 2h 0m:
  - list, read in ~/Documents/meetings; no dotfiles
grant g_KjOWbqgS   stop it with: errandry revoke g_KjOWbqgS
```

Cuando el agente intenta ir más allá, la negativa dice exactamente qué haría falta:

```text
no_permission
The owner can allow it with: errandry allow claude-code read ~/Documents/private --for 2h
```

| Quieres | Escribes |
|---|---|
| Que cree archivos en una carpeta | `errandry allow claude-code write ~/notes` |
| Que además reemplace archivos sin preguntarte, 5 veces como máximo | `errandry allow claude-code write ~/notes --overwrite 5` |
| Los eventos de hoy, desde una carpeta de archivos `.ics` | `errandry calendar-source ~/calendars` y después `errandry allow claude-code calendar today` |
| Aprobar un reemplazo o un borrado que está esperando | `errandry approve` |
| Ver qué puede hacer cada agente | `errandry status` |
| Pararlo todo ya | `errandry revoke --all` |
| Ver qué ha pasado | `errandry log` |

Una concesión dura 8 horas salvo que digas otra cosa. Los archivos que empiezan por punto quedan fuera
salvo que indiques `--hidden`. En una concesión de escritura, crear un archivo es inmediato. Reemplazar o borrar uno te espera a ti: el
agente recibe `approval_required`, y `errandry approve` te muestra la operación exacta, con el contenido
nuevo, antes de que digas que sí a esa única operación.

> **Lee esto antes de confiar en él.** En un portátil corriente, un programa que se ejecuta con tu usuario
> puede llegar a tus archivos sin pasar por Errandry, y puede leer los archivos de claves del propio
> Errandry. Un agente con una shell sin restricciones es un programa así. Errandry no lo oculta:
> `errandry status` informa del nivel de protección, y en la 0.1 ese nivel es GUARDED para toda ruta
> local, no más. Consulta [niveles de protección](docs/protection-tiers.md).

## Cómo funciona

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architecture-dark.svg">
  <img src="docs/assets/architecture-light.svg" alt="El propietario firma una concesión, el agente firma cada invocación, el ejecutor decide y firma un recibo. El núcleo es fijo; los enlaces y los perfiles están abiertos." width="900">
</picture>

Tres preguntas, tres claves. **¿Qué se confió?** Lo responde la firma del propietario en la concesión.
**¿Quién lo pide?** La firma del agente en cada invocación. **¿Puede ejecutarse esto, ahora?** La decisión
del ejecutor, que queda firmada en un recibo.

La frase "un asiento de KTX a Busan hoy, ni un won por encima de 49.999" se convierte en este permiso
dentro de una concesión:

```json
{
  "id": "buy",
  "resource": "rail:tickets",
  "actions": ["rail.purchase"],
  "constraints": {
    "train_type":     {"op": "in",  "value": ["KTX"]},
    "to":             {"op": "eq",  "value": "BUSAN"},
    "seats":          {"op": "max", "value": 1},
    "total_krw":      {"op": "max", "value": 49999},
    "departure_date": {"op": "eq",  "value": "2026-12-19"}
  },
  "allowances": ["tickets", "spend"]
}
```

Los nombres de la izquierda no son lo que el agente afirma. Son **hechos que el servicio calcula por sí
mismo**, a partir de una oferta que él emitió y que no puede cambiar. `tickets` y `spend` son contadores
que lleva el servicio: una compra, 49.999 wones en total. Por eso un límite significa lo mismo para quien
lo escribió y para el servicio que lo aplica.

El núcleo es pequeño a propósito: cinco objetos firmados y un procedimiento de decisión de doce pasos
ordenados. Es la base, y no se mueve. En las pruebas, doce peticiones compiten por un mismo billete y
gana una. Una revocación se ve en la petición siguiente. Enviar otra vez la misma operación devuelve el
resultado registrado en lugar de comprar dos veces. Todo lo demás queda abierto por encima: un tipo nuevo
de recurso es un perfil nuevo, un transporte nuevo es un enlace nuevo, y ninguno cambia el núcleo.

## Para servicios

Un agente que actúa en la cuenta de tu usuario envía una petición normal con una cabecera más. Nunca
tiene una contraseña ni una sesión.

```http
POST /purchase HTTP/1.1
Errandry-Invocation: eyJhbGciOiJFUzI1NiIsImtpZCI6...

{"offer_id":"of_0001","seats":1}
```

Tu usuario registró una vez una clave pública en su cuenta. La cabecera es la firma del agente sobre
exactamente este método, esta URL y este cuerpo, bajo una concesión firmada con esa clave. Decides tú.
Conservas el derecho a rechazar a cualquier agente por cualquier motivo, y obtienes un registro firmado
de lo que permitiste.

- [`rail/`](rail): un servicio de reservas de prueba en Go (en memoria, con un sustituto del inicio de sesión) y sus pruebas de escenario
- [`verifier-node/`](verifier-node): el mismo motor de decisión para Node, sin dependencias
- [Enlace HTTP](spec/v0.1/http-binding.md): la especificación

## Lo que no hace

- **No detiene la inyección de instrucciones.** Un agente secuestrado puede seguir haciendo todo lo que su
  concesión permita. Errandry acota el daño y deja pruebas.
- **No juzga combinaciones.** Leer un archivo privado y después enviar un mensaje permitido son dos
  operaciones permitidas.
- **No vigila un camino que lo rodea.** Un navegador donde ya tienes la sesión iniciada, una shell sin
  restricciones: Errandry lo dice, ruta por ruta.
- **No demuestra quién eres ni decide quién es responsable.**
- **No ha sido auditado.** La 0.1 es experimental. No lo pongas delante de dinero ni de datos de producción.

El [modelo de amenazas](spec/v0.1/threat-model.md) enumera cada garantía, cada objetivo excluido y cada
carencia conocida.

## Por qué fiarse de la especificación

El motor de referencia (Go) y el verificador (JavaScript) fueron escritos por autores distintos. El
segundo trabajó solo con el texto de la especificación y no se le permitió leer el código del primero.
Ambos superan los mismos [110 vectores](conformance), cuyos resultados esperados están escritos a mano.
La revisión adversarial y la segunda implementación dieron 23 hallazgos entre la especificación y el
motor de referencia, todos corregidos antes de la 0.1. Uno de ellos era un agujero real en el motor de referencia que sus propias
pruebas no habían detectado. La historia está en [fundamentos de diseño](docs/design-rationale.md).

Ninguna de las dos implementaciones tiene dependencias de terceros.

## Dónde se sitúa

Errandry no es otro esquema de identidad para agentes ni un inicio de sesión nuevo. Las peticiones
firmadas, el descubrimiento y el inicio de sesión los están resolviendo
[Web Bot Auth](https://datatracker.ietf.org/doc/html/draft-ietf-webbotauth-httpsig-protocol),
[Poppy](https://personalagentprotocol.org/docs/1.0/spec), [AAuth](https://openid.net/wg/aauth/) y OAuth.
Errandry es la parte que ellos dejan abierta: una concesión que firma una persona, la decisión que un
recurso debe alcanzar para cada operación, y el recibo. Está escrito para viajar dentro de ellos.
[Trabajos relacionados](docs/related-work.md) recoge la comparación, incluido aquello en lo que otros van
por delante.

## Estado y hoja de ruta

| | |
|---|---|
| Ahora (0.1) | Núcleo, enlace local (archivos, calendario), enlace HTTP, sitio de reservas de prueba, 110 vectores, dos implementaciones |
| Experimental | Perfil de patrocinador: un servicio sabe que hay una persona responsable detrás de un agente, y no sabe su nombre |
| Siguiente | Clave del propietario en hardware, con huella dactilar en cada firma. Configuración de sandbox generada para los anfitriones de agentes. Perfiles de correo y mensajería. Binarios precompilados. |
| Más adelante | Un enlace sobre HTTP Message Signatures. Adaptadores para Poppy y OAuth. Concesiones que pasan por más de un agente. |

## Documentos

| Especificación | Guías |
|---|---|
| [Núcleo](spec/v0.1/core.md) | [Niveles de protección](docs/protection-tiers.md) |
| [Enlace local](spec/v0.1/local-binding.md) | [Fundamentos de diseño](docs/design-rationale.md) |
| [Enlace HTTP](spec/v0.1/http-binding.md) | [Trabajos relacionados](docs/related-work.md) |
| [Perfil de patrocinador](spec/v0.1/sponsor-profile.md) | [Vectores de conformidad](conformance) |
| [Modelo de amenazas](spec/v0.1/threat-model.md) | [Política de seguridad](SECURITY.md) |

El texto de la especificación y de las guías está en inglés.

## Contribuir

Una tercera implementación, un vector nuevo, un adaptador para otro anfitrión de agentes, un perfil para
un recurso que tú operas: consulta [CONTRIBUTING.md](CONTRIBUTING.md). ¿Has encontrado una debilidad?
Consulta [SECURITY.md](SECURITY.md).

El nombre viene de *errand*, recado. En coreano la palabra es 심부름: una tarea pequeña, hecha para otro,
con una nota en la mano.

## Licencia

[Apache-2.0](LICENSE)
