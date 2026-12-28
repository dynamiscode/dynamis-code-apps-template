export const AI_RISK = {
  en: {
    riskOrdinary: 'Ordinary action', riskHigh: 'High-risk action', riskUnclassified: 'Unclassified action',
    riskCategoryDestructive: 'destructive', riskCategoryIrreversible: 'irreversible', riskCategoryFinancial: 'financial',
    riskCategoryExternalDelivery: 'external delivery', riskCategoryCredentials: 'credentials',
    riskCategoryAccessPolicy: 'access policy', riskCategorySecurityControls: 'security controls',
  },
  es: {
    riskOrdinary: 'Acción ordinaria', riskHigh: 'Acción de alto riesgo', riskUnclassified: 'Acción no clasificada',
    riskCategoryDestructive: 'destructiva', riskCategoryIrreversible: 'irreversible', riskCategoryFinancial: 'financiera',
    riskCategoryExternalDelivery: 'entrega externa', riskCategoryCredentials: 'credenciales',
    riskCategoryAccessPolicy: 'política de acceso', riskCategorySecurityControls: 'controles de seguridad',
  },
}

export function aiRiskLabel(labels: typeof AI_RISK.en, { riskClass, riskCategory }: { riskClass?: string; riskCategory?: string }) {
  const risk = riskClass === 'high_risk' ? labels.riskHigh
    : riskClass === 'ordinary' ? labels.riskOrdinary
      : !riskClass || riskClass === 'unclassified' ? labels.riskUnclassified : riskClass
  if (!riskCategory) return risk
  const categories: Record<string, string> = {
    financial: labels.riskCategoryFinancial,
    destructive: labels.riskCategoryDestructive,
    irreversible: labels.riskCategoryIrreversible,
    external_delivery: labels.riskCategoryExternalDelivery,
    credentials: labels.riskCategoryCredentials,
    access_policy: labels.riskCategoryAccessPolicy,
    security_controls: labels.riskCategorySecurityControls,
  }
  const category = Object.hasOwn(categories, riskCategory) ? categories[riskCategory] : riskCategory
  return `${risk} (${category})`
}
