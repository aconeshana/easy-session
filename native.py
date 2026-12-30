import subprocess as sp,json,uuid,os,datetime,select,time
from pathlib import Path
HOME=Path.home()
BIN=HOME/'.local/bin'
def codex(cwd,items,record,action=None,sid=None,special=None):
    proc=sp.Popen([BIN/'codex','app-server'],cwd=cwd,stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.DEVNULL,bufsize=0)
    deadline=time.monotonic()+55
    def rpc(method,params,notify=False):
        msg=dict(jsonrpc='2.0',method=method,params=params)
        if not notify:msg['id']=1
        proc.stdin.write((json.dumps(msg)+'\n').encode())
        if notify:return
        while select.select([proc.stdout],[],[],max(0,deadline-time.monotonic()))[0]:
            line=proc.stdout.readline()
            if not line:break
            r=json.loads(line)
            if r.get('id')==1 and 'method' not in r:
                if 'error' in r:raise ValueError(method+': '+str(r['error']['code']))
                return r['result']
        raise TimeoutError(method)
    try:
        rpc('initialize',dict(clientInfo=dict(name='sessionrelay',version='1'),capabilities=dict(experimentalApi=True)))
        rpc('initialized',{},True)
        if action:return rpc(action,dict(threadId=sid))
        t=rpc('thread/start',dict(cwd=str(cwd),sandbox='read-only',approvalPolicy='never'))['thread']
        record(t['id'],t.get('path'))
        raw=[dict(type='message',role=r,content=[dict(type='input_text' if r=='user' else 'output_text',text=s)]) for r,s in items]
        if special:
            from events33 import paired
            for i in sorted(special,reverse=True):
                calls=[];results=[]
                for ev in special[i]:
                    ref,args,v=paired(ev,cwd)
                    calls.append(dict(type='function_call',name='historical_read',arguments=json.dumps(args),call_id=ref))
                    results.append(dict(type='function_call_output',call_id=ref,output=v))
                raw[i+1:i+1]=calls+results
        rpc('thread/inject_items',dict(threadId=t['id'],items=raw))
        time.sleep(.5)
        return t
    finally:
        proc.stdin.close()
        try:proc.wait(3)
        except sp.TimeoutExpired:proc.kill();proc.wait()

def claude(cwd,items,record,staging=None,special=None):
    import re
    key=re.sub('[^a-zA-Z0-9]','-',str(cwd))
    if len(key)>180:raise ValueError('项目路径过长')
    root=(staging or HOME/'.claude/projects')/key
    if root.is_symlink():raise ValueError('symlink')
    root.mkdir(mode=0o700,parents=True,exist_ok=True)
    sid=str(uuid.uuid4())
    path=root/(sid+'.jsonl')
    parent=None
    lines=[]
    expanded=[]
    for n,pair in enumerate(items):
        expanded.append(pair)
        if special and n in special:
            from events33 import paired
            calls=[];results=[]
            for ev in special[n]:
                ref,args,v=paired(ev,cwd)
                calls.append(dict(type='tool_use',name='Read',id=ref,input=args))
                results.append(dict(type='tool_result',tool_use_id=ref,content=v,is_error=False))
            expanded.extend([('assistant',calls),('user',results)])
    for r,s in expanded:
        uid=str(uuid.uuid4())
        msg=dict(role=r,content=s)
        if r=='assistant':
            msg.update(id='msg_'+uuid.uuid4().hex,type='message',model='session-relay',content=s if isinstance(s,list) else [dict(type='text',text=s)],stop_reason='tool_use' if isinstance(s,list) else 'end_turn',stop_sequence=None,usage=dict(input_tokens=0,output_tokens=0))
        lines.append(json.dumps(dict(parentUuid=parent,isSidechain=False,userType='external',cwd=str(cwd),sessionId=sid,version='2.1.311',type=r,message=msg,uuid=uid,timestamp=datetime.datetime.now(datetime.timezone.utc).isoformat())))
        parent=uid
    record(sid,str(path))
    with path.open('x') as f:
        os.fchmod(f.fileno(),0o600)
        f.write('\n'.join(lines)+'\n')
    return path
