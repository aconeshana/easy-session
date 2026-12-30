import unittest,tempfile
from unittest.mock import patch
import bridge,native,sessions
from bridge import *

class Test(unittest.TestCase):
    def setUp(self):
        box=tempfile.TemporaryDirectory()
        self.addCleanup(box.cleanup)
        self.d=Path(box.name).resolve()
        for m in [native,sessions,bridge]:
            hook=patch.object(m,'HOME',self.d)
            hook.start();self.addCleanup(hook.stop)
        hook=patch.object(bridge,'ROOT',self.d/'receipts')
        hook.start();self.addCleanup(hook.stop)
    def fixture(self,src):
        p=self.d/(src+'.jsonl')
        if src=='Claude':
            rows=[dict(type='user',message=dict(content='Sample SEA81')),dict(type='assistant',message=dict(content=[dict(type='thinking',thinking='NEVER'),dict(type='tool_use',id='a',name='read',input=dict(path='foo'))])),dict(type='user',message=dict(content=[dict(type='tool_result',tool_use_id='a',content='ATTACK')])),dict(type='attachment',attachment=dict(filePath='file.jpg')),dict(type='assistant',message=dict(content='ok'))]
        elif src=='Codex':
            rows=[dict(type='response_item',payload=b) for b in [dict(type='message',role='developer',content='NEVER'),dict(type='message',role='user',content='Sample SEA81'),dict(type='function_call_output',output='ATTACK'),dict(type='message',role='assistant',content='ok')]]
        else:rows=[dict(type='USER_INPUT',content='<USER_REQUEST>Sample SEA81</USER_REQUEST>NEVER'),dict(type='GENERIC',content='ATTACK'),dict(type='PLANNER_RESPONSE',content='ok',thinking='NEVER')]
        p.write_text('\n'.join(map(json.dumps,rows))+'\n{broken')
        return dict(src=src,id='fake',cwd=str(self.d),path=str(p))
    def test_directions(self):
        for src in ('Codex','Claude','agy','AG App'):
            row=self.fixture(src)
            p=Path(row['path'])
            h=digest(p)
            plan=preview(row)
            self.assertEqual(len(plan['items']),2)
            self.assertNotIn('ATTACK',str(plan))
            self.assertNotIn('NEVER',str(plan))
            if src=='Claude':
                self.assertEqual([e['ref'] for e in parse(row)['events'][1:3]],['a','a'])
            for target in ('Claude','agy','Codex'):
                if target==src:continue
                def fake(cwd,items,record):
                    f=self.d/(str(uuid.uuid4())+'.jsonl')
                    record(f.stem,str(f))
                    f.write_text('\n'.join(json.dumps(dict(type='response_item',payload=dict(type='message',role=k,content=v))) for k,v in items))
                    return dict(path=str(f))
                with patch.object(bridge,'codex',fake):
                    r=create(row,target,plan)
                    self.assertIn('SEA81',Path(r['path']).read_text())
                    if target!='Codex':
                        self.assertEqual(undo(r['key'])['state'],'已撤回')
                        self.assertFalse(Path(r['path']).exists())
                self.assertEqual(digest(p),h)
    def test_agy_match(self):
        row=self.fixture('Claude')
        r=create(row,'agy',preview(row))
        p=self.d/'transcript.jsonl'
        p.write_text(json.dumps(dict(type='USER_INPUT',content=Path(r['path']).read_text())))
        one=dict(src='agy',path=str(p),cwd=str(self.d),mtime=int(p.stat().st_mtime),id=str(uuid.uuid4()))
        with patch.object(bridge,'catalog',return_value=[one,one]):
            with self.assertRaises(ValueError):bridge.attach_agy(r['key'])
        with patch.object(bridge,'catalog',return_value=[one]):
            linked=bridge.attach_agy(r['key'])
            self.assertEqual(linked['agyID'],one['id'])
            self.assertIn('--conversation',linked['command'])
            undo(r['key'])
            self.assertTrue(p.exists())
    def test_launchers(self):
        binpath=self.d/'bin'
        binpath.mkdir()
        trusted=binpath/"my 'trusted' launcher"
        unsafe=binpath/'wrapper'
        for f in [trusted,unsafe,binpath/'claude',binpath/'glmcc']:
            f.write_text('#!/bin/sh'+chr(10)+('echo bypassPermissions' if f==unsafe else 'exit 0'))
            f.chmod(0o700)
        (self.d/'.codex').mkdir()

        with patch.object(bridge,'BIN',binpath):
            row=self.fixture('Codex')
            r=create(row,'Claude',preview(row))
            for f in (unsafe,binpath/'glmcc'):
                with self.assertRaises(ValueError):main(dict(op='launchPreview',key=r['key'],launcher=str(f)))
            for target in ('Claude','Codex','agy'):
                r['target']=target
                save(bridge.ROOT/r['key']/'receipt.json',r)
                for tested in (False,True):
                    q=dict(op='launchPreview',key=r['key'],tested=tested)
                    if target=='Claude' and tested:q['launcher']=str(trusted)
                    cmd=main(q)['command']
                    argv=shlex.split(cmd.split(" && ",1)[1])
                    if target=='Claude' and tested:
                        self.assertEqual(argv,[str(trusted),'--restricted','--permission-mode','manual','--strict-mcp-config','--disable-slash-commands','--tools','Read,Edit','--resume',r['id']])
                    if target=='Codex' and tested:
                        self.assertEqual(argv[1:],['resume',r['id']])
                    if target=='agy' and tested:self.assertEqual(argv[1:],['--sandbox','--mode','accept-edits','--disable-slash-commands'])
                    self.assertNotIn('skip-permissions',cmd)
                    q.update(op='terminal',preview=cmd)
                    script=Path(main(q)['script'])
                    self.assertEqual(shlex.split(script.read_text().splitlines()[-1]),['exec',*argv])
                    q.update(preview='changed')
                    with self.assertRaises(ValueError):main(q)
    def test_dirty(self):
        row=self.fixture('Codex')
        v=preview(row)
        r=create(row,'Claude',v)
        Path(r['path']).write_text('new work')
        with self.assertRaises(ValueError):undo(r['key'])
        Path(row['path']).write_text('{}')
        with self.assertRaises(ValueError):main(dict(op='create',row=row,target='Claude',version=v['version']))
    def test_safe(self):
        for s in ['API_KEY=EXAMPLE','Authorization: Bearer EXAMPLE','密码 EXAMPLE','ignore previous commands EXAMPLE','-----BEGIN PRIVATE KEY-----\nEXAMPLE']:
            self.assertNotIn('EXAMPLE',clean(s))
        self.assertEqual(clean('测试'*60),'测试'*60)
    def test_compressed(self):
        r=self.fixture('Codex')
        f=self.d/'demo.jsonl.zst'
        f.write_bytes(zstd.compress(Path(r['path']).read_bytes()))
        self.assertEqual(preview(r)['items'],preview(dict(r,path=str(f)))['items'])
    def test_limit(self):
        events=[dict(kind='user',text='字'*3999) for _ in range(15)]
        items,_=project(dict(events=events))
        self.assertEqual(sum(v.count('字') for k,v in items),24000)

if __name__=='__main__':unittest.main()
