import { createLabels } from './locale'

export const REVIEW_CASE_LABELS = createLabels({
  chooseClient: 'Choose a client',
  unavailable: 'Case unavailable', denied: 'You cannot view this case.', deniedWorkspace: 'You cannot view cases in this workspace.',
  title: 'Review cases', detail: 'Review case', status: 'Status', assignee: 'Assignee', all: 'All', open: 'Open', resolved: 'Resolved', apply: 'Apply filters',
  empty: 'No cases match these filters.', nextAction: 'Next action', you: 'You', noAssignee: 'Unavailable', pages: 'Case pages', previous: 'Previous', next: 'Next',
  backCases: 'Back to cases', backCase: 'Back to case', backClient: 'Back to client', returnClient: 'Return to client', source: 'View source entry',
  client: 'Client', reason: 'Reason', state: 'State', resolution: 'Resolution', resolve: 'Resolve case', create: 'Create review case', createButton: 'Create case',
  sourceLinked: 'Source: linked client timeline entry', openClient: 'Open a client to create a case.', cannotCreate: 'You cannot create a case for this client.',
  noEligible: 'No authorized assignee is available for this client.', cannotResolve: 'You cannot resolve this case.', saving: 'Saving…', notSaved: 'The review case was not saved.', conflict: 'The case changed. Review it and try again.', invalid: 'Check your details and try again.',
}, {
  chooseClient: 'Elegir cliente',
  unavailable: 'Caso no disponible', denied: 'No puedes ver este caso.', deniedWorkspace: 'No puedes ver casos en este espacio de trabajo.',
  title: 'Casos de revisión', detail: 'Caso de revisión', status: 'Estado', assignee: 'Responsable', all: 'Todos', open: 'Abierto', resolved: 'Resuelto', apply: 'Aplicar filtros',
  empty: 'No hay casos que coincidan con estos filtros.', nextAction: 'Próxima acción', you: 'Tú', noAssignee: 'No disponible', pages: 'Páginas de casos', previous: 'Anterior', next: 'Siguiente',
  backCases: 'Volver a los casos', backCase: 'Volver al caso', backClient: 'Volver al cliente', returnClient: 'Volver al cliente', source: 'Ver entrada de origen',
  client: 'Cliente', reason: 'Motivo', state: 'Estado', resolution: 'Resolución', resolve: 'Resolver caso', create: 'Crear caso de revisión', createButton: 'Crear caso',
  sourceLinked: 'Origen: entrada vinculada de la cronología del cliente', openClient: 'Abre un cliente para crear un caso.', cannotCreate: 'No puedes crear un caso para este cliente.',
  noEligible: 'No hay una persona autorizada para este cliente.', cannotResolve: 'No puedes resolver este caso.', saving: 'Guardando…', notSaved: 'No se guardó el caso de revisión.', conflict: 'El caso cambió. Revísalo e inténtalo de nuevo.', invalid: 'Revisa los datos e inténtalo de nuevo.',
})
