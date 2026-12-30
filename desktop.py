from native import *
import threading,queue
from contextlib import contextmanager
APP=next((Path('/Applications')/name for name in ('Codex.app','ChatGPT.app') if (Path('/Applications')/name/'Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex').is_file()),None)
EXE=APP/'Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex' if APP else None
@contextmanager
def server(env=None,cwd=HOME):
    if not EXE:raise ValueError('未找到桌面版内置 Codex')
    p=sp.Popen([EXE,'app-server'],cwd=cwd,env=env,stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.DEVNULL)
    out=queue.Queue();notes=queue.Queue()
    def drain():
        try:
            for line in p.stdout:
                try:
                    x=json.loads(line)
                    if 'id' in x and 'method' not in x:out.put(x)
                    if x.get('method') in ('turn/completed','item/completed') or 'import' in x.get('method','').lower():notes.put(x)
                except ValueError:pass
        finally:out.put(None)
    threading.Thread(target=drain,daemon=True).start()
    i=0
    def rpc(method,**kw):
        nonlocal i
        i+=1
        req=dict(method=method,params=kw,jsonrpc='2.0')
        if method!='initialized':req.update(id=i)
        p.stdin.write(json.dumps(req).encode()+b'\n');p.stdin.flush()
        if method=='initialized':return
        try:r=out.get(timeout=32)
        except queue.Empty:raise ValueError(method+' 超时，请检查收据')
        if not r or r.get('id')!=i:raise ValueError('桌面服务未响应')
        if 'error' in r:
            msg=r['error'].get('message','').lower()
            hints=[w for w in ('not found','not supported','invalid','missing','no rollout','not initialized','project','permission','unknown','requires','already exists','not enabled','not materialized') if w in msg]
            raise ValueError(method+' '+str(r['error']['code'])+' '+' '.join(hints))
        return r['result']
    try:
        info=rpc('initialize',clientInfo=dict(name='sessionrelay',version='3'),capabilities=dict(experimentalApi=True))
        rpc('initialized')
        rpc.notes=notes
        yield rpc
    finally:
        p.stdin.close()
        try:p.wait(2)
        except sp.TimeoutExpired:p.terminate()
def projects(rpc):
    cursor=None
    while True:
        page=rpc('project/list',limit=100,cursor=cursor)
        yield from page['data']
        cursor=page.get('nextCursor')
        if not cursor:break
def match(rpc,cwd):
    result=[p for p in projects(rpc) if any(Path(r['path']).resolve()==Path(cwd).resolve() for r in p['roots'])]
    if len(result)>1:raise ValueError('多个同目录项目，请在 Codex 内确认')
    return result[0] if result else None
def candidates(rpc,cwd):
    return [x for x in projects(rpc) if any(Path(r['path']).resolve()==cwd for r in x['roots'])]
def request_workspace(cwd):
    if not APP or not cwd.is_dir():raise ValueError('请确认桌面应用与项目目录')
    sp.run(['/usr/bin/open','-a',str(APP),str(cwd)],check=True,timeout=10)
def register(cwd,progress,remember=None,check=lambda:None):
    with server() as rpc:before=candidates(rpc,cwd)
    progress('打开项目目录 · 请在 Codex 中核对并确认文件夹信任')
    check()
    ids={x['id'] for x in before}
    request_workspace(cwd)
    end=time.monotonic()+160
    # When a remembered ID was deleted, every pre-existing ID may be an orphan.
    # Never treat an old singleton as successful registration in this case.
    while time.monotonic()<end:
        check()
        time.sleep(1)
        with server() as rpc:after=candidates(rpc,cwd)
        check()
        added=[x for x in after if x['id'] not in ids]
        if len(added)==1:return added[0]
        if len(added)>1:break
        if isinstance(remember,str):
            if remember in ids:
                exact=[x for x in after if x['id']==remember]
                if len(exact)==1:return exact[0]
        elif isinstance(remember,set):
            registered=[x for x in after if x['id'] not in remember]
            if len(registered)==1:return registered[0]
            if len(registered)>1:break
        elif len(after)==1:return after[0]
        elif len(after)>1:break
    raise ValueError('项目未登记或有多个匹配项。请在 Codex 的「项目」中确认目录后重试。未写入新会话。')

def listed(rpc,sid,projectID):
    return any(x['id']==sid for x in rpc('thread/list',includedThreadIds=[sid],projectId=projectID,modelProviders=[],currentAccountOnly=True,limit=10)['data'])


import tempfile
def inspect_thread(rpc,sid,cwd):
    t=rpc('thread/read',threadId=sid,includeTurns=False)['thread']
    if Path(t['cwd']).resolve()!=Path(cwd).resolve():raise ValueError('桌面线程目录与收据不一致')
    return t
def verify(rpc,sid,cwd,pid,expected=None):
    t=inspect_thread(rpc,sid,cwd)
    membership=t.get('projectId')==pid and listed(rpc,sid,pid)
    turns=rpc('thread/read',threadId=sid,includeTurns=True)['thread']['turns']
    if expected:
        actual=[]
        for turn in turns:
            for x in turn['items']:
                if x['type']=='userMessage':actual.append(('user',''.join(v.get('text','') for v in x['content'])))
                elif x['type']=='agentMessage':actual.append(('assistant',x['text']))
        if actual[:len(expected)]!=expected:raise ValueError('历史角色、顺序或正文不一致，请检查已生成的副本')
    return dict(projectID=pid,listed=membership,visibleTurns=len(turns),path=t['path'])
def adopt(cwd,items,title,update,progress,remember=None,check=lambda:None):
    cwd=Path(cwd).resolve()
    with tempfile.TemporaryDirectory(prefix='EasySession-') as d:
        stage=Path(d).resolve()/'.claude'
        env=dict(os.environ,HOME=str(stage.parent),CODEX_HOME=str(HOME/'.codex'),CLAUDE_CONFIG_DIR=str(stage))
        proj=register(cwd,progress,remember,check)
        progress('核对工作区')
        with server(env) as rpc:
            update(projectID=proj['id'],workspaceRequested=True)
            progress('转换已选择的消息')
            p=claude(cwd,items,lambda *_:None,staging=stage/'projects')
            detail=dict(sessions=[dict(path=str(p),cwd=str(cwd),title=title)],plugins=[],skills=[],mcpServers=[],hooks=[],subagents=[],commands=[],memory=[])
            progress('导入 Codex 历史')
            update(submitted=True)
            imp=rpc('externalAgentConfig/import',migrationItems=[dict(itemType='SESSIONS',description='EasySession',cwd=None,details=detail)],source='sessionrelay')
            update(importID=imp['importId'])
            end=time.monotonic()+45
            sid=None
            while True:
                try:n=rpc.notes.get(timeout=max(0,end-time.monotonic()))
                except queue.Empty:raise ValueError('导入待核验，请保留收据')
                if n['params'].get('importId')!=imp['importId']:continue
                for group in n['params']['itemTypeResults']:
                    for s in group['successes']:
                        if s.get('source')==str(p):
                            sid=str(uuid.UUID(s['target']))
                            update(id=sid)
                if n['method'].endswith('completed'):break
            if not sid:raise ValueError('桌面版未接受此次导入')
            progress('关联项目和标题')
            t=inspect_thread(rpc,sid,cwd)
            update(path=t['path'])
            rpc('thread/metadata/update',threadId=sid,projectId=proj['id'])
            rpc('thread/name/set',threadId=sid,name=title)
    progress('核验项目列表与可见轮次')
    with server() as rpc:
        check=verify(rpc,sid,cwd,proj['id'],items)
        update(**check)
        if not check['listed'] or not check['visibleTurns']:raise ValueError('导入后项目列表或历史不可见，请从收据核查')
        return check
