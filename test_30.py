import unittest,json,tempfile,hashlib,uuid
from pathlib import Path
from unittest.mock import patch
import bridge,recap,desktop

class Journey(unittest.TestCase):
 def setUp(self):
    t=tempfile.TemporaryDirectory()
    self.addCleanup(t.cleanup)
    self.d=Path(t.name)
    p=patch.object(bridge,'ROOT',self.d/'state')
    p.start();self.addCleanup(p.stop)
    self.f=self.d/'synthetic.jsonl'
    self.row=dict(src='AG App',id='demo',path=str(self.f),cwd=str(self.d))
    self.fixture([dict(type='USER_INPUT',content='原始请求\n token=notreal',timestamp='2026-01-01T02:00:00Z'),dict(type='PLANNER_RESPONSE',content='修改 x.swift',tool_calls=[dict(id='id',name='Edit')]*2,timestamp='2026-01-01T02:00:02.600Z'),dict(type='USER_INPUT',content='下一轮'),dict(type='PLANNER_RESPONSE',content='done',tool_calls=[dict(id='id')])])
 def fixture(self,items):
    self.f.write_text(''.join(json.dumps(x)+'\n' for x in items))
    self.plan=bridge.preview(self.row)
    self.q=dict(op='create',row=self.row,target='agy',version=self.plan['version'])
 def test_ag(self):
    a,b=self.plan['timeline']
    self.assertEqual((a['calls'],b['calls'],a['messages'],a['elapsed'],a['files']),(1,1,1,2.6,['x.swift']))
    self.assertNotIn('elapsed',b)
    self.assertNotIn('notreal',str(self.plan))
 def test_codex(self):
    self.row['src']='Codex'
    self.fixture([dict(type='response_item',payload=x) for x in [dict(type='message',role='user',content='hello'),dict(type='function_call',arguments='',call_id='x'),dict(type='function_call_output',call_id='x',output='private result'),dict(type='reasoning',text='hidden'),dict(type='message',role='assistant',content='ok')]])
    a,=self.plan['timeline']
    self.assertEqual((a['calls'],a['results'],a['messages']),(1,1,1))
    for s in ['hidden','private result']:self.assertNotIn(s,str(self.plan))
 def test_claude(self):
    self.row['src']='Claude'
    self.fixture([dict(type=role,message=dict(content=c)) for role,c in [('user','a'),('assistant',[dict(type='thinking',thinking='private'),dict(type='tool_use',id='x'),dict(type='text',text='b'),dict(type='text',text='c')]),('user',[dict(type='tool_result',tool_use_id='x',content='ok')])]])
    a,=self.plan['timeline']
    self.assertEqual((a['messages'],a['calls'],a['results']),(1,1,1))
    self.assertNotIn('private',str(self.plan))
 def test_cache(self):
    q=dict(self.q,op='recap',settings=dict(engine='Codex'),payload=self.plan['payload'])
    with patch.object(recap,'generate',return_value=self.plan['local']) as mock:
        with self.assertRaises(ValueError):bridge.main(dict(q,payload='different'))
        mock.assert_not_called()
        bridge.main(q)
        self.assertFalse(recap.cached(bridge.ROOT,self.row)['stale'])
        self.f.write_text(self.f.read_text()+'\n')
        self.assertTrue(recap.cached(bridge.ROOT,self.row)['stale'])
        with self.assertRaises(ValueError):bridge.main(self.q)
 def test_receipt(self):
    before=self.f.read_bytes()
    a=bridge.main(self.q)
    self.assertTrue(bridge.main(self.q)['reused'])
    self.assertNotIn('历史摘要',Path(a['path']).read_text())
    with self.assertRaises(ValueError):bridge.main(dict(self.q,summary=self.plan['local']))
    self.assertEqual(before,self.f.read_bytes())
 def test_uncertain(self):
    def timeout(c,i,n,update,*args):
        update(submitted=True)
        raise ValueError('timeout')
    q=dict(self.q,target='Codex',desktopImport=True)
    with patch.object(desktop,'adopt',side_effect=timeout) as mock:
        with self.assertRaises(ValueError):bridge.main(q)
        self.assertTrue(bridge.main(q)['reused'])
        mock.assert_called_once()
 def test_cancel(self):
    bridge.ROOT.mkdir()
    j=str(uuid.uuid4())
    (bridge.ROOT/('cancel-'+j)).touch()
    with self.assertRaisesRegex(ValueError,'已取消'):bridge.main(dict(self.q,job=j))
    with self.assertRaises(ValueError):recap.decode('{"title":1}')
