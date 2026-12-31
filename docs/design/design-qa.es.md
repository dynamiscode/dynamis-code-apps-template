# QA del lenguaje de diseño

## Seguimiento de recorridos · 2026-12-30

Esta lista complementa el inventario histórico. El orden refleja el impacto, la evidencia y la posibilidad de intervenir sin interferir con otros cambios. No hay datos de frecuencia de uso.

| Prioridad e ID | Tarea y alcance | Estado, riesgo y siguiente prueba |
| --- | --- | --- |
| 1 · N04.2 | Abrir un cliente desde la segunda página de avisos sin leer y volver con Atrás. | Impacto alto, riesgo medio. Se comprobó la vuelta en ambos proyectos. Repetir con un aviso que cambie de página mientras se consulta el cliente. |
| 2 · N04.3 | Abrir el mismo cliente desde el correo de admisión como propietario o administrador. | Impacto alto, riesgo medio. El enlace corto dio «Page not found» al propietario. Hace falta resolver el espacio con la sesión autenticada sin publicar su clave interna en el correo. |
| 3 · F05.1 | Retomar un gasto después de consultar Clientes. | [Integrado en 852](https://github.com/dynamiscode/dynamis-code-apps-template/pull/852). Probar si se descubre cómo retomar el borrador. |
| 4 · N04.1 | Recuperarse de un error al marcar un aviso como leído. | [Integrado en 851](https://github.com/dynamiscode/dynamis-code-apps-template/pull/851). Probar la recuperación sin instrucciones con teclado y móvil. |

### N04.2 · De la bandeja al cliente

En [0683ee57](https://github.com/dynamiscode/dynamis-code-apps-template/commit/0683ee57164e36be765ff7065b805b973fb6999d), Chrome a 360 × 880 y 1280 × 880, con movimiento reducido. Se insertaron 40 avisos sintéticos para un miembro con permiso de lectura de clientes. La admisión real avisa a propietarios y administradores. Esta prueba aísla la navegación y permite retirar el permiso.

- En `/notifications?filter=unread&page=2`, se activó «Ver cliente» en el aviso 33 con un toque o con Intro. La aplicación mostró «Page not found» en ambos tamaños. Las capturas del proyecto generado aún mostraban la bandeja al comprobar el destino.
- En la aplicación, abrir directamente `/workspaces/1/clients/hdsy` mostró a Ada River en ambos tamaños. El enlace original usaba `njuz` en lugar de `1`.
- La [corrección local](https://github.com/dynamiscode/dynamis-code-apps-template/commit/16be31de636ed55ae9e89cf77e61ba8dd6a8b9a0) usa el espacio numérico de la API al crear el enlace. Se conserva la clave del cliente. Cambiar el aviso almacenado impediría que el servicio comprobara su visibilidad. Una redirección general afectaría otras rutas.

#### Resultado de la prueba de navegación

- En la [prueba de regresión](https://github.com/dynamiscode/dynamis-code-apps-template/blob/703211df59da087c994a1b41911a4389c1774575/frontend/ssr-regression.test.mjs#L483-L518), un propietario abrió el aviso 33 con Intro y volvió con Atrás en ambos proyectos. El enlace quedó visible y enfocado. Tab llevó a «Marcar como leído» en la misma fila. Los 40 avisos siguieron sin leer.
- Con el miembro de prueba, un toque o Intro abrió a Ada River en las cuatro combinaciones de proyecto y ancho. Atrás conservó la segunda página y el filtro. Antes de restaurar el foco, Tab desplazaba la bandeja al principio en la aplicación. El proyecto generado ahora usa la restauración de desplazamiento del enrutador, igual que la aplicación.
- Al retirar el permiso durante la consulta, el proyecto generado llegó a mostrar 20 enlaces antes de recibir la respuesta. Vaciar la caché no bastó. Al comprobar el acceso antes de montar la bandeja, el observador del DOM registró cero enlaces en ambas versiones y los dos anchos. El foco volvió a «No leídas». La bandeja siguió vacía al recargar.
- Abrir directamente el cliente sin permiso mostró «Client not found.» en la aplicación y «Workspace not available» en el proyecto generado. Ninguna pantalla mostró el nombre de la persona. Al restablecer el permiso, un título largo en español se ajustó al ancho disponible en las cuatro pruebas.
- Chrome informó de una diferencia de hidratación al entrar directamente en la bandeja con datos. El recorrido funcionó tras la hidratación. Falta aislar la causa. No se probaron un lector de pantalla, dispositivos físicos ni la comprensión de los enlaces con participantes.

### N04.1 · Recuperación de una lectura

Base [395dae2b](https://github.com/dynamiscode/dynamis-code-apps-template/commit/395dae2bcd99dde2568b6554ea377f1c5a1d051c). [Cambio y prueba de regresión](https://github.com/dynamiscode/dynamis-code-apps-template/blob/e99011094f0a9990256cc255cb06ac800f0dbfc2/frontend/ssr-regression.test.mjs#L699-L785). Chrome 159.0.8154.113 a 360 × 880 y 1280 × 880, datos sintéticos en SQLite local, sesión de propietario y movimiento reducido. Prueba controlada de teclado y tacto, sin participantes.

- Con doce avisos sin leer, marcar el noveno y devolver un 503 sin cuerpo. Antes, la interfaz anunciaba éxito y los doce seguían pendientes. Volver al botón requería doce pulsaciones de Tab. Un aviso de error al inicio conservaba ese recorrido.
- En la misma tarea, el aviso en la fila deja el botón a una pulsación de Tab. La actualización mantiene el botón deshabilitado mientras comprueba el estado. Tras reintentar y recibir 204, el aviso sale de pendientes y se puede consultar en Leídas. Se comprobó la persistencia en la base de datos.
- Al perder la respuesta tras guardar, la bandeja orienta a Leídas sin reenviar. Si el aviso ya no está disponible, el mensaje recibe el foco fuera de la fila. Sin sesión, el enlace directo abre el acceso.
- En ambas versiones, se abrió una bandeja vacía y se probó el menú de Cuenta con un título largo en español a 320 × 880. Atrás y Adelante conservaron el filtro. Tras interrumpir la respuesta, axe no detectó infracciones en ese estado. A 768 × 1024, con 25 avisos, Cargar más mostró los 25 en la aplicación y Siguiente mostró los cinco restantes en el proyecto generado.
- Se conservan las acciones explícitas y los enlaces. No se marca por mera exposición ni se repite la escritura automáticamente. No se midieron tiempos de usuario ni se probó un lector de pantalla.

### R01.3 · Volver a la cola al resolver un caso

| Recorrido | Verificación | Resultado |
| --- | --- | --- |
| Resolver caso · `W/review-cases/$caseId_/resolve` | R01.3 · Prioridad alta, frecuencia desconocida. Propietario, Chrome a 360×880 con toque simulado y 1280×880 con teclado. | Al caducar la sesión al elegir Resolver, volver al caso permitió recuperar la cola con fecha, responsable, categoría y página en 0 de 4 pruebas en `0683ee57` y 4 de 4 en `4d6101ea` entre aplicación y plantilla. Se conservó la página solicitada en la URL. |
| R01.3 · Confirmación | Aplicación, prueba de navegador | Una nota en blanco produjo un aviso y conservó el texto. Tras corregirla y confirmar la resolución, el detalle mostró la nota y mantuvo los enlaces a la cola y a la entrada de origen. |
| R01.3 · Límites | Aplicación y plantilla | La aplicación permitió revisar y guardar 2000 caracteres sin desbordamiento horizontal a ambos anchos. Reabrir el caso resuelto no permitió resolverlo otra vez. La plantilla a 360 px negó el formulario a un miembro de solo lectura. Ambos descartaron destinos externos y de otro espacio al volver al caso. |

## Revisión histórica de `transaction-fixes`

Base local `transaction-fixes` en `75a69f62d0ab7b1264cad4544e9f28a6254d7d77` con cambios sin confirmar. Sesión de propietario, datos de prueba, interfaz en español. W representa /workspaces/1.

De las 120 entradas del [mapa](design-map.es.md), 82 se revisaron en escritorio y móvil (360 px). Las 93 direcciones incluyen variantes de una misma pantalla. «Carga y ancho» indica inspección de carga y desbordamiento de página. No certifica acciones, permisos, persistencia ni accesibilidad completa. Las columnas horizontales del tablero y la tabla completa se desplazan dentro de su contenedor.

## Recorridos financieros y de configuración

1. Abrir resumen, distinguir saldos de flujos y activar Excel. Solo había USD. Falta contrastar el archivo con varias monedas.
2. Registrar ingreso, comprobar Entrada y abrir la nota avanzada. Sin guardar.
3. Registrar gasto, comprobar Salida, cerrar y recargar. El diálogo permanece cerrado.
4. Transferir desde Fixture cash, comprobar USD 200, destino e importe y cancelar. Sin mover dinero.
5. Buscar Transaction 26, entrar al detalle y cerrar. La consulta permanece.
6. Abrir cobros. El pago de USD 80 muestra el identificador 1 del cliente. Falta nombre legible y prueba de vencimiento.
7. Abrir pagos. Comprobar proveedor, USD 100 originales y cero pendientes.
8. Consultar obligaciones. Falta un documento vencido para comprobar el aviso.
9. Abrir gasto 26 y comparar fecha y signo. Falta repetir con importes idénticos.
10. Abrir comparativa y localizar los controles del periodo. Cálculos pendientes de conciliación.
11. Abrir creación desde cuentas. Falta repetir sin cuentas previas.
12. Buscar USD en monedas y comprobar dos decimales.
13. Consultar ayuda de moneda predeterminada. Sin cambiarla.
14. Entrar en Miembros, abrir invitación y revisar correo y rol. Sin enviar.
15. Saltar a Archivos en Roles y comprobar el foco del encabezado. Sin cambiar permisos.
16. Abrir categorías de gasto. Pendiente crear una categoría y seleccionarla en el borrador.
17. Abrir métodos de pago. Pendiente crear un método y seleccionarlo en el borrador.
18. Comprobar recordatorios desactivados y horario local de las 09:00 del día siguiente. Sin envío.
19. Alternar vista compacta y tabla en móvil. Comprobar descripción e importe de la misma fila.
20. Revisar permisos financieros con pruebas simuladas. Falta una sesión real de permisos reducidos.

### C08.1 · Identificar al cliente de una cuenta por cobrar y volver a la búsqueda

Un propietario buscó `River` en Clientes, abrió la ficha de Ada River y siguió el enlace del recordatorio a una cuenta de USD 25. Volvió por el enlace del cliente y después por «Volver a clientes». Usamos datos sintéticos en Chrome, con toque a 360 × 840 e Intro a 1280 × 840, tanto en la aplicación como en el proyecto generado con Finanzas.

- En `0683ee57`, el detalle mostraba el número 1 y los cuatro recorridos perdían la búsqueda.
- En [ffdc2714](https://github.com/dynamiscode/dynamis-code-apps-template/commit/ffdc27141a63a2f9eb451a8f9812cf6f82dbdc71), los cuatro mostraron Ada River y recuperaron la búsqueda. En ambos proyectos, un enlace directo sin filtro conservó su destino con un nombre de 105 caracteres a 320 px, sin desbordamiento horizontal.
- Mostrar el nombre con los mismos permisos que en la lista evita abrir la ficha solo para identificar al cliente. El enlace conserva la consulta de Clientes separada de los filtros de Finanzas. Depender de Atrás impediría recuperar la búsqueda desde otra pestaña.
- No se midieron la frecuencia del problema ni el descubrimiento sin instrucciones. Queda por comprobar el regreso tras expirar la sesión.

### I02.1 · Dar acceso a una persona y comprobar quién lo conserva

Prioridad alta por el alcance de un error de permisos. Frecuencia desconocida. Prueba local del 30 de diciembre de 2026 con propietario, dos miembros y datos sintéticos. Chrome a 360 × 844 con toque simulado y 1280 × 844 con teclado. La tarea era agregar «Directory reader» y después retirarlo, conservando «Support», la condición de miembro y el acceso de la otra persona.

En [5f1d53f2](https://github.com/dynamiscode/dynamis-code-apps-template/commit/5f1d53f2060db679468c55e377d18871ad0e5068), Miembros mostraba nombres sin acción. Gestionar acceso ofrecía Member y Admin. Roles mostraba un recuento sin identificar a sus titulares. El enlace del rol abría la definición compartida. Ninguno de los dos puntos de partida permitía completar la tarea a ninguno de los dos anchos. La API de reemplazo seguía disponible.

Se descartó mezclar los roles con el cambio de administrador por el riesgo de ampliar el acceso. Una matriz de varias personas aumentaba el coste de revisar cambios en móvil. Las solicitudes iniciadas por la persona no cubrían la retirada de un rol. Se compararon los otros dos diseños con un panel común usando los mismos datos. En la simulación, empezar siempre por el rol exigió 14 activaciones desde Miembros y 8 desde Roles. Empezar siempre por la persona exigió 11 y 17. El panel común exigió 8 desde cualquiera de las listas, sin cambiar de sección.

En [d9282429](https://github.com/dynamiscode/dynamis-code-apps-template/commit/d9282429e2de34c234b86ffdc4db5291a1e1577d), la prueba ampliada completó cuatro recorridos en la aplicación y cuatro en la plantilla generada con Core e Identity. Desde el nombre del rol o el recuento se abrió el panel, se revisó y confirmó la asignación, se comprobó el segundo titular y se volvió a la lista. Al repetir el recorrido para retirar el rol, el otro titular mantuvo el acceso. Cada ciclo exigió ocho activaciones, dos escrituras y ningún cambio de lista. La dirección y el foco se recuperaron al cerrar. Cancelar la revisión no cambió el acceso.

En ambos anchos se comprobó un rol sin titulares y la ausencia de controles de asignación para un lector. El cambio de versión invalidó la revisión abierta. Al perder la respuesta tras guardar, se comprobó el estado con una lectura y se contó una sola escritura. No se midió el tiempo de una persona ni el descubrimiento sin instrucciones. Queda por comprobar el uso en un directorio grande y con lector de pantalla.

## Otros recorridos

- Catálogo a 1126 × 861. La primera fila pasó de y=658 a y=345. Caben siete filas completas frente a dos. Buscar zzz devuelve 0 de 26, Stándard y USD devuelven 26 y service 01 devuelve uno. Abrir el detalle y volver conserva el filtro. Se abrió el formulario de alta.
- Clientes. Abrir alta, cancelar, consultar detalle, seguimientos y redactar sin enviar.
- Gestiones. Cambiar entre lista, tablero y cola. Dos etapas con 13 registros cada una. Falta probar mover registros.
- S02.2 · De la reserva a la gestión o al cliente. Impacto alto, frecuencia desconocida. En `0683ee57` dos gestiones del mismo cliente y etapa se distinguían solo por código. Ninguno de los cuatro enlaces abrió la gestión ni conservó el espacio en la ruta del cliente. En Chrome a 360×840 con toque simulado y 1280×840 con teclado el propietario abrió la gestión por nombre y la ficha por separado, y volvió con Atrás en 8 de 8 pruebas entre aplicación y plantilla.
- S02.2 · El lector de agenda vio los horarios sin nombres de clientes ni enlaces de gestión. Un recurso vacío indicó que no había reservas. Un nombre de 96 letras acentuadas sin espacios se ajustó a 360 px en ambas versiones. La aplicación avisó al abrir una reserva inexistente.
- Programación. Revisar zona horaria y abrir recurso, opciones avanzadas y cancelar. Sin reservas disponibles.
- Revisión. Solo estado vacío.
- R01.1 · Nuevo caso desde una entrada de la ficha. Impacto alto por pérdida silenciosa del vínculo, frecuencia desconocida. Tras caducar la sesión, el propietario conservó la entrada al guardar en 0 de 2 pruebas en `0683ee57` y 2 de 2 en `c17a6724` (Chrome, 360×880 táctil y 1280×880 con teclado). La plantilla también pasó ambas pruebas. El enlace directo mantuvo el vínculo.
- R01.1 · Al retirar el permiso de creación, el miembro volvió sin formulario. A 360 px se rechazaron una entrada inexistente y otra de un cliente distinto sin guardar ni borrar los 2000 caracteres del motivo. El aviso sigue siendo genérico. Crear sin origen conservó el valor nulo.
- Archivos. Abrir dos historiales antes fallidos y comprobar versión 1, nombre, descarga disponible y tamaños de 23 y 16 bytes. Servidor anterior con compatibilidad del frontend. La corrección del servidor se probó por separado en Go.
- Ajustes. Se eliminaron tres enlaces intermedios que daban 404. Se revisaron destinos y búsqueda sin acentos. Webhooks sin configurar.

## E01.2 · Consultar la actividad sin perder la cola

- El propietario abrió la gestión 21 desde la segunda página de la cola filtrada por día, responsable y categoría. Avanzó hasta la entrada 51 de actividad. En `0683ee57` desapareció el enlace de vuelta en las cuatro pruebas. En `3d82b510` volvió a la página y los filtros originales en las cuatro. Chrome con datos sintéticos, 360 × 840 con toque simulado y 1280 × 840 con teclado, aplicación y plantilla completa. Impacto alto, frecuencia desconocida.
- El enlace de vuelta recibió foco visible y la página no se desbordó. La tercera página, vacía, conservó el destino. Al retroceder desde la segunda página con una dirección externa como destino, el enlace Anterior descartó esa dirección y conservó el filtro de la lista en el enlace del cliente.
- Un miembro con lectura de clientes sin acceso a gestiones abrió la segunda página de actividad. No vio datos de la gestión. La aplicación ofreció volver al inicio y la plantilla ofreció volver a la cola. Queda por comprobar si ese miembro puede usar la cola.
- No se modificó el selector de archivos del acuerdo. Con 101 archivos disponibles, la aplicación no mostró la segunda página porque la vista activa deshabilita el selector. Probar por separado el acceso autorizado a archivos. No se evaluó la conservación de cambios sin guardar.

## F05.1 · Consultar Clientes con un gasto a medio registrar

La pérdida de trabajo se reprodujo antes de integrar la corrección. No hay datos de frecuencia.

- **Antes.** En [395dae2b](https://github.com/dynamiscode/dynamis-code-apps-template/commit/395dae2bcd99dde2568b6554ea377f1c5a1d051c), el propietario abrió un gasto, escribió una descripción, 42.35 y una nota, cerró con Escape, abrió Clientes desde la paleta y volvió con Atrás. Perdió los tres valores en cuatro recorridos, sin movimientos registrados. Chrome 159.0.8154.113, SQLite de prueba, 360 × 880 con tacto simulado y 1280 × 880 con ratón y teclado, movimiento reducido. Se probaron la aplicación y el proyecto generado con Transacciones.
- **Prototipos.** Quedarse conservó los tres valores, pero interrumpió la consulta. Abrir Clientes en otra pestaña permitió consultar y retomar los tres valores en ambos tamaños. Supone cambiar de pestaña. Guardar automáticamente ampliaría la retención de datos financieros sin enviar.
- **[Implementación y prueba](https://github.com/dynamiscode/dynamis-code-apps-template/blob/030ef43a4659b19f0758f709511653e7350d8c2e/frontend/ssr-regression-finance.test.mjs#L3095-L3160).** Al salir dentro de la aplicación, se puede conservar o descartar el borrador. El acceso directo a Clientes del mismo espacio permite consultar en otra pestaña con permiso de lectura. El aviso del navegador sigue cubriendo la recarga cuando el navegador lo permite. No se guarda el borrador al recargar. Se conserva el mecanismo de comprobación de solicitudes enviadas.
- **Después.** En [49baa65e](https://github.com/dynamiscode/dynamis-code-apps-template/blob/49baa65e47f980072903e78223864bf95bfdfd2b/frontend/ssr-regression-finance.test.mjs#L3095-L3162), con los mismos perfiles de pantalla y datos, se recuperaron los tres valores y la dirección del gasto en los cuatro recorridos. La primera pestaña de Clientes recibió un 503 simulado. Al cerrarla y repetir la consulta, el borrador seguía en la pestaña original. Al descartar y volver con Atrás, la lista seguía vacía, sin borrador ni movimientos registrados.
- **Teclado y permisos.** El foco inicial quedó en Quedarme aquí. Antes de la corrección, Escape dejaba el foco en la página o en Configuración de movimientos. Ahora vuelve a Retomar borrador. A 320 × 880 con el tamaño raíz al 200 %, el aviso en español permitió retomar sin conexión una descripción larga. En ambas versiones, la paleta no ofreció Clientes al miembro con permiso para registrar movimientos pero sin lectura de clientes.
- **Integrado en [PR 852](https://github.com/dynamiscode/dynamis-code-apps-template/pull/852).** Se puede revertir el código sin migrar datos. No se ha medido la facilidad de descubrimiento con participantes.

## F10.1 · Volver al abono después de registrar el movimiento

- En [0683ee57](https://github.com/dynamiscode/dynamis-code-apps-template/commit/0683ee57164e36be765ff7065b805b973fb6999d), el propietario registró una salida de USD 12,34 desde una deuda por pagar. Chrome a 360 × 820 y 1280 × 820, con datos ficticios en la aplicación y en la plantilla de Finanzas. En ocho regresos con un movimiento válido, la selección y el importe quedaron vacíos. El selector apareció entre 1096 y 1226 px desde el borde superior de la ventana.
- Elegir por fecha e importe falla cuando hay dos movimientos iguales. Usar la identidad devuelta por el servidor solo en el regreso a la misma deuda y comprobar que siga entre los movimientos permitidos. Si no aparece, explicar el motivo posible y dejar disponible la selección manual. No guardar el importe ni el identificador del movimiento en el enlace.
- El movimiento de dinero y el abono de capital tienen efectos distintos. Conservar la revisión y la confirmación del abono, la edición del importe y las asignaciones a cuotas. El prototipo enfocó el aviso de movimiento guardado en ambos tamaños. Volver al inicio de la ficha obligaba a buscar otra vez el formulario.
- En `b5195576`, ocho de ocho regresos seleccionaron el movimiento exacto y el importe. El selector quedó entre 611 y 772 px. Cuatro entradas de dinero de sentido contrario quedaron sin seleccionar y el aviso explicó la incompatibilidad. En las cuatro pruebas, Atrás, Adelante y recargar descartaron la propuesta. Se pudo cambiar el movimiento y liquidar la deuda tras confirmarla. Sin prueba con lectores de pantalla ni dispositivos físicos.
- Frecuencia desconocida. Prioridad alta por el riesgo de elegir otro movimiento. Sin cambios de datos ni de permisos. Revertir el cambio de interfaz restaura la selección manual.

## E01.5 · Mantener la posición al abrir una gestión

Prioridad alta por el riesgo de activar otro control al repetir un toque. Frecuencia desconocida. Prueba con propietario, Chrome, movimiento reducido y datos sintéticos. Desde la segunda página de acciones de hoy se abrió la gestión 21 con 51 entradas de historial. Se retrasó la carga de los scripts y se centró «Edit agreement» antes de liberarlos.

| Pantalla | Antes, en `0683ee57` | Con la corrección |
| --- | --- | --- |
| 360 × 840, toque simulado | La página volvió al inicio desde 988 px. El botón salió de la pantalla. | Conservó los 988 px. Un segundo toque en el mismo punto abrió el formulario. |
| 1280 × 840, ratón | La página volvió al inicio desde 799 px. «Clear next action» ocupó el punto anterior. | Conservó los 799 px. Un segundo clic abrió el formulario. |

El salto también se produjo sin tocar el botón. No se activó ninguna acción de borrado. En ambas pantallas se cerró el formulario con el teclado y se comprobó el regreso a la cola filtrada, Atrás, Adelante y la apertura de `#main-content`. El primer toque antes de cargar los scripts sigue sin abrir el formulario. Falta comprobar el comportamiento en dispositivos físicos.

## Cobertura por pantalla

Para cerrar pendientes se necesitan registros de ejemplo, perfiles con permisos distintos y sesiones de acceso e invitación con tokens de prueba. No se hicieron envíos externos ni operaciones destructivas.

### Consultar fichas antes de confirmar una reserva

Prueba del 30 de diciembre de 2026 en Chrome con datos sintéticos de SQLite. Aplicación y proyecto generado con Core, Identity, Agent, Clients, Catalog y GroupSessions. Desde la segunda página de 21 reservas próximas, el propietario abrió la sesión de las 10:00 y eligió pasar la reserva a las 15:00. Se probaron el teclado a 1280 × 880 y el tacto simulado a 360 × 880, con movimiento reducido.

- En [0683ee57](https://github.com/dynamiscode/dynamis-code-apps-template/commit/0683ee57164e36be765ff7065b805b973fb6999d), consultar al cliente y volver con Atrás borró la revisión y el destino en cuatro de cuatro casos. Había que volver a elegir la sesión y pedir la revisión. Consultar la sesión original ocultó el enlace de vuelta a las reservas hasta pulsar Atrás en los otros cuatro casos.
- En [f6c5af9a](https://github.com/dynamiscode/dynamis-code-apps-template/blob/f6c5af9a463f74f2fe3041255e6101b75c3e1dfb/frontend/ssr-regression-clients.test.mjs#L524-L575), los enlaces anuncian la pestaña nueva. Al cerrarla, las ocho consultas conservaron el foco, la selección, el resumen y el regreso a la segunda página con sus filtros. La consulta no confirma la operación. Se mantienen los enlaces a las fichas completas sin guardar datos del borrador en el navegador.
- En escritorio se simuló otra reserva del mismo cliente en el destino. Al confirmar, el conflicto dejó intacta la reserva original. Tras cancelar el duplicado de prueba y volver a confirmar, la reserva pasó a las 15:00. Un miembro sin lectura de clientes vio la sala sin el nombre del cliente ni la acción de traslado.
- En español a 320 × 740, un nombre con 105 caracteres seguidos provocó 566 px de desbordamiento en la aplicación y 633 px en el proyecto generado. En ambas versiones quedó en cero. Por enlace directo se pudo consultar la sesión y cerrar la revisión de cancelación sin confirmar. En la base generada no se pudo comprobar la recarga por ese enlace directo.
- Riesgo bajo y frecuencia desconocida. La revisión sigue en memoria y se pierde al recargar la pestaña original. Falta observar si las personas vuelven a la pestaña correcta en un teléfono real.

### Publicar la disponibilidad semanal de un recurso

Prueba del 30 de diciembre de 2026 con el propietario de dos estudios, datos sintéticos en SQLite y Chrome con movimiento reducido. Teclado a 1280 × 844 y tacto simulado a 360 × 844. Objetivo de lunes a viernes de 09:00 a 12:00 y de 13:00 a 17:00, con el sábado intacto y el domingo cerrado.

- En [5f1d53f2](https://github.com/dynamiscode/dynamis-code-apps-template/commit/5f1d53f2060db679468c55e377d18871ad0e5068), el propietario introdujo veinte horas de inicio o fin y guardó diez veces en cada pantalla. En la base de datos quedaron nueve versiones intermedias de la semana. En este recorrido se volvió a abrir la página nueve veces para obtener una fila vacía.
- Añadir filas sueltas mantenía la repetición. Extender el horario al reservar exigía permisos de reserva. Heredar horas carecía de una fuente fiable. En dos prototipos, copiar el lunes a días vacíos exigió diez acciones y elegir los días por turno exigió quince. Con el atajo de lunes a viernes, esta última opción bajó a siete acciones, además de cuatro horas de inicio o fin. Separar el viernes para una excepción costó una acción adicional.
- Desde Inicio, la [prueba de la semana completa](../../frontend/ssr-regression-clients.test.mjs) verificó en la aplicación y la plantilla que los dos turnos se revisan juntos. Antes de guardar seguía vigente solo el sábado. Tras un guardado había once intervalos y el otro estudio seguía intacto. Al volver por enlace directo se veían los once, sin desbordamiento horizontal.
- En [5eb3d33e](https://github.com/dynamiscode/dynamis-code-apps-template/commit/5eb3d33e5cd0d4f14e79a3f98d7c8578c87fcee5), a 1280 px en la aplicación y en la plantilla, el propietario corrigió un turno incompleto y otro superpuesto. Cambió el fin del turno de la tarde a las 16:00 solo el viernes. En la revisión, la tecla Tab llevó al botón de guardar y la tecla Intro publicó la semana. El lunes se rechazó la reserva de las 12:00 y se aceptó la de las 09:00. En la aplicación, el cierre explícito de todos los días del segundo estudio dejó su horario vacío.
- Cuando otra persona cambió el sábado, la interfaz ofreció comparar el horario actualizado con el borrador de solo lectura. Descartarlo conservó el cambio ajeno. En la aplicación a 1280 px, al interrumpir la respuesta después de guardar, se pudieron comprobar los cinco turnos publicados sin repetir la escritura.
- En la aplicación a ambos anchos, un lector vio el horario sin controles de edición y el nombre largo de un tercer recurso se ajustó a la pantalla. Un miembro con permiso para modificar, pero sin lectura, debió confirmar la sustitución de la semana oculta. Si se revocaba ese permiso antes de confirmar, se mantenían los cinco turnos. El horario oculto no permite detectar cambios simultáneos.
- En la plantilla a 1280 px, al quitar el último turno y pedir la revisión de inmediato apareció una fila vacía en lugar de la confirmación de cierre. [La corrección](https://github.com/dynamiscode/dynamis-code-apps-template/commit/865baf8a61f5d6cb67184f4e1a5e628c03152dd3) evita mover el foco cuando la persona ya pasó a otra acción. La prueba comprueba que se pueda revisar el cierre y descartarlo sin modificar el horario.
- Frecuencia desconocida. Falta observar el primer uso sin instrucciones, un lector de pantalla y el teclado virtual de un teléfono real.

### Inventario de pantallas

| Pantalla | Verificación | Tarea y criterio por comprobar |
| --- | --- | --- |
| Catálogo · `W/catalog` | Carga y ancho | Añadir elemento · Comparar nombre, variantes y precio. Evitar una foto obligatoria. |
| Recursos reservables · `W/scheduling` | [S03.1](#publicar-la-disponibilidad-semanal-de-un-recurso) verificado localmente | Crear recurso · Elegir recurso, zona horaria y disponibilidad. Revisar turnos, excepciones y días cerrados antes de guardar. |
| Reservas de grupo · `W/scheduling?groupSession=…` | [S02.1](#consultar-fichas-antes-de-confirmar-una-reserva) verificado localmente | Revisar un traslado, consultar al cliente o la sesión y regresar a las reservas filtradas. |
| Resumen de dinero · `W/finance/` | Carga y ancho | Exportar a Excel · Saldos por moneda y flujos separados. Anticipar período y filas. |
| Transacciones · `W/transactions` | F05.1 integrado en PR 852 | Registrar movimiento · Buscar y filtrar sin perder totales por moneda. Abrir detalle desde la fila. |
| Cuentas · `W/finance/accounts/` | Carga y ancho | Crear cuenta · Comparar saldo y moneda sin mezclar cuentas archivadas. |
| Detalle de cuenta · `W/finance/accounts/$accountId` | Carga y ancho | Registrar movimiento · Identificar cuenta y saldo. Separar transferencia de ingreso o gasto. |
| Nueva cuenta · `W/finance/accounts/new` | Carga y ancho | Crear cuenta · Moneda y fecha de apertura junto al saldo inicial. |
| Tarjetas · `W/finance/cards/` | Carga y ancho | Añadir tarjeta · Comparar vencimiento y saldo pendiente sin mostrar el número completo. |
| Detalle de tarjeta · `W/finance/cards/$cardId` | Pendiente | Registrar compra · Distinguir compras, pagos y cierre del período. |
| Nueva tarjeta · `W/finance/cards/new` | Carga y ancho | Guardar tarjeta · Nombre identificable y moneda antes de opciones de ciclo. |
| Cierre de caja · `W/finance/closing` | F13.1 · Chrome, propietario, noviembre de 2020. En `0683ee57`, Atrás recuperó el cierre mensual, pero el libro abierto en otra pestaña no ofrecía un enlace de regreso. Con el enlace se recuperaron la cuenta, el mes y el 30 de noviembre, aunque se había escrito el 1 de diciembre sin aplicar el filtro. | Usar el período del cierre consultado como origen. Mantenerlo separado de los filtros editables del libro y de la descarga CSV. |
| Comparación · `W/finance/comparison` | Carga y ancho | Comparar períodos · Alinear períodos, moneda y variación. Identificar períodos incompletos. |
| Deudas y préstamos · `W/finance/debts/` | Carga y ancho | Registrar deuda · Separar quién debe a quién y mostrar capital pendiente. |
| Detalle de deuda · `W/finance/debts/$debtId` | F10.1 · Retorno verificado | Registrar abono · Explicar cuánto queda antes y después de cada abono. |
| Movimiento de deuda · `W/finance/debts/movement` | F10.1 · Salida y dirección contraria | Revisar movimiento · Mostrar dirección del dinero y efecto sobre el capital. |
| Nueva deuda · `W/finance/debts/new` | Carga y ancho | Revisar deuda · Preguntar primero quién presta a quién. |
| Gastos previstos · `W/finance/expected-expenses/` | Carga y ancho | Añadir previsión · Distinguir previsiones de facturas y pagos realizados. |
| Detalle de previsión · `W/finance/expected-expenses/$expenseId` | Pendiente | Revisar previsión · Mostrar frecuencia, próxima fecha y vínculo con la factura. |
| Nueva previsión · `W/finance/expected-expenses/new` | Carga y ancho | Guardar previsión · Anticipar próximas fechas y aclarar que no registra un pago. |
| Vencimientos · `W/finance/obligations` | Carga y ancho | Abrir obligación · Ordenar por vencimiento y enlazar al documento de origen. |
| Por pagar · `W/finance/payables/` | Carga y ancho | Registrar factura · Priorizar vencidas y mostrar el saldo restante. |
| Factura de proveedor · `W/finance/payables/$payableId` | Carga y ancho | Revisar pago · Distinguir total, pagado y pendiente antes de registrar otro pago. |
| Nueva factura · `W/finance/payables/new` | Carga y ancho | Guardar factura · Proveedor, número y vencimiento primero. Evitar duplicados. |
| Situación financiera · `W/finance/position` | Carga y ancho | Elegir fecha de corte · Separar activos y obligaciones por moneda. Señalar datos incompletos. |
| Por cobrar · `W/finance/receivables/` | Carga y ancho | Registrar cuenta por cobrar · Cliente, fecha límite y saldo en una línea de lectura. |
| Detalle de cobro · `W/finance/receivables/$receivableId` | Carga y ancho | Registrar cobro · Diferenciar abono parcial y liquidación. Mostrar saldo restante. |
| Nuevo cobro pendiente · `W/finance/receivables/new` | Carga y ancho | Guardar cuenta por cobrar · Explicar que el dinero todavía no entró. |
| Informes · `W/finance/reports` | Carga y ancho | Descargar CSV · Filtro, período, moneda y alcance de todas las páginas junto a la descarga. |
| Detalle de liquidación · `W/finance/settlements/$settlementId` | Carga y ancho | Ver documento de origen · Relacionar movimiento, documento y fecha efectiva. |
| Proveedores · `W/finance/suppliers/` | Carga y ancho | Nuevo proveedor · Buscar por nombre antes de crear otro registro. |
| Ficha del proveedor · `W/finance/suppliers/$supplierId` | Carga y ancho | Ver facturas · Mostrar contacto y documentos pendientes juntos. |
| Alta de proveedor · `W/finance/suppliers/new` | Carga y ancho | Crear proveedor · Nombre primero. Conservar la factura de origen al volver. |
| Clientes · `W/clients/` | Carga y ancho | Nuevo cliente · Buscar por nombre o correo. Distinguir homónimos antes de abrir. |
| Ficha del cliente · `W/clients/$clientId` | Carga y ancho | Registrar seguimiento · Identidad y próxima acción primero. Separar historial de administración. |
| Permisos de contacto · `W/clients/$clientId_/communication-preferences` | C07.1 · Historial de envíos y regreso verificados | Revisar permiso · Separar finalidad, canal, fecha y procedencia antes de cambiar. |
| Seguimientos · `W/clients/$clientId_/follow-ups` | Carga y ancho | Registrar seguimiento · Próxima fecha arriba y cronología debajo. |
| Mensaje al cliente · `W/clients/$clientId_/messages/new` | Carga y ancho | Revisar mensaje · Destinatario y canal junto al texto. Separar borrador de envío. |
| Alta de cliente · `W/clients/new` | Carga y ancho | Crear cliente · Detectar posibles duplicados sin borrar lo escrito. |
| Resultado del registro · `W/clients/result` | Pendiente | Ver cliente · Distinguir guardado, conflicto y error antes de reintentar. |
| Gestiones · `W/engagements/` | Carga y ancho | Crear gestión · Responsable, etapa y próxima acción en la misma fila. |
| E01.1 · Consultar una gestión desde el tablero antes de moverla | Chrome a 360×800 en español con toque simulado y 1280×800 en inglés con teclado. Frecuencia desconocida | En `0683ee57` la tarjeta no tenía enlace al detalle. En la aplicación, el propietario abrió la última de diez gestiones con nombres largos y volvió al tablero filtrado con la etapa elegida sin cambiar ningún registro. La columna de destino seguía vacía. |
| E01.1 · Solo lectura | Aplicación a 360 px | El miembro abrió la ficha sin controles para mover la gestión. Tras retirar el permiso de lectura, la misma tarjeta abrió una página de gestión no encontrada sin mostrar el contenido. |
| Detalle de gestión · `W/engagements/$engagementId` | Carga y ancho | Actualizar etapa · Mostrar siguiente paso antes del historial y conservar el origen. |
| Acciones pendientes · `W/engagements/actions` | AQ01.1 · Prioridad alta, frecuencia desconocida. Chrome a 360×880 con toque simulado y 1280×880 con teclado | Al caducar la sesión antes de abrir un caso o una reserva, el propietario pudo volver a la cola con categoría, fecha, responsable y página 2 en 0 de 8 pruebas en `0683ee57` y 8 de 8 tras el cambio, entre aplicación y plantilla. Las cuatro reservas conservaron su identificador. |
| AQ01.1 · Recuperación | Verificado en la aplicación a 360 px | Un motivo de 1300 caracteres cabía sin desplazamiento horizontal. Desde una reserva inexistente se pudo volver a una cola vacía. Un miembro sin acceso a los dos registros conservó el enlace de vuelta sin ver el contenido. |
| Tablero de gestiones · `W/engagements/board` | Carga y ancho | Cambiar etapa · Columnas por etapa. Ofrecer menú de cambio además de arrastrar. |
| E01.3 · Vincular un acuerdo desde la cola | Prioridad alta, frecuencia desconocida. Propietario, Chrome a 360×840 con toque simulado y 1280×840 con teclado. | Con 101 archivos disponibles no se podía elegir por nombre en ninguna de las cuatro pruebas de `0683ee57`. En `ecae5911` se pudo buscar en la segunda página, guardar el archivo 101 y volver a la cola filtrada en las cuatro pruebas de aplicación y plantilla. Se comprobó la clave guardada en SQLite. |
| E01.3 · Permisos y recuperación | Aplicación y plantilla | Un editor sin permiso de lectura de archivos no vio el selector. Un ID incorrecto se conservó tras el error y se pudo corregir. Sin archivos disponibles se mantuvo la entrada manual. La búsqueda filtra la página actual de hasta 100 archivos. Cambiar de página puede descartar cambios sin guardar. |
| E01.3 · Nombres largos | Aplicación, `853d3809` | Al solicitar la página 99 se ofreció la última página disponible. Un nombre de 177 caracteres y su ID se ajustaron al ancho de la pantalla sin recortes a 360 y 1280 px. Falta evaluar la elección entre archivos de igual nombre con usuarios. |
| Nueva gestión · `W/engagements/new` | Carga y ancho | Crear gestión · Cliente, etapa inicial y responsable antes de datos adicionales. |
| Casos de revisión · `W/review-cases/` | R01.2 · Alta | Chrome con propietario, 360 × 840 táctil simulado y 1280 × 840 con teclado, aplicación y plantilla con Clientes. Dos clientes, mismo motivo, responsable y próxima acción. En 0683ee57 aparecía un solo texto para dos enlaces en la cola de acciones y en la de casos. En 34d82e44 se distinguían ambos en las ocho comparaciones. |
| Detalle del caso · `W/review-cases/$caseId` | R01.2 · Verificado | Abrir Orchard West por nombre sin consultar el perfil. El panel de la aplicación y la página de la plantilla identificaron al cliente en las cuatro pruebas. La prueba de [acceso condicionado](https://github.com/dynamiscode/dynamis-code-apps-template/blob/34d82e443cbf7827d30657f28f385e78239985be/frontend/ssr-regression-clients.test.mjs#L1565-L1598) comprobó que no aparecieran el otro cliente ni su caso. |
| Resolver caso · `W/review-cases/$caseId_/resolve` | R01.2 · Verificado | La aplicación mostró el cliente en 2 de 2 confirmaciones frente a 0 de 2. Escape conservó la nota sin resolver el caso. La plantilla lo mostró en el formulario de resolución directa en ambos tamaños. A 320 × 840 en español, el nombre con 96 letras seguidas se ajustó al ancho en ambas colas, el panel y la confirmación. Si coinciden también los nombres, aún puede ser necesario revisar el perfil. |
| Nuevo caso · `W/review-cases/new` | Pendiente | Crear caso · Mantener vinculado el registro que originó la revisión. |
| Archivos · `W/files/` | FI01.1 · Retorno | Como propietario, buscar «fixture» y seleccionar el informe de 16 bytes entre dos archivos. Chrome, 360 × 840 con tacto simulado y 1280 × 840 con teclado. |
| Vista de archivo · `W/files/$fileId/` | FI01.1 · Verificado | Abrir por nombre o desde el menú y volver. En 0683ee57 se perdieron filtro y selección en 4 de 4 regresos. En 20993f36 se conservaron en los cuatro y el foco volvió al enlace o menú de origen. |
| Copiar archivo · `W/files/$fileId/copy` | FI01.1 · Cancelación | Cancelar conservó filtro y selección en 2 de 2 regresos frente a 0 de 2. Se reutiliza la entrada del historial de Versiones. Una copia completada sigue abriendo la lista sin filtro. Falta evaluar nombres repetidos. |
| Versiones · `W/files/$fileId/versions` | FI01.2 · Prioridad alta | Tras subir 25 bytes en la plantilla, la pantalla falló en ambos tamaños en 6c6aa74a. Solo recibía filas. Con el contexto privado de la aplicación, [la prueba de carga y regreso](https://github.com/dynamiscode/dynamis-code-apps-template/blob/700c95c26fca3822e9c0d1bf5b36253cddce545c/frontend/ssr-regression.test.mjs#L48-L71) mostró la versión 1 y recuperó el foco. Comprobar también el enlace directo sin lectura y con solo lectura. Solo quien pueda crear debe ver el formulario para añadir versiones. |
| Conversaciones · `W/conversations` | Carga y ancho | Nueva conversación · Historial al lado del hilo. En móvil volver a la misma posición. |
| AI01.1 · Regreso al historial de conversaciones | Prioridad alta. Frecuencia desconocida. | Propietario, Chrome a 360 × 840 con toque simulado y 1280 × 840 con teclado. De 22 conversaciones de prueba se abrió la 21 en la segunda página de la búsqueda «Orchid». En `0683ee57`, Cerrar y Escape dejaban al usuario en Inicio (0/2 regresos). Con la corrección, ambos devolvieron la búsqueda, la página y el foco a la celda del título. Tab llegó al enlace (2/2). La prueba de teclado también pasó en el proyecto generado con IA. No se enviaron mensajes. |
| Fuentes de respuesta · `W/settings/reply-sources` | Carga y ancho | Guardar borrador · Separar contenido en revisión del aprobado. |
| Inicio · `W/` | Carga y ancho | Retomar actividad · Ordenar pendientes por urgencia y enlazar al registro exacto. |
| Elegir espacio · `/` | Pendiente | Abrir espacio · Nombre, rol y último uso juntos. No mezclar empresas. |
| Notificaciones · `/notifications` | Carga y ancho | Abrir origen · Agrupar por fecha y diferenciar las pendientes sin depender del color. |
| Recuperar espacio · `/workspaces/recoverable` | Pendiente | Revisar restauración · Identificar empresa y plazo restante antes de confirmar. |
| Configuración · `W/settings/` | Carga y ancho | Buscar ajuste · Enlaces por tarea y sinónimos habituales. Aislar acciones irreversibles. |
| Datos de empresa · `W/settings/general` | Carga y ancho | Guardar cambios · Nombre y zona horaria con ejemplo de hora local. |
| Monedas · `W/settings/currencies` | Carga y ancho | Añadir moneda · Marcar la predeterminada y explicar qué pasa con importes existentes. |
| Campos de cliente · `W/settings/client-fields` | Carga y ancho | Añadir campo · Previsualizar el formulario y avisar si ya existen datos. |
| Etapas de gestión · `W/settings/engagement-stages` | Carga y ancho | Crear etapa · Previsualizar orden y mostrar gestiones afectadas al archivar. |
| Admisión · `W/settings/intake` | Carga y ancho | Revisar formulario · Separar edición interna y vista pública. Mostrar estado del enlace. |
| Asistente de empresa · `W/settings/ai` | Carga y ancho | Revisar configuración · Distinguir permisos del espacio y preferencias personales. |
| Ajustes de transacciones · `W/settings/transactions/` | Carga y ancho | Elegir ajuste · Separar categorías y métodos de pago con ejemplos. |
| Categorías de gasto · `W/settings/transactions/categories` | Carga y ancho | Crear categoría · Buscar antes de crear. Permitir retorno al gasto en curso. |
| Métodos de pago · `W/settings/transactions/payment-methods` | F11.3 · Chrome a 360 × 840 y 1280 × 840, propietario con cuatro métodos activos. En `0683ee57`, al validar el nombre se perdía el primer envío en ambos tamaños. Con el ajuste se guardó una sola vez al primer toque o con Intro. El nombre largo se ajustó a la tarjeta y se pudo corregir un duplicado. | Desde un gasto de 42,35, añadir en el formulario devolvió el foco al método seleccionado. Desde Administrar opciones, cerrar la pestaña de ajustes, actualizar y elegir el nuevo método conservó importe y descripción. Mantener ambas entradas para crear y administrar. |
| Miembros · `W/settings/members` | I02.1 · Aplicación y plantilla a 360 y 1280 px en `d9282429` | Revisar roles desde la persona y volver a la lista. Conservar invitación y gestión de administrador por separado. |
| Invitaciones · `W/settings/invitations` | Carga y ancho | Invitar persona · Correo, rol y estado. Evitar duplicar invitaciones pendientes. |
| Roles · `W/settings/roles` | I02.1 · Aplicación y plantilla a 360 y 1280 px en `d9282429` | Abrir titulares desde el recuento y revisar un solo cambio. Editar la definición desde el nombre. |
| Permisos del rol · `W/settings/roles/$roleId` | Carga y ancho | Revisar cambios · Agrupar por tarea y mostrar diferencias antes de guardar. |
| Transferir propiedad · `W/settings/ownership` | Carga y ancho | Revisar transferencia · Identificar al sucesor y explicar cuándo cambian los permisos. |
| Aprovisionamiento · `W/settings/provisioning` | Carga y ancho | Revisar estado · Mostrar sincronización, errores y próximo paso sin jerga innecesaria. |
| Correo de empresa · `W/settings/email` | Carga y ancho | Revisar correo · Mostrar remitente y estado de entrega con instrucciones de corrección. |
| Correos de admisión · `W/settings/authorities/intake-email` | Carga y ancho | Revisar envío · Explicar requisitos pendientes antes de habilitar envíos. |
| Entrega de recordatorios · `W/settings/authorities/reminders` | Carga y ancho | Revisar entrega · Diferenciar autorización de envío y programación. |
| Recordatorios de cobro · `W/settings/receivable-reminders` | Carga y ancho | Revisar plantilla · Previsualizar destinatarios, hora y contenido antes de activar. |
| Auditoría · `W/settings/audit` | Carga y ancho | Filtrar eventos · Mostrar quién cambió qué y cuándo. Desplegar diferencias al abrir. |
| Exportación del espacio · `W/settings/export` | Carga y ancho | Preparar exportación · Explicar alcance y disponibilidad antes de descargar. |
| Exportación de archivos · `W/settings/files/export` | Carga y ancho | Ver archivos disponibles · Lista con tamaño, estado y descarga por archivo. |
| Eliminar espacio · `W/settings/deletion` | Carga y ancho | Revisar consecuencias · Identificar la empresa y ofrecer salida segura antes de confirmar. |
| Stripe · `W/settings/stripe` | Carga y ancho | Revisar conexión · Identificar cuenta vinculada y estado. Explicar fallos de conexión. |
| Tokens de API · `W/settings/tokens` | Carga y ancho | Crear token · Mostrar finalidad y permisos antes de generar. Ocultar secretos después. |
| Tokens de miembros · `W/settings/member-tokens` | Carga y ancho | Revisar token · Identificar propietario y alcance sin revelar valores secretos. |
| Webhooks · `W/settings/webhooks/` | Carga y ancho | Añadir destino · Mostrar estado y último intento sin exponer credenciales. |
| Entregas de webhook · `W/settings/webhooks/$webhookId/deliveries` | Pendiente | Ver intento · Ordenar por hora y distinguir errores de entregas exitosas. |
| Límites por espacio · `/admin/workspace-allowances` | Pendiente | Revisar límite · Identificar la empresa y el límite vigente antes de editar. |
| Espacios administrados · `W/settings/managed-workspaces/` | Carga y ancho | Abrir espacio · Nombre de empresa y alcance siempre visibles. |
| Conexiones administradas · `W/settings/managed-workspaces/$targetId/connections` | Pendiente | Revisar conexión · Mostrar claramente las dos empresas vinculadas. |
| Funciones del espacio · `W/settings/managed-workspaces/$targetId/features` | Pendiente | Revisar cambios · Mostrar dependencias y consecuencias de desactivar. |
| Accesos delegados · `W/settings/managed-workspaces/$targetId/grants` | Pendiente | Revisar acceso · Quién tiene acceso, a qué y hasta cuándo. |
| Plantillas de gestión · `W/settings/managed-workspaces/presets/` | Carga y ancho | Ver plantilla · Resumir funciones y permisos incluidos. |
| Aplicar plantilla · `W/settings/managed-workspaces/presets/apply/$targetId` | Pendiente | Comparar cambios · Mostrar diferencias por empresa antes de confirmar. |
| Invitar con plantilla · `W/settings/managed-workspaces/presets/invitations/new` | Carga y ancho | Revisar invitación · Verificar destinatario, empresa y permisos heredados. |
| Mi perfil · `/account/` | Carga y ancho | Editar perfil · Mostrar identidad y preferencias antes de seguridad. |
| Preferencias de IA · `/account/ai` | Carga y ancho | Revisar preferencias · Explicar qué cambia para esta persona y qué controla la empresa. |
| Idioma · `/account/language` | Carga y ancho | Guardar idioma · Vista previa de fecha e importe antes de confirmar. |
| Seguridad · `/account/security` | Carga y ancho | Revisar métodos · Mostrar estado y métodos de recuperación sin revelar secretos. |
| Sesiones · `/account/sessions` | Carga y ancho | Revisar sesión · Distinguir este dispositivo y la última actividad antes de cerrar. |
| Verificar correo · `/account/verify-email/$token` | Pendiente | Verificar dirección · Indicar si el enlace venció y cómo pedir otro. |
| Inicio de sesión · `/login` | Pendiente | Entrar · Credenciales y recuperación visibles. Volver a la tarea inicial. |
| Segundo factor · `/mfa` | Pendiente | Verificar · Enfocar el código y ofrecer recuperación junto al campo. |
| Autorizar aplicación · `/oauth/authorize` | Pendiente | Revisar permisos · Identificar aplicación y alcance. Dar igual visibilidad a rechazar. |
| Recuperar contraseña · `/password-reset` | Pendiente | Solicitar enlace · Explicar el siguiente paso sin revelar si existe la cuenta. |
| Nueva contraseña · `/password-reset/$token` | Pendiente | Guardar contraseña · Reglas antes del campo y recuperación si caducó el enlace. |
| Primera configuración · `/setup` | Pendiente | Crear cuenta inicial · Pedir solo los datos indispensables para comenzar. |
| Invitación · `/invitations/$token` | Pendiente | Revisar invitación · Mostrar empresa, cuenta y rol antes de aceptar. |
| Verificar invitación · `/invitations/$token/verify` | Pendiente | Verificar correo · Indicar el correo de destino parcialmente oculto. |
| Retomar invitación · `/invitations/continue` | Pendiente | Continuar · Conservar la empresa elegida tras iniciar sesión. |
| Invitación administrada · `/managed-invitations/$token` | Pendiente | Revisar vínculo · Explicar quién administrará qué espacio. |
| Retomar administración · `/managed-invitations/continue` | Pendiente | Continuar · Mantener el contexto del espacio y la cuenta. |
| Verificar administrador · `/managed-invitations/verify/$token` | Pendiente | Verificar identidad · Distinguir este paso de aceptar el acceso. |
| Mis reservas · `/my-bookings` | Pendiente | Ver reserva · Próxima cita primero, con hora local y recurso. |
| Accesos de cliente · `/customer-grants` | Pendiente | Ver acceso · Diferenciar empresas y permisos de las cuentas internas. |
| Formulario público · `/intake/$token` | Pendiente | Enviar datos · Mostrar quién recibe los datos y mantener campos tras un error. |
| Admisión por enlace · `/intake_` | Pendiente | Continuar · Validar el enlace antes de pedir datos. Ofrecer una salida si caducó. |
| Cancelar suscripción · `/unsubscribe/$token` | Pendiente | Confirmar baja · Especificar qué mensajes se dejarán de recibir. |
| Baja por enlace · `/unsubscribe_` | Pendiente | Revisar suscripción · Mostrar resultado sin exigir iniciar sesión. |
| Correo del cliente · `/verify-client-email/$workspaceId` | Pendiente | Verificar dirección · Confirmar empresa y destinatario antes de continuar. |

## C07.1 · Consultar los envíos sin perder la búsqueda de clientes

En Chrome, un propietario abrió Clientes con el filtro `q=River`, eligió a Ada River entre dos registros de prueba y activó «Ver historial de envíos». La prueba cubrió la aplicación y el proyecto generado con Clientes, a 360 × 840 con toque simulado y 1280 × 840 con Intro.

- **Antes, 0683ee57.** Ninguno de los cuatro intentos abrió el historial. La ficha volvió a cargarse porque la dirección añadía la ruta del historial dentro del filtro de regreso. Una prueba que entraba directamente en la ficha sin filtro omitía el fallo.
- **Después, 554e2700.** En los cuatro recorridos se abrió el historial vacío sin desbordamiento horizontal. «Volver a Ada River» y «Volver a clientes» recuperaron la búsqueda original sin repetirla. No se envió correo.
- **Criterio.** Construir la ruta del destino antes de añadir los parámetros. Conservar la búsqueda como un solo valor codificado permite volver desde ambas vistas del historial sin guardar preferencias nuevas ni depender del historial del navegador. Las decisiones de contacto siguen requiriendo una acción explícita y los permisos existentes.

La prueba `SSR client email dispatch history, access and preference draft retention` comprueba el regreso desde un historial con envíos. Quedan sin medir la frecuencia real del fallo y el descubrimiento del enlace sin instrucciones.
