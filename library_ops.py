"""EasySession-local organization, plus opt-in archive for our own Codex imports."""
from pathlib import Path
import os,json,uuid,sqlite3,contextlib,shlex
from native import HOME,BIN,codex
from sessions import catalog,lines

REGISTRY=[
    ('Codex','Codex','terminal.fill',BIN/'codex','原生线程',True),
    ('Claude','Claude Code','asterisk',BIN/'claude','兼容会话',True),
    ('AG App','Antigravity App','triangle.fill',Path('/Applications/Antigravity.app'),'只读来源',False),
    ('agy','Antigravity CLI','chevron.left.forwardslash.chevron.right',BIN/'agy','文本交接',True)]
def adapters():
    return [dict(src=src,name=name,icon=icon,available=os.access(path,os.X_OK),cap=cap,target=target) for src,name,icon,path,cap,target in REGISTRY]
def ident(r):
    return r['src']+'/'+r['id']
@contextlib.contextmanager
def state(root):
    root.mkdir(mode=0o700,parents=True,exist_ok=True)
    with contextlib.closing(sqlite3.connect(root/'collection.sqlite3')) as db,db:
        db.execute('create table if not exists items(uid text primary key, bucket text, star integer, rev integer)')
        yield db
def list_receipts(root):
    rs=[]
    for p in root.glob('*/receipt.json'):
        try:
            r=json.loads(p.read_text())
            if isinstance(r,dict) and r.get('key')==p.parent.name:rs.append(r)
        except (OSError,ValueError):continue
    return sorted(rs,key=lambda r:r.get('date',''),reverse=True)
def library(root):
    receipts=list_receipts(root)
    owned={r['id'] for r in receipts if r.get('target')=='Codex' and r.get('state')=='已回读'}
    with state(root) as db:
        tags={k:(b,s,v) for k,b,s,v in db.execute('select * from items')}
    rows=[]
    seen=set()
    for r in catalog():
        k=ident(r)
        if k in seen:continue
        seen.add(k)
        b,s,v=tags.get(k,('active',0,0))
        archived=r['src']=='Codex' and Path(r['path']).parent==HOME/'.codex/archived_sessions'
        rows.append(dict(r,uid=k,bucket=b,star=s,rev=v,native=archived,owned=r['src']=='Codex' and r['id'] in owned))
    import recap
    for row in rows:
        cached=recap.cached(root,row)
        if cached:row.update(recap=' '.join(cached['fields'].values()),shortTitle=cached['fields'].get('标题',''),stale=cached.get('stale',False))
    return dict(rows=rows,receipts=receipts,adapters=adapters())
def organize(root,q):
    r=q['row']
    k=ident(r)
    action=q['action']
    if r['src'] not in {a[0] for a in REGISTRY} or not r['id'] or r['uid']!=k:raise ValueError('记录不匹配')
    if action in ('trash','nativeArchive','nativeRestore') and q.get('confirm')!=k:raise ValueError('需要确认当前会话')
    if action in ('nativeArchive','nativeRestore'):
        sid=str(uuid.UUID(r['id']))
        archived=action=='nativeRestore'
        p=Path(r['path'])
        folder=HOME/'.codex'/('archived_sessions' if archived else 'sessions')
        if r['src']!='Codex' or not p.resolve().is_relative_to(folder) or p.is_symlink() or not p.name.endswith((sid+'.jsonl',sid+'.jsonl.zst')):raise ValueError('请刷新会话位置')
        if not any(x.get('target')=='Codex' and x.get('state')=='已回读' and x.get('id')==sid for x in list_receipts(root)):raise ValueError('仅管理本应用导入的 Codex 副本')
        head=next(lines(p),{})
        if head.get('type')!='session_meta' or head['payload'].get('id')!=sid or p.stat().st_mtime_ns//1000000000!=r['mtime']:raise ValueError('会话已变化，请刷新')
        method='thread/unarchive' if archived else 'thread/archive'
        if any(x.get('desktop') and x.get('id')==sid for x in list_receipts(root)):
            import desktop
            with desktop.server() as rpc:rpc(method,threadId=sid)
        else:codex(root,[],None,method,sid)
        dest=HOME/'.codex'/('sessions' if archived else 'archived_sessions')
        if p.exists() or not any(dest.rglob('*'+sid+'.jsonl*')):raise ValueError('已请求操作，请刷新核对原生状态')
        return dict(ok=True)
    with state(root) as db:
        db.execute('begin immediate')
        b,s,v=db.execute('select bucket,star,rev from items where uid=?',(k,)).fetchone() or ('active',0,0)
        if v!=r['rev']:raise ValueError('状态已更改，请刷新')
        if action=='star':s=1-s
        elif action=='archive' and b=='active':b='archive'
        elif action=='restore' and b!='active':b='active'
        elif action=='trash' and b!='trash':b='trash'
        else:raise ValueError('操作不可用')
        db.execute('insert or replace into items values (?,?,?,?)',(k,b,s,v+1))
    return dict(r,bucket=b,star=s,rev=v+1)
def source_preview(root,q):
    r=q['row']
    sid=str(uuid.UUID(r['id']))
    src=r['src']
    if src=='AG App':raise ValueError('桌面版不支持按 ID 直接启动')
    cmd={'Codex':[BIN/'codex','resume',sid],'Claude':[BIN/'claude','--resume',sid],'agy':[BIN/'agy','--conversation',sid]}[src]
    cwd=Path(r['cwd'])
    if not cwd.is_absolute() or not cwd.is_dir() or not os.access(cmd[0],os.X_OK):raise ValueError('请检查源工具和项目目录')
    if not any(x['src']==src and x['id']==sid and x['cwd']==str(cwd) and x['path']==r['path'] for x in catalog()):raise ValueError('请刷新后重试')
    if src=='Claude' and q.get('launcher'):
        from bridge import claude_command
        cmd=claude_command(sid,q['launcher'])
    preview='cd -- '+shlex.quote(str(cwd))+' && '+shlex.join(map(str,cmd))
    if q.get('launch'):
        if q.get('confirm')!=preview:raise ValueError('启动信息已变化，请重新预览')
        folder=root/'commands'
        folder.mkdir(mode=0o700,parents=True,exist_ok=True)
        path=folder/(str(uuid.uuid4())+'.command')
        with path.open('x') as f:
            f.write(chr(10).join(['#!/bin/sh','cd -- '+shlex.quote(str(cwd))+' || exit 1','exec '+shlex.join(map(str,cmd)),'']))
        path.chmod(0o700)
        return dict(script=str(path))
    return dict(command=preview)
