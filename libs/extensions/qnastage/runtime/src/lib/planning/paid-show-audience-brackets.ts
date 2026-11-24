// Read-only presentation of QnAStage’s paid audience brackets. Checkout uses the server-verified tier.
export const paidShowAudienceBrackets = [
  { id: '0', label: 'Up to 999', single: 19, monthly: 8, roomPersonMinutes: 300 },
  { id: '1', label: '1,000+', single: 24, monthly: 12, roomPersonMinutes: 600 },
  { id: '2', label: '10,000+', single: 29, monthly: 16, roomPersonMinutes: 900 },
  {
    id: '3',
    label: '100,000+',
    single: 34,
    monthly: 20,
    roomPersonMinutes: 1200,
  },
  { id: '4', label: '1M+', single: 39, monthly: 24, roomPersonMinutes: 1500 },
  { id: '5', label: '10M+', single: 44, monthly: 28, roomPersonMinutes: 1800 },
] as const;

export function paidShowAudienceBracket(tier: string) {
  return paidShowAudienceBrackets.find((bracket) => bracket.id === tier);
}
