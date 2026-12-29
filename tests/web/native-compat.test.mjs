import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';

const src = readFileSync(new URL('../../kindle-server/web/app-sync.js', import.meta.url),'utf8');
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

test('局域网同步显示每台设备未完成项，应用后清掉旧笔记和书架缓存', async () => {
  const result = {ok:true, syncedPeers:2, localReading:{applied:true,hint:'笔记未确认同步完整'}, outcomes:[
    {ok:true, deviceName:'甲', deferredOriginals:4, deferredLocal:1, keptShelfOrder:true},
    {ok:true, deviceName:'乙', readingHint:'开源阅读运行中'}
  ]};
  let text, refresh = 0;
  const ctx = {
    S:{tab:3, notesHub:{stale:true}}, shelfData:{until:999}, lanRunController:null, AbortController,
    document:{getElementById:()=>({append:el=>{text=el.textContent;}}), createElement:()=>({style:{}})},
    showSyncProgress(){}, renderSyncPeers(){}, openConfirm(){}, refreshStatus(){},
    loadSyncPanel(){}, loadReadingStats(force){if (force) refresh++;},
    fetch:async()=>({ok:true}), readSyncResult:async()=>result,
    toast(msg){assert.fail(msg);}
  };
  const run = vm.runInNewContext(src.slice(src.indexOf('function lanSyncNotice('),src.indexOf('/* WebDav Config */'))+'\nexecuteSyncRun',ctx);
  await run([], 'auto');
  assert.match(text,/本机\n笔记未确认/);
  assert.match(text,/甲\n已同步，书架排序有冲突，已各自保留\n本机新增 1 项按需下载书目\n对端新增 3 项按需下载书目/);
  assert.match(text,/乙\n开源阅读运行中/);
  assert.match(text,/保存离线副本/);
  assert.equal(ctx.S.notesHub,null);
  assert.equal(ctx.shelfData.until,0);
  assert.equal(refresh,1);
});

test('按需下载、空阅读记录和主动关闭同步不弹出未完成提示', async () => {
  let result, localReading, outcome;
  const ctx = {
    S:{tab:3}, shelfData:{}, lanRunController:null, AbortController,
    document:{getElementById:()=>({})}, showSyncProgress(){}, renderSyncPeers(){},
    refreshStatus(){}, loadSyncPanel(){}, loadReadingStats(){},
    fetch:async()=>({ok:true}), readSyncResult:async()=>({ok:true,syncedPeers:1,localReading,outcomes:[outcome]}),
    toast(msg,level){result={msg,level}}, openConfirm(){assert.fail('unexpected warning')}
  };
  const run = vm.runInNewContext(src.slice(src.indexOf('function lanSyncNotice('),src.indexOf('/* WebDav Config */'))+'\nexecuteSyncRun',ctx);
  outcome = {ok:true,deferredOriginals:5,deferredLocal:5};
  await run([], 'auto');
  assert.equal(result.level,'ok');
  assert.match(result.msg,/按需下载/);
  outcome = {ok:true,deviceName:'甲',summary:'同步完成'};
  for (localReading of [{applied:true},{applied:false,disabled:true}]) {
    result = null;
    await run([], 'auto');
    assert.deepEqual(result,{msg:'甲：同步完成',level:'ok'});
  }
});
