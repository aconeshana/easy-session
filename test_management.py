import tempfile,unittest,os,json,uuid
from pathlib import Path
from unittest.mock import patch
import bridge,library_ops as lib,sessions
class Management(unittest.TestCase):
    def setUp(self):
        box=tempfile.TemporaryDirectory()
        self.addCleanup(box.cleanup)
        self.d=Path(box.name).resolve()
        self.file=self.d/'sample.jsonl'
        self.file.write_text('{"type":"user","message":{"content":"only local"}}')
        self.h=bridge.digest(self.file)
        self.root=self.d/'state'
        self.f=dict(src='Claude',id=str(uuid.uuid4()),path=str(self.file),title='test',cwd=str(self.d),mtime=1)
        hook=patch.object(lib,'catalog',return_value=[self.f])
        hook.start();self.addCleanup(hook.stop)
        self.r=lib.library(self.root)['rows'][0]
    def tearDown(self):self.assertEqual(self.h,bridge.digest(self.file))
    def act(self,action,confirm=''):
        self.r=lib.organize(self.root,dict(action=action,row=self.r,confirm=confirm))
        self.assertEqual(self.r,lib.library(self.root)['rows'][0])
    def test_local(self):
        old=self.r
        self.act('star')
        self.act('archive')
        self.assertEqual(self.r['bucket'],'archive')
        self.act('restore')
        self.assertEqual(self.r['star'],1)
        with self.assertRaises(ValueError):lib.organize(self.root,dict(row=old,action='archive'))
    def test_trash(self):
        for confirmation in ['', 'wrong']:
            with self.assertRaises(ValueError):self.act('trash',confirmation)
        self.assertEqual(lib.library(self.root)['rows'][0]['bucket'],'active')
        self.act('trash',self.r['uid'])
        self.assertEqual(self.r['bucket'],'trash')
        self.act('restore')
        self.assertEqual(self.r['bucket'],'active')
    def test_native_block(self):
        with patch.object(lib,'codex') as cli:
            with self.assertRaises(ValueError):self.act('nativeArchive',self.r['uid'])
            cli.assert_not_called()
    def test_continue(self):
        binDir=self.d/'bin'
        binDir.mkdir()
        fake=binDir/'claude'
        fake.write_text('#!/bin/sh'+chr(10)+'exit 0')
        fake.chmod(0o700)
        with patch.object(lib,'BIN',binDir):
            q=dict(row=self.r)
            preview=lib.source_preview(self.root,q)['command']
            with self.assertRaises(ValueError):lib.source_preview(self.root,dict(q,launch=True,confirm='different'))
            out=lib.source_preview(self.root,dict(q,launch=True,confirm=preview))
            self.assertTrue(Path(out['script']).read_text().strip().endswith(preview.split(' && ')[1]))
    def test_invalid(self):
        with self.assertRaises(ValueError):self.act('delete')
        with self.assertRaises(ValueError):self.act('restore')
        self.assertEqual(self.r,lib.library(self.root)['rows'][0])
if __name__=='__main__':unittest.main()
