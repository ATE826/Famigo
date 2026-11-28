import test from 'node:test';
import assert from 'node:assert/strict';
import {operationToApi,mapOperation} from '../../../frontend/src/api/mappers.js';
import {activePlanId} from '../../../frontend/src/utils/plans.js';
import {parseReceipt} from '../../../frontend/src/utils/receipt.js';
const base={type:'expense',category:'Продукты',amount:1250.75,date:'2026-11-28'};
test('UI to API',() => {
  const op=operationToApi(base);
  assert.equal(op.amount,125075);
  assert.equal(op.category,'groceries');
  assert.equal(op.occurredOn,base.date)});

test('API to UI',() => {
  const op=mapOperation({...operationToApi(base),id:'t1',userId:'u1'});
  assert.equal(op.amount,1250.75);
  assert.equal(op.category,'Продукты');
  assert.equal(op.who,'u1')});

test('receipt accepted',() => assert.deepEqual(
  parseReceipt('t=20261128T1830&s=1250.75'),{amount:1250.75,date:'28.11.2026'}));
test('receipt rejected',()=>assert.equal(parseReceipt('s=0'),null));
const at=new Date('2026-11-28T12:00:00Z');
test('subscription expires at boundary',()=>assert.equal(activePlanId(
  {planId:'premium',renewsAt:at.toISOString()},at),'free'));
test('subscription active until boundary',()=>assert.equal(activePlanId(
  {planId:'premium',renewsAt:'2026-11-28T12:00:01Z'},at),'premium'));
