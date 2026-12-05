import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const source = readFileSync(new URL('../web/static/js/app-core.js', import.meta.url), 'utf8');
const context = vm.createContext({});
vm.runInContext(source.slice(source.indexOf('function getDepartmentDisplayName('), source.indexOf('function toggle(')), context);

const secondary = { id: 7, name: '质量与运维部' };
const primary = { id: 92, name: 'Syslab测试', full_path: '公司/质量与运维部/Syslab测试' };

test('a user with multiple departments displays the primary department regardless of membership order', () => {
  const user = { department_id: 92, departments: [secondary, primary] };
  assert.equal(context.getUserDepartmentName(user), '公司/质量与运维部/Syslab测试');
});

test('the loaded primary department takes precedence over other memberships', () => {
  const user = { department_id: 92, department: primary, departments: [secondary] };
  assert.equal(context.getUserDepartmentName(user), '公司/质量与运维部/Syslab测试');
});

test('asset department follows a primary department change while keeping pending recipients ahead of current owners', () => {
  const owner = { department_id: 92, departments: [secondary, primary] };
  const asset = { responsible_user: owner, responsible_department: secondary };
  assert.equal(context.getAssetDepartmentInfo(asset).departmentDisplay, '公司/质量与运维部/Syslab测试');
  owner.department_id = 7;
  assert.equal(context.getAssetDepartmentInfo(asset).departmentDisplay, '质量与运维部');
  asset.pending_user = { department_id: 92, departments: [secondary, primary] };
  assert.equal(context.getAssetDepartmentInfo(asset).departmentDisplay, '公司/质量与运维部/Syslab测试');
});

test('secondary departments remain searchable even when only the primary department is displayed', () => {
  const user = { department_id: 92, departments: [{ id: 5, name: '销售部' }, primary] };
  assert.match(context.buildUserSearchText(user), /销售部/);
  assert.match(context.buildUserSearchText(user), /syslab测试/);
});

test('department display falls back for older payloads and assets without a person', () => {
  assert.equal(context.getUserDepartmentName({ departments: [secondary] }), '质量与运维部');
  assert.equal(context.getUserDepartmentName({ department: primary }), '公司/质量与运维部/Syslab测试');
  assert.equal(context.getAssetDepartmentInfo({ responsible_department: secondary }).departmentDisplay, '质量与运维部');
  assert.equal(context.getUserDepartmentName(null), '');
});
