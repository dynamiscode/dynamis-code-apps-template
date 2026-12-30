# Mapa de decisiones de diseño · Dynamis Code

Inventario de rutas de la rama transaction-fixes sobre 75a69f62. Las rutas corresponden al código local. Las agrupaciones, acciones y pautas son hipótesis de diseño, sin garantía de que la acción ya exista. Este mapa sirve para revisar el producto, no para convertir cada grupo en un enlace lateral.

120 entradas de producto en 19 familias. Una entrada de ruta puede compartir pantalla con otra o contener varios estados. Los identificadores conservan la sintaxis interna de TanStack Router. En las tablas, W representa `/workspaces/$workspaceId`.

## Reglas de decisión

- Comparar cifras o variantes requiere valores alineados. Elegir por apariencia puede justificar imágenes. No exigir fotos para servicios.
- Resolver vencimientos requiere una cola ordenada. Cambiar etapas requiere un tablero. Detectar solapamientos requiere una agenda por recurso.
- Reservar el encabezado para la acción de mayor utilidad y ubicar las acciones de un registro en su fila. Mantener las acciones peligrosas separadas.
- En móvil conservar el contexto, la acción y la información necesaria para decidir. Recuperar filtros, selección y posición al volver.
- Probar cada familia con datos vacíos, largos, restringidos y fallidos. Comprobar teclado, foco, zoom y acciones táctiles. Repetir con roles distintos. Una acción no autorizada nunca debe exponer datos.
- Mantener accesos existentes y medir aciertos al primer intento, retrocesos y pasos. Distinguir abrir una tarea de completarla. No reducir verificaciones de seguridad.

## Catálogo

Comparar opciones de precio antes de elegir. En móvil, mostrar el precio junto al nombre y desplegar variantes.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Catálogo | `W/catalog` | Añadir elemento | Comparar nombre, variantes y precio. Evitar una foto obligatoria. | Lista + panel de alta |

## Programación

Comprobar disponibilidad y evitar cruces. Elegir un día y un recurso. Mantener visible la zona horaria.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Recursos reservables | `W/scheduling` | Crear recurso | Elegir recurso, zona horaria y disponibilidad. Señalar solapamientos. | Agenda + reserva guiada |

## Dinero

Distinguir saldos, movimientos reales y previsiones. Alternar ingresos y gastos sin mezclar las monedas.

### F06.2 · Elegir una factura desde la ficha del proveedor

Prueba en Chrome con datos sintéticos, 30 de diciembre de 2026. La tarea del propietario era abrir OAK-124 entre cuatro facturas vencidas el 1 de febrero de 2020, cada una con saldo de 50.00 USD.

- En `0683ee57` los cuatro enlaces tenían el mismo texto a 360 y 1280 px. Al abrir el primero apareció OAK-123 en ambas pruebas.
- En `60e12d90` el número completo permitió abrir OAK-124 directamente con toque a 360 × 840 y con Intro a 1280 × 840. En la aplicación y en la plantilla de Finanzas, Atrás devolvió a la ficha y el directorio permitió abrir otro proveedor sin facturas.
- La referencia de 200 caracteres ocupó varias líneas sin desbordar la página. La factura sin número mantuvo el vencimiento, el saldo y el estado. A 320 × 840 un miembro con acceso a proveedores sin permiso de lectura de facturas no vio los enlaces.

La prueba comprueba el destino de los enlaces. Si faltan los números o se repiten, puede ser necesario consultar el detalle.

### Pantallas de dinero

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Resumen de dinero | `W/finance/` | Exportar a Excel | Saldos por moneda y flujos separados. Anticipar período y filas. | Resumen + desglose lateral |
| Transacciones | `W/transactions` | Registrar movimiento | Buscar y filtrar sin perder totales por moneda. Abrir detalle desde la fila. | Lista + captura lateral |
| Cuentas | `W/finance/accounts/` | Crear cuenta | Comparar saldo y moneda sin mezclar cuentas archivadas. | Lista + panel |
| Detalle de cuenta | `W/finance/accounts/$accountId` | Registrar movimiento | Identificar cuenta y saldo. Separar transferencia de ingreso o gasto. Si falta un destino, permitir abrir Cuentas y actualizar las opciones sin reiniciar el borrador. | F12.1 · Chrome, propietario, 360 × 840 y 1280 × 840. En `0683ee57`, tras crear otra cuenta en USD, había que volver a abrir la transferencia e introducir de nuevo 25,00 y la fecha. Al actualizar se conservaron ambos datos en los dos tamaños. El foco volvió al selector sin elegir un destino ni confirmar la operación. |
| Nueva cuenta | `W/finance/accounts/new` | Crear cuenta | Moneda y fecha de apertura junto al saldo inicial. | Panel guiado |
| Tarjetas | `W/finance/cards/` | Añadir tarjeta | Comparar vencimiento y saldo pendiente sin mostrar el número completo. | Lista + panel |
| Detalle de tarjeta | `W/finance/cards/$cardId` | Registrar compra | Distinguir compras, pagos y cierre del período. | Panel + extracto ampliable |
| Nueva tarjeta | `W/finance/cards/new` | Guardar tarjeta | Nombre identificable y moneda antes de opciones de ciclo. | Panel guiado |
| Cierre de caja | `W/finance/closing` | Revisar cierre | Mostrar saldo inicial, movimientos y saldo final de la misma cuenta. | Página de cotejo |
| Comparación | `W/finance/comparison` | Comparar períodos | Alinear períodos, moneda y variación. Identificar períodos incompletos. | Página comparativa |
| Deudas y préstamos | `W/finance/debts/` | Registrar deuda | Separar quién debe a quién y mostrar capital pendiente. | Lista + panel |
| Detalle de deuda | `W/finance/debts/$debtId` | Registrar abono | Explicar cuánto queda antes y después de cada abono. | Panel + reparto guiado |
| Movimiento de deuda | `W/finance/debts/movement` | Revisar movimiento | Mostrar dirección del dinero y efecto sobre el capital. | Paso dentro del préstamo |
| Nueva deuda | `W/finance/debts/new` | Revisar deuda | Preguntar primero quién presta a quién. | Panel guiado |
| Gastos previstos | `W/finance/expected-expenses/` | Añadir previsión | Distinguir previsiones de facturas y pagos realizados. | Filtro de pendientes |
| Detalle de previsión | `W/finance/expected-expenses/$expenseId` | Revisar previsión | Mostrar frecuencia, próxima fecha y vínculo con la factura. Antes de pedir los datos de la factura, comprobar que haya una categoría activa. | Panel + conversión guiada. F11.1 · En Chrome a 360 y 1280 px, el propietario llegó a la revisión en 0 de 2 pruebas sin categorías activas en `0683ee57`. Al abrir la configuración desde la previsión, esperar la validación del nombre, crear la categoría y volver a comprobarla, llegó a la revisión en ambas pruebas sin generar facturas. Quien podía facturar pero no crear categorías vio cómo solicitar ayuda. El lector no recibió acciones de conversión. |
| Nueva previsión | `W/finance/expected-expenses/new` | Guardar previsión | Anticipar próximas fechas y aclarar que no registra un pago. | Panel |
| Vencimientos | `W/finance/obligations` | Abrir obligación | Ordenar por vencimiento y enlazar al documento de origen. | Cola con filtros |
| Por pagar | `W/finance/payables/` | Registrar factura | Priorizar vencidas y mostrar el saldo restante. | Cola + pago lateral |
| Factura de proveedor | `W/finance/payables/$payableId` | Revisar pago | Distinguir total, pagado y pendiente antes de registrar otro pago. | Panel + revisión guiada |
| Nueva factura | `W/finance/payables/new` | Guardar factura | Proveedor, número y vencimiento primero. Evitar duplicados. | Panel guiado |
| Situación financiera | `W/finance/position` | Elegir fecha de corte | Separar activos y obligaciones por moneda. Señalar datos incompletos. | Página de análisis |
| Por cobrar | `W/finance/receivables/` | Registrar cuenta por cobrar | Cliente, fecha límite y saldo en una línea de lectura. | Cola + recibo lateral |
| Detalle de cobro | `W/finance/receivables/$receivableId` | Registrar cobro | Diferenciar abono parcial y liquidación. Mostrar saldo restante. | Panel + correcciones guiadas |
| Nuevo cobro pendiente | `W/finance/receivables/new` | Guardar cuenta por cobrar | Explicar que el dinero todavía no entró. | Panel |
| Informes | `W/finance/reports` | Descargar CSV | Filtro, período, moneda y alcance de todas las páginas junto a la descarga. | Página con filtros |
| Detalle de liquidación | `W/finance/settlements/$settlementId` | Ver documento de origen | Relacionar movimiento, documento y fecha efectiva. | Panel de comprobante |
| Proveedores | `W/finance/suppliers/` | Nuevo proveedor | Buscar por nombre antes de crear otro registro. | Directorio + selector |
| Ficha del proveedor · F06.2 | `W/finance/suppliers/$supplierId` | Abrir la factura por número de documento | Mostrar contacto y facturas juntos. Conservar vencimiento, saldo y estado aunque falte el número. | Panel con enlaces de texto ajustable |
| Alta de proveedor | `W/finance/suppliers/new` | Crear proveedor | Nombre primero. Conservar la factura de origen al volver. | Alta dentro del selector |

### F06.1 · Comparar una factura sin perder el borrador

La alerta muestra número, fecha, importe y moneda. Abrir el detalle en otra pestaña permite consultar pagos e historial sin abandonar la factura nueva. El borrador sigue en la pestaña original y se pierde al recargarla o cerrarla.

Prueba con Chrome y SQLite en la aplicación y en el proyecto generado con Finanzas. Datos sintéticos. No se midió la frecuencia ni se hicieron pruebas con usuarios.

| Estado y acción | Resultado observado |
|---|---|
| Inicio | El formulario vacío no mostró coincidencias. Al elegir Oak supplier y escribir `oak-123`, apareció la factura OAK-123 de 50,00 USD. |
| Comparación como propietario · 360 × 812 táctil y 1280 × 812 con Intro | Se completaron nueve campos, incluido un importe nuevo de 82,50 USD. En `0683ee57`, abrir el detalle y volver borró los nueve valores en los cuatro recorridos. Se mantuvo el filtro de pagadas. |
| Regreso · `18bcb4c9` | Al cerrar la pestaña de detalle se conservaron los nueve valores, el filtro y el foco en el enlace en los cuatro recorridos. Tab llevó al importe. No hubo solicitudes POST ni cambios en el número de facturas, operaciones o revisiones. |
| Acceso revocado · 320 × 812, español y texto al 200 % | En ambos proyectos, un miembro escribió un número de 200 caracteres sin desbordamiento horizontal. Tras perder el permiso de lectura, la pestaña nueva indicó «Factura no disponible» sin mostrar el número. El borrador permaneció en la pestaña original. |

## Clientes

Encontrar la persona correcta y retomar el contacto. Mantener el nombre al abrir acciones y conservar la búsqueda al volver.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Clientes | `W/clients/` | Nuevo cliente | Buscar por nombre o correo. Distinguir homónimos antes de abrir. | Directorio + alta lateral |
| Ficha del cliente | `W/clients/$clientId` | Registrar seguimiento | Identidad y próxima acción primero. Separar historial de administración. | Página de historial + acciones laterales |
| Permisos de contacto | `W/clients/$clientId_/communication-preferences` | Revisar permiso | Separar finalidad, canal, fecha y procedencia antes de cambiar. | Panel + confirmación de revocación |
| Seguimientos | `W/clients/$clientId_/follow-ups` | Registrar seguimiento | Próxima fecha arriba y cronología debajo. | Cola + edición en línea |
| Mensaje al cliente | `W/clients/$clientId_/messages/new` | Revisar mensaje | Destinatario y canal junto al texto. Separar borrador de envío. | Compositor lateral |
| Alta de cliente | `W/clients/new` | Crear cliente | Detectar posibles duplicados sin borrar lo escrito. | Panel |
| Resultado del registro | `W/clients/result` | Ver cliente | Distinguir guardado, conflicto y error antes de reintentar. | Resultado en el origen |

### N04.3 · Abrir la ficha desde el correo de admisión

Un propietario que recibe un aviso necesita consultar al cliente sin buscar su nombre
ni elegir empresa. Los enlaces anteriores usaban el identificador corto del espacio
donde la aplicación esperaba uno numérico. No se puede deducir el formato por los
dígitos. Por ejemplo, el identificador corto del espacio 936 puede ser `8992`.

Los correos nuevos abren `/intake-client/$workspaceShortId/$clientId`. Tras iniciar
sesión, se busca la coincidencia exacta entre los espacios del usuario y se abre la
ficha existente. Nunca se elige la empresa activa por defecto. Una sesión antigua
sin identificadores cortos vuelve a Notificaciones. Un espacio desconocido devuelve
404. La ficha conserva sus controles de acceso. No se modifica el historial de avisos.

En Chrome, con una ficha sintética en la aplicación y el proyecto generado a 360 y
1280 px, los enlaces anteriores no abrieron la ficha en ninguno de los cuatro casos.
La aplicación devolvió 404 y el proyecto generado indicó que el espacio no estaba
disponible. El enlace nuevo abrió la ficha en los cuatro casos con sesión y también
en los cuatro tras iniciar sesión con Intro. Un espacio desconocido devolvió 404
sin mostrar el nombre en las cuatro pruebas. No se envió correo real.

Los mensajes anteriores y los que ya estaban en cola conservan su dirección.
Para esos mensajes, buscar al cliente en el directorio de la empresa correcta.
Al revertir, dejar de emitir enlaces nuevos antes de retirar la ruta de lectura.

## Gestiones

Saber qué sigue, para quién y cuándo. Convertir columnas en una lista por etapa con selector.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Gestiones | `W/engagements/` | Crear gestión | Responsable, etapa y próxima acción en la misma fila. | Lista + panel |
| Detalle de gestión | `W/engagements/$engagementId` | Actualizar etapa | Mostrar siguiente paso antes del historial y conservar el origen. | Panel + historial ampliable |
| Acciones pendientes | `W/engagements/actions` | Abrir gestión | Vencidas primero. Indicar responsable y fecha exacta. | Cola + acción en línea |
| Tablero de gestiones | `W/engagements/board` | Cambiar etapa | Columnas por etapa. Ofrecer menú de cambio además de arrastrar. | Tablero + panel |
| Nueva gestión | `W/engagements/new` | Crear gestión | Cliente, etapa inicial y responsable antes de datos adicionales. | Panel |

## Revisión

Resolver con evidencia y una decisión explícita. Ordenar motivo, evidencia y decisión en una sola columna.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Casos de revisión | `W/review-cases/` | Abrir caso | Separar pendientes y resueltos. Mostrar motivo y antigüedad. | Cola + inspector |
| Detalle del caso | `W/review-cases/$caseId` | Revisar evidencia | Poner el motivo y los datos relevantes antes de la decisión. | Inspector lateral |
| Resolver caso | `W/review-cases/$caseId_/resolve` | Confirmar resolución | Previsualizar consecuencias y pedir motivo antes de confirmar. | Pasos en el inspector |
| Nuevo caso | `W/review-cases/new` | Crear caso | Mantener vinculado el registro que originó la revisión. | Panel |

## Archivos

Reconocer el documento y su versión. Mostrar nombre y versión primero. Abrir la vista previa al tocar.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Archivos | `W/files/` | Cargar archivo | Buscar por nombre y comparar tipo, fecha y tamaño. | Lista + vista previa lateral |
| Vista de archivo | `W/files/$fileId/` | Descargar versión | Mostrar versión y vista previa antes de descargar. | Inspector ampliable |
| Copiar archivo | `W/files/$fileId/copy` | Confirmar copia | Distinguir origen y destino. Advertir nombres repetidos. | Panel de destino |
| Versiones | `W/files/$fileId/versions` | Descargar versión | Marcar la vigente y ordenar por fecha y autor. | Historial lateral |

## Conversaciones

Retomar un hilo y distinguir borradores de respuestas aprobadas. Un hilo por pantalla. Volver al mensaje leído.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Conversaciones | `W/conversations` | Abrir conversación | Renombrar en la fila. Al cancelar, devolver el foco al título. Confirmar el borrado por separado. | Lista + menú por conversación |
| Fuentes de respuesta | `W/settings/reply-sources` | Guardar borrador | Separar contenido en revisión del aprobado. | Panel de referencias |

## Inicio y avisos

Elegir la empresa y localizar la próxima tarea. Mostrar primero la acción más urgente y su origen.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Inicio | `W/` | Retomar actividad | Ordenar pendientes por urgencia y enlazar al registro exacto. | Página de actividad |
| Elegir espacio | `/` | Abrir espacio | Nombre, rol y último uso juntos. No mezclar empresas. | Selector con búsqueda |
| Notificaciones | `/notifications` | Abrir origen | Agrupar por fecha y diferenciar las pendientes sin depender del color. | Lista + lectura en línea |
| Recuperar espacio | `/workspaces/recoverable` | Revisar restauración | Identificar empresa y plazo restante antes de confirmar. | Recuperación guiada |

### N04.4 · Marcar un aviso al abrir la bandeja

En la aplicación sobre `0683ee57`, un miembro abrió el filtro «Sin leer» con un aviso de prueba.
Con los scripts retenidos, el botón parecía disponible. Ni el toque a 360 px ni Intro a 1280 px
registraron la lectura en UTC o Bogotá (0 de 4). Al cargar los scripts se reemplazó la fila.
El segundo intento funcionó en los cuatro casos. Se desconoce la frecuencia en conexiones reales.

Conservar la fila y mostrar la hora en UTC con su zona hasta poder presentar la hora local.
Habilitar la acción cuando pueda responder. No marcar al abrir ni aplazar un envío sin confirmación.
En la aplicación, las cuatro repeticiones conservaron la fila y el primer intento habilitado
registró la lectura en SQLite. El filtro sin avisos no produjo errores de hidratación.
La prueba de regresión `SSR notification read retries` comprueba también la identidad del botón
y la recuperación tras un error. Queda pendiente medir si se reconoce la espera sin instrucciones.

## Empresa

Encontrar ajustes por lo que se quiere cambiar. Buscar por nombre habitual y mostrar el valor actual.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Configuración | `W/settings/` | Buscar ajuste | Enlaces por tarea y sinónimos habituales. Aislar acciones irreversibles. | Índice con búsqueda |
| Datos de empresa | `W/settings/general` | Guardar cambios | Nombre y zona horaria con ejemplo de hora local. | Edición por sección |
| Monedas | `W/settings/currencies` | Añadir moneda | Marcar la predeterminada y explicar qué pasa con importes existentes. | Selector + revisión del cambio |
| Campos de cliente | `W/settings/client-fields` | Añadir campo | Previsualizar el formulario y avisar si ya existen datos. | Lista + edición lateral |
| Etapas de gestión | `W/settings/engagement-stages` | Crear etapa | Previsualizar orden y mostrar gestiones afectadas al archivar. | Ordenación en contexto |
| Admisión | `W/settings/intake` | Revisar formulario | Separar edición interna y vista pública. Mostrar estado del enlace. | Editor + vista previa |
| Asistente de empresa | `W/settings/ai` | Revisar configuración | Distinguir permisos del espacio y preferencias personales. | Editor + revisión de permisos |
| Ajustes de transacciones | `W/settings/transactions/` | Elegir ajuste | Separar categorías y métodos de pago con ejemplos. | Menú de administración |
| Categorías de gasto | `W/settings/transactions/categories` | Crear categoría | Buscar antes de crear. Permitir retorno al gasto en curso. El primer envío debe esperar la validación del nombre y bloquear envíos repetidos. | Edición en línea. F11.2 · Con la consulta de disponibilidad pendiente, Chrome ignoró el primer envío del propietario en `0683ee57` a 360 px con toque y a 1280 px con teclado. Tras el ajuste se guardó una sola fila por nombre en ambos casos. El nombre largo se ajustó en la lista. Al corregir un duplicado, el botón subía 44 px entre el toque y el clic. Al mostrar el error debajo del botón, la corrección se guardó al primer toque y con Intro. |
| Métodos de pago | `W/settings/transactions/payment-methods` | Añadir método | Distinguir método de pago y cuenta de origen. | Edición en línea |

## Equipo

Comprobar quién puede hacer cada cosa. Ver cambios de permisos antes de guardar.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Miembros | `W/settings/members` | Invitar persona | Buscar por correo y abrir permisos desde cada persona. | Lista + invitación lateral |
| Invitaciones | `W/settings/invitations` | Invitar persona | Conservar el destinatario y los permisos mientras se valida el correo. Evitar duplicar invitaciones pendientes. | I01.1 · Chrome, propietario con un rol seleccionado para la persona invitada. En `0683ee57`, desde Miembros a 360 px el primer toque durante la consulta no creó la invitación. Desde el enlace directo a 1280 px, Intro sí funcionó. Tras el ajuste, ambas rutas crearon una sola invitación al primer intento. Al repetir el correo se mantuvieron el rol y el destinatario y se indicó cómo reenviar o revocar. |
| Roles | `W/settings/roles` | Crear rol | Comparar alcance y cantidad de personas afectadas. | Lista + panel |
| Permisos del rol | `W/settings/roles/$roleId` | Revisar cambios | Agrupar por tarea y mostrar diferencias antes de guardar. | Página de matriz |
| Transferir propiedad | `W/settings/ownership` | Revisar transferencia | Identificar al sucesor y explicar cuándo cambian los permisos. | Flujo dedicado con verificación |
| Aprovisionamiento | `W/settings/provisioning` | Revisar estado | Mostrar sincronización, errores y próximo paso sin jerga innecesaria. | Configuración guiada |

## Comunicaciones

Distinguir borradores, permisos y envíos. Previsualizar mensaje y hora antes de activar.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Correo de empresa | `W/settings/email` | Revisar correo | Mostrar remitente y estado de entrega con instrucciones de corrección. | Editor con verificación |
| Correos de admisión | `W/settings/authorities/intake-email` | Revisar envío | Explicar requisitos pendientes antes de habilitar envíos. | Editor + vista previa |
| Entrega de recordatorios | `W/settings/authorities/reminders` | Revisar entrega | Diferenciar autorización de envío y programación. | Historial lateral |
| Recordatorios de cobro | `W/settings/receivable-reminders` | Revisar plantilla | Previsualizar destinatarios, hora y contenido antes de activar. | Editor + aprobación explícita |

## Datos y auditoría

Entender origen, alcance y consecuencias. Mostrar el registro completo al tocar y separar acciones irreversibles.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Auditoría | `W/settings/audit` | Filtrar eventos | Mostrar quién cambió qué y cuándo. Desplegar diferencias al abrir. | Lista + inspector lateral |
| Exportación del espacio | `W/settings/export` | Preparar exportación | Explicar alcance y disponibilidad antes de descargar. | Panel de alcance |
| Exportación de archivos | `W/settings/files/export` | Ver archivos disponibles | Lista con tamaño, estado y descarga por archivo. | Panel de alcance |
| Eliminar espacio | `W/settings/deletion` | Revisar consecuencias | Identificar la empresa y ofrecer salida segura antes de confirmar. | Página de riesgo + confirmación |

## Integraciones

Identificar qué conexión necesita atención. Mostrar estado y próximo paso sin exponer claves.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Stripe | `W/settings/stripe` | Revisar conexión | Identificar cuenta vinculada y estado. Explicar fallos de conexión. | Flujo externo con retorno |
| Tokens de API | `W/settings/tokens` | Crear token | Mostrar finalidad y permisos antes de generar. Ocultar secretos después. | Alta guiada + revocación modal |
| Tokens de miembros | `W/settings/member-tokens` | Revisar token | Identificar propietario y alcance sin revelar valores secretos. | Alta guiada + revocación modal |
| Webhooks | `W/settings/webhooks/` | Añadir destino | Mostrar estado y último intento sin exponer credenciales. | Lista + editor lateral |
| Entregas de webhook | `W/settings/webhooks/$webhookId/deliveries` | Ver intento | Ordenar por hora y distinguir errores de entregas exitosas. | Inspector de entrega |

## Administración

Aplicar cambios a la empresa correcta. Fijar el destino y comparar cambios antes de confirmar.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Límites de creación de espacios | `/admin/workspace-allowances` | Revisar límite | Identificar la cuenta creadora, el límite vigente y el propuesto. | Lista + revisión de cambios |
| Espacios administrados | `W/settings/managed-workspaces/` | Abrir espacio | Nombre de empresa y alcance siempre visibles. | Directorio + inspector |
| Conexiones administradas | `W/settings/managed-workspaces/$targetId/connections` | Revisar conexión | Mostrar claramente las dos empresas vinculadas. | Panel + conexión guiada |
| Funciones del espacio | `W/settings/managed-workspaces/$targetId/features` | Revisar cambios | Mostrar dependencias y consecuencias de desactivar. | Edición con revisión de impacto |
| Accesos delegados | `W/settings/managed-workspaces/$targetId/grants` | Revisar acceso | Quién tiene acceso, a qué y hasta cuándo. | Matriz + revisión |
| Plantillas de gestión | `W/settings/managed-workspaces/presets/` | Ver plantilla | Resumir funciones y permisos incluidos. | Lista + editor lateral |
| Aplicar plantilla | `W/settings/managed-workspaces/presets/apply/$targetId` | Comparar cambios | Mostrar diferencias por empresa antes de confirmar. | Pasos con vista de cambios |
| Invitar con plantilla | `W/settings/managed-workspaces/presets/invitations/new` | Revisar invitación | Verificar destinatario, empresa y permisos heredados. | Invitación guiada |

## Cuenta

Gestionar identidad y preferencias personales. Una opción por fila con el estado a la derecha.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Mi perfil | `/account/` | Editar perfil | Mostrar identidad y preferencias antes de seguridad. | Edición por sección |
| Preferencias de IA | `/account/ai` | Revisar preferencias | Explicar qué cambia para esta persona y qué controla la empresa. | Edición en línea |
| Idioma | `/account/language` | Guardar idioma | Vista previa de fecha e importe antes de confirmar. | Selector en contexto |
| Seguridad | `/account/security` | Revisar métodos | Mostrar estado y métodos de recuperación sin revelar secretos. | Página + alta guiada |
| Sesiones | `/account/sessions` | Revisar sesión | Distinguir este dispositivo y la última actividad antes de cerrar. | Lista + confirmación de revocación |
| Verificar correo | `/account/verify-email/$token` | Verificar dirección | Indicar si el enlace venció y cómo pedir otro. | Página autónoma de verificación |

## Acceso

Entrar de forma segura y volver a la tarea. Un paso por pantalla con recuperación accesible.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Inicio de sesión | `/login` | Entrar | Credenciales y recuperación visibles. Volver a la tarea inicial. | Acceso autónomo |
| Segundo factor | `/mfa` | Verificar | Enfocar el código y ofrecer recuperación junto al campo. | Paso de verificación |
| Autorizar aplicación | `/oauth/authorize` | Revisar permisos | Identificar aplicación y alcance. Dar igual visibilidad a rechazar. | Página de consentimiento |
| Recuperar contraseña | `/password-reset` | Solicitar enlace | Explicar el siguiente paso sin revelar si existe la cuenta. | Recuperación guiada |
| Nueva contraseña | `/password-reset/$token` | Guardar contraseña | Reglas antes del campo y recuperación si caducó el enlace. | Página autónoma |
| Primera configuración | `/setup` | Crear cuenta inicial | Pedir solo los datos indispensables para comenzar. | Pasos de configuración |

## Invitaciones

Entender qué acceso se acepta y en qué empresa. Mantener empresa y rol visibles durante la verificación.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Invitación | `/invitations/$token` | Revisar invitación | Mostrar empresa, cuenta y rol antes de aceptar. | Página de invitación |
| Verificar invitación | `/invitations/$token/verify` | Verificar correo | Indicar el correo de destino parcialmente oculto. | Paso de verificación |
| Retomar invitación | `/invitations/continue` | Continuar | Conservar la empresa elegida tras iniciar sesión. | Retomar flujo |
| Invitación administrada | `/managed-invitations/$token` | Revisar vínculo | Explicar quién administrará qué espacio. | Página de invitación |
| Retomar administración | `/managed-invitations/continue` | Continuar | Mantener el contexto del espacio y la cuenta. | Retomar flujo |
| Verificar administrador | `/managed-invitations/verify/$token` | Verificar identidad | Distinguir este paso de aceptar el acceso. | Paso de verificación |

## Portal y formularios

Completar la tarea externa sin aprender la aplicación. Priorizar fecha y acción principal. Evitar navegación administrativa.

| Entrada | Ruta | Acción propuesta | Criterio de lectura o interacción | Interacción propuesta |
|---|---|---|---| --- |
| Mis reservas | `/my-bookings` | Ver reserva | Próxima cita primero, con hora local y recurso. | Agenda + cambio lateral |
| Accesos de cliente | `/customer-grants` | Revisar y aceptar invitación | Identificar la empresa y el alcance antes de aceptar. | Lista + revisión de invitación |
| Formulario público | `/intake/$token` | Enviar datos | Mostrar quién recibe los datos y mantener campos tras un error. | Formulario guiado |
| Admisión por enlace | `/intake_` | Continuar | Validar el enlace antes de pedir datos. Ofrecer una salida si caducó. | Entrada autónoma |
| Cancelar suscripción | `/unsubscribe/$token` | Confirmar baja | Especificar qué mensajes se dejarán de recibir. | Página de confirmación |
| Baja por enlace | `/unsubscribe_` | Revisar suscripción | Mostrar resultado sin exigir iniciar sesión. | Entrada autónoma |
| Correo del cliente | `/verify-client-email/$workspaceId` | Verificar dirección | Confirmar empresa y destinatario antes de continuar. | Verificación autónoma |

## Propuestas sin ruta propia identificada

- Tareas generales. Cola con vencimiento, responsable y siguiente paso. Validar el flujo existente de gestiones antes de crear otro módulo.
- Calendario editorial. Semana por canal con hora, estado y zona horaria. En móvil, agenda por día. Distinguir borrador de publicación programada.

## Rutas fuera del inventario de producto

- `/notifications_/events` — Operación técnica
- `/dev-gallery` — Galería de desarrollo
- `/account` — Contenedor
- `/webhooks/resend/$endpointToken` — Operación técnica
- `/webhooks/stripe/$endpointToken` — Operación técnica
- `/workspaces/$workspaceId/assistant_/stream` — Operación técnica
- `/workspaces/$workspaceId` — Contenedor
- `/workspaces/$workspaceId/clients_/events` — Operación técnica
- `/workspaces/$workspaceId/clients` — Contenedor
- `/workspaces/$workspaceId/settings` — Contenedor
- `/workspaces/$workspaceId/settings/export_/download` — Operación técnica
- `/workspaces/$workspaceId/review-cases` — Contenedor
- `/workspaces/$workspaceId/engagements/actions_/recovery-style` — Operación técnica
- `/workspaces/$workspaceId/engagements` — Contenedor
- `/workspaces/$workspaceId/finance/reports_/download` — Operación técnica
- `/workspaces/$workspaceId/files/$fileId/versions_/$versionFileId/download` — Operación técnica
- `/workspaces/$workspaceId/files/$fileId/download` — Operación técnica
- `/workspaces/$workspaceId/settings/managed-workspaces` — Contenedor
- `/workspaces/$workspaceId/settings/files/export_/$fileId/download` — Operación técnica
- `/workspaces/$workspaceId/settings/webhooks` — Contenedor
- `/workspaces/$workspaceId/settings/managed-workspaces/presets` — Contenedor
- `/auth/oidc/$providerId/` — Redirección de identidad
- `/auth/oidc/$providerId/callback` — Redirección de identidad

## Pruebas de aceptación del piloto, aún por ejecutar con usuarios

1. **Consultar saldos** · Resumen de dinero. Separar monedas y distinguir saldo de flujo.
2. **Registrar una venta** · Transacciones. Abrir un ingreso sin cambiar la dirección.
3. **Registrar transporte** · Transacciones. Abrir un gasto y poder añadir nota.
4. **Mover dinero entre cuentas** · Detalle de cuenta. Identificar origen y destino sin duplicar ingresos.
5. **Encontrar un movimiento** · Transacciones. Volver del detalle con la búsqueda intacta.
6. **Identificar quién debe** · Por cobrar. Ver cliente, saldo y fecha juntos.
7. **Saber cuánto pagar** · Por pagar. Distinguir saldo pendiente de importe original.
8. **Revisar vencidos** · Vencimientos. Priorizar lo vencido y abrir el documento.
9. **Consultar un gasto reciente** · Resumen de dinero. Abrir la fila correcta entre dos gastos iguales.
10. **Comparar resultados** · Comparación. Ver períodos y moneda de ambas cifras.
11. **Crear la primera cuenta** · Cuentas. Encontrar la acción en el estado vacío.
12. **Habilitar una moneda** · Monedas. Añadir sin alterar la predeterminada.
13. **Cambiar la predeterminada** · Monedas. Entender el efecto sobre importes previos.
14. **Invitar a alguien** · Miembros. Confirmar correo, empresa y rol.
15. **Ajustar permisos** · Permisos del rol. Ver a cuántas personas afecta antes de guardar.
16. **Crear categoría al registrar** · Categorías de gasto. Volver al gasto sin perder los datos.
17. **Añadir método de pago** · Métodos de pago. Retomar el formulario con el método seleccionado.
18. **Preparar recordatorios** · Recordatorios de cobro. Revisar hora y destinatarios sin enviar.
19. **Consultar desde el teléfono** · Transacciones. Asociar el concepto con el importe sin desplazar lateralmente.
20. **Consultar con acceso limitado** · Resumen de dinero. Distinguir un dato restringido de cero.
