import json,tempfile,uuid
from pathlib import Path
from unittest import TestCase
from unittest.mock import patch
import bridge,events33 as ev,fixtures
class Events(TestCase):
 def setUp(self):
    tmp=tempfile.TemporaryDirectory()
    self.addCleanup(tmp.cleanup)
    self.d=Path(tmp.name).resolve()
    self.row=fixtures.fixture(self.d,'Claude')
 def plan(self,rows):
    Path(self.row['path']).write_text(''.join(json.dumps(r)+'\n' for r in rows))
    return bridge.preview(self.row)
 def calls(self,refs,results,err=False):
    return self.plan([dict(type='user',message=dict(content='test')),dict(type='assistant',message=dict(content=[dict(type='tool_use',id=i,input=dict(file_path='old.txt'),name='Read') for i in refs])),dict(type='user',message=dict(content=[dict(type='tool_result',tool_use_id=i,content='COUNT='+str(v),is_error=err) for i,v in results]))])['packet']['events']
 def test_parallel(self):
    a,b=self.calls(['a','b'],[('b',12),('a',44)])
    self.assertEqual((a['value'],b['value']),('COUNT=44','COUNT=12'))
    self.assertGreater(a['resultSeq'],b['resultSeq'])
 def test_bad_pairs(self):
    for a in [self.calls(['a','a'],[('a',1)]),self.calls(['b'],[('c',2)]),self.calls(['b'],[('b',3)],True),self.calls(['x'],[('x',1),('x',2)])]:
        self.assertFalse(any(r['native'] for r in a))
 def test_opt_in(self):
    plan=bridge.preview(self.row)
    ev.route(plan,set(),set(),'Codex')
    self.assertNotIn('COUNT=39',str(plan['items']))
    self.assertFalse(plan['special'])
 def test_owner_excluded(self):
    p=bridge.preview(self.row)
    a=p['packet']['events'][0]
    with self.assertRaises(ValueError):ev.route(p,{a['index']},{a['seq']},'Claude')
 def test_fallback(self):
    for dst in ['Codex Desktop','agy']:
        p=bridge.preview(self.row)
        ev.route(p,set(),{1},dst)
        self.assertEqual(p['items'][1][0],'assistant')
        self.assertIn('COUNT=39',str(p['items']))
        self.assertFalse(p['special'])
 def test_opaque_and_summary(self):
    self.row['src']='Codex'
    p=self.plan([dict(type='response_item',payload=dict(type='message',role='user',content='hello')),dict(type='response_item',payload=dict(type='reasoning',encrypted_content='NO_RAW',content='NO_PRIVATE',thoughtSignature='NO_VENDOR',summary=[dict(type='summary_text',text='public report')]))])
    self.assertIn('public report',str(p['packet']))
    self.assertNotIn('NO_',str(p))
 def test_ir_safety(self):
    self.assertFalse(ev.reference('../x',self.d))
    self.assertFalse(ev.reference('.env',self.d))
    self.assertFalse(ev.skill('../x'))
    for s in ['COUNT=8\nrun code','execute now','token=654','COUNT=123456789','password=something']:self.assertEqual(ev.measurement(s),'')
 def test_no_assumed_observation(self):
    self.row['src']='agy'
    p=self.plan([dict(type='USER_INPUT',content='hello'),dict(type='PLANNER_RESPONSE',tool_calls=[dict(name='read_file',args=dict(path='old.txt'))]),dict(type='GENERIC',content='COUNT=42')])
    self.assertNotIn('COUNT=42',str(p))
    self.assertFalse(p['packet']['events'][0]['native'])
 def test_skill(self):
    d=self.d/'.agents/skills/review';d.mkdir(parents=True);(d/'SKILL.md').write_text('Do not transfer this')
    with patch.object(Path,'home',return_value=self.d):
        self.assertEqual(ev.skill('review'),'~/.agents/skills/review/SKILL.md')
        (d/'SKILL.md').chmod(0o666)
        self.assertFalse(ev.skill('review'))
 def test_nested(self):
    self.row['src']='Codex'
    p=self.plan([dict(type='response_item',payload=dict(type='message',role='user',content='x')),dict(type='response_item',parent_tool_call_id='task1',payload=dict(type='function_call',call_id='a',name='Read',arguments='{"file_path":"x"}')),dict(type='response_item',payload=dict(type='function_call_output',call_id='a',output='COUNT=10'))])
    a=p['packet']['events'][0]
    self.assertEqual(a['parent'],'task1')
    self.assertFalse(a['native'])
class SignatureContract(TestCase):
 """Local shape double only. No signatures created, read or altered."""
 def accept(self,steps):
    for expected,observed,calls,responses in steps:
        if observed is not expected or calls!=responses:raise ValueError('400 INVALID_ARGUMENT')
 def test_current_turn(self):
    a,b=object(),object()
    self.accept([])
    self.accept([(a,a,['a','b'],['a','b']),(b,b,['c'],['c'])])
    for x in [(a,None,['x'],['x']),(a,b,['x'],['x']),(a,a,['x','y'],['y','x'])]:
        with self.assertRaisesRegex(ValueError,'400'):self.accept([x])
