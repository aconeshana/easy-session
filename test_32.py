from unittest import TestCase
from unittest.mock import patch
import sessions,bridge,desktop,json,tempfile,uuid
from pathlib import Path
class Clean32(TestCase):
 def test_deleted_project_with_stale_singleton(self):
    orphan=[dict(id='old')]
    states=[orphan,orphan,orphan+[dict(id='fresh')]]
    with patch.object(desktop,'server'),patch.object(desktop,'candidates',side_effect=states),patch.object(desktop,'request_workspace'),patch('time.sleep'):
        self.assertEqual(desktop.register(Path('/demo'),lambda _:None,'removed')['id'],'fresh')
 def test_cancel_while_waiting(self):
    with patch.object(desktop,'server'),patch.object(desktop,'candidates',return_value=[]),patch.object(desktop,'request_workspace'),patch('time.sleep'):
        with self.assertRaisesRegex(ValueError,'已取消'):desktop.register(Path('/demo'),lambda _:None,None,iter_check())
 def test_declined_no_fallback(self):
    with patch.object(desktop,'server'),patch.object(desktop,'candidates',return_value=[dict(id='orphan')]),patch.object(desktop,'request_workspace'),patch('time.monotonic',side_effect=[0,180]):
        with self.assertRaises(ValueError):desktop.register(Path('/demo'),lambda _:None,'deleted')
 def test_restore_same_id(self):
    with tempfile.TemporaryDirectory() as tmp:
        root=Path(tmp)
        row=dict(desktop=True,state='已回读',id=str(uuid.uuid4()),key=str(uuid.uuid4()),projectID='deleted',cwd=tmp)
        (root/row['key']).mkdir()
        with patch.object(bridge,'ROOT',root),patch.object(desktop,'server') as srv,patch.object(desktop,'inspect_thread',side_effect=[{}, {}, dict(projectId='fresh')]),patch.object(desktop,'register',return_value=dict(id='fresh')),patch.object(desktop,'candidates',return_value=[dict(id='fresh')]),patch.object(desktop,'listed',return_value=True):
            self.assertEqual(bridge.ensure_existing(row)['projectID'],'fresh')
            srv.return_value.__enter__.return_value.assert_called_once_with('thread/metadata/update',threadId=row['id'],projectId='fresh')
 def test_empty_and_single(self):
    self.assertFalse(sessions.project(dict(events=[]))[0])
    self.assertEqual(len(sessions.project(dict(events=[dict(kind='user',text='end')]))[0]),1)
 def test_latest(self):
    events=[dict(kind='user',text='old')]*500+[dict(kind='user',text='甲'*27000+'最后的约定')]+[dict(kind='assistant',text='答'*5000)]*20
    items,counts=sessions.project(dict(events=events))
    self.assertTrue(counts['省略'])
    self.assertIn('最后的约定',items[0][1]);self.assertEqual(items[0][1].count('甲'),27000)
    self.assertEqual(items[-1][0],'assistant')
 def test_omit_recap(self):
    self.assertNotIn('includeRecap',Path('Relay.swift').read_text())
    self.assertNotIn('另附所选',Path('Journey.swift').read_text())
def iter_check():
    calls=iter([False,True])
    def check():
        if next(calls):raise ValueError('已取消')
    return check
