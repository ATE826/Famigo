import test from 'node:test';
import assert from 'node:assert/strict';
import { operationToApi, mapOperation } from '../../../frontend/src/api/mappers.js';
import { parseReceipt } from '../../../frontend/src/utils/receipt.js';
import { activePlanId } from '../../../frontend/src/utils/plans.js';

const input = { type: 'expense', category: 'Продукты',
  amount: 1250.75, date: '2026-11-28' };
const now = new Date('2026-11-28T12:00:00Z');
const plan = { planId: 'premium', renewsAt: now.toISOString() };

test('М1. Расход в формате API', () => {
  const op = operationToApi(input);
  assert.equal(op.amount, 125075);
  assert.equal(op.category, 'groceries');
  assert.equal(op.occurredOn, input.date);
});
test('М2. Отображение ответа API', () => {
  const op = mapOperation({ ...operationToApi(input), userId: 'u1' });
  assert.equal(op.amount, 1250.75);
  assert.equal(op.category, 'Продукты');
  assert.equal(op.who, 'u1');
});
test('М3. Сумма и дата из чека', () => {
  assert.deepEqual(parseReceipt('t=20261128T1830&s=1250.75'),
    { amount: 1250.75, date: '28.11.2026' });
});
test('М4. Отсутствующая дата и нулевая сумма', () => {
  assert.equal(parseReceipt('s=1250.75'), null);
  assert.equal(parseReceipt('t=20261128T1830&s=0'), null);
});
test('М5. В момент истечения', () => {
  assert.equal(activePlanId(plan, now), 'free');
});
test('М6. За секунду до истечения', () => {
  const before = new Date(now.getTime() - 1000);
  assert.equal(activePlanId(plan, before), 'premium');
});