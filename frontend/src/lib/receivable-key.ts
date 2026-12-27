export const receivableKey = (key: string) => /^\d+$/.test(key) ? 'key:' + key : key
