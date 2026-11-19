export interface CreditOffer {
  units: number;
  amountMinor: number;
  currency: string;
}

export interface QuestionCreditDraft {
  questionID: string;
  requestID: string;
  offer: CreditOffer;
  orderID?: string;
}

export function validCreditOffer(
  offer: CreditOffer | undefined,
): offer is CreditOffer {
  return (
    !!offer &&
    offer.currency === 'EUR' &&
    Number.isSafeInteger(offer.units) &&
    offer.units >= 50 &&
    Number.isSafeInteger(offer.amountMinor) &&
    offer.amountMinor / 10 === offer.units
  );
}

interface DraftScope {
  user: string;
  code: string;
  stamp: string;
}

function key(scope: DraftScope) {
  return (
    'askstage.question-credit.' +
    JSON.stringify([scope.user, scope.code, scope.stamp])
  );
}

export function readCreditDraft(
  scope: DraftScope,
): QuestionCreditDraft | undefined {
  try {
    const text = sessionStorage.getItem(key(scope));
    if (!text) return;
    const d = JSON.parse(text) as QuestionCreditDraft;
    if (
      !validCreditOffer(d.offer) ||
      typeof d.questionID !== 'string' ||
      !/^q_[a-zA-Z0-9]{18}$/.test(d.questionID) ||
      typeof d.requestID !== 'string' ||
      !/^[a-f0-9-]{36}$/.test(d.requestID) ||
      (d.orderID !== undefined && !validCreditOrderID(d.orderID))
    )
      return;
    return d;
  } catch {
    return;
  }
}

export function validCreditOrderID(id: unknown): id is string {
  return typeof id === 'string' && /^[a-zA-Z0-9_-]{1,160}$/.test(id);
}

export function saveCreditDraft(
  scope: DraftScope,
  draft: QuestionCreditDraft | undefined,
) {
  if (draft) sessionStorage.setItem(key(scope), JSON.stringify(draft));
  else sessionStorage.removeItem(key(scope));
}
