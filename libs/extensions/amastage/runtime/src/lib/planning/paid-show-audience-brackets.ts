// Read-only presentation of AMAStage’s paid audience brackets. Checkout uses the server-verified tier.
export const paidShowAudienceBrackets = [
  { id: '0', label: 'Up to 999', single: 19, roomPersonMinutes: 600 },
  { id: '1', label: '1,000–9,999', single: 29, roomPersonMinutes: 1200 },
  { id: '2', label: '10,000–99,999', single: 39, roomPersonMinutes: 1800 },
  { id: '3', label: '100,000–999,999', single: 49, roomPersonMinutes: 2400 },
  {
    id: '4',
    label: '1,000,000–9,999,999',
    single: 59,
    roomPersonMinutes: 3000,
  },
  { id: '5', label: '10,000,000+', single: 69, roomPersonMinutes: 3600 },
] as const;

export function paidShowAudienceBracket(tier: string) {
  return paidShowAudienceBrackets.find((bracket) => bracket.id === tier);
}
