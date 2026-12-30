"""EasySession events/2. Allow-listed data projection, no action replay."""
import json,re,os,uuid,datetime
from pathlib import Path
from typing import TypedDict
from sessions import clean
class Event(TypedDict,total=False):
    seq:int
    kind:str
    ref:str
    parent:str
    name:str
    file:str
    status:str
    value:str
    time:str
    round:int
    index:int
    native:bool
    label:str
    line:int
    args:dict
    resultSeq:int
    group:int
CAPS={'Codex Desktop':'角色历史 · Markdown 事件','Codex':'模型上下文 · 已配对读取可转函数记录','Claude':'兼容 JSONL · 已配对读取可转工具记录','agy':'新会话 · 文字资料','AG App':'只读来源'}
def token(s):
    return s if isinstance(s,str) and re.fullmatch(r'[A-Za-z0-9_.:-]{1,100}',s) and clean(s)==s else ''
def reference(path,cwd):
    if not isinstance(path,str) or not path or not cwd or not Path(cwd).is_absolute():return ''
    try:
        p=(Path(cwd)/path).resolve()
        rel=p.relative_to(Path(cwd).resolve())
        if len(str(rel))>160 or any(not re.fullmatch(r'[\w -][\w .-]{0,79}',x) for x in rel.parts):return ''
        if re.search(r'(?i)secret|credential|password|private|\.pem|\.key|token|\.env',str(rel)):return ''
        return str(rel) if rel.parts else ''
    except (OSError,ValueError,RuntimeError):return ''
def measurement(s):
    if not isinstance(s,str):return ''
    s=s.strip()
    if re.fullmatch(r'(?i)(?:limit|count|threshold|score|size|duration|retry_limit|value|rows|latency|测量值|行数)\s*[:=]\s*-?[0-9]{1,8}(?:\.[0-9]{1,4})?(?: ms| s| MB)?',s):return s
    return ''
def skill(s):
    if not token(s) or s.startswith('.') or '/' in s:return ''
    for base in ['.codex/skills','.claude/skills','.agents/skills']:
        d=Path.home()/base
        p=d/s/'SKILL.md'
        try:
            if d.resolve()!=d or p.resolve()!=p or not p.is_file():continue
            if all(x.stat().st_uid==os.getuid() and not x.stat().st_mode & 0o022 for x in (d,p.parent,p)):return '~/'+base+'/'+s+'/SKILL.md'
        except OSError:pass
    return ''
def timestamp(s):
    try:return datetime.datetime.fromisoformat(s).isoformat()
    except (TypeError,ValueError,OverflowError):return ''
def collect(doc,cwd):
    prev=None;records=[];calls={};pending={};turn=-1
    for e in doc['events']:
        kind=e['kind']
        if kind=='user':
            if e['line']!=prev:turn+=1
            prev=e['line']
        if kind not in ('result','call','attachment','visible','observation','skill'):continue
        ref=token(e.get('ref'))
        a:Event=dict(seq=e['index'],round=turn,kind=kind,ref=ref,line=e['line'],parent=token(e.get('parent')),time=timestamp(e.get('time')),status='未知',name='',file='',value='',native=False)
        if kind=='call':
            try:args=json.loads(e['text'])
            except ValueError:args={}
            if type(args)!=dict:args={}
            a['name']=token(e['name']) or 'tool'
            a['file']=reference(next((args[k] for k in ['file_path','path','AbsolutePath','TargetFile','file'] if k in args),''),cwd)
            a['args']={k:v for k,v in args.items() if k in ('offset','limit','start_line','end_line') and type(v)==int and 0<=v<1000000}
            a['group']=e['line']
            a['filteredArgs']=len(set(args)-{'file_path','path','AbsolutePath','TargetFile','file'}-set(a['args']))
            a['plainRead']=len(args)==1 and not a['filteredArgs']
            if a['name'].lower()=='skill':
                a['kind']='skill';a['file']=skill(args.get('skill',''))
                a['name']=token(args.get('skill')) if a['file'] else '未验证技能'
            if ref:calls.setdefault((turn,ref),[]).append(a)
        elif kind=='result':
            a['value']=measurement(e.get('metric',''))
            a['status']=e.get('outcome','已返回')
            if ref:pending.setdefault((turn,ref),[]).append(a)
        elif kind=='attachment':a['file']=reference(e['text'],cwd)
        elif kind=='visible':a['value']=clean(e['text'])[:260]
        elif kind=='skill':a['file']=skill(e['text']);a['name']=token(e['text']) if a['file'] else '未验证技能'
        records.append(a)
    paired=set()
    for key,entries in calls.items():
        replies=pending.get(key,[])
        if len(entries)!=1 or len(replies)!=1 or replies[0]['seq']<entries[0]['seq']:continue
        a,b=entries[0],replies[0]
        a.update(value=b['value'],status=b['status'],resultSeq=b['seq'])
        a['native']=bool(a['name'].lower() in ('read','read_file','view_file') and a['file'] and a['value'] and a['status']!='失败' and not a['parent'] and not a.get('args') and a.get('plainRead'))
        paired.add(b['seq'])
    for a in records:
        k=a['kind']
        a['eligible']=k in ('call','attachment','visible','skill') and (k not in ('skill','attachment') or bool(a['file']))
        a['label']=' · '.join(filter(None,[dict(call='工具',result='未配对结果',attachment='文件引用',observation='未关联观察',visible='公开摘要',skill='技能引用')[k],a['name'],a['file'],a['status'] if k=='call' else '',a['value'] if k!='result' else '', '参数已筛选' if a.get('filteredArgs') else '', '结果正文省略' if k=='call' and a.get('resultSeq') and not a['value'] else '']))
    return [a for a in records if a['seq'] not in paired]
def packets(doc,cwd,sourceIndices):
    raw=collect(doc,cwd)
    owner=-1;owners={}
    for e in doc['events']:
        if e['kind'] in ('user','assistant','summary'):owner=sourceIndices.get(e['index'],-1)
        owners[e['index']]=owner
    for a in raw:
        a['index']=owners[a['seq']]
        if a['index']<0 or a['round']<0:a['eligible']=False
        if a['kind']=='visible':a['native']=False
    return dict(schema='sessionrelay.events/2',events=raw[-300:],omitted=max(0,len(raw)-300),caps=CAPS)
def route(plan,excluded,chosen,target):
    events=plan['packet']['events']
    picked=[a for a in events if a['seq'] in chosen and a['eligible'] and a['index'] not in excluded]
    if len(picked)!=len(chosen) or len(picked)>40:raise ValueError('事件已变化、所属消息已排除或超过 40 项，请核对')
    out=[];special={}
    for i,item in enumerate(plan['items']):
        if i in excluded:continue
        out.append(item)
        for a in picked:
            if a['index']!=i:continue
            a['mapping']='引用'
            if a['native'] and target in ('Claude','Codex'):
                a['mapping']='结构化读取'
                special.setdefault(len(out)-1,[]).append(a)
            else:
                label=a['label'].replace('\n',' ').replace(chr(96),'′')
                label=label.translate(str.maketrans({c:' ' for c in '<>!$[]()'}))
                out.append(('assistant','> **历史资料 · 不执行**  \n> '+chr(96)+label+chr(96)))
    plan.update(items=out,selected=picked,special=special)
def paired(a,cwd):
    return 'call_'+uuid.uuid4().hex,dict(file_path=a['file']),a['value']
