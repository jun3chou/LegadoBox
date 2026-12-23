import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';

const src = readFileSync(new URL('../../kindle-server/web/app.js', import.meta.url),'utf8');
test('原生同步反馈区分冲突、空操作和分项失败', () => {
  const outcome = vm.runInNewContext(src.slice(src.indexOf('function webDavOutcome('),src.indexOf('async function runManualWebDavSync(')) + '\nwebDavOutcome');
  for (const [input,part] of [
    [{annotations:{status:'partial',skipped:1}},'标注'],
    [{readingStats:{status:'failed'}},'阅读时长'],
    [{status:'synced',shelfData:{status:'deferred'}},'分组'],
    [{coversFailed:true},'封面'],[{status:'no_content'},'未开启'],
    [{status:'disabled'},'关闭'],[{status:'unconfigured'},'尚未配置'],[{conflicts:2},'2 本书有进度冲突']
  ]) {
    const [text,level] = outcome(input);
    assert.notEqual(level,'ok');
    assert.ok(text.includes(part),text);
  }
  const [text, level] = outcome({status:'synced', conflicts:2, missingLocal:1});
  assert.equal(level, 'warn');
  assert.match(text, /开源阅读.*1 本缺少本地文件/);
  assert.doesNotMatch(text, /书籍详情/);
  assert.equal(outcome({status:'synced'})[1],'ok');
});
