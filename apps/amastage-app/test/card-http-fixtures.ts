import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const testdata = join(process.cwd(), 'backend/api4amastage/testdata');

export function cardFixture(name: string): { status: number; body: unknown } {
  return JSON.parse(
    readFileSync(join(testdata, 'contract', name + '.json'), 'utf8'),
  );
}

export function cardExchanges(): {
  Name: string;
  Method: string;
  Route: string;
  Request?: unknown;
  Status: number;
  Response: unknown;
}[] {
  return JSON.parse(
    readFileSync(join(testdata, 'card-provider', 'exchanges.json'), 'utf8'),
  );
}
